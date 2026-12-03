package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestAtelierCanvasProjectsDomainObjectsAndSavesLayout(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"title":          "画布投影测试",
		"brief":          map[string]any{"goal": "验证节点投影"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	updates := []struct {
		section string
		value   map[string]any
	}{
		{"asset_anchors", map[string]any{"schema": assetAnchorSchemaVersion, "items": []any{map[string]any{"id": "anchor-worker", "anchor_type": "character", "name": "务工者", "status": "draft", "canonical_asset_ids": []any{}}}}},
		{"scenes", map[string]any{"items": []any{map[string]any{"id": "scene-1", "location": "麦地", "time_of_day": "黄昏"}}}},
		{"storyboard", map[string]any{"shots": []any{map[string]any{"id": "shot-1", "shot": "title", "duration_seconds": 3, "scene_id": "scene-1", "anchor_ids": []any{"anchor-worker"}}}}},
	}
	for _, update := range updates {
		result, updateErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.update", Params: mustJSON(t, map[string]any{
			"workspace_root": root, "creative_id": item.ID, "section": update.section, "value": update.value,
		})})
		if updateErr != nil {
			t.Fatal(updateErr)
		}
		item = result.(map[string]any)["creative"].(creativePackage)
	}
	getResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.canvas.get", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := getResult.(map[string]any)
	canvas := asMap(payload["canvas"])
	if subtitle := asString(asMap(asMap(payload["objects"])["asset_anchor:anchor-worker"])["subtitle"]); subtitle != "角色 · 草稿" {
		t.Fatalf("anchor subtitle should use creator-facing labels, got %q", subtitle)
	}
	nodes := asMapSlice(canvas["nodes"])
	edges := asMapSlice(canvas["edges"])
	if len(nodes) != 3 || len(edges) != 2 {
		t.Fatalf("unexpected projection nodes=%d edges=%d", len(nodes), len(edges))
	}
	shotNode := findCanvasNode(nodes, "shot", "shot-1")
	if shotNode == nil {
		t.Fatal("shot node not projected")
	}
	shotNode["x"] = numberFloat(shotNode["x"]) + 40
	canvas["viewport"] = map[string]any{"x": -20, "y": 10, "zoom": 1.4}
	nodes = append(nodes, map[string]any{"id": "note-1", "ref_type": "note", "ref_id": "note-1", "x": 80, "y": 900, "width": 260, "height": 140, "metadata": map[string]any{"title": "情绪参考", "text": "风要更大，人物更小"}})
	canvas["nodes"] = nodes
	loading, _ := loadCreative(root, item.ID)
	saveResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.canvas.save", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "expected_updated_at": loading.UpdatedAt, "canvas": canvas,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	saved := saveResult.(map[string]any)
	if saved["state"] != "ready" {
		t.Fatalf("canvas save should be ready: %#v", saved)
	}
	if !fileExists(filepath.Join(creativeRoot(root, item.ID), "atelier-canvas.json")) {
		t.Fatal("atelier-canvas.json was not persisted")
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(asMapSlice(loaded.AtelierCanvas["nodes"])) != 4 || numberFloat(asMap(loaded.AtelierCanvas["viewport"])["zoom"]) != 1.4 {
		t.Fatalf("canvas layout was not persisted: %#v", loaded.AtelierCanvas)
	}
}

func TestAtelierCanvasProjectsMediaVersionSourceAndStatus(t *testing.T) {
	root := t.TempDir()
	candidateDir := filepath.Join(root, metadataDir, "candidates")
	if err := os.MkdirAll(candidateDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(candidateDir, "candidate-style.json"), candidate{
		ID: "candidate-style", ProjectID: "project-media", CandidateType: "style_pack",
		BaseStyleID: "paper-realism", BaseStyleVersion: "1.2.0", Status: "proposed",
		Evidence: []any{map[string]any{"kind": "image/png", "path": "evidence/style-preview.png", "duration_seconds": 8.4}},
	}); err != nil {
		t.Fatal(err)
	}
	item := creativePackage{
		Links: map[string]any{"project_id": "project-media"},
		Assets: map[string]any{"items": []any{map[string]any{
			"id": "asset-worker", "type": "character_ref", "path": "assets/worker/front.png",
			"version": "2.1.0", "source": "download", "license": "CC-BY-4.0", "status": "approved", "duration_seconds": 3.2,
		}, map[string]any{"id": "asset-no-preview", "type": "image", "version": "1.0.0", "status": "draft"}}},
		AssetAnchors: map[string]any{"items": []any{map[string]any{
			"id": "anchor-worker", "anchor_type": "character", "name": "务工者", "status": "approved",
			"canonical_asset_ids": []any{"asset-worker"}, "source_manifest_ref": "src-worker-photo",
		}, map[string]any{
			"id": "anchor-worker-fallback", "anchor_type": "character", "name": "务工者备用", "status": "draft",
			"canonical_asset_ids": []any{"asset-no-preview", "asset-worker"},
		}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{
			"id": "shot-road", "duration_seconds": 6.5, "status": "generated", "selected_take_id": "take-road-2",
			"takes": []any{
				map[string]any{"id": "take-road-1", "kind": "image", "path": "takes/road-1.png", "status": "candidate"},
				map[string]any{"id": "take-road-2", "kind": "video", "path": "takes/road-2.mp4", "status": "selected", "generation_manifest": map[string]any{
					"artifact_id": "artifact-road-2", "provider": "ai.video", "model": "cinema-v3", "output_duration_seconds": 6.2,
				}},
			},
		}}},
	}

	objects := atelierObjects(root, item)
	shotMedia := asMap(asMap(objects["shot:shot-road"])["media"])
	if shotMedia["state"] != "ready" || shotMedia["version_label"] != "Take 2 / 2" || shotMedia["kind"] != "video" || shotMedia["artifact_id"] != "artifact-road-2" {
		t.Fatalf("selected take media projection is incomplete: %#v", shotMedia)
	}
	if shotMedia["status_label"] != "已选中" || shotMedia["source_label"] != "ai.video · cinema-v3" || numberFloat(shotMedia["shot_duration_seconds"]) != 6.5 || numberFloat(shotMedia["media_duration_seconds"]) != 6.2 || shotMedia["duration_label"] != "6.2 / 6.5s" {
		t.Fatalf("selected take provenance or duration projection is wrong: %#v", shotMedia)
	}

	anchorMedia := asMap(asMap(objects["asset_anchor:anchor-worker"])["media"])
	if anchorMedia["state"] != "ready" || anchorMedia["asset_id"] != "asset-worker" || anchorMedia["version_label"] != "2.1.0" || anchorMedia["preview_path"] != "assets/worker/front.png" {
		t.Fatalf("canonical anchor media projection is incomplete: %#v", anchorMedia)
	}
	if anchorMedia["source_label"] != "download · CC-BY-4.0" || anchorMedia["source_manifest_ref"] != "src-worker-photo" {
		t.Fatalf("anchor provenance projection is incomplete: %#v", anchorMedia)
	}
	if numberFloat(anchorMedia["media_duration_seconds"]) != 3.2 || anchorMedia["duration_label"] != "3.2s" {
		t.Fatalf("anchor media duration projection is incomplete: %#v", anchorMedia)
	}
	fallbackMedia := asMap(asMap(objects["asset_anchor:anchor-worker-fallback"])["media"])
	if fallbackMedia["state"] != "ready" || fallbackMedia["asset_id"] != "asset-worker" {
		t.Fatalf("anchor should fall through unavailable canonical assets: %#v", fallbackMedia)
	}

	candidateMedia := asMap(asMap(objects["candidate:candidate-style"])["media"])
	if candidateMedia["state"] != "ready" || candidateMedia["preview_path"] != "evidence/style-preview.png" || candidateMedia["version_label"] != "候选未版本化" || candidateMedia["source_label"] != "基于 paper-realism · v1.2.0" || candidateMedia["status_label"] != "待确认" || numberFloat(candidateMedia["media_duration_seconds"]) != 8.4 {
		t.Fatalf("candidate media projection is incomplete: %#v", candidateMedia)
	}
}

func TestAtelierCanvasUsesPathAsPreviewForVideoTakeWithoutArtifact(t *testing.T) {
	item := creativePackage{
		Storyboard: map[string]any{"shots": []any{map[string]any{
			"id": "shot-path-video", "duration_seconds": 4, "status": "generated", "selected_take_id": "take-path-video",
			"takes": []any{map[string]any{
				"id": "take-path-video", "kind": "video", "status": "selected",
				"path": ".himind-media/projects/video-project-8b560fe2/takes/round-215-exact/shot-ticket.mp4",
			}},
		}}},
	}
	media := asMap(asMap(atelierObjects(t.TempDir(), item)["shot:shot-path-video"])["media"])
	if media["state"] != "ready" || media["kind"] != "video" || media["preview_path"] != ".himind-media/projects/video-project-8b560fe2/takes/round-215-exact/shot-ticket.mp4" {
		t.Fatalf("path-only selected video should be previewable, got %#v", media)
	}
}

func TestAtelierCanvasMarksMissingAndUnavailableMedia(t *testing.T) {
	item := creativePackage{
		Assets: map[string]any{"items": []any{}},
		AssetAnchors: map[string]any{"items": []any{
			map[string]any{"id": "anchor-empty", "name": "空锚点", "status": "draft", "canonical_asset_ids": []any{}},
			map[string]any{"id": "anchor-expired", "name": "失效锚点", "status": "draft", "canonical_asset_ids": []any{"asset-deleted"}},
		}},
		Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot-empty", "duration_seconds": 4, "takes": []any{}}}},
	}
	objects := atelierObjects(t.TempDir(), item)
	shotMedia := asMap(asMap(objects["shot:shot-empty"])["media"])
	if shotMedia["state"] != "missing" || shotMedia["version_label"] != "暂无 Take" || shotMedia["status_label"] != "待生成" {
		t.Fatalf("empty shot should have an explicit missing-media state: %#v", shotMedia)
	}
	if state := asMap(asMap(objects["asset_anchor:anchor-empty"])["media"])["state"]; state != "missing" {
		t.Fatalf("unlinked anchor should be marked missing, got %#v", state)
	}
	if state := asMap(asMap(objects["asset_anchor:anchor-expired"])["media"])["state"]; state != "unavailable" {
		t.Fatalf("stale canonical asset should be marked unavailable, got %#v", state)
	}
}

func TestAtelierSourceManifestProjectionIsReadOnlyAndReportsStates(t *testing.T) {
	root := t.TempDir()
	manifestDir := filepath.Join(root, metadataDir, "sources", "manifests")
	if err := os.MkdirAll(manifestDir, 0755); err != nil {
		t.Fatal(err)
	}
	mediaPath := filepath.Join(root, "assets", "reference.mp3")
	if err := os.MkdirAll(filepath.Dir(mediaPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mediaPath, []byte("audio"), 0644); err != nil {
		t.Fatal(err)
	}
	verified := map[string]any{
		"schema": "himind.source-manifest.v1", "asset_id": "src-verified", "kind": "audio", "path": "assets/reference.mp3",
		"source":    map[string]any{"type": "download", "provider": "Example Stock", "url": "https://example.com/audio.mp3", "page_url": "https://example.com/item/1", "author": "Example Author", "retrieved_at": "2026-10-28T00:00:00Z"},
		"rights":    map[string]any{"status": "verified", "license": "CC-BY-4.0", "license_url": "https://creativecommons.org/licenses/by/4.0/", "commercial_use": true, "attribution_required": true, "attribution": "Credit Example Author"},
		"integrity": map[string]any{"sha256": strings.Repeat("a", 64), "size_bytes": 5, "mime": "audio/mpeg", "duration_seconds": 8.5},
		"usage":     map[string]any{"project_id": "project-source", "shot_ids": []any{"shot-one"}, "purpose": "本地创作参考", "transformations": []any{"截取片段"}, "notes": "仅用于节奏参考"},
		"status":    "ready",
	}
	restricted := map[string]any{
		"schema": "himind.source-manifest.v1", "asset_id": "src-restricted", "kind": "audio", "path": "assets/reference.mp3",
		"source":    map[string]any{"type": "download", "provider": "bilibili", "page_url": "https://www.bilibili.com/video/BV1sfkVYFExP/", "author": "演唱者", "retrieved_at": "2026-10-25T16:16:36Z"},
		"rights":    map[string]any{"status": "restricted", "license": "unknown", "commercial_use": false, "attribution_required": true, "attribution": "注明参考视频来源"},
		"integrity": map[string]any{"sha256": strings.Repeat("b", 64), "size_bytes": 5, "mime": "audio/mpeg"},
		"usage":     map[string]any{"purpose": "本地创作样片", "transformations": []any{"截取片段"}}, "status": "ready",
	}
	for id, doc := range map[string]map[string]any{"src-verified": verified, "src-restricted": restricted, "src-invalid": {"schema": "unsupported"}} {
		if err := writeJSON(filepath.Join(manifestDir, id+".json"), doc); err != nil {
			t.Fatal(err)
		}
	}
	item := creativePackage{
		Production:    map[string]any{"required_assets": []any{"src-verified", "src-restricted", "src-missing", "src-invalid"}, "data": map[string]any{"source_asset_id": "src-verified"}},
		AtelierCanvas: map[string]any{"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1}, "nodes": []any{}, "edges": []any{}},
	}
	normalizeAtelierCanvas(&item)
	objects := atelierObjects(root, item)

	verifiedProjection := asMap(objects["source_manifest:src-verified"])
	permissions, ok := verifiedProjection["permissions"].(map[string]string)
	if !ok {
		t.Fatalf("source projection permissions should be a string map: %#v", verifiedProjection["permissions"])
	}
	if verifiedProjection["state"] != "verified" || verifiedProjection["provider"] != "Example Stock" || verifiedProjection["author"] != "Example Author" || verifiedProjection["license"] != "CC-BY-4.0" || verifiedProjection["commercial_use"] != true || verifiedProjection["attribution_required"] != true || verifiedProjection["usage_purpose"] != "本地创作参考" || verifiedProjection["sha256"] != strings.Repeat("a", 64) || verifiedProjection["source_url"] != "https://example.com/audio.mp3" || verifiedProjection["page_url"] != "https://example.com/item/1" || permissions[sourcePermissionDraftUse] != "unknown" || permissions[sourcePermissionCrossProject] != "unknown" || permissions[sourcePermissionPublicOutput] != "unknown" || permissions[sourcePermissionRedistribution] != "unknown" {
		t.Fatalf("verified source projection is incomplete: %#v", verifiedProjection)
	}
	verifiedMedia := asMap(verifiedProjection["media"])
	if verifiedMedia["state"] != "ready" || verifiedMedia["preview_path"] != "assets/reference.mp3" || verifiedMedia["kind"] != "audio" {
		t.Fatalf("source media projection should expose a readable audio preview: %#v", verifiedMedia)
	}
	restrictedProjection := asMap(objects["source_manifest:src-restricted"])
	if restrictedProjection["state"] != "restricted" || restrictedProjection["source_url"] != "" || restrictedProjection["page_url"] != "https://www.bilibili.com/video/BV1sfkVYFExP/" {
		t.Fatalf("restricted rights must stay visible even when metadata needs review: %#v", objects["source_manifest:src-restricted"])
	}
	if asMap(objects["source_manifest:src-missing"])["state"] != "missing" || asMap(objects["source_manifest:src-invalid"])["state"] != "invalid" {
		t.Fatalf("missing and invalid manifests must have distinct states: missing=%#v invalid=%#v", objects["source_manifest:src-missing"], objects["source_manifest:src-invalid"])
	}
	if refs := atelierSourceManifestRefs(item); len(refs) != 4 {
		t.Fatalf("source refs should be deduplicated across required_assets and source_asset_id: %#v", refs)
	}
	if len(asMapSlice(item.AtelierCanvas["nodes"])) != 4 {
		t.Fatalf("each source ref should project one canvas node: %#v", item.AtelierCanvas["nodes"])
	}
	for _, node := range asMapSlice(item.AtelierCanvas["nodes"]) {
		if node["metadata"] != nil {
			t.Fatalf("source content must not be copied into CanvasDocument node metadata: %#v", node)
		}
	}
	canvasJSON, err := json.Marshal(item.AtelierCanvas)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"Example Author", "CC-BY-4.0", "commercial_use", strings.Repeat("a", 64)} {
		if strings.Contains(string(canvasJSON), value) {
			t.Fatalf("CanvasDocument must store source references/layout only; found %q", value)
		}
	}
}

func TestAtelierCanvasProjectsScriptBeatsAndNarrativeRelations(t *testing.T) {
	item := creativePackage{
		Script: map[string]any{"beats": []any{
			map[string]any{"id": "beat-home", "purpose": "离乡", "narration": "麦浪尽头，车站亮起一盏灯。", "duration_seconds": 4},
			map[string]any{"id": "beat-return", "purpose": "归心", "on_screen_text": "我还是想回家", "duration_seconds": 3.5},
		}},
		Storyboard: map[string]any{"shots": []any{
			map[string]any{"id": "shot-station", "beat_id": "beat-home"},
			map[string]any{"id": "shot-home", "beat_id": "beat-return"},
		}},
		AtelierCanvas: map[string]any{
			"schema":   atelierCanvasSchemaVersion,
			"viewport": map[string]any{"x": 0, "y": 0, "zoom": 1},
			"nodes":    []any{}, "edges": []any{},
		},
	}
	normalizeAtelierCanvas(&item)

	nodes := asMapSlice(item.AtelierCanvas["nodes"])
	edges := asMapSlice(item.AtelierCanvas["edges"])
	if len(nodes) != 4 || len(edges) != 3 {
		t.Fatalf("expected two beat nodes, two shot nodes and three narrative edges; got nodes=%d edges=%d", len(nodes), len(edges))
	}
	beatNode := findCanvasNode(nodes, "script_beat", "beat-home")
	if beatNode == nil {
		t.Fatal("script beat node was not projected")
	}
	beatNode["x"] = 324.0
	objects := atelierObjects(t.TempDir(), item)
	beatObject := asMap(objects["script_beat:beat-home"])
	if asString(beatObject["label"]) != "离乡" || asString(beatObject["subtitle"]) != "第1拍 · 4.0s · 麦浪尽头，车站亮起一盏灯。" {
		t.Fatalf("script beat projection should expose purpose, sequence, duration and text: %#v", beatObject)
	}

	storyEdges := map[string]bool{}
	depictsEdges := map[string]bool{}
	for _, edge := range edges {
		source := asString(edge["source_node_id"])
		target := asString(edge["target_node_id"])
		switch asString(edge["relation"]) {
		case "story_order":
			storyEdges[source+"->"+target] = true
		case "depicts":
			depictsEdges[source+"->"+target] = true
		}
	}
	if !storyEdges[asString(findCanvasNode(nodes, "script_beat", "beat-home")["id"])+"->"+asString(findCanvasNode(nodes, "script_beat", "beat-return")["id"])] {
		t.Fatalf("script array order was not projected: %#v", storyEdges)
	}
	if !depictsEdges[asString(findCanvasNode(nodes, "script_beat", "beat-home")["id"])+"->"+asString(findCanvasNode(nodes, "shot", "shot-station")["id"])] || !depictsEdges[asString(findCanvasNode(nodes, "script_beat", "beat-return")["id"])+"->"+asString(findCanvasNode(nodes, "shot", "shot-home")["id"])] {
		t.Fatalf("shot beat_id fields were not projected as depicts: %#v", depictsEdges)
	}

	item.Script["beats"] = []any{asMapSlice(item.Script["beats"])[1], asMapSlice(item.Script["beats"])[0]}
	normalizeAtelierCanvas(&item)
	if len(asMapSlice(item.AtelierCanvas["nodes"])) != 4 || len(asMapSlice(item.AtelierCanvas["edges"])) != 3 {
		t.Fatalf("reprojection should be idempotent after reordering: %#v", item.AtelierCanvas)
	}
	if numberFloat(findCanvasNode(asMapSlice(item.AtelierCanvas["nodes"]), "script_beat", "beat-home")["x"]) != 324 {
		t.Fatal("reordering beats must preserve their canvas layout")
	}
	for _, edge := range asMapSlice(item.AtelierCanvas["edges"]) {
		if asString(edge["relation"]) == "story_order" && (asString(edge["source_node_id"]) != asString(findCanvasNode(asMapSlice(item.AtelierCanvas["nodes"]), "script_beat", "beat-return")["id"]) || asString(edge["target_node_id"]) != asString(findCanvasNode(asMapSlice(item.AtelierCanvas["nodes"]), "script_beat", "beat-home")["id"])) {
			t.Fatalf("story_order must follow current script order: %#v", edge)
		}
	}
}

func TestAtelierCanvasProjectsFactClaimsIntoBeats(t *testing.T) {
	item := creativePackage{
		Research: map[string]any{"mode": "required", "sources": []any{
			map[string]any{"id": "source-east", "title": "EAST 实验通报", "publisher": "中科院合肥研究院", "url": "https://example.test/east"},
			map[string]any{"id": "source-iter", "title": "ITER 聚变基础", "publisher": "ITER", "url": "https://example.test/iter"},
		}, "claims": []any{
			map[string]any{"id": "claim-record", "text": "EAST 在 1 亿摄氏度下运行了 1066 秒。", "evidence_refs": []any{"source-east"}, "confidence": "high", "status": "verified"},
			map[string]any{"id": "claim-mechanism", "text": "托卡马克以强磁场约束等离子体。", "evidence_refs": []any{"source-iter"}, "confidence": "high", "status": "verified"},
		}},
		Script: map[string]any{"beats": []any{
			map[string]any{"id": "beat-record", "purpose": "record", "narration": "EAST 把运行时间推进到 1066 秒。", "duration_seconds": 5, "claim_refs": []any{"claim-record"}},
			map[string]any{"id": "beat-mechanism", "purpose": "mechanism", "narration": "磁场让等离子体不碰到器壁。", "duration_seconds": 5, "claim_refs": []any{"claim-mechanism"}},
		}},
		Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot-record", "beat_id": "beat-record"}}},
		AtelierCanvas: map[string]any{
			"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1}, "nodes": []any{}, "edges": []any{},
		},
	}
	normalizeAtelierCanvas(&item)

	nodes := asMapSlice(item.AtelierCanvas["nodes"])
	edges := asMapSlice(item.AtelierCanvas["edges"])
	if len(nodes) != 7 || len(edges) != 6 {
		t.Fatalf("expected 7 domain nodes and 6 story/evidence relations; got nodes=%d edges=%d", len(nodes), len(edges))
	}
	recordClaim := findCanvasNode(nodes, "research_claim", "claim-record")
	recordBeat := findCanvasNode(nodes, "script_beat", "beat-record")
	if recordClaim == nil || recordBeat == nil {
		t.Fatalf("claim or script beat was not projected: %#v", nodes)
	}
	claimNodeID := asString(recordClaim["id"])
	beatNodeID := asString(recordBeat["id"])
	informs := map[string]bool{}
	for _, edge := range edges {
		if asString(edge["relation"]) == "informs" {
			informs[asString(edge["source_node_id"])+"->"+asString(edge["target_node_id"])] = true
		}
	}
	if !informs[claimNodeID+"->"+beatNodeID] {
		t.Fatalf("fact claim should inform its referenced beat: %#v", informs)
	}
	beatObject := asMap(atelierObjects(t.TempDir(), item)["script_beat:beat-record"])
	if got := asStringSlice(beatObject["claim_refs"]); len(got) != 1 || got[0] != "claim-record" {
		t.Fatalf("script beat projection should expose claim references: %#v", beatObject)
	}

	beats := asMapSlice(item.Script["beats"])
	beats[0]["claim_refs"] = []any{"claim-mechanism"}
	normalizeAtelierCanvas(&item)
	nodes = asMapSlice(item.AtelierCanvas["nodes"])
	edges = asMapSlice(item.AtelierCanvas["edges"])
	informs = map[string]bool{}
	for _, edge := range edges {
		if asString(edge["relation"]) == "informs" {
			informs[asString(edge["source_node_id"])+"->"+asString(edge["target_node_id"])] = true
		}
	}
	updatedClaimID := asString(findCanvasNode(nodes, "research_claim", "claim-mechanism")["id"])
	if len(informs) != 2 || !informs[updatedClaimID+"->"+beatNodeID] {
		t.Fatalf("reprojection should replace stale informs edges and preserve current references: %#v", informs)
	}
}

func TestAtelierCanvasProjectsSourceLineageFromAnchorsAndManifestUsage(t *testing.T) {
	root := t.TempDir()
	manifestDir := filepath.Join(root, metadataDir, "sources", "manifests")
	if err := os.MkdirAll(manifestDir, 0755); err != nil {
		t.Fatal(err)
	}
	doc := validSourceManifestDoc()
	doc["usage"] = map[string]any{"shot_ids": []any{"shot-1", "shot-missing", "shot-1"}}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(manifestDir, "src-lineage.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	item := creativePackage{
		Assets: map[string]any{"items": []any{
			map[string]any{"id": "asset-source", "source_manifest_ref": "src-lineage"},
		}},
		AssetAnchors: map[string]any{"items": []any{
			map[string]any{"id": "anchor-direct", "source_manifest_ref": "src-lineage", "canonical_asset_ids": []any{"asset-source"}},
			map[string]any{"id": "anchor-via-asset", "canonical_asset_ids": []any{"asset-source"}},
		}},
		Storyboard: map[string]any{"shots": []any{
			map[string]any{"id": "shot-1", "anchor_ids": []any{"anchor-direct"}},
			map[string]any{"id": "shot-2"},
		}},
		Production: map[string]any{"required_assets": []any{"src-lineage"}},
		AtelierCanvas: map[string]any{
			"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1}, "nodes": []any{}, "edges": []any{},
		},
	}
	normalizeAtelierCanvas(&item)
	projectAtelierSourceEdges(root, &item)

	nodes := asMapSlice(item.AtelierCanvas["nodes"])
	sourceNode := findCanvasNode(nodes, "source_manifest", "src-lineage")
	if sourceNode == nil {
		t.Fatal("expected source manifest node")
	}
	anchorDirect := findCanvasNode(nodes, "asset_anchor", "anchor-direct")
	anchorViaAsset := findCanvasNode(nodes, "asset_anchor", "anchor-via-asset")
	shot := findCanvasNode(nodes, "shot", "shot-1")
	lineage := map[string]bool{}
	for _, edge := range asMapSlice(item.AtelierCanvas["edges"]) {
		if asString(edge["relation"]) == "source_for" {
			lineage[asString(edge["source_node_id"])+"->"+asString(edge["target_node_id"])] = true
		}
	}
	for _, target := range []map[string]any{anchorDirect, anchorViaAsset, shot} {
		if target == nil || !lineage[asString(sourceNode["id"])+"->"+asString(target["id"])] {
			t.Fatalf("source lineage missing for target %#v: %#v", target, lineage)
		}
	}
	if len(lineage) != 3 {
		t.Fatalf("expected deduplicated anchor and usage edges, got %#v", lineage)
	}
	for _, edge := range asMapSlice(item.AtelierCanvas["edges"]) {
		if asString(edge["relation"]) == "source_for" && strings.Contains(asString(edge["target_node_id"]), "shot-missing") {
			t.Fatalf("unknown shot usage must not create a dangling edge: %#v", edge)
		}
	}

	projectAtelierSourceEdges(root, &item)
	if countAtelierEdgesByRelation(item.AtelierCanvas, "source_for") != 3 {
		t.Fatalf("source projection must be idempotent: %#v", item.AtelierCanvas["edges"])
	}
	doc["usage"] = map[string]any{"shot_ids": []any{"shot-2"}}
	raw, err = json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(manifestDir, "src-lineage.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	projectAtelierSourceEdges(root, &item)
	updated := map[string]bool{}
	for _, edge := range asMapSlice(item.AtelierCanvas["edges"]) {
		if asString(edge["relation"]) == "source_for" {
			updated[asString(edge["target_node_id"])] = true
		}
	}
	if updated[asString(shot["id"])] || !updated[asString(findCanvasNode(asMapSlice(item.AtelierCanvas["nodes"]), "shot", "shot-2")["id"])] || len(updated) != 3 {
		t.Fatalf("source usage changes must replace stale edges: %#v", updated)
	}
}

func countAtelierEdgesByRelation(canvas map[string]any, relation string) int {
	count := 0
	for _, edge := range asMapSlice(canvas["edges"]) {
		if asString(edge["relation"]) == relation {
			count++
		}
	}
	return count
}

func TestAtelierCanvasSourceLineageOrderingIsStable(t *testing.T) {
	root := t.TempDir()
	item := creativePackage{
		Assets: map[string]any{"items": []any{
			map[string]any{"id": "asset-zeta", "source_manifest_ref": "src-zeta"},
			map[string]any{"id": "asset-alpha", "source_manifest_ref": "src-alpha"},
		}},
		AssetAnchors: map[string]any{"items": []any{
			map[string]any{"id": "anchor-sources", "canonical_asset_ids": []any{"asset-zeta", "asset-alpha"}},
		}},
		Production: map[string]any{"required_assets": []any{"src-zeta", "src-alpha"}},
		AtelierCanvas: map[string]any{
			"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1}, "nodes": []any{}, "edges": []any{},
		},
	}
	normalizeAtelierCanvas(&item)
	projectAtelierSourceEdges(root, &item)

	anchorNode := findCanvasNode(asMapSlice(item.AtelierCanvas["nodes"]), "asset_anchor", "anchor-sources")
	if anchorNode == nil {
		t.Fatal("expected canonical asset anchor node")
	}
	want := []string{
		asString(findCanvasNode(asMapSlice(item.AtelierCanvas["nodes"]), "source_manifest", "src-alpha")["id"]),
		asString(findCanvasNode(asMapSlice(item.AtelierCanvas["nodes"]), "source_manifest", "src-zeta")["id"]),
	}
	collectSources := func() []string {
		got := make([]string, 0, 2)
		for _, edge := range asMapSlice(item.AtelierCanvas["edges"]) {
			if asString(edge["relation"]) == "source_for" && asString(edge["target_node_id"]) == asString(anchorNode["id"]) {
				got = append(got, asString(edge["source_node_id"]))
			}
		}
		return got
	}
	if got := collectSources(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("source lineage order should be stable by manifest ref: got %v, want %v", got, want)
	}
	projectAtelierSourceEdges(root, &item)
	if got := collectSources(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("reprojected source lineage order changed: got %v, want %v", got, want)
	}
}

func TestAtelierCanvasValidatesSourceLineageDirection(t *testing.T) {
	item := creativePackage{
		Production:   map[string]any{"required_assets": []any{"src-source"}},
		AssetAnchors: map[string]any{"items": []any{map[string]any{"id": "anchor-1"}}},
		Storyboard:   map[string]any{"shots": []any{map[string]any{"id": "shot-1"}}},
		AtelierCanvas: map[string]any{
			"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1},
			"nodes": []any{
				map[string]any{"id": "source", "ref_type": "source_manifest", "ref_id": "src-source", "x": 0, "y": 0},
				map[string]any{"id": "anchor", "ref_type": "asset_anchor", "ref_id": "anchor-1", "x": 300, "y": 0},
				map[string]any{"id": "shot", "ref_type": "shot", "ref_id": "shot-1", "x": 600, "y": 0},
			},
			"edges": []any{
				map[string]any{"id": "valid-anchor", "source_node_id": "source", "target_node_id": "anchor", "relation": "source_for"},
				map[string]any{"id": "valid-shot", "source_node_id": "source", "target_node_id": "shot", "relation": "source_for"},
				map[string]any{"id": "reversed", "source_node_id": "anchor", "target_node_id": "source", "relation": "source_for"},
			},
		},
	}
	codes := issueCodes(validateAtelierCanvas(t.TempDir(), item))
	if !codes["CREATIVE_ATELIER_SOURCE_FOR_INVALID"] {
		t.Fatalf("reversed source_for edge should fail direction validation: %#v", codes)
	}
}

func TestAtelierCanvasValidatesNarrativeEdgeDirections(t *testing.T) {
	item := creativePackage{
		Script:     map[string]any{"beats": []any{map[string]any{"id": "beat-1"}, map[string]any{"id": "beat-2"}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot-1"}}},
		AtelierCanvas: map[string]any{
			"schema":   atelierCanvasSchemaVersion,
			"viewport": map[string]any{"x": 0, "y": 0, "zoom": 1},
			"nodes": []any{
				map[string]any{"id": "beat-node-1", "ref_type": "script_beat", "ref_id": "beat-1", "x": 0, "y": 0},
				map[string]any{"id": "beat-node-2", "ref_type": "script_beat", "ref_id": "beat-2", "x": 300, "y": 0},
				map[string]any{"id": "shot-node-1", "ref_type": "shot", "ref_id": "shot-1", "x": 600, "y": 0},
			},
			"edges": []any{
				map[string]any{"id": "order-valid", "source_node_id": "beat-node-1", "target_node_id": "beat-node-2", "relation": "story_order"},
				map[string]any{"id": "depicts-valid", "source_node_id": "beat-node-2", "target_node_id": "shot-node-1", "relation": "depicts"},
				map[string]any{"id": "order-invalid", "source_node_id": "shot-node-1", "target_node_id": "beat-node-1", "relation": "story_order"},
				map[string]any{"id": "depicts-invalid", "source_node_id": "shot-node-1", "target_node_id": "beat-node-2", "relation": "depicts"},
			},
		},
	}
	codes := issueCodes(validateAtelierCanvas(t.TempDir(), item))
	for _, code := range []string{"CREATIVE_ATELIER_STORY_ORDER_INVALID", "CREATIVE_ATELIER_DEPICTS_INVALID"} {
		if !codes[code] {
			t.Fatalf("expected %s, got %#v", code, codes)
		}
	}
}

func TestAtelierCanvasProjectsResearchEvidenceWithoutCopyingSourceObjects(t *testing.T) {
	item := creativePackage{
		Research: map[string]any{"mode": "required", "sources": []any{
			map[string]any{"id": "source-east", "title": "EAST 实验通报", "publisher": "中科院合肥研究院", "published_at": "2025-01-20", "url": "https://example.test/east"},
			map[string]any{"id": "source-iter", "title": "ITER 聚变基础", "publisher": "ITER", "url": "https://example.test/iter"},
		}, "claims": []any{
			map[string]any{"id": "claim-record", "text": "EAST 将 1 亿摄氏度等离子体维持了 1066 秒。", "evidence_refs": []any{"source-east"}, "confidence": "high", "status": "verified"},
		}},
		AtelierCanvas: map[string]any{
			"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1},
			"nodes": []any{}, "edges": []any{},
		},
	}
	normalizeAtelierCanvas(&item)
	nodes := asMapSlice(item.AtelierCanvas["nodes"])
	edges := asMapSlice(item.AtelierCanvas["edges"])
	if len(nodes) != 3 || len(edges) != 1 {
		t.Fatalf("expected two source nodes, one claim node and one evidence edge; got nodes=%d edges=%d", len(nodes), len(edges))
	}
	sourceNode := findCanvasNode(nodes, "research_source", "source-east")
	claimNode := findCanvasNode(nodes, "research_claim", "claim-record")
	if sourceNode == nil || claimNode == nil {
		t.Fatalf("research objects were not projected: %#v", nodes)
	}
	objects := atelierObjects(t.TempDir(), item)
	sourceObject := asMap(objects["research_source:source-east"])
	claimObject := asMap(objects["research_claim:claim-record"])
	if sourceObject["label"] != "EAST 实验通报" || sourceObject["source_url"] != "https://example.test/east" {
		t.Fatalf("source projection should expose citation details: %#v", sourceObject)
	}
	if claimObject["detail"] != "EAST 将 1 亿摄氏度等离子体维持了 1066 秒。" || claimObject["confidence"] != "high" || claimObject["status"] != "verified" {
		t.Fatalf("claim projection should preserve the research fact and review state: %#v", claimObject)
	}
	if asString(edges[0]["source_node_id"]) != asString(sourceNode["id"]) || asString(edges[0]["target_node_id"]) != asString(claimNode["id"]) || asString(edges[0]["relation"]) != "supports" {
		t.Fatalf("evidence edge should point from source to claim: %#v", edges[0])
	}
	if issues := validateAtelierCanvas(t.TempDir(), item); len(issues) != 0 {
		t.Fatalf("projected research nodes and evidence edge should validate: %#v", issues)
	}

	claimNode["x"] = 2310.0
	claim := asMapSlice(asMap(item.Research)["claims"])[0]
	claim["evidence_refs"] = []any{"source-iter"}
	normalizeAtelierCanvas(&item)
	nodes = asMapSlice(item.AtelierCanvas["nodes"])
	edges = asMapSlice(item.AtelierCanvas["edges"])
	if len(nodes) != 3 || len(edges) != 1 || numberFloat(findCanvasNode(nodes, "research_claim", "claim-record")["x"]) != 2310 {
		t.Fatalf("reprojection should preserve layout and replace stale evidence edges: %#v", item.AtelierCanvas)
	}
	if asString(edges[0]["source_node_id"]) != asString(findCanvasNode(nodes, "research_source", "source-iter")["id"]) {
		t.Fatalf("evidence edge should follow the current research source reference: %#v", edges[0])
	}
}

func TestAtelierCanvasValidationDetectsStaleAndInvalidEdges(t *testing.T) {
	item := creativePackage{
		Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot-1"}}},
		AtelierCanvas: map[string]any{"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 9},
			"nodes": []any{
				map[string]any{"id": "node-1", "ref_type": "shot", "ref_id": "shot-missing", "x": 0, "y": 0},
				map[string]any{"id": "node-1", "ref_type": "unknown", "ref_id": "x", "x": 0, "y": 0},
				map[string]any{"id": "note-1", "ref_type": "note", "ref_id": "note-1", "x": 0, "y": 0, "metadata": map[string]any{}},
			},
			"edges": []any{
				map[string]any{"id": "e1", "source_node_id": "missing-a", "target_node_id": "missing-b", "relation": "bad"},
				map[string]any{"id": "e1", "source_node_id": "missing-a", "target_node_id": "missing-b", "relation": "bad"},
			},
		},
	}
	codes := issueCodes(validateAtelierCanvas(t.TempDir(), item))
	for _, code := range []string{"CREATIVE_ATELIER_ZOOM_INVALID", "CREATIVE_ATELIER_NODE_ID_DUPLICATE", "CREATIVE_ATELIER_NODE_STALE", "CREATIVE_ATELIER_NODE_TYPE_INVALID", "CREATIVE_ATELIER_LOCAL_NODE_EMPTY", "CREATIVE_ATELIER_EDGE_INVALID", "CREATIVE_ATELIER_EDGE_RELATION_INVALID", "CREATIVE_ATELIER_EDGE_DUPLICATE"} {
		if !codes[code] {
			t.Fatalf("expected %s, got %#v", code, codes)
		}
	}
}

func TestAtelierCanvasSchemaDocumentsNodeTypes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(pluginRoot(), "schemas", "atelier-canvas.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if schema["title"] == nil || schema["$schema"] == nil {
		t.Fatalf("atelier schema missing title/$schema: %#v", schema)
	}
	properties := asMap(schema["properties"])
	nodeItems := asMap(asMap(properties["nodes"])["items"])
	refTypes := asStringSlice(asMap(asMap(nodeItems["properties"])["ref_type"])["enum"])
	if !containsStringValue(refTypes, "script_beat") {
		t.Fatalf("atelier schema must document script_beat nodes: %#v", refTypes)
	}
	edgeItems := asMap(asMap(properties["edges"])["items"])
	relations := asStringSlice(asMap(asMap(edgeItems["properties"])["relation"])["enum"])
	for _, relation := range []string{"story_order", "depicts", "supports", "informs", "source_for", "profiled_as", "audited_by"} {
		if !containsStringValue(relations, relation) {
			t.Fatalf("atelier schema must document %s relations: %#v", relation, relations)
		}
	}
	for _, refType := range []string{"research_source", "research_claim", "source_manifest", "style_profile", "style_audit"} {
		if !containsStringValue(refTypes, refType) {
			t.Fatalf("atelier schema must document %s nodes: %#v", refType, refTypes)
		}
	}
}

func containsStringValue(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func TestAtelierCanvasFrameIsCanvasLocal(t *testing.T) {
	item := creativePackage{AtelierCanvas: map[string]any{
		"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1},
		"nodes": []any{map[string]any{"id": "frame-1", "ref_type": "frame", "ref_id": "frame-1", "x": 80, "y": 80, "width": 520, "height": 360, "metadata": map[string]any{"title": "第一幕"}}},
		"edges": []any{},
	}}
	if issues := validateAtelierCanvas(t.TempDir(), item); len(issues) != 0 {
		t.Fatalf("frame should be valid canvas-local node: %#v", issues)
	}
	objects := atelierObjects(t.TempDir(), item)
	if label := asString(asMap(objects["frame:frame-1"])["label"]); label != "第一幕" {
		t.Fatalf("frame should be projected with its label, got %q", label)
	}
}

func findCanvasNode(nodes []map[string]any, refType, refID string) map[string]any {
	for _, node := range nodes {
		if asString(node["ref_type"]) == refType && asString(node["ref_id"]) == refID {
			return node
		}
	}
	return nil
}

func TestAtelierStyleTransferTreatsUnlinkedSourceAsUnlinked(t *testing.T) {
	transfer, profile, audit := atelierSourceStyleTransferProjection(t.TempDir(), map[string]any{
		"sha256": strings.Repeat("a", 64),
	})
	if profile["state"] != "unlinked" || profile["state_label"] != "未关联风格画像" {
		t.Fatalf("a regular source without a style reference should remain unlinked: %#v", profile)
	}
	if audit["state"] != "unlinked" || audit["state_label"] != "尚未指定审查报告" {
		t.Fatalf("an absent audit ID should not be reported as an invalid artifact: %#v", audit)
	}
	if transfer["transfer_marker_label"] != "未登记风格参考" || transfer["profile_state"] != "unlinked" || transfer["audit_state"] != "unlinked" {
		t.Fatalf("an unlinked source should not imply a pending style-transfer decision: %#v", transfer)
	}
}

func TestAtelierCanvasProjectsStyleProfileAndAuditLineageReadOnly(t *testing.T) {
	root := t.TempDir()
	profileID, auditID, sourceID := "style-reference-01", "audit-reference-01-target-01", "src-reference-video"
	sourceHash := strings.Repeat("a", 64)
	manifestDir := filepath.Join(root, metadataDir, "sources", "manifests")
	if err := os.MkdirAll(manifestDir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{
		"schema": "himind.source-manifest.v1", "asset_id": sourceID, "kind": "video", "status": "ready",
		"source":    map[string]any{"type": "reference", "provider": "Example", "page_url": "https://example.com/reference"},
		"rights":    map[string]any{"status": "verified", "license": "CC-BY-4.0", "commercial_use": true},
		"integrity": map[string]any{"sha256": sourceHash},
		"reference": map[string]any{"reference_id": "ref-01", "style_profile_id": profileID, "originality_report_id": auditID, "transferable": false},
	}
	manifestPath := filepath.Join(manifestDir, sourceID+".json")
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(root, ".himind-media", "style-profiles", profileID, "style-profile.json")
	if err := writeJSON(profilePath, atelierTestStyleProfile(profileID, sourceHash)); err != nil {
		t.Fatal(err)
	}
	auditPath := filepath.Join(root, ".himind-media", "style-audits", auditID, "style-audit.json")
	if err := writeJSON(auditPath, atelierTestStyleAudit(auditID, profileID, "approved", false)); err != nil {
		t.Fatal(err)
	}
	manifestBefore, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	item := creativePackage{
		Production:    map[string]any{"required_assets": []any{sourceID}},
		AtelierCanvas: map[string]any{"schema": atelierCanvasSchemaVersion, "viewport": map[string]any{"x": 0, "y": 0, "zoom": 1}, "nodes": []any{}, "edges": []any{}},
	}
	normalizeAtelierCanvas(&item)
	projectAtelierSourceEdges(root, &item)
	projectAtelierStyleLineage(root, &item)

	nodes := asMapSlice(item.AtelierCanvas["nodes"])
	edges := asMapSlice(item.AtelierCanvas["edges"])
	sourceNode := findCanvasNode(nodes, "source_manifest", sourceID)
	profileNode := findCanvasNode(nodes, "style_profile", profileID)
	auditNode := findCanvasNode(nodes, "style_audit", auditID)
	if sourceNode == nil || profileNode == nil || auditNode == nil || len(edges) != 2 {
		t.Fatalf("expected a three-node style lineage, nodes=%#v edges=%#v", nodes, edges)
	}
	if asString(edges[0]["relation"]) != "profiled_as" || asString(edges[0]["source_node_id"]) != asString(sourceNode["id"]) || asString(edges[0]["target_node_id"]) != asString(profileNode["id"]) {
		t.Fatalf("source must point to its style profile: %#v", edges)
	}
	if asString(edges[1]["relation"]) != "audited_by" || asString(edges[1]["source_node_id"]) != asString(profileNode["id"]) || asString(edges[1]["target_node_id"]) != asString(auditNode["id"]) {
		t.Fatalf("profile must point to its audit report: %#v", edges)
	}
	objects := atelierObjects(root, item)
	sourceProjection := asMap(objects["source_manifest:"+sourceID])
	transfer := asMap(sourceProjection["style_transfer"])
	profile := asMap(objects["style_profile:"+profileID])
	audit := asMap(objects["style_audit:"+auditID])
	if transfer["source_hash_match"] != "match" || transfer["transfer_marker_label"] != "来源标记禁止迁移" {
		t.Fatalf("source hash and permission must remain separate facts: %#v", transfer)
	}
	if profile["state"] != "ready" || asInt(profile["transferable_rule_count"]) != 1 || len(asMapSlice(profile["non_transferable_rules"])) != 1 {
		t.Fatalf("style profile dimensions were not projected: %#v", profile)
	}
	if audit["state"] != "needs_review" || audit["decision"] != "approved" || asString(audit["target_profile_id"]) != "style-target-01" || audit["target_freshness"] != "unknown" {
		t.Fatalf("style audit fields were not projected: %#v", audit)
	}
	if issues := validateAtelierCanvas(root, item); len(issues) != 0 {
		t.Fatalf("projected style lineage should satisfy canvas validation: %#v", issues)
	}
	projectAtelierStyleLineage(root, &item)
	if countAtelierEdgesByRelation(item.AtelierCanvas, "profiled_as") != 1 || countAtelierEdgesByRelation(item.AtelierCanvas, "audited_by") != 1 {
		t.Fatalf("style lineage projection must be idempotent: %#v", item.AtelierCanvas["edges"])
	}
	manifestAfter, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(manifestAfter) != string(manifestBefore) {
		t.Fatal("canvas projection must not modify the SourceManifest")
	}
}

func TestAtelierStyleProjectionReportsMissingInvalidAndStaleArtifacts(t *testing.T) {
	root := t.TempDir()
	missing := atelierStyleProfileProjection(root, "style-missing")
	if missing["state"] != "missing" {
		t.Fatalf("missing profile should have a stable missing state: %#v", missing)
	}
	invalid := atelierStyleProfileProjection(root, "../outside")
	if invalid["state"] != "invalid" {
		t.Fatalf("unsafe profile id should be invalid without path traversal: %#v", invalid)
	}
	profileID, auditID := "style-current", "audit-stale"
	hash := strings.Repeat("c", 64)
	if err := writeJSON(filepath.Join(root, ".himind-media", "style-profiles", profileID, "style-profile.json"), atelierTestStyleProfile(profileID, hash)); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(root, ".himind-media", "style-audits", auditID, "style-audit.json"), atelierTestStyleAudit(auditID, "style-old", "approved", false)); err != nil {
		t.Fatal(err)
	}
	profile := atelierStyleProfileProjection(root, profileID)
	stale := atelierStyleAuditProjection(root, auditID, profileID, "match", true)
	if profile["state"] != "ready" || stale["state"] != "stale" || stale["state_label"] != "报告与当前来源不匹配" {
		t.Fatalf("profile mismatch should invalidate the audit: profile=%#v audit=%#v", profile, stale)
	}
	blocked := atelierStyleAuditProjection(root, auditID, "style-old", "mismatch", true)
	if blocked["state"] != "stale" {
		t.Fatalf("source hash mismatch takes precedence over an old report decision: %#v", blocked)
	}
	profileMissing := atelierStyleAuditProjection(root, auditID, "style-old", "unknown", false)
	if profileMissing["state"] != "stale" || profileMissing["state_label"] != "参考画像缺失，审计已失效" {
		t.Fatalf("audit must become stale when its reference profile is missing: %#v", profileMissing)
	}
}

func TestAtelierStyleAuditProjectionHonorsBlockedDecision(t *testing.T) {
	root := t.TempDir()
	auditID, profileID := "audit-blocked", "style-reference"
	if err := writeJSON(filepath.Join(root, ".himind-media", "style-audits", auditID, "style-audit.json"), atelierTestStyleAudit(auditID, profileID, "blocked", true)); err != nil {
		t.Fatal(err)
	}
	audit := atelierStyleAuditProjection(root, auditID, profileID, "match", true)
	if audit["state"] != "blocked" || !atelierBool(asMap(audit["identity_risk"])["blocked"]) {
		t.Fatalf("blocked identity audit must remain blocked in the canvas: %#v", audit)
	}
}

func TestAtelierStyleAuditProjectionDetectsChangedTargetVideo(t *testing.T) {
	root := t.TempDir()
	auditID, profileID := "audit-freshness", "style-reference"
	targetVideo := filepath.Join(root, "target.mp4")
	if err := os.WriteFile(targetVideo, []byte("target version one"), 0644); err != nil {
		t.Fatal(err)
	}
	targetHash, err := atelierFileSHA256(targetVideo)
	if err != nil {
		t.Fatal(err)
	}
	targetProfile := atelierTestStyleProfile("style-target-01", targetHash)
	targetProfilePath := filepath.Join(root, ".himind-media", "style-audits", auditID, "target-style-profile.json")
	if err := writeJSON(targetProfilePath, targetProfile); err != nil {
		t.Fatal(err)
	}
	report := atelierTestStyleAudit(auditID, profileID, "approved", false)
	report["target_video_path"] = "target.mp4"
	report["target_profile_path"] = filepath.ToSlash(filepath.Join(".himind-media", "style-audits", auditID, "target-style-profile.json"))
	if err := writeJSON(filepath.Join(root, ".himind-media", "style-audits", auditID, "style-audit.json"), report); err != nil {
		t.Fatal(err)
	}
	fresh := atelierStyleAuditProjection(root, auditID, profileID, "match", true)
	if fresh["state"] != "approved" || fresh["target_freshness"] != "match" {
		t.Fatalf("matching target video and profile should retain the audit: %#v", fresh)
	}
	if err := os.WriteFile(targetVideo, []byte("target version two"), 0644); err != nil {
		t.Fatal(err)
	}
	stale := atelierStyleAuditProjection(root, auditID, profileID, "match", true)
	if stale["state"] != "stale" || stale["target_freshness"] != "mismatch" || stale["target_freshness_label"] != "目标视频版本已变化" {
		t.Fatalf("changed target video must invalidate the old report: %#v", stale)
	}
}

func atelierTestStyleProfile(id, hash string) map[string]any {
	return map[string]any{
		"schema": atelierStyleProfileSchema, "id": id, "analyzer_version": "style-profile-test", "created_at": "2026-10-28T00:00:00Z",
		"source":  map[string]any{"path": "reference.mp4", "sha256": hash, "duration_seconds": 30.0, "width": 1920, "height": 1080, "aspect_ratio": "16:9"},
		"visual":  map[string]any{"mean_luma": 70.0, "contrast": 42.0, "saturation": 0.2, "palette": []any{map[string]any{"hex": "#102030", "share": 0.5}}, "luminance_key": "low-key", "saturation_level": "muted"},
		"editing": map[string]any{"cut_count": 8, "shot_count": 9, "median_shot_seconds": 3.5, "cuts_per_minute": 16.0, "pacing_curve_5s": []any{}},
		"dimensions": []any{
			map[string]any{"dimension": "visual.palette", "observed": "#102030", "rule": "沿用冷色层级", "confidence": 0.8, "transferable": true, "implementation": "色彩方案"},
			map[string]any{"dimension": "identity.logo", "observed": "品牌标识", "rule": "不可复制标识", "confidence": 0.9, "transferable": false, "implementation": "人工替换"},
		},
		"keyframes": []any{}, "confidence": 0.8, "notes": []any{"不含语义与音频分析"},
	}
}

func atelierTestStyleAudit(id, referenceProfileID, decision string, blocked bool) map[string]any {
	return map[string]any{
		"schema": atelierStyleAuditSchema, "id": id, "created_at": "2026-10-28T00:01:00Z",
		"reference_profile_id": referenceProfileID, "target_profile_id": "style-target-01",
		"reference_path":     "reference.mp4",
		"style_fidelity":     map[string]any{"score": 0.76, "status": "medium", "dimensions": []any{}},
		"content_similarity": map[string]any{"score": 0.14, "status": "low", "method": "test", "note": "original"},
		"identity_risk":      map[string]any{"score": 0.82, "status": map[bool]string{true: "high", false: "low"}[blocked], "flags": []any{"identity"}, "blocked": blocked, "note": "检查身份风险"},
		"decision":           decision, "blockers": []any{}, "warnings": []any{},
		"transferable_rules": []any{"沿用色彩层级"}, "non_transferable_elements": []any{"品牌标识"},
		"manual_review_required": decision != "approved",
	}
}

func TestAtelierCanvasProjectsCharacterAsVersionedDomainReference(t *testing.T) {
	item := creativePackage{Characters: map[string]any{"items": []any{map[string]any{
		"id": "char-lin", "library_character_id": "char-lin", "name": "林澈", "role": "主角", "status": "approved",
		"character_library_snapshot": map[string]any{"character_id": "char-lin", "revision": 4},
		"coverage":                   map[string]any{"percent": 100, "state": "consistent", "approved_views": []any{"front", "side", "three_quarter", "back"}, "missing_views": []any{}},
		"views": []any{
			map[string]any{"view": "front", "path": "assets/lin-front.jpg", "mime_type": "image/jpeg", "status": "approved", "asset_id": "asset-lin"},
			map[string]any{"view": "side", "path": "assets/lin-side.jpg", "mime_type": "image/jpeg", "status": "approved"},
		},
		"license": map[string]any{"type": "original", "commercial_use": true},
	}}}}
	objects := atelierObjects(t.TempDir(), item)
	character := asMap(objects["character:char-lin"])
	if asString(character["label"]) != "林澈" || asInt(character["revision"]) != 4 {
		t.Fatalf("character projection lost identity/version: %#v", character)
	}
	media := asMap(character["media"])
	if asString(media["state"]) != "ready" || asString(media["preview_path"]) != "assets/lin-front.jpg" || asString(media["version_label"]) != "v4" {
		t.Fatalf("character projection lost cover/version: %#v", media)
	}
	if asInt(asMap(character["coverage"])["percent"]) != 100 {
		t.Fatalf("character projection lost view coverage: %#v", character)
	}
}
