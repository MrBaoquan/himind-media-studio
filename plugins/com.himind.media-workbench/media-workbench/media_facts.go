package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const mediaFactGraphSchemaV1 = "himind.media-fact-graph.v1"

// mediaFactGraphCapability is a read-only projection over existing domain
// owners. It deliberately stores no business state: project.json remains the
// project owner, CreativePackage remains the storyboard/take owner,
// timeline.json remains the time owner, and artifacts/production records keep
// file identity and delivery lineage.
func mediaFactGraphCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	graph, rpcErr := buildMediaFactGraph(root, in.ProjectID, in.CreativeID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	return graph, nil
}

func buildMediaFactGraph(root, projectID, creativeID string) (map[string]any, *himindjsonrpc.Error) {
	projectID = strings.TrimSpace(projectID)
	creativeID = strings.TrimSpace(creativeID)
	if projectID == "" && creativeID == "" {
		return nil, himindjsonrpc.InvalidParams("project_id or creative_id is required")
	}
	if projectID == "" {
		item, err := loadCreative(root, creativeID)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		projectID = strings.TrimSpace(asString(item.Links["project_id"]))
		if projectID == "" {
			return nil, himindjsonrpc.InvalidParams("creative has no linked project_id")
		}
	}
	projectItem, err := loadProject(root, projectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if creativeID == "" {
		creativeID = strings.TrimSpace(projectItem.SourceCreativeID)
	}
	if creativeID != "" && projectItem.SourceCreativeID != "" && creativeID != projectItem.SourceCreativeID {
		return nil, himindjsonrpc.InvalidParams("creative_id must match project.source_creative_id")
	}

	var creative *creativePackage
	if creativeID != "" {
		item, loadErr := loadCreative(root, creativeID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		if linked := strings.TrimSpace(asString(item.Links["project_id"])); linked != "" && linked != projectItem.ID {
			return nil, himindjsonrpc.InvalidParams("creative.project_id does not match project")
		}
		creative = &item
	}

	issues := make([]map[string]any, 0)
	timelinePath := timelineStorePath(root, projectItem.ID)
	var timelineDocValue timelineDoc
	timelineFound := false
	if _, statErr := os.Stat(timelinePath); statErr == nil {
		if readErr := readJSON(timelinePath, &timelineDocValue); readErr != nil {
			return nil, himindjsonrpc.InternalError("read timeline: " + readErr.Error())
		}
		timelineFound = true
	} else if !os.IsNotExist(statErr) {
		return nil, himindjsonrpc.InternalError(statErr.Error())
	}

	assets := projectArtifacts(root, projectItem.ID)
	productions := productionRecordsForCreative(root, creativeID)
	shots, takes, qaFacts := mediaFactStoryboardFacts(root, projectID, creative, &issues)
	timelineFact, timelineSource := mediaFactTimeline(root, projectItem, creative, timelinePath, timelineDocValue, timelineFound, &issues)
	deliveryFacts := mediaFactDeliveries(root, assets, productions)
	for _, delivery := range deliveryFacts {
		if strings.TrimSpace(asString(delivery["sha256"])) == "" && len(asStringSlice(delivery["artifact_refs"])) > 0 {
			issues = append(issues, mediaFactIssue("DELIVERY_HASH_MISSING", "warning", "delivery", asString(delivery["id"]), "交付物缺少 SHA-256，无法证明版本未漂移", "重新登记或重渲染交付物"))
		}
		if len(asStringSlice(delivery["artifact_refs"])) == 0 {
			issues = append(issues, mediaFactIssue("DELIVERY_ARTIFACT_MISSING", "warning", "delivery", asString(delivery["id"]), "ProductionRecord 交付物没有对应 artifact 文件事实", "通过 artifact.register 或 render.start 登记产物"))
		}
	}

	if creative != nil && projectItem.SourceCreativeRevision > 0 && projectItem.SourceCreativeRevision != creative.Revision {
		issues = append(issues, mediaFactIssue("PROJECT_CREATIVE_SNAPSHOT_STALE", "warning", "project", projectItem.ID,
			fmt.Sprintf("项目固定引用创作稿 r%d，当前创作稿为 r%d", projectItem.SourceCreativeRevision, creative.Revision),
			"确认旧快照是否为已批准版本；若需采用当前版本，执行既有重建/审批流程"))
	}

	projectFact := map[string]any{
		"id": projectItem.ID, "name": projectItem.Name, "revision": projectItem.Revision,
		"mode": projectMode(projectItem), "renderer": projectItem.Renderer,
		"source_creative_id": projectItem.SourceCreativeID, "source_creative_revision": projectItem.SourceCreativeRevision,
		"source_creative_hash": projectItem.SourceCreativeHash, "updated_at": projectItem.UpdatedAt,
		"owner_ref": relativeWorkspacePath(root, filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json")),
	}
	var creativeFact map[string]any
	if creative != nil {
		creativeFact = map[string]any{
			"id": creative.ID, "revision": creative.Revision, "status": creative.Status, "updated_at": creative.UpdatedAt,
			"timeline_take_fingerprint": asString(asMap(creative.Production)["timeline_take_fingerprint"]), "current_take_fingerprint": creativeTakeFingerprint(*creative),
			"timeline_stale": asMap(creative.Production)["timeline_stale"],
			"owner_ref":      relativeWorkspacePath(root, filepath.Join(creativeRoot(root, creative.ID), "creative.json")),
		}
	}

	assetFacts := make([]map[string]any, 0, len(assets))
	for _, item := range assets {
		assetFacts = append(assetFacts, map[string]any{
			"id": item.ID, "kind": item.Kind, "role": item.Role, "title": item.Title,
			"path": relativeWorkspacePath(root, item.Path), "sha256": item.SHA256, "size": item.Size,
			"ready": item.Ready, "created_at": item.CreatedAt, "renderer": item.Renderer,
			"lineage": item.Lineage, "external_asset_ref": item.ExternalAssetRef, "publications": item.Publications,
			"owner_ref": relativeWorkspacePath(root, item.Path+".json"),
		})
	}
	if creative != nil {
		for index, asset := range asMapSlice(asMap(creative.Assets)["items"]) {
			assetFacts = append(assetFacts, map[string]any{
				"id": asString(asset["id"]), "kind": asString(asset["kind"]), "role": "definition",
				"title": asString(asset["title"]), "path": asString(asset["path"]), "sha256": asString(asset["sha256"]),
				"source_manifest_ref": asString(asset["source_manifest_ref"]), "owner_ref": fmt.Sprintf("%s#/assets/items/%d", relativeWorkspacePath(root, filepath.Join(creativeRoot(root, creative.ID), "creative.json")), index),
			})
		}
	}
	for _, item := range assets {
		if item.Role == "" && strings.HasPrefix(strings.ToLower(item.Kind), "video") {
			issues = append(issues, mediaFactIssue("ARTIFACT_ROLE_MISSING", "warning", "delivery", item.ID, "视频产物缺少 source/delivery 角色，无法可靠归入交付事实", "通过 artifact.register 重新登记角色，或在新渲染中写入 lineage"))
		}
	}
	sort.SliceStable(assetFacts, func(i, j int) bool { return asString(assetFacts[i]["id"]) < asString(assetFacts[j]["id"]) })

	status := "ready"
	for _, issue := range issues {
		if asString(issue["severity"]) == "error" {
			status = "blocked"
			break
		}
		if asString(issue["severity"]) == "warning" {
			status = "attention"
		}
	}
	counts := map[string]any{
		"assets": len(assetFacts), "shots": len(shots), "takes": len(takes), "qa": len(qaFacts),
		"timeline_clips": timelineSource["clip_count"], "timeline_media": timelineSource["media_count"],
		"deliveries": len(deliveryFacts), "productions": len(productions),
	}
	return map[string]any{
		"schema": mediaFactGraphSchemaV1, "state": status, "read_only": true,
		"project_id": projectItem.ID, "creative_id": creativeID,
		"canonical_owners": mediaFactCanonicalOwners(),
		"project":          projectFact, "creative": creativeFact,
		"assets": assetFacts, "shots": shots, "takes": takes, "timeline": timelineFact, "qa": qaFacts, "deliveries": deliveryFacts,
		"mode_lenses": mediaFactModeLenses(creative, projectItem, timelineFound, len(shots), len(takes), len(assetFacts)),
		"counts":      counts, "issues": issues,
	}, nil
}

func mediaFactCanonicalOwners() map[string]any {
	return map[string]any{
		"media_project": map[string]any{"owner": "project.json", "rule": "project identity/mode/renderer/revision"},
		"asset":         map[string]any{"owner": "CreativePackage.assets + project artifact sidecars", "rule": "definitions and production file identities remain in place"},
		"shot":          map[string]any{"owner": "CreativePackage.storyboard.shots", "rule": "stable shot id and order"},
		"take":          map[string]any{"owner": "CreativePackage.storyboard.shots[].takes + selected_take_id", "rule": "append-only take list; one selected pointer"},
		"timeline":      map[string]any{"owner": "projects/<project_id>/timeline.json", "rule": "revision, tracks, timebase and source refs"},
		"qa":            map[string]any{"owner": "take.qa + ProductionRecord.qa_reports", "rule": "checks stay bound to checked hash/revision"},
		"delivery":      map[string]any{"owner": "artifact sidecars + ProductionRecord.deliverables", "rule": "deduplicated by SHA-256; production record is lineage snapshot"},
	}
}

func mediaFactStoryboardFacts(root, projectID string, creative *creativePackage, issues *[]map[string]any) ([]map[string]any, []map[string]any, []map[string]any) {
	shots := make([]map[string]any, 0)
	takes := make([]map[string]any, 0)
	qaFacts := make([]map[string]any, 0)
	if creative == nil {
		return shots, takes, qaFacts
	}
	shotSeen := map[string]bool{}
	takeSeen := map[string]bool{}
	for shotIndex, shot := range asMapSlice(asMap(creative.Storyboard)["shots"]) {
		shotID := strings.TrimSpace(asString(shot["id"]))
		selectedTakeID := strings.TrimSpace(asString(shot["selected_take_id"]))
		if shotID == "" {
			*issues = append(*issues, mediaFactIssue("SHOT_ID_MISSING", "error", "shot", "", "镜头缺少稳定 ID", "补充 shot.id"))
		} else if shotSeen[shotID] {
			*issues = append(*issues, mediaFactIssue("SHOT_ID_DUPLICATE", "error", "shot", shotID, "同一 CreativePackage 中存在重复镜头 ID", "修正重复 ID"))
		}
		shotSeen[shotID] = true
		shotTakes := asMapSlice(shot["takes"])
		selectedExists := false
		for takeIndex, take := range shotTakes {
			takeID := strings.TrimSpace(asString(take["id"]))
			if takeID == "" {
				*issues = append(*issues, mediaFactIssue("TAKE_ID_MISSING", "error", "take", shotID, "Take 缺少稳定 ID", "补充 take.id"))
			} else if takeSeen[takeID] {
				*issues = append(*issues, mediaFactIssue("TAKE_ID_DUPLICATE", "error", "take", takeID, "同一 CreativePackage 中存在重复 Take ID", "修正重复 ID"))
			}
			takeSeen[takeID] = true
			if takeID != "" && takeID == selectedTakeID {
				selectedExists = true
			}
			qa := asMap(take["qa"])
			qaStatus := strings.TrimSpace(asString(take["qa_status"]))
			if len(qa) > 0 || qaStatus != "" {
				qaFacts = append(qaFacts, map[string]any{
					"id": firstNonEmpty(asString(qa["id"]), takeID+":qa"), "scope": "take", "shot_id": shotID, "take_id": takeID,
					"status": firstNonEmpty(qaStatus, asString(qa["status"])), "passed": qa["passed"], "media_sha256": asString(qa["media_sha256"]),
					"owner_ref": fmt.Sprintf("%s#/storyboard/shots/%d/takes/%d/qa", relativeWorkspacePath(root, filepath.Join(creativeRoot(root, creative.ID), "creative.json")), shotIndex, takeIndex),
				})
			}
			takes = append(takes, map[string]any{
				"id": takeID, "shot_id": shotID, "status": asString(take["status"]), "kind": asString(take["kind"]),
				"path":   firstNonEmpty(asString(take["path"]), asString(asMap(take["generation_manifest"])["path"])),
				"sha256": asString(take["sha256"]), "qa_status": qaStatus,
				"owner_ref": fmt.Sprintf("%s#/storyboard/shots/%d/takes/%d", relativeWorkspacePath(root, filepath.Join(creativeRoot(root, creative.ID), "creative.json")), shotIndex, takeIndex),
			})
		}
		if selectedTakeID != "" && !selectedExists {
			*issues = append(*issues, mediaFactIssue("SELECTED_TAKE_MISSING", "error", "shot", shotID, "selected_take_id 指向不存在的 Take", "重新选择有效 Take"))
		}
		if selectedTakeID != "" && !takeHasPassedQA(shot, selectedTakeID) {
			*issues = append(*issues, mediaFactIssue("SELECTED_TAKE_QA_MISSING", "warning", "shot", shotID, "已采用 Take 尚无通过的检查记录", "对当前采用 Take 执行检查"))
		}
		shots = append(shots, map[string]any{
			"id": shotID, "scene_id": asString(shot["scene_id"]), "status": asString(shot["status"]),
			"selected_take_id": selectedTakeID, "take_count": len(shotTakes), "qa_status": asString(shot["qa_status"]),
			"owner_ref": fmt.Sprintf("%s#/storyboard/shots/%d", relativeWorkspacePath(root, filepath.Join(creativeRoot(root, creative.ID), "creative.json")), shotIndex),
		})
	}
	return shots, takes, qaFacts
}

func takeHasPassedQA(shot map[string]any, takeID string) bool {
	for _, take := range asMapSlice(shot["takes"]) {
		if strings.TrimSpace(asString(take["id"])) != takeID {
			continue
		}
		return strings.TrimSpace(asString(take["qa_status"])) == "passed"
	}
	return false
}

func mediaFactTimeline(root string, projectItem project, creative *creativePackage, path string, doc timelineDoc, found bool, issues *[]map[string]any) (map[string]any, map[string]any) {
	source := map[string]any{"clip_count": 0, "media_count": 0, "source_shot_ids": []any{}, "source_take_ids": []any{}, "source_artifact_ids": []any{}}
	if !found {
		return map[string]any{"state": "missing", "id": "timeline-" + projectItem.ID, "owner_ref": relativeWorkspacePath(root, path)}, source
	}
	clipCount, sourceCreativeIDs, sourceShotIDs, sourceTakeIDs, sourceArtifactIDs := 0, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, track := range doc.Tracks {
		for _, clip := range track.Clips {
			clipCount++
			if id := strings.TrimSpace(clip.SourceCreativeID); id != "" {
				sourceCreativeIDs[id] = true
				if creative != nil && id != creative.ID {
					*issues = append(*issues, mediaFactIssue("TIMELINE_FOREIGN_CREATIVE_SOURCE", "warning", "timeline", clip.ID, "时间线片段引用另一个创作稿来源: "+id, "保留显式混合来源，或重新绑定到当前项目创作稿"))
				}
			}
			if id := strings.TrimSpace(clip.SourceShotID); id != "" {
				sourceShotIDs[id] = true
			}
			if id := strings.TrimSpace(clip.SourceTakeID); id != "" {
				sourceTakeIDs[id] = true
			}
			if id := strings.TrimSpace(clip.SourceArtifactID); id != "" {
				sourceArtifactIDs[id] = true
			}
		}
	}
	if creative != nil {
		storyShots := map[string]map[string]any{}
		for _, shot := range asMapSlice(asMap(creative.Storyboard)["shots"]) {
			storyShots[asString(shot["id"])] = shot
		}
		for id := range sourceShotIDs {
			shot, ok := storyShots[id]
			if !ok {
				*issues = append(*issues, mediaFactIssue("TIMELINE_SOURCE_SHOT_MISSING", "warning", "timeline", id, "时间线引用的镜头不再存在", "保留为外部来源或重新绑定时间线"))
				continue
			}
			expected := strings.TrimSpace(asString(shot["selected_take_id"]))
			for takeID := range sourceTakeIDs {
				if takeID == expected {
					continue
				}
				foundTake := false
				for _, take := range asMapSlice(shot["takes"]) {
					if strings.TrimSpace(asString(take["id"])) == takeID {
						foundTake = true
						break
					}
				}
				if foundTake {
					*issues = append(*issues, mediaFactIssue("TIMELINE_USES_NONCURRENT_TAKE", "warning", "timeline", takeID, "时间线引用的 Take 不是镜头当前采用版本", "确认这是锁定版本，或由既有 timeline.from-creative 更新"))
				}
			}
		}
		stored := strings.TrimSpace(asString(asMap(creative.Production)["timeline_take_fingerprint"]))
		current := creativeTakeFingerprint(*creative)
		if stored != "" && stored != current {
			*issues = append(*issues, mediaFactIssue("TIMELINE_TAKE_FINGERPRINT_STALE", "warning", "timeline", projectItem.ID, "镜头当前采用 Take 已变化，时间线未同步", "使用既有时间线更新流程重新装配"))
		}
	}
	hash, hashErr := fileSHA256(path)
	if hashErr != nil {
		*issues = append(*issues, mediaFactIssue("TIMELINE_HASH_UNAVAILABLE", "error", "timeline", projectItem.ID, "无法读取时间线文件哈希", "检查 timeline.json 可读性"))
	}
	source["clip_count"] = clipCount
	source["media_count"] = len(doc.Media)
	source["source_creative_ids"] = sortedStringMapKeys(sourceCreativeIDs)
	source["source_shot_ids"] = sortedStringMapKeys(sourceShotIDs)
	source["source_take_ids"] = sortedStringMapKeys(sourceTakeIDs)
	source["source_artifact_ids"] = sortedStringMapKeys(sourceArtifactIDs)
	return map[string]any{
		"state": "ready", "id": "timeline-" + projectItem.ID, "revision": doc.Revision, "sha256": hash,
		"duration_frames": doc.DurationFrames, "timebase": doc.Timebase, "canvas": doc.Canvas,
		"track_count": len(doc.Tracks), "clip_count": clipCount, "media_count": len(doc.Media),
		"source_creative_ids": source["source_creative_ids"], "source_shot_ids": source["source_shot_ids"],
		"source_take_ids": source["source_take_ids"], "source_artifact_ids": source["source_artifact_ids"],
		"owner_ref": relativeWorkspacePath(root, path),
	}, source
}

func mediaFactDeliveries(root string, assets []artifact, productions []map[string]any) []map[string]any {
	bySHA := map[string]map[string]any{}
	upsert := func(sha, kind, path, artifactRef, productionRef, publicationRef, status string) {
		key := strings.ToLower(strings.TrimSpace(sha))
		if key == "" {
			key = "path:" + filepath.ToSlash(strings.TrimSpace(path))
		}
		item := bySHA[key]
		if item == nil {
			item = map[string]any{"id": "delivery-" + shortMediaFactID(key), "sha256": sha, "kind": kind, "paths": []any{}, "artifact_refs": []any{}, "production_refs": []any{}, "publication_refs": []any{}, "status": status}
			bySHA[key] = item
		}
		if path != "" {
			item["paths"] = append(asAnySlice(item["paths"]), filepath.ToSlash(path))
		}
		if artifactRef != "" {
			item["artifact_refs"] = append(asAnySlice(item["artifact_refs"]), artifactRef)
		}
		if productionRef != "" {
			item["production_refs"] = append(asAnySlice(item["production_refs"]), productionRef)
		}
		if publicationRef != "" {
			item["publication_refs"] = append(asAnySlice(item["publication_refs"]), publicationRef)
		}
		if status != "" {
			item["status"] = status
		}
	}
	for _, item := range assets {
		if item.Role != "delivery" && len(item.Publications) == 0 {
			continue
		}
		artifactRef := relativeWorkspacePath(root, item.Path+".json")
		upsert(item.SHA256, item.Kind, relativeWorkspacePath(root, item.Path), artifactRef, "", "", "ready")
		for index, publication := range item.Publications {
			upsert(item.SHA256, item.Kind, publication.PublishedPath, artifactRef, "", fmt.Sprintf("%s#/publications/%d", artifactRef, index), publication.State)
		}
	}
	for _, record := range productions {
		recordID := asString(record["id"])
		status := asString(record["status"])
		for index, deliverable := range asMapSlice(record["deliverables"]) {
			upsert(asString(deliverable["sha256"]), asString(deliverable["kind"]), asString(deliverable["path"]), "", fmt.Sprintf("productions/%s/production.json#/deliverables/%d", recordID, index), "", status)
		}
	}
	items := make([]map[string]any, 0, len(bySHA))
	for _, item := range bySHA {
		item["paths"] = uniqueStrings(asStringSlice(item["paths"]))
		item["artifact_refs"] = uniqueStrings(asStringSlice(item["artifact_refs"]))
		item["production_refs"] = uniqueStrings(asStringSlice(item["production_refs"]))
		item["publication_refs"] = uniqueStrings(asStringSlice(item["publication_refs"]))
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool { return asString(items[i]["id"]) < asString(items[j]["id"]) })
	return items
}

func productionRecordsForCreative(root, creativeID string) []map[string]any {
	creativeID = strings.TrimSpace(creativeID)
	if creativeID == "" {
		return []map[string]any{}
	}
	entries, err := os.ReadDir(filepath.Join(root, metadataDir, "productions"))
	if err != nil {
		return []map[string]any{}
	}
	items := make([]map[string]any, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		var record map[string]any
		if readJSON(filepath.Join(root, metadataDir, "productions", entry.Name(), "production.json"), &record) != nil {
			continue
		}
		recordCreative := firstNonEmpty(asString(asMap(record["creative"])["creative_id"]), asString(asMap(record["lineage"])["source_creative_id"]))
		if recordCreative == creativeID {
			items = append(items, record)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return asString(items[i]["id"]) < asString(items[j]["id"]) })
	return items
}

func mediaFactModeLenses(creative *creativePackage, item project, timelineFound bool, shotCount, takeCount, assetCount int) []map[string]any {
	creativePath := ""
	if creative != nil {
		creativePath = asString(asMap(creative.Brief)["creative_path"])
	}
	codeAvailable := projectMode(item) == "code" || strings.Contains(strings.ToLower(item.Renderer), "code")
	return []map[string]any{
		{"id": "short_drama", "label": "短剧工作区", "available": creative != nil, "shared_objects": []string{"project", "assets", "shots", "takes", "timeline"}, "counts": map[string]any{"shots": shotCount, "takes": takeCount, "assets": assetCount, "creative_path": creativePath}},
		{"id": "source_cut", "label": "剪辑工作区", "available": timelineFound, "shared_objects": []string{"project", "assets", "timeline", "qa", "deliveries"}, "counts": map[string]any{"assets": assetCount}},
		{"id": "code_animation", "label": "代码动画工作区", "available": codeAvailable, "shared_objects": []string{"project", "assets", "shots", "takes", "timeline", "qa", "deliveries"}, "counts": map[string]any{"project_mode": projectMode(item), "renderer": item.Renderer}},
	}
}

func mediaFactIssue(code, severity, scope, objectID, message, remediation string) map[string]any {
	return map[string]any{"code": code, "severity": severity, "scope": scope, "object_id": objectID, "message": message, "remediation": remediation}
}

func sortedStringMapKeys(values map[string]bool) []any {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]any, len(keys))
	for index, key := range keys {
		out[index] = key
	}
	return out
}

func shortMediaFactID(value string) string {
	value = strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(value)
	if len(value) > 16 {
		return value[:16]
	}
	if value == "" {
		return "unknown"
	}
	return value
}
