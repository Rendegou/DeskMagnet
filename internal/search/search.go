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
	Score         int `json:"score"`
	HighlightFrom int `json:"highlightFrom"`
	HighlightTo   int `json:"highlightTo"`
}

// SearchResponse returns ranked items and timing metadata from the Go backend.
type SearchResponse struct {
	Items    []SearchResult `json:"items"`
	Total    int            `json:"total"`
	Query    string         `json:"query"`
	View     string         `json:"view"`
	Category string         `json:"category"`
}

type aliasIndex struct {
	lower     string
	syllables []string
	initials  string
}

type indexedEntry struct {
	item                desktop.DesktopItem
	nameLower           string
	nameRunes           []rune
	pinyinSyllables     []string
	pinyinInitials      string
	pinyinInitialsRunes []rune
	acronym             string
	targetStem          string
	descLower           string
	descSyllables       []string
	descInitials        string
	aliases             []aliasIndex
	extLower            string
	parentLower         string
	parentSyllables     []string
	parentInitials      string
	isChildFile         bool
}

// Engine maintains a pre-indexed in-memory table for sub-millisecond bilingual,
// syllable-aligned Pinyin, alias, and fuzzy search.
type Engine struct {
	mu           sync.RWMutex
	topItems     []indexedEntry
	folderItems  []indexedEntry
	folderFiles  map[string][]indexedEntry
	allSearchAll []indexedEntry // top items + folders + folder children for global query
}

// IndexedView includes folders and direct children for filter-only searches.
const IndexedView = "__indexed__"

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
	// Reuse immutable token slices across metadata updates and watcher refreshes.
	e.mu.RLock()
	previous := e.allSearchAll
	e.mu.RUnlock()
	byID := make(map[string]*indexedEntry, len(previous))
	for i := range previous {
		byID[previous[i].item.ID] = &previous[i]
	}
	index := func(it desktop.DesktopItem, child bool) indexedEntry {
		if old := byID[it.ID]; old != nil {
			a := &old.item
			if a.Name == it.Name && a.TargetPath == it.TargetPath && a.Description == it.Description && a.Ext == it.Ext && a.ParentFolder == it.ParentFolder {
				copy := *old
				copy.item = it
				copy.isChildFile = child
				return copy
			}
		}
		return buildIndex(it, child)
	}
	top := make([]indexedEntry, 0, len(snap.Items))
	for _, it := range snap.Items {
		top = append(top, index(it, false))
	}

	folders := make([]indexedEntry, 0, len(snap.Folders))
	byFolder := make(map[string][]indexedEntry, len(snap.Folders))
	count := len(snap.Items) + len(snap.Folders)
	for _, f := range snap.Folders {
		count += len(f.Files)
	}
	all := make([]indexedEntry, 0, count)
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
		fi := index(fItem, false)
		folders = append(folders, fi)
		all = append(all, fi)

		kids := make([]indexedEntry, 0, len(f.Files))
		for _, child := range f.Files {
			ci := index(child, true)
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
	syllables, pyInit := computePinyinTokens(item.Name)
	acronym := computeAcronym(item.Name)

	targetLower := strings.ToLower(item.TargetPath)
	targetStem := ""
	if item.TargetPath != "" && !strings.Contains(targetLower, "://") {
		base := filepath.Base(item.TargetPath)
		targetStem = strings.ToLower(strings.TrimSuffix(base, filepath.Ext(base)))
	}

	descLower := strings.ToLower(strings.TrimSpace(item.Description))
	var descSyls []string
	var descInit string
	if descLower != "" && descLower != nameLower {
		descSyls, descInit = computePinyinTokens(item.Description)
	}

	rawAliases := resolveAliases(nameLower, targetLower, descLower)
	var aliases []aliasIndex
	if len(rawAliases) > 0 {
		aliases = make([]aliasIndex, 0, len(rawAliases))
		for _, a := range rawAliases {
			aSyls, aInit := computePinyinTokens(a)
			aliases = append(aliases, aliasIndex{
				lower:     a,
				syllables: aSyls,
				initials:  aInit,
			})
		}
	}

	parentLower := strings.ToLower(item.ParentFolder)
	var parentSyls []string
	var parentInit string
	if parentLower != "" {
		parentSyls, parentInit = computePinyinTokens(item.ParentFolder)
	}

	return indexedEntry{
		item:                item,
		nameLower:           nameLower,
		nameRunes:           []rune(nameLower),
		pinyinSyllables:     syllables,
		pinyinInitials:      pyInit,
		pinyinInitialsRunes: []rune(pyInit),
		acronym:             acronym,
		targetStem:          targetStem,
		descLower:           descLower,
		descSyllables:       descSyls,
		descInitials:        descInit,
		aliases:             aliases,
		extLower:            strings.ToLower(item.Ext),
		parentLower:         parentLower,
		parentSyllables:     parentSyls,
		parentInitials:      parentInit,
		isChildFile:         isChild,
	}
}

// computePinyinTokens splits text into syllable-aligned tokens (one per Hanzi,
// or one per English word / CamelCase segment) plus the string of initials.
func computePinyinTokens(text string) (syllables []string, initials string) {
	var ib strings.Builder
	var word strings.Builder
	flushWord := func() {
		if word.Len() == 0 {
			return
		}
		w := word.String()
		syllables = append(syllables, w)
		ib.WriteByte(w[0])
		word.Reset()
	}

	prevWasLower := false
	for _, r := range text {
		if r >= 0x4E00 && r <= 0x9FFF {
			flushWord()
			prevWasLower = false
			py := pinyin.SinglePinyin(r, pinyinArgs)
			if len(py) > 0 && py[0] != "" {
				syllables = append(syllables, py[0])
				ib.WriteByte(py[0][0])
			}
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			isUpper := unicode.IsUpper(r)
			if isUpper && prevWasLower {
				flushWord()
			}
			word.WriteRune(unicode.ToLower(r))
			prevWasLower = unicode.IsLower(r)
		} else {
			flushWord()
			prevWasLower = false
		}
	}
	flushWord()
	return syllables, ib.String()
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

// matchSyllables checks whether tok matches starting at a syllable boundary.
// Returns (matched, matchedAtStart). Rejects cross-syllable fragments like "is" in ["fei","shu"].
func matchSyllables(syllables []string, tok string) (matched bool, atStart bool) {
	if tok == "" || len(syllables) == 0 {
		return false, false
	}
	for i := range syllables {
		if matchSyllablesFrom(syllables[i:], tok) {
			return true, i == 0
		}
	}
	return false, false
}

func matchSyllablesFrom(syllables []string, tok string) bool {
	if tok == "" {
		return true
	}
	if len(syllables) == 0 {
		return false
	}
	syl := syllables[0]
	if syl == "" {
		return matchSyllablesFrom(syllables[1:], tok)
	}
	if strings.HasPrefix(syl, tok) {
		return true
	}
	if strings.HasPrefix(tok, syl) && matchSyllablesFrom(syllables[1:], tok[len(syl):]) {
		return true
	}
	if len(syl) > 1 && len(syllables) > 1 && tok[0] == syl[0] && matchSyllablesFrom(syllables[1:], tok[1:]) {
		return true
	}
	return false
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
	if view == "all" || view == IndexedView {
		if q != "" || view == IndexedView {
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
	type parsedToken struct {
		raw         string
		runes       []rune
		hasNonASCII bool
	}
	var parsedTokens []parsedToken
	if len(tokens) > 0 {
		parsedTokens = make([]parsedToken, len(tokens))
		for i, tok := range tokens {
			nonASCII := false
			for _, r := range tok {
				if r >= 0x80 {
					nonASCII = true
					break
				}
			}
			parsedTokens[i] = parsedToken{
				raw:         tok,
				runes:       []rune(tok),
				hasNonASCII: nonASCII,
			}
		}
	}
	capacity := len(pool)
	if len(tokens) > 0 {
		capacity = 0
	}
	results := make([]SearchResult, 0, capacity)
	type match struct{ index, score, from, to int }
	var hits []match

	for i := range pool {
		entry := &pool[i]
		if (view == "all" || view == IndexedView) && category != "all" {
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
		for i := range parsedTokens {
			pt := &parsedTokens[i]
			sc, hf, ht := scoreToken(entry, pt.raw, pt.runes, pt.hasNonASCII)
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
		// Prefer top-level desktop items over nested folder children on tie
		if entry.isChildFile {
			totalScore -= 45
		}

		hits = append(hits, match{i, totalScore, hlFrom, hlTo})
	}

	if len(tokens) > 0 {
		slices.SortStableFunc(hits, func(a, b match) int {
			if c := cmp.Compare(b.score, a.score); c != 0 {
				return c
			}
			return cmp.Compare(pool[a.index].nameLower, pool[b.index].nameLower)
		})
		results = make([]SearchResult, len(hits))
		for i, h := range hits {
			results[i] = SearchResult{DesktopItem: pool[h.index].item, Score: h.score, HighlightFrom: h.from, HighlightTo: h.to}
		}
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

func scoreToken(entry *indexedEntry, tok string, tokRunes []rune, hasNonASCII bool) (score, hlFrom, hlTo int) {
	hlFrom, hlTo = -1, -1
	if tok == "" {
		return 1, -1, -1
	}
	tokLen := len(tokRunes)

	// 1. Exact display name match
	if entry.nameLower == tok {
		return 1000, 0, len(entry.nameRunes)
	}

	// 2. Prefix match on display name
	if strings.HasPrefix(entry.nameLower, tok) {
		return 760, 0, tokLen
	}

	// 3. Word-boundary match in display name (e.g. "is" -> "The Binding of [Is]aac Rebirth")
	if idx := findWordBoundaryMatch(entry.nameLower, tok); idx >= 0 {
		rStart := len([]rune(entry.nameLower[:idx]))
		return 640, rStart, rStart + tokLen
	}

	// 4. Exact or prefix match on Pinyin initials or English acronym (e.g. "wx", "bgw", "vsc")
	if entry.pinyinInitials == tok || entry.acronym == tok {
		return 600, -1, -1
	}
	if strings.HasPrefix(entry.pinyinInitials, tok) || strings.HasPrefix(entry.acronym, tok) {
		return 520, -1, -1
	}

	// 5. Bilingual alias match (e.g. "以撒" / "以撒的结合" / "yisa" / "ys" -> "The Binding of Isaac Rebirth")
	if aliasScore := scoreAliases(entry.aliases, tok, tokLen, hasNonASCII); aliasScore > 0 {
		return aliasScore, -1, -1
	}

	// 6. Syllable-aligned Pinyin match (e.g. "feishu", "shijie", "fshu"; rejects cross-syllable "is" in "feishu")
	if matched, atStart := matchSyllables(entry.pinyinSyllables, tok); matched {
		if atStart {
			return 480, -1, -1
		}
		return 370, -1, -1
	}

	// 7. Direct substring in display name (e.g. "is" in "Visual Studio Code")
	if idx := strings.Index(entry.nameLower, tok); idx >= 0 {
		rStart := len([]rune(entry.nameLower[:idx]))
		return 410 - min(rStart*4, 80), rStart, rStart + tokLen
	}

	// 8. Target executable match (e.g. "code" -> Visual Studio Code.lnk)
	if entry.targetStem != "" {
		if entry.targetStem == tok {
			return 470, -1, -1
		}
		if strings.HasPrefix(entry.targetStem, tok) {
			return 360, -1, -1
		}
		if tokLen >= 3 && strings.Contains(entry.targetStem, tok) {
			return 260, -1, -1
		}
	}

	// 9. Exact extension match (e.g. "pdf", "zip", "go")
	if entry.extLower != "" && (entry.extLower == tok || "."+entry.extLower == tok) {
		return 340, -1, -1
	}

	// 10. Shortcut description match (.lnk comment metadata)
	if entry.descLower != "" {
		if strings.Contains(entry.descLower, tok) {
			return 310, -1, -1
		}
		if tokLen >= 2 {
			if matched, _ := matchSyllables(entry.descSyllables, tok); matched {
				return 280, -1, -1
			}
		}
	}

	// 11. Substring or ordered subsequence in syllable initials (e.g. "xmwj" -> "项目文档与设计工具")
	if tokLen >= 2 && strings.Contains(entry.pinyinInitials, tok) {
		return 300, -1, -1
	}
	if tokLen >= 3 {
		if sc := fuzzySubsequenceScore(entry.pinyinInitialsRunes, tokRunes, tokLen*2+2); sc > 0 {
			return sc + 40, -1, -1
		}
	}

	// 12. Parent folder name match for child files (only for meaningful queries)
	if entry.parentLower != "" && tokLen >= 2 {
		if strings.HasPrefix(entry.parentLower, tok) || findWordBoundaryMatch(entry.parentLower, tok) >= 0 {
			return 230, -1, -1
		}
		if tokLen >= 3 && strings.Contains(entry.parentLower, tok) {
			return 200, -1, -1
		}
		if matched, atStart := matchSyllables(entry.parentSyllables, tok); matched && (atStart || tokLen >= 3) {
			return 210, -1, -1
		}
	}

	// 13. Tight ordered fuzzy subsequence in display name (only for >= 3-char queries)
	if tokLen >= 3 {
		if sc := fuzzySubsequenceScore(entry.nameRunes, tokRunes, tokLen*2); sc > 0 {
			return sc, -1, -1
		}
	}

	return 0, -1, -1
}

func scoreAliases(aliases []aliasIndex, tok string, tokLen int, hasNonASCII bool) int {
	best := 0
	for i := range aliases {
		a := &aliases[i]
		sc := 0
		switch {
		case a.lower == tok:
			sc = 740
		case strings.HasPrefix(a.lower, tok):
			sc = 660
		case findWordBoundaryMatch(a.lower, tok) >= 0:
			sc = 620
		case (hasNonASCII || tokLen >= 3) && strings.Contains(a.lower, tok):
			sc = 560
		case a.initials == tok:
			sc = 590
		case tokLen >= 2 && strings.HasPrefix(a.initials, tok):
			sc = 510
		default:
			if matched, atStart := matchSyllables(a.syllables, tok); matched {
				if atStart {
					sc = 540
				} else if tokLen >= 3 {
					sc = 420
				}
			}
		}
		if sc > best {
			best = sc
		}
	}
	return best
}

func findWordBoundaryMatch(s, tok string) int {
	for _, sep := range []string{" ", "-", "_", ".", "·", "("} {
		if i := strings.Index(s, sep+tok); i >= 0 {
			return i + len(sep)
		}
	}
	return -1
}

func fuzzySubsequenceScore(hay, needle []rune, maxGaps int) int {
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
	if maxGaps > 0 && gaps > maxGaps {
		return 0
	}

	score := 170 - min(gaps*8, 110) - min(firstMatch*3, 30)
	if score < 40 {
		score = 40
	}
	return score
}
