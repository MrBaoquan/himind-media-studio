package main

import (
	"reflect"
	"testing"
)

func TestTextUpdateLockedTrackCannotBypassInspector(t *testing.T) {
	doc := timelineFixture()
	doc.Tracks[0].Kind = "subtitle"
	doc.Tracks[0].Role = "text"
	doc.Tracks[0].Locked = true
	doc.Tracks[0].Clips[0].Text = "Original title"
	before := cloneTimeline(doc)
	replacement := doc.Tracks[0].Clips[0]
	replacement.Text = "Changed title"
	next, b := applyTimelineCommands(doc, []timelineCommand{{Op: "update_clip", TrackID: "V1", ClipID: "c1", Clip: &replacement}})
	if len(b) == 0 || b[0] != "TRACK_LOCKED: V1" || !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(next, before) {
		t.Fatalf("locked text update escaped: %v %+v", b, next)
	}
}
