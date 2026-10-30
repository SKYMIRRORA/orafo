import type { ManagedModel, ModelDesk } from './model-catalog';
import { OrafoApiError } from './http';

export type ModelMetadata = { id: string; revision: number; modality: string; name: string; summary: string; tags: string; status: number; vendor: string; endpoint: string; upstream: string };
export type ModelManagementView = { desk: ModelDesk; missingMetadata: ModelMetadata[] };
export type ModelMetadataSave = { commandId: string; expectedRevision: number; statusOnly: boolean; metadata: ModelMetadata };

export type ModelState = 'ready' | 'partial' | 'recorded' | 'stopped';
export type BillingKind = 'subscription' | 'paygo' | 'dual' | 'subscription-active' | 'paygo-active' | '';
export type ModelFilters = { vendor: string; modality: string; state: string; billing: string; tag: string };

export const STATE_LABEL = { ready: '已接入', partial: '部分就绪', recorded: '已记录', stopped: '已停用' } as const;
export const MODALITY_LABEL: Record<string, string> = { image: '图片', video: '视频', audio: '音频', text: '文本', dictation: '听写', transcription: '转写', decision: '决策' };
export const MODALITY_ORDER = ['image', 'video', 'audio', 'text', 'dictation', 'transcription', 'decision'] as const;
export const OPEN_FILTERS: ModelFilters = { vendor: 'all', modality: 'all', state: 'all', billing: 'all', tag: 'all' };
export const NAME_RULE = ['精确', '前缀', '包含', '后缀'] as const;
export function parseModelMetadataDraft(value: unknown): ModelMetadata | null {
  if (!value || typeof value !== 'object') return null;
  const row = value as ModelMetadata;
  if (!['id', 'modality', 'name', 'summary', 'tags', 'vendor', 'endpoint', 'upstream'].every(key => typeof row[key as keyof ModelMetadata] === 'string') || !row.id || !Number.isSafeInteger(row.revision) || row.revision < 0 || ![0, 1].includes(row.status)) return null;
  if (row.name.length > 120 || row.summary.length > 2000 || row.tags.length > 300) return null;
  return { id: row.id, revision: row.revision, modality: row.modality, name: row.name, summary: row.summary, tags: row.tags, status: row.status, vendor: row.vendor, endpoint: row.endpoint, upstream: row.upstream };
}

export function editableModel(row: ManagedModel): ModelMetadata {
  const custom = row.vendor === 'custom';
  return { id: row.id, revision: row.revision ?? 0, modality: row.modality, name: row.name, summary: row.summary, tags: row.tags, status: row.status, vendor: row.vendor, endpoint: custom ? row.endpoints[0] ?? '' : '', upstream: custom ? row.patterns?.[0] ?? row.upstream ?? '' : '' };
}

export function modelSaveKey(workspace: string, actor: string) { return `orafo:model-metadata-pending:v1:${workspace}:${actor}`; }

export function parsePendingModelSave(raw: string | null): ModelMetadataSave | null {
  if (!raw) return null;
  try {
    const value = JSON.parse(raw) as ModelMetadataSave;
    if (typeof value.commandId !== 'string' || !/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(value.commandId) || !Number.isSafeInteger(value.expectedRevision) || value.expectedRevision < 0 || typeof value.statusOnly !== 'boolean' || !value.metadata || value.metadata.revision !== value.expectedRevision) return null;
    const row = value.metadata;
    if (!['id', 'name', 'summary', 'tags', 'vendor', 'endpoint', 'upstream'].every(field => typeof row[field as keyof ModelMetadata] === 'string') || !row.id || !row.name || !['image', 'video', 'audio', 'text', 'dictation', 'transcription', 'decision'].includes(row.modality) || ![0, 1].includes(row.status)) return null;
    return value;
  } catch { return null; }
}

// Only a fresh command's explicit rejection establishes that this newly chosen
// ID did not save. A retry or query can never discard an earlier unknown write.
export function modelSaveRejectedBeforeWrite(action: 'save' | 'recover' | 'retry', error: unknown): boolean {
  return action === 'save' && error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status);
}

export function modelManagementError(error: unknown): string {
  if (error instanceof OrafoApiError) {
    if (error.status === 409) return '模型资料或原保存命令有变化，请刷新核对原请求与当前版本。';
    if (error.status === 401 || error.status === 403) return '当前开发者权限暂不可用，请先核对登录身份；未确认的原请求继续按原ID查询。';
    if (error.status === 400) return '模型资料不完整或版本无效，请核对后再保存。';
    if (error.status === 404) return '原保存结果暂未找到，请保留原ID查询，或明确使用同一ID重新提交。';
  }
  return '模型资料暂时无法确认，请保留原保存ID核对。';
}

export function splitModelTags(tags: string) {
  return [...new Set(tags.split(/[,，、;；\s]+/).map(item => item.trim()).filter(Boolean))];
}

export type ModelStateInput = {
  status: number;
  ready: boolean;
  endpoints?: string[];
  boundChannels?: { name: string; type: string }[];
  billingModes?: string[];
  modality?: string;
  wait?: string;
};

export function modelState(row: ModelStateInput): ModelState {
  if (row.status === 0) return 'stopped';
  if (row.ready) {
    const bound = row.boundChannels?.length ?? 0;
    const modes = row.billingModes?.length ?? 0;
    // Metadata enabled and capability matched, but billing modes missing on a bound channel.
    if (bound > 0 && modes === 0) return 'partial';
    return 'ready';
  }
  const endpoints = row.endpoints?.filter(Boolean).length ?? 0;
  // Enabled metadata with declared endpoints, but live capability has not matched yet.
  if (endpoints > 0) return 'partial';
  return 'recorded';
}

/** Card / detail explanation. Never invents adapters, prices, or routing. */
export function modelStateExplanation(row: ModelStateInput): string {
  switch (modelState(row)) {
    case 'stopped':
      return '资料已停用。新的发送会被拦住。已经发出的任务和未知结果仍按原编号查询。';
    case 'ready':
      return '资料已启用，且端点已对上活着的通道。有没有密钥、能不能报价，还要各自核对。';
    case 'partial':
      if (row.ready) {
        return '通道能力已对上，但计费模式尚未登记完整。可在通道钥匙中检查网络；鉴权、报价和实际生成仍需分别核对。';
      }
      if (row.modality === 'decision') {
        return row.wait?.trim() || '独立决策需配置通道和版本化价格，再核对本次报价。资料启用不等于当前服务已可派发。';
      }
      return '资料已启用并声明了端点，但当前通道还没有接住这个上游名字。';
    case 'recorded':
      return '资料已登记。没有端点或只作记录，发送时仍会说通道没接上。';
  }
}

export function nameRuleMatches(rule: number, pattern: string, model: string): boolean {
  const p = pattern.trim();
  const m = model.trim();
  if (!p || !m) return false;
  switch (rule) {
    case 1: return m.startsWith(p);
    case 2: return m.includes(p);
    case 3: return m.endsWith(p);
    default: return m === p;
  }
}

function rowPatterns(row: Pick<ManagedModel, 'upstream' | 'patterns'>): string[] {
  const out: string[] = [];
  for (const item of row.patterns ?? []) {
    const value = item?.trim();
    if (value && !out.includes(value)) out.push(value);
  }
  const upstream = (row.upstream || '').trim();
  if (upstream && !out.includes(upstream)) out.push(upstream);
  return out;
}

/** Live upstream names (desk.missing + ready models) covered by this row's nameRule/patterns. */
export function matchedLiveUpstreams(row: ManagedModel, desk: ModelDesk): string[] {
  const candidates = new Set<string>();
  for (const name of desk.missing ?? []) {
    const value = name?.trim();
    if (value) candidates.add(value);
  }
  for (const model of desk.models ?? []) {
    if (!model.ready) continue;
    const upstream = (model.upstream || model.configuredModel || '').trim();
    if (upstream) candidates.add(upstream);
    for (const pattern of model.patterns ?? []) {
      const value = pattern?.trim();
      if (value) candidates.add(value);
    }
  }
  const patterns = rowPatterns(row);
  const out: string[] = [];
  for (const name of candidates) {
    if (patterns.some(pattern => nameRuleMatches(row.nameRule, pattern, name)) && !out.includes(name)) {
      out.push(name);
    }
  }
  return out.sort((a, b) => a.localeCompare(b, 'zh'));
}

/** Missing desk names this row's patterns would cover — useful for linking「补充资料」. */
export function linkableMissingNames(row: ManagedModel, desk: ModelDesk): string[] {
  const patterns = rowPatterns(row);
  const out: string[] = [];
  for (const name of desk.missing ?? []) {
    const value = name?.trim();
    if (!value) continue;
    if (patterns.some(pattern => nameRuleMatches(row.nameRule, pattern, value)) && !out.includes(value)) {
      out.push(value);
    }
  }
  return out.sort((a, b) => a.localeCompare(b, 'zh'));
}

export type ChannelKeySlot = {
  id: string;
  channel: string;
  label: string;
  envVar: string;
  side: string;
  vendor: string;
  prefixHint: string;
  configured: boolean;
  mask?: string;
  billingMode?: string;
};

export type ChannelKeysView = { slots: ChannelKeySlot[] };
export type ChannelKeyUpdate = { envVar: string; value: string };

export function channelKeyError(error: unknown): string {
  if (error instanceof OrafoApiError) {
    if (error.status === 409) return 'backend/.env.local 已在其他位置修改，请刷新后重试。';
    if (error.status === 401 || error.status === 403) return '当前开发者权限暂不可用，请先核对登录身份。';
    if (error.status === 400) return '钥匙槽无效、前缀不符或文件不可写，请核对后再保存。';
  }
  return '通道钥匙暂时无法确认，请稍后重试。原始密钥不会出现在本页。';
}

export function maskPreview(value: string): string {
  const key = value.trim();
  if (!key) return '';
  const prefixes = ['sk-cp-', 'sk-api-', 'sk-sp-', 'sk-'];
  const prefix = prefixes.find(item => key.startsWith(item)) ?? '';
  if (key.length <= 4) return `${prefix}••••`;
  return `${prefix}••••${key.slice(-4)}`;
}

export function billingKind(row: { activeBilling?: string; billingModes?: string[] }): BillingKind {
  if (row.activeBilling === 'subscription') return 'subscription-active';
  if (row.activeBilling === 'paygo') return 'paygo-active';
  const modes = row.billingModes ?? [];
  if (modes.includes('subscription') && modes.includes('paygo')) return 'dual';
  if (modes.includes('subscription')) return 'subscription';
  if (modes.includes('paygo')) return 'paygo';
  return '';
}

export function billingLabel(row: { activeBilling?: string; billingModes?: string[] }) {
  switch (billingKind(row)) {
    case 'subscription-active': return '订阅优先';
    case 'paygo-active': return '按量优先';
    case 'dual': return '双计费';
    case 'subscription': return '订阅';
    case 'paygo': return '按量';
    default: return '';
  }
}

export function billingFilterKey(row: { activeBilling?: string; billingModes?: string[] }) {
  const modes = row.billingModes ?? [];
  // Dual means the metadata registers both modes, even if one is currently preferred.
  if (modes.includes('subscription') && modes.includes('paygo')) return 'dual';
  if (row.activeBilling === 'subscription' || modes.includes('subscription')) return 'subscription';
  if (row.activeBilling === 'paygo' || modes.includes('paygo')) return 'paygo';
  return 'none';
}

export function modelUpstreamAlias(row: Pick<ManagedModel, 'upstream' | 'patterns'>) {
  return (row.upstream || row.patterns?.[0] || '').trim();
}

export function matchesModelFilters(
  row: ManagedModel,
  filters: ModelFilters,
  query: string,
  vendorName: (id: string) => string,
) {
  if (filters.vendor !== 'all' && row.vendor !== filters.vendor) return false;
  if (filters.modality !== 'all' && row.modality !== filters.modality) return false;
  if (filters.state !== 'all' && modelState(row) !== filters.state) return false;
  if (filters.billing !== 'all' && billingFilterKey(row) !== filters.billing) return false;
  if (filters.tag !== 'all' && !splitModelTags(row.tags).includes(filters.tag)) return false;
  const needle = query.trim().toLowerCase();
  if (!needle) return true;
  const hay = [
    row.name, row.summary, row.tags, row.id, row.vendor, vendorName(row.vendor),
    row.modality, MODALITY_LABEL[row.modality] ?? '', modelUpstreamAlias(row),
    ...(row.endpoints ?? []), ...(row.patterns ?? []),
    ...(row.boundChannels?.map(item => item.name) ?? []),
  ].join('\n').toLowerCase();
  return hay.includes(needle);
}

export function modelDeskStats(rows: ManagedModel[]) {
  let ready = 0, partial = 0, recorded = 0, stopped = 0, dual = 0, decision = 0;
  for (const row of rows) {
    const state = modelState(row);
    if (state === 'ready') ready++;
    else if (state === 'partial') partial++;
    else if (state === 'recorded') recorded++;
    else stopped++;
    if (billingFilterKey(row) === 'dual') dual++;
    if (row.modality === 'decision') decision++;
  }
  return { ready, partial, recorded, stopped, dual, decision, total: rows.length };
}

export type VendorModalityGroup = {
  vendorId: string;
  vendorName: string;
  modalities: { modality: string; label: string; models: ManagedModel[] }[];
};

export function groupModelsByVendorModality(
  rows: ManagedModel[],
  vendorName: (id: string) => string,
  vendorOrder: string[],
): VendorModalityGroup[] {
  const byVendor = new Map<string, ManagedModel[]>();
  for (const row of rows) {
    const key = row.vendor || '';
    const list = byVendor.get(key) ?? [];
    list.push(row);
    byVendor.set(key, list);
  }
  const ordered = [
    ...vendorOrder.filter(id => byVendor.has(id)),
    ...[...byVendor.keys()].filter(id => !vendorOrder.includes(id)).sort((a, b) => vendorName(a).localeCompare(vendorName(b), 'zh')),
  ];
  return ordered.map(vendorId => {
    const models = byVendor.get(vendorId) ?? [];
    const byModality = new Map<string, ManagedModel[]>();
    for (const row of models) {
      const list = byModality.get(row.modality) ?? [];
      list.push(row);
      byModality.set(row.modality, list);
    }
    const modalities = [
      ...MODALITY_ORDER.filter(id => byModality.has(id)),
      ...[...byModality.keys()].filter(id => !(MODALITY_ORDER as readonly string[]).includes(id)),
    ].map(modality => ({
      modality,
      label: MODALITY_LABEL[modality] ?? modality,
      models: (byModality.get(modality) ?? []).slice().sort((a, b) => {
        const sa = modelState(a);
        const sb = modelState(b);
        const rank = { ready: 0, partial: 1, recorded: 2, stopped: 3 } as const;
        if (rank[sa] !== rank[sb]) return rank[sa] - rank[sb];
        return a.name.localeCompare(b.name, 'zh');
      }),
    }));
    return { vendorId, vendorName: vendorName(vendorId) || '未标供应商', modalities };
  });
}

export function emptyFilterMessage(filters: ModelFilters, query: string, catalogEmpty: boolean) {
  if (catalogEmpty) return '还没有模型资料。通道公布上游名字后，可在下方补登记。';
  if (query.trim()) return '没有找到匹配的模型。可以换个关键词，或清除搜索后调整筛选。';
  if (filters.state !== 'all' || filters.billing !== 'all' || filters.vendor !== 'all' || filters.modality !== 'all' || filters.tag !== 'all') {
    return '没有匹配当前筛选的模型。可以重置筛选后再看。';
  }
  return '没有可显示的模型。';
}

export type { ModelDesk };
