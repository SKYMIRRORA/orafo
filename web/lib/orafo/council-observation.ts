import { councilSourceUrl, type CouncilConfig, type CouncilExternalObservationData, type CouncilObservationLimits, type CouncilObservationReceipt } from './council';

export function councilObservationWhen(value?: string) {
  if (!value || Number.isNaN(Date.parse(value))) return '未提供';
  return `${new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Singapore', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(value))}（UTC+08）`;
}

export function councilExternalFailureLabel(stage?: string) {
  return ({ transport: '网络读取未完成', http: '来源 HTTP 响应未成功', decode: '来源解码未完成', parse: '来源解析未完成' } as Record<string, string>)[stage ?? ''] ?? '来源读取尚未完成';
}

export function councilReceiptRecorded(receipt: CouncilObservationReceipt) {
  return [receipt.id, receipt.runId, receipt.callId, receipt.toolName, receipt.contentHash].every(value => typeof value === 'string' && value.trim().length > 0) && Boolean(receipt.observedAt) && !Number.isNaN(Date.parse(receipt.observedAt));
}

export function councilExternalData(receipt: CouncilObservationReceipt): CouncilExternalObservationData | undefined {
  const value = receipt.data;
  if (!value || value.trust !== 'untrusted_source_data' || !['sourceId', 'sourceTitle', 'sourceType', 'format'].every(key => typeof value[key] === 'string' && String(value[key]).trim()) || !['fetchedAt', 'consumedAt', 'sha256'].every(key => typeof value[key] === 'string') || typeof value.sourceURL !== 'string' || !councilSourceUrl(value.sourceURL) || !Array.isArray(value.items) || !['ok', 'unavailable', 'no_content', 'no_matches'].includes(String(value.status))) return undefined;
  if (!value.coverage || typeof value.coverage !== 'object' || Array.isArray(value.coverage)) return undefined;
  const coverage = value.coverage as Record<string, unknown>;
  if (!['observedItems', 'returnedItems', 'maxItems', 'bytesFetched'].every(key => typeof coverage[key] === 'number' && Number.isFinite(coverage[key]))) return undefined;
  if (typeof coverage.scope !== 'string' || typeof coverage.contentTruncated !== 'boolean' || typeof coverage.queryAppliedLocally !== 'boolean') return undefined;
  const items = value.items.filter((item): item is CouncilExternalObservationData['items'][number] => !!item && typeof item === 'object' && !Array.isArray(item) && typeof item.title === 'string' && typeof item.url === 'string' && typeof item.excerpt === 'string');
  return { ...(value as unknown as CouncilExternalObservationData), items, gaps: Array.isArray(value.gaps) ? value.gaps.filter((gap): gap is string => typeof gap === 'string') : [] };
}

export function councilReceiptLabel(receipt: CouncilObservationReceipt) {
  if (!councilReceiptRecorded(receipt)) return '回执不完整 · 待核对';
  if (receipt.status !== 'observed') return ({ unavailable: '来源或工具不可用', denied: '读取受限', failed: '执行失败' } as Record<string, string>)[receipt.status] ?? '状态待核对';
  if (!receipt.data || typeof receipt.data !== 'object' || Array.isArray(receipt.data) || !Object.keys(receipt.data).length) return '已执行 · 未返回采样内容';
  const external = councilExternalData(receipt);
  if (!external) return receipt.data?.trust === 'untrusted_source_data' ? '来源回执不完整 · 待核对' : '已记录观测';
  if (external.status === 'unavailable') return '已执行 · 来源不可读';
  if (external.status === 'no_content') return '已执行 · 未取得可读内容';
  if (external.status === 'no_matches') return '已执行 · 样本无匹配';
  return external.items.length ? '已取得来源样本' : '已执行 · 无可读条目';
}

export function councilReceiptObserved(receipt: CouncilObservationReceipt) {
  if (!councilReceiptRecorded(receipt) || receipt.status !== 'observed') return false;
  if (!receipt.data || typeof receipt.data !== 'object' || Array.isArray(receipt.data) || !Object.keys(receipt.data).length) return false;
  const external = councilExternalData(receipt);
  return (!external && receipt.data?.trust !== 'untrusted_source_data') || (!!external && external.status === 'ok' && external.items.length > 0);
}

export function councilObservationJSON(value: Record<string, unknown>) {
  try {
    const json = JSON.stringify(value, (key, item) => /^(?:authorization|cookie|password|secret|api_?key|access_?token|refresh_?token|error|stack)$/i.test(key) ? '[此字段不展示]' : item, 2);
    const chars = [...json];
    return { text: chars.slice(0, 16000).join(''), truncated: chars.length > 16000 };
  } catch { return { text: '结构化回执暂时无法展示。', truncated: false }; }
}

export function validateCouncilObservationConfig(config: CouncilConfig, supported: boolean, limits?: CouncilObservationLimits, previousVersion: 1 | 2 | 3 = 1) {
  if (config.observationVersion !== 2) return '';
  if (!supported && previousVersion !== 2) return '当前服务未提供版本 2 观测工具，请核对服务能力。';
  const minimum = limits?.minimumModelCalls ?? 23;
  if (!Number.isSafeInteger(config.maxModelCalls) || config.maxModelCalls < minimum) return `版本 2 观测需明确保存至少 ${minimum} 次模型调用上限；当前预算未改变。`;
  return '';
}

export function councilModelCallCeiling(config: CouncilConfig, limits?: CouncilObservationLimits) {
  const maximum = config.observationVersion === 3 ? 44 : config.observationVersion === 2 ? (limits?.baseModelCalls ?? 21) + (limits?.maxRepairs ?? 2) : 16;
  return Number.isFinite(config.maxModelCalls) ? Math.max(0, Math.min(maximum, config.maxModelCalls)) : 0;
}
