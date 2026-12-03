package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCharacterVoiceSampleGenerateAndBindCreatesRevision(t *testing.T) {
	old := characterVoiceSynthesize
	t.Cleanup(func() { characterVoiceSynthesize = old })
	characterVoiceSynthesize = func(root, text, path string, rate, volume int, allowRestricted bool, options voiceSynthesisOptions) (voiceClip, error) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return voiceClip{}, err
		}
		if err := os.WriteFile(path, []byte("RIFFtest-wave-data"), 0o644); err != nil {
			return voiceClip{}, err
		}
		return voiceClip{Text: text, Provider: options.Provider, Voice: options.Voice, DurationSeconds: 1.2, License: options.License, CommercialUse: options.CommercialUse}, nil
	}
	root := t.TempDir()
	saved, rpcErr := characterLibrarySaveCapability(requestInput{WorkspaceRoot: root, Character: map[string]any{
		"id": "char-lin", "name": "林澈", "status": "approved", "voice_profile": map[string]any{
			"provider": "windows-sapi", "voice": "Microsoft Huihui Desktop", "license": "system", "commercial_use": true,
		},
	}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	baseRevision := asInt(asMap(asMap(saved)["character"])["revision"])
	generated, rpcErr := characterVoiceSampleGenerateCapability(requestInput{
		WorkspaceRoot: root, CharacterID: "char-lin", Text: "那枚硬币不是昨天消失的，是有人把它从记忆里拿走了。", Name: "冷静陈述",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	sample := asMap(asMap(generated)["sample"])
	if asString(sample["path"]) == "" || asString(sample["sha256"]) == "" || asString(sample["status"]) != "ready" {
		t.Fatalf("voice sample metadata incomplete: %#v", sample)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(asString(sample["path"])))); err != nil {
		t.Fatalf("voice sample file missing: %v", err)
	}
	bound, rpcErr := characterVoiceSampleBindCapability(requestInput{WorkspaceRoot: root, CharacterID: "char-lin", ExpectedRevision: baseRevision, Sample: sample})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	character := asMap(asMap(bound)["character"])
	voice := asMap(character["voice_profile"])
	samples := asMapSlice(voice["samples"])
	if asInt(character["revision"]) != baseRevision+1 || len(samples) != 1 || asString(samples[0]["status"]) != "approved" {
		t.Fatalf("voice sample was not bound into a new revision: %#v", character)
	}
	if asString(voice["status"]) != "approved" || !asBool(voice["commercial_use"]) {
		t.Fatalf("voice profile was not updated: %#v", voice)
	}
}
