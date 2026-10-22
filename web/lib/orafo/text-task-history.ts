import type { CreativeMode } from "./script-assistant";
import { getRun, TERMINAL_STATES, type RunRow } from "./runtime";

export type TextTaskRecord = {
  runId: string;
  projectId: string;
  cardId: string;
  kind: "script" | "node";
  instruction: string;
  mode: CreativeMode;
  section?: string;
  sourceHash: string;
  createdAt: number;
  state: RunRow["state"];
  reply?: string;
  recoveredFromServer?: false;
};
export type TextTaskPatch = Partial<Pick<TextTaskRecord, "state" | "reply">>;
// The server does not retain the browser's original editing fingerprint.
// Recovered entries are view-only and never acquire a replacement fingerprint.
export type RecoveredTextTaskRecord = Omit<TextTaskRecord, "sourceHash" | "recoveredFromServer"> & { sourceHash?: never; recoveredFromServer: true; serverUpdatedAt?: number };
export type TextTaskHistoryEntry = TextTaskRecord | RecoveredTextTaskRecord;
export type TextTaskServerObservation = { runId: string; projectId: string; cardId: string; state: string; serverUpdatedAt: number; reply?: string };

const KEY = "orafo:private:text-task-history:v1";
const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const STATE = /^[a-z][a-z0-9_]{0,63}$/;
const MODES = new Set(["general", "screenwriter", "director"]);
const LIMIT = 60;
const listeners = new Set<() => void>();
const dirty = new Set<string>();
const refreshing = new Map<string, Promise<void>>();
// Volatile provenance is populated only by an authenticated GET, never by
// localStorage or put/update. It cannot grant editing/continuation authority.
const serverObservations = new Map<string, TextTaskServerObservation>();
let records: TextTaskRecord[] = [];
let loaded = false;
let listening = false;

function preview(value: string): string {
  return Array.from(value.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/g, "").trim()).slice(0, 240).join("");
}

function record(value: unknown): TextTaskRecord | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const raw = value as Record<string, unknown>;
  if (![raw.runId, raw.projectId, raw.cardId].every(id => typeof id === "string" && UUID.test(id))) return null;
  if (raw.kind !== "script" && raw.kind !== "node" || typeof raw.instruction !== "string" || !raw.instruction.trim() || raw.instruction.length > 4000) return null;
  if (typeof raw.mode !== "string" || !MODES.has(raw.mode) || typeof raw.sourceHash !== "string" || !/^[a-f0-9]{64}$/.test(raw.sourceHash)) return null;
  if (typeof raw.createdAt !== "number" || !Number.isFinite(raw.createdAt) || raw.createdAt <= 0 || raw.createdAt > 8_640_000_000_000_000) return null;
  if (typeof raw.state !== "string" || !STATE.test(raw.state) || raw.section !== undefined && (typeof raw.section !== "string" || raw.section.length > 120)) return null;
  return {
    runId: raw.runId as string, projectId: raw.projectId as string, cardId: raw.cardId as string, kind: raw.kind,
    instruction: raw.instruction, mode: raw.mode as CreativeMode, sourceHash: raw.sourceHash, createdAt: raw.createdAt, state: raw.state,
    ...(typeof raw.section === "string" ? { section: raw.section } : {}),
    ...(raw.state === "succeeded" && typeof raw.reply === "string" && raw.reply.trim() ? { reply: preview(raw.reply) } : {}),
  };
}

function compact(values: TextTaskRecord[]): TextTaskRecord[] {
  return [...new Map(values.map(value => [value.runId, value])).values()].sort((a, b) => b.createdAt - a.createdAt || a.runId.localeCompare(b.runId)).slice(0, LIMIT);
}

function decode(raw: string | null): TextTaskRecord[] {
  if (!raw || raw.length > 2_000_000) return [];
  try {
    const value = JSON.parse(raw);
    if (value?.version !== 1 || !Array.isArray(value.tasks)) return [];
    return compact(value.tasks.slice(0, 500).flatMap((entry: unknown) => { const parsed = record(entry); return parsed ? [parsed] : []; }));
  } catch { return []; }
}

function disk(): TextTaskRecord[] | null {
  try { return decode(globalThis.localStorage.getItem(KEY)); } catch { return null; }
}

function notify() {
  for (const listener of listeners) { try { listener(); } catch { /* One view must not stop other views receiving history. */ } }
}

function storageChanged(event: StorageEvent) {
  if (event.key !== KEY && event.key !== null) return;
  const incoming = event.key === null ? [] : decode(event.newValue);
  const next = compact([...incoming, ...records.filter(value => dirty.has(value.runId))]);
  if (JSON.stringify(next) !== JSON.stringify(records)) { records = next; notify(); }
}

function load() {
  if (!loaded) { records = disk() ?? []; loaded = true; }
  if (!listening && typeof window !== "undefined") { window.addEventListener("storage", storageChanged); listening = true; }
}

function save(next: TextTaskRecord[], changed: string) {
  dirty.add(changed);
  const stored = disk();
  const merged = stored ? compact([...stored, ...next.filter(value => dirty.has(value.runId))]) : compact(next);
  const changedValue = JSON.stringify(merged) !== JSON.stringify(records);
  records = merged;
  try {
    globalThis.localStorage.setItem(KEY, JSON.stringify({ version: 1, tasks: records }));
    dirty.clear();
  } catch { /* Private mode and quota failures keep a usable in-memory history. */ }
  if (changedValue) notify();
}

export function isTextTaskActive(value: Pick<TextTaskRecord, "state">): boolean {
  return !TERMINAL_STATES.includes(value.state);
}

function update(runId: string, patch: TextTaskPatch) {
  load();
  const current = records.find(value => value.runId === runId);
  if (!current || patch.state !== undefined && (!STATE.test(patch.state) || !isTextTaskActive(current) && patch.state !== current.state)) return;
  const next = record({ ...current, state: patch.state ?? current.state, reply: patch.reply === undefined && patch.state === undefined ? current.reply : patch.reply });
  if (!next || JSON.stringify(next) === JSON.stringify(current)) return;
  save(records.map(value => value.runId === runId ? next : value), runId);
}

function resultPreview(run: RunRow): string | undefined {
  const raw = run.result?.text;
  if (run.state !== "succeeded" || typeof raw !== "string" || raw.length > 128_000) return undefined;
  try {
    const value = JSON.parse(raw);
    if (!value || Array.isArray(value) || typeof value.reply !== "string" || !value.reply.trim() || value.reply.length > 4000) return undefined;
    return preview(value.reply);
  } catch { return undefined; }
}

function observeServerRun(run: RunRow) {
  load();
  const task = records.find(value => value.runId === run.id);
  if (!task || run.modality !== "text" || run.scope?.projectId !== task.projectId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== task.cardId || !STATE.test(run.state)) return;
  const serverUpdatedAt = Date.parse(run.updatedAt), reply = resultPreview(run);
  if (Number.isFinite(serverUpdatedAt)) {
    const previous = serverObservations.get(run.id);
    // Concurrent reads can arrive out of order. Only newer server evidence may
    // replace a terminal observation with a different state.
    if (previous && (serverUpdatedAt < previous.serverUpdatedAt || serverUpdatedAt === previous.serverUpdatedAt && TERMINAL_STATES.includes(previous.state) && run.state !== previous.state)) return;
    serverObservations.set(run.id, { runId: run.id, projectId: task.projectId, cardId: task.cardId, state: run.state, serverUpdatedAt, ...(reply ? { reply } : {}) });
    while (serverObservations.size > LIMIT) serverObservations.delete(serverObservations.keys().next().value!);
  }
  update(task.runId, { state: run.state, reply });
}

async function refreshProject(projectId: string) {
  load();
  const pending = records.filter(value => value.projectId === projectId && isTextTaskActive(value));
  await Promise.allSettled(pending.map(async task => {
    const run = await getRun(task.runId);
    // Saved browser metadata is only an index. The backend run must identify
    // this exact text target before its status or reply may be shown.
    if (run.id !== task.runId || run.modality !== "text" || run.scope?.projectId !== task.projectId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== task.cardId || !STATE.test(run.state)) return;
    const current = records.find(value => value.runId === task.runId);
    if (!current || current.projectId !== task.projectId || current.cardId !== task.cardId || current.sourceHash !== task.sourceHash) return;
    observeServerRun(run);
  }));
}

export const textTaskHistory = {
  observeRun: observeServerRun,
  observations(projectId: string): TextTaskServerObservation[] { return [...serverObservations.values()].filter(value => value.projectId === projectId).map(value => ({ ...value })); },
  list(projectId: string): TextTaskRecord[] { load(); return records.filter(value => value.projectId === projectId).map(value => ({ ...value })); },
  put(value: TextTaskRecord): void {
    load();
    const parsed = record(value);
    if (!parsed) return;
    const current = records.find(task => task.runId === parsed.runId);
    if (current) {
      if (current.projectId === parsed.projectId && current.cardId === parsed.cardId && current.sourceHash === parsed.sourceHash) update(parsed.runId, { state: parsed.state, reply: parsed.reply });
      return;
    }
    save([...records, parsed], parsed.runId);
  },
  update,
  subscribe(listener: () => void): () => void { load(); listeners.add(listener); return () => { listeners.delete(listener); }; },
  refresh(projectId: string): Promise<void> {
    const existing = refreshing.get(projectId);
    if (existing) return existing;
    const pending = refreshProject(projectId).finally(() => { if (refreshing.get(projectId) === pending) refreshing.delete(projectId); });
    refreshing.set(projectId, pending);
    return pending;
  },
};
