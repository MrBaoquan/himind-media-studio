package main

import (
	"math"
	"reflect"
	"testing"
)

func rippleEdgeFixture(speed float64) timelineDoc {
	doc := timelineFixture()
	doc.Tracks[0].Clips = []timelineClip{
		{ID: "target", MediaID: "m1", TrackID: "V1", StartFrame: 10, DurationFrames: 20, SourceInFrame: 20, SourceOutFrame: 20 + int(math.Round(20*speed)), Speed: speed},
		{ID: "next", MediaID: "m2", TrackID: "V1", StartFrame: 30, DurationFrames: 10, SourceInFrame: 0, SourceOutFrame: 10, Speed: 1},
	}
	doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", DurationFrames: 200, VideoDurationSeconds: 200.0 / 30}}
	doc.Tracks = append(doc.Tracks, timelineTrack{ID: "A1", Kind: "audio", Index: 1, Clips: []timelineClip{{ID: "music", StartFrame: 0, DurationFrames: 100}}})
	return doc
}

func TestRippleEdgesKeepSourceOppositeEdgeAndTimelineAnchor(t *testing.T) {
	for _, tb := range []timelineTimebase{{Num: 25, Den: 1}, {Num: 30, Den: 1}, {Num: 50, Den: 1}, {Num: 30000, Den: 1001}} {
		for _, speed := range []float64{0.5, 1, 1.5, 2} {
			for _, edge := range []string{"left", "right"} {
				for _, delta := range []int{-4, 4} {
					doc := rippleEdgeFixture(speed)
					doc.Timebase = tb
					before := cloneTimeline(doc)
					next, b := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "target", Edge: edge, DeltaFrames: delta, Ripple: true}})
					wantDuration := 20 + delta
					if edge == "left" {
						wantDuration = 20 - delta
					}
					wantIn, wantOut := 20, 20+int(math.Round(float64(wantDuration)*speed))
					if edge == "left" {
						wantOut = before.Tracks[0].Clips[0].SourceOutFrame
						wantIn = wantOut - int(math.Round(float64(wantDuration)*speed))
					}
					if len(b) != 0 {
						t.Fatalf("%+v %.1fx %s %d: %v", tb, speed, edge, delta, b)
					}
					clip := next.Tracks[0].Clips[0]
					if clip.StartFrame != 10 || clip.DurationFrames != wantDuration || clip.SourceInFrame != wantIn || clip.SourceOutFrame != wantOut || next.Tracks[0].Clips[1].StartFrame != 10+wantDuration || !reflect.DeepEqual(next.Tracks[1], before.Tracks[1]) || !reflect.DeepEqual(doc, before) {
						t.Fatalf("bad ripple: %+v", next)
					}
				}
			}
		}
	}
}

func TestNormalEdgesLeaveFollowingTimeWhileRippleClosesGap(t *testing.T) {
	for _, edge := range []string{"left", "right"} {
		delta := -4
		if edge == "left" {
			delta = 4
		}
		next, b := applyTimelineCommands(rippleEdgeFixture(1), []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "target", Edge: edge, DeltaFrames: delta}})
		wantStart := 10
		if edge == "left" {
			wantStart = 14
		}
		if len(b) != 0 || next.Tracks[0].Clips[0].StartFrame != wantStart || next.Tracks[0].Clips[1].StartFrame != 30 {
			t.Fatalf("normal trim rippled: %v %+v", b, next)
		}
	}
}

func TestRippleEdgeAndDurationEntryRespectAllAffectedLocksAndOverlap(t *testing.T) {
	for _, op := range []string{"trim_edge", "ripple_trim"} {
		for _, kind := range []string{"track", "target", "next", "overlap"} {
			doc := rippleEdgeFixture(1)
			switch kind {
			case "track":
				doc.Tracks[0].Locked = true
			case "target":
				doc.Tracks[0].Clips[0].Locked = true
			case "next":
				doc.Tracks[0].Clips[1].Locked = true
			case "overlap":
				doc.Tracks[0].Clips[1].StartFrame = 25
			}
			before := cloneTimeline(doc)
			next, b := applyTimelineCommands(doc, []timelineCommand{{Op: op, TrackID: "V1", ClipID: "target", Edge: "right", DeltaFrames: -4, DurationFrames: 16, Ripple: true}})
			if len(b) == 0 || !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(next, before) {
				t.Fatalf("%s %s escaped: %v %+v", op, kind, b, next)
			}
		}
	}
}

func TestRippleInvalidSourceOrZeroLengthDoesNotMoveFollowers(t *testing.T) {
	for _, command := range []timelineCommand{
		{Op: "trim_edge", TrackID: "V1", ClipID: "target", Edge: "left", DeltaFrames: -30, Ripple: true},
		{Op: "trim_edge", TrackID: "V1", ClipID: "target", Edge: "right", DeltaFrames: 300, Ripple: true},
		{Op: "trim_edge", TrackID: "V1", ClipID: "target", Edge: "right", DeltaFrames: -20, Ripple: true},
	} {
		doc := rippleEdgeFixture(1)
		before := cloneTimeline(doc)
		next, b := applyTimelineCommands(doc, []timelineCommand{command})
		if len(b) == 0 || !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(next, before) {
			t.Fatalf("invalid trim escaped: %v %+v", b, next)
		}
	}
}
