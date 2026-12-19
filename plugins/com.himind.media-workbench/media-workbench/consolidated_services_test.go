package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVoicePreviewCacheIsDeterministicAndRejectsTampering(t *testing.T) {
	root := t.TempDir()
	rate, volume, speed := 4, 100, 1.1
	in := requestInput{
		VoiceProvider: "agent:fish-audio", Voice: "voice-1", VoiceModel: "s2.1-pro-free",
		VoiceLicense: "Fish Audio provider terms", VoiceRate: &rate, VoiceVolume: &volume,
		VoiceSpeed: &speed, VoiceFormat: "wav",
		Value: map[string]any{"text": "你好，试听。", "preview": true},
	}
	path, metadataPath, err := voicePreviewCachePaths(root, in, in.VoiceProvider, "你好，试听。")
	if err != nil {
		t.Fatal(err)
	}
	samePath, sameMetadataPath, err := voicePreviewCachePaths(root, in, in.VoiceProvider, "你好，试听。")
	if err != nil {
		t.Fatal(err)
	}
	if path != samePath || metadataPath != sameMetadataPath {
		t.Fatal("identical preview requests must share one cache entry")
	}
	otherPath, _, err := voicePreviewCachePaths(root, in, in.VoiceProvider, "换一句试听。")
	if err != nil {
		t.Fatal(err)
	}
	if path == otherPath {
		t.Fatal("different preview text must not reuse the same cache entry")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("cached-audio"), 0644); err != nil {
		t.Fatal(err)
	}
	hash, err := fileSHA256(path)
	if err != nil {
		t.Fatal(err)
	}
	clip := voiceClip{Text: "你好，试听。", Path: workspaceRelativePath(root, path), Provider: in.VoiceProvider, Voice: in.Voice, SHA256: hash}
	if err := saveVoicePreviewCache(path, metadataPath, clip); err != nil {
		t.Fatal(err)
	}
	loaded, ok := loadVoicePreviewCache(path, metadataPath)
	if !ok || loaded.SHA256 != hash {
		t.Fatalf("expected cache hit, got %+v ok=%v", loaded, ok)
	}
	if err := os.WriteFile(path, []byte("tampered"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadVoicePreviewCache(path, metadataPath); ok {
		t.Fatal("tampered preview audio must not be served from cache")
	}
}

func TestProjectSourceRegistrationAndLibraryAdoptionPreserveRights(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "assets", "city-night.mp4")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("real source bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	hash, _ := fileSHA256(path)
	doc := validSourceManifestDoc()
	doc["asset_id"] = "src-city-night"
	asMap(doc["integrity"])["sha256"] = hash
	asMap(doc["integrity"])["size_bytes"] = float64(len("real source bytes"))
	asMap(doc["rights"])["permissions"] = map[string]any{"project_draft_use": "allowed", "public_output": "denied", "cross_project_reuse": "unknown", "asset_redistribution": "denied"}
	doc["reference"] = map[string]any{"style_profile_id": "style-test", "transferable": false}
	registered, rpcErr := registerProjectSource(requestInput{WorkspaceRoot: root, Document: doc})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	ref := asString(asMap(registered)["source_manifest_ref"])
	if ref == "" {
		t.Fatal("source not registered", registered)
	}
	if _, rpcErr = registerProjectSource(requestInput{WorkspaceRoot: root, Document: doc}); rpcErr != nil {
		t.Fatal("idempotent registration failed", rpcErr)
	}
	changed, _ := cloneMap(doc)
	asMap(changed["usage"])["purpose"] = "changed"
	if _, rpcErr = registerProjectSource(requestInput{WorkspaceRoot: root, Document: changed}); rpcErr == nil {
		t.Fatal("existing source overwritten")
	}
	old := deliveryMediaLibraryAdopt
	t.Cleanup(func() { deliveryMediaLibraryAdopt = old })
	called := 0
	deliveryMediaLibraryAdopt = func(id string, input map[string]any) (map[string]any, error) {
		called++
		items := asMapSlice(input["items"])
		if id != "media-library.asset.adopt" || len(items) != 1 {
			t.Fatal("wrong library route", id, input)
		}
		item := items[0]
		manifest := asMap(item["manifest"])
		if asBool(item["redistribution_allowed"]) || sourcePermissionState(manifest, sourcePermissionPublicOutput) != "denied" || asString(asMap(manifest["usage"])["project_id"]) != "project-001" || asString(asMap(manifest["reference"])["style_profile_id"]) != "style-test" {
			t.Fatal("rights or usage lost", item)
		}
		return map[string]any{"saved": []any{map[string]any{"id": "asset"}}}, nil
	}
	if _, rpcErr = adoptProjectSource(requestInput{WorkspaceRoot: root, SourceManifestRef: ref, LibraryID: "library"}); rpcErr != nil || called != 1 {
		t.Fatal("adoption failed", rpcErr)
	}
	if err := os.WriteFile(path, []byte("changed bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr = adoptProjectSource(requestInput{WorkspaceRoot: root, SourceManifestRef: ref, LibraryID: "library"}); rpcErr == nil || called != 1 {
		t.Fatal("changed source reached library")
	}
}
