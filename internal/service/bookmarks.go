package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"arca/internal/model"
)

// BookmarkLink represents a single HTTP(S) bookmark extracted from a browser.
type BookmarkLink struct {
	Name     string
	URL      string
	Category string
}

// BookmarkFolder represents a discovered browser bookmark folder that can be
// imported directly as an Arca Workbench workspace.
type BookmarkFolder struct {
	Browser    string
	Profile    string
	FolderName string
	FolderPath string
	Links      []BookmarkLink
}

type chromiumBookmarksFile struct {
	Roots struct {
		BookmarkBar chromiumBookmarkNode `json:"bookmark_bar"`
		Other       chromiumBookmarkNode `json:"other"`
		Synced      chromiumBookmarkNode `json:"synced"`
	} `json:"roots"`
}

type chromiumBookmarkNode struct {
	Type     string                 `json:"type"`
	Name     string                 `json:"name"`
	URL      string                 `json:"url"`
	Children []chromiumBookmarkNode `json:"children"`
}

// ParseChromiumBookmarks parses a Chromium-family Bookmarks JSON file (Edge, Chrome,
// Brave, Vivaldi) and returns every folder containing at least one HTTP(S) link.
// Direct links inside a folder get an empty Category (filled by defaultCategory on import),
// while links inside nested subfolders inherit their immediate subfolder name as Category.
func ParseChromiumBookmarks(browser, profile string, data []byte) ([]BookmarkFolder, error) {
	var parsed chromiumBookmarksFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse %s bookmarks: %w", browser, err)
	}

	var folders []BookmarkFolder
	roots := []chromiumBookmarkNode{
		parsed.Roots.BookmarkBar,
		parsed.Roots.Other,
		parsed.Roots.Synced,
	}
	for _, root := range roots {
		if len(root.Children) == 0 {
			continue
		}
		walkChromiumFolder(browser, profile, root, "", &folders)
	}
	return folders, nil
}

func walkChromiumFolder(browser, profile string, node chromiumBookmarkNode, parentPath string, out *[]BookmarkFolder) {
	name := strings.TrimSpace(node.Name)
	if name == "" {
		name = "Bookmarks"
	}
	fullPath := name
	if parentPath != "" {
		fullPath = parentPath + " / " + name
	}

	links := collectFolderLinks(node, "", make(map[string]bool))
	if len(links) > 0 {
		*out = append(*out, BookmarkFolder{
			Browser:    browser,
			Profile:    profile,
			FolderName: name,
			FolderPath: fullPath,
			Links:      links,
		})
	}
	for _, child := range node.Children {
		if strings.EqualFold(child.Type, "folder") {
			walkChromiumFolder(browser, profile, child, fullPath, out)
		}
	}
}

func collectFolderLinks(node chromiumBookmarkNode, currentCategory string, seen map[string]bool) []BookmarkLink {
	var links []BookmarkLink
	for _, child := range node.Children {
		switch strings.ToLower(child.Type) {
		case "url":
			rawURL := strings.TrimSpace(child.URL)
			if !isHTTPBookmarkURL(rawURL) || seen[rawURL] {
				continue
			}
			seen[rawURL] = true
			title := strings.TrimSpace(child.Name)
			if title == "" {
				title = rawURL
			}
			links = append(links, BookmarkLink{
				Name:     title,
				URL:      rawURL,
				Category: currentCategory,
			})
		case "folder":
			subCat := strings.TrimSpace(child.Name)
			if subCat == "" {
				subCat = currentCategory
			}
			links = append(links, collectFolderLinks(child, subCat, seen)...)
		}
	}
	return links
}

func isHTTPBookmarkURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// DiscoverBrowserBookmarkFolders scans standard Windows %LocalAppData% locations
// for Chromium-family browsers (Edge, Chrome, Brave, Vivaldi) without requiring
// any browser extension.
func DiscoverBrowserBookmarkFolders() ([]BookmarkFolder, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return nil, errors.New("LOCALAPPDATA is not set")
	}
	browsers := []struct {
		name string
		root string
	}{
		{"Edge", filepath.Join(localAppData, "Microsoft", "Edge", "User Data")},
		{"Chrome", filepath.Join(localAppData, "Google", "Chrome", "User Data")},
		{"Brave", filepath.Join(localAppData, "BraveSoftware", "Brave-Browser", "User Data")},
		{"Vivaldi", filepath.Join(localAppData, "Vivaldi", "User Data")},
	}

	var all []BookmarkFolder
	for _, b := range browsers {
		entries, err := os.ReadDir(b.root)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			prof := ent.Name()
			if prof != "Default" && !strings.HasPrefix(prof, "Profile ") {
				continue
			}
			bmPath := filepath.Join(b.root, prof, "Bookmarks")
			data, err := os.ReadFile(bmPath)
			if err != nil {
				continue
			}
			folders, err := ParseChromiumBookmarks(b.name, prof, data)
			if err != nil {
				continue
			}
			all = append(all, folders...)
		}
	}
	return all, nil
}

// ImportBookmarkFolder creates a new workspace from folder and inserts all its
// HTTP(S) bookmarks as URL shortcuts, preserving immediate subfolder categories.
// Favicons and page descriptions are fetched asynchronously with bounded concurrency.
func (s *WorkbenchService) ImportBookmarkFolder(
	ctx context.Context,
	folder BookmarkFolder,
	workspaceName, defaultCategory string,
	onIconReady func(),
) (model.Workspace, int, error) {
	if s == nil || s.store == nil {
		return model.Workspace{}, 0, errors.New("workbench store unavailable")
	}
	name := strings.TrimSpace(workspaceName)
	if name == "" {
		name = strings.TrimSpace(folder.FolderName)
	}
	if name == "" {
		return model.Workspace{}, 0, errors.New("workspace name is empty")
	}
	if strings.TrimSpace(defaultCategory) == "" {
		defaultCategory = "常用网址"
	}

	ws, err := s.CreateWorkspace(ctx, name)
	if err != nil {
		return model.Workspace{}, 0, err
	}

	var created []model.WorkbenchItem
	baseNano := time.Now().UnixNano()
	for i, link := range folder.Links {
		rawURL := strings.TrimSpace(link.URL)
		if !isHTTPBookmarkURL(rawURL) {
			continue
		}
		cat := strings.TrimSpace(link.Category)
		if cat == "" {
			cat = defaultCategory
		}
		title := strings.TrimSpace(link.Name)
		if title == "" {
			title = rawURL
		}
		item := model.WorkbenchItem{
			ID:          fmt.Sprintf("wbi_%d_%d", baseNano, i),
			WorkspaceID: ws.ID,
			Category:    cat,
			ItemType:    model.ItemTypeURL,
			Name:        title,
			Target:      rawURL,
			SortOrder:   (i + 1) * 10,
		}
		if err := s.store.UpsertWorkbenchItem(ctx, item); err != nil {
			continue
		}
		created = append(created, item)
	}

	if len(created) > 0 && s.iconCacheDir != "" {
		go func(items []model.WorkbenchItem) {
			sem := make(chan struct{}, 4)
			for _, it := range items {
				sem <- struct{}{}
				itemCopy := it
				go func() {
					defer func() { <-sem }()
					s.enrichURLSync(itemCopy, itemCopy.Name, true, onIconReady)
				}()
			}
		}(created)
	}

	return ws, len(created), nil
}
