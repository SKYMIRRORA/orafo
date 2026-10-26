import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { snapshotFixture } from './fixtures';
import type { Snapshot } from './types';
import type { ReferenceBindingRow } from './workspace-anchors';
import { projectNodeRelations } from './node-relations';
import { projectNodeRelationNeighborhood } from './node-relations-depth';
import { NodeRelationsContents } from '@/components/canvas/node-relations';

const id = (n: number) => `d2820000-0000-4000-8000-${String(n).padStart(12, '0')}`;
function fixture(): Snapshot {
  return { ...snapshotFixture(), entities: [1, 2, 3, 4].map(n => ({ id: id(n), type: 'character', title: n === 3 ? '起点同名' : `节点${n}`, revision: 1 })), relations: [], boardItems: [], assets: [], takes: [], referenceBindings: [], clips: [], tracks: [], captions: [] };
}
const edge = (n: number, from: number, to: number) => ({ id: id(100 + n), sourceId: id(from), targetId: id(to), type: 'reference', revision: 1 });
const scope = (s: Snapshot) => ({ projectId: s.project.id, branchId: s.project.branchId, entityId: id(1) });
function binding(n: number, from: number, to: number | undefined, status: 'proposed' | 'confirmed', sourceRevision = 1): ReferenceBindingRow {
  return { id: id(200 + n), revision: 1, spec: { sourceEntityId: id(from), ...(to ? { targetEntityId: id(to) } : {}), name: '原参考', role: 'character', versionPolicy: 'fixed', sourceRevision, polarity: 'include', origin: 'manual', status, explanation: '', priority: 0, range: { kind: 'whole' } } };
}

describe('explicit bounded two-hop snapshot neighborhood', () => {
  it('defaults to the original one-hop rows without imposing new limits or guessing from names', () => {
    const s = fixture(); s.relations = [edge(1, 1, 2), edge(2, 3, 2), edge(3, 3, 4)]; s.entities[0].title = s.entities[2].title;
    const old = projectNodeRelations(s, scope(s)), data = projectNodeRelationNeighborhood(s, scope(s));
    expect(data.depth).toBe(1); expect(data.rows).toEqual(old.rows); expect(data.rows).toHaveLength(1); expect(data.limits).toBeUndefined(); expect(data.truncated).toBe(false);
  });
  it('retains a real reverse-directed second record and never invents a direct origin-to-end edge', () => {
    const s = fixture(); s.relations = [edge(1, 1, 2), edge(2, 3, 2), edge(3, 3, 4)]; const before = JSON.stringify(s);
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 }), second = data.rows.find(row => row.hop === 2)!;
    expect(data.rows).toHaveLength(2); expect(data.projectedEntityCount).toBe(2); expect(second.via?.id).toBe(id(2));
    expect(second.from.id).toBe(id(3)); expect(second.to.id).toBe(id(2)); expect(second.path?.map(row => [row.from.id, row.to.id])).toEqual([[id(1), id(2)], [id(3), id(2)]]);
    expect(data.rows.some(row => row.from.id === id(1) && row.to.id === id(3))).toBe(false); expect(JSON.stringify(data)).not.toContain(id(4)); expect(JSON.stringify(s)).toBe(before);
  });
  it('deduplicates cycles by visited entities while retaining parallel, reverse and self Relation identities', () => {
    const s = fixture(); s.relations = [edge(1, 1, 2), edge(2, 2, 1), edge(3, 2, 2), edge(4, 2, 3), edge(5, 3, 2), edge(6, 1, 2), edge(7, 3, 4)];
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 });
    expect(new Set(data.rows.map(row => row.id)).size).toBe(6); expect(data.rows.map(row => row.id).sort()).toEqual(s.relations.slice(0, 6).map(row => `relation:${row.id}`).sort()); expect(data.projectedEntityCount).toBe(2); expect(data.truncated).toBe(false);
  });
  it('deduplicates reverse shared-asset inference without collapsing two different assets', () => {
    const s = fixture(); s.assets = [10, 11].map(n => ({ id: id(n), projectId: s.project.id, mimeType: 'image/png' }));
    s.takes = [1, 2].flatMap(entity => [10, 11].map(asset => ({ id: id(300 + entity * 20 + asset), entityId: id(entity), assetId: id(asset), selected: false, revision: 1, createdAt: '2026-10-25T00:00:00Z' })));
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 });
    expect(data.rows).toHaveLength(2); expect(data.rows.every(row => row.kind === 'shared' && row.hop === 1)).toBe(true); expect(data.projectedEntityCount).toBe(2);
  });
  it('does not expose missing endpoints, private provenance or their counts at the second layer', () => {
    const s = fixture(); s.relations = [edge(1, 1, 2), { ...edge(2, 2, 3), targetId: 'PRIVATE_ENTITY' }];
    s.referenceBindings = [{ ...binding(1, 2, 3, 'confirmed'), spec: { ...binding(1, 2, 3, 'confirmed').spec, sourceEntityId: 'PRIVATE_SOURCE' }, sourceSnapshot: { text: 'PRIVATE_BODY' } }];
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 });
    expect(data.rows).toHaveLength(1); expect(data.readableObjectCount).toBe(2); expect(data.truncated).toBe(false); expect(JSON.stringify(data)).not.toContain('PRIVATE_');
  });
  it('rejects foreign project/branch scope and leaves an unavailable anchor empty', () => {
    const s = fixture();
    expect(() => projectNodeRelationNeighborhood(s, { ...scope(s), projectId: id(99) }, { depth: 2 })).toThrow(/工程或方案不一致/);
    expect(() => projectNodeRelationNeighborhood(s, { ...scope(s), branchId: id(99) }, { depth: 2 })).toThrow(/工程或方案不一致/);
    expect(projectNodeRelationNeighborhood(s, { ...scope(s), entityId: 'PRIVATE_TARGET' }, { depth: 2 })).toMatchObject({ target: null, rows: [], readableObjectCount: 0, projectedEntityCount: 0, truncated: false });
  });
  it('keeps planned and stale reference facts separate from actual consumption and adoption', () => {
    const s = fixture(); s.referenceBindings = [binding(1, 1, 2, 'proposed'), binding(2, 2, 3, 'confirmed', 2), binding(3, 3, 4, 'confirmed')];
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 });
    expect(data.rows).toHaveLength(2); expect(data.rows.map(row => row.status)).toEqual(['planned', 'review']); expect(data.rows[1].path?.[0].status).toBe('planned'); expect(data.rows[1].kind).toBe('reference'); expect(data.rows.some(row => row.kind === 'adoption' || row.kind === 'candidate-source')).toBe(false);
  });
  it('retains B adoption as B evidence but does not skip an ownership edge to claim a two-hop timeline path', () => {
    const s = fixture(); s.relations = [edge(1, 1, 2)]; s.assets = [{ id: id(10), mimeType: 'image/png' }]; s.takes = [{ id: id(20), entityId: id(2), assetId: id(10), selected: true, revision: 1, createdAt: '2026-10-25T00:00:00Z' }]; s.tracks = [{ id: id(30), kind: 'video', name: '原画面轨', order: 0, revision: 1 }]; s.clips = [{ id: id(40), entityId: id(2), takeId: id(20), trackId: id(30), kind: 'shot', revision: 1, startTick: 0, durationTick: 10, timebase: 1000 }];
    expect(projectNodeRelations(s, { ...scope(s), entityId: id(2) }).rows.some(row => row.kind === 'timeline')).toBe(true);
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 });
    expect(data.rows.find(row => row.kind === 'adoption')).toMatchObject({ hop: 2, to: { id: id(2) }, via: { id: id(2) }, status: 'current' }); expect(data.rows.some(row => row.kind === 'timeline')).toBe(false);
  });
  it('does not expand asset-owner metadata into a new entity edge', () => {
    const s = fixture(); s.relations = [edge(1, 2, 3)]; s.assets = [10, 11].map(n => ({ id: id(n), projectId: s.project.id, mimeType: 'image/png' })); s.takes = [{ id: id(20), entityId: id(1), assetId: id(10), selected: false, revision: 1, provenance: { referenceAssetIds: [id(11)], branchId: s.project.branchId }, createdAt: '2026-10-25T00:00:00Z' }, { id: id(21), entityId: id(2), assetId: id(11), selected: false, revision: 1, createdAt: '2026-10-25T00:00:00Z' }];
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 }); expect(data.rows).toHaveLength(1); expect(data.rows[0].kind).toBe('candidate-source'); expect(data.projectedEntityCount).toBe(1); expect(JSON.stringify(data)).not.toContain(id(3));
  });
  it('does not expand project-wide references across unrelated entities', () => {
    const s = fixture(); s.referenceBindings = [binding(1, 1, undefined, 'confirmed')]; s.relations = [edge(1, 2, 3)];
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 }); expect(data.rows).toHaveLength(1); expect(data.rows[0].to.kind).toBe('project'); expect(data.projectedEntityCount).toBe(1);
  });
  it('has an explicit object limit and reports visible eligible records omitted by that limit', () => {
    const s = fixture(); s.relations = [edge(1, 1, 2), edge(2, 2, 3), edge(3, 2, 4)];
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2, maxNodes: 3 }); expect(data.rows).toHaveLength(2); expect(data.readableObjectCount).toBe(3); expect(data.truncated).toBe(true); expect(JSON.stringify(data)).not.toContain(id(4));
  });
  it('enforces 100 objects by default and does not expand beyond admitted first-layer entities', () => {
    const s = fixture(); s.entities = Array.from({ length: 151 }, (_, i) => ({ id: id(i + 1), type: 'character', title: `对象${i + 1}`, revision: 1 })); s.relations = s.entities.slice(1).map((_, i) => edge(i + 1, 1, i + 2));
    const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 }); expect(data.rows).toHaveLength(99); expect(data.readableObjectCount).toBe(100); expect(data.projectedEntityCount).toBe(100); expect(data.truncated).toBe(true);
  });
  it('enforces 200 distinct records without changing one-hop 50-row pagination semantics', () => {
    const s = fixture(); s.relations = Array.from({ length: 220 }, (_, i) => edge(i + 1, 1, 2));
    const one = projectNodeRelationNeighborhood(s, scope(s)), two = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 }); expect(one.rows).toHaveLength(220); expect(one.truncated).toBe(false); expect(two.rows).toHaveLength(200); expect(two.truncated).toBe(true);
    const html = renderToStaticMarkup(createElement(NodeRelationsContents, { data: one, locatableIds: [], onLocate: vi.fn() })); expect(html).toContain('50 / 220'); expect(html).toContain('加载更多关系');
    const bounded = renderToStaticMarkup(createElement(NodeRelationsContents, { data: two, locatableIds: [], onLocate: vi.fn() })); expect(bounded).toContain('50 / 200'); expect(bounded).toContain('已到两跳范围上限'); expect(bounded).toContain('不是完整路径或影响分析');
  });
  it('renders both original directions and the witness entity on second-layer rows', () => {
    const s = fixture(); s.relations = [edge(1, 1, 2), edge(2, 3, 2)]; const data = projectNodeRelationNeighborhood(s, scope(s), { depth: 2 });
    const html = renderToStaticMarkup(createElement(NodeRelationsContents, { data, locatableIds: [id(1), id(2), id(3)], onLocate: vi.fn() })); expect(html).toContain('data-relation-hop="2"'); expect(html).toContain('第2跳'); expect(html).toContain('经节点2'); expect(html).not.toContain('完整影响');
  });
  it('rejects unsupported depth or inflated resource limits', () => {
    const s = fixture(); expect(() => projectNodeRelationNeighborhood(s, scope(s), { depth: 3 as 2 })).toThrow(); expect(() => projectNodeRelationNeighborhood(s, scope(s), { depth: 2, maxNodes: 101 })).toThrow(); expect(() => projectNodeRelationNeighborhood(s, scope(s), { depth: 2, maxRecords: 201 })).toThrow();
  });
});
