package nativeui

import (
	"fmt"
	"slices"
	"time"

	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/search"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep every page and up-to-date scores for commands. Only the count and
// visible page drive rendering. Page changes have their own reactive signals.
// Treat each published slice as immutable.
type resultList struct {
	owner    *Controller
	items    []search.SearchResult
	revision *ui.Signal[uint64]
}

func (r *resultList) Peek() []search.SearchResult { return r.items }

func (r *resultList) Get() []search.SearchResult {
	r.revision.Get()
	return r.items
}

func (r *resultList) Set(next []search.SearchResult) {
	old := r.items
	r.items = next
	c := r.owner
	if c.listMode.Peek() && len(old) == len(next) {
		start, end := resultRange(len(next), c.page.Peek(), c.pageSizePeek())
		same := true
		for i := start; i < end; i++ {
			if old[i].DesktopItem != next[i].DesktopItem {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	r.revision.Set(r.revision.Peek() + 1)
}

func resultRange(n, page, size int) (int, int) {
	start := min(max(page, 0), max(0, (n-1)/size)) * size
	return start, min(n, start+size)
}

// A late click from a departing page must not launch a now-hidden item.
func (c *Controller) visibleResultIndex(id string) int {
	if c.holding || c.searchDebounceCancel != nil {
		return -1
	}
	items := c.results.Peek()
	start, end := resultRange(len(items), c.page.Peek(), c.pageSizePeek())
	for i := start; i < end; i++ {
		if items[i].ID == id {
			return i
		}
	}
	return -1
}

func (c *Controller) clickResult(id string) {
	if c.suppressTile == id {
		c.suppressTile = ""
		return
	}
	if i := c.visibleResultIndex(id); i >= 0 {
		c.selectedIdx.Set(i)
		c.kbdNav.Set(false)
		c.activateItem(c.results.Peek()[i])
	}
}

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

// A score, highlight or rank change must not re-create a row. MyGo compares
// the whole value for retained keys, so pass just the item drawn by the row.
func (c *Controller) visibleSearchRows() []desktop.DesktopItem {
	results := c.results.Get()
	start, end := resultRange(len(results), c.page.Get(), c.pageSize())
	items := make([]desktop.DesktopItem, end-start)
	for i := range items {
		items[i] = results[start+i].DesktopItem
	}
	return items
}

func (c *Controller) buildSearchRows() {
	ui.Show(func() bool { return c.drivePending.Get() && len(c.results.Get()) == 0 }, func() {
		ui.Text(func() string { return c.t("正在搜索磁盘…") }).Style(s.FontSize(FsUI), s.TextColor(ColTextSecondary))
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Rows(func() s.TrackList { return s.Repeat(c.pageSize(), s.Fr(1)) }), s.Gap(U2)).Children(func() {
		ui.For(c.visibleSearchRows, func(item desktop.DesktopItem) string { return item.ID }, func(item desktop.DesktopItem) {
			it := search.SearchResult{DesktopItem: item}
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
				OnClick(func() { c.clickResult(it.ID) }).OnPointer(func(ev ui.PointerEvent) {
				i := c.visibleResultIndex(it.ID)
				if i < 0 {
					return
				}
				current := c.results.Peek()[i]
				c.onTilePointer(ev, current)
				if ev.Button == 1 && ev.Kind == ui.PointerPress {
					c.openContextMenu(ContextMenuState{Kind: CtxItem, AnchorX: ev.Window.X, AnchorY: ev.Window.Y, Item: current})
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
	key := func(a *search.SearchResult) driveindex.Key {
		return driveindex.Key{Name: a.Name, Path: a.Path, Score: a.Score, Size: a.Size, Known: a.Size >= 0, Dir: a.Kind == desktop.KindFolder}
	}
	// Sort small indices rather than swapping full desktop records on each
	// comparison. Original position breaks exact ties just like a stable sort.
	index := make([]int, len(items))
	for i := range index {
		index[i] = i
	}
	slices.SortFunc(index, func(i, j int) int {
		if d := driveindex.Compare(order, key(&items[i]), key(&items[j])); d != 0 {
			return d
		}
		return i - j
	})
	// Apply each permutation cycle once in place.
	for i, src := range index {
		if i == src {
			continue
		}
		tmp := items[i]
		dst := i
		for src != i {
			items[dst] = items[src]
			index[dst] = dst
			dst, src = src, index[src]
		}
		items[dst] = tmp
		index[dst] = dst
	}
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
