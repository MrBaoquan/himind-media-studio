package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestConsolidatedAudioRequestsMatchServiceContracts(t *testing.T) {
	data, err := os.ReadFile("../../com.himind.audio-production/audio-production/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Capabilities []struct {
			ID     string `json:"id"`
			Schema struct {
				Properties map[string]any `json:"properties"`
			} `json:"input_schema"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	contracts := map[string]map[string]any{}
	for _, capability := range manifest.Capabilities {
		contracts[capability.ID] = capability.Schema.Properties
	}
	old := audioServiceInvoke
	t.Cleanup(func() { audioServiceInvoke = old })
	for id := range audioServiceFields {
		t.Run(id, func(t *testing.T) {
			audioServiceInvoke = func(actual string, input map[string]any) (map[string]any, error) {
				if actual != id || contracts[id] == nil {
					t.Fatal("unknown service", actual)
				}
				for key, value := range input {
					if _, ok := contracts[id][key]; !ok || value == nil {
						t.Fatalf("invalid %s request field %s=%v", id, key, value)
					}
				}
				return map[string]any{"state": "ready"}, nil
			}
			_, rpcErr := consumeAudioService(id, requestInput{WorkspaceRoot: t.TempDir(), CreativeID: "creative", ProjectID: "project", RuntimeID: "runtime", Path: "sample.wav", BGMPath: "bgm.wav", Output: "voice.wav", Document: map[string]any{"private": true}})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
		})
	}
}

func TestConsolidatedSpeechOmitsUnsetOptionsAndUsesService(t *testing.T) {
	old := audioServiceInvoke
	t.Cleanup(func() { audioServiceInvoke = old })
	root := t.TempDir()
	audioServiceInvoke = func(id string, input map[string]any) (map[string]any, error) {
		if id != "audio.speech" || asString(asMap(input["value"])["text"]) != "hello" {
			t.Fatal(id, input)
		}
		for _, key := range []string{"voice_speed", "provider_options", "voice_format"} {
			if _, ok := input[key]; ok {
				t.Fatalf("unset option %s must be omitted", key)
			}
		}
		return map[string]any{"state": "ready", "clip": map[string]any{"path": input["output"]}}, nil
	}
	clip, err := synthesizeServiceVoice(root, "hello", "voice.wav", 0, 100, false, voiceSynthesisOptions{Provider: "local"})
	if err != nil || clip.Path == "" {
		t.Fatal(clip, err)
	}
}

func TestConsolidatedAudioUsesServiceAndReturnsNativeFailure(t *testing.T) {
	old := audioServiceInvoke
	t.Cleanup(func() { audioServiceInvoke = old })
	calls := 0
	audioServiceInvoke = func(id string, input map[string]any) (map[string]any, error) {
		calls++
		if id != "audio.pipeline.render" || asString(input["creative_id"]) != "creative-test" {
			t.Fatal("wrong audio route", id, input)
		}
		if _, exists := input["document"]; exists {
			t.Fatal("non-audio fields leaked into service")
		}
		return map[string]any{"state": "blocked", "blockers": []any{"voice missing"}}, nil
	}
	result, rpcErr := consumeAudioService("audio.pipeline.render", requestInput{WorkspaceRoot: t.TempDir(), CreativeID: "creative-test", Document: map[string]any{"other": true}})
	if rpcErr != nil || asString(asMap(result)["state"]) != "blocked" || calls != 1 {
		t.Fatal("audio dependency failure hidden", result, rpcErr)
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
