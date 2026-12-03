package main

import (
	"fmt"
	"math"
)

func timelineCopyValue[T any](p *T) *T {
	if p == nil {
		return nil
	}
	value := *p
	return &value
}

func timelineCopyClip(clip timelineClip) timelineClip {
	clip.Transform = timelineCopyValue(clip.Transform)
	if clip.Transform != nil {
		clip.Transform.Crop = timelineCopyValue(clip.Transform.Crop)
	}
	clip.Color = timelineCopyValue(clip.Color)
	if clip.Color != nil {
		clip.Color.Keyframes = append([]timelineColorKeyframe(nil), clip.Color.Keyframes...)
	}
	clip.TransitionIn, clip.TransitionOut = timelineCopyValue(clip.TransitionIn), timelineCopyValue(clip.TransitionOut)
	clip.TextStyle = timelineCopyValue(clip.TextStyle)
	if clip.TextStyle != nil {
		clip.TextStyle.Bold = timelineCopyValue(clip.TextStyle.Bold)
		clip.TextStyle.PositionX, clip.TextStyle.PositionY = timelineCopyValue(clip.TextStyle.PositionX), timelineCopyValue(clip.TextStyle.PositionY)
	}
	return clip
}

// Commands edit tracks only. Snapshot their slices and nested clip parameters
// once so a later failed command cannot mutate input or leak a partial batch.
func timelineEditCopy(doc timelineDoc) timelineDoc {
	doc.Tracks = append([]timelineTrack(nil), doc.Tracks...)
	for ti := range doc.Tracks {
		// The UI contract requires an array even when a track is empty. Appending
		// an empty slice to nil encoded clips as null on the following command.
		clips := make([]timelineClip, len(doc.Tracks[ti].Clips))
		copy(clips, doc.Tracks[ti].Clips)
		doc.Tracks[ti].Clips = clips
		for ci := range doc.Tracks[ti].Clips {
			doc.Tracks[ti].Clips[ci] = timelineCopyClip(doc.Tracks[ti].Clips[ci])
		}
	}
	return doc
}

// Source frames use the Timeline timebase, including when media FPS differs.
// Both sides of a cut share the nearest integer source boundary (ties up).
// This limits boundary error to half a source frame; it is not lossless at
// fractional speeds. Never clamp an unrepresentable cut into a different cut.
func timelineSliceClip(clip timelineClip, kind string, from, to int) (timelineClip, []string) {
	if from < 0 || to > clip.DurationFrames || from >= to {
		return clip, []string{"CLIP_SLICE_INVALID: " + clip.ID}
	}
	part := timelineCopyClip(clip)
	if kind != "subtitle" {
		speed := clipSpeed(clip)
		expected := math.Round(float64(clip.DurationFrames) * speed)
		if math.IsNaN(speed) || math.IsInf(speed, 0) || clip.SourceInFrame < 0 || clip.SourceOutFrame <= clip.SourceInFrame || float64(clip.SourceOutFrame-clip.SourceInFrame) < expected-1 {
			return clip, []string{"CLIP_SOURCE_RANGE_INVALID: " + clip.ID}
		}
		// Older projects retain unused source handles in SourceOutFrame.
		// Crop the used interval without rewriting or rejecting that project.
		usedEnd := min(clip.SourceOutFrame, clip.SourceInFrame+int(expected))
		boundary := func(offset int) int {
			if offset == 0 {
				return clip.SourceInFrame
			}
			if offset == clip.DurationFrames {
				return usedEnd
			}
			return clip.SourceInFrame + int(math.Round(float64(offset)*speed))
		}
		part.SourceInFrame, part.SourceOutFrame = boundary(from), boundary(to)
		if part.SourceInFrame < clip.SourceInFrame || part.SourceOutFrame > clip.SourceOutFrame || part.SourceInFrame >= part.SourceOutFrame {
			return clip, []string{"CLIP_SOURCE_CUT_UNREPRESENTABLE: " + clip.ID}
		}
	}
	part.StartFrame, part.DurationFrames = clip.StartFrame+from, to-from
	if from > 0 {
		part.TransitionIn = nil
	}
	if to < clip.DurationFrames {
		part.TransitionOut = nil
	}
	// Keep only the original outside edges, bounded by the surviving duration.
	for _, edge := range []*timelineTransition{part.TransitionIn, part.TransitionOut} {
		if edge != nil && edge.DurationFrames > part.DurationFrames {
			edge.DurationFrames = part.DurationFrames
		}
	}
	if part.Color != nil && len(part.Color.Keyframes) > 0 {
		keys := clip.Color.Keyframes
		for i, k := range keys {
			if k.Frame < 0 || k.Frame > clip.DurationFrames || (i > 0 && k.Frame <= keys[i-1].Frame) {
				return clip, []string{"COLOR_KEYFRAME_ORDER_OR_RANGE_INVALID: " + clip.ID}
			}
		}
		cropped := []timelineColorKeyframe{timelineColorAt(keys, from)}
		cropped[0].Frame = 0
		for _, k := range keys {
			if k.Frame > from && k.Frame < to {
				k.Frame -= from
				cropped = append(cropped, k)
			}
		}
		last := timelineColorAt(keys, to)
		last.Frame = to - from
		part.Color.Keyframes = append(cropped, last)
	}
	return part, nil
}

// Match the renderer's linear interpolation, including its first segment's
// extrapolation and constant tail. Defaults are resolved before interpolation.
func timelineColorAt(keys []timelineColorKeyframe, frame int) timelineColorKeyframe {
	a, b := keys[len(keys)-1], keys[len(keys)-1]
	for i := 1; i < len(keys); i++ {
		if frame < keys[i].Frame {
			a, b = keys[i-1], keys[i]
			break
		}
	}
	ratio := 0.0
	if a.Frame != b.Frame {
		ratio = float64(frame-a.Frame) / float64(b.Frame-a.Frame)
	}
	value := func(field string) float64 {
		av := colorKeyframeValue(a, field)
		return av + (colorKeyframeValue(b, field)-av)*ratio
	}
	return timelineColorKeyframe{Frame: frame, Brightness: value("brightness"), Contrast: value("contrast"), Saturation: value("saturation"), Gamma: value("gamma")}
}

func timelineSplitClips(clips []timelineClip, kind string, at int) ([]timelineClip, []string) {
	result := make([]timelineClip, 0, len(clips)+1)
	for _, clip := range clips {
		if clip.Locked && clipEnd(clip) > at {
			return nil, []string{"CLIP_LOCKED: " + clip.ID}
		}
		if at > clip.StartFrame && at < clipEnd(clip) {
			left, blockers := timelineSliceClip(clip, kind, 0, at-clip.StartFrame)
			if len(blockers) > 0 {
				return nil, blockers
			}
			right, blockers := timelineSliceClip(clip, kind, at-clip.StartFrame, clip.DurationFrames)
			if len(blockers) > 0 {
				return nil, blockers
			}
			right.ID = fmt.Sprintf("%s-s%d", clip.ID, at)
			result = append(result, left, right)
		} else {
			result = append(result, clip)
		}
	}
	return result, nil
}

func timelineOverwriteClips(clips []timelineClip, kind string, start, end int) ([]timelineClip, []string) {
	result := make([]timelineClip, 0, len(clips)+2)
	for _, clip := range clips {
		if clipEnd(clip) <= start || clip.StartFrame >= end {
			result = append(result, clip)
			continue
		}
		if clip.Locked {
			return nil, []string{"CLIP_LOCKED: " + clip.ID}
		}
		if clip.StartFrame < start {
			left, blockers := timelineSliceClip(clip, kind, 0, start-clip.StartFrame)
			if len(blockers) > 0 {
				return nil, blockers
			}
			result = append(result, left)
		}
		if clipEnd(clip) > end {
			right, blockers := timelineSliceClip(clip, kind, end-clip.StartFrame, clip.DurationFrames)
			if len(blockers) > 0 {
				return nil, blockers
			}
			right.ID = fmt.Sprintf("%s-o%d", clip.ID, end)
			result = append(result, right)
		}
	}
	return result, nil
}
