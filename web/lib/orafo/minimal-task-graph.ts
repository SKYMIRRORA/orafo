import type { WorkDetail, WorkKind, WorkSheet } from "./work-details";

/** Provenance buckets for A20-N03: 要求 / 推断 / 默认 / 待问 / 缺材料 — never invent missing. */
export type TaskDetailProvenance = "requirement" | "inferred" | "default" | "ask" | "missing";

export type MinimalTaskDetail = {
  label: string;
  value: string;
  provenance: TaskDetailProvenance;
};

export type MinimalTaskNodeRole = "clarify" | "deliver";

export type MinimalTaskNode = {
  id: string;
  role: MinimalTaskNodeRole;
  workKind: WorkKind;
  goal: string;
  inputVersion: string;
  outputRequirement: string;
  dependsOn: string[];
  completionChecks: string[];
  details: MinimalTaskDetail[];
};

/** Minimal durable task chain — not a dispatch ticket; dispatched is always false. */
export type MinimalTaskGraph = {
  schemaVersion: 1;
  chainId: string;
  workKind: WorkKind;
  inputVersion: string;
  inputPreview: string;
  createdAt: number;
  updatedAt: number;
  nodes: MinimalTaskNode[];
  /** Contract marker: A20-N03 never triggers Production dispatch. */
  dispatched: false;
};

export type StorageLike = Pick<Storage, "getItem" | "setItem">;

export type PersistOk = { ok: true; graph: MinimalTaskGraph; saved: true };
export type PersistFail = { ok: false; reason: "persist_failed" | "invalid"; message: string; graph?: MinimalTaskGraph; saved: false };
export type PersistResult = PersistOk | PersistFail;

export type RestoreOk = { ok: true; empty: false; graph: MinimalTaskGraph };
export type RestoreEmpty = { ok: true; empty: true };
export type RestoreFail = { ok: false; reason: "corrupt" | "storage_unavailable"; message: string };
export type RestoreResult = RestoreOk | RestoreEmpty | RestoreFail;

export type SyncStatus =
  | { status: "ok"; graph: MinimalTaskGraph; saved: true }
  | { status: "empty" }
  | { status: "unsupported" }
  | { status: "persist_failed"; message: string; graph: MinimalTaskGraph }
  | { status: "invalid"; message: string }
  | { status: "corrupt"; message: string };

const ROOT = "orafo:minimal-task-graph:v1";
const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
/** Thin knife: one existing work type (image). Other kinds stay unsupported — do not invent a platform. */
export const MINIMAL_TASK_GRAPH_WORK_KINDS: readonly WorkKind[] = ["image"];
const LIMIT = 1_500_000;
const PREVIEW = 240;

function browserStorage(): StorageLike | null {
  try {
    return typeof localStorage === "undefined" ? null : localStorage;
  } catch {
    return null;
  }
}

function clip(text: string, n = PREVIEW): string {
  const runes = [...text.trim()];
  return runes.length <= n ? runes.join("") : `${runes.slice(0, n).join("")}…`;
}

/** Stable, sync, non-crypto digest for input versioning (not a security hash). */
export function inputVersionOf(text: string): string {
  let h = 2166136261;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return (`00000000${(h >>> 0).toString(16)}`).slice(-8);
}

export function isMinimalTaskGraphChainId(id: unknown): id is string {
  return typeof id === "string" && UUID.test(id);
}

export function provenanceFromWorkDetail(
  detail: WorkDetail,
  bucket: "locked" | "ask" | "defaults",
): TaskDetailProvenance {
  if (bucket === "ask") return detail.source === "missing" ? "missing" : "ask";
  if (bucket === "defaults") return "default";
  if (detail.source === "user_turn") return "requirement";
  if (detail.source === "policy") return "inferred";
  if (detail.source === "default") return "default";
  if (detail.source === "missing") return "missing";
  return "inferred";
}

function collectDetails(sheet: WorkSheet): MinimalTaskDetail[] {
  const out: MinimalTaskDetail[] = [];
  for (const item of sheet.locked) {
    out.push({ label: item.label, value: item.value, provenance: provenanceFromWorkDetail(item, "locked") });
  }
  for (const item of sheet.ask) {
    out.push({ label: item.label, value: item.value, provenance: provenanceFromWorkDetail(item, "ask") });
  }
  for (const item of sheet.defaults) {
    out.push({ label: item.label, value: item.value, provenance: provenanceFromWorkDetail(item, "defaults") });
  }
  return out;
}

function newUuid(newId?: () => string): string {
  const id = newId ? newId() : crypto.randomUUID();
  if (!UUID.test(id)) throw new Error("task id must be a UUID");
  return id;
}

function priorRoleId(previous: MinimalTaskGraph | null | undefined, role: MinimalTaskNodeRole): string | undefined {
  return previous?.nodes.find((node) => node.role === role)?.id;
}

/**
 * Build a minimal image task chain from an existing WorkSheet.
 * Reuses prior node IDs on the same chainId so restore never mints fresh IDs pretending to be the same chain.
 * Returns null for unsupported work kinds (thin knife — image only).
 */
export function buildMinimalTaskGraph(args: {
  chainId: string;
  sheet: WorkSheet;
  inputText: string;
  previous?: MinimalTaskGraph | null;
  now?: number;
  newId?: () => string;
}): MinimalTaskGraph | null {
  const { chainId, sheet, inputText, previous, now = Date.now(), newId } = args;
  if (!isMinimalTaskGraphChainId(chainId)) return null;
  if (!MINIMAL_TASK_GRAPH_WORK_KINDS.includes(sheet.kind)) return null;

  const inputVersion = inputVersionOf(inputText);
  const details = collectDetails(sheet);
  const createdAt = previous?.chainId === chainId ? previous.createdAt : now;

  const prior = previous?.chainId === chainId ? previous : null;
  const needsClarify = sheet.ask.length > 0;
  // Allocate clarify before deliver so role IDs match chain order (and test newId sequences).
  const clarifyId = needsClarify ? (priorRoleId(prior, "clarify") ?? newUuid(newId)) : undefined;
  const deliverId = priorRoleId(prior, "deliver") ?? newUuid(newId);
  const nodes: MinimalTaskNode[] = [];

  if (needsClarify && clarifyId) {
    nodes.push({
      id: clarifyId,
      role: "clarify",
      workKind: sheet.kind,
      goal: "澄清缺项后再准备提案",
      inputVersion,
      outputRequirement: sheet.ask.map((item) => item.value).join("；"),
      dependsOn: [],
      completionChecks: ["缺材料已由用户补齐", "不补造未写明的画面或画幅"],
      details: details.filter((d) => d.provenance === "ask" || d.provenance === "missing" || d.provenance === "requirement"),
    });
    nodes.push({
      id: deliverId,
      role: "deliver",
      workKind: sheet.kind,
      goal: sheet.outcome,
      inputVersion,
      outputRequirement: sheet.next,
      dependsOn: [clarifyId],
      completionChecks: sheet.checks.slice(),
      details,
    });
  } else {
    nodes.push({
      id: deliverId,
      role: "deliver",
      workKind: sheet.kind,
      goal: sheet.outcome,
      inputVersion,
      outputRequirement: sheet.next,
      dependsOn: [],
      completionChecks: sheet.checks.slice(),
      details,
    });
  }

  return {
    schemaVersion: 1,
    chainId,
    workKind: sheet.kind,
    inputVersion,
    inputPreview: clip(inputText),
    createdAt,
    updatedAt: now,
    nodes,
    dispatched: false,
  };
}

function parseNode(value: unknown): MinimalTaskNode | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const raw = value as Record<string, unknown>;
  if (!isMinimalTaskGraphChainId(raw.id)) return null;
  if (raw.role !== "clarify" && raw.role !== "deliver") return null;
  if (typeof raw.workKind !== "string" || typeof raw.goal !== "string" || typeof raw.inputVersion !== "string") return null;
  if (typeof raw.outputRequirement !== "string" || !Array.isArray(raw.dependsOn) || !Array.isArray(raw.completionChecks) || !Array.isArray(raw.details)) return null;
  if (!raw.dependsOn.every((id): id is string => typeof id === "string" && UUID.test(id))) return null;
  if (!raw.completionChecks.every((c): c is string => typeof c === "string")) return null;
  const details: MinimalTaskDetail[] = [];
  for (const item of raw.details) {
    if (!item || typeof item !== "object" || Array.isArray(item)) return null;
    const d = item as Record<string, unknown>;
    if (typeof d.label !== "string" || typeof d.value !== "string") return null;
    if (d.provenance !== "requirement" && d.provenance !== "inferred" && d.provenance !== "default" && d.provenance !== "ask" && d.provenance !== "missing") return null;
    details.push({ label: d.label, value: d.value, provenance: d.provenance });
  }
  return {
    id: raw.id,
    role: raw.role,
    workKind: raw.workKind as WorkKind,
    goal: raw.goal,
    inputVersion: raw.inputVersion,
    outputRequirement: raw.outputRequirement,
    dependsOn: raw.dependsOn,
    completionChecks: raw.completionChecks,
    details,
  };
}

export function parseMinimalTaskGraph(value: unknown): MinimalTaskGraph | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const raw = value as Record<string, unknown>;
  if (raw.schemaVersion !== 1 || !isMinimalTaskGraphChainId(raw.chainId)) return null;
  if (typeof raw.workKind !== "string" || !MINIMAL_TASK_GRAPH_WORK_KINDS.includes(raw.workKind as WorkKind)) return null;
  if (typeof raw.inputVersion !== "string" || typeof raw.inputPreview !== "string") return null;
  if (typeof raw.createdAt !== "number" || typeof raw.updatedAt !== "number" || !Number.isFinite(raw.createdAt) || !Number.isFinite(raw.updatedAt)) return null;
  if (raw.dispatched !== false || !Array.isArray(raw.nodes) || raw.nodes.length < 1 || raw.nodes.length > 8) return null;
  const nodes: MinimalTaskNode[] = [];
  const seen = new Set<string>();
  for (const entry of raw.nodes) {
    const node = parseNode(entry);
    if (!node || seen.has(node.id)) return null;
    seen.add(node.id);
    nodes.push(node);
  }
  for (const node of nodes) {
    if (node.dependsOn.some((id) => !seen.has(id) || id === node.id)) return null;
  }
  return {
    schemaVersion: 1,
    chainId: raw.chainId,
    workKind: raw.workKind as WorkKind,
    inputVersion: raw.inputVersion,
    inputPreview: raw.inputPreview,
    createdAt: raw.createdAt,
    updatedAt: raw.updatedAt,
    nodes,
    dispatched: false,
  };
}

type DiskFile = { version: 1; chains: Record<string, MinimalTaskGraph> };

function readDisk(storage: StorageLike | null): { file: DiskFile | null; error: RestoreFail | null } {
  if (!storage) return { file: null, error: { ok: false, reason: "storage_unavailable", message: "本机存储不可用，任务图未能回读；空列表与读取失败不同。" } };
  let raw: string | null;
  try {
    raw = storage.getItem(ROOT);
  } catch {
    return { file: null, error: { ok: false, reason: "storage_unavailable", message: "本机存储不可用，任务图未能回读；空列表与读取失败不同。" } };
  }
  if (raw == null || raw === "") return { file: { version: 1, chains: {} }, error: null };
  if (raw.length > LIMIT) return { file: null, error: { ok: false, reason: "corrupt", message: "任务图存档过大或损坏，未能回读；不是空链。" } };
  try {
    const parsed = JSON.parse(raw);
    if (parsed?.version !== 1 || !parsed.chains || typeof parsed.chains !== "object" || Array.isArray(parsed.chains)) {
      return { file: null, error: { ok: false, reason: "corrupt", message: "任务图存档无法核对，未能回读；不是空链。" } };
    }
    const chains: Record<string, MinimalTaskGraph> = {};
    for (const [id, value] of Object.entries(parsed.chains as Record<string, unknown>)) {
      const graph = parseMinimalTaskGraph(value);
      if (!graph || graph.chainId !== id) {
        return { file: null, error: { ok: false, reason: "corrupt", message: "任务图存档条目损坏，未能回读；不是空链。" } };
      }
      chains[id] = graph;
    }
    return { file: { version: 1, chains }, error: null };
  } catch {
    return { file: null, error: { ok: false, reason: "corrupt", message: "任务图存档无法解析，未能回读；不是空链。" } };
  }
}

/** empty ≠ fail: missing chain is a successful empty restore. */
export function restoreMinimalTaskGraph(chainId: string, storage: StorageLike | null = browserStorage()): RestoreResult {
  if (!isMinimalTaskGraphChainId(chainId)) {
    return { ok: false, reason: "corrupt", message: "链身份不是原 UUID，拒绝回读；不生成替代身份。" };
  }
  const { file, error } = readDisk(storage);
  if (error) return error;
  const graph = file!.chains[chainId];
  if (!graph) return { ok: true, empty: true };
  return { ok: true, empty: false, graph };
}

export function persistMinimalTaskGraph(graph: MinimalTaskGraph, storage: StorageLike | null = browserStorage()): PersistResult {
  const parsed = parseMinimalTaskGraph(graph);
  if (!parsed) return { ok: false, reason: "invalid", message: "任务图合同不成立，没有写入；不假装已持久。", saved: false };
  if (!storage) {
    return { ok: false, reason: "persist_failed", message: minimalTaskGraphPersistFailureMessage(), graph: parsed, saved: false };
  }
  const { file, error } = readDisk(storage);
  if (error?.reason === "corrupt") {
    return { ok: false, reason: "persist_failed", message: "原存档损坏，拒绝覆盖写入；不假装已持久。", graph: parsed, saved: false };
  }
  if (error?.reason === "storage_unavailable") {
    return { ok: false, reason: "persist_failed", message: minimalTaskGraphPersistFailureMessage(), graph: parsed, saved: false };
  }
  const next: DiskFile = { version: 1, chains: { ...(file?.chains ?? {}), [parsed.chainId]: parsed } };
  // Cap chain count — keep newest by updatedAt
  const entries = Object.values(next.chains).sort((a, b) => b.updatedAt - a.updatedAt || a.chainId.localeCompare(b.chainId));
  if (entries.length > 40) {
    next.chains = Object.fromEntries(entries.slice(0, 40).map((g) => [g.chainId, g]));
    if (!next.chains[parsed.chainId]) next.chains[parsed.chainId] = parsed;
  }
  try {
    const raw = JSON.stringify(next);
    if (raw.length > LIMIT) {
      return { ok: false, reason: "persist_failed", message: minimalTaskGraphPersistFailureMessage(), graph: parsed, saved: false };
    }
    storage.setItem(ROOT, raw);
    if (storage.getItem(ROOT) !== raw) {
      return { ok: false, reason: "persist_failed", message: minimalTaskGraphPersistFailureMessage(), graph: parsed, saved: false };
    }
    return { ok: true, graph: parsed, saved: true };
  } catch {
    return { ok: false, reason: "persist_failed", message: minimalTaskGraphPersistFailureMessage(), graph: parsed, saved: false };
  }
}

/** Sync image work-sheet → durable graph with original IDs. Does not dispatch. */
export function syncImageMinimalTaskGraph(args: {
  chainId: string;
  sheet: WorkSheet;
  inputText: string;
  storage?: StorageLike | null;
  now?: number;
  newId?: () => string;
}): SyncStatus {
  if (!MINIMAL_TASK_GRAPH_WORK_KINDS.includes(args.sheet.kind)) return { status: "unsupported" };
  if (!isMinimalTaskGraphChainId(args.chainId)) {
    return { status: "invalid", message: "链身份不是原 UUID，拒绝持久；不生成替代身份。" };
  }
  const storage = args.storage === undefined ? browserStorage() : args.storage;
  const prior = restoreMinimalTaskGraph(args.chainId, storage);
  if (!prior.ok) {
    if (prior.reason === "corrupt") return { status: "corrupt", message: prior.message };
    return { status: "persist_failed", message: prior.message, graph: buildMinimalTaskGraph({ ...args, previous: null })! };
  }
  const previous = prior.empty ? null : prior.graph;
  const graph = buildMinimalTaskGraph({ ...args, previous });
  if (!graph) return { status: "unsupported" };
  const saved = persistMinimalTaskGraph(graph, storage);
  if (saved.ok) return { status: "ok", graph: saved.graph, saved: true };
  if (saved.reason === "invalid") return { status: "invalid", message: saved.message };
  return { status: "persist_failed", message: saved.message, graph };
}

/** Contract: empty restore is success, not failure. */
export function minimalTaskGraphEmptyIsNotFailure(): true {
  return true;
}

export function minimalTaskGraphPersistFailureMessage(): string {
  return "任务图未能可靠保存；不假装已持久，也不触发派发。原要求仍可在当前页查看。";
}

export function minimalTaskGraphStorageKey(): string {
  return ROOT;
}
