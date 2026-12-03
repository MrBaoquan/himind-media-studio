package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTimelineRightsManifest(t *testing.T, root, ref, publicOutput string, commercialUse bool) {
	t.Helper()
	doc := validSourceManifestDoc()
	rights := asMap(doc["rights"])
	rights["commercial_use"] = commercialUse
	rights["permissions"] = map[string]any{sourcePermissionPublicOutput: publicOutput}
	path, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(path, doc); err != nil {
		t.Fatal(err)
	}
}

func timelineRightsFixture(ref string) timelineDoc {
	return timelineDoc{
		Schema: "himind.timeline.v1",
		Media:  []timelineMediaRef{{ID: "media-1", Kind: "video", URI: "assets/clip.mp4", SourceManifestRef: ref}},
		Tracks: []timelineTrack{{
			ID: "V1", Kind: "video", Clips: []timelineClip{{ID: "clip-1", TrackID: "V1", MediaID: "media-1", DurationFrames: 30}},
		}},
	}
}

func timelineRightsIssueCodes(result map[string]any) map[string]bool {
	blockers, _ := result["blockers"].([]map[string]any)
	return issueCodes(blockers)
}

func TestTimelineRightsCheckRequiresExplicitPublicScope(t *testing.T) {
	for _, permission := range []string{"unknown", "denied", "allowed"} {
		t.Run(permission, func(t *testing.T) {
			root := t.TempDir()
			writeTimelineRightsManifest(t, root, "src-timeline-rights", permission, false)
			result, rpcErr := timelineRightsCheckCapability(requestInput{
				WorkspaceRoot: root, ReleaseIntent: "public_noncommercial", Timeline: timelineRightsFixture("src-timeline-rights"),
			})
			if rpcErr != nil {
				t.Fatalf("unexpected rpc error: %v", rpcErr)
			}
			payload := result.(map[string]any)
			if permission == "allowed" {
				if payload["eligible"] != true {
					t.Fatalf("explicit verified public permission should pass for noncommercial output: %#v", payload)
				}
				return
			}
			if payload["eligible"] != false || !timelineRightsIssueCodes(payload)["SOURCE_RIGHTS_SCOPE_NOT_ALLOWED"] {
				t.Fatalf("%s permission must block public output: %#v", permission, payload)
			}
		})
	}
}

func TestTimelineRightsCheckExposesFieldLevelManifestIssues(t *testing.T) {
	root := t.TempDir()
	ref := "src-field-diagnostic"
	doc := validSourceManifestDoc()
	source := asMap(doc["source"])
	source["type"] = "download"
	source["provider"] = "bilibili"
	source["retrieved_at"] = "2026-10-25T16:16:36Z"
	source["page_url"] = "https://www.bilibili.com/video/BV1sfkVYFExP/"
	delete(source, "url")
	path, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(path, doc); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := timelineRightsCheckCapability(requestInput{
		WorkspaceRoot: root, ReleaseIntent: "public_noncommercial", Timeline: timelineRightsFixture(ref),
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	blockers, _ := payload["blockers"].([]map[string]any)
	found := false
	for _, blocker := range blockers {
		if blocker["code"] == "SOURCE_URL_MISSING" && strings.Contains(asString(blocker["message"]), ref) && strings.Contains(asString(blocker["remediation"]), "source.page_url") {
			found = true
		}
	}
	if !found {
		t.Fatalf("field-level source URL issue missing: %#v", blockers)
	}
}

func TestTimelineRightsCheckRequiresCommercialPermissionForCommercialRelease(t *testing.T) {
	for _, commercialUse := range []bool{false, true} {
		t.Run(map[bool]string{false: "not_commercial", true: "commercial"}[commercialUse], func(t *testing.T) {
			root := t.TempDir()
			writeTimelineRightsManifest(t, root, "src-commercial", "allowed", commercialUse)
			result, rpcErr := timelineRightsCheckCapability(requestInput{
				WorkspaceRoot: root, ReleaseIntent: "public_commercial", Timeline: timelineRightsFixture("src-commercial"),
			})
			if rpcErr != nil {
				t.Fatalf("unexpected rpc error: %v", rpcErr)
			}
			payload := result.(map[string]any)
			if commercialUse && payload["eligible"] != true {
				t.Fatalf("verified public and commercial permissions should pass: %#v", payload)
			}
			if !commercialUse && (payload["eligible"] != false || !timelineRightsIssueCodes(payload)["SOURCE_COMMERCIAL_USE_REQUIRED"]) {
				t.Fatalf("commercial release must require commercial_use=true: %#v", payload)
			}
		})
	}
}

func TestTimelineRightsCheckBlocksMissingSourceLineage(t *testing.T) {
	root := t.TempDir()
	timeline := timelineRightsFixture("")
	timeline.Tracks[0].Clips[0].MediaID = "unlisted-media"
	result, rpcErr := timelineRightsCheckCapability(requestInput{
		WorkspaceRoot: root, ReleaseIntent: "public_noncommercial", Timeline: timeline,
	})
	if rpcErr != nil {
		t.Fatalf("unexpected rpc error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	codes := timelineRightsIssueCodes(payload)
	if payload["eligible"] != false || !codes["TIMELINE_SOURCE_MANIFEST_MISSING"] || !codes["TIMELINE_MEDIA_LINEAGE_MISSING"] {
		t.Fatalf("public check must block missing media and source lineage: %#v", payload)
	}
}

func TestTimelineRightsCheckRequiresPublicPermissionFromEveryDerivedSource(t *testing.T) {
	root := t.TempDir()
	writeTimelineRightsManifest(t, root, "src-derived-public", "allowed", true)
	writeTimelineRightsManifest(t, root, "src-derived-private", "denied", false)
	timeline := timelineRightsFixture("src-derived-public")
	timeline.Media[0].SourceManifestRefs = []string{"src-derived-public", "src-derived-private"}
	result, rpcErr := timelineRightsCheckCapability(requestInput{
		WorkspaceRoot: root, ReleaseIntent: "public_noncommercial", Timeline: timeline,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	sources := payload["sources"].([]map[string]any)
	if payload["eligible"] != false || len(sources) != 2 || !timelineRightsIssueCodes(payload)["SOURCE_RIGHTS_SCOPE_NOT_ALLOWED"] {
		t.Fatalf("one denied parent must block the derived Timeline: %#v", payload)
	}
}
