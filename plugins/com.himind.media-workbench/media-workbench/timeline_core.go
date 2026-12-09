package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type timelineTimebase struct {
	Num int `json:"num"`
	Den int `json:"den"`
}

type timelineCanvas struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type timelineCrop struct {
	Left   float64 `json:"left,omitempty"`
	Right  float64 `json:"right,omitempty"`
	Top    float64 `json:"top,omitempty"`
	Bottom float64 `json:"bottom,omitempty"`
}

type timelineTransform struct {
	Scale     float64       `json:"scale,omitempty"`
	PositionX float64       `json:"position_x,omitempty"`
	PositionY float64       `json:"position_y,omitempty"`
	Rotation  float64       `json:"rotation,omitempty"`
	Fit       string        `json:"fit,omitempty"`
	Crop      *timelineCrop `json:"crop,omitempty"`
}

type timelineColor struct {
	Brightness float64                 `json:"brightness,omitempty"`
	Contrast   float64                 `json:"contrast,omitempty"`
	Saturation float64                 `json:"saturation,omitempty"`
	Gamma      float64                 `json:"gamma,omitempty"`
	LUT        string                  `json:"lut,omitempty"`
	Keyframes  []timelineColorKeyframe `json:"keyframes,omitempty"`
}

type timelineColorKeyframe struct {
	Frame      int     `json:"frame"`
	Brightness float64 `json:"brightness,omitempty"`
	Contrast   float64 `json:"contrast,omitempty"`
	Saturation float64 `json:"saturation,omitempty"`
	Gamma      float64 `json:"gamma,omitempty"`
}

type timelineTransition struct {
	Type           string `json:"type"`
	DurationFrames int    `json:"duration_frames,omitempty"`
	Alignment      string `json:"alignment,omitempty"`
	FromClipID     string `json:"from_clip_id,omitempty"`
}

type timelineClip struct {
	ID               string              `json:"id"`
	MediaID          string              `json:"media_id,omitempty"`
	TrackID          string              `json:"track_id"`
	StartFrame       int                 `json:"start_frame"`
	DurationFrames   int                 `json:"duration_frames"`
	SourceInFrame    int                 `json:"source_in_frame,omitempty"`
	SourceOutFrame   int                 `json:"source_out_frame,omitempty"`
	Speed            float64             `json:"speed,omitempty"`
	LinkedGroup      string              `json:"linked_group,omitempty"`
	Locked           bool                `json:"locked,omitempty"`
	Text             string              `json:"text,omitempty"`
	TextStyle        *timelineTextStyle  `json:"text_style,omitempty"`
	Transform        *timelineTransform  `json:"transform,omitempty"`
	Color            *timelineColor      `json:"color,omitempty"`
	TransitionIn     *timelineTransition `json:"transition_in,omitempty"`
	TransitionOut    *timelineTransition `json:"transition_out,omitempty"`
	VolumeDB         float64             `json:"volume_db,omitempty"`
	Opacity          *float64            `json:"opacity,omitempty"`
	SourceCreativeID string              `json:"source_creative_id,omitempty"`
	SourceSceneID    string              `json:"source_scene_id,omitempty"`
	SourceShotID     string              `json:"source_shot_id,omitempty"`
	SourceTakeID     string              `json:"source_take_id,omitempty"`
	SourceAssetID    string              `json:"source_asset_id,omitempty"`
	SourceAnchorID   string              `json:"source_anchor_id,omitempty"`
	SourceArtifactID string              `json:"source_artifact_id,omitempty"`
}

type timelineMediaRef struct {
	ID                   string   `json:"id"`
	Kind                 string   `json:"kind"`
	URI                  string   `json:"uri"`
	ProxyURI             string   `json:"proxy_uri,omitempty"`
	SHA256               string   `json:"sha256,omitempty"`
	DurationFrames       int      `json:"duration_frames,omitempty"`
	VideoDurationSeconds float64  `json:"video_duration_seconds,omitempty"`
	AudioDurationSeconds float64  `json:"audio_duration_seconds,omitempty"`
	Width                int      `json:"width,omitempty"`
	Height               int      `json:"height,omitempty"`
	FPS                  string   `json:"fps,omitempty"`
	ColorSpace           string   `json:"color_space,omitempty"`
	License              string   `json:"license,omitempty"`
	SourceAssetID        string   `json:"source_asset_id,omitempty"`
	SourceManifestRef    string   `json:"source_manifest_ref,omitempty"`
	SourceManifestRefs   []string `json:"source_manifest_refs,omitempty"`
	RightsStatus         string   `json:"rights_status,omitempty"`
	CommercialUse        *bool    `json:"commercial_use,omitempty"`
}

type timelineTrack struct {
	FontFamily string         `json:"font_family,omitempty"`
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Index      int            `json:"index"`
	Role       string         `json:"role,omitempty"`
	Height     int            `json:"height,omitempty"`
	Name       string         `json:"name,omitempty"`
	Color      string         `json:"color,omitempty"`
	VolumeDB   float64        `json:"volume_db,omitempty"`
	Muted      bool           `json:"muted"`
	Solo       bool           `json:"solo,omitempty"`
	Locked     bool           `json:"locked"`
	Clips      []timelineClip `json:"clips"`
}

type timelineDoc struct {
	Schema         string                `json:"schema"`
	Revision       int                   `json:"revision"`
	Timebase       timelineTimebase      `json:"timebase"`
	DurationFrames int                   `json:"duration_frames"`
	Canvas         timelineCanvas        `json:"canvas"`
	Tracks         []timelineTrack       `json:"tracks"`
	Media          []timelineMediaRef    `json:"media,omitempty"`
	Markers        []map[string]any      `json:"markers,omitempty"`
	MusicDucking   *timelineMusicDucking `json:"music_ducking,omitempty"`
}

type timelineCommand struct {
	FontFamily       *string       `json:"font_family,omitempty"`
	CommandID        string        `json:"command_id,omitempty"`
	Op               string        `json:"op"`
	ExpectedRevision int           `json:"expected_revision,omitempty"`
	TrackID          string        `json:"track_id,omitempty"`
	ClipID           string        `json:"clip_id,omitempty"`
	AtFrame          int           `json:"at_frame,omitempty"`
	Clip             *timelineClip `json:"clip,omitempty"`
	Edge             string        `json:"edge,omitempty"`
	DurationFrames   int           `json:"duration_frames,omitempty"`
	DeltaFrames      int           `json:"delta_frames,omitempty"`
	Ripple           bool          `json:"ripple,omitempty"`
	RippleFollow     bool          `json:"ripple_follow,omitempty"`
	LinkedGroup      string        `json:"linked_group,omitempty"`
	ClipIDs          []string      `json:"clip_ids,omitempty"`
	TextParts        []string      `json:"text_parts,omitempty"`
	Joiner           string        `json:"joiner,omitempty"`
	FillGap          bool          `json:"fill_gap,omitempty"`
	Speed            *float64      `json:"speed,omitempty"`
	TrackKind        string        `json:"track_kind,omitempty"`
	TrackRole        string        `json:"track_role,omitempty"`
	Muted            *bool         `json:"muted,omitempty"`
	Solo             *bool         `json:"solo,omitempty"`
	Locked           *bool         `json:"locked,omitempty"`
	Height           *int          `json:"height,omitempty"`
	TrackName        string        `json:"track_name,omitempty"`
	TrackColor       string        `json:"track_color,omitempty"`
	TargetIndex      int           `json:"target_index,omitempty"`
	TrackVolumeDB    *float64      `json:"track_volume_db,omitempty"`
}

func clipEnd(clip timelineClip) int { return clip.StartFrame + clip.DurationFrames }

func timelineTrackIndex(doc *timelineDoc, trackID string) int {
	for index := range doc.Tracks {
		if doc.Tracks[index].ID == trackID {
			return index
		}
	}
	return -1
}

func timelineClipIndex(track *timelineTrack, clipID string) int {
	for index := range track.Clips {
		if track.Clips[index].ID == clipID {
			return index
		}
	}
	return -1
}

func sortTrackClips(track *timelineTrack) {
	sort.SliceStable(track.Clips, func(left, right int) bool {
		if track.Clips[left].StartFrame == track.Clips[right].StartFrame {
			return track.Clips[left].ID < track.Clips[right].ID
		}
		return track.Clips[left].StartFrame < track.Clips[right].StartFrame
	})
}

func applyTimelineCommands(doc timelineDoc, commands []timelineCommand) (timelineDoc, []string) {
	original := doc
	doc = timelineEditCopy(doc)
	if doc.Schema == "" {
		doc.Schema = "himind.timeline.v1"
	}
	revision := doc.Revision
	for _, command := range commands {
		if command.ExpectedRevision > 0 && command.ExpectedRevision != revision {
			return original, []string{fmt.Sprintf("REVISION_CONFLICT: expected %d, current %d", command.ExpectedRevision, revision)}
		}
		next, blockers := applyTimelineCommand(doc, command)
		if len(blockers) > 0 {
			return original, blockers
		}
		doc = next
		revision++
		doc.Revision = revision
	}
	return doc, nil
}

func applyTimelineCommand(doc timelineDoc, command timelineCommand) (timelineDoc, []string) {
	switch command.Op {
	case "blade":
		return timelineBlade(doc, command)
	case "split_subtitle":
		return timelineSplitSubtitle(doc, command)
	case "merge_subtitles":
		return timelineMergeSubtitles(doc, command)
	case "lift":
		return timelineLift(doc, command, false)
	case "ripple_delete":
		return timelineLift(doc, command, true)
	case "insert":
		return timelineInsert(doc, command, false)
	case "overwrite":
		return timelineInsert(doc, command, true)
	case "trim_edge":
		return timelineTrimEdge(doc, command)
	case "trim", "ripple_trim":
		return timelineTrim(doc, command, command.Op == "ripple_trim" || command.Ripple)
	case "roll":
		return timelineRoll(doc, command)
	case "slip":
		return timelineSlip(doc, command)
	case "slide":
		return timelineSlide(doc, command)
	case "move":
		return timelineMove(doc, command)
	case "retime":
		return timelineRetime(doc, command)
	case "update_clip":
		return timelineUpdateClip(doc, command)
	case "link", "unlink":
		return timelineLink(doc, command)
	case "add_track":
		return timelineAddTrack(doc, command)
	case "remove_track":
		return timelineRemoveTrack(doc, command)
	case "set_track_state":
		return timelineSetTrackState(doc, command)
	case "set_track_font":
		return timelineSetTrackFont(doc, command)
	case "set_track_height":
		return timelineSetTrackHeight(doc, command)
	case "reorder_track":
		return timelineReorderTrack(doc, command)
	default:
		return doc, []string{"UNKNOWN_COMMAND: " + command.Op}
	}
}

func timelineBlade(doc timelineDoc, command timelineCommand) (timelineDoc, []string) {
	trackIndex := timelineTrackIndex(&doc, command.TrackID)
	if trackIndex < 0 {
		return doc, []string{"TRACK_NOT_FOUND: " + command.TrackID}
	}
	track := &doc.Tracks[trackIndex]
	if track.Locked {
		return doc, []string{"TRACK_LOCKED: " + track.ID}
	}
	clipIndex := timelineClipIndex(track, command.ClipID)
	if clipIndex < 0 {
		return doc, []string{"CLIP_NOT_FOUND: " + command.ClipID}
	}
	clip := track.Clips[clipIndex]
	if clip.Locked {
		return doc, []string{"CLIP_LOCKED: " + clip.ID}
	}
	if command.AtFrame <= clip.StartFrame || command.AtFrame >= clipEnd(clip) {
		return doc, []string{"BLADE_OUTSIDE_CLIP: " + clip.ID}
	}
	leftDuration := command.AtFrame - clip.StartFrame
	left, blockers := timelineSliceClip(clip, track.Kind, 0, leftDuration)
	if len(blockers) > 0 {
		return doc, blockers
	}
	right, blockers := timelineSliceClip(clip, track.Kind, leftDuration, clip.DurationFrames)
	if len(blockers) > 0 {
		return doc, blockers
	}
	right.ID = fmt.Sprintf("%s-b%d", clip.ID, command.AtFrame)
	if timelineClipIndex(track, right.ID) >= 0 {
		return doc, []string{"CLIP_ID_DUPLICATE: " + right.ID}
	}
	track.Clips[clipIndex] = left
	track.Clips = append(track.Clips, right)
	sortTrackClips(track)
	return doc, nil
}

func timelineLift(doc timelineDoc, command timelineCommand, ripple bool) (timelineDoc, []string) {
	trackIndex := timelineTrackIndex(&doc, command.TrackID)
	if trackIndex < 0 {
		return doc, []string{"TRACK_NOT_FOUND: " + command.TrackID}
	}
	track := &doc.Tracks[trackIndex]
	clipIndex := timelineClipIndex(track, command.ClipID)
	if clipIndex < 0 {
		return doc, []string{"CLIP_NOT_FOUND: " + command.ClipID}
	}
	clip := track.Clips[clipIndex]
	if track.Locked {
		return doc, []string{"TRACK_LOCKED: " + track.ID}
	}
	if clip.Locked {
		return doc, []string{"CLIP_LOCKED: " + clip.ID}
	}
	if ripple {
		for _, other := range track.Clips {
			if other.ID == clip.ID {
				continue
			}
			if other.StartFrame < clipEnd(clip) && clipEnd(other) > clip.StartFrame {
				return doc, []string{"CLIP_RIPPLE_OVERLAP: " + other.ID}
			}
			if other.Locked && other.StartFrame >= clipEnd(clip) {
				return doc, []string{"CLIP_LOCKED: " + other.ID}
			}
		}
	}
	if ripple && command.RippleFollow {
		if primary := primaryVideoTrack(doc); primary == nil || primary.ID != track.ID {
			return doc, []string{"RIPPLE_FOLLOW_PRIMARY_REQUIRED"}
		}
		next, blockers := timelineRippleFollowers(doc, clip.StartFrame, clipEnd(clip))
		if len(blockers) > 0 {
			return doc, blockers
		}
		doc = next
		track = &doc.Tracks[trackIndex]
	}
	track.Clips = append(track.Clips[:clipIndex], track.Clips[clipIndex+1:]...)
	if ripple {
		for index := range track.Clips {
			if track.Clips[index].StartFrame >= clipEnd(clip) {
				track.Clips[index].StartFrame -= clip.DurationFrames
				if track.Clips[index].StartFrame < 0 {
					track.Clips[index].StartFrame = 0
				}
			}
		}
	}
	return doc, nil
}

func normalizeClip(clip timelineClip, trackID string) (timelineClip, []string) {
	if clip.MediaID == "" {
		return clip, []string{"CLIP_MEDIA_REQUIRED"}
	}
	if clip.DurationFrames <= 0 {
		return clip, []string{"CLIP_DURATION_INVALID"}
	}
	if clip.Speed <= 0 {
		clip.Speed = 1
	}
	if clip.SourceInFrame < 0 || clip.SourceOutFrame <= clip.SourceInFrame {
		return clip, []string{"CLIP_SOURCE_RANGE_INVALID"}
	}
	if clip.ID == "" {
		return clip, []string{"CLIP_ID_REQUIRED"}
	}
	if trackID != "" {
		clip.TrackID = trackID
	}
	return clip, nil
}

func timelineInsert(doc timelineDoc, command timelineCommand, overwrite bool) (timelineDoc, []string) {
	if command.Clip == nil {
		return doc, []string{"CLIP_REQUIRED"}
	}
	trackID := firstNonEmpty(command.TrackID, command.Clip.TrackID)
	trackIndex := timelineTrackIndex(&doc, trackID)
	if trackIndex < 0 {
		return doc, []string{"TRACK_NOT_FOUND: " + trackID}
	}
	clip := *command.Clip
	var blockers []string
	if doc.Tracks[trackIndex].Kind == "subtitle" {
		clip.TrackID = trackID
		if clip.ID == "" || strings.TrimSpace(clip.Text) == "" || clip.DurationFrames <= 0 {
			blockers = []string{"TEXT_CLIP_INVALID"}
		}
	} else {
		clip, blockers = normalizeClip(clip, trackID)
	}
	if len(blockers) > 0 {
		return doc, blockers
	}
	track := &doc.Tracks[trackIndex]
	if track.Locked {
		return doc, []string{"TRACK_LOCKED: " + trackID}
	}
	if track.Kind != "subtitle" && !timelineSourceEndWithinMedia(doc, track.Kind, clip.MediaID, clip.SourceOutFrame) {
		return doc, []string{"CLIP_SOURCE_RANGE_INVALID: " + clip.ID}
	}
	at := command.AtFrame
	if at < 0 {
		at = 0
	}
	clip.StartFrame = at
	if timelineClipIndex(track, clip.ID) >= 0 {
		return doc, []string{"CLIP_ID_DUPLICATE: " + clip.ID}
	}
	var edited []timelineClip
	if overwrite {
		edited, blockers = timelineOverwriteClips(track.Clips, track.Kind, at, at+clip.DurationFrames)
	} else {
		edited, blockers = timelineSplitClips(track.Clips, track.Kind, at)
		for index := range edited {
			if edited[index].StartFrame >= at {
				edited[index].StartFrame += clip.DurationFrames
			}
		}
	}
	if len(blockers) > 0 {
		return doc, blockers
	}
	ids := map[string]bool{clip.ID: true}
	for _, part := range edited {
		if ids[part.ID] {
			return doc, []string{"CLIP_ID_DUPLICATE: " + part.ID}
		}
		ids[part.ID] = true
	}
	track.Clips = append(edited, clip)
	sortTrackClips(track)
	return doc, nil
}

func timelineTrim(doc timelineDoc, command timelineCommand, ripple bool) (timelineDoc, []string) {
	trackIndex := timelineTrackIndex(&doc, command.TrackID)
	if trackIndex < 0 {
		return doc, []string{"TRACK_NOT_FOUND: " + command.TrackID}
	}
	track := &doc.Tracks[trackIndex]
	clipIndex := timelineClipIndex(track, command.ClipID)
	if clipIndex < 0 {
		return doc, []string{"CLIP_NOT_FOUND: " + command.ClipID}
	}
	clip := &track.Clips[clipIndex]
	newDuration := command.DurationFrames
	if newDuration <= 0 {
		return doc, []string{"TRIM_DURATION_INVALID"}
	}
	command.Edge = "right"
	command.DeltaFrames = newDuration - clip.DurationFrames
	command.Ripple = ripple
	return timelineTrimEdge(doc, command)
}

func timelineSourceSpanForDuration(clip timelineClip, durationFrames int) int {
	span := int(math.Round(float64(durationFrames) * clipSpeed(clip)))
	if span < 1 {
		return 1
	}
	return span
}

func timelineLink(doc timelineDoc, command timelineCommand) (timelineDoc, []string) {
	group := command.LinkedGroup
	if command.Op == "unlink" {
		group = ""
	}
	ids := append([]string(nil), command.ClipIDs...)
	if len(ids) == 0 && command.ClipID != "" {
		ids = append(ids, command.ClipID)
	}
	if len(ids) == 0 {
		return doc, []string{"CLIP_IDS_REQUIRED"}
	}
	if command.Op == "link" && group == "" {
		group = "link-" + ids[0]
	}
	found := map[string]bool{}
	for trackIndex := range doc.Tracks {
		for clipIndex := range doc.Tracks[trackIndex].Clips {
			for _, id := range ids {
				if doc.Tracks[trackIndex].Clips[clipIndex].ID == id {
					doc.Tracks[trackIndex].Clips[clipIndex].LinkedGroup = group
					found[id] = true
				}
			}
		}
	}
	for _, id := range ids {
		if !found[id] {
			return doc, []string{"CLIP_NOT_FOUND: " + id}
		}
	}
	return doc, nil
}

func validateTimeline(doc timelineDoc) []string {
	blockers := make([]string, 0)
	if doc.MusicDucking != nil && !doc.MusicDucking.valid() {
		blockers = append(blockers, "MUSIC_DUCKING_INVALID")
	}
	if doc.Schema != "" && doc.Schema != "himind.timeline.v1" {
		blockers = append(blockers, "SCHEMA_UNSUPPORTED: "+doc.Schema)
	}
	if doc.Timebase.Num <= 0 || doc.Timebase.Den <= 0 {
		blockers = append(blockers, "TIMEBASE_INVALID")
	}
	if doc.Canvas.Width <= 0 || doc.Canvas.Height <= 0 {
		blockers = append(blockers, "CANVAS_INVALID")
	}
	seenMedia := map[string]bool{}
	for _, media := range doc.Media {
		if media.ID == "" || seenMedia[media.ID] {
			blockers = append(blockers, "MEDIA_ID_DUPLICATE_OR_EMPTY: "+media.ID)
		}
		seenMedia[media.ID] = true
		if media.Kind != "" && media.Kind != "video" && media.Kind != "audio" && media.Kind != "image" && media.Kind != "subtitle" {
			blockers = append(blockers, "MEDIA_KIND_INVALID: "+media.ID)
		}
	}
	seenTracks := map[string]bool{}
	seenClips := map[string]bool{}
	for _, track := range doc.Tracks {
		if !validTimelineFont(track.FontFamily) {
			blockers = append(blockers, "FONT_FAMILY_INVALID: "+track.ID)
		}
		if track.ID == "" || seenTracks[track.ID] {
			blockers = append(blockers, "TRACK_ID_DUPLICATE_OR_EMPTY: "+track.ID)
		}
		seenTracks[track.ID] = true
		if track.Kind != "video" && track.Kind != "audio" && track.Kind != "subtitle" {
			blockers = append(blockers, "TRACK_KIND_INVALID: "+track.ID)
		}
		if track.Height != 0 && (track.Height < 28 || track.Height > 160) {
			blockers = append(blockers, "TRACK_HEIGHT_INVALID: "+track.ID)
		}
		if len([]rune(track.Name)) > 40 {
			blockers = append(blockers, "TRACK_NAME_TOO_LONG: "+track.ID)
		}
		if track.Color != "" && !validTrackColor(track.Color) {
			blockers = append(blockers, "TRACK_COLOR_INVALID: "+track.ID)
		}
		if track.VolumeDB < -60 || track.VolumeDB > 12 {
			blockers = append(blockers, "TRACK_VOLUME_OUT_OF_RANGE: "+track.ID)
		}
		clips := append([]timelineClip(nil), track.Clips...)
		sort.SliceStable(clips, func(left, right int) bool { return clips[left].StartFrame < clips[right].StartFrame })
		for index, clip := range clips {
			if clip.ID == "" || seenClips[clip.ID] {
				blockers = append(blockers, "CLIP_ID_DUPLICATE_OR_EMPTY: "+clip.ID)
			}
			seenClips[clip.ID] = true
			if clip.DurationFrames <= 0 {
				blockers = append(blockers, "CLIP_DURATION_INVALID: "+clip.ID)
			}
			if clip.StartFrame < 0 {
				blockers = append(blockers, "CLIP_START_NEGATIVE: "+clip.ID)
			}
			if !validateTextStyle(clip.TextStyle) {
				blockers = append(blockers, "TEXT_STYLE_INVALID: "+clip.ID)
			}
			if track.Kind == "subtitle" {
				if len([]rune(clip.Text)) == 0 {
					blockers = append(blockers, "SUBTITLE_TEXT_REQUIRED: "+clip.ID)
				}
			} else {
				if clip.MediaID == "" {
					blockers = append(blockers, "CLIP_MEDIA_REQUIRED: "+clip.ID)
				}
				if clip.SourceInFrame < 0 || clip.SourceOutFrame <= clip.SourceInFrame {
					blockers = append(blockers, "CLIP_SOURCE_RANGE_INVALID: "+clip.ID)
				}
			}
			if clip.TransitionIn != nil && !isVideoCutTransition(clip.TransitionIn) && clip.TransitionIn.DurationFrames > clip.DurationFrames {
				blockers = append(blockers, "TRANSITION_IN_TOO_LONG: "+clip.ID)
			}
			if clip.TransitionOut != nil && clip.TransitionOut.DurationFrames > clip.DurationFrames {
				blockers = append(blockers, "TRANSITION_OUT_TOO_LONG: "+clip.ID)
			}
			if !validVideoCutTransition(clip.TransitionIn, track.Kind == "video") || !validVideoCutTransition(clip.TransitionOut, false) {
				blockers = append(blockers, "CUT_TRANSITION_INVALID: "+clip.ID)
			}
			if clip.Transform != nil && (math.IsNaN(clip.Transform.Scale) || math.IsInf(clip.Transform.Scale, 0) || clip.Transform.Scale < 0 || clip.Transform.Scale > 4) {
				blockers = append(blockers, "TRANSFORM_SCALE_INVALID: "+clip.ID)
			}
			if clip.Transform != nil && (math.IsNaN(clip.Transform.Rotation) || math.IsInf(clip.Transform.Rotation, 0)) {
				blockers = append(blockers, "TRANSFORM_ROTATION_INVALID: "+clip.ID)
			}
			if clip.Opacity != nil && (math.IsNaN(*clip.Opacity) || math.IsInf(*clip.Opacity, 0) || *clip.Opacity < 0 || *clip.Opacity > 1) {
				blockers = append(blockers, "CLIP_OPACITY_OUT_OF_RANGE: "+clip.ID)
			}
			if clip.Color != nil && len(clip.Color.Keyframes) > 0 {
				lastFrame := -1
				for _, keyframe := range clip.Color.Keyframes {
					if keyframe.Frame < 0 || keyframe.Frame > clip.DurationFrames || keyframe.Frame < lastFrame {
						blockers = append(blockers, "COLOR_KEYFRAME_ORDER_OR_RANGE_INVALID: "+clip.ID)
					}
					lastFrame = keyframe.Frame
				}
			}
			if index > 0 && clip.StartFrame < clipEnd(clips[index-1]) {
				blockers = append(blockers, "CLIP_OVERLAP: "+clips[index-1].ID+" / "+clip.ID)
			}
		}
	}
	return blockers
}

func timelineApply(in requestInput) (any, *himindjsonrpc.Error) {
	if len(in.Commands) == 0 {
		return nil, himindjsonrpc.InvalidParams("commands is required")
	}
	next, blockers := applyTimelineCommands(in.Timeline, in.Commands)
	if len(blockers) > 0 {
		return map[string]any{"ok": false, "state": "blocked", "applied": false, "persisted": false, "revision": next.Revision, "base_revision": in.Timeline.Revision, "timeline": next, "blockers": blockers}, nil
	}
	if validation := validateTimeline(next); len(validation) > 0 {
		return map[string]any{"ok": false, "state": "blocked", "applied": true, "persisted": false, "revision": next.Revision, "base_revision": in.Timeline.Revision, "timeline": next, "blockers": validation}, nil
	}
	return map[string]any{"ok": true, "state": "preview", "applied": true, "persisted": false, "revision": next.Revision, "base_revision": in.Timeline.Revision, "timeline": next, "blockers": []string{}}, nil
}

func timelineValidate(in requestInput) (any, *himindjsonrpc.Error) {
	blockers := validateTimeline(in.Timeline)
	return map[string]any{"ok": len(blockers) == 0, "revision": in.Timeline.Revision, "blockers": blockers}, nil
}
