import { z } from "zod";
import { api, type Http, OrafoApiError } from "./http";
import type { components } from "./generated/api";

type S = components["schemas"];
export type ProductVisualScope = { workspaceId: string; actorId: string; projectId: string; branchId: string };
export type ProductVisualInput = S["ProductVisualInputV1"];
export type ProductVisualSource = S["ProductVisualSourceSelectionV1"];
export type ProductVisualFrozenSource = S["FrozenProductVisualSourceV1"];
export type ProductVisualPlan = S["ProductVisualPlanV1"];
export type ProductVisualRenderer = { configured: boolean; ready: boolean; profileDigest?: string; fonts: { id: string; sha256: string }[]; code: string; message: string };
export type ProductVisualCheck = { key: string; group: string; label: string; basis: string; factKey?: string; knowledge?: string };
export type ProductVisualDesignProperties = Extract<S["ProductVisualDesignRequestV1"], { kind: "design.create" }>["properties"];
export type ProductVisualTemplate = { outputSize: string; designId: string; productLayerId: string; backgroundLayerId: string; initialProperties?: ProductVisualDesignProperties; existingDesign?: { entityId: string; revision: number }; code: string; message: string };
export type ProductVisualView = S["ProductVisualMethodViewV1"] & { renderer: ProductVisualRenderer; requiredChecks: ProductVisualCheck[]; designTemplates: ProductVisualTemplate[] };
export type ProductVisualHistory = S["ProductVisualHistoryV1"];
export type ProductVisualPreview = S["ProductVisualInvocationPreviewV1"];
export type ProductVisualBackgroundPreview = S["ProductVisualBackgroundPreviewV1"] & { model: string };
export type ProductVisualCandidate = S["ProductVisualCandidateV1"];
export type ProductVisualDesignPreview = S["ProductVisualDesignPlanV1"];
export type ProductVisualDesignRequest = S["ProductVisualDesignRequestV1"];
export type ProductVisualRenderPreview = S["ProductVisualMethodRenderPreviewV1"];
export type ProductVisualPackagePreview = S["ProductVisualPackagePreviewV1"];
export type ProductVisualOutput = S["ProductVisualOutputPinV1"];
export type ProductVisualReview = S["ProductVisualReviewV1"];
export type ProductMethodInstall = S["MethodInstallView"];
export type ProductMethodPreview = S["MethodInstallPreview"];
export type ProductMethodSources = S["MethodSourcePage"];
export type ProductVisualReadiness = { schemaVersion: 1; kind: "product-visual-readiness"; projectId: string; branchId: string; canEdit: boolean; renderer: ProductVisualRenderer };
export const PRODUCT_METHOD_ID = "orafo.product-visual";
export const PRODUCT_METHOD_REF = `${PRODUCT_METHOD_ID}@1.0.0`;
export const productSizeLabels: Record<string, string> = { square: "方图 · 1080 × 1080", portrait: "竖图 · 1080 × 1350", landscape: "横图 · 1920 × 1080" };
const uuid = z.string().uuid();
const digest = z.string().regex(/^[a-f0-9]{64}$/i);
const scopeSchema = z.object({ workspaceId: uuid, actorId: uuid, projectId: uuid, branchId: uuid }).strict();
const operationSchema = z.object({ id: uuid, invocationId: z.union([uuid, z.literal("")]), kind: z.enum(["install", "admission", "backgrounds", "background-decisions", "designs", "renders", "reviews", "packages", "controls"]), request: z.record(z.string(), z.unknown()), state: z.enum(["pending", "accepted", "rejected"]), createdAt: z.number().finite(), message: z.string().optional() }).strict();
export type ProductVisualOperation = z.infer<typeof operationSchema>;
const journalSchema = z.object({ schema: z.literal(1), scope: scopeSchema, operations: z.array(operationSchema).max(250) }).strict();
export class ProductVisualError extends Error { constructor(readonly kind: "invalid" | "journal" | "unknown" | "rejected", message: string) { super(message); } }
const invalid = () => new ProductVisualError("invalid", "原商品制作回执不完整或不属于当前身份，请保留原操作并重新读取。");
const journalError = () => new ProductVisualError("journal", "本机无法完整保存原操作身份；没有发送。请保留输入并检查浏览器存储。");
const unknown = () => new ProductVisualError("unknown", "原操作结果尚待核对。请查询原操作，不要重新创建或换 ID 发送。");
const isRecord = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
export function productVisualSame(left: unknown, right: unknown): boolean {
  const stable = (v: unknown): unknown => Array.isArray(v) ? v.map(stable) : isRecord(v) ? Object.fromEntries(Object.keys(v).filter(k => v[k] !== undefined).sort().map(k => [k, stable(v[k])])) : v;
  return JSON.stringify(stable(left)) === JSON.stringify(stable(right));
}
export function productVisualMessage(error: unknown): string { return error instanceof Error && error.message ? error.message : "商品制作暂时无法读取，请保留原操作。"; }
function candidateValid(v: unknown): boolean { return isRecord(v) && ["itemId", "operationId", "runId", "takeId", "assetId"].every(k => uuid.safeParse(v[k]).success) && digest.safeParse(v.sha256).success && ["generation", "bytes", "width", "height"].every(k => Number.isSafeInteger(v[k]) && Number(v[k]) > 0); }

/** Domain operations remain separate from generic image Runs and poster saves. */
export class ProductVisualClient {
  readonly identity: string;
  private readonly key: string;
  private readonly http: Pick<Http, "request" | "requestBlob">;
  private readonly storage?: Pick<Storage, "getItem" | "setItem">;
  private sending = false;
  private leaseClient?: { id: string; secret: string; token: string; sequence: number };
  constructor(readonly scope: ProductVisualScope, deps: { http?: Pick<Http, "request" | "requestBlob">; storage?: Pick<Storage, "getItem" | "setItem"> } = {}) {
    scopeSchema.parse(scope);
    this.identity = [scope.workspaceId, scope.actorId, scope.projectId, scope.branchId].join(":");
    this.key = `orafo:product-visual:v1:${this.identity}`;
    this.http = deps.http ?? api;
    try { this.storage = deps.storage ?? (typeof localStorage === "undefined" ? undefined : localStorage); } catch { this.storage = undefined; }
  }
  private base() { return `/projects/${this.scope.projectId}/product-visual-methods`; }
  private query() { return `?branchId=${this.scope.branchId}`; }
  private scoped(v: unknown) { if (!isRecord(v) || !productVisualSame(v, this.scope)) throw invalid(); }
  operations(): ProductVisualOperation[] {
    try { if (!this.storage) throw journalError(); const raw = this.storage.getItem(this.key); if (raw === null) return []; const value = journalSchema.parse(JSON.parse(raw)); this.scoped(value.scope); return value.operations; }
    catch { throw journalError(); }
  }
  private save(operation: ProductVisualOperation) {
    const rows = this.operations(), old = rows.find(r => r.id === operation.id);
    if (old && (!productVisualSame(old.request, operation.request) || old.kind !== operation.kind || old.invocationId !== operation.invocationId)) throw invalid();
    const next = [...rows.filter(r => r.id !== operation.id), operation];
    while (next.length > 250) { const index = next.findIndex(r => r.state !== "pending"); if (index < 0) throw journalError(); next.splice(index, 1); }
    const raw = JSON.stringify(journalSchema.parse({ schema: 1, scope: this.scope, operations: next }));
    try { if (!this.storage) throw journalError(); this.storage.setItem(this.key, raw); if (this.storage.getItem(this.key) !== raw) throw journalError(); } catch { throw journalError(); }
  }
  private assertOriginal(op: ProductVisualOperation) { const current = this.operations().find(r => r.id === op.id); if (!current || !productVisualSame(current, op) || current.state !== "pending") throw journalError(); }
  private assertIntent(kind: ProductVisualOperation["kind"], invocationId: string, id: string, request: Record<string, unknown>) {
    if (kind === "install") { if (request.commandId !== id || request.projectId !== this.scope.projectId || !uuid.safeParse(request.installId).success || typeof request.targetRef !== "string" || !request.targetRef.startsWith(`${PRODUCT_METHOD_ID}@`)) throw invalid(); return; }
    let input: unknown = request;
    if (kind === "admission" || kind === "backgrounds" || kind === "renders") input = request.request;
    if (kind === "designs") input = isRecord(request.plan) ? request.plan.request : null;
    if (kind === "packages") input = isRecord(request.request) ? request.request.request : null;
    if (!isRecord(input)) throw invalid();
    if (kind === "admission") { if (id !== invocationId || input.invocationId !== id || input.branchId !== this.scope.branchId || !isRecord(input.input) || !isRecord(input.input.source) || input.input.source.branchId !== this.scope.branchId) throw invalid(); return; }
    const action = input.action;
    if (!isRecord(action) || action.messageId !== id || action.invocationId !== invocationId || action.branchId !== this.scope.branchId || !Number.isSafeInteger(action.expectedRevision) || Number(action.expectedRevision) < 1 || !digest.safeParse(action.sourceDigest).success || !digest.safeParse(action.planDigest).success) throw invalid();
  }
  async readiness(): Promise<ProductVisualReadiness> {
    const v = await this.http.request<ProductVisualReadiness>("GET", this.base() + "/readiness" + this.query());
    if (v.schemaVersion !== 1 || v.kind !== "product-visual-readiness" || v.projectId !== this.scope.projectId || v.branchId !== this.scope.branchId || typeof v.canEdit !== "boolean" || typeof v.renderer?.ready !== "boolean") throw invalid(); return v;
  }
  async sources(cursor = "") {
    const q = new URLSearchParams({ projectId: this.scope.projectId, skillId: PRODUCT_METHOD_ID, ...(cursor ? { cursor } : {}) });
    const v = await this.http.request<ProductMethodSources>("GET", `/runtime/method-installs/sources?${q}`);
    if (!Array.isArray(v.versions) || v.versions.some(s => s.id !== PRODUCT_METHOD_ID || s.domainExecution?.kind !== "product-visual")) throw invalid(); return v;
  }
  async installs(cursor = "") {
    const q = new URLSearchParams({ projectId: this.scope.projectId, skillId: PRODUCT_METHOD_ID, ...(cursor ? { cursor } : {}) });
    const v = await this.http.request<{ installs: ProductMethodInstall[]; nextCursor: string }>("GET", `/runtime/method-installs?${q}`);
    if (!Array.isArray(v.installs) || v.installs.some(x => x.install.projectId !== this.scope.projectId || x.install.workspaceId !== this.scope.workspaceId || x.install.skillId !== PRODUCT_METHOD_ID)) throw invalid(); return v;
  }
  async installPreview(kind: string, installId: string, targetRef: string) {
    uuid.parse(installId);
    const v = await this.http.request<ProductMethodPreview>("GET", `/runtime/method-installs/preview?${new URLSearchParams({ projectId: this.scope.projectId, kind, installId, targetRef })}`);
    if (v.projectId !== this.scope.projectId || v.actorId !== this.scope.actorId || v.kind !== kind || v.installId !== installId || v.targetRef !== targetRef || !digest.safeParse(v.digest).success) throw invalid(); return v;
  }
  async history(cursor = ""): Promise<ProductVisualHistory> {
    const v = await this.http.request<ProductVisualHistory>("GET", this.base() + `/invocations${this.query()}&limit=20${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`);
    this.scoped(v.scope); if (v.schemaVersion !== 1 || !Array.isArray(v.items) || v.items.some(x => !uuid.safeParse(x.invocationId).success)) throw invalid(); return v;
  }
  async read(invocationId: string): Promise<ProductVisualView> {
    uuid.parse(invocationId);
    const v = await this.http.request<ProductVisualView>("GET", `${this.base()}/invocations/${invocationId}${this.query()}`);
    this.scoped(v.scope); this.scoped(v.record?.source?.scope);
    if (v.schemaVersion !== 1 || v.kind !== "product-visual-method" || v.record.invocationId !== invocationId || !digest.safeParse(v.record.source.digest).success || !digest.safeParse(v.record.plan.digest).success || v.record.plan.sourceDigest !== v.record.source.digest || !Array.isArray(v.backgrounds) || !Array.isArray(v.renders) || !Array.isArray(v.designs) || !Array.isArray(v.packages) || !Array.isArray(v.operations)) throw invalid();
    if (!Array.isArray(v.requiredChecks) || !Array.isArray(v.designTemplates) || typeof v.renderer?.ready !== "boolean" || v.backgrounds.some(b => b.candidate && !candidateValid(b.candidate)) || v.renders.some(r => r.output && (r.output.invocationId !== invocationId || !candidateValid(r.output.png)))) throw invalid(); return v;
  }
  action(view: ProductVisualView): S["ProductVisualActionV1"] {
    this.scoped(view.scope); if (!view.canAct || view.current.state !== "current") throw new ProductVisualError("rejected", view.current.message || "当前原方法不可继续写入，请读取状态。");
    return { invocationId: view.record.invocationId, branchId: this.scope.branchId, messageId: crypto.randomUUID(), expectedRevision: view.record.revision, sourceDigest: view.record.source.digest, planDigest: view.record.plan.digest };
  }
  sourcePreview(input: ProductVisualSource) { return this.http.request<ProductVisualFrozenSource>("POST", this.base() + "/source-preview", input).then(v => { this.scoped(v.scope); if (!productVisualSame(v.selection, input) || !digest.safeParse(v.digest).success) throw invalid(); return v; }); }
  async preview(request: S["ProductVisualInvocationRequestV1"]) {
    if (request.branchId !== this.scope.branchId || request.input.source.branchId !== this.scope.branchId) throw invalid();
    const v = await this.http.request<ProductVisualPreview>("POST", this.base() + "/preview", request); this.scoped(v.scope); this.scoped(v.source.scope);
    if (!productVisualSame(v.request, request) || !digest.safeParse(v.digest).success || v.plan.sourceDigest !== v.source.digest) throw invalid(); return v;
  }
  async backgroundPreview(request: S["ProductVisualBackgroundRequestV1"]) {
    const v = await this.http.request<S["ProductVisualBackgroundPreviewV1"]>("POST", `${this.base()}/invocations/${request.action.invocationId}/background-preview`, request);
    if (!productVisualSame(v.request, request) || !digest.safeParse(v.digest).success || v.selection.invocationId !== request.action.invocationId || v.selection.directionId !== request.directionId) throw invalid();
    const original = await this.http.request<S["ProductVisualInvocationReceiptV1"]>("GET", `${this.base()}/invocations/${request.action.invocationId}/admission${this.query()}`);
    this.scoped(original.scope);
    if (original.state !== "accepted" || original.invocationId !== request.action.invocationId || original.preview?.source.digest !== request.action.sourceDigest || original.preview?.plan.digest !== request.action.planDigest) throw invalid();
    const matches = (original.preview.dependencyLock.dependencies ?? []).filter(d => d.kind === "capability" && d.id === "image.generate" && d.configurationId === v.selection.configurationId && !!d.model);
    if (matches.length !== 1) throw new ProductVisualError("invalid", "本张背景的固定图像模型无法核对，没有报价或发送。");
    return { ...v, model: matches[0].model! } satisfies ProductVisualBackgroundPreview;
  }
  async designPreview(request: ProductVisualDesignRequest) {
    const v = await this.http.request<ProductVisualDesignPreview>("POST", `${this.base()}/invocations/${request.action.invocationId}/design-preview`, request);
    if (!productVisualSame(v.request, request) || !digest.safeParse(v.digest).success || !uuid.safeParse(v.designId).success || !Array.isArray(v.changes) || !Array.isArray(v.requiredEditLeases)) throw invalid(); return v;
  }
  async designLeases(preview: ProductVisualDesignPreview, current: () => boolean): Promise<S["ExecuteProductVisualDesignV1"]["editLeases"]> {
    const required = preview.requiredEditLeases ?? [];
    if (!required.length) return [];
    const check = () => { if (!current()) throw new Error("已离开原商品工作区，没有继续取得编辑权或保存。"); };
    check();
    const secret = () => [...crypto.getRandomValues(new Uint8Array(32))].map(n => n.toString(16).padStart(2, "0")).join("");
    const client = this.leaseClient ??= { id: crypto.randomUUID(), secret: secret(), token: secret(), sequence: 0 };
    await this.http.request("PUT", `/projects/${this.scope.projectId}/presence/${client.id}`, { clientToken: client.secret, branchId: this.scope.branchId, sequence: ++client.sequence, state: { surface: "canvas", activity: "viewing", selection: [] } }); check();
    const proofs: NonNullable<S["ExecuteProductVisualDesignV1"]["editLeases"]> = [];
    for (const resource of required) {
      const path = `/projects/${this.scope.projectId}/edit-leases/${encodeURIComponent(resource.resourceKind)}/${encodeURIComponent(resource.resourceId)}`;
      const lease = await this.http.request<{ generation: number }>("GET", path); check();
      const receipt = await this.http.request<{ proof?: NonNullable<S["ExecuteProductVisualDesignV1"]["editLeases"]>[number] }>("POST", path, { operationId: crypto.randomUUID(), action: "acquire", clientId: client.id, clientToken: client.secret, token: client.token, expectedGeneration: lease.generation }); check();
      if (!receipt.proof || receipt.proof.resourceId !== resource.resourceId || receipt.proof.resourceKind !== resource.resourceKind || receipt.proof.clientId !== client.id || receipt.proof.token !== client.token || !Number.isSafeInteger(receipt.proof.generation)) throw new ProductVisualError("invalid", "原设计编辑权未完整读到，没有保存。");
      proofs.push(receipt.proof);
    }
    return proofs;
  }
  async renderPreview(request: S["ProductVisualMethodRenderRequestV1"]) {
    const v = await this.http.request<ProductVisualRenderPreview>("POST", `${this.base()}/invocations/${request.action.invocationId}/render-preview`, request);
    if (!productVisualSame(v.request, request) || !digest.safeParse(v.digest).success || !uuid.safeParse(v.renderId).success || v.providerOperations !== 0) throw invalid(); return v;
  }
  async packagePreview(request: S["ProductVisualPackageRequestV1"]) {
    const v = await this.http.request<ProductVisualPackagePreview>("POST", `${this.base()}/invocations/${request.action.invocationId}/package-preview`, request);
    if (!productVisualSame(v.request, request) || !digest.safeParse(v.digest).success || !digest.safeParse(v.archiveSha256).success || v.archiveBytes < 1) throw invalid(); return v;
  }
  /** Original IDs are durable before the only POST. Pending/unknown identities are read-only. */
  async submit(kind: ProductVisualOperation["kind"], invocationId: string, id: string, request: Record<string, unknown>) {
    uuid.parse(id); if (invocationId) uuid.parse(invocationId);
    this.assertIntent(kind, invocationId, id, request);
    if (this.sending || this.operations().some(r => r.state === "pending")) throw unknown();
    if (this.operations().some(r => r.id === id)) throw unknown();
    this.sending = true;
    const op: ProductVisualOperation = { id, invocationId, kind, request: structuredClone(request), state: "pending", createdAt: Date.now() };
    let posted = false;
    try {
      this.save(op); this.assertOriginal(op);
      const path = kind === "install" ? "/runtime/method-installs/commands" : kind === "admission" ? this.base() + "/invocations" : `${this.base()}/invocations/${invocationId}/${kind}`;
      posted = true;
      const raw = await this.http.request<unknown>("POST", path, request, {}, { keepalive: true });
      return this.consume(op, raw);
    } catch (error) {
      if (error instanceof ProductVisualError && (error.kind === "rejected" || !posted && error.kind === "journal")) throw error;
      // Even HTTP conflicts can be returned after an earlier identical command was admitted.
      // Only the durable original receipt can resolve the identity.
      throw unknown();
    } finally { this.sending = false; }
  }
  private consume(op: ProductVisualOperation, raw: unknown): Record<string, unknown> {
    if (!isRecord(raw)) throw invalid();
    if (op.kind === "install") {
      const r = raw; if (r.commandId !== op.id || r.actorId !== this.scope.actorId || r.projectId !== this.scope.projectId || r.installId !== op.request.installId || r.kind !== op.request.kind || r.selectedVersion !== String(op.request.targetRef).split("@").at(-1) || !Number.isSafeInteger(r.revision) || Number(r.revision) < 1 || !["enabled", "disabled", "removed"].includes(String(r.status))) throw invalid();
      this.save({ ...op, state: "accepted" }); return r;
    }
    this.scoped(raw.scope);
    if (raw.invocationId !== op.invocationId || op.kind !== "admission" && raw.messageId !== op.id || op.kind === "admission" && raw.invocationId !== op.id || !["accepted", "applied", "received", "rejected", "not_found"].includes(String(raw.state))) throw invalid();
    if (raw.state === "not_found") throw unknown();
    const expected = op.kind === "designs" ? op.request.plan : op.kind === "packages" ? op.request.request : op.request;
    if (!productVisualSame(raw.request, expected) || typeof raw.canonicalRequest !== "string" || !digest.safeParse(raw.requestHash).success) throw invalid();
    let canonical: unknown; try { canonical = JSON.parse(raw.canonicalRequest); } catch { throw invalid(); }
    if (!isRecord(canonical)) throw invalid();
    this.scoped(canonical.scope);
    const canonicalBody = op.kind === "designs" ? canonical.plan : canonical.request;
    if (!productVisualSame(canonicalBody, expected)) throw invalid();
    if (raw.state === "received") throw unknown();
    if (raw.state === "applied" && (op.kind === "designs" || op.kind === "packages")) {
      const commandId = op.kind === "designs" && isRecord(op.request.plan) && isRecord(op.request.plan.command) ? op.request.plan.command.commandId : raw.commandId;
      if (!uuid.safeParse(commandId).success || !isRecord(raw.result) || raw.result.commandId !== commandId || !Number.isSafeInteger(raw.result.projectRevision) || Number(raw.result.projectRevision) < 1 || !isRecord(raw.result.revisions)) throw invalid();
    }
    this.save({ ...op, state: raw.state === "rejected" ? "rejected" : "accepted", message: typeof raw.message === "string" ? raw.message : undefined });
    if (raw.state === "rejected") throw new ProductVisualError("rejected", String(raw.message || "原操作未通过，请核对原输入。"));
    return raw;
  }
  async recover(id: string) {
    const op = this.operations().find(r => r.id === id); if (!op) throw journalError();
    const path = op.kind === "install" ? `/runtime/method-installs/commands/${id}?projectId=${this.scope.projectId}` : op.kind === "admission" ? `${this.base()}/invocations/${op.invocationId}/admission${this.query()}` : `${this.base()}/invocations/${op.invocationId}/${op.kind}/${id}${this.query()}`;
    try { return this.consume(op, await this.http.request<unknown>("GET", path)); }
    catch (error) { if (error instanceof OrafoApiError && error.status === 404) throw unknown(); throw error; }
  }
  packageFile(invocationId: string, packageId: string) { uuid.parse(invocationId); uuid.parse(packageId); return this.http.requestBlob("GET", `${this.base()}/invocations/${invocationId}/package-files/${packageId}${this.query()}`); }
}
