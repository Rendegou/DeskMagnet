package nativeui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type fileTools struct {
	open    *ui.Signal[bool]
	paths   *ui.Signal[[]string]
	page    *ui.Signal[int]
	preview *ui.Signal[*filePreview]
	cancel  context.CancelFunc
	seq     uint64
}

func newFileTools() fileTools {
	return fileTools{open: ui.NewSignal(false), paths: ui.NewSignalFunc([]string{}, nil), page: ui.NewSignal(0), preview: ui.NewSignal[*filePreview](nil)}
}
func mergePaths(prev, add []string) []string {
	out := slices.Clone(prev)
	seen := map[string]bool{}
	for _, p := range prev {
		seen[strings.ToLower(p)] = true
	}
	for _, p := range add {
		if !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
			continue
		}
		p = filepath.Clean(p)
		k := strings.ToLower(p)
		if !seen[k] {
			out = append(out, p)
			seen[k] = true
		}
	}
	return out
}
func (c *Controller) collectFiles() {
	if c.blockNavigation() {
		return
	}
	var paths []string
	if c.batch.active.Peek() {
		for _, r := range c.results.Peek() {
			if c.batch.selected.Peek()[r.ID] && selectable(r) {
				paths = append(paths, r.Path)
			}
		}
		c.batch.close()
	} else if it, ok := c.selectedItem(); ok {
		paths = append(paths, it.Path)
	}
	c.addFiles(paths)
}
func (c *Controller) addFiles(paths []string) {
	f := &c.tools
	f.paths.Set(mergePaths(f.paths.Peek(), paths))
	f.open.Set(true)
}
func (c *Controller) stopPreview() {
	f := &c.tools
	f.seq++
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
	f.preview.Set(nil)
}
func (c *Controller) closeTools() {
	c.stopPreview()
	c.filters.open.Set(false)
	c.tools.open.Set(false)
}
func (c *Controller) buildFileStage() {
	ui.Show(func() bool { return c.tools.preview.Get() != nil }, c.buildPreview, func() {
		ui.Show(c.filters.open, c.buildFilters, func() { ui.Show(c.tools.open, c.buildShelf, c.buildMainStageView) })
	})
}
func (c *Controller) dragFiles(paths []string) transfer.Data {
	d, err := transfer.FileData(paths...)
	if err != nil {
		c.showToast(err.Error())
	}
	return d
}
func (c *Controller) buildShelf() {
	f := &c.tools
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(U12)).OnFileDrop(c.addFiles).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U10)).Children(func() {
			c.actionButton("返回", c.closeTools)
			ui.Text(func() string { return fmt.Sprintf("%s · %d", c.t("暂存架"), len(f.paths.Get())) }).Style(s.Grow(1), s.FontSize(FsTitle))
			c.actionButton("复制文件", func() {
				paths := slices.Clone(f.paths.Peek())
				if len(paths) == 0 {
					return
				}
				go func() {
					for _, p := range paths {
						if _, err := os.Stat(p); err != nil {
							c.OnToast(err.Error())
							return
						}
					}
					c.Post(func() {
						if err := mygo.Clipboard.WriteFiles(paths...); err != nil {
							c.showToast(err.Error())
						}
					})
				}()
			})
			c.actionButton("清空", func() { f.paths.Set(nil); f.page.Set(0) })
		})
		ui.Text(c.t("拖入文件或用 Ctrl+Shift+S 暂存选中项，移除不会删除原文件。")).Style(s.FontSize(FsUI))
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(U6)).Children(func() {
			ui.For(func() []string { p := f.paths.Get(); i := min(f.page.Get()*5, len(p)); return p[i:min(i+5, len(p))] }, func(p string) string { return p }, func(p string) {
				ui.Row().Style(s.Width(s.Fill), s.Height(54), s.Align(s.Center), s.Gap(U10), s.Background(ColSurfaceSubtle), s.Padding(0, U12), s.Radius(U12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Overflow(s.Clip)).DragDataFrom(func() transfer.Data { return c.dragFiles([]string{p}) }).Children(func() {
						ui.Text(filepath.Base(p)).Style(s.FontSize(FsBody), s.SingleLine(true))
						ui.Text(p).Style(s.FontSize(FsCaption), s.SingleLine(true), s.TextColor(ColTextMuted))
					})
					c.actionButton("预览", func() { c.startPreview(p) })
					c.actionButton("移除", func() {
						q := slices.DeleteFunc(slices.Clone(f.paths.Peek()), func(x string) bool { return x == p })
						f.paths.Set(q)
						f.page.Set(min(f.page.Peek(), max(0, len(q)-1)/5))
					})
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U10)).Children(func() {
			ui.Text(c.t("拖出全部文件")).Style(s.Grow(1), s.FontSize(FsBody), s.TextColor(ColAccentSolid), s.Cursor(s.CursorPointer)).DragDataFrom(func() transfer.Data { return c.dragFiles(f.paths.Peek()) })
			c.actionButton("上一页", func() { f.page.Set(max(0, f.page.Peek()-1)) })
			ui.Text(func() string { return fmt.Sprintf("%d / %d", f.page.Get()+1, max(1, (len(f.paths.Get())+4)/5)) })
			c.actionButton("下一页", func() {
				if (f.page.Peek()+1)*5 < len(f.paths.Peek()) {
					f.page.Set(f.page.Peek() + 1)
				}
			})
		})
	})
}
