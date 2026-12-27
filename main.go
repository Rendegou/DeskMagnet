package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/hotkey"
	"deskmagnet/internal/nativeui"
	"deskmagnet/internal/search"
)

// Typed events pushed from Go to the WebView frontend.
var (
	EventDesktopUpdated    = mygo.NewEvent[desktop.Snapshot]("desktop:updated")
	EventPanelVisibility   = mygo.NewEvent[bool]("panel:visibility")
	EventThemeChanged      = mygo.NewEvent[ThemeState]("theme:changed")
	EventSettingsChanged   = mygo.NewEvent[config.Settings]("settings:changed")
	EventToast             = mygo.NewEvent[string]("app:toast")
	EventEditFolderStyle   = mygo.NewEvent[string]("folder:edit-style")
	EventDriveIndexUpdated = mygo.NewEvent[[]driveindex.DriveStatus]("drives:updated")
)

// ThemeState describes both the user's selected mode and the currently active resolved palette.
type ThemeState struct {
	Mode     config.ThemeMode `json:"mode"`
	Resolved string           `json:"resolved"` // "light" | "dark"
}

// BootstrapPayload delivers everything the frontend needs in a single IPC call on boot.
type BootstrapPayload struct {
	Snapshot     desktop.Snapshot         `json:"snapshot"`
	Settings     config.Settings          `json:"settings"`
	Theme        ThemeState               `json:"theme"`
	HotkeyActive bool                     `json:"hotkeyActive"`
	HotkeyError  string                   `json:"hotkeyError,omitempty"`
	Platform     string                   `json:"platform"`
	AppVersion   string                   `json:"appVersion"`
	FolderColors []ColorOption            `json:"folderColors"`
	Drives       []driveindex.DriveStatus `json:"drives"`
}

// ColorOption describes a matte folder palette option.
type ColorOption struct {
	Key   string `json:"key"`
	Color string `json:"color"`
	Dark  string `json:"dark"`
}

// SettingsResult returns the persisted settings plus live hotkey registration status.
type SettingsResult struct {
	Settings     config.Settings `json:"settings"`
	Theme        ThemeState      `json:"theme"`
	HotkeyActive bool            `json:"hotkeyActive"`
	HotkeyError  string          `json:"hotkeyError,omitempty"`
}

// DeskApp coordinates the DeskMagnet window, tray, desktop watcher, search engine,
// icon protocol handler, and Win32 hotkey hook.
type DeskApp struct {
	store  *config.Store
	icons  *desktop.IconService
	search *search.Engine
	drives *driveindex.Manager

	win     *mygo.Window
	uiCtrl  *nativeui.Controller
	tray    *mygo.Tray
	trayMnu *mygo.Menu
	hk      *hotkey.Manager

	refreshMu   sync.Mutex
	snapMu      sync.RWMutex
	snapshot    desktop.Snapshot
	itemByID    map[string]desktop.DesktopItem
	folderByID  map[string]desktop.FolderEntry
	hotkeyError string

	visMu            sync.Mutex
	panelOpen        bool
	panelSuspended   bool
	dirtySnapshot    bool
	dirtyDrives      bool
	hideTimer        *time.Timer
	idleTimer        *time.Timer
	trimTimer        *time.Timer
	lastShowAt       time.Time
	userMoved        bool
	customX          int
	customY          int
	programmaticMove atomic.Bool

	menuOpen        atomic.Int32
	recordingHotkey atomic.Bool
	quitting        atomic.Bool
	sessionEnding   atomic.Bool
	scanReady       chan struct{}
	scanOnce        sync.Once

	watchMu     sync.Mutex
	watchCancel context.CancelFunc
}

// DeskService exposes clean typed RPC methods to the frontend via mygo.Bind.
type DeskService struct {
	app *DeskApp
}

func (s *DeskService) GetBootstrap() BootstrapPayload {
	return s.app.bootstrapPayload()
}

func (s *DeskService) Refresh() (desktop.Snapshot, error) {
	return s.app.rescanAndBroadcast(false)
}

func (s *DeskService) Search(view, category, query string) search.SearchResponse {
	return s.app.search.Query(view, category, query)
}

func (s *DeskService) GetDriveStatuses() []driveindex.DriveStatus {
	if s.app.drives == nil {
		return []driveindex.DriveStatus{}
	}
	return s.app.drives.Statuses()
}

func (s *DeskService) SetDriveEnabled(letter string, enabled bool) ([]driveindex.DriveStatus, error) {
	return s.app.setDriveEnabled(letter, enabled)
}

func (s *DeskService) RebuildDriveIndex(letter string) {
	if s.app.drives != nil {
		s.app.drives.Rebuild(letter)
	}
}

func (s *DeskService) SearchDrives(query string, limit int, kind string, canceled func() bool) driveindex.DriveSearchResponse {
	if s.app.drives == nil {
		return driveindex.DriveSearchResponse{Items: []driveindex.DriveSearchItem{}, Query: query}
	}
	return s.app.drives.SearchInteractive(query, limit, kind, canceled)
}

func (s *DeskService) ListDirectory(path string) (desktop.DirectoryListing, error) {
	return desktop.ListDirectory(path, 1000)
}

func (s *DeskService) RenameFolder(path, newName string) (string, error) {
	return s.app.renameFolder(path, newName)
}

func (s *DeskService) OpenPath(path string) error {
	if path == "" {
		return nil
	}
	if err := desktop.ShellOpen(path); err != nil {
		if err2 := mygo.Shell.OpenPath(path); err2 != nil {
			return err
		}
	}
	if s.app.store.Settings().CloseOnLaunch {
		s.app.hidePanelAnimated()
	}
	return nil
}

func (s *DeskService) RevealPath(path string) error {
	if path == "" {
		return nil
	}
	if err := mygo.Shell.RevealItem(path); err != nil {
		return err
	}
	if s.app.store.Settings().CloseOnLaunch {
		s.app.hidePanelAnimated()
	}
	return nil
}

func (s *DeskService) CopyRawPath(path string) error {
	if path == "" {
		return nil
	}
	mygo.Clipboard.WriteText(path)
	return nil
}

func (s *DeskService) LaunchItem(id string) error {
	return s.app.launchItem(id)
}

func (s *DeskService) OpenFolderInExplorer(id string) error {
	return s.app.openFolderInExplorer(id)
}

func (s *DeskService) OpenSystem(kind string) error {
	if err := desktop.OpenSystemItem(kind); err != nil {
		return err
	}
	if s.app.store.Settings().CloseOnLaunch {
		s.app.hidePanelAnimated()
	}
	return nil
}

func (s *DeskService) RunSystemAction(action string) error {
	if err := desktop.RunSystemAction(action); err != nil {
		return err
	}
	if s.app.store.Settings().CloseOnLaunch {
		s.app.hidePanelAnimated()
	}
	return nil
}

func (s *DeskService) GetRecycleBinInfo() desktop.RecycleBinInfo {
	return desktop.QueryRecycleBin()
}

func (s *DeskService) EmptyRecycleBin() (bool, error) {
	info := desktop.QueryRecycleBin()
	if info.Items <= 0 {
		return false, nil
	}
	s.app.menuOpen.Add(1)
	defer s.app.menuOpen.Add(-1)

	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             s.app.win,
		Type:               mygo.MessageWarning,
		Message:            s.app.localize("永久清空回收站？", "Permanently empty the Recycle Bin?"),
		Detail:             s.app.localize("回收站内当前共有待清理项目，清空后将无法恢复。", "All items in the Recycle Bin will be permanently deleted."),
		Buttons:            []string{s.app.localize("取消", "Cancel"), s.app.localize("清空回收站", "Empty Recycle Bin")},
		DestructiveButtons: []int{1},
	})
	if err != nil || res.Button != 1 {
		return false, nil
	}
	if err := desktop.EmptyRecycleBin(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *DeskService) RevealItem(id string) error {
	path := s.app.lookupPath(id)
	if path == "" {
		return nil
	}
	if err := mygo.Shell.RevealItem(path); err != nil {
		return err
	}
	if s.app.store.Settings().CloseOnLaunch {
		s.app.hidePanelAnimated()
	}
	return nil
}

func (s *DeskService) HidePanel() {
	s.app.hidePanelAnimated()
}

func (s *DeskService) ResetPosition() {
	s.app.resetWindowPosition()
}

func (s *DeskService) ShowContextMenu(ctx context.Context, id string, isFolder bool) {
	s.app.showContextMenu(ctx, id, isFolder)
}

func (s *DeskService) UpdateSettings(next config.Settings) (SettingsResult, error) {
	return s.app.updateSettings(next)
}

func (s *DeskService) SetHotkeyRecording(active bool) {
	s.app.recordingHotkey.Store(active)
	if s.app.hk != nil {
		s.app.hk.SetSuspended(active)
	}
}

func (s *DeskService) SetRailExpanded(expanded bool) error {
	cfg := s.app.store.Settings()
	if cfg.RailExpanded == expanded {
		return nil
	}
	cfg.RailExpanded = expanded
	return s.app.store.SaveSettings(cfg)
}

func (s *DeskService) DismissNewItems(ids []string) error {
	if err := s.app.store.DismissNew(ids); err != nil {
		return err
	}
	s.app.refreshMetadata()
	return nil
}

func (s *DeskService) OrganizeNewItem(id, category string, pin bool) error {
	if err := s.app.store.OrganizeItem(id, category, pin); err != nil {
		return err
	}
	s.app.refreshMetadata()
	return nil
}

func (s *DeskService) VisitFolder(id string) error {
	if err := s.app.store.RecordLaunch(id); err != nil {
		return err
	}
	s.app.refreshMetadata()
	return nil
}

func (s *DeskService) SetFolderStyle(id, badge, color string) error {
	if err := s.app.store.SetFolderStyle(id, badge, color); err != nil {
		return err
	}
	s.app.refreshMetadata()
	return nil
}

func (s *DeskService) TogglePin(id string) (bool, error) {
	pinned, err := s.app.store.TogglePin(id)
	if err != nil {
		return false, err
	}
	s.app.refreshMetadata()
	return pinned, nil
}

func (s *DeskService) SetItemCategory(id, cat string) error {
	if err := s.app.store.SetCategory(id, cat); err != nil {
		return err
	}
	s.app.refreshMetadata()
	return nil
}

func (s *DeskService) CopyPath(id string) error {
	path := s.app.lookupPath(id)
	if path == "" {
		return nil
	}
	mygo.Clipboard.WriteText(path)
	return nil
}

func (s *DeskService) TrashItem(id string) (bool, error) {
	path := s.app.lookupPath(id)
	if path == "" {
		return false, nil
	}
	name := filepath.Base(path)
	s.app.menuOpen.Add(1)
	defer s.app.menuOpen.Add(-1)

	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             s.app.win,
		Type:               mygo.MessageWarning,
		Message:            s.app.localize("将“", "Move “") + name + s.app.localize("”移至回收站？", "” to the Recycle Bin?"),
		Detail:             s.app.localize("该操作会移动桌面上的原始文件到系统回收站，可随时从回收站还原。", "The original desktop item will move to the Recycle Bin. You can restore it from there."),
		Buttons:            []string{s.app.localize("取消", "Cancel"), s.app.localize("移至回收站", "Move to Recycle Bin")},
		DestructiveButtons: []int{1},
	})
	if err != nil || res.Button != 1 {
		return false, nil
	}
	if err := mygo.Shell.TrashItem(path); err != nil {
		return false, err
	}
	_, _ = s.app.rescanAndBroadcast(true)
	return true, nil
}

func (s *DeskService) Quit() {
	mygo.App.Quit()
}

func (a *DeskApp) localize(zh, en string) string {
	if a.store.Settings().Language == "en" {
		return en
	}
	return zh
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--apply-update" {
		if err := applyUpdate(); err != nil {
			log.Print(err)
		}
		return
	}
	mygo.App.SetName("DeskMagnet")
	mygo.App.SetVersion("1.2.1")

	setPanelMemoryBudget(false)

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	userDataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatalf("user data path: %v", err)
	}
	cacheDir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		cacheDir = filepath.Join(userDataDir, "cache")
	}

	store, err := config.Open(userDataDir)
	if err != nil {
		log.Fatalf("open config: %v", err)
	}

	// Sync initial AutoStart state from OS truth on startup
	cfg := store.Settings()
	if osLogin := mygo.App.OpenAtLogin(); cfg.AutoStart != osLogin {
		cfg.AutoStart = osLogin
		_ = store.SaveSettings(cfg)
	}

	// Ultra-fast (<1ms) desktop icon hiding BEFORE App.Run() & WebView2 spin-up
	// when the user has enabled HideDesktopIcons. First launch defaults to false (untouched).
	if cfg.HideDesktopIcons {
		_ = desktop.SetDesktopIconsHidden(true)
	}

	// Apply saved theme before creating any window to prevent flash
	applyMyGoTheme(cfg.Theme)

	iconSvc := desktop.NewNativeIconService(filepath.Join(cacheDir, "icons"))

	app := &DeskApp{
		store:      store,
		icons:      iconSvc,
		search:     search.NewEngine(),
		itemByID:   map[string]desktop.DesktopItem{},
		folderByID: map[string]desktop.FolderEntry{},
		scanReady:  make(chan struct{}),
	}
	app.drives = driveindex.NewManager(
		filepath.Join(cacheDir, "indexes"),
		cfg.IndexSkipNoise,
		func(statuses []driveindex.DriveStatus) {
			if app.uiCtrl != nil {
				app.uiCtrl.OnDrives(statuses)
			}
		},
		desktop.TrimProcessMemory,
	)

	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) {
		app.showPanel()
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		app.quitting.Store(true)
		if e != nil && e.SessionEnding {
			app.sessionEnding.Store(true)
		}
	})
	mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
		if e != nil && e.SessionEnding {
			app.sessionEnding.Store(true)
		}
		app.cleanup()
	})

	mygo.App.WhenReady(app.onReady)

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *DeskApp) onReady() {
	cfg := a.store.Settings()

	// 1. Start hotkey hook IMMEDIATELY so hotkey responds within milliseconds of login
	a.initHotkey(cfg)

	// 2. Kick off concurrent Desktop scan & opt-in drive index mount in background
	go func() {
		if _, err := a.rescanAndBroadcast(true); err != nil {
			log.Printf("initial desktop scan: %v", err)
		}
		a.scanOnce.Do(func() { close(a.scanReady) })
	}()
	if a.drives != nil && len(cfg.IndexedDrives) > 0 {
		go a.drives.SyncEnabled(cfg.IndexedDrives, cfg.IndexSkipNoise)
	}

	// 3. Create pure-Go Direct3D 11 GPU-native panel window (instant ~0ms open, zero WebView2!)
	a.createPanelWindow(!mygo.App.WasOpenedAtLogin())

	// 4. Listen for OS theme changes when in ThemeSystem mode
	mygo.Theme.OnUpdated(func() {
		if a.uiCtrl != nil {
			ts := a.currentThemeState()
			a.uiCtrl.OnTheme(nativeui.ThemeState{Mode: ts.Mode, Resolved: ts.Resolved})
		}
	})

	// 5. Start real-time Desktop file watcher
	a.restartWatcher(cfg.IncludePublicDesktop)

	// 6. Set up system tray icon & menu
	a.setupTray()
}

func (a *DeskApp) currentWin() *mygo.Window {
	a.visMu.Lock()
	defer a.visMu.Unlock()
	return a.win
}

func (a *DeskApp) createPanelWindow(showNow bool) *mygo.Window {
	if a.uiCtrl == nil {
		a.uiCtrl = nativeui.NewController(nativeBackend{svc: &DeskService{app: a}})
	}
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	winW, winH := a.computeWindowSize(d)
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:         "DeskMagnet",
		Content:       ui.View(a.uiCtrl.View),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableResize: true,
		SkipTaskbar:   true,
		AlwaysOnTop:   true,
		Width:         winW,
		Height:        winH,
	})

	w.OnClose(func(e *mygo.CloseEvent) {
		if e.Quitting || a.quitting.Load() {
			return
		}
		e.PreventDefault()
		a.hidePanelAnimated()
	})

	w.OnMove(func() {
		if a.programmaticMove.Load() || !a.isPanelOpen() {
			return
		}
		x, y := w.Position()
		a.visMu.Lock()
		a.userMoved = true
		a.customX = x
		a.customY = y
		a.visMu.Unlock()
	})

	w.OnBlur(func() {
		if !a.store.Settings().CloseOnBlur {
			return
		}
		if a.menuOpen.Load() > 0 || a.recordingHotkey.Load() {
			return
		}
		a.visMu.Lock()
		recentlyShown := time.Since(a.lastShowAt) < 220*time.Millisecond
		open := a.panelOpen
		a.visMu.Unlock()
		if !open || recentlyShown {
			return
		}
		a.hidePanelAnimated()
	})

	a.visMu.Lock()
	a.win = w
	a.visMu.Unlock()

	if showNow {
		a.showPanel()
	}
	return w
}

func (a *DeskApp) suspendIdlePanel() {
	a.visMu.Lock()
	if a.panelOpen || a.quitting.Load() || a.menuOpen.Load() > 0 || a.win == nil || !a.store.Settings().IdleSuspend {
		a.idleTimer = nil
		a.visMu.Unlock()
		return
	}
	oldWin := a.win
	a.win = nil
	a.panelSuspended = false
	a.idleTimer = nil
	a.visMu.Unlock()

	oldWin.Destroy()
	if a.icons != nil {
		a.icons.ClearMemCache()
	}
	runtime.GC()
	debug.FreeOSMemory()
	desktop.TrimProcessTreeMemory()
	// Give child msedgewebview2 processes a brief moment to exit, then do a final trim on DeskMagnet.exe
	time.AfterFunc(400*time.Millisecond, func() {
		if !a.isPanelOpen() {
			debug.FreeOSMemory()
			desktop.TrimProcessMemory()
		}
	})
}

func (a *DeskApp) cleanup() {
	// Do not block shutdown on a pending network request.
	if updates.TryLock() {
		if updates.staged != "" {
			os.Remove(updates.staged)
		}
		updates.Unlock()
	}
	a.watchMu.Lock()
	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
	a.watchMu.Unlock()

	if a.hk != nil {
		a.hk.Stop()
		a.hk = nil
	}
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	if a.icons != nil {
		a.icons.Close()
	}
	if a.drives != nil {
		a.drives.Close()
	}
	// On explicit manual user exit, restore native Windows desktop icons immediately.
	// On OS shutdown/restart (sessionEnding), preserve HideIcons=1 so next boot has
	// zero desktop-icon flash from millisecond 0! (NSIS uninstall always restores too.)
	if !a.sessionEnding.Load() {
		desktop.RestoreDesktopIconsIfNeeded()
	}
}

func (a *DeskApp) initHotkey(cfg config.Settings) {
	hk, err := hotkey.Start(cfg.Hotkey, cfg.HotkeyScope, cfg.DisableInGames, a.isPanelOpen, a.togglePanel)
	if err != nil {
		log.Printf("hotkey start %s: %v", cfg.Hotkey, err)
		a.snapMu.Lock()
		a.hotkeyError = err.Error()
		a.snapMu.Unlock()
		return
	}
	a.hk = hk
	a.snapMu.Lock()
	a.hotkeyError = ""
	a.snapMu.Unlock()
}

func (a *DeskApp) isPanelOpen() bool {
	a.visMu.Lock()
	defer a.visMu.Unlock()
	return a.panelOpen
}

func (a *DeskApp) togglePanel() {
	if a.isPanelOpen() {
		a.hidePanelAnimated()
	} else {
		a.showPanel()
	}
}

// computeWindowSize enforces a strict 16:10 island proportion with even (multiple-of-2) DIPs,
// adapting cleanly to any monitor resolution or Windows DPI scaling.
func (a *DeskApp) computeWindowSize(d mygo.Display) (int, int) {
	// Shadow-free crisp floating island with a tight 8px breathing margin on all sides.
	const (
		targetIslandW = 896
		targetIslandH = 560
		padX          = 16
		padY          = 16
	)
	islandW := targetIslandW
	islandH := targetIslandH

	maxW := int(float64(d.WorkArea.Width)*0.92) - padX
	maxH := int(float64(d.WorkArea.Height)*0.86) - padY

	if maxW > 0 && maxH > 0 {
		scale := 1.0
		if maxW < islandW {
			scale = min(scale, float64(maxW)/float64(islandW))
		}
		if maxH < islandH {
			scale = min(scale, float64(maxH)/float64(islandH))
		}
		if scale < 1.0 {
			scale = max(scale, 0.72)
			islandW = evenFloor(float64(islandW) * scale)
			islandH = evenFloor(float64(islandH) * scale)
		}
	}

	return islandW + padX, islandH + padY
}

func evenFloor(v float64) int {
	n := int(math.Floor(v))
	if n%2 != 0 {
		n--
	}
	return n
}

// Give the renderer and parallel scans room to allocate between collections.
// These are soft Go runtime budgets, separate from the mapped drive files.
func setPanelMemoryBudget(open bool) {
	if open {
		debug.SetMemoryLimit(64 << 20)
		debug.SetGCPercent(75)
		return
	}
	debug.SetGCPercent(25)
	debug.SetMemoryLimit(24 << 20)
}

func (a *DeskApp) showPanel() {
	a.visMu.Lock()
	if a.hideTimer != nil {
		a.hideTimer.Stop()
		a.hideTimer = nil
	}
	if a.idleTimer != nil {
		a.idleTimer.Stop()
		a.idleTimer = nil
	}
	if a.trimTimer != nil {
		a.trimTimer.Stop()
		a.trimTimer = nil
	}
	w := a.win
	if w == nil {
		a.visMu.Unlock()
		a.createPanelWindow(true)
		return
	}
	if !a.panelOpen {
		setPanelMemoryBudget(true)
	}
	a.panelOpen = true
	a.lastShowAt = time.Now()
	moved := a.userMoved
	cx, cy := a.customX, a.customY
	a.visMu.Unlock()

	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	winW, winH := a.computeWindowSize(d)
	a.programmaticMove.Store(true)
	w.SetSize(winW, winH)
	if moved {
		w.SetPosition(cx, cy)
	} else {
		x := d.WorkArea.X + (d.WorkArea.Width-winW)/2
		y := d.WorkArea.Y + 4
		w.SetPosition(x, y)
	}
	a.programmaticMove.Store(false)

	w.Show()
	w.Focus()
	desktop.ForceForegroundOwnWindow("DeskMagnet")
	if a.hk != nil {
		a.hk.Sync()
	}
	if a.uiCtrl != nil {
		a.uiCtrl.OnVisibility(true)
	}
}

func (a *DeskApp) resetWindowPosition() {
	w := a.currentWin()
	if w == nil {
		return
	}
	a.visMu.Lock()
	a.userMoved = false
	a.visMu.Unlock()

	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	winW, winH := a.computeWindowSize(d)
	a.programmaticMove.Store(true)
	w.SetSize(winW, winH)
	w.SetPosition(d.WorkArea.X+(d.WorkArea.Width-winW)/2, d.WorkArea.Y+4)
	a.programmaticMove.Store(false)
	if a.uiCtrl != nil {
		a.uiCtrl.OnToast(a.localize("已重置到顶部居中位置", "Position reset to top center"))
	}
}

func (a *DeskApp) hidePanelAnimated() {
	a.visMu.Lock()
	w := a.win
	if w == nil || !a.panelOpen {
		a.visMu.Unlock()
		return
	}
	a.panelOpen = false
	if a.hideTimer != nil {
		a.hideTimer.Stop()
	}
	if a.idleTimer != nil {
		a.idleTimer.Stop()
		a.idleTimer = nil
	}
	if a.trimTimer != nil {
		a.trimTimer.Stop()
		a.trimTimer = nil
	}
	if a.uiCtrl != nil {
		a.uiCtrl.OnVisibility(false)
	}
	// Keep the window alive until the close animation finishes.
	a.hideTimer = time.AfterFunc(nativeui.AnimIslandClose.Duration, func() {
		a.visMu.Lock()
		stillClosed := !a.panelOpen
		if stillClosed {
			setPanelMemoryBudget(false)
		}
		curW := a.win
		a.hideTimer = nil
		a.visMu.Unlock()
		if stillClosed && curW != nil {
			curW.Hide()
			if a.hk != nil {
				a.hk.Sync()
			}
		}
	})
	a.trimTimer = time.AfterFunc(45*time.Second, func() {
		if !a.isPanelOpen() && a.store.Settings().IdleSuspend {
			if a.uiCtrl != nil {
				a.uiCtrl.ClearIconCache()
			}
			if a.icons != nil {
				a.icons.ClearMemCache()
			}
			debug.FreeOSMemory()
			desktop.TrimProcessMemory()
		}
	})
	a.visMu.Unlock()
}

// configureLeanWebView2Env eliminates the heavyweight standalone Chromium GPU process
// (~175 MB Private RAM) and strips unused Edge subsystems (SmartScreen OOUI, component
// updater, background networking, media cache, oversized V8 heap) while keeping crisp
// transparent HiDPI rendering.
func configureLeanWebView2Env() {
	if os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS") != "" {
		return
	}
	flags := strings.Join([]string{
		"--disable-gpu",
		"--disable-gpu-compositing",
		"--disable-software-rasterizer",
		"--in-process-gpu",
		"--js-flags=--max-old-space-size=32",
		"--renderer-process-limit=1",
		"--disk-cache-size=1048576",
		"--media-cache-size=1",
		"--disable-extensions",
		"--disable-component-update",
		"--disable-background-networking",
		"--disable-sync",
		"--disable-default-apps",
		"--disable-domain-reliability",
		"--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection,Translate,OptimizationHints,MediaRouter",
	}, " ")
	_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", flags)
}

func (a *DeskApp) rescanAndBroadcast(broadcast bool, changes ...string) (desktop.Snapshot, error) {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	cfg := a.store.Settings()
	a.snapMu.RLock()
	prev := a.snapshot
	a.snapMu.RUnlock()
	snap, idToPath, err := desktop.ScanChanges(a.store, cfg.IncludePublicDesktop, prev, changes)
	if err != nil {
		return desktop.Snapshot{}, err
	}
	snap.UpdatedAt = time.Now().UnixMilli()

	a.icons.UpdatePaths(idToPath)
	a.publishSnapshot(snap)

	// Warm pre-baked desktop icons gently in the background so searching hits 0ms RAM cache
	if len(changes) == 0 {
		go a.icons.Prewarm(snap.Items, string(cfg.IconStyle), a.currentThemeState().Resolved, 0)
	}

	if broadcast && a.uiCtrl != nil {
		a.uiCtrl.OnSnapshot(snap)
	}
	return snap, nil
}
func (a *DeskApp) refreshMetadata() {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	a.snapMu.RLock()
	snap := a.snapshot
	a.snapMu.RUnlock()
	snap = snap.WithMetadata(a.store.Meta())
	a.publishSnapshot(snap)
	if a.uiCtrl != nil {
		a.uiCtrl.OnSnapshot(snap)
	}
}
func (a *DeskApp) publishSnapshot(snap desktop.Snapshot) {
	itemsMap := make(map[string]desktop.DesktopItem, len(snap.Items)*2)
	for _, it := range snap.Items {
		itemsMap[it.ID] = it
	}
	foldersMap := make(map[string]desktop.FolderEntry, len(snap.Folders))
	for _, f := range snap.Folders {
		foldersMap[f.ID] = f
		for _, child := range f.Files {
			itemsMap[child.ID] = child
		}
	}

	a.search.Rebuild(snap)

	a.snapMu.Lock()
	a.snapshot = snap
	a.itemByID = itemsMap
	a.folderByID = foldersMap
	a.snapMu.Unlock()
}

func (a *DeskApp) restartWatcher(includePublic bool) {
	a.watchMu.Lock()
	if a.watchCancel != nil {
		a.watchCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.watchCancel = cancel
	a.watchMu.Unlock()

	userDesktop, err := desktop.UserDesktopDir()
	if err != nil {
		return
	}
	desktop.WatchChanges(ctx, userDesktop, includePublic, func(paths []string) {
		if ctx.Err() == nil {
			_, _ = a.rescanAndBroadcast(true, paths...)
		}
	})
}

func (a *DeskApp) bootstrapPayload() BootstrapPayload {
	a.snapMu.RLock()
	snap := a.snapshot
	hkErr := a.hotkeyError
	a.snapMu.RUnlock()

	palettes := desktop.PaletteKeys()
	colors := make([]ColorOption, 0, len(palettes))
	for _, p := range palettes {
		colors = append(colors, ColorOption{Key: p.Key, Color: p.Color, Dark: p.Dark})
	}

	var drives []driveindex.DriveStatus
	if a.drives != nil {
		drives = a.drives.Statuses()
	}

	return BootstrapPayload{
		Snapshot:     snap,
		Settings:     a.store.Settings(),
		Theme:        a.currentThemeState(),
		HotkeyActive: a.hk != nil && hkErr == "",
		HotkeyError:  hkErr,
		Platform:     runtime.GOOS,
		AppVersion:   mygo.App.Version(),
		FolderColors: colors,
		Drives:       drives,
	}
}

func (a *DeskApp) currentThemeState() ThemeState {
	mode := a.store.Settings().Theme
	resolved := "light"
	switch mode {
	case config.ThemeDark:
		resolved = "dark"
	case config.ThemeLight:
		resolved = "light"
	default:
		if mygo.Theme.IsDark() {
			resolved = "dark"
		}
	}
	return ThemeState{Mode: mode, Resolved: resolved}
}

func applyMyGoTheme(mode config.ThemeMode) {
	switch mode {
	case config.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case config.ThemeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (a *DeskApp) lookupPath(id string) string {
	a.snapMu.RLock()
	defer a.snapMu.RUnlock()
	if it, ok := a.itemByID[id]; ok {
		return it.Path
	}
	if f, ok := a.folderByID[id]; ok {
		return f.Path
	}
	return ""
}

func (a *DeskApp) launchItem(id string) error {
	path := a.lookupPath(id)
	if path == "" {
		return nil
	}
	if err := desktop.ShellOpen(path); err != nil {
		if err2 := mygo.Shell.OpenPath(path); err2 != nil {
			return err
		}
	}
	_ = a.store.RecordLaunch(id)
	if a.store.Settings().CloseOnLaunch {
		a.hidePanelAnimated()
	}
	go a.refreshMetadata()
	return nil
}

func (a *DeskApp) openFolderInExplorer(id string) error {
	a.snapMu.RLock()
	f, ok := a.folderByID[id]
	a.snapMu.RUnlock()
	if !ok {
		return nil
	}
	if err := desktop.ShellOpen(f.Path); err != nil {
		return err
	}
	_ = a.store.RecordLaunch(id)
	if a.store.Settings().CloseOnLaunch {
		a.hidePanelAnimated()
	}
	return nil
}

func (a *DeskApp) renameFolder(path, newName string) (string, error) {
	oldPath := filepath.Clean(strings.TrimSpace(path))
	newPath, err := desktop.RenameItem(oldPath, newName)
	if err != nil {
		return "", a.localizeFolderError(err)
	}
	if oldPath != newPath {
		// Stable IDs are derived from paths; migrate metadata for the folder and
		// its direct children so pins, stickers and categories follow the rename.
		pairs := make(map[string]string)
		addPair := func(oldChild, newChild string) {
			oldID, newID := desktop.StableID(oldChild), desktop.StableID(newChild)
			if oldID != newID {
				pairs[oldID] = newID
			}
		}
		addPair(oldPath, newPath)
		if entries, readErr := os.ReadDir(newPath); readErr == nil {
			for _, entry := range entries {
				addPair(filepath.Join(oldPath, entry.Name()), filepath.Join(newPath, entry.Name()))
			}
		}
		if len(pairs) > 0 {
			_ = a.store.RenameIDs(pairs)
		}
	}
	if _, err := a.rescanAndBroadcast(true); err != nil {
		return newPath, err
	}
	return newPath, nil
}

func (a *DeskApp) localizeFolderError(err error) error {
	var msg string
	switch {
	case errors.Is(err, desktop.ErrFolderNameEmpty):
		msg = a.localize("名称不能为空", "Name cannot be empty")
	case errors.Is(err, desktop.ErrFolderNameInvalid):
		msg = a.localize("名称不能包含 \\ / : * ? \" < > | 中的字符", "Name cannot contain \\ / : * ? \" < > |")
	case errors.Is(err, desktop.ErrFolderNameTrailing):
		msg = a.localize("名称不能以空格或句点结尾", "Name cannot end with a space or period")
	case errors.Is(err, desktop.ErrFolderNameReserved):
		msg = a.localize("这是 Windows 保留设备名，不能使用", "This is a reserved Windows device name")
	case errors.Is(err, desktop.ErrFolderNameTooLong):
		msg = a.localize("名称过长（最多 255 个字符）", "Name is too long (max 255 characters)")
	case errors.Is(err, desktop.ErrFolderAlreadyExists):
		msg = a.localize("同一位置已存在同名文件夹", "A folder with that name already exists here")
	case errors.Is(err, desktop.ErrNotAFolder):
		msg = a.localize("只能重命名文件夹", "Only folders can be renamed")
	default:
		return err
	}
	return errors.New(msg)
}

func (a *DeskApp) updateSettings(next config.Settings) (SettingsResult, error) {
	prev := a.store.Settings()

	// Validate & update hotkey first so invalid shortcuts reject cleanly
	var hkErr string
	if parsed, err := hotkey.Parse(next.Hotkey); err != nil {
		return SettingsResult{}, err
	} else {
		next.Hotkey = parsed.Raw
		if a.hk != nil {
			if err := a.hk.Update(next.Hotkey, next.HotkeyScope, next.DisableInGames); err != nil {
				hkErr = err.Error()
			}
		} else {
			a.initHotkey(next)
		}
	}

	// Sync Windows startup registry entry
	if next.AutoStart != prev.AutoStart {
		if err := mygo.App.SetOpenAtLogin(next.AutoStart); err != nil {
			log.Printf("SetOpenAtLogin: %v", err)
			next.AutoStart = mygo.App.OpenAtLogin()
		}
	}

	// Sync HideDesktopIcons (reversible!)
	if next.HideDesktopIcons != prev.HideDesktopIcons {
		_ = desktop.SetDesktopIconsHidden(next.HideDesktopIcons)
	}

	// Save settings atomically
	if err := a.store.SaveSettings(next); err != nil {
		return SettingsResult{}, err
	}

	// Sync theme
	if next.Theme != prev.Theme {
		applyMyGoTheme(next.Theme)
	}
	ts := a.currentThemeState()

	// Refresh desktop index & watcher if public desktop inclusion toggled
	if next.IncludePublicDesktop != prev.IncludePublicDesktop {
		a.restartWatcher(next.IncludePublicDesktop)
		go func() {
			_, _ = a.rescanAndBroadcast(true)
		}()
	}

	// Sync drive index noise filter & idle suspend timer
	if a.drives != nil && next.IndexSkipNoise != prev.IndexSkipNoise {
		a.drives.SetSkipNoise(next.IndexSkipNoise)
	}
	if !next.IdleSuspend {
		a.visMu.Lock()
		if a.idleTimer != nil {
			a.idleTimer.Stop()
			a.idleTimer = nil
		}
		a.visMu.Unlock()
	}

	a.snapMu.Lock()
	a.hotkeyError = hkErr
	a.snapMu.Unlock()

	a.syncTrayState(next)

	if a.uiCtrl != nil {
		a.uiCtrl.OnTheme(nativeui.ThemeState{Mode: ts.Mode, Resolved: ts.Resolved})
		a.uiCtrl.OnSettings(next)
	}

	return SettingsResult{
		Settings:     next,
		Theme:        ts,
		HotkeyActive: a.hk != nil && hkErr == "",
		HotkeyError:  hkErr,
	}, nil
}

func (a *DeskApp) setDriveEnabled(letter string, enabled bool) ([]driveindex.DriveStatus, error) {
	if a.drives == nil {
		return []driveindex.DriveStatus{}, nil
	}
	norm := strings.ToUpper(strings.TrimSpace(letter))
	if len(norm) == 0 {
		return a.drives.Statuses(), nil
	}
	norm = norm[:1]

	cfg := a.store.Settings()
	idx := slices.Index(cfg.IndexedDrives, norm)
	if enabled && idx < 0 {
		cfg.IndexedDrives = append(cfg.IndexedDrives, norm)
	} else if !enabled && idx >= 0 {
		cfg.IndexedDrives = slices.Delete(cfg.IndexedDrives, idx, idx+1)
	}
	if err := a.store.SaveSettings(cfg); err != nil {
		return a.drives.Statuses(), err
	}

	statuses := a.drives.SetDriveEnabled(norm, enabled)
	if a.uiCtrl != nil {
		a.uiCtrl.OnSettings(a.store.Settings())
	}
	return statuses, nil
}

func (a *DeskApp) showContextMenu(ctx context.Context, id string, isFolder bool) {
	a.snapMu.RLock()
	item, hasItem := a.itemByID[id]
	folder, hasFolder := a.folderByID[id]
	a.snapMu.RUnlock()

	var targetPath, targetName string
	var isPinned bool
	if isFolder && hasFolder {
		targetPath = folder.Path
		targetName = folder.Name
		isPinned = folder.Pinned
	} else if hasItem {
		targetPath = item.Path
		targetName = item.Name
		isPinned = item.Pinned
	} else {
		return
	}

	pinLabel := a.localize("置顶磁贴", "Pin tile")
	if isPinned {
		pinLabel = a.localize("取消置顶", "Unpin")
	}

	menuItems := []*mygo.MenuItem{
		{
			Label: a.localize("打开", "Open"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					if isFolder {
						_ = a.openFolderInExplorer(id)
					} else {
						_ = a.launchItem(id)
					}
				}()
			},
		},
		{
			Label: a.localize("在资源管理器中定位", "Show in Explorer"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					_ = mygo.Shell.RevealItem(targetPath)
					if a.store.Settings().CloseOnLaunch {
						a.hidePanelAnimated()
					}
				}()
			},
		},
		mygo.Separator(),
		{
			Label: pinLabel,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					pinned, _ := a.store.TogglePin(id)
					a.refreshMetadata()
					if a.win != nil {
						if pinned {
							_ = EventToast.Emit(a.win, a.localize("已置顶 · ", "Pinned · ")+targetName)
						} else {
							_ = EventToast.Emit(a.win, a.localize("已取消置顶 · ", "Unpinned · ")+targetName)
						}
					}
				}()
			},
		},
	}

	if isFolder {
		menuItems = append(menuItems, &mygo.MenuItem{
			Label: a.localize("自定义贴纸 / 简称与颜色…", "Customize label and color…"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if a.win != nil {
					_ = EventEditFolderStyle.Emit(a.win, id)
				}
			},
		})
		colorNames := map[string]string{
			"coral": a.localize("珊瑚红", "Coral"), "blue": a.localize("晴空蓝", "Blue"), "amber": a.localize("琥珀黄", "Amber"), "emerald": a.localize("翡翠绿", "Emerald"),
			"slate": a.localize("石板灰", "Slate"), "violet": a.localize("紫罗兰", "Violet"), "sky": a.localize("天青蓝", "Sky"), "rose": a.localize("玫瑰粉", "Rose"),
		}
		var colorSub []*mygo.MenuItem
		for _, p := range desktop.PaletteKeys() {
			pal := p
			colorSub = append(colorSub, &mygo.MenuItem{
				Label:   colorNames[pal.Key],
				Type:    mygo.MenuItemRadio,
				Checked: folder.Color == pal.Color,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					go func() {
						_ = a.store.SetFolderColor(id, pal.Key)
						a.refreshMetadata()
					}()
				},
			})
		}
		menuItems = append(menuItems, &mygo.MenuItem{
			Label:   a.localize("文件夹磁贴颜色", "Folder color"),
			Submenu: colorSub,
		})
	} else {
		cats := []struct{ id, label string }{
			{"dev", a.localize("开发", "Dev")},
			{"ai", "AI"},
			{"daily", a.localize("日常", "Daily")},
			{"game", a.localize("游戏", "Games")},
			{"file", a.localize("文件", "Files")},
			{"auto", a.localize("恢复自动分类", "Restore automatic category")},
		}
		var catSub []*mygo.MenuItem
		for _, c := range cats {
			cat := c
			catSub = append(catSub, &mygo.MenuItem{
				Label:   cat.label,
				Type:    mygo.MenuItemRadio,
				Checked: item.Category == cat.id,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					go func() {
						_ = a.store.SetCategory(id, cat.id)
						a.refreshMetadata()
						if a.win != nil {
							_ = EventToast.Emit(a.win, a.localize("已分类至 · ", "Categorized · ")+cat.label)
						}
					}()
				},
			})
		}
		menuItems = append(menuItems, &mygo.MenuItem{
			Label:   a.localize("归类到", "Move to category"),
			Submenu: catSub,
		})
	}

	menuItems = append(menuItems,
		mygo.Separator(),
		&mygo.MenuItem{
			Label: a.localize("复制完整路径", "Copy full path"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.Clipboard.WriteText(targetPath)
				if a.win != nil {
					_ = EventToast.Emit(a.win, a.localize("已复制路径", "Path copied"))
				}
			},
		},
		&mygo.MenuItem{
			Label: a.localize("移至回收站…", "Move to Recycle Bin…"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					a.menuOpen.Add(1)
					defer a.menuOpen.Add(-1)
					res, err := mygo.Dialog.Message(mygo.MessageOptions{
						Parent:             a.win,
						Type:               mygo.MessageWarning,
						Message:            a.localize("将“", "Move “") + targetName + a.localize("”移至回收站？", "” to the Recycle Bin?"),
						Detail:             a.localize("该操作会移动桌面上的原始文件到系统回收站，可随时从回收站还原。", "The original desktop item will move to the Recycle Bin. You can restore it from there."),
						Buttons:            []string{a.localize("取消", "Cancel"), a.localize("移至回收站", "Move to Recycle Bin")},
						DestructiveButtons: []int{1},
					})
					if err != nil || res.Button != 1 {
						return
					}
					if err := mygo.Shell.TrashItem(targetPath); err != nil {
						if a.win != nil {
							_ = EventToast.Emit(a.win, a.localize("移除失败 · ", "Could not remove · ")+err.Error())
						}
						return
					}
					_, _ = a.rescanAndBroadcast(true)
					if a.win != nil {
						_ = EventToast.Emit(a.win, a.localize("已移至回收站 · ", "Moved to Recycle Bin · ")+targetName)
					}
				}()
			},
		},
	)

	a.menuOpen.Add(1)
	defer a.menuOpen.Add(-1)

	win := mygo.CallerWindow(ctx)
	if win == nil {
		win = a.win
	}
	mygo.NewMenu(menuItems).Popup(win)
}

func (a *DeskApp) setupTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "deskmagnet-tray",
		Icon:    generateTrayIconPNG(),
		ToolTip: a.localize("DeskMagnet · 顶浮岛桌面管理器", "DeskMagnet · Desktop launcher"),
	})
	if err != nil {
		log.Printf("tray init: %v", err)
		return
	}
	a.tray = tray

	cfg := a.store.Settings()
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			ID:    "toggle",
			Label: a.localize("唤起 / 收起浮岛 (", "Toggle panel (") + cfg.Hotkey + ")",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePanel() },
		},
		{
			ID: "refresh", Label: a.localize("刷新桌面索引", "Refresh desktop index"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					_, _ = a.rescanAndBroadcast(true)
				}()
			},
		},
		mygo.Separator(),
		{
			ID:      "autostart",
			Label:   a.localize("开机自启动", "Run at startup"),
			Type:    mygo.MenuItemCheckbox,
			Checked: cfg.AutoStart,
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				go func() {
					c := a.store.Settings()
					c.AutoStart = it.Checked
					_, _ = a.updateSettings(c)
				}()
			},
		},
		{
			ID:      "hideicons",
			Label:   a.localize("隐藏系统桌面图标", "Hide desktop icons"),
			Type:    mygo.MenuItemCheckbox,
			Checked: cfg.HideDesktopIcons,
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				go func() {
					c := a.store.Settings()
					c.HideDesktopIcons = it.Checked
					_, _ = a.updateSettings(c)
				}()
			},
		},
		mygo.Separator(),
		{
			ID: "quit", Label: a.localize("退出 DeskMagnet", "Quit DeskMagnet"),
			Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
		},
	})
	a.trayMnu = menu
	a.tray.SetMenu(menu)
}

func (a *DeskApp) syncTrayState(cfg config.Settings) {
	if a.trayMnu == nil {
		return
	}
	if a.tray != nil {
		a.tray.SetToolTip(a.localize("DeskMagnet · 顶浮岛桌面管理器", "DeskMagnet · Desktop launcher"))
	}
	for id, label := range map[string]string{
		"refresh":   a.localize("刷新桌面索引", "Refresh desktop index"),
		"autostart": a.localize("开机自启动", "Run at startup"),
		"hideicons": a.localize("隐藏系统桌面图标", "Hide desktop icons"),
		"quit":      a.localize("退出 DeskMagnet", "Quit DeskMagnet"),
	} {
		if it := a.trayMnu.ItemByID(id); it != nil {
			it.SetLabel(label)
		}
	}
	if it := a.trayMnu.ItemByID("toggle"); it != nil {
		it.SetLabel(a.localize("唤起 / 收起浮岛 (", "Toggle panel (") + cfg.Hotkey + ")")
	}
	if it := a.trayMnu.ItemByID("autostart"); it != nil {
		it.SetChecked(cfg.AutoStart)
	}
	if it := a.trayMnu.ItemByID("hideicons"); it != nil {
		it.SetChecked(cfg.HideDesktopIcons)
	}
}

// generateTrayIconPNG draws the signature 4-tile matte DeskMagnet emblem at 32x32 PNG.
func generateTrayIconPNG() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	drawRoundedTile(img, 3, 3, 12, 12, 3.5, color.NRGBA{0xEF, 0x64, 0x61, 0xFF})
	drawRoundedTile(img, 17, 3, 12, 12, 3.5, color.NRGBA{0x3B, 0x82, 0xF6, 0xFF})
	drawRoundedTile(img, 3, 17, 12, 12, 3.5, color.NRGBA{0xF5, 0x9E, 0x0B, 0xFF})
	drawRoundedTile(img, 17, 17, 12, 12, 3.5, color.NRGBA{0x10, 0xB9, 0x81, 0xFF})

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func drawRoundedTile(img *image.NRGBA, x0, y0, w, h int, r float64, c color.NRGBA) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			fx := float64(x - x0)
			fy := float64(y - y0)
			fw := float64(w - 1)
			fh := float64(h - 1)

			dx := 0.0
			if fx < r {
				dx = r - fx
			} else if fx > fw-r {
				dx = fx - (fw - r)
			}
			dy := 0.0
			if fy < r {
				dy = r - fy
			} else if fy > fh-r {
				dy = fy - (fh - r)
			}
			dist := math.Hypot(dx, dy)
			if dist <= r+0.5 {
				alpha := 1.0
				if dist > r-0.5 {
					alpha = math.Max(0, math.Min(1, r+0.5-dist))
				}
				px := c
				px.A = uint8(float64(c.A) * alpha)
				img.SetNRGBA(x, y, px)
			}
		}
	}
}
