package main

import (
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func canvasV2AutoLayoutCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before laying out canvas v2")
	}
	document := item.AtelierCanvasV2
	if document == nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANVAS_LAYOUT_DOCUMENT_MISSING", "document", "创作稿还没有 V2 画布", "先保存生产链")}}, nil
	}
	nodes := asMapSlice(document["nodes"])
	if len(nodes) == 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANVAS_LAYOUT_EMPTY", "nodes", "画布没有节点", "先添加生产节点")}}, nil
	}
	columnCounts := map[int]int{}
	for _, node := range nodes {
		column := canvasLayoutColumn(node)
		row := columnCounts[column]
		columnCounts[column] = row + 1
		node["x"] = column * 380
		node["y"] = row * 220
	}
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
	return map[string]any{"state": "laid_out", "creative": item, "document": item.AtelierCanvasV2, "node_count": len(nodes)}, nil
}

func canvasLayoutColumn(node map[string]any) int {
	kind := strings.TrimSpace(asString(node["kind"]))
	role := strings.TrimSpace(asString(asMap(node["metadata"])["role"]))
	switch kind {
	case "domain_ref", "annotation":
		return 0
	case "generator":
		return 1
	case "artifact":
		if role == "generated-artifact" {
			return 2
		}
		return 4
	case "operation":
		return 3
	case "workflow":
		return 3
	default:
		return 2
	}
}
