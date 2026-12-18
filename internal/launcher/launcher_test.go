package launcher

import (
	"context"
	"path/filepath"
	"testing"

	"arca/internal/model"
	"arca/internal/store"
)

type stubShellLauncher struct {
	launchedExe   string
	launchedArgs  string
	launchedDir   string
	launchedAdmin bool
	launchedUWP   string
	openedLoc     string
	jumpedRegKey  string
}

func (s *stubShellLauncher) Launch(exePath, args, workingDir string, runAsAdmin bool) error {
	s.launchedExe = exePath
	s.launchedArgs = args
	s.launchedDir = workingDir
	s.launchedAdmin = runAsAdmin
	return nil
}

func (s *stubShellLauncher) LaunchUWP(aumidOrShellPath, args string) error {
	s.launchedUWP = aumidOrShellPath
	s.launchedArgs = args
	return nil
}

func (s *stubShellLauncher) OpenFileLocation(path string) error {
	s.openedLoc = path
	return nil
}

func (s *stubShellLauncher) JumpToRegistryKey(regKeyPath string) error {
	s.jumpedRegKey = regKeyPath
	return nil
}

func TestLauncherService_LaunchRecordsStatsAndDefaultsWorkingDir(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "launcher-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	if err := st.UpsertScannedApps(ctx, "builtin_registry", []model.ScannedApp{
		{
			AppID:      "app-7z",
			SourceType: "registry",
			SourceID:   "builtin_registry",
			RawName:    "7-Zip",
			ExePath:    `C:\Program Files\7-Zip\7zFM.exe`,
		},
	}); err != nil {
		t.Fatal(err)
	}

	shell := &stubShellLauncher{}
	svc := NewService(shell, st)

	apps, err := st.ListMergedApps(ctx, model.AppFilter{})
	if err != nil || len(apps) != 1 {
		t.Fatalf("ListMergedApps error=%v len=%d", err, len(apps))
	}
	app := apps[0]
	app.CustomArgs = "--check"

	if err := svc.LaunchApp(ctx, app, true); err != nil {
		t.Fatalf("LaunchApp() error = %v", err)
	}
	if shell.launchedExe != `C:\Program Files\7-Zip\7zFM.exe` {
		t.Fatalf("launchedExe = %q", shell.launchedExe)
	}
	if shell.launchedDir != `C:\Program Files\7-Zip` {
		t.Fatalf("launchedDir = %q, want exe parent dir", shell.launchedDir)
	}
	if !shell.launchedAdmin || shell.launchedArgs != "--check" {
		t.Fatalf("admin=%t args=%q", shell.launchedAdmin, shell.launchedArgs)
	}

	updated, err := st.ListMergedApps(ctx, model.AppFilter{})
	if err != nil || len(updated) != 1 {
		t.Fatal(err)
	}
	if updated[0].LaunchCount != 1 || updated[0].LastLaunchedAt == nil {
		t.Fatalf("expected launch stats updated, got count=%d last=%v", updated[0].LaunchCount, updated[0].LastLaunchedAt)
	}
}

func TestLauncherService_UWP_Location_Registry(t *testing.T) {
	shell := &stubShellLauncher{}
	svc := NewService(shell, nil)

	uwp := model.MergedApp{
		AppID:             "uwp-1",
		SourceType:        "uwp",
		ExePath:           `shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`,
		UWPAppUserModelID: `Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`,
		InstallLocation:   `C:\Program Files\WindowsApps\Calc`,
	}
	if err := svc.LaunchApp(context.Background(), uwp, false); err != nil {
		t.Fatalf("LaunchApp(UWP) error = %v", err)
	}
	if shell.launchedUWP != uwp.UWPAppUserModelID {
		t.Fatalf("launchedUWP = %q, want %q", shell.launchedUWP, uwp.UWPAppUserModelID)
	}
	if err := svc.OpenLocation(uwp); err != nil {
		t.Fatalf("OpenLocation(UWP) error = %v", err)
	}
	if shell.openedLoc != uwp.InstallLocation {
		t.Fatalf("openedLoc = %q, want %q", shell.openedLoc, uwp.InstallLocation)
	}

	regApp := model.MergedApp{
		RegistryKeyPath: `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\7-Zip`,
	}
	if err := svc.OpenRegistry(regApp); err != nil {
		t.Fatalf("OpenRegistry() error = %v", err)
	}
	if shell.jumpedRegKey != regApp.RegistryKeyPath {
		t.Fatalf("jumpedRegKey = %q", shell.jumpedRegKey)
	}
}

