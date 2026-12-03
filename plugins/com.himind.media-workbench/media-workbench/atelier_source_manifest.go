package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type sourceManifestWriteLock struct {
	mutex sync.Mutex
	refs  int
}

var sourceManifestWriteLocks = struct {
	sync.Mutex
	byPath map[string]*sourceManifestWriteLock
}{byPath: make(map[string]*sourceManifestWriteLock)}

func lockSourceManifestWrite(path string) func() {
	key, err := filepath.Abs(path)
	if err != nil {
		key = filepath.Clean(path)
	}
	key = filepath.Clean(key)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}

	sourceManifestWriteLocks.Lock()
	entry := sourceManifestWriteLocks.byPath[key]
	if entry == nil {
		entry = &sourceManifestWriteLock{}
		sourceManifestWriteLocks.byPath[key] = entry
	}
	entry.refs++
	sourceManifestWriteLocks.Unlock()

	entry.mutex.Lock()
	return func() {
		entry.mutex.Unlock()
		sourceManifestWriteLocks.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(sourceManifestWriteLocks.byPath, key)
		}
		sourceManifestWriteLocks.Unlock()
	}
}

func atelierSourceManifestRefs(item creativePackage) []string {
	refs := make([]string, 0)
	seen := map[string]bool{}
	add := func(value any, allowPath bool) {
		ref := strings.TrimSpace(asString(value))
		if ref == "" || seen[ref] {
			return
		}
		isID := strings.HasPrefix(ref, "src-")
		isPath := allowPath && strings.HasSuffix(strings.ToLower(ref), ".json")
		if !isID && !isPath {
			return
		}
		seen[ref] = true
		refs = append(refs, ref)
	}

	production := asMap(item.Production)
	for _, ref := range asStringSlice(production["required_assets"]) {
		add(ref, false)
	}
	add(asMap(production["data"])["source_asset_id"], false)
	for _, anchor := range asMapSlice(asMap(item.AssetAnchors)["items"]) {
		add(anchor["source_manifest_ref"], true)
	}
	for _, asset := range asMapSlice(asMap(item.Assets)["items"]) {
		add(asset["source_manifest_ref"], true)
	}
	return refs
}

func atelierSourceManifestPath(root, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "src-") {
		if len(ref) <= len("src-") {
			return "", fmt.Errorf("invalid source id")
		}
		for _, char := range ref[len("src-"):] {
			if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
				return "", fmt.Errorf("invalid source id")
			}
		}
		return filepath.Join(root, metadataDir, "sources", "manifests", ref+".json"), nil
	}
	if !strings.HasSuffix(strings.ToLower(ref), ".json") {
		return "", fmt.Errorf("source manifest ref must be an id or workspace JSON path")
	}
	return workspaceFile(root, ref)
}

func loadAtelierSourceManifest(root, ref string) (map[string]any, error) {
	path, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := readJSON(path, &doc); err != nil {
		return nil, err
	}
	if strings.TrimSpace(asString(doc["schema"])) != "himind.source-manifest.v1" {
		return nil, fmt.Errorf("unsupported source manifest schema")
	}
	return doc, nil
}

func atelierSourceKindLabel(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "video":
		return "视频"
	case "image":
		return "图片"
	case "audio", "music":
		return "音频"
	case "sfx":
		return "音效"
	case "font":
		return "字体"
	case "data":
		return "数据"
	case "model":
		return "模型"
	case "document":
		return "文档"
	default:
		return firstNonEmpty(kind, "素材")
	}
}

func atelierSourceManifestProjection(root, ref string) map[string]any {
	base := map[string]any{
		"source_manifest_ref":    ref,
		"state":                  "missing",
		"state_label":            "来源记录缺失",
		"label":                  "来源记录缺失",
		"subtitle":               "没有找到对应的来源记录",
		"validation_issues":      []any{},
		"validation_issue_count": 0,
		"permissions":            sourcePermissionStates(nil),
		"media": map[string]any{
			"state": "missing", "kind": "file", "version_label": "来源记录",
			"source_manifest_ref": ref, "status_label": "来源记录缺失", "source_label": ref,
		},
	}
	doc, err := loadAtelierSourceManifest(root, ref)
	if err != nil {
		state, label := "invalid", "来源记录无法读取"
		if path, pathErr := atelierSourceManifestPath(root, ref); pathErr == nil && errors.Is(err, os.ErrNotExist) {
			state, label = "missing", "来源记录缺失"
			if _, statErr := os.Stat(path); statErr == nil {
				state, label = "invalid", "来源记录无法读取"
			}
		}
		base["state"], base["state_label"], base["label"], base["subtitle"] = state, label, label, "检查来源文件与格式"
		media := asMap(base["media"])
		media["state"], media["status_label"] = "unavailable", label
		return base
	}

	source := asMap(doc["source"])
	rights := asMap(doc["rights"])
	integrity := asMap(doc["integrity"])
	usage := asMap(doc["usage"])
	issues := validateSourceManifest(doc)
	kind := asString(doc["kind"])
	mediaKind := atelierAssetMediaKind(kind, asString(doc["path"]))
	provider := strings.TrimSpace(asString(source["provider"]))
	author := strings.TrimSpace(asString(source["author"]))
	rightsStatus := strings.ToLower(strings.TrimSpace(asString(rights["status"])))
	manifestStatus := strings.ToLower(strings.TrimSpace(asString(doc["status"])))
	state, stateLabel := "registered", "已登记"
	switch {
	case manifestStatus == "blocked":
		state, stateLabel = "blocked", "来源已阻断"
	case manifestStatus == "archived":
		state, stateLabel = "blocked", "来源已归档"
	case rightsStatus == "restricted":
		state, stateLabel = "restricted", "用途受限"
	case len(issues) > 0:
		state, stateLabel = "needs_review", "待补信息"
	case rightsStatus == "verified":
		state, stateLabel = "verified", "许可已核验"
	case rightsStatus == "declared":
		state, stateLabel = "declared", "已登记，待核验"
	case rightsStatus == "unknown":
		state, stateLabel = "needs_review", "许可待确认"
	}

	path := strings.TrimSpace(asString(doc["path"]))
	mediaState, previewPath := "missing", ""
	if path != "" {
		resolved, pathErr := workspaceFile(root, path)
		if pathErr != nil {
			mediaState = "unavailable"
		} else if _, statErr := os.Stat(resolved); statErr != nil {
			mediaState = "unavailable"
		} else {
			mediaState, previewPath = "ready", path
		}
	}
	sourceLabel := firstNonEmpty(provider, asString(source["type"]), "来源未登记")
	if author != "" {
		sourceLabel += " · " + author
	}
	media := map[string]any{
		"state": mediaState, "kind": mediaKind, "path": path, "preview_path": previewPath,
		"version_label": "来源记录", "status": state, "status_label": stateLabel,
		"source_label": sourceLabel, "source_manifest_ref": ref,
		"media_duration_seconds": numberFloat(integrity["duration_seconds"]),
		"duration_label":         atelierMediaDurationLabel(numberFloat(integrity["duration_seconds"]), 0),
		"duration_title":         atelierMediaDurationTitle(numberFloat(integrity["duration_seconds"]), 0),
	}

	base["state"], base["state_label"] = state, stateLabel
	base["label"] = firstNonEmpty(provider, "来源素材") + " · " + atelierSourceKindLabel(kind)
	subtitle := firstNonEmpty(provider, asString(source["type"]), "来源记录")
	if license := strings.TrimSpace(asString(rights["license"])); license != "" {
		subtitle += " · " + license
	}
	base["subtitle"] = subtitle + " · " + stateLabel
	base["kind"], base["kind_label"] = kind, atelierSourceKindLabel(kind)
	base["source_type"], base["provider"], base["author"] = asString(source["type"]), provider, author
	base["source_url"], base["page_url"], base["path"] = asString(source["url"]), asString(source["page_url"]), path
	base["manifest_status"], base["rights_status"] = asString(doc["status"]), asString(rights["status"])
	base["permissions"] = sourcePermissionStates(doc)
	base["license"], base["license_url"] = asString(rights["license"]), asString(rights["license_url"])
	base["commercial_use"], base["attribution_required"] = rights["commercial_use"], rights["attribution_required"]
	base["attribution"] = asString(rights["attribution"])
	base["usage_purpose"], base["usage_project_id"] = asString(usage["purpose"]), asString(usage["project_id"])
	base["usage_shot_ids"], base["transformations"] = asStringSlice(usage["shot_ids"]), asStringSlice(usage["transformations"])
	base["usage_notes"] = asString(usage["notes"])
	base["sha256"], base["size_bytes"], base["mime"] = asString(integrity["sha256"]), integrity["size_bytes"], asString(integrity["mime"])
	base["width"], base["height"], base["duration_seconds"] = integrity["width"], integrity["height"], integrity["duration_seconds"]
	base["validation_issues"], base["validation_issue_count"], base["media"] = issues, len(issues), media
	return base
}
