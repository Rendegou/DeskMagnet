package nativeui

import (
	"fmt"
	"maps"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type batchState struct {
	active   *ui.Signal[bool]
	selected *ui.Signal[map[string]bool]
	busy     bool
}

func newBatch() batchState {
	return batchState{active: ui.NewSignal(false), selected: ui.NewSignalFunc(map[string]bool{}, nil)}
}
func (b *batchState) close() { b.active.Set(false); b.selected.Set(map[string]bool{}) }
func selectable(it search.SearchResult) bool {
	return it.ID != "" && it.Kind != desktop.KindFolder && it.Category != "disk" && !virtualResult(it.Category)
}
func (b *batchState) toggle(it search.SearchResult) bool {
	if !b.active.Peek() {
		return false
	}
	if b.busy || !selectable(it) {
		return true
	}
	next := maps.Clone(b.selected.Peek())
	if next[it.ID] {
		delete(next, it.ID)
	} else {
		next[it.ID] = true
	}
	b.selected.Set(next)
	return true
}
func (c *Controller) selectAll() {
	if c.batch.busy {
		return
	}
	next := map[string]bool{}
	for _, it := range c.results.Peek() {
		if selectable(it) {
			next[it.ID] = true
		}
	}
	c.batch.selected.Set(next)
}
func (c *Controller) batchControls() {
	ui.Show(func() bool { return c.activeView.Get() == "all" && c.dirView.Get() == nil }, func() {
		ui.Show(c.batch.active, func() {
			c.pillButton(func() string { return fmt.Sprintf("%s %d", c.t("全选"), len(c.batch.selected.Get())) }, c.selectAll)
			c.actionButton("取消", c.batch.close)
		}, func() { c.actionButton("多选", func() { c.batch.active.Set(true) }) })
	})
}
func (c *Controller) assignSelection(id, label string) bool {
	if !c.batch.active.Peek() {
		return false
	}
	changes := config.Categories{}
	for key := range c.batch.selected.Peek() {
		changes[key] = id
	}
	if len(changes) == 0 {
		c.showToast(c.tPeek("请先选择应用或文件"))
		return true
	}
	c.commitCategories(changes, label)
	return true
}

type categoryChange struct{ previous, applied config.Categories }

func (c *Controller) commitCategories(changes config.Categories, label string) {
	if c.batch.busy {
		return
	}
	c.batch.busy = true
	go func() {
		prev, err := c.backend.ApplyCategories(changes, nil)
		c.Post(func() {
			c.batch.busy = false
			if err != nil {
				c.showToast(err.Error())
				return
			}
			c.batch.close()
			c.undoCategory = &categoryChange{prev, changes}
			c.showToast(fmt.Sprintf("%s %d · %s   Ctrl+Z", c.tPeek("已归类"), len(changes), label))
		})
	}()
}
func (c *Controller) buildBatchHint() {
	ui.Show(c.batch.active, func() {
		ui.Text(func() string { return c.t("点击标签归类") }).Style(s.FontSize(FsCaption), s.TextColor(ColTextSecondary), s.NoWrap(true))
	})
}
