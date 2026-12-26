package nativeui

import (
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
	"strings"
	"testing"
	"time"
)

func TestArithmeticExpressions(t *testing.T) {
	for input, want := range map[string]string{"168*24": "4032", "-(3+2)*4": "-20", "3/2": "1.5", "1.5%1": "0.5", "0.1+0.2": "0.3"} {
		if got, ok := calculate(input); !ok || got != want {
			t.Fatal(input, got)
		}
	}
	for _, q := range []string{"", "1/0", "0%0", "exit()", "os.Remove(x)", "1<<4", "2+", "1e500", strings.Repeat("3", 257)} {
		if v, ok := calculate(q); ok {
			t.Fatal(q, v)
		}
	}
}
func TestQueryCommands(t *testing.T) {
	b := newStubBackend()
	b.drives = nil
	c := NewController(b)
	for q, want := range map[string]string{"ext:pdf report": "file1", "type:app chrome": "app2", ">taskmgr": "pc_taskmgr", "=168*24": "calc:4032", "c: type:file report": "file1"} {
		c.query.Set(q)
		c.refreshResults()
		if r := c.results.Peek(); len(r) != 1 || r[0].ID != want {
			t.Fatal(q, r)
		}
	}
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.Local)
	entries := []search.SearchResult{{DesktopItem: desktop.DesktopItem{ID: "1", LastLaunched: 1, ModTime: now.Unix()}}, {DesktopItem: desktop.DesktopItem{ID: "2", LastLaunched: 2, ModTime: now.AddDate(0, 0, -1).Unix()}}, {DesktopItem: desktop.DesktopItem{ID: "3", ModTime: now.AddDate(0, 0, 1).Unix()}}}
	for q, want := range map[string]string{"recent:": "21", "今天": "1", "recent: today:": "1"} {
		r := parseOptions(q, ResultTypeApp).filter(entries, now)
		got := ""
		for _, it := range r {
			got += it.ID
		}
		if got != want {
			t.Fatal(q, got)
		}
	}
}

func TestFilterOnlyIncludesChildrenAndFolderHistory(t *testing.T) {
	b := newStubBackend()
	b.drives = nil
	b.snap.Folders[0].LastLaunched = 90
	for _, path := range []string{"C:/Work A/Same.PDF", "D:/Work B/Same.pdf", "D:/Work B/Same.pdf.bak"} {
		b.snap.Folders[0].Files = append(b.snap.Folders[0].Files, desktop.DesktopItem{ID: path, Path: path, Name: "Same", Kind: desktop.KindFile, Category: "file", ParentID: "f1"})
	}
	b.eng.Rebuild(b.snap)
	c := NewController(b)
	for q, want := range map[string]string{"recent:": "f1", "D: ext:pdf": "D:/Work B/Same.pdf", "type:folder": "f1", "D: type:file ext:PDF Same": "D:/Work B/Same.pdf"} {
		c.query.Set(q)
		c.refreshResults()
		if r := c.results.Peek(); len(r) != 1 || r[0].ID != want {
			t.Fatal(q, r)
		}
	}
	for _, q := range []string{"type:app ext:pdf", "ext:pdf type:app"} {
		c.query.Set(q)
		c.refreshResults()
		if len(c.results.Peek()) != 0 || parseOptions(q, ResultTypeFile).driveQuery() != "" {
			t.Fatal(q)
		}
	}
}
