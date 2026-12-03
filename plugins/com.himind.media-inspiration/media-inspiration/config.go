package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type Preset struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Profile      CreatorProfile `json:"profile"`
	Sources      []Source       `json:"sources"`
	Subscription Subscription   `json:"subscription"`
}

func presetDirectory() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	cwd, _ := os.Getwd()
	for _, path := range []string{filepath.Join(filepath.Dir(exe), "..", "presets"), filepath.Join(filepath.Dir(exe), "presets"), filepath.Join(cwd, "presets")} {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path, nil
		}
	}
	return "", errors.New("未找到随插件分发的创作预设")
}
func presetCatalog() (any, error) {
	dir, err := presetDirectory()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	items := []map[string]string{}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var preset Preset
		if err = json.Unmarshal(data, &preset); err != nil {
			return nil, err
		}
		items = append(items, map[string]string{"id": preset.ID, "name": preset.Name, "positioning": preset.Profile.Positioning})
	}
	return map[string]any{"items": items}, nil
}

func applyPreset(s *store, id string) (any, error) {
	if err := validateID(id); err != nil {
		return nil, err
	}
	dir, err := presetDirectory()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil, err
	}
	var preset Preset
	if err = json.Unmarshal(data, &preset); err != nil {
		return nil, err
	}
	if preset.ID != id {
		return nil, errors.New("预设标识与文件不一致")
	}
	if err = validateProfile(preset.Profile); err != nil {
		return nil, err
	}
	for _, source := range preset.Sources {
		if err = validateSource(source); err != nil {
			return nil, err
		}
	}
	var existing CreatorProfile
	if err = s.get("profile", preset.Profile.ID, &existing); err == nil {
		return map[string]any{"profile": existing, "already_exists": true}, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	for _, source := range preset.Sources {
		var existing Source
		if err = s.get("source", source.ID, &existing); errors.Is(err, sql.ErrNoRows) {
			if _, err = s.put("source", source.ID, source); err != nil {
				return nil, err
			}
		} else if err != nil {
			return nil, err
		}
	}
	if _, err = s.put("profile", preset.Profile.ID, preset.Profile); err != nil {
		return nil, err
	}
	if err = validateSubscription(s, preset.Subscription); err != nil {
		return nil, err
	}
	if _, err = s.put("subscription", preset.Subscription.ID, preset.Subscription); err != nil {
		return nil, err
	}
	return map[string]any{"profile": preset.Profile, "already_exists": false}, nil
}

func validateSubscription(s *store, subscription Subscription) error {
	if err := validateID(subscription.ID); err != nil {
		return err
	}
	if subscription.WindowDays < 1 || subscription.WindowDays > 3660 {
		return errors.New("订阅窗口需为1–3660天")
	}
	var profile CreatorProfile
	if err := s.get("profile", subscription.ProfileID, &profile); err != nil {
		return errors.New("请先保存订阅对应的创作配置")
	}
	if len(subscription.SourceIDs) == 0 {
		return errors.New("订阅至少选择一个来源")
	}
	for _, id := range subscription.SourceIDs {
		var source Source
		if err := s.get("source", id, &source); err != nil {
			return errors.New("订阅引用了不存在的来源：" + id)
		}
	}
	return nil
}
