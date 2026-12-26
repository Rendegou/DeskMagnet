package driveindex

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Catalog struct {
	idx  *mappedIndex
	root *os.Root
	temp string
}

func OpenCatalog(dir string) (*Catalog, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("absolute root required")
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return nil, e
	}
	c := &Catalog{root: root}
	ok := false
	defer func() {
		if !ok {
			c.Close()
		}
	}()
	c.temp, e = os.MkdirTemp("", "deskmagnet-")
	if e != nil {
		return nil, e
	}
	p := filepath.Join(c.temp, "local.idx")
	w, e := newStreamingIndexWriter(p)
	if e != nil {
		return nil, e
	}
	defer w.Abort()
	var walk func(string) error
	walk = func(rel string) error {
		d, e := root.Open(rel)
		if e != nil {
			return e
		}
		list, e := d.ReadDir(-1)
		d.Close()
		if e != nil {
			return e
		}
		var entries []rawEntry
		var sub []string
		for _, de := range list {
			if de.Type()&os.ModeSymlink != 0 {
				continue
			}
			fi, e := de.Info()
			if e != nil || fi.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if fi.IsDir() {
				sub = append(sub, filepath.Join(rel, de.Name()))
			} else if !fi.Mode().IsRegular() {
				continue
			}
			entries = append(entries, rawEntry{name: de.Name(), size: fi.Size(), known: !fi.IsDir(), modified: fi.ModTime().Unix(), isDir: fi.IsDir()})
		}
		if len(entries) > 0 {
			if e = w.WriteDirBatch(rel, entries); e != nil {
				return e
			}
		}
		for _, s := range sub {
			if e := walk(s); e != nil && !errors.Is(e, fs.ErrPermission) && !errors.Is(e, fs.ErrNotExist) {
				return e
			}
		}
		return nil
	}
	if e = walk("."); e != nil {
		return nil, e
	}
	if _, _, _, e = w.Finalize(time.Now().Unix()); e != nil {
		return nil, e
	}
	if c.idx, e = openMappedIndex(p); e != nil {
		return nil, e
	}
	ok = true
	return c, nil
}
func (c *Catalog) Close() {
	if c.idx != nil {
		c.idx.Close()
	}
	if c.root != nil {
		c.root.Close()
	}
	if c.temp != "" {
		os.RemoveAll(c.temp)
	}
}

type Lookup struct {
	Query, Order, Kind, File string
	Offset, Limit            int
	Filter                   Filter
}
type Metadata struct {
	Path           string
	Size, Modified int64
	Directory      bool
}

func (c *Catalog) Stat(p string) (Metadata, error) {
	if !filepath.IsLocal(p) || strings.Contains(p, ":") {
		return Metadata{}, fs.ErrInvalid
	}
	fi, e := c.root.Stat(p)
	if e != nil {
		return Metadata{}, fs.ErrNotExist
	}
	return Metadata{filepath.Clean(p), fi.Size(), fi.ModTime().Unix(), fi.IsDir()}, nil
}
func (c *Catalog) Find(ctx context.Context, a Lookup) ([]Metadata, int, error) {
	if a.Limit == 0 {
		a.Limit = 30
	}
	if a.Offset < 0 || a.Offset > 10000 || a.Limit < 1 || a.Limit > 200 || len(a.Query) > 512 || strings.Contains(a.Kind, "|") {
		return nil, 0, fs.ErrInvalid
	}
	switch a.Order {
	case "", "name", "-name", "size", "-size":
	default:
		return nil, 0, fs.ErrInvalid
	}
	f, e := a.Filter.Compile()
	if e != nil {
		return nil, 0, e
	}
	var tokens [][]byte
	for _, t := range strings.Fields(strings.ToLower(a.Query)) {
		tokens = append(tokens, []byte(t))
	}
	if len(tokens) == 0 {
		tokens = [][]byte{{}}
	}
	hits, n := c.idx.searchWithAbort(tokens, a.Offset+a.Limit, func() bool { return ctx.Err() != nil }, f.Encode(a.Kind, a.Order))
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	out := []Metadata{}
	for _, h := range hits[min(len(hits), a.Offset):] {
		out = append(out, Metadata{filepath.Clean(h.path), h.size, h.modified, h.isDir})
	}
	return out, n, nil
}
