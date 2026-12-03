package main

import (
	"testing"
)

func creativeReviewFixture(t *testing.T) creativePackage {
	t.Helper()
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{
		WorkspaceRoot: root,
		Title:         "雨夜归途",
		CreativeBrief: "让观众理解一次迟到的道歉",
		Brief:         map[string]any{"title": "雨夜归途", "goal": "让观众理解一次迟到的道歉", "duration_seconds": 90, "platform": "douyin"},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	item := asMap(created)["creative"].(creativePackage)
	item.Directions = []map[string]any{
		{"id": "d1", "title": "迟到的人", "audience_insight": "观众都曾错过解释的机会", "single_minded_proposition": "道歉不是洗清自己", "narrative_strategy": "倒叙", "hook": "一通没有接起的电话", "status": "selected", "selection_reason": "最贴近人物内心"},
		{"id": "d2", "title": "雨夜追踪", "audience_insight": "观众喜欢悬念", "single_minded_proposition": "真相会追上人", "narrative_strategy": "追逐", "hook": "陌生号码第三次响起", "status": "proposed"},
	}
	item.SelectedDirectionID = "d1"
	item.Story = map[string]any{
		"logline": "一个总是迟到的人必须在雨夜追上父亲", "want": "赶上最后一班车", "obstacle": "暴雨和旧伤", "stakes": "错过父亲的最后一面", "midpoint_turn": "他发现父亲一直在等他", "next_hook": "车站广播响起父亲的名字", "theme": "迟到与和解",
	}
	item.Treatment = map[string]any{"premise": "雨夜", "opening": "电话", "escalation": "奔跑", "turn": "发现等待", "payoff": "道歉"}
	item.Scenes = map[string]any{"items": []any{
		map[string]any{"id": "s1", "location": "车站", "objective": "接电话", "conflict": "信号断了", "turn": "父亲出现", "result": "两人对视", "value_shift": "从逃避到面对", "emotion": "紧张"},
		map[string]any{"id": "s2", "location": "月台", "objective": "说出道歉", "conflict": "车要开了", "turn": "父亲先开口", "result": "拥抱", "value_shift": "从愧疚到释然", "emotion": "温暖"},
	}}
	item.Script = map[string]any{"beats": []any{
		map[string]any{"id": "b1", "scene_id": "s1", "purpose": "hook", "narration": "电话第三次响起。"},
		map[string]any{"id": "b2", "scene_id": "s2", "purpose": "turn", "narration": "父亲说，我一直都在。"},
	}}
	item.Characters = map[string]any{"items": []any{map[string]any{"id": "c1", "name": "林默", "status": "draft"}}}
	item.Assets = map[string]any{"items": []any{}}
	item.Storyboard = map[string]any{"shots": []any{}}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	return item
}

func TestCreativeReviewRunPersistsFindingsAndScores(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "测试分集", CreativeBrief: "完成一次有阻力的选择", Brief: map[string]any{"title": "测试分集", "goal": "完成一次有阻力的选择"}})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	item := asMap(created)["creative"].(creativePackage)
	result, rpcErr := creativeReviewRunCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	review := asMap(asMap(result)["review"])
	if asString(review["schema"]) != "himind.video.creative-review.v1" {
		t.Fatalf("unexpected review schema: %#v", review)
	}
	if asInt(review["overall_score"]) <= 0 {
		t.Fatalf("expected scored review: %#v", review["scores"])
	}
	if len(asMapSlice(review["blockers"])) == 0 {
		t.Fatal("empty creative should expose blockers")
	}
	updated, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.CreativeFeedback) == 0 {
		t.Fatal("automatic review findings should be persisted as feedback")
	}
}

func TestCreativeReviewPassesFilledDrama(t *testing.T) {
	root := t.TempDir()
	item := creativeReviewFixture(t)
	// creativeReviewFixture uses its own temp root; create a reviewable copy in this root.
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := creativeReviewRunCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	review := asMap(asMap(result)["review"])
	if asString(review["status"]) != "passed" {
		t.Fatalf("expected passed review, got %s blockers=%#v risks=%#v", asString(review["status"]), review["blockers"], review["risks"])
	}
}
