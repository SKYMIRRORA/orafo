import { preparationHash } from "./script-source";
import { validateNovelImportOrigin } from './novel-import-origin';
import { buildNovelChunks, parseNovelSource, verifyNovelCoverage, type NovelSource } from "./novel-source";
import { confirmNovelRecordProjection, loadNovelRecords, saveNovelRecord, type NovelScope, type NovelRecord, type NovelWriteGuard } from "./novel-store";
import { runNovelText, resumeNovelText, cancelNovelText, loadNovelJobs, type NovelTextJob } from "./novel-runtime";
import { ensureNovelEpisodeProject } from "./novel-episode-handoff";
import { writeNovelEpisodeDocument, readNovelEpisodeDocument, resolveNovelEpisodeDocument } from "./novel-episode-document";
import { DEFAULT_NOVEL_SETTINGS, buildNovelCanon, validateNovelCanon, novelSettings, novelAnalysisGoal, parseNovelAnalysis, novelSummaryGoal, parseNovelSummary, novelOutlineGoal, parseNovelOutline, novelEpisodeGoal, parseNovelEpisode, type NovelAnalysis, type NovelCanon, type NovelSettings, type NovelOutline, type NovelEpisode, type NovelSummary } from "./novel-adaptation";

export type NovelJobView = { key: string; runId: string; state: string; stage: string };
export type NovelEpisodeView = NovelEpisode & { documentStatus?: "read-only" | "unavailable" };
export type NovelEditBaseline = { sourceRevision: number | null; settingsRevision: number | null };
export type NovelWorkspaceState = { source: NovelSource | null; settings: NovelSettings; analyses: NovelAnalysis[]; canon: NovelCanon | null; canonReviewed: boolean; canonBasisRevisions?: Record<string, number>; editBaseline?: NovelEditBaseline; outline: NovelOutline | null; episodes: NovelEpisodeView[]; jobs: NovelJobView[] };
export type NovelExpectedBaseline = { revision: number | null };
type Progress = (text: string) => void;
const encoder = new TextEncoder();
const chunkBudget = { maxScalars: 1800, maxUtf8Bytes: 7500 };
export const novelBookChunks = (source: NovelSource) => buildNovelChunks(source, chunkBudget);
const abort = (signal?: AbortSignal) => { if (signal?.aborted) throw new DOMException("已停止等待，原任务和已完成内容保留。", "AbortError"); };
const cleanCanon = (canon: NovelCanon): NovelCanon => { const { basisHash: _basis, ...value } = canon; return value; };
const hash = (value: unknown) => preparationHash(JSON.stringify(value));
const read = <T>(records: NovelRecord[], kind: string, key = "active"): NovelRecord<T> | undefined => records.find(x => x.kind === kind && x.key === key) as NovelRecord<T> | undefined;

async function put<T>(scope: NovelScope, kind: string, key: string, value: T, expected?: NovelExpectedBaseline, assertCurrent?: NovelWriteGuard): Promise<NovelRecord<T>> {
  assertCurrent?.();
  const records = await loadNovelRecords(scope), old = read<T>(records, kind, key);
  assertCurrent?.();
  if (expected && (old?.revision ?? null) !== expected.revision) throw new Error("小说记录已由其他操作更新，本机填写和原版本已保留，请重新读取后核对。");
  if (old && JSON.stringify(old.value) === JSON.stringify(value)) return assertCurrent ? confirmNovelRecordProjection(scope, old, assertCurrent) : old;
  return saveNovelRecord(scope, kind, key, value, old?.revision ?? null, assertCurrent);
}
type BlobManifest = { version: 1; digest: string; parts: { key: string; digest: string }[] };
// Split the serialized value, measuring the escaped JSON that crosses HTTP.
// A manifest becomes active only after every immutable part is confirmed.
async function saveBlob<T>(scope: NovelScope, kind: string, value: T, expected?: NovelExpectedBaseline, assertCurrent?: NovelWriteGuard): Promise<NovelRecord<BlobManifest>> {
  assertCurrent?.();
  if (expected) {
    const old = read(await loadNovelRecords(scope), kind);
    assertCurrent?.();
    if ((old?.revision ?? null) !== expected.revision) throw new Error("原著已由其他操作更新，本机填写和原版本已保留，请重新读取后核对。");
  }
  const serialized = JSON.stringify(value), digest = await preparationHash(serialized);
  assertCurrent?.();
  const parts: BlobManifest["parts"] = [];
  let text = "", cost = 0;
  async function flush() {
    if (!text) return;
    const key = `${kind}:${digest}:${parts.length}`, partHash = await preparationHash(text);
    assertCurrent?.();
    await put(scope, "blob-part", key, { text, digest: partHash }, undefined, assertCurrent);
    assertCurrent?.();
    parts.push({ key, digest: partHash }); text = ""; cost = 0;
  }
  const values: string[] = [];
  for (const point of serialized) {
    const size = encoder.encode(JSON.stringify(point)).length;
    if (cost + size > 180_000) { text = values.join(""); values.length = 0; await flush(); }
    values.push(point); cost += size;
  }
  text = values.join(""); await flush();
  return put(scope, kind, "active", { version: 1, digest, parts }, expected, assertCurrent);
}
async function loadBlob<T>(records: NovelRecord[], kind: string): Promise<T | null> {
  const manifest = read<BlobManifest>(records, kind)?.value;
  if (!manifest) return null;
  if (manifest.version !== 1 || !Array.isArray(manifest.parts) || !manifest.parts.length || manifest.parts.length > 1500) throw new Error("小说来源索引无法核对，请保留原记录。");
  const pieces: string[] = [];
  for (const part of manifest.parts) {
    const value = read<{ text: string; digest: string }>(records, "blob-part", part.key)?.value;
    if (!value || typeof value.text !== "string" || value.digest !== part.digest || await preparationHash(value.text) !== part.digest) throw new Error("小说记录尚未完整保存，缺失的分片没有被算作完成。");
    pieces.push(value.text);
  }
  const serialized = pieces.join("");
  if (await preparationHash(serialized) !== manifest.digest) throw new Error("小说记录内容与固定版本不一致。");
  return JSON.parse(serialized) as T;
}
async function sourceFrom(records: NovelRecord[]): Promise<NovelSource | null> {
  const source = await loadBlob<NovelSource>(records, "source");
  if (!source) return null;
  if (source.schemaVersion !== 1 || source.offsetUnit !== "unicode_scalar" || typeof source.rawText !== "string" || typeof source.normalizedText !== "string" || await preparationHash(source.rawText) !== source.rawHash || await preparationHash(source.normalizedText) !== source.normalizedHash) throw new Error("原著版本无法核对，请重新读取来源。");
  verifyNovelCoverage(source);
  validateNovelImportOrigin(source.importOrigin, source.rawText, source.rawHash);
  return source;
}
async function requireCurrentSource(scope: NovelScope, source: NovelSource) {
  const actual = await sourceFrom(await loadNovelRecords(scope));
  if (!actual || actual.normalizedHash !== source.normalizedHash || actual.chapterRevision !== source.chapterRevision || JSON.stringify(actual.chapters) !== JSON.stringify(source.chapters)) throw new Error("原著或章界已经变化，已保留旧结果，请按当前来源继续。");
}
function summaries(analyses: NovelAnalysis[]): NovelSummary[] { return analyses.map(x => ({ summary: x.summary, coveredChunkIds: [x.chunkId] })); }
type StoredEpisode = Omit<NovelEpisode, "body">;
const episodeMetadata = (value: NovelEpisodeView): StoredEpisode => { const { body: _body, documentStatus: _status, ...metadata } = value; return metadata; };
async function matchingEpisodes(records: NovelRecord[], outline: NovelOutline | null, outlineHash?: string): Promise<NovelEpisodeView[]> {
  if (!outline || !outlineHash) return [];
  const entries = records.filter(x => x.kind === "episode").map(x => x.value as StoredEpisode).filter(x => x.sourceHash === outline.sourceHash && x.outlineHash === outlineHash && Number.isInteger(x.number) && x.number > 0 && x.number <= outline.episodes.length && x.title === outline.episodes[x.number - 1].title && x.documentRef);
  const hydrated = await Promise.all(entries.map(async (entry): Promise<NovelEpisodeView> => {
    const child = !!entry.projectId && !!entry.scriptId && entry.documentRef!.projectId === entry.projectId && entry.documentRef!.scriptId === entry.scriptId;
    try {
      const actual = await readNovelEpisodeDocument(entry.documentRef!, child);
      return { ...entry, body: actual.body, documentRef: actual.ref, ...(actual.readOnly ? { documentStatus: "read-only" } : {}) };
    } catch (error) {
      if (!child) throw error;
      // Keep the original child identity, including when access or its source is lost.
      // A failed read must never turn an existing child into another create action.
      return { ...entry, body: "", documentStatus: "unavailable" };
    }
  }));
  return hydrated.filter(x => !!x.projectId || typeof x.body === "string" && x.body.length <= 24_000 && x.body.replace(/[\s\p{P}\p{S}]/gu, "").length >= 100).sort((a, b) => a.number - b.number);
}
export async function loadNovelWorkspace(scope: NovelScope): Promise<NovelWorkspaceState> {
  const records = await loadNovelRecords(scope), source = await sourceFrom(records);
  const settings = novelSettings(read<NovelSettings>(records, "settings")?.value ?? DEFAULT_NOVEL_SETTINGS);
  const chunks = source ? buildNovelChunks(source, chunkBudget) : [];
  const analyses = source ? chunks.flatMap(chunk => { const item = read<NovelAnalysis>(records, "analysis", `${chunk.id}@${source.chapterRevision}`)?.value; return item?.sourceHash === source.normalizedHash && item.chapterRevision === source.chapterRevision ? [item] : []; }) : [];
  let canon = await loadBlob<NovelCanon>(records, "canon");
  if (canon && source) { try { validateNovelCanon(canon, source, chunks); } catch { canon = null; } } else canon = null;
  const canonHash = canon ? await hash(cleanCanon(canon)) : "";
  const canonReviewed = !!canon && read<{ hash: string }>(records, "canon-review")?.value.hash === canonHash;
  if (canon) canon = { ...canon, basisHash: canonHash };
  const outlineRecord = read<NovelOutline>(records, "outline");
  let outline = outlineRecord?.value ?? null;
  const settingsHash = await hash(settings);
  if (outline && (!source || outline.sourceHash !== source.normalizedHash || outline.settingsHash !== settingsHash || read<{ canonHash: string }>(records, "outline-basis")?.value.canonHash !== canonHash)) outline = null;
  if (outline && source && canon) { try { outline = await parseNovelOutline(JSON.stringify(outline), source, canon, settings); } catch { outline = null; } }
  const outlineHash = outline ? await hash(outline) : undefined;
  const jobs = (await loadNovelJobs(scope)).map(job => ({ key: job.key, runId: job.runId, state: job.state, stage: job.key.split(":")[0] }));
  const canonBasisRevisions = Object.fromEntries(records.filter(record => ["source", "canon", "canon-review"].includes(record.kind) && record.key === "active").map(record => [record.id, record.revision]));
  const editBaseline = { sourceRevision: read(records, "source")?.revision ?? null, settingsRevision: read(records, "settings")?.revision ?? null };
  return { source, settings, analyses, canon, canonReviewed, canonBasisRevisions, editBaseline, outline, episodes: await matchingEpisodes(records, outline, outlineHash), jobs };
}
export async function importNovelSource(scope: NovelScope, source: NovelSource, expected?: NovelExpectedBaseline, assertCurrent?: NovelWriteGuard): Promise<void> {
  assertCurrent?.();
  // Re-validate local text/hash before making it an authoritative source.
  const parsed = await parseNovelSource(source.rawText, { fileName: source.fileName });
  assertCurrent?.();
  if (parsed.rawHash !== source.rawHash || parsed.normalizedHash !== source.normalizedHash || source.normalizedText !== parsed.normalizedText || source.scalarLength !== parsed.scalarLength || source.rawByteLength !== parsed.rawByteLength || source.rawScalarLength !== parsed.rawScalarLength || source.normalizedByteLength !== parsed.normalizedByteLength || JSON.stringify(source.normalization) !== JSON.stringify(parsed.normalization)) throw new Error("来源与原始文件或规范化映射不一致，没有保存。");
  verifyNovelCoverage(source);
  validateNovelImportOrigin(source.importOrigin, source.rawText, source.rawHash);
  await saveBlob(scope, "source", source, expected, assertCurrent);
}
export const updateNovelSource = importNovelSource;
export async function saveNovelSettings(scope: NovelScope, settings: NovelSettings, expected?: NovelExpectedBaseline): Promise<void> { await put(scope, "settings", "active", novelSettings(settings), expected); }

async function checkedRun<T>(scope: NovelScope, stage: string, source: NovelSource, goal: string, parse: (text: string) => T | Promise<T>, signal: AbortSignal): Promise<{ value: T; runId: string }> {
  abort(signal); await requireCurrentSource(scope, source);
  const digest = await preparationHash(goal), prefix = `${stage}:${digest}`;
  const records = await loadNovelRecords(scope), jobs = await loadNovelJobs(scope);
  const previous = jobs.filter(x => x.key.startsWith(prefix + ":")).sort((a, b) => b.createdAt.localeCompare(a.createdAt))[0];
  const invalid = previous && read(records, "invalid-result", previous.key);
  const finished = previous && ["failed", "cancelled"].includes(previous.state);
  // Re-entry follows a visible user action. An unknown request always keeps its
  // exact ID; only a known terminal failure/invalid output gets a new attempt.
  const attempt = previous ? Number(previous.key.split(":").at(-1)) + (finished || invalid ? 1 : 0) : 1;
  const key = `${prefix}:${attempt}`;
  const result = await runNovelText(scope, { key, sourceHash: source.normalizedHash, goal, maxOutputTokens: stage === "episode" ? 12000 : 10000 }, signal);
  abort(signal); await requireCurrentSource(scope, source);
  try { return { value: await parse(result.text), runId: result.runId }; }
  catch (error) { await put(scope, "invalid-result", key, { runId: result.runId, reason: error instanceof Error ? error.message : "结果未通过结构与引文核对" }); throw error; }
}
export async function analyzeNovelBook(scope: NovelScope, source: NovelSource, onProgress: Progress, signal: AbortSignal): Promise<void> {
  await requireCurrentSource(scope, source);
  if ((await loadNovelWorkspace(scope)).canon) { onProgress("当前原著和章界的全书资料已完成，保留已核对的人工修改。"); return; }
  const chunks = buildNovelChunks(source, chunkBudget), analyses: NovelAnalysis[] = [];
  const records = await loadNovelRecords(scope);
  for (const [index, chunk] of chunks.entries()) {
    abort(signal); onProgress(`梳理原著 ${index + 1}/${chunks.length} 块，已完成的块不会重复提交`);
    const analysisKey = `${chunk.id}@${source.chapterRevision}`;
    const existing = read<NovelAnalysis>(records, "analysis", analysisKey)?.value;
    if (existing?.sourceHash === source.normalizedHash && existing.chapterRevision === source.chapterRevision) { analyses.push(existing); continue; }
    const result = await checkedRun(scope, "analysis", source, novelAnalysisGoal(source, chunk), text => parseNovelAnalysis(text, source, chunk), signal);
    const value = { ...result.value, runId: result.runId };
    await put(scope, "analysis", analysisKey, value); analyses.push(value);
  }
  let level = summaries(analyses), depth = 0;
  while (level.length > 1) {
    const next: NovelSummary[] = [], groups: NovelSummary[][] = [];
    let group: NovelSummary[] = [], size = 0;
    for (const item of level) {
      const bytes = encoder.encode(JSON.stringify(item)).length;
      if (group.length && size + bytes > 18_000) { groups.push(group); group = []; size = 0; }
      if (bytes > 18_000) throw new Error("摘要的覆盖目录超出单次汇总容量，请拆分来源；完整原文和已分析结果仍保留。");
      group.push(item); size += bytes;
    }
    if (group.length) groups.push(group);
    if (groups.length === level.length) throw new Error("全书摘要无法继续在当前文字容量内合并，已保留全部分块资料；请分卷处理。");
    for (const [index, values] of groups.entries()) {
      abort(signal); onProgress(`汇总全书 第${depth + 1}层 ${index + 1}/${groups.length}`);
      if (values.length === 1) { next.push(values[0]); continue; }
      const result = await checkedRun(scope, "summary", source, novelSummaryGoal(values), text => parseNovelSummary(text, values), signal);
      next.push(result.value);
    }
    level = next; depth++;
  }
  const canon = buildNovelCanon(source, chunks, analyses, level[0]);
  await requireCurrentSource(scope, source); await saveBlob(scope, "canon", canon);
  onProgress(`全文 ${chunks.length}/${chunks.length} 块已梳理；请核对资料和待解决问题`);
}
export async function saveNovelCanon(scope: NovelScope, candidate: NovelCanon): Promise<void> {
  const state = await loadNovelWorkspace(scope);
  if (!state.source || !state.canon || candidate.basisHash !== state.canon.basisHash) throw new Error("资料已被其他操作更新，请重新读取后核对。");
  validateNovelCanon(candidate, state.source, buildNovelChunks(state.source, chunkBudget));
  const before = new Set(state.canon.questions), after = new Set(candidate.questions), resolved = candidate.resolutions ?? [];
  for (const question of before) if (!after.has(question) && !resolved.some(x => x.question === question && x.resolution.trim().length >= 2)) throw new Error("移除待核问题时请写下解决说明。");
  const priorIds = state.canon.entities.flatMap(x => x.mergedFromIds ?? [x.id]), nextIds = candidate.entities.flatMap(x => x.mergedFromIds ?? [x.id]);
  const ids = new Set(priorIds);
  if (nextIds.length !== new Set(nextIds).size || nextIds.length !== priorIds.length || nextIds.some(x => !ids.has(x)) || candidate.entities.some(x => !x.name.trim() || !x.description.trim() || !state.canon!.entities.some(old => old.id === x.id))) throw new Error("编辑或合并资料要保留全部原对象身份、描述和证据，不可重复或遗漏。");
  for (const original of state.canon.entities) {
    const target = candidate.entities.find(x => x.id === original.id || x.mergedFromIds?.includes(original.id));
    if (!target || original.evidence.some(old => !target.evidence.some(x => x.start === old.start && x.end === old.end && x.quote === old.quote))) throw new Error("合并资料不能删除原文证据。");
  }
  await saveBlob(scope, "canon", cleanCanon(candidate));
}
export async function reviewCanon(scope: NovelScope): Promise<void> {
  const state = await loadNovelWorkspace(scope);
  if (!state.canon || !state.source) throw new Error("请先完成全书分析。");
  if (state.canon.questions.length) throw new Error("全书资料还有待解决问题，请逐项写明决定后再确认。");
  await put(scope, "canon-review", "active", { hash: await hash(cleanCanon(state.canon)), reviewedAt: new Date().toISOString() });
}
export const reviewNovelCanon = reviewCanon;
export async function outlineNovelBook(scope: NovelScope, source: NovelSource, settings: NovelSettings, onProgress: Progress, signal: AbortSignal): Promise<void> {
  await requireCurrentSource(scope, source); await saveNovelSettings(scope, settings);
  const state = await loadNovelWorkspace(scope);
  if (!state.canon || !state.canonReviewed) throw new Error("请先解决全书资料问题并保存本版核对决定。");
  onProgress(`编排全部 ${settings.episodeCount} 集的故事推进与来源`);
  const canon = state.canon;
  const result = await checkedRun(scope, "outline", source, await novelOutlineGoal(source, canon, settings), text => parseNovelOutline(text, source, canon, settings), signal);
  await requireCurrentSource(scope, source);
  const actual = await loadNovelWorkspace(scope);
  if (actual.canon?.basisHash !== canon.basisHash || !actual.canonReviewed || JSON.stringify(actual.settings) !== JSON.stringify(settings)) throw new Error("资料或改编目标已经变化，原运行保留，这份总纲未采用。");
  await put(scope, "outline", "active", result.value);
  await put(scope, "outline-basis", "active", { canonHash: canon.basisHash, runId: result.runId });
  onProgress(`全部 ${settings.episodeCount} 集总纲已保存，尚未等同分集正文`);
}
export async function writeNovelEpisodes(scope: NovelScope, source: NovelSource, settings: NovelSettings, onProgress: Progress, signal: AbortSignal): Promise<void> {
  const state = await loadNovelWorkspace(scope);
  if (!state.outline || !state.canon || !state.canonReviewed || state.outline.questions.length) throw new Error("请先取得当前目标的完整总纲并处理未决问题。");
  const outline = state.outline, outlineHash = await hash(outline);
  if (JSON.stringify(settings) !== JSON.stringify(state.settings)) throw new Error("请先保存当前改编设定并重新编排总纲。");
  for (const entry of outline.episodes) {
    abort(signal); await requireCurrentSource(scope, source);
    const current = await loadNovelWorkspace(scope);
    if (!current.outline || await hash(current.outline) !== outlineHash) throw new Error("总纲已经变化，已写集数保留，请按新总纲继续。");
    if (current.episodes.some(x => x.number === entry.number)) continue;
    onProgress(`撰写第 ${entry.number}/${settings.episodeCount} 集完整正文`);
    const result = await checkedRun(scope, "episode", source, await novelEpisodeGoal(source, state.canon, outline, settings, entry.number), text => parseNovelEpisode(text, source, outline, entry.number), signal);
    const actual = await loadNovelWorkspace(scope);
    if (!actual.outline || await hash(actual.outline) !== outlineHash) throw new Error("总纲已经变化，原文字运行保留，没有写入过时正文。");
    const documentRef = await writeNovelEpisodeDocument(scope, result.value);
    await put(scope, "episode", `${outlineHash}:${entry.number}`, episodeMetadata({ ...result.value, documentRef, runId: result.runId }));
  }
  onProgress(`全部 ${settings.episodeCount} 集正文已保存；制作与交付尚需逐集完成`);
}
export async function saveNovelEpisode(scope: NovelScope, episode: NovelEpisode, body: string): Promise<void> {
  const state = await loadNovelWorkspace(scope), current = state.episodes.find(x => x.number === episode.number);
  if (current?.documentStatus) throw new Error("本集制作稿已结构化或暂不可读取，请在原制作项目继续编辑；不会把只读投影保存为原文块。");
  if (!current || !current.documentRef || current.outlineHash !== episode.outlineHash || current.body !== episode.body || current.documentRef.contentRevision !== episode.documentRef?.contentRevision || current.documentRef.bodyHash !== episode.documentRef?.bodyHash) throw new Error("这一集已被其他操作更新，请重新读取后编辑。");
  if (body.length > 24_000 || body.replace(/[\s\p{P}\p{S}]/gu, "").length < 100) throw new Error("本集正文需包含至少100个有效字符，且不超过24000字符。");
  const documentRef = await writeNovelEpisodeDocument(scope, { ...current, body }, current.documentRef);
  await put(scope, "episode", `${episode.outlineHash}:${episode.number}`, episodeMetadata({ ...current, documentRef }));
}
export async function handoffNovelEpisode(scope: NovelScope, episodeNumber: number): Promise<{ projectId: string; scriptId: string }> {
  const state = await loadNovelWorkspace(scope), episode = state.episodes.find(x => x.number === episodeNumber);
  if (!episode || !state.outline || !state.canonReviewed) throw new Error("本集还没有当前总纲的完整正文，不能建立制作项目。");
  if (episode.projectId && episode.scriptId) {
    if (episode.documentRef?.projectId !== episode.projectId || episode.documentRef.scriptId !== episode.scriptId) throw new Error("本集制作稿的来源身份不一致，请重新读取。");
    return { projectId: episode.projectId, scriptId: episode.scriptId };
  }
  const result = await ensureNovelEpisodeProject(scope, { ...episode, settings: state.settings });
  const documentRef = await resolveNovelEpisodeDocument(result.projectId, result.scriptId);
  if (documentRef.bodyHash !== await preparationHash(episode.body)) throw new Error("制作项目的正文已变化，请核对原项目，不会覆盖或新建第二份。");
  await put(scope, "episode", `${episode.outlineHash}:${episode.number}`, episodeMetadata({ ...episode, ...result, documentRef }));
  return result;
}
export async function resumeNovelJob(scope: NovelScope, key: string, signal: AbortSignal): Promise<void> { await resumeNovelText(scope, key, signal); }
export async function cancelNovelJob(scope: NovelScope, key: string): Promise<void> { await cancelNovelText(scope, key); }
