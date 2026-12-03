package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const characterLibraryDir = "character-library"
const characterLibrarySchema = "himind.video.character-library.v1"

var characterRequiredViews = []string{"front", "three_quarter", "side", "back"}
var characterOptionalViews = []string{"full_body", "expression"}
var characterKnownViews = map[string]bool{
	"front": true, "three_quarter": true, "side": true, "back": true,
	"full_body": true, "expression": true, "custom": true,
}

func characterLibraryRoot(root string) string {
	return filepath.Join(root, metadataDir, characterLibraryDir)
}

func characterLibraryIndexFile(root string) string {
	return filepath.Join(characterLibraryRoot(root), "index.json")
}

func characterLibraryHistoryRoot(root, id string) string {
	return filepath.Join(characterLibraryRoot(root), "history", id)
}

func defaultCharacterLibrary() map[string]any {
	return map[string]any{
		"schema":     characterLibrarySchema,
		"revision":   0,
		"characters": []any{},
		"updated_at": now(),
	}
}

func loadCharacterLibrary(root string) (map[string]any, error) {
	var index map[string]any
	err := readJSON(characterLibraryIndexFile(root), &index)
	if os.IsNotExist(err) {
		return defaultCharacterLibrary(), nil
	}
	if err != nil {
		return nil, err
	}
	normalizeCharacterLibrary(index)
	return index, nil
}

func normalizeCharacterLibrary(index map[string]any) {
	if index == nil {
		return
	}
	if asString(index["schema"]) == "" {
		index["schema"] = characterLibrarySchema
	}
	if asInt(index["revision"]) < 0 {
		index["revision"] = 0
	}
	if _, ok := index["characters"]; !ok || index["characters"] == nil {
		index["characters"] = []any{}
	}
	if asString(index["updated_at"]) == "" {
		index["updated_at"] = now()
	}
}

func writeCharacterLibrary(root string, index map[string]any) error {
	normalizeCharacterLibrary(index)
	index["revision"] = asInt(index["revision"]) + 1
	index["updated_at"] = now()
	if err := os.MkdirAll(characterLibraryRoot(root), 0o755); err != nil {
		return err
	}
	return writeJSON(characterLibraryIndexFile(root), index)
}

func characterLibraryCharacters(index map[string]any) []map[string]any {
	return asMapSlice(index["characters"])
}

func characterLibraryFind(index map[string]any, id string) (map[string]any, int) {
	id = strings.TrimSpace(id)
	for i, item := range characterLibraryCharacters(index) {
		if strings.TrimSpace(asString(item["id"])) == id {
			return item, i
		}
	}
	return nil, -1
}

func characterLibraryReplace(index map[string]any, record map[string]any, position int) {
	items := characterLibraryCharacters(index)
	if position >= 0 && position < len(items) {
		items[position] = record
	} else {
		items = append(items, record)
	}
	index["characters"] = anyMapSlice(items)
}

func characterLibraryNormalizeViewName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "-", "_")
	switch value {
	case "three_quarter_view", "threequarter", "three_quarters", "3_4", "3quarter":
		return "three_quarter"
	case "fullbody", "full_body_view", "body":
		return "full_body"
	case "expressions", "face":
		return "expression"
	}
	return value
}

func characterMimeForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		return "application/octet-stream"
	}
}

func characterAssetPath(asset map[string]any) string {
	return firstNonEmpty(asString(asset["path"]), asString(asset["uri"]))
}

func workspaceCharacterAssetIndex(root string) map[string]map[string]any {
	index := map[string]map[string]any{}
	entries, err := os.ReadDir(filepath.Join(root, metadataDir, creativeDir))
	if err != nil {
		return index
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "creative-") {
			continue
		}
		item, loadErr := loadCreative(root, entry.Name())
		if loadErr != nil {
			continue
		}
		for _, asset := range asMapSlice(item.Assets["items"]) {
			id := strings.TrimSpace(asString(asset["id"]))
			if id == "" {
				continue
			}
			index[id] = cloneMapAny(asset)
		}
	}
	return index
}

func normalizeCharacterView(root string, raw map[string]any, fallbackView string, assets map[string]map[string]any) (map[string]any, error) {
	view := characterLibraryNormalizeViewName(firstNonEmpty(asString(raw["view"]), fallbackView, "front"))
	if !characterKnownViews[view] {
		return nil, fmt.Errorf("unsupported character view: %s", view)
	}
	assetID := strings.TrimSpace(asString(raw["asset_id"]))
	pathValue := strings.TrimSpace(asString(raw["path"]))
	if pathValue == "" && assetID != "" {
		if asset := assets[assetID]; asset != nil {
			pathValue = characterAssetPath(asset)
			if asString(raw["sha256"]) == "" {
				raw = cloneMapAny(raw)
				raw["sha256"] = asString(asset["sha256"])
			}
			if asString(raw["source"]) == "" {
				raw = cloneMapAny(raw)
				raw["source"] = asString(asset["source"])
			}
		}
	}
	if pathValue != "" {
		absolute, err := workspaceFile(root, pathValue)
		if err != nil {
			return nil, fmt.Errorf("view %s: %w", view, err)
		}
		info, statErr := os.Stat(absolute)
		if statErr != nil || info.IsDir() {
			return nil, fmt.Errorf("view %s file is unavailable: %s", view, pathValue)
		}
		pathValue = workspaceRelativePath(root, absolute)
		if asString(raw["sha256"]) == "" {
			raw = cloneMapAny(raw)
			raw["sha256"], _ = fileSHA256(absolute)
		}
	}
	status := strings.ToLower(strings.TrimSpace(asString(raw["status"])))
	if status != "approved" {
		status = "draft"
	}
	if status == "approved" && pathValue == "" {
		return nil, fmt.Errorf("approved view %s requires an image path", view)
	}
	normalized := cloneMapAny(raw)
	normalized["view"] = view
	normalized["asset_id"] = assetID
	normalized["path"] = pathValue
	normalized["sha256"] = strings.ToLower(strings.TrimSpace(asString(raw["sha256"])))
	normalized["mime_type"] = firstNonEmpty(asString(raw["mime_type"]), characterMimeForPath(pathValue))
	normalized["status"] = status
	normalized["source"] = firstNonEmpty(asString(raw["source"]), "library")
	normalized["notes"] = asString(raw["notes"])
	normalized["captured_at"] = firstNonEmpty(asString(raw["captured_at"]), asString(raw["created_at"]))
	return normalized, nil
}

func characterWardrobeCoverage(state map[string]any) map[string]any {
	targets := uniqueStrings(asStringSlice(state["target_views"]))
	if len(targets) == 0 {
		targets = append([]string{}, characterRequiredViews...)
	}
	approved := map[string]bool{}
	qaPass := 0
	qaNeedsReview := 0
	qaUnavailable := 0
	for _, view := range asMapSlice(state["views"]) {
		if strings.TrimSpace(asString(view["path"])) == "" {
			continue
		}
		switch asString(asMap(view["qa"])["state"]) {
		case "pass":
			qaPass++
		case "needs_review", "fail":
			qaNeedsReview++
		case "unavailable":
			qaUnavailable++
		}
		if strings.EqualFold(asString(view["status"]), "approved") && strings.TrimSpace(asString(view["path"])) != "" {
			approved[characterLibraryNormalizeViewName(asString(view["view"]))] = true
		}
	}
	approvedViews := make([]any, 0)
	missingViews := make([]any, 0)
	for _, target := range targets {
		view := characterLibraryNormalizeViewName(target)
		if approved[view] {
			approvedViews = append(approvedViews, view)
		} else {
			missingViews = append(missingViews, view)
		}
	}
	percent := 0
	if len(targets) > 0 {
		percent = len(approvedViews) * 100 / len(targets)
	}
	stateCopy := "incomplete"
	if len(approvedViews) == len(targets) && len(targets) > 0 {
		stateCopy = "consistent"
	} else if len(approvedViews) > 0 {
		stateCopy = "needs_review"
	}
	return map[string]any{
		"state": stateCopy, "percent": percent, "target_views": anyStrings(targets),
		"approved_views": approvedViews, "missing_views": missingViews,
		"qa_pass": qaPass, "qa_needs_review": qaNeedsReview, "qa_unavailable": qaUnavailable,
	}
}

func normalizeCharacterWardrobeStates(root string, groups []map[string]any, assets map[string]map[string]any) ([]map[string]any, error) {
	normalizedGroups := make([]map[string]any, 0, len(groups))
	seen := map[string]bool{}
	for index, raw := range groups {
		state := cloneMapAny(raw)
		id := strings.TrimSpace(asString(state["id"]))
		if id == "" {
			id = fmt.Sprintf("wardrobe-%d", index+1)
		}
		if !idPattern.MatchString(id) {
			return nil, fmt.Errorf("wardrobe_state.id must be a stable ASCII id")
		}
		if seen[id] {
			id = fmt.Sprintf("%s-%d", id, index+1)
		}
		seen[id] = true
		state["id"] = id
		state["label"] = firstNonEmpty(strings.TrimSpace(asString(state["label"])), "服装变体")
		state["notes"] = strings.TrimSpace(asString(state["notes"]))
		state["palette"] = uniqueStrings(asStringSlice(state["palette"]))
		state["reference_assets"] = uniqueStrings(asStringSlice(state["reference_assets"]))
		status := strings.ToLower(strings.TrimSpace(asString(state["status"])))
		if status != "approved" && status != "partial" && status != "needs_review" && status != "locked" {
			status = "draft"
		}
		state["status"] = status
		views := make([]map[string]any, 0, len(asMapSlice(state["views"])))
		for _, rawView := range asMapSlice(state["views"]) {
			view, err := normalizeCharacterView(root, rawView, "front", assets)
			if err != nil {
				return nil, err
			}
			views = append(views, view)
		}
		state["views"] = anyMapSlice(views)
		coverage := characterWardrobeCoverage(state)
		state["coverage"] = coverage
		if status != "locked" {
			if asString(coverage["state"]) == "consistent" && asInt(coverage["qa_needs_review"]) == 0 && asInt(coverage["qa_unavailable"]) == 0 {
				state["status"] = "approved"
			} else if len(asStringSlice(coverage["approved_views"])) > 0 {
				state["status"] = "needs_review"
			} else {
				state["status"] = "draft"
			}
		}
		preview := ""
		for _, view := range views {
			if strings.EqualFold(asString(view["status"]), "approved") && strings.TrimSpace(asString(view["path"])) != "" {
				preview = asString(view["path"])
				break
			}
		}
		if preview == "" {
			for _, view := range views {
				if strings.TrimSpace(asString(view["path"])) != "" {
					preview = asString(view["path"])
					break
				}
			}
		}
		state["preview_path"] = preview
		state["updated_at"] = firstNonEmpty(asString(state["updated_at"]), now())
		normalizedGroups = append(normalizedGroups, state)
	}
	return normalizedGroups, nil
}

func characterViewCoverage(record map[string]any) map[string]any {
	present := map[string]bool{}
	approved := map[string]bool{}
	views := asMapSlice(record["views"])
	for _, view := range views {
		name := characterLibraryNormalizeViewName(asString(view["view"]))
		if strings.TrimSpace(asString(view["path"])) == "" {
			continue
		}
		present[name] = true
		if strings.EqualFold(asString(view["status"]), "approved") {
			approved[name] = true
		}
	}
	missing := make([]any, 0)
	pending := make([]any, 0)
	approvedViews := make([]any, 0)
	for _, view := range characterRequiredViews {
		if !present[view] {
			missing = append(missing, view)
			continue
		}
		if !approved[view] {
			pending = append(pending, view)
			continue
		}
		approvedViews = append(approvedViews, view)
	}
	percent := 0
	if len(characterRequiredViews) > 0 {
		percent = len(approvedViews) * 100 / len(characterRequiredViews)
	}
	state := "consistent"
	if len(missing) > 0 {
		state = "incomplete"
	} else if len(pending) > 0 {
		state = "needs_review"
	}
	license := asMap(record["license"])
	if len(missing) == 0 && len(pending) == 0 && (!asBool(license["commercial_use"]) || strings.TrimSpace(asString(license["type"])) == "") {
		state = "needs_review"
	}
	return map[string]any{
		"state":          state,
		"required_views": append([]any{}, anyStrings(characterRequiredViews)...),
		"approved_views": approvedViews,
		"pending_views":  pending,
		"missing_views":  missing,
		"percent":        percent,
	}
}

func anyStrings(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func characterReferenceAssetIDs(record map[string]any) []string {
	seen := map[string]bool{}
	ids := make([]string, 0)
	for _, value := range asStringSlice(record["reference_assets"]) {
		if value != "" && !seen[value] {
			seen[value] = true
			ids = append(ids, value)
		}
	}
	for _, view := range asMapSlice(record["views"]) {
		value := strings.TrimSpace(asString(view["asset_id"]))
		if value != "" && !seen[value] {
			seen[value] = true
			ids = append(ids, value)
		}
	}
	return ids
}

func normalizeCharacterRecord(root string, raw map[string]any, existing map[string]any, assets map[string]map[string]any) (map[string]any, error) {
	record := cloneMapAny(existing)
	for key, value := range raw {
		record[key] = value
	}
	id := strings.TrimSpace(asString(record["id"]))
	if id == "" {
		id = newID("char")
	}
	if !idPattern.MatchString(id) {
		return nil, fmt.Errorf("character.id must be a stable ASCII id")
	}
	record["id"] = id
	name := strings.TrimSpace(asString(record["name"]))
	if name == "" {
		return nil, fmt.Errorf("character.name is required")
	}
	record["name"] = name
	status := strings.ToLower(strings.TrimSpace(asString(record["status"])))
	if status == "" {
		status = "draft"
	}
	if status != "draft" && status != "approved" && status != "locked" && status != "archived" {
		return nil, fmt.Errorf("character.status must be draft/approved/locked/archived")
	}
	record["status"] = status
	record["continuity_key"] = firstNonEmpty(strings.TrimSpace(asString(record["continuity_key"])), id)
	record["tags"] = uniqueStrings(asStringSlice(record["tags"]))
	record["reference_assets"] = uniqueStrings(asStringSlice(record["reference_assets"]))
	license := asMap(record["license"])
	record["license"] = map[string]any{
		"type":           firstNonEmpty(asString(license["type"]), "unknown"),
		"commercial_use": asBool(license["commercial_use"]),
		"attribution":    asString(license["attribution"]),
		"source":         asString(license["source"]),
		"notes":          asString(license["notes"]),
	}
	voice := asMap(record["voice_profile"])
	voice["samples"] = asMapSlice(voice["samples"])
	voice["status"] = firstNonEmpty(asString(voice["status"]), "draft")
	record["voice_profile"] = voice
	rawViews := asMapSlice(record["views"])
	if len(rawViews) == 0 && len(asStringSlice(record["reference_assets"])) > 0 {
		fallback := []string{"front", "three_quarter", "side", "back"}
		for index, assetID := range asStringSlice(record["reference_assets"]) {
			viewName := "front"
			if index < len(fallback) {
				viewName = fallback[index]
			}
			rawViews = append(rawViews, map[string]any{"view": viewName, "asset_id": assetID, "status": "draft"})
		}
	}
	normalizedViews := make([]map[string]any, 0, len(rawViews))
	for _, rawView := range rawViews {
		view, err := normalizeCharacterView(root, rawView, "front", assets)
		if err != nil {
			return nil, err
		}
		normalizedViews = append(normalizedViews, view)
	}
	record["views"] = anyMapSlice(normalizedViews)
	wardrobe := asMapSlice(record["wardrobe_states"])
	if len(wardrobe) == 0 {
		wardrobe = []map[string]any{{"id": "default", "label": "默认服装", "status": "draft", "notes": asString(record["wardrobe"]), "reference_assets": []any{}, "views": []any{}}}
	}
	normalizedWardrobe, wardrobeErr := normalizeCharacterWardrobeStates(root, wardrobe, assets)
	if wardrobeErr != nil {
		return nil, wardrobeErr
	}
	record["wardrobe_states"] = anyMapSlice(normalizedWardrobe)
	record["default_wardrobe_state_id"] = firstNonEmpty(asString(record["default_wardrobe_state_id"]), asString(normalizedWardrobe[0]["id"]))
	if asString(record["created_at"]) == "" {
		record["created_at"] = now()
	}
	record["updated_at"] = now()
	record["revision"] = asInt(existing["revision"]) + 1
	coverage := characterViewCoverage(record)
	record["coverage"] = coverage
	canonical := make([]any, 0)
	for _, view := range normalizedViews {
		if strings.EqualFold(asString(view["status"]), "approved") && strings.TrimSpace(asString(view["path"])) != "" {
			canonical = append(canonical, firstNonEmpty(asString(view["asset_id"]), asString(view["path"])))
		}
	}
	record["identity_lock"] = map[string]any{
		"identity_id":         id,
		"status":              coverage["state"],
		"canonical_asset_ids": canonical,
		"approved_views":      coverage["approved_views"],
		"missing_views":       coverage["missing_views"],
		"immutable_traits":    []any{"face", "hair", "body"},
		"wardrobe_states":     record["wardrobe_states"],
		"coverage_percent":    coverage["percent"],
		"generation_policy":   "anchor_first",
		"review_policy":       "automatic_warnings_manual_decision",
		"library_contract":    "himind.video.character-library.v1",
	}
	return record, nil
}

func characterLibraryThumbnail(record map[string]any) string {
	for _, view := range asMapSlice(record["views"]) {
		if strings.TrimSpace(asString(view["path"])) != "" && strings.EqualFold(asString(view["status"]), "approved") {
			return asString(view["path"])
		}
	}
	for _, view := range asMapSlice(record["views"]) {
		if strings.TrimSpace(asString(view["path"])) != "" {
			return asString(view["path"])
		}
	}
	return ""
}

func characterLibraryUsage(root, id, continuityKey string) map[string]any {
	seriesRows := make([]any, 0)
	episodeRows := make([]any, 0)
	creativeRows := make([]any, 0)
	shotRows := make([]any, 0)
	seenSeries := map[string]bool{}
	seenEpisodes := map[string]bool{}
	seenCreative := map[string]bool{}
	entries, _ := os.ReadDir(dramaSeriesRoot(root))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		series, err := loadDramaSeries(root, strings.TrimSuffix(entry.Name(), ".json"))
		if err != nil {
			continue
		}
		found := false
		for _, character := range asMapSlice(series["character_bible"]) {
			if strings.TrimSpace(asString(character["id"])) != id && strings.TrimSpace(asString(character["continuity_key"])) != continuityKey {
				continue
			}
			found = true
			break
		}
		if found {
			seriesID := asString(series["id"])
			seriesRows = append(seriesRows, map[string]any{"id": seriesID, "title": asString(series["title"])})
			seenSeries[seriesID] = true
			for _, episode := range asMapSlice(series["episodes"]) {
				key := seriesID + ":" + asString(episode["id"])
				if !seenEpisodes[key] {
					seenEpisodes[key] = true
					episodeRows = append(episodeRows, map[string]any{
						"series_id": seriesID, "series_title": asString(series["title"]),
						"episode_id": asString(episode["id"]), "number": asInt(episode["number"]),
						"title": asString(episode["title"]), "creative_id": asString(episode["creative_id"]),
					})
				}
			}
		}
	}
	creativeEntries, _ := os.ReadDir(filepath.Join(root, metadataDir, creativeDir))
	for _, entry := range creativeEntries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "creative-") {
			continue
		}
		item, err := loadCreative(root, entry.Name())
		if err != nil {
			continue
		}
		characterFound := false
		for _, character := range asMapSlice(item.Characters["items"]) {
			if strings.TrimSpace(asString(character["id"])) == id || strings.TrimSpace(asString(character["continuity_key"])) == continuityKey {
				characterFound = true
				break
			}
		}
		if characterFound && !seenCreative[item.ID] {
			seenCreative[item.ID] = true
			creativeRows = append(creativeRows, map[string]any{"id": item.ID, "title": item.Title, "revision": item.Revision})
		}
		for _, shot := range asMapSlice(item.Storyboard["shots"]) {
			for _, characterID := range asStringSlice(shot["character_ids"]) {
				if characterID != id && characterID != continuityKey {
					continue
				}
				shotRows = append(shotRows, map[string]any{
					"creative_id": item.ID, "creative_title": item.Title, "shot_id": asString(shot["id"]),
					"scene_id": asString(shot["scene_id"]), "take_count": len(asMapSlice(shot["takes"])),
					"selected_take_id": asString(shot["selected_take_id"]),
				})
			}
		}
	}
	return map[string]any{
		"series": seriesRows, "episodes": episodeRows, "creatives": creativeRows, "shots": shotRows,
		"series_count": len(seriesRows), "episode_count": len(episodeRows),
		"creative_count": len(creativeRows), "shot_count": len(shotRows),
	}
}

func characterLibraryPublicRecord(root string, record map[string]any) map[string]any {
	item := cloneMapAny(record)
	item["coverage"] = characterViewCoverage(record)
	item["usage"] = characterLibraryUsage(root, asString(record["id"]), asString(record["continuity_key"]))
	item["thumbnail"] = characterLibraryThumbnail(record)
	return item
}

func characterLibraryListCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	query := strings.ToLower(strings.TrimSpace(in.Query))
	status := strings.ToLower(strings.TrimSpace(in.Status))
	items := make([]map[string]any, 0)
	for _, record := range characterLibraryCharacters(index) {
		if status != "" && !strings.EqualFold(asString(record["status"]), status) {
			continue
		}
		searchable := strings.ToLower(strings.Join([]string{
			asString(record["id"]), asString(record["name"]), asString(record["role"]),
			asString(record["appearance"]), asString(record["wardrobe"]), strings.Join(asStringSlice(record["tags"]), " "),
		}, " "))
		if query != "" && !strings.Contains(searchable, query) {
			continue
		}
		items = append(items, characterLibraryPublicRecord(root, record))
	}
	sort.SliceStable(items, func(i, j int) bool {
		left, right := asString(items[i]["updated_at"]), asString(items[j]["updated_at"])
		if left != right {
			return left > right
		}
		return asString(items[i]["name"]) < asString(items[j]["name"])
	})
	return map[string]any{
		"state": "ready", "items": anyMapSlice(items), "total": len(items),
		"library_revision": asInt(index["revision"]), "required_views": anyStrings(characterRequiredViews),
		"optional_views": anyStrings(characterOptionalViews),
	}, nil
}

func characterLibraryGetCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	record, _ := characterLibraryFind(index, in.CharacterID)
	if record == nil {
		return nil, himindjsonrpc.InvalidParams("character not found: " + in.CharacterID)
	}
	history, _ := os.ReadDir(characterLibraryHistoryRoot(root, asString(record["id"])))
	return map[string]any{
		"state": "ready", "character": characterLibraryPublicRecord(root, record),
		"library_revision": asInt(index["revision"]), "history_count": len(history),
		"required_views": anyStrings(characterRequiredViews), "optional_views": anyStrings(characterOptionalViews),
	}, nil
}

func writeCharacterHistory(root string, record map[string]any) (string, error) {
	dir := characterLibraryHistoryRoot(root, asString(record["id"]))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("r%04d.json", asInt(record["revision"])))
	if err := writeJSON(path, record); err != nil {
		return "", err
	}
	return workspaceRelativePath(root, path), nil
}

func characterLibrarySaveCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	raw := in.Character
	if raw == nil {
		raw = in.Value
	}
	if raw == nil {
		return nil, himindjsonrpc.InvalidParams("character is required")
	}
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	id := strings.TrimSpace(asString(raw["id"]))
	existing, position := characterLibraryFind(index, id)
	if existing != nil && in.ExpectedRevision > 0 && asInt(existing["revision"]) != in.ExpectedRevision {
		return nil, himindjsonrpc.InvalidParams("character was changed; refresh before saving")
	}
	record, normalizeErr := normalizeCharacterRecord(root, raw, existing, workspaceCharacterAssetIndex(root))
	if normalizeErr != nil {
		return nil, himindjsonrpc.InvalidParams(normalizeErr.Error())
	}
	state := "created"
	if existing != nil {
		state = "updated"
	}
	characterLibraryReplace(index, record, position)
	if err := writeCharacterLibrary(root, index); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	historyPath, historyErr := writeCharacterHistory(root, record)
	if historyErr != nil {
		return nil, himindjsonrpc.InternalError(historyErr.Error())
	}
	return map[string]any{
		"state": state, "character": characterLibraryPublicRecord(root, record),
		"library_revision": asInt(index["revision"]), "history_path": historyPath,
	}, nil
}

func characterLibraryImportCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if strings.TrimSpace(in.SeriesID) == "" && strings.TrimSpace(in.CreativeID) == "" {
		return nil, himindjsonrpc.InvalidParams("series_id or creative_id is required")
	}
	sourceCharacters := make([]map[string]any, 0)
	sourceLabel := ""
	if strings.TrimSpace(in.SeriesID) != "" {
		series, loadErr := loadDramaSeries(root, in.SeriesID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		sourceCharacters = append(sourceCharacters, asMapSlice(series["character_bible"])...)
		sourceLabel = "series:" + in.SeriesID
	}
	if strings.TrimSpace(in.CreativeID) != "" {
		creative, loadErr := loadCreative(root, in.CreativeID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		sourceCharacters = append(sourceCharacters, asMapSlice(creative.Characters["items"])...)
		if sourceLabel == "" {
			sourceLabel = "creative:" + in.CreativeID
		} else {
			sourceLabel += ",creative:" + in.CreativeID
		}
	}
	if len(sourceCharacters) == 0 {
		return map[string]any{"state": "ready", "imported": 0, "updated": 0, "items": []any{}}, nil
	}
	assets := workspaceCharacterAssetIndex(root)
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	imported := 0
	updated := 0
	items := make([]map[string]any, 0, len(sourceCharacters))
	seen := map[string]bool{}
	for _, character := range sourceCharacters {
		id := strings.TrimSpace(asString(character["id"]))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		existing, position := characterLibraryFind(index, id)
		record, normalizeErr := normalizeCharacterRecord(root, character, existing, assets)
		if normalizeErr != nil {
			return nil, himindjsonrpc.InvalidParams(normalizeErr.Error())
		}
		record["imported_from"] = sourceLabel
		record["source_character"] = cloneMapAny(character)
		if existing == nil {
			imported++
		} else {
			updated++
		}
		characterLibraryReplace(index, record, position)
		if _, historyErr := writeCharacterHistory(root, record); historyErr != nil {
			return nil, himindjsonrpc.InternalError(historyErr.Error())
		}
		items = append(items, characterLibraryPublicRecord(root, record))
	}
	if err := writeCharacterLibrary(root, index); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "ready", "imported": imported, "updated": updated, "items": anyMapSlice(items), "library_revision": asInt(index["revision"])}, nil
}

func characterRecordForCreative(record map[string]any) map[string]any {
	copy := cloneMapAny(record)
	for _, key := range []string{"usage", "thumbnail", "revision", "created_at", "updated_at", "imported_from"} {
		delete(copy, key)
	}
	copy["reference_assets"] = characterReferenceAssetIDs(record)
	copy["library_character_id"] = asString(record["id"])
	copy["identity_lock"] = asMap(record["identity_lock"])
	copy["license"] = asMap(record["license"])
	copy["views"] = anyMapSlice(asMapSlice(record["views"]))
	copy["coverage"] = asMap(record["coverage"])
	copy["character_library_snapshot"] = map[string]any{
		"character_id": asString(record["id"]),
		"revision":     asInt(record["revision"]),
		"coverage":     asMap(record["coverage"]),
		"license":      asMap(record["license"]),
		"views":        anyMapSlice(asMapSlice(record["views"])),
	}
	voice := asMap(record["voice_profile"])
	voice["samples"] = asAnySlice(voice["samples"])
	copy["voice_profile"] = voice
	return copy
}

func characterRecordForSeries(record map[string]any) map[string]any {
	copy := characterRecordForCreative(record)
	delete(copy, "library_character_id")
	copy["library_character_id"] = asString(record["id"])
	return copy
}

func characterLibrarySyncCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if strings.TrimSpace(in.CreativeID) == "" && strings.TrimSpace(in.SeriesID) == "" {
		return nil, himindjsonrpc.InvalidParams("creative_id or series_id is required")
	}
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	selected := map[string]bool{}
	for _, id := range in.CharacterIDs {
		if value := strings.TrimSpace(id); value != "" {
			selected[value] = true
		}
	}
	records := make([]map[string]any, 0)
	for _, record := range characterLibraryCharacters(index) {
		if len(selected) > 0 && !selected[asString(record["id"])] {
			continue
		}
		if strings.EqualFold(asString(record["status"]), "archived") {
			continue
		}
		records = append(records, record)
	}
	if len(records) == 0 {
		return map[string]any{"state": "blocked", "blockers": []any{map[string]any{"message": "没有可同步的角色"}}, "retryable": true}, nil
	}
	result := map[string]any{"state": "updated", "synced": len(records)}
	if strings.TrimSpace(in.CreativeID) != "" {
		creative, loadErr := loadCreative(root, in.CreativeID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		existing := asMapSlice(creative.Characters["items"])
		positions := map[string]int{}
		for i, character := range existing {
			positions[asString(character["id"])] = i
		}
		for _, record := range records {
			copied := characterRecordForCreative(record)
			id := asString(copied["id"])
			if position, ok := positions[id]; ok {
				existing[position] = copied
			} else {
				existing = append(existing, copied)
			}
		}
		creative.Characters["items"] = anyMapSlice(existing)
		creative.Revision++
		creative.Status = "draft"
		creative.Approval = map[string]any{"approved_revision": 0}
		if err := writeCreative(root, &creative); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		result["creative"] = creative
	}
	if strings.TrimSpace(in.SeriesID) != "" {
		series, loadErr := loadDramaSeries(root, in.SeriesID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		existing := asMapSlice(series["character_bible"])
		positions := map[string]int{}
		for i, character := range existing {
			positions[asString(character["id"])] = i
		}
		for _, record := range records {
			copied := characterRecordForSeries(record)
			id := asString(copied["id"])
			if position, ok := positions[id]; ok {
				existing[position] = copied
			} else {
				existing = append(existing, copied)
			}
		}
		series["character_bible"] = anyMapSlice(existing)
		if err := writeDramaSeries(root, series); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		result["series"] = series
	}
	return result, nil
}
