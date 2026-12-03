package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestConsecutiveEditsKeepEmptyTrackClipsAsJSONArray(t *testing.T) {
	doc := timelineFixture()
	doc.DurationFrames = 300
	for index, id := range []string{"S1", "S2"} {
		doc.Tracks = append(doc.Tracks, timelineTrack{ID: id, Kind: "subtitle", Role: "caption", Index: index + 1, Clips: []timelineClip{{ID: "caption-" + id, TrackID: id, StartFrame: 15, DurationFrames: 30, Text: "字幕"}}})
	}
	doc.Tracks = append(doc.Tracks, timelineTrack{ID: "S3", Kind: "subtitle", Index: 3, Clips: []timelineClip{}})
	original := cloneTimeline(doc)
	next := doc
	for _, id := range []string{"S1", "S2"} {
		var blockers []string
		next, blockers = applyTimelineCommands(next, []timelineCommand{{Op: "lift", TrackID: id, ClipID: "caption-" + id}})
		if len(blockers) > 0 {
			t.Fatal(blockers)
		}
		data, err := json.Marshal(next)
		if err != nil {
			t.Fatal(err)
		}
		var wire struct {
			Tracks []struct {
				ID    string          `json:"id"`
				Clips json.RawMessage `json:"clips"`
			} `json:"tracks"`
		}
		if err := json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		for _, track := range wire.Tracks {
			if string(track.Clips) == "null" {
				t.Fatalf("after deleting %s, empty track %s must encode clips as []: %s", id, track.ID, data)
			}
		}
	}
	if !reflect.DeepEqual(doc, original) {
		t.Fatal("editing changed the original undo snapshot")
	}
	if len(next.Tracks[1].Clips) != 0 || len(next.Tracks[2].Clips) != 0 {
		t.Fatal("both captions should be deleted")
	}
}

func TestTimelineEditCopyNormalizesLegacyNullClips(t *testing.T) {
	doc := timelineDoc{Tracks: []timelineTrack{{ID: "S1", Kind: "subtitle"}}}
	next := timelineEditCopy(doc)
	if next.Tracks[0].Clips == nil || doc.Tracks[0].Clips != nil {
		t.Fatal("normalize the copied empty track without modifying the source")
	}
}
