import { z } from "zod";
import type { Project, Shot, StoryCard } from "@/lib/studio";
import { api, OrafoApiError } from "./http";
import { getCapabilities, getRun, TERMINAL_STATES, type RunRow } from "./runtime";
import { noteHook } from "./agent-hooks";
import type { CreativeMode, ScriptTask } from "./script-assistant";
import { canvasAgentActionsFromRun, canvasMediaObservationsFromRun, type CanvasAgentAction, type CanvasMediaObservation } from "./canvas-agent-actions";
import type { NodeConversationBinding } from './node-conversation-history';

export type CanvasAssistantReply = { reply: string; proposal: { title: string; prompt: string } | null; issues: string[] };
export type CanvasToolProgress = z.infer<typeof canvasToolProgressSchema>;
export type CanvasAssistantInput = { project: Project; branchId?: string; nodeConversation?: NodeConversationBinding; stillCurrent?: () => boolean; cardId: string; instruction: string; mode: CreativeMode; task?: ScriptTask; signal: AbortSignal; resumeId?: string; onRunPrepared?: (runId: string) => void; onRunStarted?: (runId: string) => void; onRunRejected?: (runId: string) => void; onToolProgress?: (progress: CanvasToolProgress) => void; onActionProposals?: (actions: CanvasAgentAction[]) => void; onMediaObservations?: (observations: CanvasMediaObservation[]) => void };

const INVALID_REPLY = "助手返回的内容无法核对，节点没有改动，可以重试。";
const TEXT_UNAVAILABLE = "文字模型还没有配置，在 backend/.env.local 填好 ORAFO_TEXT_* 后重新运行 npm run dev。";
const TARGET_UNAVAILABLE = "请先选择一个已保存的角色、场景、分镜或图文节点后再对话。";
const CANCEL_FAILED = "取消没有发出，可以再试一次";
const UNKNOWN_RESULT = "模型没有明确回应，结果未知。为避免重复计费没有自动重试，请在文字创作记录中查询原任务。";
const RESUME_MISMATCH = "这条文字创作记录与当前节点不一致，已保留原稿。";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const WAIT_MS = 300_000;
const encoder = new TextEncoder();
const canvasAgentBindingSchema = z.object({
  schemaVersion: z.union([z.literal(1), z.literal(2)]),
  mode: z.enum(["general", "screenwriter", "director"]),
  task: z.enum(["original", "adaptation"]).optional(),
}).strict().refine(binding => binding.mode === "screenwriter" || binding.task === undefined);
type CanvasAgentRun = RunRow & { canvasAgent?: z.infer<typeof canvasAgentBindingSchema> };
const canvasToolProgressSchema = z.object({
  calls: z.array(z.object({
    step: z.number().int().min(1).max(6),
    name: z.enum(["canvas.tools.read", "canvas.capabilities.read", "canvas.project.read", "canvas.objects.list", "canvas.object.read", "canvas.relations.list", "canvas.assets.list", "canvas.asset.uses", "canvas.runs.list", "canvas.run.read", "canvas.image.inspect", "canvas.media.probe", "canvas.object.propose", "canvas.generation.quote", "canvas.generation.propose"]),
    label: z.string().min(1).max(120).refine(label => label.trim().length > 0),
    outcome: z.enum(["succeeded", "denied", "pending"]),
  }).strict()).max(48),
  completedSteps: z.number().int().min(0).max(6),
  visionAvailable: z.boolean(),
}).strict();

// The caller verifies the run's project, branch and target before displaying
// these persisted summaries. Missing or malformed observations stay absent.
export function canvasToolProgressFromRun(run: unknown): CanvasToolProgress | null {
  if (!run || typeof run !== "object") return null;
  const parsed = canvasToolProgressSchema.safeParse((run as { canvasToolProgress?: unknown }).canvasToolProgress);
  return parsed.success ? parsed.data : null;
}

export class CanvasAssistantError extends Error {
  constructor(message: string) { super(message); this.name = "CanvasAssistantError"; }
}

const replySchema = z.object({
  reply: z.string().trim().min(1).max(4000),
  proposal: z.object({ title: z.string().trim().min(1).max(120), prompt: z.string().max(24_000).refine((text) => text.trim().length > 0) }).strict().nullable(),
  issues: z.array(z.string().trim().min(1).max(500)).max(20),
}).strict();

export function parseCanvasReply(raw: string): CanvasAssistantReply {
  try {
    if (typeof raw !== "string" || encoder.encode(raw).length > 128_000) throw new Error();
    const parsed = replySchema.parse(JSON.parse(raw));
    return { ...parsed, proposal: parsed.issues.length ? null : parsed.proposal };
  } catch {
    throw new CanvasAssistantError(INVALID_REPLY);
  }
}

type SelectedCard = { kind: "character" | "scene" | "shot" | "poster"; card: StoryCard | Shot };

function selectedCard(project: Project, cardId: string): SelectedCard {
  if (!UUID.test(project.id) || !UUID.test(cardId) || cardId === project.script.id) throw new CanvasAssistantError(TARGET_UNAVAILABLE);
  const character = project.characters.find((card) => card.id === cardId);
  if (character) return { kind: "character", card: character };
  const scene = project.scenes.find((card) => card.id === cardId);
  if (scene) return { kind: "scene", card: scene };
  const shot = project.shots.find((card) => card.id === cardId);
  if (shot) return { kind: shot.kind === "poster" ? "poster" : "shot", card: shot };
  throw new CanvasAssistantError(TARGET_UNAVAILABLE);
}

// The agent can read any creative object in the saved branch. Freeze the whole
// creative document so a change to a distant, tool-read card invalidates a late
// proposal too. The selected node's recent conversation is also consumed by
// the agent; other conversations, canvas positions and UI state are not.
export function canvasAssistantFingerprint(project: Project, cardId: string): string {
  const { card } = selectedCard(project, cardId);
  const source = (card: StoryCard) => ({
    id: card.id, title: card.title, prompt: card.prompt, image: card.image,
    takeId: card.takeId ?? null, filmContinuity: card.filmContinuity,
    filmImageReviews: card.filmImageReviews,
  });
  const studio = project.script.scriptStudio;
  return JSON.stringify({
    version: 2, targetObjectId: cardId,
    context: { selected: { recentMessages: (card.messages ?? []).slice(-8) } },
    project: { id: project.id, title: project.title, kind: project.kind, style: project.style, ratio: project.ratio, prompt: project.prompt },
    mode: studio?.mode ?? "general", task: studio?.task,
    script: source(project.script), characters: project.characters.map(source), scenes: project.scenes.map(source),
    shots: project.shots.map(shot => ({
      ...source(shot), kind: shot.kind, video: shot.video, duration: shot.duration, movement: shot.movement,
      characters: shot.characters ?? [], scenes: shot.scenes ?? [], notes: shot.notes,
      dialogueSpeakerId: shot.dialogueSpeakerId, layout: shot.layout, layouts: shot.layouts,
      ...(shot.propReferenceBasis === undefined ? {} : { propReferenceBasis: shot.propReferenceBasis }),
    })),
    workbook: project.workbook, references: project.references,
    boards: studio?.boards, boardNodes: studio?.boardNodes, sequence: studio?.sequence,
  });
}

function requestsEdit(instruction: string): boolean {
  // Be conservative about offering replacements: discussion and questions stay
  // conversational even if an unchecked model returns a proposal anyway.
  if (/[?？]|不要(?:改|写|生成|创建)|先不(?:改|写|生成|创建)|(?:如何|怎么|哪些|哪种|什么|能否|是否|能不能|要不要|可不可以|你觉得|你认为|建议|分析|讨论|解释|看看|聊聊|先聊|评估|思路|原因|为什么|评价)|\b(?:discuss|explain|suggest|analy[sz]e|why|how)\b/i.test(instruction)) return false;
  return /修改|改写|重写|润色|优化|补充|起草|写出|写(?:一|个|段|这)|生成|设计|完善|调整|改(?:一下|下|一版|这|该|为|成)|换成|添加|删去|替换|命名|改名|\b(?:draft|write|rewrite|revise|edit|update|create|rename)\b/i.test(instruction);
}

function validateCreation(input: CanvasAssistantInput): void {
  if (!input.instruction.trim() || input.instruction.length > 4000) throw new CanvasAssistantError("请写下这次想讨论或修改的内容，要求控制在 4000 字以内。");
  if (!["general", "screenwriter", "director"].includes(input.mode)) throw new CanvasAssistantError("请选择一种创作模式后重试。");
  if (input.mode === "screenwriter" && input.task !== undefined && !["original", "adaptation"].includes(input.task)) throw new CanvasAssistantError("请选择一种剧本创编任务后重试。");
  if (input.branchId !== undefined && !UUID.test(input.branchId)) throw new CanvasAssistantError("项目分支还没准备好，请保存后再试。");
}

function abortError(): DOMException { return new DOMException("创作已取消", "AbortError"); }

function abortable<T>(promise: Promise<T>, signal: AbortSignal): Promise<T> {
  if (signal.aborted) return Promise.reject(abortError());
  return new Promise<T>((resolve, reject) => {
    const abort = () => reject(abortError());
    signal.addEventListener("abort", abort, { once: true });
    promise.then(resolve, reject).finally(() => signal.removeEventListener("abort", abort));
  });
}

function sleep(signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(done, 500);
    function done() { signal.removeEventListener("abort", abort); resolve(); }
    function abort() { clearTimeout(timer); signal.removeEventListener("abort", abort); reject(abortError()); }
    if (signal.aborted) abort();
    else signal.addEventListener("abort", abort, { once: true });
  });
}

function failure(error: unknown): CanvasAssistantError {
  if (error instanceof CanvasAssistantError) return error;
  const code = error instanceof OrafoApiError ? error.code : "";
  if (code === "UNAUTHORIZED" || error instanceof OrafoApiError && error.status === 401) return new CanvasAssistantError("登录已过期，请重新登录后继续创作。");
  if (code === 'NODE_CONVERSATION_HEAD_CONFLICT') return new CanvasAssistantError('这个对话已在别处更新，请重新读取后核对原输入，再明确发送。');
  if (code === "PROVIDER_NOT_CONFIGURED" || code === "CAPABILITY_UNAVAILABLE") return new CanvasAssistantError(TEXT_UNAVAILABLE);
  if (code === "PROVIDER_OUTCOME_UNKNOWN" || code === "PROVIDER_RECONCILE_REQUIRED") return new CanvasAssistantError(UNKNOWN_RESULT);
  if (code === "network") return new CanvasAssistantError("暂时连不上本机服务，确认 npm run dev 在运行后重试。");
  if (code === "TARGET_UNAVAILABLE" || code === "TARGET_ID_INVALID") return new CanvasAssistantError(TARGET_UNAVAILABLE);
  return new CanvasAssistantError("这次创作没有完成，节点没有改动，可以重试。");
}

function notifyRun(callback: ((runId: string) => void) | undefined, runId: string): void {
  // Browser metadata hooks cannot interrupt submission or abandon an accepted run.
  try { void Promise.resolve(callback?.(runId)).catch(() => undefined); } catch { /* Keep following the actual run. */ }
}

export async function requestCanvasReply(input: CanvasAssistantInput): Promise<CanvasAssistantReply> {
  const { project, cardId, instruction, signal } = input;
  const checkCurrent = () => { if (input.stillCurrent && !input.stillCurrent()) throw abortError(); };
  checkCurrent();
  if (signal.aborted) throw abortError();
  if (!input.resumeId) noteHook("UserPromptSubmit", instruction, "工作流");
  selectedCard(project, cardId);
  const resuming = input.resumeId !== undefined;
  if (!resuming) validateCreation(input);
  const id = input.resumeId ?? crypto.randomUUID();
  if (resuming && !UUID.test(id)) throw new CanvasAssistantError(RESUME_MISMATCH);
  const validateScope = (run: RunRow) => {
    if (!run || run.id !== id || run.modality !== "text" || run.scope?.projectId !== project.id || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== cardId) throw new CanvasAssistantError(RESUME_MISMATCH);
    const binding = (run as CanvasAgentRun).canvasAgent;
    if (binding !== undefined) {
      if (!canvasAgentBindingSchema.safeParse(binding).success || input.branchId !== undefined && run.scope.branchId !== input.branchId) throw new CanvasAssistantError(RESUME_MISMATCH);
      if (!resuming && (binding.schemaVersion !== 2 || binding.mode !== input.mode || binding.task !== (input.mode === "screenwriter" ? input.task : undefined))) throw new CanvasAssistantError(RESUME_MISMATCH);
    } else if (!resuming) throw new CanvasAssistantError(RESUME_MISMATCH);
    // Historical ordinary text runs may not record a branch; a recorded branch
    // still must never be recovered through a different current branch.
    if (input.branchId !== undefined && run.scope.branchId !== undefined && run.scope.branchId !== input.branchId) throw new CanvasAssistantError(RESUME_MISMATCH);
    const thread = (run as RunRow & { nodeConversation?: { threadId?: string; turnId?: string } }).nodeConversation;
    if (input.nodeConversation && (thread?.threadId !== input.nodeConversation.threadId || thread.turnId !== id)) throw new CanvasAssistantError(RESUME_MISMATCH);
  };
  const notifyObserved = (run: RunRow) => {
    const progress = canvasToolProgressFromRun(run);
    const actions = input.onActionProposals ? canvasAgentActionsFromRun(run) : [];
    const observations = input.onMediaObservations ? canvasMediaObservationsFromRun(run) : [];
    // Only safe, persisted server observations reach the UI. A callback
    // cannot abandon or repeat the underlying creative request.
    const notify = <T,>(callback: ((value: T) => void) | undefined, value: T) => {
      try { void Promise.resolve(callback?.(value)).catch(() => undefined); } catch { /* Keep following the original run. */ }
    };
    if (progress) notify(input.onToolProgress, progress);
    if (actions.length) notify(input.onActionProposals, actions);
    if (observations.length) notify(input.onMediaObservations, observations);
  };
  let current: RunRow | undefined;
  let dispatched = false;
  try {
    if (resuming) {
      current = await abortable(getRun(id), signal);
      checkCurrent();
      validateScope(current);
      dispatched = true;
    } else {
      const capabilities = await abortable(getCapabilities(), signal);
      checkCurrent();
      if (!capabilities.some((capability) => capability.id === "text.generate" && capability.available)) throw new CanvasAssistantError(TEXT_UNAVAILABLE);
      if (signal.aborted) throw abortError();
      dispatched = true;
      // Await creation before cancelling; a late admission must not leave a paid
      // text run alive after the caller has cancelled its conversation.
      await input.onRunPrepared?.(id);
      try {
        if (!resuming) noteHook("PreToolUse", "画布助手 Run", "工具");
        current = await api.request<RunRow>("POST", "/runtime/canvas-agent/runs", {
          id, projectId: project.id, ...(input.branchId ? { branchId: input.branchId } : {}), targetObjectId: cardId,
          ...(input.nodeConversation ?? {}),
          instruction: instruction.trim(), mode: input.mode,
          ...(input.mode === "screenwriter" && input.task ? { task: input.task } : {}),
        }, {}, { keepalive: true });
      } catch (error) {
        // A lost response or a 5xx may hide an accepted, billable task. Its
        // prepared id stays available for GET recovery; never submit it again.
        if (error instanceof OrafoApiError && [400, 401, 403, 404, 409, 422].includes(error.status)) notifyRun(input.onRunRejected, id);
        throw error;
      }
      checkCurrent();
      validateScope(current);
      notifyRun(input.onRunStarted, current.id);
    }
    notifyObserved(current);
    const started = Date.now();
    while (!TERMINAL_STATES.includes(current.state)) {
      if (signal.aborted) throw abortError();
      if (current.state === "waiting_external") throw new CanvasAssistantError(UNKNOWN_RESULT);
      if (["waiting_input", "waiting_approval", "paused"].includes(current.state)) throw new CanvasAssistantError("这次创作暂时停下了，请查看文字创作记录后再继续。");
      if (Date.now() - started >= WAIT_MS) throw new CanvasAssistantError("这次创作等待较久，可以稍后在文字创作记录中查询原任务。");
      await sleep(signal);
      current = await abortable(getRun(id), signal);
      checkCurrent();
      validateScope(current);
      notifyObserved(current);
    }
    if (signal.aborted) throw abortError();
    if (current.state === "cancelled") throw abortError();
    if (current.state !== "succeeded") {
      noteHook("PostToolUseFailure", "画布助手 Run", "工具");
      const code = /^([A-Z_0-9]+)(?::|$)/.exec(current.reason ?? "")?.[1] ?? "";
      throw failure(new OrafoApiError(400, { code, message: "" }));
    }
    noteHook("PostToolUse", "画布助手 Run", "工具");
    const reply = parseCanvasReply(current.result?.text ?? "");
    return requestsEdit(instruction) ? reply : { ...reply, proposal: null };
  } catch (error) {
    if (input.stillCurrent && !input.stillCurrent()) throw abortError();
    if (signal.aborted) {
      if (dispatched && (!current || !TERMINAL_STATES.includes(current.state))) {
        try {
          await api.request("POST", `/runtime/runs/${encodeURIComponent(id)}/inputs`, { messageId: crypto.randomUUID(), kind: "cancel", expectedPlanRevision: current?.planRevision ?? 1 });
        } catch (cancelError) {
          if (!(cancelError instanceof OrafoApiError) || cancelError.code !== "RUN_TERMINAL") throw new CanvasAssistantError(CANCEL_FAILED);
        }
      }
      throw abortError();
    }
    if (error instanceof DOMException && error.name === "AbortError") throw error;
    throw failure(error);
  }
}
