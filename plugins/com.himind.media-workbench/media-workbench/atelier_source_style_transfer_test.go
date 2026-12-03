package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type sourceStyleTransferFixture struct {
	root         string
	ref          string
	manifest     string
	manifestHash string
	profileID    string
	auditID      string
	sourceHash   string
}

func seedSourceStyleTransferFixture(t *testing.T) sourceStyleTransferFixture {
	t.Helper()
	root := t.TempDir()
	ref := "src-style-transfer-test"
	profileID := "style-reference-test"
	auditID := "audit-reference-test"
	sourceBytes := []byte("reference-video-bytes")
	targetBytes := []byte("original-target-video")
	writeWorkspaceFile := func(relative string, content []byte) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0644); err != nil {
			t.Fatal(err)
		}
	}
	hashBytes := func(content []byte) string {
		sum := sha256.Sum256(content)
		return hex.EncodeToString(sum[:])
	}
	sourceHash := hashBytes(sourceBytes)
	targetHash := hashBytes(targetBytes)
	writeWorkspaceFile("reference.mp4", sourceBytes)
	writeWorkspaceFile("target.mp4", targetBytes)

	profile := map[string]any{
		"schema": atelierStyleProfileSchema, "id": profileID, "analyzer_version": "test-v1", "created_at": now(),
		"source": map[string]any{"path": "reference.mp4", "sha256": sourceHash},
		"visual": map[string]any{"luminance_key": "balanced"}, "editing": map[string]any{"cut_count": 2}, "dimensions": []any{}, "keyframes": []any{}, "notes": []any{}, "confidence": 0.8,
	}
	targetProfile := map[string]any{
		"schema": atelierStyleProfileSchema, "id": "target-style-test", "analyzer_version": "test-v1", "created_at": now(),
		"source": map[string]any{"path": "target.mp4", "sha256": targetHash},
		"visual": map[string]any{"luminance_key": "balanced"}, "editing": map[string]any{"cut_count": 2}, "dimensions": []any{}, "keyframes": []any{}, "notes": []any{}, "confidence": 0.8,
	}
	writeStyleArtifactFixture(t, root, "style-profiles", profileID, "style-profile.json", profile)
	targetProfilePath := filepath.ToSlash(filepath.Join(metadataDir, "style-audits", auditID, "target-style-profile.json"))
	writeStyleArtifactFixture(t, root, "style-audits", auditID, "target-style-profile.json", targetProfile)
	audit := map[string]any{
		"schema": atelierStyleAuditSchema, "id": auditID, "created_at": now(), "reference_profile_id": profileID,
		"target_profile_id": "target-style-test", "target_video_path": "target.mp4", "target_profile_path": targetProfilePath,
		"style_fidelity":     map[string]any{"score": 0.8, "dimensions": []any{}},
		"content_similarity": map[string]any{"score": 0.2},
		"identity_risk":      map[string]any{"score": 0.1, "flags": []any{}, "blocked": false},
		"decision":           "approved", "blockers": []any{}, "warnings": []any{}, "manual_review_required": false,
	}
	writeStyleArtifactFixture(t, root, "style-audits", auditID, "style-audit.json", audit)

	manifest := validSourceManifestDoc()
	manifest["asset_id"] = ref
	manifest["path"] = "reference.mp4"
	manifest["source"] = map[string]any{"type": "local", "provider": "isolated test"}
	manifest["integrity"] = map[string]any{"sha256": sourceHash, "size_bytes": len(sourceBytes), "mime": "video/mp4"}
	manifest["reference"] = map[string]any{"reference_id": "reference-style-test", "transferable": false}
	manifestPath, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	manifestHash, err := atelierFileSHA256(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	return sourceStyleTransferFixture{root: root, ref: ref, manifest: manifestPath, manifestHash: manifestHash, profileID: profileID, auditID: auditID, sourceHash: sourceHash}
}

func writeStyleArtifactFixture(t *testing.T, root, directory, id, filename string, value map[string]any) {
	t.Helper()
	path, err := atelierStyleArtifactPath(root, directory, id, filename)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(path, value); err != nil {
		t.Fatal(err)
	}
}

func completeSourceStyleTransferDeclaration() *sourceStyleTransferDeclaration {
	boolean := func(value bool) *bool { return &value }
	return &sourceStyleTransferDeclaration{
		CommercialUse: boolean(false), ReferenceRightsConfirmed: boolean(true), RiskItemsReviewed: boolean(true),
		HasBrandAssets: boolean(false), HasPeople: boolean(true), HasThirdPartyMusic: boolean(false),
	}
}

func sourceStyleTransferBlockerCode(t *testing.T, result any) string {
	t.Helper()
	payload, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("expected response map, got %T", result)
	}
	blockers, ok := payload["blockers"].([]map[string]any)
	if !ok || len(blockers) == 0 {
		t.Fatalf("expected a style-transfer blocker, got %#v", payload)
	}
	return asString(blockers[0]["code"])
}

func TestSourceStyleTransferLinkPersistsLineageAndPreservesSourceRights(t *testing.T) {
	fixture := seedSourceStyleTransferFixture(t)
	before, err := os.ReadFile(fixture.manifest)
	if err != nil {
		t.Fatal(err)
	}
	var original map[string]any
	if err := readJSON(fixture.manifest, &original); err != nil {
		t.Fatal(err)
	}
	originalRights := asMap(original["rights"])
	result, rpcErr := sourceStyleTransferLink(requestInput{
		WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref, ExpectedManifestSHA256: fixture.manifestHash,
		StyleProfileID: fixture.profileID, StyleAuditID: fixture.auditID, StyleTransferDeclaration: completeSourceStyleTransferDeclaration(),
	})
	if rpcErr != nil {
		t.Fatalf("unexpected style link error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "updated" || payload["style_profile_id"] != fixture.profileID || payload["style_audit_id"] != fixture.auditID {
		t.Fatalf("unexpected style link result: %#v", payload)
	}
	after, err := os.ReadFile(fixture.manifest)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) == string(after) {
		t.Fatal("source manifest should persist the style profile, audit and declaration")
	}
	var saved map[string]any
	if err := readJSON(fixture.manifest, &saved); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(originalRights, asMap(saved["rights"])) {
		t.Fatalf("style linkage must not alter source rights: before=%#v after=%#v", originalRights, saved["rights"])
	}
	reference := asMap(saved["reference"])
	if reference["style_profile_id"] != fixture.profileID || reference["originality_report_id"] != fixture.auditID || reference["transferable"] != false {
		t.Fatalf("style lineage must preserve existing reference fields: %#v", reference)
	}
	declaration := asMap(reference["style_transfer_declaration"])
	if declaration["commercial_use"] != false || declaration["reference_rights_confirmed"] != true || declaration["has_people"] != true || declaration["has_third_party_music"] != false {
		t.Fatalf("declaration values must persist exactly as entered: %#v", declaration)
	}

	readResult, readErr := sourceManifestGet(requestInput{WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref})
	if readErr != nil {
		t.Fatalf("unexpected source manifest read error: %v", readErr)
	}
	styleTransfer := asMap(readResult.(map[string]any)["style_transfer"])
	if styleTransfer["profile_state"] != "ready" || styleTransfer["audit_record_state"] != "ready" || styleTransfer["audit_state"] != "approved" {
		t.Fatalf("stored style artifacts should be restored on read: %#v", styleTransfer)
	}
	if asMap(styleTransfer["profile"])["id"] != fixture.profileID || asMap(styleTransfer["audit"])["id"] != fixture.auditID {
		t.Fatalf("source read should include persisted profile and audit documents: %#v", styleTransfer)
	}
}

func TestSourceStyleTransferLinkAllowsRestrictedSourceWithoutGrantingUsePermissions(t *testing.T) {
	fixture := seedSourceStyleTransferFixture(t)
	var manifest map[string]any
	if err := readJSON(fixture.manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	rights := asMap(manifest["rights"])
	rights["status"] = "restricted"
	rights["commercial_use"] = false
	rights["permissions"] = map[string]any{
		sourcePermissionDraftUse:       "unknown",
		sourcePermissionCrossProject:   "unknown",
		sourcePermissionPublicOutput:   "unknown",
		sourcePermissionRedistribution: "unknown",
	}
	if err := writeJSON(fixture.manifest, manifest); err != nil {
		t.Fatal(err)
	}
	manifestHash, err := atelierFileSHA256(fixture.manifest)
	if err != nil {
		t.Fatal(err)
	}
	fixture.manifestHash = manifestHash
	originalRights := asMap(manifest["rights"])
	result, rpcErr := sourceStyleTransferLink(requestInput{
		WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref, ExpectedManifestSHA256: fixture.manifestHash,
		StyleProfileID: fixture.profileID, StyleAuditID: fixture.auditID, StyleTransferDeclaration: completeSourceStyleTransferDeclaration(),
	})
	if rpcErr != nil {
		t.Fatalf("unexpected style link error: %v", rpcErr)
	}
	if asString(asMap(result)["state"]) != "updated" {
		t.Fatalf("style analysis linkage should not require ungranted usage permissions: %#v", result)
	}
	var saved map[string]any
	if err := readJSON(fixture.manifest, &saved); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(originalRights, asMap(saved["rights"])) {
		t.Fatalf("style linkage must preserve restricted source rights: before=%#v after=%#v", originalRights, saved["rights"])
	}
}

func TestConcurrentSourceStyleLinksUseOneManifestVersion(t *testing.T) {
	fixture := seedSourceStyleTransferFixture(t)
	start := make(chan struct{})
	results := make(chan string, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			result, rpcErr := sourceStyleTransferLink(requestInput{
				WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref, ExpectedManifestSHA256: fixture.manifestHash,
				StyleProfileID: fixture.profileID, StyleAuditID: fixture.auditID, StyleTransferDeclaration: completeSourceStyleTransferDeclaration(),
			})
			if rpcErr != nil {
				results <- "error: " + rpcErr.Message
				return
			}
			results <- asString(asMap(result)["state"])
		}()
	}
	close(start)
	workers.Wait()
	close(results)
	updated, conflicted := 0, 0
	for state := range results {
		switch state {
		case "updated":
			updated++
		case "conflict":
			conflicted++
		default:
			t.Fatalf("unexpected concurrent link result: %s", state)
		}
	}
	if updated != 1 || conflicted != 1 {
		t.Fatalf("the shared manifest version should permit one winner: updated=%d conflicted=%d", updated, conflicted)
	}
}

func TestStyleTransferAndShotSourceWritesDoNotLoseManifestUpdates(t *testing.T) {
	fixture := seedSourceStyleTransferFixture(t)
	item := seedShotCreative(t, fixture.root)
	start := make(chan struct{})
	styleResults := make(chan map[string]any, 1)
	styleErrors := make(chan *himindjsonrpc.Error, 1)
	shotResults := make(chan map[string]any, 1)
	shotErrors := make(chan *himindjsonrpc.Error, 1)
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		<-start
		result, rpcErr := sourceStyleTransferLink(requestInput{
			WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref, ExpectedManifestSHA256: fixture.manifestHash,
			StyleProfileID: fixture.profileID, StyleAuditID: fixture.auditID, StyleTransferDeclaration: completeSourceStyleTransferDeclaration(),
		})
		if rpcErr != nil {
			styleErrors <- rpcErr
			return
		}
		styleResults <- asMap(result)
	}()
	go func() {
		defer workers.Done()
		<-start
		result, rpcErr := shotSourceLinkCapability(requestInput{
			WorkspaceRoot: fixture.root, CreativeID: item.ID, CreativeRevision: item.Revision,
			ShotID: "shot1", SourceManifestRef: fixture.ref, SourceAction: "attach",
		})
		if rpcErr != nil {
			shotErrors <- rpcErr
			return
		}
		shotResults <- asMap(result)
	}()
	close(start)
	workers.Wait()
	select {
	case err := <-styleErrors:
		t.Fatalf("style transfer link failed: %v", err)
	default:
	}
	select {
	case err := <-shotErrors:
		t.Fatalf("shot source link failed: %v", err)
	default:
	}
	style := <-styleResults
	shot := <-shotResults
	if shot["state"] != "attached" {
		t.Fatalf("expected source media to attach to the shot: %#v", shot)
	}
	if style["state"] == "conflict" {
		currentHash, err := atelierFileSHA256(fixture.manifest)
		if err != nil {
			t.Fatal(err)
		}
		result, rpcErr := sourceStyleTransferLink(requestInput{
			WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref, ExpectedManifestSHA256: currentHash,
			StyleProfileID: fixture.profileID, StyleAuditID: fixture.auditID, StyleTransferDeclaration: completeSourceStyleTransferDeclaration(),
		})
		if rpcErr != nil || asString(asMap(result)["state"]) != "updated" {
			t.Fatalf("style linkage should succeed from the winning manifest version: result=%#v err=%v", result, rpcErr)
		}
	} else if style["state"] != "updated" {
		t.Fatalf("unexpected style link state: %#v", style)
	}
	manifest, err := loadAtelierSourceManifest(fixture.root, fixture.ref)
	if err != nil {
		t.Fatal(err)
	}
	if asMap(manifest["reference"])["style_profile_id"] != fixture.profileID || !containsStringValue(asStringSlice(asMap(manifest["usage"])["shot_ids"]), "shot1") {
		t.Fatalf("concurrent writes lost style or shot lineage: %#v", manifest)
	}
}

func TestSourceStyleTransferLinkRejectsSourceHashAndPathMismatches(t *testing.T) {
	for _, test := range []struct {
		name     string
		mutate   func(*testing.T, sourceStyleTransferFixture)
		wantCode string
	}{
		{
			name: "source_file_hash_changed",
			mutate: func(t *testing.T, fixture sourceStyleTransferFixture) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(fixture.root, "reference.mp4"), []byte("changed-source-bytes"), 0644); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: "STYLE_SOURCE_INTEGRITY_UNVERIFIED",
		},
		{
			name: "profile_hash_mismatch",
			mutate: func(t *testing.T, fixture sourceStyleTransferFixture) {
				t.Helper()
				profilePath, err := atelierStyleArtifactPath(fixture.root, "style-profiles", fixture.profileID, "style-profile.json")
				if err != nil {
					t.Fatal(err)
				}
				var profile map[string]any
				if err := readJSON(profilePath, &profile); err != nil {
					t.Fatal(err)
				}
				asMap(profile["source"])["sha256"] = strings.Repeat("c", 64)
				if err := writeJSON(profilePath, profile); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: "STYLE_SOURCE_HASH_MISMATCH",
		},
		{
			name: "profile_path_mismatch",
			mutate: func(t *testing.T, fixture sourceStyleTransferFixture) {
				t.Helper()
				profilePath, err := atelierStyleArtifactPath(fixture.root, "style-profiles", fixture.profileID, "style-profile.json")
				if err != nil {
					t.Fatal(err)
				}
				var profile map[string]any
				if err := readJSON(profilePath, &profile); err != nil {
					t.Fatal(err)
				}
				asMap(profile["source"])["path"] = "other.mp4"
				if err := writeJSON(profilePath, profile); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: "STYLE_SOURCE_PATH_MISMATCH",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := seedSourceStyleTransferFixture(t)
			test.mutate(t, fixture)
			before, err := os.ReadFile(fixture.manifest)
			if err != nil {
				t.Fatal(err)
			}
			result, rpcErr := sourceStyleTransferLink(requestInput{
				WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref, ExpectedManifestSHA256: fixture.manifestHash,
				StyleProfileID: fixture.profileID, StyleAuditID: fixture.auditID, StyleTransferDeclaration: completeSourceStyleTransferDeclaration(),
			})
			if rpcErr != nil {
				t.Fatalf("unexpected rpc error: %v", rpcErr)
			}
			if code := sourceStyleTransferBlockerCode(t, result); code != test.wantCode {
				t.Fatalf("expected blocker %s, got %s: %#v", test.wantCode, code, result)
			}
			after, err := os.ReadFile(fixture.manifest)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatal("a rejected source/profile mismatch must not modify the source manifest")
			}
		})
	}
}

func TestSourceStyleTransferLinkRejectsStaleManifestAndIncompleteDeclaration(t *testing.T) {
	t.Run("stale_manifest_conflict", func(t *testing.T) {
		fixture := seedSourceStyleTransferFixture(t)
		var manifest map[string]any
		if err := readJSON(fixture.manifest, &manifest); err != nil {
			t.Fatal(err)
		}
		asMap(manifest["rights"])["license"] = "changed-after-read"
		if err := writeJSON(fixture.manifest, manifest); err != nil {
			t.Fatal(err)
		}
		currentHash, err := atelierFileSHA256(fixture.manifest)
		if err != nil {
			t.Fatal(err)
		}
		result, rpcErr := sourceStyleTransferLink(requestInput{
			WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref, ExpectedManifestSHA256: fixture.manifestHash,
			StyleProfileID: fixture.profileID, StyleAuditID: fixture.auditID, StyleTransferDeclaration: completeSourceStyleTransferDeclaration(),
		})
		if rpcErr != nil {
			t.Fatalf("unexpected rpc error: %v", rpcErr)
		}
		payload := result.(map[string]any)
		if payload["state"] != "conflict" || payload["manifest_sha256"] != currentHash {
			t.Fatalf("expected current manifest version conflict: %#v", payload)
		}
	})

	t.Run("risk_review_required", func(t *testing.T) {
		fixture := seedSourceStyleTransferFixture(t)
		declaration := completeSourceStyleTransferDeclaration()
		*declaration.RiskItemsReviewed = false
		_, rpcErr := sourceStyleTransferLink(requestInput{
			WorkspaceRoot: fixture.root, SourceManifestRef: fixture.ref, ExpectedManifestSHA256: fixture.manifestHash,
			StyleProfileID: fixture.profileID, StyleAuditID: fixture.auditID, StyleTransferDeclaration: declaration,
		})
		if rpcErr == nil {
			t.Fatal("saving must require an explicit completed risk review")
		}
	})
}
