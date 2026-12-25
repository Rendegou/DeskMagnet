package nativeui

import (
	_ "embed"
	"fmt"
	"log"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/inter-latin.woff2
var interLatinWOFF2 []byte

//go:embed assets/deskmagnet-sans-ui.woff2
var deskMagnetSansUIWOFF2 []byte

const (
	EmbeddedLatinFontFamily = "Inter"
	EmbeddedCJKFontFamily   = "DeskMagnet Sans"
	PrimaryFontStack        = `"Inter", "DeskMagnet Sans", "Microsoft YaHei UI", sans-serif`
)

var (
	registerFontsOnce sync.Once
	registerFontsErr  error
)

// RegisterEmbeddedFonts unpacks DeskMagnet's embedded WOFF2 fonts in memory via
// Windows DirectWrite (IDWriteFactory5::UnpackFontFile) and registers them with
// mygo/ui so every machine gets identical Inter + DeskMagnet Sans typography.
func RegisterEmbeddedFonts() error {
	registerFontsOnce.Do(func() {
		fonts := []struct {
			family string
			data   []byte
		}{
			{family: EmbeddedLatinFontFamily, data: interLatinWOFF2},
			{family: EmbeddedCJKFontFamily, data: deskMagnetSansUIWOFF2},
		}
		for _, f := range fonts {
			unpacked, err := unpackFontContainer(f.data)
			if err != nil {
				registerFontsErr = fmt.Errorf("unpack %s: %w", f.family, err)
				log.Printf("nativeui: embedded font %q skipped (%v), falling back to system fonts", f.family, err)
				continue
			}
			if err := ui.RegisterFont(unpacked, f.family); err != nil {
				registerFontsErr = fmt.Errorf("register %s: %w", f.family, err)
				log.Printf("nativeui: register font %q failed (%v)", f.family, err)
			}
		}
	})
	return registerFontsErr
}
