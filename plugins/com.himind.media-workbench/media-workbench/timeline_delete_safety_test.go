package main

import (
	"reflect"
	"testing"
)

func deletionFixture() timelineDoc {
	doc := timelineFixture()
	doc.Tracks[0].Clips[0].DurationFrames = 10
	doc.Tracks[0].Clips[0].SourceOutFrame = 10
	for _, c := range []timelineClip{
		{ID: "b", MediaID: "m1", TrackID: "V1", StartFrame: 10, DurationFrames: 10, SourceOutFrame: 10, Speed: 1},
		{ID: "c", MediaID: "m1", TrackID: "V1", StartFrame: 30, DurationFrames: 10, SourceOutFrame: 10, Speed: 1},
	} {
		doc.Tracks[0].Clips = append(doc.Tracks[0].Clips, c)
	}
	doc.Tracks = append(doc.Tracks, timelineTrack{ID: "A1", Kind: "audio", Index: 1, Locked: true, Clips: []timelineClip{{ID: "music", MediaID: "m1", TrackID: "A1", DurationFrames: 100, SourceOutFrame: 100, Speed: 1}}})
	return doc
}

func TestDeleteGapAndRippleHaveExplicitTrackScope(t *testing.T) {
	for _, op := range []string{"lift", "ripple_delete"} {
		doc := deletionFixture()
		before := cloneTimeline(doc)
		next, b := applyTimelineCommands(doc, []timelineCommand{{Op: op, TrackID: "V1", ClipID: "c1"}})
		want := 10
		if op == "ripple_delete" {
			want = 0
		}
		if len(b) != 0 || len(next.Tracks[0].Clips) != 2 || next.Tracks[0].Clips[0].StartFrame != want || !reflect.DeepEqual(next.Tracks[1], before.Tracks[1]) || !reflect.DeepEqual(doc, before) {
			t.Fatalf("%s: %v %+v", op, b, next)
		}
	}
}

func TestDeleteLockedTrackClipAndRippleDownstreamAreAtomic(t *testing.T) {
	for _, op := range []string{"lift", "ripple_delete"} {
		for _, kind := range []string{"track", "target", "downstream"} {
			doc := deletionFixture()
			switch kind {
			case "track":
				doc.Tracks[0].Locked = true
			case "target":
				doc.Tracks[0].Clips[0].Locked = true
			case "downstream":
				doc.Tracks[0].Clips[2].Locked = true
			}
			before := cloneTimeline(doc)
			next, b := applyTimelineCommands(doc, []timelineCommand{{Op: op, TrackID: "V1", ClipID: "c1"}})
			if kind == "downstream" && op == "lift" {
				if len(b) != 0 || next.Tracks[0].Clips[1].StartFrame != 30 {
					t.Fatalf("lift moved downstream: %v %+v", b, next)
				}
				continue
			}
			if len(b) == 0 || !reflect.DeepEqual(next, before) || !reflect.DeepEqual(doc, before) {
				t.Fatalf("%s %s escaped: %v %+v", op, kind, b, next)
			}
		}
	}
}

func TestRippleMultiDeleteKeepsGapAndOtherTracksAndRollsBackWholeBatch(t *testing.T) {
	doc := deletionFixture()
	before := cloneTimeline(doc)
	commands := []timelineCommand{{Op: "ripple_delete", TrackID: "V1", ClipID: "b"}, {Op: "ripple_delete", TrackID: "V1", ClipID: "c1"}}
	next, b := applyTimelineCommands(doc, commands)
	if len(b) != 0 || len(next.Tracks[0].Clips) != 1 || next.Tracks[0].Clips[0].ID != "c" || next.Tracks[0].Clips[0].StartFrame != 10 || !reflect.DeepEqual(next.Tracks[1], before.Tracks[1]) {
		t.Fatalf("bad multi delete: %v %+v", b, next)
	}
	doc.Tracks[0].Clips[0].Locked = true
	before = cloneTimeline(doc)
	next, b = applyTimelineCommands(doc, commands)
	if len(b) == 0 || !reflect.DeepEqual(next, before) || !reflect.DeepEqual(doc, before) {
		t.Fatalf("batch partially applied: %v %+v", b, next)
	}
}

func TestRippleOverlapBlocksBeforeMutationWhileLiftRemainsAvailable(t *testing.T) {
	for _, start := range []int{-5, 5} {
		doc := deletionFixture()
		doc.Tracks[0].Clips = append(doc.Tracks[0].Clips, timelineClip{ID: "overlap", StartFrame: start, DurationFrames: 10})
		before := cloneTimeline(doc)
		next, b := applyTimelineCommands(doc, []timelineCommand{{Op: "ripple_delete", TrackID: "V1", ClipID: "c1"}})
		if len(b) == 0 || b[0] != "CLIP_RIPPLE_OVERLAP: overlap" || !reflect.DeepEqual(next, before) {
			t.Fatalf("overlap escaped: %v %+v", b, next)
		}
		_, b = applyTimelineCommands(doc, []timelineCommand{{Op: "lift", TrackID: "V1", ClipID: "c1"}})
		if len(b) != 0 {
			t.Fatalf("lift blocked: %v", b)
		}
	}
}
