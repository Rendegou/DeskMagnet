//go:build windows

package nativeui

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	modDWrite               = syscall.NewLazyDLL("dwrite.dll")
	procDWriteCreateFactory = modDWrite.NewProc("DWriteCreateFactory")
)

type comGUID struct {
	data1 uint32
	data2 uint16
	data3 uint16
	data4 [8]byte
}

// Official Windows SDK GUIDs from dwrite.h / dwrite_3.h.
var (
	iidIDWriteFactory  = comGUID{0xb859ee5a, 0xd838, 0x4b5b, [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}
	iidIDWriteFactory5 = comGUID{0x958db99a, 0xbe2a, 0x4f09, [8]byte{0xaf, 0x7d, 0x65, 0x18, 0x98, 0x03, 0xd1, 0xd3}}
)

const (
	dwriteFactoryTypeShared = 0

	// DWRITE_CONTAINER_TYPE (dwrite_3.h)
	dwriteContainerUnknown = 0
	dwriteContainerWOFF    = 1
	dwriteContainerWOFF2   = 2

	// IUnknown vtable slots
	vtQueryInterface = 0
	vtRelease        = 2

	// IDWriteFactory5 vtable slots (dwrite_3.h)
	vtFactory5AnalyzeContainerType = 46
	vtFactory5UnpackFontFile       = 47

	// IDWriteFontFileStream vtable slots (dwrite.h)
	vtStreamReadFileFragment    = 3
	vtStreamReleaseFileFragment = 4
	vtStreamGetFileSize         = 5

	maxUnpackedFontBytes = 64 << 20
)

//go:uintptrescapes
func comCall(obj unsafe.Pointer, slot uintptr, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, slot*unsafe.Sizeof(uintptr(0))))
	full := make([]uintptr, 0, len(args)+1)
	full = append(full, uintptr(obj))
	full = append(full, args...)
	r, _, _ := syscall.SyscallN(fn, full...)
	return r
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, vtRelease)
	}
}

func comFailed(hr uintptr) bool {
	return int32(hr) < 0
}

// unpackFontContainer decodes WOFF/WOFF2 container bytes into raw TTF/OTF bytes
// using Windows 10 1703+ DirectWrite's built-in IDWriteFactory5::UnpackFontFile.
// If data is already uncompressed TTF/OTF, it is returned unchanged.
func unpackFontContainer(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty font data")
	}

	var factory5 unsafe.Pointer
	hr, _, _ := procDWriteCreateFactory.Call(
		dwriteFactoryTypeShared,
		uintptr(unsafe.Pointer(&iidIDWriteFactory5)),
		uintptr(unsafe.Pointer(&factory5)),
	)
	if comFailed(hr) || factory5 == nil {
		// Fallback path: create base IDWriteFactory and QueryInterface to IDWriteFactory5.
		var base unsafe.Pointer
		hr2, _, _ := procDWriteCreateFactory.Call(
			dwriteFactoryTypeShared,
			uintptr(unsafe.Pointer(&iidIDWriteFactory)),
			uintptr(unsafe.Pointer(&base)),
		)
		if comFailed(hr2) || base == nil {
			return nil, fmt.Errorf("DWriteCreateFactory failed: HRESULT %#08x", uint32(hr2))
		}
		defer comRelease(base)
		hrQI := comCall(base, vtQueryInterface, uintptr(unsafe.Pointer(&iidIDWriteFactory5)), uintptr(unsafe.Pointer(&factory5)))
		if comFailed(hrQI) || factory5 == nil {
			return nil, fmt.Errorf("IDWriteFactory5 unavailable (requires Windows 10 1703+): HRESULT %#08x", uint32(hrQI))
		}
	}
	defer comRelease(factory5)

	container := comCall(
		factory5,
		vtFactory5AnalyzeContainerType,
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(uint32(len(data))),
	)
	if container == dwriteContainerUnknown {
		runtime.KeepAlive(data)
		return data, nil
	}
	if container != dwriteContainerWOFF && container != dwriteContainerWOFF2 {
		runtime.KeepAlive(data)
		return nil, fmt.Errorf("unexpected DirectWrite container type %d", container)
	}

	var stream unsafe.Pointer
	hrUnpack := comCall(
		factory5,
		vtFactory5UnpackFontFile,
		container,
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(uint32(len(data))),
		uintptr(unsafe.Pointer(&stream)),
	)
	runtime.KeepAlive(data)
	if comFailed(hrUnpack) || stream == nil {
		return nil, fmt.Errorf("IDWriteFactory5::UnpackFontFile failed: HRESULT %#08x", uint32(hrUnpack))
	}
	defer comRelease(stream)

	var fileSize uint64
	if hrSize := comCall(stream, vtStreamGetFileSize, uintptr(unsafe.Pointer(&fileSize))); comFailed(hrSize) {
		return nil, fmt.Errorf("IDWriteFontFileStream::GetFileSize failed: HRESULT %#08x", uint32(hrSize))
	}
	if fileSize == 0 || fileSize > maxUnpackedFontBytes {
		return nil, fmt.Errorf("invalid unpacked font size: %d", fileSize)
	}

	var fragStart unsafe.Pointer
	var fragCtx uintptr
	hrRead := comCall(
		stream,
		vtStreamReadFileFragment,
		uintptr(unsafe.Pointer(&fragStart)),
		0,
		uintptr(fileSize),
		uintptr(unsafe.Pointer(&fragCtx)),
	)
	if comFailed(hrRead) || fragStart == nil {
		return nil, fmt.Errorf("IDWriteFontFileStream::ReadFileFragment failed: HRESULT %#08x", uint32(hrRead))
	}
	defer comCall(stream, vtStreamReleaseFileFragment, fragCtx)

	out := make([]byte, int(fileSize))
	copy(out, unsafe.Slice((*byte)(fragStart), int(fileSize)))
	return out, nil
}
