package nativeui

import (
	"context"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/search"
)

// ThemeState describes the user-chosen theme mode and its resolved light/dark value.
type ThemeState struct {
	Mode     config.ThemeMode
	Resolved string // "light" | "dark"
}

// SettingsResult returns persisted settings plus live hotkey registration status.
type SettingsResult struct {
	Settings     config.Settings
	Theme        ThemeState
	HotkeyActive bool
	HotkeyError  string
}

// UpdateInfo mirrors the GitHub Release update payload from update.go.
type UpdateInfo struct {
	Version string
	Notes   string
	Size    int64
}

// UpdateProgress reports active background update download progress.
type UpdateProgress struct {
	Received int64
	Total    int64
}

// BootstrapState is the initial state snapshot delivered synchronously to the GPU-native view.
type BootstrapState struct {
	Snapshot    desktop.Snapshot
	Settings    config.Settings
	Theme       ThemeState
	HotkeyError string
	AppVersion  string
	Drives      []driveindex.DriveStatus
}

// Backend defines the pure-Go app services consumed by the GPU-native UI.
type Backend interface {
	Bootstrap() BootstrapState
	Refresh() (desktop.Snapshot, error)
	Search(view, category, query string) search.SearchResponse
	SearchDrives(query string, limit int, kind string, canceled func() bool) driveindex.DriveSearchResponse
	GetDriveStatuses() []driveindex.DriveStatus
	SetDriveEnabled(letter string, enabled bool) ([]driveindex.DriveStatus, error)
	RebuildDriveIndex(letter string)
	ListDirectory(path string) (desktop.DirectoryListing, error)
	RenameFolder(path, newName string) (string, error)
	LaunchItem(id string) error
	OpenFolderInExplorer(id string) error
	OpenPath(path string) error
	RevealItem(id string) error
	RevealPath(path string) error
	CopyPath(id string) error
	CopyRawPath(path string) error
	TrashItem(id string) (bool, error)
	OpenSystem(kind string) error
	RunSystemAction(action string) error
	GetRecycleBinInfo() desktop.RecycleBinInfo
	EmptyRecycleBin() (bool, error)
	HidePanel()
	ResetPosition()
	UpdateSettings(next config.Settings) (SettingsResult, error)
	SetHotkeyRecording(active bool)
	SetRailExpanded(expanded bool) error
	DismissNewItems(ids []string) error
	OrganizeNewItem(id, category string, pin bool) error
	VisitFolder(id string) error
	SetFolderStyle(id, badge, color string) error
	TogglePin(id string) (bool, error)
	SetItemCategory(id, cat string) error
	ApplyCategories(changes, expected config.Categories) (config.Categories, error)
	GetIconPNG(ctx context.Context, path, ver, style, theme string) ([]byte, error)
	CheckUpdate() (UpdateInfo, error)
	DownloadUpdate(version string) error
	UpdateProgress() UpdateProgress
	InstallUpdate() error
	Quit()
}
