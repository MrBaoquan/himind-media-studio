package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"himind-plugin/media-workbench/internal/canvascontract"
)

func canvasV2DocumentForProposal(item creativePackage) (canvascontract.Document, error) {
	if item.AtelierCanvasV2 != nil && len(item.AtelierCanvasV2) > 0 {
		document, err := canvasDocumentFromMap(item.AtelierCanvasV2)
		if err != nil {
			return canvascontract.Document{}, fmt.Errorf("canvas v2 parse failed: %w", err)
		}
		if err := document.Validate(); err != nil {
			return canvascontract.Document{}, fmt.Errorf("canvas v2 is invalid: %w", err)
		}
		return document, nil
	}
	document, _, err := canvasV2DocumentFromV1(item)
	if err != nil {
		return canvascontract.Document{}, err
	}
	if err := document.Validate(); err != nil {
		return canvascontract.Document{}, fmt.Errorf("migrated canvas v2 is invalid: %w", err)
	}
	return document, nil
}

func canonicalCanvasV2Digest(value map[string]any) string {
	raw, _ := json.Marshal(value)
	var normalized map[string]any
	_ = json.Unmarshal(raw, &normalized)
	normalized["revision"] = 0
	if ref := asMap(normalized["creative_ref"]); len(ref) > 0 {
		ref["revision"] = 0
		normalized["creative_ref"] = ref
	}
	raw, _ = json.Marshal(normalized)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func proposalCanvasV2Snapshot(item creativePackage) (string, int, map[string]any, error) {
	document, err := canvasV2DocumentForProposal(item)
	if err != nil {
		return "", 0, nil, err
	}
	value, err := canvasV2DocumentAsMap(document)
	if err != nil {
		return "", 0, nil, err
	}
	return canonicalCanvasV2Digest(value), document.Revision, value, nil
}

func canvasV2MutationsFromAtelierOperations(item creativePackage, document canvascontract.Document, operations []map[string]any) ([]canvascontract.Mutation, map[string]any, error) {
	mutations := make([]canvascontract.Mutation, 0, len(operations))
	counts := map[string]int{}
	changedNodes := make([]string, 0)
	changedEdges := make([]string, 0)
	summaries := make([]string, 0, len(operations))
	viewportChanged := false
	for index, operation := range operations {
		action := strings.TrimSpace(asString(operation["action"]))
		if action == "" {
			return nil, nil, fmt.Errorf("operation %d action is required", index+1)
		}
		counts[action]++
		mutationID := fmt.Sprintf("proposal-%02d-%s", index+1, strings.ReplaceAll(action, "_", "-"))
		switch action {
		case "add_node":
			rawNode := asMap(operation["node"])
			if len(rawNode) == 0 {
				return nil, nil, fmt.Errorf("operation %d add_node requires node", index+1)
			}
			node, err := canvasV2NodeFromOperation(rawNode)
			if err != nil {
				return nil, nil, fmt.Errorf("operation %d add_node: %w", index+1, err)
			}
			nodeMap, err := canvasV2NodeAsMap(node)
			if err != nil {
				return nil, nil, err
			}
			mutations = append(mutations, canvascontract.Mutation{ID: mutationID, Action: "node.create", Node: nodeMap})
			changedNodes = append(changedNodes, node.ID)
			nodeSummary := node.Title
			if nodeSummary == "" {
				nodeSummary = node.ID
			}
			if noteText := strings.TrimSpace(asString(asMap(node.Metadata)["text"])); noteText != "" {
				if utf8.RuneCountInString(noteText) > 120 {
					noteText = string([]rune(noteText)[:120]) + "…"
				}
				nodeSummary += "：“" + noteText + "”"
			}
			summaries = append(summaries, "新增画布节点："+nodeSummary)
		case "update_node":
			nodeID := strings.TrimSpace(asString(operation["node_id"]))
			if nodeID == "" {
				return nil, nil, fmt.Errorf("operation %d update_node requires node_id", index+1)
			}
			patch := map[string]any{}
			for _, key := range []string{"x", "y", "width", "height", "metadata"} {
				if value, ok := operation[key]; ok {
					patch[key] = value
				}
			}
			if collapsed, ok := operation["collapsed"]; ok {
				metadata := asMap(patch["metadata"])
				metadata["collapsed"] = collapsed
				patch["metadata"] = metadata
			}
			if pinned, ok := operation["pinned"]; ok {
				metadata := asMap(patch["metadata"])
				metadata["pinned"] = pinned
				patch["metadata"] = metadata
			}
			if len(patch) == 0 {
				return nil, nil, fmt.Errorf("operation %d update_node requires at least one field", index+1)
			}
			mutations = append(mutations, canvascontract.Mutation{ID: mutationID, Action: "node.update", NodeID: nodeID, Node: patch})
			changedNodes = append(changedNodes, nodeID)
			summaries = append(summaries, "更新画布节点："+nodeID)
		case "remove_node":
			nodeID := strings.TrimSpace(asString(operation["node_id"]))
			index := canvasActionNodeIndex(document, nodeID)
			if index < 0 {
				return nil, nil, fmt.Errorf("operation %d node not found: %s", index+1, nodeID)
			}
			if document.Nodes[index].Kind != "annotation" {
				return nil, nil, fmt.Errorf("only canvas annotations or frames can be removed by a proposal")
			}
			mutations = append(mutations, canvascontract.Mutation{ID: mutationID, Action: "node.delete", NodeID: nodeID})
			changedNodes = append(changedNodes, nodeID)
			summaries = append(summaries, "移除画布节点："+nodeID)
		case "add_edge":
			rawEdge := asMap(operation["edge"])
			if len(rawEdge) == 0 {
				return nil, nil, fmt.Errorf("operation %d add_edge requires edge", index+1)
			}
			edge, err := canvasV2EdgeFromOperation(rawEdge)
			if err != nil {
				return nil, nil, fmt.Errorf("operation %d add_edge: %w", index+1, err)
			}
			mutations = append(mutations, canvascontract.Mutation{ID: mutationID, Action: "edge.create", Edge: edge})
			changedEdges = append(changedEdges, asString(edge["id"]))
			summaries = append(summaries, "新增画布连线："+asString(edge["id"]))
		case "remove_edge":
			edgeID := strings.TrimSpace(asString(operation["edge_id"]))
			if edgeID == "" {
				return nil, nil, fmt.Errorf("operation %d remove_edge requires edge_id", index+1)
			}
			mutations = append(mutations, canvascontract.Mutation{ID: mutationID, Action: "edge.delete", EdgeID: edgeID})
			changedEdges = append(changedEdges, edgeID)
			summaries = append(summaries, "移除画布连线："+edgeID)
		case "set_viewport":
			viewport := asMap(operation["viewport"])
			if len(viewport) == 0 {
				return nil, nil, fmt.Errorf("operation %d set_viewport requires viewport", index+1)
			}
			viewID := strings.TrimSpace(asString(operation["view_id"]))
			if viewID == "" {
				viewID = strings.TrimSpace(document.DefaultView)
			}
			if viewID == "" && len(document.Views) > 0 {
				viewID = document.Views[0].ID
			}
			mutations = append(mutations, canvascontract.Mutation{ID: mutationID, Action: "view.set", ViewID: viewID, Viewport: viewport})
			viewportChanged = true
			summaries = append(summaries, "更新画布视口")
		default:
			return nil, nil, fmt.Errorf("operation %d unsupported action: %s", index+1, action)
		}
	}
	diff := map[string]any{
		"action_counts": counts, "changed_node_ids": changedNodes, "changed_edge_ids": changedEdges,
		"change_summaries": summaries, "viewport_changed": viewportChanged,
	}
	return mutations, diff, nil
}

func canvasV2NodeFromOperation(rawNode map[string]any) (canvascontract.Node, error) {
	id := strings.TrimSpace(asString(rawNode["id"]))
	if id == "" {
		return canvascontract.Node{}, fmt.Errorf("node.id is required")
	}
	kind := strings.TrimSpace(asString(rawNode["kind"]))
	refType := strings.TrimSpace(asString(rawNode["ref_type"]))
	refID := strings.TrimSpace(asString(rawNode["ref_id"]))
	if kind == "" {
		switch refType {
		case "note", "frame":
			kind = "annotation"
		case "artifact", "operation", "generator", "workflow":
			kind = refType
		default:
			kind = "domain_ref"
		}
	}
	switch kind {
	case "domain_ref", "artifact", "operation", "generator", "workflow", "annotation":
	default:
		return canvascontract.Node{}, fmt.Errorf("unsupported node kind: %s", kind)
	}
	metadata := map[string]any{}
	for key, value := range asMap(rawNode["metadata"]) {
		metadata[key] = value
	}
	if strings.TrimSpace(asString(metadata["node_definition_id"])) == "" {
		if refType != "" {
			metadata["node_definition_id"] = refType
		} else {
			metadata["node_definition_id"] = kind
		}
	}
	title := firstNonEmpty(strings.TrimSpace(asString(rawNode["title"])), strings.TrimSpace(asString(metadata["title"])), refID, id)
	width := numberFloat(rawNode["width"])
	if width < 120 {
		width = 280
	}
	height := numberFloat(rawNode["height"])
	if height < 80 {
		height = 170
	}
	ports := make([]canvascontract.Port, 0, len(asMapSlice(rawNode["ports"])))
	for _, rawPort := range asMapSlice(rawNode["ports"]) {
		ports = append(ports, canvascontract.Port{
			ID: strings.TrimSpace(asString(rawPort["id"])), Direction: strings.TrimSpace(asString(rawPort["direction"])),
			DataType: strings.TrimSpace(asString(rawPort["data_type"])), Required: asBool(rawPort["required"]), Multiple: asBool(rawPort["multiple"]),
		})
	}
	if len(ports) == 0 {
		ports = []canvascontract.Port{
			{ID: "in", Direction: "input", DataType: "any"},
			{ID: "out", Direction: "output", DataType: "any"},
		}
	}
	node := canvascontract.Node{
		ID: id, Kind: kind, Title: title, X: numberFloat(rawNode["x"]), Y: numberFloat(rawNode["y"]),
		Width: width, Height: height, Ports: ports, Metadata: metadata,
	}
	if kind == "domain_ref" {
		domainRef := asMap(rawNode["domain_ref"])
		domainType := firstNonEmpty(strings.TrimSpace(asString(domainRef["type"])), refType)
		domainID := firstNonEmpty(strings.TrimSpace(asString(domainRef["id"])), refID)
		if domainType == "" || domainID == "" {
			return canvascontract.Node{}, fmt.Errorf("domain_ref node requires domain type and id")
		}
		node.DomainRef = &canvascontract.DomainRef{Type: domainType, ID: domainID, Revision: int(numberFloat(domainRef["revision"]))}
	}
	if kind == "artifact" {
		if artifactRef := asMap(rawNode["artifact_ref"]); len(artifactRef) > 0 {
			node.ArtifactRef = &canvascontract.ArtifactRef{
				ArtifactID: strings.TrimSpace(asString(artifactRef["artifact_id"])), URI: strings.TrimSpace(asString(artifactRef["uri"])),
				SHA256: strings.TrimSpace(asString(artifactRef["sha256"])), MIMEType: strings.TrimSpace(asString(artifactRef["mime_type"])),
			}
		}
	}
	if runBinding := asMap(rawNode["run_binding"]); len(runBinding) > 0 {
		node.RunBinding = &canvascontract.RunBinding{
			RunID: strings.TrimSpace(asString(runBinding["run_id"])), StepID: strings.TrimSpace(asString(runBinding["step_id"])),
			EffectKey: strings.TrimSpace(asString(runBinding["effect_key"])), ArtifactPort: strings.TrimSpace(asString(runBinding["artifact_port"])),
		}
	}
	return node, nil
}
func canvasV2EdgeFromOperation(rawEdge map[string]any) (map[string]any, error) {
	id := strings.TrimSpace(asString(rawEdge["id"]))
	sourceID := strings.TrimSpace(asString(rawEdge["source_node_id"]))
	targetID := strings.TrimSpace(asString(rawEdge["target_node_id"]))
	if id == "" || sourceID == "" || targetID == "" {
		return nil, fmt.Errorf("edge id, source_node_id and target_node_id are required")
	}
	relation := strings.TrimSpace(asString(rawEdge["relation"]))
	if relation == "" {
		relation = "related"
	}
	return map[string]any{
		"id": id, "source_node_id": sourceID, "source_port_id": firstNonEmpty(asString(rawEdge["source_port_id"]), "out"),
		"target_node_id": targetID, "target_port_id": firstNonEmpty(asString(rawEdge["target_port_id"]), "in"),
		"data_type": firstNonEmpty(asString(rawEdge["data_type"]), "any"), "relation": relation,
		"metadata": asMap(rawEdge["metadata"]),
	}, nil
}

func canvasV2NodeAsMap(node canvascontract.Node) (map[string]any, error) {
	raw, err := json.Marshal(node)
	if err != nil {
		return nil, err
	}
	value := map[string]any{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return value, nil
}

func applyAtelierProposalCanvasV2(item *creativePackage, proposal map[string]any) (map[string]any, map[string]any, map[string]any, map[string]any, error) {
	var document canvascontract.Document
	if item.AtelierCanvasV2 != nil && len(item.AtelierCanvasV2) > 0 {
		parsed, err := canvasDocumentFromMap(item.AtelierCanvasV2)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		document = parsed
	} else if snapshot := asMap(proposal["canvas_v2_document"]); len(snapshot) > 0 {
		parsed, err := canvasDocumentFromMap(snapshot)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		document = parsed
	} else {
		parsed, err := canvasV2DocumentForProposal(*item)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		document = parsed
	}
	if err := document.Validate(); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("canvas v2 is invalid: %w", err)
	}
	current, err := canvasV2DocumentAsMap(document)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	expectedDigest := strings.TrimSpace(asString(proposal["canvas_v2_sha256"]))
	if expectedDigest != "" && expectedDigest != canonicalCanvasV2Digest(current) {
		return nil, nil, nil, nil, fmt.Errorf("canvas v2 changed after proposal creation")
	}

	mutations, diff, err := canvasV2MutationsFromAtelierOperations(*item, document, asMapSlice(proposal["operations"]))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	plan := canvascontract.ActionPlan{
		Schema: canvascontract.ActionSchema, PlanID: "proposal-" + asString(proposal["proposal_id"]),
		CanvasID: item.ID, BaseCanvasRevision: document.Revision, Intent: asString(proposal["intent"]),
		Mutations: mutations, Invocations: []canvascontract.Invocation{}, OutputBindings: []canvascontract.OutputBinding{},
		Approval: canvascontract.Approval{Required: false}, Status: "draft",
	}
	if err := plan.Validate(); err != nil {
		return nil, nil, nil, nil, err
	}
	previous, err := canvasV2DocumentAsMap(document)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if err := applyCanvasActionPlanMutations(&document, mutations); err != nil {
		return nil, nil, nil, nil, err
	}
	item.Revision++
	document.Revision = item.Revision
	if document.CreativeRef != nil {
		document.CreativeRef.Revision = item.Revision
	}
	if err := document.Validate(); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("action plan result is invalid: %w", err)
	}
	applied, err := canvasV2DocumentAsMap(document)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	item.AtelierCanvasV2 = applied
	planMap, err := canvasContractPlanAsMap(plan)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	planMap["status"] = "applied"
	return previous, applied, diff, planMap, nil
}

func canvasContractPlanAsMap(plan canvascontract.ActionPlan) (map[string]any, error) {
	raw, err := json.Marshal(plan)
	if err != nil {
		return nil, err
	}
	value := map[string]any{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return value, nil
}
