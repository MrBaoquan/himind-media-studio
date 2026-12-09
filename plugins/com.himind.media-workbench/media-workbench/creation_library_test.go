package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCreationLibraryBuiltInPreviewsWorkOfflineAndPreservePins(t *testing.T) {
	const originalDigest = "86acdf8de767baa169d30110b9f5f32081697398c628dd6ef68c9c1cd801c3be"
	t.Setenv(capabilityBrokerURLEnv, "")
	t.Setenv(capabilityBrokerTokenEnv, "")
	for _, entry := range creationBuiltins() {
		if entry.PackID == builtinCreationPack && (entry.ContentSHA256 != originalDigest || entry.Version != "1.0.0") {
			t.Fatalf("built-in pin drifted: %#v", entry.creationRef)
		}
		if entry.PreviewResource == "" {
			t.Fatalf("built-in %s has no effect preview", entry.ID)
		}
		modes := map[string]string{"poster": "image/webp"}
		if entry.SampleResource != "" {
			modes[""] = "video/mp4"
		}
		for action, mime := range modes {
			result, rpcErr := creationLibrarySample(requestInput{CreationAsset: entry.creationRef, Action: action})
			if rpcErr != nil {
				t.Fatalf("%s: %v", entry.ID, rpcErr)
			}
			payload := result.(map[string]any)
			data, err := base64.StdEncoding.DecodeString(asString(payload["base64"]))
			if err != nil || len(data) < 12 || payload["mime"] != mime || payload["asset"] != entry.creationRef {
				t.Fatalf("invalid response for %s (%s)", entry.ID, mime)
			}
			if (action == "poster" && !bytes.Equal(data[8:12], []byte("WEBP"))) ||
				(action == "" && !bytes.Equal(data[4:8], []byte("ftyp"))) {
				t.Fatalf("unexpected preview bytes for %s (%s)", entry.ID, mime)
			}
		}
	}
}

func TestOpuscarProjectStylesKeepOriginalTimelineCompatible(t *testing.T) {
	var count int
	seen := map[string]bool{}
	for _, style := range creationBuiltins() {
		if style.PackID != opuscarCreationPack {
			continue
		}
		count++
		if !validCreationDigest(style.ContentSHA256) || seen[style.ContentSHA256] {
			t.Fatalf("style %s has no independent content identity", style.ID)
		}
		seen[style.ContentSHA256] = true
		ref, err := exactCreationEntry("", style.creationRef)
		if err != nil || ref.Visual["background"] == nil {
			t.Fatalf("style %s is not resolvable: %v", style.ID, err)
		}
		for _, entry := range creationBuiltins() {
			if entry.ID == "timeline" && !creationSupportsStyle(entry, style.ID) {
				t.Fatalf("original timeline cannot inherit %s", style.ID)
			}
			if entry.ID == "region-locator" && creationSupportsStyle(entry, style.ID) {
				t.Fatalf("locator must not advertise unsupported background for %s", style.ID)
			}
		}
	}
	if count != 3 {
		t.Fatalf("expected three locally implemented project styles, got %d", count)
	}
}

func TestCreationLibraryPackPosterUsesExactEntry(t *testing.T) {
	resources := []map[string]any{
		{"id": "sheet", "type": "image", "role": "preview", "mime": "image/jpeg"},
		{"id": "second-poster", "type": "image", "mime": "image/webp"},
		{"id": "unsupported", "type": "image", "mime": "image/svg+xml"},
	}
	if creationPosterResource(resources, "", true) != "sheet" || creationPosterResource(resources, "", false) != "" ||
		creationPosterResource(resources, "second-poster", false) != "second-poster" || creationPosterResource(resources, "unsupported", true) != "" {
		t.Fatal("pack cover must not be treated as the preview for every entry")
	}
}

func TestCreationLibraryDraftPreservesFactsAndStyleSnapshot(t *testing.T) {
	root := t.TempDir()
	template := creationBuiltins()[0]
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "省会变迁", CreativeBrief: "交代省会迁驻顺序", CreationAsset: template.creationRef})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := creationFindShot(loaded, "shot-2")
	if shot == nil || loaded.CreationTemplate == nil || *loaded.CreationTemplate != template.creationRef || loaded.CreationStyle == nil {
		t.Fatalf("draft missing pinned template, style or storyboard: %#v", loaded)
	}
	facts := map[string]any{"year": 1938, "source": "档案"}
	shot["facts"] = facts
	shot["audience_goal"] = "理解战时迁驻次序"
	applyCreationShot(shot, creationBuiltins()[2], map[string]any{"events": []any{map[string]any{"year": 1938, "title": "迁驻"}}})
	if !reflect.DeepEqual(shot["facts"], facts) || shot["audience_goal"] != "理解战时迁驻次序" {
		t.Fatalf("applying presentation overwrote the shot facts: %#v", shot)
	}
	if err := writeCreative(root, &loaded); err != nil {
		t.Fatal(err)
	}
	reply, rpcErr := creationLibraryApply(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: loaded.UpdatedAt, Action: "reset_style"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	updated := reply.(map[string]any)["creative"].(*creativePackage)
	if updated.CreationStyle != nil || creationFindShot(*updated, "shot-2")["audience_goal"] != shot["audience_goal"] {
		t.Fatal("changing the style altered the shot task")
	}
}

func TestCreationLibraryKeepsInstalledAndDiscoverableVersionsDistinct(t *testing.T) {
	const oldDigest = "ab3696f657253afb557cf9c8336a9dcfa8595b138ef13346c35dd132bdc9973f"
	const newDigest = "a00000000000000000000000000000000000000000000000000000000000000b"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var input struct{ Capability string }
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			t.Error(err)
			return
		}
		result := map[string]any{}
		if input.Capability == "asset.pack.list" {
			result["items"] = []map[string]any{
				{"id": "terrain-route-camera", "version": "1.0.0", "installed": true, "integrity": "verified", "content_sha256": oldDigest},
				{"id": "terrain-route-camera", "version": "1.1.0", "content_sha256": newDigest,
					"creation_library": map[string]any{"schema": "himind.creation-library.v1", "entries": []map[string]any{
						{"id": "terrain-route", "kind": "shot_template", "name": "地形地图运镜", "tasks": []string{"迁驻顺序"}},
						{"id": "anqing-178-years", "kind": "shot_template", "name": "安庆", "sample_only": true, "sample_resource": "preview", "tasks": []string{"时间跨度"}},
					}}},
			}
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"result": result})
	}))
	defer server.Close()
	t.Setenv(capabilityBrokerURLEnv, server.URL)
	t.Setenv(capabilityBrokerTokenEnv, "fixture")
	old, err := exactCreationEntry(t.TempDir(), creationRef{"terrain-route", "terrain-route-camera", "1.0.0", oldDigest})
	if err != nil || !old.Installed || old.Version != "1.0.0" {
		t.Fatalf("existing pin did not resolve exactly: %#v %v", old, err)
	}
	newer, err := exactCreationEntry(t.TempDir(), creationRef{"terrain-route", "terrain-route-camera", "1.1.0", newDigest})
	if err != nil || creationAvailability(newer, creationQuery{}, "").Availability != "not_installed" {
		t.Fatalf("discovery implied installation: %#v %v", newer, err)
	}
	sample, err := exactCreationEntry(t.TempDir(), creationRef{"anqing-178-years", "terrain-route-camera", "1.1.0", newDigest})
	if err != nil || creationAvailability(sample, creationQuery{}, "").Availability != "sample_only" {
		t.Fatalf("sample promoted to a usable template: %#v %v", sample, err)
	}
	root := t.TempDir()
	result, rpcErr := creationLibraryList(requestInput{WorkspaceRoot: root, CreationAsset: old.creationRef})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	for _, entry := range result.(map[string]any)["entries"].([]creationEntry) {
		if entry.PackID != "terrain-route-camera" {
			continue
		}
		if entry.creationRef != old.creationRef || entry.SampleResource != "" {
			t.Fatalf("project-specific sample or unpinned legacy version was exposed: %#v", entry)
		}
	}
	result, rpcErr = creationLibraryList(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	for _, entry := range result.(map[string]any)["entries"].([]creationEntry) {
		if entry.PackID == "terrain-route-camera" {
			t.Fatalf("unpinned legacy version was discoverable: %#v", entry)
		}
	}
	for _, mode := range []string{"", "poster"} {
		if _, rpcErr := creationLibrarySample(requestInput{WorkspaceRoot: root, CreationAsset: sample.creationRef, Action: mode}); rpcErr == nil {
			t.Fatal("project example media was still exposed through the generic library")
		}
	}
}
