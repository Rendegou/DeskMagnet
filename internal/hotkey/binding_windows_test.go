//go:build windows

package hotkey

import (
	"sync"
	"testing"

	"deskmagnet/internal/config"
)

func TestBindingUpdatesAndSuspension(t *testing.T) {
	m := &Manager{}
	if err := m.Update(" shift + Ctrl + k ", config.ScopeGlobal, true); err != nil {
		t.Fatal(err)
	}
	if m.binding.Raw != "Ctrl+Shift+K" || !m.disableInGames {
		t.Fatalf("%+v", m.binding)
	}
	old := m.binding
	for _, invalid := range []string{"", "Ctrl+Alt", "Win+A+B", "F13", "F0", "7", "🖱"} {
		if err := m.Update(invalid, config.ScopeDesktopOnly, false); err == nil || m.binding != old || m.scope != config.ScopeGlobal || !m.disableInGames {
			t.Fatalf("invalid update changed binding: %s", invalid)
		}
	}
	m.keyHeld.Store(true)
	m.SetSuspended(true)
	if m.keyHeld.Load() || !m.suspended.Load() {
		t.Fatal("suspension left key held")
	}
	var wg sync.WaitGroup
	for _, binding := range []string{"Alt+Space", "Ctrl+F12", "Shift+Tab"} {
		wg.Go(func() {
			for range 1000 {
				if err := m.Update(binding, config.ScopeGlobal, true); err != nil {
					t.Error(err)
					return
				}
				m.SetSuspended(true)
				m.SetSuspended(false)
			}
		})
	}
	wg.Wait()
	if m.suspended.Load() || m.keyHeld.Load() {
		t.Fatal("recording state did not reset")
	}
}
