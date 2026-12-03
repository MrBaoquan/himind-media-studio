package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// canvasV2AuditCapability is a read-only application gate for canvas artifacts.
// It does not claim release approval: missing quality or rights evidence makes
// delivery explicitly unavailable while leaving the draft canvas editable.
func canvasV2AuditCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	document := item.AtelierCanvasV2
	if document == nil {
		return map[string]any{"state": "blocked", "delivery_allowed": false, "issues": []map[string]any{issue("CANVAS_AUDIT_DOCUMENT_MISSING", "document", "创作稿还没有 V2 画布", "先保存一条生产链")}}, nil
	}
	issues := make([]map[string]any, 0)
	lineagePairs := canvasLineagePairs(document)
	if len(lineagePairs) == 0 {
		issues = append(issues, issue("CANVAS_AUDIT_LINEAGE_MISSING", "metadata.lineage", "画布缺少源/结果 Artifact 血缘", "重新运行并保存生产链"))
	}
	for _, pair := range lineagePairs {
		if pair.SourceID == "" || pair.ResultID == "" {
			issues = append(issues, issue("CANVAS_AUDIT_LINEAGE_MISSING", pair.Path, "画布缺少源/结果 Artifact 血缘", "重新运行并保存生产链"))
		} else if pair.SourceID == pair.ResultID {
			issues = append(issues, issue("CANVAS_AUDIT_LINEAGE_SELF_REFERENCE", pair.Path, "源 Artifact 与结果 Artifact 不能相同", "重新登记源图和裁切结果"))
		}
	}
	artifactNodes := 0
	for _, node := range asMapSlice(document["nodes"]) {
		if asString(node["kind"]) != "artifact" {
			continue
		}
		artifactNodes++
		ref := asMap(node["artifact_ref"])
		id := asString(ref["artifact_id"])
		sha := asString(ref["sha256"])
		uri := asString(ref["uri"])
		if id == "" || sha == "" || uri == "" {
			issues = append(issues, issue("CANVAS_AUDIT_ARTIFACT_REF_INCOMPLETE", "node."+asString(node["id"])+".artifact_ref", "Artifact 节点缺少 ID、SHA 或 URI", "重新保存 Artifact 引用"))
			continue
		}
		if !filepath.IsAbs(uri) {
			absolute, fileErr := workspaceFile(root, uri)
			if fileErr != nil {
				issues = append(issues, issue("CANVAS_AUDIT_ARTIFACT_OUTSIDE_WORKSPACE", "node."+asString(node["id"])+".artifact_ref.uri", fileErr.Error(), "把 Artifact 移回工作区并重新登记"))
			} else if info, statErr := os.Stat(absolute); statErr != nil || info.IsDir() {
				issues = append(issues, issue("CANVAS_AUDIT_ARTIFACT_FILE_MISSING", "node."+asString(node["id"])+".artifact_ref.uri", "Artifact 文件不存在", "重新运行生产节点生成 Artifact"))
			}
		}
		meta, found := findCanvasArtifact(root, id)
		if !found {
			issues = append(issues, issue("CANVAS_AUDIT_ARTIFACT_NOT_REGISTERED", "node."+asString(node["id"])+".artifact_ref.artifact_id", "Artifact 没有登记元数据", "通过 artifact.register 或生产 Capability 重新登记"))
			continue
		}
		if !meta.Ready {
			issues = append(issues, issue("CANVAS_AUDIT_ARTIFACT_NOT_READY", "artifact."+id+".ready", "Artifact 尚未就绪", "等待任务完成或重新生成"))
		}
		if meta.QualityStatus == "failed" || meta.QualityStatus == "error" {
			issues = append(issues, issue("CANVAS_AUDIT_QUALITY_FAILED", "artifact."+id+".quality_status", "Artifact 质量检查未通过", "修复质量问题后重新生成"))
		} else if strings.TrimSpace(meta.QualityStatus) == "" {
			issues = append(issues, issue("CANVAS_AUDIT_QUALITY_NOT_CHECKED", "artifact."+id+".quality_status", "Artifact 还没有质量检查记录", "运行质量门禁后再交付"))
		}
	}
	if artifactNodes == 0 {
		issues = append(issues, issue("CANVAS_AUDIT_NO_ARTIFACTS", "nodes", "画布没有 Artifact 节点", "添加生产结果后再审计"))
	}
	issues = append(issues, issue("CANVAS_AUDIT_RIGHTS_UNVERIFIED", "artifact.rights", "画布 Artifact 的来源/许可仍需人工确认", "确认来源清单和公开分发权利后再交付"))
	deliveryAllowed := len(issues) == 0
	return map[string]any{
		"state": "ready", "delivery_allowed": deliveryAllowed, "creative_id": item.ID,
		"creative_revision": item.Revision, "artifact_count": artifactNodes,
		"lineage_pair_count": len(lineagePairs), "issues": issues,
	}, nil
}

type canvasLineagePair struct {
	Path     string
	SourceID string
	ResultID string
}

func canvasLineagePairs(document map[string]any) []canvasLineagePair {
	metadata := asMap(document["metadata"])
	groups := asMapSlice(metadata["production_groups"])
	if len(groups) == 0 {
		lineage := asMap(metadata["lineage"])
		if len(lineage) == 0 {
			return nil
		}
		return []canvasLineagePair{{
			Path: "metadata.lineage", SourceID: asString(lineage["source_artifact_id"]),
			ResultID: asString(lineage["result_artifact_id"]),
		}}
	}
	nodesByID := map[string]map[string]any{}
	for _, node := range asMapSlice(document["nodes"]) {
		nodesByID[asString(node["id"])] = node
	}
	pairs := make([]canvasLineagePair, 0, len(groups))
	for index, group := range groups {
		pair := canvasLineagePair{
			Path:     fmt.Sprintf("metadata.production_groups.%d", index),
			SourceID: asString(group["source_artifact_id"]),
			ResultID: asString(group["result_artifact_id"]),
		}
		for _, nodeID := range asStringSlice(group["node_ids"]) {
			node := nodesByID[nodeID]
			role := asString(asMap(node["metadata"])["role"])
			artifactID := asString(asMap(node["artifact_ref"])["artifact_id"])
			if role == "generated-artifact" && pair.SourceID == "" {
				pair.SourceID = artifactID
			}
			if role == "shot-result" && pair.ResultID == "" {
				pair.ResultID = artifactID
			}
		}
		pairs = append(pairs, pair)
	}
	return pairs
}
func findCanvasArtifact(root, artifactID string) (artifact, bool) {
	entries, err := os.ReadDir(filepath.Join(root, metadataDir, artifactDir))
	if err != nil {
		return artifact{}, false
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var item artifact
		if readJSON(filepath.Join(root, metadataDir, artifactDir, entry.Name()), &item) == nil && item.ID == artifactID {
			return item, true
		}
	}
	return artifact{}, false
}
