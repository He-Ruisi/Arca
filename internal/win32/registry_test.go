package win32

import (
	"context"
	"runtime"
	"testing"
)

func TestShouldIgnoreUninstallEntry(t *testing.T) {
	valid := RegistryUninstallEntry{
		DisplayName:     "7-Zip 24.08 (x64)",
		UninstallString: `"C:\Program Files\7-Zip\Uninstall.exe"`,
	}
	if ShouldIgnoreUninstallEntry(valid) {
		t.Fatal("expected normal entry not to be ignored")
	}

	cases := []struct {
		name  string
		entry RegistryUninstallEntry
	}{
		{name: "empty name", entry: RegistryUninstallEntry{UninstallString: "unins000.exe"}},
		{name: "system component", entry: RegistryUninstallEntry{DisplayName: "Hidden", UninstallString: "x", SystemComponent: 1}},
		{name: "no uninstall string", entry: RegistryUninstallEntry{DisplayName: "NoUninstall"}},
		{name: "parent key present", entry: RegistryUninstallEntry{DisplayName: "Sub", UninstallString: "x", ParentKeyName: "Parent"}},
		{name: "security update release type", entry: RegistryUninstallEntry{DisplayName: "Patch", UninstallString: "x", ReleaseType: "Security Update"}},
		{name: "KB update title", entry: RegistryUninstallEntry{DisplayName: "Security Update for Windows (KB5001234)", UninstallString: "x"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !ShouldIgnoreUninstallEntry(tc.entry) {
				t.Fatalf("expected entry %q to be ignored", tc.name)
			}
		})
	}
}

func TestExtractExePath(t *testing.T) {
	tests := []struct {
		name      string
		icon      string
		install   string
		uninstall string
		want      string
	}{
		{
			name: "quoted path with resource index",
			icon: `"C:\Program Files\7-Zip\7zFM.exe",-101`,
			want: `C:\Program Files\7-Zip\7zFM.exe`,
		},
		{
			name: "unquoted path with resource index",
			icon: `C:\Tools\Everything\Everything.exe,0`,
			want: `C:\Tools\Everything\Everything.exe`,
		},
		{
			name:      "fallback to uninstall exe when non-generic",
			icon:      "",
			uninstall: `"D:\Apps\MyTool\MyTool.exe" --uninstall`,
			want:      `D:\Apps\MyTool\MyTool.exe`,
		},
		{
			name:      "ignore msiexec uninstaller fallback",
			icon:      "",
			uninstall: `MsiExec.exe /X{1234}`,
			want:      "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractExePath(tc.icon, tc.install, tc.uninstall)
			if got != tc.want {
				t.Fatalf("ExtractExePath() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizeRegistryEntry(t *testing.T) {
	app := NormalizeRegistryEntry(RegistryUninstallEntry{
		RegistryKeyPath: `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Git_is1`,
		DisplayName:     "Git",
		DisplayVersion:  "2.45.0",
		Publisher:       "The Git Development Community",
		DisplayIcon:     `"C:\Program Files\Git\mingw64\share\git\git-for-windows.ico"`,
		InstallLocation: `C:\Program Files\Git\`,
		UninstallString: `"C:\Program Files\Git\unins000.exe"`,
		EstimatedSizeKB: 350000,
	})
	if app.SourceType != "registry" || app.SourceID != "builtin_registry" {
		t.Fatalf("unexpected source fields: %+v", app)
	}
	if app.AutoCategoryID != "dev" {
		t.Fatalf("AutoCategoryID = %q, want dev", app.AutoCategoryID)
	}
	if app.WorkingDir != `C:\Program Files\Git` {
		t.Fatalf("WorkingDir = %q, want cleaned install location", app.WorkingDir)
	}
	if app.AppID == "" {
		t.Fatal("expected non-empty AppID")
	}
}

func TestWindowsRegistryScanner_Smoke(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	scanner := NewRegistryScanner()
	entries, err := scanner.ScanUninstallEntries(context.Background())
	if err != nil {
		t.Fatalf("ScanUninstallEntries() error = %v", err)
	}
	t.Logf("discovered %d registry uninstall entries", len(entries))
}

