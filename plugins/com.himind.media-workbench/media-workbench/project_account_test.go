package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsolatedProjectUsesPortableAccountAndAlbumDefaults(t *testing.T) {
	root := t.TempDir()
	accountRoot := filepath.Join(root, "account-folder")
	albumRoot := filepath.Join(accountRoot, "album-folder")
	account := creationAccount{
		Schema: creationAccountSchema, ID: "account-test", Name: "Test",
		DefaultCover: &coverTemplateReference{
			TemplateID: "wanmei-final-html-v1", PackID: "wanmei-shiguang-cover-final",
			PackVersion: "1.0.0", StyleID: "editorial-gold-original", BrandID: "wanmei-shiguang",
			PackContentSHA256: strings.Repeat("a", 64), TemplateSHA256: strings.Repeat("b", 64), EngineVersion: "1.0.0",
		},
	}
	album := creationAlbum{Schema: creationAlbumSchema, ID: "album-test", AccountID: account.ID, Name: "Test album"}
	for path, value := range map[string]any{
		filepath.Join(accountRoot, metadataDir, "account.json"): account,
		filepath.Join(albumRoot, metadataDir, "album.json"):     album,
	} {
		if err := writeJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	canonicalAlbum, err := filepath.EvalSymlinks(albumRoot)
	if err != nil {
		t.Fatal(err)
	}
	create := requestInput{WorkspaceRoot: albumRoot, Name: "Same name", OpenMode: "source_cut", IsolatedProject: true}
	result, rpcErr := projectCreate(create)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	info := result.(map[string]any)
	folder := info["workspace_root"].(string)
	item := info["project"].(project)
	if filepath.Dir(folder) != canonicalAlbum || item.OwnerAccountID != account.ID || item.AlbumID != album.ID ||
		item.DefaultCover == nil || *item.DefaultCover != *account.DefaultCover {
		t.Fatalf("unexpected account project: %s, %+v", folder, item)
	}
	album.DefaultCover = &coverTemplateReference{TemplateID: "neutral-title-v1"}
	if err := writeJSON(filepath.Join(albumRoot, metadataDir, "album.json"), album); err != nil {
		t.Fatal(err)
	}
	second, rpcErr := projectCreate(create)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	next := second.(map[string]any)["project"].(project)
	if next.ID == item.ID || next.DefaultCover == nil || next.DefaultCover.TemplateID != "neutral-title-v1" {
		t.Fatalf("expected independent project and album override: %+v", next)
	}
	newPath := filepath.Join(root, "renamed-project")
	if err := os.Rename(folder, newPath); err != nil {
		t.Fatal(err)
	}
	restored, err := loadProject(newPath, item.ID)
	if err != nil || restored.WorkspaceRoot != "" || restored.AlbumID != album.ID ||
		restored.DefaultCover == nil || *restored.DefaultCover != *account.DefaultCover {
		t.Fatalf("moved project did not preserve identity and its default: %+v, %v", restored, err)
	}

	list, rpcErr := projectList(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	scopes := list.(map[string]any)["accounts"].([]creationAccountLocation)
	if len(scopes) != 1 || scopes[0].ID != account.ID || len(scopes[0].Albums) != 1 || scopes[0].Albums[0].ID != album.ID {
		t.Fatalf("unexpected project browser scopes: %+v", scopes)
	}
	if projects := list.(map[string]any)["items"].([]project); len(projects) != 2 {
		t.Fatalf("the project browser must find both independent projects: %+v", projects)
	}
	album.AccountID = "other-account"
	if err := writeJSON(filepath.Join(albumRoot, metadataDir, "album.json"), album); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := projectCreate(create); rpcErr == nil {
		t.Fatal("a mismatched account must fail before creating a project")
	}
	if scopes := discoverCreationAccounts(root); len(scopes) != 1 || len(scopes[0].Albums) != 0 {
		t.Fatalf("a mismatched album must not appear in the account: %+v", scopes)
	}
}
