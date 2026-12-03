package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// Media-library owns acquisition and storage. The project retains its original
// rights scopes, transformations and references as an intact source manifest.
func registerProjectSource(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	doc, err := cloneMap(in.Document)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	id := strings.TrimSpace(asString(doc["asset_id"]))
	if !idPattern.MatchString(id) {
		return nil, himindjsonrpc.InvalidParams("invalid source asset_id")
	}
	if issues := validateSourceManifest(doc); len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues}, nil
	}
	path, err := workspaceFile(root, asString(doc["path"]))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	hash, err := fileSHA256(path)
	if err != nil || hash != strings.ToLower(asString(asMap(doc["integrity"])["sha256"])) {
		return nil, himindjsonrpc.InvalidParams("source file does not match manifest integrity")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || float64(info.Size()) != numberFloat(asMap(doc["integrity"])["size_bytes"]) {
		return nil, himindjsonrpc.InvalidParams("source size does not match manifest integrity")
	}
	ref := filepath.ToSlash(filepath.Join(metadataDir, "sources", "manifests", id+".json"))
	unlock := lockSourceManifestWrite(filepath.Join(root, filepath.FromSlash(ref)))
	defer unlock()
	var existing map[string]any
	if err = readJSON(filepath.Join(root, filepath.FromSlash(ref)), &existing); err == nil {
		if !reflect.DeepEqual(existing, doc) {
			return nil, himindjsonrpc.InvalidParams("source identity already exists with different metadata; register a new source revision")
		}
	} else if !os.IsNotExist(err) {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err = writeJSON(filepath.Join(root, filepath.FromSlash(ref)), doc); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "registered", "source_manifest_ref": ref, "manifest": doc}, nil
}

func adoptProjectSource(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil || strings.TrimSpace(in.LibraryID) == "" {
		return nil, himindjsonrpc.InvalidParams("existing workspace and library_id are required")
	}
	doc, err := loadAtelierSourceManifest(root, in.SourceManifestRef)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if issues := validateSourceManifest(doc); len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues}, nil
	}
	verified, err := verifyAtelierSourceFile(root, in.SourceManifestRef)
	if err != nil || asString(verified["state"]) != "verified" {
		return nil, himindjsonrpc.InvalidParams("source integrity must be verified before library adoption")
	}
	source, rights := asMap(doc["source"]), asMap(doc["rights"])
	path, err := workspaceFile(root, asString(doc["path"]))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	request := map[string]any{"library_id": in.LibraryID, "mode": "copy", "actor": "media-workbench", "items": []any{map[string]any{"local_path": path, "kind": asString(doc["kind"]), "title": filepath.Base(path), "provider": asString(source["provider"]), "provider_id": asString(doc["asset_id"]), "source_url": asString(source["url"]), "author": asString(source["author"]), "license_name": asString(rights["license"]), "license_url": asString(rights["license_url"]), "redistribution_allowed": sourcePermissionState(doc, sourcePermissionRedistribution) == "allowed", "idempotency_key": fmt.Sprintf("source/%s/%s", asString(doc["asset_id"]), asString(asMap(doc["integrity"])["sha256"])), "origin_type": "import", "manifest": doc}}}
	result, err := deliveryMediaLibraryAdopt("media-library.asset.adopt", request)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return result, nil
}
