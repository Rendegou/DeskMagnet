package nativeui

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/search"
	"github.com/egoist/mygo/ui"
)

type typingBackend struct {
	*stubBackend
	canceled chan func() bool
	reads    chan string
}

func (b *typingBackend) SearchDrives(q string, limit int, kind string, canceled func() bool) driveindex.DriveSearchResponse {
	if b.canceled != nil {
		b.canceled <- canceled
	}
	r := driveindex.DriveSearchResponse{Total: limit, Items: make([]driveindex.DriveSearchItem, limit)}
	for i := range r.Items {
		name := fmt.Sprintf("%s-%03d.exe", q, i)
		path := "T:/apps/" + name
		r.Items[i] = driveindex.DriveSearchItem{ID: "disk:" + path, Path: path, Name: name, Ext: "EXE", Score: limit - i}
	}
	return r
}

func (b *typingBackend) GetIconPNG(_ context.Context, path, ver, style, theme string) ([]byte, error) {
	if b.reads != nil && strings.HasPrefix(path, "T:/apps/") {
		b.reads <- path
	}
	return nil, nil
}

func TestTypingCancelsWorkAndDefersDiskIcons(t *testing.T) {
	b := &typingBackend{stubBackend: newStubBackend(), canceled: make(chan func() bool, 4), reads: make(chan string, 64)}
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	request := func(q string) func() bool {
		t.Helper()
		c.query.Set(q)
		tt.Frame()
		tt.Advance(12 * time.Millisecond)
		tt.Frame()
		end := time.Now().Add(time.Second)
		for c.drivePending.Peek() && time.Now().Before(end) {
			tt.Frame()
		}
		tt.Frame()
		if !tt.HasText(q+"-000.exe") || len(c.results.Peek()) != DriveResultLimit || c.refineCancel == nil || c.searchIconsReady.Peek() {
			t.Fatal("missing fast frame", q, tt.Texts())
		}
		select {
		case stale := <-b.canceled:
			return stale
		default:
			t.Fatal("missing query")
			return nil
		}
	}
	first := request("zz")
	last := request("zzz")
	if !first() || last() {
		t.Fatal("wrong cancellation generation")
	}
	if len(b.reads) != 0 {
		t.Fatal("disk icon started during typing")
	}
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	select {
	case p := <-b.reads:
		if !strings.Contains(p, "zzz-") {
			t.Fatal("stale icon", p)
		}
	case <-time.After(time.Second):
		t.Fatal("no visible icon after idle")
	}
	c.query.Set("")
	tt.Frame()
	if !last() || c.refineCancel != nil || c.listMode.Peek() {
		t.Fatal("clear did not stop previous search")
	}
	hide := request("zzzz")
	c.OnVisibility(false)
	tt.Frame()
	if !hide() || c.refineCancel != nil || c.iconDelayCancel != nil {
		t.Fatal("hidden panel still processing")
	}
}

func TestIdleDedupRespectsSelectionAndNewInput(t *testing.T) {
	b := newStubBackend()
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	items := slices.Clone(c.results.Peek())
	if len(items) < 2 {
		t.Fatal("fixture needs two desktop results")
	}
	resp := driveindex.DriveSearchResponse{Items: []driveindex.DriveSearchItem{{Name: "tool.lnk"}}}
	for _, mode := range []string{"cancel", "keyboard", "apply"} {
		c.kbdNav.Set(false)
		c.selectedIdx.Set(0)
		c.results.Set(items)
		arrived := make(chan struct{}, 1)
		c.refineWhenIdle(c.searchSeq.Load(), resp, func(driveindex.DriveSearchResponse) []search.SearchResult {
			arrived <- struct{}{}
			return items[:1]
		})
		if mode == "cancel" {
			c.cancelSearch()
		}
		if mode == "keyboard" {
			c.kbdNav.Set(true)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		if mode != "apply" {
			if len(arrived) != 0 || len(c.results.Peek()) != len(items) {
				t.Fatal(mode)
			}
			continue
		}
		end := time.Now().Add(time.Second)
		for len(c.results.Peek()) > 1 && time.Now().Before(end) {
			tt.Frame()
		}
		if len(c.results.Peek()) != 1 || c.selectedDesktopID() != items[0].ID {
			t.Fatal("did not preserve selection")
		}
	}
}

// Measures native controller, merge and tester layout work, without physical
// GPU presentation, filesystem reads or the simulated UI clock's debounce.
func TestTypingFramesProfile(t *testing.T) {
	if os.Getenv("DESK_PROFILE_FRAMES") != "1" {
		t.Skip("opt in with DESK_PROFILE_FRAMES=1")
	}
	b := &typingBackend{stubBackend: newStubBackend()}
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	tt.Advance(time.Second)
	var samples []time.Duration
	for i := range 60 {
		q := fmt.Sprintf("zz%d", i)
		start := time.Now()
		c.query.Set(q)
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		for c.drivePending.Peek() && time.Since(start) < time.Second {
			tt.Frame()
		}
		tt.Frame()
		samples = append(samples, time.Since(start))
		if !tt.HasText(q + "-000.exe") {
			t.Fatal("lost input", i)
		}
	}
	slices.Sort(samples)
	t.Logf("60 changes x 200 items, P50 %v P95 %v max %v", samples[29], samples[56], samples[59])
}
