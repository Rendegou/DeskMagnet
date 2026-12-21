//go:build windows

package desktop

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procMultiByteToWideChar  = kernel32.NewProc("MultiByteToWideChar")
)

const cpACP = 0 // Windows active ANSI codepage (e.g. GBK/CP936 on Chinese Windows)

// ShortcutInfo holds parsed metadata from a .lnk or .url shortcut file.
type ShortcutInfo struct {
	TargetPath   string
	URL          string
	IconLocation string
	Description  string
}

// ParseShortcut reads a Windows .lnk or .url file without COM overhead.
// All returned strings are guaranteed to be valid UTF-8 (compatible with encoding/json/v2).
func ParseShortcut(path string) ShortcutInfo {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".lnk":
		return parseLNK(path)
	case ".url":
		return parseURL(path)
	default:
		return ShortcutInfo{}
	}
}

func parseURL(path string) ShortcutInfo {
	f, err := os.Open(path)
	if err != nil {
		return ShortcutInfo{}
	}
	defer f.Close()

	var info ShortcutInfo
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(decodeANSIOrUTF8(sc.Bytes()))
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "url":
			info.URL = strings.TrimSpace(v)
		case "iconfile":
			info.IconLocation = strings.TrimSpace(v)
		}
	}
	return info
}

// parseLNK parses the MS-SHLLINK binary format to extract LocalBasePath,
// RelativePath, Description, and IconLocation in microseconds.
func parseLNK(path string) ShortcutInfo {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 76 {
		return ShortcutInfo{}
	}
	// HeaderSize must be 0x4C (76)
	if binary.LittleEndian.Uint32(data[0:4]) != 0x4C {
		return ShortcutInfo{}
	}
	flags := binary.LittleEndian.Uint32(data[20:24])
	pos := 76

	const (
		hasLinkTargetIDList = 1 << 0
		hasLinkInfo         = 1 << 1
		hasName             = 1 << 2
		hasRelativePath     = 1 << 3
		hasWorkingDir       = 1 << 4
		hasArguments        = 1 << 5
		hasIconLocation     = 1 << 6
		isUnicode           = 1 << 7
	)

	// 1. Skip LinkTargetIDList if present
	if flags&hasLinkTargetIDList != 0 {
		if pos+2 > len(data) {
			return ShortcutInfo{}
		}
		idListSize := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2 + idListSize
		if pos > len(data) {
			return ShortcutInfo{}
		}
	}

	var info ShortcutInfo

	// 2. Parse LinkInfo for LocalBasePathUnicode / LocalBasePath (ANSI -> UTF-8)
	if flags&hasLinkInfo != 0 && pos+4 <= len(data) {
		linkInfoSize := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		if linkInfoSize >= 28 && pos+linkInfoSize <= len(data) {
			li := data[pos : pos+linkInfoSize]
			liHeaderSize := int(binary.LittleEndian.Uint32(li[4:8]))
			liFlags := binary.LittleEndian.Uint32(li[8:12])
			if liFlags&1 != 0 { // VolumeIDAndLocalBasePath
				if liHeaderSize >= 36 && len(li) >= 36 {
					uOff := int(binary.LittleEndian.Uint32(li[28:32]))
					if uOff > 0 && uOff < len(li) {
						info.TargetPath = readUTF16Z(li[uOff:])
					}
				}
				if info.TargetPath == "" {
					aOff := int(binary.LittleEndian.Uint32(li[16:20]))
					if aOff > 0 && aOff < len(li) {
						info.TargetPath = readANSIZ(li[aOff:])
					}
				}
			}
			pos += linkInfoSize
		} else {
			return sanitizeShortcut(info)
		}
	}

	// 3. Parse StringData sections
	unicodeStr := flags&isUnicode != 0
	readStr := func() string {
		if pos+2 > len(data) {
			return ""
		}
		count := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2
		if unicodeStr {
			byteLen := count * 2
			if pos+byteLen > len(data) {
				pos = len(data)
				return ""
			}
			s := decodeUTF16LE(data[pos : pos+byteLen])
			pos += byteLen
			return s
		}
		if pos+count > len(data) {
			pos = len(data)
			return ""
		}
		s := decodeANSIOrUTF8(data[pos : pos+count])
		pos += count
		return s
	}

	if flags&hasName != 0 {
		info.Description = readStr()
	}
	if flags&hasRelativePath != 0 {
		rel := readStr()
		if info.TargetPath == "" && rel != "" {
			info.TargetPath = rel
		}
	}
	if flags&hasWorkingDir != 0 {
		_ = readStr()
	}
	if flags&hasArguments != 0 {
		_ = readStr()
	}
	if flags&hasIconLocation != 0 {
		info.IconLocation = readStr()
	}
	return sanitizeShortcut(info)
}

func sanitizeShortcut(info ShortcutInfo) ShortcutInfo {
	info.TargetPath = ensureValidUTF8(info.TargetPath)
	info.URL = ensureValidUTF8(info.URL)
	info.IconLocation = ensureValidUTF8(info.IconLocation)
	info.Description = ensureValidUTF8(info.Description)
	return info
}

func ensureValidUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return strings.ToValidUTF8(s, "")
}

func readANSIZ(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return decodeANSIOrUTF8(b)
}

// decodeANSIOrUTF8 converts raw Windows ANSI codepage (e.g. GBK) bytes to valid UTF-8
// via Win32 MultiByteToWideChar(CP_ACP). Pure ASCII/valid UTF-8 fast-paths directly.
func decodeANSIOrUTF8(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	// Fast path: pure ASCII
	asciiOnly := true
	for _, c := range b {
		if c >= 0x80 {
			asciiOnly = false
			break
		}
	}
	if asciiOnly {
		return string(b)
	}
	// If already valid UTF-8 (e.g. modern UTF-8 .url files), keep it directly
	if utf8.Valid(b) {
		return string(b)
	}
	// Decode Windows active ANSI codepage (CP_ACP -> UTF-16 -> UTF-8)
	n, _, _ := procMultiByteToWideChar.Call(
		cpACP,
		0,
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)),
		0,
		0,
	)
	if n == 0 {
		return strings.ToValidUTF8(string(b), "")
	}
	wbuf := make([]uint16, n)
	written, _, _ := procMultiByteToWideChar.Call(
		cpACP,
		0,
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)),
		uintptr(unsafe.Pointer(&wbuf[0])),
		n,
	)
	if written == 0 {
		return strings.ToValidUTF8(string(b), "")
	}
	return string(utf16.Decode(wbuf[:written]))
}

func readUTF16Z(b []byte) string {
	var u16 []uint16
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func decodeUTF16LE(b []byte) string {
	u16 := make([]uint16, len(b)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}
