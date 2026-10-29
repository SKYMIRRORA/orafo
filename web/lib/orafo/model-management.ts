import type { ManagedModel, ModelDesk } from './model-catalog';
import { OrafoApiError } from './http';

export type ModelMetadata = { id: string; revision: number; modality: string; name: string; summary: string; tags: string; status: number; vendor: string; endpoint: string; upstream: string };
export type ModelManagementView = { desk: ModelDesk; missingMetadata: ModelMetadata[] };
export type ModelMetadataSave = { commandId: string; expectedRevision: number; statusOnly: boolean; metadata: ModelMetadata };

export type ModelState = 'ready' | 'recorded' | 'stopped';
export type BillingKind = 'subscription' | 'paygo' | 'dual' | 'subscription-active' | 'paygo-active' | '';
export type ModelFilters = { vendor: string; modality: string; state: string; billing: string; tag: string };

export const STATE_LABEL = { ready: '已接入', recorded: '已记录', stopped: '已停用' } as const;
export const MODALITY_LABEL: Record<string, string> = { image: '图片', video: '视频', audio: '音频', text: '文本', dictation: '听写', transcription: '转写', decision: '决策' };
export const MODALITY_ORDER = ['image', 'video', 'audio', 'text', 'dictation', 'transcription', 'decision'] as const;
export const OPEN_FILTERS: ModelFilters = { vendor: 'all', modality: 'all', state: 'all', billing: 'all', tag: 'all' };
export const NAME_RULE = ['精确', '前缀', '包含', '后缀'] as const;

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

export function modelState(row: { status: number; ready: boolean }): ModelState {
  if (row.status === 0) return 'stopped';
  return row.ready ? 'ready' : 'recorded';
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
  let ready = 0, recorded = 0, stopped = 0, dual = 0, decision = 0;
  for (const row of rows) {
    const state = modelState(row);
    if (state === 'ready') ready++;
    else if (state === 'recorded') recorded++;
    else stopped++;
    if (billingFilterKey(row) === 'dual') dual++;
    if (row.modality === 'decision') decision++;
  }
  return { ready, recorded, stopped, dual, decision, total: rows.length };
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
        const rank = { ready: 0, recorded: 1, stopped: 2 } as const;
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
