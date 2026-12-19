package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func writeCreativeDemoPack(t *testing.T, root string) {
	t.Helper()
	packRoot := filepath.Join(root, "style-packs", "demo-science")
	template := filepath.Join(packRoot, "template")
	if err := os.MkdirAll(filepath.Join(template, "reel"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{
		"schema": "himind.asset-pack.v1", "id": "demo-science", "version": "0.1.0", "name": "Demo Science", "license": "MIT",
		"resources": []any{map[string]any{"id": "template", "type": "template", "path": "template", "runtime": "browser-code", "entry": "render.mjs"}},
	}
	writeCreativeTestJSON(t, filepath.Join(packRoot, "asset-pack.json"), manifest)
	stylePack := `{"schema":"himind.video.style-pack.v1","id":"demo-science","version":"0.1.0","name":"Demo Science","renderer":"browser-code","entry":"render.mjs","video_out":"out/video.mp4","duration_seconds":5,"preview":{"sheet_out":"out/check/sheet.jpg","strip_out":"out/check/strip.jpg","stills_out":"out/stills"},"network":{"mode":"none","allow":[]},"data_contract":{"id":"demo-science.renderer-input","version":"1.0.0","projection":"creative.production.data.identity.v1","schema_file":"input/data.schema.json"}}`
	writeCreativeTestFile(t, filepath.Join(template, "style-pack.json"), stylePack)
	writeCreativeTestJSON(t, filepath.Join(template, "input", "data.schema.json"), map[string]any{
		"type": "object", "required": []any{"title"}, "properties": map[string]any{"title": map[string]any{"type": "string"}}, "additionalProperties": true,
	})
	writeCreativeTestFile(t, filepath.Join(template, "package.json"), `{"name":"demo-science","private":true,"type":"module"}`)
	writeCreativeTestFile(t, filepath.Join(template, "STORYBOARD.md"), "# Demo Science\n")
	writeCreativeTestFile(t, filepath.Join(template, "render.mjs"), "// --sheet --strip --stills --frames --encode\nconst frameFormat='png';\n")
	writeCreativeTestFile(t, filepath.Join(template, "reel", "index.html"), "<canvas id=\"stage\"></canvas>")
}

func writeCreativeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func writeCreativeTestJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	writeCreativeTestFile(t, path, string(raw))
}

func TestCreativePackageLifecycleMaterializesCodeProject(t *testing.T) {
	root := t.TempDir()
	writeCreativeDemoPack(t, root)
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"title":          "天空为什么是蓝色的？",
		"brief":          map[string]any{"goal": "解释瑞利散射", "audience": "泛知识用户", "platform": "douyin", "duration_seconds": 5},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	if item.ID == "" || item.Status != "draft" {
		t.Fatalf("unexpected creative: %+v", item)
	}
	updates := []struct {
		section string
		value   map[string]any
	}{
		{"directions", map[string]any{"items": []any{
			map[string]any{"id": "d1", "title": "反直觉问题", "audience_insight": "观众以为天空是海洋反射", "single_minded_proposition": "蓝来自空气散射", "narrative_strategy": "误解纠偏", "hook": "天空明明是空的，为什么是蓝色？", "status": "selected", "selection_reason": "能直接建立信息缺口"},
			map[string]any{"id": "d2", "title": "光谱旅程", "audience_insight": "观众不知道白光包含多种颜色", "single_minded_proposition": "颜色在穿过空气后改变", "narrative_strategy": "跟随一束光", "hook": "一束光进入大气后发生了什么？", "status": "rejected", "selection_reason": "机制解释较慢"},
		}}},
		{"selected_direction", map[string]any{"selected_direction_id": "d1"}},
		{"treatment", map[string]any{"premise": "空气散射让天空呈蓝色", "opening": "用反直觉问题开场", "escalation": "从白光推进到散射机制", "turn": "紫色散射更强但不主导观感", "payoff": "用日落验证同一机制", "cta": "抬头观察天空", "omitted": []any{"臭氧细节"}}},
		{"script_review", map[string]any{"status": "passed", "blockers": []any{}, "risks": []any{map[string]any{"finding": "紫光解释需控制篇幅"}}, "opportunities": []any{}}},
		{"creative_feedback", map[string]any{"items": []any{map[string]any{"id": "cf1", "target_type": "beat", "target_id": "b1", "finding": "Hook 清晰", "severity": "opportunity", "status": "resolved", "resolution": "保留"}}}},
		{"research", map[string]any{"mode": "required", "sources": []any{map[string]any{"id": "s1", "title": "NOAA"}}, "claims": []any{map[string]any{"id": "c1", "text": "蓝光更容易被散射", "evidence_refs": []any{"s1"}}}}},
		{"story", map[string]any{"logline": "一个人造太阳点亮城市", "synopsis": "研究员在 90 秒内解释 EAST 的边界", "theme": "探索", "tone": "克制", "world_rules": []any{"近未来"}, "episode_arc": []any{"引入", "转折", "收束"}}},
		{"characters", map[string]any{"items": []any{map[string]any{"id": "char1", "name": "林澈", "role": "主角", "appearance": "短发研究员", "wardrobe": "白色实验服", "voice_profile": map[string]any{"provider": "piper", "voice": "zh_CN-huayan-medium"}, "reference_assets": []any{"asset-char1-front"}, "status": "approved"}}}},
		{"scenes", map[string]any{"items": []any{map[string]any{"id": "scene1", "location": "控制室", "time_of_day": "夜晚", "character_ids": []any{"char1"}, "dialogue": []any{map[string]any{"character_id": "char1", "text": "这不是聚变发电。", "emotion": "克制", "duration_seconds": 3}}, "duration_seconds": 5}}}},
		{"assets", map[string]any{"items": []any{map[string]any{"id": "asset-char1-front", "type": "character_ref", "path": "assets/char1/front.png", "source": "generated", "license": "original", "character_id": "char1", "status": "approved"}}}},
		{"script", map[string]any{"logline": "阳光被空气散射", "beats": []any{map[string]any{"id": "b1", "purpose": "hook", "duration_seconds": 5, "narration": "天空为什么是蓝色的？"}}}},
		{"storyboard", map[string]any{"shots": []any{map[string]any{"id": "shot1", "shot": "title", "beat_id": "b1", "scene_id": "scene1", "character_ids": []any{"char1"}, "reference_assets": []any{"asset-char1-front"}, "duration_seconds": 5}}}},
		{"production", map[string]any{"mode": "code", "style_pack": "demo-science", "duration_seconds": 5, "workflow_binding": map[string]any{"workflow_id": "com.himind.workflow.video-test", "version": "1.2.3", "package_digest": strings.Repeat("a", 64)}, "data": map[string]any{"title": "天空为什么是蓝色的？"}}},
	}
	for _, update := range updates {
		result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.update", Params: mustJSON(t, map[string]any{
			"workspace_root": root, "creative_id": item.ID, "section": update.section, "value": update.value,
		})})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		item = result.(map[string]any)["creative"].(creativePackage)
	}
	binding := asMap(item.Production["workflow_binding"])
	if asString(binding["workflow_id"]) != "com.himind.workflow.video-test" || asString(binding["version"]) != "1.2.3" || asString(binding["package_digest"]) != strings.Repeat("a", 64) {
		t.Fatalf("workflow package reference was not persisted: %#v", binding)
	}
	validated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.validate", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": item.ID})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if validated.(map[string]any)["valid"] != true {
		t.Fatalf("creative should validate: %#v", validated)
	}
	approved, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.approve", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": item.ID})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if approved.(map[string]any)["state"] != "approved" {
		t.Fatalf("creative should approve: %#v", approved)
	}
	materialized, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.materialize", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": item.ID, "name": "science-demo"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := materialized.(map[string]any)
	if payload["state"] != "materialized" {
		t.Fatalf("creative should materialize: %#v", payload)
	}
	projectItem := payload["project"].(project)
	if projectItem.SourceCreativeID != item.ID || projectItem.SourceCreativeRevision != item.Revision {
		t.Fatalf("project is missing creative provenance: %+v", projectItem)
	}
	creativeHash, hashErr := creativeRevisionSnapshotHash(root, item.ID, item.Revision)
	if hashErr != nil || projectItem.SourceCreativeHash != creativeHash {
		t.Fatalf("project creative hash mismatch: project=%s current=%s err=%v", projectItem.SourceCreativeHash, creativeHash, hashErr)
	}
	if projectItem.RendererInputContractID != "demo-science.renderer-input" || projectItem.RendererInputContractVersion != "1.0.0" || projectItem.RendererInputProjection != codeDataProjectionCreativeIdentity || projectItem.RendererInputValidation != "verified" || len(projectItem.RendererInputDataSHA256) != 64 {
		t.Fatalf("renderer input provenance was not persisted: %+v", projectItem)
	}
	var rendererData map[string]any
	if err := readJSON(filepath.Join(root, projectItem.SourceDir, "input", "data.json"), &rendererData); err != nil {
		t.Fatal(err)
	}
	if !jsonValuesEqual(rendererData, asMap(item.Production["data"])) {
		t.Fatalf("renderer input is not the declared identity projection: %#v", rendererData)
	}
	if !fileExists(filepath.Join(root, projectItem.SourceDir, "input", "data.json")) {
		t.Fatal("materialized code project did not receive input/data.json")
	}
	for _, name := range []string{"story.json", "characters.json", "scenes.json", "assets.json", "asset-anchors.json", "storyboard-grid.json", "atelier-canvas.json", "atelier-proposals.json"} {
		if !fileExists(filepath.Join(creativeRoot(root, item.ID), name)) {
			t.Fatalf("story package file not persisted: %s", name)
		}
	}
	loaded, loadErr := loadCreative(root, item.ID)
	if loadErr != nil || loaded.Status != "materialized" {
		t.Fatalf("creative link not persisted: %+v %v", loaded, loadErr)
	}
}

func TestCreativeMaterializeBlocksInvalidRendererInputBeforeScaffold(t *testing.T) {
	root := t.TempDir()
	writeCreativeDemoPack(t, root)
	item := creativePackage{
		Version: creativePackageVersion, ID: "creative-preflight", Revision: 1, Status: "approved", Title: "Input preflight",
		Brief: map[string]any{"goal": "验证物化前输入门禁"},
		Production: map[string]any{
			"mode": "code", "style_pack": "demo-science", "style_version": "0.1.0", "duration_seconds": 5,
			"data": map[string]any{"unexpected": "schema mismatch"},
		},
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := materializeCreativeCode(root, item, "preflight-demo", "")
	if rpcErr != nil {
		t.Fatalf("materialize should return a blocker, not an RPC error: %s", rpcErr.Message)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || len(payload["blockers"].([]map[string]any)) == 0 {
		t.Fatalf("invalid renderer input should block materialization: %#v", payload)
	}
	if _, err := os.Stat(filepath.Join(root, metadataDir, projectDir)); !os.IsNotExist(err) {
		t.Fatalf("failed preflight created a project directory: err=%v", err)
	}
}

func TestCreativeMaterializeProjectsLyricCuesIntoRendererInput(t *testing.T) {
	root := t.TempDir()
	writeCreativeDemoPack(t, root)
	template := filepath.Join(root, "style-packs", "demo-science", "template")
	writeLyricCueInputContract(t, template)
	item := creativePackage{
		Version: creativePackageVersion, ID: "creative-lyric-materialize", Revision: 1, Status: "approved", Title: "Lyric materialize",
		Approval: map[string]any{"approved_revision": 1},
		Production: map[string]any{
			"mode": "code", "style_pack": "demo-science", "style_version": "0.1.0", "duration_seconds": 5.0,
			"data": map[string]any{"lyric_cues": []any{
				map[string]any{"start": 0.0, "end": 2.5, "text": "故乡"},
				map[string]any{"start": 2.5, "end": 5.0, "text": "麦地"},
			}},
		},
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := materializeCreativeCode(root, item, "lyric-demo", "")
	if rpcErr != nil {
		t.Fatalf("materialize: %s", rpcErr.Message)
	}
	payload := result.(map[string]any)
	if payload["state"] != "materialized" {
		t.Fatalf("lyric projection should materialize: %#v", payload)
	}
	projectItem := payload["project"].(project)
	if projectItem.RendererInputProjection != codeDataProjectionLyricCues || projectItem.RendererInputValidation != "verified" {
		t.Fatalf("lyric projection provenance missing: %+v", projectItem)
	}
	var rendererData map[string]any
	if err := readJSON(filepath.Join(root, projectItem.SourceDir, "input", "data.json"), &rendererData); err != nil {
		t.Fatal(err)
	}
	want, err := projectCreativeRendererInput(item, codeDataProjectionLyricCues)
	if err != nil {
		t.Fatal(err)
	}
	if !jsonValuesEqual(rendererData, want) {
		t.Fatalf("materialized renderer input does not match lyric projection: got %#v want %#v", rendererData, want)
	}
}

func TestCreativeValidationRejectsUnknownBeatClaimReference(t *testing.T) {
	item := creativePackage{
		Version: creativePackageVersion,
		Title:   "科普示例",
		Brief:   map[string]any{"goal": "解释磁约束"},
		Research: map[string]any{"mode": "required", "sources": []any{
			map[string]any{"id": "source-east", "title": "EAST 实验通报"},
		}, "claims": []any{
			map[string]any{"id": "claim-field", "text": "强磁场约束等离子体", "evidence_refs": []any{"source-east"}},
		}},
		Script: map[string]any{"beats": []any{
			map[string]any{"id": "beat-1", "narration": "磁场让等离子体不碰到器壁。", "duration_seconds": 5, "claim_refs": []any{"claim-missing"}},
		}},
		Storyboard: map[string]any{"shots": []any{
			map[string]any{"id": "shot-1", "shot": "diagram", "beat_id": "beat-1", "duration_seconds": 5},
		}},
		Production: map[string]any{"mode": "template", "template_id": "missing-template", "style_id": "missing-style", "duration_seconds": 5},
	}
	codes := issueCodes(validateCreative(t.TempDir(), item))
	if !codes["CREATIVE_BEAT_CLAIM_REFERENCE_MISSING"] {
		t.Fatalf("unknown claim references must fail creative validation: %#v", codes)
	}
}

func TestCreativeDurationDecisionRejectsInvalidChoiceAndAcceptsCreatorDecision(t *testing.T) {
	base := creativePackage{Version: creativePackageVersion, Title: "时长决策", Brief: map[string]any{"goal": "验证时长决策"}, Script: map[string]any{"beats": []any{map[string]any{"id": "b1", "narration": "麦地", "duration_seconds": 5}}, "duration_decision": map[string]any{"action": "bad", "label": "无效", "decided_at": "2026-10-31T15:00:00Z"}}, Storyboard: map[string]any{"shots": []any{map[string]any{"id": "s1", "shot": "wide", "beat_id": "b1", "duration_seconds": 5}}}, Production: map[string]any{"mode": "template", "template_id": "missing-template", "style_id": "missing-style", "duration_seconds": 5}}
	codes := issueCodes(validateCreative(t.TempDir(), base))
	if !codes["CREATIVE_DURATION_DECISION_INVALID"] {
		t.Fatalf("invalid duration decision must fail: %#v", codes)
	}
	base.Script["duration_decision"] = map[string]any{"action": "extend_storyboard", "label": "保留完整脚本，后续补足镜头", "note": "人工决定", "decided_at": "2026-10-31T15:00:00Z"}
	codes = issueCodes(validateCreative(t.TempDir(), base))
	if codes["CREATIVE_DURATION_DECISION_INVALID"] || codes["CREATIVE_DURATION_DECISION_LABEL_MISSING"] || codes["CREATIVE_DURATION_DECISION_TIME_MISSING"] {
		t.Fatalf("valid creator decision must pass duration-decision validation: %#v", codes)
	}
}

func TestLegacyCreativePackageGetsStoryDefaults(t *testing.T) {
	root := t.TempDir()
	legacy := map[string]any{
		"version": "himind.video.creative-package.v1", "id": "creative-1", "revision": 1,
		"status": "draft", "title": "旧创意包",
		"brief": map[string]any{"goal": "兼容旧项目"}, "research": map[string]any{"mode": "none", "claims": []any{}, "sources": []any{}},
		"script": map[string]any{"logline": "", "beats": []any{}}, "storyboard": map[string]any{"shots": []any{}},
		"production": map[string]any{"mode": "code", "style_pack": "demo-science", "duration_seconds": 5},
		"approval":   map[string]any{"approved_revision": 0}, "links": map[string]any{"project_id": "", "materialized_revision": 0},
	}
	writeCreativeTestJSON(t, filepath.Join(creativeRoot(root, "creative-1"), "creative.json"), legacy)
	item, err := loadCreative(root, "creative-1")
	if err != nil {
		t.Fatal(err)
	}
	if item.Story == nil || item.Characters == nil || item.Scenes == nil || item.Assets == nil || item.AssetAnchors == nil || item.StoryboardGrid == nil || item.AtelierCanvas == nil || item.AtelierProposals == nil {
		t.Fatalf("legacy package was not normalized: %+v", item)
	}
	if len(asMapSlice(item.Characters["items"])) != 0 || len(asMapSlice(item.Scenes["items"])) != 0 || len(asMapSlice(item.Assets["items"])) != 0 || len(asMapSlice(item.AssetAnchors["items"])) != 0 || numberFloat(item.StoryboardGrid["layout"]) != 9 || asString(item.AtelierCanvas["schema"]) != atelierCanvasSchemaVersion {
		t.Fatalf("legacy package should have empty story objects: %+v", item)
	}
}

func TestWorkflowBindingCreatesRevisionAndClearsApproval(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"title":          "工作流绑定测试",
		"brief":          map[string]any{"goal": "验证工作流版本引用"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	item.Approval = map[string]any{"approved_revision": item.Revision, "approved_by": "test"}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	updated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.update", Params: mustJSON(t, map[string]any{
		"workspace_root":      root,
		"creative_id":         item.ID,
		"expected_updated_at": item.UpdatedAt,
		"section":             "production",
		"value": map[string]any{
			"mode": "code", "style_pack": "demo", "duration_seconds": 20,
			"workflow_binding": map[string]any{
				"workflow_id": "com.himind.workflow.video-test", "version": "1.2.3", "package_digest": strings.Repeat("a", 64),
			},
		},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	updatedItem := updated.(map[string]any)["creative"].(creativePackage)
	if updatedItem.Revision != item.Revision+1 || updatedItem.Status != "draft" || numberFloat(updatedItem.Approval["approved_revision"]) != 0 {
		t.Fatalf("binding update must create a new draft revision and clear approval: %+v", updatedItem)
	}
	if asString(asMap(updatedItem.Production["workflow_binding"])["package_digest"]) != strings.Repeat("a", 64) {
		t.Fatalf("workflow digest reference was not persisted: %#v", updatedItem.Production["workflow_binding"])
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestCreativeV2AcceptsDirectionArraysAndBlocksOpenFeedback(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"title":          "创意方向测试",
		"brief":          map[string]any{"goal": "测试创意机制"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	if item.Version != creativePackageVersion {
		t.Fatalf("new package should use v2, got %s", item.Version)
	}
	directions := []map[string]any{
		{"id": "d1", "title": "方向一", "audience_insight": "洞察一", "single_minded_proposition": "主张一", "narrative_strategy": "策略一", "hook": "钩子一", "status": "selected"},
		{"id": "d2", "title": "方向二", "audience_insight": "洞察二", "single_minded_proposition": "主张二", "narrative_strategy": "策略二", "hook": "钩子二", "status": "rejected"},
	}
	updated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.update", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "section": "directions", "directions": directions,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item = updated.(map[string]any)["creative"].(creativePackage)
	if len(item.Directions) != 2 {
		t.Fatalf("directions not persisted: %+v", item.Directions)
	}
	item.SelectedDirectionID = "d1"
	item.Treatment = map[string]any{"premise": "主张", "opening": "开场", "escalation": "推进", "payoff": "收束"}
	item.ScriptReview = map[string]any{"status": "passed", "blockers": []any{}}
	item.CreativeFeedback = []map[string]any{{"id": "cf1", "target_type": "script", "target_id": "b1", "finding": "需要重写", "severity": "blocker", "status": "open"}}
	codes := issueCodes(validateCreativeDevelopment(item))
	if !codes["CREATIVE_FEEDBACK_OPEN_BLOCKER"] {
		t.Fatalf("expected open feedback blocker, got %#v", codes)
	}
}
