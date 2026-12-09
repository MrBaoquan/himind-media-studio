package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const projectLinkSchema = "himind.media.project-link.v1"

type projectLinkInput struct {
	ProjectID  string `json:"project_id"`
	SourceRoot string `json:"source_workspace_root"`
	AccountID  string `json:"account_id"`
	AlbumID    string `json:"album_id"`
}

type projectLink struct {
	Schema    string `json:"schema"`
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	Source    string `json:"source_workspace_root"`
}

type discoveredProjectLink struct {
	projectLink
	AccountID string
	AlbumID   string
	AlbumRoot string
}

func projectLinksFolder(albumRoot string) string {
	return filepath.Join(albumRoot, metadataDir, "project-links")
}

func (link discoveredProjectLink) sourceRoot() string {
	if filepath.IsAbs(link.Source) {
		return filepath.Clean(link.Source)
	}
	return filepath.Join(link.AlbumRoot, filepath.FromSlash(link.Source))
}

func projectRootKey(root, id string) string {
	folder := filepath.Clean(root)
	if runtime.GOOS == "windows" {
		folder = strings.ToLower(folder)
	}
	return folder + "\x00" + id
}

func discoverProjectLinks(accounts []creationAccountLocation) []discoveredProjectLink {
	var links []discoveredProjectLink
	for _, account := range accounts {
		for _, album := range account.Albums {
			folder := projectLinksFolder(album.WorkspaceRoot)
			entries, _ := os.ReadDir(folder)
			for _, entry := range entries {
				id := strings.TrimSuffix(entry.Name(), ".json")
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || !idPattern.MatchString(id) {
					continue
				}
				var link projectLink
				if readJSON(filepath.Join(folder, entry.Name()), &link) == nil &&
					link.Schema == projectLinkSchema && link.ProjectID == id && link.Source != "" {
					links = append(links, discoveredProjectLink{projectLink: link, AccountID: account.ID, AlbumID: album.ID, AlbumRoot: album.WorkspaceRoot})
				}
			}
		}
	}
	return links
}

func applyProjectLinks(items []project, accounts []creationAccountLocation) []project {
	index := make(map[string]int, len(items))
	for i, item := range items {
		index[projectRootKey(item.WorkspaceRoot, item.ID)] = i
	}
	for _, link := range discoverProjectLinks(accounts) {
		root := link.sourceRoot()
		key := projectRootKey(root, link.ProjectID)
		i, exists := index[key]
		if !exists {
			item := project{ID: link.ProjectID, Name: link.Name, WorkspaceRoot: root, ProjectLinkState: "missing"}
			if stored, err := loadProject(root, link.ProjectID); err == nil && stored.ID == link.ProjectID {
				item = stored
				item.WorkspaceRoot, item.Recipe = root, nil
			}
			i = len(items)
			index[key] = i
			items = append(items, item)
		}
		if items[i].OwnerAccountID != "" || items[i].ProjectLinkState == "linked" {
			continue
		}
		items[i].OwnerAccountID, items[i].AlbumID = link.AccountID, link.AlbumID
		if items[i].ProjectLinkState == "" {
			items[i].ProjectLinkState = "linked"
		}
	}
	return items
}

func saveProjectLink(in requestInput) (any, *himindjsonrpc.Error) {
	input := in.ProjectLink
	if input == nil || !idPattern.MatchString(input.ProjectID) || !idPattern.MatchString(input.AccountID) || !idPattern.MatchString(input.AlbumID) {
		return nil, himindjsonrpc.InvalidParams("请指定项目和目标账号、专辑")
	}
	projectSpacesMu.Lock()
	defer projectSpacesMu.Unlock()
	root, err := projectWorkspace(in.WorkspaceRoot, false)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	source, err := validateProjectLocation(input.SourceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(source, input.ProjectID)
	if err != nil || (item.ID != "" && item.ID != input.ProjectID) {
		return nil, himindjsonrpc.InvalidParams("所选原目录中找不到同一项目")
	}
	if item.OwnerAccountID != "" {
		return nil, himindjsonrpc.InvalidParams("该项目已有独立账号归属")
	}
	accounts := discoverCreationAccounts(root)
	account, ok := findProjectAccount(accounts, input.AccountID)
	if !ok {
		return nil, himindjsonrpc.InvalidParams("找不到目标账号")
	}
	album, ok := findProjectAlbum(account, input.AlbumID)
	if !ok {
		return nil, himindjsonrpc.InvalidParams("找不到目标专辑")
	}
	for _, previous := range discoverProjectLinks(accounts) {
		if previous.ProjectID != input.ProjectID {
			continue
		}
		if previous.AccountID != account.ID || previous.AlbumID != album.ID {
			return nil, himindjsonrpc.InvalidParams("该项目已归入其他专辑")
		}
		if projectRootKey(previous.sourceRoot(), item.ID) != projectRootKey(source, item.ID) {
			if _, readErr := loadProject(previous.sourceRoot(), input.ProjectID); readErr == nil {
				return nil, himindjsonrpc.InvalidParams("原项目仍可打开，请核对是否为重复副本")
			}
		}
	}
	storedSource := source
	if rel, relErr := filepath.Rel(root, source); relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		if rel, relErr = filepath.Rel(album.WorkspaceRoot, source); relErr == nil {
			storedSource = filepath.ToSlash(rel)
		}
	}
	file := filepath.Join(projectLinksFolder(album.WorkspaceRoot), input.ProjectID+".json")
	record := projectLink{Schema: projectLinkSchema, ProjectID: input.ProjectID, Name: item.Name, Source: storedSource}
	if err := writeProjectSpaceJSON(file, record); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]string{"project_id": input.ProjectID, "source_workspace_root": source, "target_album_root": album.WorkspaceRoot, "link_path": file}, nil
}
