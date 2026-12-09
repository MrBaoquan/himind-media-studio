package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoverArtifactRegistrationAndStaleDetection(t *testing.T) {
	root := t.TempDir()
	projectID := "cover-project"
	projectPath := filepath.Join(root, metadataDir, projectDir, projectID)
	if err := os.MkdirAll(projectPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(projectPath, "project.json"), project{ID: projectID, Name: "封面测试", CreatedAt: now(), UpdatedAt: now(), Revision: 1}); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(timelineStorePath(root, projectID), timelineDoc{Revision: 3}); err != nil {
		t.Fatal(err)
	}
	timelineHash, err := fileSHA256(timelineStorePath(root, projectID))
	if err != nil {
		t.Fatal(err)
	}

	videoPath := filepath.Join(root, "delivery.mp4")
	makeDeliveryTestVideo(t, videoPath, 1080, 1920)
	videoResult, rpcErr := artifactRegisterCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, Path: videoPath, ArtifactID: "video-delivery",
		TypeFilter: "video/mp4", Title: "成片", ArtifactRole: "delivery", Renderer: "timeline-ffmpeg",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(videoResult)["state"]) != "registered" {
		t.Fatalf("video registration failed: %#v", videoResult)
	}
	videoID := "video-delivery"

	source1080 := filepath.Join(root, "cover-1080.png")
	source1728 := filepath.Join(root, "cover-1728.png")
	if err := os.WriteFile(source1080, []byte("fake-1080"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source1728, []byte("fake-1728"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := artifactRegisterCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, Path: source1728, ArtifactID: "cover-demo",
		TypeFilter: "image/png", Title: "皖北封面",
		Cover: &coverMetadata{
			State: "approved", VideoArtifactID: videoID, TimelineRevision: 3, TimelineSHA256: timelineHash,
			SourceTimeMS: 1564, TemplateID: "fullbleed-v1", Title: "皖北的春天", Detail: "风吹麦浪",
			PackID: "wanmei-shiguang-cover", PackVersion: "1.0.0", StyleID: "editorial-gold",
			BrandID: "wanmei-shiguang", TemplateSHA256: strings.Repeat("a", 64), EngineVersion: "1.0.0",
			TitleSafeScore: 72,
			Outputs: []coverOutput{
				{Width: 1080, Height: 1440, Path: source1080},
				{Width: 1728, Height: 2304, Path: source1728},
			},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(result)["state"]) != "registered" {
		t.Fatalf("unexpected result: %#v", result)
	}
	items := projectArtifacts(root, projectID)
	if len(items) != 2 {
		t.Fatalf("expected video and cover artifacts, got %d", len(items))
	}
	var cover artifact
	for _, item := range items {
		if item.Role == "cover" {
			cover = item
		}
	}
	if cover.ID != "cover-demo" || cover.Cover == nil || len(cover.Cover.Outputs) != 2 {
		t.Fatalf("cover artifact not persisted: %#v", cover)
	}
	if cover.Cover.PackVersion != "1.0.0" || cover.Cover.TemplateSHA256 != strings.Repeat("a", 64) {
		t.Fatalf("cover pack reference not persisted: %#v", cover.Cover)
	}
	if cover.Cover.Outputs[0].Path == source1080 || cover.Cover.Outputs[1].Path == source1728 {
		t.Fatalf("cover outputs must be archived: %#v", cover.Cover.Outputs)
	}

	projectResult, rpcErr := projectGet(requestInput{WorkspaceRoot: root, ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	projectPayload := asMap(projectResult)
	if projectPayload["latest_cover"] == nil {
		t.Fatalf("latest_cover missing: %#v", projectPayload)
	}
	bundle := asMap(projectPayload["delivery_bundle"])
	if asString(bundle["state"]) != "ready" || asString(bundle["cover_state"]) != "approved" {
		t.Fatalf("unexpected ready bundle: %#v", bundle)
	}

	blocked, rpcErr := deliveryPublishCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, ArtifactID: videoID, DeliveryPreset: "douyin",
		OutputDir: filepath.Join(root, "blocked-output"), Filename: "demo.mp4",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(blocked)["state"]) != "blocked" {
		t.Fatalf("douyin delivery without cover must be blocked: %#v", blocked)
	}

	outDir := filepath.Join(root, "published")
	published, rpcErr := deliveryPublishCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, ArtifactID: videoID, CoverArtifactID: cover.ID,
		DeliveryPreset: "douyin", OutputDir: outDir, Filename: "demo.mp4",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	publishedPayload := asMap(published)
	if asString(publishedPayload["state"]) != "published" {
		t.Fatalf("unexpected publish state: %#v", publishedPayload)
	}
	coverOutputs, ok := publishedPayload["cover_outputs"].([]publishedCoverOutput)
	if !ok || len(coverOutputs) != 2 {
		t.Fatalf("expected two published cover outputs: %#v", coverOutputs)
	}
	manifestPath := asString(publishedPayload["delivery_manifest_path"])
	if manifestPath == "" {
		t.Fatal("delivery manifest path missing")
	}
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("delivery manifest missing: %v", err)
	}
	for _, output := range coverOutputs {
		if _, err := os.Stat(output.Path); err != nil {
			t.Fatalf("published cover missing: %v", err)
		}
	}

	registeredVideo := findArtifactInList(projectArtifacts(root, projectID), videoID)
	if registeredVideo == nil {
		t.Fatal("registered delivery video missing")
	}
	videoBytes, err := os.ReadFile(registeredVideo.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(registeredVideo.Path, []byte("changed-mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	changedVideoResult, rpcErr := projectGet(requestInput{WorkspaceRoot: root, ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if state := asString(asMap(asMap(changedVideoResult)["delivery_bundle"])["state"]); state != "cover_stale" {
		t.Fatalf("changed video bytes must stale the cover, got %#v", state)
	}
	if err := os.WriteFile(registeredVideo.Path, videoBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	restoredVideoResult, rpcErr := projectGet(requestInput{WorkspaceRoot: root, ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if state := asString(asMap(asMap(restoredVideoResult)["delivery_bundle"])["state"]); state != "ready" {
		t.Fatalf("restored video should match the approved cover again, got %#v", state)
	}

	if err := writeJSON(timelineStorePath(root, projectID), timelineDoc{Revision: 4}); err != nil {
		t.Fatal(err)
	}
	staleResult, rpcErr := projectGet(requestInput{WorkspaceRoot: root, ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	staleBundle := asMap(asMap(staleResult)["delivery_bundle"])
	if asString(staleBundle["state"]) != "cover_stale" {
		t.Fatalf("expected stale cover bundle, got %#v", staleBundle)
	}

	if err := writeJSON(timelineStorePath(root, projectID), timelineDoc{Revision: 3}); err != nil {
		t.Fatal(err)
	}
	otherVideoPath := filepath.Join(root, "other-delivery.mp4")
	if err := os.WriteFile(otherVideoPath, []byte("other-mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := artifactRegisterCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, Path: otherVideoPath, ArtifactID: "video-other",
		TypeFilter: "video/mp4", Title: "另一条成片", ArtifactRole: "delivery", Renderer: "timeline-ffmpeg",
	}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	mismatch, rpcErr := deliveryPublishCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, ArtifactID: "video-other", CoverArtifactID: cover.ID,
		DeliveryPreset: "douyin", OutputDir: filepath.Join(root, "mismatch-output"), Filename: "mismatch.mp4",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	mismatchPayload := asMap(mismatch)
	if asString(mismatchPayload["state"]) != "blocked" || asString(mismatchPayload["published_path"]) != "" {
		t.Fatalf("cover/video mismatch must be blocked before delivery: %#v", mismatchPayload)
	}
	blockers := asAnySlice(mismatchPayload["blockers"])
	if len(blockers) == 0 || asString(asMap(blockers[0])["code"]) != "COVER_VIDEO_MISMATCH" {
		t.Fatalf("unexpected mismatch blocker: %#v", mismatchPayload["blockers"])
	}
}

func TestCoverDraftSaveAndContext(t *testing.T) {
	root := t.TempDir()
	projectID := "draft-project"
	projectPath := filepath.Join(root, metadataDir, projectDir, projectID)
	if err := os.MkdirAll(projectPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(projectPath, "project.json"), project{ID: projectID, Name: "草案测试", CreatedAt: now(), UpdatedAt: now(), Revision: 1}); err != nil {
		t.Fatal(err)
	}
	ref := &coverTemplateReference{TemplateID: "fullbleed-v1", PackID: "yilu-art-cover", PackVersion: "1.0.0", StyleID: "ink-gold", BrandID: "yilu-fanhua", TemplateSHA256: strings.Repeat("b", 64), EngineVersion: "1.0.0"}
	firstFrame := int64(0)
	focus := 0
	x := 50
	typography := &coverTypography{Title: &coverTextOverride{Font: "zcool-xiaowei", FontSize: 108, X: &x, Color: "#ffffff", Bold: true}, Detail: &coverTextOverride{Font: "long-cang", FontSize: 48, Color: "#ffeedd", Italic: true, Outline: true, OutlineWidth: 12, OutlineColor: "#642944"}, PlainBackground: true}
	for _, invalid := range []coverTextOverride{{OutlineWidth: 25}, {OutlineColor: "#123"}} {
		if _, rpcErr := coverDraftSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Title: "封面候选标题", CoverTypography: &coverTypography{Detail: &invalid}}); rpcErr == nil {
			t.Fatalf("invalid outline saved: %#v", invalid)
		}
	}
	saved, rpcErr := coverDraftSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Title: "封面候选标题", Detail: "补充文案", Note: "选第 2 格", CoverTemplate: ref, CoverTypography: typography, CoverAdjustments: &coverAdjustments{Saturation: 40}, CoverRatio: "9:16", CoverFocusY: &focus, SourceTimeMS: &firstFrame})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(saved)["state"]) != "saved" {
		t.Fatalf("draft not saved: %#v", saved)
	}
	context, rpcErr := coverContextCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	draft, ok := asMap(context)["cover_draft"].(coverDraft)
	if !ok || draft.Title != "封面候选标题" || draft.Notes != "选第 2 格" {
		t.Fatalf("cover draft not returned: %#v", draft)
	}
	if draft.CoverTemplate == nil || *draft.CoverTemplate != *ref {
		t.Fatalf("draft pack reference not persisted: %#v", draft.CoverTemplate)
	}
	if _, rpcErr := coverDraftSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Title: "只更新文案"}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	var updated coverDraft
	if err := readJSON(coverDraftPath(root, projectID), &updated); err != nil || updated.CoverTemplate == nil || *updated.CoverTemplate != *ref {
		t.Fatalf("copy-only update lost the pack reference: %#v, %v", updated, err)
	}
	if updated.Typography == nil || updated.Typography.Title == nil || updated.Typography.Title.FontSize != 108 ||
		updated.Typography.Title.Color != "#ffffff" || !updated.Typography.Title.Bold ||
		updated.Typography.Detail == nil || *updated.Typography.Detail != *typography.Detail ||
		updated.Ratio != "9:16" || updated.FocusY == nil || *updated.FocusY != 0 || updated.SourceTimeMS == nil || *updated.SourceTimeMS != 0 ||
		updated.Adjustments == nil || updated.Adjustments.Saturation != 40 {
		t.Fatalf("copy-only update lost cover settings: %#v", updated)
	}
	if err := writeJSON(timelineStorePath(root, projectID), timelineDoc{Revision: 7}); err != nil {
		t.Fatal(err)
	}
	context, rpcErr = coverContextCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	value := asMap(context)
	snapshot, ok := value["timeline"].(*timelineDoc)
	if !ok || snapshot.Revision != 7 || value["timeline_revision"] != 7 || value["timeline_sha256"] != currentTimelineSHA256(root, projectID) {
		t.Fatalf("cover timeline snapshot/hash mismatch: %#v", value)
	}
}
