//go:build windows

package win32

import "testing"

func TestReadDeviceInfo(t *testing.T) {
	info := ReadDeviceInfo()
	if info.Model == "" {
		t.Fatal("ReadDeviceInfo().Model is empty")
	}
}

