package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/mod/semver"
	"golang.org/x/sys/windows"
)

const repo = "Rendegou/DeskMagnet"
const maxPackage = 128 << 20

type UpdateInfo struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Size    int64  `json:"size"`
	digest  string
}
type release struct {
	Tag               string `json:"tag_name"`
	Body              string
	Draft, Prerelease bool
	Assets            []asset
}
type asset struct {
	Name, Digest string
	Size         int64
}

func packageName(version string) string { return "DeskMagnet-" + version + "-windows-amd64.zip" }

func selectUpdate(list []release, current string) (UpdateInfo, error) {
	var best *release
	for i := range list {
		r := &list[i]
		if r.Draft || !semver.IsValid(r.Tag) || semver.Canonical(r.Tag) != r.Tag || semver.Compare(r.Tag, current) <= 0 {
			continue
		}
		if semver.Prerelease(current) == "" && (r.Prerelease || semver.Prerelease(r.Tag) != "") {
			continue
		}
		if best == nil || semver.Compare(r.Tag, best.Tag) > 0 {
			best = r
		}
	}
	if best == nil {
		return UpdateInfo{}, nil
	}
	version := best.Tag[1:]
	for _, a := range best.Assets {
		if a.Name != packageName(version) || a.Size <= 0 || a.Size > maxPackage || !strings.HasPrefix(a.Digest, "sha256:") {
			continue
		}
		sum := a.Digest[7:]
		if raw, err := hex.DecodeString(sum); err == nil && len(raw) == 32 {
			return UpdateInfo{version, strings.TrimSpace(best.Body), a.Size, strings.ToLower(sum)}, nil
		}
	}
	return UpdateInfo{}, errors.New("missing verified Windows package")
}

var updates struct {
	sync.Mutex
	info         UpdateInfo
	staged, hash string
	received     atomic.Int64
}

func fetch(url string, timeout time.Duration) (io.ReadCloser, error) {
	client := http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 5 || req.URL.Scheme != "https" || (host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com")) {
			return errors.New("unexpected redirect")
		}
		return nil
	}}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (s *DeskService) CheckUpdate() (UpdateInfo, error) {
	updates.Lock()
	defer updates.Unlock()
	info, err := checkRelease("v" + mygo.App.Version())
	if err == nil {
		updates.info = info
	}
	return info, err
}

func checkRelease(current string) (UpdateInfo, error) {
	body, err := fetch("https://api.github.com/repos/"+repo+"/releases?per_page=30", 15*time.Second)
	if err != nil {
		return UpdateInfo{}, err
	}
	defer body.Close()
	var list []release
	if err = json.NewDecoder(io.LimitReader(body, 4<<20)).Decode(&list); err != nil {
		return UpdateInfo{}, err
	}
	return selectUpdate(list, current)
}

func (s *DeskService) UpdateProgress() int64 { return updates.received.Load() }

type meter struct{}

func (meter) Write(p []byte) (int, error) { updates.received.Add(int64(len(p))); return len(p), nil }

func (s *DeskService) DownloadUpdate(version string) error {
	updates.Lock()
	defer updates.Unlock()
	info := updates.info
	if version == "" || version != info.Version {
		return errors.New("check again")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	path, sum, err := downloadRelease(info, filepath.Dir(exe))
	if err != nil {
		return err
	}
	if updates.staged != "" {
		os.Remove(updates.staged)
	}
	updates.staged, updates.hash = path, sum
	return nil
}

func downloadRelease(info UpdateInfo, dir string) (string, string, error) {
	version := info.Version
	updates.received.Store(0)
	body, err := fetch("https://github.com/"+repo+"/releases/download/v"+version+"/"+packageName(version), 10*time.Minute)
	if err != nil {
		return "", "", err
	}
	defer body.Close()
	tmp, err := os.CreateTemp("", "DeskMagnet-*.zip")
	if err != nil {
		return "", "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash, meter{}), io.LimitReader(body, info.Size+1))
	if err != nil {
		return "", "", err
	}
	if n != info.Size || hex.EncodeToString(hash.Sum(nil)) != info.digest {
		return "", "", errors.New("invalid download")
	}
	return stage(tmp, n, dir)
}

// Extract only the expected binary. Never use archive paths as filesystem paths.
func stage(src io.ReaderAt, size int64, dir string) (string, string, error) {
	z, err := zip.NewReader(src, size)
	if err != nil {
		return "", "", err
	}
	for _, f := range z.File {
		if f.Name != "DeskMagnet.exe" || !f.Mode().IsRegular() || f.UncompressedSize64 > maxPackage || f.UncompressedSize64 == 0 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return "", "", err
		}
		defer r.Close()
		out, err := os.CreateTemp(dir, "DeskMagnet-update-*.exe")
		if err != nil {
			return "", "", err
		}
		hash := sha256.New()
		_, err = io.Copy(io.MultiWriter(out, hash), r)
		closeErr := out.Close()
		if err != nil || closeErr != nil {
			os.Remove(out.Name())
			return "", "", errors.Join(err, closeErr)
		}
		return out.Name(), hex.EncodeToString(hash.Sum(nil)), nil
	}
	return "", "", errors.New("missing executable")
}

func (s *DeskService) InstallUpdate() error {
	updates.Lock()
	defer updates.Unlock()
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(exe), "DeskMagnet.exe") {
		return errors.New("unexpected install path")
	}
	f, err := os.Open(updates.staged)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, f); err != nil || hex.EncodeToString(hash.Sum(nil)) != updates.hash {
		return errors.New("staged file changed")
	}
	if err = exec.Command(updates.staged, "--apply-update", strconv.Itoa(os.Getpid())).Start(); err != nil {
		return err
	}
	updates.staged = "" // The child now owns the staged file.
	mygo.App.Quit()
	return nil
}

// The verified new executable runs alongside the old one until its parent exits.
func applyUpdate() error {
	self, err := os.Executable()
	if err != nil || !strings.HasPrefix(filepath.Base(self), "DeskMagnet-update-") {
		return errors.New("invalid updater")
	}
	pid, err := strconv.ParseUint(os.Args[2], 10, 32)
	if err != nil {
		return err
	}
	parent, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err == nil {
		defer windows.CloseHandle(parent)
		result, e := windows.WaitForSingleObject(parent, 30000)
		if e != nil || result != windows.WAIT_OBJECT_0 {
			return errors.New("app still running")
		}
	} else if !errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return err
	}
	target := filepath.Join(filepath.Dir(self), "DeskMagnet.exe")
	return replaceBinary(self, target, func() error { return exec.Command(target).Start() })
}

func replaceBinary(self, target string, start func() error) error {
	backup := self + ".previous"
	if err := os.Rename(target, backup); err != nil {
		return err
	}
	if err := os.Rename(self, target); err != nil {
		return errors.Join(err, os.Rename(backup, target))
	}
	if err := start(); err != nil {
		return errors.Join(err, os.Rename(target, self), os.Rename(backup, target))
	}
	return os.Remove(backup)
}
