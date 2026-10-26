import type { Snapshot } from './types';
import { projectNodeRelations, type NodeRelation, type NodeRelations, type RelationEndpoint } from './node-relations';

export type RelationDepth = 1 | 2;
export type NeighborhoodRelation = NodeRelation & {
  hop?: RelationDepth;
  via?: RelationEndpoint;
  path?: readonly [NodeRelation, NodeRelation];
};
export type NodeRelationNeighborhood = Omit<NodeRelations, 'rows'> & {
  rows: NeighborhoodRelation[];
  depth: RelationDepth;
  readableObjectCount: number;
  projectedEntityCount: number;
  truncated: boolean;
  limits?: { nodes: number; records: number };
};
export const NODE_RELATION_NEIGHBORHOOD_LIMITS = { nodes: 100, records: 200 } as const;

function objectKeys(row: NodeRelation) {
  return [...new Set([row.from, row.to].flatMap(endpoint => [
    `${endpoint.kind}:${endpoint.id}`, ...endpoint.entityIds.map(id => `entity:${id}`),
  ]))];
}
function recordKey(row: NodeRelation) {
  // Shared-use rows are inferred from one actual asset and an unordered pair.
  // Their reverse projection is the same fact; actual Relation IDs, including
  // parallel/reverse/self records, must remain distinct.
  if (row.kind !== 'shared') return row.id;
  const asset = row.evidence.find(proof => proof.label === '原件')?.value;
  return asset ? `shared:${asset}:${[row.from.id, row.to.id].sort().join(':')}` : row.id;
}
function limit(value: number | undefined, maximum: number) {
  const chosen = value ?? maximum;
  if (!Number.isSafeInteger(chosen) || chosen < 1 || chosen > maximum) throw new Error('关系查看范围无效，请重新选择深度。');
  return chosen;
}

/** A bounded second layer of the same already-authorized snapshot. Traversal
 * follows explicit entity endpoints, never asset ownership, names or positions.
 * The two original directed records are retained instead of inventing A -> C. */
export function projectNodeRelationNeighborhood(
  snapshot: Snapshot,
  scope: { projectId: string; branchId: string; entityId: string },
  options: { depth?: RelationDepth; maxNodes?: number; maxRecords?: number } = {},
): NodeRelationNeighborhood {
  const depth = options.depth ?? 1;
  if (depth !== 1 && depth !== 2) throw new Error('关系深度只支持一跳或两跳。');
  const first = projectNodeRelations(snapshot, scope);
  const objects = new Set(first.target ? [`entity:${first.target.id}`] : []);
  if (depth === 1) {
    first.rows.forEach(row => objectKeys(row).forEach(key => objects.add(key)));
    return { ...first, depth, readableObjectCount: objects.size, projectedEntityCount: first.target ? 1 : 0, truncated: false };
  }
  const limits = { nodes: limit(options.maxNodes, 100), records: limit(options.maxRecords, 200) };
  const result: NodeRelationNeighborhood = { ...first, rows: [], depth, readableObjectCount: objects.size, projectedEntityCount: first.target ? 1 : 0, truncated: false, limits };
  if (!first.target) return result;
  const seen = new Set<string>(), visited = new Set([scope.entityId]);
  const frontier = new Map<string, { via: RelationEndpoint; first: NodeRelation }>();
  const add = (row: NodeRelation, hop: RelationDepth, via?: RelationEndpoint, prefix?: NodeRelation) => {
    const key = recordKey(row);
    if (seen.has(key)) return false;
    const extra = objectKeys(row).filter(key => !objects.has(key));
    if (result.rows.length >= limits.records || objects.size + extra.length > limits.nodes) { result.truncated = true; return false; }
    seen.add(key); extra.forEach(key => objects.add(key));
    result.rows.push({ ...row, hop, ...(via && prefix ? { via, path: [prefix, row] as const } : {}) });
    return true;
  };
  for (const row of first.rows) {
    if (!add(row, 1)) continue;
    for (const endpoint of [row.from, row.to]) {
      if (endpoint.kind === 'entity' && !visited.has(endpoint.id) && !frontier.has(endpoint.id)) frontier.set(endpoint.id, { via: endpoint, first: row });
    }
  }
  for (const [entityId, connection] of frontier) {
    if (visited.has(entityId)) continue;
    visited.add(entityId); result.projectedEntityCount++;
    for (const row of projectNodeRelations(snapshot, { ...scope, entityId }).rows) {
      // A take/asset may mention B as an owner. That is not an extra explicit
      // edge joining the preceding A-B record; do not invent that path step.
      if (![row.from, row.to].some(endpoint => endpoint.kind === 'entity' && endpoint.id === entityId)) continue;
      add(row, 2, connection.via, connection.first);
    }
  }
  result.readableObjectCount = objects.size;
  return result;
}
