package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManualDurationAuditUsesSavedSequenceWithoutChangingTarget(t *testing.T) {
	for _, mode := range []string{"source_cut", "blank"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			item := project{ID: "manual", Mode: mode, Revision: 1, Recipe: map[string]any{"duration_seconds": 15}}
			path := filepath.Join(root, metadataDir, projectDir, item.ID, "project.json")
			if err := writeJSON(path, item); err != nil {
				t.Fatal(err)
			}
			doc := timelineDoc{Revision: 1, DurationFrames: 150, Timebase: timelineTimebase{Num: 30000, Den: 1001}}
			if err := writeJSON(timelineStorePath(root, item.ID), doc); err != nil {
				t.Fatal(err)
			}
			projectBefore, _ := os.ReadFile(path)
			timelineBefore, _ := os.ReadFile(timelineStorePath(root, item.ID))
			value, rpcErr := projectDurationAuditCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			result := value.(map[string]any)
			if result["state"] != "ok" || result["blocking"] != false || result["canonical_seconds"] != roundDurationSeconds(5.005) || result["canonical_source"] != "timeline" || result["target_seconds"] != float64(15) {
				t.Fatalf("manual target must not block actual rational-fps sequence: %#v", result)
			}
			facts := result["facts"].([]durationAuditFact)
			if len(facts) != 2 || facts[0].Role != "target" || facts[0].Seconds != 15 || !facts[0].Available || facts[1].SourceID != "timeline" {
				t.Fatalf("target and actual facts must both remain inspectable: %#v", facts)
			}
			projectAfter, _ := os.ReadFile(path)
			timelineAfter, _ := os.ReadFile(timelineStorePath(root, item.ID))
			if !bytes.Equal(projectBefore, projectAfter) || !bytes.Equal(timelineBefore, timelineAfter) {
				t.Fatal("read-only audit rewrote saved project or timeline")
			}
		})
	}
}

func TestManualDurationAuditKeepsConstrainedAndMissingSequenceProtection(t *testing.T) {
	facts := []durationAuditFact{{SourceID: "project", Label: "项目时长", Seconds: 15, Available: true}, {SourceID: "timeline", Label: "时间线", Seconds: 5.01, Available: true}}
	for _, item := range []project{{Mode: "template"}, {Mode: "code"}, {Mode: "source_cut", SourceCreativeID: "missing-or-linked"}, {Mode: "blank", SourceCreativeID: "linked"}} {
		result := buildProjectDurationAudit(item, facts, false)
		if result["state"] != "conflict" || result["blocking"] != true {
			t.Fatalf("constrained project bypassed conflict: %+v / %#v", item, result)
		}
	}
	result := buildProjectDurationAudit(project{Mode: "source_cut"}, facts, true)
	if result["blocking"] != true {
		t.Fatalf("saved plan lost duration protection: %#v", result)
	}
	result = buildProjectDurationAudit(project{Mode: "source_cut"}, facts[:1], false)
	if result["canonical_seconds"] != float64(15) || result["canonical_source"] != nil {
		t.Fatalf("missing timeline fabricated an actual duration: %#v", result)
	}
	withConstraint := append(append([]durationAuditFact(nil), facts...), durationAuditFact{SourceID: "plan_brief", Label: "项目创作需求", Seconds: 15, Available: true})
	if buildProjectDurationAudit(project{Mode: "source_cut"}, withConstraint, false)["blocking"] != true {
		t.Fatal("additional timing fact was silently ignored")
	}
}

func TestManualDurationAuditReadsSavedAIPlanInsteadOfTreatingItAsFreeEdit(t *testing.T) {
	root := t.TempDir()
	item := project{ID: "planned", Mode: "source_cut", Recipe: map[string]any{"duration_seconds": 15}}
	dir := filepath.Join(root, metadataDir, projectDir, item.ID)
	if err := writeJSON(filepath.Join(dir, "project.json"), item); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(dir, "plan.json"), map[string]any{"brief": map[string]any{"duration_seconds": 15}}); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(timelineStorePath(root, item.ID), timelineDoc{DurationFrames: 150, Timebase: timelineTimebase{Num: 30, Den: 1}}); err != nil {
		t.Fatal(err)
	}
	value, rpcErr := projectDurationAuditCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result := value.(map[string]any)
	if result["blocking"] != true || len(result["facts"].([]durationAuditFact)) != 3 {
		t.Fatalf("saved source-cut AI plan must remain a strict fact: %#v", result)
	}
}

func TestBuildDurationAuditConflictsOnDifferentTruthSources(t *testing.T) {
	result := buildDurationAudit([]durationAuditFact{
		{SourceID: "project", Label: "项目时长", Seconds: 15, Available: true},
		{SourceID: "creative_production", Label: "创作稿制作规格", Seconds: 11, Available: true},
		{SourceID: "script_beats", Label: "脚本节拍", Seconds: 11, Available: true},
		{SourceID: "creative_storyboard", Label: "创作稿分镜", Seconds: 10, Available: true},
	})
	if result["state"] != "conflict" || result["blocking"] != true {
		t.Fatalf("expected blocking duration conflict, got %#v", result)
	}
	reason, _ := result["reason"].(string)
	if !strings.Contains(reason, "项目时长 15.00s") || !strings.Contains(reason, "创作稿制作规格 11.00s") {
		t.Fatalf("duration conflict reason lost source facts: %q", reason)
	}
	conflicts := result["conflicts"].([]durationAuditConflict)
	if len(conflicts) != 2 {
		t.Fatalf("expected project and storyboard facts deviating from canonical duration, got %d", len(conflicts))
	}
}

func TestBuildDurationAuditAcceptsConsistentFacts(t *testing.T) {
	result := buildDurationAudit([]durationAuditFact{
		{SourceID: "project", Label: "项目时长", Seconds: 15, Available: true},
		{SourceID: "creative_production", Label: "创作稿制作规格", Seconds: 15, Available: true},
		{SourceID: "script_beats", Label: "脚本节拍", Seconds: 15, Available: true},
		{SourceID: "timeline", Label: "时间线", Seconds: 15, Available: true},
	})
	if result["state"] != "ok" || result["blocking"] != false {
		t.Fatalf("expected consistent duration facts, got %#v", result)
	}
}

func TestStoryboardMarkdownDurationUsesLatestEndTime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "STORYBOARD.md")
	body := "# Board\n\n| Time | Shot |\n| --- | --- |\n| 0–2s | A |\n| 2–6.5s | B |\n| 6.5–10s | C |\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	fact := storyboardMarkdownDurationFact(path)
	if !fact.Available || fact.Seconds != 10 || !strings.Contains(fact.Detail, "3 个时间区间") {
		t.Fatalf("unexpected storyboard markdown duration fact: %#v", fact)
	}
}
