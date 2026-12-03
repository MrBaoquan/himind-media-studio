package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func imageExtension(mime string) string {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ".jpg"
	}
}

func normalizeImageMime(label, value string) (string, error) {
	mime := strings.ToLower(strings.TrimSpace(value))
	switch mime {
	case "image/jpeg", "image/png", "image/webp":
		return mime, nil
	default:
		return "", fmt.Errorf("%s must be image/jpeg, image/png, or image/webp", label)
	}
}

func decodeQABase64(label, content string, limit int64) ([]byte, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, fmt.Errorf("%s is required", label)
	}
	if int64(len(content)) > (limit*4/3)+8 {
		return nil, fmt.Errorf("%s exceeds %d bytes", label, limit)
	}
	data, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid base64: %w", label, err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%s is empty", label)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s exceeds %d bytes", label, limit)
	}
	return data, nil
}

func nleQARecordCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, strings.TrimSpace(in.ProjectID))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	sessionID := strings.TrimSpace(in.SessionID)
	if !idPattern.MatchString(sessionID) {
		return nil, himindjsonrpc.InvalidParams("session_id is required and must be safe")
	}
	expectedSHA := strings.ToLower(strings.TrimSpace(in.ExpectedTimelineSHA256))
	if in.ExpectedRevision <= 0 || expectedSHA == "" {
		return nil, himindjsonrpc.InvalidParams("expected_revision and expected_timeline_sha256 are required")
	}
	summary := strings.TrimSpace(in.QASummary)
	if summary == "" {
		return nil, himindjsonrpc.InvalidParams("qa_summary is required")
	}
	thumbnailMime, err := normalizeImageMime("thumbnail_mime", in.ThumbnailMime)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	frameMime, err := normalizeImageMime("frame_mime", in.FrameMime)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	thumbnails, err := decodeQABase64("thumbnails_base64", in.ThumbnailsBase64, 32*1024*1024)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	frame, err := decodeQABase64("frame_base64", in.FrameBase64, 16*1024*1024)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}

	handoffPath := filepath.Join(root, metadataDir, "nle", "davinci", sessionID, "handoff.json")
	var handoff nleHandoffManifest
	if err := readJSON(handoffPath, &handoff); err != nil {
		return nil, himindjsonrpc.InvalidParams("handoff session is not available: " + err.Error())
	}
	if handoff.ProjectID != item.ID || handoff.SessionID != sessionID {
		return nil, himindjsonrpc.InvalidParams("handoff session does not belong to the requested project")
	}
	if handoff.TimelineRevision != in.ExpectedRevision || !strings.EqualFold(handoff.TimelineSHA256, expectedSHA) {
		return map[string]any{
			"state": "blocked", "ok": false,
			"blockers":          []string{fmt.Sprintf("TIMELINE_EVIDENCE_CONFLICT: handoff revision %d does not match expected revision %d", handoff.TimelineRevision, in.ExpectedRevision)},
			"timeline_revision": handoff.TimelineRevision,
			"timeline_sha256":   handoff.TimelineSHA256,
		}, nil
	}

	qaDir := filepath.Join(root, metadataDir, "nle", "davinci", sessionID, "qa")
	if err := os.MkdirAll(qaDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	files := make([]map[string]any, 0, 2)
	writeImage := func(kind, filePrefix, mime string, data []byte) error {
		path := filepath.Join(qaDir, filePrefix+imageExtension(mime))
		if err := os.WriteFile(path, data, 0644); err != nil {
			return err
		}
		hash, err := fileSHA256(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		files = append(files, map[string]any{"kind": kind, "mime_type": mime, "path": filepath.ToSlash(rel), "bytes": len(data), "sha256": hash})
		return nil
	}
	if err := writeImage("timeline_thumbnails", "thumbnails", thumbnailMime, thumbnails); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := writeImage("timeline_frame", "frame", frameMime, frame); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	handoffSHA, err := fileSHA256(handoffPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	gradePayload := in.GradePayload
	if gradePayload == nil {
		gradePayload = map[string]any{}
	}
	report := map[string]any{
		"schema": "himind.video.nle-qa-evidence.v1", "session_id": sessionID, "project_id": item.ID,
		"timeline_revision": in.ExpectedRevision, "timeline_sha256": expectedSHA,
		"handoff_manifest":        filepath.ToSlash(filepath.Join(metadataDir, "nle", "davinci", sessionID, "handoff.json")),
		"handoff_manifest_sha256": handoffSHA,
		"summary":                 summary, "grade_payload": gradePayload, "files": files, "created_at": now(),
	}
	reportPath := filepath.Join(qaDir, "report.json")
	if err := writeJSON(reportPath, report); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	reportSHA, err := fileSHA256(reportPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	reportRel, _ := filepath.Rel(root, reportPath)
	return map[string]any{
		"state": "ready", "ok": true, "session_id": sessionID,
		"timeline_revision": in.ExpectedRevision, "timeline_sha256": expectedSHA,
		"files": files, "report_path": filepath.ToSlash(reportRel), "report_sha256": reportSHA, "report": report,
	}, nil
}
