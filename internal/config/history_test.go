package config

import "testing"

func TestHistoryPrivacy(t *testing.T) {
	d := t.TempDir()
	s, e := Open(d)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.RecordLaunch("a"); e != nil {
		t.Fatal(e)
	}
	cfg := s.Settings()
	cfg.DisableHistory = true
	if e = s.SaveSettings(cfg); e != nil {
		t.Fatal(e)
	}
	if e = s.RecordLaunch("a"); e != nil || s.Meta().LaunchCounts["a"] != 1 {
		t.Fatal(e)
	}
	if e = s.ClearHistory(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(d)
	if e != nil || !s.Settings().DisableHistory || len(s.Meta().LaunchCounts)+len(s.Meta().LastLaunched) > 0 {
		t.Fatal(e)
	}
}
