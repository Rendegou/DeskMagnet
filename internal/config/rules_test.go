package config

import (
	"testing"
	"time"
)

func TestRuleBranchesAndPersistence(t *testing.T) {
	now := time.Date(2026, 1, 4, 12, 0, 0, 0, time.Local)
	rule := SmartRule{Extensions: " .PDF，docx ", Path: "Work A/", Names: "论文,答辩", Days: 3}
	match := rule.Matcher(now)
	for _, tc := range []struct {
		path    string
		age     int
		dir, ok bool
	}{
		{"T:/Work A/论文.pdf", 3, false, true}, {"T:/Work A/论文.pdf", 4, false, false}, {"T:/Work A/论文.pdf", 0, true, false}, {"T:/Work A/论文.pdf.bak", 0, false, false}, {"T:/Work A/论文.PDF", -1, false, false}, {"T:/work a/答辩.DoCx", 0, false, true}, {"T:/work B/论文.docx", 0, false, false}, {"T:/work A/其他.pdf", 0, false, false},
	} {
		if got := match(tc.path, tc.path, tc.dir, now.AddDate(0, 0, -tc.age).Unix()); got != tc.ok {
			t.Fatal(tc)
		}
	}
	for _, bad := range []SmartRule{{Days: -1}, {Days: 36501}, {Source: "relative"}, {Names: ",,"}} {
		if bad.Validate() == nil {
			t.Fatal(bad)
		}
	}
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	cfg := s.Settings()
	cfg.DesktopTags = append(cfg.DesktopTags, DesktopTag{Name: "学习", ID: "school", Rule: rule})
	if e = s.SaveSettings(cfg); e != nil {
		t.Fatal(e)
	}
	r, e := Open(dir)
	if e != nil || r.Settings().DesktopTags[4].Rule != rule {
		t.Fatal(e)
	}
}
