package main

import (
	"sort"
	"strings"
)

type canvasRecipeLegacyContext struct {
	Operation  string
	SourcePath string
	ResultPath string
	Aspect     string
	Crop       map[string]any
}

type canvasRecipeGraph struct {
	Steps           []map[string]any
	WorkflowSteps   []map[string]any
	InputSlots      []map[string]any
	FixedContent    []map[string]any
	Outputs         []map[string]any
	Artifacts       []map[string]any
	Dependencies    []map[string]any
	Capabilities    []string
	TerminalStepIDs []string
	RunInput        map[string]any
	Blockers        []map[string]any
}

// buildCanvasRecipeGraph compiles a selected Canvas V2 subgraph into an
// application-owned DAG. The graph is validated before any workflow archive is
// written: unsupported execution semantics fail closed rather than producing a
// partially useful package.
func buildCanvasRecipeGraph(document map[string]any, requested []string, baseRunInput map[string]any, legacy canvasRecipeLegacyContext) canvasRecipeGraph {
	graph := canvasRecipeGraph{
		Steps: []map[string]any{}, WorkflowSteps: []map[string]any{},
		InputSlots: []map[string]any{}, FixedContent: []map[string]any{},
		Outputs: []map[string]any{}, Artifacts: []map[string]any{},
		Dependencies: []map[string]any{}, Capabilities: []string{},
		TerminalStepIDs: []string{}, RunInput: deepCloneAnyMap(baseRunInput),
		Blockers: []map[string]any{},
	}
	selected, blockers := selectedCanvasRecipeNodes(document, requested)
	graph.Blockers = append(graph.Blockers, blockers...)
	if len(graph.Blockers) > 0 {
		return graph
	}
	selectedSet := map[string]bool{}
	nodeByID := map[string]map[string]any{}
	for _, node := range selected {
		id := strings.TrimSpace(asString(node["id"]))
		selectedSet[id] = true
		nodeByID[id] = node
	}
	edges := selectedCanvasExecutionEdges(document, selectedSet)
	if cycle := canvasExecutionCycle(nodeByID, edges); len(cycle) > 0 {
		graph.Blockers = append(graph.Blockers, issue("CANVAS_RECIPE_CYCLE", "edges", "选中生产链包含环："+strings.Join(cycle, " → "), "打断环或拆分工作流"))
		return graph
	}

	executableNodes := make([]map[string]any, 0)
	stepIDByNode := map[string]string{}
	for _, node := range selected {
		if !canvasExecutableNodeKind(asString(node["kind"])) {
			continue
		}
		nodeID := strings.TrimSpace(asString(node["id"]))
		meta := asMap(node["metadata"])
		capabilityID := strings.TrimSpace(asString(meta["capability_id"]))
		if capabilityID == "" {
			graph.Blockers = append(graph.Blockers, issue("CANVAS_RECIPE_STEP_CAPABILITY_MISSING", "nodes."+nodeID+".metadata.capability_id", "执行节点没有声明 capability_id", "为该节点选择应用层能力"))
			continue
		}
		stepID := canvasRecipeStepID(nodeID)
		if previous, exists := stepIDByNode[nodeID]; exists {
			graph.Blockers = append(graph.Blockers, issue("CANVAS_RECIPE_STEP_DUPLICATE", "nodes."+nodeID, "节点生成了重复步骤 ID: "+previous, "检查节点 ID 或节点定义"))
			continue
		}
		stepIDByNode[nodeID] = stepID
		executableNodes = append(executableNodes, node)
		graph.Capabilities = append(graph.Capabilities, capabilityID)
	}
	if len(executableNodes) == 0 {
		graph.Blockers = append(graph.Blockers, issue("CANVAS_RECIPE_NO_EXECUTABLE_NODE", "selected_node_ids", "选中生产链没有可执行节点", "选择包含 operation/generator/workflow capability 的子图"))
		return graph
	}

	incoming := map[string][]map[string]any{}
	outgoing := map[string][]map[string]any{}
	for _, edge := range edges {
		incoming[asString(edge["target_node_id"])] = append(incoming[asString(edge["target_node_id"])], edge)
		outgoing[asString(edge["source_node_id"])] = append(outgoing[asString(edge["source_node_id"])], edge)
	}
	for targetID, targetEdges := range incoming {
		byPort := map[string]int{}
		for _, edge := range targetEdges {
			portID := firstNonEmpty(asString(edge["target_port_id"]), "in")
			byPort[portID]++
			if byPort[portID] > 1 {
				graph.Blockers = append(graph.Blockers, issue("CANVAS_RECIPE_INPUT_AMBIGUOUS", "nodes."+targetID+".ports."+portID, "同一输入端口存在多条生产边", "只保留一条数据来源或插入合并节点"))
			}
		}
	}
	if len(graph.Blockers) > 0 {
		graph.Blockers = dedupeCanvasRecipeBlockers(graph.Blockers)
		return graph
	}
	upstreamByNode := map[string][]string{}
	for _, node := range executableNodes {
		nodeID := asString(node["id"])
		upstreamByNode[nodeID] = upstreamCanvasExecutableNodes(nodeID, nodeByID, incoming, stepIDByNode)
	}

	for _, node := range executableNodes {
		nodeID := asString(node["id"])
		stepID := stepIDByNode[nodeID]
		meta := asMap(node["metadata"])
		capabilityID := asString(meta["capability_id"])
		title := firstNonEmpty(asString(meta["title"]), asString(node["title"]), "画布执行步骤")
		inputTemplate := map[string]any{}
		for key, value := range asMap(meta["fixed_inputs"]) {
			inputTemplate[key] = cloneAny(value)
		}
		for key, value := range asMap(meta["input_template"]) {
			inputTemplate[key] = cloneAny(value)
		}
		if len(inputTemplate) == 0 && capabilityID == legacy.Operation {
			inputTemplate = canvasRecipeLegacyInputTemplate(meta, legacy)
		}
		bindings := asMap(meta["input_bindings"])
		dependencyIDs := append([]string{}, upstreamByNode[nodeID]...)
		sort.Strings(dependencyIDs)
		dependsOn := make([]any, 0, len(dependencyIDs))
		for _, upstreamNodeID := range dependencyIDs {
			if step := stepIDByNode[upstreamNodeID]; step != "" {
				dependsOn = append(dependsOn, step)
			}
		}
		dependsOn = uniqueAnyStrings(dependsOn)
		for _, edge := range incoming[nodeID] {
			sourceID := asString(edge["source_node_id"])
			sourceNode := nodeByID[sourceID]
			targetPortID := asString(edge["target_port_id"])
			if targetPortID == "" {
				targetPortID = "in"
			}
			bindingKey := firstNonEmpty(asString(bindings[targetPortID]), targetPortID)
			if sourceID != "" && stepIDByNode[sourceID] != "" {
				continue
			}
			upstream := upstreamCanvasExecutableNodes(sourceID, nodeByID, incoming, stepIDByNode)
			if len(upstream) > 0 {
				continue
			}
			fixed, fixedValue := canvasRecipeFixedSource(sourceNode)
			if fixed {
				graph.FixedContent = appendCanvasRecipeFixedContent(graph.FixedContent, sourceID, sourceNode)
				if _, exists := inputTemplate[bindingKey]; !exists {
					inputTemplate[bindingKey] = fixedValue
				}
				continue
			}
			slotID := canvasRecipeInputSlotID(sourceID, nodeID, targetPortID)
			required := canvasRecipePortRequired(node, targetPortID)
			slot := map[string]any{
				"id": slotID, "label": canvasRecipeInputLabel(sourceNode, node, targetPortID),
				"data_type": canvasRecipeEdgeDataType(edge), "required": required,
				"source_node_id": sourceID, "target_node_id": nodeID, "target_port_id": targetPortID,
			}
			graph.InputSlots = append(graph.InputSlots, slot)
			if _, exists := inputTemplate[bindingKey]; !exists {
				inputTemplate[bindingKey] = "input." + slotID
			}
			if value := canvasRecipeSourceDefault(sourceNode); value != nil {
				if _, exists := graph.RunInput[slotID]; !exists {
					graph.RunInput[slotID] = value
				}
			}
		}
		if missing := canvasRecipeMissingRequiredInputs(node, incoming[nodeID], inputTemplate, bindings); len(missing) > 0 {
			graph.Blockers = append(graph.Blockers, issue("CANVAS_RECIPE_INPUT_MISSING", "nodes."+nodeID, "缺少必需输入："+strings.Join(missing, "、"), "连接输入、固定素材或配置输入槽"))
		}
		recipeStep := map[string]any{
			"id": stepID, "title": title, "kind": "capability", "node_id": nodeID,
			"capability_id": capabilityID, "execution_mode": "sync",
			"risk_level":        firstNonEmpty(asString(meta["risk_level"]), "local_write"),
			"approval_required": boolValue(meta["approval_required"]),
			"depends_on":        dependsOn, "input_bindings": bindings,
		}
		workflowStep := map[string]any{
			"id": stepID, "title": title, "kind": "capability", "capability_id": capabilityID,
			"execution_mode": "sync", "risk_level": firstNonEmpty(asString(meta["risk_level"]), "local_write"),
			"approval_required": boolValue(meta["approval_required"]),
			"depends_on":        dependsOn, "input": inputTemplate,
		}
		graph.Steps = append(graph.Steps, recipeStep)
		graph.WorkflowSteps = append(graph.WorkflowSteps, workflowStep)
	}

	if len(graph.Blockers) > 0 {
		graph.Blockers = dedupeCanvasRecipeBlockers(graph.Blockers)
		return graph
	}
	for _, edge := range edges {
		if blocker := validateCanvasRecipeEdge(edge, nodeByID); blocker != nil {
			graph.Blockers = append(graph.Blockers, blocker)
		}
		dependency := map[string]any{
			"edge_id": asString(edge["id"]), "source_node_id": asString(edge["source_node_id"]),
			"source_port_id": firstNonEmpty(asString(edge["source_port_id"]), "out"),
			"target_node_id": asString(edge["target_node_id"]),
			"target_port_id": firstNonEmpty(asString(edge["target_port_id"]), "in"),
			"data_type":      canvasRecipeEdgeDataType(edge), "relation": asString(edge["relation"]),
		}
		if stepID := stepIDByNode[asString(edge["source_node_id"])]; stepID != "" {
			dependency["source_step_id"] = stepID
		}
		if stepID := stepIDByNode[asString(edge["target_node_id"])]; stepID != "" {
			dependency["target_step_id"] = stepID
		}
		graph.Dependencies = append(graph.Dependencies, dependency)
	}
	graph.Steps = orderCanvasRecipeSteps(graph.Steps)
	graph.WorkflowSteps = orderCanvasRecipeWorkflowSteps(graph.WorkflowSteps)
	graph.Capabilities = uniqueStrings(graph.Capabilities)
	graph.Artifacts, graph.Outputs, graph.TerminalStepIDs, blockers = buildCanvasRecipeOutputs(selected, executableNodes, outgoing, stepIDByNode)
	graph.Blockers = append(graph.Blockers, blockers...)
	if len(graph.Blockers) > 0 {
		graph.Blockers = dedupeCanvasRecipeBlockers(graph.Blockers)
	}
	return graph
}
func selectedCanvasRecipeNodes(document map[string]any, requested []string) ([]map[string]any, []map[string]any) {
	nodes := asMapSlice(document["nodes"])
	blockers := []map[string]any{}
	if len(requested) == 0 {
		return nodes, blockers
	}
	wanted := map[string]bool{}
	for _, value := range requested {
		id := strings.TrimSpace(value)
		if id == "" || wanted[id] {
			blockers = append(blockers, issue("CANVAS_RECIPE_NODE_ID_INVALID", "selected_node_ids", "选中节点 ID 为空或重复："+id, "重新选择画布节点"))
			continue
		}
		wanted[id] = true
	}
	available := map[string]bool{}
	out := make([]map[string]any, 0, len(requested))
	for _, node := range nodes {
		id := strings.TrimSpace(asString(node["id"]))
		available[id] = true
		if wanted[id] {
			out = append(out, node)
		}
	}
	for id := range wanted {
		if !available[id] {
			blockers = append(blockers, issue("CANVAS_RECIPE_NODE_NOT_FOUND", "selected_node_ids", "选中节点不存在："+id, "刷新画布后重新选择"))
		}
	}
	return out, blockers
}

func selectedCanvasExecutionEdges(document map[string]any, selected map[string]bool) []map[string]any {
	out := []map[string]any{}
	for _, edge := range asMapSlice(document["edges"]) {
		sourceID := strings.TrimSpace(asString(edge["source_node_id"]))
		targetID := strings.TrimSpace(asString(edge["target_node_id"]))
		if targetID == "" || !selected[targetID] {
			continue
		}
		if sourceID != "" && !selected[sourceID] {
			if canvasRecipeExecutionRelation(edge) {
				out = append(out, edge)
			}
			continue
		}
		if selected[sourceID] && canvasRecipeExecutionRelation(edge) {
			out = append(out, edge)
		}
	}
	return out
}

func canvasRecipeExecutionRelation(edge map[string]any) bool {
	metadata := asMap(edge["metadata"])
	if boolValue(metadata["execution_dependency"]) {
		return true
	}
	switch asString(edge["relation"]) {
	case "derivation", "dependency", "pipeline", "data", "source_for":
		return true
	default:
		return false
	}
}

func canvasExecutionCycle(nodes map[string]map[string]any, edges []map[string]any) []string {
	adj := map[string][]string{}
	for _, edge := range edges {
		source := asString(edge["source_node_id"])
		target := asString(edge["target_node_id"])
		if nodes[source] != nil && nodes[target] != nil {
			adj[source] = append(adj[source], target)
		}
	}
	for id := range adj {
		sort.Strings(adj[id])
	}
	state := map[string]int{}
	path := []string{}
	var visit func(string) []string
	visit = func(id string) []string {
		if state[id] == 1 {
			index := 0
			for index < len(path) && path[index] != id {
				index++
			}
			cycle := append([]string{}, path[index:]...)
			return append(cycle, id)
		}
		if state[id] == 2 {
			return nil
		}
		state[id] = 1
		path = append(path, id)
		for _, target := range adj[id] {
			if cycle := visit(target); len(cycle) > 0 {
				return cycle
			}
		}
		path = path[:len(path)-1]
		state[id] = 2
		return nil
	}
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if cycle := visit(id); len(cycle) > 0 {
			return cycle
		}
	}
	return nil
}

func canvasExecutableNodeKind(kind string) bool {
	return kind == "operation" || kind == "generator" || kind == "workflow"
}

func canvasRecipeStepID(nodeID string) string {
	clean := strings.Map(func(char rune) rune {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_' {
			return char
		}
		return '-'
	}, strings.TrimSpace(nodeID))
	clean = strings.Trim(clean, "-")
	if clean == "" {
		clean = shortHash(nodeID)
	}
	return "CANVAS-" + strings.ToUpper(clean)
}

func upstreamCanvasExecutableNodes(nodeID string, nodes map[string]map[string]any, incoming map[string][]map[string]any, stepIDByNode map[string]string) []string {
	found := map[string]bool{}
	var visit func(string)
	visit = func(current string) {
		for _, edge := range incoming[current] {
			source := asString(edge["source_node_id"])
			if source == "" {
				continue
			}
			if stepIDByNode[source] != "" {
				found[source] = true
				continue
			}
			if nodes[source] != nil {
				visit(source)
			}
		}
	}
	visit(nodeID)
	out := make([]string, 0, len(found))
	for id := range found {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func canvasRecipeLegacyInputTemplate(meta map[string]any, legacy canvasRecipeLegacyContext) map[string]any {
	input := map[string]any{
		"workspace_root": "input.workspace_root",
		"project_id":     "input.project_id",
		"source_path":    "input.source_path",
		"output_path":    "input.output_path",
		"artifact_id":    "input.artifact_id",
	}
	if legacy.SourcePath == "" {
		delete(input, "source_path")
	}
	if legacy.ResultPath != "" {
		input["output_path"] = "input.output_path"
	}
	if legacy.Aspect != "" || asString(meta["aspect"]) != "" {
		input["aspect"] = "input.aspect"
	}
	if legacy.Crop != nil {
		input["crop"] = "input.crop"
	}
	return input
}

func canvasRecipeFixedSource(node map[string]any) (bool, any) {
	if len(node) == 0 {
		return false, nil
	}
	meta := asMap(node["metadata"])
	if boolValue(meta["input_slot"]) {
		return false, nil
	}
	if value, ok := meta["template_value"]; ok {
		return true, cloneAny(value)
	}
	if fixed := asMap(meta["fixed_content"]); len(fixed) > 0 {
		if value, ok := fixed["value"]; ok {
			return true, cloneAny(value)
		}
		return true, cloneAny(fixed)
	}
	if asString(node["kind"]) == "artifact" {
		ref := asMap(node["artifact_ref"])
		if uri := firstNonEmpty(asString(ref["uri"]), asString(ref["path"])); uri != "" {
			return true, uri
		}
	}
	if asString(node["kind"]) == "annotation" && boolValue(meta["include_in_template"]) {
		return true, asString(meta["text"])
	}
	return false, nil
}

func appendCanvasRecipeFixedContent(items []map[string]any, nodeID string, node map[string]any) []map[string]any {
	for _, item := range items {
		if asString(item["node_id"]) == nodeID {
			return items
		}
	}
	meta := asMap(node["metadata"])
	item := map[string]any{
		"node_id": nodeID, "kind": asString(node["kind"]), "role": asString(meta["role"]),
		"title": firstNonEmpty(asString(meta["title"]), asString(node["title"]), nodeID),
	}
	if ref := asMap(node["artifact_ref"]); len(ref) > 0 {
		item["artifact_ref"] = cloneAny(ref)
	}
	if ref := asMap(node["domain_ref"]); len(ref) > 0 {
		item["domain_ref"] = cloneAny(ref)
	}
	if value, exists := meta["template_value"]; exists {
		item["template_value"] = cloneAny(value)
	}
	if fixed := asMap(meta["fixed_content"]); len(fixed) > 0 {
		item["fixed_content"] = cloneAny(fixed)
	}
	return append(items, item)
}

func canvasRecipeInputSlotID(sourceNodeID, targetNodeID, portID string) string {
	return "input-" + shortHash(sourceNodeID+"|"+targetNodeID+"|"+portID)
}

func canvasRecipePortRequired(node map[string]any, portID string) bool {
	port := canvasRecipePort(node, portID, "input")
	if len(port) > 0 {
		if _, exists := port["required"]; exists {
			return boolValue(port["required"])
		}
	}
	return boolValue(asMap(node["metadata"])["require_inputs"])
}

func canvasRecipeInputLabel(sourceNode, targetNode map[string]any, portID string) string {
	sourceLabel := firstNonEmpty(asString(asMap(sourceNode["metadata"])["title"]), asString(sourceNode["title"]), asString(sourceNode["id"]))
	targetLabel := firstNonEmpty(asString(asMap(targetNode["metadata"])["title"]), asString(targetNode["title"]), asString(targetNode["id"]))
	return strings.TrimSpace(firstNonEmpty(sourceLabel+" → "+targetLabel, targetLabel+"."+portID))
}

func canvasRecipeEdgeDataType(edge map[string]any) string {
	return firstNonEmpty(asString(edge["data_type"]), asString(asMap(edge["metadata"])["data_type"]), "any")
}

func canvasRecipeSourceDefault(node map[string]any) any {
	if len(node) == 0 {
		return nil
	}
	meta := asMap(node["metadata"])
	if value, ok := meta["template_value"]; ok {
		return cloneAny(value)
	}
	if fixed := asMap(meta["fixed_content"]); len(fixed) > 0 {
		if value, ok := fixed["value"]; ok {
			return cloneAny(value)
		}
	}
	if asString(node["kind"]) == "artifact" {
		return firstNonEmpty(asString(asMap(node["artifact_ref"])["uri"]), asString(asMap(node["artifact_ref"])["artifact_id"]))
	}
	if asString(node["kind"]) == "domain_ref" {
		return firstNonEmpty(asString(asMap(node["domain_ref"])["id"]), asString(meta["default"]), asString(meta["title"]))
	}
	return nil
}

func canvasRecipeMissingRequiredInputs(node map[string]any, incoming []map[string]any, input map[string]any, bindings map[string]any) []string {
	ports := asMapSlice(node["ports"])
	missing := []string{}
	for _, port := range ports {
		if asString(port["direction"]) != "input" || !boolValue(port["required"]) {
			continue
		}
		portID := asString(port["id"])
		connected := false
		for _, edge := range incoming {
			if firstNonEmpty(asString(edge["target_port_id"]), "in") == portID {
				connected = true
				break
			}
		}
		bindingKey := firstNonEmpty(asString(bindings[portID]), portID)
		if _, exists := input[bindingKey]; exists {
			connected = true
		}
		if !connected {
			missing = append(missing, portID)
		}
	}
	return missing
}

func validateCanvasRecipeEdge(edge map[string]any, nodes map[string]map[string]any) map[string]any {
	sourceID := asString(edge["source_node_id"])
	targetID := asString(edge["target_node_id"])
	target := nodes[targetID]
	if len(target) == 0 {
		return issue("CANVAS_RECIPE_EDGE_TARGET_MISSING", "edges."+asString(edge["id"]), "生产边目标节点不存在："+targetID, "删除无效连线")
	}
	targetPortID := firstNonEmpty(asString(edge["target_port_id"]), "in")
	targetPort := canvasRecipePort(target, targetPortID, "input")
	if len(targetPort) == 0 {
		return issue("CANVAS_RECIPE_PORT_MISSING", "edges."+asString(edge["id"])+".target_port_id", "目标节点没有输入端口："+targetPortID, "修复节点端口或重新连线")
	}
	source := nodes[sourceID]
	if len(source) == 0 {
		return nil
	}
	sourcePortID := firstNonEmpty(asString(edge["source_port_id"]), "out")
	sourcePort := canvasRecipePort(source, sourcePortID, "output")
	if len(sourcePort) == 0 {
		return issue("CANVAS_RECIPE_PORT_MISSING", "edges."+asString(edge["id"])+".source_port_id", "来源节点没有输出端口："+sourcePortID, "修复节点端口或重新连线")
	}
	sourceType := firstNonEmpty(asString(sourcePort["data_type"]), "any")
	targetType := firstNonEmpty(asString(targetPort["data_type"]), "any")
	if !canvasRecipeTypesCompatible(sourceType, targetType) {
		return issue("CANVAS_RECIPE_TYPE_MISMATCH", "edges."+asString(edge["id"]), "端口类型不兼容："+sourceType+" → "+targetType, "插入转换节点或修改端口类型")
	}
	return nil
}
func canvasRecipePort(node map[string]any, portID, direction string) map[string]any {
	for _, port := range asMapSlice(node["ports"]) {
		if asString(port["id"]) == portID && asString(port["direction"]) == direction {
			return port
		}
	}
	return nil
}

func canvasRecipeTypesCompatible(sourceType, targetType string) bool {
	sourceType = firstNonEmpty(sourceType, "any")
	targetType = firstNonEmpty(targetType, "any")
	return sourceType == "any" || targetType == "any" || sourceType == "artifact" || targetType == "artifact" || sourceType == targetType
}

func orderCanvasRecipeSteps(steps []map[string]any) []map[string]any {
	return orderCanvasRecipeStepMaps(steps)
}

func orderCanvasRecipeWorkflowSteps(steps []map[string]any) []map[string]any {
	return orderCanvasRecipeStepMaps(steps)
}

func orderCanvasRecipeStepMaps(steps []map[string]any) []map[string]any {
	byID := map[string]map[string]any{}
	indegree := map[string]int{}
	children := map[string][]string{}
	for _, step := range steps {
		id := asString(step["id"])
		byID[id] = step
		indegree[id] = 0
	}
	for _, step := range steps {
		id := asString(step["id"])
		for _, dependency := range anyStringSlice(step["depends_on"]) {
			if byID[dependency] == nil {
				continue
			}
			children[dependency] = append(children[dependency], id)
			indegree[id]++
		}
	}
	ready := []string{}
	for id, count := range indegree {
		if count == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)
	out := make([]map[string]any, 0, len(steps))
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		out = append(out, byID[id])
		next := append([]string{}, children[id]...)
		sort.Strings(next)
		for _, child := range next {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
				sort.Strings(ready)
			}
		}
	}
	if len(out) < len(steps) {
		placed := map[string]bool{}
		for _, step := range out {
			placed[asString(step["id"])] = true
		}
		ids := make([]string, 0, len(byID))
		for id := range byID {
			if !placed[id] {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			out = append(out, byID[id])
		}
	}
	return out
}

func buildCanvasRecipeOutputs(selected, executable []map[string]any, outgoing map[string][]map[string]any, stepIDByNode map[string]string) ([]map[string]any, []map[string]any, []string, []map[string]any) {
	blockers := []map[string]any{}
	artifacts := []map[string]any{}
	outputs := []map[string]any{}
	artifactIDs := map[string]bool{}
	incoming := map[string][]map[string]any{}
	nodeByID := map[string]map[string]any{}
	for _, node := range selected {
		nodeByID[asString(node["id"])] = node
	}
	for _, edges := range outgoing {
		for _, edge := range edges {
			target := asString(edge["target_node_id"])
			incoming[target] = append(incoming[target], edge)
		}
	}
	terminalSteps := []string{}
	for _, node := range executable {
		nodeID := asString(node["id"])
		if !hasDownstreamExecutable(nodeID, outgoing, stepIDByNode) {
			terminalSteps = append(terminalSteps, stepIDByNode[nodeID])
			for _, port := range asMapSlice(node["ports"]) {
				if asString(port["direction"]) != "output" {
					continue
				}
				portID := asString(port["id"])
				artifactID := "artifact-" + strings.ToLower(stepIDByNode[nodeID]) + "-" + shortHash(portID)
				if artifactIDs[artifactID] {
					continue
				}
				artifactIDs[artifactID] = true
				artifacts = append(artifacts, map[string]any{
					"id": artifactID, "artifact_type": canvasArtifactTypeForDataType(asString(port["data_type"])),
					"name":     firstNonEmpty(asString(asMap(node["metadata"])["title"]), nodeID) + " · " + portID,
					"required": true,
				})
			}
		}
	}
	sort.Strings(terminalSteps)

	artifactOutputs := []map[string]any{}
	for _, node := range selected {
		if asString(node["kind"]) != "artifact" {
			continue
		}
		nodeID := asString(node["id"])
		if hasDownstreamExecutable(nodeID, outgoing, stepIDByNode) {
			continue
		}
		upstream := upstreamCanvasExecutableNodes(nodeID, nodeByID, incoming, stepIDByNode)
		role := asString(asMap(node["metadata"])["role"])
		explicitOutput := role == "shot-result" || role == "result" || role == "output" || role == "canvas-result"
		if len(upstream) == 0 && !explicitOutput {
			continue
		}
		artifactOutputs = append(artifactOutputs, node)
	}
	if len(artifactOutputs) > 1 {
		keys := map[string]bool{}
		for _, node := range artifactOutputs {
			key := strings.TrimSpace(asString(asMap(node["metadata"])["output_key"]))
			if key == "" {
				blockers = append(blockers, issue("CANVAS_RECIPE_OUTPUT_AMBIGUOUS", "outputs", "多个结果节点需要分别声明 output_key", "为每个输出节点设置唯一 output_key"))
			} else if keys[key] {
				blockers = append(blockers, issue("CANVAS_RECIPE_OUTPUT_DUPLICATE", "outputs", "输出标识重复："+key, "为输出节点设置唯一 output_key"))
			}
			keys[key] = true
		}
	}
	if len(artifactOutputs) > 0 {
		for _, node := range artifactOutputs {
			nodeID := asString(node["id"])
			meta := asMap(node["metadata"])
			key := strings.TrimSpace(asString(meta["output_key"]))
			if key == "" {
				if len(artifactOutputs) == 1 {
					key = "canvas-result"
				} else {
					key = nodeID
				}
			}
			dataType := canvasArtifactOutputDataType(node)
			artifactID := "artifact-output-" + shortHash(key+"|"+nodeID)
			artifactIDs[artifactID] = true
			outputs = append(outputs, map[string]any{
				"id": key, "node_id": nodeID, "port_id": firstNonEmpty(asString(meta["output_port_id"]), "in"),
				"artifact_id": artifactID, "data_type": dataType, "required": true,
				"label": firstNonEmpty(asString(meta["title"]), asString(node["title"]), key),
			})
			artifacts = append(artifacts, map[string]any{
				"id": artifactID, "artifact_type": canvasArtifactTypeForDataType(dataType),
				"name": firstNonEmpty(asString(meta["title"]), asString(node["title"]), key), "required": true,
			})
		}
	} else {
		terminalExec := []map[string]any{}
		for _, node := range executable {
			if !hasDownstreamExecutable(asString(node["id"]), outgoing, stepIDByNode) {
				terminalExec = append(terminalExec, node)
			}
		}
		if len(terminalExec) > 1 {
			for _, node := range terminalExec {
				if strings.TrimSpace(asString(asMap(node["metadata"])["output_key"])) == "" {
					blockers = append(blockers, issue("CANVAS_RECIPE_OUTPUT_AMBIGUOUS", "outputs", "多个末端步骤需要分别声明 output_key", "为末端执行节点设置唯一 output_key"))
				}
			}
		}
		for _, node := range terminalExec {
			nodeID := asString(node["id"])
			meta := asMap(node["metadata"])
			stepID := stepIDByNode[nodeID]
			ports := []map[string]any{}
			for _, port := range asMapSlice(node["ports"]) {
				if asString(port["direction"]) == "output" {
					ports = append(ports, port)
				}
			}
			for _, port := range ports {
				portID := asString(port["id"])
				key := strings.TrimSpace(asString(meta["output_key"]))
				if key == "" {
					key = strings.ToLower(stepID) + "-" + portID
				} else if len(ports) > 1 {
					key = key + "-" + portID
				}
				dataType := firstNonEmpty(asString(port["data_type"]), "any")
				artifactID := "artifact-" + strings.ToLower(stepID) + "-" + shortHash(portID)
				outputs = append(outputs, map[string]any{
					"id": key, "node_id": nodeID, "port_id": portID, "artifact_id": artifactID,
					"data_type": dataType, "required": true,
					"label": firstNonEmpty(asString(meta["title"]), asString(node["title"]), key),
				})
			}
		}
	}
	if len(outputs) == 0 {
		blockers = append(blockers, issue("CANVAS_RECIPE_OUTPUT_MISSING", "outputs", "选中生产链没有可识别输出", "连接一个结果节点或为末端步骤声明输出端口"))
	}
	return artifacts, outputs, terminalSteps, blockers
}

func hasDownstreamExecutable(nodeID string, outgoing map[string][]map[string]any, stepIDByNode map[string]string) bool {
	for _, edge := range outgoing[nodeID] {
		target := asString(edge["target_node_id"])
		if stepIDByNode[target] != "" {
			return true
		}
		if hasDownstreamExecutable(target, outgoing, stepIDByNode) {
			return true
		}
	}
	return false
}

func canvasArtifactOutputDataType(node map[string]any) string {
	meta := asMap(node["metadata"])
	if value := strings.TrimSpace(asString(meta["data_type"])); value != "" {
		return value
	}
	mime := asString(asMap(node["artifact_ref"])["mime_type"])
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	case strings.HasPrefix(mime, "audio/"):
		return "audio"
	case strings.HasPrefix(mime, "text/"):
		return "text"
	}
	for _, port := range asMapSlice(node["ports"]) {
		if asString(port["direction"]) == "input" {
			return firstNonEmpty(asString(port["data_type"]), "artifact")
		}
	}
	return "artifact"
}

func canvasArtifactTypeForDataType(dataType string) string {
	switch firstNonEmpty(dataType, "artifact") {
	case "image", "video", "audio", "text":
		return dataType
	case "json":
		return "text"
	default:
		return "artifact"
	}
}

func boolValue(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	default:
		return false
	}
}

func anyStringSlice(value any) []string {
	switch typed := value.(type) {
	case []string:
		return append([]string{}, typed...)
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(asString(item)); text != "" {
				out = append(out, text)
			}
		}
		return out
	default:
		return nil
	}
}

func uniqueAnyStrings(values []any) []any {
	seen := map[string]bool{}
	out := make([]any, 0, len(values))
	for _, value := range values {
		text := strings.TrimSpace(asString(value))
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		out = append(out, text)
	}
	return out
}

func dedupeCanvasRecipeBlockers(blockers []map[string]any) []map[string]any {
	seen := map[string]bool{}
	out := make([]map[string]any, 0, len(blockers))
	for _, blocker := range blockers {
		key := asString(blocker["code"]) + "|" + asString(blocker["stage"]) + "|" + asString(blocker["message"])
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, blocker)
	}
	return out
}

func cloneAny(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return deepCloneAnyMap(typed)
	case []any:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = cloneAny(item)
		}
		return out
	case []map[string]any:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = deepCloneAnyMap(item)
		}
		return out
	default:
		return typed
	}
}
