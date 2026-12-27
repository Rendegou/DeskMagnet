package nativeui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
)

func (c *Controller) buildStage() {
	ui.Column().Style(
		s.Grow(1),
		s.Height(s.Fill),
		s.Padding(U14, U18, U12, U18),
		s.Gap(U10),
		s.Align(s.Stretch),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Show(func() bool { return c.activeView.Get() == "__settings__" }, func() {
			c.buildSettingsView()
		}, func() {
			ui.Show(func() bool { return c.ruleEditor.id.Get() != "" }, c.buildRuleEditor, c.buildFileStage)
		})
	})
}

func (c *Controller) buildMainStageView() {
	// Top bar: Directory Browser bar or Desktop search + type tabs / folder actions
	ui.Show(func() bool { return c.dirView.Get() != nil }, func() {
		c.buildDirTopBar()
	}, func() {
		c.buildDesktopTopBar()
	})

	// Custom Desktop Tag Bar (with drag-to-reorder, right-click 3D enamel palette & "+" creator)
	ui.Show(func() bool { return c.dirView.Get() == nil && c.activeView.Get() == "all" }, func() {
		c.buildGroupTagStrip()
	})

	// Responsive Inbox Drawer for newly added desktop items
	ui.Show(func() bool {
		return c.inboxOpen.Get() && c.dirView.Get() == nil && c.activeView.Get() == "all" && len(c.newItems()) > 0
	}, func() {
		c.buildInboxDrawer()
	})

	// Main 5x4 (or 5x3 with inbox) spatial grid — strictly zero scrollbars, debounced wheel flip
	ui.Box().Style(
		s.Grow(1),
		s.Width(s.Fill),
		s.Overflow(s.Clip),
	).OnScroll(func(ev ui.ScrollEvent) bool {
		now := time.Now()
		if now.Sub(c.gridWheelAt) < wheelCooldown {
			return true
		}
		if ev.DY > 0 {
			c.gridWheelAt = now
			c.flipPage(1)
		} else if ev.DY < 0 {
			c.gridWheelAt = now
			c.flipPage(-1)
		}
		return true
	}).Children(func() {
		ui.Show(func() bool { return c.dirView.Get() != nil }, func() {
			c.buildDirGrid()
		}, func() {
			c.buildDesktopGrid()
		})
	})

	// Footer status & clickable dot-pill pagination capsule
	c.buildFooterBar()
}

func (c *Controller) windowGrip() {
	ui.Row().Group().DragWindow().OnWindowDoubleClick(c.backend.ResetPosition).Style(s.Width(96), s.Height(U36), s.NoShrink(true), s.Cursor(s.CursorMove), s.Align(s.Center)).Children(func() {
		ui.Text("DeskMagnet").PassThrough(true).Style(s.FontSize(FsTitle), s.FontWeight(s.Semibold), s.SingleLine(true), s.TextColor(ColTextSecondary), s.GroupHover(s.TextColor(ColTextPrimary)), ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true}))
	})
}
func (c *Controller) buildDesktopTopBar() {
	ui.Row().Style(
		s.Height(U36),
		s.Align(s.Center),
		s.Gap(U10),
		s.Width(s.Fill),
	).Children(func() {
		c.windowGrip()
		// Search pill
		ui.Row().Group().Style(
			s.Grow(1),
			s.Height(U36),
			s.Padding(0, U12),
			s.Gap(U8),
			s.Align(s.Center),
			s.Radius(PillRadius),
			s.Background(ColInputBg),
			s.BorderWidth(1),
			s.BorderColor(ColInputBorder),
			s.FocusWithin(s.BorderColor(ColSelectRing)),
			ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true}),
		).Children(func() {
			ui.Icon(IconSearch).Style(
				s.FontSize(15),
				s.TextColor(ColTextMuted),
				s.NoShrink(true),
				s.Origin(0.5, 0.5),
				s.GroupFocusWithin(s.Scale(1.12), s.Rotate(-8), s.TextColor(ColTextPrimary)),
				ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
			)
			ph := func() string {
				if len(ReadyDriveLetters(c.drives.Get())) > 0 && c.activeView.Get() == "all" {
					return c.t("搜索桌面与已索引磁盘...")
				}
				return c.t("搜索桌面应用、文件夹或拼音...")
			}
			inp := ui.TextInput(c.query).
				Placeholder(ph).
				OnSubmit(c.activateSelected)
			inp.Style(
				s.Grow(1),
				s.FontSize(FsUI),
				s.Background(s.Transparent),
				s.BorderWidth(0),
				s.BorderColor(s.Transparent),
				s.Padding(0),
				s.Focused(s.BorderColor(s.Transparent)),
			)
			c.searchInput = inp
			ui.Show(func() bool { return c.query.Get() != "" }, func() {
				ui.Box().Group().Style(
					s.Size(U20),
					s.Radius(PillRadius),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(ColSurfaceHover)),
					s.Pressed(s.Scale(0.92)),
					ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true, Pose: true}),
				).OnClick(func() {
					c.query.Set("")
					c.clearSearchNow()
					if c.searchInput.Valid() {
						c.searchInput.Focus()
					}
				}).Children(func() {
					ui.Icon(IconX).Style(
						s.FontSize(FsCaption),
						s.TextColor(ColTextSecondary),
						s.Origin(0.5, 0.5),
						s.GroupHover(s.Rotate(90), s.TextColor(ColTextPrimary)),
						ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
					)
				})
			})
		})

		ui.Show(func() bool { return c.activeView.Get() == "all" }, func() {
			c.buildTypeTabs()
		}, func() {
			c.buildFolderActionsBar()
		})
	})
}

type typeTabActiveKey struct{}

func (c *Controller) buildTypeTabs() {
	tabs := []struct {
		id    ResultType
		label string
	}{
		{ResultTypeApp, "应用"},
		{ResultTypeFile, "文件"},
		{ResultTypeFolder, "文件夹"},
	}

	ui.Row().Style(
		s.Height(U36),
		s.Padding(U4),
		s.Gap(U2),
		s.Radius(PillRadius),
		s.Background(ColSurfaceSubtle),
		s.Align(s.Center),
		s.NoShrink(true),
	).Children(func() {
		for _, tb := range tabs {
			tabID := tb.id
			tabZh := tb.label
			active := func() bool { return c.typeTab.Get() == tabID }
			ui.Box().Style(
				s.Height(U28),
				s.Padding(0, U12),
				s.Radius(PillRadius),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.When(func() bool { return !active() }, s.Hover(s.Background(ColSurfaceHover))),
				ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
			).OnClick(func() {
				if c.typeTab.Peek() == tabID && c.category.Peek() == "all" {
					return
				}
				c.category.Set("all")
				c.typeTab.Set(tabID)
				c.page.Set(0)
				c.selectedIdx.Set(0)
				c.clearSearchNow()
			}).Children(func() {
				ui.Show(active, func() {
					ui.Box().PassThrough(true).Style(
						s.Position(s.Absolute),
						s.Top(0),
						s.Right(0),
						s.Bottom(0),
						s.Left(0),
						s.Radius(PillRadius),
						s.Background(ColAccentSolid),
						ui.Animate(&ui.Transition{
							Animation: AnimSeg,
							Match:     typeTabActiveKey{},
							Position:  true,
							Size:      true,
						}),
					)
				})
				ui.Text(func() string { return c.t(tabZh) }).Style(
					s.FontSize(FsUI),
					s.FontWeight(func() s.Weight {
						if active() {
							return s.Semibold
						}
						return s.Medium
					}()),
					s.NoWrap(true),
					s.TextColor(func() s.Color {
						if active() {
							return ColAccentFg
						}
						return ColTextSecondary
					}),
					ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
				)
			})
		}
	})
}

func (c *Controller) buildGroupTagStrip() {
	isMagnetDragging := func() bool { return c.dragTagID.Get() != "" }
	strip := ui.Row().Style(
		s.Height(U28),
		s.Gap(U6),
		s.Padding(0, U4),
		s.Radius(PillRadius),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.When(isMagnetDragging,
			s.Background(s.RGBA(167, 139, 250, 0.08)),
			s.BorderColor(s.RGBA(167, 139, 250, 0.22)),
		),
		ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
	)
	c.tagStripEl = strip
	strip.Children(func() {
		// "全部" root pill
		allActive := func() bool { return c.category.Get() == "all" }
		ui.Row().Style(
			s.Height(U24),
			s.Padding(0, U10),
			s.Radius(PillRadius),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Background(ColSurfaceSubtle),
			s.Hover(s.Background(ColSurfaceHover)),
			s.When(allActive, s.Background(ColAccentSolid), s.Hover(s.Background(ColAccentSolid))),
			ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
		).OnClick(func() {
			c.category.Set("all")
			c.page.Set(0)
			c.selectedIdx.Set(0)
			c.kbdNav.Set(false)
			c.clearSearchNow()
		}).Children(func() {
			ui.Text(func() string { return c.t("全部") }).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Medium),
				s.NoWrap(true),
				s.TextColor(func() s.Color {
					if allActive() {
						return ColAccentFg
					}
					return ColTextSecondary
				}),
			)
		})

		// Keyed persisted user & builtin tags with native magnetic drag-to-reorder & right-click 3D enamel palette
		ui.For(c.tags, func(t config.DesktopTag) string { return t.ID }, func(t config.DesktopTag) {
			c.buildTagPill(t.ID)
		})

		// "+" New Custom Tag button: hides while a new chip is flying to its slot,
		// then spirals back in (.45/-45deg -> 1.12/8deg -> 1/0).
		ui.Show(c.tagAddVisible.Get, func() {
			creatorOpen := func() bool { return c.tagCreatorOpen.Get() }
			addBtn := ui.Box().Group().Style(
				s.Size(U24),
				s.Radius(PillRadius),
				s.Background(func() s.Color {
					if creatorOpen() {
						return s.RGBA(167, 139, 250, 0.11)
					}
					return ColSurfaceSubtle
				}),
				s.BorderWidth(1),
				s.BorderColor(func() s.Color {
					if creatorOpen() {
						return s.RGBA(167, 139, 250, 0.38)
					}
					return ColInputBorder
				}),
				s.Rotate(func() float32 {
					if creatorOpen() {
						return 45
					}
					return 0
				}),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Scale(1.08), s.Background(ColSurfaceHover)),
				s.Pressed(s.Scale(0.94)),
				ui.Animate(&ui.Transition{
					Animation:    AnimPopSlow,
					Pose:         true,
					Colors:       true,
					ExitDuration: 140 * time.Millisecond,
					ExitEase:     ui.EaseOut,
					ExitDelay:    -1,
				}),
				s.Enter(s.Opacity(0), s.Scale(0.45), s.Rotate(-45)),
				s.Exit(s.Opacity(0), s.Scale(0.45)),
			).OnClick(func() {
				c.openTagCreator()
			}).Children(func() {
				ui.Icon(IconPlus).Style(
					s.FontSize(12),
					s.TextColor(func() s.Color {
						if creatorOpen() {
							return s.Hex("#A78BFA")
						}
						return ColTextSecondary
					}),
					ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
				)
			})
			c.tagAddEl = addBtn
			return
		})

		ui.Box().Style(s.Grow(1))
		c.buildBatchHint()

		// Live status chip when searching indexed drives
		ui.Show(func() bool { return c.drivePending.Get() || (c.driveMerged.Get() && c.query.Get() != "") }, func() {
			ui.Text(func() string {
				if c.drivePending.Get() {
					return c.t("已索引磁盘") + "…"
				}
				letters := ReadyDriveLetters(c.drives.Get())
				return fmt.Sprintf("%s (%s:)", c.t("已索引磁盘"), strings.Join(letters, ":, "))
			}).Style(s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.NoWrap(true))
		})
	})
}

func (c *Controller) buildTagPill(tid string) {
	active := func() bool { return c.category.Get() == tid }
	isSource := func() bool { return c.dragTagID.Get() == tid }
	isLanded := func() bool { return c.tagLandedID.Get() == tid }

	var el ui.Element
	var startX, startY float32
	var startRect ui.Rect
	var started bool

	ui.Row().Style(
		// 让位：相邻标签在 520ms --spring-shift 内滑到新插槽（仅位置，无延迟）
		ui.Animate(&ui.Transition{Animation: AnimGhostShift, Position: true}),
	).Children(func() {
		el = ui.Row().Style(
			s.Height(U24),
			s.Padding(0, U10),
			s.Gap(U6),
			s.Radius(PillRadius),
			s.Align(s.Center),
			s.Cursor(func() s.CursorShape {
				if isSource() {
					return s.CursorGrabbing
				}
				return s.CursorPointer
			}),
			s.Background(ColSurfaceSubtle),
			s.BorderWidth(1),
			s.BorderColor(s.Transparent),
			s.Hover(s.Background(ColSurfaceHover)),
			s.When(active, s.Background(ColAccentSolid), s.Hover(s.Background(ColAccentSolid))),
			// 磁吸插槽 (.is-source)：原位显示紫色发光磁吸槽
			s.When(isSource,
				s.Background(s.RGBA(167, 139, 250, 0.09)),
				s.Hover(s.Background(s.RGBA(167, 139, 250, 0.09))),
				s.BorderColor(s.RGBA(167, 139, 250, 0.48)),
			),
			// 落位弹跳 (.9 -> 1.05 -> 1)
			s.When(isLanded, s.Scale(1.05)),
			s.When(func() bool { return c.dragOverTagID.Get() == tid }, s.Scale(1.12), s.BorderColor(ColAccentSolid), s.Background(ColSurfaceHover)),
			ui.Animate(&ui.Transition{Animation: AnimPopSlow, Pose: true, Colors: true}),
		).OnPointer(func(ev ui.PointerEvent) {
			if ev.Button == 1 && ev.Kind == ui.PointerPress {
				c.openContextMenu(ContextMenuState{
					Kind:    CtxTag,
					AnchorX: ev.Window.X,
					AnchorY: ev.Window.Y,
					TagID:   tid,
				})
				return
			}
			if ev.Button != 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				startX = ev.Window.X
				startY = ev.Window.Y
				startRect = el.LayoutBounds()
				started = false
			case ui.PointerMove:
				dx := ev.Window.X - startX
				dy := ev.Window.Y - startY
				if !started {
					if dx*dx+dy*dy < 16 { // 4px threshold matching TS magnet drag (02)
						return
					}
					started = true
					c.tagLandSeq.Add(1) // cancel any previous settle timer
					c.dragTagID.Set(tid)
					tag, _ := c.tagByID(tid, true)
					tx := startRect.X + dx
					ty := startRect.Y + dy - 5
					c.tagGhost.Set(TagGhostState{
						Visible:  true,
						Settling: false,
						TagID:    tid,
						Label:    c.tagLabelPeek(tag),
						ColorHex: tag.Color,
						X:        tx,
						Y:        ty,
						TX:       tx,
						TY:       ty,
						W:        startRect.W,
						H:        startRect.H,
						Scale:    1.045,
					})
					c.startTagGhostFollow()
				} else {
					g := c.tagGhost.Peek()
					if !g.Visible || g.Settling {
						return
					}
					g.TX = startRect.X + dx
					g.TY = startRect.Y + dy - 5
					c.tagGhost.Set(g)
				}
				pointerCenterX := startRect.X + startRect.W/2 + dx
				c.updateTagOrderForPointer(tid, pointerCenterX)
			case ui.PointerRelease, ui.PointerCancel:
				if !started {
					return
				}
				started = false
				c.suppressTagClk = time.Now().Add(90 * time.Millisecond)
				tag, _ := c.tagByID(tid, true)
				slot := el.LayoutBounds()
				c.finishMagneticTagDrag(tid, slot, tag.Color)
			}
		}).OnClick(func() {
			if time.Now().Before(c.suppressTagClk) {
				return
			}
			if tag, ok := c.tagByID(tid, true); ok && c.batch.active.Peek() {
				if tag.Rule.Active() {
					c.showToast(c.tPeek("智能标签自动匹配"))
					return
				}
				c.assignSelection(tid, c.tagLabelPeek(tag))
				return
			}
			c.category.Set(tid)
			c.page.Set(0)
			c.selectedIdx.Set(0)
			c.kbdNav.Set(false)
			c.clearSearchNow()
		}).Children(func() {
			ui.Box().Style(
				s.Size(U6),
				s.Radius(PillRadius),
				s.Background(func() s.Color {
					tag, ok := c.tagByID(tid, false)
					if !ok {
						return s.Hex("#3B82F6")
					}
					return ParseHexColor(tag.Color, s.Hex("#3B82F6"))
				}),
				s.When(isSource, s.Opacity(0.2)),
				s.NoShrink(true),
			)
			ui.Text(func() string {
				tag, ok := c.tagByID(tid, false)
				if !ok {
					return ""
				}
				return c.tagLabel(tag)
			}).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Medium),
				s.NoWrap(true),
				s.TextColor(func() s.Color {
					if isSource() {
						return s.Transparent
					}
					if active() {
						return ColAccentFg
					}
					return ColTextSecondary
				}),
			)
		})
		c.tagPillEls[tid] = el
	})
}

// buildTagDragOverlay renders the 1:1 magnetic floating ghost pill (level, lifted -5px,
// purple magnetic halo) and the colored landing ripple ring in window coordinates.
func (c *Controller) buildTagDragOverlay() {
	// Floating magnetic ghost (.group-ghost)
	ui.Show(func() bool { return c.tagGhost.Get().Visible }, func() {
		ui.Row().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Left(func() s.Length { return s.Px(c.tagGhost.Get().X) }),
			s.Top(func() s.Length { return s.Px(c.tagGhost.Get().Y) }),
			s.Width(func() s.Length { return s.Px(c.tagGhost.Get().W) }),
			s.Height(func() s.Length { return s.Px(c.tagGhost.Get().H) }),
			s.Padding(0, U10),
			s.Gap(U6),
			s.Radius(PillRadius),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Background(ColSurfaceElev),
			s.BorderWidth(2),
			s.BorderColor(s.RGBA(167, 139, 250, 0.52)),
			s.Shadow(
				s.BoxShadow{Y: U12, Blur: U28, Color: s.RGBA(0, 0, 0, 0.40)},
				s.BoxShadow{Y: 0, Blur: U20, Color: s.RGBA(167, 139, 250, 0.24)},
			),
			s.Origin(0.5, 0.5),
			s.Scale(func() float32 {
				g := c.tagGhost.Get()
				if g.Scale > 0 {
					return g.Scale
				}
				if g.Settling {
					return 1.0
				}
				return 1.045
			}),
			s.Rotate(func() float32 { return c.tagGhost.Get().Rot }),
			s.Cursor(s.CursorGrabbing),
			ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true}),
		).Children(func() {
			ui.Box().Style(
				s.Size(U6),
				s.Radius(PillRadius),
				s.Background(func() s.Color {
					return ParseHexColor(c.tagGhost.Get().ColorHex, s.Hex("#A78BFA"))
				}),
				s.NoShrink(true),
			)
			ui.Text(func() string { return c.tagGhost.Get().Label }).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Semibold),
				s.TextColor(ColTextPrimary),
				s.NoWrap(true),
			)
		})
	})

	// Colored landing ripple ring (.group-ripple): expands 1.5x/1.85x while fading
	ui.Show(func() bool { return c.tagRipple.Get().Visible }, func() {
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Left(func() s.Length { return s.Px(c.tagRipple.Get().X) }),
			s.Top(func() s.Length { return s.Px(c.tagRipple.Get().Y) }),
			s.Width(func() s.Length { return s.Px(c.tagRipple.Get().W) }),
			s.Height(func() s.Length { return s.Px(c.tagRipple.Get().H) }),
			s.Radius(PillRadius),
			s.Background(s.Transparent),
			s.BorderWidth(2),
			s.BorderColor(func() s.Color {
				return ParseHexColor(c.tagRipple.Get().ColorHex, s.Hex("#A78BFA"))
			}),
			s.Opacity(func() float32 {
				if c.tagRipple.Get().Expanded {
					return 0
				}
				return 0.58
			}),
			s.ScaleX(func() float32 {
				if c.tagRipple.Get().Expanded {
					return 1.5
				}
				return 1.0
			}),
			s.ScaleY(func() float32 {
				if c.tagRipple.Get().Expanded {
					return 1.85
				}
				return 1.0
			}),
			s.Origin(0.5, 0.5),
			ui.Animate(&ui.Transition{Animation: AnimRipple, Opacity: true, Pose: true}),
		)
	})
}

func (c *Controller) buildFolderActionsBar() {
	attrs := []s.Attr{s.Gap(U6), s.Align(s.Center), s.NoShrink(true)}
	attrs = append(attrs, headerCrossAttrs(AnimHeader, 0)...)
	ui.Row().Style(attrs...).Children(func() {
		c.pillButton(func() string { return c.t("贴纸样式") }, func() {
			if v := c.activeView.Peek(); v != "all" && v != "__settings__" {
				c.editingFolderID.Set(v)
			}
		})
		c.pillButton(func() string { return c.t("打开目录") }, func() {
			if v := c.activeView.Peek(); v != "all" && v != "__settings__" {
				go func() { _ = c.backend.OpenFolderInExplorer(v) }()
			}
		})
		c.pillButton(func() string { return c.t("返回桌面") }, func() {
			c.setView("all")
		})
	})
}

func (c *Controller) buildDirTopBar() {
	attrs := []s.Attr{
		s.Height(U36),
		s.Align(s.Center),
		s.Gap(U8),
		s.Width(s.Fill),
	}
	attrs = append(attrs, headerCrossAttrs(AnimHeader, 0)...)
	ui.Row().Style(attrs...).Children(func() {
		// Back button
		ui.Row().Group().Style(
			s.Height(U28),
			s.Padding(0, U10),
			s.Gap(U4),
			s.Radius(PillRadius),
			s.Background(ColSurfaceSubtle),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(ColSurfaceHover)),
		).OnClick(func() { c.leaveDirectory(false) }).Children(func() {
			ui.Icon(IconArrowLeft).Style(
				s.FontSize(13),
				s.TextColor(ColTextPrimary),
				s.GroupHover(s.X(-2.5)),
				ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
			)
			ui.Text(func() string { return c.t("返回") }).Style(s.FontSize(FsCaption), s.FontWeight(s.Medium))
		})

		// Up-one-level button ("上一级")
		ui.Show(func() bool {
			dv := c.dirView.Get()
			if dv == nil || dv.Path == "" {
				return false
			}
			parent := filepath.Dir(filepath.Clean(dv.Path))
			return parent != "" && !strings.EqualFold(parent, filepath.Clean(dv.Path))
		}, func() {
			ui.Row().Group().Style(
				s.Height(U28),
				s.Padding(0, U10),
				s.Gap(U4),
				s.Radius(PillRadius),
				s.Background(ColSurfaceSubtle),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(ColSurfaceHover)),
			).OnClick(func() {
				if dv := c.dirView.Peek(); dv != nil {
					parent := filepath.Dir(filepath.Clean(dv.Path))
					if parent != "" && !strings.EqualFold(parent, filepath.Clean(dv.Path)) {
						name := filepath.Base(parent)
						if name == `\` || name == "." || name == "" {
							name = parent
						}
						c.openDirectory(parent, name)
					}
				}
			}).Children(func() {
				ui.Icon(IconArrowUp).Style(
					s.FontSize(13),
					s.TextColor(ColTextPrimary),
					s.GroupHover(s.Y(-2)),
					ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
				)
				ui.Text(func() string { return c.t("上一级") }).Style(s.FontSize(FsCaption), s.FontWeight(s.Medium))
			})
		})

		ui.Text(func() string {
			if dv := c.dirView.Get(); dv != nil {
				return dv.Name
			}
			return ""
		}).Style(s.FontSize(FsBody), s.FontWeight(s.Semibold), s.SingleLine(true), s.MaxWidth(160))

		c.windowGrip()
		// Local folder filter input
		ui.Row().Style(
			s.Grow(1),
			s.Height(U32),
			s.Padding(0, U10),
			s.Gap(U6),
			s.Align(s.Center),
			s.Radius(PillRadius),
			s.Background(ColInputBg),
			s.BorderWidth(1),
			s.BorderColor(ColInputBorder),
		).Children(func() {
			ui.Icon(IconSearch).Style(s.FontSize(13), s.TextColor(ColTextMuted), s.NoShrink(true))
			c.dirInput = ui.TextInput(c.dirFilter)
			c.dirInput.OnSubmit(c.activateSelected).
				Placeholder(func() string { return c.t("筛选当前文件夹...") }).
				Style(
					s.Grow(1),
					s.FontSize(FsUI),
					s.Background(s.Transparent),
					s.BorderWidth(0),
					s.BorderColor(s.Transparent),
					s.Padding(0),
					s.Focused(s.BorderColor(s.Transparent)),
				)
		})

		c.pillButton(func() string { return c.t("打开目录") }, func() {
			if dv := c.dirView.Peek(); dv != nil {
				go func() { _ = c.backend.OpenPath(dv.Path) }()
			}
		})
	})
}

func (c *Controller) buildInboxDrawer() {
	// Original .inbox-drawer: 8px 12px padding, 18px radius, two rows separated by a
	// hairline divider, headerCrossIn entrance.
	attrs := []s.Attr{
		s.Width(s.Fill),
		s.Padding(U8, U12),
		s.Gap(U6),
		s.Radius(U18),
		s.Background(ColSurfaceElev),
		s.BorderWidth(1),
		s.BorderColor(ColInputBorder),
	}
	attrs = append(attrs, headerCrossAttrs(AnimHeader, 0)...)
	ui.Column().Style(attrs...).Children(func() {
		ui.Dynamic(func() {
			items := c.newItems()
			item, idx, ok := c.inboxItemAt(items, c.inboxIdx.Get())
			if !ok {
				return
			}
			total := len(items)

			orgChip := func(label func() string, current func() bool, onClick func()) ui.Element {
				return ui.Box().Style(
					s.Height(U24),
					s.Padding(0, U10),
					s.Radius(PillRadius),
					s.Background(func() s.Color {
						if current() {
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
							if current() {
								return ColAccentFg
							}
							return ColTextSecondary
						}),
						ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
					)
				})
			}

			navBtn := func(icon *ui.SVG, disabled func() bool, onClick func()) ui.Element {
				return ui.Box().Style(
					s.Size(U24),
					s.Radius(PillRadius),
					s.Background(ColRailBg),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(ColSurfaceActive), s.Scale(1.08)),
					s.Pressed(s.Scale(0.92)),
					s.When(disabled, s.Opacity(0.28)),
					ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true, Colors: true}),
				).OnClick(func() {
					if disabled() {
						return
					}
					onClick()
				}).Children(func() {
					ui.Icon(icon).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary))
				})
			}

			ui.Row().Style(s.Align(s.Center), s.Gap(U8), s.Width(s.Fill)).Children(func() {
				// 28px preview slot: folder magnet / file magnet / app icon
				ui.Box().Style(s.Size(U28), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					if item.Kind == desktop.KindFolder {
						ui.Image(func() ui.ImageSource {
							return FolderMagnetSVG(item.FolderColor, item.FolderDark, item.FolderStamp, item.FolderBadge, c.isDark())
						}).Style(s.Size(U28))
						return
					}
					if item.Kind == desktop.KindFile && !item.UseNativeIcon {
						ui.Image(func() ui.ImageSource {
							return FileMagnetSVG(item.BadgeColor, item.Ext, c.isDark())
						}).Style(s.Size(U28))
						return
					}
					ui.Image(func() ui.ImageSource {

						st := string(c.settings.Get().IconStyle)
						th := c.theme.Get().Resolved
						if bmp := c.icons.Get(item.Path, item.ModTime, st, th); bmp != nil {
							return bmp
						}
						return FileMagnetSVG(item.BadgeColor, item.Ext, th == "dark")
					}).Fit(ui.Contain).Style(s.Size(U28))
				})

				// .inbox-badge: 18px tall soft-red counter
				ui.Box().Style(
					s.Height(U18),
					s.Padding(0, U8),
					s.Radius(PillRadius),
					s.Background(s.RGBA(239, 100, 97, 0.14)),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
				).Children(func() {
					ui.Text(fmt.Sprintf("%s %d/%d", c.t("新增"), idx+1, total)).Style(
						s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#EF6461")), s.NoWrap(true),
					)
				})

				ui.Text(item.Name).Style(
					s.Grow(1), s.FontSize(FsUI), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary), s.SingleLine(true),
				)

				if total > 1 {
					orgChip(func() string { return c.t("全部已阅") }, func() bool { return false }, func() {
						c.inboxOpen.Set(false)
						c.inboxIdx.Set(0)
						c.page.Set(0)
						go func() {
							_ = c.backend.DismissNewItems(nil)
							c.OnToast(c.tPeek("已全部标记为已阅"))
						}()
					})
				}

				navBtn(IconChevronLeft, func() bool { return total <= 1 }, func() {
					c.inboxIdx.Set((idx - 1 + total) % total)
				})
				navBtn(IconChevronRight, func() bool { return total <= 1 }, func() {
					c.inboxIdx.Set((idx + 1) % total)
				})
				// Mark current item read
				navBtn(IconCheck, func() bool { return false }, func() {
					id := item.ID
					name := item.Name
					if c.inboxIdx.Peek() >= total-1 {
						c.inboxIdx.Set(max(0, total-2))
					}
					go func() {
						_ = c.backend.DismissNewItems([]string{id})
						c.OnToast(c.tPeek("已阅") + " · " + name)
					}()
				})
				navBtn(IconX, func() bool { return false }, func() { c.inboxOpen.Set(false) })
			})

			// Action row: quick-organize into available tags (or 查看目录 for folders) + pin chip
			actionWrap := func(row func()) {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Gap(U6),
					s.PaddingTop(U6),
				).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(ColRailDivider))
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U6)).Children(row)
				})
			}
			if item.Kind == desktop.KindFolder && item.Category == "folder" {
				actionWrap(func() {
					orgChip(func() string { return c.t("查看目录") }, func() bool { return false }, func() {
						fid := item.ID
						c.inboxOpen.Set(false)
						c.page.Set(0)
						go func() {
							_ = c.backend.DismissNewItems([]string{fid})
							c.Post(func() {
								c.ensureFolderRailPage(fid)
								c.setView(fid)
							})
						}()
					})
					ui.Box().Style(s.Grow(1))
					curPinned := item.Pinned
					orgChip(func() string {
						if item.Pinned {
							return c.t("取消置顶")
						}
						return c.t("置顶")
					}, func() bool { return item.Pinned }, func() {
						next := !curPinned
						name := item.Name
						id := item.ID
						go func() {
							_ = c.backend.OrganizeNewItem(id, "", next)
							if next {
								c.OnToast(c.tPeek("已置顶并整理") + " · " + name)
							} else {
								c.OnToast(c.tPeek("已取消置顶") + " · " + name)
							}
						}()
					})
				})
				return
			}

			actionWrap(func() {
				ui.Text(func() string { return c.t("快速归类") }).Style(
					s.FontSize(FsCaption), s.FontWeight(s.Medium), s.TextColor(ColTextMuted), s.NoWrap(true), s.NoShrink(true),
				)
				for _, cat := range c.quickCategories() {
					ct := cat
					orgChip(func() string { return ct.Zh }, func() bool { return item.Category == ct.ID }, func() {
						id := item.ID
						name := item.Name
						pinned := item.Pinned
						go func() {
							_ = c.backend.OrganizeNewItem(id, ct.ID, pinned)
							c.OnToast(c.tPeek("已归类") + " · " + name)
						}()
					})
				}
				ui.Box().Style(s.Grow(1))
				curPinned := item.Pinned
				orgChip(func() string {
					if item.Pinned {
						return c.t("取消置顶")
					}
					return c.t("置顶")
				}, func() bool { return item.Pinned }, func() {
					next := !curPinned
					name := item.Name
					id := item.ID
					cat := item.Category
					go func() {
						_ = c.backend.OrganizeNewItem(id, cat, next)
						if next {
							c.OnToast(c.tPeek("已置顶并整理") + " · " + name)
						} else {
							c.OnToast(c.tPeek("已取消置顶") + " · " + name)
						}
					}()
				})
			})
		})
	})
}

type gridPageFrame struct {
	Seq uint64
	Dir int
}

type desktopTileItem struct {
	Item      search.SearchResult
	HasSubtag bool
	TagText   string
	Index     int // position inside the current page for staggered entrance
}

func (c *Controller) selectedDesktopID() string {
	res := c.results.Get()
	idx := c.selectedIdx.Get()
	if idx < 0 || idx >= len(res) {
		return ""
	}
	return res[idx].ID
}

func (c *Controller) visibleDesktopTiles() []desktopTileItem {
	res := c.results.Get()
	if len(res) == 0 {
		return nil
	}
	start, end := resultRange(len(res), c.page.Get(), c.pageSize())
	slice := res[start:end]

	inAllView := c.dirView.Get() == nil && c.activeView.Get() == "all"
	mergedSources := inAllView && c.driveMerged.Get()
	out := make([]desktopTileItem, 0, len(slice))
	for i, it := range slice {
		tagText := it.ParentFolder
		if mergedSources {
			srcLabel := c.t("桌面")
			if it.Category == "disk" {
				srcLabel = c.t("已索引磁盘")
			}
			if it.ParentFolder != "" {
				tagText = srcLabel + " · " + it.ParentFolder
			} else {
				tagText = srcLabel
			}
		}
		out = append(out, desktopTileItem{
			Item:      it,
			HasSubtag: inAllView && tagText != "",
			TagText:   tagText,
			Index:     i,
		})
	}
	return out
}

func (c *Controller) buildDesktopGrid() {
	pageFrames := func() []gridPageFrame {
		return []gridPageFrame{{
			Seq: c.pageSlideSeq.Get(),
			Dir: c.pageSlideDir,
		}}
	}

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Show(func() bool { return c.listMode.Get() }, func() {
			ui.For(pageFrames, func(f gridPageFrame) uint64 { return f.Seq }, func(f gridPageFrame) {
				dir := f.Dir
				if dir == 0 {
					dir = 1
				}
				frame := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
				if !c.reduceMotion() {
					frame.Style(s.Enter(s.X(float32(dir)*28), s.Opacity(.85)), ui.Animate(&ui.Transition{Animation: AnimPageSlide, Pose: true, Opacity: true, ExitDuration: -1}))
				}
				frame.Children(c.buildSearchRows)
			})
		}, func() {
			returning := c.returningFromSearch
			c.returningFromSearch = false
			// Outer key remounts only on full view entries (open panel / switch view) so
			// tiles replay the staggered entrance; page flips and tag FLIP stay inside.
			ui.For(func() []uint64 {
				return []uint64{c.tileEnterSeq.Get()}
			}, func(v uint64) uint64 { return v }, func(_ uint64) {
				// Keyed page frame: increments ONLY on explicit page flips so page switches glide
				// horizontally (±38px -> 0), while tag/category/filter/pin switches keep the same frame
				// so inner ui.For runs live GPU FLIP (Position: true) gliding surviving icons to new slots!
				ui.For(pageFrames, func(f gridPageFrame) uint64 { return f.Seq }, func(f gridPageFrame) {
					enterX := float32(f.Dir) * 38
					enterOpacity := float32(1)
					if f.Dir != 0 {
						enterOpacity = .2
					} else if returning {
						enterX = -28
						enterOpacity = .85
					}
					if c.reduceMotion() {
						enterX = 0
						enterOpacity = 1
					}
					ui.Box().Style(
						s.Width(s.Fill),
						s.Height(s.Fill),
						s.Columns(s.Repeat(5, s.Fr(1))),
						s.Rows(func() s.TrackList {
							if c.pageSize() == pageSizeInbox {
								return s.Repeat(3, s.Fr(1))
							}
							return s.Repeat(4, s.Fr(1))
						}),
						s.Gap(U8),
						s.Enter(s.Opacity(enterOpacity), s.X(enterX)),
						ui.Animate(&ui.Transition{
							Animation:    AnimPageSlide,
							Pose:         true,
							Opacity:      true,
							ExitDuration: -1,
						}),
					).Children(func() {
						ui.For(c.visibleDesktopTiles, func(t desktopTileItem) string { return t.Item.ID }, func(t desktopTileItem) {
							c.buildTileCard(t, returning || f.Dir != 0)
						})
					})
				})
			})

		})
		// Empty-state overlay kept separate from the keyed grid so switching back from an
		// empty tag animates returning icons smoothly without remounting the grid parent.
		ui.Show(func() bool { return !c.drivePending.Get() && len(c.results.Get()) == 0 }, func() {
			ui.Column().Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Right(0),
				s.Bottom(0),
				s.Left(0),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(U6),
				s.Enter(s.Opacity(0), s.Scale(0.95)),
				ui.Animate(&ui.Transition{Animation: AnimFast, Opacity: true, Pose: true, ExitDuration: -1}),
			).Children(func() {
				ui.Icon(IconSparkles).Style(s.FontSize(22), s.TextColor(ColTextMuted))
				ui.Text(func() string {
					if strings.TrimSpace(c.query.Get()) != "" {
						return c.t("没有找到匹配的项目，试试拼音首字母（如 wx / yisa / vsc）")
					}
					if c.category.Get() != "all" {
						return c.t("该标签下暂无桌面项目")
					}
					return c.t("当前分类下暂无桌面项目")
				}).Style(s.FontSize(FsUI), s.FontWeight(s.Medium), s.TextColor(ColTextSecondary), s.TextAlign(s.Center))
				ui.Show(func() bool {
					return strings.TrimSpace(c.query.Get()) == "" && c.category.Get() != "all"
				}, func() {
					ui.Text(func() string { return c.t("右键磁贴可归入此标签") }).Style(s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.TextAlign(s.Center))
				})
			})
		})
	})
}

func (c *Controller) buildTileCard(tile desktopTileItem, sliding bool) {
	item := tile.Item
	hasSubtag := tile.HasSubtag
	tagText := tile.TagText

	isSelected := func() bool {
		if c.batch.active.Get() {
			return c.batch.selected.Get()[item.ID]
		}
		return (c.kbdNav.Get() || strings.TrimSpace(c.query.Get()) != "") && c.selectedDesktopID() == item.ID
	}

	padY := U6
	gapY := U4
	if hasSubtag {
		padY = U4
		gapY = U2
	}

	// Staggered entrance: each tile waits a short stagger before popping in from
	// opacity 0 / translateY(10) / scale(.84) with --spring-open.
	enterAnim := AnimTileFlip
	enterAnim.Delay = min(time.Duration(tile.Index)*staggerStep, staggerMax)
	if c.reduceMotion() || sliding {
		enterAnim.Delay = 0
		enterAnim.Duration = 0
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		// FLIP position glide on reorder / filter without stagger delay
		ui.Animate(&ui.Transition{Animation: AnimTileFlip, Position: true, ExitDuration: -1}),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Enter(s.Opacity(0), s.Scale(0.84), s.Y(U10)),
			ui.Animate(&ui.Transition{
				Animation:    enterAnim,
				Pose:         true,
				Opacity:      true,
				ExitDuration: -1,
			}),
		).Children(func() {
			ui.Column().Group().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(padY, U6),
				s.Gap(gapY),
				s.Radius(U16),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Overflow(s.Clip),
				s.Cursor(s.CursorPointer),
				s.BorderWidth(1),
				s.BorderColor(s.Transparent),
				s.Hover(s.Background(ColSurfaceHover)),
				s.Pressed(s.Background(ColSurfaceActive)),
				s.When(isSelected, s.Background(ColSurfaceHover), s.BorderColor(ColSelectRing)),
				ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
			).OnClick(func() { c.clickResult(item.ID) }).OnPointer(func(ev ui.PointerEvent) {
				if c.holding || c.searchDebounceCancel != nil {
					return
				}
				c.onTilePointer(ev, item)
				if ev.Button == 1 && ev.Kind == ui.PointerPress {
					c.openContextMenu(ContextMenuState{
						Kind:    CtxItem,
						AnchorX: ev.Window.X,
						AnchorY: ev.Window.Y,
						Item:    item,
					})
				}
			}).Children(func() {
				c.buildItemIcon(item, hasSubtag)
				c.buildHighlightedLabel(item.Name, item.HighlightFrom, item.HighlightTo)
				if hasSubtag {
					dotColor := item.ParentColor
					if dotColor == "" {
						dotColor = "#64748B"
					}
					ui.Row().Style(
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(U4),
						s.MaxWidth(124),
					).Children(func() {
						ui.Box().Style(
							s.Size(U4),
							s.Radius(PillRadius),
							s.Background(ParseHexColor(dotColor, s.Hex("#64748B"))),
							s.NoShrink(true),
						)
						ui.Text(tagText).Style(
							s.FontSize(FsCaption),
							s.FontWeight(s.Medium),
							s.TextColor(ColTextMuted),
							s.SingleLine(true),
						)
					})
				}
			})
		})
	})
}

func (c *Controller) buildItemIcon(item search.SearchResult, compact bool) {
	boxSize := float32(52)
	magnetSize := float32(50)
	nativeSize := float32(42)
	if compact {
		boxSize = 42
		magnetSize = 40
		nativeSize = 36
	}
	ui.Box().Style(
		s.Size(boxSize),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Origin(0.5, 0.5),
		s.Rotate(func() float32 { return float32(item.Tilt) }),
		s.GroupHover(s.Rotate(0), s.Y(-U2), s.Scale(1.06)),
		s.Pressed(s.Rotate(0), s.Scale(0.92)),
		ui.Animate(&ui.Transition{Animation: AnimPopSlow, Pose: true}),
	).Children(func() {
		if item.Kind == desktop.KindFolder {
			ui.Image(func() ui.ImageSource {
				return FolderMagnetSVG(item.FolderColor, item.FolderDark, item.FolderStamp, item.FolderBadge, c.isDark())
			}).Style(s.Size(magnetSize))
		} else if !item.UseNativeIcon && item.Kind == desktop.KindFile {
			ui.Image(func() ui.ImageSource {
				return FileMagnetSVG(item.BadgeColor, item.Ext, c.isDark())
			}).Style(s.Size(magnetSize))
		} else {
			ui.Image(func() ui.ImageSource {

				st := string(c.settings.Get().IconStyle)
				th := c.theme.Get().Resolved
				var ready *ui.Signal[bool]
				if item.Category == "disk" && item.Kind == desktop.KindApp {
					ready = c.searchIconsReady
				}
				if bmp := c.icons.lookup(item.Path, item.ModTime, st, th, ready); bmp != nil {
					return bmp
				}
				return FileMagnetSVG(item.BadgeColor, item.Ext, th == "dark")
			}).Fit(ui.Contain).Style(s.Size(func() s.Length {
				if c.settings.Get().IconStyle == config.IconStyleNative {
					return s.Px(nativeSize)
				}
				return s.Px(magnetSize)
			}))
		}

		if item.Pinned {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Right(0),
				s.Size(U8),
				s.Radius(PillRadius),
				s.Background(ColBadgePinBg),
			)
		} else if item.IsNew {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Right(0),
				s.Size(U8),
				s.Radius(PillRadius),
				s.Background(ColBadgeNewBg),
			)
		}
	})
}

func (c *Controller) buildHighlightedLabel(name string, from, to int) {
	runes := []rune(name)
	if from >= 0 && to > from && to <= len(runes) {
		spans := make([]ui.Span, 0, 3)
		if from > 0 {
			spans = append(spans, ui.Span{Text: string(runes[:from])})
		}
		spans = append(spans, ui.Span{
			Text: string(runes[from:to]),
			Style: s.Of(
				s.TextColor(ColMarkFg),
				s.TextBackground(ColMarkBg),
				s.FontWeight(s.Semibold),
			),
		})
		if to < len(runes) {
			spans = append(spans, ui.Span{Text: string(runes[to:])})
		}
		ui.Spans(spans).Style(
			s.FontSize(FsUI),
			s.FontWeight(s.Medium),
			s.TextColor(ColTextPrimary),
			s.SingleLine(true),
			s.TextAlign(s.Center),
			s.MaxWidth(124),
		)
		return
	}
	ui.Text(name).Style(
		s.FontSize(FsUI),
		s.FontWeight(s.Medium),
		s.TextColor(ColTextPrimary),
		s.SingleLine(true),
		s.TextAlign(s.Center),
		s.MaxWidth(124),
	)
}

func (c *Controller) filteredDirEntries(dv *DirViewState, filter string) []desktop.DirectoryEntry {
	if dv == nil {
		return nil
	}
	f := strings.ToLower(strings.TrimSpace(filter))
	if f == "" {
		return dv.Listing.Entries
	}
	// A refreshed listing always owns a new DirViewState.
	if dv.filterKey == f {
		return dv.filtered
	}
	if dv.lower == nil {
		dv.lower = make([]string, len(dv.Listing.Entries))
		for i, e := range dv.Listing.Entries {
			dv.lower[i] = strings.ToLower(e.Name)
		}
	}
	out := make([]desktop.DirectoryEntry, 0, min(20, len(dv.lower)))
	for i, name := range dv.lower {
		if strings.Contains(name, f) {
			out = append(out, dv.Listing.Entries[i])
		}
	}
	dv.filterKey, dv.filtered = f, out
	return out
}

func (c *Controller) selectedDirPath() string {
	dv := c.dirView.Get()
	if dv == nil {
		return ""
	}
	entries := c.filteredDirEntries(dv, c.dirFilter.Get())
	idx := c.selectedIdx.Get()
	if idx < 0 || idx >= len(entries) {
		return ""
	}
	return entries[idx].Path
}

func (c *Controller) visibleDirEntries() []desktop.DirectoryEntry {
	dv := c.dirView.Get()
	if dv == nil || dv.Loading || dv.Error != "" {
		return nil
	}
	entries := c.filteredDirEntries(dv, c.dirFilter.Get())
	if len(entries) == 0 {
		return nil
	}
	pg := c.page.Get()
	totalPages := max(1, (len(entries)+pageSizeFull-1)/pageSizeFull)
	if pg >= totalPages {
		pg = totalPages - 1
	}
	if pg < 0 {
		pg = 0
	}
	start := pg * pageSizeFull
	end := min(len(entries), start+pageSizeFull)
	return entries[start:end]
}

func (c *Controller) buildDirGrid() {
	pageFrames := func() []gridPageFrame {
		return []gridPageFrame{{
			Seq: c.pageSlideSeq.Get(),
			Dir: c.pageSlideDir,
		}}
	}

	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.For(pageFrames, func(f gridPageFrame) uint64 { return f.Seq }, func(f gridPageFrame) {
			enterX := float32(f.Dir) * 38
			enterOpacity := float32(1)
			if f.Dir != 0 {
				enterOpacity = 0.2
			}
			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Columns(s.Repeat(5, s.Fr(1))),
				s.Rows(s.Repeat(4, s.Fr(1))),
				s.Gap(U8),
				s.Enter(s.Opacity(enterOpacity), s.X(enterX)),
				ui.Animate(&ui.Transition{
					Animation:    AnimPageSlide,
					Pose:         true,
					Opacity:      true,
					ExitDuration: -1,
				}),
			).Children(func() {
				ui.For(c.visibleDirEntries, func(e desktop.DirectoryEntry) string { return e.Path }, func(e desktop.DirectoryEntry) {
					isSel := func() bool {
						return (c.kbdNav.Get() || strings.TrimSpace(c.dirFilter.Get()) != "") && c.selectedDirPath() == e.Path
					}
					ui.Column().Group().Style(
						s.Width(s.Fill),
						s.Height(s.Fill),
						s.Padding(U6),
						s.Gap(U4),
						s.Radius(U16),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Overflow(s.Clip),
						s.Cursor(s.CursorPointer),
						s.BorderWidth(1),
						s.BorderColor(s.Transparent),
						s.Hover(s.Background(ColSurfaceHover)),
						s.Pressed(s.Background(ColSurfaceActive)),
						s.When(isSel, s.Background(ColSurfaceHover), s.BorderColor(ColSelectRing)),
						s.Enter(s.Opacity(0), s.Scale(0.88), s.Y(U6)),
						ui.Animate(&ui.Transition{
							Animation:    AnimTileFlip,
							Position:     true,
							Pose:         true,
							Opacity:      true,
							Colors:       true,
							ExitDuration: -1,
						}),
					).OnClick(func() {
						if dv := c.dirView.Peek(); dv != nil {
							for idx, ent := range c.filteredDirEntries(dv, c.dirFilter.Peek()) {
								if ent.Path == e.Path {
									c.selectedIdx.Set(idx)
									break
								}
							}
						}
						if e.IsDir {
							c.openDirectory(e.Path, e.Name)
						} else {
							go func() { _ = c.backend.OpenPath(e.Path) }()
						}
					}).OnPointer(func(ev ui.PointerEvent) {
						if ev.Button == 1 && ev.Kind == ui.PointerPress {
							c.openContextMenu(ContextMenuState{
								Kind:     CtxDirEntry,
								AnchorX:  ev.Window.X,
								AnchorY:  ev.Window.Y,
								DirEntry: e,
							})
						}
					}).Children(func() {
						ui.Box().Style(
							s.Size(52),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.NoShrink(true),
							s.GroupHover(s.Y(-U2), s.Scale(1.06)),
							s.Pressed(s.Scale(0.93)),
							ui.Animate(&ui.Transition{Animation: AnimSnap, Pose: true}),
						).Children(func() {
							if e.IsDir {
								ui.Image(func() ui.ImageSource {
									return FolderMagnetSVG("#3B82F6", "#2563EB", "doc", "", c.isDark())
								}).Style(s.Size(50))
							} else if isAppExtension(e.Ext) {
								ui.Image(func() ui.ImageSource {

									st := string(c.settings.Get().IconStyle)
									th := c.theme.Get().Resolved
									if bmp := c.icons.Get(e.Path, e.ModTime, st, th); bmp != nil {
										return bmp
									}
									return FileMagnetSVG("#64748B", e.Ext, th == "dark")
								}).Fit(ui.Contain).Style(s.Size(50))
							} else {
								ui.Image(func() ui.ImageSource {
									return FileMagnetSVG("#64748B", e.Ext, c.isDark())
								}).Style(s.Size(50))
							}
						})
						ui.Text(e.Name).Style(
							s.FontSize(FsUI),
							s.FontWeight(s.Medium),
							s.TextColor(ColTextPrimary),
							s.SingleLine(true),
							s.TextAlign(s.Center),
							s.MaxWidth(124),
						)
					})
				})
			})
		})

		ui.Dynamic(func() {
			dv := c.dirView.Get()
			if dv == nil {
				return
			}
			if dv.Loading {
				ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(c.t("正在读取目录...")).Style(s.FontSize(FsUI), s.TextColor(ColTextMuted))
				})
				return
			}
			if dv.Error != "" {
				ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(c.t("无法读取目录")+" "+dv.Error).Style(s.FontSize(FsUI), s.TextColor(ColDangerFg))
				})
				return
			}
			if len(c.filteredDirEntries(dv, c.dirFilter.Get())) == 0 {
				ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					msg := c.t("这个文件夹是空的")
					if strings.TrimSpace(c.dirFilter.Get()) != "" {
						msg = c.t("当前文件夹内没有匹配的项目")
					}
					ui.Text(msg).Style(s.FontSize(FsUI), s.TextColor(ColTextMuted))
				})
			}
		})
	})
}

func (c *Controller) buildFooterBar() {
	ui.Row().Style(
		s.Height(U32),
		s.Align(s.Center),
		s.Gap(U8),
		s.Width(s.Fill),
		s.NoShrink(true),
	).Children(func() {
		ui.Show(func() bool { return c.dirView.Get() == nil }, c.orderControl)
		c.batchControls()
		c.actionButton("暂存架", func() {
			if c.batch.active.Peek() {
				c.collectFiles()
			} else {
				c.tools.open.Set(true)
			}
		})
		ui.Show(func() bool { return c.dirView.Get() == nil && c.activeView.Get() == "all" }, func() {
			c.pillButton(func() string {
				if c.filters.active.Get() {
					return c.t("已筛选")
				}
				return c.t("筛选")
			}, func() { c.filters.open.Set(true) })
		})
		// One-click Desktop Icons Hide/Show pill (hidden while inside directory browser)
		ui.Show(func() bool { return c.dirView.Get() == nil }, func() {
			hideActive := func() bool { return c.settings.Get().HideDesktopIcons }
			ui.Row().Group().Style(
				s.Height(U26),
				s.Padding(0, U10),
				s.Gap(U6),
				s.Radius(PillRadius),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Background(ColSurfaceSubtle),
				s.Hover(s.Background(ColSurfaceHover)),
				s.When(hideActive, s.Background(ColAccentSolid), s.Hover(s.Background(ColAccentSolid))),
				ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true}),
			).OnClick(func() {
				nextHide := !c.settings.Peek().HideDesktopIcons
				msg := c.tPeek("已隐藏系统原生桌面图标")
				if !nextHide {
					msg = c.tPeek("已按原位置还原系统桌面图标")
				}
				c.updateSettings(func(cfg *config.Settings) { cfg.HideDesktopIcons = nextHide }, msg)
			}).Children(func() {
				ui.Icon(func() *ui.SVG {
					if hideActive() {
						return IconEyeOff
					}
					return IconEye
				}).Style(
					s.FontSize(12),
					s.GroupHover(s.Scale(1.16)),
					ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
					s.TextColor(func() s.Color {
						if hideActive() {
							return ColAccentFg
						}
						return ColTextSecondary
					}),
				)
				ui.Text(func() string {
					if hideActive() {
						return c.t("桌面已纯净")
					}
					return c.t("隐藏桌面图标")
				}).Style(s.FontSize(FsCaption), s.FontWeight(s.Medium), s.NoWrap(true), s.TextColor(func() s.Color {
					if hideActive() {
						return ColAccentFg
					}
					return ColTextSecondary
				}))
			})
		})

		// New items inbox pill (.inbox-pill: soft red -> solid red open state with breathing dot)
		ui.Show(func() bool { return c.dirView.Get() == nil && len(c.newItems()) > 0 }, func() {
			open := func() bool { return c.inboxOpen.Get() }
			ui.Row().Style(
				s.Height(U26),
				s.Padding(0, U10),
				s.Gap(U6),
				s.Radius(PillRadius),
				s.Background(func() s.Color {
					if open() {
						return ColBadgeNewBg
					}
					return ColBadgeNewSoft
				}),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Y(-2)),
				s.Pressed(s.Scale(0.96)),
				ui.Animate(&ui.Transition{Animation: AnimPop, Pose: true, Colors: true}),
			).OnClick(func() {
				c.inboxOpen.Set(!c.inboxOpen.Peek())
				c.inboxIdx.Set(0)
				c.page.Set(0)
				c.selectedIdx.Set(0)
			}).Children(func() {
				ui.Show(func() bool { return !open() }, func() {
					ui.Box().Style(s.Size(U6), s.Radius(PillRadius), s.Background(ColBadgeNewBg), s.NoShrink(true))
				})
				ui.Show(open, func() {
					pulsingDot(U6, s.Hex("#FFFFFF"), 1400*time.Millisecond)
				})
				ui.Text(func() string {
					return fmt.Sprintf("%s %d", c.t("新增"), len(c.newItems()))
				}).Style(
					s.FontSize(FsCaption),
					s.FontWeight(s.Semibold),
					s.NoWrap(true),
					s.TextColor(func() s.Color {
						if open() {
							return s.Hex("#FFFFFF")
						}
						return ColBadgeNewText
					}),
					ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
				)
			})
		})

		// Total item counter (with directory truncation notice or drive search status)
		ui.Text(func() string {
			if dv := c.dirView.Get(); dv != nil {
				n := len(c.filteredDirEntries(dv, c.dirFilter.Get()))
				if dv.Listing.Truncated {
					return fmt.Sprintf("%s %d %s · %s %d %s", c.t("共"), dv.Listing.Total, c.t("项"), c.t("仅显示前"), len(dv.Listing.Entries), c.t("项"))
				}
				return fmt.Sprintf("%s %d %s", c.t("共"), n, c.t("项"))
			}
			n := len(c.results.Get())
			if c.driveMerged.Get() && c.driveTotal.Get() > DriveResultLimit {
				return fmt.Sprintf("%s %d · %s %d", c.t("显示"), n, c.t("磁盘命中"), c.driveTotal.Get())
			}

			return fmt.Sprintf("%s %d %s", c.t("共"), n, c.t("项"))
		}).Style(s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.NoWrap(true))

		ui.Box().Style(s.Grow(1))

		// A different result slice often leaves every page control unchanged.
		type pager struct{ current, total int }
		ui.DynamicOn(func() pager {
			total := len(c.results.Get())
			ps := c.pageSize()
			if dv := c.dirView.Get(); dv != nil {
				total = len(c.filteredDirEntries(dv, c.dirFilter.Get()))
				ps = pageSizeFull
			}
			pages := max(1, (total+ps-1)/ps)
			cur := min(pages-1, max(0, c.page.Get()))
			return pager{cur, pages}
		}, func(p pager) {
			cur, pages := p.current, p.total
			if pages <= 1 {
				return
			}
			// Windowed clickable dots (up to 7 dots, active dot morphs into 18x6 elongated pill!)
			const maxDots = 7
			startDot := max(0, cur-maxDots/2)
			endDot := min(pages, startDot+maxDots)
			if endDot-startDot < maxDots {
				startDot = max(0, endDot-maxDots)
			}

			ui.Row().Style(
				s.Height(U26),
				s.Padding(0, U6),
				s.Gap(U6),
				s.Radius(PillRadius),
				s.Background(ColSurfaceSubtle),
				s.Align(s.Center),
				s.NoShrink(true),
			).Children(func() {
				ui.Box().Group().Style(
					s.Size(U20),
					s.Radius(PillRadius),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(ColSurfaceHover), s.Scale(1.1)),
					s.Pressed(s.Scale(0.9)),
					ui.Animate(&ui.Transition{Animation: AnimPop, Colors: true, Pose: true}),
				).OnClick(func() { c.flipPage(-1) }).Children(func() {
					ui.Icon(IconChevronLeft).Style(
						s.FontSize(12),
						s.TextColor(ColTextSecondary),
						s.GroupHover(s.X(-2), s.TextColor(ColTextPrimary)),
						ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
					)
				})

				ui.Row().Style(s.Gap(U4), s.Align(s.Center)).Children(func() {
					for p := startDot; p < endDot; p++ {
						pageIdx := p
						isCur := pageIdx == cur
						w := U6
						bg := ColDotInactive
						if isCur {
							w = U18
							bg = ColAccentSolid
						}
						ui.Box().Style(
							s.Width(w),
							s.Height(U6),
							s.Radius(PillRadius),
							s.Background(bg),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(ColDotHover)),
							ui.Animate(&ui.Transition{Animation: AnimSeg, Size: true, Colors: true}),
						).OnClick(func() { c.goToPage(pageIdx) })
					}
				})

				ui.Text(fmt.Sprintf("%d / %d", cur+1, pages)).Style(
					s.FontSize(FsCaption),
					s.FontWeight(s.Semibold),
					s.TextColor(ColTextPrimary),
					s.NoWrap(true),
				)

				ui.Box().Group().Style(
					s.Size(U20),
					s.Radius(PillRadius),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(ColSurfaceHover), s.Scale(1.1)),
					s.Pressed(s.Scale(0.9)),
					ui.Animate(&ui.Transition{Animation: AnimPop, Colors: true, Pose: true}),
				).OnClick(func() { c.flipPage(1) }).Children(func() {
					ui.Icon(IconChevronRight).Style(
						s.FontSize(12),
						s.TextColor(ColTextSecondary),
						s.GroupHover(s.X(2), s.TextColor(ColTextPrimary)),
						ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
					)
				})
			})
		})
	})
}

func (c *Controller) pillButton(label func() string, onClick func()) {
	ui.Box().Style(
		s.Height(U26),
		s.Padding(0, U10),
		s.Radius(PillRadius),
		s.Background(ColSurfaceSubtle),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(ColSurfaceHover)),
		s.Pressed(s.Scale(0.96)),
		ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true, Pose: true}),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(FsCaption), s.FontWeight(s.Medium), s.TextColor(ColTextPrimary), s.NoWrap(true))
	})
}
