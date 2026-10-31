/** A21-N04: creation context → existing P1-F openInAgent / #projects?taskId= read-only handoff.
 * Real association only — never guess-match chainId (or unrelated ids) to a Bot task.
 * No accept/reject, no Decision/G-04, no bot↔bot. Decisions stay PARK on Bot WT.
 * Deep-link contract aligned with bot-agent-crosslink buildAgentDeepLink (consume, do not expand).
 */

export type CreationP1FAssociation = {
  /** BotTask.id when a real association exists — never invent from chainId. */
  taskId?: string;
  /** Prefer when set; same contract as BotTask.openInAgent. */
  openInAgent?: string;
  /** Optional creative result pointer after Agent return — read-only display. */
  resultRef?: string;
};

export type CreationP1FHandoffLinked = {
  kind: "linked";
  href: string;
  taskId: string;
  openInAgent: string;
  resultRef?: string;
};

export type CreationP1FHandoffMissing = {
  kind: "missing";
  href: null;
  message: string;
};

export type CreationP1FHandoffNotWired = {
  kind: "not-wired";
  href: null;
  message: string;
};

export type CreationP1FHandoff =
  | CreationP1FHandoffLinked
  | CreationP1FHandoffMissing
  | CreationP1FHandoffNotWired;

export type StorageLike = Pick<Storage, "getItem" | "setItem" | "removeItem">;

const ASSOC_ROOT = "orafo:creation-p1f-assoc:v1";
const LIMIT = 500_000;

export function creationP1FAssociationStorageKey(): string {
  return ASSOC_ROOT;
}

/** Contract: A21-N04 never sends accept/reject / Decision. */
export function creationP1FDecisionsParked(): true {
  return true;
}

/** Contract: missing association must not render a fake deep link. */
export function creationP1FMissingIsNotFakeLink(): true {
  return true;
}

export function isNonEmptyTaskId(id: unknown): id is string {
  return typeof id === "string" && id.trim().length > 0;
}

/** Strip `?query` from location.hash path — same contract as bot-agent-crosslink.hashPathOnly. */
export function hashPathOnly(rawHash: string): string {
  const bare = rawHash.startsWith("#") ? rawHash.slice(1) : rawHash;
  const q = bare.indexOf("?");
  return q >= 0 ? bare.slice(0, q) : bare;
}

/** Parse query from a hash like `#projects?taskId=a`. */
export function parseHashQuery(rawHash: string): URLSearchParams {
  const bare = rawHash.startsWith("#") ? rawHash.slice(1) : rawHash;
  const q = bare.indexOf("?");
  if (q < 0) return new URLSearchParams();
  return new URLSearchParams(bare.slice(q + 1));
}

export function taskIdFromAgentDeepLink(rawHash: string): string | null {
  const id = parseHashQuery(rawHash).get("taskId")?.trim();
  return id || null;
}

/** Existing P1-F default entry: `#projects?taskId=`. */
export function buildProjectsTaskDeepLink(taskId: string): string {
  const id = taskId.trim();
  if (!id) return "";
  return `#projects?taskId=${encodeURIComponent(id)}`;
}

/**
 * Prefer openInAgent when set; else `#projects?taskId=` from taskId.
 * Returns null when neither yields a real task-scoped link (no invent).
 */
export function buildCreationP1FDeepLink(assoc: CreationP1FAssociation | null | undefined): string | null {
  if (!assoc) return null;
  const custom = assoc.openInAgent?.trim();
  if (custom) {
    const href = custom.startsWith("#") ? custom : `#${custom}`;
    // Custom without taskId is pass-through for Bot CTA, but creation handoff
    // refuses to claim a task-scoped link when taskIdFromAgentDeepLink is null
    // unless a separate real taskId was also supplied.
    if (taskIdFromAgentDeepLink(href)) return href;
    if (isNonEmptyTaskId(assoc.taskId)) {
      // Prefer custom path only when it already scopes a task; otherwise fall through.
    } else {
      return null;
    }
  }
  if (isNonEmptyTaskId(assoc.taskId)) return buildProjectsTaskDeepLink(assoc.taskId);
  return null;
}

/**
 * Resolve read-only handoff from an **explicit** association.
 * `chainId` is accepted only as documentation/context and is **never** used as taskId
 * (no guess-matching unrelated ids).
 */
export function resolveCreationP1FReadonlyHandoff(
  assoc: CreationP1FAssociation | null | undefined,
  _context?: { chainId?: string },
): CreationP1FHandoff {
  void _context; // explicitly unused — chainId must never become taskId
  const custom = assoc?.openInAgent?.trim();
  if (custom) {
    const href = custom.startsWith("#") ? custom : `#${custom}`;
    const fromLink = taskIdFromAgentDeepLink(href);
    if (fromLink) {
      return {
        kind: "linked",
        href,
        taskId: fromLink,
        openInAgent: href,
        resultRef: assoc?.resultRef?.trim() || undefined,
      };
    }
    // openInAgent present but not task-scoped — honesty, not fake link
    if (!isNonEmptyTaskId(assoc?.taskId)) {
      return {
        kind: "not-wired",
        href: null,
        message: "openInAgent 未带 taskId，不能声称已接到项目任务入口；不会伪造链接。不是审批决定。",
      };
    }
  }
  if (isNonEmptyTaskId(assoc?.taskId)) {
    const href = buildProjectsTaskDeepLink(assoc!.taskId!);
    return {
      kind: "linked",
      href,
      taskId: assoc!.taskId!.trim(),
      openInAgent: href,
      resultRef: assoc?.resultRef?.trim() || undefined,
    };
  }
  return {
    kind: "missing",
    href: null,
    message: "尚未关联 Agent 任务入口；不会伪造链接。不是审批决定。",
  };
}

function browserStorage(): StorageLike | null {
  try {
    return typeof localStorage === "undefined" ? null : localStorage;
  } catch {
    return null;
  }
}

type DiskFile = { version: 1; byChain: Record<string, CreationP1FAssociation> };

function normalizeAssoc(raw: unknown): CreationP1FAssociation | null {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return null;
  const o = raw as Record<string, unknown>;
  const out: CreationP1FAssociation = {};
  if (typeof o.taskId === "string" && o.taskId.trim()) out.taskId = o.taskId.trim();
  if (typeof o.openInAgent === "string" && o.openInAgent.trim()) out.openInAgent = o.openInAgent.trim();
  if (typeof o.resultRef === "string" && o.resultRef.trim()) out.resultRef = o.resultRef.trim();
  if (!out.taskId && !out.openInAgent && !out.resultRef) return null;
  return out;
}

function readDisk(storage: StorageLike | null): DiskFile | null {
  if (!storage) return null;
  let raw: string | null;
  try {
    raw = storage.getItem(ASSOC_ROOT);
  } catch {
    return null;
  }
  if (raw == null || raw === "") return { version: 1, byChain: {} };
  if (raw.length > LIMIT) return null;
  try {
    const parsed = JSON.parse(raw);
    if (parsed?.version !== 1 || !parsed.byChain || typeof parsed.byChain !== "object" || Array.isArray(parsed.byChain)) {
      return null;
    }
    const byChain: Record<string, CreationP1FAssociation> = {};
    for (const [id, value] of Object.entries(parsed.byChain as Record<string, unknown>)) {
      const assoc = normalizeAssoc(value);
      if (assoc) byChain[id] = assoc;
    }
    return { version: 1, byChain };
  } catch {
    return null;
  }
}

/** Read explicit association for a creation chain. Never invents from chainId alone. */
export function readCreationP1FAssociation(
  chainId: string,
  storage: StorageLike | null = browserStorage(),
): CreationP1FAssociation | null {
  if (!chainId.trim()) return null;
  const file = readDisk(storage);
  if (!file) return null;
  return file.byChain[chainId] ?? null;
}

export type WriteAssocResult =
  | { ok: true; assoc: CreationP1FAssociation }
  | { ok: false; reason: "invalid" | "persist_failed"; message: string };

/**
 * Persist an **explicit** association. Refuses empty / unlinkable payloads
 * (no taskId and no task-scoped openInAgent). Does not guess-match.
 */
export function writeCreationP1FAssociation(
  chainId: string,
  assoc: CreationP1FAssociation,
  storage: StorageLike | null = browserStorage(),
): WriteAssocResult {
  if (!chainId.trim()) {
    return { ok: false, reason: "invalid", message: "链身份缺失，拒绝写入关联；不猜配。" };
  }
  const normalized = normalizeAssoc(assoc);
  if (!normalized) {
    return { ok: false, reason: "invalid", message: "关联为空，拒绝写入；不会伪造任务入口。" };
  }
  const resolved = resolveCreationP1FReadonlyHandoff(normalized);
  if (resolved.kind !== "linked") {
    return {
      ok: false,
      reason: "invalid",
      message: resolved.message,
    };
  }
  if (!storage) {
    return { ok: false, reason: "persist_failed", message: "本机存储不可用，关联未写入；不会假装已交接。" };
  }
  const file = readDisk(storage) ?? { version: 1 as const, byChain: {} };
  const next: CreationP1FAssociation = {
    taskId: resolved.taskId,
    openInAgent: resolved.openInAgent,
    resultRef: normalized.resultRef,
  };
  file.byChain[chainId] = next;
  try {
    const payload = JSON.stringify(file);
    if (payload.length > LIMIT) {
      return { ok: false, reason: "persist_failed", message: "关联存档过大，未写入；不会假装已交接。" };
    }
    storage.setItem(ASSOC_ROOT, payload);
    return { ok: true, assoc: next };
  } catch {
    return { ok: false, reason: "persist_failed", message: "关联未能写入本机；不会假装已交接。" };
  }
}

/** Resolve handoff for a creation chain from stored explicit association only. */
export function resolveCreationP1FHandoffForChain(
  chainId: string,
  storage: StorageLike | null = browserStorage(),
): CreationP1FHandoff {
  const assoc = readCreationP1FAssociation(chainId, storage);
  return resolveCreationP1FReadonlyHandoff(assoc, { chainId });
}
