package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestProjectNamingMaintenanceIsOnlyAvailableToLocalToolAndMigratesSafeMixedName(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := projectCreate(requestInput{WorkspaceRoot: root, Name: "Legacy Project", OpenMode: "blank"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := asMap(created)["project"].(project)
	changes := []projectNamingMigrationChange{{ProjectID: item.ID, WorkspaceRoot: root, Name: "Dance 02 舞蹈"}}
	planArgs := map[string]any{"workspace_root": root, "project_migration": map[string]any{"changes": changes}}
	planParams, err := json.Marshal(planArgs)
	if err != nil {
		t.Fatal(err)
	}
	guarded, guardError := handle(himindjsonrpc.Request{Method: "__himind.maintenance.project_naming.plan", Params: planParams})
	if guardError == nil || guarded != nil {
		t.Fatalf("public JSON-RPC unexpectedly exposed the maintenance capability: %+v %v", guarded, guardError)
	}
	t.Setenv("HIMIND_PROJECT_NAMING_MAINTENANCE", "1")
	planned, planError := handle(himindjsonrpc.Request{Method: "__himind.maintenance.project_naming.plan", Params: planParams})
	if planError != nil {
		t.Fatal(planError)
	}
	planResult := asMap(planned)
	if planResult["state"] != "ready" {
		t.Fatalf("maintenance plan was not ready: %+v", planned)
	}
	plan := planResult["plan"].(projectNamingMigrationPlan)
	applyArgs := map[string]any{"workspace_root": root, "project_migration": map[string]any{
		"plan_id": plan.ID, "changes": changes, "confirmed": true,
	}}
	applyParams, err := json.Marshal(applyArgs)
	if err != nil {
		t.Fatal(err)
	}
	applied, applyError := handle(himindjsonrpc.Request{Method: "__himind.maintenance.project_naming.apply", Params: applyParams})
	if applyError != nil || asString(asMap(applied)["state"]) != "completed" {
		t.Fatalf("local one-time maintenance did not migrate the safe name: %+v %v", applied, applyError)
	}
	newRoot := planResult["plan"].(projectNamingMigrationPlan).Items[0].NewWorkspaceRoot
	updated, err := loadProject(newRoot, item.ID)
	if err != nil || updated.Name != "Dance 02 舞蹈" || updated.NamingPolicyVersion != "1" || !updated.IndependentWorkspace {
		t.Fatalf("mixed English/Chinese name was not preserved: %+v %v", updated, err)
	}
}

func TestProjectNamingMigrationMovesIndependentProjectAndRegisteredHistory(t *testing.T) {
	root := t.TempDir()
	projectID := "legacy-dance-project"
	oldRoot := filepath.Join(root, "yilu-arm-extend-20261211")
	projectRoot := filepath.Join(oldRoot, metadataDir, projectDir, projectID)
	item := project{ID: projectID, Name: "Latin Arm Extension 2026", IndependentWorkspace: true, Revision: 4, UpdatedAt: "2026-12-11T12:00:00Z"}
	if err := writeJSON(filepath.Join(projectRoot, "project.json"), item); err != nil {
		t.Fatal(err)
	}
	videoSource := filepath.Join(oldRoot, metadataDir, artifactDir, "video.mp4")
	if err := os.MkdirAll(filepath.Dir(videoSource), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(videoSource, []byte("rendered video"), 0600); err != nil {
		t.Fatal(err)
	}
	video, err := makeArtifact("migration-video", "video/mp4", videoSource, projectID, "timeline-ffmpeg", true)
	if err != nil {
		t.Fatal(err)
	}
	batchID := "2026-12-11_12-30-00-aabbccddeeff"
	currentDir := filepath.Join(oldRoot, "成片")
	historyDir := filepath.Join(currentDir, "历史版本", batchID)
	for _, dir := range []string{currentDir, historyDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	currentVideo := filepath.Join(currentDir, "成片.mp4")
	historyVideo := filepath.Join(historyDir, "成片.mp4")
	if err := os.WriteFile(currentVideo, []byte("current delivery"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(historyVideo, []byte("historical delivery"), 0600); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(currentDir, "delivery.json")
	if err := writeJSON(manifestPath, map[string]any{"video": map[string]any{"path": currentVideo}}); err != nil {
		t.Fatal(err)
	}
	currentDigest, err := fileSHA256(currentVideo)
	if err != nil {
		t.Fatal(err)
	}
	historyDigest, err := fileSHA256(historyVideo)
	if err != nil {
		t.Fatal(err)
	}
	manifestDigest, err := fileSHA256(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	video.Publications = []deliveryPublication{
		{Schema: "himind.delivery-publication.v1", State: "published", ProjectID: projectID, ArtifactID: video.ID, PublishedPath: currentVideo, PublishedSHA256: currentDigest, ManifestPath: manifestPath, ManifestSHA256: manifestDigest, PublishedAt: "2026-12-11T12:30:00Z"},
		{Schema: "himind.delivery-publication.v1", State: "published", ProjectID: projectID, ArtifactID: video.ID, BatchID: batchID, PublishedPath: historyVideo, PublishedSHA256: historyDigest, PublishedAt: "2026-12-11T12:30:00Z"},
	}
	if err := writeArtifactRecord(filepath.Join(oldRoot, metadataDir, artifactDir, video.ID+".json"), video); err != nil {
		t.Fatal(err)
	}
	currentReceipt := projectDeliveryReceipt{ProjectID: projectID, BatchID: batchID, VideoID: video.ID, Files: map[string]string{"成片.mp4": currentDigest}}
	if err := writeJSON(filepath.Join(projectDeliveryRecordDir(oldRoot, projectID, deliveryBatch{}), "receipt.json"), currentReceipt); err != nil {
		t.Fatal(err)
	}
	historyReceipt := projectDeliveryReceipt{ProjectID: projectID, BatchID: batchID, VideoID: video.ID, Files: map[string]string{"成片.mp4": historyDigest}}
	if err := writeJSON(filepath.Join(projectDeliveryRecordDir(oldRoot, projectID, deliveryBatch{ID: batchID, KeepVersion: true}), "receipt.json"), historyReceipt); err != nil {
		t.Fatal(err)
	}

	plan, blockers, err := buildProjectNamingMigrationPlan(root, []projectNamingMigrationChange{{ProjectID: projectID, WorkspaceRoot: oldRoot, Name: "手臂延展练习"}})
	if err != nil || len(blockers) != 0 {
		t.Fatalf("migration plan failed: plan=%+v blockers=%+v err=%v", plan, blockers, err)
	}
	if len(plan.Items) != 1 || !plan.Items[0].MovesWorkspace {
		t.Fatalf("expected an independent project folder move: %+v", plan)
	}
	if err := applyProjectNamingMigrationItem(root, plan.Items[0]); err != nil {
		t.Fatal(err)
	}
	cleanupProjectMigrationSourceLock(root, plan.Items[0])

	newRoot := filepath.Join(root, "手臂延展练习")
	if _, err := os.Stat(oldRoot); !os.IsNotExist(err) {
		t.Fatalf("old project folder still exists: %v", err)
	}
	updated, err := loadProject(newRoot, projectID)
	if err != nil || updated.Name != "手臂延展练习" || updated.NamingPolicyVersion != "1" || updated.Revision != item.Revision {
		t.Fatalf("project identity or version changed unexpectedly: %+v %v", updated, err)
	}
	newHistoryDir := filepath.Join(newRoot, "成片", "历史版本", deliveryHistoryFolderName(batchID))
	if err := verifyArtifactDigest(filepath.Join(newHistoryDir, "成片.mp4"), historyDigest); err != nil {
		t.Fatalf("historical output did not move intact: %v", err)
	}
	artifacts := projectArtifacts(newRoot, projectID)
	var migratedVideo *artifact
	for index := range artifacts {
		if artifacts[index].ID == video.ID {
			migratedVideo = &artifacts[index]
			break
		}
	}
	if migratedVideo == nil {
		t.Fatalf("registered video disappeared from project: %+v", artifacts)
	}
	if migratedVideo.Publications[0].PublishedPath != filepath.Join(newRoot, "成片", "成片.mp4") {
		t.Fatalf("current delivery path was not rebased: %+v", migratedVideo.Publications[0])
	}
	if migratedVideo.Publications[1].PublishedPath != filepath.Join(newHistoryDir, "成片.mp4") {
		t.Fatalf("historical publication was not rebased: %+v", migratedVideo.Publications[1])
	}
	var manifest map[string]any
	if err := readJSON(filepath.Join(newRoot, "成片", "delivery.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	if got := asString(asMap(manifest["video"])["path"]); got != filepath.Join(newRoot, "成片", "成片.mp4") {
		t.Fatalf("delivery manifest path was not updated: %s", got)
	}
}

func TestProjectNamingMigrationMovesSharedProjectDeliveryFolder(t *testing.T) {
	root := t.TempDir()
	projectID := "old-shared-project"
	item := project{ID: projectID, Name: "Old Shared Project", SourceDir: "source/legacy", SourceCreativeID: "creative-source", Revision: 2, UpdatedAt: "2026-12-11T12:00:00Z"}
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), item); err != nil {
		t.Fatal(err)
	}
	sourceDir := filepath.Join(root, "source", "legacy")
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "render.mjs"), []byte("export const source = true;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	coverSettings := filepath.Join(root, metadataDir, "workbench-covers", projectID)
	if err := os.MkdirAll(coverSettings, 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(coverSettings, "settings.json"), map[string]any{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	creativeRoot := filepath.Join(root, metadataDir, "creatives", item.SourceCreativeID)
	if err := os.MkdirAll(creativeRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(creativeRoot, "creative.json"), map[string]any{"id": item.SourceCreativeID, "title": "来源创作稿", "revision": 1}); err != nil {
		t.Fatal(err)
	}
	manifestRoot := filepath.Join(root, metadataDir, "sources", "manifests")
	if err := writeJSON(filepath.Join(manifestRoot, "src-shared.json"), map[string]any{"asset_id": "source-asset", "path": filepath.ToSlash(filepath.Join(metadataDir, artifactDir, "source.mp4"))}); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(timelineStorePath(root, projectID), map[string]any{"media": []any{map[string]any{"source_manifest_ref": "src-shared"}}}); err != nil {
		t.Fatal(err)
	}
	artifactPath := filepath.Join(root, metadataDir, artifactDir, "source.mp4")
	if err := os.MkdirAll(filepath.Dir(artifactPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artifactPath, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	artifactRecord, err := makeArtifact("shared-video", "video/mp4", artifactPath, projectID, "timeline-ffmpeg", true)
	if err != nil {
		t.Fatal(err)
	}
	oldOutput := filepath.Join(root, "成片", projectID)
	if err := os.MkdirAll(oldOutput, 0755); err != nil {
		t.Fatal(err)
	}
	deliveryPath := filepath.Join(oldOutput, "成片.mp4")
	if err := os.WriteFile(deliveryPath, []byte("shared delivery"), 0600); err != nil {
		t.Fatal(err)
	}
	digest, err := fileSHA256(deliveryPath)
	if err != nil {
		t.Fatal(err)
	}
	artifactRecord.Publications = []deliveryPublication{{Schema: "himind.delivery-publication.v1", State: "published", ProjectID: projectID, ArtifactID: artifactRecord.ID, PublishedPath: deliveryPath, PublishedSHA256: digest, PublishedAt: "2026-12-11T12:30:00Z"}}
	if err := writeArtifactRecord(filepath.Join(root, metadataDir, artifactDir, artifactRecord.ID+".json"), artifactRecord); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(projectDeliveryRecordDir(root, projectID, deliveryBatch{}), "receipt.json"), projectDeliveryReceipt{
		ProjectID: projectID, BatchID: "2026-12-11_12-30-00-aabbccddeeff", VideoID: artifactRecord.ID, Files: map[string]string{"成片.mp4": digest},
	}); err != nil {
		t.Fatal(err)
	}

	plan, blockers, err := buildProjectNamingMigrationPlan(root, []projectNamingMigrationChange{{ProjectID: projectID, WorkspaceRoot: root, Name: "Dance 02 课堂"}})
	if err != nil || len(blockers) != 0 {
		t.Fatalf("migration plan failed: plan=%+v blockers=%+v err=%v", plan, blockers, err)
	}
	if !plan.Items[0].MovesWorkspace || plan.Items[0].NewWorkspaceRoot != filepath.Join(root, "Dance 02 课堂") || plan.Items[0].NewDeliveryPath != filepath.Join(root, "Dance 02 课堂", "成片") {
		t.Fatalf("shared project should get its own readable project and delivery directories: %+v", plan.Items[0])
	}
	if plan.Items[0].NewSourceDir != "工程" {
		t.Fatalf("project source directory should be placed under 工程: %+v", plan.Items[0])
	}
	if err := applyProjectNamingMigrationItem(root, plan.Items[0]); err != nil {
		t.Fatal(err)
	}
	cleanupProjectMigrationSourceLock(root, plan.Items[0])
	newRoot := plan.Items[0].NewWorkspaceRoot
	newOutput := filepath.Join(newRoot, "成片")
	if err := verifyArtifactDigest(filepath.Join(newOutput, "成片.mp4"), digest); err != nil {
		t.Fatalf("shared delivery did not move into the isolated project: %v", err)
	}
	updated, err := loadProject(newRoot, projectID)
	if err != nil || updated.Name != "Dance 02 课堂" || updated.NamingPolicyVersion != "1" || !updated.IndependentWorkspace || updated.SourceDir != "工程" {
		t.Fatalf("shared project metadata was not isolated and migrated: %+v %v", updated, err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "工程", "render.mjs")); err != nil {
		t.Fatalf("project source folder was not moved under 工程: %v", err)
	}
	if _, err := os.Stat(sourceDir); !os.IsNotExist(err) {
		t.Fatalf("project source folder remained in the shared library: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, metadataDir, "workbench-covers", projectID, "settings.json")); err != nil {
		t.Fatalf("project cover settings were not moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, metadataDir, "creatives", item.SourceCreativeID, "creative.json")); err != nil {
		t.Fatalf("source creative should remain available in the library: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, metadataDir, "creatives", item.SourceCreativeID, "creative.json")); err != nil {
		t.Fatalf("source creative snapshot was not copied into the project: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, metadataDir, "sources", "manifests", "src-shared.json")); err != nil {
		t.Fatalf("shared source manifest should remain in the library: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, metadataDir, "sources", "manifests", "src-shared.json")); err != nil {
		t.Fatalf("project source manifest was not copied: %v", err)
	}
	artifacts := projectArtifacts(newRoot, projectID)
	var relocated *artifact
	for index := range artifacts {
		if artifacts[index].ID == artifactRecord.ID {
			relocated = &artifacts[index]
			break
		}
	}
	if relocated == nil || relocated.Path != filepath.Join(newRoot, metadataDir, artifactDir, "source.mp4") {
		t.Fatalf("registered project artifact was not relocated: %+v", artifacts)
	}
	planned, err := planDeliveryDestination(newRoot, projectID, &deliveryBatch{ID: "2026-12-12_09-30-00-123456789abc"})
	if err != nil || planned.Path != newOutput {
		t.Fatalf("new delivery did not use the migrated readable folder: %+v %v", planned, err)
	}
}

func TestProjectNamingMigrationMovesLegacyNestedDeliveryIntoNewProjectOutput(t *testing.T) {
	root := t.TempDir()
	projectID := "legacy-nested-delivery"
	oldRoot := filepath.Join(root, "legacy-project-folder")
	item := project{ID: projectID, Name: "Legacy Nested Delivery", Revision: 2, UpdatedAt: "2026-12-11T12:00:00Z"}
	if err := writeJSON(filepath.Join(oldRoot, metadataDir, projectDir, projectID, "project.json"), item); err != nil {
		t.Fatal(err)
	}
	oldOutput := filepath.Join(oldRoot, "成片", projectID)
	if err := os.MkdirAll(oldOutput, 0755); err != nil {
		t.Fatal(err)
	}
	oldVideo := filepath.Join(oldOutput, "成片.mp4")
	if err := os.WriteFile(oldVideo, []byte("legacy delivery"), 0600); err != nil {
		t.Fatal(err)
	}
	digest, err := fileSHA256(oldVideo)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(projectDeliveryRecordDir(oldRoot, projectID, deliveryBatch{}), "receipt.json"), projectDeliveryReceipt{
		ProjectID: projectID, BatchID: "2026-12-11_12-30-00-aabbccddeeff", VideoID: "legacy-video", Files: map[string]string{"成片.mp4": digest},
	}); err != nil {
		t.Fatal(err)
	}

	changes := []projectNamingMigrationChange{{ProjectID: projectID, WorkspaceRoot: oldRoot, Name: "合肥地铁短片"}}
	plan, blockers, err := buildProjectNamingMigrationPlan(root, changes)
	if err != nil || len(blockers) != 0 {
		t.Fatalf("migration plan failed: plan=%+v blockers=%+v err=%v", plan, blockers, err)
	}
	if plan.Items[0].OldDeliveryPath != oldOutput || plan.Items[0].NewDeliveryPath != filepath.Join(root, "合肥地铁短片", "成片") {
		t.Fatalf("legacy nested output path was not planned: %+v", plan.Items[0])
	}
	confirmed := true
	result, rpcErr := projectNamingMigrationApply(requestInput{WorkspaceRoot: root, ProjectNamingMigration: &projectNamingMigrationRequest{PlanID: plan.ID, Changes: changes, Confirmed: &confirmed}})
	if rpcErr != nil || asString(asMap(result)["state"]) != "completed" {
		t.Fatalf("migration did not complete with both workspace locks: result=%+v err=%v", result, rpcErr)
	}

	newRoot := filepath.Join(root, "合肥地铁短片")
	newVideo := filepath.Join(newRoot, "成片", "成片.mp4")
	if err := verifyArtifactDigest(newVideo, digest); err != nil {
		t.Fatalf("legacy delivery was not moved to the project output folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "成片", projectID)); !os.IsNotExist(err) {
		t.Fatalf("random-ID output folder remains after migration: %v", err)
	}
	updated, err := loadProject(newRoot, projectID)
	if err != nil || updated.Name != "合肥地铁短片" || !updated.IndependentWorkspace {
		t.Fatalf("project did not open from its new independent directory: %+v %v", updated, err)
	}
	planned, err := planDeliveryDestination(newRoot, projectID, &deliveryBatch{ID: "2026-12-12_09-30-00-123456789abc"})
	if err != nil || planned.Path != filepath.Join(newRoot, "成片") {
		t.Fatalf("next export did not target the new project directory: %+v %v", planned, err)
	}
}

func TestProjectNamingMigrationAllowsMultipleProjectsInSharedLibraryRoot(t *testing.T) {
	root := t.TempDir()
	items := []project{
		{ID: "shared-library-project-a", Name: "Legacy Project A", Revision: 1, UpdatedAt: "2026-12-11T12:00:00Z"},
		{ID: "shared-library-project-b", Name: "Legacy Project B", Revision: 1, UpdatedAt: "2026-12-11T12:00:00Z"},
	}
	for _, item := range items {
		path := filepath.Join(root, metadataDir, projectDir, item.ID, "project.json")
		if err := writeJSON(path, item); err != nil {
			t.Fatal(err)
		}
	}

	changes := []projectNamingMigrationChange{
		{ProjectID: items[0].ID, WorkspaceRoot: root, Name: "Dance 02 课堂"},
		{ProjectID: items[1].ID, WorkspaceRoot: root, Name: "latin-03-ballet"},
	}
	plan, blockers, err := buildProjectNamingMigrationPlan(root, changes)
	if err != nil || len(blockers) != 0 || len(plan.Items) != len(changes) {
		t.Fatalf("multiple projects sharing the library root should be plannable: plan=%+v blockers=%+v err=%v", plan, blockers, err)
	}
	for _, item := range plan.Items {
		if !item.MovesWorkspace || item.OldWorkspaceRoot != root || item.NewWorkspaceRoot == root {
			t.Fatalf("each shared-root project should receive its own readable folder: %+v", item)
		}
	}

	changes[1].Name = changes[0].Name
	_, blockers, err = buildProjectNamingMigrationPlan(root, changes)
	if err != nil || len(blockers) == 0 || blockers[0].Code != "PROJECT_FOLDER_COLLISION" {
		t.Fatalf("shared-root projects must reject duplicate project folders: blockers=%+v err=%v", blockers, err)
	}
}

func TestMigrationManifestRewriteIsValidJSON(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "delivery.json")
	if err := os.WriteFile(path, []byte(`{"path":"C:\\old\\成片.mp4"}`), 0600); err != nil {
		t.Fatal(err)
	}
	moves := []projectNamingMigrationMove{{From: `C:\old`, To: `C:\new`, Move: true}}
	if err := rewriteMigrationJSONPaths(path, moves); err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(mustReadFile(t, path), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["path"] != `C:\new\成片.mp4` {
		t.Fatalf("unexpected rewritten manifest path: %v", manifest["path"])
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
