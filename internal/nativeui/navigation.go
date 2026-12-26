package nativeui

import (
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"deskmagnet/internal/desktop"
	"github.com/egoist/mygo/ui"
)

type navLocation struct {
	view           *DirViewState
	filter         string
	page, selected int
	keyboard       bool
}

func diskDelay(q string) time.Duration {
	switch utf8.RuneCountInString(strings.TrimSpace(q)) {
	case 0:
		return 0
	case 1:
		return 90 * time.Millisecond
	case 2:
		return 48 * time.Millisecond
	default:
		return 18 * time.Millisecond
	}
}

// Vertical navigation stays in the same column, including incomplete last rows.
func gridStep(i, n, delta int) int {
	if n <= 0 {
		return 0
	}
	if delta == 5 && i+5 >= n {
		return i % 5
	}
	if delta == -5 && i < 5 {
		return i + 5*((n-1-i)/5)
	}
	return ((i+delta)%n + n) % n
}
func (c *Controller) focusedInput() *ui.TextInputElement {
	in := c.searchInput
	if c.dirView.Peek() != nil {
		in = c.dirInput
	}
	if in != nil && in.Valid() && in.Focused() {
		return in
	}
	return nil
}
func (c *Controller) blockNavigation() bool {
	in := c.focusedInput()
	return c.filters.open.Peek() || c.tools.open.Peek() || c.tools.preview.Peek() != nil || c.ruleEditor.id.Peek() != "" || c.activeView.Peek() == "__settings__" || c.ctxMenu.Peek() != nil || c.tagCreatorOpen.Peek() || c.renamingFolder.Peek() != "" || c.editingFolderID.Peek() != "" || in != nil && in.Composing()
}

func (c *Controller) selectedItem() (desktop.DesktopItem, bool) {
	if c.blockNavigation() {
		return desktop.DesktopItem{}, false
	}
	if c.searchDebounceCancel != nil {
		c.clearSearchNow()
	}
	if c.holding {
		return desktop.DesktopItem{}, false
	}
	i := c.selectedIdx.Peek()
	if dv := c.dirView.Peek(); dv != nil {
		entries := c.filteredDirEntries(dv, c.dirFilter.Peek())
		if i >= 0 && i < len(entries) {
			e := entries[i]
			kind := desktop.KindFile
			if e.IsDir {
				kind = desktop.KindFolder
			} else if isAppExtension(e.Ext) {
				kind = desktop.KindApp
			}
			return desktop.DesktopItem{Path: e.Path, Name: e.Name, Kind: kind, Ext: e.Ext}, true
		}
	} else if res := c.results.Peek(); i >= 0 && i < len(res) {
		if !virtualResult(res[i].Category) {
			return res[i].DesktopItem, true
		}
	}
	return desktop.DesktopItem{}, false
}

func (c *Controller) bindNavigation() {
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, c.collectFiles)
	ui.Shortcut(0, ui.KeySpace, func() {
		if c.focusedInput() == nil {
			c.previewSelected()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeySpace, c.previewSelected)
	ui.Shortcut(0, ui.KeyDown, func() { c.moveSelection(5) })
	ui.Shortcut(0, ui.KeyUp, func() { c.moveSelection(-5) })
	ui.Shortcut(0, ui.KeyLeft, func() {
		if c.focusedInput() == nil {
			c.moveSelection(-1)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if c.focusedInput() == nil {
			c.moveSelection(1)
		}
	})
	ui.Shortcut(ui.Alt, ui.KeyRight, func() {
		if !c.blockNavigation() {
			c.flipPage(1)
		}
	})
	ui.Shortcut(ui.Alt, ui.KeyLeft, func() {
		if c.blockNavigation() {
			return
		}
		if c.dirView.Peek() != nil {
			c.leaveDirectory(false)
		} else if c.activeView.Peek() != "all" {
			c.setView("all")
		} else {
			c.flipPage(-1)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyEnter, func() {
		if it, ok := c.selectedItem(); ok {
			go func() {
				if err := c.backend.RevealPath(it.Path); err != nil {
					c.OnToast(err.Error())
				}
			}()
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter, func() {
		if it, ok := c.selectedItem(); ok && it.Kind == desktop.KindApp {
			go func() {
				if err := desktop.ShellRunAs(it.Path); err != nil {
					c.OnToast(err.Error())
				}
			}()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyC, func() {
		if in := c.focusedInput(); in != nil {
			a, b := in.TextSelection()
			if a != b {
				return
			}
		}
		if it, ok := c.selectedItem(); ok {
			msg := c.tPeek("已复制完整路径")
			go func() {
				if err := c.backend.CopyRawPath(it.Path); err != nil {
					c.OnToast(err.Error())
					return
				}
				c.OnToast(msg)
			}()
		}
	})
	ui.Shortcut(0, ui.KeyF2, func() {
		if it, ok := c.selectedItem(); ok && it.Path != "" && filepath.Dir(it.Path) != it.Path {
			c.renameFile = ""
			if it.Kind != desktop.KindFolder {
				c.renameFile = it.Path
			}
			c.renamingFolder.Set(it.Path)
		}
	})
	for i, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		ui.Shortcut(ui.Cmd, key, func() {
			if c.blockNavigation() {
				return
			}
			if c.searchDebounceCancel != nil {
				c.clearSearchNow()
			}
			n, ps := len(c.results.Peek()), c.pageSizePeek()
			if dv := c.dirView.Peek(); dv != nil {
				n = len(c.filteredDirEntries(dv, c.dirFilter.Peek()))
				ps = pageSizeFull
			}
			if idx := c.page.Peek()*ps + i; idx < n && i < ps {
				c.selectedIdx.Set(idx)
				c.activateSelected()
			}
		})
	}
}
