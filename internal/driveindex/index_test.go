//go:build windows

package driveindex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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
