package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type projectLocationSettings struct {
	Path string `json:"path"`
}

func projectLocationSettingsPath() string {
	root := os.Getenv("HIMIND_PLUGIN_DATA_ROOT")
	if root == "" {
		return ""
	}
	return filepath.Join(root, "project-location.json")
}

func readProjectLocation() (path, systemPath string, configured bool, err error) {
	systemPath, systemErr := defaultProjectLocation()
	if file := projectLocationSettingsPath(); file != "" {
		var settings projectLocationSettings
		switch readErr := readJSON(file, &settings); {
		case readErr == nil:
			if settings.Path != "" {
				if !filepath.IsAbs(settings.Path) {
					return "", systemPath, false, fmt.Errorf("项目保存位置配置无效")
				}
				return settings.Path, systemPath, true, nil
			}
		case !os.IsNotExist(readErr):
			return "", systemPath, false, fmt.Errorf("无法读取项目保存位置配置：%w", readErr)
		}
	}
	return systemPath, systemPath, false, systemErr
}

func defaultProjectLocation() (string, error) {
	documents, err := userDocumentsDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(documents, "HiMind", "创作项目"), nil
}

func projectLocationCapability(in requestInput) (any, *himindjsonrpc.Error) {
	folder := strings.TrimSpace(in.WorkspaceRoot)
	if folder == "" {
		path, systemPath, configured, err := readProjectLocation()
		if err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		return map[string]any{"path": path, "system_path": systemPath, "configured": configured}, nil
	}
	folder, err := validateProjectLocation(folder)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	return map[string]string{"path": folder}, nil
}

func validateProjectLocation(folder string) (string, error) {
	if !filepath.IsAbs(folder) {
		return "", fmt.Errorf("请选择本机项目文件夹")
	}
	folder, err := workspace(folder)
	if err != nil {
		return "", fmt.Errorf("项目文件夹不可用，请重新选择")
	}
	folder, err = filepath.EvalSymlinks(folder)
	if err != nil {
		return "", fmt.Errorf("无法解析项目文件夹，请重新选择")
	}
	if err := checkProjectRoot(folder); err != nil {
		return "", err
	}
	return folder, nil
}

// folder must be absolute with any existing symlinks already resolved.
func checkProjectRoot(folder string) error {
	var agentHome string
	if dataRoot := os.Getenv("HIMIND_PLUGIN_DATA_ROOT"); dataRoot != "" {
		pluginData := filepath.Dir(dataRoot)
		if strings.EqualFold(filepath.Base(pluginData), "extension-data") {
			agentHome, _ = filepath.EvalSymlinks(filepath.Dir(pluginData))
		}
	}
	for parent := folder; ; parent = filepath.Dir(parent) {
		if agentHome != "" && (parent == agentHome || (runtime.GOOS == "windows" && strings.EqualFold(parent, agentHome))) {
			return fmt.Errorf("请选择 HiMind Agent 安装和数据目录之外的项目文件夹")
		}
		for _, marker := range []string{"plugin.json", "extensions.json", "skill.json", "workflow.json", filepath.Join("src", "extension_toolchain.rs")} {
			if info, err := os.Stat(filepath.Join(parent, marker)); err == nil && !info.IsDir() {
				return fmt.Errorf("请选择扩展开发目录之外的文件夹")
			}
		}
		if filepath.Dir(parent) == parent {
			return nil
		}
	}
}

func setProjectLocationCapability(in requestInput) (any, *himindjsonrpc.Error) {
	folder := strings.TrimSpace(in.WorkspaceRoot)
	if folder != "" {
		var err error
		folder, err = validateProjectLocation(folder)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	path := projectLocationSettingsPath()
	if path == "" {
		return nil, himindjsonrpc.InternalError("创作台配置目录不可用")
	}
	data, err := json.Marshal(projectLocationSettings{Path: folder})
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".project-location-*")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(data)
	closeErr := temp.Close()
	if writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}
	if closeErr != nil {
		return nil, himindjsonrpc.InternalError(closeErr.Error())
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return projectLocationCapability(requestInput{})
}

// Only the built-in location may be absent until the first project is saved.
func projectWorkspace(input string, create bool) (string, error) {
	if strings.TrimSpace(input) == "" {
		folder, _, _, err := readProjectLocation()
		if err != nil {
			return "", err
		}
		input = folder
	}
	if create && !filepath.IsAbs(input) {
		return "", fmt.Errorf("请选择本机项目文件夹")
	}
	root, err := workspace(input)
	if err == nil {
		if create {
			return validateProjectLocation(root)
		}
		return root, nil
	}
	if !filepath.IsAbs(input) {
		return "", err
	}
	root = filepath.Clean(input)
	defaultRoot, defaultErr := defaultProjectLocation()
	if defaultErr != nil || (root != defaultRoot && !(runtime.GOOS == "windows" && strings.EqualFold(root, defaultRoot))) {
		return "", err
	}
	if _, statErr := os.Stat(root); !os.IsNotExist(statErr) {
		return "", err
	}
	if create {
		for parent := filepath.Dir(root); ; parent = filepath.Dir(parent) {
			if _, statErr := os.Stat(parent); !os.IsNotExist(statErr) || filepath.Dir(parent) == parent {
				if _, validationErr := validateProjectLocation(parent); validationErr != nil {
					return "", validationErr
				}
				break
			}
		}
		if mkdirErr := os.MkdirAll(root, 0755); mkdirErr != nil {
			return "", fmt.Errorf("无法创建默认项目文件夹：%w", mkdirErr)
		}
		return validateProjectLocation(root)
	}
	return root, nil
}
