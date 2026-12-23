//go:build windows

package driveindex

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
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
	ID            string `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Dir           string `json:"dir"`
	Drive         string `json:"drive"`
	Ext           string `json:"ext"`
	IsDir         bool   `json:"isDir"`
	BadgeColor    string `json:"badgeColor"`
	Score         int    `json:"score"`
	HighlightFrom int    `json:"highlightFrom"`
	HighlightTo   int    `json:"highlightTo"`
}

// DriveSearchResponse wraps ranked full-disk search matches across all enabled drives.
type DriveSearchResponse struct {
	Items         []DriveSearchItem `json:"items"`
	Total         int               `json:"total"`
	Query         string            `json:"query"`
	EnabledDrives []string          `json:"enabledDrives"`
	DurationMs    float64           `json:"durationMs"`
}

type driveWorker struct {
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
type Manager struct {
	cacheDir  string
	onChanged func([]DriveStatus)
	onTrimMem func()

	mu        sync.RWMutex
	skipNoise bool
	drives    map[string]*driveWorker
	fixedInfo []FixedDriveInfo
	closed    bool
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
// If a valid .idx already exists on disk, it memory-maps immediately (<2ms) without rescanning!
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
func (m *Manager) Search(rawQuery string, limit int) DriveSearchResponse {
	start := time.Now()
	q := strings.ToLower(strings.TrimSpace(rawQuery))
	if limit <= 0 || limit > 200 {
		limit = 80
	}

	m.mu.RLock()
	type readyPair struct {
		letter string
		idx    *mappedIndex
	}
	var ready []readyPair
	var enabledLetters []string
	for _, fi := range m.fixedInfo {
		dw := m.drives[fi.Letter]
		if dw != nil && dw.enabled {
			enabledLetters = append(enabledLetters, fi.Letter)
			if dw.idx != nil {
				ready = append(ready, readyPair{letter: fi.Letter, idx: dw.idx})
			}
		}
	}
	m.mu.RUnlock()

	if q == "" || len(ready) == 0 {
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
			cands, hits := rp.idx.search(tokens, limit)
			parts[i] = partRes{letter: rp.letter, items: cands, hits: hits}
		}(i, rp)
	}
	wg.Wait()

	totalHits := 0
	all := make([]DriveSearchItem, 0, limit)
	for _, pr := range parts {
		totalHits += pr.hits
		for _, c := range pr.items {
			extRaw := strings.ToLower(filepath.Ext(c.name))
			extClean := "DIR"
			if !c.isDir {
				extClean = strings.ToUpper(strings.TrimPrefix(extRaw, "."))
				if r := []rune(extClean); len(r) > 4 {
					extClean = string(r[:4])
				}
				if extClean == "" {
					extClean = "FILE"
				}
			}
			all = append(all, DriveSearchItem{
				ID:            "disk:" + c.path,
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
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}
		if c := cmp.Compare(len(a.Name), len(b.Name)); c != 0 {
			return c
		}
		return cmp.Compare(a.Path, b.Path)
	})
	if len(all) > limit {
		all = all[:limit]
	}

	return DriveSearchResponse{
		Items:         all,
		Total:         totalHits,
		Query:         rawQuery,
		EnabledDrives: enabledLetters,
		DurationMs:    float64(time.Since(start).Microseconds()) / 1000.0,
	}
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
		_ = os.Remove(m.indexPath(letter))
		_ = os.Remove(m.indexPath(letter) + ".tmp")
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

	if !forceRebuild && dw.idx != nil && dw.state == "ready" {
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

	go watchDriveSubtree(wCtx, root, func(action uint32, fullPath string) {
		if skipNoise && shouldSkipPath(fullPath) {
			return
		}
		m.mu.RLock()
		cur := m.drives[letter]
		var idx *mappedIndex
		if cur != nil && cur.enabled {
			idx = cur.idx
		}
		m.mu.RUnlock()
		if idx == nil {
			return
		}

		switch action {
		case fileActionAdded, fileActionRenamedNewName:
			fi, err := os.Stat(fullPath)
			isDir := err == nil && fi.IsDir()
			if idx.recordAdd(fullPath, isDir) >= 3000 {
				m.Rebuild(letter)
			}
		case fileActionRemoved, fileActionRenamedOldName:
			if idx.recordRemove(fullPath) >= 3000 {
				m.Rebuild(letter)
			}
		}
	})
}

func (m *Manager) runScan(ctx context.Context, letter, root, idxFile string, skipNoise bool) {
	writer, err := newStreamingIndexWriter(idxFile)
	if err != nil {
		m.mu.Lock()
		if dw := m.drives[letter]; dw != nil && dw.enabled {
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
		m.emitStatuses()
	})
	if err != nil {
		writer.Abort()
		if ctx.Err() != nil {
			return
		}
		m.mu.Lock()
		if dw := m.drives[letter]; dw != nil && dw.enabled {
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
		if dw := m.drives[letter]; dw != nil && dw.enabled {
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
		if dw := m.drives[letter]; dw != nil && dw.enabled {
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
		m.mu.Unlock()
		mapped.Close()
		if dw == nil || !dw.enabled {
			_ = os.Remove(idxFile)
		}
		return
	}
	dw.idx = mapped
	dw.state = "ready"
	dw.fileCount = mapped.totalCount()
	dw.indexBytes = sizeBytes
	dw.updatedAt = builtAt
	dw.errMsg = ""
	m.startWatcherLocked(dw)
	m.mu.Unlock()

	// Aggressively hand scan heap back to Windows right after building the mmap file!
	debug.FreeOSMemory()
	if m.onTrimMem != nil {
		m.onTrimMem()
	}
	m.emitStatuses()
}

func (m *Manager) emitStatuses() {
	if m.onChanged != nil {
		m.onChanged(m.Statuses())
	}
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
						local = append(local, rawEntry{
							isDir: isDir,
							name:  name,
						})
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
