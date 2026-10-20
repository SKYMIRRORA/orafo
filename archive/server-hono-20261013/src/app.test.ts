import assert from "node:assert/strict";
import { test } from "node:test";
import { createApp } from "./app";
import { ensureSchema, openDatabase } from "./db";
import { saveProject } from "./store";
import { createProject } from "./studio";

async function withApp(run: (request: (path: string, init?: RequestInit) => Promise<Response>) => Promise<void>) {
  const { db, client } = openDatabase("file::memory:");
  await ensureSchema(db);
  const app = createApp(db);
  try {
    await run((path, init) => Promise.resolve(app.request(path, init)));
  } finally {
    client.close();
  }
}

test("health", async () => {
  await withApp(async (request) => {
    const res = await request("/api/health");
    assert.equal(res.status, 200);
    assert.deepEqual(await res.json(), { ok: true, service: "orafo-server" });
  });
});

test("create list update and delete a project", async () => {
  await withApp(async (request) => {
    const created = await request("/api/projects", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        title: "月亮来信",
        prompt: "一个寻找月亮的故事",
        kind: "agent",
        style: "电影写实",
        ratio: "16:9",
      }),
    });
    assert.equal(created.status, 201);
    const { project } = (await created.json()) as { project: { id: string; title: string } };
    assert.equal(project.title, "月亮来信");

    const listed = await request("/api/projects");
    const { projects } = (await listed.json()) as { projects: { id: string }[] };
    assert.equal(projects.some((item) => item.id === project.id), true);

    const renamed = await request(`/api/projects/${project.id}`, {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ title: "潮汐", favorite: true }),
    });
    assert.equal(renamed.status, 200);
    const { project: next } = (await renamed.json()) as { project: { title: string; favorite: boolean } };
    assert.equal(next.title, "潮汐");
    assert.equal(next.favorite, true);

    const copied = await request(`/api/projects/${project.id}/duplicate`, { method: "POST" });
    assert.equal(copied.status, 201);

    const removed = await request(`/api/projects/${project.id}`, { method: "DELETE" });
    assert.equal(removed.status, 204);
    const missing = await request(`/api/projects/${project.id}`);
    assert.equal(missing.status, 404);
  });
});

test("replace a project snapshot", async () => {
  await withApp(async (request) => {
    const draft = createProject({
      title: "空白画布",
      prompt: "",
      kind: "image",
      style: "电影写实",
      ratio: "16:9",
      blank: true,
    });
    const res = await request("/api/projects/snapshot", {
      method: "PUT",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ projects: [draft] }),
    });
    assert.equal(res.status, 200);
    const body = (await res.json()) as { count: number; projects: { id: string }[] };
    assert.equal(body.count, 1);
    assert.equal(body.projects[0]?.id, draft.id);
  });
});

test("sqlite keeps canvas edits and ignores unsaved studio copies", async () => {
  const { db, client } = openDatabase("file::memory:");
  await ensureSchema(db);
  try {
    const local = createProject({ title: "本机草稿", prompt: "只在这边", kind: "agent", style: "电影写实", ratio: "16:9" });
    const edited = createProject({ title: "画布上改过", prompt: "留下", kind: "image", style: "电影写实", ratio: "1:1" });
    edited.updatedAt = Date.now();
    edited.favorite = true;
    const incoming = createProject({ title: "春日焕新", prompt: "海报", kind: "image", style: "电影写实", ratio: "16:9" });
    await saveProject(db, local);
    await saveProject(db, edited);
    const app = createApp(db, {
      catalog: {
        projects: async () => [{ ...edited, title: "工作室原名", prompt: "旧文案" }, incoming],
        assets: async () => [{ id: "pic", name: "春日.png", category: "工作室", image: "/api/media/pic", uploaded: true }],
        file: async (id) => (id === "11111111-1111-4111-8111-111111111111" ? { body: new Response("png").body, contentType: "image/png" } : null),
      },
    });
    const listed = await app.request("/api/projects");
    const { projects } = (await listed.json()) as { projects: { id: string; title: string; prompt: string }[] };
    assert.equal(projects.find((item) => item.id === edited.id)?.title, "画布上改过");
    assert.equal(projects.find((item) => item.id === edited.id)?.prompt, "留下");
    assert.equal(projects.some((item) => item.id === incoming.id), false);

    const assets = await app.request("/api/assets");
    const body = (await assets.json()) as { assets: { id: string }[] };
    assert.equal(body.assets.some((item) => item.id === "pic"), false);

    const media = await app.request("/api/media/11111111-1111-4111-8111-111111111111");
    assert.equal(media.status, 200);
    assert.equal(media.headers.get("content-type"), "image/png");
    assert.equal(await media.text(), "png");
    const missing = await app.request("/api/media/not-an-id");
    assert.equal(missing.status, 404);
  } finally {
    client.close();
  }
});

test("workbook survives normalize", async () => {
  const { normalizeProject, createProject } = await import("./studio");
  const project = createProject({ title: "方法", prompt: "原文", kind: "agent", style: "电影写实", ratio: "16:9" });
  project.workbook = { design: "海报", film: "原文", comic: "第一页", method: "先写再画" };
  const next = normalizeProject(project);
  assert.equal(next.workbook?.method, "先写再画");
  assert.equal(next.workbook?.design, "海报");
});

test("reject invalid snapshots", async () => {
  await withApp(async (request) => {
    const res = await request("/api/projects/snapshot", {
      method: "PUT",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ projects: [{ title: "坏数据" }] }),
    });
    assert.equal(res.status, 400);
  });
});
