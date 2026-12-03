export type OverviewNode = {
  id: string;
  ref_type: string;
  ref_id: string;
  metadata?: Record<string, unknown>;
};

export type OverviewRect = {x: number; y: number; width: number; height: number};
export type OverviewBounds = {x: number; y: number; width: number; height: number};
export type OverviewGroup = OverviewBounds & {
  beatID: string;
  index: number;
  title: string;
  count: number;
  state?: 'active' | 'collapsed';
};

const LANE_ORDER: Record<string, number> = {
  script_beat: 0,
  scene: 1,
  shot: 2,
  candidate: 3,
  asset_anchor: 4,
  source_manifest: 5,
  research_claim: 5,
  research_source: 5,
  style_profile: 5,
  style_audit: 5,
  note: 5,
  frame: 6,
};

const LANE_Y: Record<number, number> = {0: 42, 1: 170, 2: 302, 3: 434, 4: 488, 5: 566, 6: 16};
const CARD_WIDTH = 220;
const CARD_HEIGHT = 82;
const COLUMN_GAP = 24;
const BEAT_RAIL_CARD_WIDTH = 248;
const BEAT_RAIL_CARD_HEIGHT = 108;
const BEAT_RAIL_GAP = 18;
const BEAT_RAIL_MAX_COLUMNS = 5;
const SUPPORT_CARD_WIDTH = 196;
const STATUS_CARD_HEIGHT = 62;
const NOTE_CARD_HEIGHT = 44;
const SUPPORT_CARD_GAP = 8;
const MAX_LOOSE_COLUMNS = 4;
const OVERVIEW_SUPPORT_TYPES = new Set(['candidate', 'asset_anchor', 'source_manifest', 'research_claim', 'research_source', 'style_profile', 'style_audit', 'note']);

export function isOverviewSupportType(refType: string): boolean {
  return OVERVIEW_SUPPORT_TYPES.has(refType);
}

function asText(value: unknown): string {
  return value === null || value === undefined ? '' : String(value);
}

function laneOf(node: OverviewNode): number {
  return LANE_ORDER[asText(node.ref_type)] ?? 5;
}

function textOf(node: OverviewNode): string {
  const metadata = node.metadata && typeof node.metadata === 'object' ? node.metadata : {};
  return [node.ref_type, node.ref_id, asText((metadata as Record<string, unknown>).title)].join(' ').toLocaleLowerCase();
}

function beatTitle(node: OverviewNode): string {
  const metadata = node.metadata && typeof node.metadata === 'object' ? node.metadata : {};
  return asText((metadata as Record<string, unknown>).title) || node.ref_id;
}

/**
 * Story overview is a derived presentation layer. It can regroup card
 * positions, but it never writes back card positions, source objects or edges.
 */
export function projectStoryOverview(
  nodes: OverviewNode[],
  orderedBeatIDs: string[] = [],
  edges: Array<Record<string, unknown>> = [],
  expandedBeatIndex: number | null = null,
): {rects: Map<string, OverviewRect>; columns: number; rows: number; groups: OverviewGroup[]; visibleNodeIDs: Set<string>} {
  const rects = new Map<string, OverviewRect>();
  const groups: OverviewGroup[] = [];
  const visibleNodeIDs = new Set<string>();
  if (!nodes.length) return {rects, columns: 0, rows: 0, groups, visibleNodeIDs};

  const beatRank = new Map(orderedBeatIDs.map((id, index) => [id, index]));
  const beatIDs = nodes.filter((node) => asText(node.ref_type) === 'script_beat').map((node) => asText(node.id));
  const orderedBeats = [...beatIDs].sort((a, b) => (beatRank.get(a) ?? Number.MAX_SAFE_INTEGER) - (beatRank.get(b) ?? Number.MAX_SAFE_INTEGER));

  if (!orderedBeats.length) {
    const loose = [...nodes].sort((a, b) => laneOf(a) - laneOf(b) || textOf(a).localeCompare(textOf(b)));
    const byLane = new Map<number, OverviewNode[]>();
    for (const node of loose) byLane.set(laneOf(node), [...(byLane.get(laneOf(node)) ?? []), node]);
    const maxLaneSize = Math.max(1, ...Array.from(byLane.values(), (items) => items.length));
    for (const [lane, items] of byLane) {
      items.forEach((node, index) => rects.set(asText(node.id), {
        x: 32 + index * (CARD_WIDTH + COLUMN_GAP),
        y: LANE_Y[lane] ?? 566,
        width: CARD_WIDTH,
        height: CARD_HEIGHT,
      }));
    }
    for (const items of byLane.values()) for (const node of items) visibleNodeIDs.add(asText(node.id));
    return {rects, columns: maxLaneSize, rows: byLane.size, groups, visibleNodeIDs};
  }

  const beatIndex = new Map(orderedBeats.map((id, index) => [id, index]));
  const beatSetByNode = new Map<string, Set<string>>();
  for (const edge of edges) {
    const relation = asText(edge.relation);
    if (!['depicts', 'contains', 'related', 'reference'].includes(relation)) continue;
    const source = asText(edge.source_node_id);
    const target = asText(edge.target_node_id);
    const beat = beatIndex.has(source) ? source : beatIndex.has(target) ? target : '';
    if (!beat) continue;
    const other = beat === source ? target : source;
    beatSetByNode.set(other, new Set([...(beatSetByNode.get(other) ?? []), beat]));
  }

  const unresolved = nodes.filter((node) => !beatIndex.has(asText(node.id)) && laneOf(node) <= 4);
  let changed = true;
  while (changed) {
    changed = false;
    for (const node of unresolved) {
      const id = asText(node.id);
      if (beatSetByNode.get(id)?.size) continue;
      for (const edge of edges) {
        const source = asText(edge.source_node_id);
        const target = asText(edge.target_node_id);
        const inherited = source === id ? beatSetByNode.get(target) : target === id ? beatSetByNode.get(source) : undefined;
        if (inherited?.size) {
          beatSetByNode.set(id, new Set(inherited));
          changed = true;
        }
      }
    }
  }

  const perBeat = new Map(orderedBeats.map((id, index) => [id, {
    index,
    scene: [] as OverviewNode[],
    shot: [] as OverviewNode[],
    support: [] as OverviewNode[],
  }]));
  for (const node of nodes) {
    const id = asText(node.id);
    if (beatIndex.has(id)) continue;
    const beats = beatSetByNode.get(id) ?? new Set<string>();
    if (!beats.size) continue;
    for (const beatID of beats) {
      const entry = perBeat.get(beatID);
      if (!entry) continue;
      const type = asText(node.ref_type);
      if (type === 'scene') entry.scene.push(node);
      else if (type === 'shot') entry.shot.push(node);
      else entry.support.push(node);
    }
  }

  // The overview is a reading surface. Beats remain visible on a story rail;
  // only the active beat unfolds into a local scene/shot lane.
  const railColumns = orderedBeats.length <= 8 ? 3 : orderedBeats.length <= 16 ? 4 : BEAT_RAIL_MAX_COLUMNS;
  const railWidth = railColumns * BEAT_RAIL_CARD_WIDTH + (railColumns - 1) * BEAT_RAIL_GAP;
  const activeIndex = Math.max(0, Math.min(orderedBeats.length - 1, expandedBeatIndex ?? 0));
  const railRows = Math.ceil(orderedBeats.length / railColumns);
  const railHeight = railRows * BEAT_RAIL_CARD_HEIGHT + (railRows - 1) * BEAT_RAIL_GAP;
  orderedBeats.forEach((beatID, index) => {
    const entry = perBeat.get(beatID)!;
    const beatNode = nodes.find((node) => asText(node.id) === beatID);
    const row = Math.floor(index / railColumns);
    const column = index % railColumns;
    const x = 32 + column * (BEAT_RAIL_CARD_WIDTH + BEAT_RAIL_GAP);
    const y = 36 + row * (BEAT_RAIL_CARD_HEIGHT + BEAT_RAIL_GAP);
    const active = index === activeIndex;
    rects.set(beatID, {x, y, width: BEAT_RAIL_CARD_WIDTH, height: BEAT_RAIL_CARD_HEIGHT});
    visibleNodeIDs.add(beatID);
    groups.push({
      beatID,
      index,
      title: beatTitle(beatNode!),
      x: x - 8,
      y: y - 8,
      width: BEAT_RAIL_CARD_WIDTH + 16,
      height: BEAT_RAIL_CARD_HEIGHT + 16,
      count: 1 + entry.scene.length + entry.shot.length + entry.support.length,
      state: active ? 'active' : 'collapsed',
    });
    if (!active) return;
    const laneY = 36 + railHeight + 72;
    const laneNodes = [...entry.scene, ...entry.shot];
    const childCount = Math.max(1, laneNodes.length);
    const laneGap = 18;
    const childWidth = Math.min(300, Math.floor((railWidth - (childCount - 1) * laneGap) / childCount));
    laneNodes.forEach((node, childIndex) => rects.set(asText(node.id), {
      x: 32 + childIndex * (childWidth + laneGap),
      y: laneY,
      width: childWidth,
      height: CARD_HEIGHT,
    }));
    laneNodes.forEach((node) => visibleNodeIDs.add(asText(node.id)));
    entry.support.forEach((node) => visibleNodeIDs.add(asText(node.id)));
    const laneCount = entry.scene.length + entry.shot.length;
    groups.push({
      beatID: beatID + '::lane',
      index,
      title: laneCount ? `第 ${index + 1} 拍 · ${laneCount} 个镜头` : `第 ${index + 1} 拍 · 等待分镜`,
      x: 32,
      y: laneY - 28,
      width: railWidth,
      height: 20,
      count: laneCount,
      state: 'active',
    });
    entry.support.forEach((node, supportIndex) => rects.set(asText(node.id), {
      x: 32 + (supportIndex % railColumns) * (Math.floor(railWidth / railColumns) + 8),
      y: laneY + CARD_HEIGHT + 24 + Math.floor(supportIndex / railColumns) * (STATUS_CARD_HEIGHT + SUPPORT_CARD_GAP),
      width: Math.min(SUPPORT_CARD_WIDTH, Math.floor(railWidth / railColumns)),
      height: asText(node.ref_type) === 'note' ? NOTE_CARD_HEIGHT : STATUS_CARD_HEIGHT,
    }));
  });

  const placed = new Set(rects.keys());
  const loose = nodes.filter((node) => !placed.has(asText(node.id))).sort((a, b) => {
    const aUnbound = !(beatSetByNode.get(asText(a.id))?.size);
    const bUnbound = !(beatSetByNode.get(asText(b.id))?.size);
    if (aUnbound !== bUnbound) return aUnbound ? -1 : 1;
    return laneOf(a) - laneOf(b) || textOf(a).localeCompare(textOf(b));
  });
  const unbound = loose.filter((node) => !(beatSetByNode.get(asText(node.id))?.size));

  const looseY = 36 + railHeight + 230;
  if (unbound.length) {
    groups.push({
      beatID: 'loose::other',
      index: orderedBeats.length,
      title: `其他内容 · ${unbound.length} 项未关联拍`,
      x: 32,
      y: looseY - 30,
      width: railWidth,
      height: 20,
      count: unbound.length,
      state: 'collapsed',
    });
  }
  loose.forEach((node, index) => rects.set(asText(node.id), {
    x: 32 + (index % MAX_LOOSE_COLUMNS) * (CARD_WIDTH + COLUMN_GAP),
    y: looseY + Math.floor(index / MAX_LOOSE_COLUMNS) * (CARD_HEIGHT + 14),
    width: CARD_WIDTH,
    height: CARD_HEIGHT,
  }));
  return {rects, columns: Math.min(railColumns, orderedBeats.length), rows: railRows + (loose.length ? Math.ceil(loose.length / MAX_LOOSE_COLUMNS) : 0), groups, visibleNodeIDs};
}





