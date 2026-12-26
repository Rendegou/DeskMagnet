//go:build windows

package driveindex

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckpointsAndTypedLimit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "T.idx")
	entries := []rawEntry{{name: "Before.pdf"}, {name: "Extra_Component.exe"}, {name: "Extra_Component.appref-ms"}, {name: "ComponentFolder", isDir: true}}
	for i := 0; i < 500; i++ {
		entries = append(entries, rawEntry{name: fmt.Sprintf("Component%04d.txt", i)})
	}
	build := func(version int64) {
		if _, e := writeIndexFile(p, []string{"T:\\work"}, entries, version); e != nil {
			t.Fatal(e)
		}
	}
	open := func() *mappedIndex {
		i, e := openMappedIndex(p)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(i.Close)
		return i
	}
	build(1)
	idx := open()
	idx.recordRemove("T:\\work\\BEFORE.pdf")
	idx.recordAdd("T:\\work\\新文件.pdf", false)
	idx.recordAdd("T:\\work\\Component_new.exe", false)
	idx.Close()
	idx = open()
	m := &Manager{fixedInfo: []FixedDriveInfo{{Letter: "T"}}, drives: map[string]*driveWorker{"T": {enabled: true, idx: idx}}}
	for kind, want := range map[string]int{"app": 3, "folder": 1, "file": 500, "": 504} {
		r := m.Search("component", 200, false, kind)
		if r.Total != want || len(r.Items) != min(want, 200) {
			t.Fatalf("%s got %d/%d", kind, r.Total, len(r.Items))
		}
		for _, it := range r.Items {
			if !matchesKind(kind, []byte(it.Name), it.IsDir) {
				t.Fatal(it)
			}
		}
	}
	for q, want := range map[string]int{"T: component ext:exe": 2, "D: component ext:exe": 0, "component ext:appref-ms": 1, "ext:pdf": 1, "T:": 0} {
		if r := m.Search(q, 200, false); r.Total != want {
			t.Fatalf("%s total=%d want=%d", q, r.Total, want)
		}
	}
	if r := m.Search("pdf", 5, false); r.Total != 1 || len(r.Items) != 1 || r.Items[0].Name != "新文件.pdf" {
		t.Fatal(r)
	}
	idx.recordAdd("T:\\work\\Before.pdf", false)
	idx.Close()
	idx = open()
	if items, n := idx.search([][]byte{[]byte("before")}, 5); n != 1 || len(items) != 1 {
		t.Fatal(items, n)
	}
	idx.Close()
	cp, e := os.ReadFile(p + ".delta")
	if e != nil {
		t.Fatal(e)
	}
	build(2)
	if e = os.WriteFile(p+".delta", cp, 0600); e != nil {
		t.Fatal(e)
	}
	idx = open()
	if len(idx.added) != 0 {
		t.Fatal("stale checkpoint applied")
	}
	idx.Close()
	if e = os.WriteFile(p+".delta", []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	if i, e := openMappedIndex(p); e == nil {
		i.Close()
		t.Fatal("damaged checkpoint accepted")
	}
}
