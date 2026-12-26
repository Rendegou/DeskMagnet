package config

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
)

// A rule combines fields with AND. Comma-separated names and extensions
// within a field are alternatives. Empty fields don't limit the result.
type SmartRule struct {
	Extensions string `json:"extensions,omitempty"`
	Names      string `json:"names,omitempty"`
	Path       string `json:"path,omitempty"`
	Source     string `json:"source,omitempty"`
	Days       int    `json:"days,omitempty"`
}

func (r SmartRule) Active() bool { return r != (SmartRule{}) }
func (r SmartRule) Validate() error {
	if r.Days < 0 || r.Days > 36500 {
		return errors.New("天数范围为 0 至 36500")
	}
	if r.Source != "" && !filepath.IsAbs(r.Source) {
		return errors.New("请填写绝对目录路径")
	}
	if r.Extensions != "" && len(splitTerms(r.Extensions)) == 0 || r.Names != "" && len(splitTerms(r.Names)) == 0 {
		return errors.New("请填写完整筛选条件")
	}
	return nil
}
func splitTerms(s string) []string {
	var terms []string
	for _, t := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == '，' || r == ';' || r == '；' }) {
		if v := strings.TrimSpace(t); v != "" {
			terms = append(terms, v)
		}
	}
	return terms
}
func (r SmartRule) Matcher(now time.Time) func(name, path string, dir bool, modified int64) bool {
	exts, names := splitTerms(r.Extensions), splitTerms(r.Names)
	pathPart := strings.ToLower(filepath.FromSlash(r.Path))
	cutoff := now.AddDate(0, 0, -r.Days).Unix()
	return func(name, path string, dir bool, modified int64) bool {
		if r.Days > 0 && (modified < cutoff || modified > now.Unix()) {
			return false
		}
		if pathPart != "" && !strings.Contains(strings.ToLower(filepath.FromSlash(path)), pathPart) {
			return false
		}
		if len(exts) > 0 {
			if dir {
				return false
			}
			ext := strings.ToLower(filepath.Ext(path))
			found := false
			for _, v := range exts {
				if ext == "."+strings.TrimPrefix(v, ".") {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		if len(names) == 0 {
			return true
		}
		low := strings.ToLower(name)
		for _, v := range names {
			if strings.Contains(low, v) {
				return true
			}
		}
		return false
	}
}
