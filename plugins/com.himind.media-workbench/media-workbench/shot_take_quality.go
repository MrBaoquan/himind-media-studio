package main

import (
	"strings"
)

func shotTakeQARequirement(root string, take map[string]any) string {
	path := strings.TrimSpace(asString(take["path"]))
	if path == "" {
		path = strings.TrimSpace(asString(asMap(take["generation_manifest"])["path"]))
	}
	if !isShotVideoPath(path) {
		return ""
	}
	qa := asMap(take["qa"])
	if strings.TrimSpace(asString(take["qa_status"])) != "passed" || qa["passed"] != true {
		return "VIDEO_TAKE_QA_REQUIRED"
	}
	qaHash := strings.TrimSpace(asString(qa["media_sha256"]))
	if qaHash == "" {
		return "VIDEO_TAKE_QA_STALE"
	}
	if takeHash := strings.TrimSpace(asString(take["sha256"])); takeHash != "" && !strings.EqualFold(takeHash, qaHash) {
		return "VIDEO_TAKE_QA_STALE"
	}
	resolved, err := workspaceFile(root, path)
	if err != nil {
		return "VIDEO_TAKE_MEDIA_MISSING"
	}
	currentHash, err := fileSHA256(resolved)
	if err != nil {
		return "VIDEO_TAKE_MEDIA_MISSING"
	}
	if !strings.EqualFold(currentHash, qaHash) {
		return "VIDEO_TAKE_QA_STALE"
	}
	return ""
}

func shotTakeQARequirementMessage(code string) string {
	switch code {
	case "VIDEO_TAKE_QA_REQUIRED":
		return "视频版本尚未通过检查，请先完成视频检查再采用或加入时间线"
	case "VIDEO_TAKE_QA_STALE":
		return "视频文件已变化或检查报告已失效，请重新检查后再采用或加入时间线"
	case "VIDEO_TAKE_MEDIA_MISSING":
		return "视频文件无法读取，请重新挂载视频后再试"
	default:
		return "视频版本检查状态无效，请重新检查后再试"
	}
}
