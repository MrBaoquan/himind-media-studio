package visual

import (
	"os"
	"os/exec"
	"strings"
)

// toolPath 优先使用 Agent 注入的环境路径（环境由宿主统一安装与校验），
// 注入缺失或指向不存在的文件时回落到系统 PATH。
//
// 注入值是「当次调用有效」的绝对路径，插件不得持久化它。
func toolPath(name string) (string, error) {
	if injected := injectedTool(name); injected != "" {
		return injected, nil
	}
	if path, err := exec.LookPath(name + ".exe"); err == nil {
		return path, nil
	}
	return exec.LookPath(name)
}

func injectedTool(name string) string {
	key := "HIMIND_ENV_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return ""
	}
	info, err := os.Stat(value)
	if err != nil || info.IsDir() {
		return ""
	}
	return value
}
