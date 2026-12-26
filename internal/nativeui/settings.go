package nativeui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/config"
	"deskmagnet/internal/driveindex"
)

type settingsTabActiveKey struct{}

func (c *Controller) buildSettingsView() {
	tabs := []struct {
		idx   int
		label string
		icon  *ui.SVG
	}{
		{0, "常规与快捷键", IconKeyboard},
		{1, "外观与桌面", IconSliders},
		{2, "磁盘索引", IconLayers},
		{3, "语言与更新", IconGlobe},
	}

	// Header bar: only the title and flexible spacer carry DragWindow so tab clicks
	// and the back button never collide with window-drag hit testing.
	ui.Row().Style(
		s.Height(U36),
		s.Align(s.Center),
		s.Gap(U8),
		s.Width(s.Fill),
	).Children(func() {
		ui.Box().DragWindow().OnWindowDoubleClick(c.backend.ResetPosition).Style(
			s.Height(s.Fill),
			s.Align(s.Center),
			s.NoShrink(true),
		).Children(func() {
			ui.Text(func() string { return c.t("偏好设置") }).Style(
				s.FontSize(FsTitle),
				s.FontWeight(s.Semibold),
				s.Balance(true),
				s.TextColor(ColTextPrimary),
				s.NoWrap(true),
			)
		})

		ui.Row().Style(
			s.Padding(U4),
			s.Gap(U2),
			s.Radius(PillRadius),
			s.Background(ColSurfaceSubtle),
			s.Align(s.Center),
			s.NoShrink(true),
		).Children(func() {
			for _, tb := range tabs {
				tid := tb.idx
				tz := tb.label
				ticon := tb.icon
				active := func() bool { return c.settingsTab.Get() == tid }
				ui.Row().Group().Style(
					s.Height(U26),
					s.Padding(0, U10),
					s.Gap(U4),
					s.Radius(PillRadius),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.When(func() bool { return !active() }, s.Hover(s.Background(ColSurfaceHover))),
					ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true}),
				).OnClick(func() {
					c.settingsTab.Set(tid)
					if tid == 2 {
						go func() {
							st := c.backend.GetDriveStatuses()
							c.OnDrives(st)
						}()
					}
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
								Match:     settingsTabActiveKey{},
								Position:  true,
								Size:      true,
							}),
						)
					})
					ui.Icon(ticon).Style(
						s.FontSize(FsUI),
						s.NoShrink(true),
						s.GroupHover(s.Scale(1.14)),
						ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
						s.TextColor(func() s.Color {
							if active() {
								return ColAccentFg
							}
							return ColTextSecondary
						}),
					)
					ui.Text(func() string { return c.t(tz) }).Style(
						s.FontSize(FsCaption),
						s.FontWeight(s.Medium),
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
		})

		ui.Box().DragWindow().OnWindowDoubleClick(c.backend.ResetPosition).Style(s.Grow(1), s.Height(s.Fill))
		ui.Row().Group().Style(
			s.Height(U26),
			s.Padding(0, U10),
			s.Gap(U4),
			s.Radius(PillRadius),
			s.Background(ColSurfaceSubtle),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(ColSurfaceHover)),
			s.Pressed(s.Scale(0.96)),
			ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true, Pose: true}),
		).OnClick(func() { c.setView("all") }).Children(func() {
			ui.Icon(IconArrowLeft).Style(
				s.FontSize(FsUI),
				s.TextColor(ColTextSecondary),
				s.GroupHover(s.X(-2.5), s.TextColor(ColTextPrimary)),
				ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
			)
			ui.Text(func() string { return c.t("返回桌面") }).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Medium),
				s.TextColor(ColTextPrimary),
				s.NoWrap(true),
			)
		})
	})

	// Tab body — strictly zero scrollbars, proportional compact density across all 4 tabs
	// at both collapsed (76px) and expanded (236px) rail widths.
	ui.Column().Style(
		s.Grow(1),
		s.Width(s.Fill),
		s.Gap(U8),
		s.Align(s.Stretch),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.DynamicOn(c.settingsTab.Get, func(tab int) {
			// headerCrossIn 0.28s --spring-open: fade in from -6px on every tab switch
			attrs := []s.Attr{s.Width(s.Fill), s.Gap(U8), s.Align(s.Stretch)}
			attrs = append(attrs, headerCrossAttrs(AnimHeader, 0)...)
			ui.Column().Style(attrs...).Children(func() {
				switch tab {
				case 0:
					c.buildSettingsGeneral()
				case 1:
					c.buildSettingsAppearance()
				case 2:
					c.buildSettingsDrives()
				case 3:
					c.buildSettingsUpdates()
				}
			})
		})
	})

	ui.Row().Style(
		s.Height(U28),
		s.Align(s.Center),
		s.Gap(U10),
		s.Width(s.Fill),
	).Children(func() {
		ui.Row().Style(s.Gap(U6), s.Align(s.Center), s.Grow(1)).Children(func() {
			ui.Box().Style(s.Size(U6), s.Radius(PillRadius), s.Background(ColSuccessFg))
			ui.Text(func() string {
				return "DeskMagnet v" + c.appVersion
			}).Style(s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.SingleLine(true))
		})

		ui.Row().Group().Style(
			s.Height(U26),
			s.Padding(0, U12),
			s.Gap(U4),
			s.Radius(PillRadius),
			s.Background(ColDangerBg),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Scale(1.02)),
			ui.Animate(&ui.Transition{Animation: AnimSnap}),
		).OnClick(func() { c.backend.Quit() }).Children(func() {
			ui.Icon(IconPower).Style(
				s.FontSize(12),
				s.TextColor(ColDangerFg),
				s.GroupHover(s.Scale(1.16)),
				ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true}),
			)
			ui.Text(func() string { return c.t("退出程序") }).Style(
				s.FontSize(FsCaption),
				s.FontWeight(s.Semibold),
				s.TextColor(ColDangerFg),
			)
		})
	})
}

func (c *Controller) settingCard(titleZh, descZh string, right func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(U10, U14),
		s.Gap(U12),
		s.Radius(U14),
		s.Background(ColSurfaceElev),
		s.BorderWidth(1),
		s.BorderColor(ColInputBorder),
		s.Align(s.Center),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(U2)).Children(func() {
			ui.Text(func() string { return c.t(titleZh) }).Style(
				s.FontSize(FsBody),
				s.FontWeight(s.Semibold),
				s.Balance(true),
				s.TextColor(ColTextPrimary),
				s.SingleLine(true),
			)
			if descZh != "" {
				ui.Text(func() string { return c.t(descZh) }).Style(
					s.FontSize(FsCaption),
					s.TextColor(ColTextSecondary),
					s.SingleLine(true),
				)
			}
		})
		right()
	})
}

// One coordinate space: the thumb has a 3 dp inset at both ends.
func (c *Controller) buildToggleSwitch(get func() bool, onToggle func(bool)) {
	const width, height, thumb = 40, 24, 18
	const inset = (height - thumb) / 2
	track := s.LightDark(s.Hex("#CBD1D9"), s.Hex("#515864"))
	active := s.LightDark(s.Hex("#2563CF"), s.Hex("#3979DB"))
	ui.Box().Style(s.Width(width), s.Height(height), s.NoShrink(true), s.Radius(height/2),
		s.Cursor(s.CursorPointer), s.Background(func() s.Color {
			if get() {
				return active
			}
			return track
		}),
		s.Hover(s.Opacity(.91)), s.Pressed(s.Scale(.97)),
		ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true, Opacity: true, Pose: true})).
		OnClick(func() { onToggle(!get()) }).Children(func() {
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Top(inset),
			s.Left(func() s.Length {
				if get() {
					return s.Px(width - thumb - inset)
				}
				return s.Px(inset)
			}),
			s.Size(thumb), s.Radius(thumb/2), s.Background(s.Hex("#FFFFFF")),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .14)}),
			ui.Animate(&ui.Transition{Animation: AnimSwitch, Position: true}))
	})
}

// ShortcutRecorder paints its own field, focus ring and clear button.
func (c *Controller) hotkeyField() {
	r := ui.ShortcutRecorder(c.shortcutSig).Label(c.tPeek("呼出与收起快捷键")).OnRecording(func(on bool) {
		c.recordingHotkey.Set(on)
		c.backend.SetHotkeyRecording(on)
	})
	r.Style(s.Width(192), s.NoShrink(true), s.FontSize(FsUI))
	r.OnChange(func() {
		key := c.shortcutSig.Peek()
		if key.IsZero() {
			if prev, e := ui.ParseKeyShortcut(c.settings.Peek().Hotkey); e == nil {
				c.shortcutSig.Set(prev)
			}
			c.showToast(c.tPeek("请录入新的快捷键"))
			return
		}
		if accel := key.Accelerator(); accel != "" && accel != c.settings.Peek().Hotkey {
			c.updateSettings(func(cfg *config.Settings) { cfg.Hotkey = accel }, c.tPeek("快捷键已更新"))
		}
	})
}
func (c *Controller) buildSettingsGeneral() {
	// Compact 2-row hotkey card so recorder + presets never overflow even on expanded rail (236px).
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(U10, U14),
		s.Gap(U8),
		s.Radius(U14),
		s.Background(ColSurfaceElev),
		s.BorderWidth(1),
		s.BorderColor(ColInputBorder),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(U2)).Children(func() {
				ui.Text(func() string { return c.t("呼出与收起快捷键") }).Style(
					s.FontSize(FsBody), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary),
				)
				ui.Text(func() string { return c.t("点击录入，Esc 取消") }).Style(
					s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.SingleLine(true),
				)
			})
			c.hotkeyField()
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(U6)).Children(func() {
			for _, preset := range []string{"Alt+Space", "Ctrl+K", "Alt+Q", "F1"} {
				p := preset
				isCur := func() bool { return strings.EqualFold(c.settings.Get().Hotkey, p) }
				ui.Box().Style(
					s.Height(U26),
					s.Padding(0, U10),
					s.Radius(PillRadius),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Background(ColSurfaceSubtle),
					s.Hover(s.Background(ColSurfaceHover)),
					s.When(isCur, s.Background(ColAccentSolid), s.Hover(s.Background(ColAccentSolid))), s.Pressed(s.Scale(.97)),
					ui.Animate(&ui.Transition{Animation: AnimSnap, Colors: true, Pose: true}),
				).OnClick(func() {
					c.updateSettings(func(cfg *config.Settings) { cfg.Hotkey = p }, c.tPeek("快捷键已更新"))
				}).Children(func() {
					ui.Text(p).Style(
						s.FontSize(FsCaption),
						s.FontWeight(s.Medium),
						s.NoWrap(true),
						s.TextColor(func() s.Color {
							if isCur() {
								return ColAccentFg
							}
							return ColTextSecondary
						}),
					)
				})
			}
		})
	})

	c.settingCard("快捷键触发范围", "仅在 Windows 桌面时触发，或在任意软件上方全局呼出", func() {
		c.buildChoicePills([]choiceItem{
			{label: "仅桌面", icon: IconLaptop, hoverAnim: s.GroupHover(s.Y(-1.5), s.Scale(1.1)), active: func() bool { return c.settings.Get().HotkeyScope == config.ScopeDesktopOnly }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.HotkeyScope = config.ScopeDesktopOnly }, "")
			}},
			{label: "全局界面", icon: IconGlobe, hoverAnim: s.GroupHover(s.Rotate(24), s.Scale(1.1)), active: func() bool { return c.settings.Get().HotkeyScope == config.ScopeGlobal }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.HotkeyScope = config.ScopeGlobal }, "")
			}},
		})
	})

	// Dimmed while the hotkey scope is only-desktop (the option only applies globally).
	ui.Dynamic(func() {
		scope := c.settings.Get().HotkeyScope
		desktopOnly := scope == config.ScopeDesktopOnly
		desc := "全局模式下检测到游戏或全屏窗口时自动放行按键"
		if desktopOnly {
			desc = "仅在「全局界面」模式下生效，检测到游戏或全屏窗口时自动放行按键"
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(U10, U14),
			s.Gap(U12),
			s.Radius(U14),
			s.Background(ColSurfaceElev),
			s.BorderWidth(1),
			s.BorderColor(ColInputBorder),
			s.Align(s.Center),
			s.When(func() bool { return desktopOnly }, s.Opacity(0.5)),
			ui.Animate(&ui.Transition{Animation: AnimColor, Opacity: true}),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(U2)).Children(func() {
				ui.Text(func() string { return c.t("游戏中屏蔽快捷键") }).Style(
					s.FontSize(FsBody),
					s.FontWeight(s.Semibold),
					s.Balance(true),
					s.TextColor(ColTextPrimary),
					s.SingleLine(true),
				)
				ui.Text(func() string { return c.t(desc) }).Style(
					s.FontSize(FsCaption),
					s.TextColor(ColTextSecondary),
					s.SingleLine(true),
				)
			})
			c.buildToggleSwitch(
				func() bool { return c.settings.Get().DisableInGames },
				func(v bool) {
					if c.settings.Peek().HotkeyScope == config.ScopeDesktopOnly {
						return
					}
					c.updateSettings(func(cfg *config.Settings) { cfg.DisableInGames = v }, "")
				},
			)
		})
	})

	c.settingCard("开机自启动", "登录 Windows 后静默驻留托盘，按下快捷键即刻响应", func() {
		c.buildToggleSwitch(
			func() bool { return c.settings.Get().AutoStart },
			func(v bool) { c.updateSettings(func(cfg *config.Settings) { cfg.AutoStart = v }, "") },
		)
	})

	c.settingCard("自动收起策略", "", func() {
		ui.Row().Style(s.Gap(U12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Gap(U6), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return c.t("打开应用后收起") }).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.NoWrap(true))
				c.buildToggleSwitch(
					func() bool { return c.settings.Get().CloseOnLaunch },
					func(v bool) { c.updateSettings(func(cfg *config.Settings) { cfg.CloseOnLaunch = v }, "") },
				)
			})
			ui.Row().Style(s.Gap(U6), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return c.t("点击外部收起") }).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.NoWrap(true))
				c.buildToggleSwitch(
					func() bool { return c.settings.Get().CloseOnBlur },
					func(v bool) { c.updateSettings(func(cfg *config.Settings) { cfg.CloseOnBlur = v }, "") },
				)
			})
		})
	})
}

func (c *Controller) buildSettingsAppearance() {
	c.settingCard("外观主题", "", func() {
		c.buildChoicePills([]choiceItem{
			{label: "浅色", icon: IconSun, hoverAnim: s.GroupHover(s.Rotate(45), s.Scale(1.1)), active: func() bool { return c.settings.Get().Theme == config.ThemeLight }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.Theme = config.ThemeLight }, "")
			}},
			{label: "深色", icon: IconMoon, hoverAnim: s.GroupHover(s.Rotate(-16), s.Scale(1.1)), active: func() bool { return c.settings.Get().Theme == config.ThemeDark }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.Theme = config.ThemeDark }, "")
			}},
			{label: "跟随系统", icon: IconMonitor, hoverAnim: s.GroupHover(s.Y(-1.5), s.Scale(1.1)), active: func() bool { return c.settings.Get().Theme == config.ThemeSystem }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.Theme = config.ThemeSystem }, "")
			}},
		})
	})

	c.settingCard("快捷方式图标风格", "", func() {
		c.buildChoicePills([]choiceItem{
			{label: "冰箱贴模切", active: func() bool { return c.settings.Get().IconStyle != config.IconStyleNative }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.IconStyle = config.IconStyleMagnet }, "")
			}},
			{label: "原生直出", active: func() bool { return c.settings.Get().IconStyle == config.IconStyleNative }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.IconStyle = config.IconStyleNative }, "")
			}},
		})
	})

	c.settingCard("隐藏系统原生桌面图标", "保持壁纸纯净，退出或卸载时原样复原所有图标坐标", func() {
		c.buildToggleSwitch(
			func() bool { return c.settings.Get().HideDesktopIcons },
			func(v bool) {
				msg := c.tPeek("已隐藏系统原生桌面图标")
				if !v {
					msg = c.tPeek("已按原位置还原系统桌面图标")
				}
				c.updateSettings(func(cfg *config.Settings) { cfg.HideDesktopIcons = v }, msg)
			},
		)
	})

	c.settingCard("包含公共桌面快捷方式", "同时索引所有用户共享桌面（Public Desktop）项目", func() {
		c.buildToggleSwitch(
			func() bool { return c.settings.Get().IncludePublicDesktop },
			func(v bool) { c.updateSettings(func(cfg *config.Settings) { cfg.IncludePublicDesktop = v }, "") },
		)
	})

	ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(U4, U4)).Children(func() {
		ui.Text(func() string { return c.snapshot.Get().DesktopPath }).Style(
			s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.SingleLine(true), s.Grow(1),
		)
		c.pillButton(func() string { return c.t("立即刷新桌面") }, func() {
			go func() {
				snap, err := c.backend.Refresh()
				if err == nil {
					c.OnSnapshot(snap)
					c.OnToast(c.tPeek("桌面已刷新"))
				}
			}()
		})
	})
}

func (c *Controller) driveByLetter(letter string, peek bool) (driveindex.DriveStatus, bool) {
	var list []driveindex.DriveStatus
	if peek {
		list = c.drives.Peek()
	} else {
		list = c.drives.Get()
	}
	for _, d := range list {
		if d.Letter == letter {
			return d, true
		}
	}
	return driveindex.DriveStatus{}, false
}

func (c *Controller) buildSettingsDrives() {
	ui.Text(func() string { return c.t("默认全部关闭 · 磁盘 mmap 零 GC 映射 · 免管理员权限") }).Style(
		s.FontSize(FsCaption), s.TextColor(ColTextMuted), s.Padding(0, U4),
	)

	// 2-column responsive drive grid fits up to 8 drives (4 rows x 2 cols) with zero scrollbars,
	// keyed by drive letter so live indexing progress updates never recreate switch widgets.
	ui.Box().Style(
		s.Width(s.Fill),
		s.Columns(s.Repeat(2, s.Fr(1))),
		s.Gap(U8),
	).Children(func() {
		ui.For(c.drives, func(d driveindex.DriveStatus) string { return d.Letter }, func(d driveindex.DriveStatus) {
			c.buildDriveCard(d.Letter)
		})
	})

	c.settingCard("过滤开发缓存与系统冗余目录", "跳过 node_modules、.git、WinSxS 等缓存目录，压缩索引体积", func() {
		c.buildToggleSwitch(
			func() bool { return c.settings.Get().IndexSkipNoise },
			func(v bool) { c.updateSettings(func(cfg *config.Settings) { cfg.IndexSkipNoise = v }, "") },
		)
	})
}

func (c *Controller) buildDriveCard(letter string) {
	isEnabled := func() bool {
		d, ok := c.driveByLetter(letter, false)
		return ok && d.Enabled
	}
	isReady := func() bool {
		d, ok := c.driveByLetter(letter, false)
		return ok && d.Enabled && d.State == "ready"
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(U10, U12),
		s.Gap(U10),
		s.Radius(U14),
		s.Background(ColSurfaceElev),
		s.BorderWidth(1),
		s.BorderColor(ColInputBorder),
		s.Align(s.Center),
	).Children(func() {
		ui.Box().Style(
			s.Size(U32),
			s.Radius(U10),
			s.Background(ColSurfaceSubtle),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
		).Children(func() {
			ui.Text(letter+":").Style(s.FontSize(FsUI), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary))
		})

		ui.Column().Style(s.Grow(1), s.Gap(U2)).Children(func() {
			ui.Text(func() string {
				d, ok := c.driveByLetter(letter, false)
				title := c.t("本地磁盘")
				if ok && d.Label != "" {
					title = d.Label
				}
				return fmt.Sprintf("%s (%s:)", title, letter)
			}).Style(
				s.FontSize(FsBody), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary), s.SingleLine(true),
			)
			ui.Text(func() string {
				d, ok := c.driveByLetter(letter, false)
				if !ok || !d.Enabled {
					return c.t("未开启索引")
				}
				switch d.State {
				case "indexing", "scanning":
					return fmt.Sprintf("%s (%d)", c.t("正在建立索引…"), d.FileCount)
				case "ready":
					mb := float64(d.IndexBytes) / (1024 * 1024)
					return fmt.Sprintf("%s %d %s · %.1f MB", c.t("已索引"), d.FileCount, c.t("项"), mb)
				case "error":
					return d.Error
				default:
					return c.t("未开启索引")
				}
			}).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.SingleLine(true))
		})

		ui.Show(isReady, func() {
			c.pillButton(func() string { return c.t("重建") }, func() {
				go c.backend.RebuildDriveIndex(letter)
			})
		})

		c.buildToggleSwitch(isEnabled, func(next bool) {
			go func() {
				st, err := c.backend.SetDriveEnabled(letter, next)
				if err == nil {
					c.OnDrives(st)
				}
			}()
		})
	})
}

var (
	reHeadingLine = regexp.MustCompile(`(?m)^#+.*$`)
	reBulletLead  = regexp.MustCompile(`(?m)^[-* ]+`)
)

func parseLocalizedNotes(raw, lang string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	want := "简体中文"
	if lang == "en" {
		want = "English"
	}
	reSec := regexp.MustCompile(`(?m)^##\s+(简体中文|English)\s*$`)
	locs := reSec.FindAllStringSubmatchIndex(raw, -1)
	selected := raw
	for i, loc := range locs {
		heading := raw[loc[2]:loc[3]]
		if heading == want {
			start := loc[1]
			end := len(raw)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			selected = raw[start:end]
			break
		}
	}
	cleaned := reHeadingLine.ReplaceAllString(selected, "")
	cleaned = reBulletLead.ReplaceAllString(cleaned, "")
	lines := strings.Split(strings.TrimSpace(cleaned), "\n")
	var compact []string
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			compact = append(compact, ln)
		}
		if len(compact) >= 3 {
			break
		}
	}
	return strings.Join(compact, " · ")
}

func (c *Controller) buildSettingsUpdates() {
	// 1. Language card with 3D 文/A magnet icon
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(U10, U14),
		s.Gap(U12),
		s.Radius(U14),
		s.Background(ColSurfaceElev),
		s.BorderWidth(1),
		s.BorderColor(ColInputBorder),
		s.Align(s.Center),
	).Children(func() {
		ui.Image(func() ui.ImageSource { return MagnetLangSVG(c.isDark()) }).Style(
			s.Size(U36), s.Rotate(-3.5), s.NoShrink(true),
		)
		ui.Column().Style(s.Grow(1), s.Gap(U2)).Children(func() {
			ui.Text(func() string { return c.t("界面语言") }).Style(
				s.FontSize(FsBody), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary),
			)
			ui.Text(func() string { return c.t("切换后立即生效，文件名和自定义分类保持原样。") }).Style(
				s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.SingleLine(true),
			)
		})
		c.buildChoicePills([]choiceItem{
			{label: "简体中文", active: func() bool { return c.settings.Get().Language != "en" }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.Language = "zh" }, "")
			}},
			{label: "English", active: func() bool { return c.settings.Get().Language == "en" }, onClick: func() {
				c.updateSettings(func(cfg *config.Settings) { cfg.Language = "en" }, "")
			}},
		})
	})

	// 2. Version Hero Card (1:1 replica of src/updates.html + src/updates.ts, sized for zero scrollbar)
	logoPop := ui.NewSignal(false)
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(U12, U16),
		s.Gap(U10),
		s.Radius(U16),
		s.Background(ColSurfaceElev),
		s.BorderWidth(1),
		s.BorderColor(ColInputBorder),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U14)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(U4)).Children(func() {
				ui.Row().Style(s.Gap(U8), s.Align(s.Center)).Children(func() {
					ui.Box().Style(
						s.Padding(U2, U8),
						s.Radius(PillRadius),
						s.Background(ColSurfaceSubtle),
					).Children(func() {
						ui.Text(func() string {
							ver := c.appVersion
							if st := c.updateState.Get(); st.Info.Version != "" {
								ver = st.Info.Version
							}
							if strings.Contains(ver, "-") {
								return "DESKMAGNET · BETA"
							}
							return "DESKMAGNET"
						}).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextSecondary))
					})

					ui.Text(func() string {
						st := c.updateState.Get()
						if st.Info.Version != "" {
							return c.t("发现新版本")
						}
						switch st.Phase {
						case "checking":
							return c.t("正在检查更新…")
						case "latest":
							return c.t("已是最新版本")
						case "failed":
							return c.t("检查失败")
						default:
							return c.t("当前版本")
						}
					}).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(func() s.Color {
						st := c.updateState.Get()
						if st.Info.Version != "" {
							return ColBadgePinBg
						}
						if st.Phase == "failed" {
							return ColDangerFg
						}
						if st.Phase == "latest" {
							return ColSuccessFg
						}
						return ColTextMuted
					}))
				})

				// Brand big version number (700 Bold allowed exclusively here per AGENTS.md)
				ui.Text(func() string {
					if st := c.updateState.Get(); st.Info.Version != "" {
						return "v" + st.Info.Version
					}
					return "v" + c.appVersion
				}).Style(
					s.FontSize(26),
					s.FontWeight(s.Bold),
					s.TextColor(ColTextPrimary),
					s.LineHeight(1.15),
				)

				// Bilingual parsed Release Notes summary
				ui.Text(func() string {
					st := c.updateState.Get()
					if notes := parseLocalizedNotes(st.Info.Notes, c.settings.Get().Language); notes != "" {
						return notes
					}
					if st.Phase == "failed" {
						return c.t("无法获取版本信息，请稍后重试。")
					}
					return c.t("通过 GitHub Releases 获取 Windows 版本。")
				}).Style(
					s.FontSize(FsUI),
					s.TextColor(ColTextSecondary),
					s.MaxLines(2),
				)
			})

			ui.Box().Style(
				s.Size(64),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Rotate(-6),
				s.Hover(s.Scale(1.06), s.Rotate(-2)),
				s.When(logoPop, s.Scale(1.14), s.Rotate(4)),
				ui.Animate(&ui.Transition{Animation: AnimGlide}),
			).OnClick(func() {
				logoPop.Set(true)
				go func() {
					time.Sleep(240 * time.Millisecond)
					c.Post(func() { logoPop.Set(false) })
				}()
			}).Children(func() {
				ui.Image(func() ui.ImageSource { return MagnetHomeSVG(c.isDark()) }).Style(s.Size(60))
			})
		})

		// Action bar + visual download progress bar
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(U8, U12),
			s.Gap(U6),
			s.Radius(U12),
			s.Background(ColSurfaceSubtle),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(U12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(U2)).Children(func() {
					ui.Text(func() string {
						st := c.updateState.Get()
						if st.Info.Size > 0 {
							mb := fmt.Sprintf("%.1f MB", float64(st.Info.Size)/1048576.0)
							if st.Phase == "ready" || st.Phase == "installing" {
								return c.t("更新包已就绪") + " · " + mb
							}
							return c.t("更新包") + " · " + mb
						}
						return "DeskMagnet · Windows x64"
					}).Style(s.FontSize(FsUI), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary))

					ui.Text(func() string {
						st := c.updateState.Get()
						if st.Phase == "ready" || st.Phase == "installing" {
							return c.t("校验通过，点击右侧按钮立即重启并完成安装。")
						}
						if st.Info.Size > 0 {
							return c.t("下载期间可继续使用，重启 DeskMagnet 后生效。")
						}
						if st.Error != "" {
							return st.Error
						}
						return c.t("通过 GitHub Releases 获取 Windows 版本。")
					}).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.SingleLine(true))
				})

				ui.Row().Style(s.Gap(U6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					c.pillButton(func() string { return c.t("检查更新") }, c.startCheckUpdate)

					ui.Dynamic(func() {
						st := c.updateState.Get()
						switch st.Phase {
						case "available":
							c.primaryPillButton(func() string { return c.t("下载更新") }, c.startDownloadUpdate)
						case "downloading":
							c.pillButton(func() string { return c.t("正在下载...") }, func() {})
						case "ready":
							ui.Box().Style(
								s.Height(U28),
								s.Padding(0, U14),
								s.Radius(PillRadius),
								s.Background(ColSuccessFg),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Scale(1.02)),
								ui.Animate(&ui.Transition{Animation: AnimSnap}),
							).OnClick(func() {
								c.updateState.Update(func(u UpdateUIState) UpdateUIState {
									u.Phase = "installing"
									return u
								})
								go func() {
									if err := c.backend.InstallUpdate(); err != nil {
										c.Post(func() {
											c.showToast(err.Error())
											c.updateState.Update(func(u UpdateUIState) UpdateUIState {
												u.Phase = "available"
												return u
											})
										})
									}
								}()
							}).Children(func() {
								ui.Text(func() string { return c.t("立即重启安装") }).Style(
									s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#FFFFFF")), s.NoWrap(true),
								)
							})
						case "installing":
							c.pillButton(func() string { return c.t("正在重启…") }, func() {})
						}
					})
				})
			})

			ui.Show(func() bool {
				p := c.updateState.Get().Phase
				return p == "downloading" || p == "ready" || p == "installing"
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(U4)).Children(func() {
					ui.Box().Style(
						s.Width(s.Fill),
						s.Height(U6),
						s.Radius(PillRadius),
						s.Background(ColInputBorder),
						s.Overflow(s.Clip),
					).Children(func() {
						ui.Box().Style(
							s.Height(s.Fill),
							s.Radius(PillRadius),
							s.Width(func() s.Length {
								st := c.updateState.Get()
								if st.Phase == "ready" || st.Phase == "installing" {
									return s.Percent(100)
								}
								if st.Progress.Total <= 0 {
									return s.Percent(8)
								}
								pct := float32(st.Progress.Received) * 100 / float32(st.Progress.Total)
								if pct > 100 {
									pct = 100
								}
								return s.Percent(pct)
							}),
							s.Background(func() s.Color {
								st := c.updateState.Get()
								if st.Phase == "ready" || st.Phase == "installing" {
									return ColSuccessFg
								}
								return ColBadgePinBg
							}),
							ui.Animate(&ui.Transition{Animation: AnimFast, Size: true, Colors: true}),
						)
					})

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(func() string {
							st := c.updateState.Get()
							tot := st.Progress.Total
							if tot <= 0 {
								tot = st.Info.Size
							}
							rec := st.Progress.Received
							if st.Phase == "ready" || st.Phase == "installing" {
								rec = tot
							}
							return fmt.Sprintf("%.1f MB / %.1f MB", float64(rec)/1048576.0, float64(tot)/1048576.0)
						}).Style(s.FontSize(FsCaption), s.TextColor(ColTextMuted))

						ui.Text(func() string {
							st := c.updateState.Get()
							if st.Phase == "ready" || st.Phase == "installing" {
								return "100%"
							}
							if st.Progress.Total <= 0 {
								return "0%"
							}
							pct := min(100, int(st.Progress.Received*100/st.Progress.Total))
							return fmt.Sprintf("%d%%", pct)
						}).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary))
					})
				})
			})
		})
	})

	// 3. Auto-check card with 3D green refresh magnet
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(U10, U14),
		s.Gap(U12),
		s.Radius(U14),
		s.Background(ColSurfaceElev),
		s.BorderWidth(1),
		s.BorderColor(ColInputBorder),
		s.Align(s.Center),
	).Children(func() {
		ui.Image(func() ui.ImageSource { return MagnetAutoUpdateSVG(c.isDark()) }).Style(
			s.Size(U36), s.Rotate(3.5), s.NoShrink(true),
		)
		ui.Column().Style(s.Grow(1), s.Gap(U2)).Children(func() {
			ui.Text(func() string { return c.t("启动时自动检查更新") }).Style(
				s.FontSize(FsBody), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary),
			)
			ui.Text(func() string { return c.t("启动时检查新版本，下载前先询问。") }).Style(
				s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.SingleLine(true),
			)
		})
		c.buildToggleSwitch(
			func() bool { return c.settings.Get().AutoCheck },
			func(v bool) { c.updateSettings(func(cfg *config.Settings) { cfg.AutoCheck = v }, "") },
		)
	})
}

func (c *Controller) startCheckUpdate() {
	c.updateState.Set(UpdateUIState{Phase: "checking"})
	go func() {
		info, err := c.backend.CheckUpdate()
		c.Post(func() {
			if err != nil {
				c.updateState.Set(UpdateUIState{Phase: "failed", Error: err.Error()})
				return
			}
			if info.Version == "" {
				c.updateState.Set(UpdateUIState{Phase: "latest"})
				return
			}
			c.updateState.Set(UpdateUIState{Phase: "available", Info: info})
		})
	}()
}

func (c *Controller) startDownloadUpdate() {
	cur := c.updateState.Peek()
	c.updateState.Set(UpdateUIState{Phase: "downloading", Info: cur.Info, Progress: UpdateProgress{Total: cur.Info.Size}})
	done := make(chan struct{})
	go func() {
		tk := time.NewTicker(150 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-done:
				return
			case <-tk.C:
				prog := c.backend.UpdateProgress()
				c.Post(func() {
					st := c.updateState.Peek()
					if st.Phase == "downloading" {
						st.Progress = prog
						c.updateState.Set(st)
					}
				})
			}
		}
	}()
	go func() {
		err := c.backend.DownloadUpdate(cur.Info.Version)
		close(done)
		c.Post(func() {
			if err != nil {
				c.updateState.Set(UpdateUIState{Phase: "available", Info: cur.Info, Error: err.Error()})
				c.showToast(err.Error())
				return
			}
			c.updateState.Set(UpdateUIState{
				Phase:    "ready",
				Info:     cur.Info,
				Progress: UpdateProgress{Received: cur.Info.Size, Total: cur.Info.Size},
			})
		})
	}()
}

type choiceItem struct {
	label     string
	icon      *ui.SVG
	hoverAnim s.Attr
	active    func() bool
	onClick   func()
}

type choiceThumbKey struct {
	group *choiceItem
}

func (c *Controller) buildChoicePills(items []choiceItem) {
	var groupKey *choiceItem
	if len(items) > 0 {
		groupKey = &items[0]
	}
	ui.Row().Style(
		s.Padding(U4),
		s.Gap(U2),
		s.Radius(PillRadius),
		s.Background(ColSurfaceSubtle),
		s.Align(s.Center),
		s.NoShrink(true),
	).Children(func() {
		for i := range items {
			item := items[i]
			ui.Row().Group().Style(
				s.Position(s.Relative),
				s.Height(U26),
				s.Padding(0, U10),
				s.Gap(U4),
				s.Radius(PillRadius),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.When(func() bool { return !item.active() }, s.Hover(s.Background(ColSurfaceHover))),
				ui.Animate(&ui.Transition{Animation: AnimFast, Colors: true}),
			).OnClick(item.onClick).Children(func() {
				// Sliding .seg-thumb: shared geometry springs across items over 360ms --spring-open
				ui.Show(item.active, func() {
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
							Match:     choiceThumbKey{group: groupKey},
							Position:  true,
							Size:      true,
						}),
					)
				})
				if item.icon != nil {
					ui.Icon(item.icon).Style(
						s.FontSize(12),
						s.NoShrink(true),
						s.Origin(0.5, 0.5),
						item.hoverAnim,
						ui.Animate(&ui.Transition{Animation: AnimKubai, Pose: true, Colors: true}),
						s.TextColor(func() s.Color {
							if item.active() {
								return ColAccentFg
							}
							return ColTextSecondary
						}),
					)
				}
				ui.Text(func() string { return c.t(item.label) }).Style(
					s.FontSize(FsCaption),
					s.FontWeight(func() s.Weight {
						if item.active() {
							return s.Semibold
						}
						return s.Medium
					}),
					s.NoWrap(true),
					s.TextColor(func() s.Color {
						if item.active() {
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

func (c *Controller) primaryPillButton(label func() string, onClick func()) {
	ui.Box().Style(
		s.Height(U28),
		s.Padding(0, U14),
		s.Radius(PillRadius),
		s.Background(ColAccentSolid),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Scale(1.02)),
		s.Pressed(s.Scale(0.97)),
		ui.Animate(&ui.Transition{Animation: AnimSnap}),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(FsCaption), s.FontWeight(s.Semibold), s.TextColor(ColAccentFg), s.NoWrap(true))
	})
}
