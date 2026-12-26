package desktop

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"deskmagnet/internal/appidentity"
	"deskmagnet/internal/config"
)

// ItemKind identifies whether an entry is an app shortcut, document/file, or folder.
type ItemKind string

const (
	KindApp    ItemKind = "app"
	KindFile   ItemKind = "file"
	KindFolder ItemKind = "folder"
)

// DesktopItem represents a single real shortcut, file, or folder on the user's Desktop
// (or inside one of the Desktop's folders).
type DesktopItem struct {
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	RawName       string                `json:"rawName"`
	Path          string                `json:"path"`
	Kind          ItemKind              `json:"kind"`
	Ext           string                `json:"ext"`
	Category      string                `json:"category"` // dev | ai | daily | game | file | folder
	TargetPath    string                `json:"targetPath,omitempty"`
	Description   string                `json:"description,omitempty"`
	Tilt          float64               `json:"tilt"`
	IconURL       string                `json:"iconUrl"`
	BadgeColor    string                `json:"badgeColor"`
	FolderColor   string                `json:"folderColor,omitempty"`
	FolderDark    string                `json:"folderDark,omitempty"`
	FolderStamp   string                `json:"folderStamp,omitempty"`
	FolderBadge   string                `json:"folderBadge,omitempty"`
	ItemCount     int                   `json:"itemCount,omitempty"`
	Pinned        bool                  `json:"pinned"`
	LaunchCount   int                   `json:"launchCount"`
	LastLaunched  int64                 `json:"lastLaunched"`
	ModTime       int64                 `json:"modTime"`
	Size          int64                 `json:"size"`
	IsPublic      bool                  `json:"isPublic"`
	IsNew         bool                  `json:"isNew"`
	ParentFolder  string                `json:"parentFolder,omitempty"`
	ParentColor   string                `json:"parentColor,omitempty"`
	ParentID      string                `json:"parentId,omitempty"`
	UseNativeIcon bool                  `json:"useNativeIcon"`
	App           *appidentity.Identity `json:"app,omitempty"`
}

// FolderEntry represents a top-level folder on the user's Desktop.
type FolderEntry struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Path         string        `json:"path"`
	Color        string        `json:"color"`
	DarkColor    string        `json:"darkColor"`
	Stamp        string        `json:"stamp"`
	Badge        string        `json:"badge"`
	CustomBadge  string        `json:"customBadge,omitempty"`
	ColorKey     string        `json:"colorKey"`
	ItemCount    int           `json:"itemCount"`
	Pinned       bool          `json:"pinned"`
	LaunchCount  int           `json:"launchCount"`
	LastLaunched int64         `json:"lastLaunched"`
	ModTime      int64         `json:"modTime"`
	IsNew        bool          `json:"isNew"`
	Files        []DesktopItem `json:"files"`
}

// Snapshot is the complete immutable desktop index served to the frontend and search engine.
type Snapshot struct {
	DesktopPath string        `json:"desktopPath"`
	Items       []DesktopItem `json:"items"`   // top-level apps & files on Desktop
	Folders     []FolderEntry `json:"folders"` // top-level folders on Desktop
	TotalCount  int           `json:"totalCount"`
	UpdatedAt   int64         `json:"updatedAt"`
}

// FolderPalette pairs a matte primary color with its recessed folder tab color.
type FolderPalette struct {
	Key   string
	Color string
	Dark  string
	Stamp string
}

var folderPalettes = []FolderPalette{
	{Key: "coral", Color: "#EF6461", Dark: "#C84340", Stamp: "star"},
	{Key: "terracotta", Color: "#E07A5F", Dark: "#BA5A41", Stamp: "spark"},
	{Key: "amber", Color: "#F59E0B", Dark: "#D97706", Stamp: "hex"},
	{Key: "sage", Color: "#52B788", Dark: "#3B946B", Stamp: "book"},
	{Key: "emerald", Color: "#10B981", Dark: "#059669", Stamp: "code"},
	{Key: "sky", Color: "#0EA5E9", Dark: "#0284C7", Stamp: "layers"},
	{Key: "blue", Color: "#3B82F6", Dark: "#2563EB", Stamp: "doc"},
	{Key: "indigo", Color: "#6366F1", Dark: "#4F46E5", Stamp: "hex"},
	{Key: "violet", Color: "#8B5CF6", Dark: "#7C3AED", Stamp: "book"},
	{Key: "rose", Color: "#EC4899", Dark: "#DB2777", Stamp: "spark"},
	{Key: "sand", Color: "#C2A878", Dark: "#9E8457", Stamp: "clip"},
	{Key: "slate", Color: "#64748B", Dark: "#475569", Stamp: "clip"},
}

// StableID computes a short deterministic ID for any desktop path.
func StableID(path string) string {
	norm := strings.ToLower(filepath.Clean(path))
	sum := sha1.Sum([]byte(norm))
	return hex.EncodeToString(sum[:8])
}

func deterministicTilt(id string) float64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	v := h.Sum32()
	// Range: -2.6 to +2.6 deg, avoiding flat 0 for tactile fridge-magnet charm
	mag := 1.2 + float64(v%15)*0.1 // 1.2 .. 2.6
	if (v>>8)&1 == 0 {
		return -mag
	}
	return mag
}

func paletteForFolder(name, overrideKey string) FolderPalette {
	if overrideKey != "" {
		for _, p := range folderPalettes {
			if p.Key == overrideKey || strings.EqualFold(p.Color, overrideKey) {
				return p
			}
		}
		if dark, ok := darkenHexColor(overrideKey, 0.78); ok {
			hexUpper := strings.ToUpper(strings.TrimSpace(overrideKey))
			return FolderPalette{
				Key:   hexUpper,
				Color: hexUpper,
				Dark:  dark,
				Stamp: "star",
			}
		}
	}
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "重要") || strings.Contains(lower, "important") || strings.Contains(lower, "紧急"):
		return folderPalettes[0] // coral
	case strings.Contains(lower, "简历") || strings.Contains(lower, "八股") || strings.Contains(lower, "文档") || strings.Contains(lower, "resume") || strings.Contains(lower, "投递"):
		return folderPalettes[6] // blue
	case strings.Contains(lower, "毕业") || strings.Contains(lower, "区块链") || strings.Contains(lower, "项目") || strings.Contains(lower, "project"):
		return folderPalettes[2] // amber
	case strings.Contains(lower, "代码") || strings.Contains(lower, "配置") || strings.Contains(lower, "code") || strings.Contains(lower, "config") || strings.Contains(lower, "dev"):
		return folderPalettes[4] // emerald
	case strings.Contains(lower, "垃圾") || strings.Contains(lower, "临时") || strings.Contains(lower, "junk") || strings.Contains(lower, "temp") || strings.Contains(lower, "不常用"):
		return folderPalettes[11] // slate
	case strings.Contains(lower, "study") || strings.Contains(lower, "学习") || strings.Contains(lower, "资料") || strings.Contains(lower, "作业") || strings.Contains(lower, "笔记"):
		return folderPalettes[8] // violet
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(lower))
	return folderPalettes[int(h.Sum32())%len(folderPalettes)]
}

func darkenHexColor(raw string, factor float64) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return "", false
	}
	var r, g, b int
	if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return "", false
	}
	dr := max(0, min(255, int(float64(r)*factor)))
	dg := max(0, min(255, int(float64(g)*factor)))
	db := max(0, min(255, int(float64(b)*factor)))
	return fmt.Sprintf("#%02X%02X%02X", dr, dg, db), true
}

var iconBaseURL string

// SetIconBaseURL sets the loopback HTTP/1.1 base URL for parallel WebView2 icon loading.
func SetIconBaseURL(u string) {
	iconBaseURL = u
}

// IconEndpoint returns the fastest available URL for an item icon.
func IconEndpoint(id string, modTime int64) string {
	if iconBaseURL != "" {
		return fmt.Sprintf("%s/item?id=%s&v=%d", iconBaseURL, id, modTime)
	}
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("http://icon.localhost/item?id=%s&v=%d", id, modTime)
	}
	return fmt.Sprintf("icon://localhost/item?id=%s&v=%d", id, modTime)
}

// Scan reads the user's real Desktop (and optionally Public Desktop) concurrently
// without modifying any files on disk.
func Scan(store *config.Store, includePublic bool) (Snapshot, map[string]string, error) {
	return ScanChanges(store, includePublic, Snapshot{}, nil)
}
func ScanChanges(store *config.Store, includePublic bool, prev Snapshot, paths []string) (Snapshot, map[string]string, error) {
	userDesktop, err := UserDesktopDir()
	if err != nil {
		return Snapshot{}, nil, err
	}

	meta := store.Meta()
	pinnedSet := make(map[string]bool, len(meta.PinnedIDs))
	for _, id := range meta.PinnedIDs {
		pinnedSet[id] = true
	}

	type rawEntry struct {
		entry    os.DirEntry
		dir      string
		isPublic bool
	}

	var raws []rawEntry
	seenName := map[string]bool{}

	collectDir := func(dir string, isPublic bool) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			if shouldIgnoreEntry(name) {
				continue
			}
			key := strings.ToLower(name)
			if seenName[key] {
				continue
			}
			seenName[key] = true
			raws = append(raws, rawEntry{entry: e, dir: dir, isPublic: isPublic})
		}
	}

	collectDir(userDesktop, false)
	if includePublic {
		pub := PublicDesktopDir()
		if pub != "" && !strings.EqualFold(filepath.Clean(pub), filepath.Clean(userDesktop)) {
			collectDir(pub, true)
		}
	}

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		items    = make([]DesktopItem, 0, len(raws))
		folders  = make([]FolderEntry, 0, 16)
		idToPath = make(map[string]string, len(raws)*2)
		allIDs   = make([]string, 0, len(raws))
	)

	// Worker semaphore for bounded concurrent I/O
	sem := make(chan struct{}, max(4, runtime.NumCPU()))

	// Re-enumerate top-level names for deletions and public desktop shadowing.
	// Expensive shortcut resolution and child scans run only for affected roots.
	oldFiles := map[string]DesktopItem{}
	oldFolders := map[string]FolderEntry{}
	if len(paths) > 0 && prev.DesktopPath == userDesktop {
		for _, it := range prev.Items {
			oldFiles[it.Path] = it
		}
		for _, f := range prev.Folders {
			oldFolders[f.Path] = f
		}
		for _, p := range paths {
			for name := range oldFiles {
				if strings.EqualFold(name, p) {
					delete(oldFiles, name)
				}
			}
			for name := range oldFolders {
				if strings.EqualFold(name, p) {
					delete(oldFolders, name)
				}
			}
		}
	}
	var work []rawEntry
	for _, r := range raws {
		p := filepath.Join(r.dir, r.entry.Name())
		if it, ok := oldFiles[p]; ok && !r.entry.IsDir() {
			items = append(items, it)
			allIDs = append(allIDs, it.ID)
			idToPath[it.ID] = p
			continue
		}
		if f, ok := oldFolders[p]; ok && r.entry.IsDir() {
			folders = append(folders, f)
			allIDs = append(allIDs, f.ID)
			idToPath[f.ID] = p
			for _, it := range f.Files {
				idToPath[it.ID] = it.Path
			}
			continue
		}
		work = append(work, r)
	}
	for _, r := range work {
		wg.Add(1)
		sem <- struct{}{}
		go func(r rawEntry) {
			defer wg.Done()
			defer func() { <-sem }()

			fullPath := filepath.Join(r.dir, r.entry.Name())
			info, err := r.entry.Info()
			if err != nil {
				return
			}
			id := StableID(fullPath)
			modUnix := info.ModTime().Unix()

			if info.IsDir() {
				pal := paletteForFolder(r.entry.Name(), meta.FolderColors[id])
				customBadge := meta.FolderBadges[id]
				badge := customBadge
				if badge == "" {
					badge = defaultFolderBadge(r.entry.Name())
				}
				childFiles, childPaths := scanFolderChildren(fullPath, id, r.entry.Name(), pal.Color, meta, pinnedSet)

				fe := FolderEntry{
					ID:           id,
					Name:         r.entry.Name(),
					Path:         fullPath,
					Color:        pal.Color,
					DarkColor:    pal.Dark,
					Stamp:        pal.Stamp,
					Badge:        badge,
					CustomBadge:  customBadge,
					ColorKey:     pal.Key,
					ItemCount:    len(childFiles),
					Pinned:       pinnedSet[id],
					LaunchCount:  meta.LaunchCounts[id],
					LastLaunched: meta.LastLaunched[id],
					ModTime:      modUnix,
					Files:        childFiles,
				}
				mu.Lock()
				folders = append(folders, fe)
				allIDs = append(allIDs, id)
				idToPath[id] = fullPath
				for cid, cp := range childPaths {
					idToPath[cid] = cp
				}
				mu.Unlock()
				return
			}

			item := buildDesktopItem(fullPath, r.entry.Name(), info, r.isPublic, meta, pinnedSet)
			mu.Lock()
			items = append(items, item)
			allIDs = append(allIDs, id)
			idToPath[id] = fullPath
			mu.Unlock()
		}(r)
	}
	wg.Wait()

	newlyAdded := store.SyncFirstSeen(allIDs)
	for i := range items {
		if newlyAdded[items[i].ID] {
			items[i].IsNew = true
		}
	}
	for i := range folders {
		if newlyAdded[folders[i].ID] {
			folders[i].IsNew = true
		}
	}

	sortItems(items)
	sortFolders(folders)

	snap := Snapshot{
		DesktopPath: userDesktop,
		Items:       items,
		Folders:     folders,
		TotalCount:  len(items) + len(folders),
	}
	return snap, idToPath, nil
}

func scanFolderChildren(folderPath, folderID, folderName, folderColor string, meta config.Meta, pinnedSet map[string]bool) ([]DesktopItem, map[string]string) {
	entries, err := os.ReadDir(folderPath)
	if err != nil {
		return nil, nil
	}
	children := make([]DesktopItem, 0, len(entries))
	paths := make(map[string]string, len(entries))

	for _, e := range entries {
		name := e.Name()
		if shouldIgnoreEntry(name) {
			continue
		}
		fullPath := filepath.Join(folderPath, name)
		info, err := e.Info()
		if err != nil {
			continue
		}
		id := StableID(fullPath)
		paths[id] = fullPath

		if info.IsDir() {
			pal := paletteForFolder(name, meta.FolderColors[id])
			badge := meta.FolderBadges[id]
			if badge == "" {
				badge = defaultFolderBadge(name)
			}
			children = append(children, DesktopItem{
				ID:           id,
				Name:         name,
				RawName:      name,
				Path:         fullPath,
				Kind:         KindFolder,
				Ext:          "DIR",
				Category:     "folder",
				Tilt:         deterministicTilt(id),
				IconURL:      IconEndpoint(id, info.ModTime().Unix()),
				BadgeColor:   pal.Color,
				FolderColor:  pal.Color,
				FolderDark:   pal.Dark,
				FolderStamp:  pal.Stamp,
				FolderBadge:  badge,
				Pinned:       pinnedSet[id],
				LaunchCount:  meta.LaunchCounts[id],
				LastLaunched: meta.LastLaunched[id],
				ModTime:      info.ModTime().Unix(),
				ParentFolder: folderName,
				ParentColor:  folderColor,
				ParentID:     folderID,
			})
			continue
		}

		item := buildDesktopItem(fullPath, name, info, false, meta, pinnedSet)
		item.ParentFolder = folderName
		item.ParentColor = folderColor
		item.ParentID = folderID
		children = append(children, item)
	}

	sortItems(children)
	return children, paths
}

func buildDesktopItem(fullPath, rawName string, info os.FileInfo, isPublic bool, meta config.Meta, pinnedSet map[string]bool) DesktopItem {
	id := StableID(fullPath)
	extRaw := strings.ToLower(filepath.Ext(rawName))
	extClean := strings.ToUpper(strings.TrimPrefix(extRaw, "."))
	if runes := []rune(extClean); len(runes) > 4 {
		extClean = string(runes[:4])
	}

	isShortcut := extRaw == ".lnk" || extRaw == ".url"
	isExec := extRaw == ".exe" || extRaw == ".bat" || extRaw == ".cmd" || extRaw == ".msi" || extRaw == ".appref-ms"

	displayName := rawName
	if isShortcut || extRaw == ".appref-ms" {
		displayName = strings.TrimSuffix(rawName, filepath.Ext(rawName))
	}

	var sc ShortcutInfo
	if isShortcut {
		sc = ParseShortcut(fullPath)
	}

	kind := KindFile
	useNativeIcon := false
	if isShortcut || isExec {
		kind = KindApp
		useNativeIcon = true
	}

	category := meta.CategoryOverrides[id]
	if category == "" {
		category = autoCategorize(displayName, rawName, extRaw, sc, kind)
	}

	var appIdentity *appidentity.Identity
	if kind == KindApp {
		switch {
		case extRaw == ".lnk":
			target := strings.TrimSpace(sc.TargetPath)
			// Only resolve plain relative paths (old-style shortcuts). Shell/URI
			// targets such as `shell:AppsFolder\...` or `ms-settings:` must not be
			// joined onto the shortcut directory.
			if target != "" && !filepath.IsAbs(target) && !strings.Contains(target, ":") {
				target = filepath.Join(filepath.Dir(fullPath), target)
			}
			appIdentity = appidentity.ReferenceIdentity(target, sc.IconLocation)
		case extRaw == ".exe" || extRaw == ".com" || extRaw == ".msi":
			appIdentity = appidentity.ForExecutable(fullPath)
		}
	}

	return DesktopItem{
		ID:            id,
		Name:          displayName,
		RawName:       rawName,
		Path:          fullPath,
		Kind:          kind,
		Ext:           extClean,
		Category:      category,
		TargetPath:    firstNonEmpty(sc.TargetPath, sc.URL),
		Description:   sc.Description,
		Tilt:          deterministicTilt(id),
		IconURL:       IconEndpoint(id, info.ModTime().Unix()),
		BadgeColor:    badgeColorForExt(extRaw),
		Pinned:        pinnedSet[id],
		LaunchCount:   meta.LaunchCounts[id],
		LastLaunched:  meta.LastLaunched[id],
		ModTime:       info.ModTime().Unix(),
		Size:          info.Size(),
		IsPublic:      isPublic,
		UseNativeIcon: useNativeIcon,
		App:           appIdentity,
	}
}

func autoCategorize(displayName, rawName, ext string, sc ShortcutInfo, kind ItemKind) string {
	if kind == KindFile {
		return "file"
	}
	hay := strings.ToLower(displayName + " " + rawName + " " + sc.TargetPath + " " + sc.URL)

	// AI tools
	aiKeys := []string{
		"antigravity", "kimi", "deepseek", "qoder", "cursor", "claude", "chatgpt",
		"openai", "copilot", "windsurf", "trae", "zcode", "mimo", "reasonix",
		"ollama", "lm studio", "doubao", "豆包", "通义", "元宝", "cherry studio",
	}
	for _, k := range aiKeys {
		if strings.Contains(hay, k) {
			return "ai"
		}
	}

	// Games & Gaming tools
	gameKeys := []string{
		"steam", "steam://", "pubg", "hades", "isaac", "slay the spire", "ubisoft",
		"epic games", "wegame", "battlenet", "riot", "valorant", "genshin", "原神",
		"雷电", "手游助手", "雷神加速器", "uu加速", "空之轨迹", "minecraft", "cyberpunk",
		"dota", "lol", "cs2", "apex", "game", "游戏", "模拟器", "加速器",
	}
	for _, k := range gameKeys {
		if strings.Contains(hay, k) {
			return "game"
		}
	}

	// Dev tools
	devKeys := []string{
		"visual studio", "vscode", "code.exe", "intellij", "idea", "pycharm",
		"goland", "webstorm", "clion", "datagrip", "rider", "jetbrains",
		"tabby", "terminal", "powershell", "git", "github", "docker", "postman",
		"apifox", "navicat", "dbeaver", "redis", "mysql", "unity", "unreal",
		"blender", "android studio", "xcode", "vmware", "virtualbox", "wireshark",
		"xshell", "finalshell", "mobaxterm", "sublime", "notepad++", "cmake",
		"python", "node", "golang", "rust", "jdk", "dev", "sdk", "ide",
	}
	for _, k := range devKeys {
		if strings.Contains(hay, k) {
			return "dev"
		}
	}

	return "daily"
}

func badgeColorForExt(ext string) string {
	switch ext {
	case ".pdf":
		return "#EF4444"
	case ".doc", ".docx", ".rtf":
		return "#2563EB"
	case ".xls", ".xlsx", ".csv":
		return "#10B981"
	case ".ppt", ".pptx":
		return "#EA580C"
	case ".md", ".markdown":
		return "#0EA5E9"
	case ".json", ".toml", ".ini", ".xml":
		return "#10B981"
	case ".yml", ".yaml":
		return "#EC4899"
	case ".go", ".ts", ".tsx", ".js", ".py", ".rs", ".java", ".cpp", ".c", ".html", ".css":
		return "#06B6D4"
	case ".zip", ".rar", ".7z", ".tar", ".gz":
		return "#F59E0B"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".ico", ".bmp":
		return "#8B5CF6"
	case ".mp4", ".mkv", ".mov", ".avi", ".webm":
		return "#6366F1"
	case ".mp3", ".flac", ".wav", ".aac", ".ogg":
		return "#EC4899"
	case ".sh", ".ps1", ".bat", ".cmd":
		return "#334155"
	default:
		return "#64748B"
	}
}

func shouldIgnoreEntry(name string) bool {
	if name == "" {
		return true
	}
	lower := strings.ToLower(name)
	if lower == "desktop.ini" || lower == "thumbs.db" || lower == ".ds_store" {
		return true
	}
	if strings.HasPrefix(name, "~$") {
		return true
	}
	return false
}

func sortItems(items []DesktopItem) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		// Apps before regular files on main desktop
		if a.Kind != b.Kind {
			return kindOrder(a.Kind) < kindOrder(b.Kind)
		}
		if a.LaunchCount != b.LaunchCount {
			return a.LaunchCount > b.LaunchCount
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
}

func kindOrder(k ItemKind) int {
	switch k {
	case KindApp:
		return 0
	case KindFolder:
		return 1
	default:
		return 2
	}
}

func sortFolders(folders []FolderEntry) {
	// Prioritize pinned, then high-frequency launched, then rich non-empty folders, then name
	sort.SliceStable(folders, func(i, j int) bool {
		a, b := folders[i], folders[j]
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if a.LaunchCount != b.LaunchCount {
			return a.LaunchCount > b.LaunchCount
		}
		if a.LastLaunched != b.LastLaunched {
			return a.LastLaunched > b.LastLaunched
		}
		// Put folders matching signature important names gently higher when untouched
		pa, pb := folderPriorityHint(a.Name), folderPriorityHint(b.Name)
		if pa != pb {
			return pa < pb
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
}

func folderPriorityHint(name string) int {
	lower := strings.ToLower(name)
	hints := []string{"重要", "简历", "八股", "毕业", "代码", "配置", "study", "项目", "工作"}
	for idx, h := range hints {
		if strings.Contains(lower, h) {
			return idx
		}
	}
	return 100
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// defaultFolderBadge picks a crisp, instantly recognizable 2-char label or Emoji
// for any desktop folder when the user hasn't set a custom sticker badge yet.
func defaultFolderBadge(name string) string {
	lower := strings.ToLower(name)
	keywordBadges := []struct {
		kw    string
		badge string
	}{
		{"重要", "⭐"},
		{"important", "⭐"},
		{"简历", "💼"},
		{"八股", "💼"},
		{"resume", "💼"},
		{"毕业", "🎓"},
		{"毕设", "🎓"},
		{"代码", "⚙️"},
		{"配置", "⚙️"},
		{"config", "⚙️"},
		{"垃圾", "🗑️"},
		{"junk", "🗑️"},
		{"study", "📚"},
		{"学习", "📚"},
		{"作业", "📝"},
		{"项目", "🚀"},
		{"unity", "🎮"},
		{"软著", "📊"},
		{"投递", "📨"},
		{"日志", "🗓️"},
		{"图片", "🖼️"},
		{"image", "🖼️"},
		{"安装", "📥"},
		{"文档", "📄"},
		{"直播", "📺"},
		{"体检", "🩺"},
		{"测试", "🧪"},
	}
	for _, kb := range keywordBadges {
		if strings.Contains(lower, kb.kw) {
			return kb.badge
		}
	}

	// Fallback: extract up to 2 clean CJK characters or 2 uppercase ASCII initials
	var cjk []rune
	var letters []rune
	for _, r := range name {
		if r >= 0x4E00 && r <= 0x9FFF {
			cjk = append(cjk, r)
			if len(cjk) == 2 {
				return string(cjk)
			}
		} else if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			letters = append(letters, r)
		}
	}
	if len(cjk) > 0 {
		return string(cjk)
	}
	if len(letters) >= 2 {
		return strings.ToUpper(string(letters[:2]))
	}
	if len(letters) == 1 {
		return strings.ToUpper(string(letters))
	}
	return "📁"
}

// PaletteKeys returns all selectable folder color keys.
func PaletteKeys() []FolderPalette {
	return slices.Clone(folderPalettes)
}
