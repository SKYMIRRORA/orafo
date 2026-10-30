import { describe, expect, it } from 'vitest';
import { OrafoApiError } from './http';
import {
  billingFilterKey, billingKind, billingLabel, channelKeyError, editableModel, emptyFilterMessage, modelDraftDiscardNotice, modelDraftIsDirty,
  groupModelsByVendorModality, linkableMissingNames, maskPreview, matchedLiveUpstreams,
  matchesModelFilters, modelDeskStats, modelManagementError, modelSaveKey,
  modelSaveRejectedBeforeWrite, modelState, modelStateExplanation, modelUpstreamAlias,
  nameRuleMatches, NAME_RULE, OPEN_FILTERS, parsePendingModelSave, type ModelMetadataSave,
} from './model-management'; /* dirty helpers imported below */
import type { ManagedModel } from './model-catalog';
import { applyCatalog } from './model-catalog';

const request: ModelMetadataSave = {
  commandId: 'd694399e-a0e2-49a9-978f-f73c6ad040fa',
  expectedRevision: 3,
  statusOnly: false,
  metadata: { id: 'image-01', revision: 3, name: '示例图片', summary: '示例说明', tags: '标签', modality: 'image', vendor: 'minimax', status: 0, endpoint: '', upstream: '' },
};

const failure = (status: number) => new OrafoApiError(status, { code: 'fixture', message: 'upstream http://private.test?apiKey=never-display' });

function row(partial: Partial<ManagedModel> & Pick<ManagedModel, 'id' | 'name'>): ManagedModel {
  return {
    modality: 'image',
    summary: '',
    ready: false,
    revision: 1,
    patterns: [],
    vendor: 'minimax',
    tags: '',
    nameRule: 0,
    status: 1,
    syncOfficial: 1,
    endpoints: ['image.generate'],
    boundChannels: [],
    missing: false,
    ...partial,
  };
}

describe('model management durable command identity', () => {
  it('round-trips the exact request and separates workspace and actor journals', () => {
    expect(parsePendingModelSave(JSON.stringify(request))).toEqual(request);
    expect(modelSaveKey('a', 'u')).not.toBe(modelSaveKey('b', 'u'));
    expect(modelSaveKey('a', 'u')).not.toBe(modelSaveKey('a', 'v'));
  });
  it('retains a typed decision metadata command without adding a decision model to ordinary media choices', () => {
    const decision: ManagedModel = { id: 'decision-model-preview', revision: 3, modality: 'decision', name: '百炼决策模型', summary: 'SDK资料，尚未开放生产执行', tags: 'decision', status: 1, vendor: 'aliyun', ready: false, syncOfficial: 1, endpoints: ['decision.systemone', 'decision.choose', 'decision.score'], patterns: ['decision-model-preview'], boundChannels: [], nameRule: 0, missing: false };
    const original = { ...request, metadata: editableModel(decision) };
    expect(parsePendingModelSave(JSON.stringify(original))).toEqual(original);
    expect(original.metadata).toMatchObject({ modality: 'decision', endpoint: '', upstream: '', revision: 3 });
    // Runtime JSON may contain additional modalities despite the narrower
    // media DTO. Its existing runtime whitelist must still exclude them.
    const choices = applyCatalog(JSON.parse(JSON.stringify([decision])));
    expect(choices.some(row => row.id === decision.id)).toBe(false);
    expect(choices.every(row => ['image', 'video', 'audio'].includes(row.modality))).toBe(true);
  });
  it('refuses malformed command IDs, mismatched revisions and incomplete old storage', () => {
    expect(parsePendingModelSave('{')).toBeNull();
    for (const value of [{ ...request, commandId: '-'.repeat(36) }, { ...request, expectedRevision: 4 }, { ...request, metadata: { ...request.metadata, tags: null as unknown as string } }, { ...request, metadata: { ...request.metadata, status: 7 } }]) expect(parsePendingModelSave(JSON.stringify(value))).toBeNull();
  });
  it('only clears a fresh explicitly rejected command; retries and unknown writes retain the original ID', () => {
    for (const status of [400, 401, 403, 409]) {
      expect(modelSaveRejectedBeforeWrite('save', failure(status))).toBe(true);
      expect(modelSaveRejectedBeforeWrite('retry', failure(status))).toBe(false);
      expect(modelSaveRejectedBeforeWrite('recover', failure(status))).toBe(false);
    }
    for (const status of [0, 408, 429, 500, 503]) expect(modelSaveRejectedBeforeWrite('save', failure(status))).toBe(false);
    expect(modelSaveRejectedBeforeWrite('save', new Error('unknown'))).toBe(false);
  });
  it('does not surface credentials, URLs or raw transport errors in management failures', () => {
    for (const error of [failure(400), failure(403), failure(409), failure(404), failure(503), new Error('secret')]) {
      expect(modelManagementError(error)).not.toMatch(/private\.test|apiKey|secret|upstream/);
    }
  });
  it('keeps unknown outcomes distinct from a rejection and matches the real suffix name-rule contract', () => {
    expect(modelManagementError(new Error('lost ACK'))).toBe('模型资料暂时无法确认，请保留原保存ID核对。');
    expect(modelManagementError(failure(404))).toContain('暂未找到');
    expect(modelManagementError(failure(404))).toContain('明确使用同一ID');
    expect(modelManagementError(failure(409))).toContain('原保存命令');
    // Gateway.modelNameMatches uses strings.HasSuffix for rule 3.
    expect(NAME_RULE[3]).toBe('后缀');
  });
  it('edits official presentation without creating a route and pins a custom upstream exactly', () => {
    const official = row({ id: 'image-01', name: '图片', summary: '说明', tags: 'tag', vendor: 'minimax', endpoints: ['image.generate'], patterns: ['image-01'], revision: 2 });
    expect(editableModel(official)).toMatchObject({ id: 'image-01', revision: 2, endpoint: '', upstream: '' });
    expect(editableModel({ ...official, id: 'custom', vendor: 'custom', patterns: ['studio-image'] })).toMatchObject({ endpoint: 'image.generate', upstream: 'studio-image' });
  });
});

describe('model management desk filters and grouping', () => {
  const catalog = [
    row({ id: 'a', name: 'Alpha', vendor: 'minimax', modality: 'image', ready: true, status: 1, billingModes: ['subscription', 'paygo'], activeBilling: 'subscription', upstream: 'up-a', tags: 'fast,pro', boundChannels: [{ name: 'ch-a', type: 'http' }] }),
    row({ id: 'b', name: 'Beta', vendor: 'volcengine', modality: 'video', ready: false, status: 1, billingModes: ['paygo'], patterns: ['beta-up'], tags: 'draft' }),
    row({ id: 'c', name: 'Gamma', vendor: 'minimax', modality: 'decision', ready: true, status: 0, endpoints: ['decision.choose'], billingModes: ['subscription'] }),
  ];

  it('classifies ready / partial / recorded / stopped and billing kinds without leaking keys', () => {
    expect(modelState(catalog[0])).toBe('ready');
    // Enabled + endpoints but not ready → partial readiness
    expect(modelState(catalog[1])).toBe('partial');
    expect(modelState(catalog[2])).toBe('stopped');
    expect(modelState(row({ id: 'lib', name: 'Lib', ready: false, status: 1, endpoints: [] }))).toBe('recorded');
    expect(modelState(row({ id: 'bill-gap', name: 'Gap', ready: true, status: 1, boundChannels: [{ name: 'ch', type: 'image' }], billingModes: [] }))).toBe('partial');
    expect(modelStateExplanation(catalog[1])).toMatch(/还没有接住/);
    expect(billingKind(catalog[0])).toBe('subscription-active');
    expect(billingLabel(catalog[0])).toContain('订阅');
    expect(billingFilterKey(catalog[0])).toBe('dual');
    expect(billingFilterKey(catalog[1])).toBe('paygo');
    expect(billingFilterKey(catalog[2])).toBe('subscription');
    expect(modelUpstreamAlias(catalog[0])).toBe('up-a');
    expect(modelUpstreamAlias(catalog[1])).toBe('beta-up');
  });

  it('filters by vendor, modality, state, billing, tag and free-text including upstream alias', () => {
    const vendorName = (id: string) => ({ minimax: 'MiniMax', volcengine: '火山' }[id] ?? id);
    expect(catalog.filter(item => matchesModelFilters(item, { ...OPEN_FILTERS, vendor: 'minimax' }, '', vendorName))).toHaveLength(2);
    expect(catalog.filter(item => matchesModelFilters(item, { ...OPEN_FILTERS, modality: 'decision' }, '', vendorName))).toHaveLength(1);
    expect(catalog.filter(item => matchesModelFilters(item, { ...OPEN_FILTERS, state: 'ready' }, '', vendorName))).toHaveLength(1);
    expect(catalog.filter(item => matchesModelFilters(item, { ...OPEN_FILTERS, billing: 'dual' }, '', vendorName)).map(item => item.id)).toEqual(['a']);
    expect(catalog.filter(item => matchesModelFilters(item, { ...OPEN_FILTERS, billing: 'paygo' }, '', vendorName)).map(item => item.id)).toEqual(['b']);
    expect(catalog.filter(item => matchesModelFilters(item, { ...OPEN_FILTERS, tag: 'fast' }, '', vendorName)).map(item => item.id)).toEqual(['a']);
    expect(catalog.filter(item => matchesModelFilters(item, OPEN_FILTERS, 'beta-up', vendorName)).map(item => item.id)).toEqual(['b']);
    expect(catalog.filter(item => matchesModelFilters(item, OPEN_FILTERS, 'ch-a', vendorName)).map(item => item.id)).toEqual(['a']);
  });

  it('groups vendor → modality with ready models first and reports desk stats', () => {
    const vendorName = (id: string) => ({ minimax: 'MiniMax', volcengine: '火山引擎' }[id] ?? id);
    const groups = groupModelsByVendorModality(catalog, vendorName, ['minimax', 'volcengine']);
    expect(groups.map(item => item.vendorId)).toEqual(['minimax', 'volcengine']);
    expect(groups[0].modalities.map(item => item.modality)).toEqual(['image', 'decision']);
    expect(groups[0].modalities[0].models.map(item => item.id)).toEqual(['a']);
    expect(modelDeskStats(catalog)).toEqual({ ready: 1, partial: 1, recorded: 0, stopped: 1, dual: 1, decision: 1, total: 3 });
    expect(emptyFilterMessage({ ...OPEN_FILTERS, state: 'ready' }, '', false)).toMatch(/筛选/);
    expect(emptyFilterMessage(OPEN_FILTERS, 'zzz', false)).toMatch(/搜索/);
    expect(emptyFilterMessage(OPEN_FILTERS, '', true)).toMatch(/还没有/);
  });
});


describe('model management connections and channel keys', () => {
  it('matches name rules and links live / missing upstreams without inventing routes', () => {
    expect(nameRuleMatches(0, 'image-01', 'image-01')).toBe(true);
    expect(nameRuleMatches(1, 'MiniMax', 'MiniMax-H3')).toBe(true);
    expect(nameRuleMatches(2, 'H3', 'MiniMax-H3-Max')).toBe(true);
    expect(nameRuleMatches(3, '-Max', 'MiniMax-H3-Max')).toBe(true);
    expect(nameRuleMatches(0, '', 'x')).toBe(false);
    const desk = {
      vendors: [{ id: 'minimax', name: 'MiniMax', count: 1 }],
      models: [row({ id: 'image-01', name: 'image-01', ready: true, upstream: 'image-01', patterns: ['image-01'] })],
      missing: ['studio-image', 'other-custom'],
    };
    const cover = row({ id: 'custom', name: 'Custom', vendor: 'custom', patterns: ['studio-image'], nameRule: 0 });
    expect(matchedLiveUpstreams(cover, desk)).toEqual(['studio-image']);
    expect(linkableMissingNames(cover, desk)).toEqual(['studio-image']);
    expect(linkableMissingNames(row({ id: 'x', name: 'x', patterns: ['nope'] }), desk)).toEqual([]);
  });

  it('masks channel keys and keeps key errors free of secrets', () => {
    expect(maskPreview('sk-api-abcdefghijk')).toBe('sk-api-••••hijk');
    expect(maskPreview('sk-cp-12')).toMatch(/^sk-cp-/);
    expect(maskPreview('')).toBe('');
    for (const status of [400, 403, 409, 503]) {
      expect(channelKeyError(failure(status))).not.toMatch(/private\.test|apiKey|secret/);
    }
  });

  it('uses wait text for decision partial explanation when capability is not ready', () => {
    const note = modelStateExplanation({
      status: 1,
      ready: false,
      endpoints: ['decision.choose'],
      modality: 'decision',
      wait: '待配置决策通道及版本化价格',
    });
    expect(note).toContain('待配置决策通道');
  });
});


describe('model draft leave honesty', () => {
  const base = { id: 'm1', revision: 1, modality: 'image', name: 'A', summary: '', tags: '', status: 1, vendor: 'custom', endpoint: 'x', upstream: 'y' };
  it('detects dirty draft fields', () => {
    expect(modelDraftIsDirty(base, base)).toBe(false);
    expect(modelDraftIsDirty({ ...base, name: 'B' }, base)).toBe(true);
  });
  it('explains discard does not keep form draft', () => {
    expect(modelDraftDiscardNotice()).toMatch(/草稿/);
  });
});
