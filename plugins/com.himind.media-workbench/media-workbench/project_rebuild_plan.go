package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type projectRebuildJournal struct {
	Schema       string         `json:"schema"`
	ProjectID    string         `json:"project_id"`
	CreativeID   string         `json:"creative_id"`
	PreviewToken string         `json:"preview_token"`
	Step1        string         `json:"step1"`
	Step2        string         `json:"step2"`
	Before       map[string]any `json:"before"`
	Expected     map[string]any `json:"expected,omitempty"`
	After        map[string]any `json:"after"`
	Message      string         `json:"message,omitempty"`
	UpdatedAt    string         `json:"updated_at"`
}

func projectRebuildPreviewToken(item project, creative creativePackage, built creativeTimelineBuild, inputDigest, transition string, transitionFrames int, shotIDs []string) string {
	payload := map[string]any{
		"schema":                 "himind.video.project-rebuild-preview.v1",
		"project_id":             item.ID,
		"project_revision":       item.Revision,
		"creative_id":            creative.ID,
		"creative_revision":      creative.Revision,
		"creative_updated_at":    creative.UpdatedAt,
		"renderer_input_sha256":  inputDigest,
		"timeline_fingerprint":   built.Fingerprint,
		"timeline_clip_count":    built.ClipCount,
		"timeline_missing_shots": built.Missing,
		"transition":             strings.TrimSpace(transition),
		"transition_frames":      transitionFrames,
		"shot_ids":               uniqueStrings(shotIDs),
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func projectRebuildPlanCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if projectMode(item) != "code" {
		return nil, himindjsonrpc.InvalidParams("project.rebuild.plan is only for code projects")
	}
	creativeID := strings.TrimSpace(firstNonEmpty(in.CreativeID, item.SourceCreativeID))
	if creativeID == "" {
		return nil, himindjsonrpc.InvalidParams("creative_id is required when project has no source creative")
	}
	if item.SourceCreativeID != "" && creativeID != item.SourceCreativeID {
		return nil, himindjsonrpc.InvalidParams("creative_id must match the project's existing source creative")
	}
	creative, err := loadCreative(root, creativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	sourceRoot, err := sourceRootForProject(root, item)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	pack, err := readCodeStylePack(sourceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	blockers := []string{}
	risks := []string{}
	if pack.DataContract.ID == "" || pack.DataContract.Projection == "" {
		blockers = append(blockers, "STYLE_PACK_DATA_CONTRACT_MISSING")
	}
	var projection map[string]any
	if len(blockers) == 0 {
		projection, err = projectCreativeRendererInput(creative, pack.DataContract.Projection)
		if err != nil {
			blockers = append(blockers, "CREATIVE_RENDERER_PROJECTION_INVALID: "+err.Error())
		}
	}
	var inputDigest string
	if projection != nil {
		issues, validateErr := validateCodeRendererInput(sourceRoot, pack, projection)
		if validateErr != nil {
			blockers = append(blockers, "RENDERER_INPUT_VALIDATION_FAILED: "+validateErr.Error())
		} else if len(issues) > 0 {
			blockers = append(blockers, fmt.Sprintf("RENDERER_INPUT_SCHEMA_INVALID: %d issue(s)", len(issues)))
		}
		raw, marshalErr := json.Marshal(projection)
		if marshalErr != nil {
			blockers = append(blockers, "RENDERER_INPUT_NOT_JSON: "+marshalErr.Error())
		} else {
			sum := sha256.Sum256(raw)
			inputDigest = hex.EncodeToString(sum[:])
		}
	}
	built, buildErr := buildTimelineFromCreative(root, creative, in.Transition, in.TransitionFrames, in.ShotIDs)
	if buildErr != nil {
		blockers = append(blockers, "TIMELINE_ASSEMBLY_BLOCKED: "+buildErr.Error())
	} else if built.ClipCount == 0 {
		blockers = append(blockers, "NO_SELECTED_VIDEO_TAKES")
	}
	if built.ClipCount == 0 && len(built.Missing) > 0 {
		risks = append(risks, fmt.Sprintf("MISSING_SHOT_MEDIA: %s", strings.Join(built.Missing, ", ")))
	}
	existing := timelineDoc{}
	_ = readJSON(timelineStorePath(root, item.ID), &existing)
	if existing.Revision > 0 {
		risks = append(risks, fmt.Sprintf("EXISTING_TIMELINE_REVISION_%d_WILL_BE_SUPERSEDED", existing.Revision))
	}
	creativeHash, hashErr := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if hashErr != nil {
		blockers = append(blockers, "CREATIVE_SNAPSHOT_HASH_UNAVAILABLE: "+hashErr.Error())
	}
	state := "ready"
	if len(blockers) > 0 {
		state = "blocked"
	}
	steps := []map[string]any{}
	if state == "ready" {
		steps = []map[string]any{
			{"order": 1, "capability": "media.workbench.project.data.write", "purpose": "按当前 CreativePackage 投影写入 renderer input，并绑定 creative revision/hash", "expected_project_revision": item.Revision + 1},
			{"order": 2, "capability": "media.workbench.timeline.from-creative", "purpose": "按已采用 Take 装配并提交 Timeline，随后刷新项目绑定到新稿件快照"},
		}
	}
	return map[string]any{
		"schema":                    "himind.video.project-rebuild-plan.v1",
		"state":                     state,
		"read_only":                 true,
		"project_id":                item.ID,
		"creative_id":               creative.ID,
		"current_project_revision":  item.Revision,
		"current_creative_revision": creative.Revision,
		"bound_creative_revision":   item.SourceCreativeRevision,
		"creative_hash":             creativeHash,
		"renderer_input":            map[string]any{"contract_id": pack.DataContract.ID, "contract_version": pack.DataContract.Version, "projection": pack.DataContract.Projection, "data_sha256": inputDigest},
		"timeline":                  map[string]any{"existing_revision": existing.Revision, "clip_count": built.ClipCount, "duration_frames": built.Timeline.DurationFrames, "fingerprint": built.Fingerprint, "missing_shots": built.Missing},
		"steps":                     steps,
		"preview_token":             projectRebuildPreviewToken(item, creative, built, inputDigest, in.Transition, in.TransitionFrames, in.ShotIDs),
		"blockers":                  uniqueStrings(blockers),
		"risks":                     uniqueStrings(risks),
		"next":                      []string{"用户确认计划后，按顺序执行两步写入并逐一步骤回读；本能力本身不写文件"},
	}, nil
}

func projectRebuildJournalPath(root, projectID string) string {
	return filepath.Join(root, metadataDir, projectDir, projectID, "rebuild-journal.json")
}

func loadProjectRebuildJournal(root, projectID string) (projectRebuildJournal, bool) {
	var journal projectRebuildJournal
	return journal, readJSON(projectRebuildJournalPath(root, projectID), &journal) == nil
}

func writeProjectRebuildJournal(root string, journal *projectRebuildJournal) error {
	journal.UpdatedAt = now()
	if err := writeJSON(projectRebuildJournalPath(root, journal.ProjectID), journal); err != nil {
		return err
	}
	persisted, ok := loadProjectRebuildJournal(root, journal.ProjectID)
	if !ok {
		return fmt.Errorf("rebuild journal was written but could not be read back")
	}
	*journal = persisted
	return nil
}
func projectRebuildTimelineBytes(doc timelineDoc) ([]byte, error) {
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func prepareProjectRebuildSecondStep(root string, journal *projectRebuildJournal, in requestInput) (timelineDoc, error) {
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return timelineDoc{}, err
	}
	creative, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return timelineDoc{}, err
	}
	built, err := buildTimelineFromCreative(root, creative, in.Transition, in.TransitionFrames, in.ShotIDs)
	if err != nil {
		return timelineDoc{}, err
	}
	if built.ClipCount == 0 {
		return timelineDoc{}, fmt.Errorf("NO_SELECTED_VIDEO_TAKES")
	}
	existing := timelineDoc{}
	_ = readJSON(timelineStorePath(root, item.ID), &existing)
	expectedTimeline := built.Timeline
	expectedTimeline.Revision = existing.Revision + 1
	rawTimeline, err := projectRebuildTimelineBytes(expectedTimeline)
	if err != nil {
		return timelineDoc{}, err
	}
	sum := sha256.Sum256(rawTimeline)
	journal.Expected = map[string]any{
		"timeline_fingerprint":     built.Fingerprint,
		"timeline_sha256":          hex.EncodeToString(sum[:]),
		"timeline_revision":        expectedTimeline.Revision,
		"timeline_before_revision": existing.Revision,
		"creative_before_revision": creative.Revision,
		"creative_revision":        creative.Revision + 1,
		"project_before_revision":  item.Revision,
		"project_revision":         item.Revision + 1,
		"timeline_committed_at":    now(),
	}
	journal.Step2 = "prepared"
	if err := writeProjectRebuildJournal(root, journal); err != nil {
		return timelineDoc{}, err
	}
	return expectedTimeline, nil
}

type projectRebuildSecondStepState struct {
	timelineLanded   bool
	creativeLanded   bool
	projectLanded    bool
	timelineRevision int
	creativeRevision int
	projectRevision  int
}

func observeProjectRebuildSecondStep(root string, journal projectRebuildJournal) (projectRebuildSecondStepState, error) {
	if len(journal.Expected) == 0 {
		return projectRebuildSecondStepState{}, fmt.Errorf("REBUILD_JOURNAL_PREDECESSOR_INCOMPATIBLE")
	}
	expectedTimelineRevision := asInt(journal.Expected["timeline_revision"])
	expectedCreativeRevision := asInt(journal.Expected["creative_revision"])
	expectedProjectRevision := asInt(journal.Expected["project_revision"])
	expectedFingerprint := asString(journal.Expected["timeline_fingerprint"])
	expectedTimelineSHA := asString(journal.Expected["timeline_sha256"])
	timeline := timelineDoc{}
	timelineErr := readJSON(timelineStorePath(root, journal.ProjectID), &timeline)
	timelineSHA := ""
	if timelineErr == nil {
		timelineSHA, _ = fileSHA256(timelineStorePath(root, journal.ProjectID))
	}
	creative, creativeErr := loadCreative(root, journal.CreativeID)
	if creativeErr != nil {
		return projectRebuildSecondStepState{}, creativeErr
	}
	item, projectErr := loadProject(root, journal.ProjectID)
	if projectErr != nil {
		return projectRebuildSecondStepState{}, projectErr
	}
	state := projectRebuildSecondStepState{timelineRevision: timeline.Revision, creativeRevision: creative.Revision, projectRevision: item.Revision}
	state.timelineLanded = timelineErr == nil && timeline.Revision == expectedTimelineRevision && strings.EqualFold(timelineSHA, expectedTimelineSHA)
	state.creativeLanded = creative.Revision == expectedCreativeRevision && strings.EqualFold(asString(asMap(creative.Production)["timeline_take_fingerprint"]), expectedFingerprint)
	creativeHash := ""
	if state.creativeLanded {
		creativeHash, _ = creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	}
	state.projectLanded = state.creativeLanded && item.Revision == expectedProjectRevision && item.SourceCreativeID == creative.ID && item.SourceCreativeRevision == creative.Revision && strings.EqualFold(item.SourceCreativeHash, creativeHash)
	return state, nil
}

func finishProjectRebuildFromLandedTimeline(root string, journal *projectRebuildJournal) (projectRebuildJournal, error) {
	state, err := observeProjectRebuildSecondStep(root, *journal)
	if err != nil {
		return projectRebuildJournal{}, err
	}
	if !state.timelineLanded {
		return projectRebuildJournal{}, fmt.Errorf("REBUILD_TIMELINE_NOT_LANDED")
	}
	expectedCreativeRevision := asInt(journal.Expected["creative_revision"])
	expectedProjectRevision := asInt(journal.Expected["project_revision"])
	creative, err := loadCreative(root, journal.CreativeID)
	if err != nil {
		return projectRebuildJournal{}, err
	}
	if !state.creativeLanded {
		if creative.Revision != expectedCreativeRevision-1 {
			return projectRebuildJournal{}, fmt.Errorf("REBUILD_CREATIVE_REVISION_CONFLICT: expected pre-step %d, current %d", expectedCreativeRevision-1, creative.Revision)
		}
		production := asMap(creative.Production)
		production["timeline_take_fingerprint"] = asString(journal.Expected["timeline_fingerprint"])
		production["timeline_stale"] = false
		production["timeline_committed_at"] = firstNonEmpty(asString(journal.Expected["timeline_committed_at"]), now())
		creative.Production = production
		creative.Revision++
		creative.Status = "draft"
		creative.Approval = map[string]any{"approved_revision": 0}
		if err := writeCreative(root, &creative); err != nil {
			return projectRebuildJournal{}, err
		}
	}
	creative, err = loadCreative(root, journal.CreativeID)
	if err != nil {
		return projectRebuildJournal{}, err
	}
	item, err := loadProject(root, journal.ProjectID)
	if err != nil {
		return projectRebuildJournal{}, err
	}
	if item.Revision != expectedProjectRevision {
		if item.Revision != expectedProjectRevision-1 {
			return projectRebuildJournal{}, fmt.Errorf("REBUILD_PROJECT_REVISION_CONFLICT: expected pre-step %d, current %d", expectedProjectRevision-1, item.Revision)
		}
		creativeHash, hashErr := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
		if hashErr != nil {
			return projectRebuildJournal{}, hashErr
		}
		item.SourceCreativeID = creative.ID
		item.SourceCreativeRevision = creative.Revision
		item.SourceCreativeHash = creativeHash
		item.Revision++
		item.UpdatedAt = now()
		if err := writeJSON(filepath.Join(root, metadataDir, projectDir, item.ID, "project.json"), item); err != nil {
			return projectRebuildJournal{}, err
		}
		item, err = loadProject(root, journal.ProjectID)
		if err != nil {
			return projectRebuildJournal{}, err
		}
	}
	state, err = observeProjectRebuildSecondStep(root, *journal)
	if err != nil {
		return projectRebuildJournal{}, err
	}
	if !state.timelineLanded || !state.creativeLanded || !state.projectLanded {
		return projectRebuildJournal{}, fmt.Errorf("REBUILD_SECOND_STEP_INCOMPLETE: timeline=%t creative=%t project=%t", state.timelineLanded, state.creativeLanded, state.projectLanded)
	}
	journal.Step1 = "committed"
	journal.Step2 = "committed"
	journal.After = map[string]any{
		"project_revision":  item.Revision,
		"creative_revision": creative.Revision,
		"timeline_revision": state.timelineRevision,
	}
	journal.Message = "both steps committed"
	if err := writeProjectRebuildJournal(root, journal); err != nil {
		return projectRebuildJournal{}, err
	}
	return *journal, nil
}

func projectRebuildExecuteCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.Confirmed == nil || !*in.Confirmed {
		return map[string]any{"state": "blocked", "blockers": []string{"CONFIRMATION_REQUIRED"}, "read_only": true}, nil
	}
	unlock, lockErr := lockCreativeMutation(root, in.CreativeID)
	if lockErr != nil {
		return nil, himindjsonrpc.InternalError(lockErr.Error())
	}
	defer unlock()
	item, loadErr := loadProject(root, in.ProjectID)
	if loadErr != nil {
		return nil, himindjsonrpc.InvalidParams(loadErr.Error())
	}
	journal, recovered := loadProjectRebuildJournal(root, item.ID)
	if recovered && journal.Step2 == "committed" && strings.EqualFold(strings.TrimSpace(in.ConfirmationToken), journal.PreviewToken) {
		return map[string]any{"state": "already_committed", "project_id": item.ID, "creative_id": journal.CreativeID, "timeline_revision": journal.After["timeline_revision"], "read_only": true, "journal": journal}, nil
	}
	creative, loadErr := loadCreative(root, in.CreativeID)
	if loadErr != nil {
		return nil, himindjsonrpc.InvalidParams(loadErr.Error())
	}
	planPayload, planErr := projectRebuildPlanCapability(in)
	if planErr != nil {
		return nil, planErr
	}
	plan := planPayload.(map[string]any)
	if recovered && strings.EqualFold(strings.TrimSpace(in.ConfirmationToken), journal.PreviewToken) {
		if journal.Step2 == "prepared" {
			if len(journal.Expected) == 0 {
				return map[string]any{"state": "blocked", "blockers": []string{"REBUILD_JOURNAL_PREDECESSOR_INCOMPATIBLE"}, "retryable": true}, nil
			}
			state, observeErr := observeProjectRebuildSecondStep(root, journal)
			if observeErr != nil {
				return nil, himindjsonrpc.InternalError(observeErr.Error())
			}
			if state.timelineLanded {
				finished, finishErr := finishProjectRebuildFromLandedTimeline(root, &journal)
				if finishErr != nil {
					return nil, himindjsonrpc.InternalError(finishErr.Error())
				}
				return map[string]any{"state": "already_committed", "project_id": item.ID, "creative_id": creative.ID, "timeline_revision": finished.After["timeline_revision"], "read_only": true, "recovered": true, "journal": finished}, nil
			}
			if state.creativeLanded || state.projectLanded {
				return map[string]any{"state": "blocked", "blockers": []string{"REBUILD_SECOND_STEP_INCONSISTENT"}, "retryable": true}, nil
			}
		}
		if plan["state"] != "ready" {
			return map[string]any{"state": "partial", "step1": journal.Step1, "step2": journal.Step2, "detail": plan, "recoverable": true}, nil
		}
	} else {
		if plan["state"] != "ready" {
			return plan, nil
		}
		if !strings.EqualFold(strings.TrimSpace(in.ConfirmationToken), asString(plan["preview_token"])) {
			return map[string]any{"state": "blocked", "blockers": []string{"PREVIEW_TOKEN_MISMATCH"}, "retryable": true}, nil
		}
	}
	if recovered && journal.PreviewToken != in.ConfirmationToken {
		return map[string]any{"state": "blocked", "blockers": []string{"REBUILD_JOURNAL_TOKEN_MISMATCH"}, "retryable": true}, nil
	}
	sourceRoot, sourceErr := sourceRootForProject(root, item)
	if sourceErr != nil {
		return nil, himindjsonrpc.InvalidParams(sourceErr.Error())
	}
	pack, packErr := readCodeStylePack(sourceRoot)
	if packErr != nil {
		return nil, himindjsonrpc.InvalidParams(packErr.Error())
	}
	projection, projectionErr := projectCreativeRendererInput(creative, pack.DataContract.Projection)
	if projectionErr != nil {
		return nil, himindjsonrpc.InvalidParams(projectionErr.Error())
	}
	inputDigest := asString(asMap(plan["renderer_input"])["data_sha256"])
	step1Landed := func() bool {
		return item.SourceCreativeID == creative.ID && item.SourceCreativeRevision == creative.Revision && strings.EqualFold(item.RendererInputDataSHA256, inputDigest) && item.RendererInputValidation == "verified"
	}
	if !recovered {
		if _, writeErr := projectDataWrite(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, CreativeRevision: creative.Revision, CreativeHash: asString(plan["creative_hash"]), Data: projection}); writeErr != nil {
			return nil, writeErr
		}
		journal = projectRebuildJournal{Schema: "himind.video.project-rebuild-journal.v1", ProjectID: item.ID, CreativeID: creative.ID, PreviewToken: in.ConfirmationToken, Step1: "committed", Step2: "pending", Before: map[string]any{"project_revision": item.Revision, "creative_revision": creative.Revision}, Message: "first step committed"}
		if err := writeProjectRebuildJournal(root, &journal); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	} else if journal.Step1 != "committed" {
		if step1Landed() {
			journal.Step1 = "committed"
			if err := writeProjectRebuildJournal(root, &journal); err != nil {
				return nil, himindjsonrpc.InternalError(err.Error())
			}
		} else if asInt(journal.Before["project_revision"]) == item.Revision {
			if _, writeErr := projectDataWrite(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, CreativeRevision: creative.Revision, CreativeHash: asString(plan["creative_hash"]), Data: projection}); writeErr != nil {
				return nil, writeErr
			}
			journal.Step1 = "committed"
			if err := writeProjectRebuildJournal(root, &journal); err != nil {
				return nil, himindjsonrpc.InternalError(err.Error())
			}
		} else {
			return map[string]any{"state": "blocked", "blockers": []string{"REBUILD_FIRST_STEP_STATE_CONFLICT"}, "retryable": true}, nil
		}
	}
	item, loadErr = loadProject(root, in.ProjectID)
	if loadErr != nil {
		return nil, himindjsonrpc.InternalError(loadErr.Error())
	}
	creative, loadErr = loadCreative(root, in.CreativeID)
	if loadErr != nil {
		return nil, himindjsonrpc.InternalError(loadErr.Error())
	}
	if len(journal.Expected) == 0 {
		if _, prepareErr := prepareProjectRebuildSecondStep(root, &journal, in); prepareErr != nil {
			return nil, himindjsonrpc.InternalError(prepareErr.Error())
		}
	}
	state, observeErr := observeProjectRebuildSecondStep(root, journal)
	if observeErr != nil {
		return nil, himindjsonrpc.InternalError(observeErr.Error())
	}
	if state.timelineLanded {
		finished, finishErr := finishProjectRebuildFromLandedTimeline(root, &journal)
		if finishErr != nil {
			return nil, himindjsonrpc.InternalError(finishErr.Error())
		}
		return map[string]any{"state": "already_committed", "project_id": item.ID, "creative_id": creative.ID, "timeline_revision": finished.After["timeline_revision"], "read_only": true, "recovered": true, "journal": finished}, nil
	}
	if state.creativeLanded || state.projectLanded {
		return map[string]any{"state": "blocked", "blockers": []string{"REBUILD_SECOND_STEP_INCONSISTENT"}, "retryable": true}, nil
	}
	commitPayload, commitErr := timelineFromCreativeCapability(requestInput{WorkspaceRoot: root, CreativeID: creative.ID, ProjectID: item.ID, CommitTimeline: true, Transition: in.Transition, TransitionFrames: in.TransitionFrames, ShotIDs: in.ShotIDs})
	if commitErr != nil {
		state, observeErr = observeProjectRebuildSecondStep(root, journal)
		if observeErr != nil {
			return map[string]any{"state": "partial", "step1": "committed", "step2": "prepared", "recoverable": true, "detail": commitErr.Message}, nil
		}
		if state.timelineLanded {
			finished, finishErr := finishProjectRebuildFromLandedTimeline(root, &journal)
			if finishErr == nil {
				return map[string]any{"state": "already_committed", "project_id": item.ID, "creative_id": creative.ID, "timeline_revision": finished.After["timeline_revision"], "read_only": true, "recovered": true, "journal": finished}, nil
			}
		}
		return map[string]any{"state": "partial", "step1": "committed", "step2": "prepared", "recoverable": true, "detail": commitErr.Message}, nil
	}
	commit := commitPayload.(map[string]any)
	if commit["state"] != "committed" {
		return map[string]any{"state": "partial", "step1": "committed", "step2": "blocked", "detail": commit, "recoverable": true}, nil
	}
	finished, finishErr := finishProjectRebuildFromLandedTimeline(root, &journal)
	if finishErr != nil {
		return nil, himindjsonrpc.InternalError(finishErr.Error())
	}
	return map[string]any{"state": "committed", "project_id": item.ID, "creative_id": creative.ID, "timeline_revision": finished.After["timeline_revision"], "journal": finished}, nil
}

func creativeRevisionSnapshotHashMust(root, creativeID string, revision int) string {
	hash, err := creativeRevisionSnapshotHash(root, creativeID, revision)
	if err != nil {
		return ""
	}
	return hash
}
