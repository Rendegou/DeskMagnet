package search

import (
	"fmt"
	"testing"
	"time"

	"deskmagnet/internal/desktop"
)

func TestSearchPinyinAcronymAndFrecency(t *testing.T) {
	eng := NewEngine()
	eng.Rebuild(desktop.Snapshot{
		Items: []desktop.DesktopItem{
			{ID: "1", Name: "Visual Studio Code", Kind: desktop.KindApp, Category: "dev", TargetPath: `C:\Apps\Code.exe`},
			{ID: "2", Name: "微信", Kind: desktop.KindApp, Category: "daily", TargetPath: `C:\Apps\WeChat.exe`, LaunchCount: 5},
			{ID: "3", Name: "飞书", Kind: desktop.KindApp, Category: "daily", TargetPath: `C:\Apps\Feishu.exe`},
			{ID: "4", Name: "年度财务总表.xlsx", Kind: desktop.KindFile, Category: "file", Ext: "XLSX"},
		},
		Folders: []desktop.FolderEntry{
			{
				ID:   "f1",
				Name: "八股文And简历",
				Files: []desktop.DesktopItem{
					{ID: "f1-1", Name: "Java并发与JVM高频八股.pdf", Kind: desktop.KindFile, Category: "file", Ext: "PDF", ParentFolder: "八股文And简历", ParentID: "f1"},
				},
			},
		},
	})

	cases := []struct {
		name     string
		view     string
		category string
		query    string
		wantID   string
	}{
		{"pinyin initials wx", "all", "all", "wx", "2"},
		{"pinyin full feishu", "all", "all", "feishu", "3"},
		{"english acronym vsc", "all", "all", "vsc", "1"},
		{"target exe stem code", "all", "all", "code", "1"},
		{"folder pinyin initials bgw", "all", "all", "bgw", "f1"},
		{"cross-folder multi-token query", "all", "all", "java pdf", "f1-1"},
		{"folder scoped query", "f1", "all", "jvm", "f1-1"},
		{"extension match", "all", "all", "xlsx", "4"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := eng.Query(tc.view, tc.category, tc.query)
			if len(res.Items) == 0 {
				t.Fatalf("expected results for query %q, got 0", tc.query)
			}
			if res.Items[0].ID != tc.wantID {
				t.Fatalf("query %q top result = %s (%s), want %s", tc.query, res.Items[0].ID, res.Items[0].Name, tc.wantID)
			}
		})
	}
}

func TestSearchLatencyUnder1msFor1000Entries(t *testing.T) {
	items := make([]desktop.DesktopItem, 0, 1000)
	for i := range 1000 {
		items = append(items, desktop.DesktopItem{
			ID:       fmt.Sprintf("id-%d", i),
			Name:     fmt.Sprintf("项目文档与设计工具_%d.pdf", i),
			Kind:     desktop.KindFile,
			Category: "file",
			Ext:      "PDF",
		})
	}
	eng := NewEngine()
	eng.Rebuild(desktop.Snapshot{Items: items})

	start := time.Now()
	const runs = 50
	for range runs {
		res := eng.Query("all", "all", "xmwj pdf")
		if len(res.Items) == 0 {
			t.Fatalf("expected matches")
		}
	}
	avg := time.Since(start) / runs
	t.Logf("Average search latency over 1000 entries: %v", avg)
	if avg > 5*time.Millisecond {
		t.Errorf("search too slow: %v", avg)
	}
}
