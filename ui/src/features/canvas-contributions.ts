import type {CanvasCommandDefinition, CanvasCommandID} from './canvas-command-registry';

export const CANVAS_CONTRIBUTION_COMMAND_PREFIX = 'create.extension.';

export const CANVAS_CONTRIBUTION_NODE_KINDS = [
  'domain_ref',
  'artifact',
  'operation',
  'generator',
  'workflow',
  'annotation',
] as const;

export type CanvasContributionNodeKind = typeof CANVAS_CONTRIBUTION_NODE_KINDS[number];

export type CanvasContributionNode = {
  id: string;
  label: string;
  description: string;
  kind: CanvasContributionNodeKind;
  capabilityId: string;
  pluginId: string;
  pluginName: string;
  pluginVersion: string;
  namespace: string;
  inputKinds: string[];
  outputKinds: string[];
  renderer: Record<string, any>;
  toolId: string;
};

export type CanvasContributionTool = {
  id: string;
  label: string;
  description: string;
  capabilityId: string;
  nodeDefinitionId: string;
  collection: 'tools' | 'assistant_tools';
  pluginId: string;
  pluginName: string;
  namespace: string;
};

export type CanvasContributionIssue = {
  code: string;
  message: string;
  pluginId: string;
  stage: string;
};

export type CanvasContributionRegistry = {
  state: 'empty' | 'ready' | 'partial' | 'error' | 'idle';
  nodes: CanvasContributionNode[];
  tools: CanvasContributionTool[];
  issues: CanvasContributionIssue[];
  error: string;
};

function record(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

function items(value: unknown): any[] {
  return Array.isArray(value) ? value : [];
}

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

function textList(value: unknown): string[] {
  const values = items(value).map(text).filter(Boolean);
  return values.length ? Array.from(new Set(values)) : ['any'];
}

function nodeKind(value: unknown): CanvasContributionNodeKind | null {
  const kind = text(value) as CanvasContributionNodeKind;
  return CANVAS_CONTRIBUTION_NODE_KINDS.includes(kind) ? kind : null;
}

export function emptyCanvasContributionRegistry(): CanvasContributionRegistry {
  return {state: 'idle', nodes: [], tools: [], issues: [], error: ''};
}

export function normalizeCanvasContributionRegistry(value: unknown): CanvasContributionRegistry {
  const root = record(value);
  const nodes: CanvasContributionNode[] = [];
  const tools: CanvasContributionTool[] = [];
  const issues: CanvasContributionIssue[] = [];
  const seenNodeIDs = new Set<string>();
  for (const rawIssue of items(root.issues)) {
    const issue = record(rawIssue);
    if (!text(issue.code) && !text(issue.message)) continue;
    issues.push({
      code: text(issue.code) || 'CANVAS_CONTRIBUTION_ISSUE',
      message: text(issue.message) || '画布贡献未加载',
      pluginId: text(issue.plugin_id),
      stage: text(issue.stage),
    });
  }
  for (const rawItem of items(root.items)) {
    const item = record(rawItem);
    const pluginId = text(item.plugin_id);
    const pluginName = text(item.plugin_name) || pluginId || '应用插件';
    const pluginVersion = text(item.plugin_version);
    const namespace = text(item.namespace);
    const itemRenderer = record(item.renderer);
    const itemTools: CanvasContributionTool[] = [];
    for (const rawTool of items(item.tools)) {
      const tool = record(rawTool);
      const id = text(tool.id);
      const capabilityId = text(tool.capability_id);
      const nodeDefinitionId = text(tool.node_definition_id);
      if (!id || !capabilityId || !nodeDefinitionId) continue;
      itemTools.push({
        id,
        label: text(tool.label) || id,
        description: text(tool.description),
        capabilityId,
        nodeDefinitionId,
        collection: text(tool.collection) === 'assistant_tools' ? 'assistant_tools' : 'tools',
        pluginId,
        pluginName,
        namespace,
      });
    }
    tools.push(...itemTools);
    for (const rawNode of items(item.nodes)) {
      const node = record(rawNode);
      const id = text(node.id);
      const kind = nodeKind(node.kind);
      if (!id || !kind || seenNodeIDs.has(id)) continue;
      const capabilityId = text(node.capability_id);
      if (['operation', 'generator', 'workflow'].includes(kind) && !capabilityId) continue;
      const matchingTool = itemTools.find((tool) => tool.collection === 'tools' && tool.nodeDefinitionId === id);
      const description = text(node.description) || matchingTool?.description || `${pluginName} 提供的画布能力`;
      const renderer = {...itemRenderer, ...record(node.renderer)};
      seenNodeIDs.add(id);
      nodes.push({
        id,
        label: text(node.label) || matchingTool?.label || id,
        description,
        kind,
        capabilityId,
        pluginId,
        pluginName,
        pluginVersion,
        namespace,
        inputKinds: textList(node.input_kinds ?? node.inputKinds),
        outputKinds: textList(node.output_kinds ?? node.outputKinds),
        renderer,
        toolId: matchingTool?.id || '',
      });
    }
  }
  const stateText = text(root.state);
  const state: CanvasContributionRegistry['state'] = stateText === 'empty' || stateText === 'partial' || stateText === 'ready' || stateText === 'error'
    ? stateText
    : nodes.length ? 'ready' : 'idle';
  return {state, nodes, tools, issues, error: ''};
}

export function failedCanvasContributionRegistry(reason: unknown): CanvasContributionRegistry {
  return {
    state: 'error',
    nodes: [],
    tools: [],
    issues: [],
    error: reason instanceof Error ? reason.message : String(reason),
  };
}

export function canvasContributionCommands(registry: CanvasContributionRegistry): CanvasCommandDefinition[] {
  return registry.nodes.map((node) => ({
    id: `${CANVAS_CONTRIBUTION_COMMAND_PREFIX}${node.id}` as CanvasCommandID,
    label: node.label,
    description: `${node.pluginName} · ${node.capabilityId || node.kind}`,
    section: 'create',
    targets: ['canvas'],
    available: () => true,
  }));
}

export function canvasContributionNodeFromCommand(registry: CanvasContributionRegistry, commandID: string): CanvasContributionNode | null {
  if (!commandID.startsWith(CANVAS_CONTRIBUTION_COMMAND_PREFIX)) return null;
  const nodeID = commandID.slice(CANVAS_CONTRIBUTION_COMMAND_PREFIX.length);
  return registry.nodes.find((node) => node.id === nodeID) || null;
}

export function contributedCanvasNodePlan(definition: CanvasContributionNode, point: {x: number; y: number}, stamp: number) {
  const id = `${definition.kind}-extension-${stamp}`;
  const width = definition.kind === 'generator' ? 320 : definition.kind === 'workflow' ? 300 : 280;
  const height = definition.kind === 'generator' ? 220 : 180;
  const metadata = {
    node_definition_id: definition.id,
    title: definition.label,
    text: definition.description,
    plugin_id: definition.pluginId,
    plugin_name: definition.pluginName,
    plugin_namespace: definition.namespace,
    capability_id: definition.capabilityId,
    canvas_contribution: true,
  };
  const ports = definition.kind === 'annotation' ? [] : [
    ...definition.inputKinds.map((kind, index) => ({id: index ? `in-${index + 1}` : 'in', direction: 'input', data_type: kind})),
    ...definition.outputKinds.map((kind, index) => ({id: index ? `out-${index + 1}` : 'out', direction: 'output', data_type: kind})),
  ];
  return {
    id,
    node: {
      id,
      ref_type: definition.kind,
      ref_id: id,
      x: point.x,
      y: point.y,
      width,
      height,
      metadata,
      __v2: {
        id,
        kind: definition.kind,
        title: definition.label,
        x: point.x,
        y: point.y,
        width,
        height,
        ports,
        metadata,
      },
    },
  };
}
