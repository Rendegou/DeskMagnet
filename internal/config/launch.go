package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type LaunchTarget struct {
	Path string `json:"path"`
	Args string `json:"args,omitempty"`
	Dir  string `json:"dir,omitempty"`
}

type Shortcut struct {
	Name    string         `json:"name"`
	Alias   string         `json:"alias,omitempty"`
	Folder  bool           `json:"folder,omitempty"`
	Targets []LaunchTarget `json:"targets"`
}

type Library []Shortcut

func (lib Library) Clone() Library {
	next := slices.Clone(lib)
	for i := range next {
		next[i].Targets = slices.Clone(next[i].Targets)
	}
	return next
}

func (t LaunchTarget) Web() bool {
	u, err := url.Parse(t.Path)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}
func (t LaunchTarget) Validate() error {
	if strings.ContainsAny(t.Path+t.Dir+t.Args, "\r\n\x00") {
		return errors.New("路径或参数含有无效字符")
	}
	if t.Web() {
		if t.Args != "" || t.Dir != "" {
			return errors.New("网址不支持启动参数或工作目录")
		}
		return nil
	}
	if !filepath.IsAbs(t.Path) {
		return errors.New("请填写绝对路径或 HTTP(S) 网址")
	}
	if t.Dir != "" && !filepath.IsAbs(t.Dir) {
		return errors.New("工作目录必须是绝对路径")
	}
	if t.Args != "" && !strings.EqualFold(filepath.Ext(t.Path), ".exe") {
		return errors.New("仅 EXE 支持启动参数")
	}
	return nil
}

func (lib Library) Normalize() (Library, error) {
	out := lib.Clone()
	seen := map[string]int{}
	for i := range out {
		v := &out[i]
		v.Name = strings.TrimSpace(v.Name)
		v.Alias = strings.TrimSpace(v.Alias)
		if v.Name == "" || strings.ContainsAny(v.Name+v.Alias, "\r\n\x00") {
			return nil, errors.New("请输入有效名称")
		}
		if strings.ContainsAny(v.Alias, " \t@=:>") {
			return nil, errors.New("别名不能包含空格或命令符号")
		}
		for _, key := range []string{v.Name, v.Alias} {
			if key == "" {
				continue
			}
			k := strings.ToLower(key)
			if prev, ok := seen[k]; ok && prev != i {
				return nil, fmt.Errorf("名称或别名已存在 · %s", key)
			}
			seen[k] = i
		}
		if len(v.Targets) == 0 {
			return nil, errors.New("请至少添加一个启动目标")
		}
		for j := range v.Targets {
			t := &v.Targets[j]
			t.Path = strings.Trim(strings.TrimSpace(t.Path), "\"")
			t.Dir = strings.Trim(strings.TrimSpace(t.Dir), "\"")
			if err := t.Validate(); err != nil {
				return nil, fmt.Errorf("%s · %d · %w", v.Name, j+1, err)
			}
			if v.Folder && (t.Web() || len(v.Targets) != 1 || t.Args != "" || t.Dir != "") {
				return nil, errors.New("目录收藏仅支持一个目录路径")
			}
		}
	}
	return out, nil
}
func (lib Library) Lookup(q string) (Shortcut, bool) {
	q = strings.TrimSpace(q)
	if q != "" {
		for _, v := range lib {
			if strings.EqualFold(q, v.Name) || strings.EqualFold(q, v.Alias) {
				return v, true
			}
		}
	}
	return Shortcut{}, false
}
func (s *Store) Library() (Library, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, err := os.ReadFile(filepath.Join(s.dir, "launch.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lib Library
	if err := json.Unmarshal(raw, &lib); err != nil {
		return nil, err
	}
	return lib.Normalize()
}
func (s *Store) SaveLibrary(lib Library) error {
	clean, err := lib.Normalize()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeAtomicJSON(filepath.Join(s.dir, "launch.json"), clean)
}
