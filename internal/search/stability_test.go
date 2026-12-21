package search

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"deskmagnet/internal/desktop"
)

func TestQueryBoundaries(t *testing.T) {
	e := NewEngine()
	if r := e.Query("", "", ""); r.Total != 0 || r.Items == nil {
		t.Fatalf("empty index: %+v", r)
	}
	e.Rebuild(desktop.Snapshot{
		Items:   []desktop.DesktopItem{{ID: "root", Name: "📁 版本Ａ-Data.txt", Ext: "TXT", Category: "file", Kind: desktop.KindFile}},
		Folders: []desktop.FolderEntry{{ID: "docs", Name: "资料", Files: []desktop.DesktopItem{{ID: "child", Name: "预算2026.pdf", Ext: "PDF", Category: "file", Kind: desktop.KindFile, ParentFolder: "资料"}}}},
	})
	for _, tt := range []struct{ view, category, q, id string }{
		{"", "", " \t\r\n", "root"}, {"all", "folder", "", "docs"},
		{"all", "file", " 资料   pdf ", "child"}, {"docs", "all", "YS", "child"},
		{"missing", "all", "预算", ""}, {"all", "game", "Data", ""},
		{"all", "all", strings.Repeat("a", 8192), ""}, {"all", "all", "📁", "root"},
		{"all", "all", "DATA", "root"}, {"all", "all", "\x00", ""},
	} {
		r := e.Query(tt.view, tt.category, tt.q)
		if r.Total != len(r.Items) || r.Query != tt.q {
			t.Fatal("response metadata mismatch")
		}
		if tt.id == "" {
			if r.Total != 0 {
				t.Errorf("unexpected results for %q", tt.q)
			}
			continue
		}
		if r.Total != 1 || r.Items[0].ID != tt.id {
			t.Errorf("query %q returned %+v", tt.q, r)
			continue
		}
		hit := r.Items[0]
		if hit.HighlightFrom < -1 || hit.HighlightFrom > hit.HighlightTo || hit.HighlightTo > utf8.RuneCountInString(hit.Name) {
			t.Errorf("invalid highlights %+v", hit)
		}
	}
	e.Rebuild(desktop.Snapshot{})
	if e.Query("docs", "all", "").Total != 0 || e.Query("all", "all", "预算").Total != 0 {
		t.Fatal("stale results after rebuild")
	}
}

// DESKMAGNET_SOAK extends the same snapshot consistency test for release checks.
// Keep the default short enough for ordinary builds and the race detector.
func TestConcurrentRebuildAndQuery(t *testing.T) {
	duration := 300 * time.Millisecond
	count := 128
	if arg := os.Getenv("DESKMAGNET_SOAK"); arg != "" {
		var err error
		duration, err = time.ParseDuration(arg)
		if err != nil || duration <= 0 {
			t.Fatal("invalid DESKMAGNET_SOAK")
		}
		count = 1000
	}
	var versions [2]desktop.Snapshot
	for v := range versions {
		for i := range count {
			versions[v].Items = append(versions[v].Items, desktop.DesktopItem{
				ID: fmt.Sprintf("%d-%d", v, i), Name: fmt.Sprintf("项目文档_%04d.pdf", i), Ext: "PDF", Category: "file", Kind: desktop.KindFile,
			})
		}
	}
	e := NewEngine()
	e.Rebuild(versions[0])
	var readers sync.WaitGroup
	var queries atomic.Int64
	done := make(chan struct{})
	for range 3 {
		readers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				r := e.Query("all", "file", "xmwd pdf")
				if r.Total != count || len(r.Items) != count {
					t.Errorf("partial snapshot %d", r.Total)
					return
				}
				prefix := r.Items[0].ID[:2]
				for _, it := range r.Items {
					if !strings.HasPrefix(it.ID, prefix) {
						t.Error("mixed generations")
						return
					}
				}
				queries.Add(1)
				time.Sleep(25 * time.Millisecond)
			}
		})
	}
	start := time.Now()
	next := time.Minute
	var m runtime.MemStats
	n := 0
	for time.Since(start) < duration && !t.Failed() {
		n++
		e.Rebuild(versions[n%2])
		if time.Since(start) >= next {
			runtime.GC()
			runtime.ReadMemStats(&m)
			t.Logf("elapsed=%s queries=%d rebuilds=%d heapKiB=%d goroutines=%d", next, queries.Load(), n, m.HeapAlloc/1024, runtime.NumGoroutine())
			next += time.Minute
		}
		time.Sleep(60 * time.Millisecond)
	}
	close(done)
	readers.Wait()
	if queries.Load() == 0 {
		t.Fatal("no queries completed")
	}
	t.Logf("%d entries, %d queries, %d rebuilds in %s", count, queries.Load(), n, time.Since(start))
}
