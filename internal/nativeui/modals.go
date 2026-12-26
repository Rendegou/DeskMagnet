package nativeui

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
)

func (c *Controller) nextTagPaletteIndex() int {
	used := map[string]bool{}
	for _, tg := range c.tags.Peek() {
		used[strings.ToUpper(tg.Color)] = true
	}
	for i, sw := range FolderPalette {
		if !used[strings.ToUpper(sw.Color)] {
			return i
		}
	}
	return len(c.tags.Peek()) % len(FolderPalette)
}

func (c *Controller) openTagCreator() {
	c.tagCreatorName.Set("")
	c.tagCreatorSwatch.Set(c.nextTagPaletteIndex())
	c.tagCreatorOpen.Set(true)
}

func (c *Controller) closeTagCreator() {
	if c.tagCreatorOpen.Peek() {
		c.tagCreatorOpen.Set(false)
	}
}

func (c *Controller) shakeCreator() {
	if c.shakeAnim == nil {
		return
	}
	c.shakeAnim.Jump(0)
	c.shakeAnim.Play([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 40 * time.Millisecond, Value: 4, Ease: ui.CubicBezier(0.36, 0.07, 0.19, 0.97)},
		{At: 95 * time.Millisecond, Value: -4, Ease: ui.Linear},
		{At: 150 * time.Millisecond, Value: 2, Ease: ui.Linear},
		{At: 200 * time.Millisecond, Value: -2, Ease: ui.Linear},
		{At: 240 * time.Millisecond, Value: 0, Ease: ui.EaseOut},
	})
	if c.tagCreatorInput.Valid() {
		c.tagCreatorInput.Focus()
	}
}

func (c *Controller) cycleCreatorSwatch() {
	idx := (c.tagCreatorSwatch.Peek() + 1) % len(FolderPalette)
	c.tagCreatorSwatch.Set(idx)
	if c.swatchBounce != nil {
		c.swatchBounce.Jump(0.72)
		c.swatchBounce.Play([]ui.Keyframe{
			{At: 0, Value: 0.72},
			{At: 196 * time.Millisecond, Value: 1.3, Ease: ui.CubicBezier(0.34, 1.56, 0.64, 1)},
			{At: 280 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
		})
	}
}

func (c *Controller) submitTagCreator() {
	runes := []rune(strings.TrimSpace(c.tagCreatorName.Peek()))
	if len(runes) > 8 {
		runes = runes[:8]
	}
	name := string(runes)
	if name == "" {
		c.shakeCreator()
		return
	}
	curTags := c.tags.Peek()
	for _, existing := range curTags {
		if strings.EqualFold(existing.Name, name) || strings.EqualFold(c.tagLabelPeek(existing), name) {
			c.closeTagCreator()
			c.category.Set(existing.ID)
			c.page.Set(0)
			c.selectedIdx.Set(0)
			c.refreshResults()
			c.showToast(c.tPeek("标签已存在") + " · " + c.tagLabelPeek(existing))
			return
		}
	}
	sw := FolderPalette[c.tagCreatorSwatch.Peek()%len(FolderPalette)]
	newTag := config.DesktopTag{
		ID:       fmt.Sprintf("tag_%d", time.Now().UnixMilli()),
		Name:     name,
		ColorKey: sw.Key,
		Color:    sw.Color,
		Dark:     sw.Dark,
	}
	sx, sy := float32(120), float32(120)
	if c.tagCreatorDotEl.Valid() {
		b := c.tagCreatorDotEl.LayoutBounds()
		sx, sy = b.X+b.W/2, b.Y+b.H/2
	}
	next := append(slices.Clone(curTags), newTag)
	c.persistTags(next)
	c.tagCreatorOpen.Set(false)
	c.tagAddVisible.Set(false)
	seq := c.tagLandSeq.Add(1)
	c.tagFly.Set(TagFlyState{
		Visible:  true,
		Phase:    "wait",
		TagID:    newTag.ID,
		Label:    name,
		ColorHex: sw.Color,
		StartX:   sx,
		StartY:   sy,
		ID:       seq,
	})
	c.after(160*time.Millisecond, func() {
		f := c.tagFly.Peek()
		if f.Visible && f.ID == seq && f.Phase == "wait" {
			c.finishTagFly(seq, newTag.ID, name, sw.Color)
		}
	})
}

// buildTagCreatorOverlay renders the anchored new-tag floating card below the
// "+" button (main.ts .tag-creator) with outside-click dismissal.
func (c *Controller) buildTagCreatorOverlay() {
	ui.Show(c.tagCreatorOpen, func() {
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0),
			s.Right(0),
			s.Bottom(0),
			s.Left(0),
			s.Background(s.Transparent),
		).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				c.closeTagCreator()
			}
		})
		c.buildTagCreatorCard()
	})
}

func (c *Controller) buildTagCreatorCard() {
	const cardW float32 = 340

	leftFn := func() s.Length {
		winW := float32(912)
		if c.rootEl.Valid() {
			if b := c.rootEl.LayoutBounds(); b.W > 100 {
				winW = b.W
			}
		}
		w := min(cardW, winW-16)
		if c.tagAddEl.Valid() {
			ab := c.tagAddEl.LayoutBounds()
			if ab.W > 0 {
				l := ab.X
				if c.tagStripEl.Valid() {
					sb := c.tagStripEl.LayoutBounds()
					if sb.W > 0 {
						if minL := sb.X + sb.W - w; l < minL {
							l = minL
						}
					}
				}
				if l > winW-w-8 {
					l = winW - w - 8
				}
				if l < 8 {
					l = 8
				}
				return s.Px(l)
			}
		}
		l := 100.0
		if c.railExpanded.Peek() {
			l = 260
		}
		if l > float64(winW)-float64(w)-8 {
			l = float64(winW - w - 8)
		}
		return s.Px(float32(l))
	}
	topFn := func() s.Length {
		if c.tagAddEl.Valid() {
			if ab := c.tagAddEl.LayoutBounds(); ab.W > 0 {
				return s.Px(ab.Y + ab.H + 10)
			}
		}
		return s.Px(96)
	}

	ui.Column().Style(
		s.Position(s.Absolute),
		s.Left(leftFn),
		s.Top(topFn),
		s.Width(func() s.Length {
			winW := float32(912)
			if c.rootEl.Valid() {
				if b := c.rootEl.LayoutBounds(); b.W > 100 {
					winW = b.W
				}
			}
			return s.Px(min(cardW, winW-16))
		}),
		s.Padding(U12, U14),
		s.Gap(U10),
		s.Radius(U18),
		s.Background(ColSurfaceElev),
		s.BorderWidth(2),
		s.BorderColor(ColIslandBorder),
		s.Shadow(
			s.BoxShadow{Y: 22, Blur: 46, Color: s.RGBA(18, 22, 30, 0.36)},
			s.BoxShadow{Y: 6, Blur: 16, Color: s.RGBA(18, 22, 30, 0.18)},
		),
		s.Origin(0.5, 0),
		ui.Animate(&ui.Transition{
			Animation:    AnimCreatorOpen,
			Opacity:      true,
			Pose:         true,
			ExitDuration: 200 * time.Millisecond,
			ExitEase:     ui.CubicBezier(0.4, 0, 0.2, 1),
			ExitDelay:    -1,
		}),
		s.Enter(s.Opacity(0), s.Y(-10), s.Scale(0.94)),
		s.Exit(s.Opacity(0), s.Y(-8), s.Scale(0.94)),
		ui.LivePose(ui.AnimatedPose{X: c.shakeAnim}),
	).Children(func() {
		// Kicker + Esc chip
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return c.t("新建标签") }).Style(
				s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextMuted), s.LetterSpacing(1.2),
			)
			ui.Box().Style(
				s.Height(U22),
				s.Padding(0, U8),
				s.Radius(PillRadius),
				s.Background(ColSurfaceHover),
				s.BorderWidth(1),
				s.BorderColor(ColRailDivider),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(ColSurfaceActive)),
				ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
			).OnClick(func() { c.closeTagCreator() }).Children(func() {
				ui.Text("Esc").Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextMuted))
			})
		})

		// Color dot + input + Add
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U8)).Children(func() {
			dot := ui.Box().Style(
				s.Size(U12),
				s.Radius(PillRadius),
				s.NoShrink(true),
				s.Background(func() s.Color {
					sw := FolderPalette[c.tagCreatorSwatch.Get()%len(FolderPalette)]
					return ParseHexColor(sw.Color, s.Hex("#3B82F6"))
				}),
				s.Shadow(s.BoxShadow{Blur: 0, Spread: 3, Color: func() s.Color {
					sw := FolderPalette[c.tagCreatorSwatch.Get()%len(FolderPalette)]
					return ParseHexColor(sw.Color, s.Hex("#3B82F6")).Alpha(0.22)
				}()}),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Scale(1.28)),
				s.Pressed(s.Scale(0.9)),
				ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true}),
				ui.LivePose(ui.AnimatedPose{Scale: c.swatchBounce}),
			).OnClick(c.cycleCreatorSwatch)
			c.tagCreatorDotEl = dot

			inp := ui.TextInput(c.tagCreatorName).
				Placeholder(func() string { return c.t("给标签起个名字…") }).
				MaxLength(8).
				OnSubmit(c.submitTagCreator).
				Style(
					s.Grow(1),
					s.Height(U30),
					s.Padding(0, U10),
					s.Radius(PillRadius),
					s.Background(ColRailBg),
					s.BorderWidth(2),
					s.BorderColor(ColInputBorder),
					s.FontSize(FsUI),
					s.Focused(s.BorderColor(ColTextMuted)),
				)
			inp.Focus()
			c.tagCreatorInput = inp

			ui.Box().Style(
				s.Height(U28),
				s.Padding(0, U12),
				s.Radius(PillRadius),
				s.Background(ColAccentSolid),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Y(-1)),
				s.Pressed(s.Scale(0.94)),
				ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true}),
			).OnClick(c.submitTagCreator).Children(func() {
				ui.Text(func() string { return c.t("添加") }).Style(
					s.FontSize(FsUI), s.FontWeight(s.Semibold), s.TextColor(ColAccentFg), s.NoWrap(true),
				)
			})
		})

		// 12-color .creator-chip row (20px, white rim, dark base shadow)
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Padding(U2, U2, 0, U2)).Children(func() {
			for i, sw := range FolderPalette {
				idx := i
				swatch := sw
				isActive := func() bool { return c.tagCreatorSwatch.Get() == idx }
				chipColor := ParseHexColor(swatch.Color, s.Hex("#3B82F6"))
				chipDark := ParseHexColor(swatch.Dark, s.Hex("#2563EB"))
				ui.Box().Style(
					s.Size(U20),
					s.Radius(PillRadius),
					s.Background(chipColor),
					s.BorderWidth(2),
					s.BorderColor(s.RGBA(255, 255, 255, 0.72)),
					s.Shadow(
						s.BoxShadow{Y: U2, Blur: 0, Color: chipDark},
						s.BoxShadow{Y: U4, Blur: 6, Color: s.RGBA(0, 0, 0, 0.24)},
					),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Y(-U2), s.Scale(1.14)),
					s.Pressed(s.Scale(0.95)),
					s.When(isActive,
						s.Scale(1.16),
						s.Shadow(
							s.BoxShadow{Y: U2, Blur: 0, Color: chipDark},
							s.BoxShadow{Blur: 0, Spread: 2, Color: ColSurfaceElev},
							s.BoxShadow{Blur: 0, Spread: 3.5, Color: ColTextPrimary},
						),
					),
					ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true, Shadow: true}),
				).OnClick(func() {
					c.tagCreatorSwatch.Set(idx)
				})
			}
		})
	})
}

// measureTagFly runs after every frame: once the new tag pill has been laid
// out (invisible while flying), it fixes the flight target and starts the
// 620ms five-keyframe arc.
func (c *Controller) measureTagFly() {
	f := c.tagFly.Peek()
	if !f.Visible || f.Phase != "wait" {
		return
	}
	el, ok := c.tagPillEls[f.TagID]
	if !ok || !el.Valid() {
		return
	}
	b := el.LayoutBounds()
	if b.W <= 0 || b.H <= 0 {
		return
	}
	f.Phase = "fly"
	f.EndX = b.X
	f.EndY = b.Y
	f.FlyW = b.W
	f.FlyH = b.H
	c.tagFly.Set(f)
	id := f.ID
	c.after(AnimTagFly.Duration, func() {
		c.finishTagFly(id, f.TagID, f.Label, f.ColorHex)
	})
}

func (c *Controller) finishTagFly(id uint64, tid, label, color string) {
	f := c.tagFly.Peek()
	if !f.Visible || f.ID != id {
		return
	}
	c.tagFly.Set(TagFlyState{})
	c.tagAddVisible.Set(true)
	var slot ui.Rect
	if el, ok := c.tagPillEls[tid]; ok && el.Valid() {
		if b := el.LayoutBounds(); b.W > 0 {
			slot = b
		}
	}
	seq := c.tagLandSeq.Add(1)
	if slot.W > 0 {
		c.triggerTagLandAndRipple(tid, slot, color, seq, true)
	}
	c.category.Set(tid)
	c.page.Set(0)
	c.selectedIdx.Set(0)
	c.kbdNav.Set(false)
	c.refreshResults()
	c.showToast(c.tPeek("已新建标签") + " · " + label)
}

// buildTagFlyOverlay renders the flying chip through its 5-frame arc.
func (c *Controller) buildTagFlyOverlay() {
	ui.Show(func() bool {
		f := c.tagFly.Get()
		return f.Visible && f.Phase == "fly"
	}, func() {
		f := c.tagFly.Peek()
		if f.FlyW <= 0 || f.FlyH <= 0 {
			return
		}
		startLeft := f.StartX - f.FlyW/2
		startTop := f.StartY - f.FlyH/2
		dx := f.EndX - startLeft
		dy := f.EndY - startTop
		const dur = 620 * time.Millisecond
		arc := ui.CubicBezier(0.22, 0.85, 0.25, 1)
		mk := func(frames ...ui.Keyframe) *ui.Animated {
			return ui.Keyframes(frames, ui.KeyframeOptions{NonMotion: false})
		}
		x := mk(
			ui.Keyframe{At: 0, Value: startLeft},
			ui.Keyframe{At: dur * 16 / 100, Value: startLeft + dx*0.12, Ease: arc},
			ui.Keyframe{At: dur * 56 / 100, Value: startLeft + dx*0.62, Ease: arc},
			ui.Keyframe{At: dur * 84 / 100, Value: startLeft + dx, Ease: arc},
			ui.Keyframe{At: dur, Value: startLeft + dx, Ease: arc},
		)
		y := mk(
			ui.Keyframe{At: 0, Value: startTop},
			ui.Keyframe{At: dur * 16 / 100, Value: startTop + dy*0.12 - 8, Ease: arc},
			ui.Keyframe{At: dur * 56 / 100, Value: startTop + dy*0.62 - 18, Ease: arc},
			ui.Keyframe{At: dur * 84 / 100, Value: startTop + dy + 2, Ease: arc},
			ui.Keyframe{At: dur, Value: startTop + dy, Ease: arc},
		)
		sc := mk(
			ui.Keyframe{At: 0, Value: 0.65},
			ui.Keyframe{At: dur * 16 / 100, Value: 1.03, Ease: arc},
			ui.Keyframe{At: dur * 56 / 100, Value: 1.08, Ease: arc},
			ui.Keyframe{At: dur * 84 / 100, Value: 0.96, Ease: arc},
			ui.Keyframe{At: dur, Value: 1, Ease: arc},
		)
		rot := mk(
			ui.Keyframe{At: 0, Value: -6},
			ui.Keyframe{At: dur * 16 / 100, Value: -3, Ease: arc},
			ui.Keyframe{At: dur * 56 / 100, Value: -2, Ease: arc},
			ui.Keyframe{At: dur * 84 / 100, Value: 1.2, Ease: arc},
			ui.Keyframe{At: dur, Value: 0, Ease: arc},
		)
		op := mk(
			ui.Keyframe{At: 0, Value: 0},
			ui.Keyframe{At: dur * 16 / 100, Value: 1, Ease: ui.EaseOut},
			ui.Keyframe{At: dur, Value: 1, Ease: ui.Linear},
		)
		color := ParseHexColor(f.ColorHex, s.Hex("#A78BFA"))
		ui.Row().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Top(0),
			s.Width(f.FlyW),
			s.Height(f.FlyH),
			s.Padding(0, U10),
			s.Gap(U6),
			s.Radius(PillRadius),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Background(ColSurfaceElev),
			s.BorderWidth(1),
			s.BorderColor(color),
			s.Shadow(
				s.BoxShadow{Y: U10, Blur: U26, Color: s.RGBA(0, 0, 0, 0.34)},
				s.BoxShadow{Blur: U18, Color: color.Alpha(0.36)},
			),
			ui.LivePose(ui.AnimatedPose{X: x, Y: y, Scale: sc, Rotate: rot}),
			ui.LiveOpacity(op),
		).Children(func() {
			ui.Box().Style(s.Size(U6), s.Radius(PillRadius), s.Background(color), s.NoShrink(true))
			ui.Text(f.Label).Style(
				s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary), s.NoWrap(true),
			)
		})
	})
}

// buildTagSparksOverlay renders the 8 radial sparks when a brand-new tag lands.
func (c *Controller) buildTagSparksOverlay() {
	ui.Show(func() bool { return c.tagSparks.Get().Visible }, func() {
		b := c.tagSparks.Peek()
		if b.Visible == false {
			return
		}
		base := ParseHexColor(b.ColorHex, s.Hex("#A78BFA"))
		white := s.Hex("#FFFFFF")
		const sparkEase = 0.16
		_ = sparkEase
		ease := ui.CubicBezier(0.16, 0.8, 0.3, 1)
		for i := 0; i < 8; i++ {
			seed := int(b.Seed) + i*37
			angle := float32(i)*math.Pi/4 + float32(float64(seed%7)-3)*0.1
			dist := float32(24 + (seed*5)%23)
			dirX := float32(math.Cos(float64(angle))) * dist
			dirY := float32(math.Sin(float64(angle)))*dist - 6
			size := float32(3) + float32((seed*3)%4)*0.8
			dur := 460*time.Millisecond + time.Duration((seed*7)%180)*time.Millisecond
			delay := time.Duration((seed*11)%40) * time.Millisecond
			col := base
			if i%2 == 1 {
				col = white
			}
			cx := b.CX - size/2
			cy := b.CY - size/2
			x := ui.Keyframes([]ui.Keyframe{
				{At: 0, Value: cx + dirX*0.0},
				{At: dur * 60 / 100, Value: cx + dirX*0.72, Ease: ease},
				{At: dur, Value: cx + dirX, Ease: ease},
			}, ui.KeyframeOptions{Delay: delay})
			y := ui.Keyframes([]ui.Keyframe{
				{At: 0, Value: cy},
				{At: dur * 60 / 100, Value: cy + dirY*0.72, Ease: ease},
				{At: dur, Value: cy + dirY, Ease: ease},
			}, ui.KeyframeOptions{Delay: delay})
			sc := ui.Keyframes([]ui.Keyframe{
				{At: 0, Value: 1},
				{At: dur * 60 / 100, Value: 0.7, Ease: ui.EaseOut},
				{At: dur, Value: 0.1, Ease: ease},
			}, ui.KeyframeOptions{Delay: delay})
			op := ui.Keyframes([]ui.Keyframe{
				{At: 0, Value: 1},
				{At: dur * 60 / 100, Value: 0.9, Ease: ui.EaseOut},
				{At: dur, Value: 0, Ease: ease},
			}, ui.KeyframeOptions{Delay: delay, NonMotion: true})
			ui.Box().PassThrough(true).Style(
				s.Position(s.Absolute),
				s.Left(0),
				s.Top(0),
				s.Size(size),
				s.Radius(PillRadius),
				s.Background(col),
				s.Shadow(s.BoxShadow{Blur: 8, Color: col.Alpha(0.85)}),
				ui.LivePose(ui.AnimatedPose{X: x, Y: y, Scale: sc}),
				ui.LiveOpacity(op),
			)
		}
	})
}

// buildFolderCustomizerOverlay shows the sticker customizer anchored to the
// right of the rail (main.ts .customizer-pop): top 48, left railW + 16.
func (c *Controller) buildFolderCustomizerOverlay() {
	ui.DynamicOn(c.editingFolderID.Get, func(folderID string) {
		if folderID == "" {
			return
		}
		var folder *desktop.FolderEntry
		for i := range c.snapshot.Peek().Folders {
			f := &c.snapshot.Peek().Folders[i]
			if f.ID == folderID {
				copyF := *f
				folder = &copyF
				break
			}
		}
		if folder == nil {
			return
		}
		c.buildFolderCustomizerCard(folderID, *folder)
	})
}

func (c *Controller) buildFolderCustomizerCard(folderID string, folder desktop.FolderEntry) {
	badgeSig := ui.NewSignal(folder.Badge)
	colorKeySig := ui.NewSignal(folder.ColorKey)
	colorHexSig := ui.NewSignal(folder.Color)
	hueSig := ui.NewSignal(HueFromHex(folder.Color))
	hoverName := ui.NewSignal("")
	pinnedSig := ui.NewSignal(folder.Pinned)

	applyStyle := func(badge, colorVal string) {
		go func() { _ = c.backend.SetFolderStyle(folderID, badge, colorVal) }()
	}
	commitBadge := func(withToast bool) {
		val := strings.TrimSpace(badgeSig.Peek())
		applyStyle(val, "__keep__")
		if withToast {
			suffix := val
			if suffix == "" {
				suffix = c.tPeek("默认")
			}
			c.showToast(c.tPeek("贴纸印章已更新") + " · " + suffix)
		}
	}
	var hueCancel func()
	scheduleHue := func(hex string) {
		cancelTimer(&hueCancel)
		hueCancel = c.after(60*time.Millisecond, func() {
			hueCancel = nil
			applyStyle("__keep__", hex)
		})
	}
	colorLabel := func() string {
		if hn := hoverName.Get(); hn != "" {
			return hn
		}
		ak := colorKeySig.Get()
		ah := colorHexSig.Get()
		for _, sw := range FolderPalette {
			if sw.Key == ak || strings.EqualFold(sw.Color, ah) {
				return c.t(sw.ZhKey)
			}
		}
		return strings.ToUpper(ah)
	}

	ui.Column().Style(
		s.Position(s.Absolute),
		s.Top(U8+U48),
		s.Left(func() s.Length {
			railW := U76
			if c.railExpanded.Get() {
				railW = U236
			}
			return s.Px(U8 + railW + U16)
		}),
		s.Width(296),
		s.Padding(U14),
		s.Gap(U10),
		s.Radius(U20),
		s.Background(ColSurfaceElev),
		s.BorderWidth(2),
		s.BorderColor(ColIslandBorder),
		s.Shadow(
			s.BoxShadow{Y: 28, Blur: 64, Color: ColPopoverShadow},
			s.BoxShadow{Y: 8, Blur: 24, Color: ColPopoverShadow},
		),
		ui.Animate(&ui.Transition{
			Animation:    AnimHeaderFast,
			Opacity:      true,
			Pose:         true,
			ExitDuration: 140 * time.Millisecond,
			ExitEase:     ui.EaseOut,
			ExitDelay:    -1,
		}),
		s.Enter(s.Opacity(0), s.Y(-U6)),
		s.Exit(s.Opacity(0)),
	).Children(func() {
		// Head: title + close button
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U8)).Children(func() {
			ui.Text(func() string { return c.t("自定义贴纸") + " · " + folder.Name }).Style(
				s.Grow(1), s.FontSize(FsUI), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary), s.SingleLine(true),
			)
			ui.Box().Style(
				s.Size(U24),
				s.Radius(PillRadius),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Background(s.Transparent),
				s.Hover(s.Background(ColSurfaceHover)),
				s.Pressed(s.Scale(0.92)),
				ui.Animate(&ui.Transition{Animation: AnimPop, Colors: true, Pose: true}),
			).OnClick(func() { c.editingFolderID.Set("") }).Children(func() {
				ui.Icon(IconX).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary))
			})
		})

		// Preview + badge input (max 2 chars)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U8)).Children(func() {
			ui.Box().Style(s.Size(U36), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Image(func() ui.ImageSource {
					col := colorHexSig.Get()
					return FolderMagnetSVG(col, DarkenHex(col), folder.Stamp, badgeSig.Get(), c.isDark())
				}).Style(s.Size(34))
			})
			ui.TextInput(badgeSig).
				Placeholder(func() string { return c.t("输入 1~2 字简称") }).
				MaxLength(2).
				OnSubmit(func() { commitBadge(true) }).
				OnFocus(func(in bool) {
					if !in {
						commitBadge(false)
					}
				}).
				Style(
					s.Grow(1),
					s.Height(U34),
					s.Padding(0, U10),
					s.Radius(U12),
					s.Background(ColRailBg),
					s.BorderWidth(2),
					s.BorderColor(ColInputBorder),
					s.FontSize(FsUI),
					s.Focused(s.BorderColor(ColTextMuted)),
				)
		})

		// Emoji presets (5 columns, active gets accent solid)
		ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(5, s.Fr(1))), s.Gap(U6)).Children(func() {
			for _, emo := range CustomizerEmojis {
				em := emo
				isActive := func() bool { return badgeSig.Get() == em }
				ui.Box().Style(
					s.Height(U30),
					s.Radius(U10),
					s.Background(func() s.Color {
						if isActive() {
							return ColAccentSolid
						}
						return ColRailBg
					}),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Scale(1.12)),
					s.Pressed(s.Scale(0.94)),
					ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true, Colors: true}),
				).OnClick(func() {
					badgeSig.Set(em)
					applyStyle(em, "__keep__")
					c.showToast(c.tPeek("贴纸已设为") + " " + em)
				}).Children(func() {
					ui.Text(em).Style(s.FontSize(FsBody))
				})
			}
		})

		// Enamel palette + matte hue slider
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return c.t("冰箱贴色盘") }).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextSecondary))
			ui.Text(colorLabel).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary))
		})
		c.buildEnamelSwatchGrid(colorKeySig, colorHexSig, hoverName, U24, func(sw PaletteSwatch) {
			colorKeySig.Set(sw.Key)
			colorHexSig.Set(sw.Color)
			hueSig.Set(HueFromHex(sw.Color))
			applyStyle("__keep__", sw.Key)
			c.showToast(c.tPeek("磁贴配色") + " · " + c.tPeek(sw.ZhKey))
		})
		c.buildMatteHueSlider(hueSig, colorHexSig, 268, func(_ float64, hex string) {
			colorKeySig.Set("")
			hoverName.Set(hex)
			scheduleHue(hex)
		})

		// Footer: pin toggle + reset
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			c.presetPill(func() string {
				if pinnedSig.Get() {
					return c.t("已置顶前排")
				}
				return c.t("置顶到前排")
			}, pinnedSig.Get, func() {
				go func() {
					pinned, err := c.backend.TogglePin(folderID)
					c.Post(func() {
						if err != nil {
							return
						}
						pinnedSig.Set(pinned)
						if pinned {
							c.showToast(c.tPeek("已置顶") + " · " + folder.Name)
						} else {
							c.showToast(c.tPeek("已取消置顶") + " · " + folder.Name)
						}
					})
				}()
			})
			c.presetPill(func() string { return c.t("恢复默认") }, func() bool { return false }, func() {
				badgeSig.Set("")
				colorKeySig.Set("")
				applyStyle("__reset__", "__reset__")
				c.showToast(c.tPeek("已恢复默认文件夹贴纸"))
			})
		})
	})
}

// presetPill renders a main-style `.preset-pill` chip: 24px tall, pill radius,
// rail-bg resting and accent-solid when active, lifting 2px on hover.
func (c *Controller) presetPill(label func() string, active func() bool, onClick func()) ui.Element {
	return ui.Box().Style(
		s.Height(U24),
		s.Padding(0, U10),
		s.Radius(PillRadius),
		s.Background(func() s.Color {
			if active() {
				return ColAccentSolid
			}
			return ColRailBg
		}),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Y(-2)),
		s.Pressed(s.Scale(0.95)),
		ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true, Colors: true}),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(
			s.FontSize(12),
			s.FontWeight(s.Semibold),
			s.NoWrap(true),
			s.TextColor(func() s.Color {
				if active() {
					return ColAccentFg
				}
				return ColTextSecondary
			}),
		)
	})
}

func autoFolderBadge(name string) string {
	r := []rune(strings.TrimSpace(name))
	if len(r) == 0 {
		return ""
	}
	if len(r) > 2 {
		r = r[:2]
	}
	return strings.ToUpper(string(r))
}

// buildFolderRenameDialog replicates the anchored Rename Card with live 3D folder
// magnet preview, instant per-keystroke validation, and "old dir → new name" preview.
func (c *Controller) buildFolderRenameDialog() {
	ui.DialogFor(c.renamingFolder, func(folderPath string, panel ui.Element) {
		cleanPath := strings.TrimRight(folderPath, `\/`)
		origName := filepath.Base(cleanPath)
		parentDir := filepath.Dir(cleanPath)

		colorHex, darkHex, stamp, customBadge := "#3B82F6", "#2563EB", "star", ""
		for _, f := range c.snapshot.Peek().Folders {
			if strings.EqualFold(filepath.Clean(f.Path), filepath.Clean(cleanPath)) {
				if f.Color != "" {
					colorHex = f.Color
				}
				if f.DarkColor != "" {
					darkHex = f.DarkColor
				}
				if f.Stamp != "" {
					stamp = f.Stamp
				}
				customBadge = f.CustomBadge
				break
			}
		}

		draftSig := ui.NewSignal(origName)
		serverErrSig := ui.NewSignal("")

		validateErr := func(err error) string {
			switch {
			case errors.Is(err, desktop.ErrFolderNameEmpty):
				return c.t("名称不能为空")
			case errors.Is(err, desktop.ErrFolderNameTooLong):
				return c.t("名称过长（最多 255 个字符）")
			case errors.Is(err, desktop.ErrFolderNameInvalid):
				return c.t("名称不能包含非法字符")
			case errors.Is(err, desktop.ErrFolderNameTrailing):
				return c.t("名称不能以句点结尾")
			case errors.Is(err, desktop.ErrFolderNameReserved):
				return c.t("这是 Windows 保留设备名")
			case errors.Is(err, desktop.ErrFolderAlreadyExists):
				return c.t("同一位置已存在同名项目")
			default:
				return err.Error()
			}
		}

		liveErr := func() string {
			if se := serverErrSig.Get(); se != "" {
				return se
			}
			raw := draftSig.Get()
			if strings.TrimSpace(raw) == origName {
				return ""
			}
			if _, err := desktop.ValidateFolderName(raw); err != nil {
				return validateErr(err)
			}
			return ""
		}

		canSubmit := func() bool {
			raw := strings.TrimSpace(draftSig.Get())
			if raw == "" || raw == origName {
				return false
			}
			_, err := desktop.ValidateFolderName(raw)
			return err == nil
		}

		ui.Watch(draftSig.Get, func(_, _ string) {
			serverErrSig.Set("")
		})

		submit := func() {
			if !canSubmit() {
				return
			}
			cleaned, err := desktop.ValidateFolderName(draftSig.Peek())
			if err != nil {
				serverErrSig.Set(validateErr(err))
				return
			}
			go func() {
				newPath, rerr := c.backend.RenameFolder(folderPath, cleaned)
				c.Post(func() {
					if rerr != nil {
						serverErrSig.Set(validateErr(rerr))
						return
					}
					c.renamingFolder.Set("")
					c.showToast(fmt.Sprintf("%s · %s → %s", c.tPeek("已重命名"), origName, cleaned))
					if dv := c.dirView.Peek(); dv != nil && strings.EqualFold(dv.Path, filepath.Dir(newPath)) {
						c.openDirectory(dv.Path, dv.Name)
					}
				})
			}()
		}

		panel.Style(
			s.Width(420),
			s.Padding(U18),
			s.Gap(U12),
			s.Radius(U18),
			s.Background(ColPopoverBg),
			s.BorderWidth(1),
			s.BorderColor(ColPopoverBorder),
			s.Shadow(s.BoxShadow{Y: U12, Blur: U32, Color: ColPopoverShadow}),
			ui.Animate(&ui.Transition{Animation: AnimFast}),
			s.Enter(s.Opacity(0), s.Y(-U6), s.Scale(0.95)),
			s.Exit(s.Opacity(0)),
		)

		// Header: colored kicker dot + title + Esc chip
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(U8)).Children(func() {
				ui.Box().Style(
					s.Size(U8),
					s.Radius(PillRadius),
					s.Background(ParseHexColor(colorHex, s.Hex("#3B82F6"))),
				)
				ui.Text(func() string {
					if c.renameFile == folderPath {
						return c.t("重命名文件")
					}
					return c.t("重命名文件夹")
				}).Style(
					s.FontSize(FsTitle), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary),
				)
			})
			ui.Box().Style(
				s.Padding(U2, U8),
				s.Radius(U6),
				s.Background(ColSurfaceSubtle),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(ColSurfaceHover)),
			).OnClick(func() { c.renamingFolder.Set("") }).Children(func() {
				ui.Text("Esc").Style(s.FontSize(FsCaption), s.FontWeight(s.Medium), s.TextColor(ColTextSecondary))
			})
		})

		// Sticker preview + live validated input
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U12)).Children(func() {
			ui.Image(func() ui.ImageSource {
				badge := customBadge
				if badge == "" {
					badge = autoFolderBadge(draftSig.Get())
				}
				return FolderMagnetSVG(colorHex, darkHex, stamp, badge, c.isDark())
			}).Style(s.Size(U48), s.NoShrink(true))

			ui.TextInput(draftSig).
				Placeholder(func() string { return c.t("新名称") }).
				OnSubmit(submit).
				Style(s.Grow(1), s.FontSize(FsUI)).
				Focus()
		})

		// Live "old parent path → new name" preview strip
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(U8, U10),
			s.Gap(U6),
			s.Radius(U10),
			s.Background(ColSurfaceSubtle),
			s.Align(s.Center),
		).Children(func() {
			ui.Text(parentDir+`\`).Style(
				s.FontSize(FsCaption),
				s.TextColor(ColTextMuted),
				s.SingleLine(true),
				s.MaxWidth(210),
			)
			ui.Text("→").Style(s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.NoShrink(true))
			ui.Text(func() string {
				v := strings.TrimSpace(draftSig.Get())
				if v == "" {
					return origName
				}
				return v
			}).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Semibold),
				s.TextColor(ColTextPrimary),
				s.SingleLine(true),
				s.Grow(1),
			)
		})

		// Live validation status / shortcut hint
		ui.Text(func() string {
			if e := liveErr(); e != "" {
				return e
			}
			if strings.TrimSpace(draftSig.Get()) == origName {
				return c.t("名称未修改") + " · " + c.t("按 Enter 确认 · Esc 取消")
			}
			return c.t("将直接修改磁盘上的名称") + " · " + c.t("按 Enter 确认 · Esc 取消")
		}).Style(
			s.FontSize(FsCaption),
			s.TextColor(func() s.Color {
				if liveErr() != "" {
					return ColDangerFg
				}
				return ColTextMuted
			}),
		)

		// Action buttons
		ui.Row().Style(s.Justify(s.End), s.Gap(U8), s.Width(s.Fill)).Children(func() {
			c.pillButton(func() string { return c.t("取消") }, func() { c.renamingFolder.Set("") })
			ui.Box().Style(
				s.Height(U28),
				s.Padding(0, U14),
				s.Radius(PillRadius),
				s.Background(ColAccentSolid),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.When(func() bool { return !canSubmit() }, s.Opacity(0.4)),
				ui.Animate(&ui.Transition{Animation: AnimSnap}),
			).OnClick(submit).Children(func() {
				ui.Text(func() string { return c.t("重命名") }).Style(
					s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColAccentFg), s.NoWrap(true),
				)
			})
		})
	})
}
