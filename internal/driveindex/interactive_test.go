//go:build windows

package driveindex

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppOffsetsRemainComplete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "T.idx")
	dir := "T:\\docs"
	entries := []rawEntry{{name: "Alpha.EXE", known: true, size: 2}, {name: "测试.lnk", known: true, size: 15}, {name: "fake.exe", isDir: true}}
	for i := range 10000 {
		entries = append(entries, rawEntry{name: fmt.Sprintf("doc%d.txt", i)})
	}
	if _, err := writeIndexFile(path, []string{dir}, entries, 1); err != nil {
		t.Fatal(err)
	}
	idx, err := openMappedIndex(path)
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	query := func(q string, f Filter, want string) {
		t.Helper()
		items, n := idx.searchWithAbort([][]byte{[]byte(q)}, 1, nil, f.Encode("app", "-size"))
		if want == "" {
			if n != 0 {
				t.Fatalf("%s: unexpected %d", q, n)
			}
			return
		}
		if n != 1 || len(items) != 1 || items[0].name != want {
			t.Fatalf("%s: got %v (%d)", q, items, n)
		}
	}
	// Neither filters nor the top-K nor the first search may trim the cache.
	query("alpha", Filter{MinBytes: 10, Fuzzy: true}, "")
	query("cs", Filter{Fuzzy: true}, "测试.lnk")
	query("alpha", Filter{Fuzzy: true}, "Alpha.EXE")
	query("fake", Filter{}, "")
	for i := range idx.appOffsets {
		if idx.appOffsets[i].Load() == nil {
			t.Fatalf("chunk %d missing", i)
		}
	}
	idx.recordRemove(filepath.Join(dir, "Alpha.EXE"))
	idx.recordEntry(filepath.Join(dir, "Alpine.exe"), false, deltaEntry{known: true, size: 99})
	query("al", Filter{Fuzzy: true}, "Alpine.exe")
	items, n := idx.searchWithAbort([][]byte{[]byte("docs"), []byte("alpine")}, 200, nil, "app")
	if n != 1 || items[0].name != "Alpine.exe" {
		t.Fatal(n, items)
	}
}

func TestCanceledScanDoesNotPublishOffsets(t *testing.T) {
	file := filepath.Join(t.TempDir(), "T.idx")
	es := make([]rawEntry, 9000)
	for i := range es {
		es[i].name = "tool.exe"
	}
	if _, err := writeIndexFile(file, []string{"T:\\apps"}, es, 1); err != nil {
		t.Fatal(err)
	}
	idx, err := openMappedIndex(file)
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	calls := 0
	stop := func() bool { calls++; return calls >= 2 }
	idx.scanChunk(0, idx.entryTableOff, uint64(len(idx.view.data)), [][]byte{[]byte("tool")}, 10, nil, nil, nil, stop, "app", "", Filter{})
	if calls < 2 || idx.appOffsets[0].Load() != nil || idx.prefixes[0].Load() != nil {
		t.Fatal("published partial scan")
	}
	m := &Manager{fixedInfo: []FixedDriveInfo{{Letter: "T"}}, drives: map[string]*driveWorker{"T": {idx: idx, enabled: true}}}
	defer m.Close()
	if r := m.SearchInteractive("tool", 20, "app", func() bool { return true }); len(r.Items) > 0 || len(m.searchCache) != 0 {
		t.Fatal("canceled request cached")
	}
	r := m.SearchInteractive("tool", 20, "app", func() bool { return false })
	if r.Total != len(es) || len(r.Items) != 20 || r.Items[0].App != nil {
		t.Fatal("interactive query lost results or did PE lookup", r.Total)
	}
}

func TestRefinementOwnsItsCopy(t *testing.T) {
	p := filepath.Join(t.TempDir(), "absent.exe")
	resp := DriveSearchResponse{Items: []DriveSearchItem{{Name: "absent.exe", Path: p}, {Name: "uninstall.exe", Path: p}}}
	if _, ok := RefineApplications(resp, func() bool { return true }); ok {
		t.Fatal("refined stale request")
	}
	next, ok := RefineApplications(resp, func() bool { return false })
	if !ok || next.Items[0].App == nil || !next.Items[1].Helper || resp.Items[0].App != nil || resp.Items[1].Helper {
		t.Fatal("identity missing or cached response mutated")
	}
}

func TestRefinementFollowsIndexVersion(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "T.idx")
	if _, err := writeIndexFile(file, []string{dir}, []rawEntry{{name: "absent.exe"}}, 1); err != nil {
		t.Fatal(err)
	}
	idx, err := openMappedIndex(file)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{fixedInfo: []FixedDriveInfo{{Letter: "T"}}, drives: map[string]*driveWorker{"T": {idx: idx, enabled: true}}}
	defer m.Close()
	current := func() bool { return false }
	query := func() DriveSearchResponse { return m.SearchInteractive("absent", 200, "app", current) }
	first := query()
	if _, ok := RefineApplications(first, current); !ok || first.Items[0].App != nil {
		t.Fatal("published response mutated")
	}
	second := query()
	if second.Items[0].App == nil {
		t.Fatal("repeat should reuse identities")
	}
	if _, ok := RefineApplications(second, current); ok {
		t.Fatal("repeat scheduled redundant reads")
	}
	m.indexVersion.Add(1)
	if query().Items[0].App != nil {
		t.Fatal("stale identity after index change")
	}
}

func TestNearNameMatchesWordScan(t *testing.T) {
	rng := rand.New(rand.NewSource(17))
	for i := range 20000 {
		word := make([]byte, 4+rng.Intn(61))
		for j := range word {
			word[j] = 'a' + byte(rng.Intn(26))
		}
		name := string(word)
		p := rng.Intn(len(word))
		switch i % 6 {
		case 0:
			name = name[:p] + name[p+1:]
		case 1:
			name = name[:p] + "Q" + name[p:]
		case 2:
			name = name[:p] + "Z" + name[p+1:]
		case 3:
			if p > 0 {
				name = name[:p-1] + name[p:p+1] + name[p-1:p] + name[p+1:]
			}
		case 4:
			name = "invalid" + name
		case 5:
			name = strings.ToUpper(name)
		}
		name = "文件_prefix-" + name + "-suffix"
		want := false
		for _, w := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r < 'a' || r > 'z' }) {
			if nearWord([]byte(w), word) {
				want = true
			}
		}
		if nearName([]byte(name), word) != want {
			t.Fatalf("candidate %q token %q want %v", name, word, want)
		}
	}
	if approximate([]byte("12345678测试.pdf"), []byte("ceshi")) != 230 || approximate([]byte("测试.pdf"), []byte("cs")) != 230 {
		t.Fatal("pinyin lost")
	}
}
