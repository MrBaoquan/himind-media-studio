package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRound182IsolatedRealDramaMigration(t *testing.T) {
	envRoot := os.Getenv("HIMIND_ROUND182_ROOT")
	if envRoot == "" {
		t.Skip("HIMIND_ROUND182_ROOT not set")
	}
	root, err := workspace(envRoot)
	if err != nil {
		t.Fatal(err)
	}
	item, err := loadCreative(root, "creative-round182-migration")
	if err != nil {
		t.Fatal(err)
	}
	beforeRevision := item.Revision
	for _, shot := range asMapSlice(asMap(item.Storyboard)["shots"]) {
		continuity := asMap(shot["continuity"])
		if strings.TrimSpace(asString(continuity["previous_shot_id"])) == "" || strings.TrimSpace(asString(continuity["first_frame_ref"])) != "" {
			continue
		}
		previousID := strings.TrimSpace(asString(continuity["previous_shot_id"]))
		_, rpcErr := shotContinuityPrepareCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: asString(shot["id"]), PreviousShotID: previousID, ExpectedUpdatedAt: item.UpdatedAt})
		if rpcErr != nil {
			t.Fatalf("continuity repair %s: %s", asString(shot["id"]), rpcErr.Message)
		}
		item, err = loadCreative(root, item.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	beforeBatchRevision := item.Revision
	result, rpcErr := shotTakeQABatchCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: item.UpdatedAt})
	if rpcErr != nil {
		t.Fatalf("batch QA: %s", rpcErr.Message)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || asInt(payload["checked_count"]) != 12 {
		t.Fatalf("unexpected batch QA result: %#v", payload)
	}
	updated, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != beforeBatchRevision+1 || updated.Status != "draft" || asInt(asMap(updated.Approval)["approved_revision"]) != 0 {
		t.Fatalf("batch QA should create one draft revision: before=%d after=%d status=%s", beforeRevision, updated.Revision, updated.Status)
	}
	for _, shot := range asMapSlice(asMap(updated.Storyboard)["shots"]) {
		selectedID := asString(shot["selected_take_id"])
		var selected map[string]any
		for _, take := range asMapSlice(shot["takes"]) {
			if asString(take["id"]) == selectedID {
				selected = take
			}
		}
		if selected == nil {
			t.Fatalf("selected take missing: %s", selectedID)
		}
		if asString(selected["qa_status"]) != "passed" || asString(asMap(selected["qa"])["media_sha256"]) == "" {
			t.Fatalf("take QA not hash-bound: %s", selectedID)
		}
	}
	timeline, rpcErr := timelineFromCreativeCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		t.Fatalf("timeline: %s", rpcErr.Message)
	}
	timelinePayload := timeline.(map[string]any)
	if timelinePayload["state"] != "ready" || asInt(timelinePayload["clip_count"]) != 12 {
		t.Fatalf("timeline did not assemble 12 clips: %#v", timelinePayload)
	}
	doc, ok := timelinePayload["timeline"].(timelineDoc)
	if !ok {
		t.Fatalf("timeline payload type: %T", timelinePayload["timeline"])
	}
	report := map[string]any{
		"status": "passed", "creative_id": item.ID, "before_revision": beforeRevision, "before_batch_revision": beforeBatchRevision,
		"after_revision": updated.Revision, "checked_count": payload["checked_count"],
		"timeline_state": timelinePayload["state"], "clip_count": timelinePayload["clip_count"],
		"timeline_revision": doc.Revision, "duration_frames": doc.DurationFrames,
		"take_qa": payload["results"],
	}
	evidenceRoot := os.Getenv("HIMIND_ROUND182_EVIDENCE")
	if evidenceRoot == "" {
		t.Fatal("HIMIND_ROUND182_EVIDENCE not set")
	}
	if err := os.MkdirAll(evidenceRoot, 0755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(evidenceRoot, "round-182-isolated-migration-result.json"), append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	fmt.Println(string(data))
}
