package driveindex

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/mozillazg/go-pinyin"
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
func asciiLetters(t []byte) bool {
	for _, b := range t {
		if b < 'a' || b > 'z' {
			return false
		}
	}
	return true
}

func fuzzyToken(t []byte) bool {
	return len(t) >= 2 && len(t) <= 64 && asciiLetters(t)
}

func approximate(name, t []byte) int {
	if !fuzzyToken(t) {
		return 0
	}
	return approximateASCII(name, t)
}

func hasNonASCII(s []byte) bool {
	for len(s) >= 8 {
		if binary.LittleEndian.Uint64(s)&0x8080808080808080 != 0 {
			return true
		}
		s = s[8:]
	}
	for _, b := range s {
		if b >= utf8.RuneSelf {
			return true
		}
	}
	return false
}

// The caller validated the query once for the entire chunk. Two and three
// letter queries only need pinyin, never edit distance on ASCII words.
func approximateASCII(name, t []byte) int {
	if len(t) < 4 && !hasNonASCII(name) {
		return 0
	}
	if i := bytes.LastIndexByte(name, '.'); i > 0 {
		name = name[:i]
	}
	if len(t) >= 4 && nearName(name, t) {
		return 125
	}
	if hasNonASCII(name) {
		var spelling [192]byte
		var initials [64]byte
		full, initial := spelling[:0], initials[:0]
		for len(name) > 0 {
			r, n := utf8.DecodeRune(name)
			name = name[n:]
			if r < 0x4e00 || r > 0x9fff {
				continue
			}
			py := cachedReading(r)
			if len(py) > 0 {
				full = append(full, py...)
				initial = append(initial, py[0])
			}
		}
		if bytes.Contains(full, t) || bytes.Contains(initial, t) {
			return 230
		}
	}
	return 0
}

// A word within one edit must start with the query's first letter, or
// its second (deletion/transposition), or match from the second letter
// (insertion/substitution). Avoid copying and folding every word on disk.
func nearName(name, t []byte) bool {
	for i := 0; i+len(t)-1 <= len(name); i++ {
		a, b := name[i]|32, name[i+1]|32
		if a != t[0] && a != t[1] && b != t[0] && b != t[1] {
			continue
		}
		if a-'a' > 25 || i > 0 && (name[i-1]|32)-'a' <= 25 {
			continue
		}
		var word [65]byte
		n := 0
		for n < len(name)-i && n < len(word) {
			c := name[i+n] | 32
			if c-'a' > 25 {
				break
			}
			word[n] = c
			n++
		}
		if (i+n == len(name) || (name[i+n]|32)-'a' > 25) && nearWord(word[:n], t) {
			return true
		}
		i += n
	}
	return false
}
