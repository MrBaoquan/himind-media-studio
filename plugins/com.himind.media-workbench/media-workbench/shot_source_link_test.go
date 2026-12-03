package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func writeShotSourceFixture(t *testing.T, root, kind, status string) (string, string) {
	t.Helper()
	mediaPath := filepath.Join(root, "assets", "source.png")
	writeTinyPNG(t, mediaPath)
	content, err := os.ReadFile(mediaPath)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(content)
	manifest := map[string]any{
		"schema": "himind.source-manifest.v1", "asset_id": "src-link-test", "kind": kind,
		"path": "assets/source.png", "status": status,
		"source":    map[string]any{"type": "local", "provider": "test fixture"},
		"rights":    map[string]any{"status": "unknown", "license": "unknown", "commercial_use": false},
		"integrity": map[string]any{"sha256": hex.EncodeToString(hash[:]), "size_bytes": len(content), "mime": "image/png"},
		"usage":     map[string]any{"purpose": "isolated source-link test", "shot_ids": []any{}, "transformations": []any{}},
	}
	manifestPath := filepath.Join(root, metadataDir, "sources", "manifests", "src-link-test.json")
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	return "src-link-test", manifestPath
}

func callShotSourceLink(t *testing.T, root string, item creativePackage, ref, action string, revision int) (map[string]any, *himindjsonrpc.Error) {
	t.Helper()
	result, rpcErr := handle(himindjsonrpc.Request{
		Method: "media.workbench.shot.source.link",
		Params: mustJSON(t, map[string]any{
			"workspace_root": root, "creative_id": item.ID, "creative_revision": revision,
			"shot_id": "shot1", "source_manifest_ref": ref, "source_action": action,
		}),
	})
	if rpcErr != nil {
		return nil, rpcErr
	}
	return result.(map[string]any), nil
}

func TestShotSourceLinkAttachDetachAndTimelineRights(t *testing.T) {
	root := t.TempDir()
	item := seedShotCreative(t, root)
	ref, manifestPath := writeShotSourceFixture(t, root, "image", "ready")

	canvas := asMap(item.AtelierCanvas)
	nodes := asMapSlice(canvas["nodes"])
	nodes = append(nodes,
		map[string]any{"id": atelierNodeID("source_manifest", ref), "ref_type": "source_manifest", "ref_id": ref},
		map[string]any{"id": atelierNodeID("shot", "shot1"), "ref_type": "shot", "ref_id": "shot1"},
	)
	canvas["nodes"] = nodes
	item.AtelierCanvas = canvas
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}

	attached, rpcErr := callShotSourceLink(t, root, item, ref, "attach", item.Revision)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	permissions, ok := attached["permissions"].(map[string]string)
	if !ok {
		t.Fatalf("source link permissions should be a string map: %#v", attached["permissions"])
	}
	if attached["state"] != "attached" || attached["changed"] != true || attached["rights_status"] != "unknown" || attached["commercial_use"] != false || permissions[sourcePermissionDraftUse] != "unknown" || permissions[sourcePermissionPublicOutput] != "unknown" {
		t.Fatalf("source link should retain rights context: %#v", attached)
	}
	updated := attached["creative"].(creativePackage)
	if updated.Revision != item.Revision+1 {
		t.Fatalf("link should create one creative revision: %d -> %d", item.Revision, updated.Revision)
	}
	shots := asMapSlice(asMap(updated.Storyboard)["shots"])
	if len(shots) != 1 || asString(shots[0]["selected_source_asset_id"]) != "src-link-test" || !containsStringValue(asStringSlice(shots[0]["source_asset_ids"]), "src-link-test") {
		t.Fatalf("shot source selection was not persisted: %#v", shots)
	}
	assets := asMapSlice(asMap(updated.Assets)["items"])
	if len(assets) != 1 || asString(assets[0]["source_manifest_ref"]) != ref || asString(assets[0]["sha256"]) == "" {
		t.Fatalf("CreativePackage Asset should preserve source identity and hash: %#v", assets)
	}
	manifest, err := loadAtelierSourceManifest(root, ref)
	if err != nil || !containsStringValue(asStringSlice(asMap(manifest["usage"])["shot_ids"]), "shot1") {
		t.Fatalf("SourceManifest usage should include the shot: manifest=%#v err=%v", manifest, err)
	}
	if !hasAtelierEdge(asMapSlice(asMap(updated.AtelierCanvas)["edges"]), atelierNodeID("source_manifest", ref), atelierNodeID("shot", "shot1"), "source_for") {
		t.Fatal("source relationship should be projected into the canvas after attach")
	}

	built, err := buildTimelineFromCreative(root, updated, "fade", 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	if built.ClipCount != 1 || built.Timeline.Media[0].SourceAssetID != "src-link-test" || built.Timeline.Media[0].RightsStatus != "unknown" || built.Timeline.Media[0].CommercialUse == nil || *built.Timeline.Media[0].CommercialUse {
		t.Fatalf("timeline should retain selected source and rights metadata: %#v", built)
	}
	if built.Timeline.Markers[0]["kind"] != "creative-selected-media-assembly" || len(timelineSourceRightsWarnings(built.Timeline)) != 2 {
		t.Fatalf("timeline marker and rights QA should identify source use: marker=%#v warnings=%#v", built.Timeline.Markers, timelineSourceRightsWarnings(built.Timeline))
	}

	unchanged, rpcErr := callShotSourceLink(t, root, updated, ref, "attach", updated.Revision)
	if rpcErr != nil || unchanged["state"] != "unchanged" || unchanged["changed"] != false {
		t.Fatalf("repeating the same link should be idempotent: result=%#v err=%v", unchanged, rpcErr)
	}
	unchangedCreative := unchanged["creative"].(creativePackage)
	if unchangedCreative.Revision != updated.Revision {
		t.Fatalf("idempotent link must not create a revision: got %d want %d", unchangedCreative.Revision, updated.Revision)
	}

	detached, rpcErr := callShotSourceLink(t, root, unchangedCreative, ref, "detach", unchangedCreative.Revision)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if detached["state"] != "detached" || detached["changed"] != true {
		t.Fatalf("source link should detach: %#v", detached)
	}
	detachedCreative := detached["creative"].(creativePackage)
	detachedShots := asMapSlice(asMap(detachedCreative.Storyboard)["shots"])
	if asString(detachedShots[0]["selected_source_asset_id"]) != "" || len(asStringSlice(detachedShots[0]["source_asset_ids"])) != 0 {
		t.Fatalf("shot source selection should be cleared: %#v", detachedShots[0])
	}
	if hasAtelierEdge(asMapSlice(asMap(detachedCreative.AtelierCanvas)["edges"]), atelierNodeID("source_manifest", ref), atelierNodeID("shot", "shot1"), "source_for") {
		t.Fatal("source relationship should be removed from the canvas after detach")
	}
	manifest, err = loadAtelierSourceManifest(root, ref)
	if err != nil || len(asStringSlice(asMap(manifest["usage"])["shot_ids"])) != 0 {
		t.Fatalf("SourceManifest shot usage should be cleared: manifest=%#v err=%v", manifest, err)
	}
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("detach must preserve the reusable source manifest: %v", err)
	}
}

func TestShotSourceLinkRejectsStaleRevisionAndInvalidIntegrityWithoutWrites(t *testing.T) {
	for _, failure := range []string{"stale_revision", "hash_mismatch"} {
		t.Run(failure, func(t *testing.T) {
			root := t.TempDir()
			item := seedShotCreative(t, root)
			ref, manifestPath := writeShotSourceFixture(t, root, "image", "ready")
			creativePath := filepath.Join(creativeRoot(root, item.ID), "creative.json")
			creativeBefore, err := os.ReadFile(creativePath)
			if err != nil {
				t.Fatal(err)
			}
			manifestBefore, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			if failure == "hash_mismatch" {
				if err := os.WriteFile(filepath.Join(root, "assets", "source.png"), []byte("changed source"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			revision := item.Revision
			if failure == "stale_revision" {
				revision++
			}
			_, rpcErr := callShotSourceLink(t, root, item, ref, "attach", revision)
			if rpcErr == nil {
				t.Fatal("invalid source link should be rejected")
			}
			if failure == "hash_mismatch" && !strings.Contains(rpcErr.Message, "integrity check failed") {
				t.Fatalf("expected integrity rejection, got %v", rpcErr)
			}
			creativeAfter, err := os.ReadFile(creativePath)
			if err != nil {
				t.Fatal(err)
			}
			manifestAfter, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(creativeBefore) != string(creativeAfter) || string(manifestBefore) != string(manifestAfter) {
				t.Fatal("rejected source link must not modify the CreativePackage or SourceManifest")
			}
		})
	}
}

func TestShotSourceLinkRejectsUnsupportedAndCrossProjectSources(t *testing.T) {
	t.Run("audio", func(t *testing.T) {
		root := t.TempDir()
		item := seedShotCreative(t, root)
		ref, _ := writeShotSourceFixture(t, root, "audio", "ready")
		_, rpcErr := callShotSourceLink(t, root, item, ref, "attach", item.Revision)
		if rpcErr == nil || !strings.Contains(rpcErr.Message, "only image and video") {
			t.Fatalf("audio should not be accepted as a shot picture: %v", rpcErr)
		}
	})

	t.Run("cross_project", func(t *testing.T) {
		root := t.TempDir()
		item := seedShotCreative(t, root)
		item.Links["project_id"] = "project-current"
		if err := writeCreative(root, &item); err != nil {
			t.Fatal(err)
		}
		ref, manifestPath := writeShotSourceFixture(t, root, "image", "ready")
		manifest, err := loadAtelierSourceManifest(root, ref)
		if err != nil {
			t.Fatal(err)
		}
		asMap(manifest["usage"])["project_id"] = "project-other"
		if err := writeJSON(manifestPath, manifest); err != nil {
			t.Fatal(err)
		}
		_, rpcErr := callShotSourceLink(t, root, item, ref, "attach", item.Revision)
		if rpcErr == nil || !strings.Contains(rpcErr.Message, "another project") {
			t.Fatalf("cross-project source assignment should be rejected: %v", rpcErr)
		}
	})

	t.Run("draft_use_denied", func(t *testing.T) {
		root := t.TempDir()
		item := seedShotCreative(t, root)
		ref, manifestPath := writeShotSourceFixture(t, root, "image", "ready")
		manifest, err := loadAtelierSourceManifest(root, ref)
		if err != nil {
			t.Fatal(err)
		}
		asMap(manifest["rights"])["permissions"] = map[string]any{sourcePermissionDraftUse: "denied"}
		if err := writeJSON(manifestPath, manifest); err != nil {
			t.Fatal(err)
		}
		creativePath := filepath.Join(creativeRoot(root, item.ID), "creative.json")
		creativeBefore, err := os.ReadFile(creativePath)
		if err != nil {
			t.Fatal(err)
		}
		manifestBefore, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		_, rpcErr := callShotSourceLink(t, root, item, ref, "attach", item.Revision)
		if rpcErr == nil || !strings.Contains(rpcErr.Message, "explicitly denies") {
			t.Fatalf("explicitly denied draft use should be rejected: %v", rpcErr)
		}
		creativeAfter, err := os.ReadFile(creativePath)
		if err != nil {
			t.Fatal(err)
		}
		manifestAfter, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(creativeBefore) != string(creativeAfter) || string(manifestBefore) != string(manifestAfter) {
			t.Fatal("rejected draft use must not modify the CreativePackage or SourceManifest")
		}
	})
}

func hasAtelierEdge(edges []map[string]any, sourceID, targetID, relation string) bool {
	for _, edge := range edges {
		if asString(edge["source_node_id"]) == sourceID && asString(edge["target_node_id"]) == targetID && asString(edge["relation"]) == relation {
			return true
		}
	}
	return false
}
