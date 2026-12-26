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
	WatchChanges(ctx, userDesktop, includePublic, func([]string) { onChange() })
}
func WatchChanges(ctx context.Context, userDesktop string, includePublic bool, onChange func([]string)) {
	watchDir := func(dir string) {
		if dir == "" {
			return
		}
		w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{
			Recursive:  true,
			Debounce:   120 * time.Millisecond,
			MaxDelay:   450 * time.Millisecond,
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
					var dirty []string
					for _, ev := range events {
						if ev.Path == "." || ev.Path == "" {
							dirty = nil
							break
						}
						for _, p := range []string{ev.Path, ev.OldPath} {
							if p != "" {
								name, _, _ := strings.Cut(p, "/")
								dirty = append(dirty, filepath.Join(dir, name))
							}
						}
					}
					onChange(dirty)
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
