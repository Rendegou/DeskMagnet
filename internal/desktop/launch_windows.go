//go:build windows

package desktop

import (
	"deskmagnet/internal/config"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// Shell requests are issued in order. A missing item must not stop the group.
func LaunchGroup(entry config.Shortcut) error { return launchGroup(entry, launchTarget) }
func launchGroup(entry config.Shortcut, open func(config.LaunchTarget) error) error {
	entries, err := (config.Library{entry}).Normalize()
	if err != nil {
		return err
	}
	var failures []error
	for _, t := range entries[0].Targets {
		if err := open(t); err != nil {
			failures = append(failures, fmt.Errorf("%s · %w", t.Path, err))
		}
	}
	return errors.Join(failures...)
}

var launchWindows struct {
	sync.Mutex
	path string
	hwnd uintptr
}
var findLaunchWindow = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
	if !isWindowVisible(hwnd) {
		return 1
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	name, _ := queryProcessImagePath(pid)
	if strings.EqualFold(name, launchWindows.path) {
		launchWindows.hwnd = hwnd
		return 0
	}
	return 1
})

func activateRunning(path string) bool {
	launchWindows.Lock()
	defer launchWindows.Unlock()
	launchWindows.path = filepath.Clean(path)
	launchWindows.hwnd = 0
	procEnumWindows.Call(findLaunchWindow, 0)
	hwnd := launchWindows.hwnd
	if hwnd == 0 {
		return false
	}
	if iconic, _, _ := user32.NewProc("IsIconic").Call(hwnd); iconic != 0 {
		user32.NewProc("ShowWindowAsync").Call(hwnd, 9)
	}
	procSetForegroundWindow.Call(hwnd)
	return true
}
func launchTarget(t config.LaunchTarget) error {
	if !t.Web() {
		if _, err := os.Stat(t.Path); err != nil {
			return err
		}
		if t.Dir != "" {
			st, err := os.Stat(t.Dir)
			if err != nil {
				return err
			}
			if !st.IsDir() {
				return errors.New("工作目录不是文件夹")
			}
		}
		if t.Args == "" && t.Dir == "" {
			target := t.Path
			if strings.EqualFold(filepath.Ext(target), ".lnk") {
				target = ParseShortcut(target).TargetPath
			}
			if strings.EqualFold(filepath.Ext(target), ".exe") && activateRunning(target) {
				return nil
			}
		}
		if t.Dir == "" {
			t.Dir = filepath.Dir(t.Path)
		}
	}
	path, err := windows.UTF16PtrFromString(t.Path)
	if err != nil {
		return err
	}
	var args, dir *uint16
	if t.Args != "" {
		args, err = windows.UTF16PtrFromString(t.Args)
		if err != nil {
			return err
		}
	}
	if t.Dir != "" {
		dir, err = windows.UTF16PtrFromString(t.Dir)
		if err != nil {
			return err
		}
	}
	verb, _ := windows.UTF16PtrFromString("open")
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(dir)), 1)
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW (%d)", r)
	}
	return nil
}
