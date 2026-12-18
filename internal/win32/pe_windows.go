//go:build windows

package win32

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	versionDLL                 = windows.NewLazySystemDLL("version.dll")
	procGetFileVersionInfoSize = versionDLL.NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfo     = versionDLL.NewProc("GetFileVersionInfoW")
	procVerQueryValue          = versionDLL.NewProc("VerQueryValueW")
)

// WindowsPEInspector reads PE VersionInfo strings via Windows version.dll.
type WindowsPEInspector struct{}

// NewPEInspector returns a PEInspector backed by version.dll.
func NewPEInspector() PEInspector {
	return &WindowsPEInspector{}
}

// ReadVersionInfo reads FileDescription, ProductName, FileVersion, and CompanyName from exePath.
func (p *WindowsPEInspector) ReadVersionInfo(exePath string) (PEVersionInfo, error) {
	clean := cleanPathValue(exePath)
	if clean == "" {
		return PEVersionInfo{}, errors.New("empty executable path")
	}
	pathPtr, err := syscall.UTF16PtrFromString(clean)
	if err != nil {
		return PEVersionInfo{}, err
	}

	var handle uint32
	size, _, callErr := procGetFileVersionInfoSize.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(unsafe.Pointer(&handle)),
	)
	if size == 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return PEVersionInfo{}, callErr
		}
		return PEVersionInfo{}, errors.New("no version info resource")
	}

	buf := make([]byte, size)
	ok, _, callErr := procGetFileVersionInfo.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		size,
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if ok == 0 {
		return PEVersionInfo{}, callErr
	}
	defer runtime.KeepAlive(buf)

	codePages := queryTranslationCodePages(buf)
	codePages = append(codePages, "040904B0", "080404B0", "040904E4")

	var info PEVersionInfo
	for _, cp := range codePages {
		if info.FileDescription == "" {
			info.FileDescription = queryVersionString(buf, cp, "FileDescription")
		}
		if info.ProductName == "" {
			info.ProductName = queryVersionString(buf, cp, "ProductName")
		}
		if info.FileVersion == "" {
			info.FileVersion = queryVersionString(buf, cp, "FileVersion")
		}
		if info.CompanyName == "" {
			info.CompanyName = queryVersionString(buf, cp, "CompanyName")
		}
		if info.FileDescription != "" && info.ProductName != "" && info.FileVersion != "" {
			break
		}
	}
	return info, nil
}

func queryTranslationCodePages(buf []byte) []string {
	subBlock, err := syscall.UTF16PtrFromString(`\VarFileInfo\Translation`)
	if err != nil {
		return nil
	}
	var ptr uintptr
	var length uint32
	ok, _, _ := procVerQueryValue.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(subBlock)),
		uintptr(unsafe.Pointer(&ptr)),
		uintptr(unsafe.Pointer(&length)),
	)
	if ok == 0 || ptr == 0 || length < 4 {
		return nil
	}
	base := uintptr(unsafe.Pointer(&buf[0]))
	if ptr < base {
		return nil
	}
	offset := int(ptr - base)
	byteLen := int(length)
	if offset < 0 || offset+byteLen > len(buf) {
		return nil
	}
	raw := buf[offset : offset+byteLen]
	var out []string
	for i := 0; i+4 <= len(raw); i += 4 {
		lang := binary.LittleEndian.Uint16(raw[i : i+2])
		cp := binary.LittleEndian.Uint16(raw[i+2 : i+4])
		out = append(out, fmt.Sprintf("%04X%04X", lang, cp))
	}
	return out
}

func queryVersionString(buf []byte, codePage, field string) string {
	subBlock, err := syscall.UTF16PtrFromString(fmt.Sprintf(`\StringFileInfo\%s\%s`, codePage, field))
	if err != nil {
		return ""
	}
	var ptr uintptr
	var length uint32
	ok, _, _ := procVerQueryValue.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(subBlock)),
		uintptr(unsafe.Pointer(&ptr)),
		uintptr(unsafe.Pointer(&length)),
	)
	if ok == 0 || ptr == 0 || length == 0 {
		return ""
	}
	base := uintptr(unsafe.Pointer(&buf[0]))
	if ptr < base {
		return ""
	}
	offset := int(ptr - base)
	byteLen := int(length) * 2
	if offset < 0 || offset+byteLen > len(buf) {
		return ""
	}
	raw := buf[offset : offset+byteLen]
	u16 := make([]uint16, 0, length)
	for i := 0; i+2 <= len(raw); i += 2 {
		v := binary.LittleEndian.Uint16(raw[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return strings.TrimSpace(string(utf16.Decode(u16)))
}

