package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const projectNameMaxLength = 16

func normalizeProjectName(value string) (string, error) {
	name := strings.Join(strings.Fields(value), " ")
	if name == "" {
		return "", fmt.Errorf("请输入项目名称")
	}
	if utf8.RuneCountInString(name) > projectNameMaxLength {
		return "", fmt.Errorf("项目名称最多 16 个字符")
	}
	if strings.ContainsAny(name, `\/:*?"<>|`) || strings.IndexFunc(name, unicode.IsControl) >= 0 ||
		strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return "", fmt.Errorf("项目名称不能包含文件夹不支持的字符")
	}
	base := strings.ToUpper(strings.TrimRight(strings.SplitN(name, ".", 2)[0], " ."))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return "", fmt.Errorf("项目名称不能使用 Windows 保留设备名")
	}
	for _, prefix := range []string{"COM", "LPT"} {
		digit := strings.TrimPrefix(base, prefix)
		if strings.HasPrefix(base, prefix) && ((len(digit) == 1 && digit[0] >= '1' && digit[0] <= '9') || digit == "¹" || digit == "²" || digit == "³") {
			return "", fmt.Errorf("项目名称不能使用 Windows 保留设备名")
		}
	}
	return name, nil
}

func projectNameFromTitle(value string) string {
	name := strings.Join(strings.Fields(value), " ")
	runes := []rune(name)
	if len(runes) > projectNameMaxLength {
		name = strings.TrimRight(string(runes[:projectNameMaxLength]), " ·—-_")
	}
	if normalized, err := normalizeProjectName(name); err == nil {
		return normalized
	}
	return "创作稿合辑"
}

func projectCopyName(value string) string {
	suffix := "副本"
	base := []rune(projectNameFromTitle(value))
	maximumBaseLength := projectNameMaxLength - utf8.RuneCountInString(suffix)
	if len(base) > maximumBaseLength {
		base = base[:maximumBaseLength]
	}
	return strings.TrimRight(string(base), " ·—-_") + suffix
}

func projectNameWithSuffix(title, suffix string) string {
	base := []rune(projectNameFromTitle(title))
	suffixRunes := []rune(strings.TrimSpace(suffix))
	maximumBaseLength := projectNameMaxLength - len(suffixRunes)
	if maximumBaseLength < 1 {
		return projectNameFromTitle(suffix)
	}
	if len(base) > maximumBaseLength {
		base = base[:maximumBaseLength]
	}
	return strings.TrimRight(string(base), " ·—-_") + string(suffixRunes)
}

func projectOutputFolderName(item project) string {
	if item.NamingPolicyVersion != "1" {
		return item.ID
	}
	if name, err := normalizeProjectName(item.Name); err == nil {
		return name
	}
	name := projectNameFromTitle(item.Name)
	return name
}

func projectFolderName(name string) string {
	normalized, err := normalizeProjectName(name)
	if err == nil {
		return normalized
	}
	return ""
}

func projectNamingRulesCapability(_ requestInput) (any, *himindjsonrpc.Error) {
	return map[string]any{
		"version":              "1",
		"strict_policy_field":  "naming_policy_version",
		"strict_policy_value":  "1",
		"strict_policy_usage":  "新建、复制、导入、按 Plan 生成、批量生成和创作稿落成项目时传 naming_policy_version=1；名称最多 16 个字符并须符合文件系统安全规则。",
		"language":             "zh-CN",
		"language_required":    false,
		"recommended_language": "中文是推荐命名风格；英文、数字及中英混合名称也允许。",
		"recommended_length":   "中文项目名建议 4-12 个汉字",
		"maximum_characters":   projectNameMaxLength,
		"account_and_album":    "项目名沿用账号与专辑上下文，通常省略重复的品牌和分类名称。",
		"duplicate_resolution": "同一专辑内重名时，补充主题、日期或集数。",
		"project_folder":       "独立项目文件夹与项目显示名一致。",
		"delivery_folder":      "项目产物放在项目目录下的成片文件夹。",
		"examples":             []string{"手臂延展练习", "恰恰地板练习", "地面柔韧练习"},
		"avoid":                []string{"随机编号", "完整日期前缀", "项目/视频/新建等泛化后缀"},
	}, nil
}
