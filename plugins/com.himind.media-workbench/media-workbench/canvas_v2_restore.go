package main

import (
	"fmt"
	"path/filepath"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func canvasV2RestoreCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before restoring canvas v2")
	}
	target := in.TargetRevision
	if target < 1 {
		return nil, himindjsonrpc.InvalidParams("target_revision must be >= 1")
	}
	var revision creativePackage
	if err := readJSON(filepath.Join(creativeRoot(root, item.ID), "revisions", fmt.Sprintf("r%04d.json", target)), &revision); err != nil {
		return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("canvas revision %d not found", target))
	}
	if revision.AtelierCanvasV2 == nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANVAS_RESTORE_NO_V2", "target_revision", "目标版本没有可恢复的 V2 画布", "选择保存过生产画布的版本")}}, nil
	}
	backupRel := filepath.ToSlash(filepath.Join(metadataDir, "creatives", item.ID, "canvas-backups", fmt.Sprintf("r%04d-to-r%04d.json", item.Revision, target)))
	backupAbs, err := workspaceFile(root, backupRel)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := writeJSON(backupAbs, map[string]any{
		"schema": "himind.video.canvas-backup.v1", "creative_id": item.ID,
		"from_revision": item.Revision, "restore_revision": target,
		"document": item.AtelierCanvasV2,
	}); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	document := revision.AtelierCanvasV2
	item.Revision++
	document["revision"] = item.Revision
	if ref := asMap(document["creative_ref"]); len(ref) > 0 {
		ref["revision"] = item.Revision
		document["creative_ref"] = ref
	}
	item.AtelierCanvasV2 = document
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "restored", "creative": item, "document": item.AtelierCanvasV2,
		"restored_from_revision": target, "backup_path": backupRel,
	}, nil
}
