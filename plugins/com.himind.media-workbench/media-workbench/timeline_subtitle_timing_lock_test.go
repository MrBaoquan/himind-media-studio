package main

import (
	"reflect"
	"testing"
)

func TestSubtitleTimingRespectsTrackAndClipLocks(t *testing.T) {
	for _, locked := range []string{"track", "clip"} {
		t.Run(locked, func(t *testing.T) {
			doc := timelineFixture()
			doc.DurationFrames = 300
			doc.Tracks[0].Kind = "subtitle"
			doc.Tracks[0].Clips[0].Text = "原字幕"
			doc.Tracks[0].Locked = locked == "track"
			doc.Tracks[0].Clips[0].Locked = locked == "clip"
			before := cloneTimeline(doc)
			value, rpcErr := timelineSubtitleUpdateCapability(requestInput{Timeline: doc, ClipID: "c1", StartFrame: 1, DurationFrames: 10, Text: "改动字幕"})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			payload := value.(map[string]any)
			code := "TRACK_LOCKED: V1"
			if locked == "clip" {
				code = "CLIP_LOCKED: c1"
			}
			if payload["state"] != "blocked" || !reflect.DeepEqual(payload["blockers"], []string{code}) || !reflect.DeepEqual(doc, before) {
				t.Fatalf("locked subtitle changed: %+v", payload)
			}
		})
	}
}
