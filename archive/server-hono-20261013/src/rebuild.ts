import { existsSync, readFileSync } from "node:fs";
import { mediaExtension, readLocalMedia, writeLocalMedia } from "./media.ts";
import { fileURLToPath } from "node:url";
import { isProject, normalizeProject, visualStyles, type Asset, type Mode, type Project, type Shot, type StoryCard } from "./studio";

const ratios = ["16:9", "9:16", "1:1", "2.35:1"] as const;
const assetIdPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

type Row = Record<string, unknown>;

export type StudioFile = { body: ReadableStream<Uint8Array> | null; contentType: string };
export type StudioCatalog = {
  projects: () => Promise<Project[]>;
  assets: () => Promise<Asset[]>;
  file: (assetId: string) => Promise<StudioFile | null>;
};

function row(value: unknown): Row {
  return value && typeof value === "object" && !Array.isArray(value) ? (value as Row) : {};
}

function text(value: unknown) {
  return typeof value === "string" ? value : "";
}

function number(value: unknown) {
  const parsed = typeof value === "number" ? value : Number(value);
  return Number.isFinite(parsed) ? parsed : 0;
}

function plainText(value: unknown, depth = 0): string {
  if (depth > 6 || value == null) return "";
  if (typeof value === "string") return value;
  if (Array.isArray(value)) return value.map((item) => plainText(item, depth + 1)).filter(Boolean).join("\n");
  const record = row(value);
  if (typeof record.text === "string" && record.content == null) return record.text;
  if ("content" in record) return plainText(record.content, depth + 1);
  if (typeof record.richText === "string") return record.richText;
  return "";
}

export function shouldImportRebuildProject(project: { name?: unknown; status?: unknown }) {
  const name = text(project.name).trim();
  const status = text(project.status) || "active";
  return name.length > 0 && !name.startsWith("[") && status === "active";
}

function mediaPath(assetId: string) {
  return `/api/media/${assetId}`;
}

export function mapRebuildSnapshot(snapshot: unknown): { project: Project; assets: Asset[] } | null {
  const source = row(snapshot);
  const project = row(source.project);
  const id = text(project.id);
  if (!id || !shouldImportRebuildProject(project)) return null;

  const brief = row(source.brief);
  const entities = Array.isArray(source.entities) ? source.entities.map(row) : [];
  const sourceAssets = Array.isArray(source.assets) ? source.assets.map(row) : [];
  const takes = Array.isArray(source.takes) ? source.takes.map(row) : [];
  const images = new Map(sourceAssets.filter((asset) => text(asset.mimeType).startsWith("image/") && assetIdPattern.test(text(asset.id))).map((asset) => [text(asset.id), asset]));
  const picture = (entityId: string) => {
    const related = takes.filter((take) => text(take.entityId) === entityId && images.has(text(take.assetId)));
    const take = related.find((item) => item.selected === true) ?? related[0];
    const assetId = text(take?.assetId);
    return assetId ? mediaPath(assetId) : "";
  };

  const kind = mapKind(text(project.kind), entities);
  const ratio = mapRatio(text(brief.aspectRatio), [...images.values()]);
  const styleName = text(brief.style);
  const style = (visualStyles as readonly string[]).includes(styleName) ? styleName : "电影写实";
  const scriptEntity = entities.find((entity) => entity.type === "script") ?? entities.find((entity) => entity.type === "text");
  const poster = posterLines(entities);
  const spoken = entities
    .filter((entity) => entity.type === "audio" || entity.type === "note")
    .map((entity) => plainText(entity.content).trim())
    .filter(Boolean);
  const manuscripts = [plainText(scriptEntity?.content), ...poster, ...spoken].map((item) => item.trim()).filter((item, index, all) => item && all.indexOf(item) === index);
  const goal = text(brief.goal).trim();
  const prompt = (goal || manuscripts[0] || "").slice(0, 4000);
  const title = readableTitle(text(project.name), [...images.values()]);
  const updated = Date.parse(text(project.updatedAt));

  const card = (entity: Row, image = picture(text(entity.id))): StoryCard => ({
    id: text(entity.id) || crypto.randomUUID(),
    title: text(entity.title).trim().slice(0, 80) || "未命名",
    prompt: plainText(entity.content).slice(0, 4000),
    image,
    messages: [],
  });

  const shotEntities = entities.filter((entity) => entity.type === "shot");
  const imageEntities = entities.filter((entity) => entity.type === "image" && picture(text(entity.id)));
  const ordered = (shotEntities.length ? shotEntities : imageEntities).sort(
    (a, b) => number(row(a.properties).shotNumber) - number(row(b.properties).shotNumber) || text(a.title).localeCompare(text(b.title), "zh"),
  );
  let shots: Shot[] = ordered.map((entity, index) => {
    const props = row(entity.properties);
    return {
      id: text(entity.id) || `${id}-${index}`,
      title: text(entity.title).trim().slice(0, 80) || String(index + 1).padStart(2, "0"),
      prompt: plainText(entity.content).slice(0, 4000),
      duration: Math.max(1, Math.round(number(props.durationSeconds) || 4)),
      movement: "固定镜头",
      image: picture(text(entity.id)),
      messages: [],
      characters: [],
      scenes: [],
    };
  });
  const cover = shots.find((shot) => shot.image)?.image || [...images.values()].map((asset) => mediaPath(text(asset.id)))[0] || "";
  if (!shots.length) {
    const design = entities.find((entity) => entity.type === "design" && picture(text(entity.id)));
    shots = design
      ? [{
        id: text(design.id) || `${id}-poster`,
        title: text(design.title).trim().slice(0, 80) || "主视觉",
        prompt: "",
        duration: 5,
        movement: "固定镜头",
        image: picture(text(design.id)),
        messages: [],
        characters: [],
        scenes: [],
      }]
      : [{
        id: `${id}-shot`,
        title: "文稿",
        prompt: manuscripts.join("\n\n").slice(0, 4000),
        duration: Math.max(1, Math.round(number(brief.durationSeconds) || 5)),
        movement: "固定镜头",
        image: "",
        messages: [],
        characters: [],
        scenes: [],
      }];
  }

  const mapped = normalizeProject({
    id,
    title,
    kind,
    style,
    ratio,
    prompt,
    cover,
    updatedAt: Number.isFinite(updated) ? updated : Date.now(),
    favorite: false,
    script: scriptEntity
      ? { ...card(scriptEntity, ""), prompt: (manuscripts.join("\n\n") || prompt).slice(0, 4000) }
      : { id: `${id}-script`, title: poster.length ? "文稿" : "故事", prompt: (manuscripts.join("\n\n") || prompt).slice(0, 4000), image: "", messages: [] },
    characters: entities.filter((entity) => entity.type === "character").map((entity) => card(entity)),
    scenes: [
      ...entities.filter((entity) => entity.type === "location").map((entity) => card(entity)),
      ...entities.filter((entity) => entity.type === "text" && entity !== scriptEntity).map((entity) => card(entity, "")),
    ],
    shots,
  });
  if (!isProject(mapped)) return null;
  const assets: Asset[] = [...images.values()].flatMap((asset) => {
    const name = libraryName(text(asset.name));
    if (!name) return [];
    return [{ id: text(asset.id), name, category: "工作室", image: mediaPath(text(asset.id)), uploaded: true }];
  });
  return { project: mapped, assets };
}

function mapKind(kind: string, entities: Row[]): Mode {
  if (kind === "narrative") return "agent";
  if (kind === "visual") return "image";
  if (kind === "audio") return "audio";
  const types = new Set(entities.map((entity) => text(entity.type)));
  if (types.has("shot") || types.has("script")) return "agent";
  if (types.has("video")) return "video";
  if (types.has("audio") && !types.has("image") && !types.has("design")) return "audio";
  if (types.has("design") || types.has("image")) return "image";
  return "agent";
}

function posterLines(entities: Row[]) {
  const lines: string[] = [];
  for (const entity of entities) {
    if (entity.type !== "design") continue;
    const elements = Array.isArray(row(entity.properties).elements) ? (row(entity.properties).elements as unknown[]) : [];
    for (const item of elements) {
      const element = row(item);
      const line = text(element.text).trim();
      if (element.type === "text" && line) lines.push(line);
    }
  }
  return lines;
}

function readableTitle(name: string, images: Row[]) {
  const trimmed = name.trim();
  if (trimmed && !/^\d+$/.test(trimmed) && trimmed.length > 1) return trimmed.slice(0, 60);
  const image = images.find((asset) => number(asset.width) > 0 && number(asset.height) > 0);
  if (!image) return "未命名作品";
  return number(image.height) > number(image.width) ? "竖幅图片" : "横幅图片";
}

function libraryName(name: string) {
  const base = name.replace(/\.[a-z0-9]+$/i, "").trim();
  if (!base || /^generation[-_]/i.test(base)) return "";
  if (/^微信图片([_-]|$)/i.test(base)) return "图片";
  return base.slice(0, 180);
}

function mapRatio(value: string, images: Row[]) {
  if ((ratios as readonly string[]).includes(value)) return value;
  const image = images.find((asset) => number(asset.width) > 0 && number(asset.height) > 0);
  if (!image) return "16:9";
  const shape = number(image.width) / number(image.height);
  if (shape > 2) return "2.35:1";
  if (shape > 1.2) return "16:9";
  if (shape < 0.85) return "9:16";
  return "1:1";
}

async function mapLimited<T, R>(items: T[], limit: number, run: (item: T) => Promise<R>) {
  const results = new Array<R>(items.length);
  let next = 0;
  await Promise.all(
    Array.from({ length: Math.min(limit, items.length) }, async () => {
      while (next < items.length) {
        const index = next;
        next += 1;
        results[index] = await run(items[index] as T);
      }
    }),
  );
  return results;
}

export function openRebuildCatalog(): StudioCatalog | null {
  if (process.env.ORAFO_REBUILD === "0") return null;
  const origin = (process.env.ORAFO_REBUILD_ORIGIN || "http://127.0.0.1:8089").replace(/\/$/, "");
  const loginPath = process.env.ORAFO_REBUILD_LOGIN || fileURLToPath(new URL("../../.local/deployment-login.json", import.meta.url));
  if (!existsSync(loginPath)) return null;

  let cookie = "";
  let announced = false;
  let cached: { at: number; projects: Project[]; assets: Asset[] } | null = null;

  async function session(force = false) {
    if (cookie && !force) return cookie;
    const login = JSON.parse(readFileSync(loginPath, "utf8")) as { name?: unknown; password?: unknown };
    if (!text(login.name) || !text(login.password)) throw new Error("重建后登录信息不完整");
    const response = await fetch(`${origin}/api/v1/auth/login`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name: login.name, password: login.password }),
    });
    if (!response.ok) throw new Error(`重建后登录失败 ${response.status}`);
    const cookies = typeof response.headers.getSetCookie === "function" ? response.headers.getSetCookie() : [response.headers.get("set-cookie") || ""];
    const found = cookies.map((item) => item.split(";")[0] || "").find((item) => item.startsWith("orafo_session="));
    if (!found) throw new Error("重建后登录没有会话");
    cookie = found;
    return cookie;
  }

  async function studioFetch(path: string) {
    const send = (force: boolean) => session(force).then((current) => fetch(`${origin}${path}`, { headers: { cookie: current } }));
    const response = await send(false);
    if (response.status !== 401) return response;
    return send(true);
  }

  async function load() {
    if (cached && Date.now() - cached.at < 20_000) return cached;
    const summaries: Row[] = [];
    let cursor = "";
    for (let page = 0; page < 3; page += 1) {
      const query = new URLSearchParams({ status: "active", sort: "updated", limit: "50" });
      if (cursor) query.set("cursor", cursor);
      const response = await studioFetch(`/api/v1/projects/page?${query}`);
      if (!response.ok) throw new Error(`重建后项目目录 ${response.status}`);
      const body = row(await response.json());
      for (const item of Array.isArray(body.projects) ? body.projects : []) summaries.push(row(item));
      cursor = text(body.nextCursor);
      if (body.hasMore !== true || !cursor) break;
    }

    const chosen = summaries.filter(shouldImportRebuildProject).slice(0, 30);
    const mapped = await mapLimited(chosen, 4, async (summary) => {
      const id = text(summary.id);
      if (!assetIdPattern.test(id)) return null;
      const response = await studioFetch(`/api/v1/projects/${id}`);
      if (!response.ok) return null;
      return mapRebuildSnapshot(await response.json());
    });
    const projects: Project[] = [];
    const assets: Asset[] = [];
    const seen = new Set<string>();
    for (const item of mapped) {
      if (!item) continue;
      projects.push(item.project);
      for (const asset of item.assets) {
        if (seen.has(asset.id)) continue;
        seen.add(asset.id);
        assets.push(asset);
      }
    }
    cached = { at: Date.now(), projects, assets };
    if (!announced) {
      announced = true;
      console.log(`重建后工作室已并入本机界面，项目 ${projects.length} 个，图片 ${assets.length} 张`);
    }
    return cached;
  }

  return {
    projects: async () => (await load()).projects,
    assets: async () => (await load()).assets,
    file: async (assetId: string) => {
      if (!assetIdPattern.test(assetId)) return null;
      const response = await studioFetch(`/api/v1/assets/${assetId}/file`);
      if (!response.ok) return null;
      return { body: response.body, contentType: response.headers.get("content-type") || "application/octet-stream" };
    },
  };
}

export async function storeRebuildContent(catalog: StudioCatalog, existingIds: Set<string>, save: (project: Project) => Promise<void>, remember?: (asset: Asset) => Promise<void>) {
  const projects = await catalog.projects();
  const assets = await catalog.assets();
  let savedProjects = 0;
  let savedImages = 0;
  for (const project of projects) {
    if (existingIds.has(project.id)) continue;
    await save(project);
    savedProjects += 1;
  }
  for (const asset of assets) {
    await remember?.(asset);
    if (readLocalMedia(asset.id)) continue;
    const file = await catalog.file(asset.id);
    if (!file?.body) continue;
    const bytes = new Uint8Array(await new Response(file.body).arrayBuffer());
    writeLocalMedia(asset.id, mediaExtension(file.contentType), bytes);
    savedImages += 1;
  }
  console.log(`工作室内容已写入本机数据，新项目 ${savedProjects} 个，新图片 ${savedImages} 张`);
}
