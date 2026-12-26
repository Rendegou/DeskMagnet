package nativeui

import (
	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestGridBoundaries(t *testing.T) {
	for n := 1; n <= 20; n++ {
		for i := 0; i < n; i++ {
			for _, d := range []int{1, -1, 5, -5} {
				to := gridStep(i, n, d)
				if to < 0 || to >= n || gridStep(to, n, -d) != i || ((d == 5 || d == -5) && to%5 != i%5) {
					t.Fatalf("%d/%d + %d = %d", i, n, d, to)
				}
			}
		}
	}
	if gridStep(0, 0, 1) != 0 {
		t.Fatal("empty grid")
	}
	if diskDelay(" 中文 ") != 48*time.Millisecond || diskDelay("😊") != 90*time.Millisecond || diskDelay("abc") != 18*time.Millisecond || diskDelay(" ") != 0 {
		t.Fatal("input delays")
	}
}
func TestReturnToDirectoryRestoresFilterPageAndCursor(t *testing.T) {
	sb := newStubBackend()
	sb.cfg.AutoCheck = false
	c := NewController(sb)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	dv := &DirViewState{Path: "T:/docs", Name: "Docs"}
	for i := 0; i < 54; i++ {
		dv.Listing.Entries = append(dv.Listing.Entries, desktop.DirectoryEntry{Path: fmt.Sprint(i), Name: fmt.Sprintf("合同%d.pdf", i)})
	}
	c.dirView.Set(dv)
	c.dirFilter.Set("合同")
	tt.Frame()
	c.page.Set(2)
	c.selectedIdx.Set(48)
	c.kbdNav.Set(true)
	tt.Frame()
	c.openDirectory("T:/docs/sub", "sub")
	tt.Frame()
	tt.Key(ui.Alt, ui.KeyLeft)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if c.dirView.Peek() != dv || c.dirFilter.Peek() != "合同" || c.page.Peek() != 2 || c.selectedIdx.Peek() != 48 || !c.kbdNav.Peek() {
		t.Fatalf("filter %q page %d selected %d", c.dirFilter.Peek(), c.page.Peek(), c.selectedIdx.Peek())
	}
	c.tagCreatorOpen.Set(true)
	c.moveSelection(5)
	if c.selectedIdx.Peek() != 48 {
		t.Fatal("modal moved underlying selection")
	}
}

type dragBackend struct {
	*stubBackend
	changes chan [2]string
}

func (b *dragBackend) ApplyCategories(changes, expected config.Categories) (config.Categories, error) {
	previous := config.Categories{}
	for id, cat := range changes {
		previous[id] = "daily"
		b.SetItemCategory(id, cat)
	}
	return previous, nil
}
func (b *dragBackend) SetItemCategory(id, cat string) error {
	b.changes <- [2]string{id, cat}
	return nil
}
func TestDragIntoCustomTagAndUndo(t *testing.T) {
	sb := &dragBackend{newStubBackend(), make(chan [2]string, 4)}
	sb.cfg.AutoCheck = false
	sb.cfg.DesktopTags = append(sb.cfg.DesktopTags, config.DesktopTag{ID: "tag_1", Name: "学习", Color: "#4287fe"})
	c := NewController(sb)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	center := func(label string) ui.Point {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatal(label)
		}
		return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	}
	tt.Drag(center("Google Chrome"), center("学习"))
	tt.Frame()
	check := func(want string) {
		t.Helper()
		select {
		case got := <-sb.changes:
			if got != [2]string{"app2", want} {
				t.Fatal(got)
			}
		case <-time.After(time.Second):
			t.Fatal("no assignment", want)
		}
	}
	check("tag_1")
	deadline := time.Now().Add(time.Second)
	for c.undoCategory == nil && time.Now().Before(deadline) {
		tt.Frame()
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	check("daily")
}
