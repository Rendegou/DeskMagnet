package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLibraryRoundTripAndValidation(t *testing.T) {
	dir := t.TempDir()
	st, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	if lib, e := st.Library(); e != nil || len(lib) != 0 {
		t.Fatal(lib, e)
	}
	lib := Library{{Name: "  开发 ", Alias: " Dev ", Targets: []LaunchTarget{{Path: `"T:\程序 A\Test.exe"`, Args: `--project "D:\工作 目录"`, Dir: `D:\工作 目录`}, {Path: "https://example.org/a?q=1"}}}, {Name: "文档", Alias: "docs", Folder: true, Targets: []LaunchTarget{{Path: `T:\资料`}}}}
	if e = st.SaveLibrary(lib); e != nil {
		t.Fatal(e)
	}
	expected, e := lib.Normalize()
	if e != nil {
		t.Fatal(e)
	}
	lib[0].Targets[0].Path = "broken"
	st, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	loaded, e := st.Library()
	if e != nil || !reflect.DeepEqual(loaded, expected) {
		t.Fatal(loaded, e)
	}
	v, ok := loaded.Lookup("dEV")
	if !ok || v.Name != "开发" || v.Targets[0].Path != `T:\程序 A\Test.exe` {
		t.Fatal(v)
	}
	if _, ok = loaded.Lookup(""); ok {
		t.Fatal("empty alias matched")
	}
	for _, bad := range []Shortcut{
		{Name: "a"}, {Name: " ", Targets: v.Targets}, {Name: "DEV", Targets: v.Targets}, {Name: "b", Alias: "Docs", Targets: v.Targets},
		{Name: "c", Alias: "a b", Targets: v.Targets}, {Name: "d", Folder: true, Targets: v.Targets},
		{Name: "e", Targets: []LaunchTarget{{Path: "javascript:alert(1)"}}}, {Name: "f", Targets: []LaunchTarget{{Path: "http://"}}},
		{Name: "g", Targets: []LaunchTarget{{Path: "abc.exe"}}}, {Name: "h", Targets: []LaunchTarget{{Path: "D:/tool.exe", Dir: "."}}},
		{Name: "i", Targets: []LaunchTarget{{Path: "D:/tool.txt", Args: "unsafe"}}}, {Name: "j", Targets: []LaunchTarget{{Path: "https://example.org", Args: "arg"}}},
		{Name: "k", Targets: []LaunchTarget{{Path: "T:/bad\x00.exe"}}},
	} {
		if err := st.SaveLibrary(append(loaded.Clone(), bad)); err == nil {
			t.Errorf("accepted invalid entry %+v", bad)
		}
	}
	got, e := st.Library()
	if e != nil || !reflect.DeepEqual(got, expected) {
		t.Fatal("invalid update replaced saved library")
	}
	if e = os.WriteFile(filepath.Join(dir, "launch.json"), []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = st.Library(); e == nil {
		t.Fatal("damaged library not reported")
	}
}
