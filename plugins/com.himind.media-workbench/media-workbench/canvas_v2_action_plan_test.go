package main

import (
	"encoding/json"
	"testing"

	"himind-plugin/media-workbench/internal/canvascontract"
)

func TestCanvasActionPlanApplyAndUndoRestoreCanvas(t *testing.T) {
	root := t.TempDir()
	item := creativePackage{
		Version: creativePackageVersion, ID: "creative-action-plan", Revision: 1, Title: "plan",
		AtelierCanvasV2: mustCanvasMap(t, mergeFixtureDocument("shot1", "artifact-plan", "1:1")),
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	plan := canvascontract.ActionPlan{
		Schema: canvascontract.ActionSchema, PlanID: "plan-test-1", CanvasID: item.ID,
		BaseCanvasRevision: 1, Intent: "move shot", Status: "draft",
		Mutations: []canvascontract.Mutation{{
			ID: "move-shot", Action: "node.move", NodeID: "shot", Node: map[string]any{"x": 720, "y": 30},
		}},
		Invocations: []canvascontract.Invocation{}, OutputBindings: []canvascontract.OutputBinding{},
		Approval: canvascontract.Approval{Required: false},
	}
	applied, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, Plan: canvasActionPlanAsMap(t, plan),
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	appliedPayload := applied.(map[string]any)
	if appliedPayload["state"] != "applied" || appliedPayload["canvas_revision"] != 2 {
		t.Fatalf("unexpected apply result: %#v", appliedPayload)
	}
	afterApply := loadCreativeForTest(t, root, item.ID)
	if afterApply.Revision != 2 || asInt(asMapSlice(afterApply.AtelierCanvasV2["nodes"])[0]["x"]) != 720 {
		t.Fatalf("node move was not applied: %#v", afterApply.AtelierCanvasV2["nodes"])
	}
	undone, rpcErr := canvasV2ActionPlanUndoCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, PlanID: "plan-test-1", ExpectedUpdatedAt: afterApply.UpdatedAt,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if undone.(map[string]any)["state"] != "undone" {
		t.Fatalf("unexpected undo result: %#v", undone)
	}
	afterUndo := loadCreativeForTest(t, root, item.ID)
	if afterUndo.Revision != 3 || asInt(asMapSlice(afterUndo.AtelierCanvasV2["nodes"])[0]["x"]) != 0 {
		t.Fatalf("undo did not restore the previous canvas: %#v", afterUndo.AtelierCanvasV2["nodes"])
	}
	ledger, err := loadCanvasActionPlanLedger(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Items) != 1 || ledger.Items[0].Status != "undone" || ledger.Items[0].UndoneCreativeRevision != 3 {
		t.Fatalf("unexpected ledger: %#v", ledger)
	}
}

func TestCanvasActionPlanRequiresFreshCanvasAndApproval(t *testing.T) {
	root := t.TempDir()
	item := creativePackage{
		Version: creativePackageVersion, ID: "creative-action-plan-guard", Revision: 2, Title: "guard",
		AtelierCanvasV2: mustCanvasMap(t, mergeFixtureDocument("shot1", "artifact-plan", "1:1")),
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	basePlan := canvascontract.ActionPlan{
		Schema: canvascontract.ActionSchema, PlanID: "plan-guard", CanvasID: item.ID,
		BaseCanvasRevision: 0, Intent: "move stale shot", Status: "draft",
		Mutations:   []canvascontract.Mutation{{ID: "move", Action: "node.move", NodeID: "shot", Node: map[string]any{"x": 1}}},
		Invocations: []canvascontract.Invocation{}, OutputBindings: []canvascontract.OutputBinding{},
		Approval: canvascontract.Approval{Required: false},
	}
	stale, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: canvasActionPlanAsMap(t, basePlan)})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if stale.(map[string]any)["state"] != "blocked" {
		t.Fatalf("stale plan should be blocked: %#v", stale)
	}
	basePlan.BaseCanvasRevision = 1
	basePlan.Approval = canvascontract.Approval{Required: true, ConfirmationToken: "confirm-plan"}
	freshButUnconfirmed, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: canvasActionPlanAsMap(t, basePlan)})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if freshButUnconfirmed.(map[string]any)["state"] != "blocked" {
		t.Fatalf("approval-required plan should be blocked: %#v", freshButUnconfirmed)
	}
}

func canvasActionPlanAsMap(t *testing.T, plan canvascontract.ActionPlan) map[string]any {
	t.Helper()
	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	value := map[string]any{}
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func loadCreativeForTest(t *testing.T, root, creativeID string) creativePackage {
	t.Helper()
	item, err := loadCreative(root, creativeID)
	if err != nil {
		t.Fatal(err)
	}
	return item
}
