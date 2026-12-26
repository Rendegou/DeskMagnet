package driveindex

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/mozillazg/go-pinyin"
	"regexp"
	"strings"
	"sync/atomic"
)

type Filter struct {
	MinBytes, MaxBytes, Since int64
	Path, Exclude, Regex      string
	Fuzzy                     bool
	re                        *regexp.Regexp
}

func (f Filter) Compile() (Filter, error) {
	if f.MinBytes < 0 || f.MaxBytes < 0 || f.Since < 0 || f.MaxBytes > 0 && f.MaxBytes < f.MinBytes || len(f.Regex) > 256 || len(f.Path)+len(f.Exclude) > 2048 {
		return Filter{}, errors.New("invalid filter range or length")
	}
	f.Path = strings.ToLower(f.Path)
	f.Exclude = strings.ToLower(f.Exclude)
	if f.Regex != "" {
		r, e := regexp.Compile(f.Regex)
		if e != nil {
			return Filter{}, e
		}
		f.re = r
	}
	return f, nil
}
func (f Filter) Encode(kind, order string) string {
	if f == (Filter{}) {
		if order == "" {
			return kind
		}
		return kind + "|" + order
	}
	b, _ := json.Marshal(f)
	return kind + "|" + order + "|" + string(b)
}
func (f Filter) Accept(dir, name []byte, size, modified int64, known bool) bool {
	if (f.MinBytes > 0 || f.MaxBytes > 0) && (!known || size < f.MinBytes || f.MaxBytes > 0 && size > f.MaxBytes) || modified < f.Since {
		return false
	}
	if f.re != nil && !f.re.Match(name) {
		return false
	}
	if f.Path != "" && indexFoldBytes(dir, []byte(f.Path)) < 0 {
		return false
	}
	return f.Exclude == "" || indexFoldBytes(dir, []byte(f.Exclude)) < 0 && indexFoldBytes(name, []byte(f.Exclude)) < 0
}
func nearWord(word, t []byte) bool {
	if len(word) < len(t)-1 || len(word) > len(t)+1 {
		return false
	}
	i := 0
	for i < len(word) && i < len(t) && word[i] == t[i] {
		i++
	}
	if i == min(len(word), len(t)) {
		return true
	}
	if len(word) > len(t) {
		return bytes.Equal(word[i+1:], t[i:])
	}
	if len(word) < len(t) {
		return bytes.Equal(word[i:], t[i+1:])
	}
	return bytes.Equal(word[i+1:], t[i+1:]) || i+1 < len(t) && word[i] == t[i+1] && word[i+1] == t[i] && bytes.Equal(word[i+2:], t[i+2:])
}

var syllables [0xA000 - 0x4E00]atomic.Pointer[string]

func cachedReading(r rune) string {
	slot := &syllables[r-0x4e00]
	if p := slot.Load(); p != nil {
		return *p
	}
	py := pinyin.SinglePinyin(r, pinyin.NewArgs())
	value := ""
	if len(py) > 0 {
		value = py[0]
	}
	slot.Store(&value)
	return value
}
func approximate(name, t []byte) int {
	if len(t) < 2 || len(t) > 64 {
		return 0
	}
	for _, b := range t {
		if b < 'a' || b > 'z' {
			return 0
		}
	}
	if i := bytes.LastIndexByte(name, '.'); i > 0 {
		name = name[:i]
	}
	var word [65]byte
	n := 0
	han := false
	for i := 0; i <= len(name); i++ {
		var b byte
		if i < len(name) {
			b = name[i]
		}
		if b >= 128 {
			han = true
		}
		if b >= 'A' && b <= 'Z' {
			b += 32
		}
		if b >= 'a' && b <= 'z' {
			if n < len(word) {
				word[n] = b
			}
			n++
			continue
		}
		if len(t) >= 4 && n <= len(word) && nearWord(word[:n], t) {
			return 125
		}
		n = 0
	}
	if han {
		var full, initial strings.Builder
		for _, r := range string(name) {
			if r < 0x4e00 || r > 0x9fff {
				continue
			}
			py := cachedReading(r)
			if len(py) > 0 {
				full.WriteString(py)
				initial.WriteByte(py[0])
			}
		}
		if strings.Contains(full.String(), string(t)) || strings.Contains(initial.String(), string(t)) {
			return 230
		}
	}
	return 0
}
