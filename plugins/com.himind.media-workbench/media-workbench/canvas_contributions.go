package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const canvasContributionRegistrySchema = "himind.video.canvas-contribution-registry.v1"

var canvasContributionNamespacePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$`)
var canvasContributionIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)

var canvasContributionNodeKinds = map[string]bool{
	"domain_ref": true,
	"artifact":   true,
	"operation":  true,
	"generator":  true,
	"workflow":   true,
	"annotation": true,
}

var canvasContributionDataTypes = map[string]bool{
	"text": true, "image": true, "video": true, "audio": true,
	"artifact": true, "table": true, "any": true, "control": true,
}

type canvasContributionCatalog struct {
	SchemaVersion int `json:"schema_version"`
	Extensions    []struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Path string `json:"path"`
	} `json:"extensions"`
}

// canvasContributionRegistryCapability discovers application-layer canvas
// contributions from the extension workspace. Agent Core remains unaware of
// node definitions, media tools and renderers.
func canvasContributionRegistryCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	catalogPath := filepath.Join(root, "extensions.json")
	if !fileExists(catalogPath) {
		return canvasContributionRegistryResult("empty", nil, nil, nil), nil
	}
	raw, err := os.ReadFile(catalogPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	var catalog canvasContributionCatalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, himindjsonrpc.InvalidParams("extensions.json is invalid: " + err.Error())
	}
	items := []map[string]any{}
	issues := []map[string]any{}
	nodeIDs := map[string]string{}
	toolIDs := map[string]string{}
	for _, extension := range catalog.Extensions {
		if strings.TrimSpace(extension.Type) != "plugin" {
			continue
		}
		item, itemIssues := readCanvasContributionPlugin(root, extension.ID, extension.Path, nodeIDs, toolIDs)
		issues = append(issues, itemIssues...)
		if item != nil {
			items = append(items, item)
		}
	}
	state := "ready"
	if len(issues) > 0 {
		state = "partial"
	}
	return canvasContributionRegistryResult(state, items, issues, nil), nil
}

func canvasContributionRegistryResult(state string, items []map[string]any, issues []map[string]any, builtin map[string]any) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	if issues == nil {
		issues = []map[string]any{}
	}
	if builtin == nil {
		builtin = builtinCanvasContributionRegistry()
	}
	nodeCount := 0
	toolCount := 0
	for _, item := range items {
		nodeCount += len(asMapSlice(item["nodes"]))
		toolCount += len(asMapSlice(item["tools"]))
	}
	return map[string]any{
		"schema": canvasContributionRegistrySchema, "state": state,
		"items": items, "issues": issues, "builtin": builtin,
		"summary":  map[string]any{"plugin_count": len(items), "node_count": nodeCount, "tool_count": toolCount, "issue_count": len(issues)},
		"boundary": map[string]any{"agent_core_media_semantics": false, "source": "extension_workspace_manifests", "execution": "capability_broker"},
	}
}

func readCanvasContributionPlugin(root, pluginID, relativePath string, nodeIDs, toolIDs map[string]string) (map[string]any, []map[string]any) {
	issues := []map[string]any{}
	manifestPath, err := workspaceFile(root, filepath.Join(relativePath, "plugin.json"))
	if err != nil {
		return nil, []map[string]any{canvasContributionIssue("CANVAS_CONTRIBUTION_PATH_INVALID", pluginID, "plugin.json", err.Error())}
	}
	if !fileExists(manifestPath) {
		return nil, []map[string]any{canvasContributionIssue("CANVAS_CONTRIBUTION_MANIFEST_MISSING", pluginID, relativePath, "插件工程目录缺少 plugin.json")}
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, []map[string]any{canvasContributionIssue("CANVAS_CONTRIBUTION_MANIFEST_UNREADABLE", pluginID, relativePath, err.Error())}
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, []map[string]any{canvasContributionIssue("CANVAS_CONTRIBUTION_MANIFEST_INVALID", pluginID, relativePath, err.Error())}
	}
	namespace := strings.TrimSpace(asString(manifest["capability_namespace"]))
	contributes := asMap(manifest["contributes"])
	canvas := asMap(contributes["canvas"])
	if len(canvas) == 0 {
		return nil, issues
	}
	if namespace == "" {
		return nil, []map[string]any{canvasContributionIssue("CANVAS_CONTRIBUTION_NAMESPACE_MISSING", pluginID, "capability_namespace", "贡献画布的插件必须声明 capability_namespace")}
	}
	if !canvasContributionNamespacePattern.MatchString(namespace) {
		return nil, []map[string]any{canvasContributionIssue("CANVAS_CONTRIBUTION_NAMESPACE_INVALID", pluginID, "capability_namespace", "插件命名空间必须是带点的 ASCII 小写命名空间")}
	}
	allowed := map[string]bool{"nodeDefinitions": true, "tools": true, "renderer": true, "assistantTools": true}
	for key := range canvas {
		if !allowed[key] {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_KEY_UNSUPPORTED", pluginID, "contributes.canvas."+key, "不支持的画布贡献键"))
		}
	}

	declaredCapabilities := map[string]bool{}
	for _, capability := range asMapSlice(manifest["capabilities"]) {
		capabilityID := strings.TrimSpace(asString(capability["id"]))
		if capabilityID != "" {
			declaredCapabilities[capabilityID] = true
		}
	}
	builtinNodeIDs := map[string]bool{}
	for _, node := range canvascontract.BuiltinNodeDefinitions() {
		builtinNodeIDs[node.ID] = true
	}

	pluginRoot := filepath.Dir(manifestPath)
	nodes := []map[string]any{}
	validNodeIDs := map[string]bool{}
	for index, node := range asMapSlice(canvas["nodeDefinitions"]) {
		stage := fmt.Sprintf("contributes.canvas.nodeDefinitions[%d]", index)
		issueCount := len(issues)
		id := strings.TrimSpace(asString(node["id"]))
		kind := strings.TrimSpace(asString(node["kind"]))
		label := strings.TrimSpace(asString(node["label"]))
		if !canvasContributionIDPattern.MatchString(id) || !strings.HasPrefix(id, namespace+".") {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_ID_NAMESPACE", pluginID, stage+".id", "节点 ID 必须是带点的小写 ID，并使用插件命名空间 "+namespace))
		}
		if !canvasContributionNodeKinds[kind] {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_NODE_KIND", pluginID, stage+".kind", "不支持的 Canvas V2 节点类型 "+kind))
		}
		if label == "" {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_LABEL_MISSING", pluginID, stage+".label", "画布节点必须声明 label"))
		}
		capabilityID := strings.TrimSpace(asString(node["capability_id"]))
		if (kind == "operation" || kind == "generator" || kind == "workflow") && capabilityID == "" {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_CAPABILITY_MISSING", pluginID, stage+".capability_id", "执行节点必须声明 capability_id"))
		}
		if capabilityID != "" && !declaredCapabilities[capabilityID] {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_CAPABILITY_UNDECLARED", pluginID, stage+".capability_id", "画布节点必须引用当前插件已声明的能力: "+capabilityID))
		}
		inputKinds, inputOK := canvasContributionPortKinds(node, "input_kinds", "inputKinds")
		outputKinds, outputOK := canvasContributionPortKinds(node, "output_kinds", "outputKinds")
		if !inputOK {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_PORT_KIND", pluginID, stage+".input_kinds", "input_kinds 必须是受支持的 Canvas 数据类型数组"))
		}
		if !outputOK {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_PORT_KIND", pluginID, stage+".output_kinds", "output_kinds 必须是受支持的 Canvas 数据类型数组"))
		}
		renderer := asMap(node["renderer"])
		entry := strings.TrimSpace(asString(renderer["entry"]))
		if entry != "" {
			rendererPath, pathErr := workspaceFile(pluginRoot, entry)
			if pathErr != nil {
				issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_RENDERER_UNSAFE", pluginID, stage+".renderer.entry", "Renderer 必须位于插件包内"))
			} else if !fileExists(rendererPath) {
				issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_RENDERER_MISSING", pluginID, stage+".renderer.entry", "Renderer 文件不存在: "+entry))
			}
		}
		if previous, exists := nodeIDs[id]; id != "" && exists {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_ID_CONFLICT", pluginID, stage+".id", "节点 ID 与 "+previous+" 冲突"))
		}
		if id != "" && len(issues) == issueCount {
			nodeIDs[id] = pluginID
			validNodeIDs[id] = true
			copy := cloneMapAny(node)
			copy["plugin_id"] = pluginID
			copy["namespace"] = namespace
			copy["input_kinds"] = inputKinds
			copy["output_kinds"] = outputKinds
			nodes = append(nodes, copy)
		}
	}

	tools := []map[string]any{}
	for _, collection := range []struct{ key, output string }{{"tools", "tools"}, {"assistantTools", "assistant_tools"}} {
		for index, tool := range asMapSlice(canvas[collection.key]) {
			stage := fmt.Sprintf("contributes.canvas.%s[%d]", collection.key, index)
			issueCount := len(issues)
			id := strings.TrimSpace(asString(tool["id"]))
			label := strings.TrimSpace(asString(tool["label"]))
			if !canvasContributionIDPattern.MatchString(id) || !strings.HasPrefix(id, namespace+".") {
				issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_ID_NAMESPACE", pluginID, stage+".id", "工具 ID 必须是带点的小写 ID，并使用插件命名空间 "+namespace))
			}
			if label == "" {
				issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_LABEL_MISSING", pluginID, stage+".label", "画布工具必须声明 label"))
			}
			capabilityID := strings.TrimSpace(asString(tool["capability_id"]))
			if capabilityID == "" {
				issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_CAPABILITY_MISSING", pluginID, stage+".capability_id", "画布工具必须声明 capability_id"))
			} else if !declaredCapabilities[capabilityID] {
				issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_CAPABILITY_UNDECLARED", pluginID, stage+".capability_id", "画布工具必须引用当前插件已声明的能力: "+capabilityID))
			}
			nodeDefinitionID := strings.TrimSpace(asString(tool["node_definition_id"]))
			if nodeDefinitionID == "" {
				nodeDefinitionID = strings.TrimSpace(asString(tool["nodeDefinitionId"]))
			}
			if nodeDefinitionID != "" && !validNodeIDs[nodeDefinitionID] && !builtinNodeIDs[nodeDefinitionID] {
				issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_NODE_REFERENCE", pluginID, stage+".node_definition_id", "画布工具引用了未知节点定义: "+nodeDefinitionID))
			}
			if previous, exists := toolIDs[id]; id != "" && exists {
				issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_ID_CONFLICT", pluginID, stage+".id", "工具 ID 与 "+previous+" 冲突"))
			}
			if id != "" && len(issues) == issueCount {
				toolIDs[id] = pluginID
				copy := cloneMapAny(tool)
				copy["plugin_id"] = pluginID
				copy["namespace"] = namespace
				copy["node_definition_id"] = nodeDefinitionID
				copy["collection"] = collection.output
				tools = append(tools, copy)
			}
		}
	}

	renderer := cloneAny(canvas["renderer"])
	rendererMap := asMap(canvas["renderer"])
	if entry := strings.TrimSpace(asString(rendererMap["entry"])); entry != "" {
		rendererPath, pathErr := workspaceFile(pluginRoot, entry)
		if pathErr != nil {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_RENDERER_UNSAFE", pluginID, "contributes.canvas.renderer.entry", "Renderer 必须位于插件包内"))
		} else if !fileExists(rendererPath) {
			issues = append(issues, canvasContributionIssue("CANVAS_CONTRIBUTION_RENDERER_MISSING", pluginID, "contributes.canvas.renderer.entry", "Renderer 文件不存在: "+entry))
		}
	}
	return map[string]any{
		"plugin_id": pluginID, "plugin_version": asString(manifest["version"]), "plugin_name": asString(manifest["name"]),
		"namespace": namespace, "nodes": nodes, "tools": tools, "renderer": renderer,
		"capabilities": sortedMapKeys(declaredCapabilities),
	}, issues
}

func canvasContributionPortKinds(node map[string]any, keys ...string) ([]string, bool) {
	var raw any
	found := false
	for _, key := range keys {
		if value, exists := node[key]; exists {
			raw = value
			found = true
			break
		}
	}
	if !found || raw == nil {
		return []string{"any"}, true
	}
	values := []any{}
	switch typed := raw.(type) {
	case []any:
		values = typed
	case []string:
		for _, value := range typed {
			values = append(values, value)
		}
	default:
		return nil, false
	}
	if len(values) == 0 {
		return []string{"any"}, true
	}
	out := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		kind := strings.TrimSpace(asString(value))
		if !canvasContributionDataTypes[kind] {
			return nil, false
		}
		if !seen[kind] {
			seen[kind] = true
			out = append(out, kind)
		}
	}
	return out, true
}

func sortedMapKeys(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sortStrings(out)
	return out
}

func builtinCanvasContributionRegistry() map[string]any {
	nodes := []map[string]any{}
	for _, node := range canvascontract.BuiltinNodeDefinitions() {
		nodes = append(nodes, map[string]any{
			"id": node.ID, "kind": node.Category, "label": node.Label, "capability_id": node.CapabilityID,
			"renderer": node.Renderer, "builtin": node.BuiltIn,
		})
	}
	tools := []map[string]any{}
	for _, tool := range canvascontract.BuiltinToolDefinitions() {
		tools = append(tools, map[string]any{
			"id": tool.ID, "label": tool.Label, "node_definition_id": tool.NodeDefinitionID,
			"capability_id": tool.CapabilityID, "builtin": tool.BuiltIn,
		})
	}
	return map[string]any{"nodes": nodes, "tools": tools}
}

func canvasContributionIssue(code, pluginID, stage, message string) map[string]any {
	return map[string]any{"code": code, "plugin_id": pluginID, "stage": stage, "message": message, "severity": "error"}
}

func safePluginRelativePath(value string) bool {
	if filepath.IsAbs(value) || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "\\") {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(value)))
	return clean != ".." && !strings.HasPrefix(clean, "../") && !strings.Contains(clean, "/../")
}
