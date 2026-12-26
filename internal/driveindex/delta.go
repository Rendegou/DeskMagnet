//go:build windows

package driveindex

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"time"
)

// A checkpoint belongs to one immutable base file. A stale checkpoint must
// never shadow files from a later rebuild, even if both finished in one second.
type deltaCheckpoint struct {
	Built, Size, Modified int64
	Added                 map[string]bool
	Removed               []string
}

func (idx *mappedIndex) checkpointHeader() (deltaCheckpoint, error) {
	info, err := idx.view.file.Stat()
	if err != nil {
		return deltaCheckpoint{}, err
	}
	return deltaCheckpoint{Built: idx.builtAt, Size: idx.fileBytes, Modified: info.ModTime().UnixNano()}, nil
}

func (idx *mappedIndex) restoreDelta() error {
	data, err := os.ReadFile(idx.deltaPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var cp deltaCheckpoint
	if err = json.Unmarshal(data, &cp); err != nil {
		return err
	}
	head, err := idx.checkpointHeader()
	if err != nil {
		return err
	}
	if cp.Built != head.Built || cp.Size != head.Size || cp.Modified != head.Modified {
		return nil
	}
	idx.restoring = true
	defer func() { idx.restoring = false }()
	for _, path := range cp.Removed {
		idx.recordRemove(path)
	}
	for path, dir := range cp.Added {
		idx.recordAdd(path, dir)
	}
	return nil
}

func (idx *mappedIndex) scheduleCheckpointLocked() {
	if idx.restoring || idx.stopped || idx.timer != nil {
		return
	}
	idx.timer = time.AfterFunc(time.Second, func() {
		idx.deltaMu.Lock()
		defer idx.deltaMu.Unlock()
		if !idx.stopped {
			idx.flushLocked()
		}
	})
}

func (idx *mappedIndex) flushLocked() {
	if idx.timer == nil {
		return
	}
	idx.timer.Stop()
	idx.timer = nil
	if err := idx.writeCheckpointLocked(); err != nil {
		log.Printf("drive checkpoint failed: %v", err)
	}
}

func (idx *mappedIndex) writeCheckpointLocked() error {
	cp, err := idx.checkpointHeader()
	if err != nil {
		return err
	}
	cp.Added = make(map[string]bool, len(idx.added))
	for _, v := range idx.added {
		cp.Added[v.path] = v.isDir
	}
	for key := range idx.removed {
		cp.Removed = append(cp.Removed, strings.ToLower(key))
	}
	data, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	tmp := idx.deltaPath + ".tmp"
	defer os.Remove(tmp)
	if err = os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, idx.deltaPath)
}
