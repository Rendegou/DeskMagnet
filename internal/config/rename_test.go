package config

import "testing"

func TestRenameIDsMigratesAllMeta(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.TogglePin("old-folder"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.TogglePin("old-child"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetCategory("old-child", "ai"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetFolderStyle("old-folder", "新", "violet"); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordLaunch("old-folder"); err != nil {
		t.Fatal(err)
	}
	if err := store.RenameIDs(map[string]string{
		"old-folder": "new-folder",
		"old-child":  "new-child",
	}); err != nil {
		t.Fatal(err)
	}
	meta := store.Meta()
	if len(meta.PinnedIDs) != 2 || meta.PinnedIDs[0] != "new-folder" || meta.PinnedIDs[1] != "new-child" {
		t.Fatalf("pinned not migrated: %+v", meta.PinnedIDs)
	}
	if meta.CategoryOverrides["new-child"] != "ai" || meta.CategoryOverrides["old-child"] != "" {
		t.Fatalf("category not migrated: %+v", meta.CategoryOverrides)
	}
	if meta.FolderColors["new-folder"] != "violet" || meta.FolderBadges["new-folder"] != "新" {
		t.Fatalf("folder style not migrated: %+v / %+v", meta.FolderColors, meta.FolderBadges)
	}
	if meta.LaunchCounts["new-folder"] != 1 || meta.LastLaunched["new-folder"] == 0 || meta.FirstSeen["old-folder"] != 0 {
		t.Fatalf("frecency not migrated: counts=%+v last=%+v", meta.LaunchCounts, meta.LastLaunched)
	}

	// Migration is persisted to disk so a reopened store sees the new keys.
	reopened, err := Open(store.dir)
	if err != nil {
		t.Fatal(err)
	}
	if m := reopened.Meta(); m.PinnedIDs == nil || m.FolderColors["new-folder"] != "violet" {
		t.Fatalf("migration not persisted: %+v", m)
	}
}
