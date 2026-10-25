import { verifyPreparedFilmExport, type PreparedFilmExport } from "./film-export";
import { TimelineCommandJournal } from "./timeline-command-journal";

export type FilmExportScope = { workspaceId: string; actorId: string; projectId: string; branchId: string };
type Storage = Pick<globalThis.Storage, "getItem" | "setItem" | "removeItem">;
const journalError = () => new Error("本机原导出身份无法完整保存或读取，请保留记录并核对原导出；没有发送新导出。");
const notDispatchedEvidence = Symbol("live film export has not called its POST");
export const filmExportStorageKey = (scope: FilmExportScope) => `orafo:film-export:v1:${scope.workspaceId}:${scope.actorId}:${scope.projectId}:${scope.branchId}`;

/** The existing v1 value remains an identity hint, never an executable retry queue. */
export class FilmExportJournal {
  constructor(readonly scope: FilmExportScope, readonly storage?: Storage) {}
  private check(value: PreparedFilmExport) {
    verifyPreparedFilmExport(value);
    if (value.workspaceId !== this.scope.workspaceId || value.actorId !== this.scope.actorId || value.projectId !== this.scope.projectId || value.request.branchId !== this.scope.branchId) throw journalError();
  }
  read(): PreparedFilmExport | null {
    try {
      if (!this.storage) throw journalError();
      const raw = this.storage.getItem(filmExportStorageKey(this.scope));
      if (raw === null) return null;
      const value = JSON.parse(raw) as PreparedFilmExport;
      this.check(value); return value;
    } catch { throw journalError(); }
  }
  write(value: PreparedFilmExport, expectedOriginal: PreparedFilmExport | null = this.read()) {
    this.check(value);
    try {
      if (!this.storage) throw journalError();
      if (JSON.stringify(this.read()) !== JSON.stringify(expectedOriginal)) throw new Error("另一窗口已有原导出，请重新打开核对，未覆盖其身份或发送新导出。");
      const raw = JSON.stringify(value), key = filmExportStorageKey(this.scope);
      this.storage.setItem(key, raw);
      if (this.storage.getItem(key) !== raw) throw journalError();
    } catch (error) { if (error instanceof Error && error.message.startsWith("另一窗口")) throw error; throw journalError(); }
  }
  requireOriginal(value: PreparedFilmExport) {
    if (JSON.stringify(this.read()) !== JSON.stringify(value)) throw new Error("原导出身份已在另一窗口改变，停止后续发送。");
  }
  recordNotDispatched(value: PreparedFilmExport, original: PreparedFilmExport | null, evidence: unknown) {
    if (evidence !== notDispatchedEvidence) throw journalError();
    this.check(value);
    if (!this.storage) throw journalError();
    // Only the live caller invokes this before calling its final POST. A
    // persisted prepared value or a later 404 never establishes non-dispatch.
    const key = filmExportStorageKey(this.scope), proofKey = `${key}:not_sent:${value.request.id}`;
    const proof = JSON.stringify({ schemaVersion: 1, state: "not_sent", scope: this.scope, prepared: value });
    this.storage.setItem(proofKey, proof);
    if (this.storage.getItem(proofKey) !== proof) throw journalError();
    if (JSON.stringify(this.read()) === JSON.stringify(value)) {
      if (original) this.storage.setItem(key, JSON.stringify(original));
      else this.storage.removeItem(key);
      if (JSON.stringify(this.read()) !== JSON.stringify(original)) throw journalError();
    }
    return this.read();
  }
}

export function requireSettledTimelineForExport(scope: FilmExportScope, journal = new TimelineCommandJournal(scope)) {
  if (journal.entries().some(operation => operation.state === "pending")) throw new Error("有剪辑原操作尚待核对，请先在时间线查询原操作，再明确导出。");
}

export function requireCurrentFilmExport(isCurrent: () => boolean) {
  if (!isCurrent()) throw new Error("页面或工程已切换，已停止后续导出；原剪辑和已受理身份保留。");
}

/** Each await is a navigation boundary; a stored original identity is never resent. */
export async function startJournaledFilmExport<T>(input: {
  journal: FilmExportJournal; isCurrent: () => boolean;
  prepare: () => Promise<PreparedFilmExport>;
  onPrepared: (value: PreparedFilmExport) => void;
  start: (value: PreparedFilmExport) => Promise<T>;
  beforePost?: () => void;
  onNotDispatched?: (currentOriginal: PreparedFilmExport | null) => void;
}) {
  requireCurrentFilmExport(input.isCurrent);
  const original = input.journal.read();
  const prepared = await input.prepare();
  requireCurrentFilmExport(input.isCurrent);
  input.journal.write(prepared, original);
  let dispatched = false;
  try {
    input.onPrepared(prepared);
    requireCurrentFilmExport(input.isCurrent);
    input.beforePost?.();
    input.journal.requireOriginal(prepared);
    dispatched = true;
    const result = await input.start(prepared);
    requireCurrentFilmExport(input.isCurrent);
    return result;
  } catch (error) {
    if (!dispatched) {
      const currentOriginal = input.journal.recordNotDispatched(prepared, original, notDispatchedEvidence);
      input.onNotDispatched?.(currentOriginal);
    }
    throw error;
  }
}
