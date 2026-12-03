package main

import (
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const storyboardGridSchemaVersion = "himind.video.storyboard-grid-view.v1"

func normalizeStoryboardGrid(item *creativePackage) {
	if item.StoryboardGrid == nil {
		item.StoryboardGrid = map[string]any{}
	}
	grid := item.StoryboardGrid
	if strings.TrimSpace(asString(grid["schema"])) == "" {
		grid["schema"] = storyboardGridSchemaVersion
	}
	layout := int(numberFloat(grid["layout"]))
	if layout == 0 {
		layout = 9
		grid["layout"] = 9
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	shotOrder := asStringSlice(grid["shot_order"])
	if len(shotOrder) == 0 && len(shots) > 0 {
		for _, shot := range shots {
			if id := strings.TrimSpace(asString(shot["id"])); id != "" {
				shotOrder = append(shotOrder, id)
			}
		}
		grid["shot_order"] = shotOrder
	}
	if grid["shot_order"] == nil {
		grid["shot_order"] = []any{}
	}
	if grid["cell_map"] == nil || len(asMapSlice(grid["cell_map"])) == 0 {
		grid["cell_map"] = storyboardGridCells(layout, shotOrder)
	}
	if grid["selected_shot_id"] == nil {
		grid["selected_shot_id"] = ""
	}
	if grid["compare_shot_ids"] == nil {
		grid["compare_shot_ids"] = []any{}
	}
	if grid["compare_take_ids"] == nil {
		grid["compare_take_ids"] = []any{}
	}
}

func storyboardGridCells(layout int, shotOrder []string) []any {
	cols := 3
	if layout == 25 {
		cols = 5
	}
	cells := make([]any, 0, len(shotOrder))
	for index, shotID := range shotOrder {
		if index >= layout {
			break
		}
		cells = append(cells, map[string]any{
			"shot_id": shotID,
			"row":     index / cols,
			"column":  index % cols,
		})
	}
	return cells
}

func storyboardGridShots(item creativePackage) []map[string]any {
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	items := make([]map[string]any, 0, len(shots))
	for index, shot := range shots {
		takes := asMapSlice(shot["takes"])
		takeIDs := make([]string, 0, len(takes))
		for _, take := range takes {
			if id := strings.TrimSpace(asString(take["id"])); id != "" {
				takeIDs = append(takeIDs, id)
			}
		}
		items = append(items, map[string]any{
			"index": index, "id": asString(shot["id"]), "title": firstNonEmpty(asString(shot["title"]), asString(shot["visual"]), asString(shot["shot"])),
			"duration_seconds": numberFloat(shot["duration_seconds"]), "status": asString(shot["status"]),
			"scene_id": asString(shot["scene_id"]), "anchor_ids": asStringSlice(shot["anchor_ids"]), "take_ids": takeIDs,
			"provider": asString(shot["provider"]),
		})
	}
	return items
}

func validateStoryboardGrid(item creativePackage) []map[string]any {
	issues := make([]map[string]any, 0)
	grid := asMap(item.StoryboardGrid)
	schema := strings.TrimSpace(asString(grid["schema"]))
	if schema != "" && schema != storyboardGridSchemaVersion {
		issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_SCHEMA_INVALID", "storyboard_grid.schema", "宫格 schema 必须是 "+storyboardGridSchemaVersion, "使用当前 schema"))
	}
	layout := int(numberFloat(grid["layout"]))
	if layout != 9 && layout != 25 {
		issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_LAYOUT_INVALID", "storyboard_grid.layout", "宫格布局必须是 9 或 25", "修正 layout"))
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	shotIDs := map[string]bool{}
	shotOrderActual := make([]string, 0, len(shots))
	takeIDs := map[string]bool{}
	for _, shot := range shots {
		if id := strings.TrimSpace(asString(shot["id"])); id != "" {
			shotIDs[id] = true
			shotOrderActual = append(shotOrderActual, id)
		}
		for _, take := range asMapSlice(shot["takes"]) {
			if id := strings.TrimSpace(asString(take["id"])); id != "" {
				takeIDs[id] = true
			}
		}
	}
	shotOrder := asStringSlice(grid["shot_order"])
	orderSeen := map[string]bool{}
	for index, id := range shotOrder {
		if orderSeen[id] {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_SHOT_ORDER_DUPLICATE", "storyboard_grid.shot_order", fmt.Sprintf("宫格顺序第 %d 项重复: %s", index+1, id), "移除重复镜头"))
		}
		orderSeen[id] = true
		if !shotIDs[id] {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_SHOT_ORDER_UNKNOWN", "storyboard_grid.shot_order", "宫格顺序引用了不存在的镜头: "+id, "修正 shot_order"))
		}
	}
	if len(shots) > 0 {
		if len(shotOrder) != len(shotOrderActual) {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_SHOT_ORDER_MISMATCH", "storyboard_grid.shot_order", "宫格顺序必须包含全部镜头且不能缺项", "重新排列全部镜头"))
		} else {
			for index := range shotOrderActual {
				if index < len(shotOrder) && shotOrder[index] != shotOrderActual[index] {
					issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_STORYBOARD_ORDER_MISMATCH", "storyboard_grid.shot_order", "宫格顺序与 storyboard.shots 顺序不一致", "通过 grid.update 重新排序或同步宫格"))
					break
				}
			}
		}
	}
	cellSeen := map[string]bool{}
	for index, cell := range asMapSlice(grid["cell_map"]) {
		shotID := strings.TrimSpace(asString(cell["shot_id"]))
		row := int(numberFloat(cell["row"]))
		column := int(numberFloat(cell["column"]))
		cols := 3
		if layout == 25 {
			cols = 5
		}
		if shotID == "" || !shotIDs[shotID] {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_CELL_SHOT_UNKNOWN", "storyboard_grid.cell_map", fmt.Sprintf("宫格单元 #%d 引用了无效镜头", index+1), "修正 cell_map"))
		}
		if cellSeen[shotID] {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_CELL_DUPLICATE", "storyboard_grid.cell_map", "同一镜头在宫格中重复出现: "+shotID, "移除重复单元"))
		}
		cellSeen[shotID] = true
		if row < 0 || column < 0 || column >= cols || (layout == 9 && row >= 3) || (layout == 25 && row >= 5) {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_CELL_INVALID", "storyboard_grid.cell_map", fmt.Sprintf("宫格单元坐标越界: row=%d column=%d", row, column), "修正 cell_map 坐标"))
		}
	}
	if selected := strings.TrimSpace(asString(grid["selected_shot_id"])); selected != "" && !shotIDs[selected] {
		issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_SELECTED_UNKNOWN", "storyboard_grid.selected_shot_id", "当前选中的镜头不存在: "+selected, "修正 selected_shot_id"))
	}
	compareShots := asStringSlice(grid["compare_shot_ids"])
	if len(compareShots) > 4 {
		issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_COMPARE_SHOT_LIMIT", "storyboard_grid.compare_shot_ids", "最多同时比较 4 个镜头", "减少比较镜头"))
	}
	compareShotSeen := map[string]bool{}
	for _, id := range compareShots {
		if compareShotSeen[id] {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_COMPARE_SHOT_DUPLICATE", "storyboard_grid.compare_shot_ids", "比较镜头重复: "+id, "移除重复镜头"))
		}
		compareShotSeen[id] = true
		if !shotIDs[id] {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_COMPARE_SHOT_UNKNOWN", "storyboard_grid.compare_shot_ids", "比较镜头不存在: "+id, "修正 compare_shot_ids"))
		}
	}
	compareTakes := asStringSlice(grid["compare_take_ids"])
	if len(compareTakes) > 4 {
		issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_COMPARE_TAKE_LIMIT", "storyboard_grid.compare_take_ids", "最多同时比较 4 个镜头版本", "减少比较版本"))
	}
	for _, id := range compareTakes {
		if !takeIDs[id] {
			issues = append(issues, issue("CREATIVE_STORYBOARD_GRID_COMPARE_TAKE_UNKNOWN", "storyboard_grid.compare_take_ids", "比较版本不存在: "+id, "修正 compare_take_ids"))
		}
	}
	return issues
}

func storyboardGridGet(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	normalizeStoryboardGrid(&item)
	return map[string]any{
		"state": "ready", "creative_id": item.ID, "revision": item.Revision,
		"grid": item.StoryboardGrid, "shots": storyboardGridShots(item),
	}, nil
}

func storyboardGridUpdate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before updating storyboard grid")
	}
	if in.Grid == nil {
		return nil, himindjsonrpc.InvalidParams("grid is required")
	}
	grid, cloneErr := cloneMap(in.Grid)
	if cloneErr != nil {
		return nil, himindjsonrpc.InvalidParams(cloneErr.Error())
	}
	layout := int(numberFloat(grid["layout"]))
	if layout == 0 {
		layout = 9
		grid["layout"] = 9
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	shotByID := map[string]map[string]any{}
	actualOrder := make([]string, 0, len(shots))
	for _, shot := range shots {
		if id := strings.TrimSpace(asString(shot["id"])); id != "" {
			shotByID[id] = shot
			actualOrder = append(actualOrder, id)
		}
	}
	shotOrder := asStringSlice(grid["shot_order"])
	if len(shotOrder) == 0 {
		shotOrder = append([]string(nil), actualOrder...)
		grid["shot_order"] = shotOrder
	}
	if len(shotOrder) != len(actualOrder) {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_STORYBOARD_GRID_SHOT_ORDER_MISMATCH", "storyboard_grid.shot_order", "宫格顺序必须包含全部镜头", "重新排列全部镜头")}, "retryable": true}, nil
	}
	orderedShots := make([]map[string]any, 0, len(shotOrder))
	seen := map[string]bool{}
	for _, id := range shotOrder {
		shot, ok := shotByID[id]
		if !ok || seen[id] {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_STORYBOARD_GRID_SHOT_ORDER_INVALID", "storyboard_grid.shot_order", "宫格顺序包含未知或重复镜头: "+id, "修正 shot_order")}, "retryable": true}, nil
		}
		seen[id] = true
		orderedShots = append(orderedShots, shot)
	}
	item.Storyboard["shots"] = orderedShots
	item.StoryboardGrid = grid
	normalizeStoryboardGrid(&item)
	if issues := validateStoryboardGrid(item); len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues, "retryable": true}, nil
	}
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "ready", "creative": item, "grid": item.StoryboardGrid,
		"shots": storyboardGridShots(item), "next": "可选：继续比较镜头或生成镜头预览",
	}, nil
}
