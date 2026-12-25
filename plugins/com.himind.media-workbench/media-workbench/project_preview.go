package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type libraryMedia struct {
	DisplayName  string         `json:"display_name,omitempty"`
	State        string         `json:"state"`
	ArtifactID   string         `json:"artifact_id,omitempty"`
	CoverID      string         `json:"cover_id,omitempty"`
	WorkingDraft bool           `json:"working_draft,omitempty"`
	Published    bool           `json:"published,omitempty"`
	LatestExport *libraryExport `json:"latest_export,omitempty"`
}

type libraryExport struct {
	VideoID   string `json:"video_id"`
	VideoPath string `json:"video_path"`
	CoverPath string `json:"cover_path,omitempty"`
}

func latestProjectExport(videos []artifact) *libraryExport {
	var result *libraryExport
	var publishedAt string
	for _, video := range videos {
		for _, publication := range video.Publications {
			if publication.State != "published" || publication.PublishedPath == "" || publication.PublishedAt < publishedAt {
				continue
			}
			publishedAt = publication.PublishedAt
			result = &libraryExport{VideoID: video.ID, VideoPath: publication.PublishedPath}
			if len(publication.CoverOutputs) > 0 {
				result.CoverPath = publication.CoverOutputs[0].Path
			}
		}
	}
	return result
}

func describeLibraryMedia(root, projectID string) libraryMedia {
	videos, covers := projectPreviewArtifacts(root, projectID)
	if len(videos) == 0 {
		return libraryMedia{State: "empty"}
	}
	revision, digest := previewTimelineIdentity(root, projectID)
	video := matchingPreviewVideo(videos, revision, digest)
	state := "current"
	if video == nil {
		video = &videos[0]
		state = "available"
		if revision > 0 {
			state = "history"
		}
	}
	result := libraryMedia{State: state, DisplayName: video.DisplayName, ArtifactID: video.ID, WorkingDraft: video.RenderDraftJob != "", LatestExport: latestProjectExport(videos)}
	for _, publication := range video.Publications {
		if publication.State == "published" {
			result.Published = true
			break
		}
	}
	for _, cover := range covers {
		if previewCoverMatches(cover, video) {
			result.CoverID = cover.ID
			break
		}
	}
	return result
}

func projectPreviewSummary(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ProjectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	if _, err = loadProject(root, in.ProjectID); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	videos, covers := projectPreviewArtifacts(root, in.ProjectID)
	revision, digest := previewTimelineIdentity(root, in.ProjectID)
	if in.ThumbnailOnly {
		state := "empty"
		switch {
		case len(videos) == 0:
		case matchingPreviewVideo(videos, revision, digest) != nil:
			state = "current"
		case revision == 0:
			state = "available"
		default:
			state = "history"
		}
		return map[string]any{"thumbnail_data_url": projectPreviewThumbnail(root, videos, covers, revision, digest), "video_state": state}, nil
	}
	for i := range videos {
		addPublicationAvailability(&videos[i])
	}
	return map[string]any{
		"project_id": in.ProjectID, "timeline_revision": revision, "timeline_sha256": digest,
		"videos": videos, "covers": covers,
	}, nil
}

func projectPreviewArtifacts(root, projectID string) ([]artifact, []artifact) {
	videos, covers := make([]artifact, 0), make([]artifact, 0)
	for _, item := range projectArtifacts(root, projectID) {
		if !item.Ready {
			continue
		}
		if item.Role == "cover" && item.Cover != nil && strings.HasPrefix(item.Kind, "image/") {
			covers = append(covers, item)
		}
		if strings.HasPrefix(item.Kind, "video/") && item.Role != "source" && !strings.HasPrefix(strings.ToLower(item.Renderer), "source") {
			videos = append(videos, item)
		}
	}
	return videos, covers
}

func previewTimelineIdentity(root, projectID string) (int, string) {
	var version struct {
		Revision int `json:"revision"`
	}
	var digest string
	if data, err := os.ReadFile(timelineStorePath(root, projectID)); err == nil && json.Unmarshal(data, &version) == nil {
		sum := sha256.Sum256(data)
		digest = hex.EncodeToString(sum[:])
	}
	return version.Revision, digest
}

func previewCoverMatches(item artifact, video *artifact) bool {
	lineage, cover := video.Lineage, item.Cover
	return lineage != nil && lineage.TimelineRevision > 0 && lineage.TimelineSHA256 != "" &&
		cover != nil && cover.State == "approved" && cover.VideoArtifactID == video.ID &&
		cover.TimelineRevision == lineage.TimelineRevision && cover.TimelineSHA256 == lineage.TimelineSHA256
}

func projectPreviewThumbnail(root string, videos, covers []artifact, revision int, digest string) string {
	if len(videos) == 0 {
		return ""
	}
	video := &videos[0]
	if match := matchingPreviewVideo(videos, revision, digest); match != nil {
		video = match
	}
	for _, item := range covers {
		if previewCoverMatches(item, video) {
			if thumbnail := previewJPEG(root, item.Path, false); thumbnail != "" {
				return thumbnail
			}
		}
	}
	if thumbnail := previewJPEG(root, video.Path, true); thumbnail != "" {
		return thumbnail
	}
	return previewJPEG(root, video.Path, false)
}

func matchingPreviewVideo(videos []artifact, revision int, digest string) *artifact {
	if revision <= 0 || digest == "" {
		return nil
	}
	for _, item := range videos {
		if item.Lineage != nil && item.Lineage.TimelineRevision == revision && item.Lineage.TimelineSHA256 == digest {
			return &item
		}
	}
	return nil
}

func previewJPEG(root, path string, representative bool) string {
	source, err := workspaceFile(root, path)
	if err != nil {
		return ""
	}
	info, err := os.Stat(source)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	args := []string{"-nostdin", "-v", "error"}
	if representative {
		args = append(args, "-ss", "1.5")
	}
	filter := "scale=240:240:force_original_aspect_ratio=decrease"
	if representative {
		filter += ",thumbnail=12"
	}
	args = append(args, "-i", source, "-map", "0:v:0", "-frames:v", "1", "-vf", filter,
		"-an", "-c:v", "mjpeg", "-threads", "1", "-f", "image2pipe", "pipe:1")
	command := exec.CommandContext(ctx, ffmpeg, args...)
	configureTimelineWorker(command)
	data, err := command.Output()
	if err != nil || len(data) == 0 || len(data) > 64*1024 {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)
}
