package nativeui

import (
	"deskmagnet/internal/config"
	"deskmagnet/internal/driveindex"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"time"
)

type filterEditor struct {
	open, active                         *ui.Signal[bool]
	lo, hi, days, path, exclude, re, err *ui.Signal[string]
	applied                              driveindex.Filter
}

func newFilters() *filterEditor {
	f := &filterEditor{open: ui.NewSignal(false), active: ui.NewSignal(false)}
	for _, p := range []**ui.Signal[string]{&f.lo, &f.hi, &f.days, &f.path, &f.exclude, &f.re, &f.err} {
		*p = ui.NewSignal("")
	}
	return f
}
func (c *Controller) applyFilters(reset bool) {
	f := c.filters
	if reset {
		for _, v := range []*ui.Signal[string]{f.lo, f.hi, f.days, f.path, f.exclude, f.re} {
			v.Set("")
		}
	}
	values := [3]int64{}
	for i, v := range []string{f.lo.Peek(), f.hi.Peek(), f.days.Peek()} {
		if v == "" {
			continue
		}
		n, e := strconv.ParseInt(v, 10, 64)
		if e != nil || n < 0 || i == 2 && n > 20000 {
			f.err.Set(c.tPeek("无效范围"))
			return
		}
		values[i] = n
	}
	a := driveindex.Filter{MinBytes: values[0], MaxBytes: values[1], Path: f.path.Peek(), Exclude: f.exclude.Peek(), Regex: f.re.Peek()}
	if values[2] > 0 {
		a.Since = time.Now().AddDate(0, 0, -int(values[2])).Unix()
	}
	b, e := a.Compile()
	if e != nil {
		f.err.Set(e.Error())
		return
	}
	f.err.Set("")
	f.applied = b
	f.active.Set(a != (driveindex.Filter{}))
	f.open.Set(false)
	c.page.Set(0)
	c.selectedIdx.Set(0)
	c.clearSearchNow()
}
func (c *Controller) buildFilters() {
	f := c.filters
	ui.Column().Style(s.Width(s.Fill), s.Gap(U10)).Children(func() {
		ui.Row().Style(s.Gap(U10)).Children(func() { c.actionButton("返回", func() { f.open.Set(false) }); c.windowGrip(); c.historyControls() })
		c.formField("最小字节数", f.lo)
		c.formField("最大字节数", f.hi)
		c.formField("最近修改天数", f.days)
		c.formField("路径包含", f.path)
		c.formField("排除关键词", f.exclude)
		c.formField("正则表达式", f.re)
		ui.Row().Style(s.Gap(U10)).Children(func() {
			c.actionButton("应用筛选", func() { c.applyFilters(false) })
			c.actionButton("重置", func() { c.applyFilters(true) })
			ui.Text(f.err.Get).Style(s.FontSize(FsCaption), s.TextColor(ColDangerFg), s.SingleLine(true))
		})
	})
}

func (c *Controller) historyControls() {
	b, ok := c.backend.(interface{ ClearHistory() error })
	if !ok {
		return
	}
	confirm := ui.NewSignal(false)
	c.pillButton(func() string {
		if c.settings.Get().DisableHistory {
			return c.t("启动历史已关")
		}
		return c.t("启动历史已开")
	}, func() { c.updateSettings(func(cfg *config.Settings) { cfg.DisableHistory = !cfg.DisableHistory }, "") })
	c.pillButton(func() string {
		if confirm.Get() {
			return c.t("确认清除")
		}
		return c.t("清除历史")
	}, func() {
		if !confirm.Peek() {
			confirm.Set(true)
			return
		}
		confirm.Set(false)
		go func() {
			if e := b.ClearHistory(); e != nil {
				c.OnToast(e.Error())
			}
		}()
	})
}
