import { z } from "zod";
import { api, type Http } from "./http";
import { uploadLibraryFile, type LibraryUpload } from "./media-library";
import { ProductVisualError, productVisualSame, type ProductVisualScope } from "./product-visual";
import type { EntityRow, Session, Snapshot, TakeRow } from "./types";

export type ProductDetailBody = { schemaVersion: number; name: string; fields: Record<string, { knowledge: string; value: string }>; sourceNature: string; sourceNote: string; sourceTakeId?: string };
export type ProductDetailDocument = { id: string; entityId: string; kind: string; revision: number; draftVersionId?: string | null; confirmedVersionId?: string | null };
export type ProductDetailVersion = { id: string; documentId: string; entityId: string; kind: string; contentHash: string; body: ProductDetailBody };
export type ProductDetails = { entity: EntityRow; branchId: string; definitions: Record<string, { label: string; fields: { key: string; label: string }[] }>; documents: ProductDetailDocument[]; versions: ProductDetailVersion[]; decisions: { id: string; documentId: string; versionId: string; action: string; decisionNumber: number }[]; takes?: (TakeRow & { asset?: Record<string, unknown> })[] };
export type ProductSourceSnapshot = Snapshot & { assets: (Snapshot["assets"][number] & { size?: number })[] };
const uuid = z.string().uuid();
const hash = z.string().regex(/^[a-f0-9]{64}$/i);
const scopeSchema = z.object({ workspaceId: uuid, actorId: uuid, projectId: uuid, branchId: uuid }).strict();
const operationSchema = z.object({ id: uuid, productId: uuid, type: z.enum(["entity.create", "take.select", "take.reuse", "entityDetails.save", "entityDetails.confirm", "asset.upload"]), state: z.enum(["pending", "accepted", "rejected"]), request: z.record(z.string(), z.unknown()), createdAt: z.number().finite(), message: z.string().optional() }).strict();
export type ProductSourceOperation = z.infer<typeof operationSchema>;
const journalSchema = z.object({ schema: z.literal(1), scope: scopeSchema, operations: z.array(operationSchema).max(250) }).strict();
const record = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const unavailable = () => new ProductVisualError("invalid", "商品来源或原回执无法完整核对，请保留输入并重新读取。");
const journalFailure = () => new ProductVisualError("journal", "本机未完整保存原操作身份，没有发送。请保留输入并检查浏览器存储。");
const pending = () => new ProductVisualError("unknown", "原来源操作仍待核对，请查询原操作，不要换 ID 再次提交。");

/** Uses original entities, confirmed detail versions, uploads and Take commands. */
export class ProductVisualSourceClient {
  private readonly key: string;
  private readonly http: Pick<Http, "request">;
  private readonly storage?: Pick<Storage, "getItem" | "setItem">;
  private readonly session?: Session;
  private sending = false;
  private readonly detailsCache = new Map<string, ProductDetails>();
  constructor(readonly scope: ProductVisualScope, deps: { http?: Pick<Http, "request">; storage?: Pick<Storage, "getItem" | "setItem">; session?: Session } = {}) {
    scopeSchema.parse(scope);
    this.key = `orafo:product-visual-source:v1:${scope.workspaceId}:${scope.actorId}:${scope.projectId}:${scope.branchId}`;
    this.http = deps.http ?? api;
    this.session = deps.session;
    try { this.storage = deps.storage ?? (typeof localStorage === "undefined" ? undefined : localStorage); } catch { this.storage = undefined; }
  }
  private base() { return `/projects/${this.scope.projectId}`; }
  operations(): ProductSourceOperation[] {
    try {
      if (!this.storage) throw journalFailure();
      const raw = this.storage.getItem(this.key);
      if (raw === null) return [];
      const value = journalSchema.parse(JSON.parse(raw));
      if (!productVisualSame(value.scope, this.scope)) throw journalFailure();
      return value.operations;
    } catch { throw journalFailure(); }
  }
  private persist(op: ProductSourceOperation) {
    const rows = this.operations(), old = rows.find(row => row.id === op.id);
    if (old && (old.type !== op.type || old.productId !== op.productId || !productVisualSame(old.request, op.request))) throw journalFailure();
    const next = [...rows.filter(row => row.id !== op.id), op];
    while (next.length > 250) {
      const index = next.findIndex(row => row.state !== "pending");
      if (index < 0) throw journalFailure();
      next.splice(index, 1);
    }
    const raw = JSON.stringify(journalSchema.parse({ schema: 1, scope: this.scope, operations: next }));
    try {
      if (!this.storage) throw journalFailure();
      this.storage.setItem(this.key, raw);
      if (this.storage.getItem(this.key) !== raw) throw journalFailure();
    } catch { throw journalFailure(); }
  }
  private original(op: ProductSourceOperation) {
    const stored = this.operations().find(row => row.id === op.id);
    if (!stored || stored.state !== "pending" || !productVisualSame(stored, op)) throw journalFailure();
  }
  private settled(op: ProductSourceOperation) {
    try { this.persist(op); } catch { throw pending(); }
  }
  private idle() { if (this.sending || this.operations().some(row => row.state === "pending")) throw pending(); }
  async snapshot(): Promise<ProductSourceSnapshot> {
    const v = await this.http.request<ProductSourceSnapshot>("GET", `${this.base()}?branchId=${this.scope.branchId}`);
    if (v.project?.id !== this.scope.projectId || v.project.branchId !== this.scope.branchId || !Array.isArray(v.entities) || !Array.isArray(v.takes) || !Array.isArray(v.assets) || !Array.isArray(v.boardItems)) throw unavailable();
    return v;
  }
  async details(productId: string): Promise<ProductDetails> {
    uuid.parse(productId);
    const v = await this.http.request<ProductDetails>("GET", `${this.base()}/entity-details/${productId}?branchId=${this.scope.branchId}`);
    if (v.entity?.id !== productId || v.entity.type !== "product" || !Number.isSafeInteger(v.entity.revision) || v.entity.revision < 1 || v.branchId !== this.scope.branchId || !record(v.definitions) || !Array.isArray(v.documents) || !Array.isArray(v.versions) || !Array.isArray(v.decisions)) throw unavailable();
    const scoped = (row: unknown) => record(row) && (row.projectId === undefined || row.projectId === this.scope.projectId) && (row.branchId === undefined || row.branchId === this.scope.branchId) && (row.entityId === undefined || row.entityId === productId);
    if (!scoped(v.entity) || v.documents.some(row => !scoped(row) || !uuid.safeParse(row.id).success || row.entityId !== productId || !Number.isSafeInteger(row.revision) || row.revision < 1) || v.versions.some(row => !scoped(row) || row.entityId !== productId || !uuid.safeParse(row.id).success || !uuid.safeParse(row.documentId).success || !hash.safeParse(row.contentHash).success || !record(row.body)) || v.decisions.some(row => !scoped(row) || !uuid.safeParse(row.id).success || !uuid.safeParse(row.versionId).success)) throw unavailable();
    this.detailsCache.set(productId, structuredClone(v));
    return v;
  }
  private async product(productId: string) {
    uuid.parse(productId);
    const snapshot = await this.snapshot();
    const entity = snapshot.entities.find(row => row.id === productId && row.type === "product");
    if (!entity) throw unavailable();
    return { snapshot, entity };
  }
  async create(title: string): Promise<string> {
    this.idle();
    if (!title.trim() || Array.from(title.trim()).length > 80) throw new ProductVisualError("invalid", "请填写 1 至 80 字的商品名称。");
    const snapshot = await this.snapshot(), productId = crypto.randomUUID();
    const right = Math.max(0, ...snapshot.boardItems.filter(row => Number.isFinite(row.x) && Math.abs(row.x) < 50000).map(row => row.x + (row.width || 280)));
    await this.command("entity.create", productId, { id: productId, type: "product", title: title.trim(), content: "", properties: {}, x: right + 80, y: 80 }, {});
    return productId;
  }
  async adopt(productId: string, takeId: string) {
    this.idle(); uuid.parse(takeId);
    const { snapshot, entity } = await this.product(productId);
    const take = snapshot.takes.find(row => row.id === takeId && row.entityId === productId && row.status !== "rejected");
    const asset = take && snapshot.assets.find(row => row.id === take.assetId);
    if (!take || !asset || !["image/png", "image/jpeg"].includes(asset.mimeType ?? "")) throw unavailable();
    if (take.selected) return;
    return this.command("take.select", productId, { id: take.id }, { [productId]: entity.revision, [take.id]: take.revision });
  }
  async reuse(productId: string, sourceTakeId: string) {
    this.idle(); uuid.parse(sourceTakeId);
    const { snapshot, entity } = await this.product(productId);
    const take = snapshot.takes.find(row => row.id === sourceTakeId && row.entityId !== productId && row.status !== "rejected");
    const source = take && snapshot.entities.find(row => row.id === take.entityId);
    const asset = take && snapshot.assets.find(row => row.id === take.assetId);
    const sameScope = (row: unknown) => record(row) && ["workspaceId", "projectId", "branchId"].every(key => row[key] === undefined || row[key] === this.scope[key as keyof ProductVisualScope]);
    if (!take || !source || !asset || asset.projectId !== this.scope.projectId || !sameScope(entity) || !sameScope(source) || !sameScope(take) || asset.workspaceId !== undefined && asset.workspaceId !== this.scope.workspaceId || !["image/png", "image/jpeg"].includes(asset.mimeType ?? "") || !hash.safeParse(asset.sha256).success || [entity, source, take].some(row => !Number.isSafeInteger(row.revision) || row.revision < 1)) throw unavailable();
    return this.command("take.reuse", productId, { id: crypto.randomUUID(), entityId: productId, sourceEntityId: source.id, sourceTakeId: take.id, assetId: asset.id, sha256: asset.sha256 }, { [entity.id]: entity.revision, [source.id]: source.revision, [take.id]: take.revision }, [source.id, productId]);
  }
  async save(productId: string, kind: "identity" | "productVariant", body: ProductDetailBody, documentId?: string) {
    this.idle(); uuid.parse(productId);
    const details = this.detailsCache.get(productId) ?? await this.details(productId);
    const definition = details.definitions[kind];
    if (!definition || !Array.isArray(definition.fields) || body.schemaVersion !== 1 || !body.name.trim() || Array.from(body.name).length > 100 || !record(body.fields) || !["recorded", "creative", "unspecified"].includes(body.sourceNature) || Array.from(body.sourceNote).length > 4000) throw unavailable();
    const keys = definition.fields.map(field => field.key);
    if (!productVisualSame(Object.keys(body.fields).sort(), [...keys].sort()) || keys.some(key => !["known", "unknown", "none"].includes(body.fields[key]?.knowledge) || typeof body.fields[key]?.value !== "string" || Array.from(body.fields[key].value).length > 4000 || (body.fields[key].knowledge === "known" ? !body.fields[key].value.trim() : !!body.fields[key].value.trim()))) throw new ProductVisualError("invalid", "请逐项填写已知、未知或明确无；未知内容不填写推测值。");
    const matching = details.documents.filter(row => row.kind === kind);
    if (!documentId && matching.length > 1) throw new ProductVisualError("invalid", "有多份资料，请先明确要修改的原资料。");
    const document = documentId ? details.documents.find(row => row.id === documentId && row.kind === kind) : matching[0];
    if (documentId && !document) throw unavailable();
    const id = document?.id ?? crypto.randomUUID(), expected: Record<string, number> = { [productId]: details.entity.revision };
    if (document) expected[id] = document.revision;
    if (body.sourceTakeId) {
      uuid.parse(body.sourceTakeId);
      const take = details.takes?.find(row => row.id === body.sourceTakeId && row.entityId === productId);
      if (!take || take.status === "rejected") throw unavailable();
      expected[take.id] = take.revision;
    }
    return this.command("entityDetails.save", productId, { id, entityId: productId, kind, body: structuredClone(body) }, expected);
  }
  async confirm(productId: string, documentId: string, versionId: string, reason: string) {
    this.idle(); uuid.parse(productId); uuid.parse(documentId); uuid.parse(versionId);
    const details = this.detailsCache.get(productId) ?? await this.details(productId);
    const document = details.documents.find(row => row.id === documentId);
    const version = details.versions.find(row => row.id === versionId && row.documentId === documentId);
    if (!document || !version || document.draftVersionId !== versionId || !["identity", "productVariant"].includes(version.kind) || Array.from(reason).length > 4000) throw unavailable();
    return this.command("entityDetails.confirm", productId, { id: documentId, versionId, reason }, { [productId]: details.entity.revision, [documentId]: document.revision });
  }
  private async command(type: Exclude<ProductSourceOperation["type"], "asset.upload">, productId: string, payload: Record<string, unknown>, expected: Record<string, number>, entityIds: string[] = [productId]) {
    this.idle(); this.sending = true;
    const id = crypto.randomUUID();
    const request = { schemaVersion: 1, commandId: id, correlationId: id, type, workspaceId: this.scope.workspaceId, projectId: this.scope.projectId, branchId: this.scope.branchId, actor: { kind: "user", id: this.scope.actorId }, scope: { entityIds }, expectedRevisions: expected, payload };
    const op: ProductSourceOperation = { id, productId, type, request, state: "pending", createdAt: Date.now() };
    let posted = false;
    try {
      this.persist(op); this.original(op);
      posted = true;
      const result = await this.http.request<Record<string, unknown>>("POST", `${this.base()}/commands`, request, {}, { keepalive: true });
      if (!this.resultMatches(op, result)) throw unavailable();
      this.settled({ ...op, state: "accepted" });
      return result;
    } catch (error) {
      if (!posted && error instanceof ProductVisualError && error.kind === "journal") throw error;
      throw pending();
    } finally { this.sending = false; }
  }
  private resultMatches(op: ProductSourceOperation, value: unknown): boolean {
    return record(value) && value.commandId === op.id && value.branchId === this.scope.branchId && Number.isSafeInteger(value.eventId) && Number(value.eventId) > 0 && Number.isSafeInteger(value.projectRevision) && Number(value.projectRevision) > 0 && record(value.revisions) && Array.isArray(value.changes) && value.changes.length > 0;
  }
  async upload(productId: string, file: File): Promise<LibraryUpload> {
    this.idle();
    if (!this.session || this.session.user.id !== this.scope.actorId || this.session.workspace.id !== this.scope.workspaceId) throw unavailable();
    if (!["image/png", "image/jpeg"].includes(file.type) || file.size < 1) throw new ProductVisualError("invalid", "请选择非空的 PNG 或 JPEG 商品原图。");
    await this.product(productId);
    this.sending = true;
    let operation: ProductSourceOperation | undefined;
    let posted = false;
    const transport: Pick<Http, "request"> = { request: async <T>(method: Parameters<Http["request"]>[0], path: string, body?: unknown, headers?: Record<string, string>, options?: { keepalive?: boolean }): Promise<T> => {
      if (method === "POST" && path === "/uploads") {
        if (!record(body) || !uuid.safeParse(body.id).success || body.entityId !== productId || body.projectId !== this.scope.projectId || body.branchId !== this.scope.branchId || !hash.safeParse(body.sha256).success) throw unavailable();
        operation = { id: String(body.id), productId, type: "asset.upload", state: "pending", createdAt: Date.now(), request: structuredClone(body) };
        this.persist(operation); this.original(operation);
      } else if (method !== "GET") {
        if (!operation || !path.startsWith(`/uploads/${operation.id}/`)) throw journalFailure();
        this.original(operation);
      }
      if (method !== "GET") posted = true;
      const value = await this.http.request<T>(method, path, body, headers, options);
      if (operation && path.startsWith(`/uploads/${operation.id}`) || operation && method === "POST" && path === "/uploads") this.uploadMatches(operation!, value, false);
      return value;
    } };
    try {
      const result = await uploadLibraryFile({ file, projectId: this.scope.projectId, branchId: this.scope.branchId, entityId: productId, session: this.session, transport });
      if (!operation) throw journalFailure();
      this.uploadMatches(operation, result, true);
      this.settled({ ...operation, state: "accepted" });
      return result;
    } catch (error) {
      if (!posted && error instanceof ProductVisualError && error.kind === "journal") throw error;
      if (!posted && !operation) throw error;
      throw pending();
    } finally { this.sending = false; }
  }
  private uploadMatches(op: ProductSourceOperation, value: unknown, completed: boolean) {
    if (!record(value) || value.id !== op.id || value.entityId !== op.productId || ["projectId", "branchId", "name", "kind", "mimeType", "size", "sha256"].some(key => value[key] !== op.request[key])) throw unavailable();
    if (completed) {
      if (value.state !== "completed" || !record(value.result) || !record(value.result.asset) || !record(value.result.take) || !uuid.safeParse(value.result.asset.id).success || value.result.asset.sha256 !== op.request.sha256 || !uuid.safeParse(value.result.take.id).success || value.result.take.entityId !== op.productId || value.result.take.assetId !== value.result.asset.id || value.result.take.selected !== false) throw unavailable();
    }
  }
  /** A query never resends a command or completes an upload. */
  async recover(id: string) {
    uuid.parse(id);
    const op = this.operations().find(row => row.id === id);
    if (!op) throw journalFailure();
    if (op.type === "asset.upload") {
      const value = await this.http.request<LibraryUpload>("GET", `/uploads/${op.id}`);
      this.uploadMatches(op, value, value.state === "completed");
      if (value.state === "completed") this.settled({ ...op, state: "accepted" });
      else if (["failed", "cancelled", "expired"].includes(value.state)) this.settled({ ...op, state: "rejected", message: "原上传已停止；未采用原件。" });
      else throw pending();
      return value;
    }
    const path = op.type === "entity.create" ? `${this.base()}/products/${op.productId}/create-commands/${op.id}` : op.type.startsWith("entityDetails.") ? `${this.base()}/products/${op.productId}/detail-commands/${op.id}` : `${this.base()}/commands/${op.id}/receipt`;
    const value = await this.http.request<Record<string, unknown>>("GET", `${path}?branchId=${this.scope.branchId}`);
    if (value.kind !== "command-receipt" || value.schemaVersion !== 1 || !record(value.identity) || !productVisualSame(value.identity, { workspaceId: this.scope.workspaceId, projectId: this.scope.projectId, branchId: this.scope.branchId, commandId: op.id })) throw unavailable();
    if (value.state === "not_found" || value.state === "legacy_unverifiable") throw pending();
    if (!productVisualSame(value.request, op.request) || typeof value.canonicalRequest !== "string" || !hash.safeParse(value.requestHash).success) throw unavailable();
    let canonical: unknown;
    try { canonical = JSON.parse(value.canonicalRequest); } catch { throw unavailable(); }
    if (!productVisualSame(canonical, op.request)) throw unavailable();
    if (value.state === "accepted" && this.resultMatches(op, value.result)) {
      this.settled({ ...op, state: "accepted" });
      return value;
    }
    if (value.state === "rejected" && value.result == null && typeof value.code === "string" && value.code) {
      this.settled({ ...op, state: "rejected", message: "原操作未提交，请核对当前资料和权限后重新编辑。" });
      throw new ProductVisualError("rejected", "原操作未提交，请核对当前资料和权限后重新编辑。");
    }
    throw unavailable();
  }
}
