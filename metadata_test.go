//go:build windows

package main

import (
	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
	"testing"
)

func TestMetadataActionsWithoutScan(t *testing.T) {
	st, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.SyncFirstSeen([]string{"a", "f"})
	st.SyncFirstSeen([]string{"b"})
	old := desktop.Snapshot{Items: []desktop.DesktopItem{{ID: "a", Kind: desktop.KindApp, Name: "Chrome"}, {ID: "b", Kind: desktop.KindFile, Name: "资料.pdf", IsNew: true}}, Folders: []desktop.FolderEntry{{Name: "学习", ID: "f", Files: []desktop.DesktopItem{{ID: "kid", Kind: desktop.KindFile, ParentID: "f", Name: "笔记.txt"}}}}}
	// No icon service: an accidental filesystem rescan will fail this test.
	a := &DeskApp{store: st, search: search.NewEngine()}
	a.publishSnapshot(old)
	svc := DeskService{app: a}
	if err := svc.OrganizeNewItem("b", "tag_1", true); err != nil {
		t.Fatal(err)
	}
	if b := a.snapshot.Items[0]; b.ID != "b" || !b.Pinned || b.IsNew || b.Category != "tag_1" {
		t.Fatal(b)
	}
	if err := svc.SetFolderStyle("f", "研", "blue"); err != nil {
		t.Fatal(err)
	}
	if err := svc.VisitFolder("f"); err != nil {
		t.Fatal(err)
	}
	if f := a.folderByID["f"]; f.LaunchCount != 1 || f.Badge != "研" || f.Files[0].ParentColor != f.Color {
		t.Fatal(f)
	}
	if err := svc.SetItemCategory("b", "auto"); err != nil {
		t.Fatal(err)
	}
	if ok, err := svc.TogglePin("b"); ok || err != nil {
		t.Fatal(ok, err)
	}
	if r := a.search.Query("all", "file", "资料"); r.Total != 1 || r.Items[0].Pinned {
		t.Fatal(r)
	}
	if old.Items[0].ID != "a" || !old.Items[1].IsNew || old.Folders[0].Files[0].ParentColor != "" {
		t.Fatal("published snapshot mutated")
	}
	old.Items[1].Name = "更新.xlsx"
	a.publishSnapshot(old)
	if a.search.Query("all", "all", "资料").Total != 0 || a.search.Query("all", "all", "更新").Total != 1 {
		t.Fatal("stale tokens after rename")
	}
}
