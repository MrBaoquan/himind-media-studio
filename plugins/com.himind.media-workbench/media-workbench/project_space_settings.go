package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

var projectSpacesMu sync.Mutex

type projectSpaceInput struct {
	NamingPattern         *string                 `json:"naming_pattern,omitempty"`
	Kind                  string                  `json:"kind"`
	Name                  string                  `json:"name"`
	AccountID             string                  `json:"account_id,omitempty"`
	AlbumID               string                  `json:"album_id,omitempty"`
	DefaultCover          *coverTemplateReference `json:"default_cover"`
	DefaultDeliveryPreset string                  `json:"default_delivery_preset,omitempty"`
}

func findProjectAccount(accounts []creationAccountLocation, id string) (creationAccountLocation, bool) {
	for _, account := range accounts {
		if account.ID == id {
			return account, true
		}
	}
	return creationAccountLocation{}, false
}

func findProjectAlbum(account creationAccountLocation, id string) (creationAlbumLocation, bool) {
	for _, album := range account.Albums {
		if album.ID == id {
			return album, true
		}
	}
	return creationAlbumLocation{}, false
}

func newProjectSpaceFolder(parent, name string) (string, error) {
	if name == "" || utf8.RuneCountInString(name) > 60 ||
		strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") ||
		strings.ContainsAny(name, "\\/:*?\"<>|") || strings.IndexFunc(name, unicode.IsControl) >= 0 ||
		projectDiscoveryIgnoredDirs[strings.ToLower(name)] {
		return "", fmt.Errorf("请使用 1 到 60 个可作为文件夹名称的字符")
	}
	folder := filepath.Join(parent, name)
	if err := os.Mkdir(folder, 0755); err != nil {
		if os.IsExist(err) {
			return "", fmt.Errorf("已存在同名文件夹，请使用其他名称")
		}
		return "", err
	}
	return folder, nil
}

func writeProjectSpaceJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".project-space-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	encoder := json.NewEncoder(temp)
	encoder.SetIndent("", "  ")
	writeErr := encoder.Encode(value)
	closeErr := temp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp.Name(), path)
}

func saveProjectSpace(in requestInput) (any, *himindjsonrpc.Error) {
	input := in.ProjectSpace
	if input == nil || (input.Kind != "account" && input.Kind != "album") {
		return nil, himindjsonrpc.InvalidParams("请选择账号或专辑")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return nil, himindjsonrpc.InvalidParams("请输入 1 到 60 个字符的名称")
	}
	if input.DefaultCover != nil {
		ref := *input.DefaultCover
		if ref.TemplateID == "" || (ref.PackID != "" && ref.PackContentSHA256 == "") {
			return nil, himindjsonrpc.InvalidParams("默认封面缺少模板 ID 或包摘要")
		}
		if err := validateCoverTemplateReference(ref); err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	if preset := input.DefaultDeliveryPreset; preset != "" && deliveryPresetByID(preset).ID != preset {
		return nil, himindjsonrpc.InvalidParams("默认交付规格不可用")
	}
	projectSpacesMu.Lock()
	defer projectSpacesMu.Unlock()
	root, err := projectWorkspace(in.WorkspaceRoot, true)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	account, accountFound := findProjectAccount(discoverCreationAccounts(root), input.AccountID)
	var folder, id, descriptor string
	var value any
	if input.Kind == "account" {
		if input.AccountID != "" && !accountFound {
			return nil, himindjsonrpc.InvalidParams("所选账号已不存在")
		}
		folder, id, descriptor = account.WorkspaceRoot, account.ID, "account.json"
		if !accountFound {
			folder, err = newProjectSpaceFolder(root, name)
			id = newProjectSpaceID("account", name)
		}
		pattern := account.NamingPattern
		if input.NamingPattern != nil {
			pattern = *input.NamingPattern
		}
		if !validNamingPattern(pattern) {
			return nil, himindjsonrpc.InvalidParams("请选择有效的成片命名规则")
		}
		value = creationAccount{NamingPattern: pattern, Schema: creationAccountSchema, ID: id, Name: name, DefaultCover: input.DefaultCover, DefaultDeliveryPreset: input.DefaultDeliveryPreset}
	} else {
		if !accountFound {
			return nil, himindjsonrpc.InvalidParams("请先选择所属账号")
		}
		album, albumFound := findProjectAlbum(account, input.AlbumID)
		if input.AlbumID != "" && !albumFound {
			return nil, himindjsonrpc.InvalidParams("所选专辑已不存在")
		}
		folder, id, descriptor = album.WorkspaceRoot, album.ID, "album.json"
		if !albumFound {
			folder, err = newProjectSpaceFolder(account.WorkspaceRoot, name)
			id = newProjectSpaceID("album", name)
		}
		value = creationAlbum{Schema: creationAlbumSchema, ID: id, AccountID: account.ID, Name: name, DefaultCover: input.DefaultCover}
	}
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if _, err = validateProjectLocation(folder); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err = writeProjectSpaceJSON(filepath.Join(folder, metadataDir, descriptor), value); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"id": id, "workspace_root": folder, "accounts": discoverCreationAccounts(root)}, nil
}

func newProjectSpaceID(kind, name string) string {
	return kind + "-" + strings.TrimPrefix(projectIDForName(name+"-"+nextProjectTimestamp()), "project-")
}
