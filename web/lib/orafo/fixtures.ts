import type { Snapshot } from "./types";

export const ids = {
  project: "11111111-1111-4111-8111-111111111111",
  branch: "22222222-2222-4222-8222-222222222222",
  brief: "33333333-3333-4333-8333-333333333333",
  story: "44444444-4444-4444-8444-444444444441",
  char1: "44444444-4444-4444-8444-444444444442",
  char2: "44444444-4444-4444-8444-444444444443",
  scene: "44444444-4444-4444-8444-444444444444",
  shot1: "44444444-4444-4444-8444-444444444445",
  shot2: "44444444-4444-4444-8444-444444444446",
  shot3: "44444444-4444-4444-8444-444444444447",
  note: "44444444-4444-4444-8444-444444444448",
  hidden: "44444444-4444-4444-8444-444444444449",
  reference: "44444444-4444-4444-8444-44444444444a",
  rel: "55555555-5555-4555-8555-555555555551",
  take: "66666666-6666-4666-8666-666666666661",
  takeOld: "66666666-6666-4666-8666-666666666662",
  takeNew: "66666666-6666-4666-8666-666666666663",
  takeUpload: "66666666-6666-4666-8666-666666666664",
  takeRef: "66666666-6666-4666-8666-666666666665",
  asset: "77777777-7777-4777-8777-777777777771",
  assetOld: "77777777-7777-4777-8777-777777777772",
  assetNew: "77777777-7777-4777-8777-777777777773",
  assetUpload: "77777777-7777-4777-8777-777777777774",
  assetRef: "77777777-7777-4777-8777-777777777775",
  clip: "88888888-8888-4888-8888-888888888881",
  run: "cccccccc-cccc-4ccc-8ccc-ccccccccccc1",
  runNew: "cccccccc-cccc-4ccc-8ccc-ccccccccccc2",
};

export const boardId = (entityId: string) => `9${entityId.slice(1)}`;

export const posterIds = {
  id: "44444444-4444-4444-8444-44444444444b",
  take: "66666666-6666-4666-8666-666666666666",
  asset: "77777777-7777-4777-8777-777777777776",
  layer: "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
};

export const posterElement = {
  id: posterIds.layer,
  type: "text",
  x: 80,
  y: 160,
  width: 920,
  height: 200,
  opacity: 1,
  rotation: 0,
  text: "来信",
  fontSize: 72,
  fontFamily: "sans-serif",
  fontWeight: 600,
  letterSpacing: 0,
  lineHeight: 1.2,
  color: "#f5f5f5",
};

export function withPoster(base: Snapshot = snapshotFixture()): Snapshot {
  base.entities.push({
    id: posterIds.id,
    type: "design",
    title: "主图",
    content: "雨夜橱窗里的信",
    properties: { width: 1080, height: 1080, background: "#141414", elements: [{ ...posterElement, textAlign: "center", url: "/api/v1/assets/x/file", brandRef: "logo" }] },
    revision: 5,
  });
  base.boardItems.push({ id: boardId(posterIds.id), entityId: posterIds.id, x: 120, y: 240, revision: 1 });
  base.takes.push({
    id: posterIds.take,
    entityId: posterIds.id,
    assetId: posterIds.asset,
    selected: true,
    provenance: { runId: ids.run, prompt: "不应成为卡片画面描述", size: "1024x1024" },
    revision: 2,
    createdAt: "2026-10-13T08:35:00Z",
  });
  base.assets.push({ id: posterIds.asset, mimeType: "image/png" });
  return base;
}

export function snapshotFixture(): Snapshot {
  const entity = (id: string, type: string, title: string, content: unknown, properties: Record<string, unknown> = {}, revision = 2) => ({ id, type, title, content, properties, revision });
  const placed = [ids.story, ids.char1, ids.char2, ids.scene, ids.shot1, ids.shot2, ids.shot3];
  return {
    project: { id: ids.project, branchId: ids.branch, boardId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", timelineId: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", name: "雾岛来信", kind: "narrative", description: "原始一句话", status: "active", tags: ["orafo:favorite", "客户A"], revision: 9, createdAt: "2026-10-13T08:00:00Z", updatedAt: "2026-10-13T09:00:00Z" },
    brief: { id: ids.brief, revision: 3, goal: "老人每天收到未来的信", style: "手绘动画", aspectRatio: "9:16", durationSeconds: 0 },
    entities: [
      entity(ids.story, "text", "故事", "一封来自未来的信", { tags: ["orafo:story"] }),
      entity(ids.char1, "character", "老人", { text: "白发，穿灰色毛衣" }),
      entity(ids.char2, "character", "邮差", ""),
      entity(ids.scene, "location", "海边小屋", "黄昏"),
      entity(ids.shot1, "shot", "02 · 收信", "老人拆信", { shotNumber: 2, durationSeconds: 6, movement: "推镜" }, 4),
      entity(ids.shot2, "shot", "01 · 开场", "海浪", { shotNumber: 1, durationSeconds: 4 }),
      entity(ids.shot3, "shot", "03 · 回信", "", { shotNumber: 3 }),
      entity(ids.note, "note", "制作说明", "封面要留白", { tags: ["orafo:workbook:design"] }, 1),
      entity(ids.hidden, "image", "未摆放的图", ""),
      { ...entity(ids.reference, "reference", "参考图", "", { tags: ["orafo:reference"] }, 1), createdAt: "2026-10-13T08:10:00Z" },
    ],
    boardItems: [...placed.map((entityId, i) => ({ id: boardId(entityId), entityId, x: 10 * i, y: 20 * i, revision: 1 })), { id: boardId(ids.reference), entityId: ids.reference, x: -100000, y: -100000, revision: 1 }],
    relations: [{ id: ids.rel, sourceId: ids.char1, targetId: ids.shot1, type: "character_in_shot", revision: 1 }],
    takes: [
      { id: ids.take, entityId: ids.shot1, assetId: ids.asset, selected: true, provenance: { runId: ids.run, branchId: ids.branch, prompt: "手绘动画风格。老人拆信", size: "864x1536" }, revision: 2, createdAt: "2026-10-13T08:30:00Z" },
      { id: ids.takeOld, entityId: ids.shot2, assetId: ids.assetOld, selected: false, revision: 1, createdAt: "2026-10-13T08:20:00Z" },
      { id: ids.takeNew, entityId: ids.shot1, assetId: ids.assetNew, selected: false, provenance: { runId: ids.runNew, branchId: ids.branch, prompt: "手绘动画风格。老人拆信，窗外下雨", size: "864x1536", referenceAssetIds: [ids.assetRef] }, revision: 1, createdAt: "2026-10-13T08:50:00Z" },
      { id: ids.takeUpload, entityId: ids.shot1, assetId: ids.assetUpload, selected: false, provenance: null, revision: 1, createdAt: "2026-10-13T08:40:00Z" },
      { id: ids.takeRef, entityId: ids.reference, assetId: ids.assetRef, selected: true, provenance: null, revision: 2, createdAt: "2026-10-13T08:12:00Z" },
    ],
    assets: [
      { id: ids.asset, mimeType: "image/png" },
      { id: ids.assetOld, mimeType: "image/png" },
      { id: ids.assetNew, mimeType: "image/png" },
      { id: ids.assetUpload, mimeType: "image/jpeg" },
      { id: ids.assetRef, mimeType: "image/png" },
    ],
    clips: [{ id: ids.clip, entityId: ids.shot3, kind: "placeholder", revision: 1 }],
  };
}
