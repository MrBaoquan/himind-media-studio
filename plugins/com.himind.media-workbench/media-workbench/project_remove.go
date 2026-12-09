package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const (
	removeProjectFolderKind  = "folder"
	removeProjectLinkKind    = "link"
	removeProjectRecordsKind = "records"
	removedProjectPrefix     = ".removed-project-"
)

type projectRemovalInput struct {
	Kind        string `json:"kind"`
	ProjectRoot string `json:"project_workspace_root"`
	CreatedAt   string `json:"created_at,omitempty"`
	AccountID   string `json:"account_id,omitempty"`
	AlbumID     string `json:"album_id,omitempty"`
	Confirmed   bool   `json:"confirmed"`
}

type projectRemovalResult struct {
	Kind        string `json:"kind"`
	CleanupPath string `json:"cleanup_path,omitempty"`
}

func sameProjectPath(a, b string) bool {
	return projectRootKey(a, "") == projectRootKey(b, "")
}

// Project folders may sit directly in the library or in a registered account
// or album. Before the ownership field existed, scoped isolated projects used
// their own project ID as the folder name and recorded their account and album.
func independentProjectScope(library string, item project, accounts []creationAccountLocation) bool {
	root := item.WorkspaceRoot
	if !filepath.IsAbs(root) || !idPattern.MatchString(item.ID) || item.CreatedAt == "" || sameProjectPath(root, library) {
		return false
	}
	parent := filepath.Dir(root)
	if sameProjectPath(parent, library) && item.OwnerAccountID == "" && item.AlbumID == "" {
		return item.IndependentWorkspace
	}
	account, ok := findProjectAccount(accounts, item.OwnerAccountID)
	if !ok || (!item.IndependentWorkspace && filepath.Base(root) != item.ID) {
		return false
	}
	if item.AlbumID == "" {
		return sameProjectPath(parent, account.WorkspaceRoot)
	}
	album, ok := findProjectAlbum(account, item.AlbumID)
	return ok && sameProjectPath(parent, album.WorkspaceRoot)
}

func requireUnredirectedProjectPath(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || !sameProjectPath(path, resolved) {
		return fmt.Errorf("目录或文件已变动，或经过文件系统链接")
	}
	return nil
}

func checkDedicatedProjectRoot(root, id string) error {
	projects := filepath.Join(root, metadataDir, projectDir)
	if err := requireUnredirectedProjectPath(filepath.Join(projects, id, "project.json")); err != nil {
		return err
	}
	for _, protected := range []string{"account.json", "album.json", "project-links"} {
		if _, err := os.Lstat(filepath.Join(root, metadataDir, protected)); !os.IsNotExist(err) {
			return fmt.Errorf("目录包含账号或专辑数据")
		}
	}
	entries, err := os.ReadDir(projects)
	if err != nil || len(entries) != 1 || entries[0].Name() != id || !entries[0].IsDir() {
		return fmt.Errorf("目录包含其他工程或元数据不可读")
	}
	return nil
}

func removeProject(in requestInput) (any, *himindjsonrpc.Error) {
	input := in.ProjectRemoval
	if input == nil || !input.Confirmed || !idPattern.MatchString(in.ProjectID) ||
		!filepath.IsAbs(in.WorkspaceRoot) || !filepath.IsAbs(input.ProjectRoot) {
		return nil, himindjsonrpc.InvalidParams("请在项目库确认操作及路径")
	}
	projectSpacesMu.Lock()
	defer projectSpacesMu.Unlock()
	library, err := validateProjectLocation(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	accounts := discoverCreationAccounts(library)
	links := discoverProjectLinks(accounts)
	root := filepath.Clean(input.ProjectRoot)
	switch input.Kind {
	case removeProjectLinkKind:
		for _, link := range links {
			if link.ProjectID != in.ProjectID || link.AccountID != input.AccountID || link.AlbumID != input.AlbumID || !sameProjectPath(link.sourceRoot(), root) {
				continue
			}
			path := filepath.Join(projectLinksFolder(link.AlbumRoot), link.ProjectID+".json")
			if err := requireUnredirectedProjectPath(path); err != nil {
				return nil, himindjsonrpc.InvalidParams(err.Error())
			}
			if err := os.Remove(path); err != nil {
				return nil, himindjsonrpc.InternalError("无法移除项目链接，请刷新后重试")
			}
			return projectRemovalResult{Kind: input.Kind}, nil
		}
		return nil, himindjsonrpc.InvalidParams("项目链接已变动，请刷新项目库后重试")
	case removeProjectFolderKind:
		return removeIndependentProject(in.ProjectID, library, root, input.CreatedAt, accounts, links)
	case removeProjectRecordsKind:
		return removeProjectRecords(in.ProjectID, library, root, input.CreatedAt, links)
	default:
		return nil, himindjsonrpc.InvalidParams("请选择受支持的项目管理操作")
	}
}

func removeIndependentProject(id, library, root, createdAt string, accounts []creationAccountLocation, links []discoveredProjectLink) (any, *himindjsonrpc.Error) {
	item, err := loadProject(root, id)
	if err != nil || item.ID != id || item.CreatedAt != createdAt {
		return nil, himindjsonrpc.InvalidParams("项目已变动，请刷新项目库后重试")
	}
	item.WorkspaceRoot = root
	resolved, err := validateProjectLocation(root)
	if err != nil || !sameProjectPath(root, resolved) || !independentProjectScope(library, item, accounts) {
		return nil, himindjsonrpc.InvalidParams("只有项目库中的独立工程目录支持整项删除")
	}
	for _, link := range links {
		if sameProjectPath(link.sourceRoot(), root) {
			return nil, himindjsonrpc.InvalidParams("请先移除指向这个目录的原位链接")
		}
	}
	if err := checkDedicatedProjectRoot(root, id); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("目录含文件系统链接，请先检查工程目录")
		}
		if strings.EqualFold(entry.Name(), metadataDir) && !sameProjectPath(path, filepath.Join(root, metadataDir)) {
			return fmt.Errorf("目录内另有工程或创作空间")
		}
		return nil
	}); err != nil {
		return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("无法安全清理工程目录：%v", err))
	}
	if err := checkProjectRemovalJobs(root, id); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	// Detach the whole workspace first. A failed filesystem cleanup must never
	// expose a half-deleted project in the library or claim that its files are gone.
	staging, err := os.MkdirTemp(filepath.Dir(root), removedProjectPrefix)
	if err != nil {
		return nil, himindjsonrpc.InternalError("无法创建清理目录，请检查文件夹权限后重试")
	}
	if err := os.Rename(root, filepath.Join(staging, filepath.Base(root))); err != nil {
		_ = os.Remove(staging)
		return nil, himindjsonrpc.InternalError("无法移出工程目录，请关闭占用文件的应用后重试")
	}
	result := projectRemovalResult{Kind: removeProjectFolderKind}
	if err := os.RemoveAll(staging); err != nil {
		result.CleanupPath = staging
	}
	return result, nil
}

func checkProjectRemovalJobs(root, id string) error {
	for _, item := range projectJobs(root, id) {
		switch item.Status {
		case "completed", "failed", "cancelled", "canceled", "error":
			continue
		}
		// Timeline workers claim a lock before changing queued to running.
		// Some old submissions never started a worker and kept queued records.
		if item.Adapter == "timeline-ffmpeg" && item.Status == "queued" && item.WorkerPID == 0 && idPattern.MatchString(item.ID) {
			updated, err := time.Parse(time.RFC3339Nano, item.UpdatedAt)
			_, lockErr := os.Lstat(filepath.Join(root, metadataDir, jobDir, item.ID+".json.worker-lock"))
			if err == nil && time.Since(updated) > 30*time.Second && os.IsNotExist(lockErr) {
				continue
			}
		}
		return fmt.Errorf("项目还有未结束的任务，请在任务中心处理后重试")
	}
	return nil
}
