package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestAtelierProposalRequiresConfirmationAndAppliesOnce(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "title": "画布提案测试", "brief": map[string]any{"goal": "验证提案确认"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	costEstimate := 1.25
	proposalResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "intent": "添加一个构图备注",
		"operations":    []any{map[string]any{"action": "add_node", "node": map[string]any{"id": "note-proposal", "ref_type": "note", "ref_id": "note-proposal", "x": 320, "y": 200, "width": 280, "height": 160, "metadata": map[string]any{"title": "构图", "text": "人物放小"}}}},
		"preconditions": []any{"creative_revision=" + strconv.Itoa(item.Revision), "canvas_schema=" + atelierCanvasSchemaVersion},
		"cost_estimate": costEstimate, "cost_currency": "USD", "cost_basis": "一次布局建议的推理估值",
		"agent_source": map[string]any{"model": "test-model", "run_id": "run-test", "workflow_id": "atelier-layout", "workflow_version": "1.2.0"},
		"risk_notes":   []any{"请核对备注放置位置"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	proposalPayload := proposalResult.(map[string]any)
	proposal := asMap(proposalPayload["proposal"])
	if proposalPayload["state"] != "pending_confirmation" || asString(proposal["confirmation_token"]) == "" {
		t.Fatalf("proposal should await confirmation: %#v", proposalPayload)
	}
	summaries := asStringSlice(asMap(proposal["diff_preview"])["change_summaries"])
	if asString(proposal["canvas_sha256"]) == "" || asString(proposal["cost_currency"]) != "USD" || asString(asMap(proposal["source"])["workflow_version"]) != "1.2.0" || len(summaries) != 1 || !strings.Contains(summaries[0], "人物放小") {
		t.Fatalf("proposal review context is incomplete: %#v", proposal)
	}
	loaded, _ := loadCreative(root, item.ID)
	if len(asMapSlice(loaded.AtelierCanvas["nodes"])) != 0 {
		t.Fatalf("proposal create must not mutate canvas: %#v", loaded.AtelierCanvas)
	}
	blocked, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.apply", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"], "confirmation_token": proposal["confirmation_token"], "confirmed": false,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if blocked.(map[string]any)["state"] != "blocked" {
		t.Fatalf("unconfirmed proposal should be blocked: %#v", blocked)
	}
	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.apply", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"], "confirmation_token": proposal["confirmation_token"], "confirmed": true,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	appliedPayload := applied.(map[string]any)
	if appliedPayload["state"] != "applied" || asString(asMap(appliedPayload["proposal"])["status"]) != "applied" {
		t.Fatalf("proposal should apply: %#v", appliedPayload)
	}
	loaded, _ = loadCreative(root, item.ID)
	if len(asMapSlice(loaded.AtelierCanvas["nodes"])) != 0 {
		t.Fatalf("V1 compatibility canvas must remain unchanged: %#v", loaded.AtelierCanvas)
	}
	if len(asMapSlice(loaded.AtelierCanvasV2["nodes"])) != 1 {
		t.Fatalf("proposal node not applied to V2: %#v", loaded.AtelierCanvasV2)
	}
	undone, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.undo", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"],
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if undone.(map[string]any)["state"] != "undone" || asString(asMap(undone.(map[string]any)["proposal"])["status"]) != "undone" {
		t.Fatalf("proposal should be undone: %#v", undone)
	}
	loaded, _ = loadCreative(root, item.ID)
	if len(asMapSlice(loaded.AtelierCanvas["nodes"])) != 0 || len(asMapSlice(loaded.AtelierCanvasV2["nodes"])) != 0 {
		t.Fatalf("undo should restore pre-proposal V2 canvas while V1 stays unchanged: v1=%#v v2=%#v", loaded.AtelierCanvas, loaded.AtelierCanvasV2)
	}
	secondUndo, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.undo", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"],
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if secondUndo.(map[string]any)["state"] != "blocked" {
		t.Fatalf("proposal must only be undone once: %#v", secondUndo)
	}
}

func TestAtelierProposalBlocksAfterCanvasChanges(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "title": "过期提案测试", "brief": map[string]any{"goal": "确保旧布局提案不会覆盖新画布"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	proposalResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "intent": "添加构图备注",
		"operations": []any{map[string]any{"action": "add_node", "node": map[string]any{"id": "note-stale-canvas", "ref_type": "note", "ref_id": "note-stale-canvas", "x": 10, "y": 20, "width": 240, "height": 120, "metadata": map[string]any{"title": "旧提案"}}}},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	proposal := asMap(proposalResult.(map[string]any)["proposal"])
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	changedDocument, err := canvasDocumentFromMap(deepCloneAnyMap(asMap(proposal["canvas_v2_document"])))
	if err != nil {
		t.Fatal(err)
	}
	if len(changedDocument.Views) == 0 {
		t.Fatal("proposal snapshot has no view")
	}
	changedDocument.Views[0].Viewport = canvascontract.Viewport{X: 12, Y: 18, Zoom: 1.2}
	changedMap, err := canvasV2DocumentAsMap(changedDocument)
	if err != nil {
		t.Fatal(err)
	}
	saved, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.save", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "expected_updated_at": loaded.UpdatedAt, "document": changedMap,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if saved.(map[string]any)["state"] != "ready" {
		t.Fatalf("failed to change V2 canvas: %#v", saved)
	}
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.apply", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"], "confirmation_token": proposal["confirmation_token"], "confirmed": true,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || len(asMapSlice(payload["blockers"])) == 0 {
		t.Fatalf("stale canvas proposal must be blocked: %#v", payload)
	}
	loaded, _ = loadCreative(root, item.ID)
	if len(asMapSlice(loaded.AtelierCanvasV2["nodes"])) != 0 || asString(loaded.AtelierProposals[0]["status"]) != "pending" {
		t.Fatalf("stale proposal changed V2 canvas or lost its pending state: %#v", loaded)
	}
}

func TestAtelierProposalPreconditionBlocksStaleState(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "title": "提案前置条件测试", "brief": map[string]any{"goal": "验证对象依赖"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	proposalResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "intent": "围绕不存在的镜头添加备注",
		"operations":    []any{map[string]any{"action": "add_node", "node": map[string]any{"id": "note-stale", "ref_type": "note", "ref_id": "note-stale", "x": 320, "y": 200, "width": 280, "height": 160, "metadata": map[string]any{"title": "对象依赖"}}}},
		"preconditions": []any{"object_exists=shot:missing-shot"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	proposal := asMap(proposalResult.(map[string]any)["proposal"])
	blocked, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.apply", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"], "confirmation_token": proposal["confirmation_token"], "confirmed": true,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := blocked.(map[string]any)
	if payload["state"] != "blocked" || len(asMapSlice(payload["blockers"])) == 0 {
		t.Fatalf("stale precondition should block apply: %#v", payload)
	}
	loaded, _ := loadCreative(root, item.ID)
	if len(asMapSlice(loaded.AtelierCanvas["nodes"])) != 0 {
		t.Fatalf("blocked proposal must not mutate canvas: %#v", loaded.AtelierCanvas)
	}
	if asString(loaded.AtelierProposals[0]["status"]) != "pending" {
		t.Fatalf("blocked proposal should remain pending: %#v", loaded.AtelierProposals[0])
	}
}

func TestAtelierProposalCanonicalDigestIncludesProjectedCandidates(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "title": "候选节点摘要测试", "brief": map[string]any{"goal": "验证提案在页面读取后仍可确认"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	item.Links["project_id"] = "project-canonical-digest"
	item.Scenes = map[string]any{"items": []any{map[string]any{"id": "scene-field", "location": "皖北麦地", "time_of_day": "黄昏", "mood": "克制"}}}
	item.Storyboard = map[string]any{"shots": []any{map[string]any{"id": "shot-platform", "shot": "wide", "duration_seconds": 4, "scene_id": "scene-field"}}}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	candidateDir := filepath.Join(root, metadataDir, "candidates")
	if err := os.MkdirAll(candidateDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(candidateDir, "candidate-canonical.json"), candidate{
		ID: "candidate-canonical", ProjectID: "project-canonical-digest", CandidateType: "style_pack", Status: "proposed", Evidence: []any{},
	}); err != nil {
		t.Fatal(err)
	}

	proposalResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "intent": "增加候选节点验证备注",
		"operations": []any{map[string]any{"action": "add_node", "node": map[string]any{
			"id": "note-canonical", "ref_type": "note", "ref_id": "note-canonical", "x": 320, "y": 720, "width": 280, "height": 160,
			"metadata": map[string]any{"title": "撤销验证", "text": "确认后应可撤销"},
		}}},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	proposal := asMap(proposalResult.(map[string]any)["proposal"])
	if asString(proposal["canvas_sha256"]) == "" {
		t.Fatal("proposal digest is empty")
	}

	getResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.canvas.get", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	getPayload := getResult.(map[string]any)
	if findCanvasNode(asMapSlice(asMap(getPayload["canvas"])["nodes"]), "candidate", "candidate-canonical") == nil {
		t.Fatal("canvas read should include the candidate projection")
	}
	projected := asMapSlice(getPayload["proposals"])
	if len(projected) != 1 || asString(projected[0]["review_state"]) != "current" {
		t.Fatalf("proposal should remain current after canvas read: %#v", projected)
	}

	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.apply", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"], "confirmation_token": proposal["confirmation_token"], "confirmed": true,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if applied.(map[string]any)["state"] != "applied" {
		t.Fatalf("canonical proposal should apply after canvas read: %#v", applied)
	}
}

func TestAtelierProposalRejectAndInvalidOperation(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "title": "提案拒绝测试", "brief": map[string]any{"goal": "验证拒绝"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	invalid, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "intent": "删除不存在的节点",
		"operations": []any{map[string]any{"action": "remove_node", "node_id": "missing"}},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if invalid.(map[string]any)["state"] != "blocked" {
		t.Fatalf("invalid proposal should be blocked: %#v", invalid)
	}
	proposalResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "intent": "设置视口",
		"operations": []any{map[string]any{"action": "set_viewport", "viewport": map[string]any{"x": 10, "y": 20, "zoom": 1.2}}},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	proposal := asMap(proposalResult.(map[string]any)["proposal"])
	rejected, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.reject", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"], "note": "暂时不改视口",
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if rejected.(map[string]any)["state"] != "rejected" {
		t.Fatalf("proposal should be rejected: %#v", rejected)
	}
}

func TestAgentCanvasProposalSchemaDocumentsConfirmation(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(pluginRoot(), "schemas", "agent-canvas-proposal.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if schema["title"] == nil || schema["$schema"] == nil {
		t.Fatalf("proposal schema missing title/$schema: %#v", schema)
	}
}

func TestAtelierProposalUsesCanvasV2AndSupportsGeneratorNodes(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "title": "Canvas V2 Agent 计划", "brief": map[string]any{"goal": "验证生成节点提案"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	item.AtelierCanvas = map[string]any{
		"schema":   atelierCanvasSchemaVersion,
		"viewport": map[string]any{"x": 0, "y": 0, "zoom": 1},
		"nodes": []any{
			map[string]any{"id": "note-agent", "ref_type": "note", "ref_id": "note-agent", "x": 80, "y": 120, "width": 280, "height": 160, "metadata": map[string]any{"title": "Agent 来源", "text": "从这里生成下游"}},
			map[string]any{"id": "stale-scene", "ref_type": "scene", "ref_id": "scene-does-not-exist", "x": 420, "y": 120, "width": 280, "height": 170, "metadata": map[string]any{"title": "历史失效节点"}},
		},
		"edges": []any{},
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	migrated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.migrate-v1", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(migrated.(map[string]any)["state"]) != "migrated" {
		t.Fatalf("canvas should migrate before proposal: %#v", migrated)
	}
	item, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	proposalResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "intent": "为备注创建生成下游节点",
		"operations": []any{
			map[string]any{"action": "add_node", "node": map[string]any{
				"id": "agent-generator", "ref_type": "generator", "ref_id": "agent-generator", "x": 460, "y": 120, "width": 320, "height": 220,
				"metadata": map[string]any{"node_definition_id": "generator", "title": "Agent 建议生成节点", "text": "等待配置，不启动生成"},
			}},
			map[string]any{"action": "add_edge", "edge": map[string]any{"id": "agent-edge", "source_node_id": "note-agent", "target_node_id": "agent-generator", "relation": "related"}},
		},
		"preconditions": []any{"creative_revision=" + strconv.Itoa(item.Revision), "canvas_schema=" + canvascontract.DocumentSchema},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	proposalPayload := proposalResult.(map[string]any)
	if proposalPayload["state"] != "pending_confirmation" {
		t.Fatalf("generator proposal should be accepted from Canvas V2 even when V1 has stale refs: %#v", proposalPayload)
	}
	proposal := asMap(proposalPayload["proposal"])
	if summaries := asStringSlice(asMap(proposal["diff_preview"])["change_summaries"]); len(summaries) != 2 {
		t.Fatalf("proposal preview should include node and edge changes: %#v", proposal["diff_preview"])
	}
	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.apply", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"], "confirmation_token": proposal["confirmation_token"], "confirmed": true,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if applied.(map[string]any)["state"] != "applied" {
		t.Fatalf("generator proposal should apply: %#v", applied)
	}
	item, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	var generator map[string]any
	for _, node := range asMapSlice(asMap(item.AtelierCanvasV2)["nodes"]) {
		if asString(node["id"]) == "agent-generator" {
			generator = node
			break
		}
	}
	if generator == nil || asString(generator["kind"]) != "generator" {
		t.Fatalf("generator should be persisted as a Canvas V2 generator node: %#v", generator)
	}
	undone, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.undo", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "proposal_id": proposal["proposal_id"],
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if undone.(map[string]any)["state"] != "undone" {
		t.Fatalf("generator proposal should undo: %#v", undone)
	}
	item, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range asMapSlice(asMap(item.AtelierCanvasV2)["nodes"]) {
		if asString(node["id"]) == "agent-generator" {
			t.Fatalf("undo should remove generator node: %#v", node)
		}
	}
}
