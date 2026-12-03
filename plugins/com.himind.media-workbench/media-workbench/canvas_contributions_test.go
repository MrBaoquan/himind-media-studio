package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCanvasContributionRegistryReadsNamespacedNodeAndTool(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, "plugins", "media-source")
	writeCanvasFixtureJSON(t, filepath.Join(root, "extensions.json"), map[string]any{
		"schema_version": 2,
		"extensions": []any{map[string]any{
			"type": "plugin", "id": "com.himind.media-source", "path": "plugins/media-source",
		}},
	})
	writeCanvasFixtureJSON(t, filepath.Join(pluginDir, "plugin.json"), map[string]any{
		"id": "com.himind.media-source", "name": "素材来源", "version": "0.2.0", "capability_namespace": "media.source",
		"capabilities": []any{map[string]any{"id": "media.source.search"}},
		"contributes": map[string]any{"canvas": map[string]any{
			"nodeDefinitions": []any{map[string]any{
				"id": "media.source.search-node", "label": "搜索素材", "kind": "generator",
				"capability_id": "media.source.search", "input_kinds": []any{"text"}, "output_kinds": []any{"artifact"},
			}},
			"tools": []any{map[string]any{
				"id": "media.source.search-tool", "label": "搜索素材",
				"node_definition_id": "media.source.search-node", "capability_id": "media.source.search",
			}},
			"renderer": map[string]any{"entry": "renderer.js"},
		}},
	})
	if err := os.WriteFile(filepath.Join(pluginDir, "renderer.js"), []byte("export default {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	result, rpcErr := canvasContributionRegistryCapability(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatalf("registry failed: %s", rpcErr.Message)
	}
	registry := asMap(result)
	if asString(registry["state"]) != "ready" {
		t.Fatalf("state = %q, issues = %#v", asString(registry["state"]), registry["issues"])
	}
	summary := asMap(registry["summary"])
	if numberValue(summary["plugin_count"]) != 1 || numberValue(summary["node_count"]) != 1 || numberValue(summary["tool_count"]) != 1 || numberValue(summary["issue_count"]) != 0 {
		t.Fatalf("unexpected summary: %#v", summary)
	}
	item := asMapSlice(registry["items"])[0]
	if asString(item["plugin_id"]) != "com.himind.media-source" || asString(item["namespace"]) != "media.source" {
		t.Fatalf("unexpected item: %#v", item)
	}
	node := asMapSlice(item["nodes"])[0]
	if asString(node["capability_id"]) != "media.source.search" || asString(node["kind"]) != "generator" {
		t.Fatalf("unexpected node: %#v", node)
	}
	inputKinds, ok := node["input_kinds"].([]string)
	if !ok || len(inputKinds) != 1 || inputKinds[0] != "text" {
		t.Fatalf("unexpected input kinds: %#v", node["input_kinds"])
	}
	tool := asMapSlice(item["tools"])[0]
	if asString(tool["node_definition_id"]) != "media.source.search-node" {
		t.Fatalf("unexpected tool: %#v", tool)
	}
	boundary := asMap(registry["boundary"])
	if boundary["agent_core_media_semantics"] != false || asString(boundary["execution"]) != "capability_broker" {
		t.Fatalf("boundary leak: %#v", boundary)
	}
	builtin := asMap(registry["builtin"])
	if len(asMapSlice(builtin["nodes"])) != 6 || len(asMapSlice(builtin["tools"])) != 5 {
		t.Fatalf("unexpected builtin registry: %#v", builtin)
	}
}

func TestCanvasContributionRegistryFailsClosed(t *testing.T) {
	tests := []struct {
		name         string
		namespace    string
		node         map[string]any
		renderer     map[string]any
		capabilities []any
		wantCode     string
	}{
		{
			name: "invalid namespace", namespace: "Media Source",
			capabilities: []any{map[string]any{"id": "media.source.search"}},
			node:         map[string]any{"id": "media.source.search-node", "label": "搜索素材", "kind": "generator", "capability_id": "media.source.search"},
			wantCode:     "CANVAS_CONTRIBUTION_NAMESPACE_INVALID",
		},
		{
			name: "invalid node kind", namespace: "media.source",
			capabilities: []any{map[string]any{"id": "media.source.search"}},
			node:         map[string]any{"id": "media.source.search-node", "label": "搜索素材", "kind": "media_search", "capability_id": "media.source.search"},
			wantCode:     "CANVAS_CONTRIBUTION_NODE_KIND",
		},
		{
			name: "undeclared capability", namespace: "media.source",
			capabilities: []any{map[string]any{"id": "media.source.list"}},
			node:         map[string]any{"id": "media.source.search-node", "label": "搜索素材", "kind": "generator", "capability_id": "media.source.search"},
			wantCode:     "CANVAS_CONTRIBUTION_CAPABILITY_UNDECLARED",
		},
		{
			name: "unsafe renderer", namespace: "media.source",
			capabilities: []any{map[string]any{"id": "media.source.search"}},
			node:         map[string]any{"id": "media.source.search-node", "label": "搜索素材", "kind": "generator", "capability_id": "media.source.search", "renderer": map[string]any{"entry": "../escape.js"}},
			wantCode:     "CANVAS_CONTRIBUTION_RENDERER_UNSAFE",
		},
		{
			name: "missing renderer", namespace: "media.source",
			capabilities: []any{map[string]any{"id": "media.source.search"}},
			node:         map[string]any{"id": "media.source.search-node", "label": "搜索素材", "kind": "generator", "capability_id": "media.source.search", "renderer": map[string]any{"entry": "renderer/missing.js"}},
			wantCode:     "CANVAS_CONTRIBUTION_RENDERER_MISSING",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := runCanvasContributionRegistry(t, []any{map[string]any{
				"type": "plugin", "id": "com.himind.test", "path": "plugins/test",
			}}, map[string]any{
				"id": "com.himind.test", "name": "测试插件", "version": "0.1.0", "capability_namespace": tc.namespace,
				"capabilities": tc.capabilities,
				"contributes": map[string]any{"canvas": map[string]any{
					"nodeDefinitions": []any{tc.node},
				}},
			})
			if asString(result["state"]) != "partial" {
				t.Fatalf("state = %q", asString(result["state"]))
			}
			if !containsCanvasIssue(result, tc.wantCode) {
				t.Fatalf("missing issue %s in %#v", tc.wantCode, result["issues"])
			}
			for _, item := range asMapSlice(result["items"]) {
				if len(asMapSlice(item["nodes"])) != 0 {
					t.Fatalf("invalid contribution was published: %#v", item)
				}
			}
		})
	}
}

func TestCanvasContributionRegistryRejectsDuplicateNodeIDs(t *testing.T) {
	root := t.TempDir()
	writeCanvasFixtureJSON(t, filepath.Join(root, "extensions.json"), map[string]any{
		"schema_version": 2,
		"extensions": []any{
			map[string]any{"type": "plugin", "id": "com.himind.one", "path": "plugins/one"},
			map[string]any{"type": "plugin", "id": "com.himind.two", "path": "plugins/two"},
		},
	})
	for _, name := range []string{"one", "two"} {
		pluginPath := filepath.Join(root, "plugins", name)
		writeCanvasFixtureJSON(t, filepath.Join(pluginPath, "plugin.json"), map[string]any{
			"id": "com.himind." + name, "name": name, "version": "0.1.0", "capability_namespace": "media.source",
			"capabilities": []any{map[string]any{"id": "media.source.search"}},
			"contributes": map[string]any{"canvas": map[string]any{
				"nodeDefinitions": []any{map[string]any{
					"id": "media.source.search-node", "label": "搜索素材", "kind": "generator", "capability_id": "media.source.search",
				}},
			}},
		})
	}
	result, rpcErr := canvasContributionRegistryCapability(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatalf("registry failed: %s", rpcErr.Message)
	}
	registry := asMap(result)
	if !containsCanvasIssue(registry, "CANVAS_CONTRIBUTION_ID_CONFLICT") {
		t.Fatalf("missing duplicate issue: %#v", registry["issues"])
	}
	summary := asMap(registry["summary"])
	if numberValue(summary["node_count"]) != 1 {
		t.Fatalf("duplicate node was published: %#v", summary)
	}
}

func TestCanvasContributionRegistryEmptyWorkspaceIsExplicit(t *testing.T) {
	result, rpcErr := canvasContributionRegistryCapability(requestInput{WorkspaceRoot: t.TempDir()})
	if rpcErr != nil {
		t.Fatalf("registry failed: %s", rpcErr.Message)
	}
	registry := asMap(result)
	if asString(registry["state"]) != "empty" {
		t.Fatalf("state = %q", asString(registry["state"]))
	}
	if len(asMapSlice(registry["items"])) != 0 || len(asMapSlice(registry["issues"])) != 0 {
		t.Fatalf("unexpected empty registry: %#v", registry)
	}
}

func runCanvasContributionRegistry(t *testing.T, extensions []any, manifest map[string]any) map[string]any {
	t.Helper()
	root := t.TempDir()
	writeCanvasFixtureJSON(t, filepath.Join(root, "extensions.json"), map[string]any{"schema_version": 2, "extensions": extensions})
	for _, extension := range asMapSlice(extensions) {
		pluginPath := asString(extension["path"])
		if pluginPath == "" {
			continue
		}
		writeCanvasFixtureJSON(t, filepath.Join(root, filepath.FromSlash(pluginPath), "plugin.json"), manifest)
	}
	result, rpcErr := canvasContributionRegistryCapability(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatalf("registry failed: %s", rpcErr.Message)
	}
	return asMap(result)
}

func containsCanvasIssue(result map[string]any, code string) bool {
	for _, issue := range asMapSlice(result["issues"]) {
		if asString(issue["code"]) == code {
			return true
		}
	}
	return false
}

func writeCanvasFixtureJSON(t *testing.T, path string, value any) {
	t.Helper()
	if err := writeJSON(path, value); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
func TestCanvasContributionSchemaDocumentsSupportedKeys(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(pluginRoot(), "schemas", "canvas-contribution.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("canvas contribution schema is invalid: %v", err)
	}
	properties := asMap(schema["properties"])
	for _, key := range []string{"nodeDefinitions", "tools", "assistantTools", "renderer"} {
		if _, ok := properties[key]; !ok {
			t.Errorf("schema is missing contributes.canvas.%s", key)
		}
	}
	definitions := asMap(schema["$defs"])
	if len(asMap(definitions["renderer"])) == 0 || len(asMap(definitions["tool"])) == 0 {
		t.Fatalf("schema is missing renderer/tool definitions: %#v", definitions)
	}
}
