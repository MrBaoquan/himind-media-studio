package main

import (
	"math"
	"reflect"
	"testing"
)

func TestTimelinePIPUniqueTopLayersPreserveSourceAndInput(t *testing.T) {
	doc := timelineEditFixture()
	base := doc.Tracks[0].Clips[0]
	doc.Media = []timelineMediaRef{{ID: base.MediaID, Width: 3840, Height: 2160}}
	doc.Tracks = append(doc.Tracks, timelineTrack{ID: "V2", Kind: "audio", Index: 8, Locked: true})
	before := cloneTimeline(doc)
	value, rpcErr := timelinePIPCapability(requestInput{Timeline: doc, ClipID: base.ID})
	if rpcErr != nil || value.(map[string]any)["state"] != "ready" {
		t.Fatalf("pip: %v %+v", rpcErr, value)
	}
	first := value.(map[string]any)["timeline"].(timelineDoc)
	if !reflect.DeepEqual(doc, before) || !reflect.DeepEqual(first.Tracks[:2], before.Tracks) {
		t.Fatal("source/input changed")
	}
	track := first.Tracks[2]
	if track.ID != "V3" || track.Index != 9 || track.Clips[0].ID != base.ID+"-pip" {
		t.Fatalf("new track: %+v", track)
	}
	value, rpcErr = timelinePIPCapability(requestInput{Timeline: first, ClipID: base.ID})
	if rpcErr != nil || value.(map[string]any)["state"] != "ready" {
		t.Fatalf("repeat: %v %+v", rpcErr, value)
	}
	second := value.(map[string]any)["timeline"].(timelineDoc)
	if second.Tracks[3].ID != "V4" || second.Tracks[3].Clips[0].ID != base.ID+"-pip-2" {
		t.Fatalf("collision: %+v", second.Tracks[3])
	}
}

func TestTimelinePIPFitsLandscapeAndPortraitWithTopRightMargin(t *testing.T) {
	for _, source := range [][2]int{{3840, 2160}, {1080, 1920}, {320, 180}, {80, 40}} {
		for _, canvas := range []timelineCanvas{{Width: 1920, Height: 1080}, {Width: 1080, Height: 1920}} {
			transform := topRightPictureTransform(source[0], source[1], canvas)
			width := math.Max(2, math.Trunc(float64(source[0])*transform.Scale/2)*2)
			height := math.Max(2, math.Round(float64(source[1])*width/float64(source[0])/2)*2)
			left := float64(canvas.Width)*(.5+transform.PositionX) - width/2
			top := float64(canvas.Height)*(.5+transform.PositionY) - height/2
			if width > .32*float64(canvas.Width)+2 || height > .32*float64(canvas.Height)+2 || math.Abs(top-.04*float64(canvas.Height)) > .01 || math.Abs(left+width-.96*float64(canvas.Width)) > .01 {
				t.Fatalf("bounds: %+v source%v width%.2f height%.2f left%.2f top%.2f", transform, source, width, height, left, top)
			}
		}
	}
}

func TestTimelinePIPPlacementAndLockFailuresDoNotMutate(t *testing.T) {
	doc := timelineEditFixture()
	source := doc.Tracks[0].Clips[0]
	doc.Media = []timelineMediaRef{{ID: source.MediaID, Width: 1920, Height: 1080}}
	value, _ := timelinePIPCapability(requestInput{Timeline: doc, ClipID: source.ID})
	doc = value.(map[string]any)["timeline"].(timelineDoc)
	upper := doc.Tracks[len(doc.Tracks)-1].Clips[0]
	upper.Transform.Rotation = 45
	opacity := .5
	upper.Opacity = &opacity
	doc.Tracks[len(doc.Tracks)-1].Clips[0] = upper
	before := cloneTimeline(doc)
	value, rpcErr := timelinePIPCapability(requestInput{Timeline: doc, ClipID: upper.ID, PIPPlacementOnly: true})
	if rpcErr != nil || value.(map[string]any)["state"] != "ready" {
		t.Fatalf("placement: %v %+v", rpcErr, value)
	}
	placed := value.(map[string]any)["timeline"].(timelineDoc)
	if len(placed.Tracks) != len(doc.Tracks) || placed.Tracks[1].Clips[0].ID != upper.ID || clipOpacity(placed.Tracks[1].Clips[0]) != .5 || !reflect.DeepEqual(doc, before) {
		t.Fatal("placement changed identity/alpha/input")
	}
	for _, mode := range []string{"source-lock", "track-lock", "hidden", "primary-placement", "missing-dimensions"} {
		t.Run(mode, func(t *testing.T) {
			input := cloneTimeline(doc)
			req := requestInput{Timeline: input, ClipID: source.ID}
			switch mode {
			case "source-lock":
				input.Tracks[0].Clips[0].Locked = true
			case "track-lock":
				input.Tracks[0].Locked = true
			case "hidden":
				input.Tracks[0].Muted = true
			case "primary-placement":
				req.PIPPlacementOnly = true
			case "missing-dimensions":
				input.Media = nil
			}
			req.Timeline = input
			before := cloneTimeline(input)
			value, rpcErr := timelinePIPCapability(req)
			if rpcErr != nil || value.(map[string]any)["state"] != "blocked" || !reflect.DeepEqual(input, before) {
				t.Fatalf("must block unchanged: %v %+v", rpcErr, value)
			}
		})
	}
}
