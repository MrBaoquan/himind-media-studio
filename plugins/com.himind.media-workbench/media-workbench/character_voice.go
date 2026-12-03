package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

var characterVoiceSynthesize = synthesizeVoiceWithOptions

func characterVoiceSampleGenerateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	characterID := strings.TrimSpace(in.CharacterID)
	if characterID == "" {
		return nil, himindjsonrpc.InvalidParams("character_id is required")
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return nil, himindjsonrpc.InvalidParams("text is required")
	}
	if len([]rune(text)) > 600 {
		return nil, himindjsonrpc.InvalidParams("voice sample text is too long")
	}
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	character, _ := characterLibraryFind(index, characterID)
	if character == nil {
		return nil, himindjsonrpc.InvalidParams("character not found: " + characterID)
	}
	voice := asMap(character["voice_profile"])
	provider := firstNonEmpty(strings.TrimSpace(in.VoiceProvider), asString(voice["provider"]), "windows-sapi")
	voiceName := firstNonEmpty(strings.TrimSpace(in.Voice), asString(voice["voice"]))
	model := firstNonEmpty(strings.TrimSpace(in.VoiceModel), asString(voice["model"]))
	license := firstNonEmpty(strings.TrimSpace(in.VoiceLicense), asString(voice["license"]))
	commercial := asBool(voice["commercial_use"])
	if in.VoiceCommercialUse != nil {
		commercial = *in.VoiceCommercialUse
	}
	rate, volume := 4, 100
	if in.VoiceRate != nil {
		rate = *in.VoiceRate
	}
	if in.VoiceVolume != nil {
		volume = *in.VoiceVolume
	}
	sampleID := newID("voice-sample")
	output := filepath.ToSlash(filepath.Join(characterLibraryRoot(root), "voice-samples", characterID, sampleID+".wav"))
	absolute, err := workspaceFile(root, output)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("output: " + err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if strings.TrimSpace(license) == "" && in.AllowRestrictedVoice {
		license = "受限音色：仅开发/演示，正式商用前必须替换并确认许可"
		commercial = false
	}
	options := voiceSynthesisOptions{Provider: provider, Voice: voiceName, Model: model, License: license, CommercialUse: commercial, Speed: in.VoiceSpeed, Format: "wav", ProviderOptions: in.ProviderOptions}
	clip, synthErr := characterVoiceSynthesize(root, text, absolute, rate, volume, in.AllowRestrictedVoice, options)
	if synthErr != nil {
		return map[string]any{"state": "blocked", "retryable": true, "blockers": []any{issue("CHARACTER_VOICE_SAMPLE_FAILED", "voice", synthErr.Error(), "检查 TTS Provider、voice 和声音许可后重试")}}, nil
	}
	sha, _ := fileSHA256(absolute)
	sample := map[string]any{
		"id": sampleID, "label": firstNonEmpty(strings.TrimSpace(in.Name), "声音样本"),
		"text": text, "path": workspaceRelativePath(root, absolute), "provider": provider, "voice": voiceName,
		"model": model, "license": firstNonEmpty(asString(clip.License), license), "commercial_use": commercial, "status": "ready",
		"duration_seconds": clip.DurationSeconds, "sha256": sha, "created_at": now(), "source": "tts",
	}
	return map[string]any{"state": "ready", "sample": sample, "clip": clip}, nil
}

func characterVoiceSampleBindCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	characterID := strings.TrimSpace(in.CharacterID)
	if characterID == "" {
		return nil, himindjsonrpc.InvalidParams("character_id is required")
	}
	sample := cloneMapAny(in.Sample)
	if len(sample) == 0 {
		return nil, himindjsonrpc.InvalidParams("sample is required")
	}
	path := strings.TrimSpace(asString(sample["path"]))
	if path == "" {
		return nil, himindjsonrpc.InvalidParams("sample.path is required")
	}
	absolute, err := workspaceFile(root, path)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("sample.path: " + err.Error())
	}
	info, statErr := os.Stat(absolute)
	if statErr != nil || info.IsDir() {
		return nil, himindjsonrpc.InvalidParams("sample audio file is unavailable: " + path)
	}
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	character, _ := characterLibraryFind(index, characterID)
	if character == nil {
		return nil, himindjsonrpc.InvalidParams("character not found: " + characterID)
	}
	if in.ExpectedRevision > 0 && asInt(character["revision"]) != in.ExpectedRevision {
		return nil, himindjsonrpc.InvalidParams("character was changed; refresh before binding voice sample")
	}
	next := cloneMapAny(character)
	voice := asMap(next["voice_profile"])
	samples := asMapSlice(voice["samples"])
	id := firstNonEmpty(strings.TrimSpace(asString(sample["id"])), newID("voice-sample"))
	sample["id"] = id
	sample["path"] = workspaceRelativePath(root, absolute)
	if strings.TrimSpace(asString(sample["sha256"])) == "" {
		sample["sha256"], _ = fileSHA256(absolute)
	}
	sample["status"] = "approved"
	sample["bound_at"] = now()
	found := false
	for i, current := range samples {
		if asString(current["id"]) == id {
			samples[i] = sample
			found = true
			break
		}
	}
	if !found {
		samples = append(samples, sample)
	}
	voice["samples"] = anyMapSlice(samples)
	voice["provider"] = firstNonEmpty(asString(sample["provider"]), asString(voice["provider"]))
	voice["voice"] = firstNonEmpty(asString(sample["voice"]), asString(voice["voice"]))
	voice["model"] = firstNonEmpty(asString(sample["model"]), asString(voice["model"]))
	voice["license"] = firstNonEmpty(asString(sample["license"]), asString(voice["license"]))
	voice["commercial_use"] = asBool(sample["commercial_use"])
	voice["status"] = "approved"
	next["voice_profile"] = voice
	saved, saveErr := characterLibrarySaveCapability(requestInput{WorkspaceRoot: root, Character: next, ExpectedRevision: asInt(character["revision"])})
	if saveErr != nil {
		return nil, saveErr
	}
	return map[string]any{"state": "bound", "character": asMap(saved)["character"], "sample_id": id, "history_path": asMap(saved)["history_path"]}, nil
}

func characterVoiceSampleFileLabel(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func characterVoiceSampleNext(sample map[string]any) string {
	return fmt.Sprintf("声音样本已写入角色：%s", characterVoiceSampleFileLabel(asString(sample["path"])))
}
