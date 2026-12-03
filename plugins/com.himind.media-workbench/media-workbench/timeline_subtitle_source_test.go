package main

import (
	"reflect"
	"testing"
)

func TestSubtitlePreviewReturnsUnclippedSourceForImportValidation(t *testing.T) {
	doc := timelineFixture()
	doc.DurationFrames = 240
	doc.Timebase = timelineTimebase{Num: 30000, Den: 1001}
	doc.Tracks = []timelineTrack{{ID: "S1", Kind: "subtitle", Role: "caption", Index: 1, Clips: []timelineClip{}}}
	cues := []subtitleCue{{Start: 1.001, End: 2.002, Text: "精确时间"}, {Start: 7, End: 12, Text: "跨序列结尾"}, {Start: 15, End: 16, Text: "序列之后"}}
	result, rpcErr := timelineSubtitleAttachCapability(requestInput{WorkspaceRoot: t.TempDir(), Timeline: doc, Subtitles: cues})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || !reflect.DeepEqual(payload["source_cues"], cues) {
		t.Fatalf("preview must preserve the original source for independent validation: %+v", payload)
	}
	if payload["source_cue_count"] != 3 || payload["cue_count"] != 2 {
		t.Fatalf("legacy attached preview and original source counts must remain distinct: %+v", payload)
	}
	if len(doc.Tracks[0].Clips) != 0 {
		t.Fatal("source-only preview mutated caller timeline")
	}
}
