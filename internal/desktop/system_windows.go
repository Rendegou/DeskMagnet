//go:build windows

package desktop

import (
	"errors"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	shell32                 = windows.NewLazySystemDLL("shell32.dll")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetClassNameW       = user32.NewProc("GetClassNameW")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procFindWindowExW       = user32.NewProc("FindWindowExW")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procSendMessageW        = user32.NewProc("SendMessageW")
	procShellExecuteW       = shell32.NewProc("ShellExecuteW")
	procSHChangeNotify      = shell32.NewProc("SHChangeNotify")
	procSHQueryRecycleBinW  = shell32.NewProc("SHQueryRecycleBinW")
	procSHEmptyRecycleBinW  = shell32.NewProc("SHEmptyRecycleBinW")
)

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
			return exec.Command("powershell.exe").Start()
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
	verbPtr, _ := windows.UTF16PtrFromString("open")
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
