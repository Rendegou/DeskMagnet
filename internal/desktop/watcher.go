package desktop

import (
	"context"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// WatchDesktop watches the user's Desktop (and optionally Public Desktop) for
// file/folder additions, removals, and renames, invoking onChange after debounce.
func WatchDesktop(ctx context.Context, userDesktop string, includePublic bool, onChange func()) {
	watchDir := func(dir string) {
		if dir == "" {
			return
		}
		w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{
			Recursive: true,
			Debounce:  120 * time.Millisecond,
			MaxDelay:  450 * time.Millisecond,
			MaxEntries: 4096,
			Ignore: func(p string, isDir bool) bool {
				// Only watch Desktop top-level + direct folder children (depth <= 2)
				// to keep handle & CPU usage ultra-low.
				if strings.Count(p, "/") >= 2 {
					return true
				}
				base := filepath.Base(p)
				return shouldIgnoreEntry(base)
			},
		})
		if err != nil {
			log.Printf("watch %s: %v", dir, err)
			return
		}
		go func() {
			defer w.Close()
			for {
				events, err := w.Next(ctx)
				if err != nil {
					return
				}
				if len(events) > 0 {
					onChange()
				}
			}
		}()
	}

	watchDir(userDesktop)
	if includePublic {
		pub := PublicDesktopDir()
		if pub != "" && !strings.EqualFold(filepath.Clean(pub), filepath.Clean(userDesktop)) {
			watchDir(pub)
		}
	}
}
