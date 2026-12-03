package main

import (
	"reflect"
	"strings"
	"testing"
)

func captionEditFixture() timelineDoc {
	doc := timelineFixture()
	doc.Revision, doc.DurationFrames = 125, 240
	doc.Tracks[0].Kind = "subtitle"
	doc.Tracks[0].Clips = []timelineClip{
		{ID: "a", TrackID: "V1", StartFrame: 17, DurationFrames: 41, Text: "你好，世界", TextStyle: &timelineTextStyle{FontSize: 44}},
		{ID: "b", TrackID: "V1", StartFrame: 58, DurationFrames: 40, Text: "下一句", TextStyle: &timelineTextStyle{FontSize: 44}},
	}
	doc.Tracks = append(doc.Tracks, timelineTrack{ID: "A1", Kind: "audio", Clips: []timelineClip{{ID: "music", TrackID: "A1", DurationFrames: 240}}})
	return doc
}

func TestCaptionSplitAndMergePreserveTextFramesStyleAndOtherTracks(t *testing.T) {
	for _, frame := range []int{18, 37, 57} {
		doc := captionEditFixture()
		before := cloneTimeline(doc)
		next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "split_subtitle", TrackID: "V1", ClipID: "a", AtFrame: frame, TextParts: []string{"你好，", "世界"}}})
		if len(blockers) > 0 {
			t.Fatal(blockers)
		}
		left, right := next.Tracks[0].Clips[0], next.Tracks[0].Clips[1]
		if left.Text != "你好，" || right.Text != "世界" || left.StartFrame != 17 || clipEnd(left) != frame || right.StartFrame != frame || clipEnd(right) != 58 || next.Revision != 126 {
			t.Fatalf("incorrect split: %+v", next)
		}
		if !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(next.Tracks[1], before.Tracks[1]) || !reflect.DeepEqual(left.TextStyle, before.Tracks[0].Clips[0].TextStyle) {
			t.Fatal("split mutated input, style or other tracks")
		}
		merged, blockers := applyTimelineCommands(next, []timelineCommand{{Op: "merge_subtitles", TrackID: "V1", ClipIDs: []string{left.ID, right.ID}}})
		if len(blockers) > 0 {
			t.Fatal(blockers)
		}
		merged.Revision = before.Revision
		if !reflect.DeepEqual(merged, before) {
			t.Fatalf("split/merge must be lossless: %+v", merged)
		}
	}
}

func TestCaptionSplitGuardsAreAtomic(t *testing.T) {
	tests := []struct {
		name, code string
		edit       func(*timelineDoc, *timelineCommand)
	}{
		{"head", "BLADE_OUTSIDE_CLIP", func(d *timelineDoc, c *timelineCommand) { c.AtFrame = 17 }},
		{"tail", "BLADE_OUTSIDE_CLIP", func(d *timelineDoc, c *timelineCommand) { c.AtFrame = 58 }},
		{"sequence", "CAPTION_TIME_OUTSIDE_SEQUENCE", func(d *timelineDoc, c *timelineCommand) { d.DurationFrames = 37 }},
		{"empty", "CAPTION_TEXT_SPLIT_INVALID", func(d *timelineDoc, c *timelineCommand) { c.TextParts = []string{"", "你好，世界"} }},
		{"changed", "CAPTION_TEXT_SPLIT_INVALID", func(d *timelineDoc, c *timelineCommand) { c.TextParts = []string{"你好", "世界"} }},
		{"track", "TRACK_LOCKED", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Locked = true }},
		{"clip", "CLIP_LOCKED", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Clips[0].Locked = true }},
		{"title", "CAPTION_TRACK_REQUIRED", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Role = "text" }},
		{"missing", "CLIP_NOT_FOUND", func(d *timelineDoc, c *timelineCommand) { c.ClipID = "absent" }},
		{"identity", "CLIP_ID_DUPLICATE", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Clips[1].ID = "a-b37" }},
		{"revision", "REVISION_CONFLICT", func(d *timelineDoc, c *timelineCommand) { c.ExpectedRevision = 124 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := captionEditFixture()
			command := timelineCommand{Op: "split_subtitle", TrackID: "V1", ClipID: "a", AtFrame: 37, TextParts: []string{"你好，", "世界"}}
			tc.edit(&doc, &command)
			before := cloneTimeline(doc)
			next, blockers := applyTimelineCommands(doc, []timelineCommand{command})
			if len(blockers) != 1 || !strings.HasPrefix(blockers[0], tc.code) || !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(next, before) {
				t.Fatalf("not atomic: %v", blockers)
			}
		})
	}
}

func TestCaptionMergeGuardsAndExplicitGap(t *testing.T) {
	tests := []struct {
		name, code string
		edit       func(*timelineDoc, *timelineCommand)
	}{
		{"gap", "CAPTION_GAP_CONFIRM_REQUIRED", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Clips[1].StartFrame += 20 }},
		{"overlap", "CAPTION_MERGE_OVERLAP", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Clips[1].StartFrame-- }},
		{"sequence", "CAPTION_TIME_OUTSIDE_SEQUENCE", func(d *timelineDoc, c *timelineCommand) { d.DurationFrames = 97 }},
		{"order", "CAPTION_ADJACENT_REQUIRED", func(d *timelineDoc, c *timelineCommand) { c.ClipIDs = []string{"b", "a"} }},
		{"duplicate", "CAPTION_ADJACENT_REQUIRED", func(d *timelineDoc, c *timelineCommand) { c.ClipIDs = []string{"a", "a"} }},
		{"track", "TRACK_LOCKED", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Locked = true }},
		{"clip", "CLIP_LOCKED", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Clips[1].Locked = true }},
		{"empty", "SUBTITLE_TEXT_REQUIRED", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Clips[1].Text = " \n" }},
		{"joiner", "CAPTION_JOINER_INVALID", func(d *timelineDoc, c *timelineCommand) { c.Joiner = "," }},
		{"style", "CAPTION_MERGE_METADATA_MISMATCH", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Clips[1].TextStyle.FontSize = 60 }},
		{"source", "CAPTION_MERGE_METADATA_MISMATCH", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Clips[1].SourceArtifactID = "other" }},
		{"transition", "CAPTION_MERGE_METADATA_MISMATCH", func(d *timelineDoc, c *timelineCommand) {
			d.Tracks[0].Clips[0].TransitionOut = &timelineTransition{Type: "fade"}
		}},
		{"title", "CAPTION_TRACK_REQUIRED", func(d *timelineDoc, c *timelineCommand) { d.Tracks[0].Role = "text" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := captionEditFixture()
			command := timelineCommand{Op: "merge_subtitles", TrackID: "V1", ClipIDs: []string{"a", "b"}, Joiner: "\n"}
			tc.edit(&doc, &command)
			before := cloneTimeline(doc)
			next, blockers := applyTimelineCommands(doc, []timelineCommand{command})
			if len(blockers) != 1 || !strings.HasPrefix(blockers[0], tc.code) || !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(next, before) {
				t.Fatalf("not atomic: %v", blockers)
			}
		})
	}
	for _, joiner := range []string{"", " ", "\n"} {
		doc := captionEditFixture()
		doc.Tracks[0].Clips[1].StartFrame += 20
		next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "merge_subtitles", TrackID: "V1", ClipIDs: []string{"a", "b"}, Joiner: joiner, FillGap: true}})
		if len(blockers) != 0 || len(next.Tracks[0].Clips) != 1 || next.Tracks[0].Clips[0].Text != "你好，世界"+joiner+"下一句" || clipEnd(next.Tracks[0].Clips[0]) != 118 {
			t.Fatalf("gap merge: %v %+v", blockers, next)
		}
	}
}

func TestCaptionFailedLaterCommandRollsBackEntireBatch(t *testing.T) {
	doc := captionEditFixture()
	before := cloneTimeline(doc)
	next, blockers := applyTimelineCommands(doc, []timelineCommand{
		{Op: "split_subtitle", TrackID: "V1", ClipID: "a", AtFrame: 37, TextParts: []string{"你好，", "世界"}},
		{Op: "merge_subtitles", TrackID: "V1", ClipIDs: []string{"a", "b"}},
	})
	if len(blockers) == 0 || !reflect.DeepEqual(next, before) || !reflect.DeepEqual(doc, before) {
		t.Fatal("failed batch leaked a partial split")
	}
}
