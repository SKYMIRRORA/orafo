import { desc, eq } from "drizzle-orm";
import { assets, projects } from "./schema";
import { isProject, normalizeProject } from "./studio";
import type { Asset, Project } from "./studio";
import type { Database } from "./db";

function toProjectRow(project: Project) {
  const next = normalizeProject(project);
  return {
    id: next.id,
    title: next.title,
    kind: next.kind,
    style: next.style,
    ratio: next.ratio,
    prompt: next.prompt,
    cover: next.cover,
    favorite: next.favorite,
    updatedAt: next.updatedAt,
    document: JSON.stringify(next),
  };
}

function fromProjectRow(document: string): Project {
  const value: unknown = JSON.parse(document);
  if (!isProject(value)) throw new Error("项目数据无效");
  return normalizeProject(value);
}

export async function listProjects(db: Database): Promise<Project[]> {
  const rows = await db.select().from(projects).orderBy(desc(projects.updatedAt));
  return rows.map((row) => fromProjectRow(row.document));
}

export async function getProject(db: Database, id: string): Promise<Project | null> {
  const [row] = await db.select().from(projects).where(eq(projects.id, id)).limit(1);
  return row ? fromProjectRow(row.document) : null;
}

export async function saveProject(db: Database, project: Project): Promise<Project> {
  const row = toProjectRow(project);
  await db
    .insert(projects)
    .values(row)
    .onConflictDoUpdate({
      target: projects.id,
      set: {
        title: row.title,
        kind: row.kind,
        style: row.style,
        ratio: row.ratio,
        prompt: row.prompt,
        cover: row.cover,
        favorite: row.favorite,
        updatedAt: row.updatedAt,
        document: row.document,
      },
    });
  return normalizeProject(project);
}

export async function replaceProjects(db: Database, next: Project[]): Promise<Project[]> {
  const normalized = next.map(normalizeProject);
  await db.delete(projects);
  if (normalized.length) {
    await db.insert(projects).values(normalized.map(toProjectRow));
  }
  return normalized;
}

export async function removeProject(db: Database, id: string): Promise<boolean> {
  const deleted = await db.delete(projects).where(eq(projects.id, id)).returning({ id: projects.id });
  return deleted.length > 0;
}

export async function listAssets(db: Database): Promise<Asset[]> {
  const rows = await db.select().from(assets).orderBy(desc(assets.createdAt));
  return rows.map((row) => ({
    id: row.id,
    name: row.name,
    category: row.category,
    image: row.image,
    uploaded: row.uploaded,
  }));
}

export async function rememberAsset(db: Database, asset: Asset): Promise<void> {
  await db.insert(assets).values({
    id: asset.id,
    name: asset.name,
    category: asset.category,
    image: asset.image,
    uploaded: asset.uploaded ?? true,
    createdAt: Date.now(),
  }).onConflictDoNothing();
}

export async function saveAsset(db: Database, asset: Asset): Promise<Asset> {
  await db.insert(assets).values({
    id: asset.id,
    name: asset.name,
    category: asset.category,
    image: asset.image,
    uploaded: asset.uploaded ?? true,
    createdAt: Date.now(),
  });
  return asset;
}

export async function removeAsset(db: Database, id: string): Promise<boolean> {
  const deleted = await db.delete(assets).where(eq(assets.id, id)).returning({ id: assets.id });
  return deleted.length > 0;
}
