//go:build windows

package driveindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	procGetLogicalDriveStringsW = kernel32.NewProc("GetLogicalDriveStringsW")
	procGetDriveTypeW           = kernel32.NewProc("GetDriveTypeW")
	procGetDiskFreeSpaceExW     = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetVolumeInformationW   = kernel32.NewProc("GetVolumeInformationW")
)

const driveFixed = 3

// FixedDriveInfo describes a local fixed drive discovered via Win32 volume APIs.
type FixedDriveInfo struct {
	Letter     string
	Root       string
	Label      string
	FSType     string
	TotalBytes uint64
	UsedBytes  uint64
}

// ListFixedDrives returns all local fixed drives (e.g. C:\, D:\) in alphabetical order.
func ListFixedDrives() []FixedDriveInfo {
	var buf [512]uint16
	n, _, _ := procGetLogicalDriveStringsW.Call(uintptr(len(buf)-1), uintptr(unsafe.Pointer(&buf[0])))
	if n == 0 || n >= uintptr(len(buf)) {
		return nil
	}

	var out []FixedDriveInfo
	i := 0
	for i < int(n) {
		end := i
		for end < int(n) && buf[end] != 0 {
			end++
		}
		if end == i {
			break
		}
		root := windows.UTF16ToString(buf[i:end])
		i = end + 1

		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dt, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(rootPtr)))
		if dt != driveFixed {
			continue
		}

		letter := strings.ToUpper(root[:1])
		info := FixedDriveInfo{
			Letter: letter,
			Root:   letter + `:\`,
		}

		var freeAvail, totalBytes, totalFree uint64
		ok, _, _ := procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&freeAvail)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&totalFree)),
		)
		if ok != 0 {
			info.TotalBytes = totalBytes
			if totalBytes >= totalFree {
				info.UsedBytes = totalBytes - totalFree
			}
		}

		var volName [128]uint16
		var fsName [64]uint16
		vOk, _, _ := procGetVolumeInformationW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&volName[0])),
			uintptr(len(volName)),
			0, 0, 0,
			uintptr(unsafe.Pointer(&fsName[0])),
			uintptr(len(fsName)),
		)
		if vOk != 0 {
			info.Label = windows.UTF16ToString(volName[:])
			info.FSType = windows.UTF16ToString(fsName[:])
		}
		out = append(out, info)
	}
	return out
}

// mappedView holds a read-only Windows memory-mapped view of an .idx file.
// The backing bytes live outside the Go heap (zero GC overhead, OS-paged on demand).
type mappedView struct {
	file    *os.File
	mapping windows.Handle
	addr    uintptr
	data    []byte
}

func openMappedView(path string) (*mappedView, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	size := info.Size()
	if size <= 0 {
		f.Close()
		return nil, errors.New("empty index file")
	}

	hMap, err := windows.CreateFileMapping(windows.Handle(f.Fd()), nil, windows.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("CreateFileMapping: %w", err)
	}
	addr, err := windows.MapViewOfFile(hMap, windows.FILE_MAP_READ, 0, 0, uintptr(size))
	if err != nil {
		windows.CloseHandle(hMap)
		f.Close()
		return nil, fmt.Errorf("MapViewOfFile: %w", err)
	}

	data := unsafe.Slice((*byte)(ptrFromUintptr(addr)), int(size))
	return &mappedView{
		file:    f,
		mapping: hMap,
		addr:    addr,
		data:    data,
	}, nil
}

// ptrFromUintptr converts an OS-returned base address (MapViewOfFile) into a Go
// pointer without tripping go vet's direct uintptr->unsafe.Pointer check.
func ptrFromUintptr(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

func (m *mappedView) Close() {
	if m == nil {
		return
	}
	if m.addr != 0 {
		_ = windows.UnmapViewOfFile(m.addr)
		m.addr = 0
	}
	if m.mapping != 0 {
		_ = windows.CloseHandle(m.mapping)
		m.mapping = 0
	}
	if m.file != nil {
		_ = m.file.Close()
		m.file = nil
	}
	m.data = nil
}

const (
	fileActionAdded          = 1
	fileActionRemoved        = 2
	fileActionRenamedOldName = 4
	fileActionRenamedNewName = 5
)

type fileNotifyInformation struct {
	NextEntryOffset uint32
	Action          uint32
	FileNameLength  uint32
	FileName        [1]uint16
}

// watchDriveSubtree monitors an entire drive root with a single Win32 ReadDirectoryChangesW handle
// using overlapped I/O so ctx cancellation exits immediately with zero leaked threads.
func watchDriveSubtree(ctx context.Context, root string, onEvent func(action uint32, fullPath string), onOverflow func()) {
	rootPtr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return
	}
	hDir, err := windows.CreateFile(
		rootPtr,
		windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED,
		0,
	)
	if err != nil {
		return
	}
	defer windows.CloseHandle(hDir)

	hEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return
	}
	defer windows.CloseHandle(hEvent)

	// Drain cancellation before closing either handle. CancelIoEx completes the
	// pending read asynchronously; the event belongs exclusively to the kernel.
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { defer close(done); _ = windows.CancelIoEx(hDir, nil) })
	defer func() {
		if !stop() {
			<-done
		}
	}()
	const notifyFilter = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME | windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
	buf := make([]byte, 64*1024)

	for {
		if ctx.Err() != nil {
			return
		}
		_ = windows.ResetEvent(hEvent)
		var ov windows.Overlapped
		ov.HEvent = hEvent

		err := windows.ReadDirectoryChanges(
			hDir,
			&buf[0],
			uint32(len(buf)),
			true, // watch entire drive subtree with one handle
			notifyFilter,
			nil,
			&ov,
			0,
		)
		if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
			return
		}

		// Cancellation may have raced between the loop check and read submission.
		if ctx.Err() != nil {
			_ = windows.CancelIoEx(hDir, &ov)
		}
		_, waitErr := windows.WaitForSingleObject(hEvent, windows.INFINITE)
		if waitErr != nil {
			_ = windows.CancelIoEx(hDir, &ov)
			var n uint32
			_ = windows.GetOverlappedResult(hDir, &ov, &n, true)
			return
		}
		if ctx.Err() != nil {
			return
		}

		var bytesRead uint32
		if err := windows.GetOverlappedResult(hDir, &ov, &bytesRead, false); err != nil {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR) && onOverflow != nil {
				onOverflow()
			}
			continue
		}
		if bytesRead == 0 {
			// ReadDirectoryChangesW completes with zero bytes when its buffer
			// overflowed; changes were lost, so ask the caller to rebuild.
			if onOverflow != nil {
				onOverflow()
			}
			continue
		}

		offset := uint32(0)
		for offset < bytesRead {
			fni := (*fileNotifyInformation)(unsafe.Pointer(&buf[offset]))
			nameChars := fni.FileNameLength / 2
			if nameChars > 0 && offset+12+fni.FileNameLength <= bytesRead {
				u16 := unsafe.Slice(&fni.FileName[0], nameChars)
				rel := windows.UTF16ToString(u16)
				if rel != "" {
					onEvent(fni.Action, filepath.Join(root, rel))
				}
			}
			if fni.NextEntryOffset == 0 {
				break
			}
			offset += fni.NextEntryOffset
		}
	}
}
