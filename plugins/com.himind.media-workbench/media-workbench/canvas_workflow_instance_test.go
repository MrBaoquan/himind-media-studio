package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanvasWorkflowInstanceCreatePreviewUpgradeAndRunBinding(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	created, rpcErr := canvasWorkflowInstanceCreateCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: item.UpdatedAt,
		InstanceID: "flow-instance-1", WorkflowID: "com.example.canvas-flow", WorkflowVersion: "1.0.0",
		PackageDigest: strings.Repeat("a", 64), Name: "画布工作流实例",
		InputSlots: []map[string]any{
			{"id": "prompt", "label": "提示词", "data_type": "text", "required": true},
			{"id": "style", "label": "风格", "data_type": "text", "required": false},
		},
		InputBindings: map[string]any{"prompt": "麦田", "style": "noir"},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	createdPayload := created.(map[string]any)
	if createdPayload["state"] != "created" {
		t.Fatalf("instance create failed: %#v", createdPayload)
	}
	instance := asMap(createdPayload["instance"])
	meta := asMap(instance["metadata"])
	if asString(instance["kind"]) != "workflow" || asString(meta["instance_id"]) != "flow-instance-1" || asString(meta["template_workflow_id"]) != "com.example.canvas-flow" || asString(meta["template_version"]) != "1.0.0" {
		t.Fatalf("instance template reference is incomplete: %#v", instance)
	}
	if asString(asMap(meta["input_bindings"])["prompt"]) != "麦田" {
		t.Fatalf("instance input binding is missing: %#v", meta)
	}

	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	artifactPath := filepath.Join(root, "artifacts", "workflow-run.mp4")
	if err := os.MkdirAll(filepath.Dir(artifactPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artifactPath, []byte("workflow-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	recorded, rpcErr := canvasWorkflowInstanceRecordRunCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: loaded.UpdatedAt,
		InstanceID: "flow-instance-1", RunID: "run-workflow-1", RunStatus: "succeeded",
		RunArtifactRef: map[string]any{"artifact_id": "artifact-workflow-1", "path": artifactPath, "sha256": strings.Repeat("b", 64), "mime_type": "video/mp4"},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if recorded.(map[string]any)["state"] != "recorded" {
		t.Fatalf("run binding was not recorded: %#v", recorded)
	}
	loaded, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	instance = findCanvasWorkflowInstanceNode(loaded.AtelierCanvasV2, "flow-instance-1")
	meta = asMap(instance["metadata"])
	if asString(meta["run_id"]) != "run-workflow-1" || asString(meta["run_status"]) != "succeeded" || asString(asMap(instance["artifact_ref"])["artifact_id"]) != "artifact-workflow-1" {
		t.Fatalf("run result was not projected: %#v", instance)
	}

	previewValue, rpcErr := canvasWorkflowInstanceUpdatePreviewCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, InstanceID: "flow-instance-1",
		TargetWorkflowID: "com.example.canvas-flow", TargetWorkflowVersion: "2.0.0", TargetPackageDigest: strings.Repeat("c", 64),
		InputSlots: []map[string]any{
			{"id": "prompt", "label": "提示词", "data_type": "text", "required": true},
			{"id": "caption", "label": "字幕", "data_type": "text", "required": false},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	preview := previewValue.(canvasWorkflowInstancePreview)
	if preview.State != "ready" || asString(preview.KeptBindings["prompt"]) != "麦田" || len(preview.RemovedBindings) != 1 || preview.RemovedBindings[0] != "style" {
		t.Fatalf("unexpected update diff: %#v", preview)
	}

	applied, rpcErr := canvasWorkflowInstanceUpdateApplyCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: loaded.UpdatedAt, InstanceID: "flow-instance-1",
		TargetWorkflowID: "com.example.canvas-flow", TargetWorkflowVersion: "2.0.0", TargetPackageDigest: strings.Repeat("c", 64),
		InputSlots: []map[string]any{
			{"id": "prompt", "label": "提示词", "data_type": "text", "required": true},
			{"id": "caption", "label": "字幕", "data_type": "text", "required": false},
		},
		PreviewToken: preview.PreviewToken,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if applied.(map[string]any)["state"] != "updated" {
		t.Fatalf("instance update failed: %#v", applied)
	}
	upgraded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	instance = findCanvasWorkflowInstanceNode(upgraded.AtelierCanvasV2, "flow-instance-1")
	meta = asMap(instance["metadata"])
	bindings := asMap(meta["input_bindings"])
	if asString(meta["template_version"]) != "2.0.0" || asString(bindings["prompt"]) != "麦田" || asString(bindings["style"]) != "" || asString(meta["run_id"]) != "" {
		t.Fatalf("compatible bindings or reset semantics are incorrect: %#v", meta)
	}
	if len(asMap(instance["artifact_ref"])) != 0 || len(asMap(instance["run_binding"])) != 0 {
		t.Fatalf("old run refs must be cleared after confirmed upgrade: %#v", instance)
	}
	history := asMapSlice(meta["version_history"])
	if len(history) != 1 || asString(history[0]["version"]) != "1.0.0" || asString(history[0]["history_id"]) == "" {
		t.Fatalf("upgrade did not snapshot the prior version: %#v", history)
	}
	confirmed := true
	rolledBack, rpcErr := canvasWorkflowInstanceRollbackCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: upgraded.UpdatedAt,
		InstanceID: "flow-instance-1", HistoryID: asString(history[0]["history_id"]), Confirmed: &confirmed,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if rolledBack.(map[string]any)["state"] != "rolled_back" {
		t.Fatalf("rollback failed: %#v", rolledBack)
	}
	restored, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	instance = findCanvasWorkflowInstanceNode(restored.AtelierCanvasV2, "flow-instance-1")
	meta = asMap(instance["metadata"])
	restoredBindings := asMap(meta["input_bindings"])
	if asString(meta["template_version"]) != "1.0.0" || asString(restoredBindings["style"]) != "noir" || asString(meta["run_id"]) != "run-workflow-1" {
		t.Fatalf("rollback did not restore the previous version snapshot: %#v", meta)
	}
	if len(asMapSlice(meta["version_history"])) != 1 || asString(asMapSlice(meta["version_history"])[0]["version"]) != "2.0.0" {
		t.Fatalf("rollback did not retain a forward history entry: %#v", meta["version_history"])
	}
}

func TestCanvasWorkflowInstanceUpdatePreviewBlocksTypeAndRequiredInputChanges(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	if _, rpcErr := canvasWorkflowInstanceCreateCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: item.UpdatedAt,
		InstanceID: "flow-instance-block", WorkflowID: "com.example.flow", WorkflowVersion: "1.0.0", PackageDigest: strings.Repeat("d", 64),
		InputSlots:    []map[string]any{{"id": "prompt", "data_type": "text", "required": true}},
		InputBindings: map[string]any{"prompt": "hello"},
	}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	blocked, rpcErr := canvasWorkflowInstanceUpdatePreviewCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, InstanceID: "flow-instance-block",
		TargetWorkflowID: "com.example.flow", TargetWorkflowVersion: "2.0.0", TargetPackageDigest: strings.Repeat("e", 64),
		InputSlots: []map[string]any{
			{"id": "prompt", "data_type": "image", "required": true},
			{"id": "caption", "data_type": "text", "required": true},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	preview := blocked.(canvasWorkflowInstancePreview)
	if preview.State != "blocked" || len(preview.TypeConflicts) != 1 || len(preview.MissingRequired) != 1 || !canvasRecipeBlockersContain(anyMapSlice(preview.Blockers), "CANVAS_WORKFLOW_INPUT_TYPE_CONFLICT") {
		t.Fatalf("incompatible update must fail closed: %#v", preview)
	}
}
