import { z } from "zod";
import { canvasAgentActionsFromRun, type CanvasImageGenerationAction } from "./canvas-agent-actions";
import { api, OrafoApiError, type Http } from "./http";
import type { RunRow } from "./runtime";

type Client = Pick<Http, "request">;
const uuid = z.string().uuid();
const hash = z.string().regex(/^[a-f0-9]{64}$/i);
const revision = z.number().int().min(1).max(Number.MAX_SAFE_INTEGER);
const safeCode = z.string().regex(/^[a-zA-Z][a-zA-Z0-9_]{0,79}$/);
const bindingSchema = z.object({
  schemaVersion: z.literal(1), parentRunId: uuid, proposalId: uuid, quoteToken: hash,
  targetRevision: revision, briefRevision: revision, modelConfigurationId: hash,
}).strict();
export type CanvasGenerationRun = RunRow & { canvasGeneration: z.infer<typeof bindingSchema> };
export type CanvasGenerationState = "submitting" | "submitted" | "unknown" | "rejected";
export type CanvasGenerationResult = { state: Exclude<CanvasGenerationState, "submitting"> | "not_sent"; runId: string; run?: CanvasGenerationRun; code?: string };

const journalSchema = z.object({
  version: z.literal(1), parentRunId: uuid, proposalId: uuid, childRunId: uuid,
  projectId: uuid, branchId: uuid, targetObjectId: uuid, quoteToken: hash,
  targetRevision: revision, briefRevision: revision, modelConfigurationId: hash,
  state: z.enum(["submitting", "submitted", "unknown", "rejected"]),
  updatedAt: z.number().int().min(1).max(Number.MAX_SAFE_INTEGER), code: safeCode.optional(),
}).strict();
export type CanvasGenerationJournal = z.infer<typeof journalSchema>;
const queues = new Map<string, Promise<void>>();

export class CanvasGenerationJournalError extends Error {
  readonly code = "CANVAS_GENERATION_JOURNAL_UNREADABLE";
  constructor() { super("原确认记录暂时无法核对，请保留原任务编号；没有重新生成。"); this.name = "CanvasGenerationJournalError"; }
}

function checkedAction(action: CanvasImageGenerationAction): CanvasImageGenerationAction {
  const parsed = action && canvasAgentActionsFromRun({
    id: action.parentRunId, modality: "text", canvasAgent: { schemaVersion: 2, mode: "general" },
    scope: { projectId: action.projectId, branchId: action.branchId, objectIds: [action.targetObjectId] }, canvasActions: [action],
  })[0];
  if (!parsed || parsed.kind !== "image_generation") throw new CanvasGenerationJournalError();
  return parsed;
}

function journalKey(action: CanvasImageGenerationAction): string {
  return `orafo:private:canvas-generation:v1:${action.projectId}:${action.branchId}:${action.targetObjectId}:${action.parentRunId}:${action.id}`;
}

function identity(action: CanvasImageGenerationAction) {
  return {
    parentRunId: action.parentRunId, proposalId: action.id, childRunId: action.childRunId,
    projectId: action.projectId, branchId: action.branchId, targetObjectId: action.targetObjectId,
    quoteToken: action.quoteToken, targetRevision: action.targetRevision, briefRevision: action.briefRevision,
    modelConfigurationId: action.modelConfigurationId,
  };
}

/** Browser records contain only stable identities and hashes. A corrupt or
 * inaccessible record is never treated as permission to send another POST. */
export function canvasGenerationJournal(action: CanvasImageGenerationAction): CanvasGenerationJournal | null {
  const original = checkedAction(action);
  try {
    const raw = globalThis.localStorage.getItem(journalKey(original));
    if (raw === null) return null;
    if (raw.length > 4000) throw new CanvasGenerationJournalError();
    const parsed = journalSchema.parse(JSON.parse(raw));
    const expected = identity(original);
    if (Object.entries(expected).some(([field, value]) => parsed[field as keyof typeof expected] !== value)) throw new CanvasGenerationJournalError();
    return parsed;
  } catch { throw new CanvasGenerationJournalError(); }
}

function writeJournal(action: CanvasImageGenerationAction, state: CanvasGenerationState, code?: string) {
  const record = journalSchema.parse({ version: 1, ...identity(action), state, updatedAt: Date.now(), ...(code ? { code } : {}) });
  const key = journalKey(action), raw = JSON.stringify(record);
  globalThis.localStorage.setItem(key, raw);
  if (globalThis.localStorage.getItem(key) !== raw) throw new CanvasGenerationJournalError();
}

function saveObserved(action: CanvasImageGenerationAction, result: CanvasGenerationResult) {
  // A submitted/unknown result may outlive a later storage failure. The durable
  // pre-POST submitting record still forces future calls into GET recovery.
  try { writeJournal(action, result.state === "not_sent" ? "rejected" : result.state, result.code); } catch { /* Retain the original pre-dispatch record. */ }
  return result;
}

async function locked<T>(action: CanvasImageGenerationAction, task: () => Promise<T>): Promise<T> {
  const key = journalKey(action), previous = queues.get(key) ?? Promise.resolve();
  let release!: () => void;
  const current = new Promise<void>(resolve => { release = resolve; });
  const tail = previous.catch(() => undefined).then(() => current);
  queues.set(key, tail);
  await previous.catch(() => undefined);
  try {
    return typeof navigator !== "undefined" && navigator.locks?.request
      ? await navigator.locks.request(key, async () => await task())
      : await task();
  } finally {
    release();
    if (queues.get(key) === tail) queues.delete(key);
  }
}

function matchingRun(action: CanvasImageGenerationAction, raw: unknown): CanvasGenerationRun | null {
  if (!raw || typeof raw !== "object") return null;
  const run = raw as CanvasGenerationRun;
  const binding = bindingSchema.safeParse(run.canvasGeneration);
  if (run.id !== action.childRunId || run.modality !== "image" || run.scope?.projectId !== action.projectId || run.scope.branchId !== action.branchId || !Array.isArray(run.scope.objectIds) || run.scope.objectIds.length !== 1 || run.scope.objectIds[0] !== action.targetObjectId || !binding.success) return null;
  if (binding.data.parentRunId !== action.parentRunId || binding.data.proposalId !== action.id || binding.data.quoteToken !== action.quoteToken || binding.data.targetRevision !== action.targetRevision || binding.data.briefRevision !== action.briefRevision || binding.data.modelConfigurationId !== action.modelConfigurationId) return null;
  if (typeof run.state !== "string" || !/^[a-z][a-z0-9_]{0,63}$/.test(run.state)) return null;
  return run;
}

function codeOf(error: unknown, fallback: string): string {
  return error instanceof OrafoApiError && safeCode.safeParse(error.code).success ? error.code : fallback;
}

function unknown(action: CanvasImageGenerationAction, code: string, run?: CanvasGenerationRun): CanvasGenerationResult {
  return { state: "unknown", runId: action.childRunId, code, ...(run ? { run } : {}) };
}

function observed(action: CanvasImageGenerationAction, raw: unknown): CanvasGenerationResult {
  const run = matchingRun(action, raw);
  if (!run) return unknown(action, "CANVAS_GENERATION_RECEIPT_MISMATCH");
  return run.state === "waiting_external" ? unknown(action, "PROVIDER_OUTCOME_UNKNOWN", run) : { state: "submitted", runId: action.childRunId, run };
}

async function readOriginal(action: CanvasImageGenerationAction, http: Client): Promise<CanvasGenerationResult> {
  try { return saveObserved(action, observed(action, await http.request<RunRow>("GET", `/runtime/runs/${encodeURIComponent(action.childRunId)}`))); }
  catch (error) {
    // A missing original Run is not evidence that confirmation was never
    // accepted. This path never grants a second dispatch.
    return saveObserved(action, unknown(action, codeOf(error, "CANVAS_GENERATION_READ_UNSETTLED")));
  }
}

/** Explicit recovery always reads the stable original child; even a 404 remains
 * unresolved and cannot turn a refreshed proposal into a new POST. */
export async function readCanvasGeneration(action: CanvasImageGenerationAction, http: Client = api): Promise<CanvasGenerationResult> {
  const original = checkedAction(action);
  return locked(original, async () => {
    // The server-derived action still permits reading its stable child when a
    // browser record is damaged. It never permits another confirmation POST.
    return readOriginal(original, http);
  });
}

/** The only dispatch path. Identity is saved and read back before the one POST.
 * Subsequent clicks, refreshes and unknown outcomes can only read that child. */
export async function confirmCanvasGeneration(action: CanvasImageGenerationAction, http: Client = api): Promise<CanvasGenerationResult> {
  const original = checkedAction(action);
  return locked(original, async () => {
    let prior: CanvasGenerationJournal | null;
    try { prior = canvasGenerationJournal(original); }
    catch { return unknown(original, "CANVAS_GENERATION_JOURNAL_UNREADABLE"); }
    if (prior?.state === "rejected") return { state: "rejected", runId: original.childRunId, ...(prior.code ? { code: prior.code } : {}) };
    if (prior) return readOriginal(original, http);
    try { writeJournal(original, "submitting"); }
    catch { return { state: "not_sent", runId: original.childRunId, code: "CANVAS_GENERATION_JOURNAL_UNWRITABLE" }; }
    try {
      const raw = await http.request<RunRow>("POST", `/runtime/canvas-agent/runs/${encodeURIComponent(original.parentRunId)}/confirm`, {
        id: original.childRunId, projectId: original.projectId, proposalId: original.id, quoteToken: original.quoteToken,
      });
      return saveObserved(original, observed(original, raw));
    } catch (error) {
      const code = codeOf(error, "CANVAS_GENERATION_CONFIRM_UNSETTLED");
      const ambiguous = !(error instanceof OrafoApiError) || error.status < 400 || error.status >= 500 || error.status === 408 || ["bad_response", "network", "PROVIDER_OUTCOME_UNKNOWN", "PROVIDER_RECONCILE_REQUIRED", "CANVAS_GENERATION_OUTCOME_UNKNOWN"].includes(error.code);
      return saveObserved(original, ambiguous ? unknown(original, code) : { state: "rejected", runId: original.childRunId, code });
    }
  });
}
