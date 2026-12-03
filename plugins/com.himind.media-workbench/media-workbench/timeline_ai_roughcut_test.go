package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func timelineAIRoughCutFixture() timelineDoc {
	return timelineDoc{
		Schema: "himind.timeline.v1", Revision: 3, Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 300,
		Canvas: timelineCanvas{Width: 1080, Height: 1920},
		Tracks: []timelineTrack{
			{ID: "V1", Kind: "video", Index: 1, Role: "program", Clips: []timelineClip{
				{ID: "clip-a", MediaID: "media-a", TrackID: "V1", StartFrame: 0, DurationFrames: 150, SourceInFrame: 0, SourceOutFrame: 150},
				{ID: "clip-b", MediaID: "media-b", TrackID: "V1", StartFrame: 150, DurationFrames: 150, SourceInFrame: 0, SourceOutFrame: 150},
			}},
			{ID: "S1", Kind: "subtitle", Index: 1, Role: "caption", Clips: []timelineClip{
				{ID: "sub-1", TrackID: "S1", StartFrame: 30, DurationFrames: 30, Text: "第一封信出现了"},
				{ID: "sub-2", TrackID: "S1", StartFrame: 90, DurationFrames: 30, Text: "档案显示七年���失踪"},
				{ID: "sub-3", TrackID: "S1", StartFrame: 180, DurationFrames: 30, Text: "旧居门后有人"},
			}},
		},
		Media: []timelineMediaRef{{ID: "media-a", Kind: "video", URI: "a.mp4", DurationFrames: 300}, {ID: "media-b", Kind: "video", URI: "b.mp4", DurationFrames: 300}},
	}
}

func TestTimelineAIRoughCutPlanSelectsCuesAndAppliesReplacement(t *testing.T) {
	oldText := creativeDraftTextGenerate
	defer func() { creativeDraftTextGenerate = oldText }()
	creativeDraftTextGenerate = func(capability string, input map[string]any) (map[string]any, error) {
		payload := map[string]any{
			"cue_indexes": []any{0, 2}, "padding_seconds": 0.1, "transition": "fade", "transition_frames": 4,
			"reason": "先建立悬念，再切入旧居对峙", "replacements": []any{map[string]any{"cue_index": 2, "media_id": "media-b", "source_in_seconds": 10, "source_out_seconds": 12}}, "warnings": []any{"第三段使用替代素材"},
		}
		encoded, _ := json.Marshal(payload)
		return map[string]any{"text": string(encoded), "service": "test-chat", "model": "mock", "usage": map[string]any{"total_tokens": 20}}, nil
	}
	result, rpcErr := timelineAIRoughCutPlanCapability(requestInput{ProjectID: "project-1", Timeline: timelineAIRoughCutFixture(), Instruction: "保留悬念，选择两段并加短淡入，做成 6 秒", DurationSeconds: 30})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	value := asMap(result)
	if asString(value["state"]) != "ready" {
		t.Fatalf("expected ready plan, got %#v", value)
	}
	plan := asMap(value["plan"])
	preview := asMap(plan["preview"])
	target, ok := preview["target_timeline"].(timelineDoc)
	if !ok {
		t.Fatalf("target timeline missing: %#v", preview)
	}
	if len(target.Tracks) == 0 || len(target.Tracks[0].Clips) != 2 {
		t.Fatalf("expected two roughcut clips, got %#v", target.Tracks)
	}
	if target.Tracks[0].Clips[0].MediaID != "media-a" || target.Tracks[0].Clips[1].MediaID != "media-b" {
		t.Fatalf("replacement media not applied: %#v", target.Tracks[0].Clips)
	}
	if target.Tracks[0].Clips[0].TransitionIn != nil || target.Tracks[0].Clips[1].TransitionIn == nil {
		t.Fatal("expected transition on the second selected clip")
	}
	if asInt(plan["base_revision"]) != 3 {
		t.Fatalf("base revision lost: %#v", plan)
	}
	if len(asMapSlice(preview["selected"])) != 2 {
		t.Fatalf("expected two selected cues: %#v", preview["selected"])
	}
	if asString(asMap(plan["apply"])["adapter"]) != "timeline.replace" {
		t.Fatal("wrong apply adapter")
	}
	if warnings := timelineAIStringSlice(plan["warnings"]); !containsAny(strings.Join(warnings, " "), []string{"目标 6.0 秒"}) {
		t.Fatalf("instruction duration should override toolbar target: %#v", warnings)
	}
	if len(target.Markers) != 1 || asString(target.Markers[0]["kind"]) != "ai-roughcut" {
		t.Fatalf("missing AI roughcut marker: %#v", target.Markers)
	}
}

func TestTimelineAIRoughCutPlanBlocksWithoutTranscripts(t *testing.T) {
	doc := timelineAIRoughCutFixture()
	doc.Tracks = doc.Tracks[:1]
	result, rpcErr := timelineAIRoughCutPlanCapability(requestInput{Timeline: doc, Instruction: "按情绪剪"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(asMap(result)["state"]) != "blocked" {
		t.Fatalf("expected blocked without transcript, got %#v", result)
	}
}
