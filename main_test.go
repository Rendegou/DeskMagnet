//go:build windows

package main

import (
	"reflect"
	"testing"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
)

func TestStaleItemActionsAndRailPersistence(t *testing.T) {
	dir := t.TempDir()
	store, err := config.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := &DeskApp{store: store, search: search.NewEngine(), itemByID: map[string]desktop.DesktopItem{
		"current": {ID: "current", Path: "example.txt"},
	}, folderByID: map[string]desktop.FolderEntry{"folder": {Path: "example"}}}
	svc := DeskService{app: app}
	if app.lookupPath("current") != "example.txt" || app.lookupPath("folder") != "example" || app.lookupPath("gone") != "" {
		t.Fatal("lookup mismatch")
	}
	if ok, err := svc.TrashItem("gone"); ok || err != nil {
		t.Fatalf("unexpected trash result %v %v", ok, err)
	}
	if err := svc.LaunchItem("gone"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RevealItem("gone"); err != nil {
		t.Fatal(err)
	}
	if err := svc.OpenFolderInExplorer("gone"); err != nil {
		t.Fatal(err)
	}
	if len(store.Meta().LaunchCounts) > 0 {
		t.Fatal("stale entry counted as a launch")
	}
	cfg := store.Settings()
	cfg.Hotkey = "Ctrl+A+B"
	if _, err := svc.UpdateSettings(cfg); err == nil || !reflect.DeepEqual(store.Settings(), config.DefaultSettings()) {
		t.Fatal("invalid hotkey accepted")
	}
	for _, expanded := range []bool{true, true, false, true} {
		if err := svc.SetRailExpanded(expanded); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := config.Open(dir)
	if err != nil || !saved.Settings().RailExpanded {
		t.Fatalf("rail state not persisted: %v", err)
	}
}
