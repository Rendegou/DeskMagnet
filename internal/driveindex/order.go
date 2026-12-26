package driveindex

import (
	"cmp"
	"strings"
)

type Key struct {
	Name, Path string
	Size       int64
	Score      int
	Known, Dir bool
}

func Natural(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		if a[0] >= '0' && a[0] <= '9' && b[0] >= '0' && b[0] <= '9' {
			i, j := 0, 0
			for i < len(a) && a[i] >= '0' && a[i] <= '9' {
				i++
			}
			for j < len(b) && b[j] >= '0' && b[j] <= '9' {
				j++
			}
			x, y := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(x) != len(y) {
				return cmp.Compare(len(x), len(y))
			}
			if x != y {
				return cmp.Compare(x, y)
			}
			a, b = a[i:], b[j:]
			continue
		}
		x, y := a[0], b[0]
		if x >= 'A' && x <= 'Z' {
			x += 32
		}
		if y >= 'A' && y <= 'Z' {
			y += 32
		}
		if x != y {
			return cmp.Compare(x, y)
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}
func Compare(order string, a, b Key) int {
	var n int
	switch order {
	case "name", "-name":
		n = Natural(a.Name, b.Name)
	case "size", "-size":
		rank := func(k Key) int {
			if k.Dir {
				return 2
			}
			if !k.Known {
				return 1
			}
			return 0
		}
		if d := cmp.Compare(rank(a), rank(b)); d != 0 {
			return d
		}
		if rank(a) == 0 {
			n = cmp.Compare(a.Size, b.Size)
		}
	default:
		n = cmp.Compare(b.Score, a.Score)
		if n == 0 {
			n = cmp.Compare(len(a.Name), len(b.Name))
		}
	}
	if n != 0 {
		if strings.HasPrefix(order, "-") {
			return -n
		}
		return n
	}
	return cmp.Compare(a.Path, b.Path)
}
func (a searchCandidate) key() Key { return Key{a.name, a.path, a.size, a.score, a.known, a.isDir} }
func (a DriveSearchItem) key() Key { return Key{a.Name, a.Path, a.Size, a.Score, a.SizeKnown, a.IsDir} }
