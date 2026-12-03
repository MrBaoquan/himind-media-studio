package main

import "testing"

func timelineEditFixture() timelineDoc {
	return timelineDoc{
		Schema: "himind.timeline.v1", Revision: 0,
		Timebase: timelineTimebase{Num: 30, Den: 1},
		Canvas:   timelineCanvas{Width: 1080, Height: 1920},
		Tracks: []timelineTrack{{
			ID: "V1", Kind: "video", Index: 1,
			Clips: []timelineClip{
				{ID: "a", MediaID: "m1", TrackID: "V1", StartFrame: 0, DurationFrames: 60, SourceInFrame: 0, SourceOutFrame: 120, Speed: 1},
				{ID: "b", MediaID: "m2", TrackID: "V1", StartFrame: 60, DurationFrames: 60, SourceInFrame: 0, SourceOutFrame: 120, Speed: 1},
			},
		}},
	}
}

func TestTimelineRippleTrimShiftsFollowingClips(t *testing.T) {
	next, blockers := applyTimelineCommands(timelineEditFixture(), []timelineCommand{{Op: "ripple_trim", TrackID: "V1", ClipID: "a", DurationFrames: 40}})
	if len(blockers) > 0 {
		t.Fatalf("blockers: %v", blockers)
	}
	if next.Tracks[0].Clips[0].DurationFrames != 40 || next.Tracks[0].Clips[1].StartFrame != 40 {
		t.Fatalf("unexpected ripple trim: %+v", next.Tracks[0].Clips)
	}
}

func TestTimelineRippleTrimScalesSourceRangeWithPlaybackSpeed(t *testing.T) {
	doc := timelineEditFixture()
	clip := &doc.Tracks[0].Clips[0]
	clip.SourceInFrame = 12
	clip.SourceOutFrame = 132
	clip.Speed = 2

	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "ripple_trim", TrackID: "V1", ClipID: "a", DurationFrames: 70}})
	if len(blockers) > 0 {
		t.Fatalf("2x ripple trim should pass: %v", blockers)
	}
	trimmed := next.Tracks[0].Clips[0]
	if trimmed.DurationFrames != 70 || trimmed.SourceInFrame != 12 || trimmed.SourceOutFrame != 152 || next.Tracks[0].Clips[1].StartFrame != 70 {
		t.Fatalf("2x ripple trim did not keep timeline and source spans aligned: %+v", next.Tracks[0].Clips)
	}
}

func TestTimelineTrimScalesFractionalPlaybackSpeedAndShortening(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
	clip := &doc.Tracks[0].Clips[0]
	clip.SourceInFrame = 10
	clip.SourceOutFrame = 100
	clip.Speed = 1.5

	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim", TrackID: "V1", ClipID: "a", DurationFrames: 59}})
	if len(blockers) > 0 {
		t.Fatalf("fractional-speed trim should pass: %v", blockers)
	}
	trimmed := next.Tracks[0].Clips[0]
	if trimmed.DurationFrames != 59 || trimmed.SourceInFrame != 10 || trimmed.SourceOutFrame != 99 {
		t.Fatalf("fractional-speed trim did not round source span consistently: %+v", trimmed)
	}
}

func TestTimelineRippleTrimBlocksKnownSourceEndAfterSpeedConversion(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
	doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 5}}
	clip := &doc.Tracks[0].Clips[0]
	clip.DurationFrames = 100
	clip.SourceInFrame = 0
	clip.SourceOutFrame = 150
	clip.Speed = 1.5

	_, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "ripple_trim", TrackID: "V1", ClipID: "a", DurationFrames: 101}})
	if len(blockers) == 0 || blockers[0] != "CLIP_SOURCE_RANGE_INVALID: a" {
		t.Fatalf("speed-converted extension beyond the source should block, got %v", blockers)
	}
}

func TestTimelineRollKeepsTotalDuration(t *testing.T) {
	next, blockers := applyTimelineCommands(timelineEditFixture(), []timelineCommand{{Op: "roll", TrackID: "V1", ClipID: "a", DeltaFrames: 10}})
	if len(blockers) > 0 {
		t.Fatalf("blockers: %v", blockers)
	}
	clips := next.Tracks[0].Clips
	if clips[0].DurationFrames != 70 || clips[1].StartFrame != 70 || clips[1].DurationFrames != 50 || clips[1].SourceInFrame != 10 {
		t.Fatalf("unexpected roll: %+v", clips)
	}
	if clipEnd(clips[1]) != 120 {
		t.Fatalf("roll changed total duration: %+v", clips)
	}
}

func TestTimelineSlipChangesSourceOnly(t *testing.T) {
	next, blockers := applyTimelineCommands(timelineEditFixture(), []timelineCommand{{Op: "slip", TrackID: "V1", ClipID: "a", DeltaFrames: 15}})
	if len(blockers) > 0 {
		t.Fatalf("blockers: %v", blockers)
	}
	clip := next.Tracks[0].Clips[0]
	if clip.StartFrame != 0 || clip.DurationFrames != 60 || clip.SourceInFrame != 15 || clip.SourceOutFrame != 135 {
		t.Fatalf("unexpected slip: %+v", clip)
	}
}

func TestTimelineSlidePreservesTrackLength(t *testing.T) {
	next, blockers := applyTimelineCommands(timelineEditFixture(), []timelineCommand{{Op: "slide", TrackID: "V1", ClipID: "b", DeltaFrames: -10}})
	if len(blockers) > 0 {
		t.Fatalf("blockers: %v", blockers)
	}
	clips := next.Tracks[0].Clips
	if clips[0].DurationFrames != 50 || clips[1].StartFrame != 50 || clips[1].DurationFrames != 60 || clipEnd(clips[1]) != 110 {
		t.Fatalf("unexpected slide: %+v", clips)
	}
}

func TestTimelineUpdateClipTransformAndLink(t *testing.T) {
	doc := timelineEditFixture()
	updated := doc.Tracks[0].Clips[0]
	updated.Transform = &timelineTransform{Scale: 1.2, PositionX: 0.1, Fit: "cover"}
	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "update_clip", TrackID: "V1", ClipID: "a", Clip: &updated}})
	if len(blockers) > 0 {
		t.Fatalf("blockers: %v", blockers)
	}
	if next.Tracks[0].Clips[0].Transform == nil || next.Tracks[0].Clips[0].Transform.Scale != 1.2 {
		t.Fatalf("transform not updated: %+v", next.Tracks[0].Clips[0])
	}
	linked, blockers := applyTimelineCommands(next, []timelineCommand{{Op: "link", ClipIDs: []string{"a", "b"}, LinkedGroup: "av-1"}})
	if len(blockers) > 0 {
		t.Fatalf("link blockers: %v", blockers)
	}
	if linked.Tracks[0].Clips[0].LinkedGroup != "av-1" || linked.Tracks[0].Clips[1].LinkedGroup != "av-1" {
		t.Fatalf("link failed: %+v", linked.Tracks[0].Clips)
	}
}

func TestTimelineSubtitleValidation(t *testing.T) {
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1}, Canvas: timelineCanvas{Width: 1080, Height: 1920},
		Tracks: []timelineTrack{{ID: "S1", Kind: "subtitle", Index: 1, Clips: []timelineClip{{ID: "s1", TrackID: "S1", StartFrame: 0, DurationFrames: 30, Text: "你好"}}}},
	}
	if blockers := validateTimeline(doc); len(blockers) > 0 {
		t.Fatalf("subtitle blockers: %v", blockers)
	}
	doc.Tracks[0].Clips[0].Text = ""
	if blockers := validateTimeline(doc); len(blockers) == 0 {
		t.Fatal("empty subtitle text should block")
	}
}

func TestTimelineRetime(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips[0].SourceOutFrame = 60
	speed := 2.0
	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "retime", TrackID: "V1", ClipID: "a", Speed: &speed, Ripple: true}})
	if len(blockers) > 0 {
		t.Fatalf("blockers: %v", blockers)
	}
	clips := next.Tracks[0].Clips
	if clips[0].DurationFrames != 30 || clips[0].Speed != 2 || clips[1].StartFrame != 30 {
		t.Fatalf("unexpected retime: %+v", clips)
	}
}

func TestTimelineTrimRightScalesSourceOutWithPlaybackSpeed(t *testing.T) {
	doc := timelineEditFixture()
	clip := &doc.Tracks[0].Clips[0]
	clip.DurationFrames = 60
	clip.SourceInFrame = 12
	clip.SourceOutFrame = 132
	clip.Speed = 2

	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "right", DeltaFrames: -10}})
	if len(blockers) > 0 {
		t.Fatalf("blockers: %v", blockers)
	}
	trimmed := next.Tracks[0].Clips[0]
	if trimmed.DurationFrames != 50 || trimmed.SourceInFrame != 12 || trimmed.SourceOutFrame != 112 || trimmed.Speed != 2 {
		t.Fatalf("right trim did not preserve source/timeline duration at 2x: %+v", trimmed)
	}
}

func TestTimelineTrimLeftScalesSourceInWithPlaybackSpeed(t *testing.T) {
	doc := timelineEditFixture()
	clip := &doc.Tracks[0].Clips[0]
	clip.DurationFrames = 60
	clip.SourceInFrame = 12
	clip.SourceOutFrame = 132
	clip.Speed = 2

	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "left", DeltaFrames: 10}})
	if len(blockers) > 0 {
		t.Fatalf("blockers: %v", blockers)
	}
	trimmed := next.Tracks[0].Clips[0]
	if trimmed.StartFrame != 10 || trimmed.DurationFrames != 50 || trimmed.SourceInFrame != 32 || trimmed.SourceOutFrame != 132 || trimmed.Speed != 2 {
		t.Fatalf("left trim did not preserve source/timeline duration at 2x: %+v", trimmed)
	}
}

func TestTimelineTrimLeftKeepsSourceOutAtFractionalPlaybackSpeed(t *testing.T) {
	doc := timelineEditFixture()
	clip := &doc.Tracks[0].Clips[0]
	clip.DurationFrames = 60
	clip.SourceInFrame = 10
	clip.SourceOutFrame = 100
	clip.Speed = 1.5

	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "left", DeltaFrames: 1}})
	if len(blockers) > 0 {
		t.Fatalf("fractional-speed left trim should remain within the source range: %v", blockers)
	}
	trimmed := next.Tracks[0].Clips[0]
	if trimmed.StartFrame != 1 || trimmed.DurationFrames != 59 || trimmed.SourceInFrame != 11 || trimmed.SourceOutFrame != 100 || trimmed.Speed != 1.5 {
		t.Fatalf("fractional-speed left trim did not preserve the right source edge: %+v", trimmed)
	}
}

func TestTimelineTrimLeftExtensionKeepsKnownSourceEndAtFractionalPlaybackSpeed(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
	doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 4}}
	clip := &doc.Tracks[0].Clips[0]
	clip.StartFrame = 10
	clip.DurationFrames = 1
	clip.SourceInFrame = 119
	clip.SourceOutFrame = 120
	clip.Speed = 1.4

	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "left", DeltaFrames: -1}})
	if len(blockers) != 0 {
		t.Fatalf("left extension should keep the known source end fixed: %v", blockers)
	}
	trimmed := next.Tracks[0].Clips[0]
	if trimmed.StartFrame != 9 || trimmed.DurationFrames != 2 || trimmed.SourceInFrame != 117 || trimmed.SourceOutFrame != 120 {
		t.Fatalf("left extension did not preserve the source end at fractional speed: %+v", trimmed)
	}
}

func TestTimelineTrimLeftFractionalSpeedKeepsUntouchedSourceEnd(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
	clip := &doc.Tracks[0].Clips[0]
	clip.StartFrame = 10
	clip.DurationFrames = 2
	clip.SourceInFrame = 100
	clip.SourceOutFrame = 103
	clip.Speed = 1.4

	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "left", DeltaFrames: 1}})
	if len(blockers) != 0 {
		t.Fatalf("fractional-speed left trim should pass: %v", blockers)
	}
	trimmed := next.Tracks[0].Clips[0]
	if trimmed.StartFrame != 11 || trimmed.DurationFrames != 1 || trimmed.SourceInFrame != 102 || trimmed.SourceOutFrame != 103 {
		t.Fatalf("left trim changed the untouched source end: %+v", trimmed)
	}
}

func TestTimelineTrimRightUsesTimebaseForKnownVideoSourceEnd(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
	doc.Timebase = timelineTimebase{Num: 30, Den: 1}
	doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", DurationFrames: 100, FPS: "25/1", VideoDurationSeconds: 4}}
	clip := &doc.Tracks[0].Clips[0]
	clip.DurationFrames = 118
	clip.SourceInFrame = 0
	clip.SourceOutFrame = 118

	allowed, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "right", DeltaFrames: 1}})
	if len(blockers) != 0 {
		t.Fatalf("extension within the video source should pass across frame rates: %v", blockers)
	}
	if got := allowed.Tracks[0].Clips[0].SourceOutFrame; got != 119 {
		t.Fatalf("source out = %d, want 119", got)
	}

	clip = &doc.Tracks[0].Clips[0]
	clip.DurationFrames = 120
	clip.SourceOutFrame = 120
	_, blockers = applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "right", DeltaFrames: 1}})
	if len(blockers) == 0 || blockers[0] != "CLIP_SOURCE_RANGE_INVALID: a" {
		t.Fatalf("extension beyond the 4 second source should block, got %v", blockers)
	}
}

func TestTimelineTrimRightUsesExclusiveSourceEndForFractionalDuration(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
	doc.Timebase = timelineTimebase{Num: 30, Den: 1}
	doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 3.96}}
	clip := &doc.Tracks[0].Clips[0]
	clip.DurationFrames = 118
	clip.SourceInFrame = 0
	clip.SourceOutFrame = 118

	allowed, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "right", DeltaFrames: 1}})
	if len(blockers) != 0 {
		t.Fatalf("the final complete frame should remain usable: %v", blockers)
	}
	if got := allowed.Tracks[0].Clips[0].SourceOutFrame; got != 119 {
		t.Fatalf("source out = %d, want exclusive boundary 119", got)
	}

	clip = &doc.Tracks[0].Clips[0]
	clip.DurationFrames = 119
	clip.SourceOutFrame = 119
	_, blockers = applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "right", DeltaFrames: 1}})
	if len(blockers) == 0 || blockers[0] != "CLIP_SOURCE_RANGE_INVALID: a" {
		t.Fatalf("extension into a frame starting after the media end should block, got %v", blockers)
	}
}

func TestTimelineTrimRightUsesTrackSpecificDurationForMixedMedia(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
	doc.Tracks = append(doc.Tracks, timelineTrack{
		ID: "A1", Kind: "audio", Index: 2,
		Clips: []timelineClip{{ID: "audio", MediaID: "m1", TrackID: "A1", StartFrame: 0, DurationFrames: 239, SourceInFrame: 0, SourceOutFrame: 239, Speed: 1}},
	})
	doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 4, AudioDurationSeconds: 8}}
	videoClip := &doc.Tracks[0].Clips[0]
	videoClip.DurationFrames = 120
	videoClip.SourceOutFrame = 120

	_, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "right", DeltaFrames: 1}})
	if len(blockers) == 0 {
		t.Fatal("video extension beyond its 4 second stream should block")
	}

	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "A1", ClipID: "audio", Edge: "right", DeltaFrames: 1}})
	if len(blockers) != 0 {
		t.Fatalf("audio extension within its 8 second stream should pass: %v", blockers)
	}
	if got := next.Tracks[1].Clips[0].SourceOutFrame; got != 240 {
		t.Fatalf("audio source out = %d, want 240", got)
	}

	audio := &doc.Tracks[1].Clips[0]
	audio.DurationFrames = 240
	audio.SourceOutFrame = 240
	_, blockers = applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "A1", ClipID: "audio", Edge: "right", DeltaFrames: 1}})
	if len(blockers) == 0 || blockers[0] != "CLIP_SOURCE_RANGE_INVALID: audio" {
		t.Fatalf("audio extension beyond its 8 second stream should block, got %v", blockers)
	}
}

func TestTimelineTrimRightKeepsUnknownMediaAndImagesCompatible(t *testing.T) {
	tests := []struct {
		name  string
		media timelineMediaRef
	}{
		{name: "unknown duration", media: timelineMediaRef{ID: "m1", Kind: "video", DurationFrames: 90}},
		{name: "image", media: timelineMediaRef{ID: "m1", Kind: "image", VideoDurationSeconds: 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			doc := timelineEditFixture()
			doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
			doc.Media = []timelineMediaRef{test.media}
			doc.Tracks[0].Clips[0].DurationFrames = 120
			doc.Tracks[0].Clips[0].SourceOutFrame = 120
			next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "trim_edge", TrackID: "V1", ClipID: "a", Edge: "right", DeltaFrames: 1}})
			if len(blockers) != 0 {
				t.Fatalf("extension should remain compatible: %v", blockers)
			}
			if got := next.Tracks[0].Clips[0].SourceOutFrame; got != 121 {
				t.Fatalf("source out = %d, want 121", got)
			}
		})
	}
}

func TestTimelineKnownSourceEndBlocksRangeExtendingEdits(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*timelineDoc) timelineCommand
		clipID  string
	}{
		{
			name: "trim",
			prepare: func(doc *timelineDoc) timelineCommand {
				doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
				doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 4}}
				clip := &doc.Tracks[0].Clips[0]
				clip.DurationFrames = 120
				clip.SourceOutFrame = 120
				return timelineCommand{Op: "trim", TrackID: "V1", ClipID: "a", DurationFrames: 121}
			},
			clipID: "a",
		},
		{
			name: "roll",
			prepare: func(doc *timelineDoc) timelineCommand {
				doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 2}}
				doc.Tracks[0].Clips[0].DurationFrames = 60
				doc.Tracks[0].Clips[0].SourceOutFrame = 60
				return timelineCommand{Op: "roll", TrackID: "V1", ClipID: "a", DeltaFrames: 1}
			},
			clipID: "a",
		},
		{
			name: "slip",
			prepare: func(doc *timelineDoc) timelineCommand {
				doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
				doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 4}}
				doc.Tracks[0].Clips[0].SourceOutFrame = 120
				return timelineCommand{Op: "slip", TrackID: "V1", ClipID: "a", DeltaFrames: 1}
			},
			clipID: "a",
		},
		{
			name: "slide",
			prepare: func(doc *timelineDoc) timelineCommand {
				doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 2}}
				prev := &doc.Tracks[0].Clips[0]
				prev.DurationFrames = 60
				prev.SourceOutFrame = 60
				doc.Tracks[0].Clips[1].StartFrame = 60
				doc.Tracks[0].Clips = append(doc.Tracks[0].Clips, timelineClip{
					ID: "c", MediaID: "m2", TrackID: "V1", StartFrame: 120, DurationFrames: 60, SourceOutFrame: 120, Speed: 1,
				})
				return timelineCommand{Op: "slide", TrackID: "V1", ClipID: "b", DeltaFrames: 1}
			},
			clipID: "a",
		},
		{
			name: "insert",
			prepare: func(doc *timelineDoc) timelineCommand {
				doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 4}}
				return timelineCommand{Op: "insert", TrackID: "V1", AtFrame: 120, Clip: &timelineClip{
					ID: "new", MediaID: "m1", TrackID: "V1", DurationFrames: 1, SourceInFrame: 120, SourceOutFrame: 121, Speed: 1,
				}}
			},
			clipID: "new",
		},
		{
			name: "update_clip",
			prepare: func(doc *timelineDoc) timelineCommand {
				doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
				doc.Media = []timelineMediaRef{{ID: "m1", Kind: "video", VideoDurationSeconds: 4}}
				updated := doc.Tracks[0].Clips[0]
				updated.SourceOutFrame = 121
				return timelineCommand{Op: "update_clip", TrackID: "V1", ClipID: "a", Clip: &updated}
			},
			clipID: "a",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			doc := timelineEditFixture()
			command := test.prepare(&doc)
			_, blockers := applyTimelineCommands(doc, []timelineCommand{command})
			if len(blockers) == 0 || blockers[0] != "CLIP_SOURCE_RANGE_INVALID: "+test.clipID {
				t.Fatalf("edit beyond the known source end should block, got %v", blockers)
			}
		})
	}
}

func TestTimelineUpdateClipRejectsNegativeSourceInFrame(t *testing.T) {
	doc := timelineEditFixture()
	doc.Tracks[0].Clips = doc.Tracks[0].Clips[:1]
	updated := doc.Tracks[0].Clips[0]
	updated.SourceInFrame = -1
	_, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "update_clip", TrackID: "V1", ClipID: "a", Clip: &updated}})
	if len(blockers) == 0 || blockers[0] != "CLIP_SOURCE_RANGE_INVALID: a" {
		t.Fatalf("negative source in frame should block update_clip, got %v", blockers)
	}
}

func TestTimelineInsertKeepsUnknownDurationAndImagesCompatible(t *testing.T) {
	for _, media := range []timelineMediaRef{
		{ID: "m1", Kind: "video"},
		{ID: "m1", Kind: "image", VideoDurationSeconds: 4},
	} {
		doc := timelineEditFixture()
		doc.Media = []timelineMediaRef{media}
		_, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "insert", TrackID: "V1", AtFrame: 120, Clip: &timelineClip{
			ID: "new", MediaID: "m1", TrackID: "V1", DurationFrames: 1, SourceInFrame: 120, SourceOutFrame: 121, Speed: 1,
		}}})
		if len(blockers) > 0 {
			t.Fatalf("unknown duration and images should remain compatible, media=%+v blockers=%v", media, blockers)
		}
	}
}
