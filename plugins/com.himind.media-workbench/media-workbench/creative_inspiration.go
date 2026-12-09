package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const ideaSeedSchema = "himind.media.idea-seed.v1"
const contentCopySchema = "himind.media.content-copy.v1"

func validateCreativeCopy(copy map[string]any) error {
	if asString(copy["schema"]) != contentCopySchema {
		return errors.New("文字内容需为himind.media.content-copy.v1")
	}
	if screen := asMap(copy["screen"]); len(screen) > 0 {
		if strings.TrimSpace(asString(screen["main"])) == "" {
			return errors.New("屏幕主标题不能为空")
		}
		if len([]rune(asString(screen["main"]))) > 60 || len([]rune(asString(screen["sub"]))) > 120 {
			return errors.New("屏幕主标题最多60字，副标题最多120字")
		}
	}
	return nil
}

func creativeImportSeed(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := validateProjectLocation(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	adoption := strings.TrimSpace(in.AdoptionID)
	if !idPattern.MatchString(adoption) {
		return nil, himindjsonrpc.InvalidParams("adoption_id需为2–64位小写字母、数字、下划线或连字符")
	}
	seed, err := cloneMap(in.IdeaSeed)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(seed["schema"]) != ideaSeedSchema {
		return nil, himindjsonrpc.InvalidParams("idea_seed格式不受支持")
	}
	for _, key := range []string{"idea_id", "profile_id", "context_id", "title", "angle"} {
		if strings.TrimSpace(asString(seed[key])) == "" {
			return nil, himindjsonrpc.InvalidParams("idea_seed缺少" + key)
		}
	}
	if asInt(seed["idea_revision"]) < 1 {
		return nil, himindjsonrpc.InvalidParams("idea_revision需大于0")
	}
	duration, numeric := schemaNumber(seed["duration_seconds"])
	if !numeric || duration < 1 || duration > 300 {
		return nil, himindjsonrpc.InvalidParams("创作时长需为1–300秒")
	}
	path := asString(seed["creative_path"])
	switch path {
	case "short_montage", "source_cut", "mv", "explainer", "drama", "style_transfer":
	default:
		return nil, himindjsonrpc.InvalidParams("创作路径无效")
	}
	selected := asMap(seed["selected_copy"])
	if asString(selected["id"]) == "" || strings.TrimSpace(asString(selected["main"])) == "" {
		return nil, himindjsonrpc.InvalidParams("请先选择主副标题候选")
	}
	matchedCopy := false
	for _, candidate := range asMapSlice(seed["copy_candidates"]) {
		if asString(candidate["id"]) == asString(selected["id"]) && asString(candidate["main"]) == asString(selected["main"]) && asString(candidate["sub"]) == asString(selected["sub"]) {
			matchedCopy = true
			break
		}
	}
	if !matchedCopy {
		return nil, himindjsonrpc.InvalidParams("选定文字不在交接包的候选中")
	}
	copy := map[string]any{"schema": contentCopySchema, "screen": map[string]any{"id": "screen", "main": asString(selected["main"]), "sub": asString(selected["sub"])}, "cover": map[string]any{"main": asString(selected["main"]), "sub": asString(selected["sub"]), "derived_from": "screen"}, "publication": map[string]any{"title": asString(selected["main"]), "description": "", "topics": []any{}}, "candidates": seed["copy_candidates"], "selected_candidate_id": asString(selected["id"])}
	if err = validateCreativeCopy(copy); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	payload, err := json.Marshal(seed)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if len(payload) > 256*1024 {
		return nil, himindjsonrpc.InvalidParams("灵感交接数据超过256KB")
	}
	payloadSum := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(payloadSum[:])
	idSum := sha256.Sum256([]byte(adoption))
	id := "creative-" + new(big.Int).SetBytes(idSum[:16]).String()
	unlock, err := lockCreativeMutation(root, id)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	defer unlock()
	receiptPath := filepath.Join(creativeRoot(root, id), "inspiration-import.json")
	if _, statErr := os.Stat(filepath.Join(creativeRoot(root, id), "creative.json")); statErr == nil {
		item, loadErr := loadCreative(root, id)
		if loadErr != nil {
			return nil, himindjsonrpc.InternalError(loadErr.Error())
		}
		if asString(item.Origin["adoption_id"]) != adoption || asString(item.Origin["payload_sha256"]) != payloadHash {
			return nil, himindjsonrpc.InvalidParams("采用标识已用于不同内容，请恢复原交接数据或显式创建新的采用请求")
		}
		if _, receiptErr := os.Stat(receiptPath); errors.Is(receiptErr, os.ErrNotExist) {
			// A process may have stopped after committing creative.json but before
			// its derived files/receipt. Repair revision 1 without allocating an ID.
			if item.Revision == 1 {
				if err = writeCreative(root, &item); err != nil {
					return nil, himindjsonrpc.InternalError(err.Error())
				}
			}
			if err = writeJSON(receiptPath, map[string]any{"adoption_id": adoption, "creative_id": id, "payload_sha256": payloadHash}); err != nil {
				return nil, himindjsonrpc.InternalError(err.Error())
			}
		} else if receiptErr != nil {
			return nil, himindjsonrpc.InternalError(receiptErr.Error())
		}
		return inspirationImportResult(root, item, payloadHash, false), nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return nil, himindjsonrpc.InternalError(statErr.Error())
	}
	brief := map[string]any{"title": asString(seed["title"]), "goal": asString(seed["angle"]), "topic": asString(seed["title"]), "duration_seconds": duration, "creative_path": path, "tone": asString(seed["tone"]), "source": "inspiration", "brand_ref": seed["brand_ref"]}
	sources := []map[string]any{}
	sourceIDs := map[string]bool{}
	for _, source := range asMapSlice(seed["sources"]) {
		sourceID := asString(source["id"])
		if sourceID == "" || asString(source["title"]) == "" {
			return nil, himindjsonrpc.InvalidParams("来源缺少标识或标题")
		}
		sourceIDs[sourceID] = true
		sources = append(sources, source)
	}
	claims := asMapSlice(seed["claims"])
	if claims == nil {
		claims = []map[string]any{}
	}
	for _, claim := range claims {
		for _, ref := range asStringSlice(claim["evidence_refs"]) {
			if !sourceIDs[ref] {
				return nil, himindjsonrpc.InvalidParams("事实线索引用了交接包之外的来源")
			}
		}
	}
	researchMode := "optional"
	if path == "explainer" {
		researchMode = "required"
	}
	item := creativePackage{Version: creativePackageVersion, ID: id, Revision: 1, Status: "draft", Title: asString(seed["title"]), Brief: brief, Copy: copy,
		Origin:   map[string]any{"schema": ideaSeedSchema, "adoption_id": adoption, "idea_id": seed["idea_id"], "idea_revision": seed["idea_revision"], "profile_id": seed["profile_id"], "context_id": seed["context_id"], "payload_sha256": payloadHash, "seed": seed},
		Research: map[string]any{"mode": researchMode, "sources": sources, "claims": claims, "uncertainties": seed["uncertainties"]},
		Script:   map[string]any{"logline": asString(seed["angle"]), "beats": []map[string]any{{"id": "beat-inspiration", "duration_seconds": duration, "purpose": "灵感采用", "visual_intent": asString(seed["visual_intent"]), "copy_ref": "screen"}}},
		Assets:   map[string]any{"items": seed["asset_refs"]}, Storyboard: map[string]any{"shots": []any{}},
		Production: map[string]any{"mode": "code", "duration_seconds": duration, "music_refs": seed["music_refs"]},
		Approval:   map[string]any{"approved_revision": 0}, Links: map[string]any{"project_id": "", "materialized_revision": 0}}
	normalizeCreativeDefaults(&item)
	if err = writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err = writeJSON(receiptPath, map[string]any{"adoption_id": adoption, "creative_id": id, "payload_sha256": payloadHash}); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return inspirationImportResult(root, item, payloadHash, true), nil
}

func inspirationImportResult(root string, item creativePackage, hash string, created bool) map[string]any {
	return map[string]any{"creative": item, "adoption_id": item.Origin["adoption_id"], "creative_id": item.ID, "creative_revision": item.Revision, "payload_sha256": hash, "created": created, "reused": !created, "workspace_root": root, "path": creativeRoot(root, item.ID), "next": []string{fmt.Sprintf("打开创作稿 %s", item.ID), "在创作台继续编辑已采用文字"}}
}
