package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const canvasV2MigrationMode = "v1-to-v2-idempotent"

// canvasV2MigrateV1Capability upgrades the legacy projection canvas into the
// canonical V2 document without deleting the V1 snapshot. The operation is
// deliberately explicit and idempotent so old workspaces can be opened by the
// new UI without a destructive background migration.
func canvasV2MigrateV1Capability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if strings.TrimSpace(in.ExpectedUpdatedAt) != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before migrating canvas v1 to v2")
	}

	if item.AtelierCanvasV2 != nil && len(item.AtelierCanvasV2) > 0 {
		existing, err := canvasDocumentFromMap(item.AtelierCanvasV2)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("existing canvas v2 cannot be parsed; refusing migration: %v", err))
		}
		if err := existing.Validate(); err != nil {
			return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("existing canvas v2 is invalid; refusing migration: %v", err))
		}
		if !canvasV2DocumentIsEmpty(item.AtelierCanvasV2) || len(asMapSlice(asMap(item.AtelierCanvas)["nodes"])) == 0 {
			return map[string]any{
				"state": "already_migrated", "creative": item, "document": item.AtelierCanvasV2,
				"revision": item.Revision, "migration_mode": canvasV2MigrationMode,
			}, nil
		}
	}

	document, warnings, err := canvasV2DocumentFromV1(item)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("canvas v1 cannot be migrated: %v", err))
	}
	item.Revision++
	document.Revision = item.Revision
	if document.CreativeRef != nil {
		document.CreativeRef.Revision = item.Revision
	}
	if err := document.Validate(); err != nil {
		return nil, himindjsonrpc.InternalError("migrated canvas v2 is invalid; V1 data was left unchanged: " + err.Error())
	}
	stored, err := canvasV2DocumentAsMap(document)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.AtelierCanvasV2 = stored
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "migrated", "creative": item, "document": item.AtelierCanvasV2,
		"revision": item.Revision, "migrated_nodes": len(document.Nodes), "migrated_edges": len(document.Edges),
		"skipped_edges": len(warnings), "warnings": warnings, "migration_mode": canvasV2MigrationMode,
	}, nil
}

func canvasV2DocumentFromV1(item creativePackage) (canvascontract.Document, []string, error) {
	legacy := asMap(item.AtelierCanvas)
	legacyViewport := asMap(legacy["viewport"])
	viewport := canvascontract.Viewport{
		X:    numberFloat(legacyViewport["x"]),
		Y:    numberFloat(legacyViewport["y"]),
		Zoom: numberFloat(legacyViewport["zoom"]),
	}
	if viewport.Zoom < 0.06 || viewport.Zoom > 3 {
		viewport.Zoom = 1
	}

	nodes := make([]canvascontract.Node, 0, len(asMapSlice(legacy["nodes"])))
	nodeIDs := map[string]bool{}
	hasStoryBeat := false
	for index, raw := range asMapSlice(legacy["nodes"]) {
		id := strings.TrimSpace(asString(raw["id"]))
		if id == "" {
			return canvascontract.Document{}, nil, fmt.Errorf("nodes[%d].id is empty", index)
		}
		if nodeIDs[id] {
			return canvascontract.Document{}, nil, fmt.Errorf("nodes[%d].id is duplicated: %s", index, id)
		}
		nodeIDs[id] = true

		refType := strings.TrimSpace(asString(raw["ref_type"]))
		refID := strings.TrimSpace(asString(raw["ref_id"]))
		if refType == "" {
			return canvascontract.Document{}, nil, fmt.Errorf("node %s has no ref_type", id)
		}
		if refID == "" {
			return canvascontract.Document{}, nil, fmt.Errorf("node %s has no ref_id", id)
		}
		kind, definitionID := canvasV2KindForV1Ref(refType)
		if refType == "script_beat" {
			hasStoryBeat = true
		}

		metadata := map[string]any{}
		for key, value := range asMap(raw["metadata"]) {
			metadata[key] = value
		}
		metadata["node_definition_id"] = definitionID
		metadata["migrated_from_v1"] = true
		title := strings.TrimSpace(asString(metadata["title"]))
		if title == "" {
			title = refID
		}
		width := numberFloat(raw["width"])
		height := numberFloat(raw["height"])
		if width < 120 {
			width = 280
		}
		if height < 80 {
			height = 170
		}
		node := canvascontract.Node{
			ID: id, Kind: kind, Title: title,
			X: numberFloat(raw["x"]), Y: numberFloat(raw["y"]), Width: width, Height: height,
			Ports: []canvascontract.Port{
				{ID: "in", Direction: "input", DataType: "any"},
				{ID: "out", Direction: "output", DataType: "any"},
			},
			Metadata: metadata,
		}
		if kind == "domain_ref" {
			node.DomainRef = &canvascontract.DomainRef{Type: refType, ID: refID}
		}
		nodes = append(nodes, node)
	}

	edges := make([]canvascontract.Edge, 0, len(asMapSlice(legacy["edges"])))
	edgeIDs := map[string]bool{}
	warnings := make([]string, 0)
	for index, raw := range asMapSlice(legacy["edges"]) {
		sourceID := strings.TrimSpace(asString(raw["source_node_id"]))
		targetID := strings.TrimSpace(asString(raw["target_node_id"]))
		if sourceID == "" || targetID == "" || sourceID == targetID || !nodeIDs[sourceID] || !nodeIDs[targetID] {
			warnings = append(warnings, fmt.Sprintf("edges[%d] skipped: invalid endpoints", index))
			continue
		}
		id := strings.TrimSpace(asString(raw["id"]))
		if id == "" {
			id = fmt.Sprintf("migrated-edge-%d-%s-%s", index, sourceID, targetID)
		}
		baseID := id
		for suffix := 2; edgeIDs[id]; suffix++ {
			id = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		edgeIDs[id] = true
		relation := strings.TrimSpace(asString(raw["relation"]))
		if relation == "" {
			relation = "related"
		}
		metadata := map[string]any{}
		for key, value := range asMap(raw["metadata"]) {
			metadata[key] = value
		}
		metadata["migrated_from_v1"] = true
		edges = append(edges, canvascontract.Edge{
			ID: id, SourceNodeID: sourceID, SourcePortID: "out",
			TargetNodeID: targetID, TargetPortID: "in", DataType: "any",
			Relation: relation, Metadata: metadata,
		})
	}

	views := []canvascontract.View{{
		ID: "free", Kind: "free", Label: "自由画布", Viewport: viewport,
	}}
	if hasStoryBeat {
		views = append(views, canvascontract.View{ID: "story", Kind: "story", Label: "叙事主线", Viewport: viewport})
	}
	document := canvascontract.Document{
		Schema:      canvascontract.DocumentSchema,
		Revision:    item.Revision,
		CreativeRef: &canvascontract.CreativeRef{CreativeID: item.ID, Revision: maxInt(item.Revision, 1)},
		Views:       views,
		DefaultView: "free",
		Nodes:       nodes,
		Edges:       edges,
		Metadata: map[string]any{
			"migration": map[string]any{
				"mode":               canvasV2MigrationMode,
				"from_schema":        strings.TrimSpace(asString(legacy["schema"])),
				"from_revision":      item.Revision,
				"migrated_at":        now(),
				"skipped_edge_count": len(warnings),
				"warnings":           warnings,
			},
		},
	}
	return document, warnings, nil
}

func canvasV2KindForV1Ref(refType string) (kind, definitionID string) {
	switch refType {
	case "note", "frame":
		return "annotation", refType
	default:
		return "domain_ref", refType
	}
}

func canvasV2DocumentAsMap(document canvascontract.Document) (map[string]any, error) {
	raw, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	value := map[string]any{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return value, nil
}
