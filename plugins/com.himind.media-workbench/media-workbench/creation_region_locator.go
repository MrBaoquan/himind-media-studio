package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func writeRegionLocatorInput(root, source string, inputs map[string]any) error {
	basemap, err := workspaceFile(root, asString(inputs["base_map"]))
	if err != nil {
		return fmt.Errorf("区域底图：%w", err)
	}
	if !strings.EqualFold(filepath.Ext(basemap), ".json") && !strings.EqualFold(filepath.Ext(basemap), ".geojson") {
		return fmt.Errorf("区域底图需为 GeoJSON 文件")
	}
	file, err := os.Open(basemap)
	if err != nil {
		return fmt.Errorf("无法读取区域底图")
	}
	defer file.Close()
	const maxMapBytes = 2 * 1024 * 1024
	raw, err := io.ReadAll(io.LimitReader(file, maxMapBytes+1))
	if err != nil || len(raw) > maxMapBytes {
		return fmt.Errorf("区域底图需为不超过 2 MiB 的 GeoJSON")
	}
	var baseMap struct {
		Type     string            `json:"type"`
		Features []json.RawMessage `json:"features"`
	}
	if json.Unmarshal(raw, &baseMap) != nil || baseMap.Type != "FeatureCollection" || len(baseMap.Features) == 0 {
		return fmt.Errorf("区域底图需为非空 GeoJSON FeatureCollection")
	}
	label := strings.TrimSpace(asString(inputs["source_label"]))
	if label == "" || utf8.RuneCountInString(label) > 52 || strings.ContainsAny(label, "\r\n") {
		return fmt.Errorf("底图与标注来源需为 1 至 52 个字符的单行文字")
	}
	if err := os.WriteFile(filepath.Join(source, "base-map.geojson"), raw, 0644); err != nil {
		return err
	}
	return writeJSON(filepath.Join(source, "scene.json"), map[string]any{
		"target": inputs["target"], "references": inputs["references"], "source_label": label,
	})
}
