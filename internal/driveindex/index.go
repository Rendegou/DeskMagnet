//go:build windows

package driveindex

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// DMIDX002 adds fixed chunk offsets in the header so multi-core search scans the mmap
// entry arena in parallel with zero allocations.
var indexMagic = [8]byte{'D', 'M', 'I', 'D', 'X', '0', '0', '2'}

const (
	numSearchChunks = 8
	headerSize      = 40 + numSearchChunks*8 // 104 bytes
	flagIsDir       = 1 << 0
)

type rawEntry struct {
	dirID uint32
	isDir bool
	name  string
}

type deltaEntry struct {
	name  string
	dir   string
	path  string
	isDir bool
}

// mappedIndex provides zero-GC parallel sequential search over a memory-mapped .idx file
// plus a lightweight in-memory delta overlay for live filesystem additions/removals.
type mappedIndex struct {
	view          *mappedView
	dirCount      uint32
	entryCount    uint32
	dirOffsets    []uint32 // byte offset of each dir record inside view.data (4 bytes per dir)
	entryTableOff uint64
	chunkOffsets  [numSearchChunks]uint64
	builtAt       int64
	fileBytes     int64

	deltaMu sync.RWMutex
	added   map[string]deltaEntry // lowercased full path -> entry
	removed map[string]bool       // lowercased full path -> deleted
}

// streamingIndexWriter writes directory and entry records directly to temporary buffered
// files during scanning so peak Go heap stays minimal even on multi-million-file drives.
type streamingIndexWriter struct {
	mu          sync.Mutex
	finalPath   string
	dirTmpPath  string
	entTmpPath  string
	dirFile     *os.File
	entFile     *os.File
	dirBuf      *bufio.Writer
	entBuf      *bufio.Writer
	dirCount    uint32
	entryCount  uint32
	dirBytes    uint64
	entBytes    uint64
	recOffs     []uint64 // sampled entry byte offsets for balanced parallel search chunks
	sampleStep  uint32
}

func newStreamingIndexWriter(finalPath string) (*streamingIndexWriter, error) {
	if err := os.MkdirAll(filepath.Dir(finalPath), 0o755); err != nil {
		return nil, err
	}
	dirTmp := finalPath + ".dirs.tmp"
	entTmp := finalPath + ".ents.tmp"
	df, err := os.OpenFile(dirTmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	ef, err := os.OpenFile(entTmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		df.Close()
		os.Remove(dirTmp)
		return nil, err
	}
	return &streamingIndexWriter{
		finalPath:  finalPath,
		dirTmpPath: dirTmp,
		entTmpPath: entTmp,
		dirFile:    df,
		entFile:    ef,
		dirBuf:     bufio.NewWriterSize(df, 128*1024),
		entBuf:     bufio.NewWriterSize(ef, 256*1024),
		recOffs:    make([]uint64, 0, 256),
		sampleStep: 1024,
	}, nil
}

func (w *streamingIndexWriter) Abort() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dirFile != nil {
		_ = w.dirFile.Close()
		w.dirFile = nil
	}
	if w.entFile != nil {
		_ = w.entFile.Close()
		w.entFile = nil
	}
	_ = os.Remove(w.dirTmpPath)
	_ = os.Remove(w.entTmpPath)
	_ = os.Remove(w.finalPath + ".tmp")
}

// WriteDirBatch appends one directory record and all its direct child entries atomically.
func (w *streamingIndexWriter) WriteDirBatch(dir string, children []rawEntry) error {
	if !utf8.ValidString(dir) {
		dir = strings.ToValidUTF8(dir, "")
	}
	if len(dir) > 65535 {
		dir = dir[:65535]
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	dirID := w.dirCount
	var hdr [8]byte
	binary.LittleEndian.PutUint16(hdr[:2], uint16(len(dir)))
	if _, err := w.dirBuf.Write(hdr[:2]); err != nil {
		return err
	}
	if _, err := w.dirBuf.WriteString(dir); err != nil {
		return err
	}
	w.dirBytes += 2 + uint64(len(dir))
	w.dirCount++

	for i := range children {
		name := children[i].name
		if name == "" {
			continue
		}
		if !utf8.ValidString(name) {
			name = strings.ToValidUTF8(name, "")
		}
		if len(name) > 65535 {
			name = name[:65535]
		}
		if w.entryCount%w.sampleStep == 0 {
			w.recOffs = append(w.recOffs, w.entBytes)
			// Keep sample slice bounded to <= 512 offsets regardless of total drive size
			if len(w.recOffs) >= 512 {
				compact := make([]uint64, 0, 256)
				for j := 0; j < len(w.recOffs); j += 2 {
					compact = append(compact, w.recOffs[j])
				}
				w.recOffs = compact
				w.sampleStep *= 2
			}
		}

		binary.LittleEndian.PutUint32(hdr[0:4], dirID)
		flags := byte(0)
		if children[i].isDir {
			flags |= flagIsDir
		}
		hdr[4] = flags
		binary.LittleEndian.PutUint16(hdr[5:7], uint16(len(name)))
		if _, err := w.entBuf.Write(hdr[:7]); err != nil {
			return err
		}
		if _, err := w.entBuf.WriteString(name); err != nil {
			return err
		}
		w.entBytes += 7 + uint64(len(name))
		w.entryCount++
	}
	return nil
}

// Finalize stitches header + dirs + entries into finalPath atomically.
func (w *streamingIndexWriter) Finalize(builtAt int64) (int64, uint32, uint32, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if err := w.dirBuf.Flush(); err != nil {
		return 0, 0, 0, err
	}
	if err := w.entBuf.Flush(); err != nil {
		return 0, 0, 0, err
	}
	_ = w.dirFile.Close()
	_ = w.entFile.Close()
	w.dirFile = nil
	w.entFile = nil

	defer os.Remove(w.dirTmpPath)
	defer os.Remove(w.entTmpPath)

	dirTableOff := uint64(headerSize)
	entryTableOff := dirTableOff + w.dirBytes
	totalSize := entryTableOff + w.entBytes

	var chunks [numSearchChunks]uint64
	chunks[0] = entryTableOff
	for i := 1; i < numSearchChunks; i++ {
		if len(w.recOffs) > i {
			sampleIdx := (i * len(w.recOffs)) / numSearchChunks
			chunks[i] = entryTableOff + w.recOffs[sampleIdx]
		} else {
			chunks[i] = totalSize
		}
	}

	tmpOut := w.finalPath + ".tmp"
	out, err := os.OpenFile(tmpOut, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, 0, 0, err
	}

	var hdr [headerSize]byte
	copy(hdr[0:8], indexMagic[:])
	binary.LittleEndian.PutUint32(hdr[8:12], w.dirCount)
	binary.LittleEndian.PutUint32(hdr[12:16], w.entryCount)
	binary.LittleEndian.PutUint64(hdr[16:24], dirTableOff)
	binary.LittleEndian.PutUint64(hdr[24:32], entryTableOff)
	binary.LittleEndian.PutUint64(hdr[32:40], uint64(builtAt))
	for i := range numSearchChunks {
		off := 40 + i*8
		binary.LittleEndian.PutUint64(hdr[off:off+8], chunks[i])
	}

	bw := bufio.NewWriterSize(out, 512*1024)
	if _, err := bw.Write(hdr[:]); err != nil {
		out.Close()
		os.Remove(tmpOut)
		return 0, 0, 0, err
	}

	copyFile := func(srcPath string) error {
		sf, err := os.Open(srcPath)
		if err != nil {
			return err
		}
		defer sf.Close()
		_, err = io.Copy(bw, sf)
		return err
	}

	if err := copyFile(w.dirTmpPath); err != nil {
		out.Close()
		os.Remove(tmpOut)
		return 0, 0, 0, err
	}
	if err := copyFile(w.entTmpPath); err != nil {
		out.Close()
		os.Remove(tmpOut)
		return 0, 0, 0, err
	}
	if err := bw.Flush(); err != nil {
		out.Close()
		os.Remove(tmpOut)
		return 0, 0, 0, err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmpOut)
		return 0, 0, 0, err
	}

	_ = os.Remove(w.finalPath)
	if err := os.Rename(tmpOut, w.finalPath); err != nil {
		os.Remove(tmpOut)
		return 0, 0, 0, err
	}
	return int64(totalSize), w.dirCount, w.entryCount, nil
}

// writeIndexFile is a convenience helper used by unit tests to build an .idx directly from slices.
func writeIndexFile(path string, dirs []string, entries []rawEntry, builtAt int64) (int64, error) {
	w, err := newStreamingIndexWriter(path)
	if err != nil {
		return 0, err
	}
	byDir := make([][]rawEntry, len(dirs))
	for _, e := range entries {
		if int(e.dirID) < len(byDir) {
			byDir[e.dirID] = append(byDir[e.dirID], e)
		}
	}
	for i, d := range dirs {
		if err := w.WriteDirBatch(d, byDir[i]); err != nil {
			w.Abort()
			return 0, err
		}
	}
	size, _, _, err := w.Finalize(builtAt)
	if err != nil {
		w.Abort()
		return 0, err
	}
	return size, nil
}

func openMappedIndex(path string) (*mappedIndex, error) {
	view, err := openMappedView(path)
	if err != nil {
		return nil, err
	}
	data := view.data
	if len(data) < headerSize || !bytes.Equal(data[0:8], indexMagic[:]) {
		view.Close()
		return nil, errors.New("corrupt or unsupported index header")
	}

	dirCount := binary.LittleEndian.Uint32(data[8:12])
	entryCount := binary.LittleEndian.Uint32(data[12:16])
	dirTableOff := binary.LittleEndian.Uint64(data[16:24])
	entryTableOff := binary.LittleEndian.Uint64(data[24:32])
	builtAt := int64(binary.LittleEndian.Uint64(data[32:40]))

	if dirTableOff < headerSize || entryTableOff < dirTableOff || entryTableOff > uint64(len(data)) {
		view.Close()
		return nil, errors.New("invalid index table offsets")
	}

	var chunks [numSearchChunks]uint64
	for i := range numSearchChunks {
		off := 40 + i*8
		v := binary.LittleEndian.Uint64(data[off : off+8])
		if v < entryTableOff || v > uint64(len(data)) {
			v = uint64(len(data))
		}
		chunks[i] = v
	}
	chunks[0] = entryTableOff

	// Lightweight 4-byte offset table into the mmap directory table (no string copies!)
	dirOffsets := make([]uint32, 0, dirCount)
	pos := dirTableOff
	for range dirCount {
		if pos+2 > entryTableOff {
			view.Close()
			return nil, errors.New("truncated directory table")
		}
		dirOffsets = append(dirOffsets, uint32(pos))
		dLen := uint64(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2 + dLen
		if pos > entryTableOff {
			view.Close()
			return nil, errors.New("truncated directory entry")
		}
	}

	return &mappedIndex{
		view:          view,
		dirCount:      dirCount,
		entryCount:    entryCount,
		dirOffsets:    dirOffsets,
		entryTableOff: entryTableOff,
		chunkOffsets:  chunks,
		builtAt:       builtAt,
		fileBytes:     int64(len(data)),
		added:         map[string]deltaEntry{},
		removed:       map[string]bool{},
	}, nil
}

func (idx *mappedIndex) Close() {
	if idx == nil {
		return
	}
	idx.view.Close()
	idx.dirOffsets = nil
}

func (idx *mappedIndex) dirBytes(dirID uint32) []byte {
	if int(dirID) >= len(idx.dirOffsets) {
		return nil
	}
	off := uint64(idx.dirOffsets[dirID])
	data := idx.view.data
	if off+2 > uint64(len(data)) {
		return nil
	}
	n := uint64(binary.LittleEndian.Uint16(data[off : off+2]))
	if off+2+n > uint64(len(data)) {
		return nil
	}
	return data[off+2 : off+2+n]
}

func (idx *mappedIndex) recordAdd(fullPath string, isDir bool) int {
	key := strings.ToLower(fullPath)
	name := filepath.Base(fullPath)
	dir := filepath.Dir(fullPath)
	idx.deltaMu.Lock()
	delete(idx.removed, key)
	idx.added[key] = deltaEntry{
		name:  name,
		dir:   dir,
		path:  fullPath,
		isDir: isDir,
	}
	n := len(idx.added) + len(idx.removed)
	idx.deltaMu.Unlock()
	return n
}

func (idx *mappedIndex) recordRemove(fullPath string) int {
	key := strings.ToLower(fullPath)
	idx.deltaMu.Lock()
	delete(idx.added, key)
	idx.removed[key] = true
	n := len(idx.added) + len(idx.removed)
	idx.deltaMu.Unlock()
	return n
}

func (idx *mappedIndex) totalCount() int {
	idx.deltaMu.RLock()
	delta := len(idx.added) - len(idx.removed)
	idx.deltaMu.RUnlock()
	c := int(idx.entryCount) + delta
	if c < 0 {
		return 0
	}
	return c
}

type searchCandidate struct {
	name  string
	dir   string
	path  string
	isDir bool
	score int
	hlA   int
	hlB   int
}

// search scans the memory-mapped entry stream in parallel across CPU cores with
// per-directory memoization and zero heap allocations on non-matching entries.
func (idx *mappedIndex) search(tokens [][]byte, limit int) (matches []searchCandidate, totalHits int) {
	if idx == nil || idx.view == nil || len(tokens) == 0 {
		return nil, 0
	}
	if limit <= 0 {
		limit = 60
	}

	idx.deltaMu.RLock()
	hasRemoved := len(idx.removed) > 0
	var removedSnap map[string]bool
	if hasRemoved {
		removedSnap = idx.removed
	}
	addedList := make([]deltaEntry, 0, len(idx.added))
	for _, ae := range idx.added {
		addedList = append(addedList, ae)
	}
	idx.deltaMu.RUnlock()

	seenDelta := make(map[string]bool, len(addedList))
	out := make([]searchCandidate, 0, limit*2)

	// 1. Scan live delta additions first
	for i := range addedList {
		ae := &addedList[i]
		seenDelta[strings.ToLower(ae.path)] = true
		sc, hlA, hlB := scoreBytes([]byte(ae.name), []byte(ae.dir), tokens)
		if sc <= 0 {
			continue
		}
		totalHits++
		out = append(out, searchCandidate{
			name:  ae.name,
			dir:   ae.dir,
			path:  ae.path,
			isDir: ae.isDir,
			score: sc + 15,
			hlA:   hlA,
			hlB:   hlB,
		})
	}

	// 2. Parallel chunk scan over the mmap byte arena
	dataLen := uint64(len(idx.view.data))
	type chunkRange struct{ start, end uint64 }
	var ranges []chunkRange
	for i := range numSearchChunks {
		s := idx.chunkOffsets[i]
		e := dataLen
		if i+1 < numSearchChunks {
			e = idx.chunkOffsets[i+1]
		}
		if s < e && s < dataLen {
			ranges = append(ranges, chunkRange{s, min(e, dataLen)})
		}
	}

	if len(ranges) == 1 || runtime.GOMAXPROCS(0) <= 1 {
		for _, rg := range ranges {
			cands, hits := idx.scanChunk(rg.start, rg.end, tokens, limit, hasRemoved, removedSnap, seenDelta)
			totalHits += hits
			out = append(out, cands...)
		}
	} else {
		type chunkResult struct {
			cands []searchCandidate
			hits  int
		}
		results := make([]chunkResult, len(ranges))
		var wg sync.WaitGroup
		for i, rg := range ranges {
			wg.Add(1)
			go func(i int, rg chunkRange) {
				defer wg.Done()
				c, h := idx.scanChunk(rg.start, rg.end, tokens, limit, hasRemoved, removedSnap, seenDelta)
				results[i] = chunkResult{cands: c, hits: h}
			}(i, rg)
		}
		wg.Wait()
		for i := range results {
			totalHits += results[i].hits
			out = append(out, results[i].cands...)
		}
	}

	slices.SortStableFunc(out, func(a, b searchCandidate) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		if c := cmp.Compare(len(a.name), len(b.name)); c != 0 {
			return c
		}
		return cmp.Compare(a.path, b.path)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, totalHits
}

func (idx *mappedIndex) scanChunk(
	startOff, endOff uint64,
	tokens [][]byte,
	limit int,
	hasRemoved bool,
	removedSnap map[string]bool,
	seenDelta map[string]bool,
) ([]searchCandidate, int) {
	data := idx.view.data
	pos := startOff
	tok0 := tokens[0]
	multiTok := len(tokens) > 1
	capHits := max(limit*2, 80)
	out := make([]searchCandidate, 0, min(capHits, 64))
	totalHits := 0

	// Memoize directory-level token matching across consecutive files in the same dirID!
	// Cuts multi-token search work by ~10x with zero allocations.
	var (
		cachedDirID     uint32 = ^uint32(0)
		cachedDirBytes  []byte
		cachedDirMask   uint64 // bit i set if cachedDirBytes contains tokens[i]
		cachedDirDepth  int
		useDirMask      = multiTok && len(tokens) <= 64
	)

	for pos+7 <= endOff {
		dirID := binary.LittleEndian.Uint32(data[pos : pos+4])
		flags := data[pos+4]
		nameLen := uint64(binary.LittleEndian.Uint16(data[pos+5 : pos+7]))
		pos += 7
		if pos+nameLen > endOff {
			break
		}
		nameBytes := data[pos : pos+nameLen]
		pos += nameLen

		if !multiTok {
			if indexFoldBytes(nameBytes, tok0) < 0 {
				continue
			}
			if dirID != cachedDirID {
				cachedDirID = dirID
				cachedDirBytes = idx.dirBytes(dirID)
				cachedDirDepth = min(bytes.Count(cachedDirBytes, []byte{'\\'})*4, 40)
			}
			sc, hlA, hlB := scoreSingleToken(nameBytes, tok0, cachedDirDepth)
			totalHits++
			addCandidate(&out, capHits, cachedDirBytes, nameBytes, flags&flagIsDir != 0, sc, hlA, hlB, hasRemoved, removedSnap, seenDelta)
			continue
		}

		// Multi-token path with O(1)-amortized directory match mask
		if dirID != cachedDirID {
			cachedDirID = dirID
			cachedDirBytes = idx.dirBytes(dirID)
			cachedDirDepth = min(bytes.Count(cachedDirBytes, []byte{'\\'})*4, 40)
			cachedDirMask = 0
			if useDirMask {
				for ti, tok := range tokens {
					if indexFoldBytes(cachedDirBytes, tok) >= 0 {
						cachedDirMask |= 1 << uint(ti)
					}
				}
			}
		}

		// Fast reject: if token 0 isn't in dir AND isn't in name, skip immediately!
		if useDirMask && (cachedDirMask&1) == 0 && indexFoldBytes(nameBytes, tok0) < 0 {
			continue
		}

		sc, hlA, hlB := scoreMultiToken(nameBytes, cachedDirBytes, cachedDirMask, useDirMask, cachedDirDepth, tokens)
		if sc <= 0 {
			continue
		}
		totalHits++
		addCandidate(&out, capHits, cachedDirBytes, nameBytes, flags&flagIsDir != 0, sc, hlA, hlB, hasRemoved, removedSnap, seenDelta)
	}
	return out, totalHits
}

func addCandidate(
	out *[]searchCandidate,
	capHits int,
	dirBytes, nameBytes []byte,
	isDir bool,
	sc, hlA, hlB int,
	hasRemoved bool,
	removedSnap map[string]bool,
	seenDelta map[string]bool,
) {
	// Skip building Go strings if candidate pool is already full and score can't beat worst item
	if len(*out) >= capHits {
		minIdx := 0
		s := *out
		for j := 1; j < len(s); j++ {
			if s[j].score < s[minIdx].score {
				minIdx = j
			}
		}
		if sc <= s[minIdx].score {
			return
		}
		dirStr := string(dirBytes)
		nameStr := string(nameBytes)
		fullPath := joinWinPath(dirStr, nameStr)
		if hasRemoved || len(seenDelta) > 0 {
			lowPath := strings.ToLower(fullPath)
			if (hasRemoved && removedSnap[lowPath]) || seenDelta[lowPath] {
				return
			}
		}
		s[minIdx] = searchCandidate{
			name:  nameStr,
			dir:   dirStr,
			path:  fullPath,
			isDir: isDir,
			score: sc,
			hlA:   hlA,
			hlB:   hlB,
		}
		return
	}

	dirStr := string(dirBytes)
	nameStr := string(nameBytes)
	fullPath := joinWinPath(dirStr, nameStr)
	if hasRemoved || len(seenDelta) > 0 {
		lowPath := strings.ToLower(fullPath)
		if (hasRemoved && removedSnap[lowPath]) || seenDelta[lowPath] {
			return
		}
	}
	*out = append(*out, searchCandidate{
		name:  nameStr,
		dir:   dirStr,
		path:  fullPath,
		isDir: isDir,
		score: sc,
		hlA:   hlA,
		hlB:   hlB,
	})
}

func joinWinPath(dir, name string) string {
	if len(dir) == 0 {
		return name
	}
	if dir[len(dir)-1] == '\\' {
		return dir + name
	}
	return dir + `\` + name
}

func scoreSingleToken(nameBytes, tok []byte, depthPenalty int) (score, hlA, hlB int) {
	nIdx := indexFoldBytes(nameBytes, tok)
	if nIdx < 0 {
		return 0, -1, -1
	}
	sc := 420
	switch {
	case len(nameBytes) == len(tok) && nIdx == 0:
		sc = 1000
	case nIdx == 0:
		sc = 760
	case isWordSepByte(nameBytes[nIdx-1]):
		sc = 620
	default:
		sc = 420 - min(nIdx*3, 80)
	}
	sc -= depthPenalty
	if sc < 1 {
		sc = 1
	}
	hlA = utf8.RuneCount(nameBytes[:nIdx])
	hlB = hlA + utf8.RuneCount(tok)
	return sc, hlA, hlB
}

func scoreMultiToken(nameBytes, dirBytes []byte, dirMask uint64, useDirMask bool, depthPenalty int, tokens [][]byte) (score, hlA, hlB int) {
	hlA, hlB = -1, -1
	total := 0
	for ti, tok := range tokens {
		nIdx := indexFoldBytes(nameBytes, tok)
		if nIdx >= 0 {
			sc := 420
			switch {
			case len(nameBytes) == len(tok) && nIdx == 0:
				sc = 1000
			case nIdx == 0:
				sc = 760
			case isWordSepByte(nameBytes[nIdx-1]):
				sc = 620
			default:
				sc = 420 - min(nIdx*3, 80)
			}
			total += sc
			if hlA == -1 {
				hlA = utf8.RuneCount(nameBytes[:nIdx])
				hlB = hlA + utf8.RuneCount(tok)
			}
			continue
		}
		if useDirMask {
			if (dirMask & (1 << uint(ti))) != 0 {
				total += 180
				continue
			}
		} else if len(dirBytes) > 0 && indexFoldBytes(dirBytes, tok) >= 0 {
			total += 180
			continue
		}
		return 0, -1, -1
	}
	total -= depthPenalty
	if total < 1 {
		total = 1
	}
	return total, hlA, hlB
}

func scoreBytes(nameBytes, dirBytes []byte, tokens [][]byte) (score, hlA, hlB int) {
	depth := min(bytes.Count(dirBytes, []byte{'\\'})*4, 40)
	if len(tokens) == 1 {
		return scoreSingleToken(nameBytes, tokens[0], depth)
	}
	return scoreMultiToken(nameBytes, dirBytes, 0, false, depth, tokens)
}

func isWordSepByte(b byte) bool {
	return b == ' ' || b == '-' || b == '_' || b == '.' || b == '(' || b == '['
}

// indexFoldBytes finds needleLower (already ASCII-lowercased UTF-8 bytes) inside hay
// using zero allocations and fast inline ASCII case folding.
func indexFoldBytes(hay, needleLower []byte) int {
	nLen := len(needleLower)
	hLen := len(hay)
	if nLen == 0 {
		return 0
	}
	if nLen > hLen {
		return -1
	}
	first := needleLower[0]
	firstUpper := first
	if first >= 'a' && first <= 'z' {
		firstUpper = first - ('a' - 'A')
	}

	limit := hLen - nLen
	for i := 0; i <= limit; i++ {
		c := hay[i]
		if c != first && c != firstUpper {
			continue
		}
		match := true
		for j := 1; j < nLen; j++ {
			hc := hay[i+j]
			if hc >= 'A' && hc <= 'Z' {
				hc += 'a' - 'A'
			}
			if hc != needleLower[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
