package main

import (
	"strings"
	"testing"
)

func TestTimelineSceneMusicDucking(t *testing.T) {
	doc := timelineDoc{
		MusicDucking: &timelineMusicDucking{DepthDB: 9, AttackSeconds: 0.1, ReleaseSeconds: 0.35},
		Tracks: []timelineTrack{
			{ID: "A1", Kind: "audio", Role: "narration", Clips: []timelineClip{{StartFrame: 126, DurationFrames: 100}}},
			{ID: "A2", Kind: "audio", Role: "music"},
			{ID: "A3", Kind: "audio", Role: "narration", Muted: true, Clips: []timelineClip{{StartFrame: 15, DurationFrames: 30}}},
		},
	}
	filters, labels := appendTimelineDucking(doc, []string{"[rec]", "[bed]"}, []string{"narration", "music"}, 30, 1)
	if len(filters) != 1 || labels[0] != "[rec]" || labels[1] != "[musicduck1]" || !strings.Contains(filters[0], "4.100000000") || strings.Contains(filters[0], "0.400000000") {
		t.Fatalf("unexpected music controls: %v, %v", filters, labels)
	}
	doc.MusicDucking.DepthDB = 0
	filters, _ = appendTimelineDucking(doc, []string{"[rec]", "[bed]"}, []string{"narration", "music"}, 30, 1)
	if len(filters) != 0 {
		t.Fatalf("zero depth must bypass ducking: %v", filters)
	}
}
