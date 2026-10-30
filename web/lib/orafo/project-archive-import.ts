import { api, OrafoApiError } from './http';

export const MAX_PROJECT_ARCHIVE_BYTES = 1024 * 1024 * 1024;
export type ArchiveImportIntent = { operationId: string; fileName: string; fileSize: number; name: string };
export type ArchiveImportReceipt = { projectId: string; branchId: string; replayed: boolean };
export type ArchiveImportOperation = { operationId: string; name: string; state: 'reserved' | 'publishing' | 'awaiting_reconciliation' | 'not_published' | 'committed'; reservedBytes: number; projectId: string | null; branchId: string | null };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
const validName = (name: unknown): name is string => typeof name === 'string' && !!name.trim() && [...name].length <= 80 && name === name.trim();
const validIntent = (value: unknown): value is ArchiveImportIntent => record(value) && typeof value.operationId === 'string' && uuid.test(value.operationId) && typeof value.fileName === 'string' && value.fileName.length <= 4096 && /\.zip$/i.test(value.fileName) && Number.isSafeInteger(value.fileSize) && Number(value.fileSize) > 0 && Number(value.fileSize) <= MAX_PROJECT_ARCHIVE_BYTES && validName(value.name);
const storageKey = (scopeKey: string) => {
  if (!scopeKey || scopeKey.length > 512) throw new Error('当前工作室身份无法确认，请重新打开导入。');
  return `orafo.project-archive-import.v1:${encodeURIComponent(scopeKey)}`;
};

export function createArchiveImportIntent(file: File, name: string): ArchiveImportIntent {
  const intent = { operationId: crypto.randomUUID(), fileName: file.name, fileSize: file.size, name: name.trim() };
  if (!validName(intent.name)) throw new Error('工程名称请填写 1–80 字。');
  if (!validIntent(intent)) throw new Error('请选择大于 0 且不超过 1 GB 的完整工程 ZIP。');
  return intent;
}

/** Metadata only: archive bytes, media and credentials never enter browser storage. */
export function readArchiveImportIntent(scopeKey: string): ArchiveImportIntent | null {
  try {
    const raw = sessionStorage.getItem(storageKey(scopeKey));
    if (raw === null) return null;
    const intent: unknown = JSON.parse(raw);
    if (!validIntent(intent)) throw new Error('invalid intent');
    return { operationId: intent.operationId, fileName: intent.fileName, fileSize: intent.fileSize, name: intent.name };
  } catch { throw new Error('原导入记录暂时无法核对，请保留现场；没有开始新的导入。'); }
}

export function rememberArchiveImportIntent(scopeKey: string, intent: ArchiveImportIntent): void {
  if (!validIntent(intent)) throw new Error('导入身份无效，没有开始导入。');
  try {
    const key = storageKey(scopeKey), current = readArchiveImportIntent(scopeKey);
    if (current && JSON.stringify(current) !== JSON.stringify(intent)) throw new Error('different pending import');
    sessionStorage.setItem(key, JSON.stringify(intent));
    if (JSON.stringify(readArchiveImportIntent(scopeKey)) !== JSON.stringify(intent)) throw new Error('intent was not retained');
  } catch { throw new Error('导入身份未能保存，请保留原导入记录；没有开始新的导入。'); }
}

export function forgetArchiveImportIntent(scopeKey: string, intent: ArchiveImportIntent): void {
  const current = readArchiveImportIntent(scopeKey);
  if (current?.operationId === intent.operationId) sessionStorage.removeItem(storageKey(scopeKey));
}

/** This classifies only this response; it says nothing about an earlier unknown attempt. */
export function isDefinitiveArchiveImportRefusal(error: unknown): boolean {
  return error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && error.status !== 408;
}

export async function importProjectArchive(file: File, intent: ArchiveImportIntent): Promise<ArchiveImportReceipt> {
  if (!validIntent(intent) || file.name !== intent.fileName || file.size !== intent.fileSize) throw new Error('请重新选择原来同名、同大小的完整工程 ZIP 来核对；服务端还会校验实际文件内容。');
  const body = new FormData();
  body.append('file', file, intent.fileName);
  body.append('name', intent.name);
  const result: unknown = await api.request('POST', '/projects/import', body, { 'Idempotency-Key': intent.operationId });
  if (!record(result) || !record(result.project) || typeof result.project.id !== 'string' || !uuid.test(result.project.id) || typeof result.project.branchId !== 'string' || !uuid.test(result.project.branchId) || typeof result.replayed !== 'boolean') throw new Error('导入回执暂时无法识别，请继续核对同一次导入。');
  return { projectId: result.project.id, branchId: result.project.branchId, replayed: result.replayed };
}

/** Read a storage-selected original operation without requiring or changing a local ZIP journal. */
/** GET only: a missing receipt never authorizes a new operation or another POST. */
export async function readArchiveImportOperation(intent: ArchiveImportIntent): Promise<ArchiveImportOperation> {
  const result: unknown = await api.request('GET', `/projects/import-operations/${encodeURIComponent(intent.operationId)}`);
  return parseArchiveImportOperation(intent.operationId, intent.name, result);
}

/**
 * R-1029-02 W05：从存储页的待核对列表直接查原操作。只用服务端给出的
 * operationId 与 name，不编造 fileName/fileSize，因此不能用于续传；
 * 续传仍须在工程菜单重选原 ZIP 并沿原意图。
 */
export async function readArchiveImportOperationById(operationId: string, name?: string): Promise<ArchiveImportOperation> {
  if (!uuid.test(operationId)) throw new Error('原导入操作编号无效，没有开始新的导入。');
  const result: unknown = await api.request('GET', `/projects/import-operations/${encodeURIComponent(operationId)}`);
  if (!uuid.test(operationId) || !record(result) || !validName(result.name)) throw new Error('原导入身份或回执无法核对，请保留原记录。');
  return parseArchiveImportOperation(operationId, name ?? result.name, result);
}

function parseArchiveImportOperation(operationId: string, name: string, result: unknown): ArchiveImportOperation {
  if (!record(result) || result.operationId !== operationId || result.name !== name || !['reserved', 'publishing', 'awaiting_reconciliation', 'not_published', 'committed'].includes(String(result.state)) || !Number.isSafeInteger(result.reservedBytes) || Number(result.reservedBytes) < 0 || (result.projectId !== null && (typeof result.projectId !== 'string' || !uuid.test(result.projectId))) || (result.branchId !== null && (typeof result.branchId !== 'string' || !uuid.test(result.branchId))) || (result.state === 'committed' && (!result.projectId || !result.branchId))) throw new Error('原导入身份或回执无法核对，请保留原记录。');
  return result as ArchiveImportOperation;
}
