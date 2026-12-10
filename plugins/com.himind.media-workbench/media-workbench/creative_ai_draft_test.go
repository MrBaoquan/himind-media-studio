package main

import (
	"encoding/json"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCreativeAIDraftPlanApplyLocalRegenerateAndUndo(t *testing.T) {
	root := t.TempDir()
	oldText := creativeDraftTextGenerate
	defer func() { creativeDraftTextGenerate = oldText }()
	creativeDraftTextGenerate = func(capability string, input map[string]any) (map[string]any, error) {
		if capability != "media.text.generate" {
			t.Fatalf("unexpected capability %s", capability)
		}
		payload := map[string]any{
			"title": "雨夜来信", "intent": "生成一条 45 秒的悬疑短剧草稿", "warnings": []any{"需要人工确认时代背景"},
			"sections": map[string]any{
				"brief":      map[string]any{"goal": "雨夜送信人发现收件人已经失踪", "audience": "短视频剧情用户", "platform": "douyin", "duration_seconds": 45, "tone": "悬疑"},
				"story":      map[string]any{"logline": "一封信把送信人带进失踪案", "synopsis": "送信人循线追踪", "theme": "真相与选择"},
				"characters": map[string]any{"items": []any{map[string]any{"name": "林澈", "role": "主角", "appearance": "短发、深色雨衣"}}},
				"scenes":     map[string]any{"items": []any{map[string]any{"location": "旧城区雨巷", "time": "深夜"}}},
				"script":     map[string]any{"logline": "送信人追查失踪收件人", "beats": []any{map[string]any{"duration_seconds": 4, "narration": "这封信已经晚了七年", "visual": "雨衣人物停在锈蚀门牌前"}}},
				"storyboard": map[string]any{"shots": []any{map[string]any{"duration_seconds": 4, "visual": "雨夜门牌特写", "prompt": "cinematic rainy alley, letter close-up, suspense"}}},
			},
		}
		encoded, _ := json.Marshal(payload)
		return map[string]any{"text": string(encoded), "service": "test-chat", "model": "mock", "usage": map[string]any{"total_tokens": 10}}, nil
	}
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{"workspace_root": root, "title": "雨夜来信", "brief": map[string]any{"goal": "初始目标", "title": "雨夜来信"}})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	creative := created.(map[string]any)["creative"].(creativePackage)
	creativeID := creative.ID
	planned, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.ai-draft.plan", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creativeID, "instruction": "做一个雨夜悬疑短剧，45 秒", "section": "full", "target_ref": "creative"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	plan := asMap(asMap(planned)["plan"])
	planID := asString(plan["plan_id"])
	if planID == "" {
		t.Fatal("expected plan id")
	}
	if len(asMap(plan["sections"])) != 6 {
		t.Fatalf("expected 6 draft sections, got %#v", plan["sections"])
	}
	applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.ai-draft.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creativeID, "plan_id": planID, "expected_updated_at": creative.UpdatedAt, "confirmed": true})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	appliedCreative := applied.(map[string]any)["creative"].(creativePackage)
	if appliedCreative.Revision != creative.Revision+1 {
		t.Fatalf("expected one creative revision, got %d", appliedCreative.Revision)
	}
	if len(asMapSlice(appliedCreative.Characters["items"])) != 1 {
		t.Fatal("expected generated character")
	}
	if len(asMapSlice(appliedCreative.Storyboard["shots"])) != 1 {
		t.Fatal("expected generated storyboard shot")
	}

	local, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.ai-draft.plan", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creativeID, "instruction": "把分镜改成更紧张的特写", "section": "storyboard", "target_ref": "shot-ai-1"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	localPlan := asMap(asMap(local)["plan"])
	localSections := asMap(localPlan["sections"])
	if len(localSections) != 1 || localSections["storyboard"] == nil {
		t.Fatalf("expected storyboard-only local draft, got %#v", localSections)
	}

	undone, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.ai-draft.undo", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creativeID, "plan_id": planID, "expected_updated_at": appliedCreative.UpdatedAt})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	restored := undone.(map[string]any)["creative"].(creativePackage)
	if len(asMapSlice(restored.Characters["items"])) != 0 {
		t.Fatal("undo should restore pre-draft characters")
	}
	if len(asMapSlice(restored.Script["beats"])) != 0 {
		t.Fatal("undo should restore pre-draft script")
	}
	if restored.Revision <= appliedCreative.Revision {
		t.Fatal("undo should create a newer restore revision")
	}
}

func TestCreativeAIDraftApplyRequiresConfirmationAndFreshRevision(t *testing.T) {
	root := t.TempDir()
	oldText := creativeDraftTextGenerate
	defer func() { creativeDraftTextGenerate = oldText }()
	creativeDraftTextGenerate = func(capability string, input map[string]any) (map[string]any, error) {
		payload := map[string]any{"intent": "生成角色", "sections": map[string]any{"characters": map[string]any{"items": []any{map[string]any{"name": "阿岚"}}}}}
		encoded, _ := json.Marshal(payload)
		return map[string]any{"text": string(encoded)}, nil
	}
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{"workspace_root": root, "title": "确认门", "brief": map[string]any{"goal": "确认门"}})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	creative := created.(map[string]any)["creative"].(creativePackage)
	planned, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.ai-draft.plan", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "instruction": "补一个主角", "section": "characters"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	planID := asString(asMap(asMap(planned)["plan"])["plan_id"])
	_, rpcErr = handle(himindjsonrpc.Request{Method: "media.workbench.creative.ai-draft.apply", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": creative.ID, "plan_id": planID, "expected_updated_at": creative.UpdatedAt, "confirmed": false})})
	if rpcErr == nil {
		t.Fatal("apply without confirmation must fail")
	}
}
func TestCreativeAIDraftBrokerPayloadStaysCompactForLargeStoryboard(t *testing.T) {
	shots := make([]any, 0, 6)
	for index := 0; index < 6; index++ {
		shots = append(shots, map[string]any{
			"id":               "shot-" + string(rune('a'+index)),
			"visual":           strings.Repeat("画面", 500),
			"prompt":           strings.Repeat("细节", 500),
			"duration_seconds": 6,
		})
	}
	item := creativePackage{
		Title: "大型分镜上下文", Revision: 39,
		Brief:      map[string]any{"goal": "验证 broker 请求大小"},
		Storyboard: map[string]any{"shots": shots},
	}
	contextPayload := creativeAIDraftContext(item, "storyboard", "copilot:storyboard")
	compact, err := json.Marshal(contextPayload)
	if err != nil {
		t.Fatal(err)
	}
	pretty, err := json.MarshalIndent(contextPayload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	requestBody, err := json.Marshal(map[string]any{
		"capability": "media.text.generate",
		"input": map[string]any{
			"system": creativeAIDraftSystemPrompt,
			"prompt": "用户目标：\n补强分镜\n\n目标范围：storyboard\n目标对象：copilot:storyboard\n\n当前创作稿上下文：\n" + string(compact),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(compact) >= len(pretty) {
		t.Fatalf("context should be compact: compact=%d pretty=%d", len(compact), len(pretty))
	}
	if len(requestBody) >= 64*1024 {
		t.Fatalf("large storyboard broker request must stay below 64 KiB: %d bytes", len(requestBody))
	}
}
