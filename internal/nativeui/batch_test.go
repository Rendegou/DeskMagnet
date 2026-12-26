package nativeui

import (
	"deskmagnet/internal/config"
	"github.com/egoist/mygo/ui"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type groupStub struct {
	*stubBackend
	calls chan config.Categories
}

func (b *groupStub) ApplyCategories(changes, expected config.Categories) (config.Categories, error) {
	b.calls <- changes
	return config.Categories{"app1": "game", "app2": ""}, nil
}
func TestMultiSelectTagAndUndo(t *testing.T) {
	b := &groupStub{newStubBackend(), make(chan config.Categories, 4)}
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if e := tt.Click(label); e != nil {
			t.Fatal(e, tt.Texts())
		}
		tt.Frame()
	}
	click("多选")
	click("Google Chrome")
	if len(c.batch.selected.Peek()) != 1 {
		t.Fatal("toggle")
	}
	click("全选 1")
	click("开发")
	check := func(want config.Categories) {
		t.Helper()
		select {
		case got := <-b.calls:
			if !maps.Equal(got, want) {
				t.Fatal(got)
			}
		case <-time.After(time.Second):
			t.Fatal("missing commit")
		}
		deadline := time.Now().Add(time.Second)
		for c.batch.busy && time.Now().Before(deadline) {
			tt.Frame()
		}
		if c.batch.busy || c.batch.active.Peek() {
			t.Fatal("batch still active")
		}
	}
	check(config.Categories{"app1": "dev", "app2": "dev"})
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	check(config.Categories{"app1": "game", "app2": ""})
	if c.undoCategory != nil {
		t.Fatal("undo not consumed")
	}
}
func TestSmartTagEditorMatchesWithoutReclassifying(t *testing.T) {
	b := newStubBackend()
	b.cfg.AutoCheck = false
	b.cfg.DesktopTags = append(b.cfg.DesktopTags, config.DesktopTag{ID: "custom", Name: "资料", Color: "#5872EF"}, config.DesktopTag{ID: "another", Name: "报告", Color: "#5872EF", Rule: config.SmartRule{Names: "Report"}})
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if e := tt.RightClick("资料"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	if e := tt.Click("智能规则"); e != nil {
		t.Fatal(e, tt.Texts())
	}
	tt.Frame()
	c.ruleEditor.ext.Set("pdf")
	c.ruleEditor.days.Set("-1")
	c.saveRule(false)
	if c.ruleEditor.err.Peek() == "" {
		t.Fatal("invalid rule")
	}
	c.ruleEditor.days.Set("")
	tt.Frame()
	if e := tt.Click("保存"); e != nil {
		t.Fatal(e, tt.Texts())
	}
	tt.Frame()
	for _, id := range []string{"custom", "another"} {
		c.category.Set(id)
		c.refreshResults()
		if r := c.results.Peek(); len(r) != 1 || r[0].ID != "file1" || r[0].Category != "file" {
			t.Fatal(id, r)
		}
	}
	for _, v := range c.quickCategories() {
		if v.ID == "custom" || v.ID == "another" {
			t.Fatal("manual write into smart tag")
		}
	}
}
func TestRuleSourceAndCancellation(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "工程 Report.pdf"), []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	match := config.SmartRule{Extensions: "PDF", Days: 2}.Matcher(time.Now())
	if r, e := readRuleFolder(d, "工程 rep", match, func() bool { return false }); e != nil || len(r) != 1 || r[0].Category != "disk" {
		t.Fatal(r, e)
	}
	if r, e := readRuleFolder(d, "", match, func() bool { return true }); e != nil || len(r) != 0 {
		t.Fatal(r, e)
	}
	if _, e := readRuleFolder(filepath.Join(d, "missing"), "", match, func() bool { return false }); e == nil {
		t.Fatal("missing folder accepted")
	}
}
