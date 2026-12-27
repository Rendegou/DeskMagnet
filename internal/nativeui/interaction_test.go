package nativeui

import (
	"context"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

type interactionBackend struct {
	*stubBackend
	launched, icons, stopped chan string
	replies                  chan chan driveindex.DriveSearchResponse
}

func (b *interactionBackend) LaunchItem(id string) error { b.launched <- id; return nil }
func (b *interactionBackend) SearchDrives(q string, limit int, kind string, canceled func() bool) driveindex.DriveSearchResponse {
	response := make(chan driveindex.DriveSearchResponse, 1)
	b.replies <- response
	return <-response
}
func (b *interactionBackend) GetIconPNG(ctx context.Context, path, ver, style, theme string) ([]byte, error) {
	b.icons <- path
	<-ctx.Done()
	b.stopped <- path
	return nil, ctx.Err()
}
func TestSearchRowsAndShortcutBoundaries(t *testing.T) {
	b := &interactionBackend{stubBackend: newStubBackend(), launched: make(chan string, 4)}
	b.drives = nil
	b.cfg.AutoCheck = false
	b.snap.Items = nil
	for i := range 10 {
		id := fmt.Sprintf("Report%02d", i)
		b.snap.Items = append(b.snap.Items, desktop.DesktopItem{ID: id, Name: id, Path: "T:/docs/" + id, Kind: desktop.KindApp})
	}
	b.eng.Rebuild(b.snap)
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	c.query.Set("report")
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	awaitDesktopFrame(t, c, tt)
	if !tt.HasText("T:/docs/Report00") || tt.HasText("T:/docs/Report07") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if c.selectedIdx.Peek() != 1 {
		t.Fatal("expected one row step", c.selectedIdx.Peek())
	}
	tt.Key(ui.Alt, ui.KeyRight)
	tt.Frame()
	if c.page.Peek() != 1 || !tt.HasText("T:/docs/Report09") {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Cmd, ui.Key4)
	tt.Key(ui.Cmd, ui.Key3)
	select {
	case id := <-b.launched:
		if id != "Report09" {
			t.Fatal(id)
		}
	case <-time.After(time.Second):
		t.Fatal("shortcut not fired")
	}
}
func TestDriveMergePreservesSelectionAndDropsLateResults(t *testing.T) {
	b := &interactionBackend{stubBackend: newStubBackend(), replies: make(chan chan driveindex.DriveSearchResponse, 2)}
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	request := func(q string) chan driveindex.DriveSearchResponse {
		c.query.Set(q)
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		select {
		case reply := <-b.replies:
			return reply
		case <-time.After(time.Second):
			t.Fatal("missing disk search")
			return nil
		}
	}
	first := request("isaac")
	second := request("chrome")
	first <- driveindex.DriveSearchResponse{Items: []driveindex.DriveSearchItem{{ID: "disk:old", Name: "old.exe", Path: "T:/old.exe", Ext: "EXE", Score: 9000}}}
	second <- driveindex.DriveSearchResponse{Items: []driveindex.DriveSearchItem{{ID: "disk:new", Name: "chrome.exe", Path: "T:/chrome.exe", Ext: "EXE", Score: 9000}}}
	deadline := time.Now().Add(time.Second)
	for c.drivePending.Peek() && time.Now().Before(deadline) {
		tt.Frame()
	}
	if r := c.results.Peek(); len(r) != 2 || r[0].ID != "disk:new" || c.selectedDesktopID() != "app2" {
		t.Fatal(r, c.selectedIdx.Peek())
	}
}
func TestIconCacheDedupAndCancel(t *testing.T) {
	b := &interactionBackend{stubBackend: newStubBackend(), icons: make(chan string, 8), stopped: make(chan string, 8)}
	ic := NewIconCache(b, nil)
	for _, path := range []string{"a", "a", "a", "b", "c", "d"} {
		ic.Get(path, 0, "native", "dark")
	}
	seen := map[string]bool{}
	for range 2 {
		select {
		case path := <-b.icons:
			if seen[path] {
				t.Fatal("duplicate", path)
			}
			seen[path] = true
		case <-time.After(time.Second):
			t.Fatal("missing worker")
		}
	}
	ic.Clear()
	for range 2 {
		select {
		case path := <-b.stopped:
			delete(seen, path)
		case <-time.After(time.Second):
			t.Fatal("uncancelled worker")
		}
	}
	if len(seen) != 0 || len(b.icons) > 0 {
		t.Fatal("stale work")
	}
}

func TestDriveRefinementKeepsFrame(t *testing.T) {
	b := &interactionBackend{stubBackend: newStubBackend(), replies: make(chan chan driveindex.DriveSearchResponse, 2), launched: make(chan string, 1)}
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	for i, q := range []string{"zzx", "zzxy"} {
		c.query.Set(q)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		var reply chan driveindex.DriveSearchResponse
		select {
		case reply = <-b.replies:
		case <-time.After(time.Second):
			t.Fatal("query timeout")
		}
		if i == 1 {
			if !c.holding || !tt.HasText("zzx.exe") {
				t.Fatal("lost old frame", tt.Texts())
			}
			if _, ok := c.selectedItem(); ok {
				t.Fatal("stale selection")
			}
		}
		reply <- driveindex.DriveSearchResponse{Items: []driveindex.DriveSearchItem{{ID: "disk:" + q, Name: q + ".exe", Ext: "EXE", Path: "T:/" + q + ".exe"}}}
		end := time.Now().Add(time.Second)
		for c.drivePending.Peek() && time.Now().Before(end) {
			tt.Frame()
		}
		tt.Frame()
		if c.holding || !tt.HasText(q+".exe") {
			t.Fatal(tt.Texts())
		}
	}
}
