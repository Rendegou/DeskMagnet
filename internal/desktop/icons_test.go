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
	t.Logf("Baked 128x128 3D die-cut magnet sticker in avg %v (%d bytes)", avg, len(out))

	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode baked png: %v", err)
	}
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Fatalf("unexpected baked bounds: %v", img.Bounds())
	}
}
