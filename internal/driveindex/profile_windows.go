//go:build windows && desk_profile

package driveindex

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// ProfileManager is only compiled for opt-in local benchmarks. Read local index snapshots into a private test directory;
// never checkpoint or modify the running application's files.
func ProfileManager(t *testing.T) *Manager {
	dir := os.Getenv("DESK_PROFILE_INDEX")
	if dir == "" {
		t.Skip("set DESK_PROFILE_INDEX to a folder of .idx files")
	}
	files, e := filepath.Glob(filepath.Join(dir, "?.idx"))
	if e != nil || len(files) == 0 {
		t.Fatal("no indexes")
	}
	tmp := t.TempDir()
	m := &Manager{cacheDir: tmp, drives: map[string]*driveWorker{}}
	t.Cleanup(m.Close)
	for _, p := range files {
		name := filepath.Base(p)
		letter := name[:1]
		dst := filepath.Join(tmp, name)
		src, e := os.Open(p)
		if e != nil {
			t.Fatal(e)
		}
		out, e := os.Create(dst)
		if e != nil {
			src.Close()
			t.Fatal(e)
		}
		_, e = io.Copy(out, src)
		src.Close()
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
		if e != nil {
			t.Fatal(e)
		}
		idx, e := openMappedIndex(dst)
		if e != nil {
			t.Fatal(e)
		}
		m.drives[letter] = &driveWorker{letter: letter, idx: idx, enabled: true, state: "ready"}
		m.fixedInfo = append(m.fixedInfo, FixedDriveInfo{Letter: letter})
		t.Log(letter, idx.entryCount)
	}
	return m
}

func ProfileQueries() []string {
	return []string{"c", "ch", "chr", "chro", "chrome", "v", "vs", "vsc", "vscode", "测", "测试", "notfoundddd"}
}
