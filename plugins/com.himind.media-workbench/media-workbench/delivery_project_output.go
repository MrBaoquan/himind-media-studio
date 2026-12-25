package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type projectDeliveryReceipt struct {
	ProjectID string            `json:"project_id"`
	BatchID   string            `json:"batch_id"`
	VideoID   string            `json:"video_id"`
	CoverID   string            `json:"cover_id,omitempty"`
	Files     map[string]string `json:"files"`
}

type projectDeliveryTransaction struct {
	Stage  string                 `json:"stage"`
	Before map[string]string      `json:"before"`
	Next   projectDeliveryReceipt `json:"next"`
}

func projectDeliveryRecordDir(root, projectID string, batch deliveryBatch) string {
	dir := filepath.Join(root, metadataDir, projectDir, projectID, "delivery-output")
	if batch.KeepVersion {
		return filepath.Join(dir, "versions", batch.ID)
	}
	return filepath.Join(dir, "current")
}

func loadProjectDeliveryReceipt(recordDir, projectID string) (projectDeliveryReceipt, error) {
	var receipt projectDeliveryReceipt
	err := readJSON(filepath.Join(recordDir, "receipt.json"), &receipt)
	if os.IsNotExist(err) {
		return receipt, nil
	}
	if err != nil || (receipt.ProjectID != "" && receipt.ProjectID != projectID) || !deliveryBatchIDPattern.MatchString(receipt.BatchID) ||
		!idPattern.MatchString(receipt.VideoID) || len(receipt.Files) == 0 {
		return receipt, fmt.Errorf("无法读取上次成片的导出记录")
	}
	for name := range receipt.Files {
		if !validDeliveryFile(name) {
			return receipt, fmt.Errorf("上次成片的导出记录含无效文件名")
		}
	}
	return receipt, nil
}

func saveProjectDelivery(root, projectID, outDir string, batch deliveryBatch, video, cover *artifact) (deliveryPublication, error) {
	var result deliveryPublication
	recordDir := projectDeliveryRecordDir(root, projectID, batch)
	if _, err := ensureWorkspaceDirectories(root, recordDir); err != nil {
		return result, err
	}
	previous, err := loadProjectDeliveryReceipt(recordDir, projectID)
	if err != nil {
		return result, err
	}
	if err := recoverProjectDelivery(recordDir, outDir, previous.BatchID); err != nil {
		return result, err
	}
	destination, err := planDeliveryDestination(root, projectID, &batch)
	if err != nil {
		return result, err
	}
	filename := destination.Filename
	if batch.PlannedFilename != "" && batch.PlannedFilename != filename {
		return result, fmt.Errorf("可用的文件名已变化，请刷新导出方案再试")
	}
	base := strings.TrimSuffix(filename, ".mp4")
	result.PublishedPath = filepath.Join(outDir, filename)
	result.PublishedSHA256 = video.SHA256
	if video.Kind != "video/mp4" || video.SHA256 == "" {
		return result, fmt.Errorf("项目导出需要带文件摘要的 MP4 成片")
	}
	sources := map[string]string{filename: video.Path}
	next := projectDeliveryReceipt{ProjectID: projectID, BatchID: batch.ID, VideoID: video.ID, Files: map[string]string{filename: video.SHA256}}
	if cover != nil {
		next.CoverID = cover.ID
		for i, output := range cover.Cover.Outputs {
			source, err := workspaceFile(root, output.Path)
			if err != nil {
				return result, err
			}
			ext := strings.ToLower(filepath.Ext(source))
			if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
				return result, fmt.Errorf("封面文件格式无效")
			}
			name := coverFile(base, i, ext)
			sources[name], next.Files[name] = source, output.SHA256
			result.CoverOutputs = append(result.CoverOutputs, publishedCoverOutput{
				Width: output.Width, Height: output.Height, Path: filepath.Join(outDir, name), SHA256: output.SHA256, Size: output.Size,
			})
		}
	}
	if previous.BatchID == batch.ID {
		previous.ProjectID = projectID
		if !jsonValuesEqual(previous, next) {
			return result, fmt.Errorf("本次导出的产物已变更，请结束本次导出后重新开始")
		}
		for name, digest := range next.Files {
			if err := verifyArtifactDigest(filepath.Join(outDir, name), digest); err != nil {
				return result, fmt.Errorf("本次导出的文件已变动，请重新开始导出")
			}
		}
		return result, nil
	}
	if previous.BatchID != batch.Replaces {
		return result, fmt.Errorf("当前成片已有更新，请结束本次导出后重新开始")
	}
	return result, replaceProjectDeliveryFiles(recordDir, outDir, sources, previous, next)
}

func replaceProjectDeliveryFiles(recordDir, outDir string, sources map[string]string, previous, next projectDeliveryReceipt) error {
	stage, err := os.MkdirTemp(recordDir, "stage-")
	if err != nil {
		return err
	}
	transaction := projectDeliveryTransaction{
		Stage: filepath.Base(stage), Before: make(map[string]string), Next: next,
	}
	pendingPath := filepath.Join(recordDir, "pending.json")
	createdPending := false
	defer func() {
		if !createdPending {
			_ = os.RemoveAll(stage)
		}
	}()
	names := projectDeliveryFileNames(previous.Files, next.Files)
	for _, name := range names {
		target := filepath.Join(outDir, name)
		info, statErr := os.Lstat(target)
		if !os.IsNotExist(statErr) {
			digest := previous.Files[name]
			if statErr != nil || !info.Mode().IsRegular() || digest == "" || verifyArtifactDigest(target, digest) != nil {
				return fmt.Errorf("成片目录中有已修改或未登记的同名文件 %s，请移走该文件或另存新版本", name)
			}
			transaction.Before[name] = digest
		}
		if source := sources[name]; source != "" {
			staged := filepath.Join(stage, "new-"+name)
			if err := copyDeliveryFile(source, staged); err != nil {
				return err
			}
			if err := verifyArtifactDigest(staged, next.Files[name]); err != nil {
				return err
			}
		}
	}
	if err := writeArchiveJSON(pendingPath, transaction); err != nil {
		return err
	}
	createdPending = true
	apply := func() error {
		for _, name := range names {
			target := filepath.Join(outDir, name)
			if digest := transaction.Before[name]; digest != "" {
				if err := verifyArtifactDigest(target, digest); err != nil {
					return err
				}
				if err := os.Rename(target, filepath.Join(stage, "old-"+name)); err != nil {
					return err
				}
			}
			if sources[name] != "" {
				if _, err := os.Lstat(target); !os.IsNotExist(err) {
					return fmt.Errorf("保存期间出现同名文件 %s", name)
				}
				if err := os.Rename(filepath.Join(stage, "new-"+name), target); err != nil {
					return err
				}
			}
		}
		return writeArchiveJSON(filepath.Join(recordDir, "receipt.json"), next)
	}
	if err := apply(); err != nil {
		return errors.Join(err, recoverProjectDelivery(recordDir, outDir, previous.BatchID))
	}
	// The receipt commits the whole set. A later retry can remove stale staging files.
	_ = recoverProjectDelivery(recordDir, outDir, next.BatchID)
	return nil
}

func projectDeliveryFileNames(a, b map[string]string) []string {
	names := make([]string, 0, len(a)+len(b))
	for name := range a {
		names = append(names, name)
	}
	for name := range b {
		if _, found := a[name]; !found {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func recoverProjectDelivery(recordDir, outDir, committedBatch string) error {
	path := filepath.Join(recordDir, "pending.json")
	var transaction projectDeliveryTransaction
	if err := readJSON(path, &transaction); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !strings.HasPrefix(transaction.Stage, "stage-") || filepath.Base(transaction.Stage) != transaction.Stage ||
		!deliveryBatchIDPattern.MatchString(transaction.Next.BatchID) {
		return fmt.Errorf("成片恢复记录无效")
	}
	stage := filepath.Join(recordDir, transaction.Stage)
	if committedBatch != transaction.Next.BatchID {
		for _, name := range projectDeliveryFileNames(transaction.Before, transaction.Next.Files) {
			if !validDeliveryFile(name) {
				return fmt.Errorf("成片恢复文件名无效")
			}
			target := filepath.Join(outDir, name)
			old := filepath.Join(stage, "old-"+name)
			newFile := filepath.Join(stage, "new-"+name)
			_, oldErr := os.Stat(old)
			_, newErr := os.Stat(newFile)
			if _, err := os.Lstat(target); err == nil {
				if newDigest := transaction.Next.Files[name]; newDigest != "" && os.IsNotExist(newErr) &&
					(oldErr == nil || transaction.Before[name] == "") {
					if err := verifyArtifactDigest(target, newDigest); err != nil {
						return fmt.Errorf("成片恢复遇到已变动的文件 %s", name)
					}
					if err := os.Rename(target, newFile); err != nil {
						return err
					}
				}
			} else if !os.IsNotExist(err) {
				return err
			}
			if oldErr == nil {
				if _, err := os.Lstat(target); !os.IsNotExist(err) {
					return fmt.Errorf("成片恢复遇到已变动的文件 %s", name)
				}
				if err := os.Rename(old, target); err != nil {
					return err
				}
			} else if !os.IsNotExist(oldErr) {
				return oldErr
			}
		}
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return os.RemoveAll(stage)
}
