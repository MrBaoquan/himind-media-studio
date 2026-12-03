package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func otioNumber(value any) float64 {
	switch item := value.(type) {
	case float64:
		return item
	case float32:
		return float64(item)
	case int:
		return float64(item)
	case int64:
		return float64(item)
	default:
		return 0
	}
}

func otioFrameValue(value any, targetRate int) int {
	record, ok := value.(map[string]any)
	if !ok {
		return 0
	}
	frames := otioNumber(record["value"])
	rate := otioNumber(record["rate"])
	if rate <= 0 {
		rate = float64(targetRate)
	}
	if targetRate <= 0 {
		targetRate = int(math.Round(rate))
	}
	return int(math.Round(frames * float64(targetRate) / rate))
}

func otioTargetPath(value string) string {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(strings.ToLower(value), "file://") {
		return value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return ""
	}
	path, err := url.PathUnescape(parsed.Path)
	if err != nil {
		return ""
	}
	return path
}

func standardOTIOToTimeline(root string, base timelineDoc, payload map[string]any) (timelineDoc, []string, error) {
	if strings.TrimSpace(nleString(payload["OTIO_SCHEMA"])) != "Timeline.1" {
		return timelineDoc{}, nil, fmt.Errorf("unsupported OTIO document: %s", nleString(payload["OTIO_SCHEMA"]))
	}
	targetRate := base.Timebase.Num
	if targetRate <= 0 {
		targetRate = 30
	}
	doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: base.Timebase, Canvas: base.Canvas}
	mediaByPath := map[string]timelineMediaRef{}
	for _, media := range base.Media {
		path, err := workspaceFile(root, media.URI)
		if err == nil {
			mediaByPath[filepath.Clean(path)] = media
		}
	}
	usedMedia := map[string]timelineMediaRef{}
	warnings := map[string]bool{}
	stack := nleRecord(payload["tracks"])
	videoIndex, audioIndex := 0, 0
	for _, trackValue := range nleArray(stack["children"]) {
		track := nleRecord(trackValue)
		kind := strings.ToLower(nleString(track["kind"]))
		if kind != "video" && kind != "audio" {
			continue
		}
		trackID := ""
		if kind == "video" {
			videoIndex++
			trackID = fmt.Sprintf("V%d", videoIndex)
		} else {
			audioIndex++
			trackID = fmt.Sprintf("A%d", audioIndex)
		}
		resultTrack := timelineTrack{ID: trackID, Kind: kind, Index: len(doc.Tracks), Name: nleString(track["name"]), Clips: []timelineClip{}}
		cursor := 0
		clipIndex := 0
		for _, childValue := range nleArray(track["children"]) {
			child := nleRecord(childValue)
			schema := nleString(child["OTIO_SCHEMA"])
			sourceRange := nleRecord(child["source_range"])
			duration := otioFrameValue(sourceRange["duration"], targetRate)
			if schema == "Gap.1" {
				cursor += duration
				continue
			}
			if schema != "Clip.2" && schema != "Clip.1" {
				continue
			}
			if duration <= 0 {
				continue
			}
			clipIndex++
			activeKey := firstNonEmpty(nleString(child["active_media_reference_key"]), "DEFAULT_MEDIA")
			reference := nleRecord(nleRecord(child["media_references"])[activeKey])
			targetPath := otioTargetPath(nleString(reference["target_url"]))
			if targetPath == "" {
				return doc, nil, fmt.Errorf("OTIO clip %s has no media target", nleString(child["name"]))
			}
			absolute, err := workspaceFile(root, targetPath)
			if err != nil {
				return doc, nil, fmt.Errorf("OTIO media %s: %w", targetPath, err)
			}
			media, found := mediaByPath[filepath.Clean(absolute)]
			if !found {
				hash, hashErr := fileSHA256(absolute)
				if hashErr != nil {
					return doc, nil, fmt.Errorf("hash OTIO media %s: %w", targetPath, hashErr)
				}
				rel, relErr := filepath.Rel(root, absolute)
				if relErr != nil {
					return doc, nil, relErr
				}
				media = timelineMediaRef{ID: fmt.Sprintf("rt-media-%d", len(base.Media)+len(usedMedia)+1), Kind: kind, URI: filepath.ToSlash(rel), SHA256: hash, RightsStatus: "review_required"}
			}
			usedMedia[media.ID] = media
			sourceIn := otioFrameValue(sourceRange["start_time"], targetRate)
			clip := timelineClip{ID: fmt.Sprintf("rt-%s-%03d", strings.ToLower(trackID), clipIndex), MediaID: media.ID, TrackID: trackID, StartFrame: cursor, DurationFrames: duration, SourceInFrame: sourceIn, SourceOutFrame: sourceIn + duration, Speed: 1}
			if link := nleRecord(nleRecord(child["metadata"])["Resolve_OTIO"])["Link Group ID"]; link != nil {
				clip.LinkedGroup = fmt.Sprintf("resolve-link-%v", link)
			}
			if len(nleArray(child["effects"])) > 0 {
				warnings["OTIO_EFFECTS_IGNORED"] = true
			}
			resultTrack.Clips = append(resultTrack.Clips, clip)
			cursor += duration
		}
		if len(resultTrack.Clips) > 0 {
			doc.Tracks = append(doc.Tracks, resultTrack)
			if cursor > doc.DurationFrames {
				doc.DurationFrames = cursor
			}
		}
	}
	if len(doc.Tracks) == 0 || doc.DurationFrames <= 0 {
		return doc, nil, fmt.Errorf("OTIO contains no supported video or audio clips")
	}
	doc.Media = append(doc.Media, mapValues(usedMedia)...)
	sort.SliceStable(doc.Media, func(i, j int) bool { return doc.Media[i].ID < doc.Media[j].ID })
	for _, markerValue := range nleArray(stack["markers"]) {
		marker := nleRecord(markerValue)
		markedRange := nleRecord(marker["marked_range"])
		note := ""
		if resolveMeta := nleRecord(nleRecord(marker["metadata"])["Resolve_OTIO"]); resolveMeta != nil {
			note = nleString(resolveMeta["Note"])
		}
		doc.Markers = append(doc.Markers, map[string]any{"frame": otioFrameValue(markedRange["start_time"], targetRate), "duration_frames": otioFrameValue(markedRange["duration"], targetRate), "label": nleString(marker["name"]), "note": note, "color": nleString(marker["color"]), "kind": "resolve-marker"})
	}
	return doc, uniqueSortedNonEmptyStrings(mapKeys(warnings)), nil
}

func mapValues(values map[string]timelineMediaRef) []timelineMediaRef {
	out := make([]timelineMediaRef, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func mapKeys(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for key := range values {
		out = append(out, key)
	}
	return out
}

func nleRoundtripApplyCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	var base timelineDoc
	if err := readJSON(timelineStorePath(root, item.ID), &base); err != nil {
		return map[string]any{"state": "blocked", "ok": false, "blockers": []string{"TIMELINE_MISSING: save the base timeline first"}}, nil
	}
	baseHash, err := timelineDocumentSHA256(base)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if in.ExpectedRevision > 0 && base.Revision != in.ExpectedRevision {
		return map[string]any{"state": "blocked", "ok": false, "blockers": []string{fmt.Sprintf("REVISION_CONFLICT: expected %d, current %d", in.ExpectedRevision, base.Revision)}, "base_timeline_sha256": baseHash}, nil
	}
	if expected := strings.TrimSpace(in.ExpectedTimelineSHA256); expected != "" && !strings.EqualFold(expected, baseHash) {
		return map[string]any{"state": "blocked", "ok": false, "blockers": []string{"TIMELINE_HASH_CONFLICT: the base timeline changed before round-trip import"}, "base_timeline_sha256": baseHash}, nil
	}
	otioPathInput := firstNonEmpty(strings.TrimSpace(in.OTIOPath), strings.TrimSpace(in.Path))
	otioPath, err := workspaceFile(root, otioPathInput)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("otio_path: " + err.Error())
	}
	data, err := os.ReadFile(otioPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, himindjsonrpc.InvalidParams("invalid OTIO JSON: " + err.Error())
	}
	imported, warnings, err := standardOTIOToTimeline(root, base, payload)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	sessionID := strings.TrimSpace(in.SessionID)
	if sessionID == "" {
		sessionID = newID("rt")
	}
	if !idPattern.MatchString(sessionID) {
		return nil, himindjsonrpc.InvalidParams("session_id contains unsupported characters")
	}
	relativeOTIO, _ := filepath.Rel(root, otioPath)
	imported.Markers = append(imported.Markers, map[string]any{"frame": 0, "label": "DaVinci 回导", "kind": "roundtrip-import", "source_session_id": sessionID, "base_timeline_sha256": baseHash, "otio_path": filepath.ToSlash(relativeOTIO), "created_at": now()})
	saved, saveErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, Timeline: imported, ExpectedRevision: base.Revision})
	if saveErr != nil {
		return nil, saveErr
	}
	savedPayload := saved.(map[string]any)
	if savedPayload["state"] != "ready" {
		return savedPayload, nil
	}
	savedTimeline := savedPayload["timeline"].(timelineDoc)
	importedHash, err := timelineDocumentSHA256(savedTimeline)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	manifestDir := filepath.Join(root, metadataDir, "nle", "davinci", sessionID, "roundtrip")
	if err := os.MkdirAll(manifestDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	manifestPath := filepath.Join(manifestDir, "import.json")
	manifest := map[string]any{"schema": "himind.video.nle-roundtrip.v1", "session_id": sessionID, "project_id": item.ID, "base_revision": base.Revision, "base_timeline_sha256": baseHash, "imported_revision": savedTimeline.Revision, "imported_timeline_sha256": importedHash, "otio_path": filepath.ToSlash(relativeOTIO), "created_at": now(), "markers": savedTimeline.Markers, "warnings": warnings}
	if err := writeJSON(manifestPath, manifest); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	manifestRel, _ := filepath.Rel(root, manifestPath)
	return map[string]any{"state": "ready", "ok": true, "session_id": sessionID, "revision": savedTimeline.Revision, "base_revision": base.Revision, "base_timeline_sha256": baseHash, "timeline_sha256": importedHash, "clip_count": countTimelineClips(savedTimeline), "marker_count": len(savedTimeline.Markers), "warnings": warnings, "manifest_path": filepath.ToSlash(manifestRel), "timeline": savedTimeline}, nil
}
func nleRecord(value any) map[string]any {
	if item, ok := value.(map[string]any); ok {
		return item
	}
	return map[string]any{}
}

func nleArray(value any) []any {
	if items, ok := value.([]any); ok {
		return items
	}
	return nil
}

func nleString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}
