//go:build !windows

package nativeui

import "errors"

func unpackFontContainer(data []byte) ([]byte, error) {
	return nil, errors.New("native WOFF2 DirectWrite unpacking is only available on Windows")
}
