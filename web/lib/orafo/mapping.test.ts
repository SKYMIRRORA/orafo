import { describe, expect, it } from "vitest";
import { boardId, ids, posterElement, posterIds, snapshotFixture, withPoster } from "./fixtures";
import { planCommands } from "./diff";
import { posterElement as readPosterElement, snapshotCandidates, snapshotToProject } from "./mapping";

const url = (assetId: string) => `/api/v1/assets/${assetId}/file`;

describe("snapshotToProject", () => {
  const { project, index } = snapshotToProject(snapshotFixture());

  it("preserves placed library and anchor entities when the ordinary canvas is saved", () => {
    const snapshot = snapshotFixture();
    const kinds = ["prop", "audio", "video", "image", "reference", "note"];
    for (const [n, type] of kinds.entries()) {
      const id = `c6000000-0000-4000-8000-${String(n + 1).padStart(12, "0")}`;
      snapshot.entities.push({ id, type, title: `资料 ${type}`, content: "独立素材", properties: { tags: ["orafo:anchor"] }, revision: 1 });
      snapshot.boardItems.push({ id: `b6000000-0000-4000-8000-${String(n + 1).padStart(12, "0")}`, entityId: id, x: 100, y: 200, revision: 1 });
    }
    const mapped = snapshotToProject(snapshot);
    for (const entity of snapshot.entities.filter(item => Array.isArray(item.properties?.tags) && item.properties.tags.includes("orafo:anchor"))) {
      expect(mapped.index.entities[entity.id]).toMatchObject({ type: entity.type, revision: 1 });
      expect(mapped.index.entities[entity.id].boardItemId).toBeDefined();
    }
    const commands = planCommands(mapped.project, { ...mapped.project, title: "仅更名" }, mapped.index);
    expect(commands.some(command => command.type === "entity.delete" || command.type === "board.item.delete")).toBe(false);
  });

  it("maps project and brief fields", () => {
    expect(project).toMatchObject({ id: ids.project, title: "雾岛来信", kind: "agent", style: "手绘动画", ratio: "9:16", prompt: "老人每天收到未来的信", favorite: true });
    expect(project.updatedAt).toBe(Date.parse("2026-10-13T09:00:00Z"));
  });

  it("maps cards with text, positions and kinds", () => {
    expect(project.script).toMatchObject({ id: ids.story, title: "故事", prompt: "一封来自未来的信", position: { x: 0, y: 0 } });
    expect(project.characters.map((c) => [c.id, c.title, c.prompt])).toEqual([
      [ids.char1, "老人", "白发，穿灰色毛衣"],
      [ids.char2, "邮差", ""],
    ]);
    expect(project.scenes.map((c) => c.id)).toEqual([ids.scene]);
    expect(project.characters[0].position).toEqual({ x: 10, y: 20 });
  });

  it("orders shots by shot number and maps their properties", () => {
    expect(project.shots.map((s) => s.id)).toEqual([ids.shot2, ids.shot1, ids.shot3]);
    const shot = project.shots[1];
    expect(shot).toMatchObject({ duration: 6, movement: "推镜", characters: [ids.char1], scenes: [] });
    expect(project.shots[0]).toMatchObject({ duration: 4, movement: "固定镜头" });
  });

  it("shows only the adopted take as the card image and uses it as cover", () => {
    expect(project.shots[1].image).toBe(`/api/v1/assets/${ids.asset}/file`);
    expect(project.shots[0].image).toBe("");
    expect(project.cover).toBe(`/api/v1/assets/${ids.asset}/file`);
  });

  it("marks each card with its adopted image take", () => {
    expect(project.shots[1]).toMatchObject({ takeId: ids.take, image: url(ids.asset) });
    expect(project.shots[0]).toMatchObject({ takeId: "", image: "" });
    expect([project.script, ...project.characters, ...project.scenes].map((c) => c.takeId)).toEqual(["", "", "", ""]);
    const base = snapshotFixture();
    base.assets = base.assets.map((a) => (a.id === ids.asset ? { ...a, mimeType: "video/mp4" } : a));
    expect(snapshotToProject(base).project.shots[1]).toMatchObject({ takeId: ids.take, image: "", video: url(ids.asset) });
  });

  it("indexes every take with its revision, card and adoption", () => {
    expect(index.takes).toEqual({
      [ids.take]: { revision: 2, entityId: ids.shot1, selected: true },
      [ids.takeOld]: { revision: 1, entityId: ids.shot2, selected: false },
      [ids.takeNew]: { revision: 1, entityId: ids.shot1, selected: false },
      [ids.takeUpload]: { revision: 1, entityId: ids.shot1, selected: false },
      [ids.takeRef]: { revision: 2, entityId: ids.reference, selected: true },
    });
    expect(Object.keys(snapshotToProject({ ...snapshotFixture(), assets: [] }).index.takes)).toHaveLength(5);
  });

  it("lists project reference images and keeps them off the cards", () => {
    expect(project.references).toEqual([{ entityId: ids.reference, takeId: ids.takeRef, assetId: ids.assetRef, url: url(ids.assetRef) }]);
    const all = [project.script, ...project.characters, ...project.scenes, ...project.shots].map((c) => c.id);
    expect(all).not.toContain(ids.reference);
    expect(index.hidden[ids.reference]).toBeUndefined();
  });

  it("orders references oldest first and skips removed, untagged or unadopted ones", () => {
    const base = snapshotFixture();
    const add = (id: string, createdAt: string, options: { placed?: boolean; selected?: boolean; tags?: string[] } = {}) => {
      base.entities.push({ id, type: "reference", title: "参考图", content: "", properties: { tags: options.tags ?? ["orafo:reference"] }, revision: 1, createdAt });
      if (options.placed !== false) base.boardItems.push({ id: boardId(id), entityId: id, x: -100000, y: -100000, revision: 1 });
      base.takes.push({ id: `take-${id}`, entityId: id, assetId: ids.assetRef, selected: options.selected ?? true, revision: 1, createdAt });
    };
    add("ref-older", "2026-10-13T08:00:00Z");
    add("ref-removed", "2026-10-13T07:00:00Z", { placed: false });
    add("ref-untagged", "2026-10-13T07:10:00Z", { tags: [] });
    add("ref-unadopted", "2026-10-13T07:20:00Z", { selected: false });
    const mapped = snapshotToProject(base);
    expect(mapped.project.references?.map((r) => r.entityId)).toEqual(["ref-older", ids.reference]);
    expect(mapped.index.hidden["ref-removed"]).toBeUndefined();
    const undated = { ...base, entities: base.entities.map(({ createdAt, ...entity }) => entity) };
    expect(snapshotToProject(undated).project.references?.map((r) => r.entityId)).toEqual([ids.reference, "ref-older"]);
  });

  it("keeps workbook notes off the canvas and unplaced entities out", () => {
    expect(project.workbook?.design).toBe("封面要留白");
    const all = [project.script, ...project.characters, ...project.scenes, ...project.shots].map((c) => c.id);
    expect(all).not.toContain(ids.note);
    expect(all).not.toContain(ids.hidden);
  });

  it("indexes revisions, board items, relations and usage", () => {
    expect(index).toMatchObject({ projectId: ids.project, branchId: ids.branch, projectRevision: 9, briefId: ids.brief, briefRevision: 3 });
    expect(index.entities[ids.shot1]).toMatchObject({ revision: 4, type: "shot", boardItemId: boardId(ids.shot1), boardItemRevision: 1, inUse: true });
    expect(index.entities[ids.shot3].inUse).toBe(true);
    expect(index.entities[ids.char2].inUse).toBe(false);
    expect(index.relations[`${ids.char1}>${ids.shot1}`]).toEqual({ id: ids.rel, revision: 1 });
    expect(index.workbook.design).toEqual({ id: ids.note, revision: 1 });
  });

  it("reads the project typeface from its workbook note", () => {
    const snapshot = snapshotFixture();
    const noteId = "44444444-4444-4444-8444-444444444450";
    snapshot.entities.push({ id: noteId, type: "note", title: "制作说明", content: "serif", properties: { tags: ["orafo:workbook:typeface"] }, revision: 3 });
    const mapped = snapshotToProject(snapshot);
    expect(mapped.project.workbook?.typeface).toBe("serif");
    expect(mapped.index.workbook.typeface).toEqual({ id: noteId, revision: 3 });
    expect([mapped.project.script, ...mapped.project.characters, ...mapped.project.scenes, ...mapped.project.shots].map((card) => card.id)).not.toContain(noteId);
  });

  it("counts speech, script, constraint and comment records as usage", () => {
    const base = snapshotFixture();
    base.speechDocuments = [{ id: "s", entityId: ids.char2 }];
    base.scripts = [{ id: "d", entityId: ids.scene }];
    const { index: used } = snapshotToProject(base);
    expect(used.entities[ids.char2].inUse).toBe(true);
    expect(used.entities[ids.scene].inUse).toBe(true);
    expect(used.entities[ids.story].inUse).toBe(false);
  });

  it("indexes unplaced entities so a restored card can be put back", () => {
    expect(index.hidden[ids.hidden]).toMatchObject({ revision: 2, type: "image" });
    expect(index.hidden[ids.note]).toBeUndefined();
  });

  it("keeps every ratio the backend accepts and falls back for free-form", () => {
    const base = snapshotFixture();
    const ratio = (aspectRatio: string) => snapshotToProject({ ...base, brief: { ...base.brief, aspectRatio } }).project.ratio;
    expect(ratio("3:4")).toBe("3:4");
    expect(ratio("2.35:1")).toBe("2.35:1");
    expect(ratio("4:5")).toBe("4:5");
    expect(ratio("free")).toBe("16:9");
  });

  it("maps project kinds and mode tags", () => {
    const base = snapshotFixture();
    const kind = (k: string, tags: string[] = []) => snapshotToProject({ ...base, project: { ...base.project, kind: k, tags } }).project.kind;
    expect(kind("narrative")).toBe("agent");
    expect(kind("narrative", ["orafo:mode:video"])).toBe("video");
    expect(kind("visual")).toBe("image");
    expect(kind("audio")).toBe("audio");
    expect(kind("blank")).toBe("image");
    expect(kind("blank", ["orafo:mode:audio"])).toBe("audio");
  });

  it("adds placeholder story and shot cards when the project has none", () => {
    const base = snapshotFixture();
    const bare = snapshotToProject({ ...base, entities: [], boardItems: [], relations: [], takes: [], clips: [] });
    expect(bare.project.script.prompt).toBe("老人每天收到未来的信");
    expect(bare.project.shots).toHaveLength(1);
    expect(bare.index.virtual.script).toBe(bare.project.script.id);
    expect(bare.index.virtual.shot).toBe(bare.project.shots[0].id);
    expect(bare.index.entities[bare.project.script.id]).toBeUndefined();
    const again = snapshotToProject({ ...base, entities: [], boardItems: [], relations: [], takes: [], clips: [] });
    expect([again.project.script.id, again.project.shots[0].id]).toEqual([bare.project.script.id, bare.project.shots[0].id]);
    expect(bare.project.script.id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/);
    expect(bare.project.script.id).not.toBe(bare.project.shots[0].id);
  });

  it("maps a design entity to a poster card with layout and the adopted picture", () => {
    const { project, index } = snapshotToProject(withPoster());
    expect(project.shots.map((shot) => shot.id)).toEqual([ids.shot2, ids.shot1, ids.shot3, posterIds.id]);
    expect(project.shots[3]).toMatchObject({
      kind: "poster",
      title: "主图",
      prompt: "雨夜橱窗里的信",
      image: url(posterIds.asset),
      takeId: posterIds.take,
      position: { x: 120, y: 240 },
    });
    expect(project.shots[3].layout).toEqual({ width: 1080, height: 1080, background: "#141414", elements: [{ ...posterElement, textAlign: "center" }] });
    expect(project.shots[3].layout?.elements[0]).not.toHaveProperty("url");
    expect(project.shots[3].layout?.elements[0]).not.toHaveProperty("brandRef");
    expect(readPosterElement({ ...posterElement, textAlign: "justify" })).not.toHaveProperty("textAlign");
    expect(readPosterElement({ ...posterElement })).not.toHaveProperty("textAlign");
    expect(readPosterElement({ ...posterElement, type: "rect", textAlign: "left" })).not.toHaveProperty("textAlign");
    expect(readPosterElement({ ...posterElement, type: "image", assetId: posterIds.asset, url: url(posterIds.asset), textAlign: "right" })).not.toHaveProperty("textAlign");
    expect(index.entities[posterIds.id]).toMatchObject({ revision: 5, type: "design", boardItemId: boardId(posterIds.id) });

    const only = withPoster(snapshotFixture());
    only.entities = only.entities.filter((entity) => entity.id === posterIds.id);
    only.boardItems = only.boardItems.filter((item) => item.entityId === posterIds.id);
    only.relations = [];
    only.clips = [];
    const posterOnly = snapshotToProject(only);
    expect(posterOnly.project.shots.map((shot) => shot.kind)).toEqual(["poster"]);
    expect(posterOnly.index.virtual.shot).toBeUndefined();
  });

  it("keeps the other ratio's text after one ratio is edited and the properties round-trip", () => {
    const tall = {
      width: 1080,
      height: 1920,
      background: "#141414",
      elements: [{ ...posterElement, text: "竖版", textAlign: "center" as const }],
    };
    const { project: prev, index } = snapshotToProject(withPoster());
    const next = structuredClone(prev);
    const card = next.shots.find((shot) => shot.id === posterIds.id)!;
    card.layouts = { "9:16": tall };
    const saved = planCommands(prev, next, index);
    expect(saved).toHaveLength(1);
    const properties = saved[0].payload.properties as Record<string, unknown>;
    expect(properties).not.toHaveProperty("durationSeconds");
    expect(properties).not.toHaveProperty("movement");
    expect(saved[0].payload).not.toHaveProperty("type");

    const snap = withPoster();
    snap.entities.find((item) => item.id === posterIds.id)!.properties = properties;
    const restored = snapshotToProject(snap);
    const restoredCard = restored.project.shots.find((shot) => shot.id === posterIds.id)!;
    expect(restoredCard.layout?.elements[0].text).toBe("来信");
    expect(restoredCard.layouts?.["9:16"].elements[0].text).toBe("竖版");

    const edited = structuredClone(restored.project);
    edited.shots.find((shot) => shot.id === posterIds.id)!.layout!.elements[0].text = "方版";
    const again = planCommands(restored.project, edited, restored.index);
    const snap2 = withPoster();
    snap2.entities.find((item) => item.id === posterIds.id)!.properties = again[0].payload.properties as Record<string, unknown>;
    const finalCard = snapshotToProject(snap2).project.shots.find((shot) => shot.id === posterIds.id)!;
    expect(finalCard.layout?.elements[0].text).toBe("方版");
    expect(finalCard.layouts?.["9:16"].elements[0].text).toBe("竖版");
  });
});

describe("snapshotCandidates", () => {
  it("preserves every candidate and adoption while marking only a newer matching object revision", () => {
    const snapshot = snapshotFixture();
    const entity = snapshot.entities.find((row) => row.id === ids.shot1)!;
    const take = snapshot.takes.find((row) => row.id === ids.take)!;
    const targetSnapshot = { schemaVersion: 1, entityId: ids.shot1, revision: 3 };
    take.provenance = { ...take.provenance, targetSnapshot, targetUpdated: false };
    entity.revision = 4;
    const before = JSON.stringify(snapshot);
    const candidates = snapshotCandidates(snapshot)[ids.shot1];
    expect(candidates).toHaveLength(3);
    expect(candidates.find((row) => row.takeId === ids.take)).toMatchObject({ targetSnapshot, targetUpdated: true, selected: true });
    expect(JSON.stringify(snapshot)).toBe(before);
    for (const revision of [2, 3]) {
      entity.revision = revision;
      expect(snapshotCandidates(snapshot)[ids.shot1].find((row) => row.takeId === ids.take)?.targetUpdated).toBeUndefined();
    }
    for (const invalid of [{ ...targetSnapshot, entityId: ids.shot2 }, { ...targetSnapshot, schemaVersion: 2 }, { ...targetSnapshot, revision: "3" }, undefined]) {
      take.provenance = { ...take.provenance, targetSnapshot: invalid, targetUpdated: true };
      const candidate = snapshotCandidates(snapshot)[ids.shot1].find((row) => row.takeId === ids.take)!;
      expect(candidate.targetSnapshot).toBeUndefined();
      expect(candidate.targetUpdated).toBeUndefined();
    }
  });

  it("lists image takes per card, newest first, with their origin and recorded request", () => {
    const candidates = snapshotCandidates(snapshotFixture());
    expect(candidates[ids.shot1]).toEqual([
      { takeId: ids.takeNew, entityId: ids.shot1, assetId: ids.assetNew, url: url(ids.assetNew), mimeType: "image/png", createdAt: Date.parse("2026-10-13T08:50:00Z"), selected: false, origin: "generated", runId: ids.runNew, prompt: "手绘动画风格。老人拆信，窗外下雨", size: "864x1536", referenceAssetIds: [ids.assetRef] },
      { takeId: ids.takeUpload, entityId: ids.shot1, assetId: ids.assetUpload, url: url(ids.assetUpload), mimeType: "image/jpeg", createdAt: Date.parse("2026-10-13T08:40:00Z"), selected: false },
      { takeId: ids.take, entityId: ids.shot1, assetId: ids.asset, url: url(ids.asset), mimeType: "image/png", createdAt: Date.parse("2026-10-13T08:30:00Z"), selected: true, origin: "generated", runId: ids.run, prompt: "手绘动画风格。老人拆信", size: "864x1536" },
    ]);
    expect(candidates[ids.shot2].map((c) => [c.takeId, c.origin])).toEqual([[ids.takeOld, undefined]]);
    expect(candidates[ids.char1]).toBeUndefined();
  });

  it("requires a recorded identity to label a historical image source", () => {
    const snapshot = snapshotFixture();
    const legacy = snapshot.takes.find((take) => take.id === ids.takeUpload)!;
    for (const provenance of [null, {}, { runId: " " }, { runId: 123, uploadSessionId: [] }, { uploadSessionId: "\t" }]) {
      legacy.provenance = provenance;
      const candidate = snapshotCandidates(snapshot)[ids.shot1].find((take) => take.takeId === ids.takeUpload)!;
      expect(candidate.origin).toBeUndefined();
      expect(candidate.runId).toBeUndefined();
    }
    legacy.provenance = { runId: "", uploadSessionId: "upload-recorded" };
    expect(snapshotCandidates(snapshot)[ids.shot1].find((take) => take.takeId === ids.takeUpload)).toMatchObject({ origin: "upload" });
    legacy.provenance = { runId: "run-recorded" };
    expect(snapshotCandidates(snapshot)[ids.shot1].find((take) => take.takeId === ids.takeUpload)).toMatchObject({ origin: "generated", runId: "run-recorded" });
  });

  it("skips audio takes from visual adoption and dates unreadable times at zero", () => {
    const base = snapshotFixture();
    base.assets = base.assets.map((a) => (a.id === ids.assetUpload ? { ...a, mimeType: "audio/mpeg" } : a));
    base.takes = base.takes.map((t) => (t.id === ids.take ? { ...t, createdAt: "不是时间" } : t));
    const list = snapshotCandidates(base)[ids.shot1];
    expect(list.map((c) => c.takeId)).toEqual([ids.takeNew, ids.take]);
    expect(list[1].createdAt).toBe(0);
  });

  it("preserves playable video candidates and actual length without pretending they are images or image references", () => {
    const base = snapshotFixture();
    base.assets = base.assets.map(a => a.id === ids.assetNew ? { ...a, mimeType: "video/mp4", durationMs: 6400 } : a.id === ids.assetRef ? { ...a, mimeType: "video/mp4" } : a);
    const candidates = snapshotCandidates(base)[ids.shot1];
    expect(candidates[0]).toMatchObject({ takeId: ids.takeNew, mimeType: "video/mp4", durationMs: 6400, selected: false });
    expect(snapshotToProject(base).project.shots[1]).toMatchObject({ image: url(ids.asset), takeId: ids.take });
    expect(snapshotToProject(base).project.references).toEqual([]);
    base.takes = base.takes.map(t => t.entityId === ids.shot1 ? { ...t, selected: t.id === ids.takeNew } : t);
    const adopted = snapshotToProject(base);
    expect(adopted.project.shots[1]).toMatchObject({ image: "", video: url(ids.assetNew), takeId: ids.takeNew });
    expect(planCommands(adopted.project, structuredClone(adopted.project), adopted.index)).toEqual([]);
    base.takes.find(t => t.id === ids.takeNew)!.status = "rejected";
    expect(snapshotCandidates(base)[ids.shot1].some(c => c.takeId === ids.takeNew)).toBe(false);
  });

  it("leaves rejected takes out", () => {
    const base = snapshotFixture();
    base.takes = base.takes.map((t) => (t.id === ids.takeUpload ? { ...t, status: "rejected" } : t.id === ids.take ? { ...t, status: "accepted" } : t));
    expect(snapshotCandidates(base)[ids.shot1].map((c) => c.takeId)).toEqual([ids.takeNew, ids.take]);
  });
});

describe("poster text drafts", () => {
  const draftId = "44444444-4444-4444-8444-44444444444d";
  const draftTitle = "draft-op.md";

  function draftOnly() {
    const base = snapshotFixture();
    base.entities = [{ id: draftId, type: "text", title: draftTitle, content: "", properties: {}, revision: 1 }];
    base.boardItems = [{ id: boardId(draftId), entityId: draftId, x: 40, y: 40, revision: 1 }];
    base.relations = [];
    base.takes = [];
    base.assets = [];
    base.clips = [];
    return base;
  }

  it("leaves the virtual story when the only placed text is a poster draft", () => {
    const { project, index } = snapshotToProject(draftOnly());
    expect(project.script.title).toBe("故事");
    expect(project.script.id).not.toBe(draftId);
    expect(project.script.title).not.toBe(draftTitle);
    expect(index.virtual.script).toBe(project.script.id);
  });

  it("still uses another untagged text title, a tagged story, and a script", () => {
    const note = "44444444-4444-4444-8444-44444444444e";
    const withNote = draftOnly();
    withNote.entities.push({ id: note, type: "text", title: "笔记", content: "正文", properties: {}, revision: 1 });
    withNote.boardItems.push({ id: boardId(note), entityId: note, x: 80, y: 80, revision: 1 });
    expect(snapshotToProject(withNote).project.script).toMatchObject({ id: note, title: "笔记", prompt: "正文" });

    const tagged = draftOnly();
    tagged.entities.push({ id: ids.story, type: "text", title: "故事", content: "原故事", properties: { tags: ["orafo:story"] }, revision: 1 });
    tagged.boardItems.push({ id: boardId(ids.story), entityId: ids.story, x: 0, y: 0, revision: 1 });
    expect(snapshotToProject(tagged).project.script).toMatchObject({ id: ids.story, title: "故事", prompt: "原故事" });

    const scriptId = "44444444-4444-4444-8444-44444444444f";
    const scripted = draftOnly();
    scripted.entities.push({ id: scriptId, type: "script", title: "剧本", content: "剧本正文", properties: {}, revision: 1 });
    scripted.boardItems.push({ id: boardId(scriptId), entityId: scriptId, x: 0, y: 0, revision: 1 });
    expect(snapshotToProject(scripted).project.script).toMatchObject({ id: scriptId, title: "剧本", prompt: "剧本正文" });
  });
});
