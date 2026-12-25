//go:build windows

package hotkey

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procRegisterHotKey      = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey    = user32.NewProc("UnregisterHotKey")
	procSetWinEventHook     = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent      = user32.NewProc("UnhookWinEvent")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	procGetCurrentThreadID  = kernel32.NewProc("GetCurrentThreadId")
)

const (
	whKeyboardLL = 13
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
	wmQuit       = 0x0012
	wmHotKey     = 0x0312
	wmSyncHotkey = 0x8001 // WM_APP + 1

	// Win32 RegisterHotKey modifier flags
	winModAlt      uint32 = 0x0001
	winModControl  uint32 = 0x0002
	winModShift    uint32 = 0x0004
	winModWin      uint32 = 0x0008
	winModNoRepeat uint32 = 0x4000

	eventSystemForeground  = 0x0003
	winEventOutOfContext   = 0x0000
	winEventSkipOwnProcess = 0x0002

	hotkeyID = 1
)

type kbdLLHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

const (
	modCtrl  uint32 = 1 << 0
	modAlt   uint32 = 1 << 1
	modShift uint32 = 1 << 2
	modWin   uint32 = 1 << 3
)

// Binding is a parsed keyboard shortcut combination.
type Binding struct {
	Raw       string
	Modifiers uint32
	VK        uint32
}

// Manager combines Win32 RegisterHotKey + EVENT_SYSTEM_FOREGROUND (for Global scope,
// bypassing UIPI so elevated windows like Task Manager respond reliably while still
// releasing raw keys to games) with WH_KEYBOARD_LL (for Desktop-only scope and automatic
// fallback if another app already registered the same system hotkey).
type Manager struct {
	mu             sync.RWMutex
	binding        Binding
	scope          config.HotkeyScope
	disableInGames bool
	suspended      atomic.Bool
	keyHeld        atomic.Bool
	regActive      atomic.Bool // true while RegisterHotKey currently owns the shortcut
	isVisibleFn    func() bool
	onToggleFn     func()

	// Accessed exclusively on the hotkey OS thread:
	regVK   uint32
	regMods uint32

	threadID atomic.Uint32
	hook     uintptr
	winEvent uintptr
	stopped  chan struct{}
}

// global active instance (WH_KEYBOARD_LL and WinEventHook callbacks have no user-data parameter).
var activeManager atomic.Pointer[Manager]

// Start creates and installs the Windows hotkey engine on a dedicated OS thread.
func Start(accel string, scope config.HotkeyScope, disableInGames bool, isVisible func() bool, onToggle func()) (*Manager, error) {
	b, err := Parse(accel)
	if err != nil {
		return nil, err
	}
	m := &Manager{
		binding:        b,
		scope:          scope,
		disableInGames: disableInGames,
		isVisibleFn:    isVisible,
		onToggleFn:     onToggle,
		stopped:        make(chan struct{}),
	}
	activeManager.Store(m)

	ready := make(chan error, 1)
	go m.runLoop(ready)
	if err := <-ready; err != nil {
		activeManager.CompareAndSwap(m, nil)
		return nil, err
	}
	return m, nil
}

// Update rebinds the shortcut, scope, and game-suppression flag atomically without restarting the thread.
func (m *Manager) Update(accel string, scope config.HotkeyScope, disableInGames bool) error {
	b, err := Parse(accel)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.binding = b
	m.scope = scope
	m.disableInGames = disableInGames
	m.mu.Unlock()
	m.keyHeld.Store(false)
	m.Sync()
	return nil
}

// SetSuspended pauses hotkey triggering (used while the user records a new hotkey in Settings).
func (m *Manager) SetSuspended(v bool) {
	m.suspended.Store(v)
	m.keyHeld.Store(false)
	m.Sync()
}

// Sync requests the hotkey thread to re-evaluate whether RegisterHotKey should be active.
func (m *Manager) Sync() {
	if tid := m.threadID.Load(); tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), wmSyncHotkey, 0, 0)
	}
}

// Stop uninstalls hooks, unregisters any active system hotkey, and exits cleanly.
func (m *Manager) Stop() {
	if tid := m.threadID.Load(); tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
		<-m.stopped
	}
	activeManager.CompareAndSwap(m, nil)
}

func (m *Manager) runLoop(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(m.stopped)

	tid, _, _ := procGetCurrentThreadID.Call()
	m.threadID.Store(uint32(tid))

	cb := syscall.NewCallback(llKeyboardProc)
	hHook, _, err := procSetWindowsHookExW.Call(whKeyboardLL, cb, 0, 0)
	if hHook == 0 {
		ready <- fmt.Errorf("SetWindowsHookExW failed: %w", err)
		return
	}
	m.hook = hHook

	// Listen for foreground window changes at 0% idle CPU so Global+DisableInGames
	// can dynamically register/unregister the UIPI-immune system hotkey.
	evCB := syscall.NewCallback(winEventForegroundProc)
	hEvent, _, _ := procSetWinEventHook.Call(
		eventSystemForeground,
		eventSystemForeground,
		0,
		evCB,
		0,
		0,
		winEventOutOfContext|winEventSkipOwnProcess,
	)
	m.winEvent = hEvent

	m.syncRegisterHotKey()
	ready <- nil

	var msg msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		switch msg.message {
		case wmSyncHotkey:
			m.syncRegisterHotKey()
		case wmHotKey:
			if msg.wParam == hotkeyID {
				m.handleSystemHotKey()
			}
		default:
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}

	m.unregisterHotKey()
	if m.winEvent != 0 {
		procUnhookWinEvent.Call(m.winEvent)
		m.winEvent = 0
	}
	procUnhookWindowsHookEx.Call(hHook)
	m.hook = 0
}

func (m *Manager) handleSystemHotKey() {
	if m.suspended.Load() {
		return
	}
	m.mu.RLock()
	scope := m.scope
	disableInGames := m.disableInGames
	m.mu.RUnlock()

	panelOpen := m.isVisibleFn != nil && m.isVisibleFn()
	if scope != config.ScopeGlobal {
		m.unregisterHotKey()
		return
	}
	if !panelOpen && disableInGames && desktop.IsGameOrFullscreenForeground() {
		// Foreground switched to a game right before EVENT_SYSTEM_FOREGROUND arrived;
		// release the system hotkey immediately and skip triggering.
		m.unregisterHotKey()
		return
	}
	if m.onToggleFn != nil {
		go m.onToggleFn()
	}
}

func (m *Manager) syncRegisterHotKey() {
	if m.suspended.Load() {
		m.unregisterHotKey()
		return
	}
	m.mu.RLock()
	b := m.binding
	scope := m.scope
	disableInGames := m.disableInGames
	m.mu.RUnlock()

	// Desktop-only scope MUST pass keystrokes untouched to non-desktop windows,
	// so it uses WH_KEYBOARD_LL exclusively.
	if scope != config.ScopeGlobal {
		m.unregisterHotKey()
		return
	}

	// In Global + DisableInGames mode, release the system hotkey while a game is foreground
	// so games receive raw untouched keystrokes; keep it active on all non-game windows
	// (including elevated Task Manager, Admin terminals, Antigravity, Chrome, etc.).
	panelOpen := m.isVisibleFn != nil && m.isVisibleFn()
	if !panelOpen && disableInGames && desktop.IsGameOrFullscreenForeground() {
		m.unregisterHotKey()
		return
	}

	winMods := toWin32Modifiers(b.Modifiers) | winModNoRepeat
	if m.regActive.Load() && m.regVK == b.VK && m.regMods == winMods {
		return
	}
	m.unregisterHotKey()

	ok, _, _ := procRegisterHotKey.Call(0, hotkeyID, uintptr(winMods), uintptr(b.VK))
	if ok != 0 {
		m.regVK = b.VK
		m.regMods = winMods
		m.regActive.Store(true)
	} else {
		// Another app (e.g. PowerToys Run) already holds RegisterHotKey for this combo;
		// seamlessly fall back to WH_KEYBOARD_LL.
		m.regActive.Store(false)
	}
}

func (m *Manager) unregisterHotKey() {
	if m.regActive.Swap(false) {
		procUnregisterHotKey.Call(0, hotkeyID)
		m.regVK = 0
		m.regMods = 0
	}
}

func winEventForegroundProc(_, _, _, _, _, _, _ uintptr) uintptr {
	m := activeManager.Load()
	if m == nil {
		return 0
	}
	m.mu.RLock()
	scope := m.scope
	m.mu.RUnlock()
	if scope == config.ScopeGlobal {
		m.syncRegisterHotKey()
	}
	return 0
}

func toWin32Modifiers(mods uint32) uint32 {
	var out uint32
	if mods&modAlt != 0 {
		out |= winModAlt
	}
	if mods&modCtrl != 0 {
		out |= winModControl
	}
	if mods&modShift != 0 {
		out |= winModShift
	}
	if mods&modWin != 0 {
		out |= winModWin
	}
	return out
}

// ptrFromUintptr converts the hook's opaque lParam into a Go pointer without a
// direct uintptr->unsafe.Pointer conversion (keeps go vet's unsafeptr check clean).
func ptrFromUintptr(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

func llKeyboardProc(nCode int, wParam uintptr, lParam uintptr) uintptr {
	m := activeManager.Load()
	if nCode < 0 || m == nil {
		return callNext(0, nCode, wParam, lParam)
	}

	kb := (*kbdLLHookStruct)(ptrFromUintptr(lParam))
	if m.suspended.Load() {
		return callNext(m.hook, nCode, wParam, lParam)
	}

	// When RegisterHotKey actively owns the shortcut in Global mode, let the key
	// pass through to win32k so WM_HOTKEY handles it once without double-triggering.
	if m.regActive.Load() {
		return callNext(m.hook, nCode, wParam, lParam)
	}

	m.mu.RLock()
	b := m.binding
	scope := m.scope
	disableInGames := m.disableInGames
	m.mu.RUnlock()

	if kb.vkCode != b.VK {
		return callNext(m.hook, nCode, wParam, lParam)
	}

	// Track release so holding the key doesn't spam toggles
	if wParam == wmKeyUp || wParam == wmSysKeyUp {
		m.keyHeld.Store(false)
		return callNext(m.hook, nCode, wParam, lParam)
	}

	if wParam != wmKeyDown && wParam != wmSysKeyDown {
		return callNext(m.hook, nCode, wParam, lParam)
	}

	if currentModifiers() != b.Modifiers {
		return callNext(m.hook, nCode, wParam, lParam)
	}

	// Check scope BEFORE swallowing the keystroke!
	panelOpen := m.isVisibleFn != nil && m.isVisibleFn()
	shouldTrigger := false
	switch scope {
	case config.ScopeGlobal:
		// Fallback path when RegisterHotKey was already claimed by another app.
		if panelOpen || !disableInGames || !desktop.IsGameOrFullscreenForeground() {
			shouldTrigger = true
		}
	case config.ScopeDesktopOnly:
		// If DeskMagnet is currently open, allow same hotkey to close it;
		// if hidden, ONLY trigger when Windows Desktop is the foreground window.
		if panelOpen || desktop.IsDesktopForeground() {
			shouldTrigger = true
		}
	}

	if !shouldTrigger {
		// Pass completely untouched to VS Code / Chrome / Games / etc.!
		return callNext(m.hook, nCode, wParam, lParam)
	}

	// Debounce key auto-repeat while held down
	if m.keyHeld.Swap(true) {
		return 1 // swallow repeat
	}

	if m.onToggleFn != nil {
		// Dispatch asynchronously so the Windows LL hook returns in microseconds
		go m.onToggleFn()
	}
	return 1 // swallow hotkey so system menu (Alt+Space) doesn't pop up
}

func callNext(hook uintptr, nCode int, wParam, lParam uintptr) uintptr {
	r, _, _ := procCallNextHookEx.Call(hook, uintptr(nCode), wParam, lParam)
	return r
}

func currentModifiers() uint32 {
	var mods uint32
	if isKeyDown(0x11) { // VK_CONTROL
		mods |= modCtrl
	}
	if isKeyDown(0x12) { // VK_MENU (Alt)
		mods |= modAlt
	}
	if isKeyDown(0x10) { // VK_SHIFT
		mods |= modShift
	}
	if isKeyDown(0x5B) || isKeyDown(0x5C) { // VK_LWIN / VK_RWIN
		mods |= modWin
	}
	return mods
}

func isKeyDown(vk uintptr) bool {
	state, _, _ := procGetAsyncKeyState.Call(vk)
	return (uint16(state) & 0x8000) != 0
}

// Parse validates and parses a canonical hotkey string like "Alt+Space", "Ctrl+Shift+K", "F1".
func Parse(accel string) (Binding, error) {
	parts := strings.Split(strings.TrimSpace(accel), "+")
	if len(parts) == 0 {
		return Binding{}, errors.New("快捷键不能为空")
	}

	var mods uint32
	var mainKey string
	for _, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		switch strings.ToLower(p) {
		case "ctrl", "control", "cmdorctrl":
			mods |= modCtrl
		case "alt", "option":
			mods |= modAlt
		case "shift":
			mods |= modShift
		case "win", "meta", "super", "cmd":
			mods |= modWin
		default:
			if mainKey != "" {
				return Binding{}, fmt.Errorf("不支持多个主键: %s", accel)
			}
			mainKey = p
		}
	}

	if mainKey == "" {
		return Binding{}, errors.New("请按下修饰键加一个主键，或功能键（如 F1~F12）")
	}

	vk, canonicalKey, ok := resolveVK(mainKey)
	if !ok {
		return Binding{}, fmt.Errorf("暂不支持按键: %s", mainKey)
	}

	// Single bare printable keys without modifiers would interfere with typing on Desktop rename;
	// allow bare Function keys (F1-F12), Backquote, Space, or any key with modifiers.
	isBareSafe := (vk >= 0x70 && vk <= 0x7B) || vk == 0xC0 || vk == 0x20 || vk == 0x09
	if mods == 0 && !isBareSafe {
		return Binding{}, errors.New("普通字母或数字键需要搭配 Alt / Ctrl / Shift 使用")
	}

	var canonical []string
	if mods&modCtrl != 0 {
		canonical = append(canonical, "Ctrl")
	}
	if mods&modAlt != 0 {
		canonical = append(canonical, "Alt")
	}
	if mods&modShift != 0 {
		canonical = append(canonical, "Shift")
	}
	if mods&modWin != 0 {
		canonical = append(canonical, "Win")
	}
	canonical = append(canonical, canonicalKey)

	return Binding{
		Raw:       strings.Join(canonical, "+"),
		Modifiers: mods,
		VK:        vk,
	}, nil
}

func resolveVK(key string) (uint32, string, bool) {
	u := strings.ToUpper(key)
	// A-Z
	if len(u) == 1 && u[0] >= 'A' && u[0] <= 'Z' {
		return uint32(u[0]), u, true
	}
	// 0-9
	if len(u) == 1 && u[0] >= '0' && u[0] <= '9' {
		return uint32(u[0]), u, true
	}
	// F1-F12
	if strings.HasPrefix(u, "F") && len(u) >= 2 && len(u) <= 3 {
		var n int
		if _, err := fmt.Sscanf(u, "F%d", &n); err == nil && n >= 1 && n <= 12 {
			return uint32(0x70 + n - 1), fmt.Sprintf("F%d", n), true
		}
	}
	switch u {
	case "SPACE", " ":
		return 0x20, "Space", true
	case "TAB":
		return 0x09, "Tab", true
	case "BACKQUOTE", "`", "~":
		return 0xC0, "`", true
	case "MINUS", "-":
		return 0xBD, "-", true
	case "EQUAL", "=":
		return 0xBB, "=", true
	case "BRACKETLEFT", "[":
		return 0xDB, "[", true
	case "BRACKETRIGHT", "]":
		return 0xDD, "]", true
	case "SEMICOLON", ";":
		return 0xBA, ";", true
	case "QUOTE", "'":
		return 0xDE, "'", true
	case "COMMA", ",":
		return 0xBC, ",", true
	case "PERIOD", ".":
		return 0xBE, ".", true
	case "SLASH", "/":
		return 0xBF, "/", true
	case "BACKSLASH", `\`:
		return 0xDC, `\`, true
	case "INSERT":
		return 0x2D, "Insert", true
	case "HOME":
		return 0x24, "Home", true
	case "END":
		return 0x23, "End", true
	case "PAGEUP":
		return 0x21, "PageUp", true
	case "PAGEDOWN":
		return 0x22, "PageDown", true
	}
	return 0, "", false
}
