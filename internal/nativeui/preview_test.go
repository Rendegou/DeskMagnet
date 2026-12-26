package nativeui

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPreviewDecoders(t *testing.T) {
	dir := t.TempDir()
	check := func(t *testing.T, name string) {
		t.Helper()
		v := readPreview(t.Context(), name)
		if v.bitmap == nil {
			t.Fatal(name, v.info, v.body)
		}
	}
	t.Run("PNG", func(t *testing.T) {
		var b bytes.Buffer
		if e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 32, 32))); e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(dir, "图.png")
		if e := os.WriteFile(path, b.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
		check(t, path)
		if e := os.WriteFile(path, []byte("bad"), 0600); e != nil {
			t.Fatal(e)
		}
		if p := readPreview(t.Context(), path); p.bitmap != nil || p.body == "" {
			t.Fatal(p)
		}
	})
	t.Run("PDF", func(t *testing.T) {
		if _, e := exec.LookPath("pdftoppm.exe"); e != nil {
			t.Skip(e)
		}
		var b bytes.Buffer
		b.WriteString("%PDF-1.4\n")
		xref := "xref\n0 4\n0000000000 65535 f \n"
		for i, s := range []string{"/Type /Catalog /Pages 2 0 R", "/Type /Pages /Kids [3 0 R] /Count 1", "/Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources <<>>"} {
			xref += fmt.Sprintf("%010d 00000 n \n", b.Len())
			fmt.Fprintf(&b, "%d 0 obj\n<< %s >>\nendobj\n", i+1, s)
		}
		fmt.Fprintf(&b, "%strailer\n<< /Root 1 0 R /Size 4 >>\nstartxref\n%d\n%%%%EOF\n", xref, b.Len())
		path := filepath.Join(dir, "first.pdf")
		if e := os.WriteFile(path, b.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
		check(t, path)
	})
	t.Run("MP4", func(t *testing.T) {
		if _, e := exec.LookPath("ffmpeg.exe"); e != nil {
			t.Skip(e)
		}
		path := filepath.Join(dir, "first.mp4")
		if out, e := exec.CommandContext(t.Context(), "ffmpeg.exe", "-v", "error", "-f", "lavfi", "-i", "color=blue:s=64x64:d=0.3", "-c:v", "mpeg4", path).CombinedOutput(); e != nil {
			t.Fatalf("%s %v", out, e)
		}
		check(t, path)
	})
}
func TestFilterForm(t *testing.T) {
	c := NewController(newStubBackend())
	tt := ui.NewTester(c.buildFilters, 600, 490)
	tt.Frame()
	f := c.filters
	f.open.Set(true)
	f.lo.Set("9")
	f.hi.Set("2")
	c.applyFilters(false)
	if f.err.Peek() == "" || !f.open.Peek() {
		t.Fatal("invalid bounds")
	}
	f.lo.Set("0")
	f.re.Set("[")
	c.applyFilters(false)
	if f.err.Peek() == "" || !f.open.Peek() {
		t.Fatal("invalid regex")
	}
	f.re.Set("^abc")
	tt.Frame()
	if e := tt.Click("应用筛选"); e != nil {
		t.Fatal(e)
	}
	if !f.active.Peek() || f.open.Peek() {
		t.Fatal("apply")
	}
	c.applyFilters(true)
	if f.active.Peek() || f.hi.Peek() != "" {
		t.Fatal("reset")
	}
}
