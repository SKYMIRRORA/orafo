import { z } from "zod";
import { canvasAgentActionsFromRun, canvasMediaObservationsFromRun, type CanvasImageGenerationAction, type CanvasMediaObservation } from "./canvas-agent-actions";
import { readCanvasGeneration, type CanvasGenerationResult } from "./canvas-agent-generation";
import { canvasToolProgressFromRun, type CanvasToolProgress } from "./canvas-assistant";
import { getRun, listRuns, TERMINAL_STATES, type RunRow } from "./runtime";
import type { RecoveredTextTaskRecord, TextTaskHistoryEntry, TextTaskRecord, TextTaskServerObservation } from "./text-task-history";

type Scope = { projectId: string; branchId: string; targetObjectId: string };
type Dependencies = {
  listRuns: (projectId: string, branchId: string) => Promise<RunRow[]>;
  getRun: (id: string) => Promise<RunRow>;
  readGeneration: (action: CanvasImageGenerationAction) => Promise<CanvasGenerationResult>;
};
export type CanvasRecoveredReceipt = { state: "submitted" | "unknown"; runId: string };
export type CanvasRecoveryStamp = { projectId: string; branchId?: string; targetObjectId: string; epoch: number };
export function sameCanvasRecoveryStamp(expected: CanvasRecoveryStamp, current: CanvasRecoveryStamp): boolean {
  return expected.epoch === current.epoch && expected.projectId === current.projectId && expected.branchId === current.branchId && expected.targetObjectId === current.targetObjectId;
}

/** No delayed child read may publish a receipt into a newer task or selection. */
export async function recoverCanvasGenerationReceipt(action: CanvasImageGenerationAction, readGeneration: Dependencies["readGeneration"] = readCanvasGeneration, isCurrent: () => boolean = () => true): Promise<CanvasRecoveredReceipt | null> {
  if (!isCurrent()) return null;
  let receipt: CanvasGenerationResult | undefined;
  try { receipt = await readGeneration(action); } catch { /* Keep the fixed child unknown. */ }
  if (!isCurrent()) return null;
  return { state: receipt?.state === "submitted" && receipt.runId === action.childRunId && receipt.run?.id === action.childRunId ? "submitted" : "unknown", runId: action.childRunId };
}
export type CanvasNodeRecovery = {
  records: RecoveredTextTaskRecord[];
  actions: CanvasImageGenerationAction[];
  observations: CanvasMediaObservation[];
  receipts: Record<string, CanvasRecoveredReceipt>;
  progress?: CanvasToolProgress;
};

const uuid = z.string().uuid();
const parentSchema = z.object({
  id: uuid, modality: z.literal("text"), mode: z.literal("discuss"),
  goal: z.string().min(1).max(4000), createdAt: z.string(), updatedAt: z.string(), state: z.string().regex(/^[a-z][a-z0-9_]{0,63}$/),
  scope: z.object({ projectId: uuid, branchId: uuid, objectIds: z.array(uuid).length(1) }).passthrough(),
  canvasAgent: z.object({ schemaVersion: z.union([z.literal(1), z.literal(2)]), mode: z.enum(["general", "screenwriter", "director"]) }).passthrough(),
}).passthrough();

function parentRecord(raw: unknown, scope: Scope): RecoveredTextTaskRecord | null {
  const parsed = parentSchema.safeParse(raw);
  if (!parsed.success) return null;
  const run = parsed.data, createdAt = Date.parse(run.createdAt), serverUpdatedAt = Date.parse(run.updatedAt);
  if (run.scope.projectId !== scope.projectId || run.scope.branchId !== scope.branchId || run.scope.objectIds[0] !== scope.targetObjectId || !run.goal.trim() || !Number.isFinite(createdAt) || createdAt <= 0 || !Number.isFinite(serverUpdatedAt)) return null;
  return { runId: run.id, projectId: scope.projectId, cardId: scope.targetObjectId, kind: "node", instruction: run.goal, mode: run.canvasAgent.mode, createdAt, state: run.state, recoveredFromServer: true, serverUpdatedAt };
}

/** Discovery uses the authenticated, author-filtered server listing. Every
 * action must then come from GET of that exact original parent, never the list,
 * a model reply, or a browser cache. Recovery never confirms a proposal. */
export async function recoverCanvasNodeHistory(scope: Scope, overrides: Partial<Dependencies> = {}): Promise<CanvasNodeRecovery> {
  if (![scope.projectId, scope.branchId, scope.targetObjectId].every(value => uuid.safeParse(value).success)) throw new Error("原任务范围无法核对");
  const dependencies = { listRuns, getRun, readGeneration: readCanvasGeneration, ...overrides };
  const listed = await dependencies.listRuns(scope.projectId, scope.branchId);
  const parents = listed.flatMap(run => { const record = parentRecord(run, scope); return record ? [{ run, record }] : []; })
    .sort((a, b) => b.record.createdAt - a.record.createdAt || a.record.runId.localeCompare(b.record.runId)).slice(0, 60);
  const result: CanvasNodeRecovery = { records: [], actions: [], observations: [], receipts: {} };
  const seen = new Set<string>();
  for (let offset = 0; offset < parents.length; offset += 4) {
    const originals = await Promise.all(parents.slice(offset, offset + 4).map(async ({ run: listedParent, record: listedRecord }) => {
      try {
        const run = await dependencies.getRun(listedRecord.runId), record = parentRecord(run, scope);
        const listedBinding = parentSchema.parse(listedParent).canvasAgent;
        const currentBinding = parentSchema.safeParse(run);
        if (!record || record.runId !== listedRecord.runId || !currentBinding.success || currentBinding.data.canvasAgent.schemaVersion !== listedBinding.schemaVersion || record.mode !== listedRecord.mode) return null;
        return { run, record };
      } catch { return null; }
    }));
    if (originals.some(original => original === null)) throw new Error("原任务列表与回读尚未完整核对，请保留原记录稍后刷新");
    for (const original of originals) {
      if (!original || seen.has(original.record.runId)) continue;
      seen.add(original.record.runId);
      result.records.push(original.record);
      result.progress ??= canvasToolProgressFromRun(original.run) ?? undefined;
      const actions = canvasAgentActionsFromRun(original.run).filter((action): action is CanvasImageGenerationAction => action.kind === "image_generation");
      for (const action of actions) {
        if (result.actions.some(existing => existing.id === action.id)) continue;
        // A restored card is closed to confirmation even while its GET fails.
        result.receipts[action.id] = { state: "unknown", runId: action.childRunId };
        result.receipts[action.id] = (await recoverCanvasGenerationReceipt(action, dependencies.readGeneration))!;
        result.actions.push(action);
      }
      for (const observation of canvasMediaObservationsFromRun(original.run)) {
        if (!result.observations.some(existing => existing.assetId === observation.assetId && existing.kind === observation.kind)) result.observations.push(observation);
      }
    }
  }
  return result;
}

/** A server record may correct cached status, but cannot manufacture the old
 * source hash that is required to restore a reply for editing. */
export function mergeCanvasTaskHistory(local: TextTaskRecord[], recovered: RecoveredTextTaskRecord[], observations: TextTaskServerObservation[] = []): TextTaskHistoryEntry[] {
  const merged = new Map<string, TextTaskHistoryEntry>(local.map(task => [task.runId, task]));
  for (const server of recovered) {
    const observed = observations.find(value => value.runId === server.runId && value.projectId === server.projectId && value.cardId === server.cardId);
    const useObservation = observed && Number.isFinite(server.serverUpdatedAt) && (observed.serverUpdatedAt > server.serverUpdatedAt! || observed.serverUpdatedAt === server.serverUpdatedAt && !TERMINAL_STATES.includes(server.state) && TERMINAL_STATES.includes(observed.state));
    const current = useObservation ? { ...server, state: observed.state, serverUpdatedAt: observed.serverUpdatedAt, ...(observed.reply ? { reply: observed.reply } : {}) } : server;
    const previous = merged.get(server.runId);
    if (previous && !previous.recoveredFromServer && previous.projectId === server.projectId && previous.cardId === server.cardId && previous.kind === server.kind && previous.mode === server.mode && previous.instruction === server.instruction && /^[a-f0-9]{64}$/.test(previous.sourceHash ?? "")) {
      const { recoveredFromServer: _readOnly, serverUpdatedAt: _snapshot, ...data } = current;
      merged.set(server.runId, { ...data, sourceHash: previous.sourceHash! });
    } else merged.set(server.runId, current);
  }
  return [...merged.values()].sort((a, b) => b.createdAt - a.createdAt || a.runId.localeCompare(b.runId)).slice(0, 60);
}
