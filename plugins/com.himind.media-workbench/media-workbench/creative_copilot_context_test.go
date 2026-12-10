package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCreativeCopilotTargetVersionMatchesUIToken(t *testing.T) {
	selector := creativeCopilotSelector{
		Version: 1, Stage: "board", ProjectID: "project-1",
		Selection: creativeCopilotSelection{Kind: "shot", ID: "shot-3", Revision: json.RawMessage("2")},
	}
	projectItem := &project{ID: "project-1", Revision: 7}
	timeline := &timelineDoc{Revision: 11, Tracks: []timelineTrack{{ID: "V1", Clips: []timelineClip{{ID: "clip-1"}}}}}
	got := creativeCopilotTargetVersion("creative-1", 4, projectItem, timeline, selector)
	if got != "r4:p7:t11:s8396627f58775df4" {
		t.Fatalf("target version drifted from UI fingerprint: %s", got)
	}
}

func TestCreativeCopilotContextProjectsStageSelectionProjectAndTimeline(t *testing.T) {
	root := t.TempDir()
	creative := creativePackage{
		Version: creativePackageVersion, ID: "creative-copilot-test", Revision: 4, Status: "draft", Title: "雨夜街头",
		Brief:      map[string]any{"goal": "讲清楚一次选择", "audience": "短视频用户", "platform": "douyin", "duration_seconds": 45},
		Scenes:     map[string]any{"items": []any{map[string]any{"id": "scene-1", "location": "街口"}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot-3", "title": "转身", "visual": "雨夜中的转身"}}},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	projectItem := project{
		ID: "project-copilot", Name: "创作副驾项目", SourceCreativeID: creative.ID, SourceCreativeRevision: creative.Revision,
		Revision: 7, CreatedAt: now(), UpdatedAt: now(),
	}
	if err := os.MkdirAll(filepath.Join(root, metadataDir, projectDir, projectItem.ID), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem); err != nil {
		t.Fatal(err)
	}
	timeline := timelineDoc{
		Schema: "himind.timeline.v2", Revision: 11, DurationFrames: 120,
		Timebase: timelineTimebase{Num: 1, Den: 30}, Canvas: timelineCanvas{Width: 1080, Height: 1920},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Clips: []timelineClip{{ID: "clip-3", TrackID: "V1", StartFrame: 0, DurationFrames: 30}}}},
	}
	if err := writeJSON(timelineStorePath(root, projectItem.ID), timeline); err != nil {
		t.Fatal(err)
	}
	selector := creativeCopilotSelector{
		Version: 1, Stage: "board", ProjectID: projectItem.ID,
		Selection: creativeCopilotSelection{Kind: "shot", ID: "shot-3", Revision: json.RawMessage("2")},
	}
	targetID := encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	version := creativeCopilotTargetVersion(creative.ID, creative.Revision, &projectItem, &timeline, selector)
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.context", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"target":         map[string]any{"kind": creativeCopilotTargetKind, "id": targetID, "version": version},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := asMap(result)
	if payload["schema"] != "himind.plugin-conversation.context.v1" || asMap(payload["target"])["version"] != version {
		t.Fatalf("unexpected context envelope: %#v", payload)
	}
	data := asMap(payload["data"])
	if data["stage"] != "board" || asMap(data["selection"])["id"] != "shot-3" || asMap(data["selection"])["label"] != "镜头 1 · 转身" {
		t.Fatalf("unexpected selection projection: %#v", data)
	}
	if asMap(data["project"])["revision"] != 7 || asMap(data["timeline"])["revision"] != 11 {
		t.Fatalf("project/timeline revision missing: %#v", data)
	}
	instructions := asString(payload["proposal_instructions"])
	if !strings.Contains(instructions, "问候") || !strings.Contains(instructions, "明确要求") || !strings.Contains(instructions, "不要输出 JSON") {
		t.Fatalf("proposal instructions do not separate chat from actionable proposals: %q", instructions)
	}
	raw, _ := json.Marshal(result)
	if len(raw) > 8*1024 {
		t.Fatalf("context exceeded host limit: %d", len(raw))
	}

	_, staleErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.context", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"target":         map[string]any{"kind": creativeCopilotTargetKind, "id": targetID, "version": version[:len(version)-1] + "0"},
	})})
	if staleErr == nil {
		t.Fatal("stale composite context was accepted")
	}
}

func TestCreativeCopilotContextRejectsInvalidOrDeletedSelection(t *testing.T) {
	root := t.TempDir()
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-copilot-test", Revision: 1, Status: "draft", Title: "样稿", Brief: map[string]any{"goal": "目标"}}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	selector := creativeCopilotSelector{Version: 1, Stage: "board", Selection: creativeCopilotSelection{Kind: "shot", ID: "missing-shot"}}
	targetID := encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	_, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.context", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"target":         map[string]any{"kind": creativeCopilotTargetKind, "id": targetID},
	})})
	if rpcErr == nil {
		t.Fatal("deleted shot selection was accepted")
	}
	selector.Stage = "unknown"
	targetID = encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	_, rpcErr = handle(himindjsonrpc.Request{Method: "media.workbench.conversation.context", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"target":         map[string]any{"kind": creativeCopilotTargetKind, "id": targetID},
	})})
	if rpcErr == nil {
		t.Fatal("invalid stage was accepted")
	}
}

func encodeCreativeCopilotTargetIDForTest(t *testing.T, creativeID string, selector creativeCopilotSelector) string {
	t.Helper()
	raw, err := json.Marshal(selector)
	if err != nil {
		t.Fatal(err)
	}
	return creativeID + "~" + base64.RawURLEncoding.EncodeToString(raw)
}
