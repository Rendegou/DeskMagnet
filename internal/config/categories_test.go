package config

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func TestBatchAtomicUndoConflictAndRollback(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.SetCategory("b", "manual"); e != nil {
		t.Fatal(e)
	}
	changes := Categories{"a": "design", "b": "design"}
	old, e := s.ApplyCategories(changes, nil)
	if e != nil || !maps.Equal(old, Categories{"a": "", "b": "manual"}) {
		t.Fatal(old, e)
	}
	if _, e = s.ApplyCategories(old, changes); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(dir)
	if e != nil || !maps.Equal(reopened.Meta().CategoryOverrides, Categories{"b": "manual"}) {
		t.Fatal("automatic or manual assignment not restored")
	}
	if _, e = s.ApplyCategories(changes, nil); e != nil {
		t.Fatal(e)
	}
	if e = s.SetCategory("a", "later"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ApplyCategories(old, changes); e == nil {
		t.Fatal("stale undo accepted")
	}
	if _, e = s.ApplyCategories(Categories{"b": "bad", "": "empty"}, nil); e == nil {
		t.Fatal("empty id accepted")
	}
	if e = os.Mkdir(filepath.Join(dir, "meta.json.tmp"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ApplyCategories(old, nil); e == nil {
		t.Fatal("write should fail")
	}
	if !maps.Equal(s.Meta().CategoryOverrides, Categories{"a": "later", "b": "design"}) {
		t.Fatal("partially committed")
	}
}
