//go:build windows

package desktop

import (
	"deskmagnet/internal/config"
	"slices"
	"time"
)

// WithMetadata publishes a new snapshot without touching files or mutating
// snapshots still held by the renderer. Unchanged child slices are shared.
func (s Snapshot) WithMetadata(meta config.Meta) Snapshot {
	s.UpdatedAt = time.Now().UnixMilli()
	pins := make(map[string]bool, len(meta.PinnedIDs))
	for _, id := range meta.PinnedIDs {
		pins[id] = true
	}
	update := func(items []DesktopItem, parentColor string) []DesktopItem {
		out := items
		changed := false
		for i, it := range items {
			id := it.ID
			it.Pinned = pins[id]
			it.LaunchCount = meta.LaunchCounts[id]
			it.LastLaunched = meta.LastLaunched[id]
			it.IsNew = it.ParentID == "" && meta.FirstSeen[id] > 0
			it.ParentColor = parentColor
			if it.Kind != KindFolder {
				it.Category = meta.CategoryOverrides[id]
				if it.Category == "" {
					it.Category = autoCategorize(it.Name, it.RawName, it.Ext, ShortcutInfo{TargetPath: it.TargetPath}, it.Kind)
				}
			}
			if it != items[i] {
				if !changed {
					out = slices.Clone(items)
					changed = true
				}
				out[i] = it
			}
		}
		if changed {
			sortItems(out)
		}
		return out
	}
	s.Items = update(s.Items, "")
	s.Folders = slices.Clone(s.Folders)
	for i := range s.Folders {
		f := &s.Folders[i]
		id := f.ID
		f.Pinned = pins[id]
		f.LaunchCount = meta.LaunchCounts[id]
		f.LastLaunched = meta.LastLaunched[id]
		f.IsNew = meta.FirstSeen[id] > 0
		pal := paletteForFolder(f.Name, meta.FolderColors[id])
		f.Color, f.DarkColor, f.Stamp, f.ColorKey = pal.Color, pal.Dark, pal.Stamp, pal.Key
		f.CustomBadge = meta.FolderBadges[id]
		f.Badge = f.CustomBadge
		if f.Badge == "" {
			f.Badge = defaultFolderBadge(f.Name)
		}
		f.Files = update(f.Files, f.Color)
	}
	sortFolders(s.Folders)
	return s
}
