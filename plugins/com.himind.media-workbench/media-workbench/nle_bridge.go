package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const nleHandoffSchema = "himind.video.nle-handoff.v1"

type nleHandoffFile struct {
	Format string `json:"format"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

type nleHandoffMedia struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	URI            string `json:"uri"`
	AbsolutePath   string `json:"absolute_path,omitempty"`
	ProxyURI       string `json:"proxy_uri,omitempty"`
	SHA256         string `json:"sha256,omitempty"`
	ExpectedSHA256 string `json:"expected_sha256,omitempty"`
	Bytes          int64  `json:"bytes,omitempty"`
	Exists         bool   `json:"exists"`
	RightsStatus   string `json:"rights_status,omitempty"`
	License        string `json:"license,omitempty"`
}

type nleHandoffManifest struct {
	Schema           string            `json:"schema"`
	Adapter          string            `json:"adapter"`
	SessionID        string            `json:"session_id"`
	CreatedAt        string            `json:"created_at"`
	WorkspaceRoot    string            `json:"workspace_root"`
	ProjectID        string            `json:"project_id"`
	ProjectName      string            `json:"project_name"`
	ProjectRevision  int               `json:"project_revision"`
	TimelineRevision int               `json:"timeline_revision"`
	TimelineSHA256   string            `json:"timeline_sha256"`
	Timebase         timelineTimebase  `json:"timebase"`
	Canvas           timelineCanvas    `json:"canvas"`
	DurationFrames   int               `json:"duration_frames"`
	ClipCount        int               `json:"clip_count"`
	Tracks           []timelineTrack   `json:"tracks"`
	Media            []nleHandoffMedia `json:"media"`
	Files            []nleHandoffFile  `json:"files"`
	State            string            `json:"state"`
	Blockers         []string          `json:"blockers"`
	Warnings         []string          `json:"warnings"`
}

func timelineDocumentSHA256(doc timelineDoc) (string, error) {
	data, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func nleHandoffPrepareCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, strings.TrimSpace(in.ProjectID))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	doc := in.Timeline
	if strings.TrimSpace(doc.Schema) == "" {
		var stored timelineDoc
		if readErr := readJSON(timelineStorePath(root, item.ID), &stored); readErr != nil {
			return map[string]any{
				"state": "blocked", "ok": false, "project_id": item.ID,
				"blockers": []string{"TIMELINE_MISSING: save the timeline before preparing an external handoff"},
			}, nil
		}
		doc = stored
	}
	if in.ExpectedRevision > 0 && doc.Revision != in.ExpectedRevision {
		return map[string]any{
			"state": "blocked", "ok": false, "project_id": item.ID,
			"blockers": []string{fmt.Sprintf("REVISION_CONFLICT: expected %d, current %d", in.ExpectedRevision, doc.Revision)},
		}, nil
	}
	timelineHash, err := timelineDocumentSHA256(doc)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if expected := strings.TrimSpace(in.ExpectedTimelineSHA256); expected != "" && !strings.EqualFold(expected, timelineHash) {
		return map[string]any{
			"state": "blocked", "ok": false, "project_id": item.ID,
			"blockers":        []string{"TIMELINE_HASH_CONFLICT: the saved timeline changed after preview"},
			"timeline_sha256": timelineHash,
		}, nil
	}
	blockers := validateTimeline(doc)
	warnings := make([]string, 0)
	if len(doc.Tracks) > 0 {
		warnings = append(warnings, "EDL_HANDOFF_IS_LOSSY_FOR_MULTI_TRACK_COMPOSITES_AND_SUBTITLES")
	}
	for _, track := range doc.Tracks {
		if track.Kind == "subtitle" {
			warnings = append(warnings, "SUBTITLE_TRACK_REQUIRES_SEPARATE_SIDECAR_IN_RESOLVE")
			break
		}
	}
	adapter := strings.TrimSpace(in.Adapter)
	if adapter == "" {
		adapter = "davinci-resolve"
	}
	if adapter != "davinci-resolve" {
		return nil, himindjsonrpc.InvalidParams("adapter must be davinci-resolve")
	}
	sessionID := strings.TrimSpace(in.SessionID)
	if sessionID == "" {
		sessionID = newID("nle")
	}
	if !idPattern.MatchString(sessionID) {
		return nil, himindjsonrpc.InvalidParams("session_id contains unsupported characters")
	}
	baseRelative := filepath.ToSlash(filepath.Join(metadataDir, "nle", "davinci", sessionID))
	if strings.TrimSpace(in.OutputDir) != "" {
		resolved, pathErr := workspaceFile(root, in.OutputDir)
		if pathErr != nil {
			return nil, himindjsonrpc.InvalidParams("output_dir: " + pathErr.Error())
		}
		baseRelative, pathErr = filepath.Rel(root, resolved)
		if pathErr != nil {
			return nil, himindjsonrpc.InvalidParams("output_dir: " + pathErr.Error())
		}
		baseRelative = filepath.ToSlash(baseRelative)
	}
	basePath, err := workspaceFile(root, baseRelative)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	rendersDir := filepath.Join(basePath, "renders")
	if err := os.MkdirAll(rendersDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	roundtripDir := filepath.Join(basePath, "roundtrip")
	if err := os.MkdirAll(roundtripDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}

	media := make([]nleHandoffMedia, 0, len(doc.Media))
	seen := make(map[string]bool, len(doc.Media))
	for _, ref := range doc.Media {
		if seen[ref.ID] {
			continue
		}
		seen[ref.ID] = true
		entry := nleHandoffMedia{
			ID: ref.ID, Kind: ref.Kind, URI: ref.URI, ProxyURI: ref.ProxyURI,
			SHA256: ref.SHA256, ExpectedSHA256: ref.SHA256,
			RightsStatus: ref.RightsStatus, License: ref.License,
		}
		if ref.Kind == "subtitle" {
			media = append(media, entry)
			continue
		}
		if strings.TrimSpace(ref.URI) == "" {
			blockers = append(blockers, "MEDIA_URI_MISSING: "+ref.ID)
			media = append(media, entry)
			continue
		}
		absolute, pathErr := workspaceFile(root, ref.URI)
		if pathErr != nil {
			blockers = append(blockers, "MEDIA_OUTSIDE_WORKSPACE: "+ref.ID+" ("+pathErr.Error()+")")
			media = append(media, entry)
			continue
		}
		info, statErr := os.Stat(absolute)
		if statErr != nil || info.IsDir() {
			blockers = append(blockers, "MEDIA_MISSING: "+ref.ID)
			media = append(media, entry)
			continue
		}
		actualHash, hashErr := fileSHA256(absolute)
		if hashErr != nil {
			blockers = append(blockers, "MEDIA_HASH_READ_FAILED: "+ref.ID)
			media = append(media, entry)
			continue
		}
		entry.AbsolutePath = absolute
		entry.Bytes = info.Size()
		entry.Exists = true
		entry.SHA256 = actualHash
		if entry.ExpectedSHA256 != "" && !strings.EqualFold(entry.ExpectedSHA256, actualHash) {
			blockers = append(blockers, "MEDIA_HASH_MISMATCH: "+ref.ID)
		}
		rel, relErr := filepath.Rel(root, absolute)
		if relErr == nil {
			entry.URI = filepath.ToSlash(rel)
		}
		if entry.RightsStatus == "" {
			warnings = append(warnings, "MEDIA_RIGHTS_UNSPECIFIED: "+ref.ID)
		}
		media = append(media, entry)
	}
	sort.SliceStable(media, func(i, j int) bool { return media[i].ID < media[j].ID })

	writeHandoffFile := func(format, name, content string) (nleHandoffFile, error) {
		target := filepath.Join(basePath, name)
		if err := os.WriteFile(target, []byte(content), 0644); err != nil {
			return nleHandoffFile{}, err
		}
		sum := sha256.Sum256([]byte(content))
		rel, relErr := filepath.Rel(root, target)
		if relErr != nil {
			return nleHandoffFile{}, relErr
		}
		return nleHandoffFile{Format: format, Path: filepath.ToSlash(rel), SHA256: hex.EncodeToString(sum[:]), Bytes: len([]byte(content))}, nil
	}
	files := make([]nleHandoffFile, 0, 3)
	edlFile, err := writeHandoffFile("edl", "timeline.edl", timelineToEDL(doc))
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	files = append(files, edlFile)
	otioData, err := json.MarshalIndent(timelineToOTIO(doc), "", "  ")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	otioFile, err := writeHandoffFile("otio-json", "timeline.otio.json", string(otioData))
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	files = append(files, otioFile)
	fcpxmlContent, fcpxmlWarnings, fcpxmlErr := timelineToFCPXML(root, doc)
	if fcpxmlErr != nil {
		return nil, himindjsonrpc.InternalError(fcpxmlErr.Error())
	}
	warnings = append(warnings, fcpxmlWarnings...)
	fcpxmlFile, err := writeHandoffFile("fcpxml", "timeline.fcpxml", fcpxmlContent)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	files = append(files, fcpxmlFile)

	state := "ready"
	if len(blockers) > 0 {
		state = "blocked"
	}
	manifest := nleHandoffManifest{
		Schema: nleHandoffSchema, Adapter: adapter, SessionID: sessionID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), WorkspaceRoot: root,
		ProjectID: item.ID, ProjectName: item.Name, ProjectRevision: item.Revision,
		TimelineRevision: doc.Revision, TimelineSHA256: timelineHash,
		Timebase: doc.Timebase, Canvas: doc.Canvas, DurationFrames: doc.DurationFrames,
		ClipCount: countTimelineClips(doc), Tracks: doc.Tracks, Media: media,
		Files: files, State: state, Blockers: uniqueSortedNonEmptyStrings(blockers), Warnings: uniqueSortedNonEmptyStrings(warnings),
	}
	manifestPath := filepath.Join(basePath, "handoff.json")
	if err := writeJSON(manifestPath, manifest); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	manifestHash, err := fileSHA256(manifestPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	manifestRel, _ := filepath.Rel(root, manifestPath)
	edlAbsolute, _ := workspaceFile(root, edlFile.Path)
	fcpxmlAbsolute, _ := workspaceFile(root, fcpxmlFile.Path)
	manifestAbsolute := manifestPath
	mediaPaths := make([]string, 0, len(media))
	for _, item := range media {
		if item.AbsolutePath != "" {
			mediaPaths = append(mediaPaths, item.AbsolutePath)
		}
	}
	return map[string]any{
		"state": state, "ok": state == "ready", "schema": nleHandoffSchema,
		"session_id": sessionID, "manifest_path": filepath.ToSlash(manifestRel), "manifest_sha256": manifestHash,
		"timeline_revision": doc.Revision, "timeline_sha256": timelineHash, "canvas": doc.Canvas, "timebase": doc.Timebase, "duration_frames": doc.DurationFrames,
		"clip_count": manifest.ClipCount, "media_count": len(media), "project_name": item.Name, "session_dir_absolute": basePath, "manifest_path_absolute": manifestAbsolute, "edl_path_absolute": edlAbsolute, "fcpxml_path_absolute": fcpxmlAbsolute, "renders_dir_absolute": rendersDir, "roundtrip_dir_absolute": roundtripDir, "media_absolute_paths": mediaPaths,
		"files": files, "blockers": manifest.Blockers, "warnings": manifest.Warnings,
	}, nil
}

// Validate the pinned package without regenerating it or trusting a caller-supplied timeline.
func nleHandoffValidateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedRevision < 1 || !productionSHA256Pattern.MatchString(in.ExpectedTimelineSHA256) || !productionSHA256Pattern.MatchString(in.ExpectedManifestSHA256) || !idPattern.MatchString(in.SessionID) {
		return nil, himindjsonrpc.InvalidParams("session_id, expected_revision and both SHA-256 fingerprints are required")
	}
	item, err := loadProject(root, strings.TrimSpace(in.ProjectID))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	manifestPath, err := workspaceFile(root, in.Path)
	if err != nil || strings.TrimSpace(in.Path) == "" {
		return nil, himindjsonrpc.InvalidParams("handoff manifest path must be inside the workspace")
	}
	blocked := func(code string) (any, *himindjsonrpc.Error) {
		return map[string]any{"state": "blocked", "ok": false, "session_id": in.SessionID, "blockers": []string{code}}, nil
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return blocked("HANDOFF_MANIFEST_MISSING")
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), in.ExpectedManifestSHA256) {
		return blocked("HANDOFF_MANIFEST_CHANGED")
	}
	var manifest nleHandoffManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return blocked("HANDOFF_MANIFEST_INVALID")
	}
	if manifest.Schema != nleHandoffSchema || manifest.Adapter != "davinci-resolve" || manifest.SessionID != in.SessionID || manifest.ProjectID != item.ID || !strings.EqualFold(filepath.Clean(manifest.WorkspaceRoot), filepath.Clean(root)) || manifest.TimelineRevision != in.ExpectedRevision || !strings.EqualFold(manifest.TimelineSHA256, in.ExpectedTimelineSHA256) {
		return blocked("HANDOFF_IDENTITY_MISMATCH")
	}
	if manifest.State != "ready" || len(manifest.Blockers) > 0 {
		return blocked("HANDOFF_BLOCKED")
	}
	var doc timelineDoc
	if err := readJSON(timelineStorePath(root, item.ID), &doc); err != nil {
		return blocked("TIMELINE_MISSING")
	}
	if doc.Revision != in.ExpectedRevision {
		return blocked("REVISION_CONFLICT")
	}
	timelineHash, err := timelineDocumentSHA256(doc)
	if err != nil || !strings.EqualFold(timelineHash, in.ExpectedTimelineSHA256) {
		return blocked("TIMELINE_HASH_CONFLICT")
	}
	formats := map[string]bool{}
	for _, file := range manifest.Files {
		path, pathErr := workspaceFile(root, file.Path)
		if pathErr != nil || !strings.EqualFold(filepath.Dir(path), filepath.Dir(manifestPath)) {
			return blocked("HANDOFF_FILE_OUTSIDE_SESSION: " + file.Format)
		}
		hash, hashErr := fileSHA256(path)
		if hashErr != nil {
			return blocked("HANDOFF_FILE_MISSING: " + file.Format)
		}
		if !productionSHA256Pattern.MatchString(file.SHA256) || !strings.EqualFold(hash, file.SHA256) {
			return blocked("HANDOFF_FILE_CHANGED: " + file.Format)
		}
		formats[file.Format] = true
	}
	if !formats["fcpxml"] || !formats["otio-json"] || !formats["edl"] {
		return blocked("HANDOFF_FILES_INCOMPLETE")
	}
	for _, media := range manifest.Media {
		if media.Kind == "subtitle" {
			continue
		}
		path, pathErr := workspaceFile(root, media.URI)
		if pathErr != nil {
			return blocked("MEDIA_OUTSIDE_WORKSPACE: " + media.ID)
		}
		hash, hashErr := fileSHA256(path)
		if hashErr != nil {
			return blocked("MEDIA_MISSING: " + media.ID)
		}
		if !productionSHA256Pattern.MatchString(media.SHA256) || !strings.EqualFold(hash, media.SHA256) {
			return blocked("MEDIA_HASH_MISMATCH: " + media.ID)
		}
	}
	return map[string]any{"state": "ready", "ok": true, "session_id": manifest.SessionID, "timeline_revision": doc.Revision, "timeline_sha256": timelineHash, "manifest_sha256": in.ExpectedManifestSHA256, "blockers": []string{}}, nil
}

func uniqueSortedNonEmptyStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}
