package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seedCandidateForPromotion(t *testing.T, root string) candidate {
	t.Helper()
	projectItem := project{ID: "project-1", Name: "Promotion Test", Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now()}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem)
	item := candidate{
		ID: "candidate-1", ProjectID: projectItem.ID, CandidateType: "style_pack",
		Changes: map[string]any{"palette": []any{"#202020", "#20a0c0"}, "motion": "slow push"}, Evidence: []any{map[string]any{"kind": "manual-review", "summary": "promotion fixture reviewed"}},
		Status: "proposed", CreatedAt: now(),
	}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, "candidates", item.ID+".json"), item)
	return item
}

func TestCandidatePromoteNormalizesVerifiableArtifactAndAuditEvidence(t *testing.T) {
	root := t.TempDir()
	item := seedCandidateForPromotion(t, root)
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(artifactRoot, "video-artifact-r191.mp4")
	if err := os.WriteFile(videoPath, []byte("synthetic-r191-video"), 0644); err != nil {
		t.Fatal(err)
	}
	artifactItem, err := makeArtifact("video-artifact-r191", "video/mp4", videoPath, item.ProjectID, "browser-code", true)
	if err != nil {
		t.Fatal(err)
	}
	auditID := "style-audit-r191"
	audit := atelierTestStyleAudit(auditID, "style-reference-r191", "needs_review", false)
	audit["target_video_path"] = filepath.ToSlash(filepath.Join(metadataDir, artifactDir, filepath.Base(videoPath)))
	if err := writeJSON(filepath.Join(root, metadataDir, "style-audits", auditID, "style-audit.json"), audit); err != nil {
		t.Fatal(err)
	}
	item.Evidence = []any{
		map[string]any{"kind": "video_artifact", "artifact_id": artifactItem.ID, "sha256": nil},
		map[string]any{"kind": "style_audit", "id": auditID, "target_video_sha256": nil},
	}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, "candidates", item.ID+".json"), item)
	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: item.ID, Version: "1.0.0",
		Value: map[string]any{
			"license": "original", "rights_basis": "creator_owned",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":          map[string]any{"passed": true},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "promoted" {
		t.Fatalf("verifiable evidence should normalize and promote: %#v", payload)
	}
	asset := payload["asset"].(reusableAsset)
	payloadCandidate := payload["candidate"].(candidate)

	artifactEvidence := asMap(asset.Evidence[0])
	auditEvidence := asMap(asset.Evidence[1])
	if asString(artifactEvidence["sha256"]) != artifactItem.SHA256 || asString(auditEvidence["target_video_sha256"]) != artifactItem.SHA256 {
		t.Fatalf("promotion did not persist resolved evidence digests: %#v", asset.Evidence)
	}
	var persisted reusableAsset
	assetPath, err := reusableAssetFile(root, asset.ID, asset.Version)
	if err != nil {
		t.Fatal(err)
	}
	if err := readJSON(assetPath, &persisted); err != nil {
		t.Fatal(err)
	}
	if asString(asMap(persisted.Evidence[0])["sha256"]) != artifactItem.SHA256 || asString(asMap(persisted.Evidence[1])["target_video_sha256"]) != artifactItem.SHA256 {
		t.Fatalf("persisted asset lost normalized evidence digests: %#v", persisted.Evidence)
	}
	var persistedCandidate candidate
	if err := readJSON(filepath.Join(root, metadataDir, "candidates", item.ID+".json"), &persistedCandidate); err != nil {
		t.Fatal(err)
	}
	if asString(asMap(persistedCandidate.Evidence[0])["sha256"]) != artifactItem.SHA256 || asString(asMap(persistedCandidate.Evidence[1])["target_video_sha256"]) != artifactItem.SHA256 {
		t.Fatalf("promoted candidate retained stale null evidence: %#v", persistedCandidate.Evidence)
	}
	if asString(asMap(payloadCandidate.Evidence[0])["sha256"]) != artifactItem.SHA256 {
		t.Fatalf("promotion result retained stale candidate evidence: %#v", payloadCandidate.Evidence)
	}
}

func TestCandidatePromoteBlocksUnverifiableEvidenceWithoutWrites(t *testing.T) {
	for _, test := range []struct {
		name     string
		evidence []any
		wantCode string
	}{
		{name: "missing artifact", evidence: []any{map[string]any{"kind": "video_artifact", "artifact_id": "video-artifact-missing", "sha256": strings.Repeat("a", 64)}}, wantCode: "CANDIDATE_EVIDENCE_ARTIFACT_UNAVAILABLE"},
		{name: "missing audit", evidence: []any{map[string]any{"kind": "style_audit", "id": "style-audit-missing", "target_video_sha256": strings.Repeat("a", 64)}}, wantCode: "CANDIDATE_EVIDENCE_AUDIT_UNAVAILABLE"},
		{name: "missing artifact id", evidence: []any{map[string]any{"kind": "video_artifact", "sha256": strings.Repeat("a", 64)}}, wantCode: "CANDIDATE_EVIDENCE_ARTIFACT_ID_MISSING"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			item := seedCandidateForPromotion(t, root)
			item.Evidence = test.evidence
			writeCreativeTestJSON(t, filepath.Join(root, metadataDir, "candidates", item.ID+".json"), item)
			result, rpcErr := candidatePromote(requestInput{
				WorkspaceRoot: root, CandidateID: item.ID, Version: "1.0.0",
				Value: map[string]any{
					"license": "original", "rights_basis": "creator_owned",
					"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
					"qa":          map[string]any{"passed": true},
				},
			})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			payload := result.(map[string]any)
			if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))[test.wantCode] {
				t.Fatalf("expected %s blocker, got %#v", test.wantCode, payload)
			}
			assetPath, err := reusableAssetFile(root, "asset-1", "1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(assetPath); !os.IsNotExist(err) {
				t.Fatalf("blocked evidence must not write a reusable asset: %v", err)
			}
			var after candidate
			if err := readJSON(filepath.Join(root, metadataDir, "candidates", item.ID+".json"), &after); err != nil {
				t.Fatal(err)
			}
			if after.Status != "proposed" {
				t.Fatalf("blocked evidence must leave candidate proposed: %#v", after)
			}
		})
	}
}
func TestCandidatePromoteCreatesImmutableReusableAsset(t *testing.T) {
	root := t.TempDir()
	seedCandidateForPromotion(t, root)
	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: "candidate-1", Version: "1.2.3",
		Value: map[string]any{
			"license": "MIT", "approved_by": "user", "golden": []any{"golden/frame.png"},
			"rights_basis": "creator_owned", "permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":       map[string]any{"passed": true, "checks": []any{"palette", "pacing"}},
			"contract": map[string]any{"schema": "himind.style-profile.v1"},
		},
	})
	if rpcErr != nil {
		t.Fatalf("unexpected error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "promoted" {
		t.Fatalf("expected promoted, got %#v", payload)
	}
	assetPath := payload["asset_path"].(string)
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(assetPath))); err != nil {
		t.Fatalf("asset file missing: %v", err)
	}
	var updated candidate
	if err := readJSON(filepath.Join(root, metadataDir, "candidates", "candidate-1.json"), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Status != "promoted" || updated.PromotedAssetPath != assetPath {
		t.Fatalf("candidate promotion state not persisted: %#v", updated)
	}
	var asset reusableAsset
	if err := readJSON(filepath.Join(root, filepath.FromSlash(assetPath)), &asset); err != nil {
		t.Fatal(err)
	}
	if asset.Schema != reusableAssetSchema || asset.License != "MIT" || asset.SHA256 == "" {
		t.Fatalf("unexpected reusable asset: %#v", asset)
	}
	if asset.Rights["basis"] != "creator_owned" || asString(asMap(asset.Rights["permissions"])[sourcePermissionCrossProject]) != "allowed" {
		t.Fatalf("reusable asset must retain its explicit promotion rights: %#v", asset.Rights)
	}
	assetPermissions := asMap(asset.Rights["permissions"])
	if assetPermissions[sourcePermissionPublicOutput] != "unknown" || assetPermissions[sourcePermissionRedistribution] != "unknown" {
		t.Fatalf("cross-project permission must not imply public or redistribution permission: %#v", assetPermissions)
	}
}

func TestCandidatePromotePersistsExplicitCreatorOwnedScopeBoundaries(t *testing.T) {
	root := t.TempDir()
	seedCandidateForPromotion(t, root)
	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: "candidate-1", Version: "1.0.0",
		Value: map[string]any{
			"license": "original-local-only", "rights_basis": "creator_owned",
			"permissions": map[string]any{
				sourcePermissionDraftUse: "allowed", sourcePermissionCrossProject: "allowed",
				sourcePermissionPublicOutput: "denied", sourcePermissionRedistribution: "denied",
			},
			"qa": map[string]any{"passed": true},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "promoted" {
		t.Fatalf("expected promoted, got %#v", payload)
	}
	asset := payload["asset"].(reusableAsset)

	permissions := asMap(asset.Rights["permissions"])
	if permissions[sourcePermissionDraftUse] != "allowed" || permissions[sourcePermissionCrossProject] != "allowed" || permissions[sourcePermissionPublicOutput] != "denied" || permissions[sourcePermissionRedistribution] != "denied" {
		t.Fatalf("creator-owned scope boundaries were not preserved: %#v", permissions)
	}
}

func TestCandidatePromoteRequiresExplicitRightsBasisAndReusePermission(t *testing.T) {
	for _, test := range []struct {
		name      string
		promotion map[string]any
		wantCode  string
	}{
		{
			name: "missing_basis",
			promotion: map[string]any{
				"license": "MIT", "permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
				"qa": map[string]any{"passed": true},
			},
			wantCode: "CANDIDATE_RIGHTS_BASIS_MISSING",
		},
		{
			name: "missing_reuse_permission",
			promotion: map[string]any{
				"license": "MIT", "rights_basis": "creator_owned", "qa": map[string]any{"passed": true},
			},
			wantCode: "CANDIDATE_CROSS_PROJECT_PERMISSION_MISSING",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			seedCandidateForPromotion(t, root)
			result, rpcErr := candidatePromote(requestInput{WorkspaceRoot: root, CandidateID: "candidate-1", Value: test.promotion})
			if rpcErr != nil {
				t.Fatalf("unexpected rpc error: %v", rpcErr)
			}
			payload := result.(map[string]any)
			blockers := payload["blockers"].([]map[string]any)
			if payload["state"] != "blocked" || len(blockers) != 1 || blockers[0]["code"] != test.wantCode {
				t.Fatalf("expected %s blocker, got %#v", test.wantCode, payload)
			}
		})
	}
}

func TestCandidatePromoteRejectsMalformedAssetPackContractBeforeWrites(t *testing.T) {
	for _, test := range []struct {
		name     string
		contract map[string]any
	}{
		{name: "missing pack id", contract: map[string]any{"schema": reusableAssetPackContractSchema, "version": "1.0.0"}},
		{name: "wrong schema with pack id", contract: map[string]any{"schema": "himind.style-profile.v1", "pack_id": "demo", "version": "1.0.0"}},
		{name: "missing schema with pack id", contract: map[string]any{"pack_id": "demo", "version": "1.0.0"}},
		{name: "missing version", contract: map[string]any{"schema": reusableAssetPackContractSchema, "pack_id": "demo"}},
		{name: "invalid pack id", contract: map[string]any{"schema": reusableAssetPackContractSchema, "pack_id": "Invalid Pack", "version": "1.0.0"}},
		{name: "invalid version", contract: map[string]any{"schema": reusableAssetPackContractSchema, "pack_id": "demo", "version": "v1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			item := seedCandidateForPromotion(t, root)
			result, rpcErr := candidatePromote(requestInput{
				WorkspaceRoot: root, CandidateID: item.ID, Version: "1.0.0",
				Value: map[string]any{
					"license": "MIT", "rights_basis": "creator_owned",
					"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
					"qa":          map[string]any{"passed": true},
					"contract":    test.contract,
				},
			})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			payload := result.(map[string]any)
			if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["CANDIDATE_ASSET_PACK_CONTRACT_INVALID"] {
				t.Fatalf("malformed Asset Pack contract must block promotion: %#v", payload)
			}
			assetPath, err := reusableAssetFile(root, "asset-1", "1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(assetPath); !os.IsNotExist(err) {
				t.Fatalf("blocked contract must not write a reusable asset: %v", err)
			}
			var after candidate
			if err := readJSON(filepath.Join(root, metadataDir, "candidates", item.ID+".json"), &after); err != nil {
				t.Fatal(err)
			}
			if after.Status != "proposed" {
				t.Fatalf("blocked contract must leave the candidate proposed: %#v", after)
			}
		})
	}
}

func TestCandidatePromoteRequiresExactAssetPackVersion(t *testing.T) {
	tests := []struct {
		name        string
		packID      string
		packVersion string
		createPack  bool
		wantPromote bool
	}{
		{name: "exact version exists", packID: "demo", packVersion: "1.0.0", createPack: true, wantPromote: true},
		{name: "pack missing", packID: "r109-missing-pack", packVersion: "1.0.0"},
		{name: "selected version missing", packID: "demo", packVersion: "2.0.0", createPack: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			item := seedCandidateForPromotion(t, root)
			if test.createPack {
				writeAssetPackFixture(t, root)
			}
			contract := map[string]any{
				"schema":  reusableAssetPackContractSchema,
				"pack_id": test.packID,
				"version": test.packVersion,
			}
			result, rpcErr := candidatePromote(requestInput{
				WorkspaceRoot: root, CandidateID: item.ID, Version: "1.0.0",
				Value: map[string]any{
					"license": "MIT", "rights_basis": "creator_owned",
					"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
					"qa":          map[string]any{"passed": true}, "contract": contract,
				},
			})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			payload := result.(map[string]any)
			assetPath, err := reusableAssetFile(root, "asset-1", "1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			if test.wantPromote {
				if payload["state"] != "promoted" {
					t.Fatalf("existing exact Asset Pack should allow promotion: %#v", payload)
				}
				asset := payload["asset"].(reusableAsset)

				if asString(asset.Contract["pack_id"]) != test.packID || asString(asset.Contract["version"]) != test.packVersion {
					t.Fatalf("promotion must retain the validated Pack identity: %#v", asset.Contract)
				}
				return
			}
			if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["CANDIDATE_ASSET_PACK_NOT_FOUND"] {
				t.Fatalf("missing or stale Pack identity must block: %#v", payload)
			}
			if _, err := os.Stat(assetPath); !os.IsNotExist(err) {
				t.Fatalf("blocked Pack identity must not write a reusable asset: %v", err)
			}
			var after candidate
			if err := readJSON(filepath.Join(root, metadataDir, "candidates", item.ID+".json"), &after); err != nil {
				t.Fatal(err)
			}
			if after.Status != "proposed" {
				t.Fatalf("blocked Pack identity must preserve candidate state: %#v", after)
			}
		})
	}
}

func TestCandidatePromoteChecksSourcePermissionInsteadOfLicense(t *testing.T) {
	for _, state := range []string{"unknown", "denied", "allowed"} {
		t.Run(state, func(t *testing.T) {
			root := t.TempDir()
			item := seedCandidateForPromotion(t, root)
			ref := "src-candidate-rights"
			manifest := validSourceManifestDoc()
			rights := asMap(manifest["rights"])
			rights["permissions"] = map[string]any{sourcePermissionCrossProject: state}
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
			item.SourceManifestRefs = []string{ref}
			writeCreativeTestJSON(t, filepath.Join(root, metadataDir, "candidates", item.ID+".json"), item)
			result, rpcErr := candidatePromote(requestInput{
				WorkspaceRoot: root, CandidateID: item.ID,
				Value: map[string]any{
					"license": "MIT", "rights_basis": "source_manifests",
					"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
					"qa":          map[string]any{"passed": true},
				},
			})
			if rpcErr != nil {
				t.Fatalf("unexpected rpc error: %v", rpcErr)
			}
			payload := result.(map[string]any)
			if state == "allowed" {
				if payload["state"] != "promoted" {
					t.Fatalf("verified explicit permission should pass: %#v", payload)
				}
				asset := payload["asset"].(reusableAsset)

				if len(asset.SourceManifestRefs) != 1 || asset.SourceManifestRefs[0] != ref || asset.Rights["basis"] != "source_manifests" {
					t.Fatalf("promotion must retain candidate source lineage and basis: %#v", asset)
				}
				assetPermissions := asMap(asset.Rights["permissions"])
				if assetPermissions[sourcePermissionCrossProject] != "allowed" || assetPermissions[sourcePermissionPublicOutput] != "unknown" || assetPermissions[sourcePermissionRedistribution] != "unknown" {
					t.Fatalf("promotion must retain each inherited source scope without inference: %#v", assetPermissions)
				}
				return
			}
			if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["SOURCE_RIGHTS_SCOPE_NOT_ALLOWED"] {
				t.Fatalf("%s source permission must block despite the candidate license: %#v", state, payload)
			}
		})
	}
}

func TestCandidatePromoteBlocksExplicitlyDeniedProjectDraftUse(t *testing.T) {
	root := t.TempDir()
	item := seedCandidateForPromotion(t, root)
	ref := "src-candidate-draft-denied"
	manifest := validSourceManifestDoc()
	asMap(manifest["rights"])["permissions"] = map[string]any{
		sourcePermissionDraftUse:     "denied",
		sourcePermissionCrossProject: "allowed",
	}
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
	item.SourceManifestRefs = []string{ref}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, "candidates", item.ID+".json"), item)

	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: item.ID,
		Value: map[string]any{
			"license": "MIT", "rights_basis": "source_manifests",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":          map[string]any{"passed": true},
		},
	})
	if rpcErr != nil {
		t.Fatalf("unexpected error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["SOURCE_DRAFT_USE_DENIED"] {
		t.Fatalf("candidate sourced from a denied draft-use asset must not be promoted: %#v", payload)
	}
	if _, err := os.Stat(filepath.Join(root, metadataDir, "candidates", item.ID+".json")); err != nil {
		t.Fatalf("blocked promotion must preserve the candidate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, metadataDir, "library", "assets", "asset-1", "1.0.0", "asset.json")); !os.IsNotExist(err) {
		t.Fatalf("blocked promotion must not create a reusable asset: %v", err)
	}
}

func TestCandidatePromoteBlocksFailedQA(t *testing.T) {
	root := t.TempDir()
	seedCandidateForPromotion(t, root)
	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: "candidate-1", Version: "1.0.0",
		Value: map[string]any{"license": "MIT", "qa": map[string]any{"passed": false}},
	})
	if rpcErr != nil {
		t.Fatalf("unexpected error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" {
		t.Fatalf("expected blocked promotion, got %#v", payload)
	}
}

func TestCandidatePromoteRequiresExplicitPassedQA(t *testing.T) {
	for _, qa := range []map[string]any{
		{"checks": []any{"visual"}},
		{"passed": "true", "checks": []any{"visual"}},
	} {
		t.Run(asString(qa["passed"]), func(t *testing.T) {
			root := t.TempDir()
			seedCandidateForPromotion(t, root)
			result, rpcErr := candidatePromote(requestInput{
				WorkspaceRoot: root, CandidateID: "candidate-1",
				Value: map[string]any{
					"license": "MIT", "rights_basis": "creator_owned",
					"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
					"qa":          qa,
				},
			})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			payload := result.(map[string]any)
			if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["CANDIDATE_QA_RESULT_UNCONFIRMED"] {
				t.Fatalf("QA without a boolean passed=true result must block promotion: %#v", payload)
			}
		})
	}
}
