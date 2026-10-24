import type { Project } from "@/lib/studio";
import { createEntityCommand, planCommands, planWarnings, type PlannedCommand } from "./diff";
import { OrafoApiError } from "./http";
import { snapshotToProject, type SyncIndex } from "./mapping";
import { rebaseProject } from "./rebase";
import { shownError } from "./shown-error";
import type { CommandResult, Snapshot } from "./types";
import { assertStructuredScriptRebase, structuredScriptConflict } from "./structured-script-save";

export type SyncDeps = {
  initial: { project: Project; index: SyncIndex };
  transport: (command: PlannedCommand, index: SyncIndex) => Promise<CommandResult>;
  fetchSnapshot: () => Promise<Snapshot>;
  onRemote: (project: Project) => void;
  onSnapshot?: (snapshot: Snapshot) => void;
  onError: (message: string) => void;
  debounceMs?: number;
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

  constructor(private readonly deps: SyncDeps) {
    this.state = deps.initial;
    this.basis = deps.initial.project;
  }

  get project() {
    return this.pending ?? this.state.project;
  }

  get index() {
    return this.state.index;
  }

  // Local writes include a strict adoption in flight as well as queued edits.
  // A plain snapshot read or legacy normalization is not a pending edit.
  get hasPendingEdits(): boolean {
    return this.pending !== null || this.drainingEdit || this.strictAdoption;
  }

  update(next: Project) {
    if (this.disposed) return;
    this.pending = next;
    this.schedule(this.deps.debounceMs ?? 500);
  }

  async flush() {
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = null;
    }
    await this.turn(async () => {
      if (this.pending && !this.blocked && !this.disposed) await this.drain();
    });
  }

  async refresh() {
    while (this.running) await this.running;
    const edited = !!this.pending;
    if (edited) await this.flush();
    await this.turn(() => this.reload(!edited));
  }

  /** Explicit model-proposal adoption never enters the ordinary rebase/retry queue. */
  async adoptCreationSkill(next: Project, sourceFingerprint: string, fingerprint: (project: Project) => string): Promise<Project> {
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

  async ensureEntity(cardId: string) {
    await this.flush();
    await this.turn(async () => {
      if (this.needsReload || this.indexIsStale()) await this.reload(false);
      const { virtual } = this.state.index;
      const command = cardId === virtual.script || cardId === virtual.shot ? createEntityCommand(this.state.project, cardId) : null;
      if (!command) return;
      this.needsReload = true;
      await this.send(command);
      await this.reload(false);
    });
  }

  resume() {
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
    await this.turn(() => this.reload(!this.pending));
    if (!this.disposed && this.blocked === 'auth') this.blocked = null;
  }

  async retryRefusedEdits() {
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

  private async send(command: PlannedCommand) {
    const assertWritable = () => { if (this.disposed || this.blocked === 'auth') throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '请重新核对当前账号和工程。' }); };
    const post = async (planned: PlannedCommand) => {
      assertWritable();
      const { index } = this.state;
      const ready = resolveExpected(index, planned);
      const result = await this.deps.transport(ready, index);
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

  private async sendAll(target: Project) {
    let refetch = false;
    for (const command of planCommands(this.state.project, target, this.state.index)) {
      await this.send(command);
      refetch ||= command.refetchAfter;
    }
    return refetch;
  }

  private async drain() {
    while (this.pending && !this.blocked && !this.disposed) {
      const edit = this.pending;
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
        if (refetch) {
          this.needsReload = true;
          await this.reload(!this.pending);
        }
      } catch (error) {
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
