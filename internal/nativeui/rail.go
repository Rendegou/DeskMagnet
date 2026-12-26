package nativeui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/desktop"
)

// Shared-element match key so the active rail capsule smoothly springs across rail items.
type railActivePillKey struct{}

// railRevealAttrs is the spring-open label reveal used when the rail expands:
// each item slides in from -8px and fades, staggered 18ms (60ms base for folders, 40ms dock).
func railRevealAttrs(index int) []s.Attr {
	a := AnimFast
	a.Delay = min(time.Duration(index)*18*time.Millisecond+40*time.Millisecond, 160*time.Millisecond)
	return []s.Attr{
		s.Enter(s.Opacity(0), s.X(-U8)),
		ui.Animate(&ui.Transition{Animation: a, Opacity: true, Pose: true, ExitDuration: -1}),
	}
}

type railSlideFrame struct {
	Seq uint64
	Dir int
}

func (c *Controller) railSlideFrames() []railSlideFrame {
	dir := c.railSlideDir
	if dir == 0 {
		dir = 1
	}
	return []railSlideFrame{{Seq: c.railSlideSeq.Get(), Dir: dir}}
}

// railFolderIcon renders the 30px folder magnet with optional pin dot and launch-count pill.
func (c *Controller) railFolderIcon(slotIdx int) ui.Element {
	return ui.Box().Style(s.Size(U30), s.NoShrink(true), s.Position(s.Relative)).Children(func() {
		ui.Image(func() ui.ImageSource {
			f, _ := c.railSlotFolder(slotIdx, false)
			return FolderMagnetSVG(f.Color, f.DarkColor, f.Stamp, f.Badge, c.isDark())
		}).Style(s.Size(U30))
		ui.Show(func() bool {
			f, ok := c.railSlotFolder(slotIdx, false)
			return ok && f.Pinned
		}, func() {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(-1),
				s.Right(-1),
				s.Size(U6),
				s.Radius(PillRadius),
				s.Background(ColBadgePinBg),
				s.BorderWidth(1),
				s.BorderColor(ColRailBg),
			)
		})
		ui.Show(func() bool {
			f, ok := c.railSlotFolder(slotIdx, false)
			return ok && f.LaunchCount > 0
		}, func() {
			f, _ := c.railSlotFolder(slotIdx, false)
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Right(-4),
				s.Bottom(-4),
				s.MinWidth(U14),
				s.Height(U14),
				s.Padding(0, 3),
				s.Radius(PillRadius),
				s.Background(ColSurfaceElev),
				s.BorderWidth(2),
				s.BorderColor(ColInputBorder),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Text(fmt.Sprintf("%d", f.LaunchCount)).Style(
					s.FontSize(10),
					s.FontWeight(s.Semibold),
					s.TextColor(ColTextPrimary),
					s.NoWrap(true),
				)
			})
		})
	})
}

func (c *Controller) buildRail() {
	railWidth := func() s.Length {
		if c.railExpanded.Get() {
			return s.Px(U236)
		}
		return s.Px(U76)
	}

	// Outer rail container holds the matte rail surface + right-edge pull handle
	ui.Box().Style(
		s.Width(railWidth),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Background(ColRailBg),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(ColRailDivider),
		ui.Animate(&ui.Transition{Animation: AnimRail, Size: true}),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(U10, U6, U10, U6),
			s.Gap(U4),
			s.Align(s.Stretch),
		).Children(func() {
			// Top drag header + expand/collapse chevron
			ui.Row().DragWindow().OnWindowDoubleClick(c.backend.ResetPosition).Style(
				s.Height(U32),
				s.Align(s.Center),
				s.Justify(func() s.Alignment {
					if c.railExpanded.Get() {
						return s.SpaceBetween
					}
					return s.Center
				}),
				s.Padding(0, U6),
			).Children(func() {
				ui.Box().Group().Style(
					s.Size(U28),
					s.Radius(U8),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(ColSurfaceHover)),
					s.Pressed(s.Scale(0.94)),
					ui.Animate(&ui.Transition{Animation: AnimSnap}),
				).OnClick(c.toggleRail).Children(func() {
					ui.Icon(IconChevronRight).Style(
						s.FontSize(14),
						s.TextColor(ColTextSecondary),
						s.Origin(0.5, 0.5),
						s.When(c.railExpanded.Get, s.Rotate(180)),
						s.GroupHover(s.Scale(1.14), s.TextColor(ColTextPrimary)),
						ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
					)
				})

				ui.Show(c.railExpanded, func() {
					ui.Text(func() string { return c.t("高频目录 · Tab") }).Style(
						s.FontSize(FsCaption),
						s.FontWeight(s.Semibold),
						s.TextColor(ColTextSecondary),
						s.SingleLine(true),
					)
				})
			})

			// Home ("全部桌面") tile with sliding Match pill
			c.buildRailHomeButton()

			// Paged top-level folders (4 per page, debounced wheel flip, zero scrollbars)
			ui.Column().Style(
				s.Grow(1),
				s.Gap(U4),
				s.Align(s.Stretch),
			).OnScroll(func(ev ui.ScrollEvent) bool {
				now := time.Now()
				if now.Sub(c.railWheelAt) < wheelCooldown {
					return true
				}
				folders := c.snapshot.Peek().Folders
				totalPages := max(1, (len(folders)+railFoldersPerPage-1)/railFoldersPerPage)
				if totalPages <= 1 {
					return true
				}
				cur := c.railPage.Peek()
				if ev.DY > 0 && cur < totalPages-1 {
					c.railWheelAt = now
					c.setRailPage(cur + 1)
				} else if ev.DY < 0 && cur > 0 {
					c.railWheelAt = now
					c.setRailPage(cur - 1)
				}
				return true
			}).Children(func() {
				// 4 stable reactive slots so live snapshot updates (like picking a color
				// inside the folder right-click palette) never destroy the PopoverMenu anchor.
				for slotIdx := 0; slotIdx < railFoldersPerPage; slotIdx++ {
					idx := slotIdx
					c.buildRailFolderSlot(idx)
				}
			})

			// Folder pager capsule
			ui.Show(func() bool { return len(c.snapshot.Get().Folders) > railFoldersPerPage }, func() {
				ui.Row().Style(
					s.Height(U24),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Gap(U4),
				).Children(func() {
					ui.Box().Group().Style(
						s.Size(U20),
						s.Radius(U6),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(ColSurfaceHover), s.Scale(1.1)),
						s.Pressed(s.Scale(0.9)),
						ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true, Colors: true}),
					).OnClick(func() {
						if rp := c.railPage.Peek(); rp > 0 {
							c.setRailPage(rp - 1)
						}
					}).Children(func() {
						ui.Icon(IconChevronUp).Style(
							s.FontSize(12),
							s.TextColor(ColTextSecondary),
							s.GroupHover(s.Y(-1.5), s.TextColor(ColTextPrimary)),
							ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
						)
					})

					ui.Text(func() string {
						folders := c.snapshot.Get().Folders
						total := max(1, (len(folders)+railFoldersPerPage-1)/railFoldersPerPage)
						cur := min(total-1, max(0, c.railPage.Get()))
						return fmt.Sprintf("%d/%d", cur+1, total)
					}).Style(s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.FontWeight(s.Medium))

					ui.Box().Group().Style(
						s.Size(U20),
						s.Radius(U6),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(ColSurfaceHover), s.Scale(1.1)),
						s.Pressed(s.Scale(0.9)),
						ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true, Colors: true}),
					).OnClick(func() {
						total := max(1, (len(c.snapshot.Peek().Folders)+railFoldersPerPage-1)/railFoldersPerPage)
						if rp := c.railPage.Peek(); rp < total-1 {
							c.setRailPage(rp + 1)
						}
					}).Children(func() {
						ui.Icon(IconChevronDown).Style(
							s.FontSize(12),
							s.TextColor(ColTextSecondary),
							s.GroupHover(s.Y(1.5), s.TextColor(ColTextPrimary)),
							ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
						)
					})
				})
			})

			// Hairline divider above system dock
			ui.Box().Style(
				s.Height(1),
				s.Width(s.Fill),
				s.Background(ColRailDivider),
				s.Margin(U4, U6),
			)

			// Bottom system dock: This PC, Explorer, Recycle Bin, Preferences
			c.buildSystemDockButton("pc", "此电脑", 0)
			c.buildSystemDockButton("explorer", "资源管理器", 1)
			c.buildSystemDockButton("recycle", "回收站", 2)
			c.buildRailSettingsButton()
		})

		// Right-edge matte pull handle (4px x 28px -> 44px on hover)
		ui.Box().Group().Style(
			s.Position(s.Absolute),
			s.Right(0),
			s.Top(246),
			s.Width(U10),
			s.Height(56),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorResizeEW),
		).OnClick(c.toggleRail).Children(func() {
			ui.Box().Style(
				s.Width(U4),
				s.Height(U28),
				s.Radius(PillRadius),
				s.Background(ColHandlePill),
				s.GroupHover(s.Height(U44), s.Background(ColHandleHover)),
				ui.Animate(&ui.Transition{Animation: AnimSnap, Size: true, Colors: true}),
			)
		})
	})
}

func (c *Controller) railActivePillLayer(isActive func() bool) {
	ui.Show(isActive, func() {
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Top(0),
			s.Right(0),
			s.Bottom(0),
			s.Left(0),
			s.Radius(U12),
			s.Background(ColRailActiveBg),
			s.Shadow(s.BoxShadow{Y: U2, Blur: U10, Color: ColRailShadow}),
			ui.Animate(&ui.Transition{
				Animation: AnimRail,
				Match:     railActivePillKey{},
				Position:  true,
				Size:      true,
			}),
		)
	})
}

func (c *Controller) buildRailHomeButton() {
	isActive := func() bool { return c.activeView.Get() == "all" }
	ui.Box().Style(
		s.Width(s.Fill),
		s.Radius(U12),
		s.Padding(U4, U6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(ColSurfaceHover)),
		ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true}),
	).OnHover(func(in bool) {
		if in && !c.railExpanded.Peek() {
			cnt := len(c.snapshot.Peek().Items)
			c.railTooltip.Set(RailTooltipState{
				Visible: true,
				Title:   c.tPeek("全部桌面"),
				Sub:     fmt.Sprintf("%s %d %s", c.tPeek("共"), cnt, c.tPeek("项")),
				AnchorY: 64,
			})
		} else if !in {
			c.railTooltip.Set(RailTooltipState{})
		}
	}).OnClick(func() {
		c.setView("all")
	}).Children(func() {
		c.railActivePillLayer(isActive)
		ui.Show(c.railExpanded, func() {
			attrs := append([]s.Attr{s.Align(s.Center), s.Gap(U10), s.Width(s.Fill), s.Padding(U2, U4)}, railRevealAttrs(0)...)
			ui.Row().Style(attrs...).Children(func() {
				ui.Image(func() ui.ImageSource { return MagnetHomeSVG(c.isDark()) }).Style(s.Size(U30), s.NoShrink(true))
				ui.Text(func() string { return c.t("全部桌面") }).Style(
					s.Grow(1),
					s.FontSize(FsUI),
					s.FontWeight(s.Semibold),
					s.TextColor(ColTextPrimary),
					s.SingleLine(true),
				)
				ui.Text(func() string {
					return fmt.Sprintf("%d", len(c.snapshot.Get().Items))
				}).Style(s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.FontWeight(s.Medium))
			})
		}, func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(U2), s.Width(s.Fill)).Children(func() {
				ui.Image(func() ui.ImageSource { return MagnetHomeSVG(c.isDark()) }).Style(s.Size(U30))
				ui.Text(func() string { return c.t("全部桌面") }).Style(
					s.FontSize(FsCaption),
					s.FontWeight(s.Medium),
					s.TextColor(ColTextPrimary),
					s.SingleLine(true),
					s.TextAlign(s.Center),
				)
			})
		})
	})
}

func (c *Controller) railSlotFolder(slotIdx int, peek bool) (desktop.FolderEntry, bool) {
	var folders []desktop.FolderEntry
	var rp int
	if peek {
		folders = c.snapshot.Peek().Folders
		rp = c.railPage.Peek()
	} else {
		folders = c.snapshot.Get().Folders
		rp = c.railPage.Get()
	}
	if len(folders) == 0 {
		return desktop.FolderEntry{}, false
	}
	totalPages := max(1, (len(folders)+railFoldersPerPage-1)/railFoldersPerPage)
	if rp >= totalPages {
		rp = totalPages - 1
	}
	if rp < 0 {
		rp = 0
	}
	i := rp*railFoldersPerPage + slotIdx
	if i < 0 || i >= len(folders) {
		return desktop.FolderEntry{}, false
	}
	return folders[i], true
}

func (c *Controller) buildRailFolderSlot(slotIdx int) {
	hasFolder := func() bool {
		_, ok := c.railSlotFolder(slotIdx, false)
		return ok
	}
	ui.Show(hasFolder, func() {
		isActive := func() bool {
			f, ok := c.railSlotFolder(slotIdx, false)
			return ok && c.activeView.Get() == f.ID
		}

		ui.Box().Style(
			s.Width(s.Fill),
			s.Radius(U12),
			s.Padding(U4, U6),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(ColSurfaceHover)),
			ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
		).OnHover(func(in bool) {
			if in && !c.railExpanded.Peek() {
				folder, ok := c.railSlotFolder(slotIdx, true)
				if !ok {
					return
				}
				sub := fmt.Sprintf("%d %s · %s", folder.ItemCount, c.tPeek("项"), c.tPeek("右键自定义贴纸"))
				if folder.LaunchCount > 0 {
					sub = fmt.Sprintf("%s %d %s · %s", c.tPeek("已打开"), folder.LaunchCount, c.tPeek("次"), c.tPeek("右键自定义贴纸"))
				}
				c.railTooltip.Set(RailTooltipState{
					Visible: true,
					Title:   folder.Name,
					Sub:     sub,
					AnchorY: float32(124 + slotIdx*56),
				})
			} else if !in {
				c.railTooltip.Set(RailTooltipState{})
			}
		}).OnClick(func() {
			if folder, ok := c.railSlotFolder(slotIdx, true); ok {
				c.setView(folder.ID)
			}
		}).OnPointer(func(ev ui.PointerEvent) {
			if ev.Button == 1 && ev.Kind == ui.PointerPress {
				if folder, ok := c.railSlotFolder(slotIdx, true); ok {
					c.openContextMenu(ContextMenuState{
						Kind:    CtxFolder,
						AnchorX: ev.Window.X,
						AnchorY: ev.Window.Y,
						Folder:  folder,
					})
				}
			}
		}).Children(func() {
			c.railActivePillLayer(isActive)
			// Page flip slide-in: each slot's content glides from ±16px with opacity .25 -> 1
			// over 280ms --spring-rail, keyed on railSlideSeq so live snapshots keep position.
			ui.For(c.railSlideFrames, func(f railSlideFrame) uint64 { return f.Seq }, func(f railSlideFrame) {
				enterY := float32(f.Dir) * 16
				enterOp := float32(0.25)
				if f.Seq == 0 {
					enterY = 0
					enterOp = 1
				}
				ui.Box().Style(
					s.Width(s.Fill),
					s.Enter(s.Opacity(enterOp), s.Y(enterY)),
					ui.Animate(&ui.Transition{
						Animation:    AnimRailPage,
						Pose:         true,
						Opacity:      true,
						ExitDuration: -1,
					}),
				).Children(func() {
					ui.Show(c.railExpanded, func() {
						attrs := append([]s.Attr{
							s.Align(s.Center),
							s.Gap(U10),
							s.Width(s.Fill),
							s.Padding(U2, U4),
						}, railRevealAttrs(slotIdx+1)...)
						ui.Row().Style(attrs...).Children(func() {
							c.railFolderIcon(slotIdx)
							ui.Text(func() string {
								f, _ := c.railSlotFolder(slotIdx, false)
								return f.Name
							}).Style(
								s.Grow(1),
								s.FontSize(FsUI),
								s.FontWeight(s.Medium),
								s.TextColor(ColTextPrimary),
								s.SingleLine(true),
							)
							ui.Text(func() string {
								f, _ := c.railSlotFolder(slotIdx, false)
								return fmt.Sprintf("%d", f.ItemCount)
							}).Style(
								s.FontSize(FsCaption),
								s.TextColor(ColTextMuted),
							)
						})
					}, func() {
						ui.Column().Style(s.Align(s.Center), s.Gap(U2), s.Width(s.Fill)).Children(func() {
							c.railFolderIcon(slotIdx)
							ui.Text(func() string {
								f, _ := c.railSlotFolder(slotIdx, false)
								return f.Name
							}).Style(
								s.FontSize(FsCaption),
								s.FontWeight(s.Medium),
								s.TextColor(ColTextSecondary),
								s.SingleLine(true),
								s.TextAlign(s.Center),
							)
						})
					})
				})
			})
		})
	})
}

func (c *Controller) buildSystemDockButton(kind, labelZh string, dockIdx int) {
	ui.Box().Group().Style(
		s.Width(s.Fill),
		s.Radius(U10),
		s.Padding(U4, U6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(ColSurfaceHover)),
		s.Pressed(s.Scale(0.97)),
		ui.Animate(&ui.Transition{Animation: AnimSnap}),
	).OnHover(func(in bool) {
		if in {
			c.railHover.Set(kind)
		} else if c.railHover.Peek() == kind {
			c.railHover.Set("")
		}
		if in && !c.railExpanded.Peek() {
			meta := c.tPeek("系统工具")
			if kind == "explorer" {
				meta = c.tPeek("快捷位置")
			} else if kind == "recycle" {
				info := c.backend.GetRecycleBinInfo()
				if info.Items <= 0 {
					meta = c.tPeek("已空")
				} else {
					meta = fmt.Sprintf("%d %s", info.Items, c.tPeek("项"))
				}
			}
			c.railTooltip.Set(RailTooltipState{
				Visible: true,
				Title:   c.tPeek(labelZh),
				Sub:     meta,
				AnchorY: float32(396 + dockIdx*36),
			})
		} else if !in {
			c.railTooltip.Set(RailTooltipState{})
		}
	}).OnClick(func() {
		go func() { _ = c.backend.OpenSystem(kind) }()
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Button == 1 && ev.Kind == ui.PointerPress {
			c.openContextMenu(ContextMenuState{
				Kind:       CtxSystem,
				AnchorX:    ev.Window.X,
				AnchorY:    ev.Window.Y,
				SystemKind: kind,
			})
		}
	}).Children(func() {
		rowAttrs := []s.Attr{
			s.Align(s.Center),
			s.Gap(U10),
			s.Justify(func() s.Alignment {
				if c.railExpanded.Get() {
					return s.Start
				}
				return s.Center
			}),
			s.Width(s.Fill),
			s.Padding(U2, U4),
		}
		rowAttrs = append(rowAttrs, railRevealAttrs(1+dockIdx)...)
		ui.Row().Style(rowAttrs...).Children(func() {
			// Layered 3D system dock icon with Kubai/DeskMagnet hover micro-animations
			ui.Box().Style(
				s.Size(U26),
				s.NoShrink(true),
				s.GroupHover(s.Y(-1), s.Scale(1.06)),
				ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
			).Children(func() {
				switch kind {
				case "pc":
					ui.Image(func() ui.ImageSource { return MagnetPCBaseSVG(c.isDark()) }).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Size(U26))
					ui.Show(func() bool { return c.railHover.Get() == "pc" }, func() {
						// pcPulse 1.1s: scale 1 -> .75 -> 1 while opacity 1 -> .35 -> 1
						sc := ui.Keyframes([]ui.Keyframe{
							{At: 0, Value: 1},
							{At: 550 * time.Millisecond, Value: 0.75, Ease: ui.EaseInOut},
							{At: 1100 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
						}, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
						op := ui.Keyframes([]ui.Keyframe{
							{At: 0, Value: 1},
							{At: 550 * time.Millisecond, Value: 0.35, Ease: ui.EaseInOut},
							{At: 1100 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
						}, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
						ui.Image(magnetPCDotOverlay).Style(
							s.Position(s.Absolute),
							s.Top(0),
							s.Left(0),
							s.Size(U26),
							s.Origin(0.68, 0.48),
							ui.LivePose(ui.AnimatedPose{Scale: sc}),
							ui.LiveOpacity(op),
						)
					}, func() {
						ui.Image(magnetPCDotOverlay).Style(
							s.Position(s.Absolute),
							s.Top(0),
							s.Left(0),
							s.Size(U26),
							s.Origin(0.68, 0.48),
							s.GroupHover(s.Scale(1.38), s.Opacity(0.5)),
							ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Opacity: true}),
						)
					})
				case "explorer":
					ui.Image(func() ui.ImageSource { return MagnetExplorerBaseSVG(c.isDark()) }).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Size(U26))
					ui.Image(magnetExplorerFlapOverlay).Style(
						s.Position(s.Absolute),
						s.Top(0),
						s.Left(0),
						s.Size(U26),
						s.Origin(0.22, 0.62),
						s.GroupHover(s.Skew(-8, 0), s.ScaleY(0.92), s.Y(1)),
						ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
					)
				default:
					ui.Image(func() ui.ImageSource { return MagnetRecycleBaseSVG(c.isDark()) }).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Size(U26))
					ui.Image(magnetRecycleLidOverlay).Style(
						s.Position(s.Absolute),
						s.Top(0),
						s.Left(0),
						s.Size(U26),
						s.Origin(0.22, 0.24),
						s.GroupHover(s.Rotate(-18), s.Y(-1.5)),
						ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
					)
				}
			})
			ui.Show(c.railExpanded, func() {
				ui.Text(func() string { return c.t(labelZh) }).Style(
					s.FontSize(FsUI),
					s.FontWeight(s.Medium),
					s.TextColor(ColTextPrimary),
					s.SingleLine(true),
				)
			})
		})
	})
}

func (c *Controller) buildRailSettingsButton() {
	isActive := func() bool { return c.activeView.Get() == "__settings__" }
	ui.Box().Group().Style(
		s.Width(s.Fill),
		s.Radius(U10),
		s.Padding(U4, U6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(ColSurfaceHover)),
		ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true}),
	).OnHover(func(in bool) {
		if in && !c.railExpanded.Peek() {
			c.railTooltip.Set(RailTooltipState{
				Visible: true,
				Title:   c.tPeek("偏好设置"),
				Sub:     "DeskMagnet v" + c.appVersion,
				AnchorY: 504,
			})
		} else if !in {
			c.railTooltip.Set(RailTooltipState{})
		}
	}).OnClick(func() {
		if c.activeView.Peek() == "__settings__" {
			c.setView("all")
		} else {
			c.setView("__settings__")
		}
	}).Children(func() {
		c.railActivePillLayer(isActive)
		ui.Row().Style(
			s.Align(s.Center),
			s.Gap(U10),
			s.Justify(func() s.Alignment {
				if c.railExpanded.Get() {
					return s.Start
				}
				return s.Center
			}),
			s.Width(s.Fill),
			s.Padding(U2, U4),
		).Style(railRevealAttrs(4)...).Children(func() {
			ui.Box().Style(s.Size(U26), s.NoShrink(true)).Children(func() {
				ui.Image(func() ui.ImageSource { return MagnetSettingsBaseSVG(c.isDark()) }).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Size(U26))
				ui.Image(magnetSettingsRotor).Style(
					s.Position(s.Absolute),
					s.Top(0),
					s.Left(0),
					s.Size(U26),
					s.Origin(0.5, 0.47),
					s.GroupHover(s.Rotate(90)),
					s.When(isActive, s.Rotate(90)),
					ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
				)
			})
			ui.Show(c.railExpanded, func() {
				ui.Text(func() string { return c.t("偏好设置") }).Style(
					s.FontSize(FsUI),
					s.FontWeight(s.Medium),
					s.TextColor(ColTextPrimary),
					s.SingleLine(true),
				)
			})
		})
	})
}

// Collapsed-rail floating tooltip bubble positioned cleanly to the right of the 76px rail.
func (c *Controller) buildRailTooltipOverlay() {
	ui.Show(func() bool {
		return c.railTooltip.Get().Visible && !c.railExpanded.Get() && c.ctxMenu.Get() == nil
	}, func() {
		ui.Column().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Left(U76+U16),
			s.Top(func() s.Length { return s.Px(c.railTooltip.Get().AnchorY) }),
			s.Padding(U8, U14),
			s.Gap(U2),
			s.Radius(PillRadius),
			s.Background(ColTooltipBg),
			s.Shadow(s.BoxShadow{Y: U8, Blur: U20, Color: s.RGBA(0, 0, 0, 0.18)}),
			ui.Animate(&ui.Transition{Animation: AnimTooltip, Opacity: true, Pose: true, ExitDuration: 120 * time.Millisecond, ExitEase: ui.EaseOut, ExitDelay: -1}),
			s.Enter(s.Opacity(0), s.X(-U6), s.Scale(0.92)),
			s.Exit(s.Opacity(0)),
		).Children(func() {
			ui.Text(func() string { return c.railTooltip.Get().Title }).Style(
				s.FontSize(FsUI),
				s.FontWeight(s.Semibold),
				s.TextColor(ColTooltipFg),
				s.NoWrap(true),
			)
			ui.Show(func() bool { return c.railTooltip.Get().Sub != "" }, func() {
				ui.Text(func() string { return c.railTooltip.Get().Sub }).Style(
					s.FontSize(FsCaption),
					s.TextColor(ColTooltipFg),
					s.Opacity(0.76),
					s.NoWrap(true),
				)
			})
		})
	})
}
