package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const atelierCanvasSchemaVersion = "himind.video.atelier-canvas.v1"

func normalizeAtelierCanvas(item *creativePackage) {
	if item.AtelierCanvas == nil {
		item.AtelierCanvas = map[string]any{}
	}
	canvas := item.AtelierCanvas
	if strings.TrimSpace(asString(canvas["schema"])) == "" {
		canvas["schema"] = atelierCanvasSchemaVersion
	}
	if len(asMap(canvas["viewport"])) == 0 {
		canvas["viewport"] = map[string]any{"x": 0, "y": 0, "zoom": 1}
	}
	if canvas["nodes"] == nil {
		canvas["nodes"] = []any{}
	}
	if canvas["edges"] == nil {
		canvas["edges"] = []any{}
	}
	projectAtelierDomainNodes(item)
}

func atelierNodeID(refType, refID string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, refID)
	return "node-" + refType + "-" + clean
}

func atelierNodeKey(refType, refID string) string {
	return refType + ":" + refID
}

func projectAtelierDomainNodes(item *creativePackage) {
	canvas := item.AtelierCanvas
	nodes := asMapSlice(canvas["nodes"])
	edges := asMapSlice(canvas["edges"])
	existing := map[string]bool{}
	nodeIDs := map[string]bool{}
	nodeIDsByRef := map[string]string{}
	nextY := map[string]float64{"asset_anchor": 140, "scene": 140, "shot": 140, "candidate": 140, "script_beat": 140, "research_source": 140, "research_claim": 140, "source_manifest": 140}
	for _, node := range nodes {
		key := atelierNodeKey(asString(node["ref_type"]), asString(node["ref_id"]))
		existing[key] = true
		nodeIDsByRef[key] = asString(node["id"])
		nodeIDs[asString(node["id"])] = true
		if y := numberFloat(node["y"]); y+220 > nextY[asString(node["ref_type"])] {
			nextY[asString(node["ref_type"])] = y + 220
		}
	}
	addNode := func(refType, refID string) string {
		if strings.TrimSpace(refID) == "" {
			return ""
		}
		key := atelierNodeKey(refType, refID)
		if existing[key] {
			return nodeIDsByRef[key]
		}
		id := atelierNodeID(refType, refID)
		for forIndex := 2; nodeIDs[id]; forIndex++ {
			id = fmt.Sprintf("%s-%d", atelierNodeID(refType, refID), forIndex)
		}
		x := map[string]float64{"asset_anchor": 80, "scene": 430, "shot": 780, "candidate": 1130, "script_beat": 1480, "research_source": 1830, "research_claim": 2180, "source_manifest": 2530}[refType]
		nodes = append(nodes, map[string]any{
			"id": id, "ref_type": refType, "ref_id": refID,
			"x": x, "y": nextY[refType], "width": 280, "height": 170,
			"collapsed": false, "pinned": false,
		})
		nextY[refType] += 220
		existing[key] = true
		nodeIDs[id] = true
		nodeIDsByRef[key] = id
		return id
	}
	for _, anchor := range asMapSlice(asMap(item.AssetAnchors)["items"]) {
		addNode("asset_anchor", asString(anchor["id"]))
	}
	for _, scene := range asMapSlice(asMap(item.Scenes)["items"]) {
		addNode("scene", asString(scene["id"]))
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	for _, shot := range shots {
		addNode("shot", asString(shot["id"]))
	}
	for _, beat := range asMapSlice(asMap(item.Script)["beats"]) {
		addNode("script_beat", asString(beat["id"]))
	}
	research := asMap(item.Research)
	for _, source := range asMapSlice(research["sources"]) {
		addNode("research_source", asString(source["id"]))
	}
	for _, claim := range asMapSlice(research["claims"]) {
		addNode("research_claim", asString(claim["id"]))
	}
	for _, sourceRef := range atelierSourceManifestRefs(*item) {
		addNode("source_manifest", sourceRef)
	}
	// These relationships are projections of script, shot, and research references.
	// Rebuild them so editing the source objects cannot leave stale story edges.
	projectedEdges := make([]map[string]any, 0, len(edges))
	for _, edge := range edges {
		relation := asString(edge["relation"])
		if relation == "story_order" || relation == "depicts" || relation == "supports" || relation == "informs" {
			continue
		}
		projectedEdges = append(projectedEdges, edge)
	}
	edges = projectedEdges
	edgeSeen := map[string]bool{}
	for _, edge := range edges {
		edgeSeen[asString(edge["id"])] = true
	}
	addEdge := func(sourceID, targetID, relation string) {
		if sourceID == "" || targetID == "" || sourceID == targetID {
			return
		}
		id := "edge-" + sourceID + "-" + targetID + "-" + relation
		if edgeSeen[id] {
			return
		}
		edges = append(edges, map[string]any{"id": id, "source_node_id": sourceID, "target_node_id": targetID, "relation": relation})
		edgeSeen[id] = true
	}
	previousBeatNodeID := ""
	for _, beat := range asMapSlice(asMap(item.Script)["beats"]) {
		beatID := asString(beat["id"])
		beatNodeID := nodeIDsByRef[atelierNodeKey("script_beat", beatID)]
		if beatID == "" || beatNodeID == "" {
			previousBeatNodeID = ""
			continue
		}
		if previousBeatNodeID != "" {
			addEdge(previousBeatNodeID, beatNodeID, "story_order")
		}
		previousBeatNodeID = beatNodeID
	}
	for _, shot := range shots {
		shotNodeID := nodeIDsByRef[atelierNodeKey("shot", asString(shot["id"]))]
		if sceneID := asString(shot["scene_id"]); sceneID != "" {
			addEdge(nodeIDsByRef[atelierNodeKey("scene", sceneID)], shotNodeID, "contains")
		}
		for _, anchorID := range asStringSlice(shot["anchor_ids"]) {
			addEdge(nodeIDsByRef[atelierNodeKey("asset_anchor", anchorID)], shotNodeID, "reference")
		}
		if beatID := strings.TrimSpace(asString(shot["beat_id"])); beatID != "" {
			addEdge(nodeIDsByRef[atelierNodeKey("script_beat", beatID)], shotNodeID, "depicts")
		}
	}
	for _, claim := range asMapSlice(research["claims"]) {
		claimNodeID := nodeIDsByRef[atelierNodeKey("research_claim", asString(claim["id"]))]
		for _, sourceID := range asStringSlice(claim["evidence_refs"]) {
			sourceNodeID := nodeIDsByRef[atelierNodeKey("research_source", sourceID)]
			addEdge(sourceNodeID, claimNodeID, "supports")
		}
	}
	for _, beat := range asMapSlice(asMap(item.Script)["beats"]) {
		beatNodeID := nodeIDsByRef[atelierNodeKey("script_beat", asString(beat["id"]))]
		for _, claimID := range asStringSlice(beat["claim_refs"]) {
			claimNodeID := nodeIDsByRef[atelierNodeKey("research_claim", claimID)]
			addEdge(claimNodeID, beatNodeID, "informs")
		}
	}
	canvas["nodes"] = nodes
	canvas["edges"] = edges
}

func projectAtelierSourceEdges(root string, item *creativePackage) {
	if strings.TrimSpace(root) == "" || item == nil || item.AtelierCanvas == nil {
		return
	}
	canvas := item.AtelierCanvas
	nodes := asMapSlice(canvas["nodes"])
	edges := asMapSlice(canvas["edges"])
	nodeIDsByRef := map[string]string{}
	for _, node := range nodes {
		nodeIDsByRef[atelierNodeKey(asString(node["ref_type"]), asString(node["ref_id"]))] = asString(node["id"])
	}

	projectedEdges := make([]map[string]any, 0, len(edges))
	for _, edge := range edges {
		if asString(edge["relation"]) == "source_for" {
			continue
		}
		projectedEdges = append(projectedEdges, edge)
	}
	edges = projectedEdges
	edgeSeen := map[string]bool{}
	for _, edge := range edges {
		edgeSeen[asString(edge["id"])] = true
	}
	addEdge := func(sourceID, targetID string) {
		if sourceID == "" || targetID == "" || sourceID == targetID {
			return
		}
		id := "edge-" + sourceID + "-" + targetID + "-source_for"
		if edgeSeen[id] {
			return
		}
		edges = append(edges, map[string]any{"id": id, "source_node_id": sourceID, "target_node_id": targetID, "relation": "source_for"})
		edgeSeen[id] = true
	}

	assetsByID := map[string]map[string]any{}
	for _, asset := range asMapSlice(asMap(item.Assets)["items"]) {
		if id := strings.TrimSpace(asString(asset["id"])); id != "" {
			assetsByID[id] = asset
		}
	}
	for _, anchor := range asMapSlice(asMap(item.AssetAnchors)["items"]) {
		anchorNodeID := nodeIDsByRef[atelierNodeKey("asset_anchor", asString(anchor["id"]))]
		if anchorNodeID == "" {
			continue
		}
		sourceRefs := map[string]bool{}
		if ref := strings.TrimSpace(asString(anchor["source_manifest_ref"])); ref != "" {
			sourceRefs[ref] = true
		}
		for _, assetID := range asStringSlice(anchor["canonical_asset_ids"]) {
			if ref := strings.TrimSpace(asString(assetsByID[assetID]["source_manifest_ref"])); ref != "" {
				sourceRefs[ref] = true
			}
		}
		refs := make([]string, 0, len(sourceRefs))
		for ref := range sourceRefs {
			refs = append(refs, ref)
		}
		sort.Strings(refs)
		for _, ref := range refs {
			addEdge(nodeIDsByRef[atelierNodeKey("source_manifest", ref)], anchorNodeID)
		}
	}

	for _, ref := range atelierSourceManifestRefs(*item) {
		doc, err := loadAtelierSourceManifest(root, ref)
		if err != nil {
			continue
		}
		sourceNodeID := nodeIDsByRef[atelierNodeKey("source_manifest", ref)]
		for _, shotID := range asStringSlice(asMap(doc["usage"])["shot_ids"]) {
			addEdge(sourceNodeID, nodeIDsByRef[atelierNodeKey("shot", strings.TrimSpace(shotID))])
		}
	}
	canvas["edges"] = edges
}

func projectAtelierCandidates(root string, item *creativePackage) {
	projectID := asString(item.Links["project_id"])
	if projectID == "" {
		return
	}
	entries, err := os.ReadDir(filepath.Join(root, metadataDir, "candidates"))
	if err != nil {
		return
	}
	nodes := asMapSlice(item.AtelierCanvas["nodes"])
	existing := map[string]bool{}
	nextY := 140.0
	for _, node := range nodes {
		existing[atelierNodeKey(asString(node["ref_type"]), asString(node["ref_id"]))] = true
		if asString(node["ref_type"]) == "candidate" && numberFloat(node["y"])+220 > nextY {
			nextY = numberFloat(node["y"]) + 220
		}
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		var candidate candidate
		if readJSON(filepath.Join(root, metadataDir, "candidates", entry.Name()), &candidate) != nil || candidate.ProjectID != projectID {
			continue
		}
		key := atelierNodeKey("candidate", candidate.ID)
		if existing[key] {
			continue
		}
		nodes = append(nodes, map[string]any{"id": atelierNodeID("candidate", candidate.ID), "ref_type": "candidate", "ref_id": candidate.ID, "x": 1130, "y": nextY, "width": 280, "height": 170, "collapsed": false, "pinned": false})
		nextY += 220
		existing[key] = true
	}
	item.AtelierCanvas["nodes"] = nodes
}

func atelierObjects(root string, item creativePackage) map[string]any {
	objects := map[string]any{}
	put := func(refType, id string, value map[string]any) {
		value["ref_type"] = refType
		value["ref_id"] = id
		objects[atelierNodeKey(refType, id)] = value
	}
	for _, anchor := range asMapSlice(asMap(item.AssetAnchors)["items"]) {
		id := asString(anchor["id"])
		media := atelierAnchorMedia(anchor, asMapSlice(asMap(item.Assets)["items"]))
		put("asset_anchor", id, map[string]any{"label": asString(anchor["name"]), "subtitle": atelierAnchorTypeLabel(asString(anchor["anchor_type"])) + " · " + atelierStatusLabel(asString(anchor["status"])), "media": media})
	}
	for _, character := range asMapSlice(asMap(item.Characters)["items"]) {
		id := strings.TrimSpace(asString(character["id"]))
		if id == "" || id == "character" {
			continue
		}
		media := atelierCharacterMedia(character)
		revision := atelierCharacterRevision(character)
		coverage := asMap(character["coverage"])
		subtitle := strings.Join([]string{
			firstNonEmpty(asString(character["role"]), "角色"),
			"v" + fmt.Sprintf("%d", revision),
			fmt.Sprintf("%d%% 标准视图", asInt(coverage["percent"])),
		}, " · ")
		put("character", id, map[string]any{
			"label": firstNonEmpty(asString(character["name"]), id), "subtitle": subtitle,
			"media": media, "library_character_id": firstNonEmpty(asString(character["library_character_id"]), id),
			"revision": revision, "coverage": coverage,
			"views": asMapSlice(character["views"]), "license": asMap(character["license"]),
			"voice_profile": asMap(character["voice_profile"]), "identity_lock": asMap(character["identity_lock"]),
		})
	}
	for _, scene := range asMapSlice(asMap(item.Scenes)["items"]) {
		id := asString(scene["id"])
		put("scene", id, map[string]any{"label": asString(scene["location"]), "subtitle": asString(scene["time_of_day"]) + " · " + asString(scene["mood"])})
	}
	for _, shot := range asMapSlice(asMap(item.Storyboard)["shots"]) {
		id := asString(shot["id"])
		media := atelierShotMedia(shot)
		status := firstNonEmpty(asString(asMap(media)["status_label"]), atelierStatusLabel(asString(shot["status"])), "待生成")
		put("shot", id, map[string]any{"label": firstNonEmpty(asString(shot["title"]), asString(shot["visual"]), asString(shot["shot"])), "subtitle": fmt.Sprintf("%.1fs · %s", numberFloat(shot["duration_seconds"]), status), "media": media})
	}
	for index, beat := range asMapSlice(asMap(item.Script)["beats"]) {
		beatID := asString(beat["id"])
		if beatID == "" {
			continue
		}
		label := firstNonEmpty(asString(beat["purpose"]), fmt.Sprintf("第%d拍", index+1))
		content := firstNonEmpty(asString(beat["narration"]), asString(beat["on_screen_text"]), asString(beat["visual_intent"]))
		subtitle := fmt.Sprintf("第%d拍 · %.1fs", index+1, numberFloat(beat["duration_seconds"]))
		if content != "" {
			subtitle += " · " + content
		}
		claimRefs := asStringSlice(beat["claim_refs"])
		if len(claimRefs) > 0 {
			subtitle += fmt.Sprintf(" · %d 项事实依据", len(claimRefs))
		}
		put("script_beat", beatID, map[string]any{
			"label": label, "subtitle": subtitle,
			"narration": asString(beat["narration"]), "on_screen_text": asString(beat["on_screen_text"]),
			"visual_intent": asString(beat["visual_intent"]), "claim_refs": claimRefs,
		})
	}
	for _, source := range asMapSlice(asMap(item.Research)["sources"]) {
		id := asString(source["id"])
		if id == "" {
			continue
		}
		label := firstNonEmpty(asString(source["title"]), id)
		subtitle := strings.TrimSpace(asString(source["publisher"]))
		if publishedAt := strings.TrimSpace(asString(source["published_at"])); publishedAt != "" {
			if subtitle != "" {
				subtitle += " · "
			}
			subtitle += publishedAt
		}
		put("research_source", id, map[string]any{
			"label": label, "subtitle": firstNonEmpty(subtitle, "资料来源"),
			"source_url": asString(source["url"]),
		})
	}
	for _, claim := range asMapSlice(asMap(item.Research)["claims"]) {
		id := asString(claim["id"])
		if id == "" {
			continue
		}
		evidenceCount := len(asStringSlice(claim["evidence_refs"]))
		confidence := strings.TrimSpace(asString(claim["confidence"]))
		status := firstNonEmpty(strings.TrimSpace(asString(claim["status"])), "待核验")
		detail := strings.TrimSpace(asString(claim["text"]))
		put("research_claim", id, map[string]any{
			"label":    firstNonEmpty(detail, id),
			"subtitle": fmt.Sprintf("%d 条依据 · 置信度 %s · %s", evidenceCount, firstNonEmpty(confidence, "未标注"), status),
			"detail":   detail, "status": status, "confidence": confidence,
			"evidence_refs": asStringSlice(claim["evidence_refs"]),
		})
	}
	for _, sourceRef := range atelierSourceManifestRefs(item) {
		source := atelierSourceManifestProjection(root, sourceRef)
		if manifest, err := loadAtelierSourceManifest(root, sourceRef); err == nil {
			source["reference"] = asMap(manifest["reference"])
		}
		transfer, profile, audit := atelierSourceStyleTransferProjection(root, source)
		source["style_transfer"] = transfer
		put("source_manifest", sourceRef, source)
		if profileID := strings.TrimSpace(asString(transfer["style_profile_id"])); profileID != "" {
			put("style_profile", profileID, profile)
		}
		if auditID := strings.TrimSpace(asString(transfer["originality_report_id"])); auditID != "" {
			put("style_audit", auditID, audit)
		}
	}
	for _, node := range asMapSlice(item.AtelierCanvas["nodes"]) {
		refType := asString(node["ref_type"])
		if refType != "note" && refType != "frame" {
			continue
		}
		meta := asMap(node["metadata"])
		label := firstNonEmpty(asString(meta["title"]), "画布备注")
		if refType == "frame" {
			label = firstNonEmpty(asString(meta["title"]), "画框")
		}
		put(refType, asString(node["ref_id"]), map[string]any{"label": label, "subtitle": asString(meta["text"])})
	}
	if projectID := asString(item.Links["project_id"]); projectID != "" {
		entries, _ := os.ReadDir(filepath.Join(root, metadataDir, "candidates"))
		for _, entry := range entries {
			var candidate candidate
			if entry.IsDir() || readJSON(filepath.Join(root, metadataDir, "candidates", entry.Name()), &candidate) != nil || candidate.ProjectID != projectID {
				continue
			}
			state := firstNonEmpty(candidate.PromotionState, candidate.Status, "proposed")
			put("candidate", candidate.ID, map[string]any{"label": atelierCandidateTypeLabel(candidate.CandidateType), "subtitle": atelierStatusLabel(state), "media": atelierCandidateMedia(candidate)})
		}
	}
	return objects
}

func atelierShotMedia(shot map[string]any) map[string]any {
	takes := asMapSlice(shot["takes"])
	selectedID := strings.TrimSpace(asString(shot["selected_take_id"]))
	selectedIndex := -1
	for index, take := range takes {
		if selectedID != "" && asString(take["id"]) == selectedID {
			selectedIndex = index
			break
		}
		if selectedID == "" && asString(take["status"]) == "selected" {
			selectedIndex = index
		}
	}
	if selectedIndex < 0 {
		manifest := asMap(shot["generation_manifest"])
		path := firstNonEmpty(asString(manifest["preview_path"]), asString(manifest["thumbnail_path"]))
		if path == "" {
			path = asString(manifest["path"])
		}
		if path == "" {
			// Asset references are append-only. Prefer the newest compatible
			// image/video instead of the first historical reference, otherwise
			// a later generated image can be hidden behind an older mock.
			refs := asStringSlice(shot["asset_refs"])
			for index := len(refs) - 1; index >= 0; index-- {
				ref := refs[index]
				if isShotImagePath(ref) || isShotVideoPath(ref) {
					path = ref
					break
				}
			}
		}
		return atelierTakeMedia(nil, manifest, path, 0, len(takes), shot)
	}
	return atelierTakeMedia(takes[selectedIndex], asMap(asMap(takes[selectedIndex])["generation_manifest"]), "", selectedIndex+1, len(takes), shot)
}

func atelierTakeMedia(take, manifest map[string]any, fallbackPath string, version, versionCount int, shot map[string]any) map[string]any {
	path := firstNonEmpty(asString(take["path"]), asString(manifest["preview_path"]), asString(manifest["thumbnail_path"]), asString(manifest["path"]), fallbackPath)
	kind := firstNonEmpty(asString(take["kind"]), asString(manifest["kind"]))
	if kind == "" || kind == "file" {
		kind = shotTakeKind(path)
	}
	artifactID := firstNonEmpty(asString(take["artifact_id"]), asString(manifest["artifact_id"]))
	previewPath := firstNonEmpty(asString(take["preview_path"]), asString(manifest["preview_path"]), asString(manifest["thumbnail_path"]))
	if previewPath == "" && (kind == "image" || kind == "video" || kind == "audio") {
		previewPath = path
	}
	status := firstNonEmpty(asString(take["status"]), asString(shot["status"]), "planned")
	provider := firstNonEmpty(asString(take["provider"]), asString(manifest["provider"]))
	model := firstNonEmpty(asString(take["model"]), asString(manifest["model"]))
	source := firstNonEmpty(asString(manifest["source"]), asString(manifest["source_label"]))
	if source == "reusable_asset" {
		source = "可复用资产 · " + firstNonEmpty(asString(manifest["pack_id"]), asString(manifest["asset_id"])) + "@" + firstNonEmpty(asString(manifest["pack_version"]), asString(manifest["asset_version"]))
		if resourceID := strings.TrimSpace(asString(manifest["resource_id"])); resourceID != "" {
			source += ":" + resourceID
		}
	} else if provider != "" {
		source = provider
		if model != "" {
			source += " · " + model
		}
	}
	versionLabel := "暂无 Take"
	if version > 0 {
		versionLabel = fmt.Sprintf("Take %d / %d", version, versionCount)
	}
	state := "missing"
	if artifactID != "" || previewPath != "" {
		state = "ready"
	} else if path != "" {
		state = "unavailable"
	}
	mediaDuration := firstPositiveNumber(manifest["duration_seconds"], manifest["output_duration_seconds"], take["duration_seconds"])
	shotDuration := numberFloat(shot["duration_seconds"])
	return map[string]any{
		"state": state, "kind": kind, "path": path, "preview_path": previewPath, "artifact_id": artifactID,
		"take_id": asString(take["id"]), "version_label": versionLabel, "version_count": versionCount,
		"status": status, "status_label": atelierStatusLabel(status), "source_label": firstNonEmpty(source, "来源未登记"),
		"shot_duration_seconds": shotDuration, "media_duration_seconds": mediaDuration,
		"duration_label": atelierMediaDurationLabel(mediaDuration, shotDuration),
		"duration_title": atelierMediaDurationTitle(mediaDuration, shotDuration),
	}
}

func atelierCharacterRevision(character map[string]any) int {
	revision := asInt(character["revision"])
	if revision > 0 {
		return revision
	}
	return asInt(asMap(character["character_library_snapshot"])["revision"])
}

func atelierCharacterMedia(character map[string]any) map[string]any {
	views := asMapSlice(character["views"])
	preferred := map[string]map[string]any{}
	for _, view := range views {
		name := characterLibraryNormalizeViewName(asString(view["view"]))
		if name != "" {
			preferred[name] = view
		}
	}
	order := []string{"front", "three_quarter", "side", "back", "full_body", "expression", "custom"}
	var selected map[string]any
	for _, name := range order {
		if view := preferred[name]; view != nil && strings.TrimSpace(asString(view["path"])) != "" {
			selected = view
			break
		}
	}
	if selected == nil {
		for _, view := range views {
			if strings.TrimSpace(asString(view["path"])) != "" {
				selected = view
				break
			}
		}
	}
	coverage := asMap(character["coverage"])
	approved := asStringSlice(coverage["approved_views"])
	missing := asStringSlice(coverage["missing_views"])
	state := "missing"
	if selected != nil {
		state = "ready"
	}
	previewPath := ""
	mimeType := ""
	assetID := ""
	sha256 := ""
	if selected != nil {
		previewPath = asString(selected["path"])
		mimeType = firstNonEmpty(asString(selected["mime_type"]), characterMimeForPath(previewPath))
		assetID = asString(selected["asset_id"])
		sha256 = asString(selected["sha256"])
	}
	return map[string]any{
		"state": state, "kind": "image", "path": previewPath, "preview_path": previewPath,
		"asset_id": assetID, "sha256": sha256, "mime_type": mimeType,
		"version_label": fmt.Sprintf("v%d", atelierCharacterRevision(character)),
		"status":        asString(character["status"]), "status_label": atelierStatusLabel(asString(character["status"])),
		"approved_views": anyStrings(approved), "missing_views": anyStrings(missing),
		"coverage_percent": asInt(coverage["percent"]), "coverage_state": asString(coverage["state"]),
		"source_label": "角色库 · " + firstNonEmpty(asString(character["library_character_id"]), asString(character["id"])),
	}
}
func atelierAnchorMedia(anchor map[string]any, assets []map[string]any) map[string]any {
	assetsByID := make(map[string]map[string]any, len(assets))
	for _, asset := range assets {
		assetsByID[asString(asset["id"])] = asset
	}
	canonicalIDs := asStringSlice(anchor["canonical_asset_ids"])
	var unavailable map[string]any
	for _, assetID := range canonicalIDs {
		asset, ok := assetsByID[assetID]
		if !ok {
			continue
		}
		media := atelierCanonicalAssetMedia(anchor, asset, assetID, len(canonicalIDs))
		if media["state"] == "ready" {
			return media
		}
		if unavailable == nil {
			unavailable = media
		}
	}
	if unavailable != nil {
		return unavailable
	}
	state := "missing"
	if len(canonicalIDs) > 0 {
		state = "unavailable"
	}
	return map[string]any{
		"state": state, "version_label": "未关联素材", "status": asString(anchor["status"]),
		"status_label": atelierStatusLabel(asString(anchor["status"])), "source_label": firstNonEmpty(asString(anchor["source_manifest_ref"]), "来源未登记"),
		"source_manifest_ref": asString(anchor["source_manifest_ref"]), "canonical_asset_count": len(canonicalIDs),
	}
}

func atelierCanonicalAssetMedia(anchor, asset map[string]any, assetID string, canonicalCount int) map[string]any {
	path := strings.TrimSpace(asString(asset["path"]))
	kind := atelierAssetMediaKind(asString(asset["type"]), path)
	previewPath := ""
	if kind == "image" || kind == "video" || kind == "audio" {
		previewPath = path
	}
	previewPath = firstNonEmpty(asString(asset["preview_path"]), asString(asset["thumbnail_path"]), previewPath)
	artifactID := strings.TrimSpace(asString(asset["artifact_id"]))
	source := firstNonEmpty(asString(asset["source"]), asString(anchor["source_manifest_ref"]), "来源未登记")
	if license := strings.TrimSpace(asString(asset["license"])); license != "" {
		source += " · " + license
	}
	state := "unavailable"
	if artifactID != "" || previewPath != "" {
		state = "ready"
	}
	duration := firstPositiveNumber(asset["duration_seconds"], asset["media_duration_seconds"], asset["output_duration_seconds"])
	status := firstNonEmpty(asString(asset["status"]), asString(anchor["status"]))
	return map[string]any{
		"state": state, "kind": kind, "path": path, "preview_path": previewPath,
		"asset_id": assetID, "artifact_id": artifactID, "version_label": firstNonEmpty(asString(asset["version"]), "未登记版本"),
		"status": status, "status_label": atelierStatusLabel(status),
		"source_label": source, "source_manifest_ref": asString(anchor["source_manifest_ref"]),
		"media_duration_seconds": duration, "duration_label": atelierMediaDurationLabel(duration, 0),
		"duration_title": atelierMediaDurationTitle(duration, 0), "canonical_asset_count": canonicalCount,
	}
}

func atelierAssetMediaKind(assetType, path string) string {
	switch strings.ToLower(strings.TrimSpace(assetType)) {
	case "image", "character_ref", "location_ref":
		if isShotImagePath(path) || assetType == "image" {
			return "image"
		}
	case "video":
		return "video"
	case "voice", "music", "sfx", "audio":
		return "audio"
	}
	return shotTakeKind(path)
}

func atelierCandidateMedia(item candidate) map[string]any {
	var previewPath, artifactID, kind string
	var duration float64
	for _, raw := range item.Evidence {
		evidence := asMap(raw)
		path := firstNonEmpty(asString(evidence["preview_path"]), asString(evidence["thumbnail_path"]), asString(evidence["path"]))
		candidateKind := strings.ToLower(strings.TrimSpace(asString(evidence["kind"])))
		switch {
		case strings.HasPrefix(candidateKind, "image/"):
			candidateKind = "image"
		case strings.HasPrefix(candidateKind, "video/"):
			candidateKind = "video"
		case strings.HasPrefix(candidateKind, "audio/"):
			candidateKind = "audio"
		case candidateKind == "preview/still":
			candidateKind = "image"
		}
		if candidateKind != "image" && candidateKind != "video" && candidateKind != "audio" {
			candidateKind = shotTakeKind(path)
		}
		if candidateKind == "file" || candidateKind == "" {
			continue
		}
		previewPath, artifactID, kind = path, asString(evidence["artifact_id"]), candidateKind
		duration = firstPositiveNumber(evidence["duration_seconds"], evidence["media_duration_seconds"], evidence["output_duration_seconds"])
		if kind == "image" && previewPath == "" {
			previewPath = path
		}
		break
	}
	state := "missing"
	if previewPath != "" || artifactID != "" {
		state = "ready"
	}
	basis := ""
	if item.BaseStyleID != "" {
		basis = item.BaseStyleID
		if item.BaseStyleVersion != "" {
			basis += " · v" + item.BaseStyleVersion
		}
	} else if item.BaseTemplateID != "" {
		basis = item.BaseTemplateID
		if item.BaseTemplateVersion != "" {
			basis += " · v" + item.BaseTemplateVersion
		}
	}
	source := "来源未登记"
	if len(item.SourceFeedbackIDs) > 0 {
		source = fmt.Sprintf("基于 %d 条修改意见", len(item.SourceFeedbackIDs))
	} else if basis != "" {
		source = "基于 " + basis
	}
	return map[string]any{
		"state": state, "kind": kind, "preview_path": previewPath, "artifact_id": artifactID,
		"candidate_id": item.ID, "version_label": "候选未版本化", "basis_label": basis,
		"status":       firstNonEmpty(item.PromotionState, item.Status, "proposed"),
		"status_label": atelierStatusLabel(firstNonEmpty(item.PromotionState, item.Status, "proposed")),
		"source_label": source, "evidence_count": len(item.Evidence),
		"media_duration_seconds": duration, "duration_label": atelierMediaDurationLabel(duration, 0),
		"duration_title": atelierMediaDurationTitle(duration, 0),
	}
}

func firstPositiveNumber(values ...any) float64 {
	for _, value := range values {
		if result := numberFloat(value); result > 0 {
			return result
		}
	}
	return 0
}

func atelierMediaDurationLabel(mediaDuration, shotDuration float64) string {
	switch {
	case mediaDuration > 0 && shotDuration > 0:
		return fmt.Sprintf("%.1f / %.1fs", mediaDuration, shotDuration)
	case mediaDuration > 0:
		return fmt.Sprintf("%.1fs", mediaDuration)
	case shotDuration > 0:
		return fmt.Sprintf("目标 %.1fs", shotDuration)
	default:
		return ""
	}
}

func atelierMediaDurationTitle(mediaDuration, shotDuration float64) string {
	labels := make([]string, 0, 2)
	if mediaDuration > 0 {
		labels = append(labels, fmt.Sprintf("素材时长 %.1f 秒", mediaDuration))
	}
	if shotDuration > 0 {
		labels = append(labels, fmt.Sprintf("镜头目标 %.1f 秒", shotDuration))
	}
	return strings.Join(labels, " · ")
}

func atelierAnchorTypeLabel(value string) string {
	switch value {
	case "character":
		return "角色"
	case "location":
		return "地点"
	case "prop":
		return "道具"
	case "style":
		return "风格"
	default:
		return "锚点"
	}
}

func atelierCandidateTypeLabel(value string) string {
	switch value {
	case "template_variant":
		return "模板变体"
	case "style_pack":
		return "风格包"
	case "quality_rule":
		return "质量规则"
	default:
		return "候选"
	}
}

func atelierStatusLabel(value string) string {
	switch value {
	case "draft":
		return "草稿"
	case "approved":
		return "已确认"
	case "locked":
		return "锁定"
	case "planned":
		return "待生成"
	case "selected":
		return "已选中"
	case "candidate":
		return "待比较"
	case "queued":
		return "排队中"
	case "running", "processing":
		return "生成中"
	case "succeeded", "completed":
		return "已完成"
	case "ready":
		return "可生成"
	case "generated":
		return "已生成"
	case "failed":
		return "需处理"
	case "canceled", "cancelled":
		return "已取消"
	case "pending":
		return "待处理"
	case "proposed":
		return "待确认"
	case "promoted":
		return "已沉淀"
	case "applied":
		return "已应用"
	case "rejected":
		return "已拒绝"
	default:
		return value
	}
}

func validateAtelierCanvas(root string, item creativePackage) []map[string]any {
	issues := make([]map[string]any, 0)
	canvas := asMap(item.AtelierCanvas)
	if schema := strings.TrimSpace(asString(canvas["schema"])); schema != "" && schema != atelierCanvasSchemaVersion {
		issues = append(issues, issue("CREATIVE_ATELIER_SCHEMA_INVALID", "atelier_canvas.schema", "画布 schema 必须是 "+atelierCanvasSchemaVersion, "使用当前 schema"))
	}
	viewport := asMap(canvas["viewport"])
	zoom := numberFloat(viewport["zoom"])
	if zoom <= 0 {
		zoom = 1
	}
	if zoom < 0.2 || zoom > 3 {
		issues = append(issues, issue("CREATIVE_ATELIER_ZOOM_INVALID", "atelier_canvas.viewport.zoom", "画布缩放必须在 0.2–3 之间", "修正 viewport.zoom"))
	}
	refs := map[string]bool{}
	for _, anchor := range asMapSlice(asMap(item.AssetAnchors)["items"]) {
		refs[atelierNodeKey("asset_anchor", asString(anchor["id"]))] = true
	}
	for _, scene := range asMapSlice(asMap(item.Scenes)["items"]) {
		refs[atelierNodeKey("scene", asString(scene["id"]))] = true
	}
	for _, shot := range asMapSlice(asMap(item.Storyboard)["shots"]) {
		refs[atelierNodeKey("shot", asString(shot["id"]))] = true
	}
	for _, beat := range asMapSlice(asMap(item.Script)["beats"]) {
		refs[atelierNodeKey("script_beat", asString(beat["id"]))] = true
	}
	for _, source := range asMapSlice(asMap(item.Research)["sources"]) {
		refs[atelierNodeKey("research_source", asString(source["id"]))] = true
	}
	for _, claim := range asMapSlice(asMap(item.Research)["claims"]) {
		refs[atelierNodeKey("research_claim", asString(claim["id"]))] = true
	}
	for _, sourceRef := range atelierSourceManifestRefs(item) {
		refs[atelierNodeKey("source_manifest", sourceRef)] = true
		if manifest, err := loadAtelierSourceManifest(root, sourceRef); err == nil {
			reference := asMap(manifest["reference"])
			for _, ref := range []struct{ refType, refID string }{
				{"style_profile", asString(reference["style_profile_id"])},
				{"style_audit", asString(reference["originality_report_id"])},
			} {
				if strings.TrimSpace(ref.refID) != "" {
					refs[atelierNodeKey(ref.refType, ref.refID)] = true
				}
			}
		}
	}
	if projectID := asString(item.Links["project_id"]); projectID != "" {
		entries, _ := os.ReadDir(filepath.Join(root, metadataDir, "candidates"))
		for _, entry := range entries {
			var candidate candidate
			if entry.IsDir() || readJSON(filepath.Join(root, metadataDir, "candidates", entry.Name()), &candidate) != nil || candidate.ProjectID != projectID {
				continue
			}
			refs[atelierNodeKey("candidate", candidate.ID)] = true
		}
	}
	nodes := asMapSlice(canvas["nodes"])
	nodeIDs := map[string]bool{}
	nodeTypes := map[string]string{}
	for index, node := range nodes {
		path := fmt.Sprintf("atelier_canvas.nodes[%d]", index)
		id := asString(node["id"])
		if id == "" {
			issues = append(issues, issue("CREATIVE_ATELIER_NODE_ID_MISSING", path+".id", "画布节点缺少 id", "补充 node.id"))
		} else if nodeIDs[id] {
			issues = append(issues, issue("CREATIVE_ATELIER_NODE_ID_DUPLICATE", path+".id", "画布节点 id 重复: "+id, "修正 node.id"))
		} else {
			nodeIDs[id] = true
			nodeTypes[id] = asString(node["ref_type"])
		}
		refType := asString(node["ref_type"])
		refID := asString(node["ref_id"])
		switch refType {
		case "asset_anchor", "scene", "shot", "candidate", "script_beat", "research_source", "research_claim", "style_profile", "style_audit":
			if !refs[atelierNodeKey(refType, refID)] {
				issues = append(issues, issue("CREATIVE_ATELIER_NODE_STALE", path+".ref_id", "画布节点引用了不存在或已删除的对象: "+refType+":"+refID, "同步对象或删除节点"))
			}
		case "source_manifest":
			if !refs[atelierNodeKey(refType, refID)] {
				issues = append(issues, issue("CREATIVE_ATELIER_SOURCE_NODE_STALE", path+".ref_id", "来源节点不是当前制作配置引用的素材来源: "+refID, "从制作配置重新同步来源节点"))
			}
		case "note", "frame":
			if refID == "" || (asString(asMap(node["metadata"])["title"]) == "" && asString(asMap(node["metadata"])["text"]) == "") {
				issues = append(issues, issue("CREATIVE_ATELIER_LOCAL_NODE_EMPTY", path+".metadata", "画布备注或画框需要标题或正文", "补充内容"))
			}
		default:
			issues = append(issues, issue("CREATIVE_ATELIER_NODE_TYPE_INVALID", path+".ref_type", "画布节点类型不支持: "+refType, "使用 asset_anchor/scene/shot/script_beat/research_source/research_claim/source_manifest/candidate/note/frame"))
		}
	}
	edgeSeen := map[string]bool{}
	for index, edge := range asMapSlice(canvas["edges"]) {
		path := fmt.Sprintf("atelier_canvas.edges[%d]", index)
		sourceID := asString(edge["source_node_id"])
		targetID := asString(edge["target_node_id"])
		relation := asString(edge["relation"])
		if !nodeIDs[sourceID] || !nodeIDs[targetID] || sourceID == targetID {
			issues = append(issues, issue("CREATIVE_ATELIER_EDGE_INVALID", path, "画布连线引用了无效或相同的节点", "修正连线端点"))
		}
		if relation != "reference" && relation != "contains" && relation != "derivation" && relation != "related" && relation != "story_order" && relation != "depicts" && relation != "supports" && relation != "informs" && relation != "source_for" && relation != "profiled_as" && relation != "audited_by" {
			issues = append(issues, issue("CREATIVE_ATELIER_EDGE_RELATION_INVALID", path+".relation", "画布连线关系不支持: "+relation, "使用 reference/contains/derivation/related/story_order/depicts/supports/informs/source_for/profiled_as/audited_by"))
		}
		sourceType := asString(nodeTypes[sourceID])
		targetType := asString(nodeTypes[targetID])
		if relation == "story_order" && (sourceType != "script_beat" || targetType != "script_beat") {
			issues = append(issues, issue("CREATIVE_ATELIER_STORY_ORDER_INVALID", path, "叙事顺序只能连接前后两个脚本节拍", "修正 story_order 连线端点"))
		}
		if relation == "depicts" && (sourceType != "script_beat" || targetType != "shot") {
			issues = append(issues, issue("CREATIVE_ATELIER_DEPICTS_INVALID", path, "表现关系必须从脚本节拍指向镜头", "修正 depicts 连线端点"))
		}
		if relation == "supports" && (sourceType != "research_source" || targetType != "research_claim") {
			issues = append(issues, issue("CREATIVE_ATELIER_SUPPORTS_INVALID", path, "证据支持关系必须从资料来源指向事实主张", "修正 supports 连线端点"))
		}
		if relation == "informs" && (sourceType != "research_claim" || targetType != "script_beat") {
			issues = append(issues, issue("CREATIVE_ATELIER_INFORMS_INVALID", path, "事实依据关系必须从事实主张指向脚本节拍", "修正 informs 连线端点"))
		}
		if relation == "source_for" && (sourceType != "source_manifest" || (targetType != "asset_anchor" && targetType != "shot")) {
			issues = append(issues, issue("CREATIVE_ATELIER_SOURCE_FOR_INVALID", path, "素材来源关系必须从来源台账指向资产锚点或镜头", "修正 source_for 连线端点"))
		}
		if relation == "profiled_as" && (sourceType != "source_manifest" || targetType != "style_profile") {
			issues = append(issues, issue("CREATIVE_ATELIER_PROFILED_AS_INVALID", path, "风格画像关系必须从参考视频来源指向风格画像", "修正 profiled_as 连线端点"))
		}
		if relation == "audited_by" && (sourceType != "style_profile" || targetType != "style_audit") {
			issues = append(issues, issue("CREATIVE_ATELIER_AUDITED_BY_INVALID", path, "风格审计关系必须从风格画像指向审计报告", "修正 audited_by 连线端点"))
		}
		key := sourceID + ":" + targetID + ":" + relation
		if edgeSeen[key] {
			issues = append(issues, issue("CREATIVE_ATELIER_EDGE_DUPLICATE", path, "画布连线重复", "移除重复连线"))
		}
		edgeSeen[key] = true
	}
	return issues
}

func atelierCanvasGet(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectAtelierCandidates(root, &item)
	return map[string]any{"state": "ready", "creative_id": item.ID, "revision": item.Revision, "canvas": item.AtelierCanvas, "objects": atelierObjects(root, item), "proposals": projectAtelierProposals(root, item), "pending_proposals": countPendingAtelierProposals(item.AtelierProposals)}, nil
}

func atelierCanvasSave(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before saving atelier canvas")
	}
	if in.Canvas == nil {
		return nil, himindjsonrpc.InvalidParams("canvas is required")
	}
	canvas, cloneErr := cloneMap(in.Canvas)
	if cloneErr != nil {
		return nil, himindjsonrpc.InvalidParams(cloneErr.Error())
	}
	if strings.TrimSpace(asString(canvas["schema"])) == "" {
		canvas["schema"] = atelierCanvasSchemaVersion
	}
	item.AtelierCanvas = canvas
	normalizeAtelierCanvas(&item)
	projectAtelierSourceEdges(root, &item)
	projectAtelierStyleLineage(root, &item)
	projectAtelierCandidates(root, &item)
	if issues := validateAtelierCanvas(root, item); len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues, "retryable": true}, nil
	}
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "ready", "creative": item, "canvas": item.AtelierCanvas, "objects": atelierObjects(root, item), "next": "画布布局已保存；业务内容仍通过对应创作分区编辑"}, nil
}
