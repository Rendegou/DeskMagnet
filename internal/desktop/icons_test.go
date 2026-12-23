package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"
)

func TestBakeMagnetStickerSpeedAndValidity(t *testing.T) {
	// Create a 96x96 test icon with a centered colored square on transparent background
	src := image.NewNRGBA(image.Rect(0, 0, 96, 96))
	for y := 16; y < 80; y++ {
		for x := 16; x < 80; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 59, G: 130, B: 246, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatalf("encode src: %v", err)
	}

	start := time.Now()
	const runs = 20
	var out []byte
	var err error
	for range runs {
		out, err = BakeMagnetStickerPNG(buf.Bytes(), true)
		if err != nil {
			t.Fatalf("BakeMagnetStickerPNG: %v", err)
		}
	}
	avg := time.Since(start) / runs
	t.Logf("Baked 256x256 3D die-cut magnet sticker in avg %v (%d bytes)", avg, len(out))

	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode baked png: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("unexpected baked bounds: %v", img.Bounds())
	}
}

func TestStripWindowsBoxedSmallIconFrame(t *testing.T) {
	// Simulate a 256x256 Windows Explorer hollow frame with a 48x48 icon centered inside
	src := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	frame := color.NRGBA{R: 200, G: 200, B: 200, A: 255}
	for i := range 256 {
		src.SetNRGBA(i, 0, frame)
		src.SetNRGBA(i, 255, frame)
		src.SetNRGBA(0, i, frame)
		src.SetNRGBA(255, i, frame)
	}
	for y := 104; y < 152; y++ {
		for x := 104; x < 152; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 240, G: 180, B: 180, A: 255})
		}
	}

	got := stripWindowsSmallIconFrame(src)
	if got.Bounds().Dx() >= 100 || got.Bounds().Dx() < 48 {
		t.Fatalf("expected stripped inner icon around 52x52, got %v", got.Bounds())
	}
}
