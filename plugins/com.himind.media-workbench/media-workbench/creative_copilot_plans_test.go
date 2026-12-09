package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCreativeCopilotCreativeGoalPlanAppliesUndoesAndPersists(t *testing.T) {
	root := t.TempDir()
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-copilot-plan-goal", Revision: 1, Status: "draft", Title: "目标计划", Brief: map[string]any{"goal": "原目标", "audience": "用户"}}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	selector := creativeCopilotSelector{Version: 1, Stage: "brief", Selection: creativeCopilotSelection{Kind: "none"}}
	targetID := encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	version := creativeCopilotTargetVersion(creative.ID, creative.Revision, nil, nil, selector)
	requestID := "12345678-1234-1234-1234-123456789abc"
	staged, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.proposal.stage", Params: mustJSON(t, map[string]any{"workspace_root": root, "target": map[string]any{"kind": creativeCopilotTargetKind, "id": targetID, "version": version}, "schema": creativeCopilotProposalSchema, "text": "新的创作目标", "request": requestID})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	plan := asMap(asMap(staged)["plan"])
	if plan["kind"] != "creative_goal" || plan["status"] != "pending_confirmation" || asString(plan["plan_id"]) == "" {
		t.Fatalf("unexpected staged plan: %#v", plan)
	}
	planID := asString(plan["plan_id"])
	listed, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.list", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID})})
	if rpcErr != nil || len(asMapSlice(asMap(listed)["plans"])) != 1 {
		t.Fatalf("plan list missing: %#v %v", listed, rpcErr)
	}
	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": planID, "confirmed": true})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	appliedCreative := asMap(applied)["creative"].(creativePackage)
	if appliedCreative.Brief["goal"] != "新的创作目标" || asString(asMap(asMap(applied)["plan"])["status"]) != "applied" {
		t.Fatalf("plan was not applied: %#v", applied)
	}
	undone, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.undo", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": planID})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	restored := asMap(undone)["creative"].(creativePackage)
	if restored.Brief["goal"] != "原目标" || asString(asMap(asMap(undone)["plan"])["status"]) != "undone" {
		t.Fatalf("plan was not undone: %#v", undone)
	}
}

func TestCreativeCopilotTimelinePlanAppliesUndoesAndDetectsStale(t *testing.T) {
	root := t.TempDir()
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-copilot-plan-cut", Revision: 3, Status: "draft", Title: "剪辑计划", Brief: map[string]any{"goal": "剪辑"}, Scenes: map[string]any{"items": []any{}}, Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot-1", "title": "镜头 1"}}}}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	projectItem := project{ID: "project-copilot-plan", Name: "剪辑计划项目", SourceCreativeID: creative.ID, SourceCreativeRevision: creative.Revision, Revision: 2, CreatedAt: now(), UpdatedAt: now()}
	if err := os.MkdirAll(filepath.Join(root, metadataDir, projectDir, projectItem.ID), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem); err != nil {
		t.Fatal(err)
	}
	timeline := timelineEditFixture()
	timeline.Revision = 5
	timeline.DurationFrames = 120
	if err := writeJSON(timelineStorePath(root, projectItem.ID), timeline); err != nil {
		t.Fatal(err)
	}
	selector := creativeCopilotSelector{Version: 1, Stage: "cut", ProjectID: projectItem.ID, Selection: creativeCopilotSelection{Kind: "timeline_clip", ID: "b"}}
	targetID := encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	version := creativeCopilotTargetVersion(creative.ID, creative.Revision, &projectItem, &timeline, selector)
	requestID := "22345678-1234-1234-1234-123456789abc"
	staged, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.proposal.stage", Params: mustJSON(t, map[string]any{"workspace_root": root, "target": map[string]any{"kind": creativeCopilotTargetKind, "id": targetID, "version": version}, "schema": creativeCopilotProposalSchema, "text": "把第二段剪到 0.5 秒并加 0.1 秒淡入", "request": requestID})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	plan := asMap(asMap(staged)["plan"])
	if plan["kind"] != "timeline_commands" || plan["status"] != "pending_confirmation" || len(timelineCommandsFromPlan(plan)) != 2 {
		t.Fatalf("unexpected timeline plan: %#v", plan)
	}
	if _, exists := plan["before_timeline"]; exists {
		t.Fatal("undo snapshot leaked into public plan projection")
	}
	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": asString(plan["plan_id"]), "confirmed": true})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	appliedMap := asMap(applied)
	appliedValue, exists := appliedMap["timeline"]
	if !exists {
		t.Fatalf("timeline plan apply failed: %#v", applied)
	}
	appliedTimeline := appliedValue.(timelineDoc)
	if appliedTimeline.Revision <= 5 || appliedTimeline.Tracks[0].Clips[1].TransitionIn == nil {
		t.Fatalf("timeline plan not applied: %#v", appliedTimeline)
	}
	undone, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.undo", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": asString(plan["plan_id"])})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	restoredTimeline := asMap(undone)["timeline"].(timelineDoc)
	if restoredTimeline.Revision <= appliedTimeline.Revision || restoredTimeline.Tracks[0].Clips[1].TransitionIn != nil {
		t.Fatalf("timeline plan not undone: %#v", restoredTimeline)
	}
	stalePlan := plan
	stalePlan["plan_id"] = "copilot-plan-stale-test"
	stalePlan["request"] = "32345678-1234-1234-1234-123456789abc"
	stalePlan["status"] = "pending_confirmation"
	stalePlan["base_timeline_revision"] = 10
	stalePlan["before_timeline"] = timeline
	if err := writeCreativeCopilotPlan(root, creative.ID, stalePlan); err != nil {
		t.Fatal(err)
	}
	stale, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": "copilot-plan-stale-test", "confirmed": true})})
	if rpcErr != nil || asString(asMap(stale)["state"]) != "stale" {
		t.Fatalf("stale timeline plan not rejected: %#v %v", stale, rpcErr)
	}
}

func TestCreativeCopilotPlanRejectsWithoutUserConfirmation(t *testing.T) {
	root := t.TempDir()
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-confirm", Revision: 1, Status: "draft", Title: "确认"}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	plan := map[string]any{"schema": creativeCopilotPlanSchema, "plan_id": "copilot-plan-confirm-test", "creative_id": creative.ID, "kind": "timeline_commands", "status": "pending_confirmation", "base_timeline_revision": 1, "project_id": "project-1", "updated_at": now(), "created_at": now()}
	if err := writeCreativeCopilotPlan(root, creative.ID, plan); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": "copilot-plan-confirm-test", "confirmed": false})})
	if rpcErr != nil || asString(asMap(result)["state"]) != "blocked" {
		t.Fatalf("unconfirmed plan was not blocked: %#v %v", result, rpcErr)
	}
}

func TestCreativeCopilotCreativeGoalPlanBecomesStaleAfterCreativeChanges(t *testing.T) {
	root := t.TempDir()
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-copilot-plan-goal-stale", Revision: 1, Status: "draft", Title: "过期目标计划", Brief: map[string]any{"goal": "原目标", "audience": "用户"}}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	selector := creativeCopilotSelector{Version: 1, Stage: "brief", Selection: creativeCopilotSelection{Kind: "none"}}
	targetID := encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	version := creativeCopilotTargetVersion(creative.ID, creative.Revision, nil, nil, selector)
	staged, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.proposal.stage", Params: mustJSON(t, map[string]any{"workspace_root": root, "target": map[string]any{"kind": creativeCopilotTargetKind, "id": targetID, "version": version}, "schema": creativeCopilotProposalSchema, "text": "副驾目标", "request": "42345678-1234-1234-1234-123456789abc"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	planID := asString(asMap(asMap(staged)["plan"])["plan_id"])
	changed, err := loadCreative(root, creative.ID)
	if err != nil {
		t.Fatal(err)
	}
	changed.Brief["goal"] = "用户另行修改"
	changed.Revision++
	changed.UpdatedAt = now()
	if err := writeCreative(root, &changed); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": planID, "confirmed": true})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	resultMap := asMap(result)
	if asString(resultMap["state"]) != "stale" || asString(asMap(resultMap["plan"])["status"]) != "stale" {
		t.Fatalf("changed creative did not stale the plan: %#v", result)
	}
	if len(asStringSlice(resultMap["blockers"])) == 0 {
		t.Fatalf("stale plan lost blockers: %#v", result)
	}
}

func TestCreativeCopilotPlansRejectUnsafeCreativeIDs(t *testing.T) {
	root := t.TempDir()
	_, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.list", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": "../../outside"})})
	if rpcErr == nil {
		t.Fatal("unsafe creative_id was accepted")
	}
	if _, err := loadCreativeCopilotPlan(root, "../../outside", "copilot-plan-safe"); err == nil {
		t.Fatal("unsafe creative_id resolved a plan path")
	}
}
func TestCreativeCopilotCreativeSectionPlanAppliesAndUndoes(t *testing.T) {
	oldText := creativeDraftTextGenerate
	defer func() { creativeDraftTextGenerate = oldText }()
	creativeDraftTextGenerate = func(capability string, input map[string]any) (map[string]any, error) {
		if capability != "media.text.generate" {
			t.Fatalf("unexpected capability %s", capability)
		}
		return map[string]any{
			"text":    `{"title":"副驾故事","intent":"补强故事目标","sections":{"story":{"logline":"新的故事落点","synopsis":"人物完成一次选择","theme":"选择","tone":"克制","world_rules":[],"episode_arc":[]}},"warnings":[]}`,
			"service": "test", "model": "fixture", "usage": map[string]any{"total_tokens": 12},
		}, nil
	}
	root := t.TempDir()
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-copilot-section", Revision: 1, Status: "draft", Title: "阶段计划", Story: map[string]any{"logline": "旧故事"}}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	selector := creativeCopilotSelector{Version: 1, Stage: "plan", Selection: creativeCopilotSelection{Kind: "none"}}
	targetID := encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	version := creativeCopilotTargetVersion(creative.ID, creative.Revision, nil, nil, selector)
	staged, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.proposal.stage", Params: mustJSON(t, map[string]any{"workspace_root": root, "target": map[string]any{"kind": creativeCopilotTargetKind, "id": targetID, "version": version}, "schema": creativeCopilotProposalSchema, "text": "补强故事与人物选择", "request": "52345678-1234-1234-1234-123456789abc"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	plan := asMap(asMap(staged)["plan"])
	if plan["kind"] != "creative_sections" || plan["section"] != "story" || plan["status"] != "pending_confirmation" {
		t.Fatalf("unexpected section plan: %#v", plan)
	}
	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": asString(plan["plan_id"]), "confirmed": true})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	appliedCreative := asMap(applied)["creative"].(creativePackage)
	if appliedCreative.Revision != 2 || asString(appliedCreative.Story["logline"]) != "新的故事落点" {
		t.Fatalf("creative section plan was not applied: %#v", appliedCreative.Story)
	}
	undone, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.undo", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": asString(plan["plan_id"])})})
	if rpcErr != nil || asString(asMap(asMap(undone)["plan"])["status"]) != "undone" {
		t.Fatalf("creative section plan was not undone: %#v %v", undone, rpcErr)
	}
}

func TestCreativeCopilotReviewPlanRunsAndIsNotUndoable(t *testing.T) {
	root := t.TempDir()
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-copilot-review", Revision: 1, Status: "draft", Title: "复核计划", Brief: map[string]any{"goal": "复核"}, Story: map[string]any{"logline": "选题明确"}}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	selector := creativeCopilotSelector{Version: 1, Stage: "review", Selection: creativeCopilotSelection{Kind: "none"}}
	targetID := encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	version := creativeCopilotTargetVersion(creative.ID, creative.Revision, nil, nil, selector)
	staged, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.proposal.stage", Params: mustJSON(t, map[string]any{"workspace_root": root, "target": map[string]any{"kind": creativeCopilotTargetKind, "id": targetID, "version": version}, "schema": creativeCopilotProposalSchema, "text": "运行创作复核", "request": "62345678-1234-1234-1234-123456789abc"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	plan := asMap(asMap(staged)["plan"])
	if plan["kind"] != "creative_review" || plan["status"] != "pending_confirmation" {
		t.Fatalf("unexpected review plan: %#v", plan)
	}
	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": asString(plan["plan_id"]), "confirmed": true})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(applied)["state"]) != "applied" {
		t.Fatalf("review plan not applied: %#v", applied)
	}
	undo, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.copilot.plan.undo", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": asString(plan["plan_id"])})})
	if rpcErr != nil || !containsStringValue(asStringSlice(asMap(undo)["blockers"]), "PLAN_IS_NOT_UNDOABLE") {
		t.Fatalf("review undo was not explicitly blocked: %#v %v", undo, rpcErr)
	}
}

func TestCreativeCopilotDeliverPlanRequiresSavedProjectTimeline(t *testing.T) {
	root := t.TempDir()
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-copilot-deliver", Revision: 1, Status: "draft", Title: "导出计划"}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	selector := creativeCopilotSelector{Version: 1, Stage: "deliver", Selection: creativeCopilotSelection{Kind: "none"}}
	targetID := encodeCreativeCopilotTargetIDForTest(t, creative.ID, selector)
	version := creativeCopilotTargetVersion(creative.ID, creative.Revision, nil, nil, selector)
	staged, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.conversation.proposal.stage", Params: mustJSON(t, map[string]any{"workspace_root": root, "target": map[string]any{"kind": creativeCopilotTargetKind, "id": targetID, "version": version}, "schema": creativeCopilotProposalSchema, "text": "导出当前项目", "request": "72345678-1234-1234-1234-123456789abc"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	plan := asMap(asMap(staged)["plan"])
	if plan["kind"] != "render_job" || plan["status"] != "blocked" || !containsStringValue(asStringSlice(plan["blockers"]), "PROJECT_TIMELINE_REQUIRED") {
		t.Fatalf("deliver plan did not fail closed without project: %#v", plan)
	}
}
func TestCreativeCopilotPlanPublicKeepsJSONContract(t *testing.T) {
	plan := map[string]any{"schema": creativeCopilotPlanSchema, "plan_id": "copilot-plan-json", "before_timeline": map[string]any{"revision": 1}, "status": "applied"}
	raw, err := json.Marshal(creativeCopilotPlanPublic(plan))
	if err != nil || string(raw) == "" {
		t.Fatal(err)
	}
	if _, exists := creativeCopilotPlanPublic(plan)["before_timeline"]; exists {
		t.Fatal("before_timeline must stay private")
	}
}
