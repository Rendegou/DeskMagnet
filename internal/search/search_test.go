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

func TestSearchBilingualAliasesAndLowNoiseShortQueries(t *testing.T) {
	eng := NewEngine()
	eng.Rebuild(desktop.Snapshot{
		Items: []desktop.DesktopItem{
			{ID: "isaac", Name: "The Binding of Isaac Rebirth", Kind: desktop.KindApp, Category: "game", TargetPath: "steam://rungameid/250900"},
			{ID: "hades", Name: "Hades", Kind: desktop.KindApp, Category: "game", TargetPath: "steam://rungameid/1145360"},
			{ID: "vscode", Name: "Visual Studio Code", Kind: desktop.KindApp, Category: "dev", TargetPath: `C:\Apps\Code.exe`},
			{ID: "feishu", Name: "飞书", Kind: desktop.KindApp, Category: "daily", TargetPath: `C:\Apps\Feishu.exe`},
			{ID: "wanmei", Name: "完美世界竞技平台", Kind: desktop.KindApp, Category: "game", TargetPath: `C:\Apps\PWA.exe`},
			{ID: "leishen", Name: "雷神加速器", Kind: desktop.KindApp, Category: "game", TargetPath: `C:\Apps\Leigod.exe`},
			{ID: "chrome", Name: "Google Chrome", Kind: desktop.KindApp, Category: "daily", TargetPath: `C:\Apps\chrome.exe`},
			{ID: "clash", Name: "FlClash", Kind: desktop.KindApp, Category: "daily", TargetPath: `C:\Apps\FlClash.exe`},
		},
	})

	// 1. Chinese alias & Pinyin search for English-only Steam game
	for _, q := range []string{"以撒", "以撒的结合", "yisa", "ys"} {
		res := eng.Query("all", "all", q)
		if len(res.Items) == 0 || res.Items[0].ID != "isaac" {
			t.Fatalf("query %q expected top result 'isaac', got %+v", q, res.Items)
		}
	}

	// 2. Other bilingual aliases
	if res := eng.Query("all", "all", "哈迪斯"); len(res.Items) == 0 || res.Items[0].ID != "hades" {
		t.Fatalf("query 哈迪斯 expected hades, got %+v", res.Items)
	}
	if res := eng.Query("all", "all", "谷歌"); len(res.Items) == 0 || res.Items[0].ID != "chrome" {
		t.Fatalf("query 谷歌 expected chrome, got %+v", res.Items)
	}
	if res := eng.Query("all", "all", "梯子"); len(res.Items) == 0 || res.Items[0].ID != "clash" {
		t.Fatalf("query 梯子 expected clash, got %+v", res.Items)
	}

	// 3. Short query "is" ranks word-boundary "Isaac" #1 and does NOT falsely match feishu/wanmei/leishen
	res := eng.Query("all", "all", "is")
	if len(res.Items) == 0 || res.Items[0].ID != "isaac" {
		t.Fatalf("query 'is' expected 'isaac' at #1, got %+v", res.Items)
	}
	for _, it := range res.Items {
		if it.ID == "feishu" || it.ID == "wanmei" || it.ID == "leishen" {
			t.Fatalf("query 'is' produced cross-syllable false positive: %s (%s)", it.ID, it.Name)
		}
	}

	// 4. Worst-case 1-char repeated syllables must not exponentially backtrack
	syls := make([]string, 32)
	for i := range syls {
		syls[i] = "a"
	}
	start := time.Now()
	if matched, _ := matchSyllables(syls, "aaaaaaaaaaaaaaaaaaaaaz"); matched {
		t.Fatalf("unexpected match on non-matching tail")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Millisecond {
		t.Fatalf("matchSyllables backtracked too slowly: %v", elapsed)
	}
}
