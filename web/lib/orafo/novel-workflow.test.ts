import { beforeEach, describe, expect, it, vi } from "vitest";
import { parseNovelSource, reviseNovelChapters, type NovelSource } from "./novel-source";
import { preparationHash } from "./script-source";
import type { NovelImportOrigin } from './novel-import-origin';
import { DEFAULT_NOVEL_SETTINGS } from "./novel-adaptation";
import { confirmNovelRecordProjection, loadNovelRecords, saveNovelRecord, type NovelRecord, type NovelScope } from "./novel-store";
import { loadNovelJobs, runNovelText, type NovelTextInput } from "./novel-runtime";
import { ensureNovelEpisodeProject } from "./novel-episode-handoff";
import { readNovelEpisodeDocument, resolveNovelEpisodeDocument, writeNovelEpisodeDocument, type EpisodeDocRef } from "./novel-episode-document";
import { analyzeNovelBook, handoffNovelEpisode, importNovelSource, loadNovelWorkspace, outlineNovelBook, reviewCanon, saveNovelCanon, saveNovelEpisode, saveNovelSettings, updateNovelSource, writeNovelEpisodes } from "./novel-workflow";

vi.mock("./novel-store", async (original) => ({ ...await original<typeof import("./novel-store")>(), loadNovelRecords: vi.fn(), saveNovelRecord: vi.fn(), confirmNovelRecordProjection: vi.fn() }));
vi.mock("./novel-runtime", () => ({ loadNovelJobs: vi.fn(), runNovelText: vi.fn(), resumeNovelText: vi.fn(), cancelNovelText: vi.fn() }));
vi.mock("./novel-episode-handoff", () => ({ ensureNovelEpisodeProject: vi.fn() }));
vi.mock("./novel-episode-document", () => ({ readNovelEpisodeDocument: vi.fn(), resolveNovelEpisodeDocument: vi.fn(), writeNovelEpisodeDocument: vi.fn() }));
vi.mock("./http", async (original) => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn(() => { throw new Error("Live HTTP is forbidden in workflow tests"); }), setCsrf: vi.fn() } }));

const scope: NovelScope = { projectId: "11111111-1111-4111-8111-111111111111", branchId: "22222222-2222-4222-8222-222222222222", scriptId: "33333333-3333-4333-8333-333333333333" };
const settings = { ...DEFAULT_NOVEL_SETTINGS, episodeCount: 2 };
const signal = () => new AbortController().signal;
const saved = new Map<string, NovelRecord>();
const documents = new Map<string, { body: string; ref: EpisodeDocRef; readOnly?: true }>();
const load = vi.mocked(loadNovelRecords), save = vi.mocked(saveNovelRecord), run = vi.mocked(runNovelText);
const confirmProjection = vi.mocked(confirmNovelRecordProjection);
const readDocument = vi.mocked(readNovelEpisodeDocument), writeDocument = vi.mocked(writeNovelEpisodeDocument);
let writes: number, failWrite: number, duringRun: ((input: NovelTextInput) => Promise<void>) | undefined;
const get = (kind: string, key = "active") => saved.get(`${kind}|${key}`);
const documentKey = (ref: Pick<EpisodeDocRef, "projectId" | "scriptId" | "documentId">) => `${ref.projectId}|${ref.scriptId}|${ref.documentId}`;
const childIdentity = { projectId: "44444444-4444-4444-8444-444444444444", branchId: "99999999-9999-4999-8999-999999999999", scriptId: "55555555-5555-4555-8555-555555555555", documentId: "88888888-8888-4888-8888-888888888888" };
async function externalDocumentEdit(ref: EpisodeDocRef, body: string) {
  const document = documents.get(documentKey(ref))!;
  document.body = body;
  document.ref = { ...document.ref, contentRevision: document.ref.contentRevision + 1, bodyHash: await preparationHash(body) };
}

beforeEach(() => {
  saved.clear(); documents.clear(); writes = 0; failWrite = -1; duringRun = undefined;
  vi.clearAllMocks();
  load.mockImplementation(async () => structuredClone([...saved.values()]));
  confirmProjection.mockImplementation(async (_scope, record, guard) => { guard(); return structuredClone(record) as never; });
  save.mockImplementation(async (_scope, kind, key, value, expectedRevision) => {
    writes++;
    if (writes === failWrite) throw new Error("Injected persistence failure");
    const identity = `${kind}|${key}`, previous = saved.get(identity);
    if ((previous?.revision ?? null) !== expectedRevision) throw new Error("revision conflict");
    const record: NovelRecord = { id: identity, kind, key, value: structuredClone(value), revision: (previous?.revision ?? 0) + 1 };
    saved.set(identity, record); return structuredClone(record) as never;
  });
  vi.mocked(loadNovelJobs).mockResolvedValue([]);
  readDocument.mockImplementation(async (ref) => {
    const current = documents.get(documentKey(ref));
    if (!current) throw new Error("Canonical episode document is missing");
    return structuredClone(current);
  });
  vi.mocked(resolveNovelEpisodeDocument).mockImplementation(async (projectId, scriptId) => {
    const current = [...documents.values()].find(document => document.ref.projectId === projectId && document.ref.scriptId === scriptId);
    if (!current) throw new Error("Canonical episode identity is missing");
    return structuredClone(current.ref);
  });
  writeDocument.mockImplementation(async (_scope, input, expected) => {
    const identity = expected ?? { projectId: scope.projectId, branchId: scope.branchId, scriptId: `66666666-6666-4666-8666-${String(input.number).padStart(12, "0")}`, documentId: `77777777-7777-4777-8777-${String(input.number).padStart(12, "0")}` };
    const key = documentKey(identity), old = documents.get(key), bodyHash = await preparationHash(input.body);
    if (old?.ref.bodyHash === bodyHash) return structuredClone(old.ref);
    if (expected && (!old || old.ref.contentRevision !== expected.contentRevision || old.ref.bodyHash !== expected.bodyHash)) throw new Error("Canonical episode revision conflict");
    const ref: EpisodeDocRef = { ...identity, contentRevision: (old?.ref.contentRevision ?? 0) + 1, bodyHash };
    documents.set(key, { body: input.body, ref });
    return structuredClone(ref);
  });
  vi.mocked(ensureNovelEpisodeProject).mockImplementation(async (_scope, input) => {
    const ref: EpisodeDocRef = { ...childIdentity, contentRevision: 1, bodyHash: await preparationHash(input.body) };
    documents.set(documentKey(ref), { body: input.body, ref });
    return { projectId: ref.projectId, scriptId: ref.scriptId };
  });
  run.mockImplementation(async (_scope, input) => {
    if (duringRun) await duringRun(input);
    const payload = JSON.parse(input.goal.split("\n").at(-1)!);
    let result: unknown;
    if (input.key.startsWith("analysis:")) result = { sourceHash: payload.sourceHash, chunkId: payload.chunkId, summary: "本块说明人物、线索与因果。", entities: [], events: [], questions: [] };
    else if (input.key.startsWith("summary:")) result = { summary: "全书人物找到信件并交还钥匙。", coveredChunkIds: payload.flatMap((item: { coveredChunkIds: string[] }) => item.coveredChunkIds) };
    else if (input.key.startsWith("outline:")) result = { sourceHash: payload.sourceHash, settingsHash: payload.settingsHash, title: "钥匙", logline: "人物找到失主。", decisions: [], episodes: Array.from({ length: payload.settings.episodeCount }, (_, index) => ({ number: index + 1, title: `第${index + 1}集`, summary: "找到线索并交还钥匙。", hook: "下一步线索出现。", sourceChunkIds: payload.sourceChunkIds, entityIds: [], continuityIn: "钥匙在周宁手中。", continuityOut: "钥匙获得新的线索。" })), omissions: [], questions: [] };
    else if (input.key.startsWith("episode:")) result = { number: payload.number, title: payload.title, body: "场景一，夜，仓库。周宁拿起钥匙。周宁说，我会找到失主。".repeat(6), sourceHash: payload.sourceHash, outlineHash: payload.outlineHash };
    else throw new Error("Unexpected text stage");
    return { runId: crypto.randomUUID(), text: JSON.stringify(result) };
  });
});

async function prepare(source?: NovelSource) {
  const original = source ?? await parseNovelSource("第一章 门\n😀周宁捡到钥匙。\n\n第二章 信\n周宁交还钥匙。\n");
  await importNovelSource(scope, original); await saveNovelSettings(scope, settings);
  return original;
}
async function reviewed(source: NovelSource) { await analyzeNovelBook(scope, source, () => {}, signal()); await reviewCanon(scope); }
async function outlined(source: NovelSource) { await reviewed(source); await outlineNovelBook(scope, source, settings, () => {}, signal()); }

async function wordSource() {
  const source = await parseNovelSource('第一章 雨🎬\n\n原句与空白。', { fileName: '原书.txt' });
  const start = Array.from('第一章 雨🎬').length + 2;
  const origin: NovelImportOrigin = { schemaVersion: 1, format: 'docx_main_text', originalName: '原书.docx', originalByteLength: 1230, binarySHA256: 'f'.repeat(64), textSHA256: source.rawHash, extractorVersion: 'docx-main-text-v1', part: 'word/document.xml', originalStored: false, paragraphs: [{ ordinal: 1, start: 0, end: start - 2 }, { ordinal: 2, start, end: source.rawScalarLength }] };
  return { ...source, importOrigin: origin };
}
it('saves and reloads DOCX provenance in the one immutable source manifest, preserving rawHash and pins', async () => {
  const source = await wordSource(); await importNovelSource(scope, source, { revision: null });
  const loaded = await loadNovelWorkspace(scope); expect(loaded.source).toEqual(source); expect(loaded.source?.rawHash).not.toBe(source.importOrigin.binarySHA256);
  const revised = await reviseNovelChapters(loaded.source!, [{ type: 'rename', chapterId: loaded.source!.chapters[0].id, title: '重新命名' }]);
  expect(revised.chapters[0].title).toBe('重新命名'); expect(revised.chapterRevision).toBeGreaterThan(source.chapterRevision);
  await updateNovelSource(scope, revised, { revision: loaded.editBaseline!.sourceRevision });
  expect((await loadNovelWorkspace(scope)).source?.importOrigin).toEqual(source.importOrigin); expect(run).not.toHaveBeenCalled(); expect(ensureNovelEpisodeProject).not.toHaveBeenCalled();
  expect(JSON.stringify([...saved.values()])).not.toMatch(/base64|storageKey|assetId/);
});
it('rejects corrupt DOCX provenance before any source write and preserves an existing source on CAS failure', async () => {
  const source = await wordSource(); await importNovelSource(scope, source, { revision: null }); const before = structuredClone([...saved.values()]);
  await expect(importNovelSource(scope, { ...source, importOrigin: { ...source.importOrigin, textSHA256: 'a'.repeat(64) } }, { revision: 1 })).rejects.toThrow('指纹'); expect([...saved.values()]).toEqual(before);
  await expect(importNovelSource(scope, { ...source, importOrigin: { ...source.importOrigin, originalStored: true as false } }, { revision: 1 })).rejects.toThrow('范围'); expect([...saved.values()]).toEqual(before);
  await expect(importNovelSource(scope, source, { revision: null })).rejects.toThrow('原著已由其他操作更新'); expect([...saved.values()]).toEqual(before);
});
it('rejects a persisted DOCX origin with invalid scalar coverage even if its outer manifest digest was updated', async () => {
  const source = await wordSource(); await importNovelSource(scope, source);
  const part = [...saved.values()].find(record => record.kind === 'blob-part')!, value = part.value as { text: string; digest: string };
  const corrupt = JSON.parse(value.text); corrupt.importOrigin.paragraphs[1].start++;
  value.text = JSON.stringify(corrupt); value.digest = await preparationHash(value.text);
  const manifest = get('source')!.value as { digest: string; parts: { key: string; digest: string }[] }; manifest.digest = value.digest; manifest.parts[0].digest = value.digest;
  await expect(loadNovelWorkspace(scope)).rejects.toThrow('出处'); expect(run).not.toHaveBeenCalled();
});

it('saves, reloads and revises EPUB text with its complete spine evidence in the original CAS manifest', async () => {
  const word = await wordSource(), ranges = word.importOrigin.paragraphs;
  const source: NovelSource = { ...word, importOrigin: { ...word.importOrigin, format: 'epub_spine_text', originalName: '原书.epub', extractorVersion: 'epub-spine-text-v1', part: 'EPUB/book.opf', excludedNavigation: ['EPUB/nav.xhtml'], spine: ranges.map((range, index) => ({ ordinal: index + 1, idref: `chapter${index}`, part: `EPUB/${index}.xhtml`, linear: index === 0, start: range.start, end: range.end, firstParagraph: index + 1, lastParagraph: index + 1 })) } };
  await importNovelSource(scope, source, { revision: null }); const loaded = await loadNovelWorkspace(scope);
  expect(loaded.source).toEqual(source);
  const revised = await reviseNovelChapters(loaded.source!, [{ type: 'rename', chapterId: source.chapters[0].id, title: '改章名保原文字' }]);
  await updateNovelSource(scope, revised, { revision: loaded.editBaseline!.sourceRevision });
  expect((await loadNovelWorkspace(scope)).source?.importOrigin).toEqual(source.importOrigin);
  await expect(importNovelSource(scope, source, { revision: null })).rejects.toThrow('原著已由其他操作更新');
  const part = [...saved.values()].filter(record => record.kind === 'blob-part').at(-1)!, value = part.value as { text: string; digest: string };
  const corrupt = JSON.parse(value.text); corrupt.importOrigin.spine[1].start++;
  value.text = JSON.stringify(corrupt); value.digest = await preparationHash(value.text);
  const manifest = get('source')!.value as { digest: string; parts: { key: string; digest: string }[] }; manifest.digest = value.digest; manifest.parts[0].digest = value.digest;
  await expect(loadNovelWorkspace(scope)).rejects.toThrow('spine'); expect(run).not.toHaveBeenCalled(); expect(ensureNovelEpisodeProject).not.toHaveBeenCalled();
});

it('source save guard stops preparation after the raw-text hash without writing a part or manifest', async () => {
  const source = await wordSource(), original = crypto.subtle.digest.bind(crypto.subtle);
  let release!: () => void, started!: () => void, current = true, hold = true;
  const pending = new Promise<void>(resolve => { release = resolve; }), reached = new Promise<void>(resolve => { started = resolve; });
  const spy = vi.spyOn(crypto.subtle, 'digest').mockImplementation(async (algorithm, bytes) => {
    const raw = ArrayBuffer.isView(bytes) ? new Uint8Array(bytes.buffer, bytes.byteOffset, bytes.byteLength) : new Uint8Array(bytes);
    if (hold && new TextDecoder().decode(raw) === source.rawText) { hold = false; started(); await pending; }
    return original(algorithm, bytes);
  });
  const guard = () => { if (!current) throw new DOMException('original source scope cancelled', 'AbortError'); };
  try {
    const result = importNovelSource(scope, source, { revision: null }, guard);
    await reached; current = false; release(); await expect(result).rejects.toMatchObject({ name: 'AbortError' });
    expect(writes).toBe(0); expect(saved.size).toBe(0);
  } finally { release(); spy.mockRestore(); }
});

describe("novel workflow uses confirmed persistence and current source versions", () => {
  it('only the explicit guarded same-value source save opts into projection confirmation', async () => {
    const source = await prepare(), revision = get('source')!.revision, before = writes;
    await importNovelSource(scope, source, { revision }, () => {});
    expect(confirmProjection.mock.calls.map(([, record]) => record.kind)).toEqual(['blob-part', 'source']);
    expect(writes).toBe(before);
    confirmProjection.mockClear();
    await importNovelSource(scope, source, { revision });
    expect(confirmProjection).not.toHaveBeenCalled(); expect(writes).toBe(before);
  });
  it('an unknown equal-part cleanup cannot continue to the active source manifest', async () => {
    const source = await parseNovelSource('第一章 原A\n原回执之后显式重存。'), original = save.getMockImplementation()!;
    save.mockImplementation(async (...args) => { const result = await original(...args); if (args[1] === 'blob-part') throw new DOMException('stopped after original part ACK', 'AbortError'); return result; });
    await expect(importNovelSource(scope, source, { revision: null }, () => {})).rejects.toMatchObject({ name: 'AbortError' });
    expect(get('source')).toBeUndefined(); const before = writes;
    save.mockImplementation(original); confirmProjection.mockRejectedValueOnce(new Error('cleanup ACK unknown'));
    await expect(importNovelSource(scope, source, { revision: null }, () => {})).rejects.toThrow('cleanup ACK unknown');
    expect(writes).toBe(before); expect(get('source')).toBeUndefined(); expect(run).not.toHaveBeenCalled();
  });
  it("keeps a reopened settings draft on its originally read revision", async () => {
    await prepare(); const baseline = (await loadNovelWorkspace(scope)).editBaseline!;
    await saveNovelSettings(scope, { ...settings, audience: "另一窗口的新受众" });
    const before = writes;
    await expect(saveNovelSettings(scope, { ...settings, audience: "重新打开的旧草稿" }, { revision: baseline.settingsRevision })).rejects.toThrow(/原版本|更新/);
    expect(writes).toBe(before); expect((await loadNovelWorkspace(scope)).settings.audience).toBe("另一窗口的新受众"); expect(run).not.toHaveBeenCalled();
  });
  it("rejects an old original-source baseline before writing any blob parts", async () => {
    const source = await prepare(), baseline = (await loadNovelWorkspace(scope)).editBaseline!;
    await updateNovelSource(scope, await reviseNovelChapters(source, [{ type: "rename", chapterId: source.chapters[0].id, title: "其他窗口的新章名" }]));
    const before = writes;
    await expect(importNovelSource(scope, source, { revision: baseline.sourceRevision })).rejects.toThrow(/原版本|更新/);
    expect(writes).toBe(before); expect((await loadNovelWorkspace(scope)).source?.chapters[0].title).toBe("其他窗口的新章名"); expect(run).not.toHaveBeenCalled();
  });
  it("does not advance the source CAS baseline while immutable parts are being saved", async () => {
    const source = await prepare(), baseline = (await loadNovelWorkspace(scope)).editBaseline!;
    const originalSave = save.getMockImplementation()!, originalManifest = structuredClone(get("source")!);
    let raced = false;
    save.mockImplementation(async (...args) => {
      const result = await originalSave(...args);
      if (!raced && args[1] === "blob-part") { raced = true; saved.set("source|active", { ...structuredClone(originalManifest), revision: originalManifest.revision + 1 }); }
      return result;
    });
    const next = await parseNovelSource("第一章 新\n不同原著字句。\n第二章 续\n新的结尾。");
    await expect(importNovelSource(scope, next, { revision: baseline.sourceRevision })).rejects.toThrow(/原版本|更新/);
    expect(raced).toBe(true); expect(get("source")?.value).toEqual(originalManifest.value); expect(get("source")?.revision).toBe(originalManifest.revision + 1);
    expect((await loadNovelWorkspace(scope)).source?.normalizedHash).toBe(source.normalizedHash); expect(run).not.toHaveBeenCalled();
  });
  it("reloads the whole source and completes all target bodies separately from the outline", async () => {
    const source = await prepare();
    expect((await loadNovelWorkspace(scope)).source?.rawText).toBe(source.rawText);
    await outlined(source);
    const planned = await loadNovelWorkspace(scope);
    expect(planned.canonBasisRevisions).toEqual(Object.fromEntries(["source", "canon", "canon-review"].map(kind => { const record = get(kind)!; return [record.id, record.revision]; })));
    expect(planned.outline?.episodes).toHaveLength(2);
    expect(planned.episodes).toHaveLength(0);
    const progress: string[] = [];
    await writeNovelEpisodes(scope, source, settings, text => progress.push(text), signal());
    const state = await loadNovelWorkspace(scope);
    expect(state.episodes.map(episode => episode.number)).toEqual([1, 2]);
    for (const record of saved.values()) if (record.kind === "episode") {
      expect(record.value).not.toHaveProperty("body");
      expect(record.value).toHaveProperty("documentRef");
    }
    expect(progress.at(-1)).toContain("全部 2 集正文已保存");
    expect(vi.mocked(ensureNovelEpisodeProject)).not.toHaveBeenCalled();
  });

  it("keeps the previous active source when a later multi-part save fails midway", async () => {
    const source = await prepare(), next = await parseNovelSource("原😀".repeat(20_000));
    failWrite = writes + 2;
    await expect(importNovelSource(scope, next)).rejects.toThrow("persistence failure");
    expect((await loadNovelWorkspace(scope)).source?.rawHash).toBe(source.rawHash);
    expect(run).not.toHaveBeenCalled();
  });

  it("rejects source text inconsistent with its retained hashes before replacing the active source", async () => {
    const source = await prepare(), beforeWrites = writes;
    const invalid = { ...source, normalizedText: source.normalizedText.replace("周宁", "伪造") };
    await expect(importNovelSource(scope, invalid)).rejects.toThrow();
    expect(writes).toBe(beforeWrites);
    expect((await loadNovelWorkspace(scope)).source?.normalizedText).toBe(source.normalizedText);
  });

  it("never emits all-book completion when saving a parsed analysis fails", async () => {
    const source = await prepare(), progress: string[] = [];
    failWrite = writes + 1;
    await expect(analyzeNovelBook(scope, source, text => progress.push(text), signal())).rejects.toThrow("persistence failure");
    const state = await loadNovelWorkspace(scope);
    expect(state.canon).toBeNull();
    expect(progress.some(text => text.includes("块已梳理"))).toBe(false);
  });

  it("does not activate an unconfirmed whole-book canon after its final persistence write fails", async () => {
    const source = await prepare(), progress: string[] = [], implementation = save.getMockImplementation()!;
    save.mockImplementation(async (...args) => { if (args[1] === "canon") throw new Error("Injected canon activation failure"); return implementation(...args); });
    await expect(analyzeNovelBook(scope, source, text => progress.push(text), signal())).rejects.toThrow("activation failure");
    const state = await loadNovelWorkspace(scope);
    expect(state.analyses).toHaveLength(2);
    expect(state.canon).toBeNull();
    expect(progress.some(text => text.includes("块已梳理"))).toBe(false);
  });

  it("invalidates canon review, outline and prior episode bodies after manual chapter revisions", async () => {
    const source = await prepare(); await outlined(source);
    await writeNovelEpisodes(scope, source, settings, () => {}, signal());
    const revised = await reviseNovelChapters(source, [{ type: "rename", chapterId: source.chapters[0].id, title: "新的第一章" }]);
    await updateNovelSource(scope, revised);
    const state = await loadNovelWorkspace(scope);
    expect(state.canonReviewed).toBe(false);
    expect(state.outline).toBeNull();
    expect(state.episodes).toHaveLength(0);
    run.mockClear();
    await expect(writeNovelEpisodes(scope, source, settings, () => {}, signal())).rejects.toThrow();
    expect(run).not.toHaveBeenCalled();
  });

  it("rejects source changes while a model result is in flight without adopting that result", async () => {
    const source = await prepare(), replacement = await parseNovelSource("第一章\n这是另一部小说。\n");
    duringRun = async () => { duringRun = undefined; await importNovelSource(scope, replacement); };
    await expect(analyzeNovelBook(scope, source, () => {}, signal())).rejects.toThrow();
    const state = await loadNovelWorkspace(scope);
    expect(state.source?.normalizedHash).toBe(replacement.normalizedHash);
    expect(state.analyses).toHaveLength(0);
    expect(state.canon).toBeNull();
  });

  it("invalidates the reviewed canon and outline after an explicit source-grounded canon edit", async () => {
    const source = await prepare(); await outlined(source);
    const original = await loadNovelWorkspace(scope);
    await saveNovelCanon(scope, { ...original.canon!, summary: "改为按证据解释人物动机，钥匙最后归还原主。" });
    const changed = await loadNovelWorkspace(scope);
    expect(changed.canonReviewed).toBe(false);
    expect(changed.outline).toBeNull();
    run.mockClear();
    await expect(writeNovelEpisodes(scope, source, settings, () => {}, signal())).rejects.toThrow();
    expect(run).not.toHaveBeenCalled();
  });

  it("rejects canon edits that discard an original identity or one of its valid evidence ranges", async () => {
    const source = await prepare(await parseNovelSource("第一章\n周宁捡到钥匙。周宁交给林川。\n"));
    const cite = (quote: string) => {
      const start = Array.from(source.normalizedText.slice(0, source.normalizedText.indexOf(quote))).length;
      return { start, end: start + Array.from(quote).length, quote };
    };
    const implementation = run.getMockImplementation()!;
    run.mockImplementation(async (...args) => {
      const result = await implementation(...args);
      if (!args[1].key.startsWith("analysis:")) return result;
      const value = JSON.parse(result.text);
      value.entities = [
        { key: "zhou", kind: "character", name: "周宁", aliases: [], description: "捡到钥匙后交给林川。", evidence: [cite("周宁捡到钥匙。"), cite("周宁交给林川。")] },
        { key: "lin", kind: "character", name: "林川", aliases: [], description: "接到周宁交来的钥匙。", evidence: [cite("周宁交给林川。")] },
      ];
      return { ...result, text: JSON.stringify(value) };
    });
    await analyzeNovelBook(scope, source, () => {}, signal());
    const original = (await loadNovelWorkspace(scope)).canon!, beforeWrites = writes;
    await expect(saveNovelCanon(scope, { ...original, entities: original.entities.slice(0, 1) })).rejects.toThrow();
    const lostEvidence = structuredClone(original); lostEvidence.entities[0].evidence.pop();
    await expect(saveNovelCanon(scope, lostEvidence)).rejects.toThrow();
    expect(writes).toBe(beforeWrites);
    expect((await loadNovelWorkspace(scope)).canon?.entities).toEqual(original.entities);
  });

  it("invalidates the previous outline when the saved target episode count changes", async () => {
    const source = await prepare(); await outlined(source);
    await saveNovelSettings(scope, { ...settings, episodeCount: 3 });
    const state = await loadNovelWorkspace(scope);
    expect(state.settings.episodeCount).toBe(3);
    expect(state.outline).toBeNull();
    run.mockClear();
    await expect(writeNovelEpisodes(scope, source, settings, () => {}, signal())).rejects.toThrow();
    expect(run).not.toHaveBeenCalled();
  });

  it("does not adopt an outline when the reviewed canon changes while the run is in flight", async () => {
    const source = await prepare(); await reviewed(source);
    duringRun = async (input) => {
      if (!input.key.startsWith("outline:")) return;
      duringRun = undefined;
      const current = await loadNovelWorkspace(scope);
      await saveNovelCanon(scope, { ...current.canon!, summary: "经过核对的新人物动机与结局，替换原来的资料结论。" });
      await reviewCanon(scope);
    };
    await expect(outlineNovelBook(scope, source, settings, () => {}, signal())).rejects.toThrow();
    expect((await loadNovelWorkspace(scope)).outline).toBeNull();
  });

  it("does not save episode text against a canon superseded while its run is in flight", async () => {
    const source = await prepare(); await outlined(source);
    duringRun = async (input) => {
      if (!input.key.startsWith("episode:")) return;
      duringRun = undefined;
      const current = await loadNovelWorkspace(scope);
      await saveNovelCanon(scope, { ...current.canon!, summary: "人物与道具资料已经重新核对，旧总纲需要重新编排。" });
    };
    await expect(writeNovelEpisodes(scope, source, settings, () => {}, signal())).rejects.toThrow();
    expect((await loadNovelWorkspace(scope)).episodes).toHaveLength(0);
    expect([...saved.values()].some(record => record.kind === "episode")).toBe(false);
  });

  it("does not accept a truncated whole-book outline restored from persistence", async () => {
    const source = await prepare(); await outlined(source);
    const record = get("outline")!, value = record.value as { episodes: unknown[] };
    record.value = { ...value, episodes: value.episodes.slice(0, 1) };
    const state = await loadNovelWorkspace(scope);
    expect(state.outline).toBeNull();
    run.mockClear();
    await expect(writeNovelEpisodes(scope, source, settings, () => {}, signal())).rejects.toThrow();
    expect(run).not.toHaveBeenCalled();
  });

  it("does not treat punctuation or an obsolete outline as current persisted episode text", async () => {
    const source = await prepare(); await outlined(source);
    await writeNovelEpisodes(scope, source, settings, () => {}, signal());
    const first = [...saved.values()].find(record => record.kind === "episode")!;
    await externalDocumentEdit((first.value as { documentRef: EpisodeDocRef }).documentRef, "。".repeat(200));
    const state = await loadNovelWorkspace(scope);
    expect(state.episodes.map(episode => episode.number)).toEqual([2]);
    await expect(handoffNovelEpisode(scope, 1)).rejects.toThrow();
    expect(vi.mocked(ensureNovelEpisodeProject)).not.toHaveBeenCalled();
    const outline = get("outline")!;
    outline.value = { ...(outline.value as object), decisions: ["新总纲"] };
    expect((await loadNovelWorkspace(scope)).episodes).toHaveLength(0);
  });

  it("reads later canonical document edits into the parent instead of a note body copy", async () => {
    const source = await prepare(); await outlined(source);
    await writeNovelEpisodes(scope, source, settings, () => {}, signal());
    const first = (await loadNovelWorkspace(scope)).episodes[0];
    const ref = (get("episode", `${first.outlineHash}:1`)!.value as { documentRef: EpisodeDocRef }).documentRef;
    const changed = "场景一，日，仓库。周宁核对了新的线索，把钥匙交回真正失主。".repeat(6);
    await externalDocumentEdit(ref, changed);
    expect((await loadNovelWorkspace(scope)).episodes[0].body).toBe(changed);
    expect(get("episode", `${first.outlineHash}:1`)!.value).not.toHaveProperty("body");
  });

  it("blocks a stale editor and writes a current edit through the same canonical document", async () => {
    const source = await prepare(); await outlined(source);
    await writeNovelEpisodes(scope, source, settings, () => {}, signal());
    const first = (await loadNovelWorkspace(scope)).episodes[0];
    const ref = (get("episode", `${first.outlineHash}:1`)!.value as { documentRef: EpisodeDocRef }).documentRef;
    await externalDocumentEdit(ref, "周宁先核对了失主身份，再把钥匙放进证物袋，准备正式交还。".repeat(6));
    writeDocument.mockClear();
    await expect(saveNovelEpisode(scope, first, "旧编辑器试图覆盖子稿中的新正文。".repeat(10))).rejects.toThrow();
    expect(writeDocument).not.toHaveBeenCalled();
    const current = (await loadNovelWorkspace(scope)).episodes[0];
    const revisedBody = "场景二，夜，门口。周宁向失主确认了钥匙编号，双方完成交接。".repeat(6);
    await saveNovelEpisode(scope, current, revisedBody);
    expect(writeDocument).toHaveBeenCalledWith(scope, expect.objectContaining({ number: 1, body: revisedBody }), expect.objectContaining({ documentId: ref.documentId }));
    expect((await loadNovelWorkspace(scope)).episodes[0].body).toBe(revisedBody);
    expect(get("episode", `${first.outlineHash}:1`)!.value).not.toHaveProperty("body");
  });

  it("switches the parent to the child document reference after handoff and keeps both editors on that document", async () => {
    const source = await prepare(); await outlined(source);
    await writeNovelEpisodes(scope, source, settings, () => {}, signal());
    const first = (await loadNovelWorkspace(scope)).episodes[0];
    const result = await handoffNovelEpisode(scope, 1);
    expect(result).toEqual({ projectId: childIdentity.projectId, scriptId: childIdentity.scriptId });
    const metadata = get("episode", `${first.outlineHash}:1`)!.value as { documentRef: EpisodeDocRef };
    expect(metadata.documentRef).toMatchObject(childIdentity);
    const childBody = "子工程编辑器修改了对白和动作，周宁先敲门再说明交还钥匙的理由。".repeat(6);
    await externalDocumentEdit(metadata.documentRef, childBody);
    const parent = (await loadNovelWorkspace(scope)).episodes[0];
    expect(parent.body).toBe(childBody);
    const parentBody = "父工作区继续编辑同一份稿件，周宁核对编号并请失主签收，事情结束。".repeat(6);
    await saveNovelEpisode(scope, parent, parentBody);
    expect((await readNovelEpisodeDocument(metadata.documentRef)).body).toBe(parentBody);
    expect(get("episode", `${first.outlineHash}:1`)!.value).not.toHaveProperty("body");
    expect((get("episode", `${first.outlineHash}:1`)!.value as { documentRef: EpisodeDocRef }).documentRef).toMatchObject(childIdentity);
  });

  it("keeps a structured child as a read-only view and never saves its flattened text", async () => {
    const source = await prepare(); await outlined(source);
    await writeNovelEpisodes(scope, source, settings, () => {}, signal());
    await handoffNovelEpisode(scope, 1);
    const original = (await loadNovelWorkspace(scope)).episodes[0];
    const doc = documents.get(documentKey(original.documentRef!))!;
    doc.readOnly = true;
    await externalDocumentEdit(doc.ref, "结构化场次\n\n子工程新对白。");
    const before = structuredClone([...saved.values()]);
    const continued = (await loadNovelWorkspace(scope)).episodes[0];
    expect(continued).toMatchObject({ body: "结构化场次\n\n子工程新对白。", documentStatus: "read-only", projectId: childIdentity.projectId });
    expect(readDocument).toHaveBeenLastCalledWith(expect.anything(), false);
    expect(readDocument.mock.calls.some(([ref, view]) => ref.projectId === childIdentity.projectId && view === true)).toBe(true);
    writeDocument.mockClear();
    await expect(saveNovelEpisode(scope, continued, "试图用父textarea覆盖结构稿".repeat(20))).rejects.toThrow("只读投影");
    expect(writeDocument).not.toHaveBeenCalled();
    expect([...saved.values()]).toEqual(before);
    expect(await handoffNovelEpisode(scope, 1)).toEqual({ projectId: childIdentity.projectId, scriptId: childIdentity.scriptId });
    expect(ensureNovelEpisodeProject).toHaveBeenCalledTimes(1);
  });

  it("keeps an unavailable child's original identity without hiding it or creating another project", async () => {
    const source = await prepare(); await outlined(source);
    await writeNovelEpisodes(scope, source, settings, () => {}, signal());
    await handoffNovelEpisode(scope, 1);
    const original = (await loadNovelWorkspace(scope)).episodes[0];
    documents.delete(documentKey(original.documentRef!));
    const next = await loadNovelWorkspace(scope);
    expect(next.episodes).toHaveLength(2);
    expect(next.episodes[0]).toMatchObject({ documentStatus: "unavailable", body: "", projectId: childIdentity.projectId, scriptId: childIdentity.scriptId, documentRef: original.documentRef });
    await expect(saveNovelEpisode(scope, next.episodes[0], "不能覆盖".repeat(30))).rejects.toThrow("原制作项目");
    await expect(handoffNovelEpisode(scope, 1)).resolves.toEqual({ projectId: childIdentity.projectId, scriptId: childIdentity.scriptId });
    expect(ensureNovelEpisodeProject).toHaveBeenCalledTimes(1);
  });

  it.each([1, 2])("reports no all-episode success when body persistence %s fails", async (failedBody) => {
    const source = await prepare(); await outlined(source);
    const progress: string[] = [];
    failWrite = writes + failedBody;
    await expect(writeNovelEpisodes(scope, source, settings, text => progress.push(text), signal())).rejects.toThrow("persistence failure");
    expect((await loadNovelWorkspace(scope)).episodes).toHaveLength(failedBody - 1);
    expect(progress.some(text => text.includes("全部 2 集正文已保存"))).toBe(false);
  });
});
