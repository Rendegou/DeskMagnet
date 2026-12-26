package desktop

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Sentinel errors returned by folder rename validation; the shell localizes them.
var (
	ErrFolderNameEmpty     = errors.New("folder name cannot be empty")
	ErrFolderNameInvalid   = errors.New("folder name contains characters that are not allowed")
	ErrFolderNameTrailing  = errors.New("folder name cannot end with a space or period")
	ErrFolderNameReserved  = errors.New("folder name is reserved by Windows")
	ErrFolderNameTooLong   = errors.New("folder name is too long")
	ErrFolderAlreadyExists = errors.New("a folder with that name already exists")
	ErrNotAFolder          = errors.New("the target is not a folder")
)

// DirectoryEntry is one child returned when browsing a directory in-app.
type DirectoryEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Ext     string `json:"ext"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
}

// DirectoryListing is the result of listing a real directory on disk.
type DirectoryListing struct {
	Path      string           `json:"path"`
	Name      string           `json:"name"`
	Entries   []DirectoryEntry `json:"entries"`
	Total     int              `json:"total"`
	Truncated bool             `json:"truncated"`
}

// ValidateFolderName applies Windows folder-name rules: trimmed, no forbidden
// characters, no trailing period, not a reserved device name, max 255 runes.
func ValidateFolderName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", ErrFolderNameEmpty
	}
	if utf8.RuneCountInString(name) > 255 {
		return "", ErrFolderNameTooLong
	}
	if strings.ContainsAny(name, `\/:*?"<>|`) {
		return "", ErrFolderNameInvalid
	}
	if strings.HasSuffix(name, ".") {
		return "", ErrFolderNameTrailing
	}
	base := name
	if idx := strings.IndexByte(base, '.'); idx >= 0 {
		base = base[:idx]
	}
	switch strings.ToLower(strings.TrimSpace(base)) {
	case "con", "prn", "aux", "nul",
		"com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
		"lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
		return "", ErrFolderNameReserved
	}
	return name, nil
}

// RenameFolder renames a real directory in place and returns its new path.
// When the new path already exists it fails with ErrFolderAlreadyExists; a
// case-only rename (e.g. "foo" -> "Foo") is done through a temporary name
// because Windows refuses a direct same-file rename on some filesystems.
func RenameFolder(oldPath, newName string) (string, error) {
	return renamePath(oldPath, newName, true)
}
func RenameItem(oldPath, newName string) (string, error) { return renamePath(oldPath, newName, false) }
func renamePath(oldPath, newName string, folderOnly bool) (string, error) {
	src := filepath.Clean(strings.TrimSpace(oldPath))
	if src == "" || src == "." {
		return "", ErrNotAFolder
	}
	info, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if folderOnly && !info.IsDir() {
		return "", ErrNotAFolder
	}
	name, err := ValidateFolderName(newName)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(filepath.Dir(src), name)
	if dst == src {
		return src, nil
	}

	caseOnly := strings.EqualFold(dst, src)
	if !caseOnly {
		if _, statErr := os.Lstat(dst); statErr == nil {
			return "", ErrFolderAlreadyExists
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return "", statErr
		}
	}

	// MoveFile does not replace a conflicting destination, even if it appeared after Lstat.
	from, e := windows.UTF16PtrFromString(src)
	if e != nil {
		return "", e
	}
	to, e := windows.UTF16PtrFromString(dst)
	if e != nil {
		return "", e
	}
	if err := windows.MoveFile(from, to); err != nil {
		return "", err
	}
	return dst, nil
}

// ListDirectory reads immediate children of a directory for in-app browsing.
// Folders come first, each group sorted case-insensitively; at most limit
// entries are returned and Truncated/Total report what was left out.
func ListDirectory(rawDir string, limit int) (DirectoryListing, error) {
	if limit <= 0 || limit > 2000 {
		limit = 1000
	}
	dir := filepath.Clean(strings.TrimSpace(rawDir))
	if dir == "" || dir == "." {
		return DirectoryListing{}, ErrNotAFolder
	}
	info, err := os.Stat(dir)
	if err != nil {
		return DirectoryListing{}, err
	}
	if !info.IsDir() {
		return DirectoryListing{}, ErrNotAFolder
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return DirectoryListing{}, err
	}
	dirs := make([]os.DirEntry, 0, len(des)/4+1)
	files := make([]os.DirEntry, 0, len(des))
	for _, de := range des {
		name := de.Name()
		if name == "" || name == "." || name == ".." {
			continue
		}
		if de.IsDir() {
			dirs = append(dirs, de)
		} else {
			files = append(files, de)
		}
	}
	total := len(dirs) + len(files)
	entries := make([]DirectoryEntry, 0, min(total, limit))
	appendEntry := func(de os.DirEntry) {
		name := de.Name()
		full := filepath.Join(dir, name)
		entry := DirectoryEntry{Name: name, Path: full, IsDir: de.IsDir()}
		if fi, err := de.Info(); err == nil {
			entry.ModTime = fi.ModTime().UnixMilli()
			entry.Size = fi.Size()
		}
		if entry.IsDir {
			entry.Ext = "DIR"
			entry.Size = 0
		} else {
			entry.Ext = strings.ToUpper(strings.TrimPrefix(filepath.Ext(name), "."))
			if entry.Ext == "" {
				entry.Ext = "FILE"
			}
			if r := []rune(entry.Ext); len(r) > 8 {
				entry.Ext = string(r[:8])
			}
		}
		entries = append(entries, entry)
	}
	for _, de := range dirs {
		if len(entries) >= limit {
			break
		}
		appendEntry(de)
	}
	for _, de := range files {
		if len(entries) >= limit {
			break
		}
		appendEntry(de)
	}
	return DirectoryListing{
		Path:      dir,
		Name:      filepath.Base(dir),
		Entries:   entries,
		Total:     total,
		Truncated: total > len(entries),
	}, nil
}
