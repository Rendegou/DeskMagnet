package main

import (
	"context"
	"fmt"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/nativeui"
	"deskmagnet/internal/search"
)

// nativeBackend adapts DeskApp & DeskService to nativeui.Backend with zero IPC/JSON overhead.
type nativeBackend struct {
	svc *DeskService
}

func (b nativeBackend) Bootstrap() nativeui.BootstrapState {
	p := b.svc.GetBootstrap()
	return nativeui.BootstrapState{
		Snapshot:    p.Snapshot,
		Settings:    p.Settings,
		Theme:       nativeui.ThemeState{Mode: p.Theme.Mode, Resolved: p.Theme.Resolved},
		HotkeyError: p.HotkeyError,
		AppVersion:  p.AppVersion,
		Drives:      p.Drives,
	}
}

func (b nativeBackend) Refresh() (desktop.Snapshot, error) {
	return b.svc.Refresh()
}

func (b nativeBackend) Search(view, category, query string) search.SearchResponse {
	return b.svc.Search(view, category, query)
}

func (b nativeBackend) SearchDrives(query string, limit int, kind string, canceled func() bool) driveindex.DriveSearchResponse {
	return b.svc.SearchDrives(query, limit, kind, canceled)
}

func (b nativeBackend) GetDriveStatuses() []driveindex.DriveStatus {
	return b.svc.GetDriveStatuses()
}

func (b nativeBackend) SetDriveEnabled(letter string, enabled bool) ([]driveindex.DriveStatus, error) {
	return b.svc.SetDriveEnabled(letter, enabled)
}

func (b nativeBackend) RebuildDriveIndex(letter string) {
	b.svc.RebuildDriveIndex(letter)
}

func (b nativeBackend) ListDirectory(path string) (desktop.DirectoryListing, error) {
	return b.svc.ListDirectory(path)
}

func (b nativeBackend) RenameFolder(path, newName string) (string, error) {
	return b.svc.RenameFolder(path, newName)
}

func (b nativeBackend) LaunchItem(id string) error {
	return b.svc.LaunchItem(id)
}

func (b nativeBackend) OpenFolderInExplorer(id string) error {
	return b.svc.OpenFolderInExplorer(id)
}

func (b nativeBackend) OpenPath(path string) error {
	return b.svc.OpenPath(path)
}

func (b nativeBackend) RevealItem(id string) error {
	return b.svc.RevealItem(id)
}

func (b nativeBackend) RevealPath(path string) error {
	return b.svc.RevealPath(path)
}

func (b nativeBackend) CopyPath(id string) error {
	return b.svc.CopyPath(id)
}

func (b nativeBackend) CopyRawPath(path string) error {
	return b.svc.CopyRawPath(path)
}

func (b nativeBackend) TrashItem(id string) (bool, error) {
	return b.svc.TrashItem(id)
}

func (b nativeBackend) OpenSystem(kind string) error {
	return b.svc.OpenSystem(kind)
}

func (b nativeBackend) RunSystemAction(action string) error {
	return b.svc.RunSystemAction(action)
}

func (b nativeBackend) GetRecycleBinInfo() desktop.RecycleBinInfo {
	return b.svc.GetRecycleBinInfo()
}

func (b nativeBackend) EmptyRecycleBin() (bool, error) {
	return b.svc.EmptyRecycleBin()
}

func (b nativeBackend) HidePanel() {
	b.svc.HidePanel()
}

func (b nativeBackend) ResetPosition() {
	b.svc.ResetPosition()
}

func (b nativeBackend) UpdateSettings(next config.Settings) (nativeui.SettingsResult, error) {
	res, err := b.svc.UpdateSettings(next)
	if err != nil {
		return nativeui.SettingsResult{}, err
	}
	return nativeui.SettingsResult{
		Settings:     res.Settings,
		Theme:        nativeui.ThemeState{Mode: res.Theme.Mode, Resolved: res.Theme.Resolved},
		HotkeyActive: res.HotkeyActive,
		HotkeyError:  res.HotkeyError,
	}, nil
}

func (b nativeBackend) SetHotkeyRecording(active bool) {
	b.svc.SetHotkeyRecording(active)
}

func (b nativeBackend) SetRailExpanded(expanded bool) error {
	return b.svc.SetRailExpanded(expanded)
}

func (b nativeBackend) DismissNewItems(ids []string) error {
	return b.svc.DismissNewItems(ids)
}

func (b nativeBackend) OrganizeNewItem(id, category string, pin bool) error {
	return b.svc.OrganizeNewItem(id, category, pin)
}

func (b nativeBackend) VisitFolder(id string) error {
	return b.svc.VisitFolder(id)
}

func (b nativeBackend) SetFolderStyle(id, badge, color string) error {
	return b.svc.SetFolderStyle(id, badge, color)
}

func (b nativeBackend) TogglePin(id string) (bool, error) {
	return b.svc.TogglePin(id)
}

func (b nativeBackend) SetItemCategory(id, cat string) error {
	return b.svc.SetItemCategory(id, cat)
}

func (b nativeBackend) GetIconPNG(ctx context.Context, path, ver, style, theme string) ([]byte, error) {
	if b.svc.app.icons == nil {
		return nil, nil
	}
	return b.svc.app.icons.GetIconPNG(ctx, path, ver, style, theme)
}

func (b nativeBackend) CheckUpdate() (nativeui.UpdateInfo, error) {
	info, err := b.svc.CheckUpdate()
	if err != nil {
		return nativeui.UpdateInfo{}, err
	}
	return nativeui.UpdateInfo{Version: info.Version, Notes: info.Notes, Size: info.Size}, nil
}

func (b nativeBackend) DownloadUpdate(version string) error {
	return b.svc.DownloadUpdate(version)
}

func (b nativeBackend) UpdateProgress() nativeui.UpdateProgress {
	received := b.svc.UpdateProgress()
	updates.Lock()
	total := updates.info.Size
	updates.Unlock()
	return nativeui.UpdateProgress{Received: received, Total: total}
}

func (b nativeBackend) InstallUpdate() error {
	return b.svc.InstallUpdate()
}

func (b nativeBackend) Quit() {
	b.svc.Quit()
}

func (b nativeBackend) ApplyCategories(changes, expected config.Categories) (config.Categories, error) {
	a := b.svc.app
	for id := range changes {
		if a.lookupPath(id) == "" {
			return nil, fmt.Errorf("项目已移除 · %s", id)
		}
	}
	previous, err := a.store.ApplyCategories(changes, expected)
	if err == nil {
		a.refreshMetadata()
	}
	return previous, err
}

func (b nativeBackend) ClearHistory() error {
	if e := b.svc.app.store.ClearHistory(); e != nil {
		return e
	}
	b.svc.app.refreshMetadata()
	return nil
}
