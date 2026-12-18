//go:build windows

package win32

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
	"unsafe"
)

var procSHFileOperationW = shell32DLL.NewProc("SHFileOperationW")

const (
	foDelete          = 0x0003
	fofAllowUndo      = 0x0040
	fofNoConfirmation = 0x0010
	fofSilent         = 0x0004
	fofNoErrorUI      = 0x0400
)

type shFileOpStructW struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// WindowsRecycleBin moves user-confirmed paths to the Recycle Bin via SHFileOperationW.
type WindowsRecycleBin struct{}

// NewRecycleBin returns a RecycleBin backed by Win32 SHFileOperationW.
func NewRecycleBin() RecycleBin {
	return &WindowsRecycleBin{}
}

// MoveToRecycleBin moves all existing, non-protected paths into the Windows Recycle Bin.
func (r *WindowsRecycleBin) MoveToRecycleBin(paths []string) error {
	var valid []string
	for _, raw := range paths {
		clean := cleanPathValue(raw)
		if clean == "" {
			continue
		}
		if IsUnsafeRootDir(clean) {
			return fmt.Errorf("refusing to delete protected system path: %s", clean)
		}
		abs, err := filepath.Abs(clean)
		if err != nil {
			return err
		}
		if IsUnsafeRootDir(abs) {
			return fmt.Errorf("refusing to delete protected system path: %s", abs)
		}
		if _, err := os.Stat(abs); errors.Is(err, os.ErrNotExist) {
			continue
		}
		valid = append(valid, abs)
	}
	if len(valid) == 0 {
		return nil
	}

	// SHFileOperationW expects a double-NUL-terminated list of NUL-terminated UTF-16 paths.
	var encoded []uint16
	for _, p := range valid {
		if strings.ContainsRune(p, 0) {
			return errors.New("invalid NUL byte in path")
		}
		encoded = append(encoded, utf16.Encode([]rune(p))...)
		encoded = append(encoded, 0)
	}
	encoded = append(encoded, 0)

	op := shFileOpStructW{
		wFunc:  foDelete,
		pFrom:  &encoded[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	ret, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(encoded)
	runtime.KeepAlive(&op)
	if ret != 0 {
		return fmt.Errorf("SHFileOperationW failed with code 0x%X", ret)
	}
	if op.fAnyOperationsAborted != 0 {
		return errors.New("recycle bin operation was aborted")
	}
	return nil
}
