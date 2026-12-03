package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const canvasProductionGroupGap = 260.0

// canvasV2MergeShotChainCapability keeps one V2 document per creative while
// allowing each shot to own an independent production chain. The incoming
// document is a normal single-shot Canvas V2; the host assigns stable,
// collision-free IDs and preserves every other shot already on the canvas.
func canvasV2MergeShotChainCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before merging canvas v2")
	}
	if in.Document == nil {
		return nil, himindjsonrpc.InvalidParams("document is required")
	}
	shotID := strings.TrimSpace(in.ShotID)
	if shotID == "" {
		shotID = strings.TrimSpace(asString(asMap(in.Document["metadata"])["shot_id"]))
	}
	if shotID == "" {
		for _, node := range asMapSlice(in.Document["nodes"]) {
			ref := asMap(node["domain_ref"])
			if strings.TrimSpace(asString(ref["type"])) == "shot" && strings.TrimSpace(asString(ref["id"])) != "" {
				shotID = strings.TrimSpace(asString(ref["id"]))
				break
			}
		}
	}
	if shotID == "" {
		return nil, himindjsonrpc.InvalidParams("shot_id is required")
	}
	existing := item.AtelierCanvasV2
	if existing == nil {
		existing = defaultCanvasV2(item)
	}
	nextRevision := item.Revision + 1
	merged, mergeErr := mergeCanvasShotChain(existing, in.Document, shotID, item.ID, nextRevision)
	if mergeErr != nil {
		return nil, himindjsonrpc.InvalidParams(mergeErr.Error())
	}
	item.Revision = nextRevision
	item.AtelierCanvasV2 = merged
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	metadata := asMap(item.AtelierCanvasV2["metadata"])
	groups := asMapSlice(metadata["production_groups"])
	return map[string]any{
		"state": "merged", "shot_id": shotID, "creative": item,
		"document": item.AtelierCanvasV2, "revision": item.Revision,
		"node_count": len(asMapSlice(item.AtelierCanvasV2["nodes"])),
		"edge_count": len(asMapSlice(item.AtelierCanvasV2["edges"])),
		"shot_count": len(groups),
	}, nil
}

func mergeCanvasShotChain(existing, incoming map[string]any, shotID, creativeID string, nextRevision int) (map[string]any, error) {
	base, err := canvasDocumentFromMap(existing)
	if err != nil {
		return nil, fmt.Errorf("existing canvas is invalid: %w", err)
	}
	chain, err := canvasDocumentFromMap(incoming)
	if err != nil {
		return nil, fmt.Errorf("shot chain is invalid: %w", err)
	}
	if err := base.Validate(); err != nil {
		return nil, fmt.Errorf("existing canvas is invalid: %w", err)
	}
	if err := chain.Validate(); err != nil {
		return nil, fmt.Errorf("shot chain is invalid: %w", err)
	}
	if len(chain.Nodes) == 0 {
		return nil, fmt.Errorf("shot chain has no nodes")
	}

	legacyShotID := strings.TrimSpace(asString(base.Metadata["shot_id"]))
	removedNodeIDs := map[string]bool{}
	nodes := make([]canvascontract.Node, 0, len(base.Nodes)+len(chain.Nodes))
	for _, node := range base.Nodes {
		nodeShotID := canvasNodeShotID(node, legacyShotID)
		if nodeShotID == shotID {
			removedNodeIDs[node.ID] = true
			continue
		}
		if nodeShotID != "" {
			if node.Metadata == nil {
				node.Metadata = map[string]any{}
			}
			node.Metadata["shot_id"] = nodeShotID
			node.Metadata["production_group_id"] = canvasProductionGroupID(nodeShotID)
		}
		nodes = append(nodes, node)
	}
	nodeShotIDs := map[string]string{}
	for _, node := range nodes {
		nodeShotIDs[node.ID] = canvasNodeShotID(node, legacyShotID)
	}
	edges := make([]canvascontract.Edge, 0, len(base.Edges)+len(chain.Edges))
	for _, edge := range base.Edges {
		if removedNodeIDs[edge.SourceNodeID] || removedNodeIDs[edge.TargetNodeID] {
			continue
		}
		edgeShotID := strings.TrimSpace(asString(asMap(edge.Metadata)["shot_id"]))
		if edgeShotID == "" {
			edgeShotID = nodeShotIDs[edge.SourceNodeID]
		}
		if edgeShotID != "" && nodeShotIDs[edge.TargetNodeID] == edgeShotID {
			if edge.Metadata == nil {
				edge.Metadata = map[string]any{}
			}
			edge.Metadata["shot_id"] = edgeShotID
			edge.Metadata["production_group_id"] = canvasProductionGroupID(edgeShotID)
		}
		edges = append(edges, edge)
	}

	existingGroups := canvasProductionGroups(nodes, edges)
	offsetY := float64(len(existingGroups)) * canvasProductionGroupGap
	usedNodeIDs := map[string]bool{}
	for _, node := range nodes {
		usedNodeIDs[node.ID] = true
	}
	nodeIDMap := map[string]string{}
	for _, node := range chain.Nodes {
		nextID := uniqueCanvasID(shotID, node.ID, usedNodeIDs)
		nodeIDMap[node.ID] = nextID
		node.ID = nextID
		node.Y += offsetY
		if node.Metadata == nil {
			node.Metadata = map[string]any{}
		}
		node.Metadata["shot_id"] = shotID
		node.Metadata["production_group_id"] = canvasProductionGroupID(shotID)
		nodes = append(nodes, node)
	}
	usedEdgeIDs := map[string]bool{}
	for _, edge := range edges {
		usedEdgeIDs[edge.ID] = true
	}
	for _, edge := range chain.Edges {
		sourceID := nodeIDMap[edge.SourceNodeID]
		targetID := nodeIDMap[edge.TargetNodeID]
		if sourceID == "" || targetID == "" {
			continue
		}
		edge.SourceNodeID = sourceID
		edge.TargetNodeID = targetID
		edge.ID = uniqueCanvasID(shotID, edge.ID, usedEdgeIDs)
		if edge.Metadata == nil {
			edge.Metadata = map[string]any{}
		}
		edge.Metadata["shot_id"] = shotID
		edge.Metadata["production_group_id"] = canvasProductionGroupID(shotID)
		edges = append(edges, edge)
	}

	metadata := cloneStringMap(base.Metadata)
	groups := canvasProductionGroups(nodes, edges)
	metadata["production_groups"] = groups
	metadata["shot_ids"] = canvasProductionGroupIDs(groups)
	metadata["shot_count"] = len(groups)
	if len(groups) == 1 {
		group := groups[0]
		metadata["shot_id"] = asString(group["shot_id"])
		if aspect := strings.TrimSpace(asString(group["aspect"])); aspect != "" {
			metadata["aspect"] = aspect
		}
	} else {
		delete(metadata, "shot_id")
		delete(metadata, "aspect")
		delete(metadata, "lineage")
	}

	base.Schema = canvascontract.DocumentSchema
	base.Revision = nextRevision
	base.CreativeRef = &canvascontract.CreativeRef{CreativeID: creativeID, Revision: nextRevision}
	base.Views = mergeCanvasViews(base.Views, chain.Views)
	base.DefaultView = "production"
	base.Nodes = nodes
	base.Edges = edges
	base.Metadata = metadata
	if err := base.Validate(); err != nil {
		return nil, fmt.Errorf("merged canvas is invalid: %w", err)
	}
	raw, err := json.Marshal(base)
	if err != nil {
		return nil, err
	}
	merged := map[string]any{}
	if err := json.Unmarshal(raw, &merged); err != nil {
		return nil, err
	}
	return merged, nil
}

func canvasDocumentFromMap(value map[string]any) (canvascontract.Document, error) {
	var document canvascontract.Document
	raw, err := json.Marshal(value)
	if err != nil {
		return document, err
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return document, err
	}
	return document, nil
}

func canvasNodeShotID(node canvascontract.Node, legacyShotID string) string {
	if node.Metadata != nil {
		if value := strings.TrimSpace(asString(node.Metadata["shot_id"])); value != "" {
			return value
		}
	}
	if node.DomainRef != nil && strings.TrimSpace(node.DomainRef.Type) == "shot" {
		return strings.TrimSpace(node.DomainRef.ID)
	}
	return strings.TrimSpace(legacyShotID)
}

func canvasProductionGroupID(shotID string) string {
	return "shot:" + strings.TrimSpace(shotID)
}

func uniqueCanvasID(groupID, base string, used map[string]bool) string {
	candidate := strings.TrimSpace(base)
	if candidate == "" {
		candidate = "node"
	}
	if !used[candidate] {
		used[candidate] = true
		return candidate
	}
	prefixed := strings.TrimSpace(groupID) + ":" + candidate
	if !used[prefixed] {
		used[prefixed] = true
		return prefixed
	}
	for index := 2; ; index++ {
		next := fmt.Sprintf("%s:%s:%d", strings.TrimSpace(groupID), candidate, index)
		if !used[next] {
			used[next] = true
			return next
		}
	}
}

func canvasProductionGroups(nodes []canvascontract.Node, edges []canvascontract.Edge) []map[string]any {
	order := make([]string, 0)
	groups := map[string]map[string]any{}
	ensure := func(shotID string) map[string]any {
		shotID = strings.TrimSpace(shotID)
		if shotID == "" {
			return nil
		}
		group := groups[shotID]
		if group == nil {
			group = map[string]any{
				"shot_id": shotID, "group_id": canvasProductionGroupID(shotID),
				"node_ids": []string{}, "edge_ids": []string{},
			}
			groups[shotID] = group
			order = append(order, shotID)
		}
		return group
	}
	nodeShotIDs := map[string]string{}
	for _, node := range nodes {
		shotID := strings.TrimSpace(asString(asMap(node.Metadata)["shot_id"]))
		nodeShotIDs[node.ID] = shotID
		group := ensure(shotID)
		if group == nil {
			continue
		}
		group["node_ids"] = append(asStringSlice(group["node_ids"]), node.ID)
		if node.ArtifactRef != nil {
			role := strings.TrimSpace(asString(asMap(node.Metadata)["role"]))
			if role == "generated-artifact" {
				group["source_artifact_id"] = node.ArtifactRef.ArtifactID
			}
			if role == "shot-result" {
				group["result_artifact_id"] = node.ArtifactRef.ArtifactID
				group["result_sha256"] = node.ArtifactRef.SHA256
			}
		}
		if aspect := strings.TrimSpace(asString(asMap(node.Metadata)["aspect"])); aspect != "" {
			group["aspect"] = aspect
		}
	}
	for _, edge := range edges {
		shotID := strings.TrimSpace(asString(asMap(edge.Metadata)["shot_id"]))
		if shotID == "" {
			sourceShotID := nodeShotIDs[edge.SourceNodeID]
			if sourceShotID != "" && sourceShotID == nodeShotIDs[edge.TargetNodeID] {
				shotID = sourceShotID
			}
		}
		group := ensure(shotID)
		if group != nil {
			group["edge_ids"] = append(asStringSlice(group["edge_ids"]), edge.ID)
		}
	}
	result := make([]map[string]any, 0, len(order))
	for _, shotID := range order {
		result = append(result, groups[shotID])
	}
	return result
}

func canvasProductionGroupIDs(groups []map[string]any) []string {
	ids := make([]string, 0, len(groups))
	for _, group := range groups {
		if id := strings.TrimSpace(asString(group["shot_id"])); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func mergeCanvasViews(existing, incoming []canvascontract.View) []canvascontract.View {
	result := make([]canvascontract.View, 0, len(existing)+len(incoming))
	byID := map[string]bool{}
	for _, view := range existing {
		if !byID[view.ID] {
			result = append(result, view)
			byID[view.ID] = true
		}
	}
	for _, view := range incoming {
		if !byID[view.ID] {
			result = append(result, view)
			byID[view.ID] = true
		}
	}
	if !byID["production"] {
		result = append(result, canvascontract.View{
			ID: "production", Kind: "production", Label: "生产画布",
			Viewport: canvascontract.Viewport{X: 0, Y: 0, Zoom: 0.8},
		})
	}
	return result
}

func cloneStringMap(value map[string]any) map[string]any {
	result := map[string]any{}
	for key, item := range value {
		result[key] = item
	}
	return result
}
