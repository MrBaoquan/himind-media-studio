package main

import "fmt"

func timelineOutputFrames(doc timelineDoc) int {
	if doc.DurationFrames > 0 {
		return doc.DurationFrames
	}
	frames := 0
	for _, track := range doc.Tracks {
		for _, clip := range track.Clips {
			frames = max(frames, clipEnd(clip))
		}
	}
	return frames
}

// Clips keep their half-open [start,end) Timeline intervals. Incoming-edge
// dissolves occupy the first N frames of the incoming clip; they never ripple
// later pictures, sound or captions. The model has no transition handles yet,
// so an adjacent outgoing picture is held, rather than consuming unselected
// source frames. A gap blends from black. Standalone outgoing fades stay inside
// their own clip. The final trim enforces the saved sequence duration.
func buildVideoSequence(labels []string, clips []timelineClip, plan []videoCutTransition, num, den, width, height, sequenceFrames int) ([]string, string, int) {
	parts := make([]string, 0, len(labels)*4+3)
	acc := ""
	end := 0
	serial := 0
	appendSegment := func(label string) {
		if acc == "" {
			acc = label
			return
		}
		out := fmt.Sprintf("[vseq%d]", serial)
		serial++
		parts = append(parts, fmt.Sprintf("%s%sconcat=n=2:v=1:a=0%s", acc, label, out))
		acc = out
	}
	appendBlack := func(frames int) {
		if frames <= 0 {
			return
		}
		label := fmt.Sprintf("[vgap%d]", serial)
		serial++
		parts = append(parts, fmt.Sprintf("color=c=black:s=%dx%d:r=%d/%d,trim=end_frame=%d,setpts=PTS-STARTPTS%s", width, height, num, den, frames, label))
		appendSegment(label)
		end += frames
	}
	for i, clip := range clips {
		appendBlack(clip.StartFrame - end)
		incoming := 0
		if clip.TransitionIn != nil && !isVideoCutTransition(clip.TransitionIn) {
			incoming = min(max(0, clip.TransitionIn.DurationFrames), clip.DurationFrames)
		}
		cut := plan[i]
		if cut.effect != "" {
			left, right, out := fmt.Sprintf("[xfl%d]", i), fmt.Sprintf("[xfr%d]", i), fmt.Sprintf("[vx%d]", i)
			parts = append(parts, fmt.Sprintf("%sfps=%d/%d,settb=AVTB%s", acc, num, den, left), fmt.Sprintf("%sfps=%d/%d,settb=AVTB%s", labels[i], num, den, right))
			parts = append(parts, videoCrossfadeFilter(left, right, out, cut.effect, cut.before+cut.after, end-cut.before, num, den))
			acc = out
		} else if incoming > 0 && acc != "" {
			left, right, out := fmt.Sprintf("[xfl%d]", i), fmt.Sprintf("[xfr%d]", i), fmt.Sprintf("[vx%d]", i)
			// Integer-frame padding, then a common timebase for both xfade links.
			parts = append(parts, fmt.Sprintf("%sfps=%d/%d,tpad=stop_mode=clone:stop=%d,trim=end_frame=%d,settb=AVTB%s", acc, num, den, incoming, end+incoming, left))
			parts = append(parts, fmt.Sprintf("%sfps=%d/%d,settb=AVTB%s", labels[i], num, den, right))
			parts = append(parts, videoCrossfadeFilter(left, right, out, "fade", incoming, end, num, den))
			acc = out
		} else {
			label := labels[i]
			if incoming > 0 {
				label = fmt.Sprintf("[vfade%d]", i)
				parts = append(parts, fmt.Sprintf("%sfade=t=in:start_frame=0:nb_frames=%d%s", labels[i], incoming, label))
			}
			appendSegment(label)
		}
		end = clipEnd(clip)
	}
	appendBlack(sequenceFrames - end)
	parts = append(parts, fmt.Sprintf("%sfps=%d/%d,trim=end_frame=%d,setpts=PTS-STARTPTS[vsequence]", acc, num, den, sequenceFrames))
	return parts, "[vsequence]", sequenceFrames
}
