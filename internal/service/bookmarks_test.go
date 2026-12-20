package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"image/png"
	"path/filepath"
	"testing"

	"arca/internal/store"
)

func TestParseChromiumBookmarks(t *testing.T) {
	sample := []byte(`{
		"roots": {
			"bookmark_bar": {
				"type": "folder",
				"name": "收藏夹栏",
				"children": [
					{
						"type": "folder",
						"name": "研发",
						"children": [
							{"type": "url", "name": "GitHub", "url": "https://github.com"},
							{"type": "url", "name": "JS", "url": "javascript:void(0)"},
							{"type": "url", "name": "Internal", "url": "chrome://settings"},
							{"type": "url", "name": "GitHub Dup", "url": "https://github.com"},
							{
								"type": "folder",
								"name": "文档",
								"children": [
									{"type": "url", "name": "Go Docs", "url": "https://go.dev/doc/"}
								]
							}
						]
					}
				]
			}
		}
	}`)

	folders, err := ParseChromiumBookmarks("Edge", "Default", sample)
	if err != nil {
		t.Fatalf("ParseChromiumBookmarks() error = %v", err)
	}
	if len(folders) != 3 {
		t.Fatalf("len(folders) = %d, want 3 (root, 研发, 文档)", len(folders))
	}

	var devFolder *BookmarkFolder
	for i := range folders {
		if folders[i].FolderName == "研发" {
			devFolder = &folders[i]
			break
		}
	}
	if devFolder == nil {
		t.Fatal("expected folder 研发")
	}
	if len(devFolder.Links) != 2 {
		t.Fatalf("len(研发.Links) = %d, want 2 (filtered & deduplicated): %+v", len(devFolder.Links), devFolder.Links)
	}
	if devFolder.Links[0].Category != "" || devFolder.Links[0].URL != "https://github.com" {
		t.Errorf("unexpected direct link: %+v", devFolder.Links[0])
	}
	if devFolder.Links[1].Category != "文档" || devFolder.Links[1].URL != "https://go.dev/doc/" {
		t.Errorf("unexpected nested link: %+v", devFolder.Links[1])
	}
}

func TestImportBookmarkFolder(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "bm-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	svc := NewWorkbenchService(st, nil, nil, "")
	folder := BookmarkFolder{
		Browser:    "Chrome",
		Profile:    "Default",
		FolderName: "AI 工具",
		FolderPath: "书签栏 / AI 工具",
		Links: []BookmarkLink{
			{Name: "Claude", URL: "https://claude.ai", Category: ""},
			{Name: "Go", URL: "https://go.dev", Category: "研发"},
		},
	}

	ws, count, err := svc.ImportBookmarkFolder(context.Background(), folder, "", "常用网址", nil)
	if err != nil {
		t.Fatalf("ImportBookmarkFolder() error = %v", err)
	}
	if ws.Name != "AI 工具" || count != 2 {
		t.Fatalf("got ws=%q count=%d, want AI 工具 / 2", ws.Name, count)
	}
	items, err := svc.ListItems(context.Background(), ws.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0].Category != "常用网址" || items[1].Category != "研发" {
		t.Errorf("unexpected categories: %+v", items)
	}
}

func TestExtractPNGFromFaviconBytes_32BitBMPInICO(t *testing.T) {
	// Build a minimal 2x2 32-bit uncompressed DIB wrapped in an ICO container.
	const w, h = 2, 2
	dib := make([]byte, 40+w*h*4)
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], w)
	binary.LittleEndian.PutUint32(dib[8:12], h*2) // ICO DIB doubles height for XOR+AND masks
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	// Fill bottom-left pixel (row 0 in bottom-up DIB) with opaque red (BGRA = 0,0,255,255)
	dib[40] = 0
	dib[41] = 0
	dib[42] = 255
	dib[43] = 255

	ico := make([]byte, 6+16+len(dib))
	binary.LittleEndian.PutUint16(ico[0:2], 0)
	binary.LittleEndian.PutUint16(ico[2:4], 1)
	binary.LittleEndian.PutUint16(ico[4:6], 1)
	ico[6] = w
	ico[7] = h
	binary.LittleEndian.PutUint32(ico[14:18], uint32(len(dib)))
	binary.LittleEndian.PutUint32(ico[18:22], 22)
	copy(ico[22:], dib)

	pngBytes, ok := extractPNGFromFaviconBytes(ico)
	if !ok {
		t.Fatal("expected 32-bit BMP-in-ICO to decode into PNG")
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode() error = %v", err)
	}
	if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		t.Fatalf("got size %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), w, h)
	}
}
