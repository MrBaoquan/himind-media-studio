package main

import (
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func timelineRightsCheckCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	intent := strings.TrimSpace(in.ReleaseIntent)
	if intent != "public_noncommercial" && intent != "public_commercial" {
		return nil, himindjsonrpc.InvalidParams("release_intent must be public_noncommercial or public_commercial")
	}
	if len(in.Timeline.Media) == 0 {
		return nil, himindjsonrpc.InvalidParams("timeline.media is required for a public rights check")
	}

	mediaIDs := make(map[string]bool, len(in.Timeline.Media))
	for _, media := range in.Timeline.Media {
		mediaIDs[media.ID] = true
	}
	blockers := make([]map[string]any, 0)
	for _, track := range in.Timeline.Tracks {
		if track.Kind == "subtitle" {
			continue
		}
		for _, clip := range track.Clips {
			if clip.MediaID != "" && !mediaIDs[clip.MediaID] {
				blockers = append(blockers, issue("TIMELINE_MEDIA_LINEAGE_MISSING", "timeline.media", "时间线媒体清单缺少片段来源: "+clip.MediaID, "为该媒体补充来源台账"))
			}
		}
	}

	sources := make([]map[string]any, 0, len(in.Timeline.Media))
	seen := map[string]bool{}
	for _, media := range in.Timeline.Media {
		refs := timelineMediaSourceManifestRefs(media)
		if len(refs) == 0 {
			blocker := issue("TIMELINE_SOURCE_MANIFEST_MISSING", "timeline.media.source_manifest_ref", "公开交付检查要求每项媒体都有来源台账: "+media.ID, "补充 SourceManifest，或移除未登记媒体")
			blockers = append(blockers, blocker)
			sources = append(sources, map[string]any{"media_id": media.ID, "state": "missing", "blockers": []map[string]any{blocker}})
			continue
		}
		for _, ref := range refs {
			if seen[ref] {
				continue
			}
			seen[ref] = true
			sourceBlockers := sourceScopeBlockers(root, ref, sourcePermissionPublicOutput, intent == "public_commercial")
			blockers = append(blockers, sourceBlockers...)
			manifest, loadErr := loadAtelierSourceManifest(root, ref)
			source := map[string]any{
				"media_id": media.ID, "source_manifest_ref": ref,
				"state": "verified", "permissions": map[string]string{}, "blockers": sourceBlockers,
			}
			if loadErr != nil {
				source["state"] = "unavailable"
			} else {
				permissions := sourcePermissionStates(manifest)
				source["permissions"] = permissions
				if len(sourceBlockers) > 0 {
					source["state"] = "blocked"
				}
			}
			sources = append(sources, source)
		}
	}
	state := "eligible"
	if len(blockers) > 0 {
		state = "blocked"
	}
	return map[string]any{
		"state": state, "eligible": state == "eligible", "release_intent": intent,
		"scope": sourcePermissionPublicOutput, "sources": sources, "blockers": blockers,
	}, nil
}
