//go:build windows

package win32

import (
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// ReadDeviceInfo reads the machine model and CPU name from the Windows registry
// without invoking external processes or CGO.
func ReadDeviceInfo() DeviceInfo {
	var info DeviceInfo

	if biosKey, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE); err == nil {
		defer biosKey.Close()
		model := readRegString(biosKey, "SystemProductName")
		if isGenericDeviceModel(model) {
			mfg := readRegString(biosKey, "SystemManufacturer")
			board := readRegString(biosKey, "BaseBoardProduct")
			combined := strings.TrimSpace(strings.TrimSpace(mfg) + " " + strings.TrimSpace(board))
			if !isGenericDeviceModel(combined) && combined != "" {
				model = combined
			} else {
				model = ""
			}
		}
		info.Model = model
	}

	if info.Model == "" {
		if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
			info.Model = strings.TrimSpace(host)
		} else {
			info.Model = "Windows PC"
		}
	}

	if cpuKey, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE); err == nil {
		defer cpuKey.Close()
		info.CPU = readRegString(cpuKey, "ProcessorNameString")
	}

	return info
}

func readRegString(k registry.Key, name string) string {
	val, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(val)
}

func isGenericDeviceModel(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return true
	}
	lower := strings.ToLower(trimmed)
	return lower == "system product name" ||
		lower == "to be filled by o.e.m." ||
		lower == "default string" ||
		lower == "none"
}

