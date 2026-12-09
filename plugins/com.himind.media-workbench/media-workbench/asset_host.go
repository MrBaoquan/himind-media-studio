package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// The injectable loader lets domain tests supply folder fixtures. Production
// has no local discovery fallback and never replaces a failed host response.
var loadAssetPacks = loadHostAssetPacks

func loadHostAssetPacks(root string) ([]assetPack, error) {
	input := map[string]any{}
	if root != "" {
		input["workspace_root"] = root
	}
	result, err := invokeHostCapability("asset.pack.list", input)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(result["items"])
	if err != nil {
		return nil, err
	}
	var packs []assetPack
	if err := json.Unmarshal(data, &packs); err != nil {
		return nil, err
	}
	return packs, nil
}

// Compatibility adapter: generic ownership belongs to the host, while current
// redistribution rights remain checked by this domain before packaging.
func hostAssetRequest(operation string, in requestInput) (any, *himindjsonrpc.Error) {
	input := map[string]any{}
	if in.WorkspaceRoot != "" {
		input["workspace_root"] = in.WorkspaceRoot
	}
	if operation == "list" {
		if in.TypeFilter != "" {
			input["type_filter"] = in.TypeFilter
		}
	} else if operation == "install" {
		input["package_path"] = in.PackagePath
		if in.PackID != "" {
			input["pack_id"] = in.PackID
		}
		if in.Version != "" {
			input["version"] = in.Version
		}
		if in.ContentSHA256 != "" {
			input["content_sha256"] = in.ContentSHA256
		}
		if in.PackageSHA256 != "" {
			input["package_sha256"] = in.PackageSHA256
		}
	} else if operation != "catalog.list" {
		input["pack_id"] = strings.TrimSpace(in.PackID)
		input["version"] = strings.TrimSpace(in.Version)
		if in.ContentSHA256 != "" {
			input["content_sha256"] = in.ContentSHA256
		}
		if operation == "catalog.install" && in.PackageSHA256 != "" {
			input["package_sha256"] = in.PackageSHA256
		}
		if operation != "catalog.install" {
			// Legacy APIs allowed an omitted version. Choose the host's newest
			// version once, then forward an exact version and digest.
			if in.Version == "" {
				found, err := invokeHostCapability("asset.pack.versions", map[string]any{"workspace_root": in.WorkspaceRoot, "pack_id": in.PackID})
				if err != nil {
					return nil, himindjsonrpc.InternalError(err.Error())
				}
				items := asMapSlice(found["items"])
				if len(items) == 0 {
					return nil, himindjsonrpc.InvalidParams("素材包不存在")
				}
				input["version"] = asString(items[0]["version"])
			}
			described, err := invokeHostCapability("asset.pack.describe", input)
			if err != nil {
				return nil, himindjsonrpc.InternalError(err.Error())
			}
			packMap := asMap(described["pack"])
			input["content_sha256"] = packMap["content_sha256"]
			if operation == "read" {
				input["resource_id"] = in.ResourceID
			}
			if operation == "package" {
				root, rootErr := workspace(in.WorkspaceRoot)
				if rootErr != nil {
					return nil, himindjsonrpc.InvalidParams(rootErr.Error())
				}
				var pack assetPack
				data, _ := json.Marshal(packMap)
				if err := json.Unmarshal(data, &pack); err != nil {
					return nil, himindjsonrpc.InternalError(err.Error())
				}
				if blockers := sourceRightsBlockers(root, sourceManifestRefsFromAssetPack(pack), sourcePermissionRedistribution, false); len(blockers) > 0 {
					return map[string]any{"valid": false, "state": "blocked", "issues": blockers}, nil
				}
				rights, err := assetPackageSourceRights(root, pack)
				if err != nil {
					return nil, himindjsonrpc.InternalError(err.Error())
				}
				if len(rights) > 0 {
					input["source_rights"] = rights
				}
				input["output"] = firstNonEmpty(in.Output, fmt.Sprintf("dist/asset-packages/%s-%s.hmpack", pack.ID, pack.Version))
			}
		}
	}
	result, err := invokeHostCapability("asset.pack."+operation, input)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	// Browsing exposes reusable packages. Explicit version lookups continue
	// to resolve the immutable versions already referenced by projects.
	for op, key := range map[string]string{"list": "items", "catalog.list": "assets"} {
		if operation != op {
			continue
		}
		if _, exists := result[key]; !exists {
			break
		}
		packs := asMapSlice(result[key])
		visible := make([]map[string]any, 0, len(packs))
		for _, pack := range packs {
			if !creationHasProjectSample(creationEntry{creationRef: creationRef{PackID: asString(pack["id"]), Version: asString(pack["version"])}}) {
				visible = append(visible, pack)
			}
		}
		result[key] = visible
		if _, exists := result["total"]; exists {
			result["total"] = len(visible)
		}
		break
	}
	if operation == "package" {
		result["valid"] = true
	}
	return result, nil
}
