package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const assetAnchorSchemaVersion = "himind.video.asset-anchor.v1"

// validateAssetAnchors keeps anchors as semantic constraints over existing
// assets. It deliberately does not copy creative content or media metadata
// into the anchor itself.
func validateAssetAnchors(root string, item creativePackage, shots []map[string]any) []map[string]any {
	issues := make([]map[string]any, 0)
	doc := asMap(item.AssetAnchors)
	if schema := strings.TrimSpace(asString(doc["schema"])); schema != "" && schema != assetAnchorSchemaVersion {
		issues = append(issues, issue("CREATIVE_ASSET_ANCHORS_SCHEMA_INVALID", "asset_anchors.schema", "资产锚点 schema 必须是 "+assetAnchorSchemaVersion, "使用当前 schema"))
	}
	anchors := asMapSlice(doc["items"])
	assetsByID := map[string]map[string]any{}
	for _, asset := range asMapSlice(asMap(item.Assets)["items"]) {
		if id := strings.TrimSpace(asString(asset["id"])); id != "" {
			assetsByID[id] = asset
		}
	}
	anchorIDs := map[string]bool{}
	continuityKeys := map[string]string{}
	now := time.Now().UTC()
	for index, anchor := range anchors {
		path := fmt.Sprintf("asset_anchors.items[%d]", index)
		id := strings.TrimSpace(asString(anchor["id"]))
		if id == "" {
			issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_ID_MISSING", path+".id", fmt.Sprintf("资产锚点 #%d 缺少 id", index+1), "补充 anchor.id"))
		} else if anchorIDs[id] {
			issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_ID_DUPLICATE", path+".id", "资产锚点 id 重复: "+id, "修正 anchor.id"))
		} else {
			anchorIDs[id] = true
		}
		anchorType := strings.ToLower(strings.TrimSpace(asString(anchor["anchor_type"])))
		switch anchorType {
		case "character", "location", "prop", "style":
		default:
			issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_TYPE_INVALID", path+".anchor_type", "资产锚点类型必须是 character/location/prop/style", "修正 anchor_type"))
		}
		name := strings.TrimSpace(asString(anchor["name"]))
		if name == "" {
			issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_NAME_MISSING", path+".name", "资产锚点缺少名称: "+id, "补充 anchor.name"))
		}
		status := strings.ToLower(strings.TrimSpace(asString(anchor["status"])))
		switch status {
		case "draft", "approved", "locked":
		default:
			issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_STATUS_INVALID", path+".status", "资产锚点状态必须是 draft/approved/locked", "修正 anchor.status"))
		}
		canonical := asStringSlice(anchor["canonical_asset_ids"])
		if len(canonical) == 0 && (status == "approved" || status == "locked") {
			issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_CANONICAL_MISSING", path+".canonical_asset_ids", "已确认的资产锚点必须关联至少一个 canonical asset: "+id, "关联角色/场景/道具或风格参考资产"))
		}
		for _, assetID := range canonical {
			if _, ok := assetsByID[assetID]; !ok {
				issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_ASSET_MISSING", path+".canonical_asset_ids", "资产锚点引用了不存在的资产: "+assetID, "修正 canonical_asset_ids"))
			}
		}
		if status == "approved" || status == "locked" {
			sourceRef := strings.TrimSpace(asString(anchor["source_manifest_ref"]))
			if sourceRef == "" {
				issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_SOURCE_MISSING", path+".source_manifest_ref", "已确认的资产锚点缺少来源台账: "+id, "关联 SourceManifest"))
			} else if !validAssetAnchorSourceManifest(root, sourceRef) {
				issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_SOURCE_INVALID", path+".source_manifest_ref", "资产锚点来源台账不存在或不可用: "+sourceRef, "修正 source_manifest_ref"))
			}
			constraints := asMap(anchor["constraints"])
			if len(asStringSlice(constraints["must_keep"])) == 0 {
				issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_CONSTRAINTS_MISSING", path+".constraints.must_keep", "已确认的资产锚点必须声明必须保持的内容: "+id, "补充 constraints.must_keep"))
			}
			for _, assetID := range canonical {
				asset, ok := assetsByID[assetID]
				if !ok {
					continue
				}
				for _, key := range []string{"source", "license", "sha256"} {
					if strings.TrimSpace(asString(asset[key])) == "" {
						issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_ASSET_PROVENANCE_MISSING", path+".canonical_asset_ids", "已确认锚点关联的资产缺少 "+key+": "+assetID, "补齐 asset."+key))
					}
				}
			}
		}
		if expiresAt := strings.TrimSpace(asString(anchor["expires_at"])); expiresAt != "" {
			expiry, err := time.Parse(time.RFC3339, expiresAt)
			if err != nil {
				issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_EXPIRY_INVALID", path+".expires_at", "expires_at 必须是 RFC3339 时间: "+expiresAt, "修正 expires_at"))
			} else if !expiry.After(now) {
				issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_EXPIRED", path+".expires_at", "资产锚点已过期: "+id, "更新锚点或来源"))
			}
		}
		if status == "approved" || status == "locked" {
			key := strings.ToLower(strings.TrimSpace(asString(anchor["continuity_key"])))
			if key == "" {
				key = anchorType + ":" + strings.ToLower(name)
			}
			if previous, ok := continuityKeys[key]; ok {
				issues = append(issues, issue("CREATIVE_ASSET_ANCHOR_CONFLICT", path+".continuity_key", "资产锚点连续性键冲突: "+previous+" / "+id, "合并重复锚点或修改 continuity_key"))
			} else {
				continuityKeys[key] = id
			}
		}
	}
	for _, shot := range shots {
		shotID := firstNonEmpty(asString(shot["id"]), "未命名镜头")
		for _, anchorID := range asStringSlice(shot["anchor_ids"]) {
			if !anchorIDs[anchorID] {
				issues = append(issues, issue("CREATIVE_SHOT_ANCHOR_MISSING", "storyboard", "镜头 "+shotID+" 引用了不存在的资产锚点: "+anchorID, "修正 shot.anchor_ids"))
			}
		}
	}
	return issues
}

func validAssetAnchorSourceManifest(root, ref string) bool {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return false
	}
	var path string
	var err error
	if strings.HasPrefix(ref, "src-") {
		path = filepath.Join(root, metadataDir, "sources", "manifests", ref+".json")
	} else {
		path, err = workspaceFile(root, ref)
		if err != nil {
			return false
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false
	}
	if strings.TrimSpace(asString(doc["schema"])) != "himind.source-manifest.v1" {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(asString(doc["status"])))
	return status == "" || status == "ready"
}
