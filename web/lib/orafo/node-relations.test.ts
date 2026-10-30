import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { NodeRelationsButton, NodeRelationsContents } from '@/components/canvas/node-relations';
import { snapshotFixture } from './fixtures';
import { projectNodeRelations, relationNeighborIds, relationUnlocatableHint } from './node-relations';
import type { ReferenceBindingRow } from './workspace-anchors';
import type { Snapshot } from './types';

const id = (n: number) => `50000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
function fixture(): Snapshot {
  const base = snapshotFixture();
  return { ...base,
    entities: [{ id: id(1), type: 'character', title: '引路师姐', revision: 2 }, { id: id(2), type: 'shot', title: '第三镜', revision: 1 }, { id: id(3), type: 'character', title: '引路师姐', revision: 2 }],
    boardItems: [{ id: id(30), entityId: id(1), x: 20, y: 30, revision: 1 }, { id: id(31), entityId: id(2), x: 400, y: 90, revision: 1 }],
    relations: [], referenceBindings: [],
    takes: [{ id: id(20), entityId: id(1), assetId: id(10), selected: false, revision: 1, createdAt: '2026-10-25T00:00:00Z' }, { id: id(21), entityId: id(2), assetId: id(11), selected: false, revision: 1, createdAt: '2026-10-25T00:00:00Z' }],
    assets: [{ id: id(10), projectId: base.project.id, name: '角色原件.png', mimeType: 'image/png', sha256: 'a'.repeat(64) }, { id: id(11), projectId: base.project.id, name: '第三镜原件.png', mimeType: 'image/png', sha256: 'b'.repeat(64) }],
    tracks: [], clips: [], captions: [],
  };
}
function scope(snapshot: Snapshot, entityId = id(2)) { return { projectId: snapshot.project.id, branchId: snapshot.project.branchId, entityId }; }
function binding(spec: Partial<ReferenceBindingRow['spec']> = {}): ReferenceBindingRow {
  return { id: id(40), revision: 1, spec: { sourceEntityId: id(1), targetEntityId: id(2), name: '角色参考', role: 'character', versionPolicy: 'fixed', takeId: id(20), sourceRevision: 2, polarity: 'include', origin: 'manual', status: 'confirmed', explanation: '', priority: 0, range: { kind: 'whole' }, ...spec }, sourceSnapshot: { entityId: id(1), entityRevision: 2, takeId: id(20), asset: { id: id(10), sha256: 'a'.repeat(64) } } };
}

describe('authorized one-hop node relations', () => {
  it('preserves relation direction and distinct self/reverse records without guessing from a repeated name', () => {
    const snapshot = fixture(); snapshot.relations = [
      { id: id(41), sourceId: id(1), targetId: id(2), type: 'character_in_shot', revision: 2 },
      { id: id(42), sourceId: id(2), targetId: id(1), type: 'reference', revision: 1 },
      { id: id(43), sourceId: id(2), targetId: id(2), type: 'custom', revision: 1 },
    ];
    const data = projectNodeRelations(snapshot, scope(snapshot));
    expect(data.rows).toHaveLength(3); expect(data.rows[0].from.id).toBe(id(1)); expect(data.rows[0].to.id).toBe(id(2));
    expect(data.rows.find(row => row.id === `relation:${id(42)}`)?.group).toBe('downstream');
    expect(data.rows.some(row => row.from.id === id(3) || row.to.id === id(3))).toBe(false);
    expect(relationNeighborIds(data)).toEqual([id(1)]);
  });
  it('omits unavailable endpoints and their identifiers, including provenance and binding history text', () => {
    const snapshot = fixture(), hidden = 'PRIVATE_OBJECT_NOT_AUTHORIZED';
    snapshot.relations = [{ id: 'PRIVATE_RELATION', sourceId: hidden, targetId: id(2), type: 'private', revision: 1 }];
    snapshot.referenceBindings = [binding({ sourceEntityId: hidden })];
    snapshot.takes[1].provenance = { referenceAssetIds: ['PRIVATE_ASSET'], original: { title: 'PRIVATE_SOURCE_BODY' } };
    const data = projectNodeRelations(snapshot, scope(snapshot));
    expect(data.rows).toEqual([]); expect(JSON.stringify(data)).not.toContain('PRIVATE_');
    const html = renderToStaticMarkup(createElement(NodeRelationsContents, { data, locatableIds: [], onLocate: vi.fn() }));
    expect(html).not.toContain('PRIVATE_'); expect(html).toContain('尚无已记录的联系');
  });
  it('rejects foreign projects or branches before building any relation rows', () => {
    const snapshot = fixture();
    expect(() => projectNodeRelations(snapshot, { ...scope(snapshot), projectId: id(999) })).toThrow(/工程或方案不一致/);
    expect(() => projectNodeRelations(snapshot, { ...scope(snapshot), branchId: id(999) })).toThrow(/工程或方案不一致/);
    expect(() => projectNodeRelations(snapshot, { ...scope(snapshot), branchId: '' })).toThrow(/工程或方案不一致/);
    expect(projectNodeRelations(snapshot, scope(snapshot, 'UNKNOWN_NODE'))).toMatchObject({ target: null, rows: [] });
  });
  it('keeps proposals, confirmed bindings, exclusions and removed references separate from actual inputs', () => {
    const snapshot = fixture(); snapshot.referenceBindings = [binding({ status: 'proposed' })];
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0]).toMatchObject({ status: 'planned', kind: 'reference', label: '计划参考' });
    snapshot.referenceBindings = [binding({ polarity: 'exclude' })];
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0]).toMatchObject({ status: 'recorded', label: '排除参考' });
    snapshot.referenceBindings = [binding({ status: 'removed' })];
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0]).toMatchObject({ status: 'inactive' });
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows.every(row => row.kind !== 'candidate-source')).toBe(true);
  });
  it('marks older fixed versions and mismatched original bytes for review without declaring a new generation', () => {
    const snapshot = fixture(); snapshot.referenceBindings = [binding({ sourceRevision: 1 })];
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0]).toMatchObject({ status: 'review', reason: expect.stringContaining('较早修订') });
    snapshot.referenceBindings = [{ ...binding(), sourceSnapshot: { asset: { id: id(10), sha256: 'c'.repeat(64) } } }];
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0]).toMatchObject({ status: 'review', reason: expect.stringContaining('不一致') });
  });
  it('does not spread a project-wide reference onto every shot', () => {
    const snapshot = fixture(); snapshot.referenceBindings = [binding({ targetEntityId: undefined })];
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows).toEqual([]);
    expect(projectNodeRelations(snapshot, scope(snapshot, id(1))).rows[0].to).toMatchObject({ kind: 'project', id: snapshot.project.id });
  });
  it('labels raw asset lists as provenance records rather than provider consumption', () => {
    const snapshot = fixture(); snapshot.takes[1].provenance = { runId: id(80), referenceAssetIds: [id(10)] };
    const row = projectNodeRelations(snapshot, scope(snapshot)).rows[0];
    expect(row).toMatchObject({ label: '产物记录的参考', status: 'recorded', kind: 'candidate-source', reason: expect.stringContaining('不足以证明供应商实际消费') });
    expect(row.from).toMatchObject({ id: id(10), kind: 'asset', locateId: id(1) });
    expect(projectNodeRelations(snapshot, scope(snapshot, id(1))).rows[0].to.id).toBe(id(21));
  });
  it('uses ordered submitted byte evidence conservatively and detects changed hashes', () => {
    const snapshot = fixture(); snapshot.takes[1].provenance = { runId: id(80), providerAdapter: 'recorded-adapter', referenceAssetIds: [id(10)], submittedReferences: [{ index: 1, sha256: 'a'.repeat(64), bytes: 1024 }] };
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0]).toMatchObject({ label: '回执记录的提交参考', reason: expect.stringContaining('不据此宣称模型实际读取效果') });
    snapshot.assets[0].sha256 = 'c'.repeat(64);
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0]).toMatchObject({ label: '产物记录的参考', status: 'review' });
  });
  it('does not combine a historical foreign branch with the current branch graph', () => {
    const snapshot = fixture(); snapshot.takes[1].provenance = { branchId: id(90), referenceAssetIds: [id(10)], runId: id(80) };
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows).toEqual([]);
  });
  it('requires ordered submission identity and does not infer it from a hash alone', () => {
    const snapshot = fixture();
    snapshot.takes[1].provenance = { referenceAssetIds: [id(10)], submittedReferences: [{ index: 1, sha256: 'a'.repeat(64), bytes: 1024 }] };
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0].label).toBe('产物记录的参考');
    Object.assign(snapshot.takes[1].provenance!, { runId: id(80), providerAdapter: 'recorded-adapter', submittedReferences: [{ index: 2, sha256: 'a'.repeat(64), bytes: 1024 }] });
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0].label).toBe('产物记录的参考');
    snapshot.assets[0].projectId = id(999);
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows).toEqual([]);
  });
  it('distinguishes adoption without timeline use from a timeline take that is currently unselected', () => {
    const snapshot = fixture(); snapshot.takes[1].selected = true;
    let rows = projectNodeRelations(snapshot, scope(snapshot)).rows;
    expect(rows.map(row => row.kind)).toEqual(['adoption']);
    snapshot.takes[1].selected = false;
    snapshot.tracks = [{ id: id(70), name: '画面轨', kind: 'video' }];
    snapshot.clips = [{ id: id(71), revision: 3, entityId: id(2), takeId: id(21), trackId: id(70), startTick: 1000, durationTick: 4000, timebase: 1000 }];
    rows = projectNodeRelations(snapshot, scope(snapshot)).rows;
    expect(rows.map(row => row.kind)).toEqual(['timeline']); expect(rows[0]).toMatchObject({ label: '已入时间线', status: 'current', reason: expect.stringContaining('不代表已渲染或交付') });
    snapshot.clips[0].timebase = 0;
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0]).toMatchObject({ label: '时间线记录待核对', status: 'review' });
  });
  it('keeps placeholders, rejected candidates and mismatched clip owners under review', () => {
    const snapshot = fixture();
    snapshot.tracks = [{ id: id(70), name: '画面轨', kind: 'video' }];
    snapshot.clips = [{ id: id(71), revision: 3, entityId: id(2), takeId: id(21), trackId: id(70), startTick: 0, durationTick: 4000, timebase: 1000, kind: 'placeholder' }];
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0].status).toBe('review');
    snapshot.clips[0].kind = undefined; snapshot.takes[1].status = 'rejected';
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0].status).toBe('review');
    snapshot.takes[1].status = undefined; snapshot.clips[0].entityId = id(1);
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows[0].status).toBe('review');
    snapshot.clips[0].takeId = null;
    expect(projectNodeRelations(snapshot, scope(snapshot)).rows).toEqual([]);
  });
  it('derives common-original records only from exact asset identity, with no guessed ownership', () => {
    const snapshot = fixture(); snapshot.takes[1].assetId = id(10);
    const shared = projectNodeRelations(snapshot, scope(snapshot, id(1))).rows;
    expect(shared).toHaveLength(1); expect(shared[0]).toMatchObject({ kind: 'shared', from: { id: id(1) }, to: { id: id(2) } });
    expect(shared.some(row => row.from.id === id(3) || row.to.id === id(3))).toBe(false);
  });
  it('never changes positions, references, take selection or the source snapshot', () => {
    const snapshot = fixture(); snapshot.referenceBindings = [binding()]; snapshot.takes[1].selected = true;
    const original = JSON.stringify(snapshot);
    projectNodeRelations(snapshot, scope(snapshot)); projectNodeRelations(snapshot, scope(snapshot, id(1)));
    expect(JSON.stringify(snapshot)).toBe(original);
  });
});

describe('node relation viewing controls', () => {
  it('offers an explicit keyboard-accessible node entry and does not invoke actions during rendering', () => {
    const open = vi.fn(), html = renderToStaticMarkup(createElement(NodeRelationsButton, { title: '第三镜', onClick: open }));
    expect(html).toContain('查看第三镜的关系'); expect(html).toContain('type="button"'); expect(open).not.toHaveBeenCalled();
  });
  it('shows a bounded range and continuation when a real snapshot has more than fifty one-hop records', () => {
    const snapshot = fixture(); snapshot.relations = Array.from({ length: 63 }, (_, n) => ({ id: id(n + 100), sourceId: id(1), targetId: id(2), type: 'character_in_shot', revision: 1 }));
    const locate = vi.fn(), data = projectNodeRelations(snapshot, scope(snapshot));
    const html = renderToStaticMarkup(createElement(NodeRelationsContents, { data, locatableIds: [id(1), id(2)], onLocate: locate }));
    expect(html).toContain('已显示 50 / 63 条已读取记录'); expect(html).toContain('加载更多关系');
    expect((html.match(/data-relation-kind="association"/g) ?? []).length).toBe(50);
    expect(html).toContain('aria-expanded="false"'); expect(locate).not.toHaveBeenCalled();
    expect(html).toContain('不是全工程历史或完整路径'); expect(html).not.toContain('PRIVATE_');
  });
});


describe('relationUnlocatableHint', () => {
  it('explains project endpoints as engineering scope rather than off-canvas nodes', () => {
    expect(relationUnlocatableHint({ id: 'p', kind: 'project', title: '工程', entityIds: [] }, '去向', [])).toContain('工程范围');
  });

  it('distinguishes multi-bound assets and unmounted clips from mere off-canvas nodes', () => {
    expect(relationUnlocatableHint({ id: 'a', kind: 'asset', title: '原件', entityIds: ['e1', 'e2'] }, '来源', [])).toContain('多个节点');
    expect(relationUnlocatableHint({ id: 'c', kind: 'clip', title: '片段', entityIds: [] }, '去向', [])).toContain('未挂节点');
  });

  it('says the object remains in the snapshot when locateId exists but is not on the current canvas', () => {
    const hint = relationUnlocatableHint({ id: 'e', kind: 'entity', title: '角色', entityIds: ['e'], locateId: 'e' }, '去向', []);
    expect(hint).toContain('未在当前画布显示');
    expect(hint).toContain('本工程快照');
  });
});
