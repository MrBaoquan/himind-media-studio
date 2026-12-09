package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestProjectLibraryCreatesScopedProjectAndRejoinsLegacy(t *testing.T) {
	root := t.TempDir()
	pin := &coverTemplateReference{
		TemplateID: "wanmei-final-html-v1", PackID: "wanmei-shiguang-cover-final", PackVersion: "1.0.0",
		PackContentSHA256: "f54feac554024bc0256c3106714ad620c00e3f5fe0d90e25f9d7a8e84c83bbfe", StyleID: "editorial-gold-original",
		BrandID: "wanmei-shiguang", TemplateSHA256: "29cdd45a63cfe00a5255b0affcd3493c2c7019bc473fccbc333d2a7990b263cd", EngineVersion: "1.0.0",
	}
	settings := projectSpaceInput{Kind: "account", Name: "测试账号", DefaultCover: pin, DefaultDeliveryPreset: "web"}
	if _, failure := saveProjectSpace(requestInput{WorkspaceRoot: root, ProjectSpace: &settings}); failure != nil {
		t.Fatalf("create account: %+v", failure)
	}
	accounts := discoverCreationAccounts(root)
	if len(accounts) != 1 {
		t.Fatalf("found %d accounts", len(accounts))
	}
	owner := accounts[0]
	settings = projectSpaceInput{Kind: "album", AccountID: owner.ID, Name: "安徽交通"}
	if _, failure := saveProjectSpace(requestInput{WorkspaceRoot: root, ProjectSpace: &settings}); failure != nil {
		t.Fatalf("create album: %+v", failure)
	}
	album := discoverCreationAccounts(root)[0].Albums[0]
	id := "new-project-45"
	if _, failure := projectCreate(requestInput{WorkspaceRoot: album.WorkspaceRoot, IsolatedProject: true, ProjectID: id, Name: "新建样本", OpenMode: "source_cut"}); failure != nil {
		t.Fatalf("create project: %+v", failure)
	}
	savedRoot := filepath.Join(album.WorkspaceRoot, id)
	created, err := loadProject(savedRoot, id)
	if err != nil || created.OwnerAccountID != owner.ID || created.AlbumID != album.ID || created.DefaultDeliveryPreset != "web" || created.DefaultCover == nil || *created.DefaultCover != *pin {
		t.Fatalf("invalid inherited defaults: %+v, %v", created, err)
	}
	settings = projectSpaceInput{Kind: "account", AccountID: owner.ID, Name: "新显示名", DefaultDeliveryPreset: "douyin"}
	if _, failure := saveProjectSpace(requestInput{WorkspaceRoot: root, ProjectSpace: &settings}); failure != nil {
		t.Fatalf("update account: %+v", failure)
	}
	created, err = loadProject(savedRoot, id)
	if err != nil || created.DefaultCover == nil || *created.DefaultCover != *pin || created.DefaultDeliveryPreset != "web" {
		t.Fatalf("account edit altered the project snapshot: %+v, %v", created, err)
	}
	legacyID := "legacy-project"
	source := filepath.Join(root, "旧工程")
	manifest := filepath.Join(source, metadataDir, projectDir, legacyID, "project.json")
	if err := writeJSON(manifest, project{ID: legacyID, Name: "安徽高铁验收样本"}); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	input := requestInput{WorkspaceRoot: root, ProjectLink: &projectLinkInput{ProjectID: legacyID, SourceRoot: source, AccountID: owner.ID, AlbumID: album.ID}}
	if _, failure := saveProjectLink(input); failure != nil {
		t.Fatalf("link project: %+v", failure)
	}
	assertPlacement := func(expectedRoot, state string) {
		t.Helper()
		response, failure := projectList(requestInput{WorkspaceRoot: root})
		if failure != nil {
			t.Fatalf("list projects: %+v", failure)
		}
		count := 0
		for _, item := range response.(map[string]any)["items"].([]project) {
			if item.ID != legacyID {
				continue
			}
			count++
			if item.WorkspaceRoot != expectedRoot || item.OwnerAccountID != owner.ID || item.AlbumID != album.ID || item.ProjectLinkState != state {
				t.Fatalf("invalid placement: %+v", item)
			}
		}
		if count != 1 {
			t.Fatalf("found %d rows for the original project", count)
		}
	}
	assertPlacement(source, "linked")
	unchanged, err := os.ReadFile(manifest)
	if err != nil || !bytes.Equal(original, unchanged) {
		t.Fatalf("link changed the source manifest: %v", err)
	}
	newSource := filepath.Join(t.TempDir(), "变更位置")
	if err := os.Rename(source, newSource); err != nil {
		t.Fatal(err)
	}
	assertPlacement(source, "missing")
	input.ProjectLink.SourceRoot = newSource
	if _, failure := saveProjectLink(input); failure != nil {
		t.Fatalf("reconnect project: %+v", failure)
	}
	assertPlacement(newSource, "linked")
}
