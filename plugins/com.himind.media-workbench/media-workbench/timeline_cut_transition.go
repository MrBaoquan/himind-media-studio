package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
)

//go:embed catalog/timeline-transitions.json
var videoTransitionCatalog []byte

var videoTransitionIDs = func() map[string]bool {
	var groups []struct {
		Effects []struct{ Options []struct{ ID string } }
	}
	if err := json.Unmarshal(videoTransitionCatalog, &groups); err != nil {
		panic(err)
	}
	ids := map[string]bool{}
	for _, group := range groups {
		for _, effect := range group.Effects {
			for _, option := range effect.Options {
				ids[option.ID] = true
			}
		}
	}
	return ids
}()

func isVideoCutTransition(edge *timelineTransition) bool {
	return edge != nil && (edge.Alignment != "" || edge.FromClipID != "")
}

func validVideoCutTransition(edge *timelineTransition, incomingVideo bool) bool {
	if !isVideoCutTransition(edge) {
		return true
	}
	return incomingVideo && videoTransitionIDs[edge.Type] && edge.FromClipID != "" && edge.DurationFrames >= 2 &&
		(edge.Alignment == "start" || edge.Alignment == "center" || edge.Alignment == "end")
}

type videoCutTransition struct {
	effect        string
	before, after int
}

func orderedPictureClips(track *timelineTrack) []timelineClip {
	clips := append([]timelineClip(nil), track.Clips...)
	sort.SliceStable(clips, func(i, j int) bool { return clips[i].StartFrame < clips[j].StartFrame })
	return clips
}

func videoCutTransitionPlan(doc timelineDoc, clips []timelineClip) ([]videoCutTransition, []string) {
	plan := make([]videoCutTransition, len(clips)+1)
	var blockers []string
	for i, right := range clips {
		edge := right.TransitionIn
		if !isVideoCutTransition(edge) || i == 0 {
			continue
		}
		left := clips[i-1]
		// Edits can move or replace either clip. The operation still belongs to
		// the original pair when that exact cut is restored.
		if edge.FromClipID != left.ID || clipEnd(left) != right.StartFrame {
			continue
		}
		cut := videoCutTransition{effect: edge.Type}
		switch edge.Alignment {
		case "center":
			cut.before = edge.DurationFrames / 2
		case "end":
			cut.before = edge.DurationFrames
		}
		cut.after = edge.DurationFrames - cut.before
		if clipSpeed(left) != 1 || clipSpeed(right) != 1 ||
			cut.before > left.DurationFrames-plan[i-1].after || cut.after > right.DurationFrames ||
			!videoTransitionHasHandle(doc, left, cut.after, false) || !videoTransitionHasHandle(doc, right, cut.before, true) {
			blockers = append(blockers, "CUT_TRANSITION_HANDLES: "+right.ID)
			continue
		}
		plan[i] = cut
	}
	return plan, blockers
}

func videoTransitionHasHandle(doc timelineDoc, clip timelineClip, frames int, before bool) bool {
	if frames == 0 {
		return true
	}
	index := timelineMediaRefIndex(doc, clip.MediaID)
	if index >= 0 && doc.Media[index].Kind == "image" {
		return true
	}
	if before {
		return clip.SourceInFrame >= frames
	}
	end := clip.SourceInFrame + clip.DurationFrames + frames
	if clip.SourceOutFrame >= end {
		return true
	}
	if index < 0 {
		return false
	}
	media := doc.Media[index]
	limit := media.DurationFrames
	if media.VideoDurationSeconds > 0 {
		limit = int(math.Floor(media.VideoDurationSeconds*float64(doc.Timebase.Num)/float64(doc.Timebase.Den) + 1e-7))
	}
	return end <= limit
}

func extendVideoTransitionClip(clip timelineClip, before, after int, still bool) timelineClip {
	if before == 0 && after == 0 {
		return clip
	}
	clip = timelineCopyClip(clip)
	end := clip.SourceInFrame + clip.DurationFrames
	if !still {
		clip.SourceInFrame -= before
	}
	clip.SourceOutFrame = end + after
	clip.DurationFrames += before + after
	if clip.Color != nil {
		for i := range clip.Color.Keyframes {
			clip.Color.Keyframes[i].Frame += before
		}
	}
	return clip
}

func videoCrossfadeFilter(left, right, out, effect string, frames, offset, num, den int) string {
	return fmt.Sprintf("%s%sxfade=transition=%s:duration=%.9f:offset=%.9f%s", left, right, effect, float64(frames)*float64(den)/float64(num), float64(offset)*float64(den)/float64(num), out)
}
