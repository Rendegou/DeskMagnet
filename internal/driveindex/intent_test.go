package driveindex

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestIntent(t *testing.T) {
	root := t.TempDir()
	for i, p := range []string{"report.txt", "report10.txt", "report2.txt", "a/report.txt", "b/report.txt", "会议记录.pdf", "backup/report.txt", "annual budget.xlsx", "reporting.md", "plain.go"} {
		name := filepath.Join(root, p)
		if e := os.MkdirAll(filepath.Dir(name), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(name, make([]byte, i), 0600); e != nil {
			t.Fatal(e)
		}
	}
	c, e := OpenCatalog(root)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	cases := []struct {
		q, order, want string
		f              Filter
	}{
		{"report.txt", "", "report.txt", Filter{}},
		{"reprot", "", "report.txt", Filter{Fuzzy: true}},
		{"hyjl", "", "会议记录.pdf", Filter{Fuzzy: true}},
		{"huiyi", "", "会议记录.pdf", Filter{Fuzzy: true}},
		{"budget annual", "", "annual budget.xlsx", Filter{}},
		{"report", "-size", "reporting.md", Filter{}},
		{"report", "size", "report.txt", Filter{}},
		{"report", "name", "report2.txt", Filter{Regex: "[0-9]"}},
		{"report", "", "a/report.txt", Filter{MinBytes: 3, Exclude: "backup"}},
		{"report", "", "b/report.txt", Filter{Path: "b", Exclude: "backup"}},
	}
	top1, top5, zero := 0, 0, 0
	for _, tc := range cases {
		a, n, e := c.Find(t.Context(), Lookup{Query: tc.q, Order: tc.order, Filter: tc.f, Limit: 5})
		if e != nil {
			t.Fatal(e)
		}
		if n == 0 {
			zero++
		}
		if len(a) == 0 || a[0].Path != filepath.FromSlash(tc.want) {
			t.Errorf("%s want %s got %v", tc.q, tc.want, a)
		} else {
			top1++
		}
		for _, v := range a {
			if v.Path == filepath.FromSlash(tc.want) {
				top5++
				break
			}
		}
	}
	t.Logf("Top1 %d/%d Top5 %d/%d zero %d", top1, len(cases), top5, len(cases), zero)
	for _, p := range []string{"..", "../outside", root, "test.txt:stream", "NUL"} {
		if _, e := c.Stat(p); e == nil {
			t.Fatal(p)
		}
	}
	for _, a := range []Lookup{{Limit: 201}, {Offset: -1}, {Order: "bad"}, {Filter: Filter{Regex: "["}}, {Filter: Filter{MinBytes: 4, MaxBytes: 1}}} {
		if _, _, e := c.Find(t.Context(), a); e == nil {
			t.Fatal(a)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, e := c.Find(ctx, Lookup{}); e == nil {
		t.Fatal("cancel")
	}
	a, n, e := c.Find(t.Context(), Lookup{Query: "report", Limit: 1, Offset: 1, Order: "size"})
	if e != nil || n != 7 || len(a) != 1 || a[0].Size != 1 {
		t.Fatal(a, n, e)
	}
}
func TestCatalogIsolation(t *testing.T) {
	if _, e := OpenCatalog("."); e == nil {
		t.Fatal("relative")
	}
	root := t.TempDir()
	outside := t.TempDir()
	if e := os.WriteFile(filepath.Join(outside, "outside"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(outside, filepath.Join(root, "link")); e != nil {
		t.Skip(e)
	}
	c, e := OpenCatalog(root)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.Stat("link/outside"); e == nil {
		t.Fatal("escaped root")
	}
	if _, n, e := c.Find(t.Context(), Lookup{}); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}
