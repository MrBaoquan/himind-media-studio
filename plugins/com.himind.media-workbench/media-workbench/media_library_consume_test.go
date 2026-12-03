package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func stubMediaLibraryConsume(t *testing.T, source, library, entry string) *map[string]int {
	t.Helper()
	old := mediaLibraryConsume
	t.Cleanup(func() { mediaLibraryConsume = old })
	hash, err := fileSHA256(source)
	if err != nil {
		t.Fatal(err)
	}
	fixed := map[string]any{"schema": "himind.media-asset-ref.v1", "catalog_id": "catalog1", "library_id": library, "asset_id": "stable-asset", "version_id": "version1", "file_id": "file1", "role": "original", "content_digest": map[string]any{"algorithm": "sha256", "value": hash}}
	calls := map[string]int{}
	mediaLibraryConsume = func(cap string, in map[string]any) (map[string]any, error) {
		calls[cap]++
		switch cap {
		case "media-library.asset.get":
			return map[string]any{"ref": fixed, "entry_id": entry, "hash_state": "verified", "kind": "image", "title": "角色参考图"}, nil
		case "media-library.asset.resolve":
			return map[string]any{"ref": fixed, "path": source}, nil
		case "media-library.asset.materialize":
			target := filepath.Join(asString(in["workspace_root"]), filepath.FromSlash(asString(in["relative_path"])))
			data, e := os.ReadFile(source)
			if e != nil {
				return nil, e
			}
			if e = os.MkdirAll(filepath.Dir(target), 0755); e != nil {
				return nil, e
			}
			if e = os.WriteFile(target, data, 0644); e != nil {
				return nil, e
			}
			return map[string]any{"materialization_id": "materialize1", "ref": fixed, "path": target, "sha256": hash, "license_snapshot": map[string]any{"name": "CC BY 4.0", "authorization": "unknown"}}, nil
		case "media-library.asset.usage.record":
			return map[string]any{"state": "recorded"}, nil
		}
		return nil, fmt.Errorf("unexpected capability %s", cap)
	}
	return &calls
}

func TestMediaLibraryImportIgnoresUIPathAndRetriesUsageWithoutRematerializing(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(t.TempDir(), "trusted.png")
	if err := os.WriteFile(source, []byte("trusted original"), 0644); err != nil {
		t.Fatal(err)
	}
	calls := stubMediaLibraryConsume(t, source, "library1", "entry1")
	host := mediaLibraryConsume
	usageOffline := true
	mediaLibraryConsume = func(cap string, in map[string]any) (map[string]any, error) {
		if cap == "media-library.asset.usage.record" && usageOffline {
			return nil, fmt.Errorf("offline")
		}
		return host(cap, in)
	}
	input := requestInput{WorkspaceRoot: root, ProjectID: "project1", Path: "forged-not-existing.png", ExternalAssetRef: &externalAssetRef{SourceLibraryID: "library1", SourceAssetID: "entry1", LicenseName: "forged license", RedistributionAllowed: true}}
	result, rpcErr := artifactRegisterCapability(input)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := asMap(result)
	if payload["usage_state"] != "pending" {
		t.Fatal("usage failure was not persisted", payload)
	}
	artifacts := projectArtifacts(root, "project1")
	if len(artifacts) != 1 {
		t.Fatal(artifacts)
	}
	item := artifacts[0]
	if item.ExternalAssetRef.LicenseName != "CC BY 4.0" || item.ExternalAssetRef.RedistributionAllowed {
		t.Fatal("trusted UI rights assertion")
	}
	usageOffline = false
	if _, rpcErr = artifactRegisterCapability(input); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if (*calls)["media-library.asset.materialize"] != 1 {
		t.Fatal("usage retry recopied media")
	}
	artifacts = projectArtifacts(root, "project1")
	if artifacts[0].ExternalAssetRef.UsageState != "recorded" {
		t.Fatal("usage retry not recorded")
	}
	if err := os.WriteFile(item.Path, []byte("edited project source"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr = artifactRegisterCapability(input); rpcErr == nil {
		t.Fatal("edited project copy was silently replaced")
	}
}
