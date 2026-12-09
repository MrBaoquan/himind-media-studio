package main

import (
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type creationStyle struct {
	Asset  creationRef    `json:"asset"`
	Visual map[string]any `json:"visual"`
}

func creationProjectDraft(item *creativePackage, entry creationEntry) {
	item.CreationTemplate = &entry.creationRef
	item.Brief["duration_seconds"] = entry.Duration
	item.Production["duration_seconds"] = entry.Duration
	if len(entry.Aspects) > 0 {
		item.Production["aspect_ratio"] = entry.Aspects[0]
	}
	available := map[string]creationEntry{}
	for _, candidate := range creationBuiltins() {
		available[candidate.ID] = candidate
	}
	if style, ok := available[entry.RecommendedStyle]; ok {
		item.CreationStyle = &creationStyle{Asset: style.creationRef, Visual: style.Visual}
	}
	var shots, beats []map[string]any
	for index, outline := range entry.Outline {
		number := index + 1
		beatID := fmt.Sprintf("beat-%d", number)
		beats = append(beats, map[string]any{"id": beatID, "title": outline.Task, "duration_seconds": outline.Duration, "narration": ""})
		shot := map[string]any{
			"id": fmt.Sprintf("shot-%d", number), "beat_id": beatID, "title": outline.Task,
			"audience_goal": outline.Task, "duration_seconds": outline.Duration, "status": "planned",
			"material_slots": outline.Slots,
		}
		if template, ok := available[outline.Template]; ok {
			applyCreationShot(shot, template, nil)
		}
		shots = append(shots, shot)
	}
	item.Script["beats"] = beats
	item.Storyboard["shots"] = shots
}

func applyCreationShot(shot map[string]any, entry creationEntry, inputs map[string]any) {
	previous := creationRef{}
	_ = decodeCreationValue(shot["creation_asset"], &previous)
	shot["creation_asset"] = entry.creationRef
	if previous != entry.creationRef {
		delete(shot, "creation_inputs")
	}
	if inputs != nil {
		persisted, _ := cloneMap(asMap(shot["creation_inputs"]))
		if persisted == nil {
			persisted = map[string]any{}
		}
		for _, field := range entry.Inputs {
			if value, ok := inputs[field.ID]; ok {
				persisted[field.ID] = value
			}
		}
		shot["creation_inputs"] = persisted
	}
	if entry.LegacyTemplate != "" {
		shot["shot"] = entry.LegacyTemplate
		shot["provider"] = "programmatic.remotion"
	} else if entry.Runtime == "browser-code" {
		shot["provider"] = "programmatic.browser-code"
	}
}

func creationShotInputs(shot map[string]any) map[string]any {
	inputs := map[string]any{}
	for key, value := range asMap(shot["data"]) {
		inputs[key] = value
	}
	for key, value := range asMap(shot["creation_inputs"]) {
		inputs[key] = value
	}
	return inputs
}

func creationQueryForShot(item creativePackage, shot map[string]any) creationQuery {
	query := creationQuery{
		Aspect:   firstNonEmpty(asString(item.Production["aspect_ratio"]), asString(item.Production["aspect"]), "9:16"),
		Duration: numberFloat(shot["duration_seconds"]),
		Inputs:   creationShotInputs(shot),
	}
	if item.CreationStyle != nil {
		query.Style = item.CreationStyle.Asset.ID
	}
	return query
}

func creationFindShot(item creativePackage, shotID string) map[string]any {
	for _, shot := range asMapSlice(item.Storyboard["shots"]) {
		if asString(shot["id"]) == shotID {
			return shot
		}
	}
	return nil
}

func creationLibraryApply(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlock, err := lockCreativeMutationIfNeeded(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	defer unlock()
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if strings.TrimSpace(in.ExpectedUpdatedAt) == "" || item.UpdatedAt != in.ExpectedUpdatedAt {
		return nil, himindjsonrpc.InvalidParams("创作稿已变化，请刷新后再应用。")
	}
	if in.Action == "reset_style" {
		item.CreationStyle = nil
		return saveCreationApplication(root, &item, creationEntry{})
	}
	entry, err := exactCreationEntry(root, in.CreationAsset)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	switch entry.Kind {
	case "project_style":
		entry = creationAvailability(entry, creationQueryForShot(item, nil), root)
		if entry.Availability != "ready" || len(entry.Visual) == 0 {
			return nil, himindjsonrpc.InvalidParams(firstNonEmpty(entry.Reason, "项目风格缺少视觉规则"))
		}
		item.CreationStyle = &creationStyle{Asset: entry.creationRef, Visual: entry.Visual}
	case "shot_template":
		shot := creationFindShot(item, in.ShotID)
		if shot == nil {
			return nil, himindjsonrpc.InvalidParams("镜头不存在")
		}
		// Reject incompatible or uninstalled choices before changing anything.
		entry = creationAvailability(entry, creationQueryForShot(item, shot), root)
		if entry.Availability != "ready" && entry.Availability != "missing_input" && entry.Availability != "missing_dependency" {
			return nil, himindjsonrpc.InvalidParams(entry.Reason)
		}
		applyCreationShot(shot, entry, in.CreationQuery.Inputs)
		entry = creationAvailability(entry, creationQueryForShot(item, shot), root)
	default:
		return nil, himindjsonrpc.InvalidParams("请从项目模板创建草稿")
	}
	return saveCreationApplication(root, &item, entry)
}

func saveCreationApplication(root string, item *creativePackage, entry creationEntry) (any, *himindjsonrpc.Error) {
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"creative": item, "entry": entry}, nil
}
