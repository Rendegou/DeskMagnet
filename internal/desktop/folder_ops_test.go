package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenameFileNeverOverwrites(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "a.txt")
	target := filepath.Join(d, "b.txt")
	for _, v := range []string{p, target} {
		if e := os.WriteFile(v, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := RenameItem(p, "b.txt"); !errors.Is(e, ErrFolderAlreadyExists) {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(target); e != nil || string(b) != target {
		t.Fatal(e)
	}
	if _, e := RenameFolder(p, "other"); !errors.Is(e, ErrNotAFolder) {
		t.Fatal(e)
	}
	if _, e := RenameItem(p, "A.txt"); e != nil {
		t.Fatal(e)
	}
}

func TestValidateFolderName(t *testing.T) {
	valid := []string{"新名称", "CCNA6 实验", "notes.v2", "com10"}
	for _, name := range valid {
		if _, err := ValidateFolderName(name); err != nil {
			t.Errorf("ValidateFolderName(%q) unexpected error: %v", name, err)
		}
	}
	invalid := map[string]error{
		"   ":                    ErrFolderNameEmpty,
		"a/b":                    ErrFolderNameInvalid,
		"a:b":                    ErrFolderNameInvalid,
		`a?b`:                    ErrFolderNameInvalid,
		"abc.":                   ErrFolderNameTrailing,
		"CON":                    ErrFolderNameReserved,
		"com1.txt":               ErrFolderNameReserved,
		strings.Repeat("x", 256): ErrFolderNameTooLong,
	}
	for name, want := range invalid {
		if _, err := ValidateFolderName(name); !errors.Is(err, want) {
			t.Errorf("ValidateFolderName(%q) = %v, want %v", name, err, want)
		}
	}
}

func TestListDirectoryFoldersFirstAndLimit(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(`b-file.txt`)
	mustWrite(`a-file.pdf`)
	mustWrite(`zeta\inside.txt`)
	mustWrite(`alpha\inside.txt`)

	listing, err := ListDirectory(root, 100)
	if err != nil {
		t.Fatal(err)
	}
	if listing.Total != 4 || len(listing.Entries) != 4 || listing.Truncated {
		t.Fatalf("unexpected listing summary: %+v", listing)
	}
	names := make([]string, len(listing.Entries))
	for i, e := range listing.Entries {
		names[i] = e.Name
	}
	want := []string{"alpha", "zeta", "a-file.pdf", "b-file.txt"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", names, want)
	}
	if !listing.Entries[0].IsDir || listing.Entries[0].Ext != "DIR" {
		t.Fatalf("folder entry malformed: %+v", listing.Entries[0])
	}
	if listing.Entries[2].Ext != "PDF" || listing.Entries[2].IsDir {
		t.Fatalf("file entry malformed: %+v", listing.Entries[2])
	}

	limited, err := ListDirectory(root, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited.Entries) != 3 || !limited.Truncated || limited.Total != 4 {
		t.Fatalf("limit not honored: %+v", limited)
	}
	if limited.Entries[0].Name != "alpha" || limited.Entries[2].Name != "a-file.pdf" {
		t.Fatalf("limited ordering unexpected: %+v", limited.Entries)
	}
}

func TestRenameFolderValidationAndBehavior(t *testing.T) {
	parent := t.TempDir()
	oldPath := filepath.Join(parent, "旧名字")
	if err := os.MkdirAll(filepath.Join(oldPath, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(parent, "已存在"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := RenameFolder(filepath.Join(parent, "missing"), "x"); err == nil {
		t.Fatal("expected error for missing folder")
	}
	if _, err := RenameFolder(oldPath, "a/b"); !errors.Is(err, ErrFolderNameInvalid) {
		t.Fatalf("invalid name error = %v", err)
	}
	if _, err := RenameFolder(oldPath, "已存在"); !errors.Is(err, ErrFolderAlreadyExists) {
		t.Fatalf("duplicate error = %v", err)
	}

	newPath, err := RenameFolder(oldPath, "新名字")
	if err != nil {
		t.Fatalf("RenameFolder: %v", err)
	}
	if filepath.Base(newPath) != "新名字" {
		t.Fatalf("newPath = %q", newPath)
	}
	if _, err := os.Stat(filepath.Join(newPath, "child")); err != nil {
		t.Fatalf("children should survive rename: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old path should be gone, stat err = %v", err)
	}

	// Case-only rename keeps the same folder.
	cased, err := RenameFolder(newPath, "NEW名字")
	if err != nil {
		t.Fatalf("case-only rename: %v", err)
	}
	if filepath.Base(cased) != "NEW名字" {
		t.Fatalf("cased path = %q", cased)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".deskmagnet-rename-") {
			t.Fatalf("temporary rename file left behind: %s", e.Name())
		}
	}

	// Reject non-folder targets.
	filePath := filepath.Join(parent, "file.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RenameFolder(filePath, "other.txt"); !errors.Is(err, ErrNotAFolder) {
		t.Fatalf("non-folder error = %v", err)
	}
}
