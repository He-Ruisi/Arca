package nirsoft

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"arca/internal/model"
	"arca/internal/store"
)

type stubShell struct {
	launchedExe string
	runAsAdmin  bool
	openedPath  string
}

func (s *stubShell) Launch(exePath, _, _ string, runAsAdmin bool) error {
	s.launchedExe = exePath
	s.runAsAdmin = runAsAdmin
	return nil
}
func (s *stubShell) LaunchUWP(string, string) error  { return nil }
func (s *stubShell) OpenFileLocation(p string) error { s.openedPath = p; return nil }
func (s *stubShell) JumpToRegistryKey(string) error  { return nil }

type stubIcons struct{}

func (s *stubIcons) ExtractPNG(_, _, _, dest string) error {
	return os.WriteFile(dest, []byte("png"), 0o644)
}

type stubRecycleBin struct {
	moved [][]string
}

func (s *stubRecycleBin) MoveToRecycleBin(paths []string) error {
	s.moved = append(s.moved, append([]string(nil), paths...))
	return nil
}

func buildTestZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestListTools_ChineseScenarioAndPinyinSearch(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "nirsoft-search.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	svc, err := NewService(st, &stubShell{}, &stubIcons{}, &stubRecycleBin{}, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	cases := []struct {
		query    string
		wantSlug string
	}{
		{query: "看端口", wantSlug: "currports"},
		{query: "kdk", wantSlug: "currports"},
		{query: "蓝屏", wantSlug: "bluescreenview"},
		{query: "右键卡顿", wantSlug: "shellexview"},
	}
	for _, tc := range cases {
		got, err := svc.ListTools(ctx, tc.query, "all")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || got[0].Tool.Slug != tc.wantSlug {
			t.Fatalf("ListTools(%q) = %+v, want slug %q", tc.query, got, tc.wantSlug)
		}
	}
}

func TestDownloadInstallLaunchAndRemove(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "nirsoft-dl.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	zipData := buildTestZip(t, map[string]string{
		"cports.exe": "mz-fake-exe",
		"readme.txt": "CurrPorts",
	})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipData)
	}))
	defer ts.Close()

	shell := &stubShell{}
	rb := &stubRecycleBin{}
	svc, err := NewService(st, shell, &stubIcons{}, rb, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc.SetHTTPClient(ts.Client())
	svc.SetCatalog([]model.NirSoftTool{
		{
			Slug:     "currports",
			Name:     "CurrPorts",
			ZhName:   "网络端口监控",
			ZhDesc:   "看端口占用",
			Category: "网络诊断",
			Tags:     []string{"看端口"},
			Version:  "2.75",
			ExeName:  "cports.exe",
			URL64:    ts.URL + "/cports-x64.zip",
			URL32:    ts.URL + "/cports.zip",
		},
	})

	ctx := context.Background()
	view, err := svc.DownloadAndInstall(ctx, "currports")
	if err != nil {
		t.Fatalf("DownloadAndInstall() error = %v", err)
	}
	if !view.Installed || view.InstalledInfo.SHA256 == "" || view.IconCacheFile == "" {
		t.Fatalf("unexpected installed view: %+v", view)
	}

	// Verify integration with scanned_apps / v_apps_merged
	merged, err := st.ListMergedApps(ctx, model.AppFilter{SourceType: "nirsoft"})
	if err != nil || len(merged) != 1 || merged[0].RawName != "网络端口监控" {
		t.Fatalf("expected nirsoft tool integrated into v_apps_merged, got %+v err=%v", merged, err)
	}

	if err := svc.Launch(ctx, "currports", true); err != nil {
		t.Fatalf("Launch() error = %v", err)
	}
	if !shell.runAsAdmin || shell.launchedExe != view.InstalledInfo.ExePath {
		t.Fatalf("unexpected launch: exe=%q admin=%t", shell.launchedExe, shell.runAsAdmin)
	}

	if err := svc.Remove(ctx, "currports"); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if len(rb.moved) != 1 {
		t.Fatalf("expected recycle bin move, got %v", rb.moved)
	}
	after, err := st.ListMergedApps(ctx, model.AppFilter{SourceType: "nirsoft"})
	if err != nil || len(after) != 0 {
		t.Fatalf("expected tool removed from v_apps_merged, got %d", len(after))
	}
}

func TestExtractZipSafe_RejectsZipSlip(t *testing.T) {
	badZip := buildTestZip(t, map[string]string{
		"../../evil.exe": "bad",
	})
	if err := extractZipSafe(badZip, t.TempDir()); err == nil {
		t.Fatal("expected zip-slip path traversal to fail")
	}
}

