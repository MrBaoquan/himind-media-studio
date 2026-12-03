export type RelationshipEdge = {id?: string; source_node_id?: string; target_node_id?: string; relation?: string};

export type RelationshipFocus = {
  active: boolean;
  nodeIDs: Set<string>;
  edgeIDs: Set<string>;
};

export function relationshipFocus(selectedNodeIDs: string[], edges: RelationshipEdge[]): RelationshipFocus {
  const selected = new Set(selectedNodeIDs.map((id) => String(id || '')).filter(Boolean));
  const nodeIDs = new Set(selected);
  const edgeIDs = new Set<string>();
  if (!selected.size) return {active: false, nodeIDs, edgeIDs};
  for (const edge of edges) {
    const source = String(edge.source_node_id || '');
    const target = String(edge.target_node_id || '');
    if (!selected.has(source) && !selected.has(target)) continue;
    nodeIDs.add(source);
    nodeIDs.add(target);
    if (edge.id) edgeIDs.add(String(edge.id));
  }
  return {active: true, nodeIDs, edgeIDs};
}
