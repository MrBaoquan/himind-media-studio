package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const durationAuditToleranceSeconds = 0.05

var storyboardDurationPattern = regexp.MustCompile(`(?m)\|\s*(\d+(?:\.\d+)?)\s*[–-]\s*(\d+(?:\.\d+)?)\s*s\s*\|`)

type durationAuditFact struct {
	SourceID  string  `json:"source_id"`
	Label     string  `json:"label"`
	Seconds   float64 `json:"seconds"`
	Available bool    `json:"available"`
	Detail    string  `json:"detail,omitempty"`
	Role      string  `json:"role,omitempty"`
}

type durationAuditConflict struct {
	SourceID string  `json:"source_id"`
	Label    string  `json:"label"`
	Seconds  float64 `json:"seconds"`
	Delta    float64 `json:"delta_seconds"`
}

func projectDurationAuditCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	facts := []durationAuditFact{projectDurationFact(item)}
	if item.SourceCreativeID != "" {
		if creative, creativeErr := loadCreative(root, item.SourceCreativeID); creativeErr == nil {
			facts = append(facts, durationFactFromValue("creative_production", "创作稿制作规格", creative.Production["duration_seconds"], "creative.production.duration_seconds"))
			facts = append(facts, durationFactFromItems("script_beats", "脚本节拍", asMapSlice(creative.Script["beats"]), "creative.script.beats"))
			facts = append(facts, durationFactFromItems("creative_storyboard", "创作稿分镜", asMapSlice(creative.Storyboard["shots"]), "creative.storyboard.shots"))
		}
	}
	planValue := projectPlanForResponse(root, item)
	// Manual projects normally have no plan. A saved AI plan still supplies
	// constraints even though the template-oriented plan view does not expose it.
	if planValue == nil && (projectMode(item) == "source_cut" || projectMode(item) == "blank") {
		var savedPlan map[string]any
		if readJSON(filepath.Join(root, metadataDir, projectDir, item.ID, "plan.json"), &savedPlan) == nil && len(savedPlan) > 0 {
			planValue = savedPlan
		}
	}
	if planValue != nil {
		if plan, ok := planValue.(map[string]any); ok {
			if brief := asMap(plan["brief"]); len(brief) > 0 {
				facts = append(facts, durationFactFromValue("plan_brief", "项目创作需求", brief["duration_seconds"], "plan.brief.duration_seconds"))
			}
			if storyboard := asMap(plan["storyboard"]); len(storyboard) > 0 {
				facts = append(facts, durationFactFromItems("plan_storyboard", "项目分镜", asMapSlice(storyboard["shots"]), "plan.storyboard.shots"))
			}
		}
	}
	if projectMode(item) == "code" {
		if sourceRoot, sourceErr := sourceRootForProject(root, item); sourceErr == nil {
			facts = append(facts, storyboardMarkdownDurationFact(filepath.Join(sourceRoot, "STORYBOARD.md")))
		}
	}
	facts = append(facts, timelineDurationFact(root, item.ID))
	result := buildProjectDurationAudit(item, facts, planValue != nil)
	result["project_id"] = item.ID
	result["project_revision"] = item.Revision
	result["creative_id"] = item.SourceCreativeID
	result["creative_revision"] = item.SourceCreativeRevision
	return result, nil
}

func buildProjectDurationAudit(item project, facts []durationAuditFact, hasPlan bool) map[string]any {
	mode := projectMode(item)
	if (mode != "source_cut" && mode != "blank") || strings.TrimSpace(item.SourceCreativeID) != "" || hasPlan {
		return buildDurationAudit(facts)
	}
	var actual durationAuditFact
	for _, fact := range facts {
		if fact.Available && fact.SourceID != "project" && fact.SourceID != "timeline" {
			return buildDurationAudit(facts)
		}
		if fact.SourceID == "timeline" && fact.Available {
			actual = fact
		}
	}
	if !actual.Available {
		return buildDurationAudit(facts)
	}
	// The initial 15-second recipe is a creative target, not a fixed sequence
	// boundary. Retain it for inspection without rewriting either saved object.
	annotated := append([]durationAuditFact(nil), facts...)
	comparable := make([]durationAuditFact, 0, len(facts))
	target := 0.0
	for i, fact := range annotated {
		if fact.SourceID == "project" {
			target = fact.Seconds
			annotated[i].Label = "目标时长"
			annotated[i].Role = "target"
			continue
		}
		comparable = append(comparable, fact)
	}
	result := buildDurationAudit(comparable)
	result["facts"] = annotated
	result["canonical_source"] = "timeline"
	result["target_seconds"] = target
	if result["state"] == "ok" {
		result["reason"] = fmt.Sprintf("按时间线时长 %.2fs 导出；目标时长仅供参考", actual.Seconds)
	}
	return result
}

func projectDurationFact(item project) durationAuditFact {
	seconds := item.DurationSeconds
	detail := "project.duration_seconds"
	if seconds <= 0 && item.Recipe != nil {
		seconds = numberFloat(item.Recipe["duration_seconds"])
		detail = "project.recipe.duration_seconds"
	}
	return durationFactFromValue("project", "项目时长", seconds, detail)
}

func durationFactFromValue(sourceID, label string, value any, detail string) durationAuditFact {
	seconds := numberFloat(value)
	return durationAuditFact{SourceID: sourceID, Label: label, Seconds: roundDurationSeconds(seconds), Available: seconds > 0, Detail: detail}
}

func durationFactFromItems(sourceID, label string, items []map[string]any, detail string) durationAuditFact {
	total := 0.0
	count := 0
	for _, item := range items {
		seconds := numberFloat(item["duration_seconds"])
		if seconds <= 0 {
			continue
		}
		total += seconds
		count++
	}
	return durationAuditFact{
		SourceID:  sourceID,
		Label:     label,
		Seconds:   roundDurationSeconds(total),
		Available: count > 0,
		Detail:    fmt.Sprintf("%s · %d 项", detail, count),
	}
}

func storyboardMarkdownDurationFact(path string) durationAuditFact {
	raw, err := os.ReadFile(path)
	if err != nil {
		return durationAuditFact{SourceID: "storyboard_markdown", Label: "分镜文档", Detail: "STORYBOARD.md 不存在"}
	}
	matches := storyboardDurationPattern.FindAllStringSubmatch(string(raw), -1)
	maxEnd := 0.0
	for _, match := range matches {
		if len(match) < 3 {
			continue
		}
		end, parseErr := strconv.ParseFloat(match[2], 64)
		if parseErr == nil && end > maxEnd {
			maxEnd = end
		}
	}
	return durationAuditFact{
		SourceID:  "storyboard_markdown",
		Label:     "分镜文档",
		Seconds:   roundDurationSeconds(maxEnd),
		Available: len(matches) > 0 && maxEnd > 0,
		Detail:    fmt.Sprintf("STORYBOARD.md · %d 个时间区间", len(matches)),
	}
}

func timelineDurationFact(root, projectID string) durationAuditFact {
	path := timelineStorePath(root, projectID)
	var doc timelineDoc
	if err := readJSON(path, &doc); err != nil {
		return durationAuditFact{SourceID: "timeline", Label: "时间线", Detail: "尚未生成时间线"}
	}
	seconds := 0.0
	if doc.Timebase.Num > 0 && doc.DurationFrames > 0 {
		den := doc.Timebase.Den
		if den <= 0 {
			den = 1
		}
		seconds = float64(doc.DurationFrames) * float64(den) / float64(doc.Timebase.Num)
	}
	return durationAuditFact{SourceID: "timeline", Label: "时间线", Seconds: roundDurationSeconds(seconds), Available: seconds > 0, Detail: fmt.Sprintf("timeline · 第 %d 版", doc.Revision)}
}

func buildDurationAudit(facts []durationAuditFact) map[string]any {
	canonical := 0.0
	for _, fact := range facts {
		if fact.Available && (fact.SourceID == "creative_production" || canonical <= 0) {
			canonical = fact.Seconds
			if fact.SourceID == "creative_production" {
				break
			}
		}
	}
	conflicts := make([]durationAuditConflict, 0)
	availableLabels := make([]string, 0)
	for _, fact := range facts {
		if !fact.Available {
			continue
		}
		availableLabels = append(availableLabels, fmt.Sprintf("%s %.2fs", fact.Label, fact.Seconds))
		delta := math.Abs(fact.Seconds - canonical)
		if canonical > 0 && delta > durationAuditToleranceSeconds {
			conflicts = append(conflicts, durationAuditConflict{SourceID: fact.SourceID, Label: fact.Label, Seconds: fact.Seconds, Delta: roundDurationSeconds(delta)})
		}
	}
	state := "ok"
	reason := "可用时长事实一致"
	if canonical <= 0 {
		state = "partial"
		reason = "缺少可比较的时长事实"
	} else if len(conflicts) > 0 {
		state = "conflict"
		reason = "时长不一致：" + strings.Join(availableLabels, "、")
	}
	return map[string]any{
		"state":             state,
		"blocking":          state == "conflict",
		"canonical_seconds": roundDurationSeconds(canonical),
		"tolerance_seconds": durationAuditToleranceSeconds,
		"facts":             facts,
		"conflicts":         conflicts,
		"reason":            reason,
	}
}

func roundDurationSeconds(value float64) float64 {
	return math.Round(value*100) / 100
}
