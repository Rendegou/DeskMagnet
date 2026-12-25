//go:build windows

package hotkey

import "testing"

func TestParseHotkeys(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"Alt+Space", "Alt+Space"},
		{"ctrl+shift+k", "Ctrl+Shift+K"},
		{"F1", "F1"},
		{"`", "`"},
		{"Ctrl+Alt+D", "Ctrl+Alt+D"},
	}
	for _, tc := range valid {
		b, err := Parse(tc.in)
		if err != nil {
			t.Fatalf("Parse(%q) unexpected error: %v", tc.in, err)
		}
		if b.Raw != tc.want {
			t.Fatalf("Parse(%q).Raw = %q, want %q", tc.in, b.Raw, tc.want)
		}
	}

	invalid := []string{"", "Ctrl", "A", "Alt+Ctrl+A+B"}
	for _, in := range invalid {
		if _, err := Parse(in); err == nil {
			t.Fatalf("Parse(%q) expected error, got nil", in)
		}
	}
}

func TestToWin32Modifiers(t *testing.T) {
	if got := toWin32Modifiers(modAlt); got != winModAlt {
		t.Fatalf("modAlt -> %#x, want %#x", got, winModAlt)
	}
	if got := toWin32Modifiers(modCtrl | modShift | modWin); got != (winModControl | winModShift | winModWin) {
		t.Fatalf("ctrl+shift+win -> %#x", got)
	}
}
