//go:build windows

package desktop

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"deskmagnet/internal/config"
)

func TestFolderScanUnicodeAndBrokenShortcuts(t *testing.T) {
	dir := t.TempDir()
	broken := make([]byte, 84)
	broken[0] = 76
	broken[20] = 1
	binary.LittleEndian.PutUint16(broken[76:], 65535)
	for name, data := range map[string][]byte{
		"desktop.ini": nil, "THUMBS.DB": nil, "~$临时.docx": nil,
		"截断.lnk": broken, "空.lnk": nil,
		"中文 网址.url":   []byte("[InternetShortcut]\r\nURL=https://example.invalid/资料?x=1\r\n"),
		"🗂️.很长的文件扩展名": nil,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	nested := filepath.Join(dir, "下一级")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "not-indexed.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	files, paths := scanFolderChildren(dir, "parent", "folder", "sky", config.Meta{}, nil)
	if len(files) != 5 || len(paths) != 5 {
		t.Fatalf("unexpected entries: %d, paths %d", len(files), len(paths))
	}
	for _, f := range files {
		if !utf8.ValidString(f.Name) || !utf8.ValidString(f.Ext) || utf8.RuneCountInString(f.Ext) > 4 ||
			f.ParentID != "parent" || paths[f.ID] != f.Path {
			t.Fatalf("invalid item: %+v", f)
		}
		if strings.HasSuffix(f.Path, ".lnk") && f.TargetPath != "" {
			t.Errorf("broken shortcut got target %q", f.TargetPath)
		}
		if strings.HasSuffix(f.Path, ".url") && f.TargetPath != "https://example.invalid/资料?x=1" {
			t.Errorf("unexpected URL %q", f.TargetPath)
		}
	}
}

func TestWatchDesktopBurstAndCancellation(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan struct{}, 64)
	WatchDesktop(ctx, dir, false, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	for i := range 32 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("文档-%d.txt", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("desktop change was not observed")
	}
	cancel()
	time.Sleep(500 * time.Millisecond)
	for len(changed) > 0 {
		<-changed
	}
	if err := os.WriteFile(filepath.Join(dir, "after-stop.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
		t.Fatal("received change after cancellation")
	case <-time.After(650 * time.Millisecond):
	}
}

func TestIconCacheAndMappingReplacement(t *testing.T) {
	s := NewIconService(t.TempDir())
	defer s.Close()
	if _, err := BakeMagnetStickerPNG([]byte("broken"), false); err == nil {
		t.Fatal("bad image accepted")
	}
	path := filepath.Join(t.TempDir(), "test.exe")
	hit := iconCacheKey(path, "1", "native", "light")
	s.storeMem(hit, []byte("cached"))
	s.UpdatePaths(map[string]string{"known": path})
	query := func() int {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/"+s.token+"/item?id=known&v=1&style=native", nil))
		return w.Code
	}
	if query() != http.StatusOK {
		t.Fatal("cache hit failed")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				if code := query(); code != http.StatusOK && code != http.StatusNotFound {
					t.Errorf("status %d", code)
					return
				}
			}
		})
	}
	for range 100 {
		s.UpdatePaths(nil)
		s.UpdatePaths(map[string]string{"known": path})
	}
	wg.Wait()
	s.UpdatePaths(nil)
	if query() != http.StatusNotFound {
		t.Fatal("removed entry still available")
	}
	for i := range 10000 {
		s.storeMem(fmt.Sprint(i), []byte{1})
	}
	if len(s.mem) > 384 {
		t.Fatal("unbounded memory entries")
	}
}
