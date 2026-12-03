package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func withCharacterGenerationFakes(t *testing.T) {
	t.Helper()
	oldText, oldImage, oldVision, oldLaunch := characterTextGenerate, characterImageGenerateCall, characterVisionDescribeCall, characterGenerationLauncher
	t.Cleanup(func() {
		characterTextGenerate, characterImageGenerateCall, characterVisionDescribeCall, characterGenerationLauncher = oldText, oldImage, oldVision, oldLaunch
	})
	characterTextGenerate = func(capability string, input map[string]any) (map[string]any, error) {
		return map[string]any{
			"text":    `{"name":"沈雾","role":"主角","logline":"失忆的气象观测员","appearance":"二十七岁亚洲女性，黑色短发，银色雨衣","face":"窄长脸，锐利深色眼睛","hair":"及耳黑色短发","body":"修长，直立姿态","wardrobe":"深灰高领衫与银色防水风衣","palette":["银灰","深蓝"],"personality":["冷静","执拗"],"visual_style":"写实电影感角色设定图","consistency_prompt":"同一窄长脸、深色眼睛与黑色短发","negative_prompt":"变脸、长发、笑容夸张、文字、水印","voice_suggestion":{"tone":"低而清晰","pace":"克制","reference":"纪录片旁白","reason":"符合冷静气质"},"license_suggestion":{"type":"original","commercial_use":false,"notes":"需用户确认"},"tags":["悬疑","女性"],"view_directions":{"front":"正面中性站姿","three_quarter":"四十五度中性站姿","side":"侧面中性站姿","back":"背面中性站姿"}}`,
			"service": "custom:test-chat", "model": "chat-test", "usage": map[string]any{"total_tokens": 10},
		}, nil
	}
	characterImageGenerateCall = func(capability string, input map[string]any) (map[string]any, error) {
		outputDir := asString(input["output_dir"])
		name := asString(input["filename"]) + ".png"
		path := filepath.Join(outputDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		data, err := base64StdPNG()
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return nil, err
		}
		return map[string]any{"service_id": "custom:test-image", "model": "image-test", "files": []any{map[string]any{"path": path, "mime_type": "image/png", "sha256": "sha-test", "media_id": "media-test"}}}, nil
	}
	characterVisionDescribeCall = func(capability string, input map[string]any) (map[string]any, error) {
		if capability == "media.ai.describe" {
			return map[string]any{"text": `{"identity_consistency":0.92,"technical_quality":0.88,"framing":"pass","background":"pass","wardrobe_match":0.9,"issues":[],"summary":"身份稳定，构图可用"}`, "model": "vision-test"}, nil
		}
		return nil, nil
	}
	characterGenerationLauncher = func(root, generationID string) {
		if err := runCharacterGeneration(root, generationID); err != nil {
			t.Errorf("runCharacterGeneration: %v", err)
		}
	}
}

func base64StdPNG() ([]byte, error) {
	var value []byte
	err := json.Unmarshal([]byte(`"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl2n9sAAAAASUVORK5CYII="`), &value)
	if err != nil {
		return nil, err
	}
	return value, nil
}

func TestCharacterGenerationRequiresExplicitAcceptBeforeLibraryMutation(t *testing.T) {
	withCharacterGenerationFakes(t)
	root := t.TempDir()
	planned, rpcErr := characterPlanCapability(requestInput{WorkspaceRoot: root, Instruction: "设计一个失忆的气象观测员", TargetViews: []string{"front"}, GenerationMode: "blueprint"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	document := asMap(asMap(planned)["generation"])
	generationID := asString(document["generation_id"])
	if generationID == "" || asString(asMap(document["blueprint"])["name"]) != "沈雾" {
		t.Fatalf("unexpected plan: %#v", planned)
	}
	library, rpcErr := characterLibraryListCapability(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asInt(asMap(library)["total"]) != 0 {
		t.Fatalf("planning must not mutate character library: %#v", library)
	}
	confirmed := true
	generated, rpcErr := characterGenerateCapability(requestInput{WorkspaceRoot: root, GenerationID: generationID, Confirmed: &confirmed})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(generated)["state"]) != "queued" {
		t.Fatalf("generation was not queued: %#v", generated)
	}
	detail, rpcErr := characterGenerationGetCapability(requestInput{WorkspaceRoot: root, GenerationID: generationID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	generatedDocument := asMap(asMap(detail)["generation"])
	if asString(generatedDocument["status"]) != "needs_review" || asString(asMapSlice(generatedDocument["views"])[0]["status"]) != "ready" {
		t.Fatalf("generated view is not waiting for review: %#v", generatedDocument)
	}
	if asInt(asMap(generatedDocument["summary"])["ready"]) != 1 {
		t.Fatalf("summary did not expose ready view: %#v", generatedDocument["summary"])
	}
	accepted, rpcErr := characterGenerationAcceptCapability(requestInput{WorkspaceRoot: root, GenerationID: generationID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(accepted)["state"]) != "adopted" {
		t.Fatalf("generation was not adopted: %#v", accepted)
	}
	character := asMap(asMap(accepted)["character"])
	if asString(character["name"]) != "沈雾" || asInt(asMap(character["coverage"])["percent"]) != 25 {
		t.Fatalf("accepted character is incomplete: %#v", character)
	}
	if asString(asMap(asMap(character["voice_profile"])["suggestion"])["tone"]) != "低而清晰" {
		t.Fatalf("voice suggestion missing: %#v", character["voice_profile"])
	}
	library, rpcErr = characterLibraryListCapability(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asInt(asMap(library)["total"]) != 1 {
		t.Fatalf("accepted character missing from library: %#v", library)
	}
}

func TestCharacterGenerationFallsBackToTextToImageWhenEditRouteIsMissing(t *testing.T) {
	withCharacterGenerationFakes(t)
	root := t.TempDir()
	writeCharacterLibraryTestImage(t, root, "assets/ref.png")
	oldImage := characterImageGenerateCall
	characterImageGenerateCall = func(capability string, input map[string]any) (map[string]any, error) {
		if capability == "media.image.edit" {
			return nil, fmt.Errorf("能力 image.edit 没有可执行的候选服务；路由状态：missing")
		}
		return oldImage(capability, input)
	}
	document := map[string]any{
		"schema": characterGenerationSchema, "generation_id": "character-generation-fallback",
		"character_id": "char-fallback", "target_views": []any{"side"}, "reference_assets": []any{"assets/ref.png"},
		"compiled_prompts": map[string]any{"side": "正侧面角色设定图"}, "blueprint": map[string]any{"appearance": "黑色短发女性", "consistency_prompt": "同一身份"},
		"views": []any{}, "status": "planned",
	}
	if err := writeCharacterGeneration(root, document); err != nil {
		t.Fatal(err)
	}
	if err := runCharacterGeneration(root, "character-generation-fallback"); err != nil {
		t.Fatal(err)
	}
	latest, err := loadCharacterGeneration(root, "character-generation-fallback")
	if err != nil {
		t.Fatal(err)
	}
	if asString(latest["status"]) != "needs_review" {
		t.Fatalf("fallback generation did not reach review: %#v", latest)
	}
	views := asMapSlice(latest["views"])
	ready := false
	for _, view := range views {
		if asString(view["view"]) == "side" && asString(view["status"]) == "ready" {
			ready = true
		}
	}
	if !ready {
		t.Fatalf("fallback view was not generated: %#v", views)
	}
}

func TestCharacterViewRegenerationPreservesOtherAcceptedViews(t *testing.T) {
	withCharacterGenerationFakes(t)
	root := t.TempDir()
	planned, rpcErr := characterPlanCapability(requestInput{WorkspaceRoot: root, Instruction: "设计一个失忆的气象观测员", TargetViews: []string{"front"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	firstID := asString(asMap(asMap(planned)["generation"])["generation_id"])
	confirmed := true
	if _, rpcErr := characterGenerateCapability(requestInput{WorkspaceRoot: root, GenerationID: firstID, Confirmed: &confirmed}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if _, rpcErr := characterGenerationAcceptCapability(requestInput{WorkspaceRoot: root, GenerationID: firstID}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	regenerated, rpcErr := characterViewRegenerateCapability(requestInput{
		WorkspaceRoot: root, GenerationID: firstID, TargetViews: []string{"side"}, Instruction: "侧面稍微转向镜头，保持其余身份特征", Confirmed: &confirmed,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	childID := asString(asMap(asMap(regenerated)["generation"])["generation_id"])
	if childID == "" {
		t.Fatalf("regeneration did not create a child generation: %#v", regenerated)
	}
	accepted, rpcErr := characterGenerationAcceptCapability(requestInput{WorkspaceRoot: root, GenerationID: childID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	character := asMap(asMap(accepted)["character"])
	if asInt(character["revision"]) != 2 {
		t.Fatalf("regeneration acceptance did not create revision 2: %#v", character)
	}
	status := map[string]string{}
	for _, view := range asMapSlice(character["views"]) {
		status[asString(view["view"])] = asString(view["status"])
	}
	if status["front"] != "approved" || status["side"] != "approved" {
		t.Fatalf("regeneration should preserve front and add side: %#v", status)
	}
}

func TestCharacterWardrobeVariantGenerationAdoptsWithoutOverwritingStandardViews(t *testing.T) {
	withCharacterGenerationFakes(t)
	root := t.TempDir()
	writeCharacterLibraryTestImage(t, root, "assets/front.png")
	saved, rpcErr := characterLibrarySaveCapability(requestInput{WorkspaceRoot: root, Character: map[string]any{
		"id": "char-lin", "name": "林澈", "role": "主角", "status": "approved", "continuity_key": "char-lin",
		"appearance": "黑色短发，冷静", "wardrobe": "深蓝风衣",
		"license": map[string]any{"type": "original", "commercial_use": true},
		"views":   []any{map[string]any{"view": "front", "path": "assets/front.png", "status": "approved"}},
	}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	baseRevision := asInt(asMap(asMap(saved)["character"])["revision"])
	planned, rpcErr := characterPlanCapability(requestInput{
		WorkspaceRoot: root, CharacterID: "char-lin", Instruction: "设计一套黑色晚宴礼服，保持脸、发型和体型不变",
		TargetViews: []string{"front"}, GenerationMode: "wardrobe_variant",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	document := asMap(asMap(planned)["generation"])
	if asString(document["mode"]) != "wardrobe_variant" || asString(document["wardrobe_state_id"]) == "" {
		t.Fatalf("wardrobe plan missing mode or state id: %#v", document)
	}
	confirmed := true
	if _, rpcErr = characterGenerateCapability(requestInput{WorkspaceRoot: root, GenerationID: asString(document["generation_id"]), Confirmed: &confirmed}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	detail, rpcErr := characterGenerationGetCapability(requestInput{WorkspaceRoot: root, GenerationID: asString(document["generation_id"])})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	generated := asMap(asMap(detail)["generation"])
	frontReady := false
	for _, view := range asMapSlice(generated["views"]) {
		if asString(view["view"]) == "front" && asString(view["status"]) == "ready" && asString(view["path"]) != "" {
			frontReady = true
		}
	}
	if asString(generated["status"]) != "needs_review" || !frontReady {
		t.Fatalf("wardrobe generation did not produce a reviewable front view: %#v", generated)
	}
	qaRefreshed, rpcErr := characterGenerationQACapability(requestInput{WorkspaceRoot: root, GenerationID: asString(document["generation_id"]), TargetViews: []string{"front"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asInt(asMap(qaRefreshed)["checked"]) != 1 {
		t.Fatalf("expected one refreshed QA view: %#v", qaRefreshed)
	}
	accepted, rpcErr := characterGenerationAcceptCapability(requestInput{WorkspaceRoot: root, GenerationID: asString(document["generation_id"]), TargetViews: []string{"front"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	character := asMap(asMap(accepted)["character"])
	if asInt(character["revision"]) != baseRevision+1 {
		t.Fatalf("wardrobe adoption did not advance character revision: %#v", character["revision"])
	}
	if asString(asMapSlice(character["views"])[0]["path"]) != "assets/front.png" {
		t.Fatalf("wardrobe adoption overwrote standard views: %#v", character["views"])
	}
	states := asMapSlice(character["wardrobe_states"])
	if len(states) != 2 || asString(states[1]["id"]) != asString(document["wardrobe_state_id"]) {
		t.Fatalf("wardrobe state was not added: %#v", states)
	}
	variant := asMap(states[1])
	if asString(variant["status"]) != "approved" || asInt(asMap(variant["coverage"])["percent"]) != 100 || len(asMapSlice(variant["views"])) != 1 {
		t.Fatalf("wardrobe variant coverage/status invalid: %#v", variant)
	}
	if asString(asMap(asMapSlice(variant["views"])[0]["qa"])["state"]) == "" {
		t.Fatalf("wardrobe view QA was not preserved: %#v", variant["views"])
	}
}
