package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func canvasV2GetCapability(in requestInput) (any, *himindjsonrpc.Error) {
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
	return map[string]any{"state": "ready", "creative_id": item.ID, "creative_revision": item.Revision, "document": document}, nil
}

func canvasV2SaveCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before saving canvas v2")
	}
	if in.Document == nil {
		return nil, himindjsonrpc.InvalidParams("document is required")
	}
	raw, err := json.Marshal(in.Document)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("document is invalid")
	}
	var document canvascontract.Document
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("document schema mismatch: %v", err))
	}
	if err := document.Validate(); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item.Revision++
	document.Revision = item.Revision
	if document.CreativeRef != nil {
		document.CreativeRef.Revision = item.Revision
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	stored := map[string]any{}
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.AtelierCanvasV2 = stored
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "ready", "creative": item, "document": item.AtelierCanvasV2, "revision": item.Revision}, nil
}

func defaultCanvasV2(item creativePackage) map[string]any {
	document := canvascontract.Document{
		Schema: canvascontract.DocumentSchema, Revision: item.Revision,
		CreativeRef: &canvascontract.CreativeRef{CreativeID: item.ID, Revision: maxInt(item.Revision, 1)},
		DefaultView: "free",
		Views:       []canvascontract.View{{ID: "free", Kind: "free", Label: "自由画布", Viewport: canvascontract.Viewport{X: 0, Y: 0, Zoom: 1}}},
		Nodes:       []canvascontract.Node{}, Edges: []canvascontract.Edge{},
	}
	raw, _ := json.Marshal(document)
	var value map[string]any
	_ = json.Unmarshal(raw, &value)
	return value
}

func canvasV2DocumentIsEmpty(document map[string]any) bool {
	return len(asMapSlice(document["nodes"])) == 0 && len(asMapSlice(document["edges"])) == 0
}

func canvasV2NodeID(prefix, value string) string {
	clean := strings.TrimSpace(value)
	if clean == "" {
		return prefix
	}
	return prefix + "-" + strings.NewReplacer(" ", "-", "/", "-", "\\", "-", ":", "-").Replace(clean)
}
