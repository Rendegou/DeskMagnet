//go:build windows

package driveindex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMmapIndexBuildSearchAndDelta(t *testing.T) {
	root := t.TempDir()
	// Create realistic directory tree including noise directory
	mustWrite := func(rel string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(`Projects\DeskMagnet\README.md`)
	mustWrite(`Projects\DeskMagnet\node_modules\pkg\README.md`)
	mustWrite(`资料\毕业论文终稿.pdf`)
	mustWrite(`Games\Isaac\isaac-ng.exe`)

	dirs, entries, err := scanDirectoryTree(context.Background(), root, true, nil)
	if err != nil {
		t.Fatalf("scanDirectoryTree: %v", err)
	}

	idxPath := filepath.Join(t.TempDir(), "T.idx")
	size, err := writeIndexFile(idxPath, dirs, entries, time.Now().Unix())
	if err != nil {
		t.Fatalf("writeIndexFile: %v", err)
	}
	if size <= headerSize {
		t.Fatalf("unexpected small index size: %d", size)
	}

	mapped, err := openMappedIndex(idxPath)
	if err != nil {
		t.Fatalf("openMappedIndex: %v", err)
	}
	defer mapped.Close()

	// 1. Multi-token case-insensitive search hits project README and skips node_modules
	cands, hits := mapped.search([][]byte{[]byte("readme"), []byte("deskmagnet")}, 20)
	if hits != 1 || len(cands) != 1 || cands[0].name != "README.md" {
		t.Fatalf("expected 1 match for 'readme deskmagnet', got hits=%d cands=%+v", hits, cands)
	}

	// 2. Chinese filename search
	cands, hits = mapped.search([][]byte{[]byte("毕业论文")}, 20)
	if hits != 1 || len(cands) != 1 || cands[0].name != "毕业论文终稿.pdf" {
		t.Fatalf("expected Chinese match, got hits=%d cands=%+v", hits, cands)
	}

	// 3. Delta live add & remove
	newFile := filepath.Join(root, `Projects\新报告2026.docx`)
	mapped.recordAdd(newFile, false)
	cands, hits = mapped.search([][]byte{[]byte("新报告")}, 20)
	if hits != 1 || len(cands) != 1 || cands[0].path != newFile {
		t.Fatalf("expected delta add match, got hits=%d cands=%+v", hits, cands)
	}
	mapped.recordRemove(newFile)
	cands, hits = mapped.search([][]byte{[]byte("新报告")}, 20)
	if hits != 0 || len(cands) != 0 {
		t.Fatalf("expected delta remove to hide file, got hits=%d cands=%+v", hits, cands)
	}
}

func TestMmapSearch100kEntriesSpeedAndSize(t *testing.T) {
	const numDirs = 1000
	const filesPerDir = 100 // 100,000 entries
	dirs := make([]string, numDirs)
	entries := make([]rawEntry, 0, numDirs*filesPerDir)
	for d := range numDirs {
		dirs[d] = fmt.Sprintf(`D:\Workspace\Project_%04d\src`, d)
		for f := range filesPerDir {
			entries = append(entries, rawEntry{
				dirID: uint32(d),
				name:  fmt.Sprintf("component_module_%04d_%02d.tsx", d, f),
			})
		}
	}
	entries[54321].name = "DeskMagnet_SuperSecret_Report.pdf"

	idxPath := filepath.Join(t.TempDir(), "D.idx")
	size, err := writeIndexFile(idxPath, dirs, entries, time.Now().Unix())
	if err != nil {
		t.Fatalf("writeIndexFile: %v", err)
	}

	mapped, err := openMappedIndex(idxPath)
	if err != nil {
		t.Fatalf("openMappedIndex: %v", err)
	}
	defer mapped.Close()

	start := time.Now()
	cands, hits := mapped.search([][]byte{[]byte("supersecret")}, 20)
	elapsed := time.Since(start)
	t.Logf("100k entries mmap index size=%.2f MB, search latency=%v, hits=%d", float64(size)/(1024*1024), elapsed, hits)
	if hits != 1 || len(cands) != 1 || cands[0].name != "DeskMagnet_SuperSecret_Report.pdf" {
		t.Fatalf("unexpected result: hits=%d cands=%+v", hits, cands)
	}
	if elapsed > 80*time.Millisecond {
		t.Errorf("100k mmap search too slow: %v", elapsed)
	}
}

func TestMappedIndexRefCountDefersUnmap(t *testing.T) {
	dirs := []string{`D:/Work`}
	entries := []rawEntry{{dirID: 0, name: "report-alpha.pdf"}}
	idxPath := filepath.Join(t.TempDir(), "R.idx")
	if _, err := writeIndexFile(idxPath, dirs, entries, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	idx, err := openMappedIndex(idxPath)
	if err != nil {
		t.Fatal(err)
	}
	if !idx.acquire() {
		t.Fatal("acquire on open index should succeed")
	}
	// Manager drops its owner reference while a query pin is still held.
	idx.Close()
	if idx.closed.Load() {
		t.Fatal("view must stay mapped while pinned")
	}
	cands, hits := idx.search([][]byte{[]byte("report")}, 10)
	if hits != 1 || len(cands) != 1 {
		t.Fatalf("pinned search failed: hits=%d cands=%+v", hits, cands)
	}
	idx.release()
	if !idx.closed.Load() {
		t.Fatal("view should be unmapped after the last release")
	}
	if idx.acquire() {
		t.Fatal("closed index must reject new pins")
	}
}

func TestMappedIndexConcurrentDeltaSearch(t *testing.T) {
	dirs := []string{`D:/Work`}
	entries := make([]rawEntry, 0, 64)
	for i := range 64 {
		entries = append(entries, rawEntry{dirID: 0, name: fmt.Sprintf("shared-file-%02d.txt", i)})
	}
	idxPath := filepath.Join(t.TempDir(), "C.idx")
	if _, err := writeIndexFile(idxPath, dirs, entries, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	idx, err := openMappedIndex(idxPath)
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 300 {
			p := fmt.Sprintf(`D:/Work/shared-file-%02d.txt`, i%64)
			if i%2 == 0 {
				idx.recordAdd(`D:/Work/new-shared-file.txt`, false)
			} else {
				idx.recordRemove(p)
			}
		}
	}()
	for i := 0; i < 200; i++ {
		cands, _ := idx.search([][]byte{[]byte("shared")}, 10)
		for _, c := range cands {
			if c.name == "" {
				t.Fatal("empty candidate")
			}
			_ = strings.ToLower(c.path)
		}
	}
	<-done
}

func TestMappedIndexHeapKeepsTopScores(t *testing.T) {
	dirs := []string{`D:/Work`}
	entries := []rawEntry{
		{dirID: 0, name: "a-extra-long-name.txt"},
		{dirID: 0, name: "a.txt"},
		{dirID: 0, name: "alpha.txt"},
		{dirID: 0, name: "beta-a.txt"},
		{dirID: 0, name: "gamma-a.txt"},
	}
	idxPath := filepath.Join(t.TempDir(), "H.idx")
	if _, err := writeIndexFile(idxPath, dirs, entries, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	idx, err := openMappedIndex(idxPath)
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()

	cands, hits := idx.search([][]byte{[]byte("a")}, 2)
	if hits != 5 {
		t.Fatalf("hits = %d, want 5", hits)
	}
	if len(cands) != 2 {
		t.Fatalf("limit not respected: got %d candidates", len(cands))
	}
	if cands[0].name != "a.txt" {
		t.Fatalf("exact match should rank first, got %+v", cands)
	}
	for i := 1; i < len(cands); i++ {
		if cands[i].score > cands[i-1].score {
			t.Fatalf("candidates not sorted by score desc: %+v", cands)
		}
	}
}
