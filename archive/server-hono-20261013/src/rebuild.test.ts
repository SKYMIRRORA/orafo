import assert from "node:assert/strict";
import { test } from "node:test";
import { isProject } from "./studio";
import { mapRebuildSnapshot, shouldImportRebuildProject } from "./rebuild";

const snapshot = {
  project: {
    id: "dff06fc9-41cc-5bb8-bdb7-61ca0d2ae763",
    name: "示例 · 雾岛春日短片",
    kind: "narrative",
    status: "active",
    updatedAt: "2026-09-16T04:00:00.000Z",
  },
  brief: { aspectRatio: "16:9", goal: "界面与创作流程示例", style: "自然摄影，晨雾，真实细节" },
  entities: [
    { id: "script-1", type: "script", title: "镜头文稿", content: "晨光穿过树叶" },
    { id: "shot-2", type: "shot", title: "02 · 海岸", content: "海风", properties: { durationSeconds: 4, shotNumber: 2 } },
    { id: "shot-1", type: "shot", title: "01 · 林间行走", content: "清晨", properties: { durationSeconds: 4, shotNumber: 1 } },
    { id: "char-1", type: "character", title: "行者", content: "背影" },
    { id: "loc-1", type: "location", title: "林间", content: "雾" },
  ],
  assets: [{ id: "8dbc3daa-f5ef-5273-9bbd-4353b185eda7", name: "林间行走.png", mimeType: "image/png", width: 1280, height: 720 }],
  takes: [{ entityId: "shot-1", assetId: "8dbc3daa-f5ef-5273-9bbd-4353b185eda7", selected: true }],
  boardItems: [{ entityId: "shot-1", x: 430, y: 100 }],
};

test("map a rebuild story into the original canvas project", () => {
  const mapped = mapRebuildSnapshot(snapshot);
  assert.ok(mapped);
  assert.equal(isProject(mapped.project), true);
  assert.equal(mapped.project.kind, "agent");
  assert.equal(mapped.project.style, "电影写实");
  assert.equal(mapped.project.ratio, "16:9");
  assert.equal(mapped.project.prompt, "界面与创作流程示例");
  assert.deepEqual(mapped.project.shots.map((shot) => shot.title), ["01 · 林间行走", "02 · 海岸"]);
  assert.equal(mapped.project.shots[0]?.image, "/api/media/8dbc3daa-f5ef-5273-9bbd-4353b185eda7");
  assert.equal(mapped.project.shots[1]?.image, "");
  assert.equal(mapped.project.cover, mapped.project.shots[0]?.image);
  assert.equal(mapped.project.characters[0]?.title, "行者");
  assert.equal(mapped.project.scenes[0]?.title, "林间");
  assert.equal(mapped.project.script.prompt, "晨光穿过树叶");
  assert.equal(mapped.assets[0]?.category, "工作室");
});

test("skip acceptance dumps and archived rebuild projects", () => {
  assert.equal(shouldImportRebuildProject({ name: "[验收] 画布", status: "active" }), false);
  assert.equal(shouldImportRebuildProject({ name: "示例 · 春日焕新", status: "archived" }), false);
  assert.equal(shouldImportRebuildProject({ name: "示例 · 春日焕新", status: "active" }), true);
});

test("map a poster project without shots into one image card", () => {
  const mapped = mapRebuildSnapshot({
    project: { id: "05648f14-b115-577e-9842-274edbf9a9f1", name: "示例 · 春日焕新", kind: "visual", status: "active", updatedAt: "2026-09-20T00:00:00.000Z" },
    brief: { goal: "可编辑产品海报示例" },
    entities: [
      { id: "design-1", type: "design", title: "春日焕新 · 主视觉", content: "" },
      { id: "image-1", type: "image", title: "春日产品原图.png", content: "" },
    ],
    assets: [{ id: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", name: "春日产品原图.png", mimeType: "image/png", width: 1080, height: 1350 }],
    takes: [{ entityId: "image-1", assetId: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", selected: false }],
    boardItems: [],
  });
  assert.ok(mapped);
  assert.equal(mapped.project.kind, "image");
  assert.equal(mapped.project.ratio, "9:16");
  assert.equal(mapped.project.shots.length, 1);
  assert.equal(mapped.project.shots[0]?.title, "春日产品原图.png");
  assert.equal(mapped.project.cover, "/api/media/aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee");
});

test("fold poster copy and extra manuscripts into readable documents", () => {
  const mapped = mapRebuildSnapshot({
    project: { id: "05648f14-b115-577e-9842-274edbf9a9f1", name: "2", kind: "visual", status: "active", updatedAt: "2026-09-20T00:00:00.000Z" },
    brief: { goal: "可编辑产品海报示例" },
    entities: [
      {
        id: "design-1",
        type: "design",
        title: "主视觉",
        properties: { elements: [{ type: "text", text: "SPRING,\nAGAIN" }, { type: "image", text: "" }, { type: "text", text: "让日常，更接近自然。" }] },
      },
      { id: "text-1", type: "text", title: "第一期", content: "早上好" },
      { id: "text-2", type: "text", title: "旁白与文稿", content: "风经过叶子" },
      { id: "audio-1", type: "audio", title: "声音参考", content: "不要变成镜头" },
    ],
    assets: [
      { id: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", name: "微信图片_20261009162954_271_330.jpg", mimeType: "image/png", width: 1080, height: 1920 },
      { id: "bbbbbbbb-bbbb-4ccc-8ddd-eeeeeeeeeeee", name: "generation-43c59cf4-step-0001.png", mimeType: "image/png", width: 100, height: 100 },
    ],
    takes: [{ entityId: "design-1", assetId: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", selected: true }],
    boardItems: [],
  });
  assert.ok(mapped);
  assert.equal(mapped.project.title, "竖幅图片");
  assert.equal(mapped.project.script.title, "第一期");
  assert.match(mapped.project.script.prompt, /早上好/);
  assert.match(mapped.project.script.prompt, /不要变成镜头/);
  assert.match(mapped.project.script.prompt, /SPRING/);
  assert.match(mapped.project.script.prompt, /让日常，更接近自然/);
  assert.equal(mapped.project.scenes[0]?.title, "旁白与文稿");
  assert.equal(mapped.project.scenes[0]?.image, "");
  assert.equal(mapped.project.shots.some((shot) => shot.title === "声音参考"), false);
  assert.deepEqual(mapped.assets.map((asset) => asset.name), ["图片"]);
});
