//go:build windows

package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32                        = windows.NewLazySystemDLL("user32.dll")
	shell32                       = windows.NewLazySystemDLL("shell32.dll")
	procGetForegroundWindow       = user32.NewProc("GetForegroundWindow")
	procGetClassNameW             = user32.NewProc("GetClassNameW")
	procGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowRect             = user32.NewProc("GetWindowRect")
	procGetWindowLongPtrW         = user32.NewProc("GetWindowLongPtrW")
	procMonitorFromWindow         = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW           = user32.NewProc("GetMonitorInfoW")
	procFindWindowW               = user32.NewProc("FindWindowW")
	procFindWindowExW             = user32.NewProc("FindWindowExW")
	procEnumWindows               = user32.NewProc("EnumWindows")
	procGetWindowTextW            = user32.NewProc("GetWindowTextW")
	procIsWindowVisible           = user32.NewProc("IsWindowVisible")
	procSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop          = user32.NewProc("BringWindowToTop")
	procAttachThreadInput         = user32.NewProc("AttachThreadInput")
	procSendMessageW              = user32.NewProc("SendMessageW")
	procGetCurrentThreadID        = kernel32.NewProc("GetCurrentThreadId")
	procShellExecuteW             = shell32.NewProc("ShellExecuteW")
	procSHChangeNotify            = shell32.NewProc("SHChangeNotify")
	procSHQueryRecycleBinW        = shell32.NewProc("SHQueryRecycleBinW")
	procSHEmptyRecycleBinW        = shell32.NewProc("SHEmptyRecycleBinW")
	procSHQueryUserNotificationSt = shell32.NewProc("SHQueryUserNotificationState")
	procSetProcessWorkingSetSize  = kernel32.NewProc("SetProcessWorkingSetSize")
)

// TrimProcessMemory asks Windows to trim unused pages from this process's working set,
// keeping resident RAM minimal while DeskMagnet rests silently in the tray.
func TrimProcessMemory() {
	h := windows.CurrentProcess()
	minusOne := ^uintptr(0)
	procSetProcessWorkingSetSize.Call(uintptr(h), minusOne, minusOne)
}

// TrimProcessTreeMemory trims unused working-set pages from DeskMagnet.exe AND every
// descendant msedgewebview2.exe process so hiding the panel immediately drops Task Manager
// RAM by ~85-90% while preserving <16ms instant summon.
func TrimProcessTreeMemory() {
	TrimProcessMemory()

	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return
	}

	parentOf := make(map[uint32]uint32, 128)
	for {
		parentOf[entry.ProcessID] = entry.ParentProcessID
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}

	rootPID := uint32(os.Getpid())
	descendants := map[uint32]bool{rootPID: true}
	changed := true
	for changed {
		changed = false
		for pid, ppid := range parentOf {
			if !descendants[pid] && descendants[ppid] {
				descendants[pid] = true
				changed = true
			}
		}
	}
	delete(descendants, rootPID)

	minusOne := ^uintptr(0)
	const access = windows.PROCESS_SET_QUOTA | windows.PROCESS_QUERY_LIMITED_INFORMATION
	for pid := range descendants {
		h, err := windows.OpenProcess(access, false, pid)
		if err != nil {
			continue
		}
		procSetProcessWorkingSetSize.Call(uintptr(h), minusOne, minusOne)
		windows.CloseHandle(h)
	}
}

// RecycleBinInfo describes the current Windows Recycle Bin item count and size in bytes.
type RecycleBinInfo struct {
	Items int64 `json:"items"`
	Bytes int64 `json:"bytes"`
}

type shQueryRBInfo struct {
	cbSize      uint32
	i64Size     int64
	i64NumItems int64
}

const (
	sherbNoConfirmation = 0x00000001
	sherbNoProgressUI   = 0x00000002
)

// QueryRecycleBin returns total item count and byte size across all drives in the Recycle Bin.
func QueryRecycleBin() RecycleBinInfo {
	var info shQueryRBInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	hr, _, _ := procSHQueryRecycleBinW.Call(0, uintptr(unsafe.Pointer(&info)))
	if int32(hr) < 0 {
		return RecycleBinInfo{}
	}
	return RecycleBinInfo{
		Items: info.i64NumItems,
		Bytes: info.i64Size,
	}
}

// EmptyRecycleBin empties the Windows Recycle Bin (called after user confirmation).
func EmptyRecycleBin() error {
	hr, _, _ := procSHEmptyRecycleBinW.Call(0, 0, sherbNoConfirmation)
	if int32(hr) < 0 {
		return errors.New("清空回收站失败")
	}
	return nil
}

// RunSystemAction executes common native Windows actions for This PC, File Explorer, and Recycle Bin.
func RunSystemAction(action string) error {
	switch action {
	case "pc_open":
		return OpenSystemItem("pc")
	case "pc_about":
		return ShellOpen("ms-settings:about")
	case "pc_storage", "bin_storage":
		return ShellOpen("ms-settings:storagesense")
	case "pc_devmgmt":
		return ShellOpen("devmgmt.msc")
	case "pc_diskmgmt":
		return ShellOpen("diskmgmt.msc")
	case "pc_taskmgr":
		return exec.Command("taskmgr.exe").Start()
	case "pc_control":
		return exec.Command("control.exe").Start()
	case "pc_terminal":
		if err := exec.Command("wt.exe").Start(); err != nil {
			return exec.Command("pwsh.exe").Start()
		}
		return nil

	case "exp_open":
		return OpenSystemItem("explorer")
	case "exp_downloads":
		return exec.Command("explorer.exe", "shell:Downloads").Start()
	case "exp_documents":
		return exec.Command("explorer.exe", "shell:Personal").Start()
	case "exp_pictures":
		return exec.Command("explorer.exe", "shell:My Pictures").Start()
	case "exp_desktop":
		return exec.Command("explorer.exe", "shell:Desktop").Start()
	case "exp_home":
		if home, err := windows.KnownFolderPath(windows.FOLDERID_Profile, 0); err == nil && home != "" {
			return exec.Command("explorer.exe", home).Start()
		}
		return exec.Command("explorer.exe").Start()

	case "bin_open":
		return OpenSystemItem("recycle")
	default:
		return errors.New("unknown system action: " + action)
	}
}

const (
	wmCommand            = 0x0111
	toggleDesktopIconsID = 0x7402
	regDeskMagnetKey     = `Software\DeskMagnet`
	regDeskMagnetVal     = "DidHideDesktopIcons"
	regExplorerAdvKey    = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
)

// PublicDesktopDir returns C:\Users\Public\Desktop via Known Folders or fallback.
func PublicDesktopDir() string {
	p, err := windows.KnownFolderPath(windows.FOLDERID_PublicDesktop, 0)
	if err == nil && p != "" {
		return p
	}
	return `C:\Users\Public\Desktop`
}

// UserDesktopDir returns the current user's real Desktop directory.
func UserDesktopDir() (string, error) {
	p, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	if err == nil && p != "" {
		return p, nil
	}
	home, err := windows.KnownFolderPath(windows.FOLDERID_Profile, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Desktop"), nil
}

// IsDesktopForeground reports whether the user is currently focused on the Windows Desktop
// (Progman or WorkerW) or has no active application window in the foreground.
func IsDesktopForeground() bool {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return true
	}
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	cls := windows.UTF16ToString(buf[:n])
	return cls == "Progman" || cls == "WorkerW"
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfo struct {
	cbSize    uint32
	rcMonitor winRect
	rcWork    winRect
	dwFlags   uint32
}

const (
	qunsBusy                 = 2
	qunsRunningD3DFullscreen = 3
	monitorDefaultToNearest  = 2

	gwlStyle     = ^uintptr(15) // -16 (GWL_STYLE)
	wsCaption    = 0x00C00000
	wsThickFrame = 0x00040000
)

// IsGameOrFullscreenForeground reports whether the current foreground window belongs to a
// game (exclusive fullscreen, borderless fullscreen, or known game library / executable)
// so Global hotkeys can pass through untouched without interrupting gameplay.
func IsGameOrFullscreenForeground() bool {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}

	var clsBuf [128]uint16
	if n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&clsBuf[0])), uintptr(len(clsBuf))); n > 0 {
		cls := windows.UTF16ToString(clsBuf[:n])
		if isNonGameWindowClass(cls) {
			return false
		}
	}

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == uint32(os.Getpid()) {
		return false
	}

	// 1. Inspect foreground process executable path FIRST so a background/other-monitor
	// D3D game never causes non-game apps (Antigravity, Chrome, Task Manager, etc.)
	// to be misclassified by the system-wide SHQueryUserNotificationState.
	exePath, _ := queryProcessImagePath(pid)
	if exePath != "" {
		if isKnownGameExecutable(exePath) {
			return true
		}
		if isNonGameDesktopApp(exePath) {
			return false
		}
	}

	// 2. Only treat an unknown/protected foreground window as a game if THIS foreground
	// window itself covers the full monitor (never because a different window is busy).
	if !isWindowFullscreenOnMonitor(hwnd) {
		return false
	}

	// Standard desktop/elevated windows with title bar + resizable border (e.g. maximized
	// Task Manager or IDE with auto-hide taskbar) are never fullscreen games.
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle)
	if (style&wsCaption) == wsCaption && (style&wsThickFrame) == wsThickFrame {
		return false
	}

	// Borderless/popup fullscreen covering the full monitor (or D3D exclusive fullscreen).
	return true
}

func isNonGameWindowClass(cls string) bool {
	switch cls {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd",
		"TaskManagerWindow", "CabinetWClass", "ApplicationFrameWindow",
		"ConsoleWindowClass", "CASCADIA_HOSTING_WINDOW_CLASS",
		"RegEdit_RegEdit", "MMCMainFrame":
		return true
	}
	return false
}

// ForceForegroundOwnWindow ensures DeskMagnet's window reliably receives keyboard focus
// even when summoned from a WH_KEYBOARD_LL fallback while another app owns foreground lock.
var foregroundLookup struct {
	sync.Mutex
	title  string
	target uintptr
}
var findOwnWindow = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != uint32(os.Getpid()) {
		return 1
	}
	if title := foregroundLookup.title; title != "" {
		var buf [128]uint16
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if windows.UTF16ToString(buf[:n]) != title {
			return 1
		}
	}
	foregroundLookup.target = hwnd
	return 0
})

func ForceForegroundOwnWindow(title string) {
	foregroundLookup.Lock()
	foregroundLookup.title = title
	foregroundLookup.target = 0
	procEnumWindows.Call(findOwnWindow, 0)
	target := foregroundLookup.target
	foregroundLookup.Unlock()
	if target == 0 {
		return
	}

	fg, _, _ := procGetForegroundWindow.Call()
	if fg == target {
		return
	}
	fgThread, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
	curThread, _, _ := procGetCurrentThreadID.Call()
	attached := false
	if fgThread != 0 && fgThread != curThread {
		r, _, _ := procAttachThreadInput.Call(fgThread, curThread, 1)
		attached = r != 0
	}
	procBringWindowToTop.Call(target)
	procSetForegroundWindow.Call(target)
	if attached {
		procAttachThreadInput.Call(fgThread, curThread, 0)
	}
}

func queryProcessImagePath(pid uint32) (path string, accessDenied bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(h)

	var buf [windows.MAX_LONG_PATH]uint16
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", false
	}
	return windows.UTF16ToString(buf[:size]), false
}

func isWindowFullscreenOnMonitor(hwnd uintptr) bool {
	var wr winRect
	r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	if r == 0 {
		return false
	}
	hMon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if hMon == 0 {
		return false
	}
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
	if ok == 0 {
		return false
	}
	mr := mi.rcMonitor
	if mr.Right-mr.Left <= 0 || mr.Bottom-mr.Top <= 0 {
		return false
	}
	return wr.Left <= mr.Left && wr.Top <= mr.Top && wr.Right >= mr.Right && wr.Bottom >= mr.Bottom
}

func isKnownGameExecutable(fullPath string) bool {
	p := strings.ToLower(strings.ReplaceAll(fullPath, "/", `\`))
	base := filepath.Base(p)

	// Exclude launchers / overlays themselves if the user is just browsing the store window.
	switch base {
	case "steam.exe", "steamwebhelper.exe", "epicgameslauncher.exe", "upc.exe",
		"ubisoftconnect.exe", "eadesktop.exe", "wegame.exe", "battle.net.exe", "riotclientservices.exe":
		return false
	}

	// Unreal Engine shipping game binaries
	if strings.HasSuffix(base, "-win64-shipping.exe") || strings.HasSuffix(base, "-win32-shipping.exe") {
		return true
	}

	gameDirMarkers := []string{
		`\steamapps\common\`,
		`\epic games\`,
		`\riot games\`,
		`\ubisoft game launcher\games\`,
		`\ea games\`,
		`\origin games\`,
		`\wegameapps\`,
		`\rail_apps\`,
		`\gog galaxy\games\`,
		`\xboxgames\`,
		`\mihoyo\`,
		`\hoyoverse\`,
		`\kuro games\`,
		`\perfectworldarena\`,
		`\rockstar games\`,
		`\blizzard\`,
	}
	for _, marker := range gameDirMarkers {
		if strings.Contains(p, marker) {
			return true
		}
	}

	knownGameBins := map[string]bool{
		"isaac-ng.exe":          true,
		"hades.exe":             true,
		"hades2.exe":            true,
		"tslgame.exe":           true,
		"cs2.exe":               true,
		"csgo.exe":              true,
		"dota2.exe":             true,
		"league of legends.exe": true,
		"genshinimpact.exe":     true,
		"yuanshen.exe":          true,
		"starrail.exe":          true,
		"zenlesszonezero.exe":   true,
		"eldenring.exe":         true,
		"cyberpunk2077.exe":     true,
		"minecraft.windows.exe": true,
		"terraria.exe":          true,
		"stardew valley.exe":    true,
		"balatro.exe":           true,
		"hollow_knight.exe":     true,
		"slaythespire.exe":      true,
		"overwatch.exe":         true,
		"r5apex.exe":            true,
		"naraka.exe":            true,
		"valorant.exe":          true,
		"dnplayer.exe":          true,
		"ldplayer.exe":          true,
		"androidemulator.exe":   true,
		"androidemulatoren.exe": true,
		"mumuplayer.exe":        true,
		"hd-player.exe":         true,
		"yuzu.exe":              true,
		"ryujinx.exe":           true,
		"retroarch.exe":         true,
		"pcsx2.exe":             true,
		"rpcs3.exe":             true,
	}
	return knownGameBins[base]
}

func isNonGameDesktopApp(fullPath string) bool {
	p := strings.ToLower(strings.ReplaceAll(fullPath, "/", `\`))
	// Built-in Windows system utilities (Taskmgr, MMC, PowerShell, Regedit, Settings, etc.) are never games.
	if strings.Contains(p, `\windows\system32\`) || strings.Contains(p, `\windows\syswow64\`) ||
		strings.Contains(p, `\windows\immersivecontrolpanel\`) {
		return true
	}
	base := filepath.Base(p)
	switch base {
	case "explorer.exe", "chrome.exe", "msedge.exe", "firefox.exe", "brave.exe", "arc.exe", "opera.exe",
		"code.exe", "cursor.exe", "windsurf.exe", "trae.exe", "zed.exe",
		"idea64.exe", "goland64.exe", "pycharm64.exe", "webstorm64.exe",
		"clion64.exe", "rider64.exe", "devenv.exe", "windowsterminal.exe", "wt.exe", "tabby.exe",
		"powershell.exe", "pwsh.exe", "cmd.exe", "conhost.exe",
		"wechat.exe", "weixin.exe", "feishu.exe", "lark.exe", "qq.exe", "dingtalk.exe", "telegram.exe", "discord.exe",
		"wps.exe", "winword.exe", "excel.exe", "powerpnt.exe", "onenote.exe", "notion.exe", "obsidian.exe",
		"antigravity.exe", "deskmagnet.exe", "everything.exe", "taskmgr.exe", "applicationframehost.exe",
		"systemsettings.exe", "flclash.exe", "clash-verge.exe", "qqmusic.exe", "cloudmusic.exe",
		"blender.exe", "photoshop.exe", "figma.exe":
		return true
	}
	return false
}

// OpenSystemItem launches Windows built-in desktop entries (This PC, File Explorer, Recycle Bin).
func OpenSystemItem(kind string) error {
	var arg string
	switch kind {
	case "pc":
		arg = "shell:MyComputerFolder"
	case "explorer":
		arg = ""
	case "recycle":
		arg = "shell:RecycleBinFolder"
	default:
		return errors.New("unknown system item: " + kind)
	}
	var cmd *exec.Cmd
	if arg == "" {
		cmd = exec.Command("explorer.exe")
	} else {
		cmd = exec.Command("explorer.exe", arg)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
	return cmd.Start()
}

// ShellOpen opens any desktop file, folder, .lnk, or .url with the Windows Shell.
func ShellOpen(path string) error {
	return shellVerb(path, "open")
}
func ShellRunAs(path string) error {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".lnk", ".cmd", ".bat", ".com":
		return shellVerb(path, "runas")
	}
	return errors.New("unsupported application type")
}
func shellVerb(path, verb string) error {
	verbPtr, _ := windows.UTF16PtrFromString(verb)
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	dirPtr, _ := windows.UTF16PtrFromString(filepath.Dir(path))
	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		uintptr(unsafe.Pointer(dirPtr)),
		1, // SW_SHOWNORMAL
	)
	if ret <= 32 {
		if callErr != nil && callErr != windows.ERROR_SUCCESS {
			return callErr
		}
		return errors.New("ShellExecuteW failed")
	}
	return nil
}

// findDesktopListView locates the Windows Desktop SHELLDLL_DefView and its SysListView32 child.
func findDesktopListView() (defView, listView uintptr) {
	progmanCls, _ := windows.UTF16PtrFromString("Progman")
	defViewCls, _ := windows.UTF16PtrFromString("SHELLDLL_DefView")
	workerCls, _ := windows.UTF16PtrFromString("WorkerW")
	listCls, _ := windows.UTF16PtrFromString("SysListView32")

	progman, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(progmanCls)), 0)
	if progman != 0 {
		dv, _, _ := procFindWindowExW.Call(progman, 0, uintptr(unsafe.Pointer(defViewCls)), 0)
		if dv != 0 {
			lv, _, _ := procFindWindowExW.Call(dv, 0, uintptr(unsafe.Pointer(listCls)), 0)
			return dv, lv
		}
	}

	var worker uintptr
	for {
		worker, _, _ = procFindWindowExW.Call(0, worker, uintptr(unsafe.Pointer(workerCls)), 0)
		if worker == 0 {
			break
		}
		dv, _, _ := procFindWindowExW.Call(worker, 0, uintptr(unsafe.Pointer(defViewCls)), 0)
		if dv != 0 {
			lv, _, _ := procFindWindowExW.Call(dv, 0, uintptr(unsafe.Pointer(listCls)), 0)
			return dv, lv
		}
	}
	return 0, 0
}

// DesktopIconsVisible reports whether Windows native desktop icons are currently visible.
func DesktopIconsVisible() bool {
	_, lv := findDesktopListView()
	if lv == 0 {
		return true
	}
	vis, _, _ := procIsWindowVisible.Call(lv)
	return vis != 0
}

// SetDesktopIconsHidden non-destructively toggles native Windows desktop icon visibility
// using Explorer's native WM_COMMAND 0x7402 ("Show desktop icons").
// This hides SysListView32 without modifying Bags\1\Desktop icon coordinates, so
// restoring or uninstalling ALWAYS preserves exact original (X, Y) icon positions!
// It also persists HideIcons=1 in Explorer\Advanced so Windows boots with icons already
// hidden from 0ms (zero flash on reboot), while marking HKCU\Software\DeskMagnet so
// manual exit or uninstall restores them cleanly.
func SetDesktopIconsHidden(hide bool) error {
	markDidHideDesktopIcons(hide)
	setExplorerHideIconsReg(hide)

	if applyDesktopIconToggle(hide) {
		return nil
	}
	// At very early Windows login, Explorer's SHELLDLL_DefView may still be spawning;
	// retry briefly in the background so icons stay hidden immediately.
	if hide {
		go func() {
			for range 12 {
				time.Sleep(150 * time.Millisecond)
				if applyDesktopIconToggle(true) {
					return
				}
			}
		}()
	}
	return nil
}

func applyDesktopIconToggle(hide bool) bool {
	dv, lv := findDesktopListView()
	if dv == 0 || lv == 0 {
		return false
	}
	currentlyVisible := isWindowVisible(lv)
	if hide && currentlyVisible {
		procSendMessageW.Call(dv, wmCommand, toggleDesktopIconsID, 0)
	} else if !hide && !currentlyVisible {
		procSendMessageW.Call(dv, wmCommand, toggleDesktopIconsID, 0)
	}
	return true
}

func isWindowVisible(hwnd uintptr) bool {
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	return vis != 0
}

// RestoreDesktopIconsIfNeeded restores native desktop icons on manual user quit if DeskMagnet hid them.
// It is intentionally skipped on Windows shutdown/restart (SessionEnding) so the next OS boot
// starts with HideIcons=1 from 0ms (zero icon flash on login), while manual quit and NSIS uninstall
// always restore every icon at its exact original position.
func RestoreDesktopIconsIfNeeded() {
	if !didHideDesktopIcons() {
		return
	}
	setExplorerHideIconsReg(false)
	_ = applyDesktopIconToggle(false)
	markDidHideDesktopIcons(false)
	procSHChangeNotify.Call(0x08000000, 0, 0, 0)
}

func setExplorerHideIconsReg(hide bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, regExplorerAdvKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if hide {
		_ = k.SetDWordValue("HideIcons", 1)
	} else {
		_ = k.SetDWordValue("HideIcons", 0)
	}
}

func markDidHideDesktopIcons(hidden bool) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, regDeskMagnetKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if hidden {
		_ = k.SetDWordValue(regDeskMagnetVal, 1)
	} else {
		_ = k.SetDWordValue(regDeskMagnetVal, 0)
	}
}

func didHideDesktopIcons() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, regDeskMagnetKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(regDeskMagnetVal)
	return err == nil && v == 1
}
