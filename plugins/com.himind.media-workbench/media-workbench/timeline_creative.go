package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type creativeTimelineBuild struct {
	Timeline    timelineDoc
	Missing     []string
	Fingerprint string
	ClipCount   int
}

func timelineFromCreativeCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	built, buildErr := buildTimelineFromCreative(root, item, in.Transition, in.TransitionFrames, in.ShotIDs)
	if buildErr != nil {
		return nil, himindjsonrpc.InvalidParams(buildErr.Error())
	}
	if built.ClipCount == 0 {
		return map[string]any{"state": "blocked", "blockers": []string{"NO_SELECTED_VIDEO_TAKES"}, "missing_shots": built.Missing}, nil
	}
	payload := map[string]any{"state": "ready", "timeline": built.Timeline, "clip_count": built.ClipCount, "missing_shots": built.Missing, "fingerprint": built.Fingerprint}
	if in.CommitTimeline {
		projectID := firstNonEmpty(strings.TrimSpace(in.ProjectID), asString(item.Links["project_id"]))
		if projectID == "" {
			return map[string]any{"state": "blocked", "blockers": []string{"PROJECT_NOT_LINKED"}, "timeline": built.Timeline}, nil
		}
		projectItem, loadErr := loadProject(root, projectID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		path := timelineStorePath(root, projectItem.ID)
		existing := timelineDoc{}
		_ = readJSON(path, &existing)
		doc := built.Timeline
		if doc.Revision <= existing.Revision {
			doc.Revision = existing.Revision + 1
		}
		if err := writeJSON(path, doc); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		production := asMap(item.Production)
		production["timeline_take_fingerprint"] = built.Fingerprint
		production["timeline_stale"] = false
		production["timeline_committed_at"] = time.Now().UTC().Format(time.RFC3339)
		item.Production = production
		item.Revision++
		item.Status = "draft"
		item.Approval = map[string]any{"approved_revision": 0}
		if err := writeCreative(root, &item); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		creativeHash, hashErr := creativeRevisionSnapshotHash(root, item.ID, item.Revision)
		if hashErr != nil {
			return nil, himindjsonrpc.InternalError(hashErr.Error())
		}
		projectItem.SourceCreativeID = item.ID
		projectItem.SourceCreativeRevision = item.Revision
		projectItem.SourceCreativeHash = creativeHash
		projectItem.Revision++
		projectItem.UpdatedAt = now()
		if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		payload["state"] = "committed"
		payload["project_id"] = projectItem.ID
		payload["timeline_revision"] = doc.Revision
		payload["timeline_path"] = filepath.ToSlash(path)
		payload["creative"] = item
	}
	return payload, nil
}

func buildTimelineFromCreative(root string, item creativePackage, transition string, transitionFrames int, shotIDs []string) (creativeTimelineBuild, error) {
	const fps = 30
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	wanted := map[string]bool{}
	for _, id := range shotIDs {
		if id = strings.TrimSpace(id); id != "" {
			wanted[id] = true
		}
	}
	if len(wanted) > 0 {
		filtered := make([]map[string]any, 0, len(wanted))
		for _, shot := range shots {
			if wanted[strings.TrimSpace(asString(shot["id"]))] {
				filtered = append(filtered, shot)
			}
		}
		shots = filtered
	}
	clips := make([]timelineClip, 0, len(shots))
	media := make([]timelineMediaRef, 0, len(shots))
	sfxClips := make([]timelineClip, 0, len(shots))
	sfxMedia := make([]timelineMediaRef, 0, len(shots))
	missing := make([]string, 0)
	cursor := 0
	takeParts := make([]string, 0, len(shots))
	for index, shot := range shots {
		shotID := firstNonEmpty(strings.TrimSpace(asString(shot["id"])), fmt.Sprintf("shot%d", index+1))
		sourceAsset, sourceManifest, sourceErr := selectedShotSource(root, item, shot)
		if sourceErr != nil {
			return creativeTimelineBuild{}, fmt.Errorf("%s: %w", shotID, sourceErr)
		}
		take, path := map[string]any{}, ""
		sourceManifestRef := ""
		sourceManifestRefs := []string{}
		if sourceAsset != nil {
			path = strings.TrimSpace(asString(sourceManifest["path"]))
			sourceManifestRef = strings.TrimSpace(asString(sourceAsset["source_manifest_ref"]))
			sourceManifestRefs = []string{sourceManifestRef}
			take = map[string]any{"id": asString(sourceAsset["id"]), "path": path, "sha256": asString(asMap(sourceManifest["integrity"])["sha256"])}
		} else {
			take, path = selectedShotTakePath(shot)
			sourceManifestRefs = sourceManifestRefsForTake(take)
			if len(sourceManifestRefs) == 0 {
				sourceManifestRefs = creativeSceneSourceManifestRefs(item, shot)
			}
		}
		if path == "" {
			missing = append(missing, shotID)
			continue
		}
		if sourceAsset == nil {
			if blocker := shotTakeQARequirement(root, take); blocker != "" {
				return creativeTimelineBuild{}, fmt.Errorf("%s: %s", shotID, shotTakeQARequirementMessage(blocker))
			}
		}
		takeID := asString(take["id"])
		takeParts = append(takeParts, shotID+":"+takeID+":"+asString(take["sha256"])+":"+strings.Join(sourceManifestRefs, ","))
		anchorID := ""
		if anchorIDs := asStringSlice(shot["anchor_ids"]); len(anchorIDs) > 0 {
			anchorID = strings.TrimSpace(anchorIDs[0])
		}
		sourceAssetID := ""
		if sourceAsset != nil {
			sourceAssetID = strings.TrimSpace(asString(sourceAsset["id"]))
		}
		sourceArtifactID := strings.TrimSpace(asString(take["artifact_id"]))
		mediaID := "take-" + sanitizeTimelineID(shotID) + "-" + sanitizeTimelineID(takeID)
		if len(sourceManifestRefs) > 0 {
			mediaID = "source-" + sanitizeTimelineID(shotID) + "-" + sanitizeTimelineID(takeID)
			takeParts[len(takeParts)-1] = shotID + ":source:" + takeID + ":" + strings.Join(sourceManifestRefs, ",") + ":" + asString(take["sha256"])
		}
		ref, err := probeMediaRef(root, mediaID, path)
		if err != nil {
			return creativeTimelineBuild{}, fmt.Errorf("%s: %w", shotID, err)
		}
		if len(sourceManifestRefs) > 0 {
			rightsStatus, license, commercialUse, rightsErr := timelineSourceRightsSummary(root, sourceManifestRefs)
			if rightsErr != nil {
				return creativeTimelineBuild{}, fmt.Errorf("%s source lineage: %w", shotID, rightsErr)
			}
			ref.SourceManifestRef = sourceManifestRefs[0]
			ref.SourceManifestRefs = sourceManifestRefs
			ref.RightsStatus = rightsStatus
			ref.License = license
			ref.CommercialUse = commercialUse
			if sourceAsset != nil {
				ref.SourceAssetID = asString(sourceAsset["id"])
			}
		}
		media = append(media, ref)
		shotSeconds := numberFloat(shot["duration_seconds"])
		if shotSeconds <= 0 {
			shotSeconds = 5
		}
		sourceFPS := parseRate(ref.FPS)
		if sourceFPS <= 0 {
			sourceFPS = fps
		}
		sourceSeconds := float64(ref.DurationFrames) / sourceFPS
		if ref.Kind == "image" || sourceSeconds <= 0 {
			sourceSeconds = shotSeconds
		}
		useSeconds := math.Min(shotSeconds, sourceSeconds)
		frames := int(math.Round(useSeconds * fps))
		if frames <= 0 {
			frames = 1
		}
		clip := timelineClip{
			ID: "creative-" + sanitizeTimelineID(shotID), MediaID: mediaID, TrackID: "V1",
			StartFrame: cursor, DurationFrames: frames, SourceInFrame: 0, SourceOutFrame: frames, Speed: 1,
			SourceCreativeID: item.ID, SourceSceneID: strings.TrimSpace(asString(shot["scene_id"])),
			SourceShotID: shotID, SourceTakeID: takeID, SourceAssetID: sourceAssetID,
			SourceAnchorID: anchorID, SourceArtifactID: sourceArtifactID,
		}
		if clip.SourceOutFrame <= 0 {
			clip.SourceOutFrame = frames
		}
		if transitionFrames > 0 && index > 0 {
			used := transitionFrames
			if used > frames/4 {
				used = frames / 4
			}
			if used > 0 {
				clip.TransitionIn = &timelineTransition{Type: firstNonEmpty(transition, "fade"), DurationFrames: used}
			}
		}
		clips = append(clips, clip)
		nativeAudio := asMap(asMap(take["generation_manifest"])["native_audio"])
		if strings.TrimSpace(asString(nativeAudio["status"])) == "ready" {
			audioPath := strings.TrimSpace(asString(nativeAudio["path"]))
			if audioPath != "" {
				audioID := "sfx-" + sanitizeTimelineID(shotID) + "-" + sanitizeTimelineID(takeID)
				if audioRef, probeErr := probeMediaRef(root, audioID, audioPath); probeErr == nil && audioRef.Kind == "audio" {
					sfxMedia = append(sfxMedia, audioRef)
					sourceFrames := frames
					if audioRef.DurationFrames > 0 && audioRef.DurationFrames < sourceFrames {
						sourceFrames = audioRef.DurationFrames
					}
					sfxClips = append(sfxClips, timelineClip{
						ID: "creative-sfx-" + sanitizeTimelineID(shotID), MediaID: audioID, TrackID: "A2",
						StartFrame: cursor, DurationFrames: frames, SourceInFrame: 0, SourceOutFrame: sourceFrames, Speed: 1,
						SourceCreativeID: item.ID, SourceSceneID: strings.TrimSpace(asString(shot["scene_id"])),
						SourceShotID: shotID, SourceTakeID: takeID, SourceAssetID: sourceAssetID,
						SourceAnchorID: anchorID, SourceArtifactID: sourceArtifactID,
					})
				}
			}
		}
		cursor += frames
	}
	tracks := []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Role: "program", Clips: clips}}
	if len(sfxClips) > 0 {
		tracks = append(tracks, timelineTrack{ID: "A2", Kind: "audio", Index: 2, Role: "sfx", VolumeDB: -18, Clips: sfxClips})
		media = append(media, sfxMedia...)
	}
	audioTracks, audioMedia := creativeAudioBus(root, item, cursor, fps)
	tracks = append(tracks, audioTracks...)
	media = append(media, audioMedia...)
	sort.SliceStable(tracks, func(left, right int) bool {
		rank := func(kind string) int {
			switch kind {
			case "video":
				return 0
			case "audio":
				return 1
			case "subtitle":
				return 2
			}
			return 3
		}
		if rank(tracks[left].Kind) != rank(tracks[right].Kind) {
			return rank(tracks[left].Kind) < rank(tracks[right].Kind)
		}
		return tracks[left].Index < tracks[right].Index
	})
	markerLabel, markerKind := "来自镜头已选素材", "creative-selected-media-assembly"
	markers := []map[string]any{{"frame": 0, "label": markerLabel, "kind": markerKind}}
	if lyricCues := creativeLyricCueMarkers(item, fps); len(lyricCues) > 0 {
		markers = append(markers, lyricCues...)
	}
	doc := timelineDoc{Schema: "himind.timeline.v1", Revision: 0, Timebase: timelineTimebase{Num: fps, Den: 1}, DurationFrames: cursor, Canvas: timelineCanvas{Width: 1080, Height: 1920}, Tracks: tracks, Media: media, Markers: markers}
	if blockers := validateTimeline(doc); len(clips) > 0 && len(blockers) > 0 {
		return creativeTimelineBuild{}, fmt.Errorf("timeline invalid: %s", strings.Join(blockers, "; "))
	}
	sum := sha256.Sum256([]byte(strings.Join(takeParts, "|")))
	return creativeTimelineBuild{Timeline: doc, Missing: missing, Fingerprint: hex.EncodeToString(sum[:]), ClipCount: len(clips)}, nil
}

func creativeLyricCueMarkers(item creativePackage, fps int) []map[string]any {
	if fps <= 0 {
		fps = 30
	}
	productions := asMap(item.Production)
	data := asMap(productions["data"])
	cues := asMapSlice(data["lyric_cues"])
	markers := make([]map[string]any, 0, len(cues))
	for index, cue := range cues {
		text := strings.TrimSpace(asString(cue["text"]))
		start := numberFloat(cue["start"])
		end := numberFloat(cue["end"])
		if text == "" || start < 0 || end <= start {
			continue
		}
		markers = append(markers, map[string]any{
			"id": fmt.Sprintf("lyric-%03d", index+1), "frame": int(math.Round(start * float64(fps))),
			"end_frame": int(math.Round(end * float64(fps))), "label": text,
			"kind": "lyric", "source": "creative.production.data.lyric_cues",
		})
	}
	return markers
}

func selectedShotTakePath(shot map[string]any) (map[string]any, string) {
	selectedID := strings.TrimSpace(asString(shot["selected_take_id"]))
	takes := asMapSlice(shot["takes"])
	for _, take := range takes {
		id := strings.TrimSpace(asString(take["id"]))
		path := strings.TrimSpace(asString(take["path"]))
		if path == "" {
			path = asString(asMap(take["generation_manifest"])["path"])
		}
		if path == "" || (!isShotVideoPath(path) && !isShotImagePath(path)) {
			continue
		}
		if (selectedID != "" && id == selectedID) || (selectedID == "" && asString(take["status"]) == "selected") {
			return take, path
		}
	}
	for _, ref := range asStringSlice(shot["asset_refs"]) {
		if isShotVideoPath(ref) || isShotImagePath(ref) {
			return map[string]any{"id": "legacy", "path": ref}, ref
		}
	}
	return map[string]any{}, ""
}

func selectedShotSource(root string, item creativePackage, shot map[string]any) (map[string]any, map[string]any, error) {
	assetID := strings.TrimSpace(asString(shot["selected_source_asset_id"]))
	if assetID == "" {
		return nil, nil, nil
	}
	var asset map[string]any
	for _, candidate := range asMapSlice(asMap(item.Assets)["items"]) {
		if strings.TrimSpace(asString(candidate["id"])) == assetID {
			asset = candidate
			break
		}
	}
	if asset == nil {
		return nil, nil, fmt.Errorf("selected source Asset is missing: %s", assetID)
	}
	ref := strings.TrimSpace(asString(asset["source_manifest_ref"]))
	if ref == "" {
		return nil, nil, fmt.Errorf("selected source Asset has no SourceManifest reference: %s", assetID)
	}
	doc, err := loadAtelierSourceManifest(root, ref)
	if err != nil {
		return nil, nil, fmt.Errorf("source manifest cannot be read: %s", ref)
	}
	if strings.TrimSpace(asString(doc["asset_id"])) != assetID {
		return nil, nil, fmt.Errorf("source Asset identity changed; relink %s", assetID)
	}
	if strings.TrimSpace(asString(doc["path"])) != strings.TrimSpace(asString(asset["path"])) ||
		!strings.EqualFold(strings.TrimSpace(asString(asMap(doc["integrity"])["sha256"])), strings.TrimSpace(asString(asset["sha256"]))) {
		return nil, nil, fmt.Errorf("source Asset metadata changed; relink %s", assetID)
	}
	kind := strings.ToLower(strings.TrimSpace(asString(doc["kind"])))
	if kind != "image" && kind != "video" {
		return nil, nil, fmt.Errorf("selected SourceManifest is not image or video: %s", ref)
	}
	verification, err := verifyAtelierSourceFile(root, ref)
	if err != nil {
		return nil, nil, err
	}
	if asString(verification["state"]) != "verified" {
		return nil, nil, fmt.Errorf("source integrity check failed: %s", asString(verification["state_label"]))
	}
	return asset, doc, nil
}

func creativeTakeFingerprint(item creativePackage) string {
	parts := make([]string, 0)
	for _, shot := range asMapSlice(asMap(item.Storyboard)["shots"]) {
		if assetID := strings.TrimSpace(asString(shot["selected_source_asset_id"])); assetID != "" {
			for _, asset := range asMapSlice(asMap(item.Assets)["items"]) {
				if strings.TrimSpace(asString(asset["id"])) == assetID {
					parts = append(parts, asString(shot["id"])+":source:"+assetID+":"+asString(asset["source_manifest_ref"])+":"+asString(asset["sha256"]))
					break
				}
			}
			continue
		}
		take, path := selectedShotTakePath(shot)
		if path != "" {
			parts = append(parts, asString(shot["id"])+":"+asString(take["id"])+":"+asString(take["sha256"]))
		}
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func creativeAudioManifestForCreative(root, creativeID string) (*audioManifest, error) {
	for _, name := range []string{"audio-manifest.json", "dialogue-manifest.json"} {
		path := filepath.Join(creativeRoot(root, creativeID), "audio", name)
		var manifest audioManifest
		if err := readJSON(path, &manifest); err == nil {
			return &manifest, nil
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return nil, nil
}

func creativeAudioURI(root, value string) string {
	path := strings.TrimSpace(value)
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		if rel, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(path)
}

func creativeAudioBus(root string, item creativePackage, durationFrames, fps int) ([]timelineTrack, []timelineMediaRef) {
	tracks := make([]timelineTrack, 0, 2)
	media := make([]timelineMediaRef, 0, 8)
	manifest, err := creativeAudioManifestForCreative(root, item.ID)
	if err != nil || manifest == nil {
		return tracks, media
	}
	dialogueClips := make([]timelineClip, 0, len(manifest.Clips))
	for index, voice := range manifest.Clips {
		path := creativeAudioURI(root, voice.Path)
		if path == "" {
			continue
		}
		path = normalizedCreativeDialoguePath(root, item.ID, path, index+1)
		mediaID := fmt.Sprintf("creative-dialogue-%03d", index+1)
		ref, probeErr := probeMediaRef(root, mediaID, path)
		if probeErr != nil || ref.Kind != "audio" {
			continue
		}
		start := int(math.Round(voice.Start * float64(fps)))
		if durationFrames > 0 && start >= durationFrames {
			continue
		}
		seconds := voice.EffectiveDuration
		if seconds <= 0 {
			seconds = voice.DurationSeconds
		}
		frames := int(math.Round(seconds * float64(fps)))
		if durationFrames > 0 && start+frames > durationFrames {
			frames = durationFrames - start
		}
		if frames <= 0 {
			continue
		}
		sourceFrames := frames
		if ref.DurationFrames > 0 && ref.DurationFrames < sourceFrames {
			sourceFrames = ref.DurationFrames
		}
		dialogueClips = append(dialogueClips, timelineClip{ID: fmt.Sprintf("creative-dialogue-%03d", index+1), MediaID: mediaID, TrackID: "A1", StartFrame: start, DurationFrames: frames, SourceInFrame: 0, SourceOutFrame: sourceFrames, Speed: 1})
		media = append(media, ref)
	}
	if len(dialogueClips) > 0 {
		tracks = append(tracks, timelineTrack{ID: "A1", Kind: "audio", Index: 1, Role: "voice", Clips: dialogueClips})
	}
	if manifest.BGM != nil {
		path := creativeAudioURI(root, manifest.BGM.Path)
		if path != "" {
			path = normalizedCreativeBGMPath(root, item.ID, path)
			if ref, probeErr := probeMediaRef(root, "creative-music", path); probeErr == nil && ref.Kind == "audio" {
				sourceFrames := durationFrames
				if ref.DurationFrames > 0 && ref.DurationFrames < sourceFrames {
					sourceFrames = ref.DurationFrames
				}
				tracks = append(tracks, timelineTrack{ID: "A3", Kind: "audio", Index: 3, Role: "music", VolumeDB: -2, Clips: []timelineClip{{ID: "creative-music", MediaID: "creative-music", TrackID: "A3", StartFrame: 0, DurationFrames: durationFrames, SourceInFrame: 0, SourceOutFrame: sourceFrames, Speed: 1}}})
				media = append(media, ref)
			}
		}
	}
	return tracks, media
}

func normalizedCreativeBGMPath(root, creativeID, relative string) string {
	source, err := workspaceFile(root, relative)
	if err != nil {
		return relative
	}
	info, err := os.Stat(source)
	if err != nil {
		return relative
	}
	target := filepath.Join(creativeRoot(root, creativeID), "audio", "dialogue-bgm-normalized.m4a")
	if targetInfo, targetErr := os.Stat(target); targetErr == nil && !targetInfo.IsDir() && targetInfo.ModTime().UnixNano() >= info.ModTime().UnixNano() {
		if rel, relErr := filepath.Rel(root, target); relErr == nil {
			return filepath.ToSlash(rel)
		}
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return relative
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return relative
	}
	command := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", source,
		"-af", "loudnorm=I=-24:TP=-6:LRA=7", "-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", target)
	if output, runErr := command.CombinedOutput(); runErr != nil {
		_ = os.WriteFile(filepath.Join(root, metadataDir, "qa", "bgm-normalize-error.txt"), output, 0644)
		return relative
	}
	if rel, relErr := filepath.Rel(root, target); relErr == nil {
		return filepath.ToSlash(rel)
	}
	return relative
}

func normalizedCreativeDialoguePath(root, creativeID, relative string, index int) string {
	source, err := workspaceFile(root, relative)
	if err != nil {
		return relative
	}
	info, err := os.Stat(source)
	if err != nil {
		return relative
	}
	target := filepath.Join(creativeRoot(root, creativeID), "audio", fmt.Sprintf("dialogue-normalized-%03d.m4a", index))
	if targetInfo, targetErr := os.Stat(target); targetErr == nil && !targetInfo.IsDir() && targetInfo.ModTime().UnixNano() >= info.ModTime().UnixNano() {
		if rel, relErr := filepath.Rel(root, target); relErr == nil {
			return filepath.ToSlash(rel)
		}
	}
	sourceQA, qaErr := analyzeAudio(source, 0)
	if qaErr != nil {
		return relative
	}
	if sourceQA.IntegratedLUFS >= -18 && sourceQA.IntegratedLUFS <= -14 && sourceQA.TruePeakDBTP <= -1.5 {
		return relative
	}
	delta := -16.0 - sourceQA.IntegratedLUFS
	if delta > 15 {
		delta = 15
	}
	if delta < -12 {
		delta = -12
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return relative
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return relative
	}
	filter := fmt.Sprintf("volume=%.3fdB,alimiter=limit=0.80:attack=5:release=50:level=false,aresample=48000", delta)
	command := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", source, "-af", filter, "-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", target)
	if output, runErr := command.CombinedOutput(); runErr != nil {
		_ = os.WriteFile(filepath.Join(root, metadataDir, "qa", fmt.Sprintf("dialogue-normalize-%03d-error.txt", index)), output, 0644)
		return relative
	}
	if rel, relErr := filepath.Rel(root, target); relErr == nil {
		return filepath.ToSlash(rel)
	}
	return relative
}
