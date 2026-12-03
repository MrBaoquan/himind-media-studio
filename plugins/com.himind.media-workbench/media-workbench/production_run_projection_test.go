package main

import "testing"

func workflowRunProjectionFixture() map[string]any {
	return map[string]any{
		"run": map[string]any{
			"run_id": "workflow_run_demo-001", "status": "waiting", "current_step_id": "review",
			"completion_mode": "full", "runtime_provider": "himind.builtin", "workspace_ref": "workspace-demo",
			"steps":      []any{map[string]any{"step_id": "render", "title": "生成预览", "status": "succeeded", "attempt": 1}, map[string]any{"step_id": "review", "title": "人工审看", "status": "waiting", "attempt": 1}},
			"approvals":  []any{map[string]any{"approval_id": "approval-runtime-1", "status": "pending", "capability_id": "media.workbench.render.start"}},
			"artifacts":  []any{map[string]any{"artifact_id": "artifact-preview-1", "artifact_type": "video/mp4", "name": "preview.mp4"}},
			"created_at": "2026-10-27T00:00:00Z", "updated_at": "2026-10-27T00:10:00Z",
		},
		"interaction": map[string]any{"business_context": map[string]any{
			"workflow": map[string]any{"id": "com.himind.workflow.video", "version": "1.2.0", "package_digest": "digest-123"},
			"input":    map[string]any{"creative_id": "creative-demo", "creative_revision": 7, "project_id": "project-demo", "timeline_id": "timeline-demo", "timeline_revision": 3},
		}},
		"workflow":            map[string]any{"package": map[string]any{"id": "com.himind.workflow.video", "version": "1.2.0"}},
		"interaction_request": map[string]any{"kind": "feedback", "required_action": "submit_feedback", "status": "pending", "description": "补充修改意见"},
		"events":              []any{map[string]any{"event_id": "event-1"}},
		"projections":         []any{},
	}
}

func creativeRunProjectionFixture(revision int, digest string) map[string]any {
	return map[string]any{
		"id": "creative-demo", "revision": revision, "status": "approved",
		"links": map[string]any{"project_id": "project-demo"},
		"production": map[string]any{"workflow_binding": map[string]any{
			"workflow_id": "com.himind.workflow.video", "version": "1.2.0", "package_digest": digest,
		}},
	}
}

func TestProductionRunProjectionCarriesStableReferencesAndRecovery(t *testing.T) {
	projection := projectProductionRun(workflowRunProjectionFixture(), requestInput{
		WorkflowRunID:    "workflow_run_demo-001",
		CreativeSnapshot: creativeRunProjectionFixture(7, "digest-123"),
		CandidateRefs:    []map[string]any{{"candidate_id": "candidate-demo-1", "status": "validated", "creative_revision": 7}},
		QARefs:           []map[string]any{{"qa_id": "qa-demo-1", "status": "passed", "creative_revision": 7}},
		ApprovalRefs:     []map[string]any{{"approval_id": "approval-demo-1", "status": "approved", "revision": 7}},
		ProductionRecord: map[string]any{"id": "production-demo-1", "revision": 2, "status": "previewed", "workflow_run_id": "workflow_run_demo-001"},
	})

	if projection["state"] != "ready" || projection["schema"] != productionRunProjectionSchema {
		t.Fatalf("unexpected projection state/schema: %#v", projection)
	}
	if projection["run_id"] != "workflow_run_demo-001" {
		t.Fatalf("run id was not preserved: %#v", projection["run_id"])
	}
	workflow := asMap(projection["workflow"])
	if workflow["id"] != "com.himind.workflow.video" || workflow["version"] != "1.2.0" || workflow["match_status"] != "matched" {
		t.Fatalf("workflow reference mismatch: %#v", workflow)
	}
	inputs := asMap(projection["inputs"])
	if asInt(inputs["timeline_revision"]) != 3 || asString(inputs["project_id"]) != "project-demo" {
		t.Fatalf("input revisions/project were lost: %#v", inputs)
	}
	if asMap(projection["recovery"])["available"] != true || asMap(projection["recovery"])["command"] != "workflow.run.feedback" {
		t.Fatalf("waiting run must expose Agent recovery route: %#v", projection["recovery"])
	}
	if asMap(projection["production_record"])["id"] != "production-demo-1" {
		t.Fatalf("production record reference was lost: %#v", projection["production_record"])
	}
	if asMap(projection["candidates"])["total"] != 1 || asMap(projection["qa_reports"])["total"] != 1 {
		t.Fatalf("candidate/QA references were lost: %#v %#v", projection["candidates"], projection["qa_reports"])
	}
}

func TestProductionRunProjectionMarksMismatchedReferencesStale(t *testing.T) {
	projection := projectProductionRun(workflowRunProjectionFixture(), requestInput{
		CreativeSnapshot: creativeRunProjectionFixture(8, "digest-other"),
		ProductionRecord: map[string]any{"id": "production-demo-1", "workflow_run_id": "workflow_run_other-001"},
	})
	if projection["state"] != "stale" {
		t.Fatalf("expected stale association, got %#v", projection)
	}
	if len(asMapSlice(projection["blockers"])) != 3 {
		t.Fatalf("expected workflow binding, input revision and production run mismatch blockers, got %#v", projection["blockers"])
	}
}

func TestProductionRunProjectionUsesRunInputVersionAndSeparatesCurrentVersion(t *testing.T) {
	projection := projectProductionRun(workflowRunProjectionFixture(), requestInput{
		CreativeID:       "creative-demo",
		CreativeRevision: 8,
		CreativeSnapshot: creativeRunProjectionFixture(8, "digest-123"),
	})
	inputs := asMap(projection["inputs"])
	runCreative := asMap(inputs["creative"])
	currentCreative := asMap(inputs["current_creative"])
	if asInt(runCreative["revision"]) != 7 || asInt(currentCreative["revision"]) != 8 {
		t.Fatalf("run input and current versions must remain distinct: %#v", inputs)
	}
	if projection["state"] != "stale" {
		t.Fatalf("changed current creative revision must be marked stale, got %#v", projection)
	}
}

func TestProductionRunProjectionDoesNotInventMissingRunInputVersion(t *testing.T) {
	snapshot := workflowRunProjectionFixture()
	interaction := asMap(snapshot["interaction"])
	businessContext := asMap(interaction["business_context"])
	input := asMap(businessContext["input"])
	delete(input, "creative_revision")
	projection := projectProductionRun(snapshot, requestInput{
		CreativeID:       "creative-demo",
		CreativeRevision: 8,
		CreativeSnapshot: creativeRunProjectionFixture(8, "digest-123"),
	})
	creative := asMap(asMap(projection["inputs"])["creative"])
	if asInt(creative["revision"]) != 0 || projection["state"] != "blocked" {
		t.Fatalf("current revision must not fill an unrecorded run input version: %#v", projection)
	}
}

func TestProductionRunProjectionReadsNestedCreativeInput(t *testing.T) {
	snapshot := workflowRunProjectionFixture()
	interaction := asMap(snapshot["interaction"])
	businessContext := asMap(interaction["business_context"])
	businessContext["input"] = map[string]any{
		"creative": map[string]any{"id": "creative-demo", "revision": 7, "project_id": "project-demo"},
		"timeline": map[string]any{"id": "timeline-demo", "revision": 3},
	}
	projection := projectProductionRun(snapshot, requestInput{
		CreativeSnapshot: creativeRunProjectionFixture(7, "digest-123"),
	})
	inputs := asMap(projection["inputs"])
	creative := asMap(inputs["creative"])
	if asString(creative["creative_id"]) != "creative-demo" || asInt(creative["revision"]) != 7 ||
		asString(inputs["timeline_id"]) != "timeline-demo" || asInt(inputs["timeline_revision"]) != 3 {
		t.Fatalf("nested run input was not projected: %#v", inputs)
	}
}

func TestProductionRunProjectionDoesNotClaimUnlinkedProductionRecord(t *testing.T) {
	projection := projectProductionRun(workflowRunProjectionFixture(), requestInput{
		CreativeSnapshot: creativeRunProjectionFixture(7, "digest-123"),
		ProductionRecord: map[string]any{"id": "production-demo-1", "revision": 2, "status": "previewed"},
	})
	record := asMap(projection["production_record"])
	if projection["state"] != "blocked" || record["match_status"] != "unverified" || len(asMapSlice(projection["blockers"])) == 0 {
		t.Fatalf("ProductionRecord without workflow_run_id must not be reported as linked: %#v", projection)
	}
}

func TestProductionRunRecoveryOnlyResumesWaitingRun(t *testing.T) {
	cases := []struct {
		status     string
		available  bool
		needsInput bool
	}{
		{status: "waiting", available: true, needsInput: true},
		{status: "running"},
		{status: "queued"},
		{status: "failed"},
		{status: "canceled"},
		{status: "succeeded"},
	}
	for _, tc := range cases {
		recovery := productionRunRecovery(tc.status, map[string]any{"kind": "feedback", "required_action": "submit_feedback", "status": "pending"})
		if recovery["available"] != tc.available || recovery["requires_user_feedback"] != tc.needsInput {
			t.Errorf("status %s recovery = %#v", tc.status, recovery)
		}
	}
	for _, request := range []map[string]any{
		{"kind": "approval", "required_action": "approve_or_reject", "status": "pending"},
		{"kind": "external_wait", "required_action": "inspect_run", "status": "pending"},
		{"kind": "feedback", "required_action": "submit_feedback", "status": "resolved"},
	} {
		if recovery := productionRunRecovery("waiting", request); recovery["available"] != false {
			t.Errorf("non-feedback waiting request must not expose feedback recovery: %#v", recovery)
		}
	}
}

func TestProductionRunProjectRequiresAgentSnapshot(t *testing.T) {
	result, rpcErr := productionRunProjectCapability(requestInput{})
	if result != nil || rpcErr == nil || rpcErr.Code != -32602 {
		t.Fatalf("expected missing WorkflowRun snapshot error, got %#v %v", result, rpcErr)
	}
}
