package main

import (
	"encoding/json"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCreativeCodePlanApplyAndUndoKeepsControlledTemplate(t *testing.T) {
	root := t.TempDir()
	oldText := creativeDraftTextGenerate
	defer func() { creativeDraftTextGenerate = oldText }()
	creativeDraftTextGenerate = func(capability string, input map[string]any) (map[string]any, error) {
		payload := map[string]any{
			"title": "城市夜光数据", "intent": "生成 10 秒 3D 数据动画",
			"brief":      map[string]any{"goal": "展示五座城市夜间活跃度", "audience": "数据短视频用户", "platform": "douyin", "duration_seconds": 10, "tone": "克制科技感"},
			"story":      map[string]any{"logline": "五组夜间数据在三维空间升起", "synopsis": "从开场到冠军高亮", "theme": "城市活力"},
			"production": map[string]any{"duration_seconds": 10, "unit": "指数", "motion": map[string]any{"entrance": "rise-stagger", "camera": "slow-push", "highlight": "champion"}, "data": map[string]any{"title": "城市夜光指数", "subtitle": "CITY LIGHT / 2026", "unit": "指数", "items": []any{map[string]any{"name": "上海", "value": 92}, map[string]any{"name": "深圳", "value": 88}, map[string]any{"name": "杭州", "value": 81}, map[string]any{"name": "成都", "value": 74}, map[string]any{"name": "南京", "value": 69}}, "source": "示例数据，发布前核对来源"}},
			"warnings":   []any{"示例数据需核对"},
		}
		encoded, _ := json.Marshal(payload)
		return map[string]any{"text": string(encoded), "service": "test", "model": "mock", "usage": map[string]any{"total_tokens": 20}}, nil
	}
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{"workspace_root": root, "title": "代码动画测试", "brief": map[string]any{"goal": "代码动画", "title": "代码动画测试"}})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	base := created.(map[string]any)["creative"].(creativePackage)
	planned, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.code-plan", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": base.ID, "instruction": "生成 5 城夜间活跃度 3D 数据动画，10 秒"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	plan := asMap(asMap(planned)["plan"])
	production := asMap(asMap(plan["sections"])["production"])
	if asString(production["style_pack"]) != creativeCodePlanTemplateID {
		t.Fatalf("template changed: %#v", production)
	}
	if asString(production["renderer"]) != "browser-code" || asString(asMap(production["code"])["entry"]) != "render.mjs" {
		t.Fatalf("unsafe renderer contract: %#v", production)
	}
	if len(asMapSlice(asMap(production["data"])["items"])) != 5 {
		t.Fatalf("expected five data items: %#v", production["data"])
	}
	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.ai-draft.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": base.ID, "plan_id": asString(plan["plan_id"]), "expected_updated_at": base.UpdatedAt, "confirmed": true})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	appliedCreative := applied.(map[string]any)["creative"].(creativePackage)
	if asString(appliedCreative.Production["mode"]) != "code" || asString(appliedCreative.Production["renderer"]) != "browser-code" {
		t.Fatalf("production not applied: %#v", appliedCreative.Production)
	}
	if len(asMapSlice(asMap(appliedCreative.Production["data"])["items"])) != 5 {
		t.Fatal("data items not applied")
	}
	undone, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.ai-draft.undo", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": base.ID, "plan_id": asString(plan["plan_id"]), "expected_updated_at": appliedCreative.UpdatedAt})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	restored := undone.(map[string]any)["creative"].(creativePackage)
	if len(restored.Production) != 0 {
		t.Fatalf("undo should restore empty production, got %#v", restored.Production)
	}
}

func TestCreativeCodePlanRejectsTooFewDataItems(t *testing.T) {
	root := t.TempDir()
	oldText := creativeDraftTextGenerate
	defer func() { creativeDraftTextGenerate = oldText }()
	creativeDraftTextGenerate = func(capability string, input map[string]any) (map[string]any, error) {
		payload := map[string]any{"title": "无效", "production": map[string]any{"data": map[string]any{"items": []any{map[string]any{"name": "A", "value": 1}}}}}
		encoded, _ := json.Marshal(payload)
		return map[string]any{"text": string(encoded)}, nil
	}
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{"workspace_root": root, "title": "无效代码动画", "brief": map[string]any{"goal": "代码动画"}})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	base := created.(map[string]any)["creative"].(creativePackage)
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.code-plan", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": base.ID, "instruction": "只给一组数据"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(result)["state"]) != "blocked" {
		t.Fatalf("expected blocked plan, got %#v", result)
	}
}
