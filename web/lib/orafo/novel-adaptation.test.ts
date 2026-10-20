import { describe, expect, it } from "vitest";
import { preparationHash } from "./script-source";
import { buildNovelChunks, parseNovelSource, type NovelSource, type NovelChunk } from "./novel-source";
import { DEFAULT_NOVEL_SETTINGS, buildNovelCanon, mergeNovelCanonEntities, parseNovelAnalysis, parseNovelEpisode, parseNovelOutline, parseNovelSummary, validateNovelCanon, type NovelCanon, type NovelOutline, type NovelSettings } from "./novel-adaptation";

async function fixture() {
  const source = await parseNovelSource("第一章 门\n😀周宁捡到钥匙。\n\n第二章 信\n周宁交还钥匙。\n");
  const chunks = buildNovelChunks(source, { maxScalars: 200, maxUtf8Bytes: 600 });
  return { source, chunks };
}
function rawAnalysis(source: NovelSource, chunk: NovelChunk) {
  const points = Array.from(source.normalizedText), start = chunk.start, end = Math.min(chunk.start + 2, chunk.end);
  return { sourceHash: source.normalizedHash, chunkId: chunk.id, summary: "本块人物取得或交还钥匙。", entities: [{ key: "person", kind: "character", name: "周宁", aliases: [], description: "原文出现的人物。", evidence: [{ start, end, quote: points.slice(start, end).join("") }] }], events: [], questions: [] };
}
function canonFixture(source: NovelSource, chunks: NovelChunk[]): NovelCanon {
  return buildNovelCanon(source, chunks, chunks.map(chunk => parseNovelAnalysis(JSON.stringify(rawAnalysis(source, chunk)), source, chunk)), { summary: "周宁捡到钥匙，随后交还。", coveredChunkIds: chunks.map(chunk => chunk.id) });
}
async function outlineFixture(source: NovelSource, chunks: NovelChunk[], canon: NovelCanon, settings: NovelSettings): Promise<NovelOutline> {
  return { sourceHash: source.normalizedHash, settingsHash: await preparationHash(JSON.stringify(settings)), title: "钥匙", logline: "一把钥匙归还原主。", decisions: [], episodes: Array.from({ length: settings.episodeCount }, (_, index) => ({ number: index + 1, title: `第${index + 1}集`, summary: "找回物主并交还钥匙。", hook: "信封是谁留下的？", sourceChunkIds: index === 0 ? chunks.map(chunk => chunk.id) : [chunks.at(-1)!.id], entityIds: [canon.entities[0].id], continuityIn: "周宁尚未交还钥匙。", continuityOut: "周宁记录下一步线索。" })), omissions: [], questions: [] };
}

describe("novel analysis evidence is an exact global Unicode source range", () => {
  it("accepts global scalar offsets containing emoji and rejects UTF-16, invented or out-of-block citations", async () => {
    const { source, chunks } = await fixture(), chunk = chunks[0], value = rawAnalysis(source, chunk);
    const points = Array.from(source.normalizedText), start = points.indexOf("😀");
    value.entities[0].evidence = [{ start, end: start + 3, quote: "😀周宁" }];
    expect(parseNovelAnalysis(JSON.stringify(value), source, chunk).entities[0].evidence[0]).toEqual({ start, end: start + 3, quote: "😀周宁" });
    const forged = structuredClone(value); forged.entities[0].evidence[0].quote = "😀林川";
    expect(() => parseNovelAnalysis(JSON.stringify(forged), source, chunk)).toThrow();
    const utf16 = structuredClone(value); utf16.entities[0].evidence[0].end++;
    expect(() => parseNovelAnalysis(JSON.stringify(utf16), source, chunk)).toThrow();
    const other = structuredClone(value); other.entities[0].evidence = [{ start: chunks[1].start, end: chunks[1].start + 2, quote: points.slice(chunks[1].start, chunks[1].start + 2).join("") }];
    expect(() => parseNovelAnalysis(JSON.stringify(other), source, chunk)).toThrow();
  });

  it("keeps whitespace in a valid quotation rather than trimming the original evidence", async () => {
    const source = await parseNovelSource("第一章\n  周宁\n"), chunk = buildNovelChunks(source, { maxScalars: 100, maxUtf8Bytes: 300 })[0], value = rawAnalysis(source, chunk);
    const start = Array.from(source.normalizedText).indexOf(" ");
    value.entities[0].evidence = [{ start, end: start + 4, quote: "  周宁" }];
    expect(parseNovelAnalysis(JSON.stringify(value), source, chunk).entities[0].evidence[0].quote).toBe("  周宁");
  });

  it("rejects a wrong source, wrong chunk and repeated object identity", async () => {
    const { source, chunks } = await fixture(), value = rawAnalysis(source, chunks[0]);
    expect(() => parseNovelAnalysis(JSON.stringify({ ...value, sourceHash: "b".repeat(64) }), source, chunks[0])).toThrow();
    expect(() => parseNovelAnalysis(JSON.stringify({ ...value, chunkId: chunks[1].id }), source, chunks[0])).toThrow();
    expect(() => parseNovelAnalysis(JSON.stringify({ ...value, entities: [value.entities[0], value.entities[0]] }), source, chunks[0])).toThrow();
  });
});

describe("whole-book canon and summaries never equate a subset with completion", () => {
  it("rejects a missing analysis, duplicate analysis, old source and a truncated chunk plan", async () => {
    const { source, chunks } = await fixture();
    const analyses = chunks.map(chunk => parseNovelAnalysis(JSON.stringify(rawAnalysis(source, chunk)), source, chunk));
    const summary = { summary: "完整因果与结局。", coveredChunkIds: chunks.map(chunk => chunk.id) };
    expect(() => buildNovelCanon(source, chunks, analyses.slice(1), summary)).toThrow();
    expect(() => buildNovelCanon(source, chunks, [analyses[0], analyses[0]], summary)).toThrow();
    expect(() => buildNovelCanon(source, chunks, analyses.map((item, index) => index ? item : { ...item, sourceHash: "0".repeat(64) }), summary)).toThrow();
    expect(() => buildNovelCanon(source, chunks.slice(0, 1), analyses.slice(0, 1), { summary: "只读了第一块。", coveredChunkIds: [chunks[0].id] })).toThrow();
    const corrupted = structuredClone(analyses); corrupted[0].entities[0].evidence[0].quote = "持久化后被改过的假引文";
    expect(() => buildNovelCanon(source, chunks, corrupted, summary)).toThrow();
  });

  it("retains same-name records separately, and revalidates quote evidence on edited canon", async () => {
    const { source, chunks } = await fixture(), canon = canonFixture(source, chunks);
    expect(canon.entities).toHaveLength(2);
    expect(new Set(canon.entities.map(entity => entity.id)).size).toBe(2);
    expect(canon.questions.length).toBeGreaterThan(0);
    const changed = structuredClone(canon); changed.entities[0].evidence[0].quote = "伪造事实";
    expect(() => validateNovelCanon(changed, source, chunks)).toThrow();
  });

  it("requires summary coverage exactly once and rejects invented ids", () => {
    const input = [{ summary: "开端", coveredChunkIds: ["a"] }, { summary: "结局", coveredChunkIds: ["b"] }];
    expect(parseNovelSummary(JSON.stringify({ summary: "开端到结局", coveredChunkIds: ["a", "b"] }), input).coveredChunkIds).toEqual(["a", "b"]);
    for (const coveredChunkIds of [["a"], ["a", "a"], ["a", "invented"]]) expect(() => parseNovelSummary(JSON.stringify({ summary: "声称完整", coveredChunkIds }), input)).toThrow();
  });

  it("merges only an explicitly reviewed identity while retaining all evidence, temporal descriptions and original ids", async () => {
    const { source, chunks } = await fixture(), canon = canonFixture(source, chunks);
    const evidence = (quote: string) => {
      const start = Array.from(source.normalizedText.slice(0, source.normalizedText.indexOf(quote))).length;
      return { start, end: start + Array.from(quote).length, quote };
    };
    canon.entities[0] = { ...canon.entities[0], aliases: ["宁宁"], description: "第一章，周宁刚捡到钥匙，尚未交还。", evidence: [evidence("周宁捡到钥匙。")] };
    canon.entities[1] = { ...canon.entities[1], aliases: ["宁宁", "周工"], description: "第二章，周宁已经交还钥匙。", evidence: [evidence("周宁交还钥匙。"), ...canon.entities[0].evidence] };
    canon.questions.push("信件是谁留下的？");
    const originalIds = canon.entities.map(entity => entity.id), reason = "两章由同一个姓名和连续的钥匙交还动作连接，已核对是同一个人。";
    const merged = mergeNovelCanonEntities(canon, originalIds, reason);
    expect(merged.entities).toHaveLength(1);
    expect(merged.entities[0].id).toBe(originalIds[0]);
    expect(merged.entities[0].mergedFromIds).toEqual(originalIds);
    expect(merged.entities[0].aliases).toEqual(["宁宁", "周工"]);
    expect(merged.entities[0].evidence).toEqual([evidence("周宁捡到钥匙。"), evidence("周宁交还钥匙。")]);
    expect(merged.entities[0].description).toContain("第一章，周宁刚捡到钥匙，尚未交还。");
    expect(merged.entities[0].description).toContain("第二章，周宁已经交还钥匙。");
    expect(merged.questions).toEqual(["信件是谁留下的？"]);
    expect(merged.resolutions).toEqual([expect.objectContaining({ resolution: reason })]);
    expect(() => validateNovelCanon(merged, source, chunks)).not.toThrow();
    expect(canon.entities).toHaveLength(2);
  });

  it("rejects cross-kind or different-name merges, missing identities and missing review reasons", async () => {
    const { source, chunks } = await fixture(), canon = canonFixture(source, chunks), ids = canon.entities.map(entity => entity.id);
    for (const reason of ["", " ", "是"]) expect(() => mergeNovelCanonEntities(canon, ids, reason)).toThrow();
    const crossKind = structuredClone(canon); crossKind.entities[1].kind = "prop";
    expect(() => mergeNovelCanonEntities(crossKind, ids, "已经核对身份")).toThrow();
    const differentName = structuredClone(canon); differentName.entities[1].name = "另一位周先生";
    expect(() => mergeNovelCanonEntities(differentName, ids, "名字看起来相近")).toThrow();
    expect(() => mergeNovelCanonEntities(canon, [ids[0], "invented-person"], "已经核对身份")).toThrow();
    expect(canon.entities).toHaveLength(2);
  });
});

describe("all target episodes and their source versions are required", () => {
  it("rejects too few episodes, wrong settings, invented references and unexplained omissions", async () => {
    const { source, chunks } = await fixture(), canon = canonFixture(source, chunks), settings = { ...DEFAULT_NOVEL_SETTINGS, episodeCount: 3 };
    const outline = await outlineFixture(source, chunks, canon, settings);
    await expect(parseNovelOutline(JSON.stringify(outline), source, canon, settings)).resolves.toMatchObject({ episodes: expect.any(Array) });
    for (const invalid of [
      { ...outline, episodes: outline.episodes.slice(0, 2) },
      { ...outline, settingsHash: "f".repeat(64) },
      { ...outline, episodes: outline.episodes.map((episode, index) => index ? episode : { ...episode, entityIds: ["invented-person"] }) },
      { ...outline, episodes: outline.episodes.map(episode => ({ ...episode, sourceChunkIds: [chunks[0].id] })) },
      { ...outline, omissions: [{ chunkId: chunks[0].id, reason: "声称删除但仍用于第一集" }] },
    ]) await expect(parseNovelOutline(JSON.stringify(invalid), source, canon, settings)).rejects.toThrow();
  });

  it("requires actual body and exact current outline, source, episode number and title", async () => {
    const { source, chunks } = await fixture(), canon = canonFixture(source, chunks), settings = { ...DEFAULT_NOVEL_SETTINGS, episodeCount: 2 };
    const outline = await outlineFixture(source, chunks, canon, settings);
    const episode = { number: 1, title: outline.episodes[0].title, body: "场景一，夜，仓库。周宁拿起钥匙。周宁说，我会找到失主。".repeat(6), sourceHash: source.normalizedHash, outlineHash: await preparationHash(JSON.stringify(outline)) };
    await expect(parseNovelEpisode(JSON.stringify(episode), source, outline, 1)).resolves.toMatchObject({ body: episode.body });
    for (const invalid of [{ ...episode, body: "" }, { ...episode, body: "。".repeat(200) }, { ...episode, number: 2 }, { ...episode, title: "不存在的一集" }, { ...episode, sourceHash: "a".repeat(64) }, { ...episode, outlineHash: "b".repeat(64) }]) await expect(parseNovelEpisode(JSON.stringify(invalid), source, outline, 1)).rejects.toThrow();
    const updatedOutline = { ...outline, decisions: ["新的改编决定"] };
    await expect(parseNovelEpisode(JSON.stringify(episode), source, updatedOutline, 1)).rejects.toThrow();
  });
});
