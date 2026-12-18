package service

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"arca/internal/model"
	"arca/internal/store"
	"arca/internal/win32"
)

type stubWorkbenchShell struct {
	launchedExe   string
	launchedArgs  string
	launchedDir   string
	launchedAdmin bool
	launchedUWP   string
	openedFolder  string
}

func (s *stubWorkbenchShell) Launch(exePath, args, workingDir string, runAsAdmin bool) error {
	s.launchedExe = exePath
	s.launchedArgs = args
	s.launchedDir = workingDir
	s.launchedAdmin = runAsAdmin
	return nil
}

func (s *stubWorkbenchShell) LaunchUWP(aumidOrShellPath, args string) error {
	s.launchedUWP = aumidOrShellPath
	s.launchedArgs = args
	return nil
}

func (s *stubWorkbenchShell) OpenFileLocation(path string) error {
	s.openedFolder = path
	return nil
}

func (s *stubWorkbenchShell) JumpToRegistryKey(string) error { return nil }

func TestWorkbenchService_WorkspacesShortcutsAndOpen(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "wb-svc-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	shell := &stubWorkbenchShell{}
	svc := NewWorkbenchService(st, shell, nil, "")
	ctx := context.Background()

	if err := svc.DeleteWorkspace(ctx, "default"); err == nil {
		t.Fatal("expected error deleting last remaining workspace")
	}

	ws, err := svc.CreateWorkspace(ctx, "运维台")
	if err != nil {
		t.Fatalf("CreateWorkspace() error = %v", err)
	}
	if err := svc.RenameWorkspace(ctx, ws.ID, "极客运维"); err != nil {
		t.Fatalf("RenameWorkspace() error = %v", err)
	}

	urlItem, err := svc.SaveItem(ctx, model.WorkbenchItem{
		WorkspaceID: ws.ID,
		Category:    "常用网址",
		ItemType:    model.ItemTypeURL,
		Name:        "代码仓库",
		Description: "GitHub 首页",
		Target:      "github.com",
	}, nil)
	if err != nil {
		t.Fatalf("SaveItem(URL) error = %v", err)
	}
	if urlItem.Target != "https://github.com" {
		t.Fatalf("Target = %q, want normalized https://github.com", urlItem.Target)
	}

	filtered, err := svc.ListItems(ctx, ws.ID, "dmck")
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 || filtered[0].ID != urlItem.ID {
		t.Fatalf("expected pinyin query to match URL item, got %+v", filtered)
	}

	if err := svc.OpenItem(ctx, urlItem); err != nil {
		t.Fatalf("OpenItem(URL) error = %v", err)
	}
	if shell.launchedExe != "https://github.com" {
		t.Fatalf("launchedExe = %q, want https://github.com", shell.launchedExe)
	}

	folderItem, err := svc.SaveItem(ctx, model.WorkbenchItem{
		WorkspaceID: ws.ID,
		ItemType:    model.ItemTypeFolder,
		Name:        "工具目录",
		Target:      `D:\Tools`,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.OpenItem(ctx, folderItem); err != nil {
		t.Fatal(err)
	}
	if shell.openedFolder != `D:\Tools` {
		t.Fatalf("openedFolder = %q, want D:\\Tools", shell.openedFolder)
	}
}

func TestWorkbenchService_QuickAdd_AutoParsesURLFolderAndExe(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "wb-quick-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	// Build tiny valid PNG for <link rel="icon">
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{G: 200, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/logo.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBuf.Bytes())
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head><title>Arca Docs - Home</title><meta name="description" content="极简本地应用与工作台"><link rel="icon" href="/logo.png"></head></html>`))
		}
	}))
	defer ts.Close()

	iconDir := t.TempDir()
	svc := NewWorkbenchService(st, &stubWorkbenchShell{}, &fakeIconExtractor{}, iconDir)
	svc.SetPEInspector(&fakePEInspector{info: win32.PEVersionInfo{
		ProductName:     "QuickTool",
		FileDescription: "极客快捷工具",
	}})

	done := make(chan struct{}, 2)
	ctx := context.Background()
	item, err := svc.QuickAdd(ctx, "default", ts.URL, func() { done <- struct{}{} })
	if err != nil {
		t.Fatalf("QuickAdd(URL) error = %v", err)
	}
	if item.ItemType != model.ItemTypeURL {
		t.Fatalf("ItemType = %q, want url", item.ItemType)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for async URL enrichment")
	}

	items, err := svc.ListItems(ctx, "default", "")
	if err != nil || len(items) != 1 {
		t.Fatalf("ListItems error=%v len=%d", err, len(items))
	}
	got := items[0]
	if got.Name != "Arca Docs - Home" || got.Description != "极简本地应用与工作台" || got.IconCacheFile == "" {
		t.Fatalf("unexpected enriched URL item: %+v", got)
	}

	// Test local directory & local exe
	dir := t.TempDir()
	exePath := filepath.Join(dir, "tool.exe")
	if err := os.WriteFile(exePath, []byte("mz"), 0o644); err != nil {
		t.Fatal(err)
	}
	if added, err := svc.AddDroppedPaths(ctx, "default", []string{dir, exePath}, nil); err != nil || added != 2 {
		t.Fatalf("AddDroppedPaths() = (%d, %v), want (2, nil)", added, err)
	}
}
