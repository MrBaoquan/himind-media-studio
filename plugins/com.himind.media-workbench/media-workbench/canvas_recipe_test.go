package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCanvasRecipeCompileProducesInstallableWorkflowCandidate(t *testing.T) {
	root := t.TempDir()
	item := creativePackage{
		Version: creativePackageVersion, ID: "creative-recipe-test", Revision: 3,
		Title: "画布配方测试", Brief: map[string]any{"goal": "compile"},
		Links: map[string]any{"project_id": "project-recipe-test"},
		AtelierCanvasV2: map[string]any{
			"schema": "himind.video.atelier-canvas.v2", "revision": 3,
			"creative_ref": map[string]any{"creative_id": "creative-recipe-test", "revision": 3},
			"views":        []any{map[string]any{"id": "production", "kind": "production", "label": "生产链", "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1}}},
			"default_view": "production",
			"metadata":     map[string]any{"lineage": map[string]any{"source_artifact_id": "artifact-source"}},
			"nodes": []any{
				map[string]any{"id": "shot", "kind": "domain_ref", "title": "镜头", "x": 0, "y": 0, "width": 240, "height": 120, "domain_ref": map[string]any{"type": "shot", "id": "shot1"}, "ports": []any{map[string]any{"id": "out", "direction": "output", "data_type": "text"}}},
				map[string]any{"id": "source-artifact", "kind": "artifact", "title": "源图", "x": 300, "y": 0, "width": 240, "height": 120, "artifact_ref": map[string]any{"artifact_id": "artifact-source", "uri": ".himind-media/artifacts/source.jpg", "sha256": "source-sha", "mime_type": "image/jpeg"}, "metadata": map[string]any{"role": "generated-artifact"}, "ports": []any{map[string]any{"id": "out", "direction": "output", "data_type": "image"}}},
				map[string]any{"id": "crop", "kind": "operation", "title": "裁切", "x": 600, "y": 0, "width": 240, "height": 120, "metadata": map[string]any{"capability_id": "media.workbench.image.crop", "aspect": "1:1", "crop": map[string]any{"x": 0, "y": 256, "width": 1024, "height": 1024}}, "ports": []any{map[string]any{"id": "in", "direction": "input", "data_type": "image"}, map[string]any{"id": "out", "direction": "output", "data_type": "image"}}},
				map[string]any{"id": "result-artifact", "kind": "artifact", "title": "结果", "x": 900, "y": 0, "width": 240, "height": 120, "artifact_ref": map[string]any{"artifact_id": "artifact-result", "uri": ".himind-media/artifacts/result.png", "sha256": "result-sha", "mime_type": "image/png"}, "metadata": map[string]any{"role": "shot-result"}, "ports": []any{map[string]any{"id": "in", "direction": "input", "data_type": "image"}}},
			},
			"edges": []any{},
		},
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasRecipeCompileCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Name: "可复用配方", SelectedNodeIDs: []string{"shot", "source-artifact", "crop", "result-artifact"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "candidate_ready" {
		t.Fatalf("unexpected state: %#v", payload)
	}
	recipe := asMap(payload["recipe"])
	workflow := asMap(recipe["workflow"])
	if asString(workflow["archive_path"]) == "" || len(asString(workflow["sha256"])) != 64 {
		t.Fatalf("candidate metadata is incomplete: %#v", workflow)
	}
	archive, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(asString(workflow["archive_path"]))))
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, file := range reader.File {
		if file.Name == "workflow.json" {
			found = true
		}
	}
	if !found {
		t.Fatal("workflow.json is missing from candidate archive")
	}
	runInput := asMap(payload["run_input"])
	if asString(runInput["source_path"]) != ".himind-media/artifacts/source.jpg" || asString(runInput["aspect"]) != "1:1" {
		t.Fatalf("run input is incorrect: %#v", runInput)
	}
	if _, exists := runInput["crop"]; exists {
		t.Fatalf("pixel crop must not be forwarded as a normalized crop: %#v", runInput)
	}
	if asString(asMap(runInput["creative"])["creative_id"]) != item.ID {
		t.Fatalf("run input creative binding is missing: %#v", runInput)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	applied, rpcErr := canvasRecipeApplyCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: loaded.UpdatedAt, WorkflowRunID: "workflow-run-test",
		RunOutput: map[string]any{"artifact": map[string]any{
			"artifact_id": "artifact-run-result", "path": ".himind-media/artifacts/run-result.png", "sha256": "run-sha", "kind": "image/png",
		}},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	appliedPayload := applied.(map[string]any)
	if appliedPayload["state"] != "applied" {
		t.Fatalf("unexpected apply state: %#v", appliedPayload)
	}
	appliedDocument := asMap(appliedPayload["document"])
	resultNode := asMapSlice(appliedDocument["nodes"])[3]
	if asString(asMap(resultNode["artifact_ref"])["artifact_id"]) != "artifact-run-result" {
		t.Fatalf("result node was not backfilled: %#v", resultNode)
	}
	if asString(asMap(asMap(appliedDocument["metadata"])["lineage"])["source_artifact_id"]) != "artifact-source" {
		t.Fatalf("lineage was not preserved after apply: %#v", asMap(appliedDocument["metadata"]))
	}
}

func multiNodeRecipeCreative() creativePackage {
	return creativePackage{
		Version: creativePackageVersion, ID: "creative-recipe-dag", Revision: 6,
		Title: "多节点画布配方", Brief: map[string]any{"goal": "dag"},
		Links: map[string]any{"project_id": "project-recipe-dag"},
		AtelierCanvasV2: map[string]any{
			"schema": "himind.video.atelier-canvas.v2", "revision": 6,
			"creative_ref": map[string]any{"creative_id": "creative-recipe-dag", "revision": 6},
			"views":        []any{map[string]any{"id": "free", "kind": "free", "label": "自由画布", "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1}}},
			"default_view": "free",
			"metadata":     map[string]any{},
			"nodes": []any{
				map[string]any{"id": "prompt-source", "kind": "domain_ref", "title": "提示词输入", "x": 0, "y": 0, "width": 220, "height": 120, "domain_ref": map[string]any{"type": "research_claim", "id": "claim-prompt"}, "metadata": map[string]any{"template_value": "一只穿过麦田的白鹭"}, "ports": []any{map[string]any{"id": "out", "direction": "output", "data_type": "text"}}},
				map[string]any{"id": "fixed-style", "kind": "domain_ref", "title": "固定风格", "x": 0, "y": 180, "width": 220, "height": 120, "domain_ref": map[string]any{"type": "style_profile", "id": "style-noir"}, "metadata": map[string]any{"template_value": "noir-paper"}, "ports": []any{map[string]any{"id": "out", "direction": "output", "data_type": "text"}}},
				map[string]any{"id": "generate", "kind": "generator", "title": "生成画面", "x": 300, "y": 0, "width": 260, "height": 180, "metadata": map[string]any{"capability_id": "media.workbench.creative.get", "input_template": map[string]any{"workspace_root": "input.workspace_root", "creative_id": "input.creative_id"}, "input_bindings": map[string]any{"prompt": "prompt", "style": "style"}}, "ports": []any{map[string]any{"id": "prompt", "direction": "input", "data_type": "text", "required": true}, map[string]any{"id": "style", "direction": "input", "data_type": "text"}, map[string]any{"id": "out", "direction": "output", "data_type": "image"}}},
				map[string]any{"id": "artifact-mid", "kind": "artifact", "title": "中间图", "x": 620, "y": 0, "width": 240, "height": 140, "metadata": map[string]any{"role": "generated-artifact"}, "ports": []any{map[string]any{"id": "in", "direction": "input", "data_type": "image"}, map[string]any{"id": "out", "direction": "output", "data_type": "image"}}},
				map[string]any{"id": "resize", "kind": "operation", "title": "裁切适配", "x": 920, "y": 0, "width": 260, "height": 180, "metadata": map[string]any{"capability_id": "media.workbench.image.crop", "input_template": map[string]any{"workspace_root": "input.workspace_root", "source_path": "input.source_path", "output_path": "input.output_path", "artifact_id": "input.artifact_id"}, "input_bindings": map[string]any{"in": "source_path"}}, "ports": []any{map[string]any{"id": "in", "direction": "input", "data_type": "image", "required": true}, map[string]any{"id": "out", "direction": "output", "data_type": "image"}}},
				map[string]any{"id": "final-result", "kind": "artifact", "title": "最终画面", "x": 1240, "y": 0, "width": 240, "height": 140, "metadata": map[string]any{"role": "shot-result", "output_key": "final-image"}, "ports": []any{map[string]any{"id": "in", "direction": "input", "data_type": "image"}}},
			},
			"edges": []any{
				map[string]any{"id": "edge-prompt", "source_node_id": "prompt-source", "source_port_id": "out", "target_node_id": "generate", "target_port_id": "prompt", "data_type": "text", "relation": "source_for"},
				map[string]any{"id": "edge-style", "source_node_id": "fixed-style", "source_port_id": "out", "target_node_id": "generate", "target_port_id": "style", "data_type": "text", "relation": "source_for"},
				map[string]any{"id": "edge-generate-mid", "source_node_id": "generate", "source_port_id": "out", "target_node_id": "artifact-mid", "target_port_id": "in", "data_type": "image", "relation": "derivation"},
				map[string]any{"id": "edge-mid-resize", "source_node_id": "artifact-mid", "source_port_id": "out", "target_node_id": "resize", "target_port_id": "in", "data_type": "image", "relation": "derivation"},
				map[string]any{"id": "edge-resize-output", "source_node_id": "resize", "source_port_id": "out", "target_node_id": "final-result", "target_port_id": "in", "data_type": "image", "relation": "derivation"},
			},
		},
	}
}

func TestCanvasRecipeCompileBuildsMultiNodeDAGWithSlotsAndFixedContent(t *testing.T) {
	root := t.TempDir()
	item := multiNodeRecipeCreative()
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasRecipeCompileCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, Name: "多节点 DAG",
		SelectedNodeIDs: []string{"fixed-style", "generate", "artifact-mid", "resize", "final-result"},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "candidate_ready" {
		t.Fatalf("multi-node graph should compile: %#v", payload)
	}
	recipe := asMap(payload["recipe"])
	validation := asMap(recipe["validation"])
	if numberValue(validation["step_count"]) != 2 || numberValue(validation["input_slot_count"]) != 1 || numberValue(validation["output_count"]) != 1 || validation["cycle_free"] != true {
		t.Fatalf("unexpected graph validation: %#v", validation)
	}
	slots := asMapSlice(recipe["input_slots"])
	if len(slots) != 1 || asString(slots[0]["target_node_id"]) != "generate" || asString(slots[0]["target_port_id"]) != "prompt" {
		t.Fatalf("prompt boundary was not compiled as an input slot: %#v", slots)
	}
	fixed := asMapSlice(recipe["fixed_content"])
	if len(fixed) != 1 || asString(fixed[0]["node_id"]) != "fixed-style" {
		t.Fatalf("fixed style content was not preserved: %#v", fixed)
	}
	outputs := asMapSlice(recipe["outputs"])
	if len(outputs) != 1 || asString(outputs[0]["id"]) != "final-image" || asString(outputs[0]["node_id"]) != "final-result" {
		t.Fatalf("explicit output was not preserved: %#v", outputs)
	}
	steps := asMapSlice(asMap(payload["workflow_package"])["steps"])
	generate := findCanvasRecipeStep(steps, "CANVAS-GENERATE")
	resize := findCanvasRecipeStep(steps, "CANVAS-RESIZE")
	review := findCanvasRecipeStep(steps, "REVIEW-RESULT")
	if generate == nil || resize == nil || review == nil {
		t.Fatalf("DAG steps missing: %#v", steps)
	}
	if asString(asMap(generate["input"])["style"]) != "noir-paper" {
		t.Fatalf("fixed content was not frozen into step input: %#v", generate)
	}
	dependencies := anyStringSlice(resize["depends_on"])
	if len(dependencies) != 1 || dependencies[0] != "CANVAS-GENERATE" {
		t.Fatalf("resize dependency is incorrect: %#v", resize)
	}
	reviewDependencies := anyStringSlice(review["depends_on"])
	if len(reviewDependencies) != 1 || reviewDependencies[0] != "CANVAS-RESIZE" {
		t.Fatalf("review must depend on terminal step: %#v", review)
	}
}

func TestCanvasRecipeGraphRejectsCycleTypeMismatchAndMissingInput(t *testing.T) {
	root := t.TempDir()
	item := multiNodeRecipeCreative()
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	document := item.AtelierCanvasV2
	cycle := canvasExecutionCycle(map[string]map[string]any{
		"a": {"id": "a"}, "b": {"id": "b"},
	}, []map[string]any{
		{"source_node_id": "a", "target_node_id": "b"},
		{"source_node_id": "b", "target_node_id": "a"},
	})
	if len(cycle) == 0 {
		t.Fatal("cycle detection returned no cycle")
	}
	nodes := map[string]map[string]any{}
	for _, node := range asMapSlice(document["nodes"]) {
		nodes[asString(node["id"])] = node
	}
	mismatchEdge := map[string]any{"id": "bad-type", "source_node_id": "generate", "source_port_id": "out", "target_node_id": "resize", "target_port_id": "in", "data_type": "text"}
	generationNode := nodes["generate"]
	generationNode["ports"] = []any{map[string]any{"id": "out", "direction": "output", "data_type": "text"}}
	if blocker := validateCanvasRecipeEdge(mismatchEdge, nodes); blocker == nil || asString(blocker["code"]) != "CANVAS_RECIPE_TYPE_MISMATCH" {
		t.Fatalf("type mismatch was not rejected: %#v", blocker)
	}
	missingNode := map[string]any{"id": "missing", "ports": []any{map[string]any{"id": "in", "direction": "input", "data_type": "image", "required": true}}}
	if missing := canvasRecipeMissingRequiredInputs(missingNode, nil, map[string]any{}, map[string]any{}); len(missing) != 1 || missing[0] != "in" {
		t.Fatalf("missing input was not detected: %#v", missing)
	}
}

func findCanvasRecipeStep(steps []map[string]any, id string) map[string]any {
	for _, step := range steps {
		if asString(step["id"]) == id {
			return step
		}
	}
	return nil
}

func TestCanvasRecipeCompileFailsClosedForCycleAndTypeMismatch(t *testing.T) {
	root := t.TempDir()
	item := multiNodeRecipeCreative()
	item.AtelierCanvasV2 = deepCloneAnyMap(item.AtelierCanvasV2)
	for _, node := range asMapSlice(item.AtelierCanvasV2["nodes"]) {
		if asString(node["id"]) == "generate" {
			node["ports"] = []any{map[string]any{"id": "out", "direction": "output", "data_type": "text"}}
		}
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasRecipeCompileCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID,
		SelectedNodeIDs: []string{"generate", "artifact-mid", "resize", "final-result"},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || !canvasRecipeBlockersContain(payload["blockers"], "CANVAS_RECIPE_TYPE_MISMATCH") {
		t.Fatalf("type mismatch must block compile: %#v", payload)
	}

	cycleItem := multiNodeRecipeCreative()
	cycleItem.ID = "creative-recipe-cycle"
	cycleItem.AtelierCanvasV2 = deepCloneAnyMap(cycleItem.AtelierCanvasV2)
	cycleItem.AtelierCanvasV2["edges"] = append(asMapSlice(cycleItem.AtelierCanvasV2["edges"]), map[string]any{
		"id": "edge-cycle", "source_node_id": "resize", "source_port_id": "out", "target_node_id": "generate", "target_port_id": "prompt", "data_type": "image", "relation": "derivation",
	})
	if err := writeCreative(root, &cycleItem); err != nil {
		t.Fatal(err)
	}
	cycleResult, rpcErr := canvasRecipeCompileCapability(requestInput{
		WorkspaceRoot: root, CreativeID: cycleItem.ID,
		SelectedNodeIDs: []string{"generate", "artifact-mid", "resize", "final-result"},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	cyclePayload := cycleResult.(map[string]any)
	if cyclePayload["state"] != "blocked" || !canvasRecipeBlockersContain(cyclePayload["blockers"], "CANVAS_RECIPE_CYCLE") {
		t.Fatalf("cycle must block compile: %#v", cyclePayload)
	}
}

func canvasRecipeBlockersContain(value any, code string) bool {
	for _, item := range asMapSlice(value) {
		if asString(item["code"]) == code {
			return true
		}
	}
	return false
}

func TestCanvasRecipeTemplateIdentityStableAcrossCreativeRevisions(t *testing.T) {
	root := t.TempDir()
	item := multiNodeRecipeCreative()
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	selected := []string{"fixed-style", "generate", "artifact-mid", "resize", "final-result"}
	first, rpcErr := canvasRecipeCompileCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, SelectedNodeIDs: selected})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(first)["state"]) != "candidate_ready" {
		t.Fatalf("first compile was blocked: %#v", first)
	}
	firstCandidate := asMap(asMap(first)["candidate"])
	item.Revision++
	item.AtelierCanvasV2["revision"] = item.Revision
	item.AtelierCanvasV2["creative_ref"].(map[string]any)["revision"] = item.Revision
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	second, rpcErr := canvasRecipeCompileCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, SelectedNodeIDs: selected})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	secondCandidate := asMap(asMap(second)["candidate"])
	if asString(firstCandidate["workflow_id"]) == "" || asString(firstCandidate["workflow_id"]) != asString(secondCandidate["workflow_id"]) || asString(firstCandidate["version"]) != asString(secondCandidate["version"]) || asString(firstCandidate["sha256"]) != asString(secondCandidate["sha256"]) {
		t.Fatalf("template identity must not depend on creative revision: first=%#v second=%#v", firstCandidate, secondCandidate)
	}
}
