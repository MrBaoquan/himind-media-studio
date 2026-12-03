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
	for parent := folder; ; parent = filepath.Dir(parent) {
		for _, manifest := range []string{"plugin.json", "extensions.json"} {
			if info, statErr := os.Stat(filepath.Join(parent, manifest)); statErr == nil && !info.IsDir() {
				return "", fmt.Errorf("请选择扩展开发目录之外的文件夹")
			}
		}
		if filepath.Dir(parent) == parent {
			break
		}
	}
	return folder, nil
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
	root, err := workspace(input)
	if err == nil {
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
		if mkdirErr := os.MkdirAll(root, 0755); mkdirErr != nil {
			return "", fmt.Errorf("无法创建默认项目文件夹：%w", mkdirErr)
		}
	}
	return root, nil
}
