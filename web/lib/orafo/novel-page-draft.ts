import { z } from 'zod';
import { novelImportOriginSchema, validateNovelImportOrigin } from './novel-import-origin';
import type { NovelCanon, NovelSettings } from './novel-adaptation';
import type { NovelSource } from './novel-source';
import type { NovelEditBaseline, NovelEpisodeView, NovelWorkspaceState } from './novel-workflow';

export type NovelDraftStage = 'source' | 'canon' | 'settings' | 'episodes' | 'handoff';
export type NovelPageDraft = {
  stage: NovelDraftStage; inputTitle: string; inputText: string; showPaste: boolean; preview: NovelSource | null;
  chapterIndex: number; chapterTitle: string; splitPosition: string;
  settings: NovelSettings; baselineSettings: NovelSettings; editBaseline: NovelEditBaseline;
  canonDraft: NovelCanon | null; canonDirty: boolean; questionNotes: Record<string, string>;
  episodeNumber: number; episodeBody: string; episodeDirty: boolean; baselineEpisode: NovelEpisodeView | null;
};
const text = (max = 10000) => z.string().max(max), integer = z.number().int().nonnegative();
const settings = z.object({ direction: z.enum(['condense', 'expand', 'conflict', 'hook']), episodeCount: z.number().finite(), secondsPerEpisode: z.union([z.literal(30), z.literal(60), z.literal(90)]), audience: text(), genre: text(), era: text(), style: text(), structure: text(), preserve: text() });
const range = z.object({ start: integer, end: integer });
const source = z.object({ schemaVersion: z.literal(1), id: text(200), fileName: text(2000), revision: integer, chapterRevision: integer, offsetUnit: z.literal('unicode_scalar'), rawText: text(8 * 1024 * 1024), rawHash: text(64), rawByteLength: integer, rawScalarLength: integer, normalizedText: text(8 * 1024 * 1024), normalizedHash: text(64), scalarLength: integer, normalizedByteLength: integer,
  importOrigin: novelImportOriginSchema.optional(),
  normalization: z.object({ version: z.literal(1), rules: z.array(text(1000)).max(100), spans: z.array(range.extend({ rawStart: integer, rawEnd: integer, kind: z.enum(['identity', 'crlf', 'cr', 'bom']) })).max(2000000) }),
  chapters: z.array(range.extend({ id: text(200), title: text(), kind: z.enum(['volume', 'chapter', 'heading', 'frontmatter', 'untitled', 'manual']), level: integer, parentId: text(200).optional(), headingEnd: integer.optional(), number: integer.optional() })).max(200000),
  paragraphs: z.array(range.extend({ id: text(200), chapterId: text(200) })).max(2000000), needsManualChaptering: z.boolean(), issues: z.array(z.object({ code: z.enum(['duplicate-title', 'numbering-gap', 'manual-chapters-needed']), message: text(), chapterIds: z.array(text(200)) })).max(200000),
});
const evidence = range.extend({ quote: text(8000) });
const canon = z.object({ sourceHash: text(64), chapterRevision: integer, summary: text(200000), entities: z.array(z.object({ id: text(300), kind: z.enum(['character', 'scene', 'prop', 'world']), name: text(), aliases: z.array(text()).max(1000), description: text(200000), evidence: z.array(evidence).max(10000), mergedFromIds: z.array(text(300)).optional() })).max(10000), events: z.array(z.object({ id: text(300), title: text(), description: text(200000), evidence: z.array(evidence).max(10000) })).max(10000), questions: z.array(text()).max(10000), coveredChunkIds: z.array(text(300)).max(100000), resolutions: z.array(z.object({ question: text(), resolution: text() })).max(10000).optional(), basisHash: text(64).optional() });
const docRef = z.object({ projectId: text(100), branchId: text(100), scriptId: text(100), documentId: text(100), contentRevision: integer, bodyHash: text(64) });
const episode = z.object({ number: integer, title: text(), body: text(24000), sourceHash: text(64), outlineHash: text(64), projectId: text(100).optional(), scriptId: text(100).optional(), documentRef: docRef.optional(), documentStatus: z.enum(['read-only', 'unavailable']).optional() });
const schema = z.object({ stage: z.enum(['source', 'canon', 'settings', 'episodes', 'handoff']), inputTitle: text(2000), inputText: text(8 * 1024 * 1024), showPaste: z.boolean(), preview: source.nullable(), chapterIndex: integer.max(200000), chapterTitle: text(200), splitPosition: text(100), settings, baselineSettings: settings, editBaseline: z.object({ sourceRevision: integer.nullable(), settingsRevision: integer.nullable() }), canonDraft: canon.nullable(), canonDirty: z.boolean(), questionNotes: z.record(z.string(), text(200000)), episodeNumber: integer.min(1).max(100), episodeBody: text(24000), episodeDirty: z.boolean(), baselineEpisode: episode.nullable() });

/** Parse editable fields and their old save basis, stripping jobs and approvals. */
export function parseNovelPageDraft(value: unknown): NovelPageDraft | null {
  const result = schema.safeParse(value);
  if (!result.success) return null;
  try { if (result.data.preview) validateNovelImportOrigin(result.data.preview.importOrigin, result.data.preview.rawText, result.data.preview.rawHash); } catch { return null; }
  return result.data as NovelPageDraft;
}
export function novelPageDraft(value: NovelPageDraft): NovelPageDraft {
  const parsed = parseNovelPageDraft(value); if (!parsed) throw new Error('Invalid novel editor draft'); return parsed;
}
const ordered = (value: unknown): unknown => Array.isArray(value) ? value.map(ordered) : value && typeof value === 'object' ? Object.fromEntries(Object.entries(value).filter(([, item]) => item !== undefined).sort(([a], [b]) => a.localeCompare(b)).map(([key, item]) => [key, ordered(item)])) : value;
export const sameNovelDraftValue = (left: unknown, right: unknown) => JSON.stringify(ordered(left)) === JSON.stringify(ordered(right));
export function restoreNovelPageDraft(saved: NovelPageDraft, fresh: NovelWorkspaceState) {
  const settingsDirty = !sameNovelDraftValue(saved.settings, saved.baselineSettings);
  const confirmedSettings = sameNovelDraftValue(saved.settings, fresh.settings);
  const currentEpisode = fresh.episodes.find(episode => episode.number === saved.episodeNumber) ?? null;
  const confirmedEpisode = !!currentEpisode && currentEpisode.body === saved.episodeBody;
  const confirmedCanon = !!fresh.canon && sameNovelDraftValue({ ...saved.canonDraft, basisHash: undefined }, { ...fresh.canon, basisHash: undefined });
  return {
    ...saved,
    settings: settingsDirty && !confirmedSettings ? saved.settings : fresh.settings,
    baselineSettings: settingsDirty && !confirmedSettings ? saved.baselineSettings : fresh.settings,
    editBaseline: { sourceRevision: saved.editBaseline.sourceRevision, settingsRevision: settingsDirty && !confirmedSettings ? saved.editBaseline.settingsRevision : fresh.editBaseline?.settingsRevision ?? null },
    canonDraft: saved.canonDirty && !confirmedCanon ? saved.canonDraft : fresh.canon,
    canonDirty: saved.canonDirty && !confirmedCanon,
    episodeBody: saved.episodeDirty && !confirmedEpisode ? saved.episodeBody : currentEpisode?.body ?? '',
    episodeDirty: saved.episodeDirty && !confirmedEpisode,
    baselineEpisode: saved.episodeDirty && !confirmedEpisode ? saved.baselineEpisode : currentEpisode,
    settingsConflict: settingsDirty && !confirmedSettings && !sameNovelDraftValue(saved.baselineSettings, fresh.settings),
    canonConflict: saved.canonDirty && !confirmedCanon && saved.canonDraft?.basisHash !== fresh.canon?.basisHash,
    episodeConflict: saved.episodeDirty && !confirmedEpisode && !sameNovelDraftValue(saved.baselineEpisode?.documentRef, currentEpisode?.documentRef),
    sourceConflict: saved.editBaseline.sourceRevision !== (fresh.editBaseline?.sourceRevision ?? null),
  };
}
