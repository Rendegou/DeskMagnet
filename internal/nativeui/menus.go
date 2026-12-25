package nativeui

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
)

type ContextMenuKind string

const (
	CtxFolder   ContextMenuKind = "folder"
	CtxSystem   ContextMenuKind = "system"
	CtxTag      ContextMenuKind = "tag"
	CtxItem     ContextMenuKind = "item"
	CtxDirEntry ContextMenuKind = "dir_entry"
)

type ContextMenuState struct {
	Kind       ContextMenuKind
	AnchorX    float32
	AnchorY    float32
	Folder     desktop.FolderEntry
	SystemKind string // "pc" | "explorer" | "recycle"
	TagID      string
	Item       search.SearchResult
	DirEntry   desktop.DirectoryEntry
}

// Calibrated matte architectural hue gradient matching src/styles/main.css (.hue-slider).
var matteHueGradient = ui.LinearGradient{
	Angle: 90,
	Stops: []ui.GradientStop{
		{Color: s.Hex("#E06461"), At: 0.00},
		{Color: s.Hex("#E2984A"), At: 0.16},
		{Color: s.Hex("#B4B852"), At: 0.32},
		{Color: s.Hex("#4EAB7C"), At: 0.48},
		{Color: s.Hex("#3E9AD8"), At: 0.64},
		{Color: s.Hex("#6B6BE0"), At: 0.80},
		{Color: s.Hex("#D666A8"), At: 0.94},
		{Color: s.Hex("#E06461"), At: 1.00},
	},
}

func (c *Controller) openContextMenu(st ContextMenuState) {
	c.railTooltip.Set(RailTooltipState{})
	c.ctxMenu.Set(&st)
}

func (c *Controller) closeContextMenu() {
	if c.ctxMenu.Peek() != nil {
		c.ctxMenu.Set(nil)
	}
}

func (c *Controller) ctxMenuDimensions(st *ContextMenuState) (w, h float32) {
	w = 256
	switch st.Kind {
	case CtxFolder:
		return 258, 456
	case CtxTag:
		tag, ok := c.tagByID(st.TagID, true)
		if ok && !tag.Builtin {
			return 254, 224
		}
		return 254, 182
	case CtxSystem:
		switch st.SystemKind {
		case "pc":
			return 236, 326
		case "explorer":
			return 236, 260
		default:
			return 236, 164
		}
	case CtxItem:
		if st.Item.Category == "disk" {
			if st.Item.Kind == desktop.KindFolder {
				return 244, 198
			}
			return 244, 166
		}
		extra := float32(0)
		if st.Item.Kind == desktop.KindFolder {
			extra = 62
		}
		if len(c.tags.Peek()) > 5 {
			extra += 28
		}
		return 258, 316 + extra
	case CtxDirEntry:
		if st.DirEntry.IsDir {
			return 244, 228
		}
		return 244, 166
	default:
		return w, 240
	}
}

// buildContextMenuOverlay renders DeskMagnet's custom viewport-clamped matte GPU context menu
// with ZERO scrollbars, ZERO system blue highlights, and clean rail/cursor offset placement.
func (c *Controller) buildContextMenuOverlay() {
	ui.Show(func() bool { return c.ctxMenu.Get() != nil }, func() {
		st := c.ctxMenu.Get()
		if st == nil {
			return
		}
		winW, winH := float32(912), float32(576)
		if c.rootEl.Valid() {
			if b := c.rootEl.LayoutBounds(); b.W > 100 && b.H > 100 {
				winW, winH = b.W, b.H
			}
		}
		menuW, estH := c.ctxMenuDimensions(st)

		const margin float32 = 14
		var left, top float32
		if st.Kind == CtxFolder || st.Kind == CtxSystem {
			// Open cleanly to the right of the left rail so sidebar icons and labels are never covered.
			railW := U76
			if c.railExpanded.Peek() {
				railW = U236
			}
			left = railW + U16
			top = st.AnchorY - 16
		} else {
			left = st.AnchorX + 16
			top = st.AnchorY + 8
			if left+menuW+margin > winW {
				left = st.AnchorX - menuW - 16
			}
		}
		if left < margin {
			left = margin
		}
		if left+menuW+margin > winW {
			left = max(margin, winW-menuW-margin)
		}

		if top+estH+margin > winH {
			top = winH - estH - margin
		}
		if top < margin {
			top = margin
		}

		// Full-window transparent click-outside catcher (left or right click closes)
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0),
			s.Right(0),
			s.Bottom(0),
			s.Left(0),
			s.Background(s.Transparent),
		).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				c.closeContextMenu()
			}
		})

		// Floating matte architectural menu surface (20px radius, zero scrollbars)
		ui.Column().Style(
			s.Position(s.Absolute),
			s.Left(left),
			s.Top(top),
			s.Width(menuW),
			s.Padding(U8),
			s.Gap(U2),
			s.Radius(U20),
			s.Background(ColPopoverBg),
			s.BorderWidth(1),
			s.BorderColor(ColPopoverBorder),
			s.Shadow(s.BoxShadow{Y: U12, Blur: U32, Color: ColPopoverShadow}),
			ui.Animate(&ui.Transition{Animation: AnimFast, Opacity: true, Pose: true}),
			s.Enter(s.Opacity(0), s.X(-U6), s.Scale(0.96)),
			s.Exit(s.Opacity(0)),
		).Children(func() {
			switch st.Kind {
			case CtxFolder:
				c.renderFolderContextMenu(st.Folder)
			case CtxSystem:
				c.renderSystemContextMenu(st.SystemKind)
			case CtxTag:
				c.renderTagContextMenu(st.TagID)
			case CtxItem:
				c.renderItemContextMenu(st.Item)
			case CtxDirEntry:
				c.renderDirEntryContextMenu(st.DirEntry)
			}
		})
	})
}

func (c *Controller) ctxMenuHeader(title, meta, dotHex string) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(U4, U10),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(U8),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(U6), s.Grow(1)).Children(func() {
			if dotHex != "" {
				ui.Box().Style(
					s.Size(U8),
					s.Radius(PillRadius),
					s.Background(ParseHexColor(dotHex, s.Hex("#3B82F6"))),
					s.BorderWidth(1),
					s.BorderColor(s.RGBA(255, 255, 255, 0.72)),
					s.NoShrink(true),
				)
			}
			ui.Text(title).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Semibold),
				s.TextColor(ColTextSecondary),
				s.SingleLine(true),
			)
		})
		if meta != "" {
			ui.Text(meta).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Semibold),
				s.TextColor(ColTextPrimary),
				s.NoWrap(true),
			)
		}
	})
}

func (c *Controller) ctxMenuSep() {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(1),
		s.Background(ColRailDivider),
		s.Margin(U4, U8),
	)
}

func (c *Controller) ctxMenuRow(icon *ui.SVG, label string, danger, disabled bool, onClick func()) {
	fg := ColTextPrimary
	iconFg := ColTextSecondary
	hoverBg := ColSurfaceHover
	if danger {
		fg = ColDangerFg
		iconFg = ColDangerFg
		hoverBg = ColDangerBg
	}
	if disabled {
		fg = ColTextMuted
		iconFg = ColTextMuted
	}

	row := ui.Row().Group().Style(
		s.Width(s.Fill),
		s.Height(U28),
		s.Align(s.Center),
		s.Gap(U8),
		s.Padding(0, U10),
		s.Radius(U10),
		s.Background(s.Transparent),
		s.When(func() bool { return !disabled },
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(hoverBg)),
			s.Pressed(s.Background(ColSurfaceActive), s.Scale(0.985)),
		),
		ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true, Pose: true}),
	)
	if !disabled && onClick != nil {
		row.OnClick(func() {
			c.closeContextMenu()
			onClick()
		})
	}
	row.Children(func() {
		if icon != nil {
			hoverAttr := s.GroupHover(s.Scale(1.12))
			switch icon {
			case IconSparkles:
				hoverAttr = s.GroupHover(s.Rotate(14), s.Scale(1.14))
			case IconPin:
				hoverAttr = s.GroupHover(s.Rotate(-14), s.Y(-1))
			case IconTrash:
				hoverAttr = s.GroupHover(s.Rotate(-10), s.Scale(1.10))
			case IconSettings:
				hoverAttr = s.GroupHover(s.Rotate(60))
			case IconDownload:
				hoverAttr = s.GroupHover(s.Y(1.5))
			}
			ui.Icon(icon).Style(
				s.FontSize(14),
				s.TextColor(iconFg),
				s.NoShrink(true),
				s.Origin(0.5, 0.5),
				s.When(func() bool { return !disabled }, hoverAttr),
				ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
			)
		}
		ui.Text(label).Style(
			s.FontSize(FsUI),
			s.FontWeight(s.Medium),
			s.TextColor(fg),
			s.SingleLine(true),
			s.Grow(1),
		)
	})
}

func (c *Controller) renderFolderContextMenu(folder desktop.FolderEntry) {
	c.ctxMenuHeader(folder.Name, fmt.Sprintf("%d %s", folder.ItemCount, c.tPeek("项")), folder.Color)
	c.ctxMenuRow(IconExternalLink, c.tPeek("在资源管理器中打开"), false, false, func() {
		go func() { _ = c.backend.OpenFolderInExplorer(folder.ID) }()
	})
	c.ctxMenuRow(IconFolder, c.tPeek("进入文件夹"), false, false, func() {
		c.openDirectory(folder.Path, folder.Name)
	})
	c.ctxMenuRow(IconEye, c.tPeek("定位到桌面位置"), false, false, func() {
		go func() { _ = c.backend.RevealItem(folder.ID) }()
	})
	c.ctxMenuSep()
	pinLbl := c.tPeek("置顶到磁轨前排")
	if folder.Pinned {
		pinLbl = c.tPeek("取消置顶")
	}
	c.ctxMenuRow(IconPin, pinLbl, false, false, func() {
		go func() {
			pinned, _ := c.backend.TogglePin(folder.ID)
			if pinned {
				c.OnToast(c.tPeek("已置顶"))
			} else {
				c.OnToast(c.tPeek("已取消置顶"))
			}
		}()
	})
	c.ctxMenuRow(IconSparkles, c.tPeek("自定义贴纸 / 简称与 Emoji…"), false, false, func() {
		c.editingFolderID.Set(folder.ID)
	})
	c.ctxMenuRow(IconEdit, c.tPeek("重命名文件夹…"), false, false, func() {
		c.renamingFolder.Set(folder.Path)
	})
	c.ctxMenuSep()
	c.renderEmbeddedEnamelPalette(folder.ColorKey, folder.Color, 224, func(key, hex string) {
		val := key
		if val == "" {
			val = hex
		}
		go func() {
			_ = c.backend.SetFolderStyle(folder.ID, "__keep__", val)
			if key != "" {
				for _, sw := range FolderPalette {
					if sw.Key == key {
						c.OnToast(c.tPeek("磁贴配色") + " · " + c.tPeek(sw.ZhKey))
						return
					}
				}
			}
		}()
	})
	c.ctxMenuSep()
	c.ctxMenuRow(IconCopy, c.tPeek("复制完整路径"), false, false, func() {
		go func() {
			_ = c.backend.CopyPath(folder.ID)
			c.OnToast(c.tPeek("已复制完整路径"))
		}()
	})
	c.ctxMenuRow(IconTrash, c.tPeek("移至回收站…"), true, false, func() {
		go func() {
			if ok, _ := c.backend.TrashItem(folder.ID); ok {
				c.OnToast(c.tPeek("已移至回收站"))
			}
		}()
	})
}

func (c *Controller) renderSystemContextMenu(kind string) {
	switch kind {
	case "pc":
		c.ctxMenuHeader(c.tPeek("此电脑"), c.tPeek("系统工具"), "")
		c.ctxMenuRow(IconMonitor, c.tPeek("打开此电脑"), false, false, func() { go func() { _ = c.backend.RunSystemAction("pc_open") }() })
		c.ctxMenuRow(IconLaptop, c.tPeek("系统属性 / 关于本机"), false, false, func() { go func() { _ = c.backend.RunSystemAction("pc_about") }() })
		c.ctxMenuRow(IconLayers, c.tPeek("存储空间管理"), false, false, func() { go func() { _ = c.backend.RunSystemAction("pc_storage") }() })
		c.ctxMenuSep()
		c.ctxMenuRow(IconSliders, c.tPeek("设备管理器"), false, false, func() { go func() { _ = c.backend.RunSystemAction("pc_devmgmt") }() })
		c.ctxMenuRow(IconLayoutGrid, c.tPeek("磁盘管理"), false, false, func() { go func() { _ = c.backend.RunSystemAction("pc_diskmgmt") }() })
		c.ctxMenuRow(IconSparkles, c.tPeek("任务管理器"), false, false, func() { go func() { _ = c.backend.RunSystemAction("pc_taskmgr") }() })
		c.ctxMenuSep()
		c.ctxMenuRow(IconSettings, c.tPeek("控制面板"), false, false, func() { go func() { _ = c.backend.RunSystemAction("pc_control") }() })
		c.ctxMenuRow(IconKeyboard, c.tPeek("打开终端"), false, false, func() { go func() { _ = c.backend.RunSystemAction("pc_terminal") }() })
	case "explorer":
		c.ctxMenuHeader(c.tPeek("资源管理器"), c.tPeek("快捷位置"), "")
		c.ctxMenuRow(IconLayers, c.tPeek("打开资源管理器"), false, false, func() { go func() { _ = c.backend.RunSystemAction("exp_open") }() })
		c.ctxMenuSep()
		c.ctxMenuRow(IconDownload, c.tPeek("下载文件夹"), false, false, func() { go func() { _ = c.backend.RunSystemAction("exp_downloads") }() })
		c.ctxMenuRow(IconFolder, c.tPeek("文档文件夹"), false, false, func() { go func() { _ = c.backend.RunSystemAction("exp_documents") }() })
		c.ctxMenuRow(IconSparkles, c.tPeek("图片文件夹"), false, false, func() { go func() { _ = c.backend.RunSystemAction("exp_pictures") }() })
		c.ctxMenuSep()
		c.ctxMenuRow(IconMonitor, c.tPeek("桌面原始目录"), false, false, func() { go func() { _ = c.backend.RunSystemAction("exp_desktop") }() })
		c.ctxMenuRow(IconLayoutGrid, c.tPeek("用户主目录"), false, false, func() { go func() { _ = c.backend.RunSystemAction("exp_home") }() })
	case "recycle":
		info := c.backend.GetRecycleBinInfo()
		meta := c.tPeek("已空")
		if info.Items > 0 {
			meta = fmt.Sprintf("%d %s", info.Items, c.tPeek("项"))
		}
		c.ctxMenuHeader(c.tPeek("回收站"), meta, "")
		c.ctxMenuRow(IconFolder, c.tPeek("打开回收站"), false, false, func() { go func() { _ = c.backend.RunSystemAction("bin_open") }() })
		c.ctxMenuRow(IconLayers, c.tPeek("存储感知设置"), false, false, func() { go func() { _ = c.backend.RunSystemAction("bin_storage") }() })
		c.ctxMenuSep()
		if info.Items <= 0 {
			c.ctxMenuRow(IconTrash, c.tPeek("回收站已空"), false, true, nil)
		} else {
			lbl := fmt.Sprintf("%s (%d %s)", c.tPeek("清空回收站…"), info.Items, c.tPeek("项"))
			c.ctxMenuRow(IconTrash, lbl, true, false, func() {
				go func() {
					if ok, _ := c.backend.EmptyRecycleBin(); ok {
						c.OnToast(c.tPeek("回收站已清空"))
					}
				}()
			})
		}
	}
}

func (c *Controller) renderTagContextMenu(tid string) {
	tag, ok := c.tagByID(tid, true)
	if !ok {
		return
	}
	c.ctxMenuHeader(c.tagLabelPeek(tag), c.tPeek("标签配色"), tag.Color)
	c.renderEmbeddedEnamelPalette(tag.ColorKey, tag.Color, 222, func(key, hex string) {
		next := slices.Clone(c.tags.Peek())
		for i := range next {
			if next[i].ID == tid {
				if key != "" {
					col, dark := LookupPaletteColor(key)
					next[i].ColorKey = key
					next[i].Color = col
					next[i].Dark = dark
				} else if hex != "" {
					next[i].ColorKey = ""
					next[i].Color = hex
					next[i].Dark = DarkenHex(hex)
				}
				break
			}
		}
		c.persistTags(next)
	})
	if !tag.Builtin {
		c.ctxMenuSep()
		c.ctxMenuRow(IconTrash, c.tPeek("删除标签"), true, false, func() {
			cur := slices.Clone(c.tags.Peek())
			filtered := make([]config.DesktopTag, 0, len(cur))
			for _, x := range cur {
				if x.ID != tid {
					filtered = append(filtered, x)
				}
			}
			c.persistTags(filtered)
			if c.category.Peek() == tid {
				c.category.Set("all")
				c.page.Set(0)
				c.selectedIdx.Set(0)
				c.refreshResults()
			}
			c.showToast(c.tPeek("已删除标签") + " · " + c.tagLabelPeek(tag))
		})
	}
}

func (c *Controller) renderItemContextMenu(item search.SearchResult) {
	if item.Category == "disk" {
		c.ctxMenuHeader(item.Name, c.tPeek("已索引磁盘"), item.BadgeColor)
		c.ctxMenuRow(IconExternalLink, c.tPeek("打开"), false, false, func() {
			if item.Kind == desktop.KindFolder {
				c.openDirectory(item.Path, item.Name)
			} else {
				go func() { _ = c.backend.OpenPath(item.Path) }()
			}
		})
		if item.Kind == desktop.KindFolder {
			c.ctxMenuRow(IconFolder, c.tPeek("在资源管理器中打开"), false, false, func() {
				go func() { _ = c.backend.OpenPath(item.Path) }()
			})
		}
		c.ctxMenuRow(IconEye, c.tPeek("在资源管理器中定位"), false, false, func() {
			go func() { _ = c.backend.RevealPath(item.Path) }()
		})
		c.ctxMenuSep()
		c.ctxMenuRow(IconCopy, c.tPeek("复制完整路径"), false, false, func() {
			go func() {
				_ = c.backend.CopyRawPath(item.Path)
				c.OnToast(c.tPeek("已复制完整路径"))
			}()
		})
		return
	}

	c.ctxMenuHeader(item.Name, item.Ext, item.BadgeColor)
	c.ctxMenuRow(IconExternalLink, c.tPeek("打开"), false, false, func() { c.activateItem(item) })
	if item.Kind == desktop.KindFolder {
		c.ctxMenuRow(IconFolder, c.tPeek("在资源管理器中打开"), false, false, func() {
			go func() { _ = c.backend.OpenPath(item.Path) }()
		})
		c.ctxMenuRow(IconEdit, c.tPeek("重命名文件夹…"), false, false, func() {
			c.renamingFolder.Set(item.Path)
		})
	}
	c.ctxMenuRow(IconEye, c.tPeek("在资源管理器中定位"), false, false, func() {
		go func() { _ = c.backend.RevealItem(item.ID) }()
	})
	c.ctxMenuSep()
	pinLbl := c.tPeek("置顶磁贴")
	if item.Pinned {
		pinLbl = c.tPeek("取消置顶")
	}
	c.ctxMenuRow(IconPin, pinLbl, false, false, func() {
		go func() {
			pinned, _ := c.backend.TogglePin(item.ID)
			if pinned {
				c.OnToast(c.tPeek("已置顶"))
			} else {
				c.OnToast(c.tPeek("已取消置顶"))
			}
		}()
	})

	// Inline quick-category pill strip matching original .ctx-cat-pills (one-click, no awkward submenu)
	ui.Column().Style(s.Width(s.Fill), s.Padding(U4, U8), s.Gap(U6)).Children(func() {
		ui.Text(c.tPeek("快速归类")).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextSecondary))
		ui.Row().Style(s.Width(s.Fill), s.Gap(U4), s.Wrap(true)).Children(func() {
			for _, tg := range c.tags.Peek() {
				tag := tg
				isCur := item.Category == tag.ID
				ui.Row().Style(
					s.Height(U22),
					s.Padding(0, U8),
					s.Gap(U4),
					s.Radius(PillRadius),
					s.Align(s.Center),
					s.Cursor(s.CursorPointer),
					s.Background(func() s.Color {
						if isCur {
							return ColAccentSolid
						}
						return ColSurfaceSubtle
					}),
					s.When(func() bool { return !isCur }, s.Hover(s.Background(ColSurfaceHover))),
				).OnClick(func() {
					c.closeContextMenu()
					go func() {
						_ = c.backend.SetItemCategory(item.ID, tag.ID)
						c.OnToast(c.tPeek("已归类") + " · " + c.tagLabelPeek(tag))
					}()
				}).Children(func() {
					ui.Box().Style(
						s.Size(U6),
						s.Radius(PillRadius),
						s.Background(ParseHexColor(tag.Color, s.Hex("#3B82F6"))),
					)
					ui.Text(c.tagLabelPeek(tag)).Style(
						s.FontSize(FsCaption),
						s.FontWeight(s.Medium),
						s.TextColor(func() s.Color {
							if isCur {
								return ColAccentFg
							}
							return ColTextSecondary
						}),
					)
				})
			}
		})
	})

	c.ctxMenuSep()
	c.ctxMenuRow(IconCopy, c.tPeek("复制完整路径"), false, false, func() {
		go func() {
			_ = c.backend.CopyPath(item.ID)
			c.OnToast(c.tPeek("已复制完整路径"))
		}()
	})
	c.ctxMenuRow(IconTrash, c.tPeek("移至回收站…"), true, false, func() {
		go func() {
			if ok, _ := c.backend.TrashItem(item.ID); ok {
				c.OnToast(c.tPeek("已移至回收站"))
			}
		}()
	})
}

func (c *Controller) renderDirEntryContextMenu(e desktop.DirectoryEntry) {
	c.ctxMenuHeader(e.Name, e.Ext, "")
	c.ctxMenuRow(IconExternalLink, c.tPeek("打开"), false, false, func() {
		if e.IsDir {
			c.openDirectory(e.Path, e.Name)
		} else {
			go func() { _ = c.backend.OpenPath(e.Path) }()
		}
	})
	if e.IsDir {
		c.ctxMenuRow(IconFolder, c.tPeek("在资源管理器中打开"), false, false, func() {
			go func() { _ = c.backend.OpenPath(e.Path) }()
		})
		c.ctxMenuRow(IconEdit, c.tPeek("重命名文件夹…"), false, false, func() {
			c.renamingFolder.Set(e.Path)
		})
	}
	c.ctxMenuRow(IconEye, c.tPeek("在资源管理器中定位"), false, false, func() {
		go func() { _ = c.backend.RevealPath(e.Path) }()
	})
	c.ctxMenuSep()
	c.ctxMenuRow(IconCopy, c.tPeek("复制完整路径"), false, false, func() {
		go func() {
			_ = c.backend.CopyRawPath(e.Path)
			c.OnToast(c.tPeek("已复制完整路径"))
		}()
	})
}

// buildEnamelSwatchGrid renders DeskMagnet's signature 6x2 circular 3D white-rimmed
// die-cut enamel fridge-magnet color discs with physical dark base shadows.
func (c *Controller) buildEnamelSwatchGrid(
	curKey *ui.Signal[string],
	curHex *ui.Signal[string],
	hoverName *ui.Signal[string],
	chipSize float32,
	onPick func(sw PaletteSwatch),
) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Columns(s.Repeat(6, s.Fr(1))),
		s.Gap(U6),
		s.Padding(U2, U2),
	).Children(func() {
		for _, sw := range FolderPalette {
			swatch := sw
			isActive := func() bool {
				return (curKey != nil && curKey.Get() == swatch.Key) ||
					(curHex != nil && strings.EqualFold(curHex.Get(), swatch.Color))
			}
			chipColor := ParseHexColor(swatch.Color, s.Hex("#3B82F6"))
			chipDark := ParseHexColor(swatch.Dark, s.Hex("#2563EB"))

			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(chipSize+U4),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Box().Style(
					s.Size(chipSize),
					s.Radius(PillRadius),
					s.Background(chipColor),
					s.BorderWidth(2),
					s.BorderColor(s.Hex("#FFFFFF")),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Shadow(
						s.BoxShadow{Y: U2, Blur: 0, Color: chipDark},
						s.BoxShadow{Y: U4, Blur: U8, Color: s.RGBA(18, 22, 30, 0.28)},
					),
					s.Hover(s.Y(-U2), s.Scale(1.16)),
					s.Pressed(s.Scale(0.92)),
					s.When(isActive, s.Scale(1.12)),
					ui.Animate(&ui.Transition{Animation: AnimSnap, Pose: true}),
				).OnHover(func(in bool) {
					if hoverName == nil {
						return
					}
					if in {
						hoverName.Set(c.tPeek(swatch.ZhKey))
					} else {
						hoverName.Set("")
					}
				}).OnClick(func() {
					if onPick != nil {
						onPick(swatch)
					}
				}).Children(func() {
					ui.Show(isActive, func() {
						ui.Icon(IconCheck).Style(s.FontSize(11), s.TextColor(s.Hex("#FFFFFF")))
					})
				})
			})
		}
	})
}

// buildMatteHueSlider renders a single unified matte architectural rainbow hue track
// with a floating white-rimmed circular orb thumb filled with the live selected color.
func (c *Controller) buildMatteHueSlider(
	hueSig *ui.Signal[float64],
	curHex *ui.Signal[string],
	fallbackWidth float32,
	onHueChange func(h float64, hex string),
) {
	const thumbSize float32 = 18
	const trackHeight float32 = 12
	const hitHeight float32 = 24

	var trackEl ui.Element
	updateAt := func(localX float32) {
		w := fallbackWidth
		if trackEl.Valid() {
			if bw := trackEl.LayoutBounds().W; bw > thumbSize {
				w = bw
			}
		}
		usable := max(float32(1), w-thumbSize)
		frac := (localX - thumbSize/2) / usable
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		h := math.Round(float64(frac) * 359)
		hex := MatteHexFromHue(h)
		hueSig.Set(h)
		if curHex != nil {
			curHex.Set(hex)
		}
		if onHueChange != nil {
			onHueChange(h, hex)
		}
	}

	trackEl = ui.Box().Group().Style(
		s.Width(s.Fill),
		s.Height(hitHeight),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
	).OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		if ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove {
			updateAt(ev.X)
		}
	}).Children(func() {
		ui.Box().PassThrough(true).Style(
			s.Width(s.Fill),
			s.Height(trackHeight),
			s.Radius(PillRadius),
			ui.GradientFill(&matteHueGradient),
			s.BorderWidth(1),
			s.BorderColor(ColInputBorder),
			s.Shadow(s.BoxShadow{Y: 1, Blur: U4, Color: s.RGBA(0, 0, 0, 0.16)}),
		)

		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Top((hitHeight-thumbSize)/2),
			s.Left(func() s.Length {
				w := fallbackWidth
				if trackEl.Valid() {
					if bw := trackEl.LayoutBounds().W; bw > thumbSize {
						w = bw
					}
				}
				frac := float32(hueSig.Get() / 359.0)
				if frac < 0 {
					frac = 0
				} else if frac > 1 {
					frac = 1
				}
				return s.Px(frac * max(0, w-thumbSize))
			}),
			s.Size(thumbSize),
			s.Radius(PillRadius),
			s.Background(func() s.Color {
				if curHex != nil && curHex.Get() != "" {
					return ParseHexColor(curHex.Get(), ParseHexColor(MatteHexFromHue(hueSig.Get()), s.Hex("#3B82F6")))
				}
				return ParseHexColor(MatteHexFromHue(hueSig.Get()), s.Hex("#3B82F6"))
			}),
			s.BorderWidth(2.5),
			s.BorderColor(s.Hex("#FFFFFF")),
			s.Shadow(s.BoxShadow{Y: U2, Blur: U6, Color: s.RGBA(18, 22, 30, 0.36)}),
			s.GroupHover(s.Scale(1.14)),
			ui.Animate(&ui.Transition{Animation: AnimSnap, Pose: true}),
		)
	})
}

func (c *Controller) renderEmbeddedEnamelPalette(
	activeKey, activeHex string,
	fallbackWidth float32,
	onPick func(key, hex string),
) {
	curKey := ui.NewSignal(activeKey)
	curHex := ui.NewSignal(activeHex)
	hoverName := ui.NewSignal("")
	hueSig := ui.NewSignal(HueFromHex(activeHex))

	var hueMu sync.Mutex
	var hueTimer *time.Timer
	scheduleHuePick := func(hex string) {
		hueMu.Lock()
		if hueTimer != nil {
			hueTimer.Stop()
		}
		hueTimer = time.AfterFunc(60*time.Millisecond, func() {
			onPick("", hex)
		})
		hueMu.Unlock()
	}

	resolvedName := func() string {
		if hn := hoverName.Get(); hn != "" {
			return hn
		}
		ak := curKey.Get()
		ah := strings.ToUpper(curHex.Get())
		for _, sw := range FolderPalette {
			if sw.Key == ak || strings.EqualFold(sw.Color, ah) {
				return c.t(sw.ZhKey)
			}
		}
		if ah != "" {
			return ah
		}
		return c.t("晴空蓝")
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(U4, U8),
		s.Gap(U4),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return c.t("冰箱贴色盘") }).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Semibold),
				s.TextColor(ColTextSecondary),
			)
			ui.Text(resolvedName).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Semibold),
				s.TextColor(ColTextPrimary),
			)
		})

		c.buildEnamelSwatchGrid(curKey, curHex, hoverName, U24, func(sw PaletteSwatch) {
			curKey.Set(sw.Key)
			curHex.Set(sw.Color)
			hueSig.Set(HueFromHex(sw.Color))
			onPick(sw.Key, sw.Color)
		})

		c.buildMatteHueSlider(hueSig, curHex, fallbackWidth, func(_ float64, hex string) {
			curKey.Set("")
			hoverName.Set(hex)
			scheduleHuePick(hex)
		})
	})
}
