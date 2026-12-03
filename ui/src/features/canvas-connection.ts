export type CanvasPort = {
  id: string;
  direction: 'input' | 'output';
  data_type: string;
};

export type CanvasPortResolution = {
  compatible: boolean;
  sourcePort: CanvasPort;
  targetPort: CanvasPort;
  dataType: string;
  reason: string;
};

export type CanvasRelationOption = {
  id: string;
  label: string;
  description: string;
};

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value).trim();
}

export function canvasNodePorts(node: Record<string, any>, direction: 'input' | 'output'): CanvasPort[] {
  const ports = Array.isArray(node?.__v2?.ports) ? node.__v2.ports : [];
  const normalized = ports.map((port: Record<string, any>) => ({
    id: text(port?.id),
    direction: text(port?.direction) === 'output' ? 'output' as const : 'input' as const,
    data_type: text(port?.data_type) || 'any',
  })).filter((port: CanvasPort) => port.id);
  const selected = normalized.filter((port: CanvasPort) => port.direction === direction);
  if (selected.length) return selected;
  return [{
    id: direction === 'input' ? 'in' : 'out',
    direction,
    data_type: text(node?.ref_type) === 'artifact' ? 'artifact' : 'any',
  }];
}

export function canvasConnectionDataType(sourceNode: Record<string, any>, sourcePortID = 'out'): string {
  const sourcePort = canvasNodePorts(sourceNode, 'output').find((port) => port.id === sourcePortID) ?? canvasNodePorts(sourceNode, 'output')[0];
  return sourcePort?.data_type || 'any';
}

export function canvasConnectionCompatibility(
  sourceNode: Record<string, any>,
  targetNode: Record<string, any>,
  sourcePortID = 'out',
  targetPortID = 'in',
): CanvasPortResolution {
  const sourcePorts = canvasNodePorts(sourceNode, 'output');
  const targetPorts = canvasNodePorts(targetNode, 'input');
  const sourcePort = sourcePorts.find((port) => port.id === sourcePortID) ?? sourcePorts[0];
  const targetPort = targetPorts.find((port) => port.id === targetPortID) ?? targetPorts[0];
  if (!sourcePort || !targetPort) {
    return {compatible: false, sourcePort: sourcePort || {id: sourcePortID, direction: 'output', data_type: 'any'}, targetPort: targetPort || {id: targetPortID, direction: 'input', data_type: 'any'}, dataType: 'any', reason: '节点缺少可用端口'};
  }
  if (text(sourceNode.id) === text(targetNode.id)) {
    return {compatible: false, sourcePort, targetPort, dataType: sourcePort.data_type, reason: '不能连接到自身'};
  }
  const sourceType = sourcePort.data_type || 'any';
  const targetType = targetPort.data_type || 'any';
  const compatible = sourceType === 'any' || targetType === 'any' || sourceType === targetType || targetType === 'artifact' || sourceType === 'artifact';
  return {
    compatible,
    sourcePort,
    targetPort,
    dataType: sourceType === 'any' ? targetType : sourceType,
    reason: compatible ? `${sourceType} 可连接到 ${targetType}` : `${sourceType} 不能连接到 ${targetType}`,
  };
}

export function canvasConnectionRelationOptions(sourceNode: Record<string, any>, targetNode: Record<string, any>): CanvasRelationOption[] {
  const sourceType = text(sourceNode.ref_type);
  const targetType = text(targetNode.ref_type);
  const options: CanvasRelationOption[] = [];
  const add = (id: string, label: string, description: string) => {
    if (!options.some((item) => item.id === id)) options.push({id, label, description});
  };
  if (sourceType === 'script_beat' && targetType === 'shot') add('depicts', '剧情表现', '镜头表现这个剧情节拍');
  if (sourceType === 'scene' && targetType === 'shot') add('contains', '场景包含', '镜头属于这个场景');
  if ((sourceType === 'source_manifest' || sourceType === 'artifact') && ['shot', 'asset_anchor', 'candidate'].includes(targetType)) add('source_for', '作为素材', '素材或产物供目标节点使用');
  if (sourceType === 'asset_anchor' && ['shot', 'scene'].includes(targetType)) add('reference', '参考引用', '目标引用这个资产锚点');
  if (['generator', 'operation', 'workflow'].includes(sourceType)) add('derivation', '生成/处理产出', '下游节点由当前生成或处理步骤产出');
  if (sourceType === 'script_beat' && targetType === 'script_beat') add('story_order', '故事顺序', '建立剧情节拍的先后顺序');
  add('related', '一般关联', '只表达画布关系，不推导业务语义');
  return options;
}

export function canvasConnectionEdge(sourceNodeID: string, targetNodeID: string, resolution: CanvasPortResolution, relation: string, stamp = Date.now()): Record<string, any> {
  const id = `edge-${sourceNodeID}-${targetNodeID}-${relation}-${stamp}`;
  return {
    id,
    source_node_id: sourceNodeID,
    target_node_id: targetNodeID,
    relation,
    __v2: {
      id,
      source_node_id: sourceNodeID,
      source_port_id: resolution.sourcePort.id,
      target_node_id: targetNodeID,
      target_port_id: resolution.targetPort.id,
      data_type: resolution.dataType,
      relation,
      metadata: {origin: 'port-drag'},
    },
  };
}
