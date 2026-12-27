package nativeui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type ruleEditor struct {
	id, ext, names, path, source, days, err *ui.Signal[string]
}

func newRuleEditor() *ruleEditor {
	return &ruleEditor{ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")}
}
func (c *Controller) editRule(tag config.DesktopTag) {
	c.batch.close()
	r := c.ruleEditor
	r.ext.Set(tag.Rule.Extensions)
	r.names.Set(tag.Rule.Names)
	r.path.Set(tag.Rule.Path)
	r.source.Set(tag.Rule.Source)
	r.days.Set(strconv.Itoa(tag.Rule.Days))
	r.err.Set("")
	r.id.Set(tag.ID)
}
func (c *Controller) saveRule(reset bool) {
	r := c.ruleEditor
	var rule config.SmartRule
	if !reset {
		days := strings.TrimSpace(r.days.Peek())
		if days == "" {
			days = "0"
		}
		n, err := strconv.Atoi(days)
		if err != nil {
			r.err.Set(c.tPeek("天数必须是整数"))
			return
		}
		rule = config.SmartRule{Extensions: strings.TrimSpace(r.ext.Peek()), Names: strings.TrimSpace(r.names.Peek()), Path: strings.TrimSpace(r.path.Peek()), Source: strings.Trim(strings.TrimSpace(r.source.Peek()), "\""), Days: n}
		if err := rule.Validate(); err != nil {
			r.err.Set(err.Error())
			return
		}
		if !rule.Active() {
			r.err.Set(c.tPeek("请至少设置一项条件"))
			return
		}
	}
	tags := slices.Clone(c.tags.Peek())
	for i := range tags {
		if tags[i].ID == r.id.Peek() {
			tags[i].Rule = rule
			c.category.Set(tags[i].ID)
			c.page.Set(0)
			c.selectedIdx.Set(0)
			c.persistTags(tags)
			r.id.Set("")
			c.clearSearchNow()
			return
		}
	}
	r.id.Set("")
}
func (c *Controller) buildRuleEditor() {
	r := c.ruleEditor
	ui.Column().Style(s.Width(s.Fill), s.Gap(U12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(U10)).Children(func() {
			c.actionButton("返回", func() { r.id.Set("") })
			ui.Text(func() string { tag, _ := c.tagByID(r.id.Get(), false); return c.t("智能规则") + " · " + tag.Name }).Style(s.FontSize(FsTitle), s.FontWeight(s.Semibold))
		})
		ui.Text(func() string {
			return c.t("同一栏用逗号分隔多个选项。各栏同时生效，来源留空时使用桌面索引。")
		}).Style(s.FontSize(FsUI), s.TextColor(ColTextSecondary))
		c.formField("扩展名", r.ext)
		c.formField("文件名包含", r.names)
		c.formField("路径包含", r.path)
		c.formField("来源文件夹", r.source)
		c.formField("最近修改天数", r.days)
		ui.Row().Style(s.Gap(U10), s.Align(s.Center)).Children(func() {
			c.actionButton("保存", func() { c.saveRule(false) })
			c.actionButton("恢复手动归类", func() { c.saveRule(true) })
			ui.Text(r.err.Get).Style(s.TextColor(ColDangerFg), s.FontSize(FsCaption), s.SingleLine(true))
		})
	})
}
func (c *Controller) smartResults(rule config.SmartRule, q string, seq uint64) {
	match := rule.Matcher(time.Now())
	publish := func(r []search.SearchResult) {
		c.holding = false
		c.results.Set(r)
		if c.selectedIdx.Peek() >= len(r) || c.page.Peek()*c.pageSizePeek() >= len(r) {
			c.selectedIdx.Set(0)
			c.page.Set(0)
		}
		c.finishActivation(seq)
	}
	if rule.Source == "" {
		c.prepareDesktop(seq, q != "", func() []search.SearchResult {
			items := c.backend.Search(search.IndexedView, "all", q).Items
			var out []search.SearchResult
			for i, v := range items {
				if i&255 == 0 && c.searchSeq.Load() != seq {
					return nil
				}
				if match(v.Name, v.Path, v.Kind == desktop.KindFolder, v.ModTime) {
					out = append(out, v)
				}
			}
			return out
		}, publish, nil)
		return
	}
	c.drivePending.Set(true)
	c.holding = true
	go func() {
		out, err := readRuleFolder(rule.Source, q, match, func() bool { return c.searchSeq.Load() != seq })
		c.Post(func() {
			if c.searchSeq.Load() != seq {
				return
			}
			c.drivePending.Set(false)
			publish(out)
			if err != nil {
				c.showToast(err.Error())
			}
		})
	}()
}
func readRuleFolder(path, q string, match func(string, string, bool, int64) bool, cancelled func() bool) ([]search.SearchResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	terms := strings.Fields(strings.ToLower(q))
	var out []search.SearchResult
	for !cancelled() {
		entries, err := f.ReadDir(128)
	files:
		for _, e := range entries {
			if cancelled() {
				return nil, nil
			}
			name := e.Name()
			if len(terms) > 0 {
				low := strings.ToLower(name)
				for _, part := range terms {
					if !strings.Contains(low, part) {
						continue files
					}
				}
			}
			full := filepath.Join(path, name)
			info, statErr := e.Info()
			if statErr != nil {
				continue
			}
			modified := info.ModTime().Unix()
			if !match(name, full, e.IsDir(), modified) {
				continue
			}
			ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(name), "."))
			kind := desktop.KindFile
			if e.IsDir() {
				kind = desktop.KindFolder
				ext = "DIR"
			} else if isAppExtension(ext) {
				kind = desktop.KindApp
			}
			out = append(out, search.SearchResult{DesktopItem: desktop.DesktopItem{ID: "disk:" + full, Name: name, Path: full, Kind: kind, Ext: ext, Category: "disk", ModTime: modified, Size: info.Size()}})
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return out, fmt.Errorf("%s · %w", path, err)
		}
	}
	slices.SortFunc(out, func(a, b search.SearchResult) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}
