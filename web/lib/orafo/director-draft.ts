import { parseStage, type Stage } from './director-stage';
import { isDirectorBoxes } from './director-store';

/** Explicit copy only: strict validation keeps original values and row order. */
export function readDirectorBackup(raw: string): Stage[] {
  if (new TextEncoder().encode(raw).length > 1_400_000) throw new Error('片场备份不能超过1.4 MB。');
  const value: unknown = JSON.parse(raw);
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('片场备份格式无法完整核对，原记录保持。');
  const record = value as Record<string, unknown>;
  const keys = record.version === 1 ? ['version', 'boxes'] : record.version === 2 ? ['version', 'namespace', 'revision', 'boxes'] : [];
  if (!keys.length || Object.keys(record).length !== keys.length || !keys.every(key => Object.hasOwn(record, key)) || record.version === 2 && (typeof record.namespace !== 'string' || typeof record.revision !== 'string' || !/^[1-9][0-9]*$/.test(record.revision)) || !isDirectorBoxes(record.boxes) || record.boxes.length > 200) throw new Error('片场备份版本、完整字段或数量无法核对；原件和当前片场均未改变。');
  return record.boxes;
}

/** Reject partial/corrupt libraries rather than quietly replacing them with an empty shelf. */
export function parseDirectorDraft(value: unknown): { boxes: Stage[] } | null {
  if (!value || typeof value !== 'object' || !Array.isArray((value as { boxes?: unknown }).boxes)) return null;
  const source = (value as { boxes: unknown[] }).boxes;
  if (source.length > 200) return null;
  const boxes: Stage[] = [];
  const ids = new Set<string>();
  for (const item of source) {
    const stage = parseStage(item);
    if (!stage || ids.has(stage.id) || stage.actors.length !== (item as Stage).actors.length) return null;
    ids.add(stage.id); boxes.push(stage);
  }
  return { boxes };
}

export function readLegacyDirectorDraft(raw: string): Stage[] {
  if (raw.length > 1_400_000) throw new Error('旧版片场过大，请先导出原文件后分批整理。');
  const parsed = parseDirectorDraft(JSON.parse(raw));
  if (!parsed) throw new Error('旧版片场格式无法完整读取，原记录保持不变；请先下载原始备份。');
  return parsed.boxes;
}

export function mergeDirectorDraft(current: Stage[], incoming: Stage[]): Stage[] {
  const ids = new Set(current.map(stage => stage.id));
  return [...current, ...incoming.filter(stage => !ids.has(stage.id))];
}
