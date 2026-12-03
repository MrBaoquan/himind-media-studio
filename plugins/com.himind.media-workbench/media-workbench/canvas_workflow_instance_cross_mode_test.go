package main

import (
	"strings"
	"testing"
)

func TestCanvasRecipeCompilesAcrossTwoCreationModes(t *testing.T) {
	root := t.TempDir()
	selected := []string{"fixed-style", "generate", "artifact-mid", "resize", "final-result"}
	var workflowID, version, digest string
	for _, mode := range []string{"drama", "source_cut"} {
		item := multiNodeRecipeCreative()
		item.ID = "creative-workflow-" + mode
		item.Revision = 1
		item.Brief["creative_path"] = mode
		item.Links["project_id"] = "project-workflow-" + mode
		item.AtelierCanvasV2["revision"] = 1
		item.AtelierCanvasV2["creative_ref"] = map[string]any{"creative_id": item.ID, "revision": 1}
		for _, node := range asMapSlice(item.AtelierCanvasV2["nodes"]) {
			if asString(node["kind"]) == "artifact" {
				id := asString(node["id"])
				node["artifact_ref"] = map[string]any{"artifact_id": "artifact-" + id, "uri": ".himind-media/artifacts/" + id + ".png", "sha256": strings.Repeat("a", 64), "mime_type": "image/png"}
			}
		}
		if err := writeCreative(root, &item); err != nil {
			t.Fatal(err)
		}
		compiled, rpcErr := canvasRecipeCompileCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, SelectedNodeIDs: selected, Name: "跨模式配方"})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		payload := asMap(compiled)
		if asString(payload["state"]) != "candidate_ready" {
			t.Fatalf("%s compile blocked: %#v", mode, payload)
		}
		candidate := asMap(payload["candidate"])
		if workflowID == "" {
			workflowID = asString(candidate["workflow_id"])
			version = asString(candidate["version"])
			digest = asString(candidate["sha256"])
		} else if workflowID != asString(candidate["workflow_id"]) || version != asString(candidate["version"]) || digest != asString(candidate["sha256"]) {
			t.Fatalf("same DAG changed identity across modes: first=%s@%s second=%s@%s", workflowID, version, candidate["workflow_id"], candidate["version"])
		}
		created, rpcErr := canvasWorkflowInstanceCreateCapability(requestInput{
			WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: item.UpdatedAt,
			InstanceID: "workflow-" + mode, WorkflowID: workflowID, WorkflowVersion: version, PackageDigest: digest,
			InputSlots:    []map[string]any{{"id": "prompt", "label": "提示词", "data_type": "text", "required": true}},
			InputBindings: map[string]any{"prompt": "同一份输入"},
		})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		if asString(asMap(created)["state"]) != "created" {
			t.Fatalf("%s instance create blocked: %#v", mode, created)
		}
		loaded, err := loadCreative(root, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		instance := findCanvasWorkflowInstanceNode(loaded.AtelierCanvasV2, "workflow-"+mode)
		if asString(asMap(instance["metadata"])["template_workflow_id"]) != workflowID || asString(asMap(instance["metadata"])["template_version"]) != version {
			t.Fatalf("%s instance did not lock the compiled workflow: %#v", mode, instance)
		}
	}
}
