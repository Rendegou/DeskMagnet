package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"deskmagnet/internal/config"
)

func TestReleaseSelection(t *testing.T) {
	makeRelease := func(v string) release {
		return release{Tag: "v" + v, Assets: []asset{{Name: packageName(v), Size: 100, Digest: "sha256:" + strings.Repeat("aa", 32)}}}
	}
	list := []release{makeRelease("1.1.0-beta.2"), makeRelease("1.0.1"), makeRelease("1.1.0-beta.10"), makeRelease("2.0.0")}
	list[3].Draft = true
	for current, want := range map[string]string{"v1.0.0": "1.0.1", "v1.1.0-beta.1": "1.1.0-beta.10", "v1.1.0": ""} {
		info, err := selectUpdate(list, current)
		if err != nil || info.Version != want {
			t.Fatalf("%s: %+v %v", current, info, err)
		}
	}
	list[1].Assets[0].Digest = "sha256:bad"
	if _, err := selectUpdate(list, "v1.0.0"); err == nil {
		t.Fatal("accepted unverified package")
	}
}

func TestStageAndRollback(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range map[string]string{"../DeskMagnet.exe": "bad", "DeskMagnet.exe": "new"} {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path, _, err := stage(bytes.NewReader(buf.Bytes()), int64(buf.Len()), dir)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "DeskMagnet.exe")
	if err = os.WriteFile(target, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("cannot launch")
	if err = replaceBinary(path, target, func() error { return failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(target); string(data) != "old" {
		t.Fatal("rollback failed")
	}
	if err = replaceBinary(path, target, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(target); string(data) != "new" {
		t.Fatal("wrong executable")
	}
}

func TestRunningUpdaterCanReplaceItself(t *testing.T) {
	if os.Getenv("DESKMAGNET_TEST_CHILD") == "1" {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		if err = replaceBinary(self, filepath.Join(filepath.Dir(self), "DeskMagnet.exe"), func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(dir, "DeskMagnet-update-test.exe")
	if err = os.WriteFile(helper, data, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "DeskMagnet.exe"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(helper, "-test.run=^TestRunningUpdaterCanReplaceItself$")
	cmd.Env = append(os.Environ(), "DESKMAGNET_TEST_CHILD=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v", out, err)
	}
}

func TestLanguageAndUpdatePreferences(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"hotkey":"Alt+Space"}`), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := config.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	if s.Language != "zh" || !s.AutoCheck {
		t.Fatal("legacy settings not migrated")
	}
	s.Language = "en"
	s.AutoCheck = false
	if err = store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	store, err = config.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := DeskApp{store: store}
	if app.localize("中文", "English") != "English" || store.Settings().AutoCheck {
		t.Fatal("settings not retained")
	}
}

// Optional integration test downloads an official archive but never executes it.
func TestGitHubReleaseDownload(t *testing.T) {
	if os.Getenv("DESKMAGNET_LIVE_TEST") != "1" {
		t.Skip("live GitHub test")
	}
	info, err := checkRelease("v0.0.0")
	if err != nil || info.Version == "" {
		t.Fatalf("check: %+v %v", info, err)
	}
	dir := t.TempDir()
	path, _, err := downloadRelease(info, dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != dir || updates.received.Load() != info.Size {
		t.Fatal("incorrect staging")
	}
	info.digest = strings.Repeat("0", 64)
	if _, _, err = downloadRelease(info, dir); err == nil || err.Error() != "invalid download" {
		t.Fatalf("wrong digest: %v", err)
	}
}
