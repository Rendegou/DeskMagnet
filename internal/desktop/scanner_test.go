//go:build windows

package desktop

import (
	"encoding/json/v2"
	"testing"
	"time"
	"unicode/utf8"

	"deskmagnet/internal/config"
)

func TestRealDesktopScanPerformanceAndNonDestructive(t *testing.T) {
	store, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatalf("config.Open: %v", err)
	}

	start := time.Now()
	snap, idMap, err := Scan(store, true)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	t.Logf("Scanned Desktop (%s) in %v: %d items, %d folders, %d mapped icon paths",
		snap.DesktopPath, elapsed, len(snap.Items), len(snap.Folders), len(idMap))

	if snap.DesktopPath == "" {
		t.Fatalf("expected non-empty DesktopPath")
	}
	if elapsed > 2*time.Second {
		t.Errorf("desktop scan too slow: %v", elapsed)
	}

	// Verify 100% valid UTF-8 and encoding/json/v2 compatibility (used by mygo IPC!)
	for _, it := range snap.Items {
		if !utf8.ValidString(it.TargetPath) || !utf8.ValidString(it.Name) || !utf8.ValidString(it.Path) {
			t.Errorf("invalid UTF-8 in desktop item: name=%q target=%q", it.Name, it.TargetPath)
		}
	}
	for _, f := range snap.Folders {
		for _, it := range f.Files {
			if !utf8.ValidString(it.TargetPath) || !utf8.ValidString(it.Name) {
				t.Errorf("invalid UTF-8 in child item: folder=%q name=%q target=%q", f.Name, it.Name, it.TargetPath)
			}
		}
	}
	if _, err := json.Marshal(snap); err != nil {
		t.Fatalf("encoding/json/v2 Marshal(snap) failed: %v", err)
	}
}
