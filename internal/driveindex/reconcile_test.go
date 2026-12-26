package driveindex

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fixtureManager(root, cache string) *Manager {
	return &Manager{cacheDir: cache, fixedInfo: []FixedDriveInfo{{Letter: "T", Root: root}}, drives: map[string]*driveWorker{"T": {letter: "T", root: root, enabled: true, state: "ready"}}, searchCache: map[string]searchCacheEntry{}}
}
func TestOfflineAndLiveSize(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	m := fixtureManager(root, cache)
	defer m.Close()
	path := filepath.Join(root, "new.txt")
	write := func(s string) {
		if e := os.WriteFile(path, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("a")
	file := m.indexPath("T")
	if _, e := writeIndexFile(file, []string{root}, []rawEntry{{name: "old.txt"}}, 1); e != nil {
		t.Fatal(e)
	}
	m.mu.Lock()
	m.applyDriveLocked("T", true, false)
	m.mu.Unlock()
	if m.Search("old", 10, false).Total != 1 {
		t.Fatal("missing checkpoint")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	m.runScan(ctx, "T", root, file, false)
	if m.Search("old", 10, false).Total != 1 {
		t.Fatal("cancel dropped mapping")
	}
	m.runScan(t.Context(), "T", root, file, false)
	if m.Search("old", 10, false).Total != 0 || m.Search("new", 10, false).Total != 1 {
		t.Fatal("offline delta")
	}
	for i := range 40 {
		if i%5 == 0 {
			write("expanded")
		}
		time.Sleep(35 * time.Millisecond)
		r := m.Search("new", 10, false, "file|-size")
		if len(r.Items) == 1 && r.Items[0].Size == 8 && r.Items[0].SizeKnown {
			return
		}
	}
	t.Fatal("size write not observed")
}
