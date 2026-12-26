package driveindex

import "bytes"

func IsAppExtension(ext []byte) bool {
	var folded [9]byte
	if len(ext) > len(folded) {
		return false
	}
	for i, c := range ext {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		folded[i] = c
	}
	switch string(folded[:len(ext)]) {
	case "exe", "lnk", "msi", "com", "msix", "appx", "appref-ms", "bat", "cmd", "url":
		return true
	}
	return false
}
func matchesKind(kind string, name []byte, dir bool) bool {
	if kind == "" {
		return true
	}
	if dir || kind == "folder" {
		return dir && kind == "folder"
	}
	dot := bytes.LastIndexByte(name, '.')
	if len(kind) > 4 && kind[:4] == "ext:" {
		return dot >= 0 && bytes.EqualFold(name[dot+1:], []byte(kind[4:]))
	}
	app := dot >= 0 && IsAppExtension(name[dot+1:])
	return kind == "app" && app || kind == "file" && !app
}
