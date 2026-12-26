package nativeui

import (
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/search"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"time"
)

func resultSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	for _, u := range []string{"KB", "MB", "GB", "TB", "PB", "EB"} {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.1f %s", v, u)
		}
	}
	return ""
}
func (c *Controller) buildSearchRows() {
	ui.Show(func() bool { return c.drivePending.Get() && len(c.results.Get()) == 0 }, func() {
		ui.Text(func() string { return c.t("正在搜索磁盘…") }).Style(s.FontSize(FsUI), s.TextColor(ColTextSecondary))
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Rows(func() s.TrackList { return s.Repeat(c.pageSize(), s.Fr(1)) }), s.Gap(U2)).Children(func() {
		ui.For(c.visibleDesktopTiles, func(t desktopTileItem) string { return t.Item.ID }, func(t desktopTileItem) {
			it := t.Item
			selected := func() bool {
				if c.batch.active.Get() {
					return c.batch.selected.Get()[it.ID]
				}
				return c.selectedDesktopID() == it.ID
			}
			motion := &ui.Transition{Animation: AnimSnap, Colors: true, ExitDuration: -1}
			var entrance s.Attr = s.Opacity(1)
			if !c.reduceMotion() {
				motion.Animation = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
				motion.Opacity = true
				motion.Pose = true
				motion.Position = true
				entrance = s.Enter(s.Opacity(.85), s.Y(4))
			}
			ui.Row().Style(entrance, s.Width(s.Fill), s.Height(s.Fill), s.Radius(U12), s.Padding(0, U12), s.Align(s.Center), s.Gap(U10), s.Overflow(s.Clip), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(ColSurfaceHover)), s.When(selected, s.Background(ColSurfaceActive)),
				s.Pressed(s.Scale(.992)), ui.Animate(motion)).
				OnClick(func() {
					if c.suppressTile == it.ID {
						c.suppressTile = ""
						return
					}
					for i, r := range c.results.Peek() {
						if r.ID == it.ID {
							c.selectedIdx.Set(i)
							c.activateItem(r)
							return
						}
					}
				}).OnPointer(func(ev ui.PointerEvent) {
				if c.holding || c.searchDebounceCancel != nil {
					return
				}
				c.onTilePointer(ev, it)
				if ev.Button == 1 && ev.Kind == ui.PointerPress {
					c.openContextMenu(ContextMenuState{Kind: CtxItem, AnchorX: ev.Window.X, AnchorY: ev.Window.Y, Item: it})
				}
			}).Children(func() {
				c.buildItemIcon(it, true)
				ui.Column().Style(s.Grow(1), s.Overflow(s.Clip), s.Justify(s.Center)).Children(func() {
					ui.Text(it.Name).Style(s.FontSize(FsBody), s.FontWeight(s.Semibold), s.TextColor(ColTextPrimary), s.SingleLine(true))
					ui.Text(it.Path).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.SingleLine(true))
				})
				if it.Kind != desktop.KindFolder && it.Size >= 0 && !virtualResult(it.Category) {
					ui.Text(resultSize(it.Size)).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.NoShrink(true))
				}
			})
		})
	})
}

func sortResults(items []search.SearchResult, order string) {
	key := func(a search.SearchResult) driveindex.Key {
		return driveindex.Key{Name: a.Name, Path: a.Path, Score: a.Score, Size: a.Size, Known: a.Size >= 0, Dir: a.Kind == desktop.KindFolder}
	}
	slices.SortStableFunc(items, func(a, b search.SearchResult) int { return driveindex.Compare(order, key(a), key(b)) })
}
func (c *Controller) orderControl() {
	orders := []string{"", "-size", "size", "name", "-name"}
	labels := []string{"相关性 ↓", "大小 ↓", "大小 ↑", "名称 ↑", "名称 ↓"}
	c.pillButton(func() string { return c.t(labels[max(0, slices.Index(orders, c.order.Get()))]) }, func() {
		c.order.Set(orders[(slices.Index(orders, c.order.Peek())+1)%len(orders)])
		c.page.Set(0)
		c.selectedIdx.Set(0)
		c.clearSearchNow()
	})
}
