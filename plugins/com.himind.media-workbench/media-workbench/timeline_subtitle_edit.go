package main

import (
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// Caption edits use the application's only Timeline command/undo/save protocol.
// The user supplies a text boundary; no synthetic word timestamps are inferred.
func timelineSplitSubtitle(doc timelineDoc, command timelineCommand) (timelineDoc, []string) {
	ti := timelineTrackIndex(&doc, command.TrackID)
	if ti < 0 || doc.Tracks[ti].Kind != "subtitle" || doc.Tracks[ti].Role == "text" {
		return doc, []string{"CAPTION_TRACK_REQUIRED"}
	}
	ci := timelineClipIndex(&doc.Tracks[ti], command.ClipID)
	if ci < 0 {
		return doc, []string{"CLIP_NOT_FOUND: " + command.ClipID}
	}
	clip := doc.Tracks[ti].Clips[ci]
	if len(command.TextParts) != 2 || strings.TrimSpace(command.TextParts[0]) == "" || strings.TrimSpace(command.TextParts[1]) == "" || command.TextParts[0]+command.TextParts[1] != clip.Text {
		return doc, []string{"CAPTION_TEXT_SPLIT_INVALID"}
	}
	if command.AtFrame >= doc.DurationFrames {
		return doc, []string{"CAPTION_TIME_OUTSIDE_SEQUENCE"}
	}
	next, blockers := timelineBlade(doc, command)
	if len(blockers) > 0 {
		return doc, blockers
	}
	left := timelineClipIndex(&next.Tracks[ti], clip.ID)
	// timelineBlade owns identity, slicing, transitions and keyframe cropping.
	for i := range next.Tracks[ti].Clips {
		part := &next.Tracks[ti].Clips[i]
		if i == left {
			part.Text = command.TextParts[0]
		} else if part.StartFrame == command.AtFrame && part.ID == clip.ID+"-b"+strconv.Itoa(command.AtFrame) {
			part.Text = command.TextParts[1]
		}
	}
	return next, nil
}

func captionMergeMetadata(clip timelineClip) timelineClip {
	clip.ID, clip.Text = "", ""
	clip.StartFrame, clip.DurationFrames = 0, 0
	if clip.Speed <= 0 {
		clip.Speed = 1
	}
	return clip
}

func timelineMergeSubtitles(doc timelineDoc, command timelineCommand) (timelineDoc, []string) {
	ti := timelineTrackIndex(&doc, command.TrackID)
	if ti < 0 || doc.Tracks[ti].Kind != "subtitle" || doc.Tracks[ti].Role == "text" {
		return doc, []string{"CAPTION_TRACK_REQUIRED"}
	}
	track := &doc.Tracks[ti]
	if track.Locked {
		return doc, []string{"TRACK_LOCKED: " + track.ID}
	}
	if len(command.ClipIDs) != 2 || command.ClipIDs[0] == command.ClipIDs[1] {
		return doc, []string{"CAPTION_ADJACENT_REQUIRED"}
	}
	ordered := append([]timelineClip(nil), track.Clips...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].StartFrame < ordered[j].StartFrame })
	index := -1
	for i := 0; i+1 < len(ordered); i++ {
		if ordered[i].ID == command.ClipIDs[0] && ordered[i+1].ID == command.ClipIDs[1] {
			index = i
			break
		}
	}
	if index < 0 {
		return doc, []string{"CAPTION_ADJACENT_REQUIRED"}
	}
	left, right := ordered[index], ordered[index+1]
	if left.Locked || right.Locked {
		return doc, []string{"CLIP_LOCKED"}
	}
	if strings.TrimSpace(left.Text) == "" || strings.TrimSpace(right.Text) == "" {
		return doc, []string{"SUBTITLE_TEXT_REQUIRED"}
	}
	if right.StartFrame < clipEnd(left) {
		return doc, []string{"CAPTION_MERGE_OVERLAP"}
	}
	if clipEnd(right) > doc.DurationFrames {
		return doc, []string{"CAPTION_TIME_OUTSIDE_SEQUENCE"}
	}
	if right.StartFrame > clipEnd(left) && !command.FillGap {
		return doc, []string{"CAPTION_GAP_CONFIRM_REQUIRED"}
	}
	if command.Joiner != "" && command.Joiner != " " && command.Joiner != "\n" {
		return doc, []string{"CAPTION_JOINER_INVALID"}
	}
	// Merging time-dependent effects or incompatible provenance would lose data.
	if left.TransitionIn != nil || left.TransitionOut != nil || right.TransitionIn != nil || right.TransitionOut != nil || (left.Color != nil && len(left.Color.Keyframes) > 0) || (right.Color != nil && len(right.Color.Keyframes) > 0) || !reflect.DeepEqual(captionMergeMetadata(left), captionMergeMetadata(right)) {
		return doc, []string{"CAPTION_MERGE_METADATA_MISMATCH"}
	}
	for _, other := range ordered {
		if other.ID != left.ID && other.ID != right.ID && other.StartFrame < clipEnd(right) && clipEnd(other) > left.StartFrame {
			return doc, []string{"CAPTION_MERGE_OVERLAP"}
		}
	}
	merged := timelineCopyClip(left)
	merged.DurationFrames = clipEnd(right) - left.StartFrame
	merged.Text = left.Text + command.Joiner + right.Text
	clips := make([]timelineClip, 0, len(track.Clips)-1)
	for _, clip := range track.Clips {
		if clip.ID == left.ID {
			clips = append(clips, merged)
		} else if clip.ID != right.ID {
			clips = append(clips, clip)
		}
	}
	track.Clips = clips
	sortTrackClips(track)
	return doc, nil
}
