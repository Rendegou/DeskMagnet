package nativeui

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Motion presets mirror the original WebView2 CSS curves (--spring-open,
// --spring-rail, --spring-snappy, --spring-pop) and interaction durations.
var (
	easeSpringOpen   = ui.CubicBezier(0.22, 1.12, 0.36, 1)
	easeSpringRail   = ui.CubicBezier(0.22, 1.10, 0.36, 1)
	easeSpringSnappy = ui.CubicBezier(0.32, 0.72, 0, 1)
	easeSpringPop    = ui.CubicBezier(0.34, 1.38, 0.64, 1)

	AnimSnap        = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
	AnimFast        = ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut}
	AnimGlide       = ui.Animation{Duration: 240 * time.Millisecond, Ease: easeSpringOpen}
	AnimTileFlip    = ui.Animation{Duration: 185 * time.Millisecond, Ease: easeSpringOpen}
	AnimPageSlide   = ui.Animation{Duration: 300 * time.Millisecond, Ease: easeSpringOpen}
	AnimKubai       = ui.Animation{Duration: 320 * time.Millisecond, Ease: easeSpringPop}
	AnimPop         = ui.Animation{Duration: 260 * time.Millisecond, Ease: easeSpringPop}
	AnimPopSlow     = ui.Animation{Duration: 340 * time.Millisecond, Ease: easeSpringPop}
	AnimIslandOpen  = ui.Animation{Duration: 165 * time.Millisecond, Ease: easeSpringOpen}
	AnimIslandClose = ui.Animation{Duration: 125 * time.Millisecond, Ease: easeSpringSnappy}
	AnimRail        = ui.Animation{Duration: 420 * time.Millisecond, Ease: easeSpringRail}
	AnimSeg         = ui.Animation{Duration: 360 * time.Millisecond, Ease: easeSpringOpen}
	AnimHeader      = ui.Animation{Duration: 280 * time.Millisecond, Ease: easeSpringOpen}
	AnimHeaderFast  = ui.Animation{Duration: 240 * time.Millisecond, Ease: easeSpringOpen}
	AnimRailPage    = ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1.1, 0.36, 1)}
	AnimRailFLIP    = ui.Animation{Duration: 400 * time.Millisecond, Ease: easeSpringOpen}
	AnimCreatorOpen = ui.Animation{Duration: 380 * time.Millisecond, Ease: easeSpringOpen}
	AnimCreatorOut  = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(0.4, 0, 0.2, 1)}
	AnimTagFly      = ui.Animation{Duration: 620 * time.Millisecond, Ease: ui.CubicBezier(0.22, 0.85, 0.25, 1)}
	AnimTagLand     = ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1.25, 0.36, 1)}
	AnimRipple      = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.CubicBezier(0.16, 0.8, 0.24, 1)}
	AnimGhostShift  = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.CubicBezier(0.16, 0.86, 0.22, 1)}
	AnimGhostSettle = ui.Animation{Duration: 480 * time.Millisecond, Ease: ui.CubicBezier(0.16, 1.12, 0.26, 1)}
	AnimToast       = ui.Animation{Duration: 320 * time.Millisecond, Ease: easeSpringOpen}
	AnimTooltip     = ui.Animation{Duration: 260 * time.Millisecond, Ease: easeSpringOpen}
	AnimMenu        = ui.Animation{Duration: 220 * time.Millisecond, Ease: easeSpringOpen}
	AnimSwitch      = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	AnimColor       = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}

	staggerStep = 5 * time.Millisecond
	staggerMax  = 60 * time.Millisecond
)

// Strict 2px & sqrt(2) geometric spacing tokens matching DeskMagnet's design system.
const (
	R2   float32 = 1.4142
	R2x2 float32 = 2.8284
	R2x3 float32 = 4.2426

	U2   float32 = 2
	U4   float32 = 4
	U6   float32 = 6
	U8   float32 = 8
	U10  float32 = 10
	U12  float32 = 12
	U14  float32 = 14
	U16  float32 = 16
	U18  float32 = 18
	U20  float32 = 20
	U22  float32 = 22
	U24  float32 = 24
	U26  float32 = 26
	U28  float32 = 28
	U30  float32 = 30
	U32  float32 = 32
	U34  float32 = 34
	U36  float32 = 36
	U40  float32 = 40
	U44  float32 = 44
	U48  float32 = 48
	U56  float32 = 56
	U64  float32 = 64
	U76  float32 = 76
	U120 float32 = 120
	U236 float32 = 236

	// Typography scale tokens from AGENTS.md (11 / 13 / 14 / 15px, body line-height 1.55).
	FsCaption float32 = 11
	FsUI      float32 = 13
	FsBody    float32 = 14
	FsTitle   float32 = 15
	LhBody    float32 = 1.55

	PillRadius float32 = 999
)

// Matte architectural neutral Light/Dark colors (zero neon glow, crisp contrast).
var (
	ColIslandBg      = s.LightDark(s.Hex("#F6F7F9"), s.Hex("#1A1C20"))
	ColIslandBorder  = s.LightDark(s.RGBA(29, 33, 41, 0.10), s.RGBA(255, 255, 255, 0.10))
	ColRailBg        = s.LightDark(s.Hex("#EEF0F4"), s.Hex("#131518"))
	ColRailDivider   = s.LightDark(s.RGBA(29, 33, 41, 0.08), s.RGBA(255, 255, 255, 0.07))
	ColRailActiveBg  = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#2A2E36"))
	ColSurfaceElev   = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#25282E"))
	ColSurfaceSubtle = s.LightDark(s.RGBA(29, 33, 41, 0.035), s.RGBA(255, 255, 255, 0.045))
	ColSurfaceHover  = s.LightDark(s.RGBA(29, 33, 41, 0.055), s.RGBA(255, 255, 255, 0.075))
	ColSurfaceActive = s.LightDark(s.RGBA(29, 33, 41, 0.10), s.RGBA(255, 255, 255, 0.13))
	ColInputBg       = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#22252B"))
	ColInputBorder   = s.LightDark(s.RGBA(29, 33, 41, 0.11), s.RGBA(255, 255, 255, 0.11))
	ColSelectRing    = s.LightDark(s.RGBA(29, 33, 41, 0.22), s.RGBA(255, 255, 255, 0.26))
	ColTextPrimary   = s.LightDark(s.Hex("#1D2129"), s.Hex("#F1F3F6"))
	ColTextSecondary = s.LightDark(s.Hex("#5B6370"), s.Hex("#9CA3AF"))
	ColTextMuted     = s.LightDark(s.Hex("#8A93A2"), s.Hex("#6B7280"))
	ColAccentSolid   = s.LightDark(s.Hex("#1D2129"), s.Hex("#F1F3F6"))
	ColAccentFg      = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#131518"))
	ColBadgeNewBg    = s.Hex("#EF6461")
	ColBadgeNewSoft  = s.LightDark(s.RGBA(239, 100, 97, 0.12), s.RGBA(239, 100, 97, 0.22))
	ColBadgeNewText  = s.LightDark(s.Hex("#C83E3B"), s.Hex("#FCA5A5"))
	ColBadgePinBg    = s.Hex("#3B82F6")
	ColSuccessFg     = s.LightDark(s.Hex("#059669"), s.Hex("#34D399"))
	ColDangerFg      = s.LightDark(s.Hex("#DC2626"), s.Hex("#F87171"))
	ColDangerBg      = s.LightDark(s.RGBA(220, 38, 38, 0.08), s.RGBA(248, 113, 113, 0.14))
	ColMarkBg        = s.LightDark(s.RGBA(59, 130, 246, 0.16), s.RGBA(96, 165, 250, 0.24))
	ColMarkFg        = s.LightDark(s.Hex("#1D4ED8"), s.Hex("#93C5FD"))
	ColToastBg       = s.LightDark(s.Hex("#1D2129"), s.Hex("#25282E"))
	ColToastFg       = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#F1F3F6"))
	ColTooltipBg     = s.LightDark(s.Hex("#1D2129"), s.Hex("#F1F3F6"))
	ColTooltipFg     = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#131518"))
	ColSuccessBg     = s.LightDark(s.RGBA(16, 185, 129, 0.14), s.RGBA(52, 211, 153, 0.20))
	ColBevelHexLight = "#CDD4DF"
	ColBevelHexDark  = "#2B303A"
	ColRailShadow    = s.LightDark(s.RGBA(18, 22, 30, 0.08), s.RGBA(0, 0, 0, 0.36))
	ColElevShadow    = s.LightDark(s.RGBA(18, 22, 30, 0.10), s.RGBA(0, 0, 0, 0.36))
	ColPopoverBg     = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#22252C"))
	ColPopoverBorder = s.LightDark(s.RGBA(29, 33, 41, 0.12), s.RGBA(255, 255, 255, 0.12))
	ColPopoverShadow = s.LightDark(s.RGBA(18, 22, 30, 0.16), s.RGBA(0, 0, 0, 0.52))
	ColSubtagBg      = s.LightDark(s.RGBA(29, 33, 41, 0.06), s.RGBA(255, 255, 255, 0.08))
	ColBackdrop      = s.LightDark(s.RGBA(18, 22, 30, 0.28), s.RGBA(0, 0, 0, 0.54))
	ColHandlePill    = s.LightDark(s.RGBA(107, 114, 128, 0.32), s.RGBA(156, 163, 175, 0.32))
	ColHandleHover   = s.LightDark(s.RGBA(29, 33, 41, 0.72), s.RGBA(241, 243, 246, 0.78))
	ColDotInactive   = s.LightDark(s.RGBA(29, 33, 41, 0.20), s.RGBA(255, 255, 255, 0.22))
	ColDotHover      = s.LightDark(s.RGBA(29, 33, 41, 0.44), s.RGBA(255, 255, 255, 0.48))
)

// PaletteSwatch is one of DeskMagnet's 12 calibrated matte folder sticker colors.
type PaletteSwatch struct {
	Key   string
	ZhKey string
	Color string
	Dark  string
}

var FolderPalette = []PaletteSwatch{
	{Key: "coral", ZhKey: "珊瑚红", Color: "#EF6461", Dark: "#C84340"},
	{Key: "terracotta", ZhKey: "赤陶橙", Color: "#E07A5F", Dark: "#BA5A41"},
	{Key: "amber", ZhKey: "琥珀金", Color: "#F59E0B", Dark: "#D97706"},
	{Key: "sage", ZhKey: "鼠尾草", Color: "#52B788", Dark: "#3B946B"},
	{Key: "emerald", ZhKey: "翡翠绿", Color: "#10B981", Dark: "#059669"},
	{Key: "sky", ZhKey: "天青蓝", Color: "#0EA5E9", Dark: "#0284C7"},
	{Key: "blue", ZhKey: "晴空蓝", Color: "#3B82F6", Dark: "#2563EB"},
	{Key: "indigo", ZhKey: "靛蓝", Color: "#6366F1", Dark: "#4F46E5"},
	{Key: "violet", ZhKey: "紫罗兰", Color: "#8B5CF6", Dark: "#7C3AED"},
	{Key: "rose", ZhKey: "蔷薇粉", Color: "#EC4899", Dark: "#DB2777"},
	{Key: "sand", ZhKey: "暖沙棕", Color: "#C2A878", Dark: "#9E8457"},
	{Key: "slate", ZhKey: "石板灰", Color: "#64748B", Dark: "#475569"},
}

var CustomizerEmojis = []string{
	"⭐", "💼", "🎓", "⚙️", "🗑️",
	"📚", "🚀", "🎮", "🔥", "💎",
	"📁", "🎨", "📊", "📝", "✨",
}

// MatteHexFromHue converts a hue (0-360) into DeskMagnet's calibrated matte hex (S=64%, L=54%).
func MatteHexFromHue(hue float64) string {
	hue = math.Mod(math.Mod(hue, 360)+360, 360)
	const sat, light = 0.64, 0.54
	c := (1 - math.Abs(2*light-1)) * sat
	x := c * (1 - math.Abs(math.Mod(hue/60, 2)-1))
	m := light - c/2
	var r, g, b float64
	switch {
	case hue < 60:
		r, g = c, x
	case hue < 120:
		r, g = x, c
	case hue < 180:
		g, b = c, x
	case hue < 240:
		g, b = x, c
	case hue < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	return fmt.Sprintf("#%02X%02X%02X",
		uint8(math.Round((r+m)*255)),
		uint8(math.Round((g+m)*255)),
		uint8(math.Round((b+m)*255)),
	)
}

// DarkenHex produces a deeper matte shade for folder back-tabs.
func DarkenHex(hexStr string) string {
	c := ParseHexColor(hexStr, s.Hex("#3B82F6"))
	return fmt.Sprintf("#%02X%02X%02X",
		uint8(float64(c.R)*0.80),
		uint8(float64(c.G)*0.80),
		uint8(float64(c.B)*0.80),
	)
}

// HueFromHex returns the hue (0-360) of a #RRGGBB string, defaulting to 210.
func HueFromHex(hexStr string) float64 {
	c := ParseHexColor(hexStr, s.Hex("#3B82F6"))
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	mx := max(r, max(g, b))
	mn := min(r, min(g, b))
	d := mx - mn
	if d == 0 {
		return 210
	}
	var h float64
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return math.Round(math.Mod(h*60+360, 360))
}

// ParseHexColor parses "#RRGGBB" safely with fallback.
func ParseHexColor(hexStr string, fallback s.Color) s.Color {
	h := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(h) != 6 {
		return fallback
	}
	var r, g, b uint8
	if _, err := fmt.Sscanf(h, "%02x%02x%02x", &r, &g, &b); err != nil {
		return fallback
	}
	return s.RGB(r, g, b)
}

// LookupPaletteColor resolves a palette key or raw #RRGGBB into (color, dark).
func LookupPaletteColor(keyOrHex string) (string, string) {
	k := strings.TrimSpace(keyOrHex)
	if strings.HasPrefix(k, "#") && len(k) == 7 {
		return strings.ToUpper(k), DarkenHex(k)
	}
	for _, sw := range FolderPalette {
		if sw.Key == k {
			return sw.Color, sw.Dark
		}
	}
	return "#3B82F6", "#2563EB"
}
