package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const canvasRecipeSchema = "himind.video.canvas-recipe.v1"

// canvasRecipeCompileCapability turns a selected V2 production chain into an
// application-owned CanvasRecipe and a workflow_package.v1 candidate. The
// Agent remains the workflow runtime; this plugin only translates app-owned
// graph semantics into its generic package contract.
func canvasRecipeCompileCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	document := item.AtelierCanvasV2
	if document == nil {
		document = defaultCanvasV2(item)
	}
	selected := compileSelectedNodes(document, in.SelectedNodeIDs)
	if len(selected) == 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANVAS_RECIPE_EMPTY_SELECTION", "selected_node_ids", "没有可编译的画布节点", "先在画布中选择至少一个生产节点")}}, nil
	}
	selectedIDs := make([]string, 0, len(selected))
	for _, node := range selected {
		if id := strings.TrimSpace(asString(node["id"])); id != "" {
			selectedIDs = append(selectedIDs, id)
		}
	}
	sort.Strings(selectedIDs)
	selectedSet := map[string]bool{}
	for _, id := range selectedIDs {
		selectedSet[id] = true
	}
	selectedEdges := make([]map[string]any, 0)
	for _, edge := range asMapSlice(document["edges"]) {
		if selectedSet[asString(edge["source_node_id"])] && selectedSet[asString(edge["target_node_id"])] {
			selectedEdges = append(selectedEdges, edge)
		}
	}
	recipeHash := shortHash(fmt.Sprintf("%s|%d|%s", item.ID, numberValue(document["revision"]), strings.Join(selectedIDs, ",")))
	recipeID := "recipe-" + recipeHash
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "画布生产链 · " + item.Title
	}
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	projectID := strings.TrimSpace(asString(asMap(item.Links)["project_id"]))
	if projectID == "" {
		projectID = item.ID
	}
	operation, sourcePath, resultPath, aspect, crop := compileRecipeOperation(document, selected)
	runInput := map[string]any{
		"workspace_root":    root,
		"project_id":        projectID,
		"creative_id":       item.ID,
		"creative_revision": item.Revision,
		"creative": map[string]any{
			"creative_id": item.ID, "revision": item.Revision, "project_id": projectID,
		},
	}
	if sourcePath != "" {
		runInput["source_path"] = sourcePath
	}
	if resultPath == "" {
		resultPath = filepath.ToSlash(filepath.Join(metadataDir, "canvas-recipes", recipeID, "result.png"))
	}
	runInput["output_path"] = resultPath
	runInput["artifact_id"] = "artifact-recipe-" + recipeHash
	if aspect != "" {
		runInput["aspect"] = aspect
	}
	if crop != nil {
		runInput["crop"] = crop
	}

	graph := buildCanvasRecipeGraph(document, in.SelectedNodeIDs, runInput, canvasRecipeLegacyContext{
		Operation: operation, SourcePath: sourcePath, ResultPath: resultPath, Aspect: aspect, Crop: crop,
	})
	if len(graph.Blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": graph.Blockers, "graph": graph}, nil
	}
	runInput = graph.RunInput
	workflowSteps := graph.WorkflowSteps
	recipeSteps := graph.Steps
	reviewDepends := append([]string{}, graph.TerminalStepIDs...)
	workflowSteps = append(workflowSteps, map[string]any{
		"id": "REVIEW-RESULT", "title": "审核画布结果", "kind": "loop",
		"execution_mode": "sync", "risk_level": "review", "approval_required": false,
		"depends_on": stringAnySlice(reviewDepends),
		"loop": map[string]any{
			"max_iterations": 2, "pause_for_feedback": true,
			"exit_when": map[string]any{"operator": "gte", "path": "loops.REVIEW-RESULT.iteration", "value": 2},
			"steps": []any{map[string]any{
				"id": "REVIEW-BODY", "title": "读取当前画布结果", "kind": "capability",
				"capability_id": "media.workbench.creative.get", "execution_mode": "sync",
				"risk_level": "read_only", "approval_required": false,
				"input": map[string]any{"workspace_root": "input.workspace_root", "creative_id": "input.creative_id"},
			}},
		},
	})
	recipeSteps = append(recipeSteps, map[string]any{
		"id": "REVIEW-RESULT", "title": "审核画布结果", "kind": "loop",
		"execution_mode": "sync", "risk_level": "review", "approval_required": false,
		"depends_on": reviewDepends,
	})
	templateDependencies := make([]map[string]any, 0, len(graph.Dependencies))
	for _, dependency := range graph.Dependencies {
		templateDependencies = append(templateDependencies, map[string]any{
			"source_node_id": dependency["source_node_id"], "source_port_id": dependency["source_port_id"],
			"target_node_id": dependency["target_node_id"], "target_port_id": dependency["target_port_id"],
			"data_type": dependency["data_type"], "relation": dependency["relation"],
		})
	}
	templatePayload, _ := json.Marshal(map[string]any{
		"compiler": "canvas-recipe-template.v2", "nodes": selectedIDs,
		"steps": graph.Steps, "input_slots": graph.InputSlots, "fixed_content": graph.FixedContent,
		"outputs": graph.Outputs, "dependencies": templateDependencies, "capabilities": graph.Capabilities,
	})
	packageHash := shortHash("canvas-recipe-template.v2|" + string(templatePayload))
	packageID := "com.himind.media.canvas." + packageHash
	packageVersion := "0.1.0"
	capabilities := uniqueStrings(append(append([]string{}, graph.Capabilities...), "media.workbench.creative.get"))
	workflowPackage := map[string]any{
		"schema_version": "workflow_package.v1",
		"id":             packageID, "version": packageVersion, "name": name,
		"description":       "由画布生产链编译的可复用工作流；输入、固定内容和输出由应用层 CanvasRecipe 固定。",
		"min_agent_version": "0.3.40", "execution_policy": "strict",
		"capabilities": capabilities, "steps": workflowSteps,
		"artifacts": graph.Artifacts, "ui": map[string]any{"mode": "standard"},
	}
	workflowDir := filepath.Join(root, metadataDir, "canvas-recipes", recipeID, "package")
	if err := os.MkdirAll(workflowDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	workflowJSON, err := json.MarshalIndent(workflowPackage, "", "  ")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	workflowJSON = append(workflowJSON, '\n')
	if err := os.WriteFile(filepath.Join(workflowDir, "workflow.json"), workflowJSON, 0644); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	archiveRel := filepath.ToSlash(filepath.Join(metadataDir, "canvas-recipes", recipeID, packageHash+".hmwf"))
	archiveAbs := filepath.Join(root, filepath.FromSlash(archiveRel))
	if err := writeWorkflowArchive(archiveAbs, workflowJSON); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	archiveData, err := os.ReadFile(archiveAbs)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	archiveHash := sha256.Sum256(archiveData)
	archiveSHA := hex.EncodeToString(archiveHash[:])
	recipe := map[string]any{
		"schema": canvasRecipeSchema, "recipe_id": recipeID, "name": name,
		"description": "从画布选择编译的可复用生产配方；业务节点仍由应用层解释。",
		"source": map[string]any{
			"creative_id": item.ID, "creative_revision": item.Revision,
			"canvas_revision": numberValue(document["revision"]), "project_id": projectID,
		},
		"selection":     map[string]any{"node_ids": selectedIDs, "edge_ids": selectedEdgeIDs(selectedEdges)},
		"input_slots":   graph.InputSlots,
		"fixed_content": graph.FixedContent,
		"dependencies":  graph.Dependencies,
		"steps":         recipeSteps,
		"outputs":       graph.Outputs,
		"artifacts":     graph.Outputs,
		"validation": map[string]any{
			"state": "passed", "node_count": len(selected), "edge_count": len(selectedEdges),
			"step_count": len(graph.Steps), "input_slot_count": len(graph.InputSlots), "output_count": len(graph.Outputs),
			"cycle_free": true, "types_checked": true,
		},
		"workflow": map[string]any{
			"id": packageID, "version": packageVersion, "min_agent_version": "0.3.40",
			"archive_path": archiveRel, "sha256": archiveSHA,
		},
		"run_input": runInput,
	}
	recipePath := filepath.Join(root, metadataDir, "canvas-recipes", recipeID, "recipe.json")
	if err := writeJSON(recipePath, recipe); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "candidate_ready", "recipe": recipe, "workflow_package": workflowPackage,
		"candidate": map[string]any{
			"path": archiveRel, "sha256": archiveSHA, "workflow_id": packageID, "version": packageVersion,
			"step_count": len(graph.Steps), "input_slot_count": len(graph.InputSlots), "output_count": len(graph.Outputs),
		},
		"run_input": runInput,
		"next":      []string{"安装 Candidate 后调用 Agent workflow preflight", "预检通过后启动实例并审核结果"},
	}, nil
}

func compileSelectedNodes(document map[string]any, requested []string) []map[string]any {
	nodes := asMapSlice(document["nodes"])
	if len(requested) == 0 {
		return nodes
	}
	wanted := map[string]bool{}
	for _, id := range requested {
		wanted[strings.TrimSpace(id)] = true
	}
	out := make([]map[string]any, 0, len(requested))
	for _, node := range nodes {
		if wanted[asString(node["id"])] {
			out = append(out, node)
		}
	}
	return out
}

func selectedEdgeIDs(edges []map[string]any) []string {
	out := make([]string, 0, len(edges))
	for _, edge := range edges {
		if id := asString(edge["id"]); id != "" {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func compileRecipeOperation(document map[string]any, selected []map[string]any) (string, string, string, string, map[string]any) {
	var operation string
	var aspect string
	var crop map[string]any
	var sourcePath, resultPath string
	for _, node := range selected {
		meta := asMap(node["metadata"])
		kind := asString(node["kind"])
		if operation == "" && kind == "operation" {
			candidate := asString(meta["capability_id"])
			if strings.HasPrefix(candidate, "media.workbench.") {
				operation = candidate
				aspect = asString(meta["aspect"])
				if value := asMap(meta["crop"]); validNormalizedCrop(value) {
					crop = value
				}
			}
		}
		if kind == "artifact" {
			ref := asMap(node["artifact_ref"])
			uri := asString(ref["uri"])
			if uri == "" {
				continue
			}
			role := asString(meta["role"])
			if role == "generated-artifact" && sourcePath == "" {
				sourcePath = uri
			} else if role == "shot-result" && resultPath == "" {
				resultPath = uri
			}
		}
	}
	if aspect == "" {
		aspect = asString(asMap(document["metadata"])["aspect"])
	}
	if crop == nil {
		if value := asMap(asMap(document["metadata"])["crop"]); validNormalizedCrop(value) {
			crop = value
		}
	}
	return operation, sourcePath, resultPath, aspect, crop
}

func writeWorkflowArchive(path string, workflowJSON []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	header := &zip.FileHeader{Name: "workflow.json", Method: zip.Deflate}
	header.Modified = time.Unix(0, 0).UTC()
	writer, err := archive.CreateHeader(header)
	if err != nil {
		return err
	}
	if _, err := writer.Write(workflowJSON); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

func shortHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:6])
}

func stringAnySlice(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func validNormalizedCrop(value map[string]any) bool {
	if len(value) == 0 {
		return false
	}
	numbers := map[string]float64{}
	for _, key := range []string{"x", "y", "width", "height"} {
		number, ok := normalizedCropNumber(value[key])
		if !ok || number < 0 || number > 1 {
			return false
		}
		numbers[key] = number
	}
	return numbers["width"] > 0 && numbers["height"] > 0 &&
		numbers["x"]+numbers["width"] <= 1.000001 && numbers["y"]+numbers["height"] <= 1.000001
}

func normalizedCropNumber(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}
