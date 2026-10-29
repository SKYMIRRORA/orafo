import { describe, expect, it } from 'vitest';
import { DEFAULT_NOVEL_SETTINGS, type NovelCanon } from './novel-adaptation';
import { novelPageDraft, parseNovelPageDraft, restoreNovelPageDraft, type NovelPageDraft } from './novel-page-draft';
import type { NovelEpisodeView, NovelWorkspaceState } from './novel-workflow';
import { parseNovelSource } from './novel-source';

const settings = { ...DEFAULT_NOVEL_SETTINGS };
const canon: NovelCanon = { sourceHash: 'a'.repeat(64), chapterRevision: 1, summary: '原梗概', entities: [], events: [], questions: [], coveredChunkIds: [], basisHash: 'b'.repeat(64) };
const episode: NovelEpisodeView = { number: 1, title: '第一集', body: '原正文', sourceHash: 'a'.repeat(64), outlineHash: 'c'.repeat(64), documentRef: { projectId: 'p', branchId: 'b', scriptId: 's', documentId: 'd', contentRevision: 2, bodyHash: 'd'.repeat(64) } };
const fresh = (): NovelWorkspaceState => ({ source: null, settings: structuredClone(settings), canon: structuredClone(canon), canonReviewed: true, analyses: [], outline: null, episodes: [structuredClone(episode)], jobs: [], editBaseline: { sourceRevision: 3, settingsRevision: 4 } });
function draft(): NovelPageDraft { return { stage: 'settings', inputTitle: '未保存原著', inputText: '原著粘贴内容', showPaste: true, preview: null, chapterIndex: 2, chapterTitle: '未保存章名', splitPosition: '16', settings: { ...settings, audience: '未保存受众' }, baselineSettings: structuredClone(settings), editBaseline: { sourceRevision: 3, settingsRevision: 4 }, canonDraft: { ...canon, summary: '未保存梗概' }, canonDirty: true, questionNotes: { 身份: '待加入说明' }, episodeNumber: 1, episodeBody: '未保存正文', episodeDirty: true, baselineEpisode: structuredClone(episode) }; }

describe('durable novel forms retain editing data and original save basis', () => {
  it('keeps unsaved text and stage without hydrating approvals, jobs or execution identifiers', () => {
    const value = draft();
    expect(parseNovelPageDraft({ ...value, reviewed: true, busy: 'running', jobs: [{ runId: 'x' }], baselineEpisode: { ...value.baselineEpisode, runId: 'old-execution' } })).toEqual(value);
    expect(restoreNovelPageDraft(value, fresh())).toMatchObject({ settings: value.settings, canonDraft: value.canonDraft, episodeBody: value.episodeBody, baselineEpisode: value.baselineEpisode, stage: 'settings', questionNotes: value.questionNotes, settingsConflict: false, canonConflict: false, episodeConflict: false });
  });
  it('keeps exact old settings, source and document baselines when the service has newer versions', () => {
    const value = draft(), next = fresh();
    next.settings.audience = '服务端新版'; next.editBaseline = { sourceRevision: 7, settingsRevision: 8 };
    next.canon = { ...canon, summary: '服务端梗概', basisHash: 'f'.repeat(64) };
    next.episodes[0].body = '服务端正文'; next.episodes[0].documentRef!.contentRevision = 9;
    const restored = restoreNovelPageDraft(value, next);
    expect(restored.editBaseline).toEqual({ sourceRevision: 3, settingsRevision: 4 });
    expect(restored.baselineEpisode?.documentRef?.contentRevision).toBe(2);
    expect(restored.canonDraft?.basisHash).toBe(canon.basisHash);
    expect(restored).toMatchObject({ sourceConflict: true, settingsConflict: true, canonConflict: true, episodeConflict: true, episodeBody: '未保存正文' });
  });
  it('confirms identical saved text without replaying any save and uses fresh data for untouched fields', () => {
    const value = draft(), next = fresh();
    next.settings = value.settings; next.canon = { ...value.canonDraft!, basisHash: 'e'.repeat(64) }; next.episodes[0] = { ...episode, body: value.episodeBody };
    const restored = restoreNovelPageDraft(value, next);
    expect(restored).toMatchObject({ canonDirty: false, episodeDirty: false, settingsConflict: false, canonConflict: false, episodeConflict: false });
    expect(restored.baselineSettings).toEqual(next.settings);
    value.settings = value.baselineSettings; value.canonDirty = false; value.episodeDirty = false;
    expect(restoreNovelPageDraft(value, next)).toMatchObject({ settings: next.settings, canonDraft: next.canon, episodeBody: next.episodes[0].body });
  });
  it('confirms canon contents independently of JSON property order after cache parsing', () => {
    const value = draft(), next = fresh();
    const entity = { kind: 'character' as const, name: '甲', aliases: [], description: '说明', evidence: [], id: 'person-1' };
    value.canonDraft!.entities = [entity]; next.canon = { ...value.canonDraft!, entities: [{ id: entity.id, kind: entity.kind, name: entity.name, aliases: [], description: entity.description, evidence: [] }], basisHash: 'e'.repeat(64) };
    expect(restoreNovelPageDraft(novelPageDraft(value), next).canonDirty).toBe(false);
  });
  it('keeps incomplete editing forms and rejects malformed nested cache content', () => {
    const value = draft(); value.settings.audience = ''; value.settings.episodeCount = 0;
    expect(novelPageDraft(value).settings).toMatchObject({ audience: '', episodeCount: 0 });
    expect(parseNovelPageDraft({ ...value, preview: { chapters: false } })).toBeNull();
    expect(parseNovelPageDraft({ ...value, baselineEpisode: { ...episode, documentRef: { bodyHash: 'x' } } })).toBeNull();
  });
  it('keeps a valid long imported file basename without silently truncating it to the typing limit', () => {
    const value = draft(); value.inputTitle = '原著'.repeat(120);
    expect(parseNovelPageDraft(value)?.inputTitle).toBe(value.inputTitle);
  });
  it('roundtrips the full EPUB preview and rejects a truncated spine without hydrating execution state', async () => {
    const preview = await parseNovelSource('第一章 雨🎬\n\n原书正文。', { fileName: '原书.txt' });
    const value = draft();
    value.preview = { ...preview, importOrigin: { schemaVersion: 1, format: 'epub_spine_text', originalName: '原书.epub', originalByteLength: 1000, binarySHA256: 'f'.repeat(64), textSHA256: preview.rawHash, extractorVersion: 'epub-spine-text-v1', part: 'EPUB/book.opf', originalStored: false, excludedNavigation: ['EPUB/nav.xhtml'], paragraphs: [{ ordinal: 1, start: 0, end: preview.rawScalarLength }], spine: [{ ordinal: 1, idref: 'chapter', part: 'EPUB/chapter.xhtml', linear: true, start: 0, end: preview.rawScalarLength, firstParagraph: 1, lastParagraph: 1 }] } };
    const restored = parseNovelPageDraft({ ...value, jobs: [{ runId: 'must-not-resume' }], reviewed: true });
    expect(restored).toEqual(value); expect(restoreNovelPageDraft(restored!, fresh()).preview).toEqual(value.preview);
    const corrupt = structuredClone(value);
    if (corrupt.preview!.importOrigin!.format === 'epub_spine_text') corrupt.preview!.importOrigin!.spine[0].end--;
    expect(parseNovelPageDraft(corrupt)).toBeNull();
  });
});
