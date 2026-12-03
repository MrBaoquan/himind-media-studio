package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

var audioServiceInvoke = invokeHostCapability

// Keep the adapter scoped to each service contract; requestInput also contains
// unrelated project, timeline and render fields.
var audioServiceFields = map[string][]string{
	"audio.catalog":         {"workspace_root"},
	"audio.runtime.install": {"workspace_root", "runtime_id", "dry_run", "force"},
	"audio.speech":          {"workspace_root", "creative_id", "voice_provider", "voice", "voice_rate", "voice_volume", "voice_model", "voice_license", "voice_commercial_use", "voice_speed", "voice_format", "provider_options", "allow_restricted_voice", "output", "value"},
	"audio.bgm.generate":    {"workspace_root", "creative_id", "bgm_preset", "duration_seconds", "output"},
	"audio.mix.render":      {"workspace_root", "creative_id", "voice_clips", "bgm_path", "duration_seconds", "voice_gain_db", "bgm_gain_db", "ducking", "output"},
	"audio.qa.signal":       {"workspace_root", "path", "creative_id", "expected_duration_seconds"},
	"audio.manifest.get":    {"workspace_root", "creative_id"},
	"audio.pipeline.render": {"workspace_root", "creative_id", "project_id", "voice_provider", "voice", "voice_rate", "voice_volume", "voice_model", "voice_license", "voice_commercial_use", "voice_speed", "voice_format", "provider_options", "allow_restricted_voice", "voice_gain_db", "bgm_preset", "bgm_gain_db", "ducking", "duration_seconds", "max_chars", "min_cue_seconds"},
}

func consumeAudioService(capability string, in requestInput) (any, *himindjsonrpc.Error) {
	allowed, ok := audioServiceFields[capability]
	if !ok {
		return nil, himindjsonrpc.InvalidParams("unsupported audio service")
	}
	data, err := json.Marshal(in)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	var input map[string]any
	if err = json.Unmarshal(data, &input); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	request := map[string]any{}
	for _, key := range allowed {
		if value, ok := input[key]; ok {
			request[key] = value
		}
	}
	result, err := audioServiceInvoke(capability, request)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return result, nil
}

func synthesizeServiceVoice(root, text, output string, rate, volume int, allowRestricted bool, options voiceSynthesisOptions) (voiceClip, error) {
	path, err := workspaceFile(root, output)
	if err != nil {
		return voiceClip{}, err
	}
	request := map[string]any{"workspace_root": root, "output": filepath.ToSlash(path), "voice_provider": options.Provider, "voice": options.Voice, "voice_model": options.Model, "voice_license": options.License, "voice_rate": rate, "voice_volume": volume, "allow_restricted_voice": allowRestricted, "value": map[string]any{"text": text}}
	if options.Format != "" {
		request["voice_format"] = options.Format
	}
	request["voice_commercial_use"] = options.CommercialUse
	if options.Speed != nil {
		request["voice_speed"] = *options.Speed
	}
	if options.ProviderOptions != nil {
		request["provider_options"] = options.ProviderOptions
	}
	result, err := audioServiceInvoke("audio.speech", request)
	if err != nil {
		return voiceClip{}, err
	}
	if asString(result["state"]) != "ready" {
		return voiceClip{}, fmt.Errorf("audio service did not synthesize a clip: %v", result["blockers"])
	}
	data, err := json.Marshal(result["clip"])
	if err != nil {
		return voiceClip{}, err
	}
	var clip voiceClip
	if err = json.Unmarshal(data, &clip); err != nil || clip.Path == "" {
		return voiceClip{}, fmt.Errorf("audio service returned an invalid clip")
	}
	return clip, nil
}
