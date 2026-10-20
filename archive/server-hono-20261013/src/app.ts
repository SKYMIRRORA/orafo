import { Hono } from "hono";
import { createAiRoutes } from "./ai.ts";
import { cors } from "hono/cors";
import { z } from "zod";
import type { Database } from "./db";
import {
  getProject,
  listAssets,
  listProjects,
  removeAsset,
  removeProject,
  replaceProjects,
  saveAsset,
  saveProject,
} from "./store";
import { readLocalMedia } from "./media.ts";
import type { StudioCatalog } from "./rebuild.ts";
import { createProject, duplicateProject, isProject, normalizeProject } from "./studio";

const createInput = z.object({
  title: z.string().min(1).max(60),
  prompt: z.string().max(4000).optional().default(""),
  kind: z.enum(["agent", "video", "image", "audio"]),
  style: z.string().min(1),
  ratio: z.enum(["16:9", "9:16", "1:1", "2.35:1"]),
  cover: z.string().optional(),
  remake: z.boolean().optional(),
  blank: z.boolean().optional(),
});

const assetInput = z.object({
  name: z.string().min(1).max(180),
  category: z.string().min(1).max(40),
  image: z.string().min(1),
});

function readProject(value: unknown) {
  if (!isProject(value)) return null;
  return normalizeProject(value);
}

export function createApp(db: Database, options: { catalog?: StudioCatalog | null } = {}) {
  const app = new Hono();
  app.use(
    "/api/*",
    cors({
      origin: ["http://localhost:5173", "http://127.0.0.1:5173"],
      allowMethods: ["GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"],
      allowHeaders: ["Content-Type"],
    }),
  );

  app.get("/api/health", (c) => c.json({ ok: true, service: "orafo-server" }));
  app.route('/api/ai', createAiRoutes());

  app.get("/api/projects", async (c) => {
    return c.json({ projects: await mergedProjects(db, options.catalog) });
  });

  app.put("/api/projects/snapshot", async (c) => {
    const body = await c.req.json().catch(() => null);
    const list = body && typeof body === "object" && Array.isArray((body as { projects?: unknown }).projects)
      ? (body as { projects: unknown[] }).projects
      : null;
    if (!list || !list.every(isProject)) {
      return c.json({ error: "项目数据无效" }, 400);
    }
    const projects = await replaceProjects(db, list.map(normalizeProject));
    return c.json({ ok: true, count: projects.length, projects });
  });

  app.get("/api/projects/:id", async (c) => {
    const project = await getProject(db, c.req.param("id"));
    if (!project) return c.json({ error: "项目不存在" }, 404);
    return c.json({ project });
  });

  app.post("/api/projects", async (c) => {
    const body = await c.req.json().catch(() => null);
    const existing = readProject(body);
    if (existing) {
      const saved = await saveProject(db, existing);
      return c.json({ project: saved }, 201);
    }
    const parsed = createInput.safeParse(body);
    if (!parsed.success) return c.json({ error: "项目参数无效" }, 400);
    const project = await saveProject(db, createProject(parsed.data));
    return c.json({ project }, 201);
  });

  app.put("/api/projects/:id", async (c) => {
    const project = readProject(await c.req.json().catch(() => null));
    if (!project || project.id !== c.req.param("id")) {
      return c.json({ error: "项目数据无效" }, 400);
    }
    return c.json({ project: await saveProject(db, project) });
  });

  app.patch("/api/projects/:id", async (c) => {
    const current = await getProject(db, c.req.param("id"));
    if (!current) return c.json({ error: "项目不存在" }, 404);
    const body = await c.req.json().catch(() => null);
    if (!body || typeof body !== "object") return c.json({ error: "项目数据无效" }, 400);
    const patch = body as { title?: unknown; favorite?: unknown };
    const next = {
      ...current,
      title: typeof patch.title === "string" ? patch.title.trim().slice(0, 60) || current.title : current.title,
      favorite: typeof patch.favorite === "boolean" ? patch.favorite : current.favorite,
      updatedAt: Date.now(),
    };
    return c.json({ project: await saveProject(db, next) });
  });

  app.delete("/api/projects/:id", async (c) => {
    const ok = await removeProject(db, c.req.param("id"));
    if (!ok) return c.json({ error: "项目不存在" }, 404);
    return c.body(null, 204);
  });

  app.post("/api/projects/:id/duplicate", async (c) => {
    const current = await getProject(db, c.req.param("id"));
    if (!current) return c.json({ error: "项目不存在" }, 404);
    const copy = await saveProject(db, duplicateProject(current));
    return c.json({ project: copy }, 201);
  });

  app.get("/api/media/:id", async (c) => {
    const local = readLocalMedia(c.req.param("id"));
    if (local) return new Response(new Uint8Array(local.bytes), { headers: { "content-type": local.contentType, "cache-control": "private, max-age=86400" } });
    if (!options.catalog) return c.json({ error: "素材不存在" }, 404);
    const file = await options.catalog.file(c.req.param("id")).catch(() => null);
    if (!file?.body) return c.json({ error: "素材不存在" }, 404);
    return new Response(file.body, { headers: { "content-type": file.contentType, "cache-control": "private, max-age=300" } });
  });

  app.get("/api/assets", async (c) => {
    return c.json({ assets: await mergedAssets(db, options.catalog) });
  });

  app.post("/api/assets", async (c) => {
    const parsed = assetInput.safeParse(await c.req.json().catch(() => null));
    if (!parsed.success) return c.json({ error: "素材参数无效" }, 400);
    const asset = await saveAsset(db, {
      id: crypto.randomUUID(),
      name: parsed.data.name,
      category: parsed.data.category,
      image: parsed.data.image,
      uploaded: true,
    });
    return c.json({ asset }, 201);
  });

  app.delete("/api/assets/:id", async (c) => {
    const ok = await removeAsset(db, c.req.param("id"));
    if (!ok) return c.json({ error: "素材不存在" }, 404);
    return c.body(null, 204);
  });

  return app;
}

async function mergedProjects(db: Database, _catalog?: StudioCatalog | null) {
  const local = await listProjects(db);
  return local.sort((a, b) => b.updatedAt - a.updatedAt);
}

async function mergedAssets(db: Database, _catalog?: StudioCatalog | null) {
  return listAssets(db);
}
