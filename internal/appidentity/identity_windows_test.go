//go:build windows

package appidentity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIconExeFromLocation(t *testing.T) {
	root := os.Getenv("SystemRoot")
	cmd := filepath.Join(root, `System32\cmd.exe`)

	cases := []struct {
		in   string
		want string
	}{
		{`"C:\Program Files\Google\Chrome\Application\chrome.exe",0`, `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{`C:\Program Files\Google\Chrome\Application\chrome.exe, 12`, `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{`%SystemRoot%\System32\cmd.exe,-1`, cmd},
		{`C:\Windows\System32\shell32.dll,-123`, ""},
		{`C:\Windows\System32\imageres.dll`, ""},
		{`C:\Some\app.ico,0`, ""},
		{``, ""},
	}
	for _, tc := range cases {
		got := IconExeFromLocation(tc.in)
		if !strings.EqualFold(got, tc.want) {
			t.Errorf("IconExeFromLocation(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestInstallRootStripsVersionDirs(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`C:\Users\me\AppData\Local\Discord\app-1.0.9003\Discord.exe`, `c:\users\me\appdata\local\discord`},
		{`C:\Users\me\AppData\Local\Programs\app\1.2.3\app.exe`, `c:\users\me\appdata\local\programs\app`},
		{`C:\Program Files\Google\Chrome\Application\chrome.exe`, `c:\program files\google\chrome\application`},
		{`D:\Games\Game\v2.4.1\game.exe`, `d:\games\game`},
		{`D:\Tools\portable.exe`, `d:\tools`},
	}
	for _, tc := range cases {
		if got := InstallRootForPath(tc.in); got != tc.want {
			t.Errorf("InstallRootForPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizePathAndHelperDetection(t *testing.T) {
	got := NormalizePath(`  "C:/Program Files/App/../App/Sub/APP.EXE"  `)
	if got != `c:\program files\app\sub\app.exe` {
		t.Fatalf("NormalizePath = %q", got)
	}

	helpers := []string{"unins000.exe", "Uninstall.exe", "Update.exe", "setup.exe", "vc_redist.x64.exe", "chrome_proxy.exe", "crashpad_handler.exe", "foo_helper.exe", "app-updater.exe"}
	for _, h := range helpers {
		if !IsHelperExe(h) {
			t.Errorf("expected helper: %s", h)
		}
	}
	reals := []string{"chrome.exe", "Code.exe", "WeChat.exe", "clash-verge.exe", "Notepad.exe", "Steam.exe"}
	for _, n := range reals {
		if IsHelperExe(n) {
			t.Errorf("unexpected helper: %s", n)
		}
	}
}

func TestForExecutableReadsFileIDAndVersionInfo(t *testing.T) {
	root := os.Getenv("SystemRoot")
	cmd := filepath.Join(root, `System32\cmd.exe`)
	if _, err := os.Stat(cmd); err != nil {
		t.Skipf("cmd.exe not found: %v", err)
	}
	id := ForExecutable(cmd)
	if id == nil {
		t.Fatal("expected identity for cmd.exe")
	}
	if len(id.FileIDs) == 0 || !strings.Contains(id.FileIDs[0], ":") {
		t.Fatalf("expected file id, got %+v", id.FileIDs)
	}
	if len(id.Paths) == 0 || id.Paths[0] != `c:\windows\system32\cmd.exe` {
		t.Fatalf("unexpected paths: %+v", id.Paths)
	}
	if len(id.InstallRoots) == 0 || id.InstallRoots[0] != `c:\windows\system32` {
		t.Fatalf("unexpected roots: %+v", id.InstallRoots)
	}
	// Windows built-in binaries all report the same generic product name, so the
	// product key must be rejected; identity relies on FileID/paths/root instead.
	if len(id.ProductKeys) != 0 {
		t.Fatalf("generic Windows product key should be filtered, got %+v", id.ProductKeys)
	}
	// Cached second call returns comparable data.
	id2 := ForExecutable(strings.ToUpper(cmd))
	if id2 == nil || len(id2.FileIDs) == 0 || id2.FileIDs[0] != id.FileIDs[0] {
		t.Fatalf("cache/case mismatch: %+v vs %+v", id, id2)
	}
}

func TestReferenceIdentityCombinesTargetAndIcon(t *testing.T) {
	root := os.Getenv("SystemRoot")
	cmd := filepath.Join(root, `System32\cmd.exe`)
	notepad := filepath.Join(root, `System32\notepad.exe`)
	if _, err := os.Stat(notepad); err != nil {
		t.Skipf("notepad.exe not found: %v", err)
	}
	id := ReferenceIdentity(notepad, `"`+cmd+`",0`)
	if id == nil {
		t.Fatal("expected reference identity")
	}
	if len(id.Paths) < 2 {
		t.Fatalf("expected target + icon paths, got %+v", id.Paths)
	}
	if len(id.FileIDs) < 2 {
		t.Fatalf("expected target + icon file ids, got %+v", id.FileIDs)
	}

	// Web/URL shortcuts should not claim an app identity.
	if got := ReferenceIdentity("steam://rungameid/250900", ""); got != nil {
		t.Fatalf("URL reference should be ignored, got %+v", got)
	}
	// Icon-only fallback still resolves (e.g. missing/relative target).
	iconOnly := ReferenceIdentity("C:\\Users\\", `"`+cmd+`",0`)
	if iconOnly == nil || len(iconOnly.FileIDs) == 0 {
		t.Fatalf("expected icon-only identity, got %+v", iconOnly)
	}
}

func TestGenericSystemProductKeysAreNotShared(t *testing.T) {
	root := os.Getenv("SystemRoot")
	cmd := filepath.Join(root, `System32\cmd.exe`)
	notepad := filepath.Join(root, `System32\notepad.exe`)
	if _, err := os.Stat(cmd); err != nil {
		t.Skipf("cmd.exe not found: %v", err)
	}
	if _, err := os.Stat(notepad); err != nil {
		t.Skipf("notepad.exe not found: %v", err)
	}
	if cmdKey, notepadKey := productKeyOf(cmd), productKeyOf(notepad); cmdKey != "" || notepadKey != "" {
		t.Fatalf("generic product keys must be empty, got cmd=%q notepad=%q", cmdKey, notepadKey)
	}
	if !isGenericProduct("microsoft windows operating system") || isGenericProduct("google chrome") {
		t.Fatal("isGenericProduct classification mismatch")
	}

	// A real third-party app with proper ProductName should still produce a key.
	chrome := filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`)
	if _, err := os.Stat(chrome); err == nil {
		if key := productKeyOf(chrome); !strings.Contains(key, "chrome") {
			t.Fatalf("expected Chrome product key, got %q", key)
		}
	}
}

func TestReferenceIdentityRejectsShellTargets(t *testing.T) {
	if got := ReferenceIdentity(`shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`, ""); got != nil {
		t.Fatalf("shell target should be ignored, got %+v", got)
	}
	if got := ReferenceIdentity(`ms-settings:display`, ""); got != nil {
		t.Fatalf("ms-settings target should be ignored, got %+v", got)
	}
}
