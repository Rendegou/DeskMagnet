//go:build windows

package desktop

import "testing"

func TestGameExecutableHeuristics(t *testing.T) {
	games := []string{
		`D:\SteamLibrary\steamapps\common\The Binding of Isaac Rebirth\isaac-ng.exe`,
		`C:\Program Files (x86)\Steam\steamapps\common\Hades\x64\Hades.exe`,
		`E:\Games\BlackMyth\b1\Binaries\Win64\b1-Win64-Shipping.exe`,
		`C:\Riot Games\VALORANT\live\ShooterGame\Binaries\Win64\VALORANT-Win64-Shipping.exe`,
		`D:\LDPlayer\LDPlayer9\dnplayer.exe`,
	}
	for _, p := range games {
		if !isKnownGameExecutable(p) {
			t.Errorf("isKnownGameExecutable(%q) = false, want true", p)
		}
	}

	nonGames := []string{
		`C:\Program Files (x86)\Steam\steam.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Users\HP\AppData\Local\Programs\Microsoft VS Code\Code.exe`,
		`C:\Windows\explorer.exe`,
	}
	for _, p := range nonGames {
		if isKnownGameExecutable(p) {
			t.Errorf("isKnownGameExecutable(%q) = true, want false", p)
		}
	}

	desktopApps := []string{
		`C:\Windows\System32\Taskmgr.exe`,
		`C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
		`C:\Users\HP\AppData\Local\Programs\antigravity\Antigravity.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
	}
	for _, p := range desktopApps {
		if !isNonGameDesktopApp(p) {
			t.Errorf("isNonGameDesktopApp(%q) = false, want true", p)
		}
	}

	if !isNonGameWindowClass("TaskManagerWindow") {
		t.Errorf("expected TaskManagerWindow to be classified as non-game window class")
	}
}
