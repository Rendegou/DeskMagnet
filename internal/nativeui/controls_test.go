package nativeui

import (
	"bytes"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestWorkspaceRetired(t *testing.T) {
	b := newStubBackend()
	b.drives = nil
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	for _, q := range []string{"", "@", "dev"} {
		c.query.Set(q)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if tt.HasText("工作空间") || tt.HasText("收藏目录") || tt.HasText("设置别名") {
			t.Fatal(tt.Texts())
		}
		if _, ok := c.specialResults("@"); ok {
			t.Fatal("@ intercepted")
		}
	}
}

func TestNativeControls(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		c := NewController(newStubBackend())
		state := ui.NewSignal(false)
		tt := ui.NewTester(func() { c.buildToggleSwitch(state.Get, state.Set) }, 40, 24)
		tt.SetScale(scale)
		tt.Frame()
		for _, x := range []float32{4, 36} {
			p := ui.Point{X: x, Y: 12}
			tt.PressButton(p, 0, 1)
			tt.ReleaseButton(p, 0)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			if state.Peek() != (x == 4) {
				t.Fatal(scale, x)
			}
			img := tt.Image()
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			center := 12
			if state.Peek() {
				center = 28
			}
			for _, y := range []int{6, 12, 18} {
				px := img.RGBAAt(w*center/40, h*y/24)
				if px.R < 220 || px.G < 220 || px.B < 220 {
					t.Fatal(scale, x, y, px)
				}
			}
		}
		rec := ui.NewTester(c.hotkeyField, 210, 42)
		rec.SetScale(scale)
		rec.Frame()
		before := c.shortcutSig.Peek()
		p := ui.Point{X: 80, Y: 14}
		rec.PressButton(p, 0, 1)
		rec.ReleaseButton(p, 0)
		rec.Frame()
		if !c.recordingHotkey.Peek() {
			t.Fatal("recording", scale)
		}
		rec.Key(0, ui.KeyEscape)
		rec.Frame()
		if c.recordingHotkey.Peek() || before != c.shortcutSig.Peek() {
			t.Fatal("cancel", scale)
		}
	}
}
func TestSearchEntryFrames(t *testing.T) {
	b := newStubBackend()
	b.drives = nil
	c := NewController(b)
	c.query.Set("chrome")
	c.listMode.Set(true)
	c.results.Set(nil)
	tt := ui.NewTester(c.buildSearchRows, 600, 364)
	tt.Frame()
	c.results.Set(b.Search("all", "all", "chrome").Items)
	sample := func(d time.Duration) []byte { tt.Advance(d); tt.Frame(); return bytes.Clone(tt.Image().Pix) }
	tt.Frame()
	a := sample(10 * time.Millisecond)
	b1 := sample(50 * time.Millisecond)
	z := sample(200 * time.Millisecond)
	if bytes.Equal(a, b1) || bytes.Equal(b1, z) || !bytes.Equal(z, sample(time.Second)) {
		t.Fatal("expected changing entrance and stable final frame", tt.Texts())
	}
}

func BenchmarkInboxRead(b *testing.B) {
	backend := newStubBackend()
	for i := range 1000 {
		item := backend.snap.Items[0]
		item.IsNew = i%10 == 0
		backend.snap.Items = append(backend.snap.Items, item)
	}
	c := NewController(backend)
	b.Run("rebuild", func(b *testing.B) {
		for b.Loop() {
			if len(inboxItemsFrom(backend.snap)) < 100 {
				b.Fatal()
			}
		}
	})
	b.Run("snapshot", func(b *testing.B) {
		for b.Loop() {
			if len(c.newItemsPeek()) < 100 {
				b.Fatal()
			}
		}
	})
}
func TestSearchPageBoundary(t *testing.T) {
	b := newStubBackend()
	b.drives = nil
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("DeskMagnet") {
		t.Fatal(tt.Texts())
	}
	for _, q := range []string{"chr", "chrome", ""} {
		seq := c.pageSlideSeq.Peek()
		c.query.Set(q)
		tt.Frame()
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
		awaitDesktopFrame(t, c, tt)
		if c.listMode.Peek() != (q != "") || c.pageSlideSeq.Peek() != seq {
			t.Fatal(q)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if !tt.HasText("Google Chrome") {
			t.Fatal(tt.Texts())
		}
	}
}
