package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validWorkflowManifestDoc() map[string]any {
	return map[string]any{
		"schema":  "himind.workflow-manifest.v1",
		"id":      "workflow.data-explainer",
		"version": "1.0.0",
		"name":    "数据解释",
		"family":  "data-explainer",
		"status":  "ready",
		"modes":   []any{"deterministic", "hybrid"},
		"stages": []any{
			map[string]any{"id": "plan", "title": "规划", "kind": "creative", "approval_required": true},
			map[string]any{"id": "render", "title": "渲染", "kind": "render"},
		},
		"capabilities": []any{"media.workbench.plan.validate", "media.workbench.render.start"},
		"quality_profile": map[string]any{
			"universal_gates": []any{"renderable", "license"},
			"family_gates":    []any{"data_contract"},
		},
		"material_sourcing": map[string]any{
			"local_first":             true,
			"require_source_manifest": true,
			"allowed_sources":         []any{"local", "download", "stock"},
			"fallback_chain":          []any{"local", "stock", "programmatic"},
		},
		"asset_promotion": map[string]any{
			"allowed_types":     []any{"shot", "style", "technique"},
			"requires_qa":       true,
			"requires_license":  true,
			"requires_approval": true,
		},
	}
}

func validProductionRecordDoc() map[string]any {
	hash := strings.Repeat("a", 64)
	return map[string]any{
		"schema":          "himind.production-record.v1",
		"id":              "production-001",
		"revision":        2,
		"created_at":      "2026-10-25T00:00:00+08:00",
		"status":          "reviewed",
		"workflow_run_id": "workflow_run_test-001",
		"workflow": map[string]any{
			"id": "workflow.data-explainer", "version": "1.0.0", "family": "data-explainer", "mode": "deterministic",
		},
		"timeline": map[string]any{"id": "timeline-001", "version": "himind.timeline.v1", "revision": 2, "sha256": hash},
		"assets": []any{
			map[string]any{"id": "asset-1", "kind": "video", "path": "assets/a.mp4", "source_manifest": "sources/a.json", "sha256": hash},
		},
		"deliverables": []any{
			map[string]any{"id": "master", "kind": "video/mp4", "path": "artifacts/master.mp4", "sha256": hash},
		},
		"qa_reports": []any{
			map[string]any{"id": "qa-1", "status": "passed", "blocking_count": 0},
		},
		"approvals": []any{
			map[string]any{"id": "approval-1", "revision": 2, "approved_by": "user", "approved_at": "2026-10-25T01:00:00+08:00", "scope": "render"},
		},
		"costs": map[string]any{"currency": "USD", "estimated_usd": 0, "actual_usd": 0},
		"lineage": map[string]any{
			"parent_production_ids": []any{}, "source_manifest_ids": []any{"asset-1"}, "generator_manifest_ids": []any{},
			"candidate_ids": []any{"candidate-test-001"}, "task_ids": []any{"task-test-001"},
		},
	}
}

func validSourceManifestDoc() map[string]any {
	return map[string]any{
		"schema":   "himind.source-manifest.v1",
		"asset_id": "asset-city-night",
		"kind":     "video",
		"path":     "assets/city-night.mp4",
		"source": map[string]any{
			"type": "stock", "provider": "wikimedia-commons", "url": "https://commons.wikimedia.org/wiki/File:Example.webm",
			"page_url": "https://commons.wikimedia.org/wiki/File:Example.webm", "author": "Example",
			"retrieved_at": "2026-10-25T01:00:00+08:00", "download_tool": "curl", "query": "city night rain",
		},
		"rights": map[string]any{
			"status": "verified", "license": "CC BY 4.0", "license_url": "https://creativecommons.org/licenses/by/4.0/",
			"commercial_use": true, "attribution_required": true, "attribution": "Example, CC BY 4.0",
		},
		"integrity": map[string]any{
			"sha256": strings.Repeat("b", 64), "size_bytes": 1024, "mime": "video/mp4", "duration_seconds": 12.5,
		},
		"usage":  map[string]any{"project_id": "project-001", "purpose": "b-roll", "transformations": []any{"trim", "color-grade"}},
		"status": "ready",
	}
}

func issueCodes(issues []map[string]any) map[string]bool {
	out := map[string]bool{}
	for _, item := range issues {
		out[asString(item["code"])] = true
	}
	return out
}

func TestWorkflowManifestContractAcceptsValidDocument(t *testing.T) {
	result, rpcErr := contractValidateCapability(requestInput{ContractKind: "workflow_manifest", Document: validWorkflowManifestDoc()})
	if rpcErr != nil {
		t.Fatalf("unexpected rpc error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["valid"] != true || payload["state"] != "ready" {
		t.Fatalf("expected valid workflow manifest, got %#v", payload)
	}
}

func TestWorkflowManifestContractRejectsInvalidModeAndMissingGates(t *testing.T) {
	doc := validWorkflowManifestDoc()
	doc["modes"] = []any{"freeform"}
	doc["quality_profile"] = map[string]any{"universal_gates": []any{}}
	issues := validateWorkflowManifest(doc)
	codes := issueCodes(issues)
	if !codes["WORKFLOW_MODE_INVALID"] || !codes["WORKFLOW_QUALITY_GATES_MISSING"] {
		t.Fatalf("expected invalid mode and missing gates, got %#v", issues)
	}
}

func TestProductionRecordContractAcceptsValidDocument(t *testing.T) {
	result, rpcErr := contractValidateCapability(requestInput{ContractKind: "production_record", Document: validProductionRecordDoc()})
	if rpcErr != nil {
		t.Fatalf("unexpected rpc error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["valid"] != true || payload["state"] != "ready" {
		t.Fatalf("expected valid production record, got %#v", payload)
	}
}

func TestProductionRecordRequiresApprovalAndPassingQA(t *testing.T) {
	doc := validProductionRecordDoc()
	doc["approvals"] = []any{}
	doc["qa_reports"] = []any{map[string]any{"id": "qa-1", "status": "failed", "blocking_count": 1}}
	codes := issueCodes(validateProductionRecord(doc))
	if !codes["PRODUCTION_APPROVAL_MISSING"] || !codes["PRODUCTION_QA_MISSING"] {
		t.Fatalf("expected approval and QA blockers, got %#v", codes)
	}
}

func TestSourceManifestContractAcceptsVerifiedDownload(t *testing.T) {
	result, rpcErr := contractValidateCapability(requestInput{ContractKind: "source_manifest", Document: validSourceManifestDoc()})
	if rpcErr != nil {
		t.Fatalf("unexpected rpc error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["valid"] != true || payload["state"] != "ready" {
		t.Fatalf("expected valid source manifest, got %#v", payload)
	}
}

func TestSourceManifestPermissionScopesDefaultToUnknown(t *testing.T) {
	doc := validSourceManifestDoc()
	if issues := validateSourceManifest(doc); len(issues) > 0 {
		t.Fatalf("legacy manifest without scope fields should remain valid: %#v", issues)
	}
	permissions := sourcePermissionStates(doc)
	for _, scope := range sourcePermissionScopes {
		if permissions[scope] != "unknown" {
			t.Fatalf("missing %s permission should be unknown, got %#v", scope, permissions)
		}
	}

	rights := asMap(doc["rights"])
	rights["status"] = "unknown"
	rights["commercial_use"] = true
	rights["permissions"] = map[string]any{sourcePermissionPublicOutput: "allowed"}
	codes := issueCodes(validateSourceManifest(doc))
	if !codes["SOURCE_PERMISSION_UNVERIFIED"] || !codes["SOURCE_COMMERCIAL_USE_UNVERIFIED"] {
		t.Fatalf("commercial_use and license must not authorize a public-output scope: %#v", codes)
	}
	rights["status"] = "verified"
	permissionValues := asMap(rights["permissions"])
	permissionValues[sourcePermissionPublicOutput] = "permitted"
	if codes := issueCodes(validateSourceManifest(doc)); !codes["SOURCE_PERMISSION_INVALID"] {
		t.Fatalf("invalid scope values should be rejected: %#v", codes)
	}
	rights["permissions"] = map[string]any{
		sourcePermissionDraftUse:       "denied",
		sourcePermissionCrossProject:   "allowed",
		sourcePermissionPublicOutput:   "unknown",
		sourcePermissionRedistribution: "denied",
	}
	if issues := validateSourceManifest(doc); len(issues) > 0 {
		t.Fatalf("verified scopes should be independently valid: %#v", issues)
	}
	permissionStates := sourcePermissionStates(doc)
	if permissionStates[sourcePermissionDraftUse] != "denied" || permissionStates[sourcePermissionCrossProject] != "allowed" || permissionStates[sourcePermissionPublicOutput] != "unknown" || permissionStates[sourcePermissionRedistribution] != "denied" {
		t.Fatalf("one scope must not imply another: %#v", permissionStates)
	}
}

func TestSourceManifestBlocksUnknownCommercialUse(t *testing.T) {
	doc := validSourceManifestDoc()
	rights := asMap(doc["rights"])
	rights["status"] = "unknown"
	rights["commercial_use"] = true
	codes := issueCodes(validateSourceManifest(doc))
	if !codes["SOURCE_COMMERCIAL_USE_UNVERIFIED"] {
		t.Fatalf("expected commercial use blocker, got %#v", codes)
	}
}

func TestSourceManifestRequiresURLAndQueryForStock(t *testing.T) {
	doc := validSourceManifestDoc()
	source := asMap(doc["source"])
	delete(source, "url")
	delete(source, "query")
	codes := issueCodes(validateSourceManifest(doc))
	if !codes["SOURCE_URL_MISSING"] || !codes["SOURCE_QUERY_MISSING"] {
		t.Fatalf("expected URL and query blockers, got %#v", codes)
	}
}

func TestSourceManifestDistinguishesPageURLFromOriginalAssetURL(t *testing.T) {
	doc := validSourceManifestDoc()
	source := asMap(doc["source"])
	delete(source, "url")
	source["page_url"] = "https://example.test/source-page"

	for _, item := range validateSourceManifest(doc) {
		if item["code"] != "SOURCE_URL_MISSING" {
			continue
		}
		if item["stage"] != "source.url" || item["message"] != "缺少原始素材地址；来源页面可单独登记" || item["remediation"] != "补充 source.url（原始素材地址），source.page_url 用于来源页面" {
			t.Fatalf("missing raw asset URL should explain the separate page URL field: %#v", item)
		}
		return
	}
	t.Fatal("expected a missing original asset URL issue even when page_url is present")
}

func TestSourceManifestRejectsInvalidOriginalAssetURL(t *testing.T) {
	doc := validSourceManifestDoc()
	source := asMap(doc["source"])
	source["url"] = "file:///assets/city-night.mp4"
	source["page_url"] = "https://example.test/source-page"

	for _, item := range validateSourceManifest(doc) {
		if item["code"] != "SOURCE_URL_INVALID" {
			continue
		}
		if item["stage"] != "source.url" || item["message"] != "原始素材地址必须是 HTTP 或 HTTPS URL" {
			t.Fatalf("invalid raw asset URL should identify the field: %#v", item)
		}
		return
	}
	t.Fatal("expected a validation issue for a non-HTTP original asset URL")
}

func TestContractSchemasDeclareExpectedVersion(t *testing.T) {
	cases := map[string]string{
		"workflow-manifest.schema.json":         "himind.workflow-manifest.v1",
		"production-record.schema.json":         "himind.production-record.v1",
		"production-run-projection.schema.json": "himind.production-run-projection.v1",
		"source-manifest.schema.json":           "himind.source-manifest.v1",
	}
	for file, expected := range cases {
		raw, err := os.ReadFile(filepath.Join("schemas", file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		var schema map[string]any
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("decode %s: %v", file, err)
		}
		version := asString(asMap(asMap(schema["properties"])["schema"])["const"])
		if version != expected {
			t.Fatalf("%s schema const = %q, want %q", file, version, expected)
		}
	}
}

func TestProductionRecordCapabilityPersistsImmutableRevision(t *testing.T) {
	root := t.TempDir()
	document := validProductionRecordDoc()
	document["id"] = "production-test"
	document["revision"] = 1
	(document["approvals"].([]any)[0].(map[string]any))["revision"] = 1
	written, rpcErr := productionRecordCapability(requestInput{WorkspaceRoot: root, Document: document})
	if rpcErr != nil {
		t.Fatalf("unexpected error: %v", rpcErr)
	}
	payload := written.(map[string]any)
	if payload["state"] != "recorded" || payload["valid"] != true {
		t.Fatalf("unexpected record result: %#v", payload)
	}
	read, rpcErr := productionGetCapability(requestInput{WorkspaceRoot: root, ProductionID: "production-test"})
	if rpcErr != nil {
		t.Fatalf("unexpected get error: %v", rpcErr)
	}
	if read.(map[string]any)["production"].(map[string]any)["id"] != "production-test" {
		t.Fatalf("unexpected production: %#v", read)
	}
	duplicate, rpcErr := productionRecordCapability(requestInput{WorkspaceRoot: root, Document: document})
	if rpcErr == nil || duplicate != nil {
		t.Fatal("expected duplicate revision to fail")
	}
}

func TestProductionRecordCapabilityBlocksInvalidDocument(t *testing.T) {
	document := validProductionRecordDoc()
	document["approvals"] = []any{}
	result, rpcErr := productionRecordCapability(requestInput{WorkspaceRoot: t.TempDir(), Document: document})
	if rpcErr != nil {
		t.Fatalf("unexpected error: %v", rpcErr)
	}
	if result.(map[string]any)["state"] != "blocked" {
		t.Fatalf("expected blocked record: %#v", result)
	}
}
