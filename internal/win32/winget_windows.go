//go:build windows

package win32

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
)

var reANSI = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// WindowsWingetClient invokes Windows' built-in winget.exe without flashing a console window.
type WindowsWingetClient struct{}

// NewWingetClient returns a WingetClient backed by winget.exe.
func NewWingetClient() WingetClient {
	return &WindowsWingetClient{}
}

// IsAvailable reports whether winget.exe can be found in PATH.
func (c *WindowsWingetClient) IsAvailable() bool {
	_, err := exec.LookPath("winget.exe")
	return err == nil
}

// CheckUpgrades queries available updates via `winget upgrade --include-unknown`.
func (c *WindowsWingetClient) CheckUpgrades(ctx context.Context) ([]WingetUpgrade, error) {
	path, err := exec.LookPath("winget.exe")
	if err != nil {
		return nil, errors.New("未检测到 winget.exe，请先安装 Microsoft 应用安装程序")
	}
	cmd := exec.CommandContext(ctx, path,
		"upgrade",
		"--include-unknown",
		"--disable-interactivity",
		"--accept-source-agreements",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	parsed := ParseWingetUpgradeOutput(stdout.String())
	if len(parsed) > 0 {
		return parsed, nil
	}
	if runErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return nil, fmt.Errorf("winget upgrade failed: %s", msg)
		}
		return nil, fmt.Errorf("winget upgrade failed: %w", runErr)
	}
	return parsed, nil
}

// UpgradePackage silently upgrades the exact packageID via winget.
func (c *WindowsWingetClient) UpgradePackage(ctx context.Context, packageID string) error {
	id := strings.TrimSpace(packageID)
	if id == "" {
		return errors.New("package ID is empty")
	}
	path, err := exec.LookPath("winget.exe")
	if err != nil {
		return errors.New("未检测到 winget.exe")
	}
	cmd := exec.CommandContext(ctx, path,
		"upgrade",
		"--id", id,
		"--exact",
		"--silent",
		"--disable-interactivity",
		"--accept-package-agreements",
		"--accept-source-agreements",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(reANSI.ReplaceAll(out, nil)))
		if msg != "" {
			return fmt.Errorf("winget upgrade %s failed: %s", id, shortenWingetErr(msg))
		}
		return fmt.Errorf("winget upgrade %s failed: %w", id, err)
	}
	return nil
}

func shortenWingetErr(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t != "" && !isSpinnerLine(t) {
			if len(t) > 180 {
				return t[:180] + "…"
			}
			return t
		}
	}
	return ""
}

// ParseWingetUpgradeOutput parses stdout from `winget upgrade` by stripping ANSI/spinner
// noise, locating the dashed separator line, and splitting columns from right to left so
// CJK display widths in package names cannot corrupt version columns.
func ParseWingetUpgradeOutput(output string) []WingetUpgrade {
	cleaned := reANSI.ReplaceAllString(output, "")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	lines := strings.Split(cleaned, "\n")

	sepIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) >= 10 && strings.Trim(trimmed, "-") == "" {
			sepIdx = i
			break
		}
	}
	if sepIdx < 0 {
		return nil
	}

	var upgrades []WingetUpgrade
	for _, raw := range lines[sepIdx+1:] {
		line := strings.TrimSpace(raw)
		if line == "" || isSpinnerLine(line) {
			continue
		}
		// Stop at summary lines such as "11 upgrades available." or "11 个可用升级。"
		lower := strings.ToLower(line)
		if strings.Contains(lower, "upgrades available") ||
			strings.Contains(lower, "upgrade available") ||
			strings.Contains(line, "可用升级") ||
			strings.Contains(lower, "require explicit") ||
			strings.Contains(line, "需要明确") {
			break
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// Parse right-to-left: [Name...] <ID> [<] <Version> <Available> [Source]
		idx := len(fields) - 1
		source := ""
		// Known trailing source token (winget / msstore).
		if strings.EqualFold(fields[idx], "winget") || strings.EqualFold(fields[idx], "msstore") {
			source = fields[idx]
			idx--
		}
		if idx < 2 {
			continue
		}
		available := fields[idx]
		idx--
		version := fields[idx]
		idx--
		// Handle "< 2.10.0" prefix attached as a separate token before version.
		if idx >= 1 && fields[idx] == "<" {
			version = "< " + version
			idx--
		}
		if idx < 1 {
			continue
		}
		id := fields[idx]
		name := strings.Join(fields[:idx], " ")
		if name == "" || id == "" || available == "" {
			continue
		}
		// Skip placeholder/header artifacts.
		if !strings.Contains(id, ".") && source == "" {
			continue
		}
		upgrades = append(upgrades, WingetUpgrade{
			Name:      name,
			ID:        id,
			Version:   version,
			Available: available,
			Source:    source,
		})
	}
	return upgrades
}

func isSpinnerLine(s string) bool {
	if len(s) <= 2 && strings.Trim(s, `-\|/`+" \t█▓▒░") == "" {
		return true
	}
	return false
}
