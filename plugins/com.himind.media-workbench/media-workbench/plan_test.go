package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func readRecipeFixture(t *testing.T, relative string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pluginRoot(), "catalog", "fixtures", filepath.FromSlash(relative)))
	if err != nil {
		t.Fatalf("read fixture %s: %v", relative, err)
	}
	var recipe map[string]any
	if err := json.Unmarshal(raw, &recipe); err != nil {
		t.Fatalf("parse fixture %s: %v", relative, err)
	}
	return recipe
}

func TestPlanFromRecipeCompositionRoundTrip(t *testing.T) {
	recipe := readRecipeFixture(t, "composition/recipe.json")
	plan, err := planFromRecipe(recipe)
	if err != nil {
		t.Fatalf("planFromRecipe: %v", err)
	}
	if issues := validatePlan(plan); len(issues) > 0 {
		t.Fatalf("plan from composition recipe is invalid: %#v", issues)
	}
	if len(plan.Storyboard.Shots) != 1 || plan.Storyboard.Shots[0].Shot != "composition" {
		t.Fatalf("unexpected shots: %#v", plan.Storyboard.Shots)
	}
	data, _ := recipe["data"].(map[string]any)
	compiled, issues := compilePlan(plan, data)
	if len(issues) > 0 {
		t.Fatalf("compile: %#v", issues)
	}
	for _, key := range []string{"template_id", "style_id", "title", "subtitle", "source"} {
		if compiled[key] != recipe[key] {
			t.Errorf("%s mismatch: compiled=%v fixture=%v", key, compiled[key], recipe[key])
		}
	}
	if numberValue(compiled["duration_seconds"]) != numberValue(recipe["duration_seconds"]) {
		t.Errorf("duration mismatch: compiled=%v fixture=%v", compiled["duration_seconds"], recipe["duration_seconds"])
	}
	if !reflect.DeepEqual(compiled["data"], recipe["data"]) {
		t.Errorf("data changed during Plan round-trip")
	}
}

func TestPlanFromRecipeStoryboard(t *testing.T) {
	recipe := readRecipeFixture(t, "storyboard/recipe.json")
	plan, err := planFromRecipe(recipe)
	if err != nil {
		t.Fatalf("planFromRecipe: %v", err)
	}
	if len(plan.Storyboard.Shots) != 4 {
		t.Fatalf("shot count = %d, want 4", len(plan.Storyboard.Shots))
	}
	if issues := validatePlan(plan); len(issues) > 0 {
		t.Fatalf("plan from storyboard recipe is invalid: %#v", issues)
	}
	if total := totalShotSeconds(plan.Storyboard.Shots); total != 19 {
		t.Fatalf("duration = %v, want 19", total)
	}
	compiled, issues := compilePlan(plan, nil)
	if len(issues) > 0 {
		t.Fatalf("compile storyboard: %#v", issues)
	}
	if asString(compiled["template_id"]) != "storyboard" {
		t.Fatalf("template_id = %s, want storyboard", asString(compiled["template_id"]))
	}
	data, _ := compiled["data"].(map[string]any)
	shots, _ := data["storyboard"].([]any)
	if len(shots) != 4 {
		t.Fatalf("compiled storyboard shots = %d, want 4", len(shots))
	}
}

func TestCreativeMaterializationPreservesClaimBeatAndBindingLineage(t *testing.T) {
	creative := creativePackage{
		ID:    "creative-lineage",
		Title: "科普数据链路",
		Brief: map[string]any{
			"title": "科普数据链路", "topic": "合成指标", "goal": "解释合成数据变化",
			"audience": "普通读者", "platform": "短视频", "duration_seconds": 8, "tone": "清楚、克制",
			"constraints": []any{"仅用于流程示例"}, "success_criteria": []any{"来源可追溯"}, "source": "合成资料集",
		},
		Directions: []map[string]any{{
			"id": "direction-data", "title": "数字起笔", "single_minded_proposition": "用可追溯数字讲清变化",
			"narrative_strategy": "先看结果再回到来源", "hook": "指标来到十。", "status": "selected",
		}},
		SelectedDirectionID: "direction-data",
		Treatment:           map[string]any{"premise": "解释一组示例数据", "opening": "先展示结果", "payoff": "回到资料来源"},
		Research: map[string]any{"claims": []any{
			map[string]any{"id": "claim-growth", "text": "合成指标逐年上升", "evidence_refs": []any{"source-a", "source-b"}},
		}},
		Script: map[string]any{"logline": "指标变化必须回到来源理解", "structure": "hook -> evidence -> conclusion", "beats": []any{
			map[string]any{"id": "beat-growth", "claim_refs": []any{"claim-growth"}},
		}},
		Storyboard: map[string]any{"shots": []any{
			map[string]any{"id": "shot-growth", "beat_id": "beat-growth", "shot": "big-number", "duration_seconds": 4, "data_binding": "data", "title": "指标变化", "rationale": "用主数值承接主张", "scene_id": "scene-1", "provider": "programmatic.chart", "prompt": "示例提示", "data": map[string]any{"label": "指标", "value": 10}},
			map[string]any{"id": "shot-compare", "shot": "compare", "duration_seconds": 4, "data_binding": "data", "data": map[string]any{"left": map[string]any{"label": "去年", "value": 8}, "right": map[string]any{"label": "今年", "value": 10}}},
		}},
		Production: map[string]any{"style_id": "tech-blue", "required_data": []any{"指标值"}},
	}

	plan, err := normalizePlan(creativeToPlan(creative))
	if err != nil {
		t.Fatalf("normalize creative plan: %v", err)
	}
	if plan.Brief.Goal != "解释合成数据变化" || plan.Brief.Audience != "普通读者" || plan.Brief.DurationSeconds != 8 || plan.Presentation.Title != creative.Title || plan.Presentation.Source != "合成资料集" {
		t.Fatalf("creative brief fields were not projected into their plan fields: brief=%#v presentation=%#v", plan.Brief, plan.Presentation)
	}
	if plan.Narrative.Thesis != "用可追溯数字讲清变化" || plan.Narrative.Structure != "hook -> evidence -> conclusion" || !reflect.DeepEqual(plan.Narrative.Constraints, []string{"仅用于流程示例"}) {
		t.Fatalf("selected direction and narrative constraints were not projected: %#v", plan.Narrative)
	}
	if len(plan.Narrative.KeyPoints) != 1 || plan.Narrative.KeyPoints[0].ClaimID != "claim-growth" || plan.Narrative.KeyPoints[0].Claim != "合成指标逐年上升" || !reflect.DeepEqual(plan.Narrative.KeyPoints[0].EvidenceRefs, []string{"source-a", "source-b"}) {
		t.Fatalf("research claim provenance was not projected: %#v", plan.Narrative.KeyPoints)
	}
	if len(plan.Storyboard.Shots) != 2 {
		t.Fatalf("shot count = %d, want 2", len(plan.Storyboard.Shots))
	}
	first := plan.Storyboard.Shots[0]
	if first.ID != "shot-growth" || first.BeatID != "beat-growth" || first.Title != "指标变化" || first.Rationale != "用主数值承接主张" || !reflect.DeepEqual(first.ClaimRefs, []string{"claim-growth"}) || first.DataBinding != "data" {
		t.Fatalf("beat, claim, or data binding lineage was lost: %#v", first)
	}

	recipe, issues := compilePlan(plan, nil)
	if len(issues) > 0 {
		t.Fatalf("compile lineage plan: %#v", issues)
	}
	data := asMap(recipe["data"])
	shots := asMapSlice(data["storyboard"])
	if len(shots) != 2 || asString(shots[0]["id"]) != "shot-growth" || asString(shots[0]["beat_id"]) != "beat-growth" || asString(shots[0]["title"]) != "指标变化" || !reflect.DeepEqual(asStringSlice(shots[0]["claim_refs"]), []string{"claim-growth"}) || asString(shots[0]["data_binding"]) != "data" {
		t.Fatalf("compiled recipe dropped lineage metadata: %#v", shots)
	}
}

func TestPlanNormalizeFillsDefaults(t *testing.T) {
	plan, err := normalizePlan(map[string]any{
		"storyboard": map[string]any{
			"shots": []any{map[string]any{"shot": "composition"}},
		},
		"presentation": map[string]any{"title": "测试标题"},
	})
	if err != nil {
		t.Fatalf("normalizePlan: %v", err)
	}
	if plan.Version != planVersion {
		t.Errorf("version = %s", plan.Version)
	}
	if plan.Presentation.StyleID != "tech-blue" {
		t.Errorf("style_id = %s, want tech-blue", plan.Presentation.StyleID)
	}
	if plan.Storyboard.Shots[0].DurationSeconds != 10 {
		t.Errorf("duration = %v, want template default 10", plan.Storyboard.Shots[0].DurationSeconds)
	}
	if plan.Narrative.Structure != "single-shot" {
		t.Errorf("structure = %s", plan.Narrative.Structure)
	}
	if plan.Brief.DurationSeconds != 10 {
		t.Errorf("brief duration = %v", plan.Brief.DurationSeconds)
	}
	if issues := validatePlan(plan); len(issues) > 0 {
		t.Fatalf("normalized plan should be valid: %#v", issues)
	}
}

func TestPlanValidateRejectsUnknownShot(t *testing.T) {
	plan, err := normalizePlan(map[string]any{
		"storyboard": map[string]any{
			"shots": []any{map[string]any{"shot": "does-not-exist", "duration_seconds": 5}},
		},
		"presentation": map[string]any{"title": "坏计划"},
	})
	if err != nil {
		t.Fatalf("normalizePlan: %v", err)
	}
	issues := validatePlan(plan)
	if !hasIssueCode(issues, "plan_shot_not_found") {
		t.Fatalf("expected plan_shot_not_found, got %#v", issues)
	}
}

func TestRecipeCompileComposition(t *testing.T) {
	plan, err := normalizePlan(map[string]any{
		"storyboard": map[string]any{
			"shots": []any{map[string]any{"shot": "composition", "duration_seconds": 8}},
		},
		"presentation": map[string]any{
			"title":    "消费构成",
			"style_id": "tech-blue",
		},
	})
	if err != nil {
		t.Fatalf("normalizePlan: %v", err)
	}
	data := map[string]any{
		"unit": "亿元",
		"categories": []any{
			map[string]any{"label": "交通", "value": 60},
			map[string]any{"label": "住宿", "value": 40},
		},
	}
	recipe, issues := compilePlan(plan, data)
	if len(issues) > 0 {
		t.Fatalf("compile: %#v", issues)
	}
	if asString(recipe["template_id"]) != "composition" {
		t.Fatalf("template_id = %s", asString(recipe["template_id"]))
	}
	if numberValue(recipe["duration_seconds"]) != 8 {
		t.Fatalf("duration = %v", recipe["duration_seconds"])
	}
	if asString(recipe["title"]) != "消费构成" {
		t.Fatalf("title = %s", asString(recipe["title"]))
	}
}

func TestRecipeCompileMultiShotRequiresData(t *testing.T) {
	plan, err := normalizePlan(map[string]any{
		"storyboard": map[string]any{
			"shots": []any{
				map[string]any{"shot": "big-number", "duration_seconds": 3},
				map[string]any{"shot": "compare", "duration_seconds": 4},
			},
		},
		"presentation": map[string]any{"title": "多镜头", "style_id": "tech-blue"},
	})
	if err != nil {
		t.Fatalf("normalizePlan: %v", err)
	}
	_, issues := compilePlan(plan, nil)
	if !hasIssueCode(issues, "compile_shot_data_missing") {
		t.Fatalf("expected compile_shot_data_missing, got %#v", issues)
	}
}

func TestExamplePlansValidate(t *testing.T) {
	files := []string{
		"catalog/examples/plans/composition.plan.json",
		"catalog/examples/plans/flow.plan.json",
		"catalog/examples/plans/route-growth.plan.json",
	}
	for _, relative := range files {
		raw, err := os.ReadFile(filepath.Join(pluginRoot(), filepath.FromSlash(relative)))
		if err != nil {
			t.Errorf("read %s: %v", relative, err)
			continue
		}
		var planMap map[string]any
		if err := json.Unmarshal(raw, &planMap); err != nil {
			t.Errorf("parse %s: %v", relative, err)
			continue
		}
		plan, err := normalizePlan(planMap)
		if err != nil {
			t.Errorf("normalize %s: %v", relative, err)
			continue
		}
		if issues := validatePlan(plan); len(issues) > 0 {
			t.Errorf("%s: %#v", relative, issues)
		}
	}
}

func TestPlanCapabilityPipeline(t *testing.T) {
	rawPlan, err := os.ReadFile(filepath.Join(pluginRoot(), "catalog", "examples", "plans", "composition.plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var planMap map[string]any
	if err := json.Unmarshal(rawPlan, &planMap); err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(map[string]any{"plan": planMap})
	normalized, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.plan.normalize", Params: encoded})
	if rpcErr != nil {
		t.Fatalf("plan.normalize: %s", rpcErr.Message)
	}
	if valid := normalized.(map[string]any)["valid"].(bool); !valid {
		t.Fatalf("normalize result invalid: %#v", normalized)
	}
	validated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.plan.validate", Params: encoded})
	if rpcErr != nil {
		t.Fatalf("plan.validate: %s", rpcErr.Message)
	}
	if valid := validated.(map[string]any)["valid"].(bool); !valid {
		t.Fatalf("validate result invalid: %#v", validated)
	}
	recipe := readRecipeFixture(t, "composition/recipe.json")
	compilePayload, _ := json.Marshal(map[string]any{"plan": planMap, "data": recipe["data"]})
	compiled, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.recipe.compile", Params: compilePayload})
	if rpcErr != nil {
		t.Fatalf("recipe.compile: %s", rpcErr.Message)
	}
	result := compiled.(map[string]any)
	if asString(result["state"]) != "compiled" {
		t.Fatalf("compile state = %v, blockers=%#v", result["state"], result["blockers"])
	}
	compiledRecipe := result["recipe"].(map[string]any)
	if asString(compiledRecipe["template_id"]) != "composition" {
		t.Fatalf("template_id = %s", asString(compiledRecipe["template_id"]))
	}
}

func TestPlanNormalizeRejectsUnknownFields(t *testing.T) {
	_, err := normalizePlan(map[string]any{
		"storyboard": map[string]any{
			"shots": []any{map[string]any{"shot": "composition", "duration_seconds": 5}},
		},
		"presentation": map[string]any{"title": "未知字段测试"},
		"unexpected":   true,
	})
	if err == nil {
		t.Fatal("normalizePlan accepted an unknown top-level field")
	}
}

func TestNumberFloatPointerPreservesExplicitValues(t *testing.T) {
	if got := numberFloatPointer(nil); got != nil {
		t.Fatalf("missing value should stay nil, got %v", *got)
	}
	if got := numberFloatPointer(""); got != nil {
		t.Fatalf("empty value should stay nil, got %v", *got)
	}
	if got := numberFloatPointer("1.25"); got == nil || *got != 1.25 {
		t.Fatalf("numeric string should preserve 1.25, got %#v", got)
	}
	if got := numberFloatPointer(0); got == nil || *got != 0 {
		t.Fatalf("explicit zero should remain an explicit pointer, got %#v", got)
	}
}
