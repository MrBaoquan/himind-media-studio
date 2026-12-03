package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// drama_series.go 是创作台应用层的系列/分集与制作板聚合。
// CreativePackage 仍是单集制作单元；Series 只保存跨集的叙事和角色圣经，
// 不进入 Agent Core、Capability 通用模型或视频渲染协议。
const dramaSeriesDir = "drama-series"
const dramaSeriesSchema = "himind.video.drama-series.v1"

func dramaSeriesRoot(root string) string {
	return filepath.Join(root, metadataDir, dramaSeriesDir)
}

func dramaSeriesFile(root, id string) string {
	return filepath.Join(dramaSeriesRoot(root), id+".json")
}

func loadDramaSeries(root, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if !idPattern.MatchString(id) {
		return nil, fmt.Errorf("invalid series_id")
	}
	var item map[string]any
	if err := readJSON(dramaSeriesFile(root, id), &item); err != nil {
		return nil, fmt.Errorf("drama series not found: %s", id)
	}
	normalizeDramaSeries(item)
	return item, nil
}

func writeDramaSeries(root string, item map[string]any) error {
	expected := asString(item["updated_at"])
	normalizeDramaSeries(item)
	if err := os.MkdirAll(dramaSeriesRoot(root), 0755); err != nil {
		return err
	}
	path := dramaSeriesFile(root, asString(item["id"]))
	unlock, err := acquireFilePathLock(path+".mutation.lock", creativeLockTimeout)
	if err != nil {
		return err
	}
	defer unlock()
	var existing map[string]any
	previous := ""
	if err := readJSON(path, &existing); err == nil {
		previous = asString(existing["updated_at"])
		if expected != "" && expected != previous {
			return fmt.Errorf("系列已在其他位置更新。当前修改仍保留，请下载本机草稿后重新打开系列核对。")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	item["updated_at"] = nextDramaSeriesStamp(previous, now())
	return writeJSON(path, item)
}

// The system clock may repeat a tick or move backwards; the saved version must advance.
func nextDramaSeriesStamp(previous, current string) string {
	oldTime, oldErr := time.Parse(time.RFC3339Nano, previous)
	newTime, newErr := time.Parse(time.RFC3339Nano, current)
	if oldErr == nil && newErr == nil && !newTime.After(oldTime) {
		return oldTime.Add(time.Nanosecond).UTC().Format(time.RFC3339Nano)
	}
	return current
}

func normalizeDramaSeries(item map[string]any) {
	if item == nil {
		return
	}
	if asString(item["schema"]) == "" {
		item["schema"] = dramaSeriesSchema
	}
	if _, ok := item["episodes"]; !ok || item["episodes"] == nil {
		item["episodes"] = []any{}
	}
	if _, ok := item["story_bible"]; !ok || item["story_bible"] == nil {
		item["story_bible"] = map[string]any{}
	}
	if _, ok := item["character_bible"]; !ok || item["character_bible"] == nil {
		item["character_bible"] = []any{}
	}
	if asString(item["created_at"]) == "" {
		item["created_at"] = now()
	}
	if asString(item["updated_at"]) == "" {
		item["updated_at"] = now()
	}
}

func dramaSeriesSaveCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	raw := in.Series
	if raw == nil {
		raw = in.Value
	}
	item := cloneMapAny(raw)
	title := strings.TrimSpace(asString(item["title"]))
	if title == "" {
		return nil, himindjsonrpc.InvalidParams("series.title is required")
	}
	id := strings.TrimSpace(asString(item["id"]))
	state := "updated"
	if id == "" {
		id = newID("series")
		state = "created"
	}
	if !idPattern.MatchString(id) {
		return nil, himindjsonrpc.InvalidParams("series.id must be a stable ASCII id")
	}
	if existing, loadErr := loadDramaSeries(root, id); loadErr == nil {
		if expected := asString(item["updated_at"]); expected != "" && expected != asString(existing["updated_at"]) {
			return nil, himindjsonrpc.InvalidParams("系列已在其他位置更新。当前修改仍保留，请下载本机草稿后重新打开系列核对。")
		}
		if asString(item["created_at"]) == "" {
			item["created_at"] = asString(existing["created_at"])
		}
	}
	item["id"] = id
	item["title"] = title
	if asString(item["schema"]) == "" {
		item["schema"] = dramaSeriesSchema
	}
	if state == "created" && asString(item["created_at"]) == "" {
		item["created_at"] = now()
	}
	episodes := asAnySlice(item["episodes"])
	seenIDs := map[string]bool{}
	seenNumbers := map[int]bool{}
	normalizedEpisodes := make([]any, 0, len(episodes))
	for index, rawEpisode := range episodes {
		episode := asMap(rawEpisode)
		episodeID := strings.TrimSpace(asString(episode["id"]))
		if episodeID == "" {
			episodeID = fmt.Sprintf("ep-%02d", index+1)
		}
		if seenIDs[episodeID] {
			return nil, himindjsonrpc.InvalidParams("duplicate episode id: " + episodeID)
		}
		seenIDs[episodeID] = true
		number := asInt(episode["number"])
		if number <= 0 {
			number = index + 1
		}
		if seenNumbers[number] {
			return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("duplicate episode number: %d", number))
		}
		seenNumbers[number] = true
		episode["id"] = episodeID
		episode["number"] = number
		if strings.TrimSpace(asString(episode["status"])) == "" {
			episode["status"] = "draft"
		}
		normalizedEpisodes = append(normalizedEpisodes, episode)
	}
	item["episodes"] = normalizedEpisodes
	if err := writeDramaSeries(root, item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": state, "series": item, "path": workspaceRelativePath(root, dramaSeriesFile(root, id))}, nil
}

func dramaSeriesListCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	entries, readErr := os.ReadDir(dramaSeriesRoot(root))
	if readErr != nil && !os.IsNotExist(readErr) {
		return nil, himindjsonrpc.InternalError(readErr.Error())
	}
	items := make([]map[string]any, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		item, loadErr := loadDramaSeries(root, id)
		if loadErr != nil {
			continue
		}
		episodes := asMapSlice(item["episodes"])
		items = append(items, map[string]any{
			"id": asString(item["id"]), "title": asString(item["title"]), "logline": asString(item["logline"]),
			"genre": asString(item["genre"]), "episode_count": len(episodes), "updated_at": asString(item["updated_at"]),
			"character_count": len(asMapSlice(item["character_bible"])),
		})
	}
	sort.SliceStable(items, func(i, j int) bool { return asString(items[i]["updated_at"]) > asString(items[j]["updated_at"]) })
	return map[string]any{"items": items, "total": len(items), "workspace_root": root}, nil
}

func dramaSeriesGetCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	seriesID := strings.TrimSpace(firstNonEmpty(in.SeriesID, asString(asMap(in.Value)["series_id"])))
	item, loadErr := loadDramaSeries(root, seriesID)
	if loadErr != nil {
		return nil, himindjsonrpc.InvalidParams(loadErr.Error())
	}
	return map[string]any{"series": item, "board": dramaSeriesBoard(root, item)}, nil
}

func dramaEpisodeCreateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	seriesID := strings.TrimSpace(firstNonEmpty(in.SeriesID, asString(asMap(in.Value)["series_id"])))
	series, loadErr := loadDramaSeries(root, seriesID)
	if loadErr != nil {
		return nil, himindjsonrpc.InvalidParams(loadErr.Error())
	}
	episodeInput := asMap(in.Episode)
	number := asInt(episodeInput["number"])
	if number <= 0 {
		number = len(asMapSlice(series["episodes"])) + 1
	}
	title := strings.TrimSpace(asString(episodeInput["title"]))
	if title == "" {
		title = fmt.Sprintf("第 %d 集", number)
	}
	goal := strings.TrimSpace(asString(episodeInput["goal"]))
	if goal == "" {
		goal = title + "：推进系列主线并留下下一集钩子"
	}
	duration := numberFloat(episodeInput["target_duration_seconds"])
	if duration <= 0 {
		duration = 90
	}
	payloadBrief := map[string]any{
		"title": title, "goal": goal, "duration_seconds": duration, "platform": "douyin",
	}
	created, createErr := creativeCreate(requestInput{
		WorkspaceRoot: root, Title: title, CreativeBrief: goal, Brief: payloadBrief,
	})
	if createErr != nil {
		return nil, createErr
	}
	createdMap := asMap(created)
	creative, ok := createdMap["creative"].(creativePackage)
	if !ok {
		return nil, himindjsonrpc.InternalError("creative.create did not return a CreativePackage")
	}
	episodeID := strings.TrimSpace(asString(episodeInput["id"]))
	if episodeID == "" {
		episodeID = fmt.Sprintf("ep-%02d", number)
	}
	creative.Links["series_id"] = seriesID
	creative.Links["episode_id"] = episodeID
	creative.Links["episode_number"] = number
	if creative.Story == nil {
		creative.Story = map[string]any{}
	}
	creative.Story["episode_number"] = number
	if strings.TrimSpace(asString(creative.Story["logline"])) == "" {
		creative.Story["logline"] = goal
	}
	if creative.Production == nil {
		creative.Production = map[string]any{}
	}
	creative.Production["duration_seconds"] = duration
	if asMap(series["story_bible"]) != nil {
		copyDramaStoryBible(&creative, asMap(series["story_bible"]))
	}
	if value, _ := episodeInput["copy_characters"].(bool); value {
		copyDramaCharacters(&creative, asMapSlice(series["character_bible"]))
	}
	if err := writeCreative(root, &creative); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	episode := cloneMapAny(episodeInput)
	episode["id"] = episodeID
	episode["number"] = number
	episode["title"] = title
	episode["goal"] = goal
	episode["target_duration_seconds"] = duration
	episode["creative_id"] = creative.ID
	episode["status"] = firstNonEmpty(asString(episode["status"]), "draft")
	episodes := asAnySlice(series["episodes"])
	episodes = append(episodes, episode)
	series["episodes"] = episodes
	if err := writeDramaSeries(root, series); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "created", "series": series, "episode": episode, "creative": creative}, nil
}

func dramaCharacterSyncCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	seriesID := strings.TrimSpace(firstNonEmpty(in.SeriesID, asString(asMap(in.Value)["series_id"])))
	series, loadErr := loadDramaSeries(root, seriesID)
	if loadErr != nil {
		return nil, himindjsonrpc.InvalidParams(loadErr.Error())
	}
	item, creativeErr := loadCreative(root, in.CreativeID)
	if creativeErr != nil {
		return nil, himindjsonrpc.InvalidParams(creativeErr.Error())
	}
	if len(asMapSlice(series["character_bible"])) == 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("DRAMA_CHARACTER_BIBLE_EMPTY", "series.character_bible", "系列角色圣经为空，无法同步", "先补充角色圣经")}, "retryable": true}, nil
	}
	copyDramaCharacters(&item, asMapSlice(series["character_bible"]))
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "updated", "series": series, "creative": item, "synced": len(asMapSlice(series["character_bible"]))}, nil
}

func dramaProductionBoardCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	seriesID := strings.TrimSpace(firstNonEmpty(in.SeriesID, asString(asMap(in.Value)["series_id"])))
	series, loadErr := loadDramaSeries(root, seriesID)
	if loadErr != nil {
		return nil, himindjsonrpc.InvalidParams(loadErr.Error())
	}
	return map[string]any{"state": "ready", "series": series, "board": dramaSeriesBoard(root, series)}, nil
}

func dramaSeriesBoard(root string, series map[string]any) map[string]any {
	episodes := asMapSlice(series["episodes"])
	rows := make([]map[string]any, 0, len(episodes))
	totalPercent := 0
	for _, episode := range episodes {
		row := dramaEpisodeBoardRow(root, series, episode)
		rows = append(rows, row)
		totalPercent += asInt(row["readiness_percent"])
	}
	overall := 0
	if len(rows) > 0 {
		overall = totalPercent / len(rows)
	}
	workflowStages := []string{"story", "script", "storyboard", "review", "delivered"}
	stageReady := map[string]int{"story": 0, "script": 0, "storyboard": 0, "review": 0, "delivered": 0}
	for _, row := range rows {
		stage := asString(row["stage"])
		for index, candidate := range workflowStages {
			if candidate == stage {
				for readyIndex := 0; readyIndex <= index; readyIndex++ {
					stageReady[workflowStages[readyIndex]]++
				}
				break
			}
		}
	}
	currentStage := "story"
	for _, stage := range workflowStages {
		if len(rows) > 0 && stageReady[stage] >= len(rows) {
			currentStage = stage
		}
	}
	return map[string]any{
		"schema": "himind.video.drama-production-board.v1", "series_id": asString(series["id"]),
		"episode_count": len(rows), "overall_readiness_percent": overall,
		"episodes": rows, "continuity": dramaSeriesContinuity(root, series),
		"workflow":   map[string]any{"stages": workflowStages, "stage_counts": stageReady, "current_stage": currentStage, "resumable": true},
		"updated_at": now(),
	}
}

func dramaEpisodeBoardRow(root string, series map[string]any, episode map[string]any) map[string]any {
	creativeID := strings.TrimSpace(asString(episode["creative_id"]))
	row := map[string]any{
		"episode_id": asString(episode["id"]), "number": asInt(episode["number"]), "title": asString(episode["title"]),
		"creative_id": creativeID, "status": firstNonEmpty(asString(episode["status"]), "draft"),
		"readiness_percent": 0, "blockers": []map[string]any{}, "warnings": []map[string]any{},
	}
	if creativeID == "" {
		row["blockers"] = []map[string]any{issue("DRAMA_EPISODE_CREATIVE_MISSING", "episodes.creative_id", "分集还没有关联创作稿", "创建分集或绑定已有 CreativePackage")}
		return row
	}
	item, err := loadCreative(root, creativeID)
	if err != nil {
		row["blockers"] = []map[string]any{issue("DRAMA_EPISODE_CREATIVE_NOT_FOUND", "episodes.creative_id", "分集创作稿不存在: "+creativeID, "修复分集关联")}
		return row
	}
	shots := asMapSlice(item.Storyboard["shots"])
	beats := asMapSlice(item.Script["beats"])
	scenes := asMapSlice(item.Scenes["items"])
	characters := asMapSlice(item.Characters["items"])
	shotRows := make([]map[string]any, 0, len(shots))
	selectedTakes, qaPassed, qaFailed, continuityPending, continuityRetake := 0, 0, 0, 0, 0
	for _, shot := range shots {
		takes := asMapSlice(shot["takes"])
		selectedTakeID := strings.TrimSpace(asString(shot["selected_take_id"]))
		selected := false
		for _, take := range takes {
			if strings.TrimSpace(asString(take["id"])) == selectedTakeID {
				selected = true
				if asString(take["qa_status"]) == "passed" {
					qaPassed++
				}
				if asString(take["qa_status"]) == "failed" {
					qaFailed++
				}
			}
		}
		if selected {
			selectedTakes++
		}
		reviewStatus := strings.TrimSpace(asString(asMap(shot["continuity_review"])["status"]))
		if reviewStatus == "" || reviewStatus == "pending" || reviewStatus == "stale" {
			continuityPending++
		}
		if reviewStatus == "retake" {
			continuityRetake++
		}
		shotRows = append(shotRows, map[string]any{
			"shot_id": asString(shot["id"]), "scene_id": asString(shot["scene_id"]), "beat_id": asString(shot["beat_id"]),
			"selected_take_id": selectedTakeID, "takes": len(takes), "selected": selected,
			"qa_status":                firstNonEmpty(asString(asMap(shot["selected_take"])["qa_status"]), asString(shot["qa_status"])),
			"continuity_review_status": firstNonEmpty(reviewStatus, "pending"),
		})
	}
	blockers := make([]map[string]any, 0)
	warnings := make([]map[string]any, 0)
	if len(beats) == 0 {
		blockers = append(blockers, issue("DRAMA_SCRIPT_EMPTY", "script", "分集没有脚本段落", "先完成脚本"))
	}
	if len(scenes) == 0 {
		warnings = append(warnings, issue("DRAMA_SCENES_EMPTY", "scenes", "分集没有分场", "补齐场景与场景目标"))
	}
	if len(shots) == 0 {
		blockers = append(blockers, issue("DRAMA_STORYBOARD_EMPTY", "storyboard", "分集没有分镜", "把脚本拆成镜头"))
	}
	if len(shots) > 0 && selectedTakes < len(shots) {
		blockers = append(blockers, issue("DRAMA_TAKES_PENDING", "storyboard.shots", fmt.Sprintf("%d/%d 个镜头还没有采用 Take", selectedTakes, len(shots)), "逐镜选择或生成可用 Take"))
	}
	if qaFailed > 0 {
		blockers = append(blockers, issue("DRAMA_TAKE_QA_FAILED", "storyboard.shots.takes", fmt.Sprintf("%d 个已采用 Take 的 QA 未通过", qaFailed), "修复或重新生成 Take"))
	}
	if continuityRetake > 0 {
		blockers = append(blockers, issue("DRAMA_CONTINUITY_RETAKE", "storyboard.shots.continuity_review", fmt.Sprintf("%d 个镜头要求重拍/重做", continuityRetake), "处理连续性重拍任务"))
	}
	if continuityPending > 0 && len(shots) > 0 {
		warnings = append(warnings, issue("DRAMA_CONTINUITY_PENDING", "storyboard.shots.continuity_review", fmt.Sprintf("%d 个镜头连续性尚未复核", continuityPending), "运行连续性审计并逐对确认"))
	}
	projectID := strings.TrimSpace(asString(item.Links["project_id"]))
	timelineReady := false
	if projectID != "" {
		if project, projectErr := loadProject(root, projectID); projectErr == nil {
			timelineReady = project.Recipe != nil || project.VideoOut != ""
		}
	}
	if !timelineReady {
		warnings = append(warnings, issue("DRAMA_TIMELINE_PENDING", "links.project_id", "分集还没有可交付的时间线/项目", "完成分镜后生成或打开时间线"))
	}
	if len(characters) == 0 {
		warnings = append(warnings, issue("DRAMA_CHARACTERS_EMPTY", "characters", "分集没有角色设定", "同步系列角色圣经并补充本集角色"))
	}
	readiness := 0
	if len(beats) > 0 {
		readiness += 20
	}
	if len(scenes) > 0 {
		readiness += 10
	}
	if len(shots) > 0 {
		readiness += 20
	}
	if len(shots) > 0 && selectedTakes >= len(shots) && qaFailed == 0 {
		readiness += 25
	}
	if len(characters) > 0 {
		readiness += 10
	}
	if timelineReady {
		readiness += 15
	}
	if asString(item.ScriptReview["status"]) == "passed" {
		readiness += 5
	}
	if readiness > 100 {
		readiness = 100
	}
	stage := "story"
	if len(beats) > 0 {
		stage = "script"
	}
	if len(shots) > 0 {
		stage = "storyboard"
	}
	if len(shots) > 0 && selectedTakes >= len(shots) && qaFailed == 0 {
		stage = "review"
	}
	if timelineReady {
		stage = "delivered"
	}
	nextAction := map[string]any{"kind": "story", "label": "完成故事与分场", "target": "scenes"}
	if len(beats) > 0 {
		nextAction = map[string]any{"kind": "script", "label": "完成脚本与创意审查", "target": "script"}
	}
	if len(shots) > 0 {
		nextAction = map[string]any{"kind": "production", "label": "生成并采用每镜 Take", "target": "storyboard"}
	}
	if len(shots) > 0 && selectedTakes >= len(shots) && qaFailed == 0 {
		nextAction = map[string]any{"kind": "review", "label": "完成连续性/音频/时间线审片", "target": "review"}
	}
	if timelineReady {
		nextAction = map[string]any{"kind": "delivery", "label": "人工审片并导出", "target": "production"}
	}
	row["creative_revision"] = item.Revision
	row["status"] = firstNonEmpty(asString(item.Status), asString(episode["status"]))
	row["readiness_percent"] = readiness
	row["stage"] = stage
	row["next_action"] = nextAction
	row["counts"] = map[string]any{"characters": len(characters), "scenes": len(scenes), "beats": len(beats), "shots": len(shots), "selected_takes": selectedTakes, "qa_passed_takes": qaPassed}
	row["timeline_ready"] = timelineReady
	row["project_id"] = projectID
	row["blockers"] = blockers
	row["warnings"] = warnings
	row["shots"] = shotRows
	return row
}

func dramaSeriesContinuity(root string, series map[string]any) map[string]any {
	episodes := asMapSlice(series["episodes"])
	bible := asMapSlice(series["character_bible"])
	issues := make([]map[string]any, 0)
	characterRows := make([]map[string]any, 0)
	for _, expected := range bible {
		id := strings.TrimSpace(asString(expected["id"]))
		if id == "" {
			continue
		}
		row := map[string]any{"id": id, "name": asString(expected["name"]), "episodes": map[string]any{}, "state": "consistent"}
		baseline := dramaCharacterContinuitySnapshot(expected)
		for _, episode := range episodes {
			creativeID := asString(episode["creative_id"])
			if creativeID == "" {
				continue
			}
			item, err := loadCreative(root, creativeID)
			if err != nil {
				continue
			}
			found := map[string]any{}
			for _, character := range asMapSlice(item.Characters["items"]) {
				if strings.TrimSpace(asString(character["continuity_key"])) == id || strings.TrimSpace(asString(character["id"])) == id {
					found = character
					break
				}
			}
			if len(found) == 0 {
				issues = append(issues, issue("DRAMA_CHARACTER_MISSING_IN_EPISODE", "episodes."+asString(episode["id"]), fmt.Sprintf("角色 %s 未出现在第 %d 集", firstNonEmpty(asString(expected["name"]), id), asInt(episode["number"])), "同步角色圣经后补充本集角色设定"))
				row["state"] = "incomplete"
				continue
			}
			snapshot := dramaCharacterContinuitySnapshot(found)
			row["episodes"].(map[string]any)[asString(episode["id"])] = map[string]any{"appearance": asString(found["appearance"]), "wardrobe": asString(found["wardrobe"]), "voice_profile": asMap(found["voice_profile"]), "reference_assets": asStringSlice(found["reference_assets"]), "status": asString(found["status"]), "snapshot": snapshot}
			if len(asStringSlice(found["reference_assets"])) == 0 {
				issues = append(issues, issue("DRAMA_CHARACTER_REFERENCE_MISSING", "characters."+id, fmt.Sprintf("角色 %s 在第 %d 集缺少参考资产", firstNonEmpty(asString(expected["name"]), id), asInt(episode["number"])), "补充角色参考图或资产锚点"))
				row["state"] = "incomplete"
			}
			for _, key := range []string{"appearance", "wardrobe", "voice_profile", "reference_assets"} {
				if baseline[key] == "" || snapshot[key] == "" || baseline[key] == snapshot[key] {
					continue
				}
				issues = append(issues, issue("DRAMA_CHARACTER_"+strings.ToUpper(key)+"_DRIFT", "characters."+id, fmt.Sprintf("角色 %s 在第 %d 集的 %s 与角色圣经/其他分集不一致", firstNonEmpty(asString(expected["name"]), id), asInt(episode["number"]), key), "确认是否有意变化；如非剧情需要，改回共用角色连续性设定"))
				row["state"] = "incomplete"
			}
		}
		characterRows = append(characterRows, row)
	}
	for _, episode := range episodes {
		creativeID := asString(episode["creative_id"])
		if creativeID == "" {
			continue
		}
		item, err := loadCreative(root, creativeID)
		if err != nil {
			continue
		}
		for _, shot := range asMapSlice(item.Storyboard["shots"]) {
			for _, characterID := range asStringSlice(shot["character_ids"]) {
				if len(bible) > 0 && !dramaCharacterInBible(bible, characterID) {
					issues = append(issues, issue("DRAMA_SHOT_CHARACTER_OUTSIDE_BIBLE", "storyboard."+asString(shot["id"]), "镜头引用了角色圣经之外的 ID: "+characterID, "同步角色或修正镜头 character_ids"))
				}
			}
		}
	}
	return map[string]any{"characters": characterRows, "issues": issues, "state": "needs_review", "issue_count": len(issues)}
}

func dramaCharacterContinuitySnapshot(character map[string]any) map[string]string {
	assets := asStringSlice(character["reference_assets"])
	sort.Strings(assets)
	voice, _ := json.Marshal(asMap(character["voice_profile"]))
	return map[string]string{
		"appearance":       strings.TrimSpace(asString(character["appearance"])),
		"wardrobe":         strings.TrimSpace(asString(character["wardrobe"])),
		"voice_profile":    string(voice),
		"reference_assets": strings.Join(assets, "|"),
	}
}
func dramaCharacterInBible(bible []map[string]any, id string) bool {
	for _, item := range bible {
		if asString(item["id"]) == id || asString(item["continuity_key"]) == id {
			return true
		}
	}
	return false
}

func copyDramaStoryBible(item *creativePackage, bible map[string]any) {
	if item.Story == nil {
		item.Story = map[string]any{}
	}
	for _, key := range []string{"theme", "tone", "world_rules", "visual_rules", "continuity_rules"} {
		if value, ok := bible[key]; ok {
			item.Story[key] = value
		}
	}
}

func copyDramaCharacters(item *creativePackage, bible []map[string]any) {
	if item.Characters == nil {
		item.Characters = map[string]any{"items": []any{}}
	}
	existing := asMapSlice(item.Characters["items"])
	byID := map[string]int{}
	for index, character := range existing {
		byID[strings.TrimSpace(asString(character["id"]))] = index
	}
	for _, source := range bible {
		id := strings.TrimSpace(asString(source["id"]))
		if id == "" {
			continue
		}
		copied := cloneMapAny(source)
		if asString(copied["continuity_key"]) == "" {
			copied["continuity_key"] = id
		}
		if index, ok := byID[id]; ok {
			existing[index] = copied
		} else {
			existing = append(existing, copied)
		}
	}
	item.Characters["items"] = anyMapSlice(existing)
}

func anyValueSlice(values []map[string]any) []any {
	result := make([]any, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	return result
}
