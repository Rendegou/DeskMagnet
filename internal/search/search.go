package search

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"

	"deskmagnet/internal/desktop"
)

// SearchResult wraps a DesktopItem with its match score and matched rune ranges
// for subtle frontend highlighting.
type SearchResult struct {
	desktop.DesktopItem
	Score         int     `json:"score"`
	HighlightFrom int     `json:"highlightFrom"`
	HighlightTo   int     `json:"highlightTo"`
}

// SearchResponse returns ranked items and timing metadata from the Go backend.
type SearchResponse struct {
	Items      []SearchResult `json:"items"`
	Total      int            `json:"total"`
	Query      string         `json:"query"`
	View       string         `json:"view"`
	Category   string         `json:"category"`
}

type indexedEntry struct {
	item           desktop.DesktopItem
	nameLower      string
	nameRunes      []rune
	pinyinFull     string
	pinyinInitials string
	acronym        string
	targetStem     string
	extLower       string
	parentLower    string
	isChildFile    bool
}

// Engine maintains a pre-indexed in-memory table for sub-millisecond fuzzy + Pinyin search.
type Engine struct {
	mu           sync.RWMutex
	topItems     []indexedEntry
	folderItems  []indexedEntry
	folderFiles  map[string][]indexedEntry
	allSearchAll []indexedEntry // top items + folders + folder children for global query
}

// NewEngine creates an empty search engine.
func NewEngine() *Engine {
	return &Engine{
		folderFiles: map[string][]indexedEntry{},
	}
}

var pinyinArgs = func() pinyin.Args {
	a := pinyin.NewArgs()
	a.Style = pinyin.Normal
	a.Fallback = func(r rune, a pinyin.Args) []string {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return []string{strings.ToLower(string(r))}
		}
		return nil
	}
	return a
}()

// Rebuild indexes a fresh Desktop snapshot in a single linear pass.
func (e *Engine) Rebuild(snap desktop.Snapshot) {
	top := make([]indexedEntry, 0, len(snap.Items))
	for _, it := range snap.Items {
		top = append(top, buildIndex(it, false))
	}

	folders := make([]indexedEntry, 0, len(snap.Folders))
	byFolder := make(map[string][]indexedEntry, len(snap.Folders))
	all := make([]indexedEntry, 0, len(snap.Items)+len(snap.Folders)*4)
	all = append(all, top...)

	for _, f := range snap.Folders {
		fItem := desktop.DesktopItem{
			ID:           f.ID,
			Name:         f.Name,
			RawName:      f.Name,
			Path:         f.Path,
			Kind:         desktop.KindFolder,
			Ext:          "DIR",
			Category:     "folder",
			Tilt:         0,
			BadgeColor:   f.Color,
			FolderColor:  f.Color,
			FolderDark:   f.DarkColor,
			FolderStamp:  f.Stamp,
			FolderBadge:  f.Badge,
			ItemCount:    f.ItemCount,
			Pinned:       f.Pinned,
			LaunchCount:  f.LaunchCount,
			LastLaunched: f.LastLaunched,
			ModTime:      f.ModTime,
			IsNew:        f.IsNew,
		}
		fi := buildIndex(fItem, false)
		folders = append(folders, fi)
		all = append(all, fi)

		kids := make([]indexedEntry, 0, len(f.Files))
		for _, child := range f.Files {
			ci := buildIndex(child, true)
			kids = append(kids, ci)
			all = append(all, ci)
		}
		byFolder[f.ID] = kids
	}

	e.mu.Lock()
	e.topItems = top
	e.folderItems = folders
	e.folderFiles = byFolder
	e.allSearchAll = all
	e.mu.Unlock()
}

func buildIndex(item desktop.DesktopItem, isChild bool) indexedEntry {
	nameLower := strings.ToLower(item.Name)
	pyFull, pyInit := computePinyin(item.Name)
	acronym := computeAcronym(item.Name)

	targetStem := ""
	if item.TargetPath != "" {
		base := filepath.Base(item.TargetPath)
		targetStem = strings.ToLower(strings.TrimSuffix(base, filepath.Ext(base)))
	}

	return indexedEntry{
		item:           item,
		nameLower:      nameLower,
		nameRunes:      []rune(nameLower),
		pinyinFull:     pyFull,
		pinyinInitials: pyInit,
		acronym:        acronym,
		targetStem:     targetStem,
		extLower:       strings.ToLower(item.Ext),
		parentLower:    strings.ToLower(item.ParentFolder),
		isChildFile:    isChild,
	}
}

func computePinyin(text string) (full string, initials string) {
	var fb, ib strings.Builder
	fb.Grow(len(text) * 2)
	ib.Grow(len(text))

	inWord := false
	for _, r := range text {
		if r >= 0x4E00 && r <= 0x9FFF {
			inWord = false
			py := pinyin.SinglePinyin(r, pinyinArgs)
			if len(py) > 0 && py[0] != "" {
				fb.WriteString(py[0])
				ib.WriteByte(py[0][0])
			}
			continue
		}
		lr := unicode.ToLower(r)
		if unicode.IsLetter(lr) || unicode.IsDigit(lr) {
			fb.WriteRune(lr)
			if !inWord || unicode.IsUpper(r) {
				ib.WriteRune(lr)
				inWord = true
			}
		} else {
			inWord = false
		}
	}
	return fb.String(), ib.String()
}

func computeAcronym(text string) string {
	var b strings.Builder
	prevSep := true
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if prevSep || unicode.IsUpper(r) {
				b.WriteRune(unicode.ToLower(r))
			}
			prevSep = false
		} else {
			prevSep = true
		}
	}
	return b.String()
}

// Query filters and ranks desktop entries based on active view, category, and search query.
// view: "all" | folderID
// category: "all" | "dev" | "ai" | "daily" | "game" | "file" | "folder"
func (e *Engine) Query(view, category, rawQuery string) SearchResponse {
	q := strings.ToLower(strings.TrimSpace(rawQuery))
	if view == "" {
		view = "all"
	}
	if category == "" {
		category = "all"
	}

	e.mu.RLock()
	var pool []indexedEntry
	if view == "all" {
		if q != "" {
			// When actively typing a query on "all", search apps, files, folders, AND folder children!
			pool = e.allSearchAll
		} else if category == "folder" {
			pool = e.folderItems
		} else {
			pool = e.topItems
		}
	} else {
		pool = e.folderFiles[view]
	}
	e.mu.RUnlock()

	tokens := strings.Fields(q)
	results := make([]SearchResult, 0, len(pool))

	for i := range pool {
		entry := &pool[i]
		if view == "all" && category != "all" {
			if category == "folder" {
				if entry.item.Kind != desktop.KindFolder {
					continue
				}
			} else if entry.item.Category != category {
				continue
			}
		}

		if len(tokens) == 0 {
			results = append(results, SearchResult{
				DesktopItem:   entry.item,
				Score:         baseBonus(entry),
				HighlightFrom: -1,
				HighlightTo:   -1,
			})
			continue
		}

		totalScore := 0
		hlFrom, hlTo := -1, -1
		matchedAll := true
		for _, tok := range tokens {
			sc, hf, ht := scoreToken(entry, tok)
			if sc <= 0 {
				matchedAll = false
				break
			}
			totalScore += sc
			if hlFrom == -1 && hf >= 0 {
				hlFrom, hlTo = hf, ht
			}
		}
		if !matchedAll {
			continue
		}

		totalScore += baseBonus(entry)
		// Slightly prefer top-level desktop items over nested folder children on tie
		if entry.isChildFile {
			totalScore -= 35
		}

		results = append(results, SearchResult{
			DesktopItem:   entry.item,
			Score:         totalScore,
			HighlightFrom: hlFrom,
			HighlightTo:   hlTo,
		})
	}

	if len(tokens) > 0 {
		slices.SortStableFunc(results, func(a, b SearchResult) int {
			if c := cmp.Compare(b.Score, a.Score); c != 0 {
				return c
			}
			return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
	}

	return SearchResponse{
		Items:    results,
		Total:    len(results),
		Query:    rawQuery,
		View:     view,
		Category: category,
	}
}

func baseBonus(entry *indexedEntry) int {
	b := 0
	if entry.item.Pinned {
		b += 60
	}
	if entry.item.LaunchCount > 0 {
		b += min(entry.item.LaunchCount*6, 48)
	}
	return b
}

func scoreToken(entry *indexedEntry, tok string) (score, hlFrom, hlTo int) {
	hlFrom, hlTo = -1, -1
	if tok == "" {
		return 1, -1, -1
	}

	// 1. Exact display name match
	if entry.nameLower == tok {
		return 1000, 0, len(entry.nameRunes)
	}

	// 2. Prefix match on display name
	if strings.HasPrefix(entry.nameLower, tok) {
		return 720, 0, len([]rune(tok))
	}

	// 3. Word-boundary match in display name
	if idx := findWordBoundaryMatch(entry.nameLower, tok); idx >= 0 {
		rStart := len([]rune(entry.nameLower[:idx]))
		return 580, rStart, rStart + len([]rune(tok))
	}

	// 4. Exact or prefix match on Pinyin initials or English acronym (e.g. "wx", "bgw", "vsc")
	if entry.pinyinInitials == tok || entry.acronym == tok {
		return 560, -1, -1
	}
	if strings.HasPrefix(entry.pinyinInitials, tok) || strings.HasPrefix(entry.acronym, tok) {
		return 490, -1, -1
	}

	// 5. Prefix match on full Pinyin (e.g. "weixin", "feishu")
	if strings.HasPrefix(entry.pinyinFull, tok) {
		return 450, -1, -1
	}

	// 6. Direct substring in display name
	if idx := strings.Index(entry.nameLower, tok); idx >= 0 {
		rStart := len([]rune(entry.nameLower[:idx]))
		return 380 - min(rStart*4, 80), rStart, rStart + len([]rune(tok))
	}

	// 7. Exact extension match (e.g. "pdf", "zip", "go")
	if entry.extLower != "" && (entry.extLower == tok || "."+entry.extLower == tok) {
		return 340, -1, -1
	}

	// 8. Target executable match (e.g. "code" -> Visual Studio Code.lnk)
	if entry.targetStem != "" {
		if entry.targetStem == tok {
			return 460, -1, -1
		}
		if strings.HasPrefix(entry.targetStem, tok) {
			return 350, -1, -1
		}
		if strings.Contains(entry.targetStem, tok) {
			return 260, -1, -1
		}
	}

	// 9. Substring in full Pinyin or initials
	if strings.Contains(entry.pinyinInitials, tok) {
		return 300, -1, -1
	}
	if strings.Contains(entry.pinyinFull, tok) {
		return 250, -1, -1
	}

	// 10. Parent folder name match for child files
	if entry.parentLower != "" && strings.Contains(entry.parentLower, tok) {
		return 210, -1, -1
	}

	// 11. Ordered fuzzy subsequence in display name or full Pinyin
	if sc := fuzzySubsequenceScore(entry.nameRunes, []rune(tok)); sc > 0 {
		return sc, -1, -1
	}
	if sc := fuzzySubsequenceScore([]rune(entry.pinyinFull), []rune(tok)); sc > 0 {
		return sc - 30, -1, -1
	}

	return 0, -1, -1
}

func findWordBoundaryMatch(s, tok string) int {
	for _, sep := range []string{" ", "-", "_", ".", "·", "("} {
		if i := strings.Index(s, sep+tok); i >= 0 {
			return i + len(sep)
		}
	}
	return -1
}

func fuzzySubsequenceScore(hay, needle []rune) int {
	if len(needle) == 0 || len(needle) > len(hay) {
		return 0
	}
	hi := 0
	gaps := 0
	firstMatch := -1
	lastMatch := -1

	for _, nr := range needle {
		found := false
		for hi < len(hay) {
			if hay[hi] == nr {
				if firstMatch == -1 {
					firstMatch = hi
				} else {
					gaps += hi - lastMatch - 1
				}
				lastMatch = hi
				hi++
				found = true
				break
			}
			hi++
		}
		if !found {
			return 0
		}
	}

	score := 170 - min(gaps*8, 110) - min(firstMatch*3, 30)
	if score < 40 {
		score = 40
	}
	return score
}
