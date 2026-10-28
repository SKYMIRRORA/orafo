import type { Project } from "@/lib/studio";
import { createEntityCommand, planCommands, planWarnings, type PlannedCommand } from "./diff";
import { OrafoApiError } from "./http";
import { snapshotToProject, type SyncIndex } from "./mapping";
import { rebaseProject } from "./rebase";
import { shownError } from "./shown-error";
import type { CommandResult, Snapshot } from "./types";
import { assertStructuredScriptRebase, structuredScriptConflict } from "./structured-script-save";
import { applyProjectEditProjection, mergeProjectEditDelta, projectEditFingerprint, projectEditProjection, sameProjectEditProjection, type ProjectEditDraftEntry, type ProjectEditDraftJournal, type ProjectEditProjection } from "./project-edit-draft";

export type ProjectEditRecoveryStatus = {
  kind: "recovered" | "conflict" | "storage-error";
  savedLocally: boolean;
  view: "local" | "server";
  alternatives: number;
  choices: { revision: string; updatedAt: number }[];
  selectedRevision: string | null;
  conflicts: string[];
  serverVersion: string;
  changedFields: string[];
  changedFieldCount: number;
  message: string;
};

export type SyncDeps = {
  initial: { project: Project; index: SyncIndex };
  transport: (command: PlannedCommand, index: SyncIndex, assertCurrent?: () => void) => Promise<CommandResult>;
  fetchSnapshot: () => Promise<Snapshot>;
  onRemote: (project: Project) => void;
  onSnapshot?: (snapshot: Snapshot) => void;
  onError: (message: string) => void;
  debounceMs?: number;
  editJournal?: ProjectEditDraftJournal;
};

const ADOPTIONS = ["take.select", "take.clear"];

function revisionOf(index: SyncIndex, id: string): number | undefined {
  if (id === index.projectId) return index.projectRevision;
  if (id === index.briefId) return index.briefRevision;
  if (index.entities[id]) return index.entities[id].revision;
  if (index.takes[id]) return index.takes[id].revision;
  for (const item of Object.values(index.entities)) if (item.boardItemId === id) return item.boardItemRevision;
  for (const item of Object.values(index.entities)) if (item.structuredDocument?.id === id) return item.structuredDocument.revision;
  for (const relation of Object.values(index.relations)) if (relation.id === id) return relation.revision;
  for (const note of Object.values(index.workbook)) if (note?.id === id) return note.revision;
  return undefined;
}

// A batch is planned at once but sent one command at a time, so each command must carry the revisions its predecessors produced.
export function resolveExpected(index: SyncIndex, command: PlannedCommand): PlannedCommand {
  return { ...command, expected: Object.fromEntries(Object.entries(command.expected).map(([id, planned]) => [id, revisionOf(index, id) ?? planned])) };
}

export function applyResult(index: SyncIndex, command: PlannedCommand, result: CommandResult) {
  if (Number.isFinite(result.projectRevision)) index.projectRevision = result.projectRevision;
  for (const [id, revision] of Object.entries(result.revisions ?? {})) {
    const entity = index.entities[id];
    if (entity) entity.revision = revision;
    const take = index.takes[id];
    if (take) take.revision = revision;
    for (const item of Object.values(index.entities)) if (item.boardItemId === id) item.boardItemRevision = revision;
    for (const item of Object.values(index.entities)) if (item.structuredDocument?.id === id) item.structuredDocument.revision = revision;
    for (const relation of Object.values(index.relations)) if (relation.id === id) relation.revision = revision;
    for (const note of Object.values(index.workbook)) if (note?.id === id) note.revision = revision;
    if (id === index.briefId) index.briefRevision = revision;
  }
  const id = typeof command.payload.id === "string" ? command.payload.id : "";
  if (command.type === "entity.update" && command.payload.properties && index.entities[id]) {
    index.entities[id].properties = { ...(command.payload.properties as Record<string, unknown>) };
  }
  if (command.type === "take.select" && index.takes[id]) {
    const { entityId } = index.takes[id];
    for (const [takeId, take] of Object.entries(index.takes)) if (take.entityId === entityId) take.selected = takeId === id;
  }
  if (command.type === "take.clear") for (const take of Object.values(index.takes)) if (take.entityId === command.payload.entityId) take.selected = false;
  if (command.type === "project.update" && Array.isArray(command.payload.tags)) index.tags = [...(command.payload.tags as string[])];
}

const retryable = (error: unknown) => !(error instanceof OrafoApiError) || error.status === 0 || error.status === 429 || error.status >= 500;
const revisionConflict = (error: unknown) => error instanceof OrafoApiError && error.code === "revision_conflict";
// Every generated image lands as a take and bumps the project revision, so an edit saved during generation can conflict
// several times in a row. Past this many replays of one batch the object keeps changing elsewhere, and recover() loads the
// newest version and says so.
const MAX_REPLAYS = 3;

export class ProjectSync {
  private state: { project: Project; index: SyncIndex };
  // The version the editor's queued edits start from. A snapshot read without being shown moves state.project past it;
  // queued edits are then merged onto state.project field by field, so they cannot undo what that snapshot brought in.
  private basis: Project;
  private pending: Project | null = null;
  private drainingEdit = false;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private running: Promise<void> | null = null;
  private blocked: "auth" | "refused" | null = null;
  private disposed = false;
  private retryDelay = 0;
  // Set after any structural change or failure; only a successful reload clears it, so the next plan never uses a stale index.
  private needsReload = false;
  private strictAdoption = false;
  private journalEntry: ProjectEditDraftEntry | null = null;
  private journalSource: ProjectEditDraftEntry | null = null;
  private journalBase: Project | null = null;
  private journalBaseRevision = "";
  private journalError: string | null = null;
  private recoveryHold = false;
  private recoveryConflict = false;
  private recoveryView: "local" | "server" = "local";
  private recoveryProject: Project | null = null;
  private recoveryAlternatives = 0;
  private recoverySaving = false;
  private recoveryBase: ProjectEditProjection | null = null;
  private recoveryDraft: ProjectEditProjection | null = null;
  private recoveryConflicts: string[] = [];
  private recoveryEpoch = 0;

  constructor(private readonly deps: SyncDeps) {
    this.state = deps.initial;
    this.basis = deps.initial.project;
    const cached = deps.editJournal?.read();
    this.journalError = cached?.error ?? null;
    if (cached?.entry) {
      const entry = cached.entry;
      this.recoveryAlternatives = cached.alternatives;
      const merged = mergeProjectEditDelta(this.state.project, entry.base, entry.draft);
      if (sameProjectEditProjection(this.state.project, merged.project)) {
        deps.editJournal?.acknowledge(entry.revision);
      } else {
        this.journalEntry = this.journalSource = entry;
        this.journalBase = applyProjectEditProjection(this.state.project, entry.base);
        this.journalBaseRevision = entry.baseRevision;
        this.recoveryHold = true;
        this.recoveryBase = entry.base; this.recoveryDraft = entry.draft;
        this.rebuildRecovery();
      }
    }
  }

  get project() {
    if (this.recoveryHold) return this.recoveryView === "local" ? this.recoveryProject ?? this.state.project : this.state.project;
    return this.pending ?? this.state.project;
  }

  get index() {
    return this.state.index;
  }

  // Local writes include a strict adoption in flight as well as queued edits.
  // A plain snapshot read or legacy normalization is not a pending edit.
  get hasPendingEdits(): boolean {
    return this.recoveryHold || this.pending !== null || this.drainingEdit || this.strictAdoption;
  }

  get editRecovery(): ProjectEditRecoveryStatus | null {
    if (!this.recoveryHold && !this.journalError) return null;
    const cached = this.deps.editJournal?.read(), error = this.journalError ?? cached?.error ?? null;
    const current = projectEditProjection(this.state.project);
    const changedFields = this.journalEntry ? Object.keys(this.journalEntry.base).filter(key =>
      JSON.stringify(this.journalEntry!.base[key as keyof typeof current]) !== JSON.stringify(current[key as keyof typeof current])) : [];
    return {
      kind: this.recoveryHold ? this.recoveryConflict ? "conflict" : "recovered" : "storage-error",
      savedLocally: !error,
      view: this.recoveryView,
      alternatives: cached?.alternatives ?? this.recoveryAlternatives,
      choices: (cached?.choices ?? []).map(entry => ({ revision: entry.revision, updatedAt: entry.updatedAt })),
      selectedRevision: this.journalEntry?.revision ?? null,
      conflicts: [...this.recoveryConflicts],
      serverVersion: projectEditFingerprint(this.state.index),
      changedFields,
      changedFieldCount: changedFields.length,
      message: error ?? (this.recoveryConflict
        ? "服务端版本已变化。仅本机实际修改叠入恢复预览，冲突仍待核对，尚未提交。"
        : "已恢复本机未保存编辑；尚未重新提交，请核对后明确保存恢复稿。"),
    };
  }

  private rebuildRecovery() {
    if (!this.recoveryHold || !this.recoveryBase || !this.recoveryDraft) return;
    const merged = mergeProjectEditDelta(this.state.project, this.recoveryBase, this.recoveryDraft);
    this.recoveryProject = merged.project; this.recoveryConflicts = merged.conflicts;
    this.recoveryConflict = this.journalBaseRevision !== projectEditFingerprint(this.state.index)
      || !sameProjectEditProjection(this.state.project, this.recoveryBase) || merged.conflicts.length > 0;
  }

  private keepEdit(next: Project) {
    if (!this.deps.editJournal) return;
    this.journalBase ??= structuredClone(this.state.project);
    this.journalBaseRevision ||= projectEditFingerprint(this.state.index);
    const result = this.deps.editJournal.write(this.journalBase, this.journalBaseRevision, next);
    const previousError = this.journalError;
    this.journalError = result.error;
    if (result.entry) this.journalEntry = result.entry;
    if (this.journalError && this.journalError !== previousError) this.deps.onError(this.journalError);
  }

  private keepRecoveryEdit() {
    if (!this.recoveryBase || !this.recoveryDraft) return;
    this.journalBase = applyProjectEditProjection(this.state.project, this.recoveryBase);
    this.keepEdit(applyProjectEditProjection(this.state.project, this.recoveryDraft));
  }

  private keepOrdinaryEdit(edit: Project) {
    if (!this.deps.editJournal) return;
    try {
      const authoredBase = projectEditProjection(this.basis), authoredDraft = projectEditProjection(edit);
      const composed = mergeProjectEditDelta(this.state.project, authoredBase, authoredDraft).project;
      // Store the inverse author delta as the basis, advancing only fields the
      // author did not change. A fresh GET must never become an authored edit.
      this.journalBase = mergeProjectEditDelta(composed, authoredDraft, authoredBase).project;
      this.journalBaseRevision = projectEditFingerprint(this.state.index);
      this.keepEdit(composed);
    } catch {
      const error = "本机工程草稿未能核对保存；当前内容仍保留在页面中，请勿关闭。";
      if (this.journalError !== error) this.deps.onError(error);
      this.journalError = error;
    }
  }

  private confirmEditJournal() {
    const entry = this.journalEntry;
    if (this.journalError || !entry || !sameProjectEditProjection(projectEditProjection(this.state.project), entry.draft)) return false;
    this.clearEditJournal();
    return true;
  }

  private clearEditJournal() {
    const entry = this.journalEntry;
    if (entry) this.deps.editJournal?.acknowledge(entry.revision);
    if (this.journalSource) this.deps.editJournal?.acknowledge(this.journalSource.revision);
    this.journalEntry = this.journalSource = null;
    this.journalBase = null;
    this.journalBaseRevision = "";
    this.journalError = null;
    this.recoveryBase = this.recoveryDraft = null; this.recoveryConflicts = [];
  }

  async viewServerVersion(): Promise<Project> {
    if (this.disposed) throw new Error("工程已离开，未继续读取或恢复。");
    await this.turn(() => this.reload(false));
    if (this.disposed) throw new Error("工程已离开，本机恢复稿仍保留。");
    if (this.recoveryHold) this.recoveryView = "server";
    this.deps.onRemote(this.project);
    return this.project;
  }

  viewRecoveredEdits(): Project {
    if (this.disposed) throw new Error("工程已离开，本机恢复稿仍保留。");
    if (this.recoveryHold && this.journalEntry) {
      this.recoveryView = "local";
      this.rebuildRecovery();
      this.deps.onRemote(this.project);
    }
    return this.project;
  }

  async selectRecoveredDraft(revision: string): Promise<Project> {
    if (this.disposed) throw new Error("账号或工程范围已离开，本机稿仍保留。");
    if (this.recoverySaving) throw new Error("恢复稿正在核对保存，请等待本次结果。");
    const journal = this.deps.editJournal;
    if (!journal || !this.recoveryHold || !this.recoveryBase || !this.recoveryDraft) throw new Error("当前没有可选择的本机恢复稿。");
    await this.turn(async () => {
      if (this.disposed) throw new Error("工程已离开，未切换本机稿。");
      const selected = journal.readRevision(revision);
      if (selected.error || !selected.entry) throw new Error(selected.error ?? "这份本机稿已不可读取，当前内容仍保留。");
      if (selected.entry.revision === this.journalEntry?.revision && !this.journalError) return;
      const backup = journal.checkpoint(applyProjectEditProjection(this.state.project, this.recoveryBase!), this.journalBaseRevision, applyProjectEditProjection(this.state.project, this.recoveryDraft!));
      if (!backup.entry || backup.error) { this.journalError = backup.error ?? "当前本机稿未能另存，未切换。"; this.deps.onRemote(this.project); throw new Error(this.journalError); }
      const entry = selected.entry;
      const active = journal.write(applyProjectEditProjection(this.state.project, entry.base), entry.baseRevision, applyProjectEditProjection(this.state.project, entry.draft));
      if (!active.entry || active.error) { this.journalError = active.error ?? "所选本机稿尚未确认保存，未切换。"; this.deps.onRemote(this.project); throw new Error(this.journalError); }
      this.journalEntry = active.entry; this.journalSource = entry; this.journalError = null;
      this.journalBase = applyProjectEditProjection(this.state.project, entry.base); this.journalBaseRevision = entry.baseRevision;
      this.recoveryBase = entry.base; this.recoveryDraft = entry.draft; this.recoveryView = "local"; this.recoveryEpoch++;
      const cached = journal.read(); this.recoveryAlternatives = cached.alternatives; this.journalError = cached.error;
      this.rebuildRecovery(); this.deps.onRemote(this.project);
    });
    return this.project;
  }

  async saveRecoveredEdits(options?: { expectedServerVersion?: string }): Promise<Project> {
    if (!this.recoveryHold || !this.journalEntry) throw new Error("当前没有待确认的本机恢复稿。");
    if (this.recoverySaving) throw new Error("恢复稿正在核对保存，请等待本次结果。");
    const assertActive = () => { if (this.disposed) throw new Error("账号或工程范围已离开，本机恢复稿仍保留。"); };
    assertActive();
    let saved: Project | undefined;
    this.recoverySaving = true;
    try { await this.turn(async () => {
      assertActive();
      await this.reload(false);
      assertActive();
      const entry = this.journalEntry!;
      const submittedBase = structuredClone(this.recoveryBase!), submittedDraft = structuredClone(this.recoveryDraft!), submittedEpoch = this.recoveryEpoch;
      const wanted = projectEditProjection(mergeProjectEditDelta(this.state.project, submittedBase, submittedDraft).project);
      const freshVersion = projectEditFingerprint(this.state.index);
      if (options?.expectedServerVersion !== undefined && options.expectedServerVersion !== freshVersion) {
        this.recoveryConflict = true;
        this.deps.onRemote(this.project);
        throw new Error("核对后服务端版本又有变化，未保存本机编辑。请重新查看服务端版本。");
      }
      if (sameProjectEditProjection(projectEditProjection(this.state.project), wanted)) {
        this.clearEditJournal();
        this.recoveryHold = false;
        this.recoveryProject = null;
        saved = this.state.project;
      } else {
        if (options?.expectedServerVersion === undefined && (entry.baseRevision !== freshVersion
          || !sameProjectEditProjection(projectEditProjection(this.state.project), entry.base))) {
          this.recoveryConflict = true;
          this.deps.onRemote(this.project);
          throw new Error("服务端版本已变化，未提交或自动合并恢复稿。请对照两份内容后再编辑。");
        }
        const target = applyProjectEditProjection(this.state.project, wanted);
        try {
          // Recovery is an explicit, single attempt. It never enters the ordinary rebase/retry queue.
          await this.sendAll(target, assertActive);
          assertActive();
          await this.reload(false);
          assertActive();
          if (!sameProjectEditProjection(this.state.project, mergeProjectEditDelta(this.state.project, submittedBase, submittedDraft).project)) throw new Error("服务端回读与恢复稿不一致。");
          if (this.recoveryEpoch === submittedEpoch) {
            this.clearEditJournal();
            this.recoveryHold = false;
            this.recoveryProject = null;
          } else {
            // Typing during the save remains a separate, held draft on the now-confirmed basis.
            this.deps.editJournal?.acknowledge(entry.revision);
            if (this.journalSource) this.deps.editJournal?.acknowledge(this.journalSource.revision);
            this.journalSource = null;
            this.journalBase = structuredClone(this.state.project);
            this.journalBaseRevision = projectEditFingerprint(this.state.index);
            const acknowledgedBase = mergeProjectEditDelta(applyProjectEditProjection(this.state.project, this.recoveryBase!), submittedBase, submittedDraft).project;
            const remaining = mergeProjectEditDelta(this.state.project, projectEditProjection(acknowledgedBase), this.recoveryDraft!).project;
            this.recoveryBase = projectEditProjection(this.state.project); this.recoveryDraft = projectEditProjection(remaining);
            this.rebuildRecovery(); this.keepEdit(remaining);
          }
          this.recoveryConflict = false;
          saved = this.project;
        } catch (error) {
          this.needsReload = true;
          this.recoveryConflict = true;
          this.deps.onRemote(this.project);
          throw new Error(`恢复稿尚未确认保存，本机内容已保留：${shownError(error, "请查看服务端版本后核对")}`);
        }
      }
      this.deps.onRemote(this.project);
    }); } finally { this.recoverySaving = false; }
    return saved!;
  }

  update(next: Project) {
    if (this.disposed) return;
    if (this.recoveryHold) {
      if (this.recoveryView === "server") {
        this.deps.onError("本机恢复稿仍保留。请先返回恢复稿核对，未覆盖任一版本。");
        this.deps.onRemote(this.state.project);
        return;
      }
      // Reverse only the previous user delta to advance untouched field bases to the
      // current composed view. Fresh server additions never become local additions.
      const base = mergeProjectEditDelta(this.recoveryProject!, this.recoveryDraft!, this.recoveryBase!).project;
      this.recoveryBase = projectEditProjection(base); this.recoveryDraft = projectEditProjection(next); this.recoveryEpoch++;
      this.rebuildRecovery(); this.keepRecoveryEdit();
      this.deps.onRemote(this.project);
      return;
    }
    this.keepOrdinaryEdit(next);
    this.pending = next;
    this.schedule(this.deps.debounceMs ?? 500);
  }

  async flush() {
    if (this.recoveryHold) return;
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = null;
    }
    await this.turn(async () => {
      if (this.pending && !this.blocked && !this.disposed) await this.drain();
    });
  }

  async refresh() {
    if (this.recoveryHold) { await this.turn(() => this.reload(false)); this.deps.onRemote(this.project); return; }
    while (this.running) await this.running;
    const edited = !!this.pending;
    if (edited) await this.flush();
    await this.turn(() => this.reload(!edited));
  }

  /** Explicit model-proposal adoption never enters the ordinary rebase/retry queue. */
  async adoptCreationSkill(next: Project, sourceFingerprint: string, fingerprint: (project: Project) => string): Promise<Project> {
    if (this.recoveryHold) throw new Error("请先核对并明确保存本机恢复稿，再采用创作方案。");
    if (this.strictAdoption) throw new Error("创作方案正在保存，请等待原保存结果。");
    this.strictAdoption = true;
    if (this.timer) { clearTimeout(this.timer); this.timer = null; }
    let saved: Project | undefined;
    try {
      await this.turn(async () => {
        const branchId = this.state.index.branchId;
        const wanted = fingerprint(next);
        const assertActive = () => {
          if (this.disposed || next.id !== this.state.project.id || branchId !== this.state.index.branchId) throw new Error("工程或分支已切换，原方案没有继续保存。");
        };
        const assertLocal = () => {
          assertActive();
          const local = fingerprint(this.project);
          if (local !== sourceFingerprint && local !== wanted) throw new Error("当前稿件已改变，旧创作方案没有覆盖新稿。");
        };
        assertLocal();
        // Existing user edits still use their normal queue. The model candidate
        // itself is never enqueued, including after a failed or unknown POST.
        let presentation = this.pending ?? next;
        const detachedCandidate = wanted !== sourceFingerprint && this.pending !== null && fingerprint(this.pending) === wanted;
        if (detachedCandidate) this.pending = null;
        if (this.pending) {
          if (this.blocked) throw new Error("当前工程还有未保存的修改，请先核对原保存结果。");
          await this.drain();
          if (this.pending || this.blocked) throw new Error("当前工程尚未完成保存，创作方案已保留。");
        }
        assertActive();
        await this.reload(false);
        assertActive();
        if (this.pending) presentation = this.pending;
        const remote = fingerprint(this.state.project);
        if (remote !== sourceFingerprint && remote !== wanted) throw new Error("服务端稿件或引用已改变，旧创作方案没有覆盖新稿。");
        if (this.pending && ![sourceFingerprint, wanted].includes(fingerprint(this.pending))) throw new Error("保存核对时稿件已改变，创作方案已保留。");
        const requested = preserveCreationPresentation(next, presentation);
        if (remote !== wanted) {
          const warnings = planWarnings(this.state.project, requested, this.state.index);
          if (warnings.length) throw new Error(warnings[0]);
          const commands = planCommands(this.state.project, requested, this.state.index);
          if (commands.some(command => !["entity.create", "entity.update", "relation.create", "board.move", "script.save"].includes(command.type))) throw new Error("这份创作方案包含范围外操作，没有写入。");
          for (const command of commands) {
            assertActive();
            if (this.pending && ![sourceFingerprint, wanted].includes(fingerprint(this.pending))) throw new Error("保存期间出现新稿，剩余创作修改没有继续写入。");
            // One CAS attempt only. In particular, a 409 must never reach
            // drain()'s field-wise rebase and overwrite another author's text.
            await this.send(command);
          }
          await this.reload(false);
          assertActive();
          if (fingerprint(this.state.project) !== wanted) throw new Error("尚未回读到完整创作方案，请核对原保存结果。");
        }
        if (this.pending && ![sourceFingerprint, wanted].includes(fingerprint(this.pending))) throw new Error("保存期间稿件已改变，原结果已保留供核对。");
        const latestPresentation = this.pending ?? presentation;
        saved = preserveCreationPresentation(this.state.project, latestPresentation);
        if (this.pending) this.pending = saved;
        if (detachedCandidate) this.blocked = null;
        this.basis = this.state.project;
        this.deps.onRemote(saved);
      });
      if (!saved) throw new Error("创作方案尚未确认保存。");
      return saved;
    } catch (error) {
      // No candidate is retained in pending and no timer is scheduled for it.
      // A later explicit attempt may confirm sameNext, but a partial batch or
      // another author's content never becomes permission to rebase this draft.
      this.needsReload = true;
      if (!this.disposed) await this.turn(async () => { if (!this.disposed) await this.reload(true); }).catch(() => undefined);
      throw error;
    } finally {
      this.strictAdoption = false;
      if (this.pending && !this.blocked && !this.disposed) this.schedule(this.deps.debounceMs ?? 500);
    }
  }

  async ensureEntity(cardId: string, assertCurrent?: () => void) {
    assertCurrent?.();
    if (this.recoveryHold) throw new Error("请先核对并明确保存本机恢复稿。");
    await this.flush();
    assertCurrent?.();
    await this.turn(async () => {
      assertCurrent?.();
      if (this.needsReload || this.indexIsStale()) await this.reload(false);
      assertCurrent?.();
      const { virtual } = this.state.index;
      const command = cardId === virtual.script || cardId === virtual.shot ? createEntityCommand(this.state.project, cardId) : null;
      if (!command) return;
      this.needsReload = true;
      await this.send(command, assertCurrent);
      assertCurrent?.();
      await this.reload(false);
    });
  }

  resume() {
    if (this.recoveryHold) return;
    // Session refresh only recovers authentication. A refused edit needs an
    // explicit save retry, not an unrelated session change.
    if (this.blocked === "refused") return;
    if (this.disposed) return;
    this.blocked = null;
    this.needsReload = true;
    void this.flush();
  }

  suspend() {
    this.blocked = 'auth';
    if (this.timer) clearTimeout(this.timer);
    this.timer = null;
  }

  async revalidate() {
    if (this.disposed) return;
    // The owning Store has already verified its session. A recovered local
    // edit remains held for explicit comparison/save, without a background GET.
    if (this.recoveryHold) {
      if (this.blocked === 'auth') this.blocked = null;
      return;
    }
    await this.turn(() => this.reload(!this.pending));
    if (!this.disposed && this.blocked === 'auth') this.blocked = null;
  }

  async retryRefusedEdits() {
    if (this.recoveryHold) return;
    if (this.blocked !== "refused" || this.disposed) return;
    this.blocked = null;
    // Permissions and revisions may have changed since the refusal. Read them
    // before planning, including commands that already succeeded in the batch.
    this.needsReload = true;
    await this.flush();
  }

  // The page is closing: there is no time to chain revisions, so every pending command leaves at once.
  flushNow() {
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = null;
    }
    if (this.recoveryHold) { this.keepRecoveryEdit(); return; }
    if (this.pending) this.keepOrdinaryEdit(this.pending);
    if (!this.pending || this.blocked || this.disposed || this.strictAdoption) return;
    const edit = this.pending;
    this.pending = null;
    const target = this.onto(edit);
    const index = this.state.index;
    const commands = planCommands(this.state.project, target, index);
    // Two commands guarding the same card revision cannot both succeed at once; the edit is kept and the adoption is left to redo.
    const guarded = new Set(commands.filter((command) => !ADOPTIONS.includes(command.type)).flatMap((command) => Object.keys(command.expected)));
    for (const command of commands) {
      if (ADOPTIONS.includes(command.type) && command.entityIds.some((id) => guarded.has(id))) continue;
      void this.deps.transport(command, index).catch(() => undefined);
    }
    this.state = { ...this.state, project: target };
    this.basis = edit;
  }

  dispose() {
    if (this.recoveryHold) this.keepRecoveryEdit();
    else if (this.pending) this.keepOrdinaryEdit(this.pending);
    this.disposed = true;
    if (this.timer) clearTimeout(this.timer);
  }

  private schedule(ms: number) {
    if (this.timer) clearTimeout(this.timer);
    this.timer = setTimeout(() => {
      this.timer = null;
      void this.flush();
    }, ms);
  }

  // Sends and snapshot reads take turns, so a snapshot never replaces the index while a command is on its way.
  private async turn(task: () => Promise<void>) {
    while (this.running) await this.running;
    const run = task();
    this.running = run.catch(() => undefined).finally(() => {
      this.running = null;
    });
    await run;
  }

  private onto(edit: Project) {
    assertStructuredScriptRebase(this.basis.script.prompt, edit.script.prompt, this.state.project.script.prompt, !!this.state.index.entities[this.state.project.script.id]?.structured);
    return this.basis === this.state.project ? edit : rebaseProject(this.basis, edit, this.state.project);
  }

  private indexIsStale() {
    const { project, index } = this.state;
    const known = (id: string) => !!index.entities[id] || id === index.virtual.script || id === index.virtual.shot;
    return ![project.script, ...project.characters, ...project.scenes, ...project.shots].every((card) => known(card.id));
  }

  private async send(command: PlannedCommand, assertCurrent?: () => void) {
    const assertWritable = () => {
      assertCurrent?.();
      if (this.disposed) throw new Error("账号或工程范围已离开，未继续提交编辑。");
      if (this.blocked === 'auth') throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '请重新核对当前账号和工程。' });
    };
    const post = async (planned: PlannedCommand) => {
      assertWritable();
      const { index } = this.state;
      const ready = resolveExpected(index, planned);
      const result = assertCurrent ? await this.deps.transport(ready, index, assertCurrent) : await this.deps.transport(ready, index);
      assertWritable();
      applyResult(index, ready, result);
    };
    try {
      await post(command);
    } catch (error) {
      if (command.type === "script.save" && revisionConflict(error)) throw structuredScriptConflict();
      const id = String(command.payload.id ?? "");
      const item = this.state.index.entities[id];
      if (!(command.type === "entity.delete" && error instanceof OrafoApiError && error.code === "resource_in_use" && item?.boardItemId)) throw error;
      await post({ type: "board.item.delete", payload: { id: item.boardItemId }, entityIds: [id], expected: { [item.boardItemId]: item.boardItemRevision ?? 0 }, refetchAfter: true });
    }
  }

  private async sendAll(target: Project, assertActive?: () => void) {
    let refetch = false;
    for (const command of planCommands(this.state.project, target, this.state.index)) {
      assertActive?.();
      await this.send(command);
      refetch ||= command.refetchAfter;
    }
    return refetch;
  }

  private async drain() {
    while (this.pending && !this.blocked && !this.disposed) {
      const edit = this.pending;
      this.keepOrdinaryEdit(edit);
      this.pending = null;
      this.drainingEdit = true;
      try {
        if (this.needsReload || this.indexIsStale()) await this.reload(false);
        let target = this.onto(edit);
        const warnings = planWarnings(this.state.project, target, this.state.index);
        let refetch = false;
        for (let replays = 0; ; replays += 1) {
          try {
            refetch = (await this.sendAll(target)) || replays > 0;
            break;
          } catch (error) {
            if (replays === MAX_REPLAYS || !revisionConflict(error)) throw error;
            const base = this.state.project;
            await this.reload(false);
            assertStructuredScriptRebase(base.script.prompt, target.script.prompt, this.state.project.script.prompt, !!this.state.index.entities[this.state.project.script.id]?.structured);
            target = rebaseProject(base, target, this.state.project);
          }
        }
        this.state = { ...this.state, project: target };
        this.basis = edit;
        this.retryDelay = 0;
        for (const warning of warnings) this.deps.onError(warning);
        if (refetch || this.journalEntry) {
          this.needsReload = true;
          await this.reload(!this.pending);
          if (!this.pending && sameProjectEditProjection(projectEditProjection(this.state.project), projectEditProjection(target))) this.clearEditJournal();
          else this.confirmEditJournal();
        }
      } catch (error) {
        if (this.disposed) { this.pending ??= edit; return; }
        this.needsReload = true;
        await this.recover(error, edit);
        return;
      } finally {
        this.drainingEdit = false;
      }
    }
  }

  private async recover(error: unknown, target: Project) {
    if (this.disposed) return;
    if (error instanceof OrafoApiError && error.status === 401) {
      this.blocked = "auth";
      this.pending ??= target;
      return;
    }
    if (error instanceof OrafoApiError && [400, 403, 422].includes(error.status)) {
      // A definitive refusal is not a saved receipt. Keep even newer typing
      // queued during the request, and do not replace it with the old server
      // snapshot or retry in the background. Only an explicit save retry can
      // release this refusal; every command still goes through server validation.
      this.blocked = "refused";
      this.pending ??= target;
      await this.reload(false).catch(() => undefined);
      this.deps.onError(`保存失败：${shownError(error, "请再试一次")}；未保存的修改已保留`);
      return;
    }
    if (!retryable(error)) {
      this.pending = null;
      await this.reload(true).catch(() => undefined);
      this.deps.onError(revisionConflict(error) ? "内容已在别处更新，已载入最新版本" : `保存失败：${shownError(error, "请再试一次")}`);
      return;
    }
    this.pending ??= target;
    await this.reload(false).catch(() => undefined);
    this.deps.onError("暂时连不上本机服务，修改会在恢复后自动保存");
    this.retryDelay = Math.min((this.retryDelay || 1000) * 2, 30000);
    this.schedule(this.retryDelay);
  }

  private async reload(announce: boolean) {
    if (this.disposed) return;
    const snapshot = await this.deps.fetchSnapshot();
    if (this.disposed) return;
    this.state = snapshotToProject(snapshot);
    // Preserve typing that arrived during the GET, including a local-storage failure.
    this.rebuildRecovery();
    this.needsReload = false;
    this.deps.onSnapshot?.(snapshot);
    // An edit queued while the snapshot was loading must not be replaced on screen by it.
    if (!announce || this.pending) return;
    this.basis = this.state.project;
    this.deps.onRemote(this.state.project);
  }
}

/** A slow save must not roll back newer chat, canvas positions or editor settings. */
function preserveCreationPresentation(target: Project, current: Project): Project {
  const card = <T extends Project["script"]>(value: T, existing?: Project["script"]): T => existing ? {
    ...value, position: existing.position, messages: existing.messages,
    ...(value.id === target.script.id ? { scriptStudio: existing.scriptStudio } : {}),
  } : value;
  return { ...target, favorite: current.favorite,
    script: card(target.script, current.script.id === target.script.id ? current.script : undefined),
    characters: target.characters.map(value => card(value, current.characters.find(existing => existing.id === value.id))),
    scenes: target.scenes.map(value => card(value, current.scenes.find(existing => existing.id === value.id))),
    shots: target.shots.map(value => card(value, current.shots.find(existing => existing.id === value.id))),
  };
}
