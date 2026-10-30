import { z } from "zod";
import { api, type Http } from "./http";

const uuid = z.string().uuid();
const revision = z.number().int().positive();

/** Metadata only — list endpoint never returns snapshot bodies. */
export const entityRevisionMetaSchema = z.object({
  revision,
  commandId: uuid,
  createdAt: z.string().min(1),
  hasSnapshot: z.boolean(),
  resourceType: z.string().min(1),
}).strict();

export type EntityRevisionMeta = z.infer<typeof entityRevisionMetaSchema>;

/** One immutable revision with optional snapshot (JSON null for deletes). */
export const entityRevisionViewSchema = z.object({
  resourceId: uuid,
  resourceType: z.string().min(1),
  revision,
  commandId: uuid,
  createdAt: z.string().min(1),
  branchId: z.string().uuid().optional(),
  snapshot: z.unknown().nullable(),
}).strict();

export type EntityRevisionView = z.infer<typeof entityRevisionViewSchema>;

const listSchema = z.object({ revisions: z.array(entityRevisionMetaSchema) }).strict();

export type EntityRevisionsScope = { projectId: string; branchId: string; entityId: string };

function assertScope(scope: EntityRevisionsScope) {
  uuid.parse(scope.projectId);
  uuid.parse(scope.branchId);
  uuid.parse(scope.entityId);
}

/** Read-only list of entity revision metadata (newest-first). Never restores head. */
export async function listEntityRevisions(scope: EntityRevisionsScope, http: Pick<Http, "request"> = api): Promise<EntityRevisionMeta[]> {
  assertScope(scope);
  const q = new URLSearchParams({ branchId: scope.branchId });
  const body = await http.request<unknown>(
    "GET",
    `/projects/${encodeURIComponent(scope.projectId)}/entities/${encodeURIComponent(scope.entityId)}/revisions?${q}`,
  );
  return listSchema.parse(body).revisions;
}

/** Read-only one revision snapshot. Does not mutate or restore. */
export async function getEntityRevision(scope: EntityRevisionsScope, rev: number, http: Pick<Http, "request"> = api): Promise<EntityRevisionView> {
  assertScope(scope);
  revision.parse(rev);
  const q = new URLSearchParams({ branchId: scope.branchId });
  const body = await http.request<unknown>(
    "GET",
    `/projects/${encodeURIComponent(scope.projectId)}/entities/${encodeURIComponent(scope.entityId)}/revisions/${rev}?${q}`,
  );
  return entityRevisionViewSchema.parse(body);
}
