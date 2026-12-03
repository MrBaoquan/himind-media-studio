package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func projectRebuildReadyFixture(t *testing.T) (string, project, creativePackage, string) {
	t.Helper()
	assetPath := "selected.png"
	root, item, creative := projectRebuildFixture(t, []any{map[string]any{
		"id": "shot1", "shot": "image", "duration_seconds": 5.0, "selected_take_id": "take-selected",
		"takes": []any{map[string]any{"id": "take-selected", "status": "selected", "kind": "image", "path": assetPath, "sha256": "sha-selected"}},
	}})
	writeTinyPNG(t, filepath.Join(root, assetPath))
	result, rpcErr := projectRebuildPlanCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID})
	if rpcErr != nil {
		t.Fatalf("plan: %s", rpcErr.Message)
	}
	plan := result.(map[string]any)
	if plan["state"] != "ready" {
		t.Fatalf("fixture should be ready: %#v", plan)
	}
	return root, item, creative, asString(plan["preview_token"])
}

func TestProjectRebuildExecuteRequiresConfirmationAndCurrentToken(t *testing.T) {
	root, item, creative, token := projectRebuildReadyFixture(t)
	projectPath := filepath.Join(root, metadataDir, projectDir, item.ID, "project.json")
	before, err := os.ReadFile(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	confirmed := false
	blocked, rpcErr := projectRebuildExecuteCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, Confirmed: &confirmed, ConfirmationToken: token})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if blocked.(map[string]any)["state"] != "blocked" || !containsStrings(blocked.(map[string]any)["blockers"], "CONFIRMATION_REQUIRED") {
		t.Fatalf("unconfirmed execution must be blocked: %#v", blocked)
	}
	confirmed = true
	blocked, rpcErr = projectRebuildExecuteCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, Confirmed: &confirmed, ConfirmationToken: strings.Repeat("0", 64)})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if blocked.(map[string]any)["state"] != "blocked" || !containsStrings(blocked.(map[string]any)["blockers"], "PREVIEW_TOKEN_MISMATCH") {
		t.Fatalf("stale token must be blocked: %#v", blocked)
	}
	after, err := os.ReadFile(projectPath)
	if err != nil || string(after) != string(before) {
		t.Fatalf("blocked execution mutated project: err=%v", err)
	}
}

func TestProjectRebuildExecuteCommitsAndIsIdempotent(t *testing.T) {
	root, item, creative, token := projectRebuildReadyFixture(t)
	confirmed := true
	result, rpcErr := projectRebuildExecuteCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, Confirmed: &confirmed, ConfirmationToken: token})
	if rpcErr != nil {
		t.Fatalf("execute: %s", rpcErr.Message)
	}
	payload := result.(map[string]any)
	if payload["state"] != "committed" {
		t.Fatalf("expected committed, got %#v", payload)
	}
	var journal projectRebuildJournal
	if err := readJSON(projectRebuildJournalPath(root, item.ID), &journal); err != nil {
		t.Fatal(err)
	}
	if journal.Step1 != "committed" || journal.Step2 != "committed" {
		t.Fatalf("journal did not close: %#v", journal)
	}
	if strings.TrimSpace(journal.UpdatedAt) == "" || asInt(journal.Before["creative_revision"]) != creative.Revision || asInt(journal.Before["project_revision"]) != item.Revision {
		t.Fatalf("journal before/update metadata incomplete: %#v", journal)
	}
	returnedJournal, ok := payload["journal"].(projectRebuildJournal)
	if !ok || returnedJournal.UpdatedAt == "" || returnedJournal.Step2 != "committed" || asInt(returnedJournal.After["timeline_revision"]) != asInt(journal.After["timeline_revision"]) {
		t.Fatalf("returned journal does not match persisted journal: %#v", payload["journal"])
	}
	if asInt(journal.After["creative_revision"]) <= asInt(journal.Before["creative_revision"]) || asInt(journal.After["project_revision"]) <= asInt(journal.Before["project_revision"]) || asInt(journal.After["timeline_revision"]) < 1 {
		t.Fatalf("journal after versions are invalid: %#v", journal.After)
	}
	timelineRevision := asInt(journal.After["timeline_revision"])
	updatedCreative, err := loadCreative(root, creative.ID)
	if err != nil {
		t.Fatal(err)
	}
	creativeRevision := updatedCreative.Revision
	result, rpcErr = projectRebuildExecuteCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, Confirmed: &confirmed, ConfirmationToken: token})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if result.(map[string]any)["state"] != "already_committed" {
		t.Fatalf("repeat should be idempotent: %#v", result)
	}
	again, err := loadCreative(root, creative.ID)
	if err != nil || again.Revision != creativeRevision {
		t.Fatalf("idempotent retry mutated creative: err=%v revision=%d want=%d", err, again.Revision, creativeRevision)
	}
	timeline := timelineDoc{}
	if err := readJSON(timelineStorePath(root, item.ID), &timeline); err != nil || timeline.Revision != timelineRevision {
		t.Fatalf("idempotent retry mutated timeline: err=%v revision=%d want=%d", err, timeline.Revision, timelineRevision)
	}
}

func containsStrings(value any, target string) bool {
	items, ok := value.([]string)
	if !ok {
		return false
	}
	return contains(items, target)
}

func TestProjectRebuildExecuteRecoversFirstStepCommittedBeforeJournal(t *testing.T) {
	root, item, creative, token := projectRebuildReadyFixture(t)
	item, err := loadProject(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	creative, err = loadCreative(root, creative.ID)
	if err != nil {
		t.Fatal(err)
	}
	plan, rpcErr := projectRebuildPlanCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	token = asString(plan.(map[string]any)["preview_token"])
	if _, rpcErr = projectDataWrite(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, CreativeRevision: creative.Revision, CreativeHash: asString(plan.(map[string]any)["creative_hash"]), Data: mustProjection(t, root, item, creative)}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	journal := projectRebuildJournal{Schema: "himind.video.project-rebuild-journal.v1", ProjectID: item.ID, CreativeID: creative.ID, PreviewToken: token, Step1: "pending", Step2: "pending", Before: map[string]any{"project_revision": item.Revision, "creative_revision": creative.Revision}, After: map[string]any{}}
	if err := writeProjectRebuildJournal(root, &journal); err != nil {
		t.Fatal(err)
	}
	confirmed := true
	result, rpcErr := projectRebuildExecuteCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, Confirmed: &confirmed, ConfirmationToken: token})
	if rpcErr != nil {
		t.Fatalf("recover execute: %s", rpcErr.Message)
	}
	if result.(map[string]any)["state"] != "committed" {
		t.Fatalf("recovery did not commit: %#v", result)
	}
	journal, ok := loadProjectRebuildJournal(root, item.ID)
	if !ok || journal.Step1 != "committed" || journal.Step2 != "committed" {
		t.Fatalf("recovery journal incomplete: %#v", journal)
	}
}

func TestProjectRebuildExecuteFinalizesJournalWhenTimelineLandedBeforeCreativeProject(t *testing.T) {
	root, item, creative, token := projectRebuildReadyFixture(t)
	item, err := loadProject(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	creative, err = loadCreative(root, creative.ID)
	if err != nil {
		t.Fatal(err)
	}
	plan, rpcErr := projectRebuildPlanCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	token = asString(plan.(map[string]any)["preview_token"])
	if _, rpcErr = projectDataWrite(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, CreativeRevision: creative.Revision, CreativeHash: asString(plan.(map[string]any)["creative_hash"]), Data: mustProjection(t, root, item, creative)}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item, _ = loadProject(root, item.ID)
	creative, _ = loadCreative(root, creative.ID)
	journal := projectRebuildJournal{Schema: "himind.video.project-rebuild-journal.v1", ProjectID: item.ID, CreativeID: creative.ID, PreviewToken: token, Step1: "committed", Step2: "pending", Before: map[string]any{"project_revision": item.Revision - 1, "creative_revision": creative.Revision}}
	expectedTimeline, err := prepareProjectRebuildSecondStep(root, &journal, requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(timelineStorePath(root, item.ID), expectedTimeline); err != nil {
		t.Fatal(err)
	}
	confirmed := true
	result, rpcErr := projectRebuildExecuteCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, Confirmed: &confirmed, ConfirmationToken: token})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if result.(map[string]any)["state"] != "already_committed" {
		t.Fatalf("timeline recovery failed: %#v", result)
	}
	journal, ok := loadProjectRebuildJournal(root, item.ID)
	if !ok || journal.Step2 != "committed" {
		t.Fatalf("journal not closed: %#v", journal)
	}
	again, err := loadCreative(root, creative.ID)
	if err != nil || again.Revision != asInt(journal.Expected["creative_revision"]) {
		t.Fatalf("creative revision after recovery: err=%v revision=%d want=%d", err, again.Revision, asInt(journal.Expected["creative_revision"]))
	}
}

func TestProjectRebuildExecuteDoesNotRepeatFullyLandedSecondStep(t *testing.T) {
	root, item, creative, token := projectRebuildReadyFixture(t)
	item, err := loadProject(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	creative, err = loadCreative(root, creative.ID)
	if err != nil {
		t.Fatal(err)
	}
	plan, rpcErr := projectRebuildPlanCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	token = asString(plan.(map[string]any)["preview_token"])
	if _, rpcErr = projectDataWrite(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, CreativeRevision: creative.Revision, CreativeHash: asString(plan.(map[string]any)["creative_hash"]), Data: mustProjection(t, root, item, creative)}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item, _ = loadProject(root, item.ID)
	creative, _ = loadCreative(root, creative.ID)
	journal := projectRebuildJournal{Schema: "himind.video.project-rebuild-journal.v1", ProjectID: item.ID, CreativeID: creative.ID, PreviewToken: token, Step1: "committed", Step2: "pending", Before: map[string]any{"project_revision": item.Revision - 1, "creative_revision": creative.Revision}}
	if _, err := prepareProjectRebuildSecondStep(root, &journal, requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID}); err != nil {
		t.Fatal(err)
	}
	committed, rpcErr := timelineFromCreativeCapability(requestInput{WorkspaceRoot: root, CreativeID: creative.ID, ProjectID: item.ID, CommitTimeline: true})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := committed.(map[string]any)
	postCreative := payload["creative"].(creativePackage)
	postProject, _ := loadProject(root, item.ID)
	journal.After = map[string]any{"project_revision": postProject.Revision, "creative_revision": postCreative.Revision, "timeline_revision": payload["timeline_revision"]}
	if err := writeProjectRebuildJournal(root, &journal); err != nil {
		t.Fatal(err)
	}
	confirmed := true
	result, rpcErr := projectRebuildExecuteCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, Confirmed: &confirmed, ConfirmationToken: token})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if result.(map[string]any)["state"] != "already_committed" {
		t.Fatalf("landed second step was not recovered: %#v", result)
	}
	again, err := loadCreative(root, creative.ID)
	if err != nil || again.Revision != postCreative.Revision {
		t.Fatalf("second step repeated: err=%v revision=%d want=%d", err, again.Revision, postCreative.Revision)
	}
}

func mustProjection(t *testing.T, root string, item project, creative creativePackage) map[string]any {
	t.Helper()
	source, err := sourceRootForProject(root, item)
	if err != nil {
		t.Fatal(err)
	}
	pack, err := readCodeStylePack(source)
	if err != nil {
		t.Fatal(err)
	}
	data, err := projectCreativeRendererInput(creative, pack.DataContract.Projection)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
