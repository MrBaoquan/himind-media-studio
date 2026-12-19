package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Use explicit source markers or a JSON Pointer. No project code is executed.
func scopedDigest(path, scope string) (string, error) {
	if len(scope) > 256 {
		return "", fmt.Errorf("确认范围过长")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(scope, "/") {
		var node any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if !json.Valid(data) || decoder.Decode(&node) != nil {
			return "", fmt.Errorf("确认文件不是有效的 JSON")
		}
		for _, part := range strings.Split(scope[1:], "/") {
			key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			missing := fmt.Errorf("确认路径 %s 不存在", scope)
			switch v := node.(type) {
			case map[string]any:
				val, ok := v[key]
				if !ok {
					return "", missing
				}
				node = val
			case []any:
				i, e := strconv.Atoi(key)
				if e != nil || i < 0 || i >= len(v) || strconv.Itoa(i) != key {
					return "", missing
				}
				node = v[i]
			default:
				return "", missing
			}
		}
		return snapshotDigest([]any{scope, node}), nil
	}
	if !strings.HasPrefix(scope, "#") || len(scope) == 1 {
		return "", fmt.Errorf("使用 /layers/logo 指定 JSON 字段，或用 #logo 指定标记区段")
	}
	name := strings.TrimPrefix(scope, "#")
	start, end := -1, -1
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case "// @begin " + name:
			if start != -1 {
				return "", fmt.Errorf("确认起点重复")
			}
			start = i + 1
		case "// @end " + name:
			if end != -1 {
				return "", fmt.Errorf("确认终点重复")
			}
			end = i
		}
	}
	if start < 0 || end <= start {
		return "", fmt.Errorf("需要独立的 // @begin %s 和 // @end %s 两行，且中间须有内容", name, name)
	}
	return snapshotDigest([]any{scope, lines[start:end]}), nil
}
