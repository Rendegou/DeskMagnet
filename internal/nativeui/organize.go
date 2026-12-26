package nativeui

import (
	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type tileGesture struct {
	id, label  string
	origin, at ui.Point
	moving     bool
}

func (c *Controller) quickCategories() []InboxCategory {
	tags := c.tags.Get()
	out := make([]InboxCategory, 0, len(tags)+1)
	for _, tag := range tags {
		if tag.Rule.Active() {
			continue
		}
		out = append(out, InboxCategory{tag.ID, c.tagLabelPeek(tag), tag.Color})
	}
	out = append(out, InboxCategory{"file", c.tPeek("文件"), "#64748B"})
	return out
}
func (c *Controller) resetTileDrag() { c.tileDrag.Set(tileGesture{}); c.dragOverTagID.Set("") }
func (c *Controller) tagUnder(p ui.Point) string {
	for _, tag := range c.tags.Peek() {
		if tag.Rule.Active() {
			continue
		}
		el, ok := c.tagPillEls[tag.ID]
		if !ok || !el.Valid() {
			continue
		}
		r := el.LayoutBounds()
		if r.W > 0 && p.X >= r.X && p.X < r.X+r.W && p.Y >= r.Y && p.Y < r.Y+r.H {
			return tag.ID
		}
	}
	return ""
}
func (c *Controller) onTilePointer(ev ui.PointerEvent, item search.SearchResult) {
	if c.batch.active.Peek() || virtualResult(item.Category) || item.Category == "disk" || item.Kind == desktop.KindFolder || c.activeView.Peek() != "all" {
		return
	}
	g := c.tileDrag.Peek()
	if ev.Kind == ui.PointerPress && ev.Button == 0 {
		c.suppressTile = ""
		c.tileDrag.Set(tileGesture{id: item.ID, label: item.Name, origin: ev.Window})
		return
	}
	if g.id == "" || g.id != item.ID {
		return
	}
	switch ev.Kind {
	case ui.PointerMove:
		dx, dy := ev.Window.X-g.origin.X, ev.Window.Y-g.origin.Y
		if !g.moving && dx*dx+dy*dy < 36 {
			return
		}
		g.moving = true
		g.at = ev.Window
		c.tileDrag.Set(g)
		c.dragOverTagID.Set(c.tagUnder(ev.Window))
	case ui.PointerRelease, ui.PointerCancel:
		c.resetTileDrag()
		if !g.moving {
			return
		}
		c.suppressTile = item.ID
		if ev.Kind == ui.PointerCancel {
			return
		}
		if tag, ok := c.tagByID(c.tagUnder(ev.Window), true); ok {
			c.assignCategory(item.DesktopItem, tag.ID, c.tagLabelPeek(tag))
		}
	}
}
func (c *Controller) assignCategory(item desktop.DesktopItem, id, label string) {
	if id == item.Category || id == "" {
		return
	}
	c.commitCategories(config.Categories{item.ID: id}, label)
}
func (c *Controller) undoLastCategory() {
	if c.blockNavigation() || c.batch.busy || c.undoCategory == nil {
		return
	}
	if in := c.focusedInput(); in != nil && (c.query.Peek() != "" || c.dirFilter.Peek() != "") {
		return
	}
	last := c.undoCategory
	c.undoCategory = nil
	c.batch.busy = true
	go func() {
		_, err := c.backend.ApplyCategories(last.previous, last.applied)
		c.Post(func() {
			c.batch.busy = false
			if err != nil {
				if c.undoCategory == nil {
					c.undoCategory = last
				}
				c.showToast(err.Error())
				return
			}
			c.showToast(c.tPeek("已撤销归类"))
		})
	}()
}
func (c *Controller) buildTileDragOverlay() {
	ui.Show(func() bool { return c.tileDrag.Get().moving }, func() {
		ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Left(func() s.Length { return s.Px(c.tileDrag.Get().at.X + 12) }), s.Top(func() s.Length { return s.Px(c.tileDrag.Get().at.Y - 18) }), s.Height(U32), s.MaxWidth(200), s.Padding(0, U12), s.Radius(PillRadius), s.Align(s.Center), s.Background(ColAccentSolid)).Children(func() {
			ui.Text(func() string { return c.tileDrag.Get().label }).Style(s.FontSize(FsUI), s.TextColor(ColAccentFg), s.SingleLine(true))
		})
	})
}
