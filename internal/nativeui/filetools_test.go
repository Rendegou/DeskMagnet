package nativeui

import (
	"context"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTitleDragRegion(t *testing.T) {
	for _, w := range []int{520, 700, 900} {
		c := NewController(newStubBackend())
		tt := ui.NewTester(c.buildDesktopTopBar, float32(w), 64)
		tt.SetScale(2)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		c.searchInput.Focus()
		for _, q := range []string{"", "Chrome"} {
			c.query.Set(q)
			tt.Frame()
			for x := float32(1); x < 96; x++ {
				if !tt.DragRegionAt(ui.Point{X: x, Y: 18}) {
					t.Fatalf("width %d query %s gap %f", w, q, x)
				}
			}
			if tt.DragRegionAt(ui.Point{X: 130, Y: 18}) {
				t.Fatal("input drags window")
			}
			if r, ok := tt.Find("文件夹"); !ok || r.X+r.W > float32(w) {
				t.Fatalf("width %d buttons clipped %+v", w, r)
			}
		}
	}
}
func TestShelfDropPreview(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "例.txt")
	if err := os.WriteFile(p, []byte(strings.Repeat("a", 9000)), 0600); err != nil {
		t.Fatal(err)
	}
	c := NewController(newStubBackend())
	tt := ui.NewTester(c.buildShelf, 620, 490)
	tt.Frame()
	if !tt.DropFiles(ui.Point{X: 200, Y: 100}, p, strings.ToUpper(p), "relative") {
		t.Fatal("drop")
	}
	tt.Frame()
	if len(c.tools.paths.Peek()) != 1 {
		t.Fatal(c.tools.paths.Peek())
	}
	d := c.dragFiles(c.tools.paths.Peek())
	files, e := d.Files()
	if e != nil || len(files) != 1 || files[0] != p {
		t.Fatal(files, e)
	}
	if e := tt.Click("清空"); e != nil {
		t.Fatal(e)
	}
	if len(c.tools.paths.Peek()) != 0 {
		t.Fatal("clear")
	}
	ctx := context.Background()
	if v := readPreview(ctx, p); len(v.body) != 8195 {
		t.Fatal(len(v.body))
	}
	if v := readPreview(ctx, dir); v.body != "例.txt" {
		t.Fatal(v)
	}
	if v := readPreview(ctx, p+"missing"); v.info == "" {
		t.Fatal(v)
	}
	c.startPreview(p)
	c.closeTools()
	tt.Frame()
	if c.tools.preview.Peek() != nil {
		t.Fatal("stale preview")
	}
}
