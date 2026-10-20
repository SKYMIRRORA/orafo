import { expect, test, type Locator, type Page, type Route } from "@playwright/test";
import { closeSync, existsSync, fsyncSync, mkdirSync, openSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { createHash, randomBytes } from "node:crypto";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import type { Snapshot } from "../web/lib/orafo/types";

// No mock-test imports. Generation happens only after both this switch and the
// product's visible quantity confirmation; retries remain zero in the config.
const enabled = process.env.ORAFO_CREATION_LIVE === "1";
test.skip(!enabled, "Set ORAFO_CREATION_LIVE=1 only after the task owner authorizes this actual paid acceptance.");
const stopAfter = process.env.ORAFO_CREATION_LIVE_STOP_AFTER;
const allowConfirmedPlanReplacement = process.env.ORAFO_CREATION_LIVE_RETRY_CONFIRMED_FAILED === "1";
if (stopAfter && !["keyframe", "video"].includes(stopAfter)) throw new Error("ORAFO_CREATION_LIVE_STOP_AFTER must be keyframe or video.");
const privateDir = resolve(".local/creation-chain-20261018/live");
const directory = resolve("evidence/creation-chain-20261018/live");
const checkpointFile = resolve(privateDir, "acceptance-checkpoint.json");
const storageFile = resolve(privateDir, "browser-state.json");
const identityFile = process.env.ORAFO_CREATION_LIVE_IDENTITY_FILE || resolve(privateDir, "ui-identity.json");
const idea = "做一部30秒、6镜各5秒的二维手绘漫剧，16:9，只设送货机器人与迷路女孩两个人物、停电老街与家门廊两个场景，讲暴雨中机器人送女孩回家、女孩给它点灯的故事，无旁白与音乐，仅三句对白。";
type Phase = "plan" | "reference" | "keyframe" | "video" | "speech" | "redo";
type Run = { id: string; state: string; modality: string; goal: string; reason?: string; step: number; planRevision: number; scope: { projectId: string; branchId?: string; objectIds?: string[] }; referenceInputs?: { bindingId: string; takeId: string; assetId: string; sha256: string }[]; result?: { artifactRefs?: string[]; text?: string; outcome?: string; finishReason?: string; providerRequestId?: string; inputTokens?: number; outputTokens?: number } | null };
type PlanReplacement = { failedRunId: string; providerRequestId: string; checkedAt: string; code: "OUTPUT_INCOMPLETE"; certainty: "confirmed_failed"; newRunId?: string; intentAt?: string };
type Retrieval = { intentAt: string; messageId?: string; expectedPlanRevision?: number; receipt?: string; httpStatus?: number };
type Entry = { id: string; phase: Phase; modality: string; targetId?: string; projectId: string; branchId?: string; body: Record<string, unknown>; bodyHash: string; forwardedAt: string; httpStatus?: number; state: string; reason?: string; artifactRefs?: string[]; frozenInputs?: Run["referenceInputs"]; retrieval?: Retrieval };
type ExportRecord = { id: string; body: Record<string, unknown>; status: string; requestAt: string; postSettledAt?: string; postHttpStatus?: number; postOutcome?: "accepted" | "unknown"; acceptanceReceipt?: { id?: unknown; branchId?: unknown; planDigest?: unknown; status?: unknown }; receipt?: Record<string, unknown>; preparedPlan?: string; mp4?: string; srt?: string };
type Dialogue = { shotId: string; text: string; speakerId: string; speaker: string };
type SourceProbe = { assetId: string; takeId: string; shotId: string; sha256: string; hasAudio: boolean; durationSeconds: number; streams: { codec_type?: string; codec_name?: string; channels?: number }[] };
type Checkpoint = { version: 1; createdAt: string; projectId?: string; branchId?: string; creationAttempt?: { at: string; body: unknown }; currentPhase: Phase; runs: Record<string, Entry>; phases: Partial<Record<Phase, boolean>>; selected: Record<string, string>; exports: Record<string, ExportRecord>; planReplacement?: PlanReplacement; preparedPlans?: Record<string, string>; currentExport?: string; firstSnapshot?: Snapshot; firstClipId?: string; thirdId?: string; thirdOriginalPrompt?: string; dialogue?: Dialogue[]; sourceProbes?: Record<string, SourceProbe>; pictureAudioMuted?: boolean; archive?: { path: string; sha256: string; size: number; inventory: string; verified: boolean }; redoPromptSaved?: boolean; thirdReplaced?: boolean; completed?: boolean; lastError?: string };
const limits: Record<string, number> = { image: 10, video: 7, speech: 3, text: 2 };
const hash = (value: string | Buffer) => createHash("sha256").update(value).digest("hex");
function atomicJSON(filename: string, value: unknown) {
  mkdirSync(resolve(filename, ".."), { recursive: true });
  const temporary = `${filename}.${process.pid}.tmp`, fd = openSync(temporary, "w", 0o600);
  try { writeFileSync(fd, JSON.stringify(value, null, 2)); fsyncSync(fd); } finally { closeSync(fd); }
  renameSync(temporary, filename);
}
function checkpoint(): Checkpoint {
  if (!existsSync(checkpointFile)) return { version: 1, createdAt: new Date().toISOString(), currentPhase: "plan", runs: {}, phases: {}, selected: {}, exports: {} };
  const value = JSON.parse(readFileSync(checkpointFile, "utf8")) as Checkpoint;
  if (value.version !== 1 || !value.runs || !value.phases || !value.exports) throw new Error("Live checkpoint is incompatible. Preserve it; do not reset identities or rerun paid work.");
  return value;
}
const save = (state: Checkpoint) => atomicJSON(checkpointFile, state);
const report = (name: string, value: unknown) => atomicJSON(resolve(directory, name), value);
async function responseObject(response: { json: () => Promise<unknown> }): Promise<Record<string, unknown> | null> {
  const value = await response.json().catch(() => null);
  return value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}
const shots = (snapshot: Snapshot) => snapshot.entities.filter(e => e.type === "shot" && snapshot.boardItems.some(item => item.entityId === e.id)).sort((a, b) => Number(a.properties?.shotNumber) - Number(b.properties?.shotNumber));
async function json<T>(page: Page, path: string): Promise<T> {
  const response = await page.request.get(`/api/v1${path}`, { maxRetries: 0 });
  if (!response.ok()) throw new Error(`Read-only ${path.split("?")[0]} HTTP ${response.status()}; no generation was retried.`);
  return response.json();
}
async function snapshot(page: Page, state: Checkpoint) {
  if (!state.projectId) throw new Error("Original project identity is missing; refusing a replacement project.");
  const value = await json<Snapshot>(page, `/projects/${state.projectId}${state.branchId ? `?branchId=${state.branchId}` : ""}`);
  if (value.project.id !== state.projectId || state.branchId && value.project.branchId !== state.branchId) throw new Error("Original project/branch no longer matches.");
  state.branchId = value.project.branchId; save(state); return value;
}
async function saveBrowser(page: Page) { await page.context().storageState({ path: storageFile }); }
const receiptFingerprints = new Map<string, string>();
async function persistRuntimeReceipts(page: Page, entry: Entry, original: Run) {
  if (!["video", "speech"].includes(entry.modality)) return;
  // Preserve accepted_pending before the existing ticket is retrieved; a later
  // successful settlement updates the same attempt's result. These are reads
  // of the original identity, never a new generation or resume operation.
  const [attempts, inputs] = await Promise.all([
    json<unknown>(page, `/runtime/runs/${entry.id}/attempts`),
    json<unknown>(page, `/runtime/runs/${entry.id}/inputs`),
  ]);
  const receipt = { runId: entry.id, phase: entry.phase, targetId: entry.targetId, run: original, attempts, inputs };
  const digest = hash(JSON.stringify(receipt));
  if (receiptFingerprints.get(entry.id) === digest) return;
  report(`runtime-receipts/${entry.id}-${original.state}-${digest.slice(0, 12)}.json`, {
    capturedAt: new Date().toISOString(), source: "authenticated original Run/attempt/inputs GET only", ...receipt,
  });
  receiptFingerprints.set(entry.id, digest);
}

async function installPaidGuard(page: Page, state: Checkpoint) {
  const observed: Record<string, unknown>[] = [];
  const observe = (event: Record<string, unknown>) => { observed.push({ at: new Date().toISOString(), ...event }); report("domain-network-observations.json", observed.slice(-200)); };
  page.on("requestfailed", request => {
    const url = new URL(request.url());
    if (url.pathname.startsWith("/api/v1/")) observe({ event: "requestfailed", origin: url.origin, path: url.pathname, method: request.method(), failure: request.failure()?.errorText });
  });
  page.on("response", async response => {
    const request = response.request(), url = new URL(request.url());
    if (!["GET", "POST"].includes(request.method()) || !/\/(commands(?:\/lease-requirements)?|edit-leases\/[^/]+\/[^/]+)$/.test(url.pathname)) return;
    const body = request.method() === "POST" ? request.postDataJSON() as { id?: string; type?: string; payload?: { operation?: string; id?: string; usageId?: string; volume?: number } } : undefined;
    const receipt = await responseObject(response);
    const error = receipt?.error as { code?: string } | undefined;
    observe({ event: "domain-response", origin: url.origin, path: url.pathname, status: response.status(), commandId: body?.id, type: body?.type,
      operation: body?.payload?.operation, usageId: body?.payload?.usageId ?? body?.payload?.id, volume: body?.payload?.volume,
      code: receipt?.code ?? error?.code, eventId: receipt?.eventId, revisions: receipt?.revisions,
      leaseStatus: receipt?.status, clientId: receipt?.clientId, generation: receipt?.generation, expiresAt: receipt?.expiresAt });
  });
  await page.route("**/api/v1/**", async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.origin !== "http://localhost:5189") return route.abort("blockedbyclient");
    const path = url.pathname;
    if (request.method() === "GET" && /^\/api\/v1\/projects\/[^/]+\/render-plan(?:\/v\d+)?$/.test(path)) {
      if (!state.projectId || !path.startsWith(`/api/v1/projects/${state.projectId}/`)) return route.abort("blockedbyclient");
      return forward(route, async response => {
        const value = await responseObject(response), plan = value?.plan as { planDigest?: string } | undefined;
        if (!response.ok() || !/^[a-f0-9]{64}$/.test(plan?.planDigest ?? "")) return;
        const file = resolve(directory, `render-plan-${plan!.planDigest}.json`); atomicJSON(file, value);
        state.preparedPlans ??= {}; state.preparedPlans[plan!.planDigest!] = file; save(state);
      });
    }
    if (request.method() !== "POST") return route.continue();
    const input = /^\/api\/v1\/runtime\/runs\/([^/]+)\/inputs$/.exec(path);
    if (input) {
      const entry = state.runs[input[1]], body = request.postDataJSON() as { messageId?: string; kind?: string; expectedPlanRevision?: number };
      if (!entry?.retrieval || entry.retrieval.messageId || entry.state !== "waiting_input" || !entry.reason?.startsWith("PROVIDER_RETRIEVAL_PENDING:") || !["video", "speech"].includes(entry.modality) || body.kind !== "resume" || !/^[a-f0-9-]{36}$/.test(body.messageId ?? "") || !Number.isSafeInteger(body.expectedPlanRevision) || Number(body.expectedPlanRevision) < 1) return route.abort("blockedbyclient");
      entry.retrieval = { ...entry.retrieval, messageId: body.messageId, expectedPlanRevision: body.expectedPlanRevision, receipt: "unknown" }; save(state); await saveBrowser(page);
      return forward(route, async response => {
        const received = await responseObject(response);
        entry.retrieval!.httpStatus = response.status();
        entry.retrieval!.receipt = response.ok() && received?.runId === entry.id && received.messageId === body.messageId && received.kind === "resume" && received.expectedPlanRevision === body.expectedPlanRevision ? String(received.receipt) : "unknown"; save(state);
      });
    }
    if (path === "/api/v1/projects") {
      if (state.projectId || state.creationAttempt) return route.abort("blockedbyclient");
      state.creationAttempt = { at: new Date().toISOString(), body: request.postDataJSON() }; save(state);
      return forward(route, async response => { const body = await responseObject(response); if (response.ok() && typeof body?.id === "string") { state.projectId = body.id; state.branchId = typeof body.branchId === "string" ? body.branchId : undefined; save(state); } });
    }
    if (path === "/api/v1/runtime/runs") {
      const body = request.postDataJSON() as Record<string, unknown>, id = String(body.id ?? ""), modality = String(body.modality ?? ""), projectId = String(body.projectId ?? "");
      const budget = body.budget as Record<string, number> | undefined;
      const prior = state.runs[id];
      const total = Object.values(state.runs).filter(entry => entry.modality === modality).length;
      const phaseModality: Record<Phase, string> = { plan: "text", reference: "image", keyframe: "image", video: "video", speech: "speech", redo: "video" };
      const explicitReplacement = modality === "text" && total === 1 && allowConfirmedPlanReplacement && !!state.planReplacement?.intentAt && !state.planReplacement.newRunId && state.runs[state.planReplacement.failedRunId]?.state === "failed";
      const invalid = !/^[a-f0-9-]{36}$/.test(id) || !limits[modality] || total >= limits[modality] || !!prior || !state.projectId || projectId !== state.projectId || state.branchId && body.branchId !== state.branchId || !budget || budget.maxSteps !== 1 || Object.values(state.runs).some(entry => entry.state === "unknown") || phaseModality[state.currentPhase] !== modality || state.currentPhase === "redo" && body.targetObjectId !== state.thirdId || !explicitReplacement && Object.values(state.runs).some(entry => entry.phase === state.currentPhase && entry.targetId === body.targetObjectId);
      if (invalid) { state.lastError = `Blocked runtime POST: original identity, scope or ${modality} quantity guard.`; save(state); return route.abort("blockedbyclient"); }
      if (modality === "image" && budget!.maxImages !== 1 || modality === "video" && (budget!.maxVideos !== 1 || (body.video as Record<string, unknown>)?.durationSeconds !== 5 || (body.video as Record<string, unknown>)?.ratio !== "adaptive" || !Array.isArray(body.referenceInputs) || body.referenceInputs.length !== 1) || modality === "speech" && budget!.maxAudio !== 1) return route.abort("blockedbyclient");
      if (modality === "text" && total > 0 && (!explicitReplacement || budget!.maxOutputTokens !== 16384 || (body.text as { thinking?: string })?.thinking !== "disabled")) return route.abort("blockedbyclient");
      if (modality === "image" && state.currentPhase === "keyframe") {
        // Use the actual M3 cast/scene links. A one-character shot must not gain
        // a second person merely to force three references into every request.
        const value = await snapshot(page, state), target = String(body.targetObjectId ?? "");
        const linked = [...new Set(value.relations.filter(ref => ref.targetId === target && ["character_in_shot", "location_in_shot"].includes(ref.type)).map(ref => ref.sourceId))];
        const expected = linked.map(id => value.takes.find(take => take.entityId === id && take.selected && value.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith("image/")))?.assetId);
        const actual = Array.isArray(body.referenceAssetIds) ? body.referenceAssetIds as string[] : [];
        if (!expected.length || expected.length > 3 || expected.some(id => !id) || actual.length !== expected.length || new Set(actual).size !== actual.length || actual.some(id => !expected.includes(id))) return route.abort("blockedbyclient");
      }
      if (modality === "speech") {
        const line = state.dialogue?.find(item => item.shotId === body.targetObjectId), speech = body.speech as { text?: string; voice?: string } | undefined;
        if (!line || body.goal !== line.text || speech?.text !== line.text || !speech.voice) return route.abort("blockedbyclient");
      }
      state.runs[id] = { id, phase: state.currentPhase, modality, targetId: typeof body.targetObjectId === "string" ? body.targetObjectId : undefined, projectId, branchId: String(body.branchId ?? ""), body, bodyHash: hash(JSON.stringify(body)), forwardedAt: new Date().toISOString(), state: "unknown" };
      if (explicitReplacement) state.planReplacement!.newRunId = id;
      save(state); await saveBrowser(page);
      return forward(route, async response => {
        const received = await responseObject(response), row = state.runs[id]; row.httpStatus = response.status();
        row.state = response.ok() && received?.id === id ? String(received.state ?? "accepted") : response.status() < 500 ? "rejected" : "unknown";
        save(state);
      });
    }
    const render = /^\/api\/v1\/projects\/([^/]+)\/render$/.exec(path);
    if (render) {
      const body = request.postDataJSON() as Record<string, unknown>, version = state.currentExport;
      const preparedPlan = state.preparedPlans?.[String(body.expectedPlanDigest)];
      if (!version || render[1] !== state.projectId || state.exports[version] || !preparedPlan || !existsSync(preparedPlan)) return route.abort("blockedbyclient");
      state.exports[version] = { id: String(body.id), body, status: "unknown", requestAt: new Date().toISOString(), preparedPlan }; save(state); await saveBrowser(page);
      await forward(route, async response => {
        const receipt = await responseObject(response), entry = state.exports[version];
        entry.postHttpStatus = response.status(); entry.postSettledAt = new Date().toISOString();
        entry.acceptanceReceipt = { id: receipt?.id, branchId: receipt?.branchId, planDigest: receipt?.planDigest, status: receipt?.status };
        entry.postOutcome = response.ok() && receipt?.id === entry.id && receipt.branchId === state.branchId && receipt.planDigest === body.expectedPlanDigest ? "accepted" : "unknown";
        entry.status = entry.postOutcome; save(state);
      });
      const entry = state.exports[version];
      if (!entry.postSettledAt) { entry.postSettledAt = new Date().toISOString(); entry.postOutcome = "unknown"; save(state); }
      return;
    }
    // This acceptance has no other model entry point. Commands/bindings/caption
    // writes are domain changes; reject newly introduced paid methods by default.
    if (path.startsWith("/api/v1/runtime/") && !/\/runs\/[^/]+\/inputs$/.test(path)) return route.abort("blockedbyclient");
    return route.continue();
  });
  async function forward(route: Route, received: (response: Awaited<ReturnType<Route["fetch"]>>) => Promise<void>) {
    try { const response = await route.fetch({ timeout: 60_000, maxRetries: 0, maxRedirects: 0 }); await received(response); await route.fulfill({ response }); }
    catch { save(state); await route.abort("failed").catch(() => undefined); }
  }
}

async function signIn(page: Page) {
  await page.goto("/"); await expect(page.locator(".auth-card, .dashboard, article.free-node").first()).toBeVisible();
  if (await page.locator(".auth-card").count()) {
    let identity: { name: string; password: string };
    if (existsSync(identityFile)) identity = JSON.parse(readFileSync(identityFile, "utf8"));
    else {
      if (!await page.getByLabel("再输一次密码").count()) throw new Error("Live account already exists. Point ORAFO_CREATION_LIVE_IDENTITY_FILE to its private fixture identity; do not print credentials.");
      identity = { name: "漫剧真实链验收工作室", password: `creation-live-${randomBytes(24).toString("base64url")}` }; atomicJSON(identityFile, identity);
    }
    await page.getByLabel("名称", { exact: true }).fill(identity.name); await page.getByLabel("密码", { exact: true }).fill(identity.password);
    if (await page.getByLabel("再输一次密码").count()) { await page.getByLabel("再输一次密码").fill(identity.password); await page.getByRole("button", { name: "创建并进入", exact: true }).click(); }
    else await page.getByRole("button", { name: "登录", exact: true }).click();
  }
  await expect(page.getByLabel("你的创作想法")).toBeVisible(); await saveBrowser(page);
}
async function explicitlyReplaceConfirmedPlan(page: Page, state: Checkpoint) {
  if (state.planReplacement?.newRunId) return; // Recovery always reads that ID.
  if (state.planReplacement?.intentAt) throw new Error("Original new-plan confirmation was interrupted before its Run ID was observed; inspect the stored journal, do not repeat the action.");
  if (!allowConfirmedPlanReplacement) return;
  const rows = Object.values(state.runs).filter(run => run.modality === "text");
  if (rows.length !== 1) throw new Error("Explicit new plan requires exactly the one retained failed original text Run.");
  const entry = rows[0], original = await json<Run>(page, `/runtime/runs/${entry.id}`), result = original.result;
  if (original.id !== entry.id || original.goal !== entry.body.goal || original.modality !== "text" || original.scope.projectId !== state.projectId || original.scope.branchId !== state.branchId || original.state !== "failed" || !original.reason?.startsWith("OUTPUT_INCOMPLETE:") || result?.outcome !== "confirmed_incomplete" || result.finishReason !== "length" || !result.providerRequestId || result.text?.trim() || result.artifactRefs?.length) throw new Error("The old plan is not a verified incomplete failure; no new plan was sent.");
  const attempts = await json<{ attempts: { runId: string; operationId: string; step: number; status: string; error?: { code?: string; certainty?: string }; result?: { providerRequestId?: string; outcome?: string; finishReason?: string } }[] }>(page, `/runtime/runs/${entry.id}/attempts`);
  const latest = attempts.attempts?.filter(attempt => attempt.step === original.step);
  if (latest?.length !== 1 || latest[0].runId !== entry.id || latest[0].operationId !== `${entry.id}-step-${String(original.step).padStart(4, "0")}` || latest[0].status !== "failed" || latest[0].error?.code !== "OUTPUT_INCOMPLETE" || latest[0].error.certainty !== "confirmed_failed" || latest[0].result?.providerRequestId !== result.providerRequestId || latest[0].result.outcome !== "confirmed_incomplete" || latest[0].result.finishReason !== "length") throw new Error("The original attempt certainty/receipt does not authorize a new plan.");
  entry.state = original.state; entry.reason = original.reason;
  state.planReplacement = { failedRunId: entry.id, providerRequestId: result.providerRequestId, checkedAt: new Date().toISOString(), code: "OUTPUT_INCOMPLETE", certainty: "confirmed_failed" }; state.currentPhase = "plan"; save(state);
  report("confirmed-failed-original-plan.json", { runId: entry.id, providerRequestId: result.providerRequestId, state: original.state, outcome: result.outcome, finishReason: result.finishReason, inputTokens: result.inputTokens, outputTokens: result.outputTokens, certainty: "confirmed_failed", explicitNewCandidateBudget: { maxSteps: 1, maxOutputTokens: 16384, text: { thinking: "disabled" } } });
  const dialog = await openProduction(page), recover = dialog.getByRole("button", { name: "核对原文字方案", exact: true }); await expect(recover).toBeVisible(); await recover.click();
  const propose = dialog.getByRole("button", { name: "重新生成截断的文字方案", exact: true }); await expect(propose).toBeVisible(); await expect(propose).toBeEnabled(); await propose.click();
  const confirmation = dialog.getByRole("region", { name: "确认重新生成文字方案", exact: true }); await expect(confirmation).toContainText("1份"); await expect(confirmation).toContainText("16384");
  state.planReplacement.intentAt = new Date().toISOString(); save(state); await saveBrowser(page);
  await confirmation.getByRole("button", { name: "确认生成1份新文字方案", exact: true }).click();
  await expect.poll(() => !!state.planReplacement?.newRunId, { timeout: 120_000 }).toBe(true);
}
async function reconcile(page: Page, state: Checkpoint) {
  const deadline = Date.now() + 1_800_000;
  for (;;) {
    let pending = false;
    const retrievals: Entry[] = [];
    for (const entry of Object.values(state.runs)) {
      if (entry.state === "rejected") throw new Error(`Original Run ${entry.id} was rejected. Inspect it; no replacement generation is automatic.`);
      const original = await json<Run>(page, `/runtime/runs/${entry.id}`);
      if (original.id !== entry.id || original.modality !== entry.modality || original.goal !== entry.body.goal || original.scope.projectId !== entry.projectId || original.scope.branchId !== entry.branchId || entry.targetId && !original.scope.objectIds?.includes(entry.targetId)) throw new Error(`Original Run scope/input mismatch ${entry.id}.`);
      entry.state = original.state; entry.reason = original.reason; entry.artifactRefs = original.result?.artifactRefs; entry.frozenInputs = original.referenceInputs; save(state);
      await persistRuntimeReceipts(page, entry, original);
      if (entry.id === state.planReplacement?.failedRunId && state.planReplacement.newRunId && state.runs[state.planReplacement.newRunId] && original.state === "failed" && original.result?.providerRequestId === state.planReplacement.providerRequestId && original.result.outcome === "confirmed_incomplete" && original.result.finishReason === "length") continue;
      if (["failed", "cancelled", "interrupted"].includes(original.state)) throw new Error(`Original Run ${entry.id} ended ${original.state}; preserve successful materials and inspect before authorizing any new candidate.`);
      if (original.state === "waiting_external") throw new Error(`UNKNOWN original Run ${entry.id}; only GET reconciliation was performed. No replacement was sent.`);
      if (["waiting_approval", "paused"].includes(original.state)) throw new Error(`Original Run ${entry.id} needs explicit attention (${original.state}); no generation was repeated.`);
      if (original.state === "waiting_input") {
        if (!original.reason?.startsWith("PROVIDER_RETRIEVAL_PENDING:") || !["video", "speech"].includes(entry.modality)) throw new Error(`Original Run ${entry.id} needs input outside accepted-ticket retrieval; no automatic action.`);
        if (!entry.retrieval) retrievals.push(entry);
        else {
          if (!entry.retrieval.messageId) throw new Error(`Original retrieval intent ${entry.id} was interrupted before its input identity was observed. Inspect it; do not resend.`);
          const originalInputs = await json<{ inputs: { messageId: string; runId: string; kind: string; expectedPlanRevision: number; receipt: string }[] }>(page, `/runtime/runs/${entry.id}/inputs`);
          const receipt = originalInputs.inputs?.find(input => input.messageId === entry.retrieval!.messageId);
          if (!receipt) throw new Error(`UNKNOWN original retrieval input for ${entry.id}; only the original input list was read. No repeat resume was posted.`);
          if (receipt.runId !== entry.id || receipt.kind !== "resume" || receipt.expectedPlanRevision !== entry.retrieval.expectedPlanRevision) throw new Error(`Original retrieval input scope mismatch ${entry.id}.`);
          entry.retrieval.receipt = receipt.receipt; save(state);
          if (receipt.receipt !== "received") throw new Error(`Original retrieval input ${entry.retrieval.messageId} is ${receipt.receipt}, but Run still needs input. Inspect its retained ticket before another explicit retrieval action.`);
        }
      }
      if (original.state !== "succeeded") pending = true;
    }
    // This is the product's explicit retrieve-original-result action. Its helper
    // checks attempts/provider job/step, persists one resume input ID, and never
    // POSTs a replacement Run. Each Run receives at most one such action here.
    for (const modality of ["video", "speech"]) {
      const group = retrievals.filter(entry => entry.modality === modality); if (!group.length) continue;
      const timeline = page.getByRole("region", { name: "时间线", exact: true });
      if (await timeline.count()) await timeline.getByRole("button", { name: "关闭", exact: true }).click();
      const dialog = await openProduction(page); await stage(dialog, modality === "video" ? "视频片段" : "逐句配音");
      for (const entry of group) await expect(dialog.locator(`[data-film-item="${entry.targetId}"]`).getByText("结果待核对", { exact: true })).toBeVisible();
      for (const entry of group) entry.retrieval = { intentAt: new Date().toISOString() }; save(state); await saveBrowser(page);
      const button = dialog.getByRole("button", { name: "继续取回原结果", exact: true }); await expect(button).toBeVisible(); await expect(button).toBeEnabled(); await button.click();
      await expect.poll(() => group.every(entry => !!entry.retrieval?.messageId), { timeout: 60_000 }).toBe(true);
      await saveBrowser(page);
    }
    if (!pending) return;
    if (Date.now() > deadline) throw new Error("Original Runs remain active; checkpoint retained. Rerun reads the same IDs only.");
    await page.waitForTimeout(5000);
  }
}
async function openProduction(page: Page) {
  const open = page.getByRole("dialog", { name: "短剧制作", exact: true });
  if (!await open.count()) await page.getByRole("button", { name: "制作短剧", exact: true }).click();
  await expect(open).toBeVisible(); return open;
}
async function stage(dialog: Locator, name: string) { await dialog.getByRole("button", { name: new RegExp(`^${name} `) }).click(); }
function candidateFor(value: Snapshot, id: string, mime: string) {
  return value.takes.filter(take => take.entityId === id && take.status !== "rejected" && value.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith(mime))).sort((a, b) => b.createdAt.localeCompare(a.createdAt));
}
function isAdopted(value: Snapshot, id: string, phase: Phase) {
  const takes = candidateFor(value, id, phase === "video" ? "video/" : phase === "speech" ? "audio/" : "image/");
  if (phase !== "speech") return takes.some(take => take.selected);
  const audio = new Set(value.tracks?.filter(track => track.kind === "audio").map(track => track.id));
  return value.clips?.some(clip => clip.entityId === id && audio.has(clip.trackId ?? "") && takes.some(take => take.id === clip.takeId)) ?? false;
}
async function productionStage(page: Page, state: Checkpoint, phase: "reference" | "keyframe" | "video" | "speech", name: string, ids: string[]) {
  if (state.phases[phase]) return;
  state.currentPhase = phase; save(state); await reconcile(page, state);
  let dialog = await openProduction(page); await stage(dialog, name);
  await expect(dialog.locator("[data-film-item]")).toHaveCount(ids.length);
  async function adoptExisting() {
    const value = await snapshot(page, state); let selected = 0;
    for (const id of ids) {
      if (isAdopted(value, id, phase)) continue;
      const candidate = candidateFor(value, id, phase === "video" ? "video/" : phase === "speech" ? "audio/" : "image/")[0];
      if (!candidate) continue;
      state.selected[`${phase}:${id}`] = candidate.id; save(state);
      await expect(dialog.locator(`[data-film-item="${id}"]`).getByRole("radio", { name: new RegExp(`${candidate.id}$`) })).toBeVisible();
      await dialog.locator(`[data-film-item="${id}"]`).getByRole("radio", { name: new RegExp(`${candidate.id}$`) }).check(); selected++;
    }
    if (selected) {
      await dialog.getByRole("button", { name: "采用所选候选", exact: true }).click();
      await expect(dialog.getByRole("status").filter({ hasText: `已明确采用${selected}项` })).toBeVisible();
      await expect.poll(async () => { const persisted = await snapshot(page, state); return ids.filter(id => isAdopted(persisted, id, phase)).length; }, { timeout: 30_000, intervals: [500, 1000] }).toBe(ids.length);
      await expect(dialog.getByRole("button", { name: new RegExp(`^${name} `) })).toContainText(`${ids.length}/${ids.length}`);
      await saveBrowser(page);
    }
  }
  await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click(); await adoptExisting();
  let value = await snapshot(page, state);
  const missing = ids.filter(id => !isAdopted(value, id, phase));
  if (missing.length) {
    if (missing.some(id => Object.values(state.runs).some(run => run.targetId === id && run.phase === phase))) throw new Error(`${phase}: an original Run has no attachable candidate; no regeneration is allowed.`);
    for (const id of missing) await dialog.locator(`[data-film-item="${id}"]`).getByRole("checkbox").check();
    await dialog.getByRole("button", { name: `只重做所选${missing.length}项`, exact: true }).click();
    const confirm = dialog.getByRole("region", { name: "确认制作数量" }); await expect(confirm).toContainText(`本次制作${missing.length}`);
    const previous = Object.keys(state.runs).length;
    await confirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
    await expect.poll(() => Object.keys(state.runs).length, { timeout: 120_000 }).toBe(previous + missing.length);
    await reconcile(page, state);
    await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click(); await adoptExisting();
  }
  await expect.poll(async () => { const persisted = await snapshot(page, state); return ids.every(id => isAdopted(persisted, id, phase)); }, { timeout: 30_000, intervals: [500, 1000] }).toBe(true);
  value = await snapshot(page, state); expect(ids.every(id => isAdopted(value, id, phase))).toBe(true);
  state.phases[phase] = true; save(state); await saveBrowser(page);
  await page.screenshot({ path: resolve(directory, `stage-${phase}.png`), fullPage: true });
}
async function openTimeline(page: Page) {
  const timeline = page.getByRole("region", { name: "时间线", exact: true });
  if (!await timeline.count()) { const dialog = await openProduction(page); await dialog.getByRole("button", { name: "进入时间线与导出", exact: true }).click(); }
  await expect(timeline).toBeVisible(); return timeline;
}
function pictureClips(value: Snapshot) {
  const tracks = new Set(value.tracks?.filter(track => track.kind === "video").map(track => track.id));
  return (value.clips ?? []).filter(clip => tracks.has(clip.trackId ?? "")).sort((a, b) => Number(a.startTick) - Number(b.startTick));
}
function soundClips(value: Snapshot) {
  const tracks = new Set(value.tracks?.filter(track => track.kind === "audio").map(track => track.id));
  return (value.clips ?? []).filter(clip => tracks.has(clip.trackId ?? "")).sort((a, b) => a.id.localeCompare(b.id));
}
async function creativeReviewGate(page: Page, state: Checkpoint, phase: "keyframe" | "video") {
  if (stopAfter !== phase) return false;
  const value = await snapshot(page, state), mime = phase === "video" ? "video/" : "image/";
  const adopted = shots(value).map(shot => {
    const take = value.takes.find(take => take.entityId === shot.id && take.selected && value.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith(mime)));
    if (!take) throw new Error(`Creative review gate lacks adopted ${phase} for ${shot.id}; no later phase was dispatched.`);
    return { shotId: shot.id, title: shot.title, takeId: take.id, assetId: take.assetId, url: `/api/v1/assets/${take.assetId}/file`, file: "", sha256: "", size: 0 };
  });
  const references = phase === "keyframe" ? value.entities.filter(entity => ["character", "location"].includes(entity.type)).map(entity => {
    const take = value.takes.find(take => take.entityId === entity.id && take.selected && value.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith("image/")));
    if (!take) throw new Error(`Creative review gate lacks adopted reference ${entity.id}.`);
    return { entityId: entity.id, title: entity.title, takeId: take.id, assetId: take.assetId, url: `/api/v1/assets/${take.assetId}/file`, file: "", sha256: "", size: 0 };
  }) : [];
  const mediaDir = resolve(directory, `${phase}-review-media`); mkdirSync(mediaDir, { recursive: true });
  for (const item of [...references, ...adopted]) {
    const asset = value.assets.find(asset => asset.id === item.assetId) as Snapshot["assets"][number] & { sha256?: string; size?: number };
    const suffix = asset.mimeType === "image/png" ? "png" : asset.mimeType === "image/jpeg" ? "jpg" : asset.mimeType === "image/webp" ? "webp" : "mp4";
    const file = resolve(mediaDir, `${item.assetId}.${suffix}`);
    if (!existsSync(file)) {
      const response = await page.request.get(item.url, { maxRetries: 0, maxRedirects: 0, timeout: 180_000 });
      if (!response.ok() || !response.headers()["content-type"]?.startsWith(asset.mimeType ?? mime)) throw new Error(`Original adopted review asset ${item.assetId} could not be read; no generation was repeated.`);
      const bytes = await response.body(), fd = openSync(file, "w", 0o600);
      try { writeFileSync(fd, bytes); fsyncSync(fd); } finally { closeSync(fd); }
    }
    const bytes = await readFile(file); item.file = file; item.sha256 = hash(bytes); item.size = bytes.length;
    if (asset.sha256 && asset.sha256 !== item.sha256 || asset.size && asset.size !== item.size) throw new Error(`Original adopted review asset ${item.assetId} checksum/size mismatch.`);
  }
  delete state.lastError;
  save(state); report(`phase-${phase}-review.json`, { status: "awaiting-human-creative-review", projectId: state.projectId, branchId: state.branchId, phase, completed: false, counts: Object.fromEntries(Object.keys(limits).map(modality => [modality, Object.values(state.runs).filter(run => run.modality === modality).length])), references, adopted, resume: "Unset ORAFO_CREATION_LIVE_STOP_AFTER or advance it to video after reviewing actual outputs; rerun retains original project/Run identities and completed materials." });
  report(`snapshot-${phase}.json`, value); await saveBrowser(page); return true;
}
async function probePictureSources(page: Page, state: Checkpoint, value: Snapshot) {
  state.sourceProbes ??= {};
  const sourceDir = resolve(privateDir, "source-probes"); mkdirSync(sourceDir, { recursive: true });
  for (const clip of pictureClips(value)) {
    const take = value.takes.find(take => take.id === clip.takeId), asset = value.assets.find(asset => asset.id === take?.assetId);
    if (!take || !asset?.mimeType?.startsWith("video/") || !clip.entityId) throw new Error(`Picture usage ${clip.id} is not an attached real video.`);
    if (state.sourceProbes[asset.id]) continue;
    const file = resolve(sourceDir, `${asset.id}.mp4`);
    if (!existsSync(file)) {
      // Read the owned asset through authenticated local API; never provider URLs.
      const response = await page.request.get(`/api/v1/assets/${asset.id}/file`, { maxRetries: 0, maxRedirects: 0 });
      if (!response.ok() || !response.headers()["content-type"]?.startsWith("video/")) throw new Error(`Cannot inspect original source ${asset.id}; no new generation was sent.`);
      const bytes = await response.body(), fd = openSync(file, "w", 0o600);
      try { writeFileSync(fd, bytes); fsyncSync(fd); } finally { closeSync(fd); }
    }
    const probe = JSON.parse(execFileSync("ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", file], { windowsHide: true, encoding: "utf8", timeout: 30_000 }));
    const streams = (probe.streams as SourceProbe["streams"]).map(({ codec_type, codec_name, channels }) => ({ codec_type, codec_name, channels }));
    const durationSeconds = Number(probe.format?.duration);
    if (!streams.some(stream => stream.codec_type === "video") || !Number.isFinite(durationSeconds) || durationSeconds < 4.99) throw new Error(`Original source ${asset.id} cannot cover its five-second usage.`);
    state.sourceProbes[asset.id] = { assetId: asset.id, takeId: take.id, shotId: clip.entityId, sha256: hash(await readFile(file)), hasAudio: streams.some(stream => stream.codec_type === "audio"), durationSeconds, streams }; save(state);
  }
  report("source-audio.json", { nativeAudioOffParameterSent: false, sourceProbes: state.sourceProbes, pictureAudioMuted: state.pictureAudioMuted ?? false });
}
function checkDialogueUsage(state: Checkpoint, value: Snapshot) {
  expect(state.dialogue).toHaveLength(3); expect(soundClips(value)).toHaveLength(3); expect(value.captions).toHaveLength(3);
  expect(value.captions!.map(caption => caption.text).sort()).toEqual(state.dialogue!.map(line => line.text).sort());
  for (const line of state.dialogue!) {
    const row = value.entities.find(entity => entity.id === line.shotId);
    expect(row?.properties?.notes).toBe(line.text); expect(row?.properties?.dialogueSpeakerId).toBe(line.speakerId);
    const source = Object.values(state.runs).find(run => run.modality === "speech" && run.targetId === line.shotId);
    expect(source?.body.goal).toBe(line.text); expect((source?.body.speech as { text?: string })?.text).toBe(line.text);
    const used = soundClips(value).filter(clip => clip.entityId === line.shotId); expect(used).toHaveLength(1);
    expect(source?.artifactRefs).toContain(`take:${used[0].takeId}`);
  }
}
async function preparePictureSound(page: Page, state: Checkpoint) {
  // The visible timeline opens before the domain assembly has finished saving.
  // Reconcile that original domain action; opening it is not a save receipt.
  await expect.poll(async () => {
    const value = await snapshot(page, state), pictures = pictureClips(value), sounds = soundClips(value);
    return { pictures: pictures.length, sounds: sounds.length, captions: value.captions?.length ?? 0,
      ready: [...pictures, ...sounds].every(clip => clip.kind === "media" && !!clip.takeId) };
  }, { timeout: 90_000, intervals: [500, 1000] }).toEqual({ pictures: 6, sounds: 3, captions: 3, ready: true });
  const before = await snapshot(page, state); expect(pictureClips(before)).toHaveLength(6); checkDialogueUsage(state, before);
  report("assembled-before-audio-policy.json", before);
  await probePictureSources(page, state, before);
  // H3 can return native audio. Prompting "no music" is not an audio control.
  // Suppress it on actual film usages through the real inspector, retaining TTS.
  // The brief allows only the three explicit dialogue usages. Set the initial
  // six picture volumes to zero even if a source happens to contain no audio,
  // so a later shot replacement preserves that same film-level intent.
  if (!state.pictureAudioMuted || pictureClips(before).some(clip => clip.volume !== 0)) {
    const timeline = await openTimeline(page);
    for (const clip of pictureClips(before)) {
      if ((await snapshot(page, state)).clips?.find(row => row.id === clip.id)?.volume === 0) continue;
      const usage = timeline.locator(`[data-timeline-usage="${clip.id}"]`); await usage.click(); await expect(usage).toHaveAttribute("aria-pressed", "true");
      const volume = timeline.getByRole("slider", { name: "音量", exact: true }); await expect(volume).toBeEnabled(); await expect(volume).toHaveValue(String(clip.volume));
      // Use the actual range's pointer commit after its selected usage is
      // visible. The earlier keyboard attempt changed the DOM without a save
      // in the full flow, although an isolated Home invocation did persist.
      const bounds = await volume.boundingBox(); if (!bounds) throw new Error(`Original picture volume control ${clip.id} is not visible.`);
      await volume.click({ position: { x: 1, y: bounds.height / 2 } }); await expect(volume).toHaveValue("0");
      await expect.poll(async () => (await snapshot(page, state)).clips?.find(row => row.id === clip.id)?.volume).toBe(0);
    }
    state.pictureAudioMuted = true; save(state);
    const after = await snapshot(page, state); expect(pictureClips(after).every(clip => clip.volume === 0)).toBe(true);
    expect(soundClips(after)).toEqual(soundClips(before)); expect(after.captions).toEqual(before.captions); checkDialogueUsage(state, after);
  }
  report("source-audio.json", { nativeAudioOffParameterSent: false, sourceProbes: state.sourceProbes, pictureAudioMuted: state.pictureAudioMuted ?? false, independentDialogueCount: state.dialogue!.length });
}
async function exportVersion(page: Page, state: Checkpoint, version: "1" | "2") {
  if (state.exports[version]?.mp4 && state.exports[version]?.srt && existsSync(state.exports[version].mp4!) && existsSync(state.exports[version].srt!)) return;
  const timeline = await openTimeline(page); await timeline.getByRole("button", { name: "校验", exact: true }).click(); await timeline.getByRole("button", { name: "导出", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "成片导出", exact: true }); await expect(dialog).toBeVisible(); state.currentExport = version; save(state);
  if (!state.exports[version]) {
    const start = version === "1" ? "开始导出MP4" : "导出当前剪辑的新版本";
    await dialog.getByRole("button", { name: start, exact: true }).click();
    await expect.poll(() => !!state.exports[version]).toBe(true);
    await expect.poll(() => !!state.exports[version].postSettledAt, { timeout: 120_000 }).toBe(true);
  } else if (await dialog.getByRole("button", { name: "核对原导出", exact: true }).count()) await dialog.getByRole("button", { name: "核对原导出", exact: true }).click();
  const original = state.exports[version];
  await expect.poll(async () => {
    // The POST receipt and registration may become visible on different reads.
    // A 404 keeps the original identity pending; it never creates another job.
    const response = await page.request.get(`/api/v1/projects/${state.projectId}/render/${original.id}`, { maxRetries: 0 });
    if (response.status() === 404) return "original-not-visible-yet";
    if (!response.ok()) throw new Error(`Original export ${original.id} GET HTTP ${response.status()}; no replacement export was sent.`);
    const receipt = await response.json() as Record<string, unknown>;
    if (receipt.id !== original.id) throw new Error("Original export receipt mismatch.");
    original.status = String(receipt.status); original.receipt = receipt; save(state);
    if (["failed", "cancelled"].includes(original.status)) throw new Error(`Original export ${original.id} ${original.status}; no new export was sent.`);
    return original.status;
  }, { timeout: 1_800_000, intervals: [3000, 5000, 10000] }).toBe("succeeded");
  await expect(dialog.getByRole("status")).toHaveText("成片已完成，文件已核验", { timeout: 120_000 });
  const event = page.waitForEvent("download"); await dialog.getByRole("button", { name: "下载MP4", exact: true }).click();
  const filename = resolve(directory, `point-light-v${version}.mp4`); await (await event).saveAs(filename);
  const probe = JSON.parse(execFileSync("ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", filename], { windowsHide: true, encoding: "utf8" }));
  expect(Number(probe.format.duration)).toBeGreaterThanOrEqual(29.95); expect(Number(probe.format.duration)).toBeLessThanOrEqual(30.05);
  expect(probe.streams.find((s: { codec_type: string }) => s.codec_type === "video")).toMatchObject({ codec_name: "h264", width: 1920, height: 1080 }); expect(probe.streams.find((s: { codec_type: string }) => s.codec_type === "audio")).toMatchObject({ codec_name: "aac" });
  original.mp4 = filename; save(state); report(`export-v${version}.json`, { actualSuppliers: true, originalExportId: original.id, sha256: hash(await readFile(filename)), probe, preparedPlan: original.preparedPlan }); report(`render-receipt-v${version}.json`, original.receipt);
  const subtitle = page.waitForEvent("download"); await dialog.getByRole("button", { name: "下载本版字幕SRT", exact: true }).click();
  const srtFile = resolve(directory, `point-light-v${version}.srt`); await (await subtitle).saveAs(srtFile);
  const srt = await readFile(srtFile, "utf8"); expect(srt.match(/\d{2}:\d{2}:\d{2},\d{3} --> /g)).toHaveLength(3);
  for (const line of state.dialogue ?? []) expect(srt).toContain(line.text);
  const sourceDialogue = state.dialogue!.map(line => line.text).join("\n");
  expect(srt.replace(/\r/g, "").split(/\n\n+/).filter(cue => cue.trim()).map(cue => cue.split("\n").slice(2).join("\n")).join("\n").trim()).toBe(sourceDialogue);
  original.srt = srtFile; save(state); await saveBrowser(page);
  const player = dialog.getByLabel("播放导出成片", { exact: true }); await expect(player).toBeVisible();
  await expect.poll(() => player.evaluate((element: HTMLVideoElement) => element.readyState), { timeout: 60_000 }).toBeGreaterThanOrEqual(2);
  await player.click();
  await player.evaluate(async (element: HTMLVideoElement) => { element.pause(); element.currentTime = 6.5; await element.play(); });
  await expect.poll(() => player.evaluate((element: HTMLVideoElement) => ({ advancing: element.currentTime > 6.8, paused: element.paused, error: element.error?.code ?? null })), { timeout: 15_000 }).toEqual({ advancing: true, paused: false, error: null });
  const playback = await player.evaluate((element: HTMLVideoElement) => ({ currentTime: element.currentTime, duration: element.duration, readyState: element.readyState, paused: element.paused, error: element.error?.code ?? null }));
  report(`browser-playback-v${version}.json`, { originalExportId: original.id, actualMediaPlayback: true, ...playback });
  await player.evaluate((element: HTMLVideoElement) => { element.pause(); element.currentTime = 6.5; });
  await expect.poll(() => player.evaluate((element: HTMLVideoElement) => !element.seeking && Math.abs(element.currentTime - 6.5) < 0.1)).toBe(true);
  await page.screenshot({ path: resolve(directory, `export-v${version}.png`), fullPage: true }); await page.keyboard.press("Escape");
}
async function archiveFinalProject(page: Page, state: Checkpoint) {
  const final = await snapshot(page, state), filename = resolve(directory, "project-final.zip");
  if (!state.archive?.verified || !existsSync(filename)) {
    const response = await page.request.get(`/api/v1/projects/${state.projectId}/export?format=zip&branchId=${state.branchId}`, { maxRetries: 0, maxRedirects: 0, timeout: 180_000 });
    if (!response.ok() || !response.headers()["content-type"]?.startsWith("application/zip")) throw new Error(`Editable project archive HTTP ${response.status()}; preserve original project and completed exports.`);
    const bytes = await response.body(), fd = openSync(filename, "w", 0o600);
    try { writeFileSync(fd, bytes); fsyncSync(fd); } finally { closeSync(fd); }
  }
  // Inspect without extracting. Reading each entry checks ZIP CRC; the embedded
  // manifest is checked against actual bytes, not merely trusted as a listing.
  const inspect = String.raw`import hashlib,json,sys,zipfile
from pathlib import PurePosixPath
with zipfile.ZipFile(sys.argv[1]) as archive:
    names=archive.namelist()
    assert len(names)==len(set(names)), 'duplicate ZIP entry'
    inventory=[]; by_path={}; docs={}
    forbidden=[]
    blocked={'apikey','api_key','authorization','password','passwordhash','csrfToken'.lower(),'accesstoken','refreshtoken','sessiontoken'}
    def scan(value,path):
        if isinstance(value,dict):
            for key,item in value.items():
                if key.lower() in blocked: forbidden.append(path+'/'+key)
                scan(item,path+'/'+key)
        elif isinstance(value,list):
            for index,item in enumerate(value): scan(item,path+'/'+str(index))
    for info in archive.infolist():
        assert not PurePosixPath(info.filename).is_absolute() and '..' not in PurePosixPath(info.filename).parts and '\\' not in info.filename, 'unsafe ZIP entry'
        digest=hashlib.sha256(); size=0
        with archive.open(info) as entry:
            while True:
                chunk=entry.read(1048576)
                if not chunk: break
                digest.update(chunk); size+=len(chunk)
        assert size==info.file_size, 'ZIP size mismatch'
        item={'path':info.filename,'size':size,'sha256':digest.hexdigest(),'crc32':format(info.CRC,'08x')}
        inventory.append(item); by_path[info.filename]=item
        if info.filename in ('project.orafo.json','manifest.json','audit.json'):
            assert info.file_size<=33554432, 'archive JSON too large'
            docs[info.filename]=json.loads(archive.read(info.filename)); scan(docs[info.filename],info.filename)
    project=docs['project.orafo.json']; manifest=docs['manifest.json']
    assert manifest['schemaVersion']==1 and manifest['product']=='ORAFO', 'unknown project manifest'
    for asset in manifest['assets']:
        actual=by_path[asset['path']]
        assert actual['size']==asset['size'] and actual['sha256']==asset['sha256'], 'original asset checksum mismatch'
    assert {asset['id'] for asset in manifest['assets']}=={asset['id'] for asset in project['assets']}, 'manifest project assets mismatch'
    assert {take['assetId'] for take in project['takes']} <= {asset['id'] for asset in manifest['assets']}, 'take original asset missing'
    print(json.dumps({'manifest':manifest,'snapshot':project,'inventory':inventory,'forbiddenCredentialPaths':forbidden}))
`;
  const inspected = JSON.parse(execFileSync("python", ["-c", inspect, filename], { windowsHide: true, encoding: "utf8", timeout: 180_000, maxBuffer: 40 * 1024 * 1024 })) as { manifest: { projectId: string; branchId: string; revision: number; assets: unknown[] }; snapshot: Snapshot & { referenceBindings?: unknown[] }; inventory: { path: string; size: number; sha256: string }[]; forbiddenCredentialPaths: string[] };
  expect(inspected.forbiddenCredentialPaths).toEqual([]); expect(inspected.manifest.projectId).toBe(state.projectId); expect(inspected.manifest.branchId).toBe(state.branchId); expect(inspected.snapshot.project.id).toBe(state.projectId); expect(inspected.snapshot.project.branchId).toBe(state.branchId);
  const ordered = (rows: unknown) => Array.isArray(rows) ? [...rows].sort((a, b) => String((a as { id?: string }).id).localeCompare(String((b as { id?: string }).id))) : rows;
  for (const field of ["entities", "takes", "relations", "clips", "captions", "tracks", "referenceBindings"] as const) expect(ordered((inspected.snapshot as unknown as Record<string, unknown>)[field])).toEqual(ordered((final as unknown as Record<string, unknown>)[field]));
  const inventory = resolve(directory, "project-final.inventory.json"), bytes = await readFile(filename);
  state.archive = { path: filename, sha256: hash(bytes), size: bytes.length, inventory, verified: true }; save(state);
  atomicJSON(inventory, { ...state.archive, projectId: state.projectId, branchId: state.branchId, manifest: inspected.manifest, entries: inspected.inventory, credentialFieldScan: "passed", originalAssetBytes: "hash-and-size-verified", graph: "final entities/takes/relations/bindings/tracks/clips/captions verified", restoreJobHistory: false, note: "Editable project and original media archive; original media_exports jobs/fixed plans/reports are not restored by ZIP import. The two render receipts, prepared plans, MP4s and SRTs are delivered beside this archive; clean-database import was not executed by this runner." });
}

test("live 一句话30秒漫剧、真实文件、仅第三镜重做；原身份可恢复", async ({ page }) => {
  mkdirSync(directory, { recursive: true }); mkdirSync(privateDir, { recursive: true }); const state = checkpoint(); save(state);
  await installPaidGuard(page, state);
  try {
    await signIn(page);
    if (!state.projectId) {
      if (state.creationAttempt) throw new Error("Creation receipt is unknown. Recover the original project; this runner will not create another one.");
      state.currentPhase = "plan"; save(state); await page.getByLabel("你的创作想法").fill(idea);
      await expect(page.getByText("将开始30 秒短剧")).toBeVisible(); await page.getByRole("button", { name: "开始创作", exact: true }).click();
      await expect.poll(() => state.projectId).toBeTruthy();
    } else await page.goto(`/#editor/${state.projectId}`);
    // Project creation is acknowledged before commitNew starts its async text
    // request. Do not let an empty ledger look like a completed original plan.
    await expect.poll(() => Object.values(state.runs).filter(run => run.modality === "text").length, { timeout: 120_000 }).toBeGreaterThanOrEqual(1);
    await explicitlyReplaceConfirmedPlan(page, state);
    await reconcile(page, state);
    // The explicit new-plan action runs inside the production modal. Leave it
    // open and use that real UI instead of clicking a covered workspace tab.
    if (!await page.getByRole("dialog", { name: "短剧制作", exact: true }).count()) await page.getByRole("tab", { name: "工作流", exact: true }).click();
    // A completed original text Run may outlive the first browser's 60s wait.
    // Recover through the product's GET-only journal entry, never another plan.
    const filled = async () => shots(await snapshot(page, state)).filter(shot => !!String(shot.content ?? "").trim()).length;
    if (await filled() !== 6) {
      await expect.poll(filled, { timeout: 5000 }).toBe(6).catch(async () => {
        const original = await openProduction(page);
        const recover = original.getByRole("button", { name: "核对原文字方案", exact: true });
        // The product discovers saved owner-scoped jobs during async reload.
        await expect(recover).toBeVisible({ timeout: 60_000 }); await expect(recover).toBeEnabled();
        await recover.click();
      });
    }
    await expect.poll(async () => shots(await snapshot(page, state)).filter(shot => !!String(shot.content ?? "").trim()).length, { timeout: 180_000 }).toBe(6);
    const planned = await snapshot(page, state), planShots = shots(planned); expect(planShots).toHaveLength(6);
    const characters = planned.entities.filter(e => e.type === "character"), scenes = planned.entities.filter(e => e.type === "location");
    expect(characters).toHaveLength(2); expect(scenes).toHaveLength(2);
    const description = (entity: Snapshot["entities"][number]) => `${entity.title} ${String(entity.content ?? "")}`;
    expect(characters.some(entity => /机器人/.test(description(entity)))).toBe(true); expect(characters.some(entity => /女孩|少女/.test(description(entity)))).toBe(true);
    expect(scenes.some(entity => /街/.test(description(entity)))).toBe(true); expect(scenes.some(entity => /门|廊/.test(description(entity)))).toBe(true);
    expect(planShots.map(shot => Number(shot.properties?.durationSeconds))).toEqual([5, 5, 5, 5, 5, 5]);
    for (const shot of planShots) {
      const refs = planned.relations.filter(ref => ref.targetId === shot.id && ["character_in_shot", "location_in_shot"].includes(ref.type));
      if (!refs.some(ref => ref.type === "location_in_shot") || new Set(refs.map(ref => ref.sourceId)).size > 3) throw new Error(`Original plan shot ${shot.id} lacks a scene or exceeds the real three-reference model limit; inspect its plan before spending image budget.`);
    }
    const dialogue = planShots.filter(shot => typeof shot.properties?.notes === "string" && shot.properties.notes.trim()).map(shot => {
      const speaker = characters.find(character => character.id === shot.properties?.dialogueSpeakerId);
      if (!speaker || !planned.relations.some(ref => ref.type === "character_in_shot" && ref.targetId === shot.id && ref.sourceId === speaker.id)) throw new Error(`Original plan dialogue ${shot.id} lacks a real in-shot speaker.`);
      return { shotId: shot.id, text: String(shot.properties!.notes), speakerId: speaker.id, speaker: speaker.title };
    });
    expect(dialogue).toHaveLength(3);
    if (state.dialogue) expect(dialogue).toEqual(state.dialogue); else state.dialogue = dialogue;
    state.thirdId ??= planShots[2].id; state.thirdOriginalPrompt ??= String(planShots[2].content); state.phases.plan = true; save(state); report("planned.json", planned);
    await productionStage(page, state, "reference", "人物与场景", [...characters, ...scenes].map(e => e.id));
    await productionStage(page, state, "keyframe", "逐镜首帧", planShots.map(e => e.id));
    if (await creativeReviewGate(page, state, "keyframe")) return;
    await productionStage(page, state, "video", "视频片段", planShots.map(e => e.id));
    if (await creativeReviewGate(page, state, "video")) return;
    await productionStage(page, state, "speech", "逐句配音", planShots.filter(e => !!e.properties?.notes).map(e => e.id));
    await openTimeline(page); await preparePictureSound(page, state); await exportVersion(page, state, "1");
    state.firstSnapshot ??= await snapshot(page, state); save(state);
    if (!state.thirdReplaced) {
      const first = state.firstSnapshot, thirdId = state.thirdId!;
      await (await openTimeline(page)).getByRole("button", { name: "关闭", exact: true }).click();
      let dialog = await openProduction(page); await stage(dialog, "视频片段");
      if (!state.redoPromptSaved) {
        await dialog.locator(`[data-film-item="${thirdId}"]`).getByRole("button", { name: "定位节点", exact: true }).click();
        await expect(dialog).toHaveCount(0);
        const selected = page.locator(`article.free-node[data-node="${thirdId}"]`), field = page.getByRole("textbox", { name: "当前节点描述", exact: true });
        await expect(selected).toHaveClass(/free-node-selected/); await expect(page.locator("article.free-node.free-node-selected")).toHaveCount(1);
        await expect(page.locator(".node-prompt header > strong")).toHaveText(planShots[2].title); await expect(field).toHaveValue(state.thirdOriginalPrompt!);
        report("third-focus.json", { nodeId: await selected.getAttribute("data-node"), title: await page.locator(".node-prompt header > strong").textContent(), value: await field.inputValue() });
        const before = (await snapshot(page, state)).entities.find(entity => entity.id === thirdId)!;
        const movement = page.getByRole("button", { name: "镜头运动", exact: true }); await expect(movement).toHaveText(String(before.properties?.movement ?? "固定镜头")); await movement.click();
        await page.getByRole("menuitem", { name: "按描述", exact: true }).click(); await expect(movement).toHaveText("按描述");
        await field.fill(`${state.thirdOriginalPrompt} 仅将运镜改为缓慢同侧横移，保持原首帧、人物动作、行进方向、五秒与其他镜头。`); await page.keyboard.press("Control+s");
        await expect.poll(async () => String((await snapshot(page, state)).entities.find(e => e.id === thirdId)?.content ?? "")).toContain("缓慢同侧横移");
        await expect.poll(async () => (await snapshot(page, state)).entities.find(entity => entity.id === thirdId)?.properties?.movement).toBe("按描述"); state.redoPromptSaved = true; save(state);
      }
      state.currentPhase = "redo"; save(state); dialog = await openProduction(page); await stage(dialog, "视频片段"); await reconcile(page, state);
      if (!Object.values(state.runs).some(run => run.phase === "redo")) {
        const row = dialog.locator(`[data-film-item="${thirdId}"]`); await row.getByRole("checkbox").check(); await dialog.getByRole("button", { name: "只重做所选1项", exact: true }).click(); await dialog.getByRole("region", { name: "确认制作数量" }).getByRole("button", { name: "确认本批制作", exact: true }).click();
        await expect.poll(() => Object.values(state.runs).filter(run => run.phase === "redo").length).toBe(1);
      }
      await reconcile(page, state); await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
      const redoRun = Object.values(state.runs).find(run => run.phase === "redo")!; expect(redoRun.targetId).toBe(thirdId);
      const originalVideo = Object.values(state.runs).find(run => run.phase === "video" && run.targetId === thirdId)!;
      expect(originalVideo.frozenInputs).toHaveLength(1); expect(redoRun.frozenInputs).toHaveLength(1); expect(originalVideo.frozenInputs![0].sha256).toMatch(/^[a-f0-9]{64}$/);
      expect(redoRun.frozenInputs?.map(ref => ({ bindingId: ref.bindingId, takeId: ref.takeId, assetId: ref.assetId, sha256: ref.sha256 }))).toEqual(originalVideo.frozenInputs?.map(ref => ({ bindingId: ref.bindingId, takeId: ref.takeId, assetId: ref.assetId, sha256: ref.sha256 })));
      const takeId = redoRun.artifactRefs?.find(ref => ref.startsWith("take:"))?.slice(5); if (!takeId) throw new Error(`Original redo Run ${redoRun.id} has no attached Take; never regenerate it.`);
      if (!(await snapshot(page, state)).takes.find(take => take.id === takeId)?.selected) {
        await dialog.locator(`[data-film-item="${thirdId}"]`).getByRole("radio", { name: new RegExp(`${takeId}$`) }).check(); await dialog.getByRole("button", { name: "采用所选候选", exact: true }).click(); await expect(dialog.getByRole("status").filter({ hasText: "已明确采用1项" })).toBeVisible();
      }
      await expect.poll(async () => (await snapshot(page, state)).takes.find(take => take.id === takeId)?.selected, { timeout: 30_000, intervals: [500, 1000] }).toBe(true);
      await expect(dialog.getByRole("button", { name: /^视频片段 / })).toContainText("6/6");
      await dialog.getByRole("button", { name: "进入时间线与导出", exact: true }).click(); const timeline = await openTimeline(page);
      const originalClip = first.clips!.find(clip => clip.entityId === thirdId && first.tracks!.some(track => track.id === clip.trackId && track.kind === "video"))!; if (!originalClip) throw new Error("Original third usage is missing."); state.firstClipId = originalClip.id; save(state);
      const beforeReplace = await snapshot(page, state);
      if (beforeReplace.clips!.find(clip => clip.id === originalClip.id)?.takeId !== takeId) {
        const usage = timeline.locator(`[data-timeline-usage="${originalClip.id}"]`); await usage.click(); await expect(usage).toHaveAttribute("aria-pressed", "true");
        const replacement = timeline.locator(`[data-replacement-take="${takeId}"]`); await expect(replacement).toHaveCount(1); await replacement.getByRole("button", { name: "换成这条候选", exact: true }).click();
      }
      await expect.poll(async () => (await snapshot(page, state)).clips?.find(clip => clip.id === originalClip.id)?.takeId, { timeout: 30_000, intervals: [500, 1000] }).toBe(takeId);
      const replaced = await snapshot(page, state); expect(replaced.clips!.find(clip => clip.id === originalClip.id)?.takeId).toBe(takeId);
      const nextClip = replaced.clips!.find(clip => clip.id === originalClip.id)!;
      const preserved = (clip: typeof originalClip) => { const { revision: _revision, takeId: _takeId, ...rest } = clip; return rest; };
      expect(preserved(nextClip)).toEqual(preserved(originalClip));
      const others = (s: Snapshot) => s.clips!.filter(clip => clip.id !== originalClip.id).sort((a, b) => a.id.localeCompare(b.id)); expect(others(replaced)).toEqual(others(first)); expect(replaced.captions).toEqual(first.captions);
      expect(pictureClips(replaced).filter(clip => clip.id !== originalClip.id)).toHaveLength(5); expect(soundClips(replaced)).toHaveLength(3); expect(replaced.captions).toHaveLength(3);
      const originalAssets = new Set(first.assets.map(asset => asset.id)), sortRows = <T extends { id: string }>(rows: T[]) => [...rows].sort((a, b) => a.id.localeCompare(b.id));
      const originalTakes = new Set(first.takes.map(take => take.id)), originalEntities = new Set(first.entities.map(entity => entity.id));
      expect(sortRows(replaced.takes.filter(take => originalTakes.has(take.id) && take.entityId !== thirdId))).toEqual(sortRows(first.takes.filter(take => take.entityId !== thirdId)));
      expect(sortRows(replaced.assets.filter(asset => originalAssets.has(asset.id)))).toEqual(sortRows(first.assets));
      expect(sortRows(replaced.entities.filter(entity => originalEntities.has(entity.id) && entity.id !== thirdId))).toEqual(sortRows(first.entities.filter(entity => entity.id !== thirdId)));
      // Checkpoint v1 was captured before its first export on this acceptance.
      // Permit only that already-verified export's exact registered artifact;
      // all original rows remain byte-equal and unrelated additions fail.
      const firstExport = state.exports["1"], exportedAssetId = String(firstExport.receipt?.assetId ?? "");
      const exportReport = firstExport.receipt?.report as { output?: { sha256?: string; size?: number } } | undefined;
      const newOtherTakes = replaced.takes.filter(take => !originalTakes.has(take.id) && take.entityId !== thirdId);
      const exportAlreadyInBaseline = originalAssets.has(exportedAssetId);
      expect(newOtherTakes).toHaveLength(exportAlreadyInBaseline ? 0 : 1);
      const registeredExportTake = newOtherTakes[0];
      if (registeredExportTake) {
        expect(registeredExportTake.assetId).toBe(exportedAssetId); expect(registeredExportTake.selected).toBe(false);
        expect(registeredExportTake.provenance).toMatchObject({ operationId: `media-export:${firstExport.id}`, sha256: exportReport?.output?.sha256 });
        const exportEntity = replaced.entities.find(entity => entity.id === registeredExportTake.entityId)!;
        expect(exportEntity.type).toBe("video"); expect(exportEntity.title).toBe(registeredExportTake.label);
        expect(replaced.entities.filter(entity => !originalEntities.has(entity.id) && entity.id !== thirdId).map(entity => entity.id)).toEqual([registeredExportTake.entityId]);
        const exportAsset = replaced.assets.find(asset => asset.id === exportedAssetId)! as Snapshot["assets"][number] & { sha256?: string; size?: number };
        expect(exportAsset.sha256).toBe(exportReport?.output?.sha256); expect(exportAsset.size).toBe(exportReport?.output?.size);
      } else expect(replaced.entities.filter(entity => !originalEntities.has(entity.id) && entity.id !== thirdId)).toHaveLength(0);
      expect(replaced.takes.filter(take => !originalTakes.has(take.id) && take.entityId === thirdId).map(take => take.id)).toEqual([takeId]);
      const redoAssetId = replaced.takes.find(take => take.id === takeId)!.assetId;
      expect(replaced.assets.filter(asset => !originalAssets.has(asset.id)).map(asset => asset.id).sort()).toEqual([...new Set([redoAssetId, ...(exportAlreadyInBaseline ? [] : [exportedAssetId])])].sort());
      expect(sortRows(replaced.relations)).toEqual(sortRows(first.relations)); expect(sortRows(replaced.tracks ?? [])).toEqual(sortRows(first.tracks ?? []));
      report("only-third-diff.json", { evidence: "actual persisted authenticated snapshots after takeId poll", thirdId, clipId: originalClip.id, originalClip, replacedClip: nextClip, unchangedPictures: pictureClips(replaced).filter(clip => clip.id !== originalClip.id), unchangedAudio: soundClips(replaced), unchangedCaptions: replaced.captions, unchangedOriginalAssetIds: [...originalAssets], allowedExistingV1ExportArtifact: registeredExportTake ? { exportId: firstExport.id, entityId: registeredExportTake.entityId, takeId: registeredExportTake.id, assetId: exportedAssetId } : null });
      await probePictureSources(page, state, replaced); checkDialogueUsage(state, replaced);
      // The new source may contain native audio; only its take changes. The
      // already-muted usage keeps the same zero volume through replacement.
      expect(state.pictureAudioMuted).toBe(true); expect(nextClip.volume).toBe(0);
      state.thirdReplaced = true; state.phases.redo = true; save(state); report("replaced.json", replaced);
    }
    await exportVersion(page, state, "2"); expect(Object.values(state.runs).filter(run => run.modality === "image")).toHaveLength(10); expect(Object.values(state.runs).filter(run => run.modality === "video")).toHaveLength(7); expect(Object.values(state.runs).filter(run => run.modality === "speech")).toHaveLength(3);
    await archiveFinalProject(page, state); state.completed = true; delete state.lastError; save(state);
    report("report.json", { status: "technical-and-domain-checks-passed", actualSuppliers: true, brief: idea, projectId: state.projectId, thirdId: state.thirdId, counts: { images: 10, videos: 7, speech: 3 }, dialogue: state.dialogue, nativeSourceAudio: state.sourceProbes, pictureAudioMuted: state.pictureAudioMuted ?? false, usage: await json(page, `/runtime/usage?projectId=${state.projectId}`), files: state.exports, editableProjectArchive: state.archive, qualityReview: "Task owner must inspect actual visuals, motion, pronunciation and continuity; file/identity assertions alone do not prove creative quality." });
  } catch (error) { state.lastError = error instanceof Error ? error.message : "Live acceptance stopped"; save(state); throw error; }
  finally { await saveBrowser(page).catch(() => undefined); report("run-journal.json", { projectId: state.projectId, branchId: state.branchId, phases: state.phases, runs: Object.values(state.runs).map(({ body: _body, ...entry }) => entry), exports: state.exports, completed: state.completed ?? false, lastError: state.lastError }); }
});
