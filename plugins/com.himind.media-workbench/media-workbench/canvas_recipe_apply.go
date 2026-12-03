package main

import (
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// canvasRecipeApplyCapability is the application-side instance backfill point.
// The Agent owns the run and its events; the application decides which canvas
// node represents the run output and how that reference becomes business data.
func canvasRecipeApplyCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before applying workflow result")
	}
	runID := firstNonEmpty(strings.TrimSpace(in.RunID), strings.TrimSpace(in.WorkflowRunID))
	if runID == "" {
		return nil, himindjsonrpc.InvalidParams("run_id is required")
	}
	artifact := asMap(in.RunOutput["artifact"])
	if len(artifact) == 0 {
		artifact = asMap(asMap(in.RunOutput["output"])["artifact"])
	}
	artifactID := strings.TrimSpace(asString(artifact["artifact_id"]))
	artifactPath := strings.TrimSpace(asString(artifact["path"]))
	artifactSHA := strings.TrimSpace(asString(artifact["sha256"]))
	if artifactID == "" || artifactPath == "" || artifactSHA == "" {
		return nil, himindjsonrpc.InvalidParams("run_output.artifact must include artifact_id, path and sha256")
	}
	artifactAbs := artifactPath
	if !filepath.IsAbs(artifactAbs) {
		artifactAbs, err = workspaceFile(root, artifactAbs)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	artifactRel, err := filepath.Rel(root, artifactAbs)
	if err != nil || strings.HasPrefix(artifactRel, "..") || filepath.IsAbs(artifactRel) {
		return nil, himindjsonrpc.InvalidParams("run artifact must stay inside workspace_root")
	}
	artifactRel = filepath.ToSlash(artifactRel)
	document := item.AtelierCanvasV2
	if document == nil {
		document = defaultCanvasV2(item)
	}
	nodes := asMapSlice(document["nodes"])
	targetIndex := -1
	for index, node := range nodes {
		meta := asMap(node["metadata"])
		if asString(meta["role"]) == "shot-result" || (targetIndex < 0 && asString(node["id"]) == "result-artifact") {
			targetIndex = index
			break
		}
	}
	if targetIndex < 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANVAS_RECIPE_RESULT_NODE_MISSING", "document.nodes", "画布没有可回填的结果节点", "先运行一次单镜生产链并保存 V2 画布")}}, nil
	}
	node := nodes[targetIndex]
	node["artifact_ref"] = map[string]any{
		"artifact_id": artifactID,
		"uri":         artifactRel,
		"sha256":      artifactSHA,
		"mime_type":   firstNonEmpty(asString(artifact["kind"]), "image/png"),
	}
	metadata := asMap(node["metadata"])
	metadata["run_id"] = runID
	metadata["workflow_step_id"] = "RUN-CANVAS"
	metadata["applied_at"] = now()
	node["metadata"] = metadata
	canvasRevision := numberValue(document["revision"])
	if canvasRevision < 0 {
		canvasRevision = 0
	}
	documentMetadata := asMap(document["metadata"])
	documentMetadata["applied_run_id"] = runID
	documentMetadata["previous_canvas_revision"] = canvasRevision
	document["metadata"] = documentMetadata
	// Keep the lineage and other document metadata, but record the latest run
	// on the result node. The next save owns the canonical revision number.
	nodes[targetIndex] = node
	document["nodes"] = anyMapSlice(nodes)
	item.Revision++
	document["revision"] = item.Revision
	if ref := asMap(document["creative_ref"]); len(ref) > 0 {
		ref["revision"] = item.Revision
		document["creative_ref"] = ref
	}
	item.AtelierCanvasV2 = document
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "applied", "creative": item, "document": item.AtelierCanvasV2,
		"artifact": artifact, "run_id": runID,
		"next": "画布结果节点已回填；需要整图发布时走来源/许可/质量门禁",
	}, nil
}
