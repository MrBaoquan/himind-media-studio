package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func sourceManifestIntegrityVerify(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	result, err := verifyAtelierSourceFile(root, strings.TrimSpace(in.SourceManifestRef))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	return result, nil
}

func verifyAtelierSourceFile(root, ref string) (map[string]any, error) {
	doc, err := loadAtelierSourceManifest(root, ref)
	if err != nil {
		return nil, err
	}
	integrity := asMap(doc["integrity"])
	expectedHash := strings.ToLower(strings.TrimSpace(asString(integrity["sha256"])))
	expectedSizeValue := numberFloat(integrity["size_bytes"])
	expectedSize := int64(expectedSizeValue)
	base := map[string]any{
		"source_manifest_ref": ref,
		"expected_sha256":     expectedHash,
		"expected_size_bytes": expectedSize,
	}
	if !productionSHA256Pattern.MatchString(expectedHash) {
		base["state"], base["state_label"] = "manifest_incomplete", "来源清单缺少有效 SHA-256"
		return base, nil
	}
	if expectedSize <= 0 || float64(expectedSize) != expectedSizeValue {
		base["state"], base["state_label"] = "manifest_incomplete", "来源清单缺少有效文件大小"
		return base, nil
	}
	path, err := workspaceFile(root, asString(doc["path"]))
	if err != nil {
		base["state"], base["state_label"] = "unavailable", "素材路径无法读取或不在工作区内"
		return base, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			base["state"], base["state_label"] = "missing_file", "找不到来源文件"
		} else {
			base["state"], base["state_label"] = "unavailable", "来源文件无法读取"
		}
		return base, nil
	}
	if !info.Mode().IsRegular() {
		base["state"], base["state_label"] = "unavailable", "来源路径不是普通文件"
		return base, nil
	}
	base["actual_size_bytes"] = info.Size()
	if info.Size() != expectedSize {
		base["state"], base["state_label"] = "size_mismatch", "文件大小与来源清单不一致"
		return base, nil
	}

	file, err := os.Open(path)
	if err != nil {
		base["state"], base["state_label"] = "unavailable", "来源文件无法读取"
		return base, nil
	}
	defer file.Close()
	hash := sha256.New()
	actualSize, err := io.Copy(hash, file)
	if err != nil {
		base["state"], base["state_label"] = "unavailable", "来源文件无法完整读取"
		return base, nil
	}
	actualHash := hex.EncodeToString(hash.Sum(nil))
	base["actual_size_bytes"], base["actual_sha256"] = actualSize, actualHash
	if actualSize != expectedSize {
		base["state"], base["state_label"] = "size_mismatch", "文件大小与来源清单不一致"
		return base, nil
	}
	if actualHash != expectedHash {
		base["state"], base["state_label"] = "hash_mismatch", "SHA-256 与来源清单不一致"
		return base, nil
	}
	base["state"], base["state_label"] = "verified", "文件大小与 SHA-256 一致"
	return base, nil
}
