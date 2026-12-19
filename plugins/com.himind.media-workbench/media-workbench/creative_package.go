package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// creative_package.go — 创意开发阶段。
//
// CreativePackage 位于 Plan/Recipe 之上：它保存 Brief、Research、Script、
// Storyboard 和 ProductionSpec，审批通过后再 materialize 成创作台项目。
// 这一层不渲染、不执行 LLM；AI 负责产出内容，插件负责持久化与门禁。

const creativePackageVersionV1 = "himind.video.creative-package.v1"
const creativePackageVersion = "himind.video.creative-package.v2"

type creativePackage struct {
	CreationTemplate    *creationRef     `json:"creation_template,omitempty"`
	CreationStyle       *creationStyle   `json:"creation_style,omitempty"`
	Version             string           `json:"version"`
	ID                  string           `json:"id"`
	Revision            int              `json:"revision"`
	Status              string           `json:"status"`
	Title               string           `json:"title"`
	Brief               map[string]any   `json:"brief"`
	Copy                map[string]any   `json:"copy,omitempty"`
	Origin              map[string]any   `json:"origin,omitempty"`
	Directions          []map[string]any `json:"directions"`
	SelectedDirectionID string           `json:"selected_direction_id"`
	Treatment           map[string]any   `json:"treatment"`
	Research            map[string]any   `json:"research"`
	Story               map[string]any   `json:"story"`
	Characters          map[string]any   `json:"characters"`
	Scenes              map[string]any   `json:"scenes"`
	Assets              map[string]any   `json:"assets"`
	AssetAnchors        map[string]any   `json:"asset_anchors"`
	Script              map[string]any   `json:"script"`
	ScriptReview        map[string]any   `json:"script_review"`
	CreativeFeedback    []map[string]any `json:"creative_feedback"`
	Storyboard          map[string]any   `json:"storyboard"`
	StoryboardGrid      map[string]any   `json:"storyboard_grid"`
	AtelierCanvas       map[string]any   `json:"atelier_canvas"`
	AtelierCanvasV2     map[string]any   `json:"atelier_canvas_v2,omitempty"`
	AtelierProposals    []map[string]any `json:"atelier_proposals"`
	Production          map[string]any   `json:"production"`
	Approval            map[string]any   `json:"approval"`
	Links               map[string]any   `json:"links"`
	CreatedAt           string           `json:"created_at"`
	UpdatedAt           string           `json:"updated_at"`
}

func creativeRoot(root, id string) string {
	return filepath.Join(root, metadataDir, creativeDir, id)
}

func loadCreative(root, id string) (creativePackage, error) {
	if !strings.HasPrefix(id, "creative-") || !idPattern.MatchString(id) {
		return creativePackage{}, fmt.Errorf("invalid creative_id")
	}
	var item creativePackage
	if err := readJSON(filepath.Join(creativeRoot(root, id), "creative.json"), &item); err != nil {
		return creativePackage{}, fmt.Errorf("creative not found: %s", id)
	}
	normalizeCreativeDefaults(&item)
	projectAtelierSourceEdges(root, &item)
	projectAtelierStyleLineage(root, &item)
	return item, nil
}

func nextCreativeTimestamp(previous string) string {
	current := now()
	if current > previous {
		return current
	}
	if parsed, err := time.Parse(time.RFC3339Nano, previous); err == nil {
		return parsed.Add(time.Nanosecond).UTC().Format(time.RFC3339Nano)
	}
	return current
}
func writeCreative(root string, item *creativePackage) error {
	dir := creativeRoot(root, item.ID)
	if err := os.MkdirAll(filepath.Join(dir, "revisions"), 0755); err != nil {
		return err
	}
	item.UpdatedAt = nextCreativeTimestamp(item.UpdatedAt)
	if item.CreatedAt == "" {
		item.CreatedAt = item.UpdatedAt
	}
	if err := writeJSON(filepath.Join(dir, "creative.json"), item); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "revisions", fmt.Sprintf("r%04d.json", item.Revision)), item); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "brief.md"), []byte(creativeBriefMarkdown(*item)), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "script.md"), []byte(creativeScriptMarkdown(*item)), 0644); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "directions.json"), item.Directions); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "treatment.json"), item.Treatment); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "script-review.json"), item.ScriptReview); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "creative-feedback.json"), item.CreativeFeedback); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "story.json"), item.Story); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "characters.json"), item.Characters); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "scenes.json"), item.Scenes); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "assets.json"), item.Assets); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "asset-anchors.json"), item.AssetAnchors); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "storyboard.json"), item.Storyboard); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "storyboard-grid.json"), item.StoryboardGrid); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "atelier-canvas.json"), item.AtelierCanvas); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "atelier-proposals.json"), item.AtelierProposals); err != nil {
		return err
	}
	recordArchiveProjection(root, *item)
	return nil
}

func creativeCreate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := projectWorkspace(in.WorkspaceRoot, true)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	brief := in.Brief
	if brief == nil {
		brief = map[string]any{}
		if strings.TrimSpace(in.CreativeBrief) != "" {
			brief["goal"] = strings.TrimSpace(in.CreativeBrief)
		}
	}
	brief, _ = cloneMap(brief)
	if strings.TrimSpace(asString(brief["goal"])) == "" {
		return nil, himindjsonrpc.InvalidParams("brief.goal or creative_brief is required")
	}
	title := firstNonEmpty(in.Title, asString(brief["title"]), in.Name, "未命名创意")
	brief["title"] = title
	id := newID("creative")
	item := creativePackage{
		Version: creativePackageVersion, ID: id, Revision: 1, Status: "draft", Title: title,
		Brief:               brief,
		Directions:          []map[string]any{},
		SelectedDirectionID: "",
		Treatment:           map[string]any{},
		Research:            map[string]any{"mode": "none", "claims": []any{}, "sources": []any{}, "uncertainties": []any{}},
		Story:               map[string]any{"logline": "", "synopsis": "", "theme": "", "tone": "", "world_rules": []any{}, "episode_arc": []any{}},
		Characters:          map[string]any{"items": []any{}},
		Scenes:              map[string]any{"items": []any{}},
		Assets:              map[string]any{"items": []any{}},
		AssetAnchors:        map[string]any{"schema": "himind.video.asset-anchor.v1", "items": []any{}},
		Script:              map[string]any{"logline": "", "beats": []any{}},
		ScriptReview:        map[string]any{"status": "draft", "blockers": []any{}, "risks": []any{}, "opportunities": []any{}},
		CreativeFeedback:    []map[string]any{},
		Storyboard:          map[string]any{"shots": []any{}},
		StoryboardGrid:      map[string]any{"schema": "himind.video.storyboard-grid-view.v1", "layout": 9, "shot_order": []any{}, "cell_map": []any{}, "selected_shot_id": "", "compare_shot_ids": []any{}, "compare_take_ids": []any{}},
		AtelierCanvas:       map[string]any{"schema": "himind.video.atelier-canvas.v1", "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1}, "nodes": []any{}, "edges": []any{}},
		AtelierProposals:    []map[string]any{},
		Production:          map[string]any{},
		Approval:            map[string]any{"approved_revision": 0},
		Links:               map[string]any{"project_id": "", "materialized_revision": 0},
		CreatedAt:           now(),
	}
	if in.CreationAsset.ID != "" {
		entry, assetErr := exactCreationEntry(root, in.CreationAsset)
		if assetErr != nil {
			return nil, himindjsonrpc.InvalidParams(assetErr.Error())
		}
		entry = creationAvailability(entry, creationQuery{}, root)
		if entry.Kind != "project_template" || entry.Availability != "ready" {
			return nil, himindjsonrpc.InvalidParams("该条目无法用于创建项目草稿")
		}
		creationProjectDraft(&item, entry)
	}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"creative": item, "workspace_root": root, "path": creativeRoot(root, id), "next": []string{"调用 creative.update 写入 research/script/storyboard/production", "调用 creative.validate"}}, nil
}

func creativeList(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := projectWorkspace(in.WorkspaceRoot, false)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	items := make([]map[string]any, 0)
	entries, readErr := os.ReadDir(filepath.Join(root, metadataDir, creativeDir))
	if readErr != nil && !os.IsNotExist(readErr) {
		return nil, himindjsonrpc.InternalError(readErr.Error())
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "creative-") {
			continue
		}
		item, loadErr := loadCreative(root, entry.Name())
		if loadErr != nil {
			continue
		}
		if strings.TrimSpace(in.Status) != "" && item.Status != in.Status {
			continue
		}
		items = append(items, map[string]any{
			"id": item.ID, "title": item.Title, "status": item.Status, "revision": item.Revision,
			"updated_at": item.UpdatedAt, "production": item.Production,
			"approved_revision": asInt(item.Approval["approved_revision"]),
			"project_id":        asString(item.Links["project_id"]),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return asString(items[i]["updated_at"]) > asString(items[j]["updated_at"])
	})
	return map[string]any{"items": items, "total": len(items), "workspace_root": root}, nil
}

func creativeGet(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	issues := validateCreative(root, item)
	return map[string]any{"creative": item, "validation": map[string]any{"valid": len(issues) == 0, "issues": issues}, "path": creativeRoot(root, item.ID)}, nil
}

func creativeUpdate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlock, lockErr := lockCreativeMutationIfNeeded(root, in.CreativeID)
	if lockErr != nil {
		return nil, himindjsonrpc.InternalError(lockErr.Error())
	}
	defer unlock()
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := ensureCreativeSnapshot(root, item.ID, in.ExpectedUpdatedAt); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	section := strings.ToLower(strings.TrimSpace(in.Section))
	if section == "" {
		return nil, himindjsonrpc.InvalidParams("section is required")
	}
	if in.Value == nil && in.Directions == nil && in.CreativeFeedback == nil {
		return nil, himindjsonrpc.InvalidParams("value, directions or creative_feedback is required")
	}
	value := map[string]any{}
	if in.Value != nil {
		cloned, cloneErr := cloneMap(in.Value)
		if cloneErr != nil {
			return nil, himindjsonrpc.InvalidParams(cloneErr.Error())
		}
		value = cloned
	}
	switch section {
	case "brief":
		item.Brief = value
	case "copy":
		if copyErr := validateCreativeCopy(value); copyErr != nil {
			return nil, himindjsonrpc.InvalidParams(copyErr.Error())
		}
		item.Copy = value
	case "directions":
		if in.Directions != nil {
			item.Directions = in.Directions
		} else if items := asMapSlice(value["items"]); items != nil {
			item.Directions = items
		} else {
			return nil, himindjsonrpc.InvalidParams("directions must be provided as an array")
		}
	case "selected_direction":
		item.SelectedDirectionID = strings.TrimSpace(asString(value["selected_direction_id"]))
	case "treatment":
		item.Treatment = value
	case "research":
		item.Research = value
	case "story":
		item.Story = value
	case "characters":
		item.Characters = value
	case "scenes":
		item.Scenes = value
	case "assets":
		item.Assets = value
	case "asset_anchors":
		item.AssetAnchors = value
	case "script":
		item.Script = value
	case "script_review":
		item.ScriptReview = value
	case "creative_feedback":
		if in.CreativeFeedback != nil {
			item.CreativeFeedback = in.CreativeFeedback
		} else if items := asMapSlice(value["items"]); items != nil {
			item.CreativeFeedback = items
		} else {
			return nil, himindjsonrpc.InvalidParams("creative_feedback must be provided as an array")
		}
	case "storyboard":
		item.Storyboard = value
	case "storyboard_grid":
		item.StoryboardGrid = value
	case "atelier_canvas":
		item.AtelierCanvas = value
	case "production":
		item.Production = value
	default:
		return nil, himindjsonrpc.InvalidParams("section must be brief, directions, selected_direction, treatment, research, story, characters, scenes, assets, asset_anchors, script, script_review, creative_feedback, storyboard, storyboard_grid, atelier_canvas or production")
	}
	item.Version = creativePackageVersion
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"creative": item, "next": []string{"调用 creative.validate", "通过后调用 creative.approve"}}, nil
}

func creativeValidate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	issues := validateCreative(root, item)
	gateBlockers, gateSummary := creativeContinuityReviewGate(root, item)
	issues = append(issues, gateBlockers...)
	return map[string]any{
		"valid": len(issues) == 0, "issues": issues, "creative_id": item.ID,
		"revision": item.Revision, "summary": creativeSummary(item), "continuity_review": gateSummary,
		"next": "valid=true 后调用 creative.approve；批准后用 creative.materialize 创建项目",
	}, nil
}

func creativeApprove(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	issues := validateCreative(root, item)
	if len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues, "retryable": true}, nil
	}
	item.Status = "approved"
	item.Approval = map[string]any{
		"approved_revision": item.Revision,
		"approved_at":       now(),
		"approved_by":       "user",
		"note":              strings.TrimSpace(in.Note),
	}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "approved", "creative": item, "next": "调用 creative.materialize 创建项目"}, nil
}

func creativeMaterialize(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := validateProjectLocation(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	approved := asInt(item.Approval["approved_revision"])
	if item.Status != "approved" || approved != item.Revision {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_NOT_APPROVED", "creative", "创作包尚未批准当前 revision", "先调用 creative.approve")}, "retryable": true}, nil
	}
	issues := validateCreative(root, item)
	if len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues, "retryable": true}, nil
	}
	mode := strings.ToLower(strings.TrimSpace(asString(item.Production["mode"])))
	if mode == "" {
		if strings.TrimSpace(asString(item.Production["style_pack"])) != "" {
			mode = "code"
		} else {
			mode = "template"
		}
	}
	if in.NamingPolicyVersion != "" && in.NamingPolicyVersion != "1" {
		return nil, himindjsonrpc.InvalidParams("不支持此项目命名规则版本")
	}
	name := firstNonEmpty(in.Name, item.Title)
	if in.NamingPolicyVersion == "1" {
		name = projectNameFromTitle(name)
	}
	switch mode {
	case "code":
		return materializeCreativeCode(root, item, name, in.NamingPolicyVersion)
	case "template":
		return materializeCreativeTemplate(root, item, name, in.NamingPolicyVersion)
	default:
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_MODE_INVALID", "production", "production.mode 必须是 code 或 template", "修复 production.mode")}, "retryable": true}, nil
	}
}

func materializeCreativeCode(root string, item creativePackage, name, namingPolicyVersion string) (any, *himindjsonrpc.Error) {
	packID := strings.TrimSpace(asString(item.Production["style_pack"]))
	version := strings.TrimSpace(asString(item.Production["style_version"]))
	if packID == "" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_STYLE_PACK_MISSING", "production", "code 模式缺少 production.style_pack", "补充 style_pack")}, "retryable": true}, nil
	}
	asset, found := findAssetPack(root, packID, version)
	if !found {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_STYLE_PACK_MISSING", "production", "找不到指定版本的 Style Pack", "检查 production.style_pack 和 style_version")}, "retryable": true}, nil
	}
	resource, found := findAssetResource(asset, "template")
	if !found || !strings.EqualFold(resource.Type, "template") {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_STYLE_TEMPLATE_MISSING", "production", "Style Pack 缺少代码模板资源", "修复 Style Pack template resource")}, "retryable": true}, nil
	}
	templateRoot, pathErr := packRelativeFile(asset, resource.Path)
	if pathErr != nil {
		return nil, himindjsonrpc.InvalidParams(pathErr.Error())
	}
	stylePack, readErr := readCodeStylePack(templateRoot)
	if readErr != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_STYLE_PACK_INVALID", "production", readErr.Error(), "修复 Style Pack manifest")}, "retryable": true}, nil
	}
	data := asMap(item.Production["data"])
	if stylePack.DataContract.ID != "" {
		if len(data) == 0 {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_RENDERER_INPUT_MISSING", "production", "当前 Style Pack 要求 production.data 符合 renderer 输入契约", "补充并审阅 production.data")}, "retryable": true}, nil
		}
		projectedData, projectionErr := projectCreativeRendererInput(item, stylePack.DataContract.Projection)
		if projectionErr != nil {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_RENDERER_PROJECTION_INVALID", "production", projectionErr.Error(), "检查 Style Pack 投影与 production 数据")}, "retryable": true}, nil
		}
		data = projectedData
		contractIssues, contractErr := validateCodeRendererInput(templateRoot, stylePack, data)
		if contractErr != nil {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_RENDERER_CONTRACT_INVALID", "production", contractErr.Error(), "修复 Style Pack data_contract")}, "retryable": true}, nil
		}
		if len(contractIssues) > 0 {
			return map[string]any{"state": "blocked", "blockers": contractIssues, "retryable": true}, nil
		}
	} else if len(data) == 0 {
		data = map[string]any{"title": item.Title, "source": asString(asMap(item.Brief)["source"]), "scenes": item.Storyboard["shots"]}
	}
	targetDir := projectIDForName(name)
	if namingPolicyVersion == "1" {
		targetDir = projectFolderName(name)
	}
	scaffold, rpcErr := stylePackScaffold(requestInput{
		WorkspaceRoot: root, PackID: packID, Version: version, Name: name, NamingPolicyVersion: namingPolicyVersion,
		TargetDir: targetDir, Description: item.Title,
		CreativeBrief: creativeBriefMarkdown(item),
	})
	if rpcErr != nil {
		return nil, rpcErr
	}
	payload, ok := scaffold.(map[string]any)
	if !ok {
		return nil, himindjsonrpc.InternalError("stylepack.scaffold returned invalid payload")
	}
	projectItem, ok := payload["project"].(project)
	if !ok {
		return nil, himindjsonrpc.InternalError("stylepack.scaffold did not return a project")
	}
	creativeHash, hashErr := creativeRevisionSnapshotHash(root, item.ID, item.Revision)
	if hashErr != nil {
		return nil, himindjsonrpc.InternalError(hashErr.Error())
	}
	if _, dataErr := projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, Data: data, Brief: item.Brief,
		CreativeID: item.ID, CreativeRevision: item.Revision, CreativeHash: creativeHash,
	}); dataErr != nil {
		return nil, dataErr
	}
	updated, err := loadProject(root, projectItem.ID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	updated.SourceCreativeID = item.ID
	updated.SourceCreativeRevision = item.Revision
	updated.SourceCreativeHash = creativeHash
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, updated.ID, "project.json"), updated); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.Status = "materialized"
	item.Links = map[string]any{"project_id": updated.ID, "materialized_revision": item.Revision}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "materialized", "creative": item, "project": updated, "workspace_root": root,
		"next": []string{"调用 preview.review", "根据审查图记录反馈", "通过 preview.determinism 后 render.start"},
	}, nil
}

func materializeCreativeTemplate(root string, item creativePackage, name, namingPolicyVersion string) (any, *himindjsonrpc.Error) {
	plan := creativeToPlan(item)
	preview := false
	result, rpcErr := generateRun(requestInput{
		WorkspaceRoot: root, Name: name, NamingPolicyVersion: namingPolicyVersion, Plan: plan,
		Data: asMap(item.Production["data"]), Preview: &preview,
		CreativeBrief: creativeBriefMarkdown(item),
	})
	if rpcErr != nil {
		return nil, rpcErr
	}
	payload, ok := result.(map[string]any)
	if !ok {
		return nil, himindjsonrpc.InternalError("generate.run returned invalid payload")
	}
	projectItem, ok := payload["project"].(project)
	if !ok {
		return nil, himindjsonrpc.InternalError("generate.run did not return a project")
	}
	projectRoot := firstNonEmpty(asString(payload["workspace_root"]), root)
	updated, err := loadProject(projectRoot, projectItem.ID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	creativeHash, hashErr := creativeRevisionSnapshotHash(root, item.ID, item.Revision)
	if hashErr != nil {
		return nil, himindjsonrpc.InternalError(hashErr.Error())
	}
	updated.SourceCreativeID = item.ID
	updated.SourceCreativeRevision = item.Revision
	updated.SourceCreativeHash = creativeHash
	if err := writeJSON(filepath.Join(projectRoot, metadataDir, projectDir, updated.ID, "project.json"), updated); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.Status = "materialized"
	item.Links = map[string]any{"project_id": updated.ID, "materialized_revision": item.Revision}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "materialized", "creative": item, "project": updated, "workspace_root": projectRoot, "plan": plan, "next": "调用 preview.start 或 preview.player"}, nil
}

func creativeToPlan(item creativePackage) map[string]any {
	briefInput := item.Brief
	brief := make(map[string]any, 8)
	for _, key := range []string{"goal", "audience", "platform", "duration_seconds", "tone", "must_include", "must_avoid", "data_refs"} {
		if value, ok := briefInput[key]; ok {
			brief[key] = value
		}
	}
	if _, ok := brief["goal"]; !ok {
		brief["goal"] = item.Title
	}
	narrative := map[string]any{
		"thesis":        firstNonEmpty(asString(asMap(item.Script)["logline"]), asString(brief["goal"])),
		"structure":     firstNonEmpty(asString(asMap(item.Script)["structure"]), "hook -> insight -> conclusion"),
		"required_data": item.Production["required_data"],
		"constraints":   briefInput["constraints"],
	}
	if direction := selectedCreativeDirection(item); direction != nil {
		narrative["thesis"] = firstNonEmpty(asString(direction["single_minded_proposition"]), asString(narrative["thesis"]))
	}
	claims := asMapSlice(item.Research["claims"])
	keyPoints := make([]map[string]any, 0, len(claims))
	for _, claim := range claims {
		point := map[string]any{"claim": asString(claim["text"])}
		if id := strings.TrimSpace(asString(claim["id"])); id != "" {
			point["claim_id"] = id
		}
		if refs := asStringSlice(claim["evidence_refs"]); len(refs) > 0 {
			point["evidence_ref"] = refs[0]
			point["evidence_refs"] = refs
		}
		keyPoints = append(keyPoints, point)
	}
	if len(keyPoints) > 0 {
		narrative["key_points"] = keyPoints
	}
	presentation := map[string]any{
		"title": item.Title, "subtitle": asString(briefInput["subtitle"]),
		"source": asString(briefInput["source"]), "style_id": asString(item.Production["style_id"]),
	}
	beatsByID := make(map[string]map[string]any)
	for _, beat := range asMapSlice(item.Script["beats"]) {
		if id := strings.TrimSpace(asString(beat["id"])); id != "" {
			beatsByID[id] = beat
		}
	}
	storyboardShots := make([]map[string]any, 0)
	for _, shot := range asMapSlice(item.Storyboard["shots"]) {
		projected := make(map[string]any, 13)
		for _, key := range []string{"id", "shot", "role", "duration_seconds", "beat_id", "claim_refs", "data_binding", "style_overrides", "transition", "rationale", "title", "subtitle", "data"} {
			if value, ok := shot[key]; ok {
				projected[key] = value
			}
		}
		if beat := beatsByID[strings.TrimSpace(asString(shot["beat_id"]))]; beat != nil {
			if refs := asStringSlice(beat["claim_refs"]); len(refs) > 0 {
				projected["claim_refs"] = refs
			}
		}
		storyboardShots = append(storyboardShots, projected)
	}
	return map[string]any{
		"version": planVersion, "brief": brief, "narrative": narrative,
		"storyboard": map[string]any{"shots": storyboardShots}, "presentation": presentation,
	}
}

func normalizeCreativeDefaults(item *creativePackage) {
	if item.Directions == nil {
		item.Directions = []map[string]any{}
	}
	if item.Treatment == nil {
		item.Treatment = map[string]any{}
	}
	if item.ScriptReview == nil {
		item.ScriptReview = map[string]any{"status": "draft", "blockers": []any{}, "risks": []any{}, "opportunities": []any{}}
	}
	if item.CreativeFeedback == nil {
		item.CreativeFeedback = []map[string]any{}
	}
	if item.Story == nil {
		item.Story = map[string]any{"logline": "", "synopsis": "", "theme": "", "tone": "", "world_rules": []any{}, "episode_arc": []any{}}
	}
	if item.Characters == nil {
		item.Characters = map[string]any{"items": []any{}}
	} else if item.Characters["items"] == nil {
		item.Characters["items"] = []any{}
	}
	if item.Scenes == nil {
		item.Scenes = map[string]any{"items": []any{}}
	} else if item.Scenes["items"] == nil {
		item.Scenes["items"] = []any{}
	}
	if item.Assets == nil {
		item.Assets = map[string]any{"items": []any{}}
	} else if item.Assets["items"] == nil {
		item.Assets["items"] = []any{}
	}
	if item.AssetAnchors == nil {
		item.AssetAnchors = map[string]any{"schema": "himind.video.asset-anchor.v1", "items": []any{}}
	} else {
		if item.AssetAnchors["schema"] == nil {
			item.AssetAnchors["schema"] = "himind.video.asset-anchor.v1"
		}
		if item.AssetAnchors["items"] == nil {
			item.AssetAnchors["items"] = []any{}
		}
	}
	normalizeStoryboardGrid(item)
	normalizeAtelierCanvas(item)
	if item.AtelierProposals == nil {
		item.AtelierProposals = []map[string]any{}
	}
	for _, shot := range asMapSlice(asMap(item.Storyboard)["shots"]) {
		normalizeShotTakes(shot)
	}
	normalizeIdentityContracts(item)
}

func validateStoryPackage(item creativePackage, shots []map[string]any) []map[string]any {
	issues := make([]map[string]any, 0)
	characters := asMapSlice(item.Characters["items"])
	scenes := asMapSlice(item.Scenes["items"])
	assets := asMapSlice(item.Assets["items"])
	characterIDs := map[string]bool{}
	sceneIDs := map[string]bool{}
	assetIDs := map[string]bool{}
	for index, character := range characters {
		id := strings.TrimSpace(asString(character["id"]))
		if id == "" {
			issues = append(issues, issue("CREATIVE_CHARACTER_ID_MISSING", "characters", fmt.Sprintf("角色 #%d 缺少 id", index+1), "补充 character.id"))
		} else if characterIDs[id] {
			issues = append(issues, issue("CREATIVE_CHARACTER_ID_DUPLICATE", "characters", "角色 id 重复: "+id, "修正 character.id"))
		} else {
			characterIDs[id] = true
		}
		if strings.TrimSpace(asString(character["name"])) == "" {
			issues = append(issues, issue("CREATIVE_CHARACTER_NAME_MISSING", "characters", "角色缺少 name: "+id, "补充 character.name"))
		}
		if strings.TrimSpace(asString(character["status"])) == "approved" && len(asStringSlice(character["reference_assets"])) == 0 {
			issues = append(issues, issue("CREATIVE_CHARACTER_REFERENCE_MISSING", "characters", "角色已批准但没有参考资产: "+id, "先建立角色参考包"))
		}
	}
	for index, scene := range scenes {
		id := strings.TrimSpace(asString(scene["id"]))
		if id == "" {
			issues = append(issues, issue("CREATIVE_SCENE_ID_MISSING", "scenes", fmt.Sprintf("场景 #%d 缺少 id", index+1), "补充 scene.id"))
		} else if sceneIDs[id] {
			issues = append(issues, issue("CREATIVE_SCENE_ID_DUPLICATE", "scenes", "场景 id 重复: "+id, "修正 scene.id"))
		} else {
			sceneIDs[id] = true
		}
		if strings.TrimSpace(asString(scene["location"])) == "" {
			issues = append(issues, issue("CREATIVE_SCENE_LOCATION_MISSING", "scenes", "场景缺少 location: "+id, "补充 scene.location"))
		}
		for _, characterID := range asStringSlice(scene["character_ids"]) {
			if len(characters) > 0 && !characterIDs[characterID] {
				issues = append(issues, issue("CREATIVE_SCENE_CHARACTER_MISSING", "scenes", "场景引用了不存在的角色: "+characterID, "修正 scene.character_ids"))
			}
		}
	}
	for index, asset := range assets {
		id := strings.TrimSpace(asString(asset["id"]))
		if id == "" {
			issues = append(issues, issue("CREATIVE_ASSET_ID_MISSING", "assets", fmt.Sprintf("资产 #%d 缺少 id", index+1), "补充 asset.id"))
		} else if assetIDs[id] {
			issues = append(issues, issue("CREATIVE_ASSET_ID_DUPLICATE", "assets", "资产 id 重复: "+id, "修正 asset.id"))
		} else {
			assetIDs[id] = true
		}
		if strings.TrimSpace(asString(asset["type"])) == "" {
			issues = append(issues, issue("CREATIVE_ASSET_TYPE_MISSING", "assets", "资产缺少 type: "+id, "补充 asset.type"))
		}
		if strings.TrimSpace(asString(asset["path"])) == "" {
			issues = append(issues, issue("CREATIVE_ASSET_PATH_MISSING", "assets", "资产缺少 path: "+id, "补充 asset.path"))
		}
	}
	for _, shot := range shots {
		shotID := firstNonEmpty(asString(shot["id"]), "未命名镜头")
		if sceneID := asString(shot["scene_id"]); sceneID != "" && len(scenes) > 0 && !sceneIDs[sceneID] {
			issues = append(issues, issue("CREATIVE_SHOT_SCENE_MISSING", "storyboard", "镜头 "+shotID+" 引用了不存在的 scene: "+sceneID, "修正 shot.scene_id"))
		}
		for _, characterID := range asStringSlice(shot["character_ids"]) {
			if len(characters) > 0 && !characterIDs[characterID] {
				issues = append(issues, issue("CREATIVE_SHOT_CHARACTER_MISSING", "storyboard", "镜头 "+shotID+" 引用了不存在的角色: "+characterID, "修正 shot.character_ids"))
			}
		}
		shotReferences := asStringSlice(shot["reference_assets"])
		if strings.TrimSpace(asString(shot["provider"])) == "ai.image" && len(shotReferences) == 0 {
			issues = append(issues, issue("CREATIVE_SHOT_REFERENCE_REQUIRED", "storyboard", "AI 图片镜头缺少参考资产: "+shotID, "为镜头绑定场景图或角色参考包"))
		}
		for _, assetID := range shotReferences {
			if len(assets) > 0 && !assetIDs[assetID] && !strings.ContainsAny(assetID, "/\\.") {
				issues = append(issues, issue("CREATIVE_SHOT_REFERENCE_MISSING", "storyboard", "镜头 "+shotID+" 引用了不存在的资产: "+assetID, "修正 shot.reference_assets"))
			}
		}
	}
	return issues
}

func validateCreativeDevelopment(item creativePackage) []map[string]any {
	issues := make([]map[string]any, 0)
	if item.Version == creativePackageVersionV1 {
		return issues
	}
	if len(item.Directions) < 2 {
		issues = append(issues, issue("CREATIVE_DIRECTIONS_INSUFFICIENT", "directions", "CreativePackage v2 至少需要两个差异化方向", "补充 directions 并选择一个方向"))
	}
	directionIDs := map[string]bool{}
	selectedCount := 0
	for index, direction := range item.Directions {
		path := fmt.Sprintf("directions[%d]", index)
		id := strings.TrimSpace(asString(direction["id"]))
		if id == "" {
			issues = append(issues, issue("CREATIVE_DIRECTION_ID_MISSING", path+".id", "方向缺少 id", "补充 direction.id"))
		} else if directionIDs[id] {
			issues = append(issues, issue("CREATIVE_DIRECTION_ID_DUPLICATE", path+".id", "方向 id 重复: "+id, "修正 direction.id"))
		}
		directionIDs[id] = true
		for _, key := range []string{"title", "audience_insight", "single_minded_proposition", "narrative_strategy", "hook"} {
			if strings.TrimSpace(asString(direction[key])) == "" {
				issues = append(issues, issue("CREATIVE_DIRECTION_FIELD_MISSING", path+"."+key, "方向缺少 "+key, "补充 direction."+key))
			}
		}
		status := strings.TrimSpace(asString(direction["status"]))
		if status != "proposed" && status != "selected" && status != "rejected" {
			issues = append(issues, issue("CREATIVE_DIRECTION_STATUS_INVALID", path+".status", "方向状态必须是 proposed/selected/rejected", "修复 direction.status"))
		}
		if status == "selected" {
			selectedCount++
		}
	}
	selectedID := strings.TrimSpace(item.SelectedDirectionID)
	if selectedID == "" {
		issues = append(issues, issue("CREATIVE_SELECTED_DIRECTION_MISSING", "selected_direction_id", "必须选择创意方向", "设置 selected_direction_id"))
	} else if !directionIDs[selectedID] {
		issues = append(issues, issue("CREATIVE_SELECTED_DIRECTION_NOT_FOUND", "selected_direction_id", "选中的方向不存在: "+selectedID, "修正 selected_direction_id"))
	}
	if selectedCount > 1 {
		issues = append(issues, issue("CREATIVE_SELECTED_DIRECTION_MULTIPLE", "directions", "只能有一个 selected 方向", "将其他方向标记为 proposed/rejected"))
	}
	if selectedID != "" {
		for _, direction := range item.Directions {
			if strings.TrimSpace(asString(direction["id"])) == selectedID && strings.TrimSpace(asString(direction["status"])) != "selected" {
				issues = append(issues, issue("CREATIVE_SELECTED_DIRECTION_STATUS", "selected_direction_id", "选中方向状态必须是 selected", "同步 direction.status"))
			}
		}
	}
	for _, key := range []string{"premise", "opening", "escalation", "payoff"} {
		if strings.TrimSpace(asString(item.Treatment[key])) == "" {
			issues = append(issues, issue("CREATIVE_TREATMENT_FIELD_MISSING", "treatment."+key, "Treatment 缺少 "+key, "补充 treatment."+key))
		}
	}
	reviewStatus := strings.TrimSpace(asString(item.ScriptReview["status"]))
	if reviewStatus == "" {
		issues = append(issues, issue("CREATIVE_SCRIPT_REVIEW_MISSING", "script_review", "缺少脚本审查", "完成 script_review"))
	} else if reviewStatus != "passed" {
		issues = append(issues, issue("CREATIVE_SCRIPT_REVIEW_NOT_PASSED", "script_review.status", "脚本审查尚未通过", "修复 blockers 并将 status 设为 passed"))
	}
	if len(asMapSlice(item.ScriptReview["blockers"])) > 0 {
		issues = append(issues, issue("CREATIVE_SCRIPT_REVIEW_BLOCKERS", "script_review.blockers", "脚本审查仍有 blockers", "解决 blockers"))
	}
	for index, feedback := range item.CreativeFeedback {
		path := fmt.Sprintf("creative_feedback[%d]", index)
		for _, key := range []string{"id", "target_type", "target_id", "finding", "severity", "status"} {
			if strings.TrimSpace(asString(feedback[key])) == "" {
				issues = append(issues, issue("CREATIVE_FEEDBACK_FIELD_MISSING", path+"."+key, "创意反馈缺少 "+key, "补充 feedback."+key))
			}
		}
		if strings.TrimSpace(asString(feedback["severity"])) == "blocker" && strings.TrimSpace(asString(feedback["status"])) == "open" {
			issues = append(issues, issue("CREATIVE_FEEDBACK_OPEN_BLOCKER", path+".status", "仍有未解决的创意 blocker", "解决 blocker 或记录 accepted_risk"))
		}
	}
	return issues
}

func selectedCreativeDirection(item creativePackage) map[string]any {
	selectedID := strings.TrimSpace(item.SelectedDirectionID)
	if selectedID == "" {
		return nil
	}
	for _, direction := range item.Directions {
		if strings.TrimSpace(asString(direction["id"])) == selectedID {
			return direction
		}
	}
	return nil
}

func countOpenCreativeBlockers(items []map[string]any) int {
	count := 0
	for _, item := range items {
		if strings.TrimSpace(asString(item["severity"])) == "blocker" && strings.TrimSpace(asString(item["status"])) == "open" {
			count++
		}
	}
	return count
}

func validateCreative(root string, item creativePackage) []map[string]any {
	issues := make([]map[string]any, 0)
	if item.Version != creativePackageVersionV1 && item.Version != creativePackageVersion {
		issues = append(issues, issue("CREATIVE_VERSION_INVALID", "creative", "creative.version 必须是 "+creativePackageVersionV1+" 或 "+creativePackageVersion, "使用当前 schema"))
	}
	if strings.TrimSpace(item.Title) == "" {
		issues = append(issues, issue("CREATIVE_TITLE_MISSING", "brief", "创作包缺少标题", "补充标题"))
	}
	brief := asMap(item.Brief)
	if strings.TrimSpace(asString(brief["goal"])) == "" {
		issues = append(issues, issue("CREATIVE_BRIEF_GOAL_MISSING", "brief", "Brief 缺少目标", "补充 brief.goal"))
	}
	researchMode := strings.ToLower(strings.TrimSpace(asString(item.Research["mode"])))
	if researchMode == "" {
		researchMode = "none"
	}
	if researchMode != "none" && researchMode != "optional" && researchMode != "required" {
		issues = append(issues, issue("CREATIVE_RESEARCH_MODE_INVALID", "research", "research.mode 必须是 none/optional/required", "修复 research.mode"))
	}
	claims := asMapSlice(item.Research["claims"])
	sources := asMapSlice(item.Research["sources"])
	sourceIDs := map[string]bool{}
	claimIDs := map[string]bool{}
	for _, source := range sources {
		if id := asString(source["id"]); id != "" {
			sourceIDs[id] = true
		}
	}
	for _, claim := range claims {
		if id := strings.TrimSpace(asString(claim["id"])); id != "" {
			claimIDs[id] = true
		}
	}
	if researchMode == "required" && (len(claims) == 0 || len(sources) == 0) {
		issues = append(issues, issue("CREATIVE_RESEARCH_REQUIRED", "research", "事实型内容必须包含 claims 和 sources", "补充事实与来源"))
	}
	for _, claim := range claims {
		if asString(claim["text"]) == "" {
			issues = append(issues, issue("CREATIVE_CLAIM_EMPTY", "research", "claim 缺少 text", "补充 claim.text"))
		}
		for _, ref := range asStringSlice(claim["evidence_refs"]) {
			if !sourceIDs[ref] {
				issues = append(issues, issue("CREATIVE_EVIDENCE_MISSING", "research", "claim 引用了不存在的 source: "+ref, "修正 evidence_refs"))
			}
		}
	}
	beats := asMapSlice(item.Script["beats"])
	if decision := asMap(item.Script["duration_decision"]); len(decision) > 0 {
		action := strings.TrimSpace(asString(decision["action"]))
		switch action {
		case "shorten_script", "extend_storyboard", "new_project_version", "accept_current_cut":
		default:
			issues = append(issues, issue("CREATIVE_DURATION_DECISION_INVALID", "script.duration_decision.action", "时长处理方式无效", "选择缩短脚本、补足镜头、另建项目版本或接受当前成片"))
		}
		if strings.TrimSpace(asString(decision["label"])) == "" {
			issues = append(issues, issue("CREATIVE_DURATION_DECISION_LABEL_MISSING", "script.duration_decision.label", "时长处理方式缺少说明", "补充处理方式名称"))
		}
		if strings.TrimSpace(asString(decision["decided_at"])) == "" {
			issues = append(issues, issue("CREATIVE_DURATION_DECISION_TIME_MISSING", "script.duration_decision.decided_at", "时长处理方式缺少记录时间", "补充 decided_at"))
		}
	}
	beatIDs := map[string]bool{}
	beatSeconds := 0.0
	for _, beat := range beats {
		id := asString(beat["id"])
		if id == "" {
			issues = append(issues, issue("CREATIVE_BEAT_ID_MISSING", "script", "script beat 缺少 id", "补充 beat.id"))
		} else {
			beatIDs[id] = true
		}
		if asString(beat["narration"]) == "" && asString(beat["on_screen_text"]) == "" {
			issues = append(issues, issue("CREATIVE_BEAT_TEXT_MISSING", "script", "script beat 需要 narration 或 on_screen_text", "补充表述"))
		}
		for _, claimID := range asStringSlice(beat["claim_refs"]) {
			if !claimIDs[strings.TrimSpace(claimID)] {
				issues = append(issues, issue("CREATIVE_BEAT_CLAIM_REFERENCE_MISSING", "script", "脚本节拍引用了不存在的事实主张: "+claimID, "修正 beat.claim_refs"))
			}
		}
		duration := numberFloat(beat["duration_seconds"])
		if duration <= 0 {
			issues = append(issues, issue("CREATIVE_BEAT_DURATION_INVALID", "script", "script beat 时长必须大于 0", "修复 duration_seconds"))
		}
		beatSeconds += duration
	}
	if len(beats) == 0 {
		issues = append(issues, issue("CREATIVE_SCRIPT_EMPTY", "script", "创作包还没有脚本节拍", "补充 script.beats"))
	}
	shots := asMapSlice(item.Storyboard["shots"])
	shotSeconds := 0.0
	for _, shot := range shots {
		if asString(shot["id"]) == "" {
			issues = append(issues, issue("CREATIVE_SHOT_ID_MISSING", "storyboard", "storyboard shot 缺少 id", "补充 shot.id"))
		}
		if asString(shot["shot"]) == "" {
			issues = append(issues, issue("CREATIVE_SHOT_TYPE_MISSING", "storyboard", "storyboard shot 缺少 shot", "补充 shot"))
		}
		if beatID := asString(shot["beat_id"]); beatID != "" && len(beats) > 0 && !beatIDs[beatID] {
			issues = append(issues, issue("CREATIVE_SHOT_BEAT_MISSING", "storyboard", "shot 引用了不存在的 beat: "+beatID, "修正 beat_id"))
		}
		duration := numberFloat(shot["duration_seconds"])
		if duration <= 0 {
			issues = append(issues, issue("CREATIVE_SHOT_DURATION_INVALID", "storyboard", "shot 时长必须大于 0", "修复 duration_seconds"))
		}
		shotSeconds += duration
	}
	if len(shots) == 0 {
		issues = append(issues, issue("CREATIVE_STORYBOARD_EMPTY", "storyboard", "创作包还没有分镜", "补充 storyboard.shots"))
	}
	if len(beats) > 0 && len(shots) > 0 && mathAbs(beatSeconds-shotSeconds) > 1.5 {
		issues = append(issues, issue("CREATIVE_TIMELINE_MISMATCH", "storyboard", fmt.Sprintf("脚本 %.1fs 与分镜 %.1fs 不一致", beatSeconds, shotSeconds), "调整脚本或分镜时长"))
	}
	issues = append(issues, validateStoryPackage(item, shots)...)
	issues = append(issues, validateAssetAnchors(root, item, shots)...)
	issues = append(issues, validateStoryboardGrid(item)...)
	issues = append(issues, validateAtelierCanvas(root, item)...)
	issues = append(issues, validateCreativeDevelopment(item)...)
	mode := strings.ToLower(strings.TrimSpace(asString(item.Production["mode"])))
	if mode == "" {
		mode = "code"
	}
	if mode != "code" && mode != "template" {
		issues = append(issues, issue("CREATIVE_MODE_INVALID", "production", "production.mode 必须是 code 或 template", "修复 production.mode"))
	}
	if mode == "code" {
		packID := strings.TrimSpace(asString(item.Production["style_pack"]))
		if packID == "" {
			issues = append(issues, issue("CREATIVE_STYLE_PACK_MISSING", "production", "code 模式缺少 style_pack", "补充 style_pack"))
		} else if _, ok := findAssetPack(root, packID, asString(item.Production["style_version"])); !ok {
			issues = append(issues, issue("CREATIVE_STYLE_PACK_NOT_FOUND", "production", "找不到 Style Pack: "+packID, "检查 style_pack/version"))
		}
	}
	if mode == "template" {
		if _, ok := findTemplate(asString(item.Production["template_id"])); !ok {
			issues = append(issues, issue("CREATIVE_TEMPLATE_NOT_FOUND", "production", "找不到 template_id", "检查模板"))
		}
		if _, ok := findStyle(asString(item.Production["style_id"])); !ok {
			issues = append(issues, issue("CREATIVE_STYLE_NOT_FOUND", "production", "找不到 style_id", "检查风格"))
		}
	}
	if numberFloat(item.Production["duration_seconds"]) <= 0 {
		issues = append(issues, issue("CREATIVE_DURATION_MISSING", "production", "production.duration_seconds 必须大于 0", "补充时长"))
	}
	return issues
}

func creativeSummary(item creativePackage) map[string]any {
	return map[string]any{
		"id": item.ID, "title": item.Title, "revision": item.Revision, "status": item.Status,
		"beats": len(asMapSlice(item.Script["beats"])), "shots": len(asMapSlice(item.Storyboard["shots"])),
		"directions": len(item.Directions), "selected_direction_id": item.SelectedDirectionID,
		"script_review": asString(item.ScriptReview["status"]),
		"open_blockers": countOpenCreativeBlockers(item.CreativeFeedback),
		"story":         item.Story, "characters": len(asMapSlice(item.Characters["items"])),
		"scenes": len(asMapSlice(item.Scenes["items"])), "assets": len(asMapSlice(item.Assets["items"])), "asset_anchors": len(asMapSlice(item.AssetAnchors["items"])), "storyboard_grid_layout": numberFloat(item.StoryboardGrid["layout"]), "atelier_nodes": len(asMapSlice(item.AtelierCanvas["nodes"])), "atelier_edges": len(asMapSlice(item.AtelierCanvas["edges"])), "atelier_pending_proposals": countPendingAtelierProposals(item.AtelierProposals),
		"production": item.Production,
	}
}

func creativeBriefMarkdown(item creativePackage) string {
	brief := asMap(item.Brief)
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", item.Title)
	for _, key := range []string{"goal", "audience", "platform", "tone", "duration_seconds"} {
		if value := asString(brief[key]); value != "" {
			fmt.Fprintf(&b, "- **%s**: %s\n", key, value)
		}
	}
	if constraints := asStringSlice(brief["constraints"]); len(constraints) > 0 {
		b.WriteString("\n## Constraints\n\n")
		for _, value := range constraints {
			fmt.Fprintf(&b, "- %s\n", value)
		}
	}
	return b.String()
}

func creativeScriptMarkdown(item creativePackage) string {
	var b strings.Builder
	b.WriteString("# Script\n\n")
	logline := asString(asMap(item.Script)["logline"])
	if logline != "" {
		fmt.Fprintf(&b, "%s\n\n", logline)
	}
	for index, beat := range asMapSlice(item.Script["beats"]) {
		fmt.Fprintf(&b, "## Beat %d · %s\n\n", index+1, firstNonEmpty(asString(beat["purpose"]), asString(beat["id"])))
		if narration := asString(beat["narration"]); narration != "" {
			fmt.Fprintf(&b, "- Narration: %s\n", narration)
		}
		if text := asString(beat["on_screen_text"]); text != "" {
			fmt.Fprintf(&b, "- On screen: %s\n", text)
		}
		if visual := asString(beat["visual_intent"]); visual != "" {
			fmt.Fprintf(&b, "- Visual: %s\n", visual)
		}
		fmt.Fprintf(&b, "- Duration: %.1fs\n\n", numberFloat(beat["duration_seconds"]))
	}
	return b.String()
}

func asMap(value any) map[string]any {
	if mapValue, ok := value.(map[string]any); ok {
		return mapValue
	}
	return map[string]any{}
}

func asMapSlice(value any) []map[string]any {
	if typed, ok := value.([]map[string]any); ok {
		return typed
	}
	raw, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if mapValue, ok := item.(map[string]any); ok {
			out = append(out, mapValue)
		}
	}
	return out
}

func asStringSlice(value any) []string {
	raw, ok := value.([]any)
	if !ok {
		if values, ok := value.([]string); ok {
			return values
		}
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if text := strings.TrimSpace(asString(item)); text != "" {
			out = append(out, text)
		}
	}
	return out
}

func asInt(value any) int { return numberValue(value) }

func mathAbs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

func cloneWithoutError(input map[string]any) map[string]any {
	out, err := cloneMap(input)
	if err != nil {
		return map[string]any{}
	}
	return out
}
