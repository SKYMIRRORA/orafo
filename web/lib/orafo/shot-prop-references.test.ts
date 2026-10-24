import { describe, expect, it, vi } from 'vitest';
import { snapshotFixture, ids } from './fixtures';
import type { Snapshot } from './types';
import { shotPropReferences, shotPropReferenceFingerprint } from './shot-prop-references';
import { buildReferenceFence } from './reference-fence';
import { conversationReferenceManifest } from './conversation-draft-source';
import { snapshotToProject } from './mapping';
import { creationSkillFingerprint } from './creation-skills';
import { ProjectProduction, type ProductionDeps } from './production';
import { planCommands } from './diff';

const id = (n: number) => `b3240000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const sha = 'c'.repeat(64);
function fixture(): Snapshot {
  const s = snapshotFixture(); s.referenceBindings = [];
  for (const asset of s.assets) asset.sha256 ??= 'a'.repeat(64);
  s.entities.push({ id: id(1), type: 'prop', title: '破封信封', content: '原著中有裂开的封口', revision: 3 });
  s.assets.push({ id: id(3), mimeType: 'image/png', sha256: sha });
  s.takes.push({ id: id(2), entityId: id(1), assetId: id(3), status: 'accepted', selected: true, revision: 2, createdAt: '2026-10-24T00:00:00Z' });
  s.referenceBindings.push({ id: id(4), revision: 1, sourceEntityId: id(1), targetEntityId: ids.shot1, spec: { sourceEntityId: id(1), targetEntityId: ids.shot1, sourceRevision: 3, takeId: id(2), role: 'object', versionPolicy: 'fixed', name: '信封外观', explanation: '', priority: 50, polarity: 'include', origin: 'manual', status: 'confirmed', range: { kind: 'whole' } }, sourceSnapshot: { entityId: id(1), entityRevision: 3, takeId: id(2), takeRevision: 2, asset: { id: id(3), sha256: sha } } });
  return s;
}

describe('original shot-specific prop binding projection', () => {
  it('pins the real selected prop Take and original Asset through the confirmed binding', () => {
    const s = fixture(), read = shotPropReferences(s, ids.shot1);
    expect(read.references).toEqual([{ entityId: id(1), takeId: id(2), assetId: id(3), url: `/api/v1/assets/${id(3)}/file`, sourceVersion: { entityRevision: 3, takeRevision: 2, sha256: sha, bindingId: id(4), bindingRevision: 1 } }]);
    expect(read.target).toEqual({ entityId: ids.shot1, entityRevision: 4, propBindings: [{ bindingId: id(4), bindingRevision: 1 }] });
    expect(buildReferenceFence(s, [id(3)], read.references, ids.shot1)).toEqual({ references: [{ entityId: id(1), takeId: id(2), assetId: id(3), sourceVersion: read.references[0].sourceVersion }], target: read.target });
  });
  it('freezes an explicit empty set without upgrading a legacy snapshot or unrelated target', () => {
    const s = fixture();
    expect(shotPropReferences(s, ids.shot2).target?.propBindings).toEqual([]);
    expect(shotPropReferences(s, ids.story)).toEqual({ references: [] });
    delete s.referenceBindings;
    expect(shotPropReferences(s, ids.shot1)).toEqual({ references: [] });
  });
  it.each(['pending', 'current', 'unselected', 'unaccepted', 'source revision', 'take revision', 'original hash', 'missing source'] as const)('refuses %s rather than dropping or replacing a fixed prop', change => {
    const s = fixture(), b = s.referenceBindings![0], e = s.entities.find(x => x.id === id(1))!, t = s.takes.find(x => x.id === id(2))!;
    if (change === 'pending') b.spec.status = 'proposed';
    if (change === 'current') b.spec.versionPolicy = 'current';
    if (change === 'unselected') t.selected = false;
    if (change === 'unaccepted') t.status = 'candidate';
    if (change === 'source revision') e.revision++;
    if (change === 'take revision') t.revision++;
    if (change === 'original hash') s.assets.find(x => x.id === id(3))!.sha256 = 'd'.repeat(64);
    if (change === 'missing source') s.entities = s.entities.filter(x => x.id !== id(1));
    expect(() => shotPropReferences(s, ids.shot1)).toThrow('道具引用已变化');
  });
  it('ignores explicitly removed, rejected and negative selections but rejects duplicate source bindings', () => {
    for (const status of ['removed', 'rejected'] as const) { const s = fixture(); s.referenceBindings![0].spec.status = status; expect(shotPropReferences(s, ids.shot1).references).toEqual([]); }
    const s = fixture(); s.referenceBindings![0].spec.polarity = 'exclude'; expect(shotPropReferences(s, ids.shot1).references).toEqual([]);
    s.referenceBindings![0].spec.polarity = 'include'; s.referenceBindings!.push({ ...structuredClone(s.referenceBindings![0]), id: id(5) });
    expect(() => shotPropReferences(s, ids.shot1)).toThrow('道具引用已变化');
  });
  it('does not let the confirmation omit a prop or substitute another fixed binding revision', () => {
    const s = fixture(), refs = shotPropReferences(s, ids.shot1).references;
    expect(() => buildReferenceFence(s, [], [], ids.shot1)).toThrow('不能遗漏');
    refs[0].sourceVersion!.bindingRevision = refs[0].sourceVersion!.bindingRevision! + 1;
    expect(() => buildReferenceFence(s, [id(3)], refs, ids.shot1)).toThrow('道具原件');
  });
  it('changes only the using shot draft/proposal basis when the prop or its selected original changes', () => {
    const s = fixture(), a = conversationReferenceManifest(s, ids.shot1), b = conversationReferenceManifest(s, ids.shot2);
    const p = snapshotToProject(s).project, before = creationSkillFingerprint(p);
    expect(a.attachments.find(x => x.entityId === id(1))?.sourceVersion?.bindingId).toBe(id(4));
    expect(p.shots.find(x => x.id === ids.shot1)?.propReferenceBasis).toBe(shotPropReferenceFingerprint(s, ids.shot1));
    s.entities.find(x => x.id === id(1))!.revision++;
    expect(conversationReferenceManifest(s, ids.shot1)).not.toEqual(a);
    expect(conversationReferenceManifest(s, ids.shot2)).toEqual(b);
    expect(creationSkillFingerprint(snapshotToProject(s).project)).not.toBe(before);
  });
  it('never persists a derived prop basis as a second relationship or entity property', () => {
    const { project, index } = snapshotToProject(fixture()), next = structuredClone(project);
    next.shots.find(row => row.id === ids.shot1)!.propReferenceBasis = 'new-current-source-basis';
    expect(planCommands(project, next, index)).toEqual([]);
  });
  it('the normal Production quote/confirmation/POST carries the exact same prop Asset and target fence', async () => {
    const s = fixture(); s.relations = [];
    const api = { createImageRun: vi.fn(async input => ({ ...input, state: 'queued', planRevision: 1, modality: 'image', scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot1] }, createdAt: '2026-10-24T00:00:00Z', updatedAt: '2026-10-24T00:00:00Z' })), listRuns: vi.fn(async () => []), cancelRun: vi.fn(), resumeRun: vi.fn() } satisfies ProductionDeps['api'];
    const stored = new Map<string, string>();
    const p = new ProjectProduction({ projectId: ids.project, branchId: ids.branch, api, ensure: vi.fn(), refresh: vi.fn(), journalOwner: { userId: id(101), workspaceId: id(102) }, storage: { getItem: key => stored.get(key) ?? null, setItem: (key, value) => { stored.set(key, value); } } });
    try {
      p.setSnapshot(s); const plan = p.planImageReferences(ids.shot1, '特写信封');
      expect(plan.assetIds).toEqual([id(3)]);
      await p.generate({ cardId: ids.shot1, count: 1, goal: '特写信封', size: '1536x864', referenceAssetIds: plan.assetIds, referenceSnapshot: plan.sourceSnapshot });
      expect(api.createImageRun).toHaveBeenCalledWith(expect.objectContaining({ referenceAssetIds: [id(3)], referenceFence: expect.objectContaining({ target: { entityId: ids.shot1, entityRevision: 4, propBindings: [{ bindingId: id(4), bindingRevision: 1 }] } }) }));
      const old = structuredClone(plan); s.referenceBindings![0].revision++; p.setSnapshot(s);
      await expect(p.generate({ cardId: ids.shot1, count: 1, goal: '特写信封', size: '1536x864', referenceAssetIds: old.assetIds, referenceSnapshot: old.sourceSnapshot })).rejects.toThrow('道具原件');
      expect(api.createImageRun).toHaveBeenCalledTimes(1);
    } finally { p.dispose(); }
  });
  it('invalidates the using shot draft and prepare when a current canon basis note changes', () => {
    const s = fixture(), prop = s.entities.find(row => row.id === id(1))!;
    const noteIds = [id(21), id(22), id(23)];
    s.entities.push(...noteIds.map(noteId => ({ id: noteId, type: 'note' as const, title: '原来源资料', content: '{}', revision: 1 })));
    prop.properties = { novelCanonSources: [{ scope: { projectId: ids.project, branchId: ids.branch, scriptId: ids.story }, basisRevisions: Object.fromEntries(noteIds.map(noteId => [noteId, 1])) }] };
    const a = conversationReferenceManifest(s, ids.shot1), b = conversationReferenceManifest(s, ids.shot2);
    expect(shotPropReferences(s, ids.shot1).references).toHaveLength(1);
    s.entities.find(row => row.id === id(22))!.revision++;
    expect(conversationReferenceManifest(s, ids.shot1)).not.toEqual(a);
    expect(conversationReferenceManifest(s, ids.shot2)).toEqual(b);
    expect(() => shotPropReferences(s, ids.shot1)).toThrow('道具引用已变化');
    // An explicit current reassociation can recover without deleting history.
    (prop.properties.novelCanonSources as unknown[]).push({ scope: { projectId: ids.project, branchId: ids.branch, scriptId: ids.story }, basisRevisions: { [id(21)]: 1, [id(22)]: 2, [id(23)]: 1 } });
    expect(shotPropReferences(s, ids.shot1).references).toHaveLength(1);
  });

  function episodeFixture(): Snapshot {
    const s = fixture(), parentProject = id(101), parentBranch = id(102), parentScript = id(103);
    const pins = { [id(111)]: 2, [id(112)]: 3, [id(113)]: 4 };
    s.assets.find(asset => asset.id === id(3))!.projectId = parentProject;
    s.entities.find(entity => entity.id === id(1))!.properties = { novelCanonSources: [{ scope: { projectId: parentProject, branchId: parentBranch, scriptId: parentScript }, basisRevisions: pins }] };
    s.propAssetReferences = [{ id: id(121), entityId: id(1), takeId: id(2), assetId: id(3), linkId: id(122), fresh: true,
      origin: { linkId: id(122), linkRevision: 1, sourceProjectId: parentProject, sourceBranchId: parentBranch, sourceScriptId: parentScript, sourceEntityId: id(123), sourceEntityRevision: 3, sourceTakeId: id(124), sourceTakeRevision: 1, sourceTakeStatus: 'candidate', assetId: id(3), sha256: sha, commandId: id(125), basisRevisions: pins },
      current: { linkRevision: 1, linkActive: true, parentStatus: 'active', sourceEntityRevision: 3, sourceTakeRevision: 1, sourceTakeStatus: 'candidate', basis: Object.entries(pins).map(([id, pinned]) => ({ id, pinned, revision: pinned, type: 'note' })) }, currentDigest: 'd'.repeat(64) }];
    return s;
  }

  it('uses the original parent Asset only with the exact server-projected child Take origin, without copying parent notes', () => {
    const s = episodeFixture();
    expect(s.entities.some(entity => entity.id === id(111))).toBe(false);
    expect(shotPropReferences(s, ids.shot1).references[0].assetId).toBe(id(3));
    expect(buildReferenceFence(s, [id(3)], shotPropReferences(s, ids.shot1).references, ids.shot1).target?.entityId).toBe(ids.shot1);
    expect(conversationReferenceManifest(s, ids.shot1).attachments.find(row => row.entityId === id(1))?.assetId).toBe(id(3));
  });

  it.each(['missing grant', 'wrong child Take', 'wrong Asset', 'stale', 'missing server source pin', 'changed source pin', 'wrong origin project', 'changed original bytes', 'duplicate grant'] as const)('keeps foreign originals blocked for %s', change => {
    const s = episodeFixture(), grant = s.propAssetReferences![0];
    if (change === 'missing grant') s.propAssetReferences = [];
    if (change === 'wrong child Take') grant.takeId = id(199);
    if (change === 'wrong Asset') grant.assetId = id(199);
    if (change === 'stale') grant.fresh = false;
    if (change === 'missing server source pin') delete ((grant.origin as Record<string, unknown>).basisRevisions as Record<string, number>)[id(111)];
    if (change === 'changed source pin') ((grant.current as Record<string, unknown>).basis as { revision: number }[])[0].revision++;
    if (change === 'wrong origin project') (grant.origin as Record<string, unknown>).sourceProjectId = id(199);
    if (change === 'changed original bytes') s.assets.find(row => row.id === id(3))!.sha256 = 'e'.repeat(64);
    if (change === 'duplicate grant') s.propAssetReferences!.push(structuredClone(grant));
    expect(() => shotPropReferences(s, ids.shot1)).toThrow('道具引用已变化');
  });

  it('uses the server origin rather than mutable copied metadata and keeps manual parent props independent of canon', () => {
    const s = episodeFixture();
    s.entities.find(row => row.id === id(1))!.properties = {};
    expect(shotPropReferences(s, ids.shot1).references).toHaveLength(1);
    const grant = s.propAssetReferences![0];
    (grant.origin as Record<string, unknown>).basisRevisions = {};
    (grant.current as Record<string, unknown>).basis = [];
    expect(shotPropReferences(s, ids.shot1).references).toHaveLength(1);
    grant.fresh = false;
    expect(() => shotPropReferences(s, ids.shot1)).toThrow('道具引用已变化');
  });

  it('invalidates only the using shot when original parent facts change, while preserving its readable local draft', () => {
    const s = episodeFixture(), a = conversationReferenceManifest(s, ids.shot1), b = conversationReferenceManifest(s, ids.shot2);
    const before = creationSkillFingerprint(snapshotToProject(s).project);
    s.propAssetReferences![0].fresh = false;
    s.propAssetReferences![0].reason = '原著资料已更新';
    s.propAssetReferences![0].currentDigest = 'f'.repeat(64);
    expect(conversationReferenceManifest(s, ids.shot1)).not.toEqual(a);
    expect(conversationReferenceManifest(s, ids.shot2)).toEqual(b);
    expect(creationSkillFingerprint(snapshotToProject(s).project)).not.toBe(before);
    expect(() => shotPropReferences(s, ids.shot1)).toThrow('道具引用已变化');
    const onceStale = shotPropReferenceFingerprint(s, ids.shot1);
    s.propAssetReferences![0].currentDigest = 'a'.repeat(64);
    expect(shotPropReferenceFingerprint(s, ids.shot1)).not.toBe(onceStale);
  });
});
