package main

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func sliceFixture(speed float64) timelineDoc {
	doc := timelineFixture()
	doc.Revision = 7
	doc.Timebase = timelineTimebase{Num: 30000, Den: 1001}
	doc.Tracks[0].Clips[0] = timelineClip{ID: "c1", TrackID: "V1", MediaID: "m1", StartFrame: 10, DurationFrames: 80, SourceInFrame: 100, SourceOutFrame: 100 + int(math.Round(80*speed)), Speed: speed}
	return doc
}

func TestTimelineSliceSourceMappingAcrossEditingRoutes(t *testing.T) {
	for _, speed := range []float64{.25, .5, 1, 1.5, 2, 4} {
		for _, op := range []string{"blade", "insert", "overwrite"} {
			t.Run(fmt.Sprintf("%s/%.2f", op, speed), func(t *testing.T) {
				doc := sliceFixture(speed)
				before := cloneTimeline(doc)
				command := timelineCommand{Op: op, TrackID: "V1", ClipID: "c1", AtFrame: 33}
				if op != "blade" {
					command.Clip = &timelineClip{ID: "new", MediaID: "m2", DurationFrames: 10, SourceOutFrame: 10}
				}
				next, blockers := applyTimelineCommands(doc, []timelineCommand{command})
				if len(blockers) > 0 {
					t.Fatal(blockers)
				}
				clips := next.Tracks[0].Clips
				left, right := clips[0], clips[len(clips)-1]
				wantIn := 100 + int(math.Round(23*speed))
				if left.SourceOutFrame != wantIn || left.DurationFrames != 23 {
					t.Fatalf("left: %+v", left)
				}
				if op == "overwrite" {
					wantIn = 100 + int(math.Round(33*speed))
				}
				if right.SourceInFrame != wantIn || right.SourceOutFrame != before.Tracks[0].Clips[0].SourceOutFrame {
					t.Fatalf("right: %+v", right)
				}
				if op != "overwrite" && left.SourceOutFrame != right.SourceInFrame {
					t.Fatal("source discontinuity")
				}
				if !reflect.DeepEqual(doc, before) {
					t.Fatal("input mutated")
				}
				if b := validateTimeline(next); len(b) > 0 {
					t.Fatal(b)
				}
			})
		}
	}
}

func TestTimelineSlicePreservesEffectsAtEverySurvivingFrame(t *testing.T) {
	for _, op := range []string{"blade", "insert", "overwrite"} {
		t.Run(op, func(t *testing.T) {
			doc := sliceFixture(2)
			clip := &doc.Tracks[0].Clips[0]
			clip.Color = &timelineColor{LUT: "test.cube", Keyframes: []timelineColorKeyframe{{Frame: 0, Brightness: 0, Contrast: 1}, {Frame: 40, Brightness: .4, Contrast: 2}, {Frame: 80, Brightness: .8, Contrast: 1}}}
			clip.Transform = &timelineTransform{Scale: 1, Crop: &timelineCrop{Left: .1}}
			clip.TransitionIn = &timelineTransition{Type: "fade", DurationFrames: 40}
			clip.TransitionOut = &timelineTransition{Type: "fade", DurationFrames: 40}
			before := cloneTimeline(doc)
			command := timelineCommand{Op: op, TrackID: "V1", ClipID: "c1", AtFrame: 33}
			if op != "blade" {
				command.Clip = &timelineClip{ID: "new", MediaID: "m2", DurationFrames: 10, SourceOutFrame: 10}
			}
			next, b := applyTimelineCommands(doc, []timelineCommand{command})
			if len(b) > 0 {
				t.Fatal(b)
			}
			clips := next.Tracks[0].Clips
			left, right := clips[0], clips[len(clips)-1]
			if left.TransitionOut != nil || right.TransitionIn != nil || left.TransitionIn.DurationFrames != 23 || right.TransitionOut == nil {
				t.Fatal("wrong outside/inside transitions")
			}
			offset := 23
			if op == "overwrite" {
				offset = 33
			}
			for _, segment := range []struct {
				clip   timelineClip
				offset int
			}{{left, 0}, {right, offset}} {
				for frame := 0; frame <= segment.clip.DurationFrames; frame++ {
					original := timelineColorAt(before.Tracks[0].Clips[0].Color.Keyframes, frame+segment.offset)
					actual := timelineColorAt(segment.clip.Color.Keyframes, frame)
					if math.Abs(actual.Brightness-original.Brightness) > 1e-10 || math.Abs(actual.Contrast-original.Contrast) > 1e-10 {
						t.Fatalf("effect changed at %d: %+v / %+v", frame, actual, original)
					}
				}
			}
			left.Color.Keyframes[0].Brightness = .9
			left.Transform.Crop.Left = .9
			left.TransitionIn.DurationFrames = 1
			if !reflect.DeepEqual(doc, before) || right.Color.Keyframes[0].Brightness == .9 || right.Transform.Crop.Left == .9 {
				t.Fatal("aliased nested parameters")
			}
		})
	}
}

func TestTimelineSliceFailureIsAtomic(t *testing.T) {
	for _, tc := range []struct {
		name, op, code string
		setup          func(*timelineDoc)
	}{
		{"track lock", "blade", "TRACK_LOCKED", func(d *timelineDoc) { d.Tracks[0].Locked = true }},
		{"clip lock", "blade", "CLIP_LOCKED", func(d *timelineDoc) { d.Tracks[0].Clips[0].Locked = true }},
		{"insert lock", "insert", "CLIP_LOCKED", func(d *timelineDoc) { d.Tracks[0].Clips[0].Locked = true }},
		{"overwrite lock", "overwrite", "CLIP_LOCKED", func(d *timelineDoc) { d.Tracks[0].Clips[0].Locked = true }},
		{"mismatched source", "blade", "CLIP_SOURCE_RANGE_INVALID", func(d *timelineDoc) { d.Tracks[0].Clips[0].SourceOutFrame = 110 }},
		{"generated id collision", "blade", "CLIP_ID_DUPLICATE", func(d *timelineDoc) {
			d.Tracks[0].Clips = append(d.Tracks[0].Clips, timelineClip{ID: "c1-b33", StartFrame: 100, DurationFrames: 10})
		}},
		{"invalid color", "blade", "COLOR_KEYFRAME_ORDER_OR_RANGE_INVALID", func(d *timelineDoc) {
			d.Tracks[0].Clips[0].Color = &timelineColor{Keyframes: []timelineColorKeyframe{{Frame: 40}, {Frame: 20}}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := sliceFixture(2)
			tc.setup(&doc)
			before := cloneTimeline(doc)
			cmd := timelineCommand{Op: tc.op, TrackID: "V1", ClipID: "c1", AtFrame: 33, Clip: &timelineClip{ID: "new", MediaID: "m2", DurationFrames: 10, SourceOutFrame: 10}}
			next, b := applyTimelineCommands(doc, []timelineCommand{cmd})
			if len(b) == 0 || !strings.HasPrefix(b[0], tc.code) {
				t.Fatalf("blockers %v", b)
			}
			if !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(next, before) {
				t.Fatal("failure changed input or result")
			}
		})
	}
	// A second command fails after the first command already edited the copy.
	doc := sliceFixture(2)
	before := cloneTimeline(doc)
	next, b := applyTimelineCommands(doc, []timelineCommand{{Op: "blade", TrackID: "V1", ClipID: "c1", AtFrame: 33}, {Op: "blade", TrackID: "V1", ClipID: "absent", AtFrame: 50}})
	if len(b) == 0 || !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(next, before) {
		t.Fatal("partial batch escaped")
	}
}

func TestTimelineSliceUnrepresentableSourceCutAndText(t *testing.T) {
	doc := sliceFixture(.25)
	doc.Tracks[0].Clips[0].DurationFrames = 4
	doc.Tracks[0].Clips[0].SourceOutFrame = 101
	_, b := applyTimelineCommands(doc, []timelineCommand{{Op: "blade", TrackID: "V1", ClipID: "c1", AtFrame: 11}})
	if len(b) == 0 || !strings.HasPrefix(b[0], "CLIP_SOURCE_CUT_UNREPRESENTABLE") {
		t.Fatal(b)
	}
	doc.Tracks[0].Kind = "subtitle"
	doc.Tracks[0].Role = "text"
	doc.Tracks[0].Clips[0].Text = "Text"
	next, b := applyTimelineCommands(doc, []timelineCommand{{Op: "blade", TrackID: "V1", ClipID: "c1", AtFrame: 11}})
	if len(b) > 0 || len(next.Tracks[0].Clips) != 2 || next.Tracks[0].Clips[1].Text != "Text" {
		t.Fatal(b)
	}
}

func TestTimelineSliceAcceptsLegacySourceHandles(t *testing.T) {
	doc := sliceFixture(2)
	doc.Tracks[0].Clips[0].SourceOutFrame = 900
	next, b := applyTimelineCommands(doc, []timelineCommand{{Op: "blade", TrackID: "V1", ClipID: "c1", AtFrame: 33}})
	if len(b) > 0 {
		t.Fatal(b)
	}
	left, right := next.Tracks[0].Clips[0], next.Tracks[0].Clips[1]
	if left.SourceOutFrame != 146 || right.SourceInFrame != 146 || right.SourceOutFrame != 260 || doc.Tracks[0].Clips[0].SourceOutFrame != 900 {
		t.Fatalf("legacy handle changed active source mapping: %+v", next)
	}
}
