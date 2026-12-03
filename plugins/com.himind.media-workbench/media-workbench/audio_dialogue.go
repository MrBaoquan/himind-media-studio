package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// audioDialogueBuildCapability 生成多角色对白轨：每个 character_id 使用自己的 Voice Profile，
// 按 scene.dialogue 顺序定位，并输出带 manifest 的混音与字幕。
func audioDialogueBuildCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if strings.TrimSpace(in.CreativeID) == "" {
		return nil, himindjsonrpc.InvalidParams("creative_id is required")
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	characters := asMapSlice(item.Characters["items"])
	characterByID := map[string]map[string]any{}
	for _, character := range characters {
		if id := strings.TrimSpace(asString(character["id"])); id != "" {
			characterByID[id] = character
		}
	}
	scenes := asMapSlice(item.Scenes["items"])
	if len(scenes) == 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("DIALOGUE_SCENES_MISSING", "scenes", "创作包没有分场，无法生成角色对白", "先补充 scenes.items 与 dialogue")}, "retryable": true}, nil
	}
	audioDir := filepath.Join(creativeRoot(root, item.ID), "audio")
	if err := os.MkdirAll(audioDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}

	totalDuration := in.DurationSeconds
	cursor := 0.0
	clips := make([]voiceClip, 0)
	clipInputs := make([]voiceClipInput, 0)
	cues := make([]subtitleCue, 0)
	voiceProfiles := map[string]any{}
	warnings := make([]string, 0)
	for _, scene := range scenes {
		sceneID := strings.TrimSpace(asString(scene["id"]))
		sceneDuration := numberFloat(scene["duration_seconds"])
		if sceneDuration <= 0 {
			sceneDuration = 5
		}
		lineCursor := cursor + 0.8
		for index, line := range asMapSlice(scene["dialogue"]) {
			text := strings.TrimSpace(asString(line["text"]))
			characterID := strings.TrimSpace(asString(line["character_id"]))
			if text == "" || characterID == "" {
				continue
			}
			character, ok := characterByID[characterID]
			if !ok {
				return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("DIALOGUE_CHARACTER_MISSING", "scenes", "对白引用了不存在的角色: "+characterID, "修正 dialogue.character_id")}, "retryable": true}, nil
			}
			profile := asMap(character["voice_profile"])
			provider := firstNonEmpty(strings.TrimSpace(asString(profile["provider"])), "piper")
			voice := strings.TrimSpace(asString(profile["voice"]))
			rate := int(numberFloat(profile["rate"]))
			if rate == 0 {
				rate = 4
			}
			window := numberFloat(line["duration_seconds"])
			if window <= 0 {
				window = math.Max(1.2, float64(len([]rune(text)))/5.5)
			}
			output := filepath.Join(audioDir, fmt.Sprintf("dialogue-%s-%02d.wav", sanitizeTimelineID(sceneID), index+1))
			commercial := false
			if value, ok := profile["commercial_use"].(bool); ok {
				commercial = value
			}
			clip, synthErr := synthesizeVoiceWithOptions(root, text, output, rate, 100, in.AllowRestrictedVoice, voiceSynthesisOptions{
				Provider:        provider,
				Voice:           voice,
				Model:           asString(profile["model"]),
				License:         asString(profile["license"]),
				CommercialUse:   commercial,
				Speed:           numberFloatPointer(profile["speed"]),
				Format:          asString(profile["format"]),
				ProviderOptions: asMap(profile["provider_options"]),
			})
			if synthErr != nil {
				return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("DIALOGUE_SPEECH_FAILED", "audio", fmt.Sprintf("%s 对白合成失败: %v", characterID, synthErr), "检查角色 Voice Profile 与 TTS 运行时")}, "retryable": true}, nil
			}
			clip.BeatID = fmt.Sprintf("%s-d%02d", sceneID, index+1)
			clip.Start = lineCursor
			clip.WindowSeconds = window
			applyFitPolicy(&clip)
			if clip.FitWarning != "" {
				warnings = append(warnings, clip.FitWarning)
			}
			clips = append(clips, clip)
			clipInputs = append(clipInputs, voiceClipInput{Path: clip.Path, Start: clip.Start, WindowSeconds: clip.WindowSeconds, Tempo: clip.Tempo, FitToWindow: true, Label: characterID})
			cues = append(cues, subtitleCue{Start: clip.Start, End: clip.Start + clip.EffectiveDuration, Text: text, BeatID: clip.BeatID})
			voiceProfiles[characterID] = map[string]any{"name": asString(character["name"]), "provider": provider, "voice": clip.Voice, "license": clip.License, "commercial_use": clip.CommercialUse}
			lineCursor += math.Min(sceneDuration-0.8, window+0.25)
		}
		cursor += sceneDuration
		if totalDuration <= 0 || cursor > totalDuration {
			totalDuration = cursor
		}
	}
	if len(clips) == 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("DIALOGUE_EMPTY", "scenes", "没有可生成的角色对白", "补充 scene.dialogue")}, "retryable": true}, nil
	}
	if totalDuration <= 0 {
		totalDuration = 90
	}
	presetID := firstNonEmpty(strings.TrimSpace(in.BGMPreset), "warm-memory")
	bgmPath := filepath.Join(audioDir, "dialogue-bgm-"+presetID+".wav")
	bgm, bgmErr := generateBGM(bgmPath, presetID, totalDuration)
	if bgmErr != nil {
		return nil, himindjsonrpc.InternalError("BGM 生成失败: " + bgmErr.Error())
	}
	voiceGain, bgmGain, ducking := 0.0, -22.0, true
	if in.VoiceGainDB != nil {
		voiceGain = *in.VoiceGainDB
	}
	if in.BGMGainDB != nil {
		bgmGain = *in.BGMGainDB
	}
	if in.Ducking != nil {
		ducking = *in.Ducking
	}
	mixPath := filepath.Join(audioDir, "dialogue-mix.m4a")
	if mixErr := mixAudio(root, clipInputs, bgmPath, totalDuration, voiceGain, bgmGain, ducking, mixPath); mixErr != nil {
		return nil, himindjsonrpc.InternalError("对白混音失败: " + mixErr.Error())
	}
	qa, qaErr := analyzeAudio(mixPath, totalDuration)
	if qaErr != nil {
		warnings = append(warnings, "audio QA 未完成: "+qaErr.Error())
	}
	if qa != nil {
		qa.Path = workspaceRelativePath(root, qa.Path)
		warnings = append(warnings, qa.Warnings...)
		warnings = append(warnings, qa.Blockers...)
	}
	subtitlesPath := filepath.Join(audioDir, "dialogue-subtitles.json")
	if writeErr := writeJSON(subtitlesPath, map[string]any{"version": "himind.subtitles.v1", "creative_id": item.ID, "generated_at": now(), "subtitles": cues}); writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}
	manifest := audioManifest{
		Version: "himind.audio-manifest.v1", CreativeID: item.ID, ProjectID: strings.TrimSpace(in.ProjectID), GeneratedAt: now(),
		VoiceProvider: "multi-character", Voice: "dialogue", VoiceGainDB: voiceGain, BGMPreset: presetID, BGMGainDB: bgmGain, Ducking: ducking,
		DurationSeconds: totalDuration, Clips: clips, Subtitles: cues, BGM: &bgm, MixPath: workspaceRelativePath(root, mixPath), SubtitlesPath: workspaceRelativePath(root, subtitlesPath), QA: qa,
		VoiceProfiles: voiceProfiles, Source: "multi-character-dialogue TTS + ffmpeg-lavfi; original BGM",
	}
	if writeErr := writeJSON(filepath.Join(audioDir, "dialogue-manifest.json"), manifest); writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}
	return map[string]any{"state": "ready", "manifest": manifest, "warnings": warnings, "mix_path": workspaceRelativePath(root, mixPath), "subtitles_path": workspaceRelativePath(root, subtitlesPath), "next": []string{"用 audio.attach 挂载到项目", "用 timeline.autoedit 传 narration_path 与 subtitles"}}, nil
}
