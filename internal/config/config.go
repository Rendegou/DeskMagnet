package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// ThemeMode controls the app appearance.
type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

// HotkeyScope controls where the toggle hotkey is active.
type HotkeyScope string

const (
	ScopeDesktopOnly HotkeyScope = "desktop_only"
	ScopeGlobal      HotkeyScope = "global"
)

// IconStyle controls how desktop shortcut icons are presented.
type IconStyle string

const (
	IconStyleMagnet IconStyle = "magnet"
	IconStyleNative IconStyle = "native"
)

// DesktopTag represents a user-customizable desktop group pill in the top tag bar.
type DesktopTag struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	ColorKey string    `json:"colorKey"`
	Color    string    `json:"color"`
	Dark     string    `json:"dark"`
	Rule     SmartRule `json:"rule,omitzero"`
	Builtin  bool      `json:"builtin,omitempty"`
}

// DefaultDesktopTags returns DeskMagnet's 4 built-in desktop group tags.
func DefaultDesktopTags() []DesktopTag {
	return []DesktopTag{
		{ID: "dev", Name: "开发", ColorKey: "blue", Color: "#3B82F6", Dark: "#2563EB", Builtin: true},
		{ID: "ai", Name: "AI", ColorKey: "violet", Color: "#8B5CF6", Dark: "#7C3AED", Builtin: true},
		{ID: "daily", Name: "日常", ColorKey: "emerald", Color: "#10B981", Dark: "#059669", Builtin: true},
		{ID: "game", Name: "游戏", ColorKey: "amber", Color: "#F59E0B", Dark: "#D97706", Builtin: true},
	}
}

// Settings stores all user-configurable DeskMagnet preferences.
// Everything is persisted under %AppData%\DeskMagnet\settings.json so the user's
// real Windows Desktop directory is never modified.
type Settings struct {
	DisableHistory       bool         `json:"disableHistory"`
	Language             string       `json:"language"`
	AutoCheck            bool         `json:"autoCheck"`
	Hotkey               string       `json:"hotkey"`
	HotkeyScope          HotkeyScope  `json:"hotkeyScope"`
	DisableInGames       bool         `json:"disableInGames"`
	AutoStart            bool         `json:"autoStart"`
	Theme                ThemeMode    `json:"theme"`
	IconStyle            IconStyle    `json:"iconStyle"`
	HideDesktopIcons     bool         `json:"hideDesktopIcons"`
	CloseOnLaunch        bool         `json:"closeOnLaunch"`
	CloseOnBlur          bool         `json:"closeOnBlur"`
	IncludePublicDesktop bool         `json:"includePublicDesktop"`
	RailExpanded         bool         `json:"railExpanded"`
	IdleSuspend          bool         `json:"idleSuspend"`
	IndexedDrives        []string     `json:"indexedDrives"`
	IndexSkipNoise       bool         `json:"indexSkipNoise"`
	DesktopTags          []DesktopTag `json:"desktopTags,omitempty"`
}

// DefaultSettings returns clean, non-invasive defaults.
func DefaultSettings() Settings {
	return Settings{
		Language: "zh", AutoCheck: true,
		Hotkey:               "Alt+Space",
		HotkeyScope:          ScopeDesktopOnly,
		DisableInGames:       true,
		AutoStart:            false,
		Theme:                ThemeSystem,
		IconStyle:            IconStyleMagnet,
		HideDesktopIcons:     false,
		CloseOnLaunch:        true,
		CloseOnBlur:          true,
		IncludePublicDesktop: true,
		RailExpanded:         false,
		IdleSuspend:          true,
		IndexedDrives:        []string{},
		IndexSkipNoise:       true,
		DesktopTags:          DefaultDesktopTags(),
	}
}

// Meta holds non-destructive overlay metadata (pins, custom categories, launch frecency,
// first-seen timestamps) completely outside the user's Desktop folder.
type Meta struct {
	PinnedIDs         []string          `json:"pinnedIds"`
	CategoryOverrides map[string]string `json:"categoryOverrides"`
	FolderColors      map[string]string `json:"folderColors"`
	FolderBadges      map[string]string `json:"folderBadges"`
	LaunchCounts      map[string]int    `json:"launchCounts"`
	LastLaunched      map[string]int64  `json:"lastLaunched"`
	FirstSeen         map[string]int64  `json:"firstSeen"`
	Initialized       bool              `json:"initialized"`
}

func defaultMeta() Meta {
	return Meta{
		PinnedIDs:         []string{},
		CategoryOverrides: map[string]string{},
		FolderColors:      map[string]string{},
		FolderBadges:      map[string]string{},
		LaunchCounts:      map[string]int{},
		LastLaunched:      map[string]int64{},
		FirstSeen:         map[string]int64{},
	}
}

// Store manages thread-safe atomic persistence for Settings and Meta.
type Store struct {
	mu           sync.RWMutex
	dir          string
	settingsPath string
	metaPath     string
	settings     Settings
	meta         Meta
}

// Open initializes the config store inside dir (typically mygo.App.Path(mygo.PathUserData)).
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:          dir,
		settingsPath: filepath.Join(dir, "settings.json"),
		metaPath:     filepath.Join(dir, "meta.json"),
		settings:     DefaultSettings(),
		meta:         defaultMeta(),
	}
	_ = s.load()
	return s, nil
}

func (s *Store) load() error {
	if data, err := os.ReadFile(s.settingsPath); err == nil {
		cfg := DefaultSettings()
		if json.Unmarshal(data, &cfg) == nil {
			s.settings = normalizeSettings(cfg)
		}
	}
	if data, err := os.ReadFile(s.metaPath); err == nil {
		m := defaultMeta()
		if json.Unmarshal(data, &m) == nil {
			if m.PinnedIDs == nil {
				m.PinnedIDs = []string{}
			}
			if m.CategoryOverrides == nil {
				m.CategoryOverrides = map[string]string{}
			}
			if m.FolderColors == nil {
				m.FolderColors = map[string]string{}
			}
			if m.FolderBadges == nil {
				m.FolderBadges = map[string]string{}
			}
			if m.LaunchCounts == nil {
				m.LaunchCounts = map[string]int{}
			}
			if m.LastLaunched == nil {
				m.LastLaunched = map[string]int64{}
			}
			if m.FirstSeen == nil {
				m.FirstSeen = map[string]int64{}
			}
			s.meta = m
		}
	}
	return nil
}

func normalizeSettings(cfg Settings) Settings {
	if cfg.Language != "en" {
		cfg.Language = "zh"
	}
	if cfg.Hotkey == "" {
		cfg.Hotkey = "Alt+Space"
	}
	switch cfg.HotkeyScope {
	case ScopeDesktopOnly, ScopeGlobal:
	default:
		cfg.HotkeyScope = ScopeDesktopOnly
	}
	switch cfg.Theme {
	case ThemeSystem, ThemeLight, ThemeDark:
	default:
		cfg.Theme = ThemeSystem
	}
	switch cfg.IconStyle {
	case IconStyleMagnet, IconStyleNative:
	default:
		cfg.IconStyle = IconStyleMagnet
	}
	if cfg.IndexedDrives == nil {
		cfg.IndexedDrives = []string{}
	} else {
		// Normalize drive letters to unique uppercase single letters (e.g. "C", "D")
		seen := make(map[string]bool, len(cfg.IndexedDrives))
		clean := make([]string, 0, len(cfg.IndexedDrives))
		for _, raw := range cfg.IndexedDrives {
			if len(raw) == 0 {
				continue
			}
			ch := raw[0]
			if ch >= 'a' && ch <= 'z' {
				ch -= 'a' - 'A'
			}
			if ch >= 'A' && ch <= 'Z' {
				s := string(ch)
				if !seen[s] {
					seen[s] = true
					clean = append(clean, s)
				}
			}
		}
		slices.Sort(clean)
		cfg.IndexedDrives = clean
	}
	if len(cfg.DesktopTags) == 0 {
		cfg.DesktopTags = DefaultDesktopTags()
	} else {
		seenTag := make(map[string]bool, len(cfg.DesktopTags))
		cleanTags := make([]DesktopTag, 0, len(cfg.DesktopTags))
		for _, t := range cfg.DesktopTags {
			if t.ID == "" || t.Name == "" || seenTag[t.ID] {
				continue
			}
			seenTag[t.ID] = true
			if t.Color == "" {
				t.Color = "#3B82F6"
			}
			if t.Dark == "" {
				t.Dark = t.Color
			}
			cleanTags = append(cleanTags, t)
		}
		if len(cleanTags) == 0 {
			cleanTags = DefaultDesktopTags()
		}
		cfg.DesktopTags = cleanTags
	}
	return cfg
}

// Settings returns a snapshot of current user settings.
func (s *Store) Settings() Settings {
	s.mu.RLock()
	cfg := s.settings
	cfg.IndexedDrives = slices.Clone(cfg.IndexedDrives)
	cfg.DesktopTags = slices.Clone(cfg.DesktopTags)
	s.mu.RUnlock()
	return cfg
}

// SaveSettings updates and atomically persists Settings.
func (s *Store) SaveSettings(next Settings) error {
	next = normalizeSettings(next)
	s.mu.Lock()
	err := writeAtomicJSON(s.settingsPath, next)
	if err == nil {
		s.settings = next
	}
	s.mu.Unlock()
	return err
}

// Meta returns a defensive copy of current metadata.
func (s *Store) Meta() Meta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := Meta{
		PinnedIDs:         slices.Clone(s.meta.PinnedIDs),
		CategoryOverrides: make(map[string]string, len(s.meta.CategoryOverrides)),
		FolderColors:      make(map[string]string, len(s.meta.FolderColors)),
		FolderBadges:      make(map[string]string, len(s.meta.FolderBadges)),
		LaunchCounts:      make(map[string]int, len(s.meta.LaunchCounts)),
		LastLaunched:      make(map[string]int64, len(s.meta.LastLaunched)),
		FirstSeen:         make(map[string]int64, len(s.meta.FirstSeen)),
		Initialized:       s.meta.Initialized,
	}
	for k, v := range s.meta.CategoryOverrides {
		cp.CategoryOverrides[k] = v
	}
	for k, v := range s.meta.FolderColors {
		cp.FolderColors[k] = v
	}
	for k, v := range s.meta.FolderBadges {
		cp.FolderBadges[k] = v
	}
	for k, v := range s.meta.LaunchCounts {
		cp.LaunchCounts[k] = v
	}
	for k, v := range s.meta.LastLaunched {
		cp.LastLaunched[k] = v
	}
	for k, v := range s.meta.FirstSeen {
		cp.FirstSeen[k] = v
	}
	return cp
}

// RecordLaunch increments frecency stats for an item or folder.
func (s *Store) RecordLaunch(id string) error {
	s.mu.Lock()
	if s.settings.DisableHistory {
		s.mu.Unlock()
		return nil
	}
	s.meta.LaunchCounts[id]++
	s.meta.LastLaunched[id] = time.Now().Unix()
	err := writeAtomicJSON(s.metaPath, s.meta)
	s.mu.Unlock()
	return err
}

// TogglePin pins or unpins an item/folder ID and returns the new pinned state.
func (s *Store) TogglePin(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.Index(s.meta.PinnedIDs, id)
	var pinned bool
	if idx >= 0 {
		s.meta.PinnedIDs = slices.Delete(s.meta.PinnedIDs, idx, idx+1)
		pinned = false
	} else {
		s.meta.PinnedIDs = append(s.meta.PinnedIDs, id)
		pinned = true
	}
	return pinned, writeAtomicJSON(s.metaPath, s.meta)
}

// SetCategory overrides the category of a desktop item (empty resets to auto).
func (s *Store) SetCategory(id, cat string) error {
	_, err := s.ApplyCategories(Categories{id: cat}, nil)
	return err
}

// SetFolderColor assigns a custom color palette key to a desktop folder.
func (s *Store) SetFolderColor(id, color string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if color == "" {
		delete(s.meta.FolderColors, id)
	} else {
		s.meta.FolderColors[id] = color
	}
	return writeAtomicJSON(s.metaPath, s.meta)
}

// SetFolderStyle updates a folder's custom badge (Emoji or 1-2 char label) and/or color.
// Passing "__reset__" clears both custom overrides back to smart defaults.
func (s *Store) SetFolderStyle(id, badge, color string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if badge == "__reset__" && color == "__reset__" {
		delete(s.meta.FolderBadges, id)
		delete(s.meta.FolderColors, id)
		return writeAtomicJSON(s.metaPath, s.meta)
	}
	if badge == "" {
		delete(s.meta.FolderBadges, id)
	} else if badge != "__keep__" {
		s.meta.FolderBadges[id] = badge
	}
	if color == "" {
		delete(s.meta.FolderColors, id)
	} else if color != "__keep__" {
		s.meta.FolderColors[id] = color
	}
	return writeAtomicJSON(s.metaPath, s.meta)
}

// SyncFirstSeen records discovery timestamps for newly added desktop entries.
// On the very first scan, all existing items are baselined so they aren't flagged as "new".
// Subsequent newly added items remain flagged for the Plan B Inbox until dismissed or organized.
func (s *Store) SyncFirstSeen(ids []string) (newlyAdded map[string]bool) {
	newlyAdded = map[string]bool{}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Unix()
	changed := false
	baseline := !s.meta.Initialized

	for _, id := range ids {
		if _, exists := s.meta.FirstSeen[id]; !exists {
			if baseline {
				s.meta.FirstSeen[id] = 0
			} else {
				s.meta.FirstSeen[id] = now
				newlyAdded[id] = true
			}
			changed = true
		} else if s.meta.FirstSeen[id] > 0 {
			newlyAdded[id] = true
		}
	}
	if !s.meta.Initialized {
		s.meta.Initialized = true
		changed = true
	}
	if changed {
		_ = writeAtomicJSON(s.metaPath, s.meta)
	}
	return newlyAdded
}

// DismissNew marks specific newly added IDs (or all new IDs when ids is empty) as reviewed.
func (s *Store) DismissNew(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	changed := false
	if len(ids) == 0 {
		for k, ts := range s.meta.FirstSeen {
			if ts > 0 {
				s.meta.FirstSeen[k] = 0
				changed = true
			}
		}
	} else {
		for _, id := range ids {
			if s.meta.FirstSeen[id] > 0 {
				s.meta.FirstSeen[id] = 0
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	return writeAtomicJSON(s.metaPath, s.meta)
}

// OrganizeItem applies a category + optional pin and clears its "new" Inbox status in one atomic write.
func (s *Store) OrganizeItem(id, category string, pin bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if category != "" {
		if category == "auto" {
			delete(s.meta.CategoryOverrides, id)
		} else {
			s.meta.CategoryOverrides[id] = category
		}
	}
	idx := slices.Index(s.meta.PinnedIDs, id)
	if pin && idx < 0 {
		s.meta.PinnedIDs = append(s.meta.PinnedIDs, id)
	} else if !pin && idx >= 0 {
		s.meta.PinnedIDs = slices.Delete(s.meta.PinnedIDs, idx, idx+1)
	}
	if _, ok := s.meta.FirstSeen[id]; ok {
		s.meta.FirstSeen[id] = 0
	}
	return writeAtomicJSON(s.metaPath, s.meta)
}

// RenameIDs migrates all metadata keys after a filesystem rename so pins,
// custom stickers/colors, categories, frecency and first-seen state follow the
// item to its new path-derived stable ID.
func (s *Store) RenameIDs(mapping map[string]string) error {
	if len(mapping) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	seenPinned := make(map[string]bool, len(s.meta.PinnedIDs))
	pinned := make([]string, 0, len(s.meta.PinnedIDs))
	for _, id := range s.meta.PinnedIDs {
		if next, ok := mapping[id]; ok {
			id = next
		}
		if !seenPinned[id] {
			seenPinned[id] = true
			pinned = append(pinned, id)
		}
	}
	s.meta.PinnedIDs = pinned

	remapStrings := func(in map[string]string) map[string]string {
		out := make(map[string]string, len(in))
		for k, v := range in {
			if next, ok := mapping[k]; ok {
				k = next
			}
			out[k] = v
		}
		return out
	}
	remapInts := func(in map[string]int) map[string]int {
		out := make(map[string]int, len(in))
		for k, v := range in {
			if next, ok := mapping[k]; ok {
				k = next
			}
			out[k] = v
		}
		return out
	}
	remapInt64s := func(in map[string]int64) map[string]int64 {
		out := make(map[string]int64, len(in))
		for k, v := range in {
			if next, ok := mapping[k]; ok {
				k = next
			}
			out[k] = v
		}
		return out
	}
	s.meta.CategoryOverrides = remapStrings(s.meta.CategoryOverrides)
	s.meta.FolderColors = remapStrings(s.meta.FolderColors)
	s.meta.FolderBadges = remapStrings(s.meta.FolderBadges)
	s.meta.LaunchCounts = remapInts(s.meta.LaunchCounts)
	s.meta.LastLaunched = remapInt64s(s.meta.LastLaunched)
	s.meta.FirstSeen = remapInt64s(s.meta.FirstSeen)
	return writeAtomicJSON(s.metaPath, s.meta)
}

func writeAtomicJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) ClearHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.meta
	m.LaunchCounts = map[string]int{}
	m.LastLaunched = map[string]int64{}
	if e := writeAtomicJSON(s.metaPath, m); e != nil {
		return e
	}
	s.meta = m
	return nil
}
