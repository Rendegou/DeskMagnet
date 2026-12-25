package nativeui

import (
	"encoding/binary"
	"runtime"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestEmbeddedWOFF2UnpackAndRegister(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DirectWrite WOFF2 unpacking is Windows-only")
	}

	cases := []struct {
		name string
		data []byte
	}{
		{EmbeddedLatinFontFamily, interLatinWOFF2},
		{EmbeddedCJKFontFamily, deskMagnetSansUIWOFF2},
	}

	for _, tc := range cases {
		t0 := time.Now()
		raw, err := unpackFontContainer(tc.data)
		dur := time.Since(t0)
		if err != nil {
			t.Fatalf("unpackFontContainer(%s) failed: %v", tc.name, err)
		}
		if len(raw) < 12 {
			t.Fatalf("unpacked %s too short: %d bytes", tc.name, len(raw))
		}
		tag := binary.BigEndian.Uint32(raw[:4])
		validSFNT := tag == 0x00010000 || tag == 0x4F54544F || tag == 0x74727565 || tag == 0x74746366
		if !validSFNT {
			t.Fatalf("unpacked %s has unexpected SFNT header %#08x", tc.name, tag)
		}
		t.Logf("Unpacked %s: %d KB woff2 -> %d KB sfnt (tag=%#08x) in %v",
			tc.name, len(tc.data)/1024, len(raw)/1024, tag, dur)
	}

	t0 := time.Now()
	if err := RegisterEmbeddedFonts(); err != nil {
		t.Fatalf("RegisterEmbeddedFonts failed: %v", err)
	}
	t.Logf("RegisterEmbeddedFonts completed in %v", time.Since(t0))

	families := ui.FontFamilies()
	var foundInter, foundCJK bool
	for _, f := range families {
		if f.Registered && strings.EqualFold(f.Name, EmbeddedLatinFontFamily) {
			foundInter = true
		}
		if f.Registered && strings.EqualFold(f.Name, EmbeddedCJKFontFamily) {
			foundCJK = true
		}
	}
	if !foundInter {
		t.Fatalf("expected %q to appear as a registered font family", EmbeddedLatinFontFamily)
	}
	if !foundCJK {
		t.Fatalf("expected %q to appear as a registered font family", EmbeddedCJKFontFamily)
	}

	// Verify mixed CJK + Latin variable weights (400/500/600/700) and tabular-nums layout cleanly.
	tt := ui.NewTester(func() {
		ui.Current().Root().Style(s.Font(PrimaryFontStack), s.FontFeatures("tnum"))
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("DeskMagnet 12345 全部桌面").Style(s.FontSize(FsUI), s.FontWeight(s.Regular))
			ui.Text("DeskMagnet 12345 偏好设置").Style(s.FontSize(FsUI), s.FontWeight(s.Medium))
			ui.Text("DeskMagnet 12345 高频目录").Style(s.FontSize(FsTitle), s.FontWeight(s.Semibold))
			ui.Text("v1.1.5 0123456789").Style(s.FontSize(26), s.FontWeight(s.Bold))
		})
	}, 400, 200)
	tt.Frame()
	if !tt.HasText("DeskMagnet 12345 全部桌面") || !tt.HasText("v1.1.5 0123456789") {
		t.Fatal("expected embedded font text nodes to render cleanly")
	}
}
