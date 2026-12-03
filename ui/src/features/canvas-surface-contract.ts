export type CanvasSurfaceID =
  | 'guided-form'
  | 'canvas-story'
  | 'canvas-free'
  | 'storyboard'
  | 'timeline'
  | 'delivery'
  | 'agent-assistant';

export type CanvasOwnerID =
  | 'creative-domain'
  | 'canvas-v2'
  | 'canvas-execution-plane'
  | 'timeline'
  | 'artifact-registry'
  | 'agent-runtime'
  | 'plugin-registry'
  | 'delivery-domain';

export const CANVAS_DATA_OWNERS = {
  businessFields: 'creative-domain',
  businessRelations: 'creative-domain',
  canvasLayout: 'canvas-v2',
  canvasTopology: 'canvas-v2',
  canvasLocalAnnotations: 'canvas-v2',
  nodeRunBindings: 'canvas-v2',
  derivedStoryEdges: 'creative-domain',
  timelineClips: 'timeline',
  artifacts: 'artifact-registry',
  agentRuns: 'agent-runtime',
  executionIdempotency: 'canvas-execution-plane',
  pluginCanvasContributions: 'plugin-registry',
  deliveryRules: 'delivery-domain',
} as const satisfies Record<string, CanvasOwnerID>;

export const CANVAS_SURFACE_WRITE_POLICY = {
  'guided-form': 'domain-command',
  'canvas-story': 'canvas-v2-action-plan',
  'canvas-free': 'canvas-v2-action-plan',
  storyboard: 'domain-command',
  timeline: 'timeline-command',
  delivery: 'delivery-command',
  'agent-assistant': 'proposal-only',
} as const satisfies Record<CanvasSurfaceID, string>;

export const CANVAS_V1_POLICY = {
  role: 'compatibility-migration-projection',
  readable: true,
  writable: false,
  migrationTarget: 'canvas-v2',
  migrationMode: 'one-time-idempotent',
} as const;

export const CANVAS_V2_NODE_KINDS = [
  'domain_ref',
  'artifact',
  'operation',
  'generator',
  'workflow',
  'annotation',
] as const;

export const CANVAS_V1_NODE_MAP = {
  script_beat: {kind: 'domain_ref', domainType: 'script_beat'},
  scene: {kind: 'domain_ref', domainType: 'scene'},
  shot: {kind: 'domain_ref', domainType: 'shot'},
  asset_anchor: {kind: 'domain_ref', domainType: 'asset_anchor'},
  research_source: {kind: 'domain_ref', domainType: 'research_source'},
  research_claim: {kind: 'domain_ref', domainType: 'research_claim'},
  source_manifest: {kind: 'domain_ref', domainType: 'source_manifest'},
  style_profile: {kind: 'domain_ref', domainType: 'style_profile'},
  style_audit: {kind: 'domain_ref', domainType: 'style_audit'},
  candidate: {kind: 'domain_ref', domainType: 'candidate'},
  note: {kind: 'annotation', nodeDefinitionID: 'note'},
  frame: {kind: 'annotation', nodeDefinitionID: 'frame'},
} as const;

export const CANVAS_AGENT_BOUNDARY = {
  owns: ['capability-invocation', 'workflow-run', 'artifact-reference', 'approval', 'credential-broker'],
  mustNotOwn: ['media-node-type', 'canvas-layout', 'canvas-topology', 'shot-semantics', 'delivery-rules'],
} as const;

export const CANVAS_EXECUTION_BOUNDARY = {
  agentOwns: ['capability-invocation', 'workflow-run', 'artifact-reference', 'approval', 'credential-broker'],
  canvasExecutionOwns: ['invocation-compilation', 'input-freeze', 'execution-idempotency', 'task-projection', 'artifact-output-binding', 'node-retry-state'],
  pluginRegistryOwns: ['canvas-node-definitions', 'canvas-tools', 'canvas-renderer-contributions', 'canvas-assistant-tools'],
  agentMustNotOwn: ['media-node-type', 'canvas-layout', 'canvas-topology', 'task-projection', 'workflow-instance-layout', 'plugin-renderer'],
} as const;

export const CANVAS_PLUGIN_CONTRIBUTION_KEYS = [
  'canvas.nodeDefinitions',
  'canvas.tools',
  'canvas.renderer',
  'canvas.assistantTools',
] as const;

export const CANVAS_EXECUTION_IDEMPOTENCY_KEY = 'plan_id+effect_key';
export const CANVAS_EXECUTION_TERMINAL_STATES = ['succeeded', 'failed', 'canceled'] as const;
export const CANVAS_STABLE_IDENTITIES = [
  'creative_id',
  'domain_ref.type+domain_ref.id',
  'artifact.artifact_id',
  'run.run_id',
  'canvas.node.id',
] as const;

