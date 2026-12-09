package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func seedQAArtifactVideo(t *testing.T, root, projectID, artifactID string, qualityStatus string) artifact {
	t.Helper()
	videoPath := filepath.Join(root, "input-"+artifactID+".mp4")
	command := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=320x568:rate=30", "-t", "1",
		"-pix_fmt", "yuv420p", "-c:v", "libx264", videoPath)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create test video: %v\n%s", err, output)
	}
	projectItem := project{ID: projectID, Name: "Media Pack Project", Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now(), Revision: 3}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), projectItem)
	result, rpcErr := artifactRegisterCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Path: videoPath, ArtifactID: artifactID, Renderer: "browser-code"})
	if rpcErr != nil {
		t.Fatalf("register artifact: %v", rpcErr)
	}
	item := result.(map[string]any)["artifact"].(artifact)
	sidecar := item.Path + ".json"
	if err := readJSON(sidecar, &item); err != nil {
		t.Fatal(err)
	}
	item.QualityStatus = qualityStatus
	if qualityStatus == "warning-passed" {
		item.QualityStatus = "warning"
	}
	item.QualityReport = map[string]any{"ok": qualityStatus == "passed" || qualityStatus == "warning-passed", "checks": []any{map[string]any{"id": "frames", "status": "passed"}}}
	if err := writeJSON(sidecar, item); err != nil {
		t.Fatal(err)
	}
	return item
}

func createDirectoryLinkForTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		t.Cleanup(func() { _ = os.Remove(link) })
		return
	}
	if runtime.GOOS != "windows" {
		t.Skip("directory symlinks are unavailable in this environment")
	}
	output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Skipf("directory junction unavailable: %v: %s", err, output)
	}
	t.Cleanup(func() { _ = os.Remove(link) })
}

func TestMediaAssetPackCreateFromQAArtifact(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	item := seedQAArtifactVideo(t, root, "project-media-pack", "artifact-media-pack", "passed")
	result, rpcErr := mediaAssetPackCreate(requestInput{
		WorkspaceRoot: root, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-demo", Version: "1.0.0", Name: "媒体包样片", License: "original",
		Description: "由项目 QA 成片沉淀", Attribution: "local test", TimeSeconds: 0.2,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "created" || payload["source_sha256"] != item.SHA256 {
		t.Fatalf("unexpected media pack result: %#v", payload)
	}
	pack := payload["pack"].(assetPack)
	if pack.ID != "media-pack-demo" || pack.Version != "1.0.0" || pack.Source != "workspace" {
		t.Fatalf("unexpected media pack identity: %#v", pack)
	}
	if _, ok := findAssetResource(pack, "template"); ok {
		t.Fatal("pure media pack must not require a template resource")
	}
	media, ok := findAssetResource(pack, "media")
	if !ok || media.Type != "video" || media.Role != "final-cut" {
		t.Fatalf("media resource missing: %#v", pack.Resources)
	}
	mediaPath, err := packRelativeFile(pack, media.Path)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := fileSHA256(mediaPath)
	if err != nil || hash != item.SHA256 {
		t.Fatalf("packed media hash changed: got=%s want=%s err=%v", hash, item.SHA256, err)
	}
	preview, ok := findAssetResource(pack, "preview")
	if !ok {
		t.Fatal("preview resource missing")
	}
	previewPath, err := packRelativeFile(pack, preview.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(previewPath); err != nil || info.Size() == 0 {
		t.Fatalf("preview missing: info=%v err=%v", info, err)
	}
	if asString(pack.Provenance["artifact_id"]) != item.ID || asString(pack.Provenance["artifact_sha256"]) != item.SHA256 {
		t.Fatalf("media pack lost artifact lineage: %#v", pack.Provenance)
	}
	if valid, _ := validateAssetPack(pack)["valid"].(bool); !valid {
		t.Fatalf("media-only pack should validate: %#v", validateAssetPack(pack))
	}
	packaged, packageErr := assetPackPackage(requestInput{WorkspaceRoot: root, PackID: pack.ID, Version: pack.Version, Output: "dist/media-pack-demo.hmpack"})
	if packageErr != nil || packaged.(map[string]any)["valid"] != true {
		t.Fatalf("package media pack: result=%#v err=%v", packaged, packageErr)
	}
	again, rpcErr := mediaAssetPackCreate(requestInput{
		WorkspaceRoot: root, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-demo", Version: "1.0.0", Name: "媒体包样片", License: "original",
		Description: "由项目 QA 成片沉淀", Attribution: "local test",
	})
	if rpcErr != nil || again.(map[string]any)["state"] != "already_created" {
		t.Fatalf("media pack creation must be idempotent: result=%#v err=%v", again, rpcErr)
	}
	metadataConflict, rpcErr := mediaAssetPackCreate(requestInput{
		WorkspaceRoot: root, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-demo", Version: "1.0.0", Name: "不同名称", License: "original",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	conflictPayload := metadataConflict.(map[string]any)
	if conflictPayload["state"] != "blocked" || !issueCodes(conflictPayload["blockers"].([]map[string]any))["MEDIA_ASSET_PACK_ALREADY_EXISTS"] {
		t.Fatalf("changed metadata must be a conflict, not already_created: %#v", conflictPayload)
	}
}

func TestMediaAssetPackCreateAcceptsPassedArtifactWithWarnings(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	item := seedQAArtifactVideo(t, root, "project-media-pack-warning", "artifact-media-pack-warning", "warning-passed")
	result, rpcErr := mediaAssetPackCreate(requestInput{
		WorkspaceRoot: root, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-warning", Version: "1.0.0", Name: "有提醒的成片", License: "original",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "created" {
		t.Fatalf("a passed QA report with warnings should still be packable: %#v", payload)
	}
}

func TestMediaAssetPackCreateBlocksUnqualifiedOrChangedArtifact(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	item := seedQAArtifactVideo(t, root, "project-media-pack-blocked", "artifact-media-pack-blocked", "warning")
	result, rpcErr := mediaAssetPackCreate(requestInput{
		WorkspaceRoot: root, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-blocked", Version: "1.0.0", Name: "Blocked", License: "original",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["MEDIA_ASSET_PACK_QA_REQUIRED"] {
		t.Fatalf("QA warning must block media pack creation: %#v", payload)
	}

	path, err := workspaceFile(root, item.Path)
	if err != nil {
		t.Fatal(err)
	}
	sidecar := path + ".json"
	if err := readJSON(sidecar, &item); err != nil {
		t.Fatal(err)
	}
	item.QualityStatus = "passed"
	if err := writeJSON(sidecar, item); err != nil {
		t.Fatal(err)
	}
	source, err := workspaceFile(root, item.Path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(source, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("tampered"))
	_ = file.Close()
	changed, rpcErr := mediaAssetPackCreate(requestInput{
		WorkspaceRoot: root, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-changed", Version: "1.0.0", Name: "Changed", License: "original",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	changedPayload := changed.(map[string]any)
	if changedPayload["state"] != "blocked" || !issueCodes(changedPayload["blockers"].([]map[string]any))["MEDIA_ASSET_PACK_SOURCE_CHANGED"] {
		t.Fatalf("changed artifact must block media pack creation: %#v", changedPayload)
	}
}

func TestMediaAssetPackCreateRejectsNonMP4Artifact(t *testing.T) {
	root := t.TempDir()
	projectID := "project-webm-pack"
	artifactID := "artifact-webm-pack"
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), project{ID: projectID, Name: "WebM Project", CreatedAt: now(), UpdatedAt: now(), Revision: 1})
	source := filepath.Join(root, "source.webm")
	if err := os.WriteFile(source, []byte("not a video but registered as webm"), 0644); err != nil {
		t.Fatal(err)
	}
	registered, rpcErr := artifactRegisterCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Path: source, ArtifactID: artifactID, TypeFilter: "video/webm"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := registered.(map[string]any)["artifact"].(artifact)
	sidecar := item.Path + ".json"
	if err := readJSON(sidecar, &item); err != nil {
		t.Fatal(err)
	}
	item.QualityStatus = "passed"
	item.QualityReport = map[string]any{"ok": true}
	if err := writeJSON(sidecar, item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := mediaAssetPackCreate(requestInput{WorkspaceRoot: root, ProjectID: projectID, ArtifactID: artifactID, PackID: "webm-pack", Version: "1.0.0", Name: "WebM Pack", License: "original"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["MEDIA_ASSET_PACK_ARTIFACT_UNSUPPORTED"] {
		t.Fatalf("non-MP4 artifact must be rejected: %#v", payload)
	}
}

func TestMediaAssetPackCreateBlocksSymlinkedAssetRoot(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	outside := t.TempDir()
	item := seedQAArtifactVideo(t, root, "project-media-pack-link", "artifact-media-pack-link", "passed")
	createDirectoryLinkForTest(t, outside, filepath.Join(root, "asset-packs"))
	result, rpcErr := mediaAssetPackCreate(requestInput{
		WorkspaceRoot: root, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-link", Version: "1.0.0", Name: "Linked", License: "original",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["MEDIA_ASSET_PACK_PATH_UNSAFE"] {
		t.Fatalf("symlinked asset root must be rejected: %#v", payload)
	}
	if _, err := os.Stat(filepath.Join(outside, "media-pack-link")); !os.IsNotExist(err) {
		t.Fatalf("media pack escaped workspace: %v", err)
	}
}

func TestMediaAssetPackCreateSupportsSymlinkedWorkspaceRoot(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	realRoot := t.TempDir()
	linkRoot := filepath.Join(t.TempDir(), "workspace-link")
	createDirectoryLinkForTest(t, realRoot, linkRoot)
	item := seedQAArtifactVideo(t, linkRoot, "project-media-pack-root-link", "artifact-media-pack-root-link", "passed")
	result, rpcErr := mediaAssetPackCreate(requestInput{
		WorkspaceRoot: linkRoot, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-root-link", Version: "1.0.0", Name: "Root Link", License: "original",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "created" {
		t.Fatalf("symlinked workspace roots should remain usable: %#v", payload)
	}
	if _, err := os.Stat(filepath.Join(realRoot, "asset-packs", "media-pack-root-link", "1.0.0", assetPackManifestName)); err != nil {
		t.Fatalf("media pack was not created in the physical workspace root: %v", err)
	}
}

func TestMediaAssetPackCreateDoesNotTreatModifiedPreviewAsIdempotent(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	item := seedQAArtifactVideo(t, root, "project-media-pack-conflict", "artifact-media-pack-conflict", "passed")
	input := requestInput{
		WorkspaceRoot: root, ProjectID: item.ProjectID, ArtifactID: item.ID,
		PackID: "media-pack-conflict", Version: "1.0.0", Name: "Conflict", License: "original",
	}
	created, rpcErr := mediaAssetPackCreate(input)
	if rpcErr != nil || created.(map[string]any)["state"] != "created" {
		t.Fatalf("seed media pack: result=%#v err=%v", created, rpcErr)
	}
	previewPath := filepath.Join(root, "asset-packs", "media-pack-conflict", "1.0.0", "preview", "sheet.jpg")
	if err := os.WriteFile(previewPath, []byte("tampered preview"), 0644); err != nil {
		t.Fatal(err)
	}
	again, rpcErr := mediaAssetPackCreate(input)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := again.(map[string]any)
	if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["MEDIA_ASSET_PACK_ALREADY_EXISTS"] {
		t.Fatalf("modified preview must be a conflict, not already_created: %#v", payload)
	}
}
