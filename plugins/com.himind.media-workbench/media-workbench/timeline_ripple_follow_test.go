package main

import (
	"reflect"
	"testing"
)

func TestRippleDeleteFollowsCaptionsAndEffects(t *testing.T) {
	doc := rippleEdgeFixture(1)
	doc.Tracks[1].Role = "music"
	doc.Tracks = append(doc.Tracks,
		timelineTrack{ID: "S1", Kind: "subtitle", Clips: []timelineClip{
			{ID: "early", TrackID: "S1", StartFrame: 0, DurationFrames: 20, Text: "开头"},
			{ID: "during", TrackID: "S1", StartFrame: 20, DurationFrames: 10, Text: "删掉"},
			{ID: "later", TrackID: "S1", StartFrame: 35, DurationFrames: 10, Text: "后续"},
		}},
		timelineTrack{ID: "A2", Kind: "audio", Role: "sfx", Clips: []timelineClip{
			{ID: "effect", TrackID: "A2", MediaID: "fx", StartFrame: 3, DurationFrames: 35, SourceInFrame: 4, SourceOutFrame: 39, Speed: 1},
		}},
		timelineTrack{ID: "T1", Kind: "subtitle", Role: "text", Clips: []timelineClip{
			{ID: "title", TrackID: "T1", StartFrame: 25, DurationFrames: 25, Text: "标题"},
		}},
	)
	before := cloneTimeline(doc)
	command := timelineCommand{Op: "ripple_delete", TrackID: "V1", ClipID: "target", RippleFollow: true}
	next, blockers := applyTimelineCommands(doc, []timelineCommand{command})
	if len(blockers) != 0 || !reflect.DeepEqual(doc, before) || next.Revision != doc.Revision+1 {
		t.Fatalf("delete failed or mutated input: %v", blockers)
	}
	if next.Tracks[0].Clips[0].StartFrame != 10 || !reflect.DeepEqual(next.Tracks[1], before.Tracks[1]) || !reflect.DeepEqual(next.Tracks[4], before.Tracks[4]) {
		t.Fatal("main track or independently timed tracks lost alignment")
	}
	captions, effects := next.Tracks[2].Clips, next.Tracks[3].Clips
	if len(captions) != 2 || captions[0].DurationFrames != 10 || captions[1].ID != "later" || captions[1].StartFrame != 15 {
		t.Fatalf("unexpected captions: %+v", captions)
	}
	if len(effects) != 2 || effects[0].SourceOutFrame != 11 || effects[1].StartFrame != 10 || effects[1].SourceInFrame != 31 || effects[1].SourceOutFrame != 39 {
		t.Fatalf("unexpected effects: %+v", effects)
	}
	for _, lockedTrack := range []int{2, 3} {
		locked := cloneTimeline(doc)
		locked.Tracks[lockedTrack].Locked = true
		result, blockers := applyTimelineCommands(locked, []timelineCommand{command})
		if len(blockers) != 1 || !reflect.DeepEqual(result, locked) {
			t.Fatalf("locked follower did not reject atomically: %v", blockers)
		}
	}
	command.RippleFollow = false
	result, blockers := applyTimelineCommands(doc, []timelineCommand{command})
	if len(blockers) != 0 || !reflect.DeepEqual(result.Tracks[2:], doc.Tracks[2:]) {
		t.Fatalf("legacy ripple affected followers: %v", blockers)
	}
}
