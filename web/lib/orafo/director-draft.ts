import { parseStage, type Stage } from './director-stage';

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
