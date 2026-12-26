//go:build windows

package desktop

import (
	"deskmagnet/internal/config"
	"errors"
	"reflect"
	"testing"
)

func TestLaunchGroupContinuesAfterFailures(t *testing.T) {
	targets := []config.LaunchTarget{{Path: "T:/test.exe", Dir: "T:/work", Args: "--debug"}, {Path: "https://example.org"}, {Path: "T:/missing.pdf"}}
	var order []config.LaunchTarget
	first, last := errors.New("one"), errors.New("three")
	launch := func(v config.LaunchTarget) error {
		order = append(order, v)
		switch v.Path {
		case targets[0].Path:
			return first
		case targets[2].Path:
			return last
		}
		return nil
	}
	err := launchGroup(config.Shortcut{Name: "work", Targets: targets}, launch)
	if !errors.Is(err, first) || !errors.Is(err, last) || !reflect.DeepEqual(order, targets) {
		t.Fatal(err, order)
	}
	order = nil
	targets[2].Path = "relative"
	if err := launchGroup(config.Shortcut{Name: "bad", Targets: targets}, launch); err == nil || len(order) > 0 {
		t.Fatal("started partially validated group")
	}
}
