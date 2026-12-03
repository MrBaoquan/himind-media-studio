package main

import (
	"fmt"
	"strings"
)

func timelineRippleFollowers(doc timelineDoc, start, end int) (timelineDoc, []string) {
	for trackIndex, track := range doc.Tracks {
		role := strings.ToLower(strings.TrimSpace(track.Role))
		follows := (track.Kind == "subtitle" && role != "text") ||
			(track.Kind == "audio" && (role == "sfx" || role == "sound"))
		if !follows {
			continue
		}
		clips := make([]timelineClip, 0, len(track.Clips))
		for _, clip := range track.Clips {
			if clipEnd(clip) <= start {
				clips = append(clips, clip)
				continue
			}
			if track.Locked || clip.Locked {
				return doc, []string{"RIPPLE_FOLLOW_LOCKED: " + clip.ID}
			}
			if clip.StartFrame >= end {
				clip.StartFrame -= end - start
				clips = append(clips, clip)
				continue
			}
			if clip.StartFrame < start {
				left, blockers := timelineSliceClip(clip, track.Kind, 0, start-clip.StartFrame)
				if len(blockers) > 0 {
					return doc, blockers
				}
				clips = append(clips, left)
			}
			if clipEnd(clip) > end {
				right, blockers := timelineSliceClip(clip, track.Kind, end-clip.StartFrame, clip.DurationFrames)
				if len(blockers) > 0 {
					return doc, blockers
				}
				right.StartFrame = start
				if clip.StartFrame < start {
					right.ID = fmt.Sprintf("%s-r%d", clip.ID, end)
				}
				clips = append(clips, right)
			}
		}
		doc.Tracks[trackIndex].Clips = clips
		sortTrackClips(&doc.Tracks[trackIndex])
	}
	return doc, nil
}
