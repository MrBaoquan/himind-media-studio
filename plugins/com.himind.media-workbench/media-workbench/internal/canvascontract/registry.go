package canvascontract

import (
	"fmt"
	"strings"
)

type NodeDefinition struct {
	ID           string
	Label        string
	Category     string
	BuiltIn      bool
	InputKinds   []string
	OutputKinds  []string
	CapabilityID string
	Renderer     string
}

type ToolDefinition struct {
	ID               string
	Label            string
	NodeDefinitionID string
	CapabilityID     string
	BuiltIn          bool
}

func BuiltinNodeDefinitions() []NodeDefinition {
	return []NodeDefinition{
		{ID: "domain_ref", Label: "业务引用", Category: "domain_ref", BuiltIn: true, OutputKinds: []string{"any"}, Renderer: "builtin"},
		{ID: "artifact", Label: "素材产物", Category: "artifact", BuiltIn: true, InputKinds: []string{"any"}, OutputKinds: []string{"image", "video", "audio", "text", "artifact"}, Renderer: "builtin"},
		{ID: "operation", Label: "处理", Category: "operation", BuiltIn: true, InputKinds: []string{"any"}, OutputKinds: []string{"image", "video", "audio", "artifact"}, CapabilityID: "media.workbench.visual.*", Renderer: "builtin"},
		{ID: "generator", Label: "生成", Category: "generator", BuiltIn: true, InputKinds: []string{"text", "image", "video", "audio"}, OutputKinds: []string{"image", "video", "audio", "text"}, CapabilityID: "media.*", Renderer: "builtin"},
		{ID: "workflow", Label: "工作流", Category: "workflow", BuiltIn: true, InputKinds: []string{"any"}, OutputKinds: []string{"any"}, CapabilityID: "workflow.*", Renderer: "builtin"},
		{ID: "annotation", Label: "注释", Category: "annotation", BuiltIn: true, OutputKinds: []string{"text"}, Renderer: "builtin"},
	}
}

func BuiltinToolDefinitions() []ToolDefinition {
	return []ToolDefinition{
		{ID: "canvas.add_node", Label: "添加节点", BuiltIn: true},
		{ID: "canvas.connect", Label: "连接节点", BuiltIn: true},
		{ID: "canvas.create_generation", Label: "创建生成节点", NodeDefinitionID: "generator", CapabilityID: "media.image.generate", BuiltIn: true},
		{ID: "canvas.create_processing", Label: "创建处理节点", NodeDefinitionID: "operation", CapabilityID: "media.workbench.visual.*", BuiltIn: true},
		{ID: "canvas.open_workflow", Label: "打开工作流", NodeDefinitionID: "workflow", CapabilityID: "workflow.*", BuiltIn: true},
	}
}

func ValidateBuiltinRegistry(nodes []NodeDefinition, tools []ToolDefinition) error {
	e := newValidationError()
	nodeIDs := map[string]bool{}
	for i, node := range nodes {
		if strings.TrimSpace(node.ID) == "" || strings.TrimSpace(node.Label) == "" {
			e.add("nodes[%d] requires id and label", i)
		}
		if nodeIDs[node.ID] {
			e.add("duplicate node definition %q", node.ID)
		}
		nodeIDs[node.ID] = true
		if !node.BuiltIn {
			e.add("node definition %q is not built-in; canvas node extensions are disabled in P0", node.ID)
		}
		if !nodeKinds[node.Category] {
			e.add("node definition %q has invalid category %q", node.ID, node.Category)
		}
		for _, kind := range append(append([]string{}, node.InputKinds...), node.OutputKinds...) {
			if !validDataType(kind) {
				e.add("node definition %q has invalid port kind %q", node.ID, kind)
			}
		}
	}
	toolIDs := map[string]bool{}
	for i, tool := range tools {
		if strings.TrimSpace(tool.ID) == "" || strings.TrimSpace(tool.Label) == "" {
			e.add("tools[%d] requires id and label", i)
		}
		if toolIDs[tool.ID] {
			e.add("duplicate tool definition %q", tool.ID)
		}
		toolIDs[tool.ID] = true
		if !tool.BuiltIn {
			e.add("tool definition %q is not built-in; canvas tool extensions are disabled in P0", tool.ID)
		}
		if tool.NodeDefinitionID != "" && !nodeIDs[tool.NodeDefinitionID] {
			e.add("tool %q references unknown node definition %q", tool.ID, tool.NodeDefinitionID)
		}
	}
	return e.err()
}

func RegistrySummary(nodes []NodeDefinition, tools []ToolDefinition) string {
	return fmt.Sprintf("builtin_nodes=%d builtin_tools=%d", len(nodes), len(tools))
}
