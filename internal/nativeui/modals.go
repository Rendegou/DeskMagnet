package nativeui

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
)

// buildTagCreatorDialog implements the v1.1.4 New Custom Tag floating card with
// live color dot cycling, 12-color 3D enamel swatches, duplicate check & persistence.
func (c *Controller) buildTagCreatorDialog() {
	ui.Dialog(c.tagCreatorOpen, func(panel ui.Element) {
		usedColors := map[string]bool{}
		for _, tg := range c.tags.Peek() {
			usedColors[tg.ColorKey] = true
		}
		initialSwatch := FolderPalette[0]
		for _, sw := range FolderPalette {
			if !usedColors[sw.Key] {
				initialSwatch = sw
				break
			}
		}

		nameSig := ui.NewSignal("")
		swatchSig := ui.NewSignal(initialSwatch)
		swatchKeySig := ui.NewSignal(initialSwatch.Key)
		swatchHexSig := ui.NewSignal(initialSwatch.Color)
		hoverName := ui.NewSignal("")

		submit := func() {
			runes := []rune(strings.TrimSpace(nameSig.Peek()))
			if len(runes) > 8 {
				runes = runes[:8]
			}
			name := string(runes)
			if name == "" {
				return
			}
			curTags := c.tags.Peek()
			for _, existing := range curTags {
				if strings.EqualFold(existing.Name, name) || strings.EqualFold(c.tagLabelPeek(existing), name) {
					c.tagCreatorOpen.Set(false)
					c.category.Set(existing.ID)
					c.page.Set(0)
					c.selectedIdx.Set(0)
					c.refreshResults()
					c.showToast(c.tPeek("标签已存在") + " · " + c.tagLabelPeek(existing))
					return
				}
			}
			sw := swatchSig.Peek()
			newTag := config.DesktopTag{
				ID:       fmt.Sprintf("tag_%d", time.Now().UnixMilli()),
				Name:     name,
				ColorKey: sw.Key,
				Color:    sw.Color,
				Dark:     sw.Dark,
			}
			next := append(slices.Clone(curTags), newTag)
			c.persistTags(next)
			c.tagCreatorOpen.Set(false)
			c.category.Set(newTag.ID)
			c.page.Set(0)
			c.selectedIdx.Set(0)
			c.refreshResults()
			c.showToast(c.tPeek("已新建标签") + " · " + newTag.Name)
		}

		panel.Style(
			s.Width(332),
			s.Padding(U16),
			s.Gap(U12),
			s.Radius(U20),
			s.Background(ColPopoverBg),
			s.BorderWidth(1),
			s.BorderColor(ColPopoverBorder),
			s.Shadow(s.BoxShadow{Y: U12, Blur: U32, Color: ColPopoverShadow}),
			ui.Animate(&ui.Transition{Animation: AnimFast}),
			s.Enter(s.Opacity(0), s.Y(-U8), s.Scale(0.95)),
			s.Exit(s.Opacity(0), s.Y(-U6), s.Scale(0.96)),
		)

		// Header
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return c.t("新建标签") }).Style(
				s.FontSize(FsBody), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary),
			)
			ui.Box().Style(
				s.Padding(U2, U8),
				s.Radius(U6),
				s.Background(ColSurfaceSubtle),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(ColSurfaceHover)),
			).OnClick(func() { c.tagCreatorOpen.Set(false) }).Children(func() {
				ui.Text("Esc").Style(s.FontSize(FsCaption), s.FontWeight(s.Medium), s.TextColor(ColTextSecondary))
			})
		})

		// Input row with clickable 3D white-rimmed enamel dot + text input + Add pill
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U8)).Children(func() {
			ui.Box().Style(
				s.Size(U22),
				s.Radius(PillRadius),
				s.Background(func() s.Color { return ParseHexColor(swatchSig.Get().Color, s.Hex("#3B82F6")) }),
				s.BorderWidth(2),
				s.BorderColor(s.Hex("#FFFFFF")),
				s.Shadow(s.BoxShadow{Y: U2, Blur: U6, Color: s.RGBA(18, 22, 30, 0.28)}),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Scale(1.15)),
				s.Pressed(s.Scale(0.9)),
				ui.Animate(&ui.Transition{Animation: AnimSnap}),
			).OnClick(func() {
				cur := swatchSig.Peek()
				for i, sw := range FolderPalette {
					if sw.Key == cur.Key {
						nextSw := FolderPalette[(i+1)%len(FolderPalette)]
						swatchSig.Set(nextSw)
						swatchKeySig.Set(nextSw.Key)
						swatchHexSig.Set(nextSw.Color)
						return
					}
				}
			})

			ui.TextInput(nameSig).
				Placeholder(func() string { return c.t("给标签起个名字…") }).
				OnSubmit(submit).
				Style(s.Grow(1), s.FontSize(FsUI)).
				Focus()

			c.primaryPillButton(func() string { return c.t("添加") }, submit)
		})

		// 12-color circular 3D white-rimmed enamel swatch grid (6x2)
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return c.t("冰箱贴色盘") }).Style(
				s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextSecondary),
			)
			ui.Text(func() string {
				if hn := hoverName.Get(); hn != "" {
					return hn
				}
				return c.t(swatchSig.Get().ZhKey)
			}).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary))
		})
		c.buildEnamelSwatchGrid(swatchKeySig, swatchHexSig, hoverName, U26, func(sw PaletteSwatch) {
			swatchSig.Set(sw)
			swatchKeySig.Set(sw.Key)
			swatchHexSig.Set(sw.Color)
		})
	})
}

func (c *Controller) buildFolderCustomizerDialog() {
	ui.DialogFor(c.editingFolderID, func(folderID string, panel ui.Element) {
		var folder *desktop.FolderEntry
		for i := range c.snapshot.Peek().Folders {
			f := &c.snapshot.Peek().Folders[i]
			if f.ID == folderID {
				folder = f
				break
			}
		}
		if folder == nil {
			c.editingFolderID.Set("")
			return
		}

		badgeSig := ui.NewSignal(folder.Badge)
		colorKeySig := ui.NewSignal(folder.ColorKey)
		colorHexSig := ui.NewSignal(folder.Color)
		hueSig := ui.NewSignal(HueFromHex(folder.Color))
		hoverName := ui.NewSignal("")

		applyStyle := func(badge, colorVal string) {
			go func() { _ = c.backend.SetFolderStyle(folderID, badge, colorVal) }()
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

		panel.Style(
			s.Width(344),
			s.Padding(U16),
			s.Gap(U12),
			s.Radius(U20),
			s.Background(ColPopoverBg),
			s.BorderWidth(1),
			s.BorderColor(ColPopoverBorder),
			s.Shadow(s.BoxShadow{Y: U12, Blur: U32, Color: ColPopoverShadow}),
			ui.Animate(&ui.Transition{Animation: AnimFast}),
			s.Enter(s.Opacity(0), s.Scale(0.95)),
			s.Exit(s.Opacity(0), s.Scale(0.97)),
		)

		// Header + Live 3D Bevel Folder Magnet Preview
		ui.Row().Style(s.Align(s.Center), s.Gap(U12), s.Width(s.Fill)).Children(func() {
			ui.Image(func() ui.ImageSource {
				col := colorHexSig.Get()
				return FolderMagnetSVG(col, DarkenHex(col), folder.Stamp, badgeSig.Get(), c.isDark())
			}).Style(s.Size(U48), s.NoShrink(true))

			ui.Column().Style(s.Grow(1), s.Gap(U2)).Children(func() {
				ui.Text(func() string { return c.t("自定义贴纸") }).Style(
					s.FontSize(FsBody), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary),
				)
				ui.Text(folder.Name).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.SingleLine(true))
			})

			ui.Box().Style(
				s.Padding(U2, U8),
				s.Radius(U6),
				s.Background(ColSurfaceSubtle),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(ColSurfaceHover)),
			).OnClick(func() { c.editingFolderID.Set("") }).Children(func() {
				ui.Text("Esc").Style(s.FontSize(FsCaption), s.FontWeight(s.Medium), s.TextColor(ColTextSecondary))
			})
		})

		// 12 circular 3D white-rimmed enamel magnet discs + Live color label
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return c.t("冰箱贴色盘") }).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextSecondary))
			ui.Text(colorLabel).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary))
		})
		c.buildEnamelSwatchGrid(colorKeySig, colorHexSig, hoverName, U28, func(sw PaletteSwatch) {
			colorKeySig.Set(sw.Key)
			colorHexSig.Set(sw.Color)
			hueSig.Set(HueFromHex(sw.Color))
			applyStyle(badgeSig.Peek(), sw.Key)
		})

		// Unified matte rainbow hue track with floating white-rimmed color orb thumb
		c.buildMatteHueSlider(hueSig, colorHexSig, 312, func(_ float64, hex string) {
			colorKeySig.Set("")
			hoverName.Set(hex)
			applyStyle(badgeSig.Peek(), hex)
		})

		// Short badge input + Emoji presets
		ui.Text(func() string { return c.t("简称或 Emoji") }).Style(s.FontSize(FsCaption), s.FontWeight(s.Medium), s.TextColor(ColTextSecondary))
		ui.Row().Style(s.Gap(U8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.TextInput(badgeSig).
				Placeholder(func() string { return c.t("输入 1~2 字简称") }).
				OnSubmit(func() {
					applyStyle(badgeSig.Peek(), colorKeySig.Peek())
					c.showToast(c.tPeek("贴纸印章已更新"))
				}).
				Style(s.Grow(1))
			c.pillButton(func() string { return c.t("确定") }, func() {
				applyStyle(badgeSig.Peek(), colorKeySig.Peek())
				c.showToast(c.tPeek("贴纸印章已更新"))
			})
		})

		ui.Box().Style(
			s.Width(s.Fill),
			s.Columns(s.Repeat(5, s.Fr(1))),
			s.Gap(U6),
		).Children(func() {
			for _, emo := range CustomizerEmojis {
				em := emo
				ui.Box().Style(
					s.Height(U28),
					s.Radius(U8),
					s.Background(ColSurfaceSubtle),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(ColSurfaceHover), s.Scale(1.08)),
					ui.Animate(&ui.Transition{Animation: AnimSnap}),
				).OnClick(func() {
					badgeSig.Set(em)
					applyStyle(em, colorKeySig.Peek())
				}).Children(func() {
					ui.Text(em).Style(s.FontSize(FsBody))
				})
			}
		})

		ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(s.Fill)).Children(func() {
			c.pillButton(func() string { return c.t("恢复默认") }, func() {
				badgeSig.Set("")
				colorKeySig.Set("")
				applyStyle("", "")
				c.showToast(c.tPeek("已恢复默认文件夹贴纸"))
				c.editingFolderID.Set("")
			})
			c.primaryPillButton(func() string { return c.t("完成") }, func() {
				applyStyle(badgeSig.Peek(), colorKeySig.Peek())
				c.editingFolderID.Set("")
			})
		})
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
				return c.t("同一位置已存在同名文件夹")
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
					c.showToast(fmt.Sprintf("%s · %s → %s", c.tPeek("已重命名文件夹"), origName, cleaned))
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
				ui.Text(func() string { return c.t("重命名文件夹") }).Style(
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
			ui.Text(parentDir + `\`).Style(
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
			return c.t("将直接修改磁盘上的真实文件夹名称") + " · " + c.t("按 Enter 确认 · Esc 取消")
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
