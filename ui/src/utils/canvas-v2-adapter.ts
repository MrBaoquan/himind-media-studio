const CANVAS_V2_SCHEMA = 'himind.video.atelier-canvas.v2';
const COMPAT_VIEW_SCHEMA = 'himind.video.atelier-canvas.compat-view.v1';

type JsonRecord = Record<string, any>;

function cloneValue<T>(value: T): T {
  if (value === null || value === undefined) return value;
  return JSON.parse(JSON.stringify(value));
}

function asRecord(value: unknown): JsonRecord {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as JsonRecord : {};
}

function asArray<T = any>(value: unknown): T[] {
  return Array.isArray(value) ? value as T[] : [];
}

function text(value: unknown): string {
  return value === null || value === undefined ? '' : String(value);
}

function numberValue(value: unknown, fallback = 0): number {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
}

function defaultPorts(): JsonRecord[] {
  return [
    {id: 'in', direction: 'input', data_type: 'any'},
    {id: 'out', direction: 'output', data_type: 'any'},
  ];
}

function legacyTypeForNode(node: JsonRecord): string {
  const kind = text(node.kind);
  if (kind === 'domain_ref') return text(asRecord(node.domain_ref).type) || 'domain_ref';
  if (kind === 'annotation') {
    const definition = text(asRecord(node.metadata).node_definition_id);
    return definition === 'frame' ? 'frame' : 'note';
  }
  if (kind === 'artifact') return 'artifact';
  if (kind === 'operation' || kind === 'generator' || kind === 'workflow') return kind;
  return kind || 'note';
}

function legacyRefIDForNode(node: JsonRecord): string {
  const kind = text(node.kind);
  if (kind === 'domain_ref') return text(asRecord(node.domain_ref).id);
  if (kind === 'artifact') return text(asRecord(node.artifact_ref).artifact_id) || text(node.id);
  return text(node.id);
}

function inferredKindForLegacyNode(node: JsonRecord): string {
  const explicit = text(asRecord(node.__v2).kind);
  if (explicit) return explicit;
  const refType = text(node.ref_type);
  if (refType === 'note' || refType === 'frame') return 'annotation';
  if (['generator', 'operation', 'workflow', 'artifact'].includes(refType)) return refType;
  return 'domain_ref';
}

function nodeMetadataForV2(node: JsonRecord): JsonRecord {
  const metadata = cloneValue(asRecord(node.metadata));
  if (!text(metadata.title)) metadata.title = text(node.ref_id) || text(node.id);
  if (text(node.ref_type) === 'note' || text(node.ref_type) === 'frame') {
    metadata.node_definition_id = text(node.ref_type);
  }
  return metadata;
}

export function canvasV2NodeFromLegacyNode(nodeValue: unknown): JsonRecord {
  const node = asRecord(nodeValue);
  const original = asRecord(node.__v2);
  const kind = inferredKindForLegacyNode(node);
  const metadata = nodeMetadataForV2(node);
  const ports = Array.isArray(original.ports) ? cloneValue(original.ports) : defaultPorts();
  const result: JsonRecord = {
    id: text(node.id),
    kind,
    title: text(metadata.title) || text(original.title) || text(node.ref_id) || text(node.id),
    x: numberValue(node.x),
    y: numberValue(node.y),
    width: Math.max(120, numberValue(node.width, 280)),
    height: Math.max(80, numberValue(node.height, 170)),
    ports,
    metadata,
  };
  if (kind === 'domain_ref') {
    result.domain_ref = cloneValue(asRecord(original.domain_ref));
    if (!text(result.domain_ref.type)) result.domain_ref.type = text(node.ref_type);
    if (!text(result.domain_ref.id)) result.domain_ref.id = text(node.ref_id);
  }
  if (kind === 'artifact' && original.artifact_ref) result.artifact_ref = cloneValue(original.artifact_ref);
  if (original.run_binding) result.run_binding = cloneValue(original.run_binding);
  return result;
}

export function canvasV2EdgeFromLegacyEdge(edgeValue: unknown): JsonRecord {
  const edge = asRecord(edgeValue);
  const original = asRecord(edge.__v2);
  return {
    id: text(edge.id),
    source_node_id: text(edge.source_node_id),
    source_port_id: text(original.source_port_id) || 'out',
    target_node_id: text(edge.target_node_id),
    target_port_id: text(original.target_port_id) || 'in',
    data_type: text(original.data_type) || 'any',
    relation: text(edge.relation) || text(original.relation) || 'related',
    metadata: cloneValue(asRecord(original.metadata)),
  };
}

export function canvasV2ToLegacyView(documentValue: unknown): JsonRecord {
  const document = asRecord(documentValue);
  if (text(document.schema) !== CANVAS_V2_SCHEMA) {
    throw new Error(`Canvas V2 文档 schema 不受支持：${text(document.schema) || 'missing'}`);
  }
  const views = asArray<JsonRecord>(document.views);
  const defaultViewID = text(document.default_view);
  const activeView = views.find((view) => text(view.id) === defaultViewID) ?? views[0] ?? {};
  const viewport = asRecord(activeView.viewport);

  const nodes = asArray<JsonRecord>(document.nodes).map((node) => {
    const v2 = cloneValue(node);
    const metadata = cloneValue(asRecord(node.metadata));
    const title = text(node.title);
    if (title && !text(metadata.title)) metadata.title = title;
    return {
      id: text(node.id),
      ref_type: legacyTypeForNode(node),
      ref_id: legacyRefIDForNode(node),
      x: numberValue(node.x),
      y: numberValue(node.y),
      width: numberValue(node.width, 280),
      height: numberValue(node.height, 170),
      metadata,
      __v2: v2,
    };
  });

  const edges = asArray<JsonRecord>(document.edges).map((edge) => ({
    id: text(edge.id),
    source_node_id: text(edge.source_node_id),
    target_node_id: text(edge.target_node_id),
    relation: text(edge.relation) || 'related',
    __v2: cloneValue(edge),
  }));

  return {
    schema: COMPAT_VIEW_SCHEMA,
    viewport: {
      x: numberValue(viewport.x),
      y: numberValue(viewport.y),
      zoom: numberValue(viewport.zoom, 1),
    },
    nodes,
    edges,
    notes: [],
    __canvasV2: {
      schema: CANVAS_V2_SCHEMA,
      revision: numberValue(document.revision),
      creative_ref: cloneValue(asRecord(document.creative_ref)),
      views: cloneValue(views),
      default_view: defaultViewID || text(views[0]?.id) || 'free',
      metadata: cloneValue(asRecord(document.metadata)),
    },
  };
}

export function canvasV2DocumentFromLegacyView(viewValue: unknown): JsonRecord {
  const view = asRecord(viewValue);
  const base = asRecord(view.__canvasV2);
  const views = asArray<JsonRecord>(base.views);
  const normalizedViews = views.length ? cloneValue(views) : [{
    id: 'free', kind: 'free', label: '自由画布', viewport: {x: 0, y: 0, zoom: 1},
  }];
  const defaultView = text(base.default_view) || text(normalizedViews[0]?.id) || 'free';
  const viewport = asRecord(view.viewport);
  const viewIndex = normalizedViews.findIndex((item) => text(item.id) === defaultView);
  const targetIndex = viewIndex >= 0 ? viewIndex : 0;
  normalizedViews[targetIndex] = {
    ...normalizedViews[targetIndex],
    viewport: {
      x: numberValue(viewport.x),
      y: numberValue(viewport.y),
      zoom: numberValue(viewport.zoom, 1),
    },
  };

  const nodes = asArray<JsonRecord>(view.nodes).map((node) => {
    const original = asRecord(node.__v2);
    const kind = inferredKindForLegacyNode(node);
    const metadata = nodeMetadataForV2(node);
    const ports = Array.isArray(original.ports) ? cloneValue(original.ports) : defaultPorts();
    const result: JsonRecord = {
      id: text(node.id),
      kind,
      title: text(metadata.title) || text(original.title) || text(node.ref_id) || text(node.id),
      x: numberValue(node.x),
      y: numberValue(node.y),
      width: Math.max(120, numberValue(node.width, 280)),
      height: Math.max(80, numberValue(node.height, 170)),
      ports,
      metadata,
    };
    if (kind === 'domain_ref') {
      result.domain_ref = cloneValue(asRecord(original.domain_ref)) || {};
      if (!text(result.domain_ref.type)) result.domain_ref.type = text(node.ref_type);
      if (!text(result.domain_ref.id)) result.domain_ref.id = text(node.ref_id);
    }
    if (kind === 'artifact' && original.artifact_ref) result.artifact_ref = cloneValue(original.artifact_ref);
    if (original.run_binding) result.run_binding = cloneValue(original.run_binding);
    return result;
  });

  const edges = asArray<JsonRecord>(view.edges).map((edge) => {
    const original = asRecord(edge.__v2);
    return {
      id: text(edge.id),
      source_node_id: text(edge.source_node_id),
      source_port_id: text(original.source_port_id) || 'out',
      target_node_id: text(edge.target_node_id),
      target_port_id: text(original.target_port_id) || 'in',
      data_type: text(original.data_type) || 'any',
      relation: text(edge.relation) || text(original.relation) || 'related',
      metadata: cloneValue(asRecord(original.metadata)),
    };
  });

  return {
    schema: CANVAS_V2_SCHEMA,
    revision: numberValue(base.revision),
    creative_ref: cloneValue(asRecord(base.creative_ref)),
    views: normalizedViews,
    default_view: defaultView,
    nodes,
    edges,
    metadata: cloneValue(asRecord(base.metadata)),
  };
}
