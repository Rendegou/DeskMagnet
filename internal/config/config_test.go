package config

import (
	"path/filepath"
	"testing"
)

func TestSettingsAndMetaAtomicPersistence(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	cfg := store.Settings()
	if cfg.Hotkey != "Alt+Space" || cfg.HotkeyScope != ScopeDesktopOnly || cfg.Theme != ThemeSystem || !cfg.DisableInGames {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	cfg.Hotkey = "Ctrl+K"
	cfg.HotkeyScope = ScopeGlobal
	cfg.DisableInGames = false
	cfg.Theme = ThemeDark
	cfg.IconStyle = IconStyleNative
	if err := store.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	pinned, err := store.TogglePin("item-1")
	if err != nil || !pinned {
		t.Fatalf("TogglePin = (%v, %v), want (true, nil)", pinned, err)
	}
	if err := store.SetCategory("item-1", "ai"); err != nil {
		t.Fatalf("SetCategory: %v", err)
	}
	if err := store.RecordLaunch("item-1"); err != nil {
		t.Fatalf("RecordLaunch: %v", err)
	}

	// Baseline first-seen and verify subsequent new item detection
	first := store.SyncFirstSeen([]string{"item-1", "item-2"})
	if len(first) != 0 {
		t.Fatalf("baseline scan should not flag existing items as new, got %v", first)
	}
	added := store.SyncFirstSeen([]string{"item-1", "item-2", "item-3"})
	if !added["item-3"] || added["item-1"] {
		t.Fatalf("expected only item-3 to be flagged as new, got %v", added)
	}
	// Plan B Inbox: organize item-3 -> clears new flag + sets category + pins
	if err := store.OrganizeItem("item-3", "dev", true); err != nil {
		t.Fatalf("OrganizeItem: %v", err)
	}
	afterOrg := store.SyncFirstSeen([]string{"item-1", "item-2", "item-3"})
	if afterOrg["item-3"] {
		t.Fatalf("expected item-3 to be cleared from inbox after OrganizeItem")
	}
	// Add item-4 and dismiss all
	added2 := store.SyncFirstSeen([]string{"item-1", "item-2", "item-3", "item-4"})
	if !added2["item-4"] {
		t.Fatalf("expected item-4 to be flagged as new")
	}
	if err := store.DismissNew(nil); err != nil {
		t.Fatalf("DismissNew: %v", err)
	}
	if left := store.SyncFirstSeen([]string{"item-1", "item-2", "item-3", "item-4"}); len(left) != 0 {
		t.Fatalf("expected inbox empty after DismissNew(nil), got %v", left)
	}

	// Plan 4: custom folder badge & color persistence + reset
	if err := store.SetFolderStyle("folder-1", "🔥", "coral"); err != nil {
		t.Fatalf("SetFolderStyle: %v", err)
	}
	if m := store.Meta(); m.FolderBadges["folder-1"] != "🔥" || m.FolderColors["folder-1"] != "coral" {
		t.Fatalf("SetFolderStyle mismatch: badges=%v colors=%v", m.FolderBadges, m.FolderColors)
	}
	if err := store.SetFolderStyle("folder-1", "__reset__", "__reset__"); err != nil {
		t.Fatalf("SetFolderStyle reset: %v", err)
	}
	if m := store.Meta(); m.FolderBadges["folder-1"] != "" || m.FolderColors["folder-1"] != "" {
		t.Fatalf("SetFolderStyle reset failed: badges=%v colors=%v", m.FolderBadges, m.FolderColors)
	}

	// Reopen from disk to verify atomic persistence
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	gotCfg := reopened.Settings()
	if gotCfg.Hotkey != "Ctrl+K" || gotCfg.HotkeyScope != ScopeGlobal || gotCfg.DisableInGames || gotCfg.Theme != ThemeDark || gotCfg.IconStyle != IconStyleNative {
		t.Fatalf("reloaded settings mismatch: %+v", gotCfg)
	}
	gotMeta := reopened.Meta()
	if gotMeta.CategoryOverrides["item-1"] != "ai" || gotMeta.LaunchCounts["item-1"] != 1 {
		t.Fatalf("reloaded meta mismatch: %+v", gotMeta)
	}
	if filepath.Dir(store.settingsPath) != dir {
		t.Fatalf("settings stored outside user data dir")
	}
}
