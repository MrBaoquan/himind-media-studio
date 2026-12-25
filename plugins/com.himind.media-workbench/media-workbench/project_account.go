package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	creationAccountSchema = "himind.media.account.v1"
	creationAlbumSchema   = "himind.media.album.v1"
)

type creationAccount struct {
	NamingPattern         string                  `json:"naming_pattern,omitempty"`
	Schema                string                  `json:"schema"`
	ID                    string                  `json:"id"`
	Name                  string                  `json:"name"`
	DefaultCover          *coverTemplateReference `json:"default_cover,omitempty"`
	DefaultDeliveryPreset string                  `json:"default_delivery_preset,omitempty"`
}

type creationAlbum struct {
	Schema       string                  `json:"schema"`
	ID           string                  `json:"id"`
	AccountID    string                  `json:"account_id"`
	Name         string                  `json:"name"`
	DefaultCover *coverTemplateReference `json:"default_cover,omitempty"`
}

type creationAlbumLocation struct {
	ID            string                  `json:"id"`
	Name          string                  `json:"name"`
	WorkspaceRoot string                  `json:"workspace_root"`
	DefaultCover  *coverTemplateReference `json:"default_cover,omitempty"`
}

type creationAccountLocation struct {
	NamingPattern         string                  `json:"naming_pattern,omitempty"`
	EditingProfile        *editingProfile         `json:"editing_profile,omitempty"`
	ID                    string                  `json:"id"`
	Name                  string                  `json:"name"`
	WorkspaceRoot         string                  `json:"workspace_root"`
	Albums                []creationAlbumLocation `json:"albums"`
	DefaultCover          *coverTemplateReference `json:"default_cover,omitempty"`
	DefaultDeliveryPreset string                  `json:"default_delivery_preset,omitempty"`
}

func readCreationAccount(root string) (creationAccount, error) {
	var account creationAccount
	if err := readJSON(filepath.Join(root, metadataDir, "account.json"), &account); err != nil {
		return account, err
	}
	if account.Schema != creationAccountSchema || !idPattern.MatchString(account.ID) || strings.TrimSpace(account.Name) == "" {
		return account, fmt.Errorf("账号配置无效")
	}
	return account, nil
}

func readCreationAlbum(root string) (creationAlbum, error) {
	var album creationAlbum
	if err := readJSON(filepath.Join(root, metadataDir, "album.json"), &album); err != nil {
		return album, err
	}
	if album.Schema != creationAlbumSchema || !idPattern.MatchString(album.ID) ||
		!idPattern.MatchString(album.AccountID) || strings.TrimSpace(album.Name) == "" {
		return album, fmt.Errorf("专辑配置无效")
	}
	return album, nil
}

func creationSubfolders(root string) []string {
	entries, _ := os.ReadDir(root)
	folders := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") && !projectDiscoveryIgnoredDirs[entry.Name()] {
			folders = append(folders, filepath.Join(root, entry.Name()))
		}
	}
	return folders
}

// Discover portable descriptions beside the projects. Paths belong to this
// response, so moving the directory does not require rewriting any descriptor.
func discoverCreationAccounts(root string) []creationAccountLocation {
	accounts := make([]creationAccountLocation, 0)
	candidates := creationSubfolders(root)
	if _, err := readCreationAccount(root); err == nil {
		candidates = []string{root}
	}
	accountCounts := map[string]int{}
	for _, folder := range candidates {
		account, err := readCreationAccount(folder)
		if err != nil {
			continue
		}
		accountCounts[account.ID]++
		location := creationAccountLocation{NamingPattern: account.NamingPattern, EditingProfile: readEditingProfile(folder, account), ID: account.ID, Name: account.Name, WorkspaceRoot: folder, Albums: []creationAlbumLocation{}, DefaultCover: account.DefaultCover, DefaultDeliveryPreset: account.DefaultDeliveryPreset}
		albumCounts := map[string]int{}
		for _, subfolder := range creationSubfolders(folder) {
			album, err := readCreationAlbum(subfolder)
			if err == nil && album.AccountID == account.ID {
				albumCounts[album.ID]++
				location.Albums = append(location.Albums, creationAlbumLocation{ID: album.ID, Name: album.Name, WorkspaceRoot: subfolder, DefaultCover: album.DefaultCover})
			}
		}
		uniqueAlbums := location.Albums[:0]
		for _, album := range location.Albums {
			if albumCounts[album.ID] == 1 {
				uniqueAlbums = append(uniqueAlbums, album)
			}
		}
		location.Albums = uniqueAlbums
		accounts = append(accounts, location)
	}
	uniqueAccounts := accounts[:0]
	for _, account := range accounts {
		if accountCounts[account.ID] == 1 {
			uniqueAccounts = append(uniqueAccounts, account)
		}
	}
	return uniqueAccounts
}

func readCreationScope(parent string) (accountID, albumID string, cover *coverTemplateReference, err error) {
	album, albumErr := readCreationAlbum(parent)
	accountRoot := parent
	switch {
	case albumErr == nil:
		accountRoot = filepath.Dir(parent)
	case !os.IsNotExist(albumErr):
		return "", "", nil, fmt.Errorf("无法读取专辑配置：%w", albumErr)
	}

	account, accountErr := readCreationAccount(accountRoot)
	switch {
	case accountErr == nil:
		if album.ID != "" && album.AccountID != account.ID {
			return "", "", nil, fmt.Errorf("账号配置与专辑归属不一致")
		}
	case !os.IsNotExist(accountErr):
		return "", "", nil, fmt.Errorf("无法读取账号配置：%w", accountErr)
	case album.ID != "":
		return "", "", nil, fmt.Errorf("专辑缺少上级账号配置")
	default:
		return "", "", nil, nil
	}
	for _, ref := range []*coverTemplateReference{account.DefaultCover, album.DefaultCover} {
		if ref == nil {
			continue
		}
		if ref.TemplateID == "" || (ref.PackID != "" && ref.PackContentSHA256 == "") {
			return "", "", nil, fmt.Errorf("默认封面缺少模板 ID 或素材包内容摘要")
		}
		if err := validateCoverTemplateReference(*ref); err != nil {
			return "", "", nil, fmt.Errorf("默认封面引用无效：%w", err)
		}
	}
	cover = account.DefaultCover
	if album.DefaultCover != nil {
		cover = album.DefaultCover
	}
	return account.ID, album.ID, cover, nil
}
