package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type creationRenderRecord struct {
	CreativeID string         `json:"creative_id"`
	ShotID     string         `json:"shot_id"`
	Asset      creationRef    `json:"asset"`
	Style      *creationStyle `json:"style,omitempty"`
	InputHash  string         `json:"input_sha256"`
}

func creationLibraryRender(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	shot := creationFindShot(item, in.ShotID)
	if shot == nil {
		return nil, himindjsonrpc.InvalidParams("镜头不存在")
	}
	var ref creationRef
	if decodeCreationValue(shot["creation_asset"], &ref) != nil || ref.ID == "" {
		return nil, himindjsonrpc.InvalidParams("请先为镜头选用模板")
	}
	record, err := creationRenderIdentity(root, item, shot, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.Action == "attach" {
		return attachCreationRender(root, item, shot, record, in)
	}
	if in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("创作稿已变化，请刷新后再生成。")
	}
	entry, err := exactCreationEntry(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	query := creationQueryForShot(item, shot)
	entry = creationAvailability(entry, query, root)
	if entry.Availability != "ready" {
		return map[string]any{"state": "blocked", "entry": entry}, nil
	}
	var result any
	var rpcErr *himindjsonrpc.Error
	switch entry.Runtime {
	case "browser-code":
		result, rpcErr = startCreationBrowserRender(root, entry, query.Inputs, item.CreationStyle)
	case "remotion":
		recipe := defaultRecipe(entry.LegacyTemplate, "culture-ink", query.Inputs)
		recipe["title"] = firstNonEmpty(asString(shot["title"]), item.Title)
		recipe["duration_seconds"] = query.Duration
		if item.CreationStyle != nil {
			applyCreationRecipeVisual(recipe, item.CreationStyle.Visual)
		}
		result, rpcErr = renderStart(requestInput{WorkspaceRoot: root, Recipe: recipe})
	default:
		return nil, himindjsonrpc.InvalidParams("此条目没有生成入口")
	}
	if rpcErr != nil {
		return nil, rpcErr
	}
	payload := asMap(result)
	if renderJob, ok := payload["job"].(job); ok {
		path := filepath.Join(root, metadataDir, jobDir, renderJob.ID+".creation.json")
		if err := writeJSON(path, record); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	return payload, nil
}

func creationRenderIdentity(root string, item creativePackage, shot map[string]any, ref creationRef) (creationRenderRecord, error) {
	query := creationQueryForShot(item, shot)
	files := map[string]string{}
	fileInput := map[string]string{"terrain-route-camera": "terrain_image", "region-locator": "base_map"}[ref.PackID]
	if fileInput != "" {
		if value := asString(query.Inputs[fileInput]); value != "" {
			path, err := workspaceFile(root, value)
			if err == nil && fileExists(path) {
				digest, err := fileSHA256(path)
				if err != nil {
					return creationRenderRecord{}, err
				}
				files[fileInput] = digest
			}
		}
	}
	data, err := json.Marshal([]any{query, files, asString(shot["title"]), item.CreationStyle})
	if err != nil {
		return creationRenderRecord{}, err
	}
	hash := sha256.Sum256(data)
	return creationRenderRecord{item.ID, asString(shot["id"]), ref, item.CreationStyle, hex.EncodeToString(hash[:])}, nil
}

func attachCreationRender(root string, item creativePackage, shot map[string]any, record creationRenderRecord, in requestInput) (any, *himindjsonrpc.Error) {
	if !idPattern.MatchString(in.JobID) {
		return nil, himindjsonrpc.InvalidParams("缺少有效的生成任务 ID")
	}
	var saved creationRenderRecord
	dir := filepath.Join(root, metadataDir, jobDir)
	if readJSON(filepath.Join(dir, in.JobID+".creation.json"), &saved) != nil ||
		saved.CreativeID != item.ID || saved.ShotID != record.ShotID || saved.Asset != record.Asset || saved.InputHash != record.InputHash {
		return nil, himindjsonrpc.InvalidParams("模板、风格或输入已变化，请按当前设置重新生成。")
	}
	var rendered job
	if readJSON(filepath.Join(dir, in.JobID+".json"), &rendered) != nil || rendered.Status != "completed" || rendered.ArtifactPath == "" {
		return nil, himindjsonrpc.InvalidParams("生成任务尚未产出候选")
	}
	path, err := workspaceFile(root, rendered.ArtifactPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	for _, take := range asMapSlice(shot["takes"]) {
		if asMap(take["generation_manifest"])["creation_job_id"] == in.JobID {
			return map[string]any{"state": "attached", "creative": item, "shot": shot}, nil
		}
	}
	return shotAttachAsset(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ShotID: record.ShotID,
		ExpectedUpdatedAt: item.UpdatedAt, Path: path, Provider: asString(shot["provider"]),
		keepCandidate: true,
		Manifest: map[string]any{"creation_asset": record.Asset, "creation_style": record.Style,
			"creation_input_sha256": record.InputHash, "creation_job_id": in.JobID},
	})
}

func applyCreationRecipeVisual(recipe, visual map[string]any) {
	palette := asMap(visual["palette"])
	tokens := asMap(recipe["style_tokens"])
	if tokens == nil {
		tokens = map[string]any{}
	}
	for source, target := range map[string]string{
		"background": "color.bg", "background_secondary": "color.bgSecondary", "accent": "color.accent",
		"accent_secondary": "color.accentWarm", "text": "color.text", "muted": "color.muted",
		"line": "color.line", "panel": "color.panel",
	} {
		if value := asString(palette[source]); value != "" {
			tokens[target] = map[string]any{"$type": "color", "$value": value}
		}
	}
	recipe["style_tokens"] = tokens
	recipe["creation_visual"] = visual
}

func startCreationBrowserRender(root string, entry creationEntry, inputs map[string]any, visual *creationStyle) (any, *himindjsonrpc.Error) {
	if !creationManagedBrowserEntry(entry) {
		return nil, himindjsonrpc.InvalidParams("镜头的渲染入口未通过受管适配器检查")
	}
	input := creationHostRef(root, entry.creationRef)
	input["resource_id"] = entry.RenderResource
	input["runtime"] = "browser-code"
	resolved, err := invokeHostCapability("asset.pack.resolve", input)
	if err != nil || asString(resolved["source"]) != "installed" {
		return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("请恢复 %s@%s 的已安装内容：%v", entry.PackID, entry.Version, err))
	}
	source, err := prepareCreationBrowserSource(root, asString(resolved["path"]), entry, inputs, visual)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	imported, rpcErr := projectImport(requestInput{
		WorkspaceRoot: root, SourceDir: source,
		Name:                projectNameWithSuffix(entry.Name, time.Now().Format("01021504")),
		NamingPolicyVersion: "1", OpenMode: "code",
	})
	if rpcErr != nil {
		return nil, rpcErr
	}
	projectItem, ok := asMap(imported)["project"].(project)
	if !ok {
		return nil, himindjsonrpc.InternalError("未生成受管代码项目")
	}
	args := requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID, Times: "0,3,7"}
	if entry.PackID == "region-locator" {
		args.Times = "0,2.3,4.7"
	}
	preview, rpcErr := previewReview(args)
	if rpcErr != nil || asMap(preview)["state"] == "blocked" {
		return preview, rpcErr
	}
	determinism, rpcErr := previewDeterminism(args)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if asMap(determinism)["valid"] != true {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{
			issue("CREATION_RENDER_NONDETERMINISTIC", "shot", "重复渲染的画面不一致", "检查输入与渲染依赖后再试"),
		}}, nil
	}
	return renderStart(args)
}

func prepareCreationBrowserSource(root, template string, entry creationEntry, inputs map[string]any, style *creationStyle) (string, error) {
	dir, err := workspaceFile(root, filepath.Join(metadataDir, "library-renders"))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	source, err := os.MkdirTemp(dir, "shot-render-")
	if err != nil {
		return "", err
	}
	ready := false
	defer func() {
		if !ready {
			_ = os.RemoveAll(source)
		}
	}()
	if err := copyAssetDir(template, source); err != nil {
		return "", err
	}
	if entry.PackID == "region-locator" {
		err = writeRegionLocatorInput(root, source, inputs)
	} else {
		err = writeTerrainRouteInput(root, source, inputs)
	}
	if err != nil {
		return "", err
	}
	if style != nil {
		if err := writeJSON(filepath.Join(source, "creation-style.json"), style.Visual); err != nil {
			return "", err
		}
	}
	npm, err := toolPath("npm")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, npm, "ci", "--offline", "--ignore-scripts", "--no-audit", "--no-fund")
	cmd.Dir = source
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("缺少 Browser-Code 离线依赖：%s", conciseProcessOutput(output, err))
	}
	ready = true
	return source, nil
}

func writeTerrainRouteInput(root, source string, inputs map[string]any) error {
	scene := asMap(inputs["scene"])
	terrain, _ := cloneMap(asMap(inputs["terrain"]))
	if len(scene) == 0 || len(terrain) == 0 {
		return fmt.Errorf("路线和地形配置都需要 JSON 对象")
	}
	image, err := workspaceFile(root, asString(inputs["terrain_image"]))
	if err != nil {
		return err
	}
	extension := strings.ToLower(filepath.Ext(image))
	if extension != ".svg" && extension != ".jpg" && extension != ".png" {
		return fmt.Errorf("地形图需为 SVG、JPG 或 PNG")
	}
	imageName := "terrain" + extension
	terrain["image"] = imageName
	if err := copyShotAsset(image, filepath.Join(source, imageName)); err != nil {
		return err
	}
	for name, payload := range map[string]any{"scene.json": scene, "terrain.json": terrain} {
		if err := writeJSON(filepath.Join(source, name), payload); err != nil {
			return err
		}
	}
	return nil
}
