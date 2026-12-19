package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type projectNamingMigrationChange struct {
	ProjectID     string `json:"project_id"`
	WorkspaceRoot string `json:"workspace_root"`
	Name          string `json:"name"`
}

type projectNamingMigrationRequest struct {
	PlanID    string                         `json:"plan_id,omitempty"`
	Changes   []projectNamingMigrationChange `json:"changes,omitempty"`
	Confirmed *bool                          `json:"confirmed,omitempty"`
}

type projectNamingMigrationMove struct {
	From                   string `json:"from"`
	To                     string `json:"to"`
	Kind                   string `json:"kind"`
	Move                   bool   `json:"move"`
	Copy                   bool   `json:"copy,omitempty"`
	SharedDependencyTarget string `json:"shared_dependency_target,omitempty"`
}

type projectNamingMigrationItem struct {
	ProjectID         string                       `json:"project_id"`
	OldName           string                       `json:"old_name"`
	NewName           string                       `json:"new_name"`
	ExpectedUpdatedAt string                       `json:"expected_updated_at"`
	ExpectedRevision  int                          `json:"expected_revision"`
	OldWorkspaceRoot  string                       `json:"old_workspace_root"`
	NewWorkspaceRoot  string                       `json:"new_workspace_root"`
	MovesWorkspace    bool                         `json:"moves_workspace"`
	OldSourceDir      string                       `json:"old_source_dir,omitempty"`
	NewSourceDir      string                       `json:"new_source_dir,omitempty"`
	Independent       bool                         `json:"independent_workspace_after_migration"`
	OldDeliveryPath   string                       `json:"old_delivery_path"`
	NewDeliveryPath   string                       `json:"new_delivery_path"`
	Moves             []projectNamingMigrationMove `json:"moves"`
}

type projectNamingMigrationPlan struct {
	ID             string                       `json:"plan_id"`
	WorkspaceRoot  string                       `json:"workspace_root"`
	Items          []projectNamingMigrationItem `json:"items"`
	ProjectCount   int                          `json:"project_count"`
	WorkspaceMoves int                          `json:"workspace_moves"`
}

type projectNamingMigrationBlocker struct {
	Code      string `json:"code"`
	ProjectID string `json:"project_id,omitempty"`
	Message   string `json:"message"`
}

func projectNamingMigrationPlanCapability(in requestInput) (any, *himindjsonrpc.Error) {
	if in.ProjectNamingMigration == nil {
		return nil, himindjsonrpc.InvalidParams("请提供项目迁移计划内容")
	}
	root, err := projectWorkspace(in.WorkspaceRoot, false)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	plan, blockers, err := buildProjectNamingMigrationPlan(root, in.ProjectNamingMigration.Changes)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers, "workspace_root": root}, nil
	}
	return map[string]any{"state": "ready", "plan": plan}, nil
}

func projectNamingMigrationApply(in requestInput) (any, *himindjsonrpc.Error) {
	if in.ProjectNamingMigration == nil || in.ProjectNamingMigration.Confirmed == nil || !*in.ProjectNamingMigration.Confirmed || strings.TrimSpace(in.ProjectNamingMigration.PlanID) == "" {
		return nil, himindjsonrpc.InvalidParams("迁移需要确认当前计划")
	}
	root, err := projectWorkspace(in.WorkspaceRoot, false)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectSpacesMu.Lock()
	defer projectSpacesMu.Unlock()
	plan, blockers, err := buildProjectNamingMigrationPlan(root, in.ProjectNamingMigration.Changes)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers, "workspace_root": root}, nil
	}
	if plan.ID != in.ProjectNamingMigration.PlanID {
		return map[string]any{
			"state":    "blocked",
			"blockers": []projectNamingMigrationBlocker{{Code: "PROJECT_MIGRATION_STALE", Message: "项目名称、目录或版本已变化，请重新读取项目并生成迁移计划"}},
		}, nil
	}
	completed := make([]map[string]string, 0, len(plan.Items))
	for _, item := range plan.Items {
		unlock, lockErr := lockTimelineMutation(item.OldWorkspaceRoot, item.ProjectID)
		if lockErr != nil {
			return map[string]any{"state": "partial", "plan_id": plan.ID, "completed": completed, "failed_project_id": item.ProjectID, "error": lockErr.Error()}, nil
		}
		unlockTarget := func() {}
		if item.MovesWorkspace {
			unlockTarget, lockErr = lockTimelineMutation(item.NewWorkspaceRoot, item.ProjectID)
			if lockErr != nil {
				unlock()
				return map[string]any{"state": "partial", "plan_id": plan.ID, "completed": completed, "failed_project_id": item.ProjectID, "error": lockErr.Error()}, nil
			}
		}
		applyErr := applyProjectNamingMigrationItem(root, item)
		unlockTarget()
		unlock()
		if applyErr != nil {
			return map[string]any{"state": "partial", "plan_id": plan.ID, "completed": completed, "failed_project_id": item.ProjectID, "error": applyErr.Error()}, nil
		}
		if item.MovesWorkspace {
			cleanupProjectMigrationDeliverySources(item)
			cleanupProjectMigrationSourceLock(root, item)
		}
		completed = append(completed, map[string]string{"project_id": item.ProjectID, "name": item.NewName, "workspace_root": item.NewWorkspaceRoot})
	}
	return map[string]any{"state": "completed", "plan_id": plan.ID, "completed": completed}, nil
}

func buildProjectNamingMigrationPlan(root string, changes []projectNamingMigrationChange) (projectNamingMigrationPlan, []projectNamingMigrationBlocker, error) {
	if len(changes) == 0 {
		return projectNamingMigrationPlan{}, nil, fmt.Errorf("请提供要迁移的项目名称")
	}
	listed, rpcErr := projectList(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		return projectNamingMigrationPlan{}, nil, fmt.Errorf("读取项目列表失败：%s", rpcErr.Message)
	}
	allProjects, ok := asMap(listed)["items"].([]project)
	if !ok {
		return projectNamingMigrationPlan{}, nil, fmt.Errorf("项目列表格式无效")
	}
	accounts := discoverCreationAccounts(root)
	projectsByKey := make(map[string]project, len(allProjects))
	for _, item := range allProjects {
		projectsByKey[projectRootKey(item.WorkspaceRoot, item.ID)] = item
	}
	plan := projectNamingMigrationPlan{WorkspaceRoot: root, Items: make([]projectNamingMigrationItem, 0, len(changes))}
	blockers := make([]projectNamingMigrationBlocker, 0)
	seen := make(map[string]bool, len(changes))
	plannedRoots := make(map[string]string, len(changes))
	plannedOutputs := make(map[string]string, len(changes))
	for _, change := range changes {
		changeRoot, err := workspace(change.WorkspaceRoot)
		if err != nil {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_ROOT_UNAVAILABLE", ProjectID: change.ProjectID, Message: "项目所在目录不可用"})
			continue
		}
		key := projectRootKey(changeRoot, change.ProjectID)
		item, found := projectsByKey[key]
		if !found || item.ProjectLinkState == "missing" {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_NOT_FOUND", ProjectID: change.ProjectID, Message: "项目清单中找不到这个项目或项目链接已失效"})
			continue
		}
		if seen[key] {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_DUPLICATE", ProjectID: change.ProjectID, Message: "迁移列表中重复出现同一个项目"})
			continue
		}
		seen[key] = true
		newName, nameErr := normalizeProjectName(change.Name)
		if nameErr != nil {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_NAME_INVALID", ProjectID: change.ProjectID, Message: nameErr.Error()})
			continue
		}
		if !migrationPathWithin(root, item.WorkspaceRoot) {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_ROOT_OUTSIDE_LIBRARY", ProjectID: item.ID, Message: "项目目录位于项目库之外，当前迁移不会移动该目录"})
			continue
		}
		parent := projectMigrationParent(root, item, accounts)
		if !migrationPathWithin(root, parent) {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_PARENT_OUTSIDE_LIBRARY", ProjectID: item.ID, Message: "账号或专辑目录位于项目库之外，无法生成独立项目路径"})
			continue
		}
		if _, statErr := os.Stat(parent); statErr != nil {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_PARENT_UNAVAILABLE", ProjectID: item.ID, Message: "账号或专辑目标目录不可用"})
			continue
		}
		newRoot := filepath.Join(parent, projectFolderName(newName))
		if !sameMigrationPath(item.WorkspaceRoot, newRoot) && filepath.VolumeName(item.WorkspaceRoot) != filepath.VolumeName(newRoot) {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_ROOT_CROSS_VOLUME", ProjectID: item.ID, Message: "项目目录和目标目录位于不同磁盘，无法安全原子迁移"})
			continue
		}
		if !sameMigrationPath(item.WorkspaceRoot, newRoot) {
			if _, statErr := os.Lstat(newRoot); statErr == nil {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_FOLDER_EXISTS", ProjectID: item.ID, Message: "目标项目文件夹已存在：" + newRoot})
				continue
			} else if !os.IsNotExist(statErr) {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_FOLDER_UNAVAILABLE", ProjectID: item.ID, Message: "无法检查目标项目文件夹"})
				continue
			}
		}
		moveWorkspace := !sameMigrationPath(item.WorkspaceRoot, newRoot)
		wholeWorkspaceMove := moveWorkspace && !sameMigrationPath(item.WorkspaceRoot, root)
		if wholeWorkspaceMove {
			if otherProjectID := projectWorkspaceOtherProjectID(item.WorkspaceRoot, item.ID); otherProjectID != "" {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_WORKSPACE_NOT_DEDICATED", ProjectID: item.ID, Message: "项目目录中还包含其他项目元数据：" + otherProjectID})
				continue
			}
		}
		if moveWorkspace {
			rootKey := migrationPathKey(newRoot)
			if previous, duplicate := plannedRoots[rootKey]; duplicate && previous != item.ID {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_FOLDER_COLLISION", ProjectID: item.ID, Message: "两个项目计划使用同一个目标文件夹"})
				continue
			}
			plannedRoots[rootKey] = item.ID
		}
		oldOutput, outputErr := findLegacyProjectOutputDirectory(root, item)
		if outputErr != nil {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_PATH_AMBIGUOUS", ProjectID: item.ID, Message: outputErr.Error()})
			continue
		}
		newProject := item
		newProject.IndependentWorkspace = true
		newOutput := plannedProjectOutputDirectory(newRoot, newProject, newName)
		outputKey := migrationPathKey(newOutput)
		if previous, duplicate := plannedOutputs[outputKey]; duplicate && previous != item.ID {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_FOLDER_COLLISION", ProjectID: item.ID, Message: "两个项目计划使用同一个成片目录"})
			continue
		}
		plannedOutputs[outputKey] = item.ID
		moves := make([]projectNamingMigrationMove, 0)
		if wholeWorkspaceMove {
			moves = append(moves, projectNamingMigrationMove{From: item.WorkspaceRoot, To: newRoot, Kind: "project_folder", Move: true})
		} else if moveWorkspace {
			sharedMoves, sharedBlockers := planSharedProjectWorkspaceMoves(root, newRoot, item)
			if len(sharedBlockers) > 0 {
				for _, blocker := range sharedBlockers {
					blocker.ProjectID = item.ID
					blockers = append(blockers, blocker)
				}
				continue
			}
			moves = append(moves, sharedMoves...)
		}
		oldSourceDir, newSourceDir, sourceMoves, sourceBlockers := planProjectSourceDirMove(item, newRoot, wholeWorkspaceMove)
		if len(sourceBlockers) > 0 {
			for _, blocker := range sourceBlockers {
				blocker.ProjectID = item.ID
				blockers = append(blockers, blocker)
			}
			continue
		}
		moves = append(moves, sourceMoves...)
		outputAfterWorkspaceMove := oldOutput
		if wholeWorkspaceMove {
			outputAfterWorkspaceMove = rebaseMigrationPath(oldOutput, item.WorkspaceRoot, newRoot)
		}
		if !sameMigrationPath(outputAfterWorkspaceMove, newOutput) {
			_, oldErr := os.Lstat(oldOutput)
			_, newErr := os.Lstat(newOutput)
			moveFolder := oldErr == nil
			if oldErr != nil && !os.IsNotExist(oldErr) {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_FOLDER_UNAVAILABLE", ProjectID: item.ID, Message: "无法检查当前成片目录"})
				continue
			}
			if newErr == nil && moveFolder {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_FOLDER_EXISTS", ProjectID: item.ID, Message: "目标成片目录已存在：" + newOutput})
				continue
			}
			if newErr == nil && !moveFolder && !projectDeliveryDirectoryMatchesReceipt(item.WorkspaceRoot, item.ID, newOutput, deliveryBatch{}) {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_FOLDER_EXISTS", ProjectID: item.ID, Message: "目标成片目录已存在且无法与本项目导出记录对应：" + newOutput})
				continue
			}
			if newErr != nil && !os.IsNotExist(newErr) {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_FOLDER_UNAVAILABLE", ProjectID: item.ID, Message: "无法检查目标成片目录"})
				continue
			}
			if moveFolder {
				moves = append(moves, projectNamingMigrationMove{From: outputAfterWorkspaceMove, To: newOutput, Kind: "delivery_folder", Move: true})
			}
			outputAfterWorkspaceMove = newOutput
		}
		historyMoves, historyBlockers := planDeliveryHistoryMoves(item, oldOutput, outputAfterWorkspaceMove, newOutput, newRoot, wholeWorkspaceMove)
		if len(historyBlockers) > 0 {
			for _, blocker := range historyBlockers {
				blocker.ProjectID = item.ID
				blockers = append(blockers, blocker)
			}
			continue
		}
		moves = append(moves, historyMoves...)
		for _, pending := range projectJobs(item.WorkspaceRoot, item.ID) {
			if pending.Status == "running" || (pending.Status == "queued" && pending.WorkerPID != 0) {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_JOB_ACTIVE", ProjectID: item.ID, Message: "项目仍有运行中的渲染任务，请等任务结束后再迁移"})
				break
			}
		}
		plan.Items = append(plan.Items, projectNamingMigrationItem{
			ProjectID: item.ID, OldName: item.Name, NewName: newName, ExpectedUpdatedAt: item.UpdatedAt, ExpectedRevision: item.Revision,
			OldWorkspaceRoot: item.WorkspaceRoot, NewWorkspaceRoot: newRoot, MovesWorkspace: moveWorkspace,
			OldSourceDir: oldSourceDir, NewSourceDir: newSourceDir, Independent: true,
			OldDeliveryPath: oldOutput, NewDeliveryPath: newOutput, Moves: moves,
		})
	}
	if len(blockers) > 0 {
		return plan, blockers, nil
	}
	if len(plan.Items) != len(changes) {
		return plan, nil, fmt.Errorf("迁移计划项目数量不匹配")
	}
	plan.WorkspaceMoves = 0
	for _, item := range plan.Items {
		if item.MovesWorkspace {
			plan.WorkspaceMoves++
		}
	}
	plan.ProjectCount = len(plan.Items)
	plan.ID = projectNamingMigrationPlanID(root, plan.Items)
	return plan, nil, nil
}

func projectMigrationParent(root string, item project, accounts []creationAccountLocation) string {
	account, found := findProjectAccount(accounts, item.OwnerAccountID)
	if !found {
		return root
	}
	if album, albumFound := findProjectAlbum(account, item.AlbumID); albumFound {
		return album.WorkspaceRoot
	}
	return account.WorkspaceRoot
}

func projectWorkspaceOtherProjectID(root, projectID string) string {
	entries, err := os.ReadDir(filepath.Join(root, metadataDir, projectDir))
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != projectID {
			return entry.Name()
		}
	}
	return ""
}

func findLegacyProjectOutputDirectory(libraryRoot string, item project) (string, error) {
	expected := legacyProjectOutputDirectory(item.WorkspaceRoot, item)
	if item.IndependentWorkspace || sameMigrationPath(item.WorkspaceRoot, libraryRoot) {
		return expected, nil
	}
	direct := filepath.Join(item.WorkspaceRoot, "成片")
	directInfo, directErr := os.Stat(direct)
	_, expectedErr := os.Stat(expected)
	if directErr != nil && !os.IsNotExist(directErr) {
		return "", fmt.Errorf("无法检查项目成片目录：%s", direct)
	}
	if expectedErr != nil && !os.IsNotExist(expectedErr) {
		return "", fmt.Errorf("无法检查项目成片目录：%s", expected)
	}
	if directErr == nil && directInfo.IsDir() {
		if expectedErr == nil {
			if migrationPathWithin(direct, expected) {
				return expected, nil
			}
			return "", fmt.Errorf("项目同时存在两种成片目录布局：%s 与 %s", direct, expected)
		}
		return direct, nil
	}
	return expected, nil
}

func legacyProjectOutputDirectory(root string, item project) string {
	parent := filepath.Join(root, "成片")
	if item.IndependentWorkspace {
		return parent
	}
	return filepath.Join(parent, item.ID)
}

func plannedProjectOutputDirectory(root string, item project, name string) string {
	return filepath.Join(root, "成片")
}

func planProjectSourceDirMove(item project, newRoot string, wholeWorkspaceMove bool) (string, string, []projectNamingMigrationMove, []projectNamingMigrationBlocker) {
	oldSourceDir := strings.TrimSpace(item.SourceDir)
	if oldSourceDir == "" || filepath.Clean(filepath.FromSlash(oldSourceDir)) == "." {
		return oldSourceDir, oldSourceDir, nil, nil
	}
	sourcePath, err := workspaceFile(item.WorkspaceRoot, oldSourceDir)
	if err != nil {
		return oldSourceDir, oldSourceDir, nil, []projectNamingMigrationBlocker{{Code: "PROJECT_SOURCE_UNAVAILABLE", Message: "项目源工程路径不可用"}}
	}
	info, err := os.Stat(sourcePath)
	if err != nil || !info.IsDir() {
		return oldSourceDir, oldSourceDir, nil, []projectNamingMigrationBlocker{{Code: "PROJECT_SOURCE_UNAVAILABLE", Message: "项目源工程目录不存在或不可读"}}
	}
	var sharedDependencyTarget string
	if err := filepath.WalkDir(sourcePath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			// A root-level dependency link can survive this rename if its target
			// is absolute and stays with the shared source project.
			if !wholeWorkspaceMove && sameMigrationPath(path, filepath.Join(sourcePath, "node_modules")) {
				target, linkErr := os.Readlink(path)
				resolved, resolveErr := filepath.EvalSymlinks(path)
				targetInfo, statErr := os.Stat(path)
				if linkErr == nil && resolveErr == nil && statErr == nil && targetInfo.IsDir() &&
					filepath.IsAbs(target) && migrationPathWithin(item.WorkspaceRoot, resolved) &&
					!migrationPathWithin(sourcePath, resolved) &&
					sameMigrationPath(resolved, filepath.Join(filepath.Dir(sourcePath), "node_modules")) {
					sharedDependencyTarget = resolved
					return nil
				}
			}
			return fmt.Errorf("项目源工程包含符号链接：%s", path)
		}
		return nil
	}); err != nil {
		return oldSourceDir, oldSourceDir, nil, []projectNamingMigrationBlocker{{Code: "PROJECT_SOURCE_UNSUPPORTED", Message: err.Error()}}
	}
	newSourceDir := "工程"
	newSourcePath := filepath.Join(newRoot, filepath.FromSlash(newSourceDir))
	sourceAfterWorkspaceMove := sourcePath
	if wholeWorkspaceMove {
		sourceAfterWorkspaceMove = rebaseMigrationPath(sourcePath, item.WorkspaceRoot, newRoot)
	}
	if sameMigrationPath(sourceAfterWorkspaceMove, newSourcePath) {
		return oldSourceDir, newSourceDir, nil, nil
	}
	if _, err := os.Lstat(newSourcePath); err == nil {
		return oldSourceDir, newSourceDir, nil, []projectNamingMigrationBlocker{{Code: "PROJECT_SOURCE_TARGET_EXISTS", Message: "项目内的工程目录已存在：" + newSourcePath}}
	} else if !os.IsNotExist(err) {
		return oldSourceDir, newSourceDir, nil, []projectNamingMigrationBlocker{{Code: "PROJECT_SOURCE_UNAVAILABLE", Message: "无法检查项目内的工程目标目录"}}
	}
	move := projectNamingMigrationMove{From: sourceAfterWorkspaceMove, To: newSourcePath, Kind: "project_source", Move: true, SharedDependencyTarget: sharedDependencyTarget}
	return oldSourceDir, newSourceDir, []projectNamingMigrationMove{move}, nil
}

func planSharedProjectWorkspaceMoves(root, newRoot string, item project) ([]projectNamingMigrationMove, []projectNamingMigrationBlocker) {
	moves := make([]projectNamingMigrationMove, 0)
	blockers := make([]projectNamingMigrationBlocker, 0)
	seenSources := make(map[string]bool)
	addMove := func(from, to, kind string, copySource bool) {
		if sameMigrationPath(from, to) {
			return
		}
		if seenSources[migrationPathKey(from)] {
			return
		}
		if _, err := os.Lstat(from); err != nil {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_DATA_UNAVAILABLE", Message: "项目数据路径不可用：" + from})
			return
		}
		if _, err := os.Lstat(to); err == nil {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_DATA_TARGET_EXISTS", Message: "项目数据目标路径已存在：" + to})
			return
		} else if !os.IsNotExist(err) {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_DATA_TARGET_UNAVAILABLE", Message: "无法检查项目数据目标路径：" + to})
			return
		}
		seenSources[migrationPathKey(from)] = true
		moves = append(moves, projectNamingMigrationMove{From: from, To: to, Kind: kind, Move: !copySource, Copy: copySource})
	}

	projectRoot := filepath.Join(root, metadataDir, projectDir, item.ID)
	if info, err := os.Stat(projectRoot); err != nil || !info.IsDir() {
		blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_DATA_UNAVAILABLE", Message: "共享项目根目录中找不到项目元数据目录"})
	} else {
		addMove(projectRoot, filepath.Join(newRoot, metadataDir, projectDir, item.ID), "project_metadata", false)
	}

	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	artifactEntries, err := os.ReadDir(artifactRoot)
	if err != nil && !os.IsNotExist(err) {
		blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_ARTIFACTS_UNAVAILABLE", Message: "无法读取项目产物索引"})
	} else {
		for _, entry := range artifactEntries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			sidecar := filepath.Join(artifactRoot, entry.Name())
			var artifactItem artifact
			if readArtifactIndex(root, sidecar, &artifactItem) != nil || artifactItem.ProjectID != item.ID {
				continue
			}
			if err := resolveArtifactRecord(root, &artifactItem); err != nil {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_ARTIFACT_UNAVAILABLE", Message: "项目登记了不可读取的产物：" + entry.Name()})
				continue
			}
			artifactPaths := []string{artifactItem.Path}
			if artifactItem.Cover != nil {
				for _, output := range artifactItem.Cover.Outputs {
					resolved, resolveErr := workspaceFile(root, output.Path)
					if resolveErr != nil {
						blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_ARTIFACT_UNAVAILABLE", Message: "项目封面产物路径无效：" + entry.Name()})
						continue
					}
					artifactPaths = append(artifactPaths, resolved)
				}
			}
			for _, artifactPath := range artifactPaths {
				if !migrationPathWithin(root, artifactPath) {
					blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_ARTIFACT_OUTSIDE_LIBRARY", Message: "项目产物位于项目库之外，无法迁入独立目录：" + artifactPath})
					continue
				}
				addMove(artifactPath, rebaseMigrationPath(artifactPath, root, newRoot), "registered_artifact", false)
			}
			addMove(sidecar, rebaseMigrationPath(sidecar, root, newRoot), "artifact_record", false)
		}
	}

	jobsRoot := filepath.Join(root, metadataDir, jobDir)
	jobEntries, err := os.ReadDir(jobsRoot)
	if err != nil && !os.IsNotExist(err) {
		blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_JOBS_UNAVAILABLE", Message: "无法读取项目渲染记录"})
	} else {
		for _, entry := range jobEntries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			jobPath := filepath.Join(jobsRoot, entry.Name())
			var record map[string]any
			if readJSON(jobPath, &record) != nil || asString(record["project_id"]) != item.ID {
				continue
			}
			addMove(jobPath, rebaseMigrationPath(jobPath, root, newRoot), "render_record", false)
		}
	}

	coverSettings := filepath.Join(root, metadataDir, "workbench-covers", item.ID)
	if _, err := os.Stat(coverSettings); err == nil {
		addMove(coverSettings, filepath.Join(newRoot, metadataDir, "workbench-covers", item.ID), "project_cover_settings", false)
	} else if !os.IsNotExist(err) {
		blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_COVER_SETTINGS_UNAVAILABLE", Message: "无法检查项目封面设置"})
	}

	manifestRefs, manifestErr := projectSourceManifestRefs(root, item.ID)
	if manifestErr != nil {
		blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_SOURCE_MANIFESTS_UNAVAILABLE", Message: "无法读取项目源素材清单引用"})
	} else {
		for _, manifestID := range manifestRefs {
			if filepath.Base(manifestID) != manifestID || strings.ContainsAny(manifestID, `/\\`) {
				blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_SOURCE_MANIFEST_INVALID", Message: "项目源素材清单标识无效"})
				continue
			}
			from := filepath.Join(root, metadataDir, "sources", "manifests", manifestID+".json")
			to := filepath.Join(newRoot, metadataDir, "sources", "manifests", manifestID+".json")
			addMove(from, to, "source_manifest", true)
		}
	}

	if strings.TrimSpace(item.SourceCreativeID) != "" {
		creativeRoot := filepath.Join(root, metadataDir, "creatives", item.SourceCreativeID)
		if _, err := os.Stat(creativeRoot); err != nil {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "PROJECT_SOURCE_CREATIVE_UNAVAILABLE", Message: "项目关联的来源创作稿不可读取"})
		} else {
			to := filepath.Join(newRoot, metadataDir, "creatives", item.SourceCreativeID)
			addMove(creativeRoot, to, "source_creative_snapshot", true)
		}
	}

	return moves, blockers
}

func projectSourceManifestRefs(root, projectID string) ([]string, error) {
	path := timelineStorePath(root, projectID)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var timeline any
	if err := json.Unmarshal(data, &timeline); err != nil {
		return nil, err
	}
	refs := make(map[string]bool)
	var visit func(any)
	visit = func(value any) {
		switch value := value.(type) {
		case map[string]any:
			for key, child := range value {
				if key == "source_manifest_ref" {
					if id, ok := child.(string); ok && strings.TrimSpace(id) != "" {
						refs[strings.TrimSpace(id)] = true
					}
				}
				visit(child)
			}
		case []any:
			for _, child := range value {
				visit(child)
			}
		}
	}
	visit(timeline)
	result := make([]string, 0, len(refs))
	for ref := range refs {
		result = append(result, ref)
	}
	sort.Strings(result)
	return result, nil
}

func planDeliveryHistoryMoves(item project, oldOutput, outputAfterWorkspaceMove, newOutput, newRoot string, moveWorkspace bool) ([]projectNamingMigrationMove, []projectNamingMigrationBlocker) {
	var blockers []projectNamingMigrationBlocker
	historyRoot := filepath.Join(oldOutput, "历史版本")
	entries, err := os.ReadDir(historyRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []projectNamingMigrationBlocker{{Code: "DELIVERY_HISTORY_UNAVAILABLE", Message: "无法读取历史版本目录"}}
	}
	moves := make([]projectNamingMigrationMove, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !deliveryBatchIDPattern.MatchString(entry.Name()) {
			continue
		}
		batchID := entry.Name()
		humanName := deliveryHistoryFolderName(batchID)
		if humanName == batchID {
			continue
		}
		from := filepath.Join(outputAfterWorkspaceMove, "历史版本", batchID)
		to := filepath.Join(newOutput, "历史版本", humanName)
		if moveWorkspace {
			from = rebaseMigrationPath(from, item.WorkspaceRoot, newRoot)
		}
		if !sameMigrationPath(outputAfterWorkspaceMove, newOutput) {
			from = rebaseMigrationPath(from, outputAfterWorkspaceMove, newOutput)
		}
		_, sourceErr := os.Lstat(filepath.Join(historyRoot, batchID))
		_, targetErr := os.Lstat(to)
		moveFolder := sourceErr == nil
		if targetErr == nil && moveFolder {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_HISTORY_EXISTS", Message: "历史版本目标目录已存在：" + to})
			continue
		}
		if targetErr == nil && !moveFolder && !projectDeliveryDirectoryMatchesReceipt(item.WorkspaceRoot, item.ID, to, deliveryBatch{ID: batchID, KeepVersion: true}) {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_HISTORY_EXISTS", Message: "历史版本目标目录已存在且无法与导出记录对应：" + to})
			continue
		}
		if targetErr != nil && !os.IsNotExist(targetErr) {
			blockers = append(blockers, projectNamingMigrationBlocker{Code: "DELIVERY_HISTORY_UNAVAILABLE", Message: "无法检查历史版本目标目录"})
			continue
		}
		moves = append(moves, projectNamingMigrationMove{From: from, To: to, Kind: "delivery_history", Move: moveFolder})
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].From < moves[j].From })
	return moves, blockers
}

func projectDeliveryDirectoryMatchesReceipt(root, projectID, folder string, batch deliveryBatch) bool {
	receipt, err := loadProjectDeliveryReceipt(projectDeliveryRecordDir(root, projectID, batch), projectID)
	if err != nil || receipt.BatchID == "" || (batch.KeepVersion && receipt.BatchID != batch.ID) || len(receipt.Files) == 0 {
		return false
	}
	for name, digest := range receipt.Files {
		if err := verifyArtifactDigest(filepath.Join(folder, name), digest); err != nil {
			return false
		}
	}
	return true
}

func projectNamingMigrationPlanID(root string, items []projectNamingMigrationItem) string {
	data, _ := json.Marshal(struct {
		Root  string                       `json:"root"`
		Items []projectNamingMigrationItem `json:"items"`
	}{Root: root, Items: items})
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func applyProjectNamingMigrationItem(libraryRoot string, item projectNamingMigrationItem) error {
	current, err := loadProject(item.OldWorkspaceRoot, item.ProjectID)
	if err != nil || current.Name != item.OldName || current.UpdatedAt != item.ExpectedUpdatedAt || current.Revision != item.ExpectedRevision {
		return fmt.Errorf("项目状态已变化，请重新生成迁移计划")
	}
	backups, err := snapshotProjectMigrationFiles(libraryRoot, item)
	if err != nil {
		return err
	}
	moved := make([]projectNamingMigrationMove, 0, len(item.Moves))
	pathMoves := make([]projectNamingMigrationMove, 0, len(item.Moves)*2)
	copied := make([]projectNamingMigrationMove, 0)
	createdDirectories := make([]string, 0)
	rollback := func(cause error) error {
		for index := len(copied) - 1; index >= 0; index-- {
			if removeErr := os.RemoveAll(copied[index].To); removeErr != nil {
				cause = fmt.Errorf("%v; 删除回滚副本失败 %s：%w", cause, copied[index].To, removeErr)
			}
		}
		for path, data := range backups {
			target := pathAfterMigrationMoves(path, pathMoves)
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				cause = fmt.Errorf("%v; 创建恢复目录失败 %s：%w", cause, filepath.Dir(target), err)
				continue
			}
			if writeErr := os.WriteFile(target, data, 0644); writeErr != nil {
				cause = fmt.Errorf("%v; 恢复文件失败 %s：%w", cause, target, writeErr)
			}
		}
		for index := len(moved) - 1; index >= 0; index-- {
			move := moved[index]
			if _, statErr := os.Lstat(move.To); statErr == nil {
				if err := os.MkdirAll(filepath.Dir(move.From), 0755); err != nil {
					cause = fmt.Errorf("%v; 创建回滚目录失败 %s：%w", cause, filepath.Dir(move.From), err)
					continue
				}
				if renameErr := os.Rename(move.To, move.From); renameErr != nil {
					cause = fmt.Errorf("%v; 回滚目录失败 %s：%w", cause, move.From, renameErr)
				}
			}
		}
		for index := len(createdDirectories) - 1; index >= 0; index-- {
			if removeErr := os.Remove(createdDirectories[index]); removeErr != nil && !os.IsNotExist(removeErr) && !os.IsExist(removeErr) {
				cause = fmt.Errorf("%v; 清理回滚目录失败 %s：%w", cause, createdDirectories[index], removeErr)
			}
		}
		return cause
	}
	for _, move := range item.Moves {
		if !move.Move && !move.Copy {
			continue
		}
		if err := ensureMigrationParent(move.To, &createdDirectories); err != nil {
			return rollback(err)
		}
		if move.Copy {
			copied = append(copied, move)
			if err := copyProjectMigrationPath(move.From, move.To); err != nil {
				return rollback(err)
			}
			continue
		}
		if move.Kind == "project_folder" || move.Kind == "project_metadata" {
			pathMoves = append(pathMoves, move)
			actualMoves, moveErr := moveProjectMigrationContainer(move, item.ProjectID)
			moved = append(moved, actualMoves...)
			pathMoves = append(pathMoves, actualMoves...)
			if moveErr != nil {
				return rollback(moveErr)
			}
			continue
		}
		if move.Kind == "delivery_folder" {
			pathMoves = append(pathMoves, move)
			actualMoves, moveErr := moveProjectMigrationDeliveryFolder(move.From, move.To)
			moved = append(moved, actualMoves...)
			pathMoves = append(pathMoves, actualMoves...)
			if moveErr != nil {
				return rollback(moveErr)
			}
			continue
		}
		if err := os.Rename(move.From, move.To); err != nil {
			return rollback(err)
		}
		moved = append(moved, move)
		pathMoves = append(pathMoves, move)
	}
	currentRoot := item.NewWorkspaceRoot
	projectPath := filepath.Join(currentRoot, metadataDir, projectDir, item.ProjectID, "project.json")
	if err := rewriteProjectMigrationJSONPaths(filepath.Join(currentRoot, metadataDir, projectDir, item.ProjectID), pathMoves); err != nil {
		return rollback(err)
	}
	var updated project
	if err := readJSON(projectPath, &updated); err != nil {
		return rollback(err)
	}
	updated.Name, updated.NamingPolicyVersion, updated.IndependentWorkspace, updated.UpdatedAt = item.NewName, "1", true, now()
	if item.OldSourceDir != "" || item.NewSourceDir != "" {
		updated.SourceDir = item.NewSourceDir
	}
	if err := writeJSON(projectPath, updated); err != nil {
		return rollback(err)
	}
	if err := updateProjectMigrationLinks(libraryRoot, item); err != nil {
		return rollback(err)
	}
	if err := updateProjectMigrationJobs(item.OldWorkspaceRoot, currentRoot, item.ProjectID, pathMoves); err != nil {
		return rollback(err)
	}
	if err := updateProjectMigrationArtifacts(item.OldWorkspaceRoot, currentRoot, item.ProjectID, pathMoves); err != nil {
		return rollback(err)
	}
	for _, move := range item.Moves {
		if move.Copy {
			if err := rewriteCopiedProjectMigrationJSON(move.To, pathMoves); err != nil {
				return rollback(err)
			}
		}
	}
	for _, artifact := range projectArtifacts(currentRoot, item.ProjectID) {
		if artifact.Ready && artifact.SHA256 != "" {
			if err := verifyArtifactDigest(artifact.Path, artifact.SHA256); err != nil {
				return rollback(err)
			}
		}
	}
	return nil
}

func snapshotProjectMigrationFiles(libraryRoot string, item projectNamingMigrationItem) (map[string][]byte, error) {
	paths := map[string]bool{
		filepath.Join(item.OldWorkspaceRoot, metadataDir, projectDir, item.ProjectID, "project.json"): true,
	}
	artifactDir := filepath.Join(item.OldWorkspaceRoot, metadataDir, artifactDir)
	if entries, err := os.ReadDir(artifactDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			sidecar := filepath.Join(artifactDir, entry.Name())
			var artifact artifact
			if readJSON(sidecar, &artifact) == nil && artifact.ProjectID == item.ProjectID {
				paths[sidecar] = true
				for _, publication := range artifact.Publications {
					if publication.ManifestPath != "" {
						paths[publication.ManifestPath] = true
					}
				}
			}
		}
	}
	jobsDir := filepath.Join(item.OldWorkspaceRoot, metadataDir, jobDir)
	if entries, err := os.ReadDir(jobsDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			path := filepath.Join(jobsDir, entry.Name())
			var job job
			if readJSON(path, &job) == nil && job.ProjectID == item.ProjectID {
				paths[path] = true
				if job.RecipePath != "" && filepath.IsAbs(job.RecipePath) {
					paths[job.RecipePath] = true
				}
			}
		}
	}
	projectRoot := filepath.Join(item.OldWorkspaceRoot, metadataDir, projectDir, item.ProjectID)
	if err := filepath.WalkDir(projectRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			paths[path] = true
		}
		return nil
	}); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, move := range item.Moves {
		if move.Copy || filepath.Ext(move.From) != ".json" {
			continue
		}
		if info, err := os.Stat(move.From); err == nil && !info.IsDir() {
			paths[move.From] = true
		}
	}
	accounts := discoverCreationAccounts(libraryRoot)
	for _, link := range discoverProjectLinks(accounts) {
		if link.ProjectID == item.ProjectID && sameMigrationPath(link.sourceRoot(), item.OldWorkspaceRoot) {
			paths[filepath.Join(projectLinksFolder(link.AlbumRoot), item.ProjectID+".json")] = true
		}
	}
	backups := make(map[string][]byte, len(paths))
	for path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		backups[path] = data
	}
	return backups, nil
}

func pathAfterMigrationMoves(path string, moves []projectNamingMigrationMove) string {
	for _, move := range moves {
		if move.Move {
			path = rebaseMigrationPath(path, move.From, move.To)
		}
	}
	return path
}

func ensureMigrationParent(path string, created *[]string) error {
	parent := filepath.Dir(path)
	missing := make([]string, 0)
	for current := parent; current != ""; current = filepath.Dir(current) {
		if _, err := os.Stat(current); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return err
		}
		missing = append(missing, current)
		if filepath.Dir(current) == current {
			break
		}
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	for index := len(missing) - 1; index >= 0; index-- {
		*created = append(*created, missing[index])
	}
	return nil
}

func copyProjectMigrationPath(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("项目迁移不复制符号链接：%s", source)
	}
	if info.IsDir() {
		if err := os.Mkdir(destination, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(source)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() == ".mutation.lock" || strings.HasSuffix(strings.ToLower(entry.Name()), ".lock") {
				continue
			}
			if err := copyProjectMigrationPath(filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())); err != nil {
				return err
			}
		}
		return os.Chtimes(destination, info.ModTime(), info.ModTime())
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Chtimes(destination, info.ModTime(), info.ModTime())
}

func moveProjectMigrationContainer(move projectNamingMigrationMove, projectID string) ([]projectNamingMigrationMove, error) {
	if move.Kind == "project_metadata" {
		return moveProjectMigrationDirectoryContents(move.From, move.To)
	}
	if move.Kind == "project_folder" {
		return moveProjectMigrationWorkspaceContents(move.From, move.To, projectID)
	}
	return nil, fmt.Errorf("unsupported project migration container: %s", move.Kind)
}

func moveProjectMigrationDeliveryFolder(source, destination string) ([]projectNamingMigrationMove, error) {
	if _, err := os.Lstat(source); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(destination); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
			return nil, err
		}
		if err := os.Rename(source, destination); err != nil {
			return nil, err
		}
		return []projectNamingMigrationMove{{From: source, To: destination, Kind: "delivery_folder", Move: true}}, nil
	} else if err != nil {
		return nil, err
	}
	if !migrationPathWithin(destination, source) || !sameMigrationPath(filepath.Dir(source), destination) {
		return nil, fmt.Errorf("目标成片目录已存在：%s", destination)
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return nil, err
	}
	moved := make([]projectNamingMigrationMove, 0, len(entries))
	for _, entry := range entries {
		from := filepath.Join(source, entry.Name())
		to := filepath.Join(destination, entry.Name())
		if err := moveProjectMigrationEntry(from, to); err != nil {
			return moved, err
		}
		moved = append(moved, projectNamingMigrationMove{From: from, To: to, Kind: "delivery_file", Move: true})
	}
	return moved, nil
}

func moveProjectMigrationWorkspaceContents(source, destination, projectID string) ([]projectNamingMigrationMove, error) {
	if err := os.MkdirAll(destination, 0755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return nil, err
	}
	moved := make([]projectNamingMigrationMove, 0, len(entries))
	for _, entry := range entries {
		from := filepath.Join(source, entry.Name())
		to := filepath.Join(destination, entry.Name())
		if entry.Name() == metadataDir && entry.IsDir() {
			metadataMoves, moveErr := moveProjectMigrationMetadataContents(from, to, projectID)
			moved = append(moved, metadataMoves...)
			if moveErr != nil {
				return moved, moveErr
			}
			continue
		}
		if isProjectMigrationLockFile(entry.Name()) {
			continue
		}
		if err := moveProjectMigrationEntry(from, to); err != nil {
			return moved, err
		}
		moved = append(moved, projectNamingMigrationMove{From: from, To: to, Kind: "workspace_content", Move: true})
	}
	return moved, nil
}

func moveProjectMigrationMetadataContents(source, destination, projectID string) ([]projectNamingMigrationMove, error) {
	if err := os.MkdirAll(destination, 0755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	moved := make([]projectNamingMigrationMove, 0, len(entries))
	for _, entry := range entries {
		from := filepath.Join(source, entry.Name())
		to := filepath.Join(destination, entry.Name())
		if entry.Name() == projectDir && entry.IsDir() {
			projectMoves, moveErr := moveProjectMigrationProjectsContents(from, to, projectID)
			moved = append(moved, projectMoves...)
			if moveErr != nil {
				return moved, moveErr
			}
			continue
		}
		if isProjectMigrationLockFile(entry.Name()) {
			continue
		}
		if err := moveProjectMigrationEntry(from, to); err != nil {
			return moved, err
		}
		moved = append(moved, projectNamingMigrationMove{From: from, To: to, Kind: "workspace_metadata", Move: true})
	}
	return moved, nil
}

func moveProjectMigrationProjectsContents(source, destination, projectID string) ([]projectNamingMigrationMove, error) {
	if err := os.MkdirAll(destination, 0755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	moved := make([]projectNamingMigrationMove, 0)
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != projectID {
			return moved, fmt.Errorf("共享工作区中发现其他项目元数据：%s", entry.Name())
		}
		if !entry.IsDir() && isProjectMigrationLockFile(entry.Name()) {
			continue
		}
		from := filepath.Join(source, entry.Name())
		to := filepath.Join(destination, entry.Name())
		if entry.IsDir() {
			projectMoves, moveErr := moveProjectMigrationDirectoryContents(from, to)
			moved = append(moved, projectMoves...)
			if moveErr != nil {
				return moved, moveErr
			}
			continue
		}
		if err := moveProjectMigrationEntry(from, to); err != nil {
			return moved, err
		}
		moved = append(moved, projectNamingMigrationMove{From: from, To: to, Kind: "project_record", Move: true})
	}
	return moved, nil
}

func moveProjectMigrationDirectoryContents(source, destination string) ([]projectNamingMigrationMove, error) {
	if err := os.MkdirAll(destination, 0755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	moved := make([]projectNamingMigrationMove, 0, len(entries))
	for _, entry := range entries {
		if isProjectMigrationLockFile(entry.Name()) {
			continue
		}
		from := filepath.Join(source, entry.Name())
		to := filepath.Join(destination, entry.Name())
		if err := moveProjectMigrationEntry(from, to); err != nil {
			return moved, err
		}
		moved = append(moved, projectNamingMigrationMove{From: from, To: to, Kind: "project_metadata_content", Move: true})
	}
	return moved, nil
}

func moveProjectMigrationEntry(source, destination string) error {
	if _, err := os.Lstat(destination); err == nil {
		return fmt.Errorf("项目迁移目标已存在：%s", destination)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	return os.Rename(source, destination)
}

func isProjectMigrationLockFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".lock")
}

func cleanupProjectMigrationSourceLock(libraryRoot string, item projectNamingMigrationItem) {
	oldMetadata := filepath.Join(item.OldWorkspaceRoot, metadataDir, projectDir, item.ProjectID)
	_ = os.Remove(filepath.Join(oldMetadata, ".mutation.lock"))
	_ = os.Remove(oldMetadata)
	_ = os.Remove(filepath.Join(item.OldWorkspaceRoot, metadataDir, projectDir))
	_ = os.Remove(filepath.Join(item.OldWorkspaceRoot, metadataDir))
	if !sameMigrationPath(item.OldWorkspaceRoot, libraryRoot) {
		_ = os.Remove(item.OldWorkspaceRoot)
	}
}

func cleanupProjectMigrationDeliverySources(item projectNamingMigrationItem) {
	for _, move := range item.Moves {
		if move.Kind == "delivery_folder" {
			_ = os.Remove(move.From)
		}
	}
}

func rewriteProjectMigrationJSONPaths(root string, moves []projectNamingMigrationMove) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			return nil
		}
		return rewriteMigrationJSONPaths(path, moves)
	})
}

func rewriteCopiedProjectMigrationJSON(root string, moves []projectNamingMigrationMove) error {
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if filepath.Ext(root) == ".json" {
			return rewriteMigrationJSONPaths(root, moves)
		}
		return nil
	}
	return rewriteProjectMigrationJSONPaths(root, moves)
}

func rebaseStoredMigrationPath(oldRoot, newRoot, stored string, moves []projectNamingMigrationMove) string {
	if strings.TrimSpace(stored) == "" {
		return stored
	}
	wasAbsolute := filepath.IsAbs(stored)
	absolute := stored
	if !wasAbsolute {
		absolute = filepath.Join(oldRoot, filepath.FromSlash(stored))
	}
	updated := pathAfterMigrationMoves(filepath.Clean(absolute), moves)
	if wasAbsolute {
		return updated
	}
	relative, err := filepath.Rel(newRoot, updated)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return updated
	}
	return filepath.ToSlash(relative)
}

func updateProjectMigrationLinks(libraryRoot string, item projectNamingMigrationItem) error {
	accounts := discoverCreationAccounts(libraryRoot)
	for _, link := range discoverProjectLinks(accounts) {
		if link.ProjectID != item.ProjectID || !sameMigrationPath(link.sourceRoot(), item.OldWorkspaceRoot) {
			continue
		}
		path := filepath.Join(projectLinksFolder(link.AlbumRoot), item.ProjectID+".json")
		var record projectLink
		if err := readJSON(path, &record); err != nil {
			return err
		}
		if item.MovesWorkspace {
			relative, err := filepath.Rel(link.AlbumRoot, item.NewWorkspaceRoot)
			if err != nil {
				return err
			}
			record.Source = filepath.ToSlash(relative)
		}
		record.Name = item.NewName
		return writeProjectSpaceJSON(path, record)
	}
	return nil
}

func updateProjectMigrationJobs(oldRoot, newRoot, projectID string, moves []projectNamingMigrationMove) error {
	dir := filepath.Join(newRoot, metadataDir, jobDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if strings.HasSuffix(entry.Name(), ".worker.json") {
			var record map[string]any
			if readJSON(path, &record) == nil && asString(record["project_id"]) == projectID {
				if err := rewriteMigrationJSONPaths(path, moves); err != nil {
					return err
				}
			}
			continue
		}
		var item job
		if readJSON(path, &item) != nil || item.ProjectID != projectID {
			continue
		}
		oldRecipePath := item.RecipePath
		item.RecipePath = rebaseStoredMigrationPath(oldRoot, newRoot, item.RecipePath, moves)
		item.ArtifactPath = rebaseStoredMigrationPath(oldRoot, newRoot, item.ArtifactPath, moves)
		if oldRecipePath != item.RecipePath && item.RecipePath != "" {
			if err := rewriteMigrationJSONPaths(item.RecipePath, moves); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		if err := writeJSON(path, item); err != nil {
			return err
		}
	}
	return nil
}

func updateProjectMigrationArtifacts(oldRoot, newRoot, projectID string, moves []projectNamingMigrationMove) error {
	dir := filepath.Join(newRoot, metadataDir, artifactDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		sidecar := filepath.Join(dir, entry.Name())
		var item artifact
		if readArtifactIndex(newRoot, sidecar, &item) != nil || item.ProjectID != projectID {
			continue
		}
		oldArtifactPath := item.Path
		changed := false
		item.Path = rebaseStoredMigrationPath(oldRoot, newRoot, item.Path, moves)
		changed = item.Path != oldArtifactPath
		if item.Cover != nil {
			cover := *item.Cover
			cover.Outputs = append([]coverOutput(nil), item.Cover.Outputs...)
			for index := range cover.Outputs {
				oldPath := cover.Outputs[index].Path
				cover.Outputs[index].Path = rebaseStoredMigrationPath(oldRoot, newRoot, cover.Outputs[index].Path, moves)
				changed = changed || cover.Outputs[index].Path != oldPath
			}
			item.Cover = &cover
		}
		for index := range item.Publications {
			publication := &item.Publications[index]
			oldManifest := publication.ManifestPath
			publication.ManifestPath = rebaseStoredMigrationPath(oldRoot, newRoot, publication.ManifestPath, moves)
			publication.PublishedPath = rebaseStoredMigrationPath(oldRoot, newRoot, publication.PublishedPath, moves)
			for coverIndex := range publication.CoverOutputs {
				publication.CoverOutputs[coverIndex].Path = rebaseStoredMigrationPath(oldRoot, newRoot, publication.CoverOutputs[coverIndex].Path, moves)
			}
			if publication.ManifestPath != oldManifest && publication.ManifestPath != "" {
				manifestPath := publication.ManifestPath
				if !filepath.IsAbs(manifestPath) {
					manifestPath = filepath.Join(newRoot, filepath.FromSlash(manifestPath))
				}
				if err := rewriteMigrationJSONPaths(manifestPath, moves); err != nil {
					if !os.IsNotExist(err) {
						return err
					}
				} else if digest, digestErr := fileSHA256(manifestPath); digestErr == nil {
					publication.ManifestSHA256 = digest
				}
			}
			for coverIndex := range publication.CoverOutputs {
				cover := &publication.CoverOutputs[coverIndex]
				cover.Path = filepath.Clean(cover.Path)
			}
			publication.MissingPaths = nil
			changed = true
		}
		if changed {
			addPublicationAvailability(&item)
			if err := writeArtifactRecord(sidecar, item); err != nil {
				return err
			}
		}
	}
	return nil
}

func rewriteMigrationJSONPaths(path string, moves []projectNamingMigrationMove) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	updated, changed := rebaseMigrationJSONValue(value, moves)
	if !changed {
		return nil
	}
	encoded, err := json.MarshalIndent(updated, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), 0644)
}

func rebaseMigrationJSONValue(value any, moves []projectNamingMigrationMove) (any, bool) {
	changed := false
	switch value := value.(type) {
	case string:
		updated := pathAfterMigrationMoves(value, moves)
		return updated, updated != value
	case []any:
		for index := range value {
			updated, itemChanged := rebaseMigrationJSONValue(value[index], moves)
			value[index], changed = updated, changed || itemChanged
		}
		return value, changed
	case map[string]any:
		for key := range value {
			updated, itemChanged := rebaseMigrationJSONValue(value[key], moves)
			value[key], changed = updated, changed || itemChanged
		}
		return value, changed
	default:
		return value, false
	}
}

func migrationPathWithin(root, path string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

func sameMigrationPath(left, right string) bool {
	return migrationPathKey(left) == migrationPathKey(right)
}

func migrationPathKey(path string) string {
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

func rebaseMigrationPath(path, from, to string) string {
	if path == "" || !filepath.IsAbs(path) {
		return path
	}
	relative, err := filepath.Rel(filepath.Clean(from), filepath.Clean(path))
	if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.Clean(filepath.Join(to, relative))
}

func applyMigrationPathMove(path string, move projectNamingMigrationMove) string {
	return rebaseMigrationPath(path, move.From, move.To)
}
