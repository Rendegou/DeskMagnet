package nativeui

import (
	"deskmagnet/internal/desktop"
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestDirectoryFilterIsolation(t *testing.T) {
	c := &Controller{}
	a := &DirViewState{}
	a.Listing.Entries = []desktop.DirectoryEntry{{Name: "a中文.PDF"}, {Name: "B.doc"}}
	b := &DirViewState{}
	b.Listing.Entries = []desktop.DirectoryEntry{{Name: "C.pdf"}}
	for _, v := range []struct {
		dv    *DirViewState
		q     string
		n     int
		first string
	}{{nil, "a", 0, ""}, {a, " ", 2, "a中文.PDF"}, {a, " 中文.pDf ", 1, "a中文.PDF"}, {a, "pdf", 1, "a中文.PDF"}, {b, "pdf", 1, "C.pdf"}, {a, "z", 0, ""}, {a, "z", 0, ""}, {a, "DOC", 1, "B.doc"}} {
		r := c.filteredDirEntries(v.dv, v.q)
		if len(r) != v.n || v.n > 0 && r[0].Name != v.first {
			t.Fatalf("%q: %v", v.q, r)
		}
	}
	if n := testing.AllocsPerRun(100, func() { c.filteredDirEntries(a, "doc") }); n != 0 {
		t.Fatalf("cached filter: %v allocs", n)
	}
}
func TestFolderTabWithoutQuery(t *testing.T) {
	c := NewController(newStubBackend())
	c.typeTab.Set(ResultTypeFolder)
	c.refreshResults()
	if r := c.results.Peek(); len(r) != 1 || r[0].ID != "f1" {
		t.Fatalf("folders: %v", r)
	}
}
func BenchmarkDirectoryNavigation(b *testing.B) {
	s := newStubBackend()
	s.cfg.AutoCheck = false
	c := NewController(s)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Advance(time.Second)
	tt.Frame()
	dv := &DirViewState{Path: "T:/work", Name: "work"}
	for i := 0; i < 1000; i++ {
		dv.Listing.Entries = append(dv.Listing.Entries, desktop.DirectoryEntry{Name: fmt.Sprintf("Component_%04d.pdf", i), Path: fmt.Sprintf("T:/work/%04d", i), Ext: "PDF"})
	}
	c.dirView.Set(dv)
	c.dirFilter.Set("component")
	c.kbdNav.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	b.ReportAllocs()
	for b.Loop() {
		c.moveSelection(1)
		tt.Frame()
	}
}
