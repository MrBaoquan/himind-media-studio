package main

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const creativeConversationProposalSchema = "himind.media-workbench.creative-goal.v1"

func creativeConversation(request himindjsonrpc.Request) (any, *himindjsonrpc.Error) {
	var in struct {
		Workspace string `json:"workspace_root"`
		Target    struct {
			Kind    string `json:"kind"`
			ID      string `json:"id"`
			Version string `json:"version"`
		} `json:"target"`
		Schema  string `json:"schema"`
		Text    string `json:"text"`
		Request string `json:"request"`
	}
	if err := himindjsonrpc.DecodeParams(request, &in); err != nil {
		return nil, err
	}
	if in.Target.Kind == creativeCopilotTargetKind {
		switch request.Method {
		case "media.workbench.conversation.context":
			return creativeCopilotContext(in.Workspace, in.Target.Kind, in.Target.ID, in.Target.Version)
		case "media.workbench.conversation.proposal.stage":
			return creativeCopilotStageProposal(in.Workspace, in.Target.Kind, in.Target.ID, in.Target.Version, in.Schema, in.Text, in.Request)
		default:
			return nil, himindjsonrpc.InvalidParams("创作副驾请求类型无效")
		}
	}
	root, err := workspace(in.Workspace)
	if err != nil || in.Target.Kind != "creative-goal" || !idPattern.MatchString(in.Target.ID) {
		return nil, himindjsonrpc.InvalidParams("创作稿目标不可用")
	}
	staging := request.Method == "media.workbench.conversation.proposal.stage"
	if staging {
		unlock, err := lockCreativeMutation(root, in.Target.ID)
		if err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		defer unlock()
	}
	item, err := loadCreative(root, in.Target.ID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("创作稿已移除或无法读取")
	}
	version := strconv.Itoa(item.Revision)
	if in.Target.Version != "" && in.Target.Version != version {
		return nil, himindjsonrpc.InvalidParams("PLUGIN_CONVERSATION_CONTEXT_STALE")
	}
	if !staging {
		return map[string]any{
			"schema": "himind.plugin-conversation.context.v1",
			"target": map[string]any{"kind": in.Target.Kind, "id": item.ID, "version": version},
			"label":  item.Title + " · 创作目标",
			"data": map[string]any{"title": item.Title, "goal": asString(item.Brief["goal"]),
				"audience": asString(item.Brief["audience"]), "platform": asString(item.Brief["platform"]),
				"duration_seconds": asInt(item.Brief["duration_seconds"])},
			"proposal_schema":       creativeConversationProposalSchema,
			"proposal_instructions": "先判断用户意图。问候、讨论或一般问答直接自然语言回答，不返回 proposal。只有用户明确要求改写创作目标时，才返回 proposal；text 是修改后的完整目标，保留原语言，最多 400 字。",
		}, nil
	}
	goal := strings.TrimSpace(in.Text)
	if in.Target.Version == "" || in.Schema != creativeConversationProposalSchema || goal == "" ||
		utf8.RuneCountInString(goal) > 400 || len(in.Request) != 36 {
		return nil, himindjsonrpc.InvalidParams("请提交符合当前创作稿版本的目标提案")
	}
	if goal == asString(item.Brief["goal"]) {
		return nil, himindjsonrpc.InvalidParams("提案与当前创作目标相同")
	}
	brief, err := cloneMap(item.Brief)
	if err != nil || brief == nil {
		return nil, himindjsonrpc.InternalError("无法生成创作目标预览")
	}
	brief["goal"] = goal
	sections := map[string]any{"brief": brief}
	digest := sha256.Sum256([]byte(item.ID + "|" + version + "|" + in.Request + "|" + goal))
	planID := fmt.Sprintf("ai-draft-%x", digest[:16])
	if existing, err := loadCreativeAIDraft(root, item.ID, planID); err == nil {
		return map[string]any{"state": "planned", "plan": existing}, nil
	}
	plan := map[string]any{
		"schema": creativeAIDraftSchema, "plan_id": planID, "mode": "drama",
		"target":        map[string]any{"kind": "creative", "id": item.ID, "label": item.Title, "section": "brief"},
		"base_revision": item.Revision, "intent": "改写创作目标",
		"impact": creativeAIDraftImpact(sections), "missing": []any{}, "warnings": []any{},
		"preview":  map[string]any{"sections": sections},
		"apply":    map[string]any{"adapter": "creative.ai-draft", "payload": map[string]any{"plan_id": planID}},
		"undo":     map[string]any{"strategy": "creative.revision.restore", "token": fmt.Sprintf("%s:%d", item.ID, item.Revision)},
		"sections": sections, "status": "planned", "created_at": now(), "updated_at": now(),
	}
	if err := writeCreativeAIDraft(root, item.ID, planID, plan); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "planned", "plan": plan}, nil
}
