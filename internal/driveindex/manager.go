//go:build windows

package driveindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"deskmagnet/internal/appidentity"
)

// DriveStatus reports the UI-facing state of one fixed local drive.
type DriveStatus struct {
	Letter     string `json:"letter"`
	Root       string `json:"root"`
	Label      string `json:"label"`
	FSType     string `json:"fsType"`
	TotalBytes uint64 `json:"totalBytes"`
	UsedBytes  uint64 `json:"usedBytes"`
	Enabled    bool   `json:"enabled"`
	State      string `json:"state"` // "off" | "indexing" | "ready" | "error"
	FileCount  int    `json:"fileCount"`
	IndexBytes int64  `json:"indexBytes"`
	UpdatedAt  int64  `json:"updatedAt"`
	Error      string `json:"error,omitempty"`
}

// DriveSearchItem represents a single matched file or folder from an indexed local drive.
type DriveSearchItem struct {
	Size          int64                 `json:"size"`
	SizeKnown     bool                  `json:"sizeKnown"`
	Modified      int64                 `json:"modified"`
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	Path          string                `json:"path"`
	Dir           string                `json:"dir"`
	Drive         string                `json:"drive"`
	Ext           string                `json:"ext"`
	IsDir         bool                  `json:"isDir"`
	BadgeColor    string                `json:"badgeColor"`
	Score         int                   `json:"score"`
	HighlightFrom int                   `json:"highlightFrom"`
	HighlightTo   int                   `json:"highlightTo"`
	App           *appidentity.Identity `json:"app,omitempty"`
	Helper        bool                  `json:"helper,omitempty"`
}

// DriveSearchResponse wraps ranked full-disk search matches across all enabled drives.
type DriveSearchResponse struct {
	Items         []DriveSearchItem `json:"items"`
	Total         int               `json:"total"`
	Query         string            `json:"query"`
	EnabledDrives []string          `json:"enabledDrives"`
	DurationMs    float64           `json:"durationMs"`
	// Only a versioned app response can share a completed identity pass.
	// Never annotate the slice already published to the UI in place.
	refined *atomic.Pointer[[]DriveSearchItem]
}

type driveWorker struct {
	scanMu     sync.Mutex
	duringScan map[string]struct{}
	letter     string
	root       string
	enabled    bool
	state      string
	fileCount  int
	indexBytes int64
	updatedAt  int64
	errMsg     string

	idx        *mappedIndex
	cancelScan context.CancelFunc
	cancelWat  context.CancelFunc
}

// Manager owns opt-in per-drive memory-mapped indexes and live subtree watchers.
// Drives are disabled by default (0 MB overhead until the user explicitly enables C:/D:/...).
const searchCacheLimit = 32

type searchCacheEntry struct {
	resp DriveSearchResponse
}

type Manager struct {
	cacheDir  string
	onChanged func([]DriveStatus)
	onTrimMem func()

	mu        sync.RWMutex
	skipNoise bool
	drives    map[string]*driveWorker
	fixedInfo []FixedDriveInfo
	closed    bool

	// searchGen increases on every query so superseded scans abort early.
	searchGen atomic.Uint64
	// indexVersion increases whenever mapped indexes or their delta change, so
	// cached query responses are dropped instead of going stale.
	indexVersion atomic.Uint64
	cacheMu      sync.Mutex
	searchCache  map[string]searchCacheEntry
}

// NewManager initializes the per-drive index manager without scanning any drive until enabled.
func NewManager(cacheDir string, skipNoise bool, onChanged func([]DriveStatus), onTrimMem func()) *Manager {
	_ = os.MkdirAll(cacheDir, 0o755)
	fixed := ListFixedDrives()
	drives := make(map[string]*driveWorker, len(fixed))
	for _, fd := range fixed {
		drives[fd.Letter] = &driveWorker{
			letter: fd.Letter,
			root:   fd.Root,
			state:  "off",
		}
	}
	return &Manager{
		cacheDir:  cacheDir,
		onChanged: onChanged,
		onTrimMem: onTrimMem,
		skipNoise: skipNoise,
		drives:    drives,
		fixedInfo: fixed,
	}
}

// SyncEnabled applies persisted opt-in drive letters on startup.
// Serve the mapped checkpoint first, then reconcile offline changes in the background.
func (m *Manager) SyncEnabled(letters []string, skipNoise bool) {
	want := make(map[string]bool, len(letters))
	for _, l := range letters {
		if len(l) > 0 {
			want[strings.ToUpper(l[:1])] = true
		}
	}

	m.mu.Lock()
	m.skipNoise = skipNoise
	for letter := range m.drives {
		shouldEnable := want[letter]
		m.applyDriveLocked(letter, shouldEnable, false)
	}
	m.mu.Unlock()
	m.emitStatuses()
}

// SetSkipNoise updates whether dev/OS cache directories are skipped, rebuilding enabled drives if changed.
func (m *Manager) SetSkipNoise(skip bool) {
	m.mu.Lock()
	if m.skipNoise == skip {
		m.mu.Unlock()
		return
	}
	m.skipNoise = skip
	var toRebuild []string
	for letter, dw := range m.drives {
		if dw.enabled {
			toRebuild = append(toRebuild, letter)
		}
	}
	for _, letter := range toRebuild {
		m.applyDriveLocked(letter, true, true)
	}
	m.mu.Unlock()
	m.emitStatuses()
}

// SetDriveEnabled turns indexing ON or OFF for one drive letter (e.g. "C", "D").
// Turning OFF cancels any active scan/watcher, unmaps memory, and deletes the .idx file.
func (m *Manager) SetDriveEnabled(letter string, enabled bool) []DriveStatus {
	letter = normalizeLetter(letter)
	if letter == "" {
		return m.Statuses()
	}

	m.mu.Lock()
	if _, ok := m.drives[letter]; !ok {
		m.mu.Unlock()
		return m.Statuses()
	}
	m.applyDriveLocked(letter, enabled, false)
	m.mu.Unlock()

	statuses := m.Statuses()
	m.emitStatuses()
	return statuses
}

// Rebuild forces a fresh scan for one already-enabled drive.
func (m *Manager) Rebuild(letter string) {
	letter = normalizeLetter(letter)
	if letter == "" {
		return
	}
	m.mu.Lock()
	if dw, ok := m.drives[letter]; ok && dw.enabled {
		m.applyDriveLocked(letter, true, true)
	}
	m.mu.Unlock()
	m.emitStatuses()
}

// Close stops all background scans/watchers and releases all memory-mapped views cleanly.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	for _, dw := range m.drives {
		if dw.cancelScan != nil {
			dw.cancelScan()
			dw.cancelScan = nil
		}
		if dw.cancelWat != nil {
			dw.cancelWat()
			dw.cancelWat = nil
		}
		if dw.idx != nil {
			dw.idx.Close()
			dw.idx = nil
		}
	}
	m.mu.Unlock()
}

// Statuses returns the live status of all local fixed drives in alphabetical order.
func (m *Manager) Statuses() []DriveStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]DriveStatus, 0, len(m.fixedInfo))
	for _, fi := range m.fixedInfo {
		dw := m.drives[fi.Letter]
		st := DriveStatus{
			Letter:     fi.Letter,
			Root:       fi.Root,
			Label:      fi.Label,
			FSType:     fi.FSType,
			TotalBytes: fi.TotalBytes,
			UsedBytes:  fi.UsedBytes,
			State:      "off",
		}
		if dw != nil {
			st.Enabled = dw.enabled
			st.State = dw.state
			st.FileCount = dw.fileCount
			if dw.idx != nil && dw.state == "ready" {
				st.FileCount = dw.idx.totalCount()
			}
			st.IndexBytes = dw.indexBytes
			st.UpdatedAt = dw.updatedAt
			st.Error = dw.errMsg
		}
		out = append(out, st)
	}
	return out
}

// Search queries all ready enabled drives concurrently and returns top ranked results.
// Superseded queries abort their chunk scans, and repeated queries are served from a
// small versioned response cache while typing/backspacing.
func (m *Manager) Search(rawQuery string, limit int, enrich bool, kinds ...string) DriveSearchResponse {
	kind := ""
	if len(kinds) > 0 {
		kind = kinds[0]
	}
	gen := m.searchGen.Add(1)
	return m.search(rawQuery, limit, enrich, kind, func() bool { return m.searchGen.Load() != gen })
}

// SearchInteractive uses the UI's input generation. Clearing the field, IME
// composition and hiding the panel can cancel a scan without starting another.
func (m *Manager) SearchInteractive(rawQuery string, limit int, kind string, canceled func() bool) DriveSearchResponse {
	resp := m.search(rawQuery, limit, false, kind, canceled)
	if resp.refined != nil {
		if ready := resp.refined.Load(); ready != nil {
			resp.Items = *ready
		}
	}
	return resp
}

func (m *Manager) search(rawQuery string, limit int, enrich bool, kind string, aborted func() bool) DriveSearchResponse {
	if aborted() {
		return DriveSearchResponse{}
	}
	start := time.Now()
	q := strings.ToLower(strings.TrimSpace(rawQuery))
	if limit <= 0 || limit > 200 {
		limit = 80
	}

	version := m.indexVersion.Load()
	cacheKey := ""
	if q != "" {
		cacheKey = fmt.Sprintf("%s|%d|%s|%t|%d", kind, limit, q, enrich, version)
		if cached, ok := m.cacheLookup(cacheKey); ok {
			cached.Query = rawQuery
			cached.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
			return cached
		}
	}

	kind, options, _ := strings.Cut(kind, "|")
	order, _, _ := strings.Cut(options, "|")
	drive := ""
	var words []string
	for _, field := range strings.Fields(q) {
		switch {
		case len(field) == 2 && field[1] == ':' && field[0] >= 'a' && field[0] <= 'z':
			drive = strings.ToUpper(field[:1])
		case strings.HasPrefix(field, "ext:") && len(field) > 4:
			kind = field
			words = append(words, "."+field[4:])
		default:
			words = append(words, field)
		}
	}
	q = strings.Join(words, " ")
	m.mu.RLock()
	type readyPair struct {
		letter string
		idx    *mappedIndex
	}
	var ready []readyPair
	var enabledLetters []string
	for _, fi := range m.fixedInfo {
		if drive != "" && fi.Letter != drive {
			continue
		}
		dw := m.drives[fi.Letter]
		if dw != nil && dw.enabled {
			enabledLetters = append(enabledLetters, fi.Letter)
			if dw.idx != nil && dw.idx.acquire() {
				ready = append(ready, readyPair{letter: fi.Letter, idx: dw.idx})
			}
		}
	}
	m.mu.RUnlock()

	if q == "" || len(ready) == 0 {
		for _, rp := range ready {
			rp.idx.release()
		}
		return DriveSearchResponse{
			Items:         []DriveSearchItem{},
			Total:         0,
			Query:         rawQuery,
			EnabledDrives: enabledLetters,
			DurationMs:    float64(time.Since(start).Microseconds()) / 1000.0,
		}
	}

	fields := strings.Fields(q)
	tokens := make([][]byte, 0, len(fields))
	for _, f := range fields {
		if f == "*" {
			f = ""
		}
		tokens = append(tokens, []byte(f))
	}

	type partRes struct {
		letter string
		items  []searchCandidate
		hits   int
	}
	parts := make([]partRes, len(ready))
	var wg sync.WaitGroup
	for i, rp := range ready {
		wg.Add(1)
		go func(i int, rp readyPair) {
			defer wg.Done()
			defer rp.idx.release()
			cands, hits := rp.idx.searchWithAbort(tokens, limit, aborted, kind+"|"+options)
			parts[i] = partRes{letter: rp.letter, items: cands, hits: hits}
		}(i, rp)
	}
	wg.Wait()
	if aborted() {
		// A newer query superseded this one; return an empty result without
		// caching and let the caller's sequence check drop it.
		return DriveSearchResponse{
			Items:         []DriveSearchItem{},
			Total:         0,
			Query:         rawQuery,
			EnabledDrives: enabledLetters,
			DurationMs:    float64(time.Since(start).Microseconds()) / 1000.0,
		}
	}

	totalHits := 0
	all := make([]DriveSearchItem, 0, limit)
	for _, pr := range parts {
		totalHits += pr.hits
		for _, c := range pr.items {
			extRaw := strings.ToLower(filepath.Ext(c.name))
			extClean := "DIR"
			if !c.isDir {
				extClean = strings.ToUpper(strings.TrimPrefix(extRaw, "."))

				if extClean == "" {
					extClean = "FILE"
				}
			}
			all = append(all, DriveSearchItem{
				Size: c.size, SizeKnown: c.known, Modified: c.modified, ID: "disk:" + c.path,
				Name:          c.name,
				Path:          c.path,
				Dir:           c.dir,
				Drive:         pr.letter,
				Ext:           extClean,
				IsDir:         c.isDir,
				BadgeColor:    badgeColorForDriveExt(extRaw, c.isDir),
				Score:         c.score,
				HighlightFrom: c.hlA,
				HighlightTo:   c.hlB,
			})
		}
	}

	slices.SortStableFunc(all, func(a, b DriveSearchItem) int {
		return Compare(order, a.key(), b.key())
	})
	if len(all) > limit {
		all = all[:limit]
	}
	enrichDriveAppIdentities(all, enrich, aborted)

	resp := DriveSearchResponse{
		Items:         all,
		Total:         totalHits,
		Query:         rawQuery,
		EnabledDrives: enabledLetters,
		DurationMs:    float64(time.Since(start).Microseconds()) / 1000.0,
	}
	if cacheKey != "" && m.indexVersion.Load() == version && !aborted() {
		if !enrich && kind == "app" && len(all) > 0 {
			resp.refined = new(atomic.Pointer[[]DriveSearchItem])
		}
		m.cacheStore(cacheKey, resp)
	}
	return resp
}

func (m *Manager) indexPath(letter string) string {
	return filepath.Join(m.cacheDir, letter+".idx")
}

// applyDriveLocked transitions a drive to enabled/disabled. Caller MUST hold m.mu.Lock().
func (m *Manager) applyDriveLocked(letter string, enabled, forceRebuild bool) {
	if m.closed {
		return
	}
	dw := m.drives[letter]
	if dw == nil {
		return
	}

	if !enabled {
		dw.enabled = false
		dw.state = "off"
		dw.fileCount = 0
		dw.indexBytes = 0
		dw.updatedAt = 0
		dw.errMsg = ""
		if dw.cancelScan != nil {
			dw.cancelScan()
			dw.cancelScan = nil
		}
		if dw.cancelWat != nil {
			dw.cancelWat()
			dw.cancelWat = nil
		}
		if dw.idx != nil {
			dw.idx.Close()
			dw.idx = nil
		}
		_ = os.Remove(m.indexPath(letter) + ".delta")
		// In-flight searches may still pin the mapping briefly; try removal now and
		// fall back to a retry loop once the last pin is released.
		if err := os.Remove(m.indexPath(letter)); err != nil && !errors.Is(err, os.ErrNotExist) {
			go m.removeIndexWhenReleased(letter)
		} else {
			_ = os.Remove(m.indexPath(letter) + ".tmp")
		}
		go func() {
			debug.FreeOSMemory()
			if m.onTrimMem != nil {
				m.onTrimMem()
			}
		}()
		return
	}

	// Enabling drive
	dw.enabled = true
	dw.errMsg = ""
	idxFile := m.indexPath(letter)

	if !forceRebuild && (dw.idx != nil && dw.state == "ready" || dw.state == "indexing") {
		return
	}

	// Fast path on startup: load existing .idx directly into mmap (<2ms) + start live watcher
	if !forceRebuild && dw.idx == nil {
		if mapped, err := openMappedIndex(idxFile); err == nil {
			dw.idx = mapped
			dw.state = "ready"
			dw.fileCount = mapped.totalCount()
			dw.indexBytes = mapped.fileBytes
			dw.updatedAt = mapped.builtAt
			m.startWatcherLocked(dw)
			// Serve the checkpoint immediately. Reconcile changes made while the app was closed.
			ctx, cancel := context.WithCancel(context.Background())
			dw.cancelScan = cancel
			skip := m.skipNoise
			go func() {
				select {
				case <-ctx.Done():
					return
				case <-time.After(20 * time.Second):
				}
				m.runScan(ctx, letter, dw.root, idxFile, skip)
			}()
			return
		}
	}

	// Cancel previous scan/watcher and start fresh background index build
	if dw.cancelScan != nil {
		dw.cancelScan()
	}
	if dw.cancelWat != nil {
		dw.cancelWat()
		dw.cancelWat = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	dw.cancelScan = cancel
	dw.state = "indexing"
	m.startWatcherLocked(dw)
	dw.fileCount = 0
	skipNoise := m.skipNoise

	go m.runScan(ctx, letter, dw.root, idxFile, skipNoise)
}

func (m *Manager) startWatcherLocked(dw *driveWorker) {
	if dw.cancelWat != nil {
		dw.cancelWat()
	}
	wCtx, wCancel := context.WithCancel(context.Background())
	dw.cancelWat = wCancel
	letter := dw.letter
	root := dw.root
	skipNoise := m.skipNoise

	onOverflow := func() {
		m.mu.RLock()
		cur := m.drives[letter]
		active := cur != nil && cur.enabled && cur.idx != nil
		m.mu.RUnlock()
		if active && wCtx.Err() == nil {
			// ReadDirectoryChangesW buffer overflow: events were lost, so the delta
			// can no longer be trusted. Rebuild instead of silently drifting stale.
			m.Rebuild(letter)
		}
	}
	go watchDriveSubtree(wCtx, root, func(action uint32, fullPath string) {
		if wCtx.Err() != nil || strings.EqualFold(filepath.Dir(fullPath), m.cacheDir) || skipNoise && shouldSkipPath(fullPath) {
			return
		}
		m.mu.Lock()
		cur := m.drives[letter]
		if cur == nil || !cur.enabled || wCtx.Err() != nil {
			m.mu.Unlock()
			return
		}
		scanning := cur.duringScan != nil
		if scanning {
			cur.duringScan[fullPath] = struct{}{}
		}
		idx := cur.idx
		if idx == nil || !idx.acquire() {
			m.mu.Unlock()
			return
		}
		m.mu.Unlock()
		defer idx.release()

		switch action {
		case fileActionAdded, fileActionRenamedNewName, 3:
			if strings.EqualFold(filepath.Dir(fullPath), filepath.Dir(m.indexPath(letter))) {
				return
			}
			fi, err := os.Stat(fullPath)
			if err != nil || action == 3 && fi.IsDir() {
				return
			}
			n := idx.recordEntry(fullPath, fi.IsDir(), deltaEntry{known: !fi.IsDir(), size: fi.Size(), modified: fi.ModTime().Unix()})
			m.indexVersion.Add(1)
			if n >= 3000 && !scanning {
				m.Rebuild(letter)
			}
		case fileActionRemoved, fileActionRenamedOldName:
			n := idx.recordRemove(fullPath)
			m.indexVersion.Add(1)
			if n >= 3000 && !scanning {
				m.Rebuild(letter)
			}
		}
	}, onOverflow)
}

// removeIndexWhenReleased retries removing the .idx after a drive is disabled,
// because an in-flight query may keep the old mapping open for a few milliseconds.
func (m *Manager) removeIndexWhenReleased(letter string) {
	path := m.indexPath(letter)
	for attempt := 0; attempt < 50; attempt++ {
		m.mu.RLock()
		dw := m.drives[letter]
		active := dw != nil && (dw.enabled || dw.idx != nil)
		closed := m.closed
		m.mu.RUnlock()
		if active || closed {
			return
		}
		if err := os.Remove(path); err == nil || errors.Is(err, os.ErrNotExist) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = os.Remove(path + ".tmp")
	_ = os.Remove(path + ".dirs.tmp")
	_ = os.Remove(path + ".ents.tmp")
}

func (m *Manager) runScan(ctx context.Context, letter, root, idxFile string, skipNoise bool) {
	m.mu.RLock()
	worker := m.drives[letter]
	m.mu.RUnlock()
	if worker == nil {
		return
	}
	worker.scanMu.Lock()
	defer worker.scanMu.Unlock()
	m.mu.Lock()
	if ctx.Err() != nil || !worker.enabled || m.closed {
		m.mu.Unlock()
		return
	}
	worker.duringScan = make(map[string]struct{})
	m.mu.Unlock()
	defer func() { m.mu.Lock(); worker.duringScan = nil; m.mu.Unlock() }()
	writer, err := newStreamingIndexWriter(idxFile)
	if err != nil {
		m.mu.Lock()
		if dw := m.drives[letter]; dw != nil && dw.enabled && ctx.Err() == nil {
			dw.state = "error"
			dw.errMsg = err.Error()
		}
		m.mu.Unlock()
		m.emitStatuses()
		return
	}

	err = streamScanDirectoryTree(ctx, root, skipNoise, writer, func(count int) {
		m.mu.Lock()
		if dw := m.drives[letter]; dw != nil && dw.enabled && dw.state == "indexing" {
			dw.fileCount = count
		}
		m.mu.Unlock()
		m.emitProgress()
	})
	if err != nil {
		writer.Abort()
		if ctx.Err() != nil {
			return
		}
		m.mu.Lock()
		if dw := m.drives[letter]; dw != nil && dw.enabled && ctx.Err() == nil {
			dw.state = "error"
			dw.errMsg = err.Error()
		}
		m.mu.Unlock()
		m.emitStatuses()
		return
	}

	builtAt := time.Now().Unix()

	// Unmap old index (if rebuilding) before atomic rename on Windows
	m.mu.Lock()
	if ctx.Err() != nil {
		m.mu.Unlock()
		writer.Abort()
		return
	}
	if dw := m.drives[letter]; dw != nil && dw.idx != nil {
		dw.idx.Close()
		dw.idx = nil
	}
	m.mu.Unlock()

	if ctx.Err() != nil {
		writer.Abort()
		return
	}

	sizeBytes, _, _, err := writer.Finalize(builtAt)
	if err != nil {
		writer.Abort()
		if ctx.Err() != nil {
			return
		}
		m.mu.Lock()
		if dw := m.drives[letter]; dw != nil && dw.enabled && ctx.Err() == nil {
			dw.state = "error"
			dw.errMsg = err.Error()
		}
		m.mu.Unlock()
		m.emitStatuses()
		return
	}

	mapped, err := openMappedIndex(idxFile)
	if err != nil {
		m.mu.Lock()
		if dw := m.drives[letter]; dw != nil && dw.enabled && ctx.Err() == nil {
			dw.state = "error"
			dw.errMsg = err.Error()
		}
		m.mu.Unlock()
		m.emitStatuses()
		return
	}

	m.mu.Lock()
	dw := m.drives[letter]
	if dw == nil || !dw.enabled || ctx.Err() != nil || m.closed {
		workerEnabled := dw != nil && dw.enabled
		mapped.Close()
		if !workerEnabled {
			_ = os.Remove(idxFile)
		}
		m.mu.Unlock()
		return
	}
	for path := range dw.duringScan {
		fi, e := os.Stat(path)
		if errors.Is(e, os.ErrNotExist) {
			mapped.recordRemove(path)
		} else if e == nil {
			mapped.recordEntry(path, fi.IsDir(), deltaEntry{size: fi.Size(), modified: fi.ModTime().Unix(), known: !fi.IsDir()})
		}
	}
	dw.duringScan = nil
	dw.idx = mapped
	dw.state = "ready"
	dw.fileCount = mapped.totalCount()
	dw.indexBytes = sizeBytes
	dw.updatedAt = builtAt
	dw.errMsg = ""
	if dw.cancelWat == nil {
		m.startWatcherLocked(dw)
	}
	m.mu.Unlock()

	// Aggressively hand scan heap back to Windows right after building the mmap file!
	debug.FreeOSMemory()
	if m.onTrimMem != nil {
		m.onTrimMem()
	}
	m.emitStatuses()
}

func (m *Manager) emitStatuses() {
	m.indexVersion.Add(1)
	m.emitProgress()
}
func (m *Manager) emitProgress() {
	if m.onChanged != nil {
		m.onChanged(m.Statuses())
	}
}

func (m *Manager) cacheLookup(key string) (DriveSearchResponse, bool) {
	m.cacheMu.Lock()
	defer m.cacheMu.Unlock()
	entry, ok := m.searchCache[key]
	if !ok {
		return DriveSearchResponse{}, false
	}
	return entry.resp, true
}

func (m *Manager) cacheStore(key string, resp DriveSearchResponse) {
	m.cacheMu.Lock()
	defer m.cacheMu.Unlock()
	if m.searchCache == nil {
		m.searchCache = make(map[string]searchCacheEntry, searchCacheLimit)
	}
	if len(m.searchCache) >= searchCacheLimit {
		m.searchCache = make(map[string]searchCacheEntry, searchCacheLimit)
	}
	m.searchCache[key] = searchCacheEntry{resp: resp}
}

// streamScanDirectoryTree walks root with bounded concurrency (4 workers) and streams
// each directory batch straight to disk so peak Go heap stays tiny even on 2M+ file drives.
func streamScanDirectoryTree(ctx context.Context, root string, skipNoise bool, writer *streamingIndexWriter, onProgress func(int)) error {
	var (
		mu       sync.Mutex
		pending  = []string{filepath.Clean(root)}
		active   = 0
		count    atomic.Int64
		lastEmit atomic.Int64
		writeErr error
	)
	cond := sync.NewCond(&mu)

	const workers = 4
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				for len(pending) == 0 && active > 0 && ctx.Err() == nil && writeErr == nil {
					cond.Wait()
				}
				if ctx.Err() != nil || writeErr != nil || (len(pending) == 0 && active == 0) {
					mu.Unlock()
					return
				}
				dir := pending[len(pending)-1]
				pending = pending[:len(pending)-1]
				active++
				mu.Unlock()

				dirEntries, err := os.ReadDir(dir)
				if err == nil && len(dirEntries) > 0 {
					var subDirs []string
					local := make([]rawEntry, 0, len(dirEntries))

					for _, de := range dirEntries {
						name := de.Name()
						if name == "" || name == "." || name == ".." {
							continue
						}
						isDir := de.IsDir()
						if isDir && de.Type()&os.ModeSymlink != 0 {
							continue
						}
						full := joinWinPath(dir, name)
						if isDir && skipNoise && shouldSkipDir(name, full) {
							continue
						}
						entry := rawEntry{isDir: isDir, name: name}
						if fi, e := de.Info(); e == nil {
							entry.known = !isDir
							entry.size = fi.Size()
							entry.modified = fi.ModTime().Unix()
						}
						local = append(local, entry)
						if isDir {
							subDirs = append(subDirs, full)
						}
					}

					if len(local) > 0 {
						if err := writer.WriteDirBatch(dir, local); err != nil {
							mu.Lock()
							if writeErr == nil {
								writeErr = err
							}
							cond.Broadcast()
							mu.Unlock()
						} else {
							n := count.Add(int64(len(local)))
							now := time.Now().UnixMilli()
							prev := lastEmit.Load()
							if onProgress != nil && now-prev >= 280 && lastEmit.CompareAndSwap(prev, now) {
								onProgress(int(n))
							}
						}
					}
					if len(subDirs) > 0 {
						mu.Lock()
						pending = append(pending, subDirs...)
						mu.Unlock()
					}
				}

				mu.Lock()
				active--
				cond.Broadcast()
				mu.Unlock()
			}
		}()
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			mu.Lock()
			cond.Broadcast()
			mu.Unlock()
		case <-done:
		}
	}()

	wg.Wait()
	close(done)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return writeErr
}

// scanDirectoryTree collects entries in memory (kept for small unit tests).
func scanDirectoryTree(ctx context.Context, root string, skipNoise bool, onProgress func(int)) ([]string, []rawEntry, error) {
	var (
		mu       sync.Mutex
		dirs     = make([]string, 0, 16384)
		entries  = make([]rawEntry, 0, 131072)
		pending  = []string{filepath.Clean(root)}
		active   = 0
		count    atomic.Int64
		lastEmit atomic.Int64
	)
	cond := sync.NewCond(&mu)

	const workers = 4
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				for len(pending) == 0 && active > 0 && ctx.Err() == nil {
					cond.Wait()
				}
				if ctx.Err() != nil || (len(pending) == 0 && active == 0) {
					mu.Unlock()
					return
				}
				dir := pending[len(pending)-1]
				pending = pending[:len(pending)-1]
				active++
				mu.Unlock()

				dirEntries, err := os.ReadDir(dir)
				if err == nil && len(dirEntries) > 0 {
					var subDirs []string
					local := make([]rawEntry, 0, len(dirEntries))

					mu.Lock()
					dirID := uint32(len(dirs))
					dirs = append(dirs, dir)
					mu.Unlock()

					for _, de := range dirEntries {
						name := de.Name()
						if name == "" || name == "." || name == ".." {
							continue
						}
						isDir := de.IsDir()
						// Skip reparse points/symlinks to prevent infinite directory loops
						if isDir && de.Type()&os.ModeSymlink != 0 {
							continue
						}
						full := joinWinPath(dir, name)
						if isDir && skipNoise && shouldSkipDir(name, full) {
							continue
						}
						local = append(local, rawEntry{
							dirID: dirID,
							isDir: isDir,
							name:  name,
						})
						if isDir {
							subDirs = append(subDirs, full)
						}
					}

					if len(local) > 0 {
						mu.Lock()
						entries = append(entries, local...)
						if len(subDirs) > 0 {
							pending = append(pending, subDirs...)
						}
						mu.Unlock()

						n := count.Add(int64(len(local)))
						now := time.Now().UnixMilli()
						prev := lastEmit.Load()
						if onProgress != nil && now-prev >= 280 && lastEmit.CompareAndSwap(prev, now) {
							onProgress(int(n))
						}
					} else if len(subDirs) > 0 {
						mu.Lock()
						pending = append(pending, subDirs...)
						mu.Unlock()
					}
				}

				mu.Lock()
				active--
				cond.Broadcast()
				mu.Unlock()
			}
		}()
	}

	// Wake workers immediately if cancelled
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			mu.Lock()
			cond.Broadcast()
			mu.Unlock()
		case <-done:
		}
	}()

	wg.Wait()
	close(done)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	return dirs, entries, nil
}

var noiseDirNames = map[string]bool{
	"node_modules":              true,
	".git":                      true,
	".hg":                       true,
	".svn":                      true,
	"$recycle.bin":              true,
	"system volume information": true,
	"winsxs":                    true,
	"softwaredistribution":      true,
	"__pycache__":               true,
	".venv":                     true,
	"venv":                      true,
	"site-packages":             true,
	".gradle":                   true,
	".m2":                       true,
	".cargo":                    true,
	".rustup":                   true,
	".pnpm-store":               true,
	"pnpm-store":                true,
	".npm":                      true,
	".next":                     true,
	".nuxt":                     true,
	".cache":                    true,
	"cache":                     true,
	"caches":                    true,
	"code cache":                true,
	"gpucache":                  true,
	"shadercache":               true,
	"dxcache":                   true,
	"nv_cache":                  true,
	"dawncache":                 true,
	"grshadercache":             true,
	"ebwebview":                 true,
	"webview2":                  true,
	"indexeddb":                 true,
	"service worker":            true,
	"blob_storage":              true,
	"local storage":             true,
	"session storage":           true,
	"crashdumps":                true,
	"package cache":             true,
	"packagecache":              true,
	"windowsapps":               true,
	"msocache":                  true,
	"perflogs":                  true,
	"recovery":                  true,
}

var noisePathFragments = []string{
	`\windows\servicing`,
	`\windows\assembly`,
	`\windows\installer`,
	`\windows\temp`,
	`\appdata\local\temp`,
	`\appdata\local\packages`,
	`\appdata\local\microsoft\edge\user data`,
	`\appdata\local\google\chrome\user data`,
	`\programdata\microsoft\windows defender`,
	`\go\pkg\mod`,
	`\steamapps\shadercache`,
	`\steamapps\temp`,
}

func shouldSkipDir(baseName, fullPath string) bool {
	lb := strings.ToLower(baseName)
	if noiseDirNames[lb] || strings.HasPrefix(lb, ".edge-profile") || strings.HasPrefix(lb, ".chrome-profile") {
		return true
	}
	lp := strings.ToLower(fullPath)
	for _, frag := range noisePathFragments {
		if strings.HasSuffix(lp, frag) {
			return true
		}
	}
	return false
}

func shouldSkipPath(fullPath string) bool {
	lp := strings.ToLower(fullPath)
	for _, frag := range noisePathFragments {
		if strings.Contains(lp, frag) {
			return true
		}
	}
	parts := strings.Split(lp, `\`)
	for _, seg := range parts {
		if noiseDirNames[seg] {
			return true
		}
	}
	return false
}

func normalizeLetter(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 0 {
		return ""
	}
	ch := s[0]
	if ch >= 'a' && ch <= 'z' {
		ch -= 'a' - 'A'
	}
	if ch < 'A' || ch > 'Z' {
		return ""
	}
	return string(ch)
}

// Bound waiting batches as well as active reads if an OS call stalls.
var refinementSlots = make(chan struct{}, 2)

// RefineApplications enriches a private copy only. The manager's cached response
// can be in use by a newer search while Windows is still reading PE resources.
func RefineApplications(resp DriveSearchResponse, aborted func() bool) (DriveSearchResponse, bool) {
	if aborted() || len(resp.Items) == 0 || resp.refined != nil && resp.refined.Load() != nil {
		return DriveSearchResponse{}, false
	}
	select {
	case refinementSlots <- struct{}{}:
		defer func() { <-refinementSlots }()
	default:
		return DriveSearchResponse{}, false
	}
	resp.Items = slices.Clone(resp.Items)
	enrichDriveAppIdentities(resp.Items, true, aborted)
	if aborted() {
		return DriveSearchResponse{}, false
	}
	if resp.refined != nil {
		items := resp.Items
		resp.refined.CompareAndSwap(nil, &items)
	}
	return resp, true
}

// Limit outstanding OS reads even when a new request supersedes a blocked one.
var identitySlots = make(chan struct{}, 4)

// enrichDriveAppIdentities flags helper/update/uninstaller binaries by name (cheap,
// always done) and, only when enrich is true, annotates the final top-K executable
// matches with app identity (cached by path+mtime). Callers skip enrich when the
// query cannot collide with a desktop app, so file/folder searches never touch PE
// version resources. A small worker pool keeps cold metadata reads bounded.
func enrichDriveAppIdentities(items []DriveSearchItem, enrich bool, aborted func() bool) {
	if len(items) == 0 {
		return
	}
	var candidates []int
	for i := range items {
		it := &items[i]
		if it.IsDir {
			continue
		}
		ext := strings.ToLower(filepath.Ext(it.Name))
		if ext != ".exe" && ext != ".com" && ext != ".msi" {
			continue
		}
		if ext != ".msi" && appidentity.IsHelperExe(it.Name) {
			it.Helper = true
			continue
		}
		if enrich && it.App == nil {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return
	}
	workers := min(runtime.GOMAXPROCS(0), cap(identitySlots), len(candidates))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			identitySlots <- struct{}{}
			defer func() { <-identitySlots }()
			for i := w; i < len(candidates); i += workers {
				if aborted() {
					return
				}
				idx := candidates[i]
				it := &items[idx]
				it.App = appidentity.ForExecutable(it.Path)
			}
		}()
	}
	wg.Wait()
}

func badgeColorForDriveExt(ext string, isDir bool) string {
	if isDir {
		return "#3B82F6"
	}
	switch ext {
	case ".pdf":
		return "#EF4444"
	case ".doc", ".docx", ".rtf":
		return "#2563EB"
	case ".xls", ".xlsx", ".csv":
		return "#10B981"
	case ".ppt", ".pptx":
		return "#EA580C"
	case ".md", ".txt", ".log":
		return "#0EA5E9"
	case ".go", ".ts", ".tsx", ".js", ".py", ".rs", ".java", ".cpp", ".c", ".html", ".css", ".json", ".yaml", ".yml":
		return "#06B6D4"
	case ".zip", ".rar", ".7z", ".tar", ".gz":
		return "#F59E0B"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".ico":
		return "#8B5CF6"
	case ".mp4", ".mkv", ".mov", ".avi", ".webm":
		return "#6366F1"
	case ".mp3", ".flac", ".wav":
		return "#EC4899"
	case ".exe", ".msi", ".lnk", ".bat", ".ps1":
		return "#475569"
	default:
		return "#64748B"
	}
}
