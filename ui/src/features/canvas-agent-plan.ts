
export type CanvasAgentPlanMode = 'arrange' | 'downstream';

export type CanvasAgentPlanImpact = {
  nodesCreated: number;
  nodesUpdated: number;
  edgesCreated: number;
  capabilities: number;
  estimatedCost: number;
  currency: string;
};

export type CanvasAgentPlanDraft = {
  intent: string;
  operations: Array<Record<string, any>>;
  preconditions: string[];
  cost_estimate: number;
  cost_currency: string;
  cost_basis: string;
  risk_notes: string[];
  impact: CanvasAgentPlanImpact;
};

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

type PlanNodeRect = {id: string; x: number; y: number; width: number; height: number; locked: boolean; type: string};

function nodeRect(node: Record<string, any>): PlanNodeRect {
  return {
    id: text(node.id),
    x: Number(node.x) || 0,
    y: Number(node.y) || 0,
    width: Number(node.width) || 280,
    height: Number(node.height) || 170,
    locked: Boolean(node?.metadata?.locked),
    type: text(node.ref_type),
  };
}

function arrangeRow(rects: PlanNodeRect[], gap = 48): Record<string, {x: number; y: number}> {
  const ordered = [...rects].sort((a, b) => a.y - b.y || a.x - b.x);
  const minY = Math.min(...ordered.map((rect) => rect.y));
  let x = Math.min(...ordered.map((rect) => rect.x));
  return Object.fromEntries(ordered.map((rect) => {
    const position = {x, y: minY};
    x += rect.width + gap;
    return [rect.id, position];
  }));
}

export function buildCanvasAgentPlan(mode: CanvasAgentPlanMode, selectedNodes: Array<Record<string, any>>, options: {creativeRevision: number; canvasSchema?: string; stamp?: number}): CanvasAgentPlanDraft {
  const movable = selectedNodes.filter((node) => !node?.metadata?.locked && text(node.ref_type) !== 'frame');
  const creativeRevision = Math.max(1, Number(options.creativeRevision) || 1);
  const canvasSchema = text(options.canvasSchema) || 'himind.video.atelier-canvas.v2';
  const preconditions = [`creative_revision=${creativeRevision}`, `canvas_schema=${canvasSchema}`];
  if (mode === 'arrange') {
    if (movable.length < 2) throw new Error('至少选择两个未锁定节点才能生成整理计划');
    const rects = movable.map(nodeRect);
    const positions = arrangeRow(rects, 48);
    const operations = movable.map((node) => {
      const position = positions[text(node.id)];
      return {action: 'update_node', node_id: text(node.id), x: position.x, y: position.y};
    });
    return {
      intent: `Agent 建议：将所选 ${movable.length} 个节点整理为一行`,
      operations,
      preconditions,
      cost_estimate: 0,
      cost_currency: 'CNY',
      cost_basis: '纯画布布局操作，不调用生成能力，不产生费用',
      risk_notes: ['只调整画布位置，不修改剧本、镜头、素材或交付结论。'],
      impact: {nodesCreated: 0, nodesUpdated: operations.length, edgesCreated: 0, capabilities: 0, estimatedCost: 0, currency: 'CNY'},
    };
  }
  const source = movable[0];
  if (!source) throw new Error('至少选择一个未锁定节点才能生成下游计划');
  const stamp = Number(options.stamp) || Date.now();
  const sourceID = text(source.id);
  const sourceRect = nodeRect(source);
  const generatorID = `agent-generator-${stamp}`;
  const generator = {
    id: generatorID,
    ref_type: 'generator',
    ref_id: generatorID,
    x: sourceRect.x + sourceRect.width + 100,
    y: sourceRect.y,
    width: 320,
    height: 220,
    metadata: {
      node_definition_id: 'generator',
      title: 'Agent 建议生成节点',
      text: '待用户配置模型、提示词、参考素材与输出类型；本计划不会启动生成。',
      locked: false,
    },
  };
  const edge = {id: `agent-edge-${sourceID}-${generatorID}`, source_node_id: sourceID, target_node_id: generatorID, relation: 'related'};
  return {
    intent: 'Agent 建议：为所选节点创建生成下游节点',
    operations: [{action: 'add_node', node: generator}, {action: 'add_edge', edge}],
    preconditions,
    cost_estimate: 0,
    cost_currency: 'CNY',
    cost_basis: '仅创建待配置节点和画布连线，不调用模型或付费能力',
    risk_notes: ['新增的是待配置生成节点；确认计划不会自动提交生成任务或产生媒体产物。'],
    impact: {nodesCreated: 1, nodesUpdated: 0, edgesCreated: 1, capabilities: 0, estimatedCost: 0, currency: 'CNY'},
  };
}

