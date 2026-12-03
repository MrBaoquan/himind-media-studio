package main

import (
	"strconv"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCreativeConversationPlanPreservesDraftUntilConfirmed(t *testing.T) {
	root := t.TempDir()
	invoke := func(method string, input map[string]any) (any, *himindjsonrpc.Error) {
		t.Helper()
		input["workspace_root"] = root
		return handle(himindjsonrpc.Request{Method: "media.workbench." + method, Params: mustJSON(t, input)})
	}
	created, err := invoke("creative.create", map[string]any{
		"title": "验证样稿", "brief": map[string]any{"goal": "原目标", "audience": "本地用户"},
	})
	if err != nil {
		t.Fatal(err)
	}
	draft := asMap(created)["creative"].(creativePackage)
	target := map[string]any{"kind": "creative-goal", "id": draft.ID, "version": strconv.Itoa(draft.Revision)}
	context, err := invoke("conversation.context", map[string]any{"target": target})
	if err != nil || asMap(asMap(context)["data"])["goal"] != "原目标" {
		t.Fatalf("invalid scoped context: %#v %v", context, err)
	}
	args := map[string]any{"target": target, "schema": creativeConversationProposalSchema, "text": "新目标",
		"request": "12345678-1234-1234-1234-123456789abc"}
	first, err := invoke("conversation.proposal.stage", args)
	if err != nil {
		t.Fatal(err)
	}
	planID := asMap(asMap(first)["plan"])["plan_id"]
	second, err := invoke("conversation.proposal.stage", args)
	if err != nil || asMap(asMap(second)["plan"])["plan_id"] != planID {
		t.Fatalf("staging must be idempotent: %#v %v", second, err)
	}
	current, loadErr := loadCreative(root, draft.ID)
	if loadErr != nil || current.Revision != draft.Revision || current.Brief["goal"] != "原目标" {
		t.Fatalf("staging changed the creative: %#v %v", current.Brief, loadErr)
	}
	apply := map[string]any{"creative_id": draft.ID, "plan_id": planID, "expected_updated_at": draft.UpdatedAt, "confirmed": false}
	if _, err := invoke("creative.ai-draft.apply", apply); err == nil {
		t.Fatal("unconfirmed apply succeeded")
	}
	apply["confirmed"] = true
	result, err := invoke("creative.ai-draft.apply", apply)
	if err != nil {
		t.Fatal(err)
	}
	applied := asMap(result)["creative"].(creativePackage)
	if applied.Brief["goal"] != "新目标" || applied.Brief["audience"] != draft.Brief["audience"] {
		t.Fatalf("unexpected brief: %#v", applied.Brief)
	}
	if _, err := invoke("conversation.proposal.stage", args); err == nil {
		t.Fatal("stale proposal was staged")
	}
	undo, err := invoke("creative.ai-draft.undo", map[string]any{
		"creative_id": draft.ID, "plan_id": planID, "expected_updated_at": applied.UpdatedAt,
	})
	if err != nil || asMap(undo)["creative"].(creativePackage).Brief["goal"] != "原目标" {
		t.Fatalf("creative goal was not restored: %v", err)
	}
}
