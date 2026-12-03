export type CanvasNodeExecutionDraft = {
  capabilityId: string;
  inputText: string;
  cost: number;
  currency: string;
  approvalRequired: boolean;
  sourcePortId: string;
  resultPortId: string;
};

export type CanvasNodeExecutionPlanBuild = {
  plan: Record<string, any>;
  planId: string;
  effectKey: string;
  approvalRequired: boolean;
  confirmationToken: string;
  cost: number;
  currency: string;
  input: Record<string, any>;
  resultNodeId: string;
};

const EXECUTABLE_NODE_TYPES = new Set(['generator', 'operation', 'workflow']);

function record(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

function defaultCapability(node: Record<string, any>): string {
  const type = text(node.ref_type);
  return type === 'workflow' ? 'workflow.run.start' : '';
}

function defaultInput(node: Record<string, any>): Record<string, any> {
  const type = text(node.ref_type);
  if (type === 'workflow') return {workflow_id: '', input: {}};
  return {};
}

export function isExecutableCanvasNode(node: Record<string, any> | null | undefined): boolean {
  return Boolean(node && EXECUTABLE_NODE_TYPES.has(text(node.ref_type)));
}

export function canvasExecutionDraftFromNode(node: Record<string, any> | null | undefined): CanvasNodeExecutionDraft {
  const source = record(node);
  const metadata = record(source.metadata);
  const cost = Math.max(0, Number(metadata.execution_cost) || 0);
  const rawInput = metadata.execution_input_json;
  const input = record(metadata.execution_input);
  return {
    capabilityId: text(metadata.execution_capability_id) || text(metadata.capability_id) || defaultCapability(source),
    inputText: typeof rawInput === 'string' && rawInput.trim()
      ? rawInput
      : JSON.stringify(Object.keys(input).length ? input : defaultInput(source), null, 2),
    cost,
    currency: text(metadata.execution_currency) || 'CNY',
    approvalRequired: Boolean(metadata.execution_approval_required) || cost > 0,
    sourcePortId: text(metadata.execution_source_port_id) || 'out',
    resultPortId: text(metadata.execution_result_port_id) || 'in',
  };
}

export type CanvasExecutionLiveState = {
  canvasRevision: number;
  creativeUpdatedAt: string;
};

export function canvasExecutionLiveState(canvasPayload: unknown, creativePayload: unknown): CanvasExecutionLiveState {
  const canvas = record(canvasPayload);
  const document = record(canvas.document);
  const creativeEnvelope = record(creativePayload);
  const creative = record(creativeEnvelope.creative);
  const revision = Number(document.revision ?? canvas.creative_revision ?? canvas.revision);
  const updatedAt = text(creative.updated_at) || text(creativeEnvelope.updated_at);
  if (!Number.isFinite(revision) || revision < 0) throw new Error('无法读取当前画布版本，请刷新后重试');
  if (!updatedAt) throw new Error('无法读取当前创作稿版本，请刷新后重试');
  return {canvasRevision: revision, creativeUpdatedAt: updatedAt};
}
export function parseCanvasExecutionInput(inputText: string): Record<string, any> {
  let parsed: unknown;
  try {
    parsed = JSON.parse(text(inputText) || '{}');
  } catch (error) {
    throw new Error(`输入配置不是有效 JSON：${error instanceof Error ? error.message : String(error)}`);
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('输入配置必须是 JSON 对象');
  }
  return parsed as Record<string, any>;
}

export function buildCanvasNodeExecutionPlan(args: {
  node: Record<string, any>;
  creativeId: string;
  canvasRevision: number;
  draft: CanvasNodeExecutionDraft;
  stamp: number;
}): CanvasNodeExecutionPlanBuild {
  const node = record(args.node);
  const metadata = record(node.metadata);
  const nodeId = text(node.id);
  const creativeId = text(args.creativeId);
  if (!nodeId || !creativeId) throw new Error('画布节点或创作稿标识缺失，无法运行');
  const capabilityId = text(args.draft.capabilityId);
  if (!capabilityId) throw new Error('请填写要运行的 Capability ID');
  const input = parseCanvasExecutionInput(args.draft.inputText);
  const cost = Math.max(0, Number(args.draft.cost) || 0);
  const currency = text(args.draft.currency) || 'CNY';
  const approvalRequired = Boolean(args.draft.approvalRequired) || cost > 0;
  const planId = `canvas-node-run-${nodeId}-${args.stamp}`;
  const effectKey = `canvas-node-effect-${nodeId}-${args.stamp}`;
  const confirmationToken = approvalRequired ? `canvas-confirm-${nodeId}-${args.stamp}` : '';
  const resultNodeId = `artifact-${nodeId}-${args.stamp}`;
  const sourcePortId = text(args.draft.sourcePortId) || 'out';
  const resultPortId = text(args.draft.resultPortId) || 'in';
  const x = Number(node.x) || 0;
  const y = Number(node.y) || 0;
  const width = Math.max(240, Number(node.width) || 280);
  const title = text(metadata.title) || text(node.ref_id) || '画布任务';
  const resultNode = {
    id: resultNodeId,
    kind: 'artifact',
    title: `${title} · 执行结果`,
    x: x + width + 120,
    y,
    width: 320,
    height: 220,
    ports: [{id: resultPortId, direction: 'input', data_type: 'artifact'}],
    metadata: {
      node_definition_id: 'artifact',
      title: `${title} · 执行结果`,
      text: '执行输出会回填到这里；状态、失败原因和 Artifact 血缘由应用层投影。',
      transient: true,
      from_node_id: nodeId,
      execution_status: 'pending',
      execution_plan_id: planId,
      execution_effect_key: effectKey,
      execution_port_id: resultPortId,
      expected_effect_key: effectKey,
      execution_capability_id: capabilityId,
      execution_progress: 0,
    },
  };
  const sourcePatch = {
    metadata: {
      ...metadata,
      execution_capability_id: capabilityId,
      execution_input_json: JSON.stringify(input, null, 2),
      execution_input: input,
      execution_cost: cost,
      execution_currency: currency,
      execution_approval_required: approvalRequired,
      execution_source_port_id: sourcePortId,
      execution_result_port_id: resultPortId,
      expected_effect_key: effectKey,
      last_execution_plan_id: planId,
      last_execution_at: new Date(args.stamp).toISOString(),
    },
  };
  const plan = {
    schema: 'himind.video.canvas-action-plan.v2',
    plan_id: planId,
    canvas_id: creativeId,
    base_canvas_revision: Math.max(0, Number(args.canvasRevision) || 0),
    intent: `运行画布节点「${title}」并创建结果节点`,
    preconditions: [`canvas_revision=${Math.max(0, Number(args.canvasRevision) || 0)}`],
    mutations: [
      {id: `run-config-${nodeId}-${args.stamp}`, action: 'node.update', node_id: nodeId, node: sourcePatch},
      {id: `run-result-${nodeId}-${args.stamp}`, action: 'node.create', node: resultNode},
      {id: `run-edge-${nodeId}-${args.stamp}`, action: 'edge.create', edge: {
        id: `edge-${nodeId}-${resultNodeId}-derivation`,
        source_node_id: nodeId,
        source_port_id: sourcePortId,
        target_node_id: resultNodeId,
        target_port_id: resultPortId,
        data_type: 'artifact',
        relation: 'derivation',
      }},
    ],
    invocations: [{
      effect_key: effectKey,
      capability_id: capabilityId,
      input,
      approval_required: approvalRequired,
      ...(cost > 0 ? {cost, currency} : {}),
    }],
    output_bindings: [{effect_key: effectKey, node_id: resultNodeId, port_id: resultPortId}],
    approval: {
      required: approvalRequired,
      ...(confirmationToken ? {confirmation_token: confirmationToken, reason: cost > 0 ? '该调用声明了费用' : '该调用需要人工确认'} : {}),
    },
    cost: {amount: cost, currency, basis: cost > 0 ? '画布节点运行预估' : '未声明费用'},
    source: {kind: 'user', label: '画布节点运行'},
    status: 'draft',
  };
  return {plan, planId, effectKey, approvalRequired, confirmationToken, cost, currency, input, resultNodeId};
}
