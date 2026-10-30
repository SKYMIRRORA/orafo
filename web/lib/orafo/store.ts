import { arrangePipeline, createProject, normalizeMessages, normalizeProject, type ChatTurn, type Mode, type Project, type FilmImageReview } from "@/lib/studio";
import { remapConversationMetadata } from "./conversation-history";
import { captionEditCommand, speechCaptionCommand, speechCaptionId, speechClipCommand } from "./caption";
import { filmAssemblyCommands, presentFilmTimeline, type TimelineCaption, type TimelineClip } from "./timeline";
import { film600Coverage } from "./film-600-coverage";
import { parseFilmContinuity } from "./film-continuity";
import { parseFilmImageReviews } from "./film-image-review-schema";
import { filmImageSourceFresh } from "./film-production";
import { planCommands, type PlannedCommand } from "./diff";
import { assetUrl, snapshotToProject, TAG } from "./mapping";
import { ProjectProduction } from "./production";
import { createProjectRow as remoteCreateProjectRow, duplicateProjectRemote as remoteDuplicateProject, getSnapshot as remoteSnapshot, listProjectRows as remoteListProjects, sendCommand as remoteCommand, sendLeasedCommand as remoteLeasedCommand, stillFrameCommands, uploadAsset as remoteUpload } from "./projects";
import { cancelRun, createImageRun, getRun, listRuns, resumeRun } from "./runtime";
import { createImageBatch, getImageBatch } from './runtime-image-batch';
import { applyResult, ProjectSync } from "./sync";
import { ProjectEditDraftJournal } from "./project-edit-draft";
import { OrafoApiError } from "./http";
import { withoutImportedLaunchIntent } from "./project-import-safety";
import { creationSkillFingerprint } from "./creation-skills";
import type { CaptionRow, ClipRow, Session, Snapshot } from "./types";
import { getSessionScope, onSessionScope, sessionIdentity, sessionScopeMatches } from './session-scope';
import { TimelineCommandJournal } from "./timeline-command-journal";
import { projectListPartialLoadNotice } from "./project-list-state";

export type NewProjectInput = Parameters<typeof createProject>[0];

const GO_KIND: Record<Mode, string> = { agent: "narrative", video: "narrative", image: "visual", audio: "audio" };
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const chatKey = (namespace: string, projectId: string, cardId: string) => `orafo:chat:v2:${encodeURIComponent(namespace)}:${projectId}:${cardId}`;

function cardsOf(project: Project) {
  return [project.script, ...project.characters, ...project.scenes, ...project.shots];
}

export function withChats(project: Project, namespace?: string): Project {
  const read = (id: string): ChatTurn[] => {
    try {
      // Old keys have no author/workspace identity and remain on disk only.
      // Never infer their owner from whoever happens to be signed in now.
      const raw = namespace ? localStorage.getItem(chatKey(namespace, project.id, id)) : null;
      return raw ? normalizeMessages(JSON.parse(raw)).slice(-40) : [];
    } catch {
      return [];
    }
  };
  return {
    ...project,
    script: { ...project.script, messages: project.script.scriptStudio || project.script.messages?.length ? project.script.messages ?? [] : read(project.script.id) },
    characters: project.characters.map((c) => ({ ...c, messages: read(c.id) })),
    scenes: project.scenes.map((c) => ({ ...c, messages: read(c.id) })),
    shots: project.shots.map((c) => ({ ...c, messages: read(c.id) })),
  };
}

function saveChats(project: Project, namespace: string) {
  try {
    for (const card of cardsOf(project)) {
      if (card.messages?.length) localStorage.setItem(chatKey(namespace, project.id, card.id), JSON.stringify(card.messages.slice(-40)));
      else localStorage.removeItem(chatKey(namespace, project.id, card.id));
    }
  } catch {
    // Chat history is a personal convenience; a full quota must not block saving the work itself.
  }
}

function remapProjectConversations(project: Project, remap: ReadonlyMap<string, string>): Project {
  const studio = project.script.scriptStudio;
  if (!studio) return project;
  const liveIds = new Set(cardsOf(project).map(card => card.id));
  const nodeSessions = Object.fromEntries(Object.entries(studio.nodeSessions ?? {}).flatMap(([id, value]) => {
    const cardId = remap.get(id);
    return cardId && liveIds.has(cardId) ? [[cardId, { messages: normalizeMessages(value.messages).slice(-40).map(message => ({ ...message, text: message.text.slice(0, 4000) })), issues: value.issues }]] : [];
  }));
  const { conversationHistory: _history, conversationHeads: _heads, ...rest } = studio;
  return { ...project, script: { ...project.script, scriptStudio: { ...rest, nodeSessions, ...remapConversationMetadata(studio, remap) } } };
}

export function seedWithUuids(seed: Project, all = false): Project {
  const remap = new Map<string, string>();
  const fresh = (id: string) => {
    if (!all && UUID.test(id)) { remap.set(id, id); return id; }
    if (!remap.has(id)) remap.set(id, crypto.randomUUID());
    return remap.get(id) as string;
  };
  const continuity = (value: Project["shots"][number]["filmContinuity"]) => {
    if (value === undefined) return undefined;
    const parsed = parseFilmContinuity(value, "shot");
    if (parsed.kind !== "shot") throw new Error("镜头连续性需要实际镜头结构");
    const source = structuredClone(parsed);
    const entity = (id: string, kind: "actor" | "scene") => {
      const cards = kind === "actor" ? seed.characters : seed.scenes;
      if (!cards.some(card => card.id === id)) throw new Error("镜头连续性引用的角色或场景不在本项目种子中");
      return fresh(id);
    };
    source.sceneId = entity(source.sceneId, "scene");
    for (const state of [source.startState, source.endState]) for (const actor of state.actors) actor.actorId = entity(actor.actorId, "actor");
    if (source.action.actorId) source.action.actorId = entity(source.action.actorId, "actor");
    if (source.action.target?.kind === "actor") source.action.target.id = entity(source.action.target.id, "actor");
    return source;
  };
  const next = {
    ...seed,
    script: { ...seed.script, id: fresh(seed.script.id) },
    characters: seed.characters.map((c) => ({ ...c, id: fresh(c.id), ...(all || !UUID.test(c.id) ? { filmImageReviews: undefined } : {}) })),
    scenes: seed.scenes.map((c) => ({ ...c, id: fresh(c.id), ...(all || !UUID.test(c.id) ? { filmImageReviews: undefined } : {}) })),
    shots: seed.shots.map((s) => ({ ...s, id: fresh(s.id), characters: (s.characters ?? []).map(fresh), scenes: (s.scenes ?? []).map(fresh), ...(s.dialogueSpeakerId ? { dialogueSpeakerId: seed.characters.some(character => character.id === s.dialogueSpeakerId) ? fresh(s.dialogueSpeakerId) : undefined } : {}), ...(s.filmContinuity === undefined ? {} : { filmContinuity: continuity(s.filmContinuity) }), ...(all || !UUID.test(s.id) ? { filmImageReviews: undefined } : {}) })),
  };
  return remapProjectConversations(next, remap);
}

function desiredFrom(template: Project, index: ReturnType<typeof snapshotToProject>["index"], seed: Project, input: NewProjectInput): Project {
  const poster = input.kind === "image" && !input.remake;
  const film = input.kind === "video" || (input.kind === "agent" && !input.remake);
  const realScript = !index.virtual.script;
  const realShots = !index.virtual.shot;
  const shots = poster || film || !realShots
    ? seed.shots
    : template.shots.map((shot, i) => ({
        ...shot,
        prompt: shot.prompt || (i === 0 ? seed.shots[0]?.prompt ?? "" : ""),
        movement: seed.shots[i % seed.shots.length]?.movement ?? shot.movement,
        characters: seed.characters.length ? [seed.characters[i % seed.characters.length].id] : [],
        scenes: seed.scenes.length ? [seed.scenes[i % seed.scenes.length].id] : [],
      }));
  const script = poster ? template.script : realScript ? { ...template.script, prompt: template.script.prompt || seed.script.prompt } : film ? seed.script : { ...seed.script, id: template.script.id };
  const blankStudio = input.blank === true ? seed.script.scriptStudio : undefined;
  return arrangePipeline({
    ...template,
    title: seed.title,
    kind: input.kind,
    style: input.style,
    ratio: input.ratio,
    prompt: seed.prompt,
    script: blankStudio ? { ...script, scriptStudio: { ...blankStudio, ...script.scriptStudio, canvasStarted: blankStudio.canvasStarted } } : script,
    characters: poster ? [] : seed.characters,
    scenes: poster ? [] : seed.scenes,
    shots,
  });
}

function timelineClip(clip: ClipRow, tracks: { id: string; revision?: number }[]): TimelineClip | null {
  if (!clip.id || !clip.entityId || !clip.trackId || (clip.kind !== "media" && clip.kind !== "placeholder")) return null;
  const startTick = clip.startTick ?? 0;
  const durationTick = clip.durationTick ?? 0;
  const sourceInTick = clip.sourceInTick ?? 0;
  if (!Number.isSafeInteger(startTick) || startTick < 0 || !Number.isSafeInteger(durationTick) || durationTick < 1 || !Number.isSafeInteger(sourceInTick) || sourceInTick < 0) return null;
  const fades = clip.audioFades;
  const audioFades = fades && Number.isSafeInteger(fades.fadeInTick) && Number.isSafeInteger(fades.fadeOutTick) && ((fades.fadeInTick ?? 0) > 0 || (fades.fadeOutTick ?? 0) > 0)
    ? { fadeInTick: fades.fadeInTick ?? 0, fadeOutTick: fades.fadeOutTick ?? 0 }
    : undefined;
  const trackRevision = tracks.find((track) => track.id === clip.trackId)?.revision;
  const numerator = clip.playbackRate?.numerator;
  const denominator = clip.playbackRate?.denominator;
  const playbackRate = typeof numerator === "number" && typeof denominator === "number" && Number.isSafeInteger(numerator) && Number.isSafeInteger(denominator) && numerator > 0 && denominator > 0
    ? { numerator, denominator }
    : undefined;
  return {
    id: clip.id,
    entityId: clip.entityId,
    kind: clip.kind,
    trackId: clip.trackId,
    startTick,
    durationTick,
    sourceInTick,
    ...(Number.isSafeInteger(clip.timebase) ? { timebase: clip.timebase } : {}),
    ...(Number.isSafeInteger(clip.sourceTimebase) ? { sourceTimebase: clip.sourceTimebase } : {}),
    volume: typeof clip.volume === "number" && Number.isFinite(clip.volume) ? clip.volume : 1,
    ...(clip.takeId ? { takeId: clip.takeId } : {}),
    revision: clip.revision,
    ...(Number.isSafeInteger(trackRevision) ? { trackRevision } : {}),
    ...(playbackRate ? { playbackRate } : {}),
    ...(audioFades ? { audioFades } : {}),
  };
}

function timelineCaption(row: CaptionRow): TimelineCaption | null {
  if (!row.id || row.text === "" || !Number.isSafeInteger(row.startTick) || !Number.isSafeInteger(row.endTick) || row.endTick <= row.startTick) return null;
  return { id: row.id, startTick: row.startTick, endTick: row.endTick, text: row.text, revision: row.revision };
}

function timelineInput(snapshot: Snapshot) {
  const project = snapshotToProject(snapshot).project;
  const assets = new Map(snapshot.assets.map((asset) => [asset.id, asset]));
  const media: { shotId: string; takeId: string; mimeType: string; durationMs?: number }[] = [];
  const speech: { shotId: string; takeId: string; durationMs: number }[] = [];
  for (const shot of project.shots) {
    if (shot.kind === "poster") continue;
    const take = snapshot.takes.find((item) => item.entityId === shot.id && item.selected && item.status !== "rejected");
    const asset = take ? assets.get(take.assetId) : undefined;
    const mime = asset?.mimeType ?? "";
    if (!take || !mime) continue;
    if (mime.startsWith("audio/") && Number.isSafeInteger(asset?.durationMs) && (asset?.durationMs ?? 0) > 0) speech.push({ shotId: shot.id, takeId: take.id, durationMs: asset?.durationMs ?? 0 });
    else if (mime.startsWith("image/") || mime.startsWith("video/")) media.push({ shotId: shot.id, takeId: take.id, mimeType: mime, durationMs: asset?.durationMs });
  }
  const tracks = (snapshot.tracks ?? []).map((track) => ({
    id: track.id,
    kind: track.kind,
    name: track.name,
    order: track.order ?? track.sortOrder,
    locked: track.locked === true,
    muted: track.muted === true,
    ...(Number.isSafeInteger(track.revision) ? { revision: track.revision } : {}),
  }));
  return {
    coverage: film600Coverage(project),
    shots: project.shots.map((shot) => ({ id: shot.id, duration: shot.duration, kind: shot.kind, title: shot.title, ...(typeof shot.notes === "string" ? { notes: shot.notes } : {}) })),
    sources: Object.fromEntries(snapshot.takes.flatMap(take => {
      const asset = assets.get(take.assetId);
      return take.status !== "rejected" && asset?.mimeType ? [[take.id, { url: assetUrl(asset.id), mimeType: asset.mimeType, durationMs: asset.durationMs }]] : [];
    })),
    tracks,
    clips: (snapshot.clips ?? []).flatMap((clip) => {
      const mapped = timelineClip(clip, tracks);
      return mapped ? [mapped] : [];
    }),
    captions: (snapshot.captions ?? []).flatMap((row) => {
      const mapped = timelineCaption(row);
      return mapped ? [mapped] : [];
    }),
    speech,
    media,
    materials: snapshot.takes.flatMap(take => {
      const asset = assets.get(take.assetId);
      if (take.status === "rejected" || !asset?.mimeType || !/^(image|video|audio)\//.test(asset.mimeType)) return [];
      const entity = snapshot.entities.find(item => item.id === take.entityId);
      if (!entity) return [];
      return [{ takeId: take.id, entityId: take.entityId, assetId: asset.id, selected: take.selected, mimeType: asset.mimeType, durationMs: asset.durationMs, title: entity.title || asset.name || "制作素材", ...(typeof take.provenance?.runId === "string" ? { sourceRunId: take.provenance.runId } : {}) }];
    }),
  };
}

export function createStore(deps: { session: Session; namespace?: string; onRemote: (project: Project) => void; onError: (message: string) => void; onSnapshot?: (projectId: string, snapshot: Snapshot) => void }) {
  let disposed = false;
  const scopeKey = `${deps.session.workspace.id}:${deps.session.user.id}`;
  const scopedChats = (project: Project) => withChats(project, deps.namespace ?? scopeKey);
  const assertCurrent = () => { if (disposed || !sessionScopeMatches(deps.session)) throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '页面已切换，账号或工作室已变化，请在原账号核对未保存内容。' }); };
  const guarded = <T extends unknown[], R>(operation: (...args: T) => Promise<R>) => async (...args: T): Promise<R> => { assertCurrent(); const generation = getSessionScope().generation; const result = await operation(...args); assertCurrent(); if (generation !== getSessionScope().generation) throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '登录已变化，请重新读取原工程。' }); return result; };
  const getSnapshot = guarded((...args: Parameters<typeof remoteSnapshot>) => remoteSnapshot(...args));
  const listProjectRows = guarded((...args: Parameters<typeof remoteListProjects>) => remoteListProjects(...args));
  const createProjectRow = guarded((...args: Parameters<typeof remoteCreateProjectRow>) => remoteCreateProjectRow(...args));
  const duplicateProjectRemote = guarded((...args: Parameters<typeof remoteDuplicateProject>) => remoteDuplicateProject(...args));
  const sendCommand = guarded((...args: Parameters<typeof remoteCommand>) => remoteCommand(...args));
  const sendLeasedCommand = guarded((...args: Parameters<typeof remoteLeasedCommand>) => remoteLeasedCommand(...args));
  const uploadAsset = guarded((...args: Parameters<typeof remoteUpload>) => remoteUpload(...args));
  const syncs = new Map<string, ProjectSync>();
  const snapshots = new Map<string, Snapshot>();
  const productions = new Map<string, ProjectProduction>();
  const timelineJournals = new Map<string, TimelineCommandJournal>();
  const saveFailures = new WeakMap<ProjectSync, number>();
  const markSaveFailure = (sync: ProjectSync) => saveFailures.set(sync, (saveFailures.get(sync) ?? 0) + 1);
  const remember = (id: string, snapshot: Snapshot) => {
    assertCurrent();
    snapshots.set(id, snapshot);
    productions.get(id)?.setSnapshot(snapshot);
    deps.onSnapshot?.(id, snapshot);
  };
  const release = (id: string) => {
    syncs.get(id)?.dispose();
    syncs.delete(id);
    productions.get(id)?.dispose();
    productions.delete(id);
  };
  const stopScope = onSessionScope(next => {
    if (next.identity !== sessionIdentity(deps.session)) {
      disposed = true;
      for (const id of [...syncs.keys()]) release(id);
      snapshots.clear(); stopScope();
    } else for (const sync of syncs.values()) sync.suspend();
  });
  const track = (snapshot: Snapshot) => {
    assertCurrent();
    const mapped = snapshotToProject(snapshot);
    const id = mapped.project.id;
    release(id);
    const sync: ProjectSync = new ProjectSync({
      initial: mapped,
      editJournal: new ProjectEditDraftJournal({ workspaceId: deps.session.workspace.id, userId: deps.session.user.id, projectId: id, branchId: mapped.index.branchId }),
      transport: async (command, index, assertViewCurrent) => {
        try { return await (assertViewCurrent ? sendCommand(deps.session, index, command, assertViewCurrent) : sendCommand(deps.session, index, command)); }
        catch (error) {
          // ProjectSync retains edits after an authentication refusal without
          // calling onError. A save receipt must not treat that as an ACK.
          if (error instanceof OrafoApiError && error.status === 401) markSaveFailure(sync);
          throw error;
        }
      },
      fetchSnapshot: () => getSnapshot(id),
      onRemote: (project) => { if (!disposed && syncs.get(id) === sync && sessionScopeMatches(deps.session)) deps.onRemote(scopedChats(project)); },
      onSnapshot: (next) => {
        if (syncs.get(id) === sync) remember(id, next);
      },
      onError: message => { markSaveFailure(sync); if (!disposed && sessionScopeMatches(deps.session)) deps.onError(message); },
    });
    syncs.set(id, sync);
    remember(id, snapshot);
    return scopedChats(sync.project);
  };
  const syncOf = (id: string) => {
    assertCurrent();
    const sync = syncs.get(id);
    if (!sync) throw new Error("项目还没有载入");
    return sync;
  };

  async function load(id: string) {
    return track(await getSnapshot(id));
  }

  async function openImported(id: string, expectedScope: string, isCurrent: () => boolean, currentView: () => Project | undefined): Promise<Project> {
    const assertCurrent = () => {
      if (disposed || !isCurrent()) throw new Error("页面已切换，可从项目列表打开已导入工程");
      if (expectedScope !== scopeKey) throw new Error("工作室或账号已切换，请重新打开工程");
    };
    assertCurrent();
    // Recheck current access, but do not flush or replace a sync that may hold
    // edits made after an earlier unknown import was opened from the list.
    const snapshot = await getSnapshot(id);
    assertCurrent();
    const current = syncs.get(id);
    if (snapshot.project.id !== id || current && snapshot.project.branchId !== current.index.branchId) {
      throw new Error("导入工程的读取范围已变化，请重新核对当前工程");
    }
    if (!current) return track(snapshot);
    // Sync's pending edit is temporarily absent while its POST is in flight.
    // Keep the current view in that window, after access and branch checks.
    const visible = currentView();
    if (visible && visible.id !== id) throw new Error("导入工程的读取范围已变化，请重新核对当前工程");
    return scopedChats(visible ?? current.project);
  }

  async function refresh(projectId: string) {
    await syncOf(projectId).refresh();
  }

  async function save(projectId: string, options?: { retryRefusedEdits?: boolean }): Promise<Project> {
    const sync = syncOf(projectId), failuresBefore = saveFailures.get(sync) ?? 0;
    if (sync.editRecovery?.kind === "recovered" || sync.editRecovery?.kind === "conflict") throw new Error("请核对本机恢复稿，并明确选择保存恢复稿。");
    try {
      if (options?.retryRefusedEdits) {
        await sync.retryRefusedEdits();
        // drain() reports failures without throwing. Do not let refresh() flush
        // a failed retry again during this same explicit action.
        if ((saveFailures.get(sync) ?? 0) !== failuresBefore) throw new Error("save");
      }
      // flush() updates sync.project after ordinary entity.update, while the
      // snapshot cache intentionally waits for a read. Use the existing refresh
      // path to flush/rebase and then obtain an actual server snapshot.
      await sync.refresh();
      const saved = snapshots.get(projectId);
      if (syncs.get(projectId) !== sync || !saved || saved.project.id !== projectId || (saveFailures.get(sync) ?? 0) !== failuresBefore) throw new Error("save");
      // An earlier blocked save, or edits queued during the fresh read, can
      // remain pending. Those are not a confirmed persisted version either.
      // Inspect the queue itself: planning a no-op can repair legacy defaults
      // such as missing shotNumber and is not evidence of an unsaved edit.
      if (sync.hasPendingEdits) throw new Error("save");
      return snapshotToProject(saved).project;
    } catch {
      throw new Error("保存失败：工程尚未完成服务端保存与回读，请再试一次");
    }
  }

  async function adoptCreationSkill(next: Project, sourceFingerprint: string): Promise<Project> {
    if (disposed || !sourceFingerprint) throw new Error("工程已关闭或原创作版本缺失，方案没有写入。");
    const sync = syncOf(next.id);
    const saved = await sync.adoptCreationSkill(next, sourceFingerprint, creationSkillFingerprint);
    if (disposed || syncs.get(next.id) !== sync) throw new Error("工程已切换，请重新核对原保存结果。");
    return scopedChats(saved);
  }

  async function ensureCard(projectId: string, cardId: string) {
    await syncOf(projectId).ensureEntity(cardId);
  }

  async function list(status: "active" | "archived" = "active", keepLoadedIds: readonly string[] | "all" = []) {
    const rows = await listProjectRows(status);
    const out: (Project | null)[] = new Array(rows.length).fill(null);
    let next = 0;
    await Promise.all(
      Array.from({ length: Math.min(4, rows.length) }, async () => {
        while (next < rows.length) {
          const i = next++;
          const id = rows[i].id;
          const cached = keepLoadedIds === "all" || keepLoadedIds.includes(id) ? syncs.get(id)?.project : undefined;
          if (cached) out[i] = scopedChats(cached);
          else if (keepLoadedIds === "all") {
            try {
              const snapshot = await getSnapshot(id);
              // A project can be loaded and edited while this list read is in
              // flight. Keep its current sync and production, including drafts.
              const latest = syncs.get(id)?.project;
              out[i] = latest ? scopedChats(latest) : track(snapshot);
            } catch { out[i] = null; }
          } else out[i] = await load(id).catch(() => null);
        }
      }),
    );
    const failedCount = out.filter(project => project === null).length;
    const notice = projectListPartialLoadNotice(failedCount, rows.length);
    if (notice) deps.onError(notice);
    return out.filter((project): project is Project => project !== null);
  }

  async function build(seed: Project, kind: string, shape: (template: ReturnType<typeof snapshotToProject>) => Project, operationId?: string, isCurrent?: () => boolean) {
    const assertCurrent = () => { if (isCurrent && !isCurrent()) throw new Error('已离开原 Skill，创建标识已保留，没有继续准备。'); };
    assertCurrent();
    const row = await createProjectRow({ name: seed.title, kind, description: seed.prompt }, operationId ? { operationId, actorId: deps.session.user.id, workspaceId: deps.session.workspace.id } : undefined);
    assertCurrent();
    const template = snapshotToProject(await getSnapshot(row.id));
    assertCurrent();
    const desired = shape(template);
    try {
      for (const command of planCommands(template.project, desired, template.index)) {
        assertCurrent();
        applyResult(template.index, command, await sendCommand(deps.session, template.index, command));
      }
    } catch (error) {
      const index = template.index;
      if (!isCurrent || isCurrent()) await sendCommand(deps.session, index, { type: "project.archive", payload: { archived: true }, entityIds: [], expected: { [index.projectId]: index.projectRevision }, refetchAfter: false }).catch(() => undefined);
      throw error;
    }
    return load(row.id);
  }

  function create(input: NewProjectInput, operationId?: string, isCurrent?: () => boolean): Promise<Project> {
    const seed = seedWithUuids(createProject(input));
    return build(seed, input.blank ? "blank" : GO_KIND[input.kind], (template) => desiredFrom(template.project, template.index, seed, input), operationId, isCurrent);
  }

  function importProject(project: Project): Promise<Project> {
    const seed = seedWithUuids(withoutImportedLaunchIntent(normalizeProject(project)), true);
    return build(seed, "blank", (template) => ({ ...seed, id: template.project.id, favorite: false }));
  }

  async function sendTimeline(index: Parameters<typeof sendLeasedCommand>[1], commands: PlannedCommand[], isCurrent: () => boolean = () => true) {
    const key = `${index.projectId}:${index.branchId}`;
    let journal = timelineJournals.get(key);
    if (!journal) { journal = new TimelineCommandJournal({ workspaceId: deps.session.workspace.id, actorId: deps.session.user.id, projectId: index.projectId, branchId: index.branchId }); timelineJournals.set(key, journal); }
    const current = () => !disposed && isCurrent() && snapshots.get(index.projectId)?.project.branchId === index.branchId;
    let pending = commands.slice();
    for (let cursor = 0; cursor < pending.length; cursor += 1) {
      const result = await journal.execute(index, pending[cursor], current);
      const revisions = result.revisions ?? {};
      pending = pending.map((command, commandIndex) => {
        if (commandIndex <= cursor) return command;
        let changed = false;
        const expected = { ...command.expected };
        for (const id of Object.keys(expected)) {
          const revision = revisions[id];
          if (typeof revision === "number" && expected[id] !== revision) {
            expected[id] = revision;
            changed = true;
          }
        }
        return changed ? { ...command, expected } : command;
      });
    }
  }

  return {
    list,
    load,
    openImported,
    editRecovery(projectId: string) { return syncOf(projectId).editRecovery; },
    async selectRecoveredDraft(projectId: string, revision: string) { return scopedChats(await syncOf(projectId).selectRecoveredDraft(revision)); },
    async saveRecoveredEdits(projectId: string, options?: { expectedServerVersion?: string }) { return scopedChats(await syncOf(projectId).saveRecoveredEdits(options)); },
    async viewServerVersion(projectId: string) { return scopedChats(await syncOf(projectId).viewServerVersion()); },
    viewRecoveredEdits(projectId: string) { return scopedChats(syncOf(projectId).viewRecoveredEdits()); },
    create,
    importProject,
    update(project: Project) {
      assertCurrent();
      saveChats(project, scopeKey);
      syncs.get(project.id)?.update(normalizeProject(project));
    },
    async flush(projectId: string) {
      assertCurrent();
      const sync = syncOf(projectId);
      await sync.flush();
      if (syncs.get(projectId) !== sync) throw new Error("工程已切换，请重新核对。");
      if (sync.hasPendingEdits) throw new Error("未能确认写入工程，未保存的修改已保留，可以重试");
    },
    async setArchived(id: string, archived: boolean) {
      const sync = syncOf(id);
      await sync.flush();
      const index = sync.index;
      await sendCommand(deps.session, index, { type: "project.archive", payload: { archived }, entityIds: [], expected: { [index.projectId]: index.projectRevision }, refetchAfter: false });
      release(id);
    },
    async duplicate(id: string, operationId?: string) {
      const sync = syncs.get(id);
      await sync?.flush();
      const title = sync?.project.title ?? "项目";
      const copy = await duplicateProjectRemote(id, `${title} 副本`.slice(0, 60), operationId);
      const project = await load(copy.id);
      if (!project.script.scriptStudio || !Object.keys(copy.idMap).length) return project;
      const restored = remapProjectConversations(project, new Map(Object.entries(copy.idMap)));
      const copiedSync = syncOf(copy.id);
      copiedSync.update(restored);
      await copiedSync.flush();
      return copiedSync.project;
    },
    snapshot(projectId: string) {
      return snapshots.get(projectId);
    },
    save,
    adoptCreationSkill,
    refresh,
    ensureCard,
    async reviewFilmImage(projectId: string, takeId: string, decision: FilmImageReview["decision"], issues: string[]): Promise<void> {
      const sync = syncOf(projectId);
      await sync.flush(); await refresh(projectId);
      const snapshot = snapshots.get(projectId), take = snapshot?.takes.find(take => take.id === takeId);
      const entity = snapshot?.entities.find(entity => entity.id === take?.entityId);
      const asset = snapshot?.assets.find(asset => asset.id === take?.assetId) as (Snapshot["assets"][number] & { sha256?: string }) | undefined;
      const provenance = take?.provenance;
      if (!snapshot || snapshot.project.id !== projectId || snapshot.project.branchId !== sync.index.branchId || !take || !entity || !["character", "location", "shot"].includes(entity.type) || !asset?.mimeType?.startsWith("image/") || !/^[a-f0-9]{64}$/.test(asset.sha256 ?? "") || !/^[a-f0-9]{64}$/.test(String(provenance?.filmStageSourceDigest ?? ""))) throw new Error("图片缺少当前分支真实 Take、原件指纹或原服务端约束摘要，没有写入审阅");
      if (decision === "approved" && (provenance?.filmProjectionVersion !== 2 || !filmImageSourceFresh(snapshot, take))) throw new Error("图片的造型、场景或参考已变化，或属于旧生成投影；请重新制作并审阅，未写通过");
      const review: FilmImageReview = { schemaVersion: 1, takeId: take.id, assetId: asset.id, sha256: asset.sha256!, sourceDigest: String(provenance!.filmStageSourceDigest), decision, issues: issues.map(issue => issue.trim()), reviewedAt: new Date().toISOString() };
      const previous = parseFilmImageReviews(entity.properties?.filmImageReviews ?? []);
      const reviews = parseFilmImageReviews([...previous.filter(item => item.takeId !== review.takeId || item.sourceDigest !== review.sourceDigest), review]);
      const command: PlannedCommand = { type: "entity.update", payload: { id: entity.id, properties: { ...entity.properties, filmImageReviews: reviews } }, entityIds: [entity.id], expected: { [entity.id]: entity.revision }, refetchAfter: true };
      applyResult(sync.index, command, await sendCommand(deps.session, sync.index, command));
      if (decision === "rejected" && take.selected) {
        // Use the ordinary adoption command; a review flag alone must not leave
        // a rejected image selected or select another modality/candidate.
        const clear: PlannedCommand = { type: "take.clear", payload: { entityId: entity.id }, entityIds: [entity.id], expected: { [take.id]: take.revision, [entity.id]: sync.index.entities[entity.id].revision }, refetchAfter: true };
        await sendCommand(deps.session, sync.index, clear);
      }
      await refresh(projectId);
    },
    production(projectId: string) {
      let production = productions.get(projectId);
      if (!production) {
        production = new ProjectProduction({ projectId, branchId: syncOf(projectId).index.branchId, journalOwner: { userId: deps.session.user.id, workspaceId: deps.session.workspace.id }, api: { createImageRun, createImageBatch, getImageBatch, getRun, listRuns, cancelRun, resumeRun }, refresh: () => refresh(projectId), ensure: (cardId) => ensureCard(projectId, cardId) });
        const latest = snapshots.get(projectId);
        if (latest) production.setSnapshot(latest);
        productions.set(projectId, production);
      }
      return production;
    },
    async uploadToCard(projectId: string, cardId: string, file: File, assertCurrent?: () => void) {
      assertCurrent?.();
      const sync = syncOf(projectId);
      await sync.ensureEntity(cardId, assertCurrent);
      assertCurrent?.();
      const { asset, take } = await uploadAsset(projectId, { branchId: sync.index.branchId, entityId: cardId, file, name: file.name, ...(assertCurrent ? { assertCurrent } : {}) });
      assertCurrent?.();
      if (!take) throw new Error("上传完成但没有生成候选");
      await sync.refresh();
      assertCurrent?.();
      return { takeId: take.id, url: assetUrl(asset.id) };
    },
    async uploadMask(projectId: string, sourceAssetId: string, file: File) {
      const sync = syncOf(projectId);
      const { asset } = await uploadAsset(projectId, { branchId: sync.index.branchId, file, name: file.name || "mask.png", purpose: "mask", sourceAssetId });
      if (!asset?.id) throw new Error("上传完成但没有蒙版");
      return { assetId: asset.id };
    },
    async addReference(projectId: string, file: File) {
      const sync = syncOf(projectId);
      await sync.flush();
      const index = sync.index;
      const id = crypto.randomUUID();
      const created = await sendCommand(deps.session, index, { type: "entity.create", payload: { id, type: "reference", title: "参考图", properties: { tags: [TAG.reference] }, x: -100000, y: -100000 }, entityIds: [id], expected: {}, refetchAfter: true });
      const { take } = await uploadAsset(projectId, { branchId: index.branchId, entityId: id, file, name: file.name });
      if (!take) throw new Error("上传完成但没有生成候选");
      await sendCommand(deps.session, index, { type: "take.select", payload: { id: take.id }, entityIds: [id], expected: { [take.id]: take.revision, [id]: created.revisions[id] }, refetchAfter: true });
      await sync.refresh();
    },
    async stillFrame(projectId: string, shotId: string, capabilities?: { id: string; available: boolean }[]) {
      const sync = syncOf(projectId);
      await sync.flush();
      await refresh(projectId);
      const snapshot = snapshots.get(projectId);
      if (!snapshot) return false;
      const shot = snapshotToProject(snapshot).project.shots.find((item) => item.id === shotId);
      if (!shot) return false;
      const take = snapshot.takes.find((item) => item.id === shot.takeId && item.entityId === shot.id);
      const asset = snapshot.assets.find((item) => item.id === take?.assetId);
      let pending = stillFrameCommands({
        poster: shot.kind === "poster",
        capabilities,
        shotId: shot.id,
        takeId: shot.takeId,
        durationSeconds: shot.duration,
        mimeType: asset?.mimeType,
        tracks: (snapshot.tracks ?? []).map((track) => ({ id: track.id, kind: track.kind, order: track.order ?? track.sortOrder })),
        clips: (snapshot.clips ?? []).map((clip) => ({
          id: clip.id,
          entityId: clip.entityId,
          kind: clip.kind,
          trackId: clip.trackId,
          takeId: clip.takeId,
          startTick: clip.startTick,
          durationTick: clip.durationTick,
          revision: clip.revision,
          timebase: clip.timebase,
          playbackRate: clip.playbackRate,
          visual: clip.visual,
          pictureMotion: clip.pictureMotion,
        })),
        newClipId: crypto.randomUUID(),
      });
      if (!pending) return false;
      if (pending.length === 0) return true;
      for (let index = 0; index < pending.length; index += 1) {
        const command: PlannedCommand = pending[index];
        const result = await sendLeasedCommand(deps.session, sync.index, command);
        const usageId = typeof command.payload.id === "string" ? command.payload.id : typeof command.payload.usageId === "string" ? command.payload.usageId : "";
        const revision = usageId ? result.revisions?.[usageId] : undefined;
        if (!usageId || revision == null) continue;
        pending = pending.map((item, itemIndex) => (itemIndex <= index || !item.usageIds?.includes(usageId) ? item : { ...item, expected: { ...item.expected, [usageId]: revision } }));
      }
      await refresh(projectId);
      return true;
    },
    async adoptSpeech(projectId: string, shotId: string, takeId: string): Promise<"caption" | "written" | "no-duration" | "unwritten" | "missing" | "unsent" | "caption-failed"> {
      const sync = syncOf(projectId);
      await sync.flush();
      await refresh(projectId);
      const snapshot = snapshots.get(projectId);
      const take = snapshot?.takes.find((item) => item.id === takeId && item.entityId === shotId && item.status !== "rejected");
      const asset = snapshot?.assets.find((item) => item.id === take?.assetId);
      if (!snapshot || !take || !(asset?.mimeType ?? "").startsWith("audio/")) return "missing";
      if (!Number.isSafeInteger(asset?.durationMs) || (asset?.durationMs ?? 0) <= 0) return "no-duration";
      const latest = snapshots.get(projectId);
      const shot = latest ? snapshotToProject(latest).project.shots.find((item) => item.id === shotId && item.kind !== "poster") : undefined;
      const captionId = speechCaptionId(shotId);
      if (!latest || !shot || !captionId) return "unsent";
      const stored = (latest.captions ?? []).find((item) => item.id === captionId);
      const adopted = latest.takes.find((item) => item.id === takeId);
      const durationMs = latest.assets.find((item) => item.id === adopted?.assetId)?.durationMs;
      const command = speechCaptionCommand({
        shotId,
        notes: shot.notes ?? "",
        durationMs,
        shots: snapshotToProject(latest).project.shots.map((item) => ({ id: item.id, duration: item.duration, kind: item.kind })),
        tracks: (latest.tracks ?? []).map((item) => ({ id: item.id, kind: item.kind })),
        clips: (latest.clips ?? []).map((item) => ({ id: item.id, entityId: item.entityId, trackId: item.trackId, startTick: item.startTick })),
        captionId,
        existing: stored ? { id: stored.id, revision: stored.revision, startTick: stored.startTick, endTick: stored.endTick, text: stored.text } : null,
      });
      if (!command) return "unsent";
      const audioTrack = latest.tracks?.find(track => track.kind === "audio" && track.name === "声音") ?? latest.tracks?.find(track => track.kind === "audio");
      if (!audioTrack || !durationMs) return "unsent";
      const previous = latest.clips?.find(clip => clip.entityId === shotId && clip.trackId === audioTrack.id);
      const pictureTracks = new Set(latest.tracks?.filter(track => track.kind === "video" || track.kind === "image").map(track => track.id));
      const picture = latest.clips?.find(clip => clip.entityId === shotId && clip.trackId && pictureTracks.has(clip.trackId));
      const pictureStart = picture?.startTick ?? Number(command.payload.startTick);
      const pictureEnd = pictureStart + (picture?.durationTick ?? Math.round(shot.duration * 1000));
      const audioStart = previous?.startTick ?? Number(command.payload.startTick);
      if (audioStart < pictureStart || audioStart + durationMs > pictureEnd) return "unsent";
      command.payload.startTick = audioStart;
      command.payload.endTick = audioStart + durationMs;
      const sound = speechClipCommand({ shotId, takeId, durationMs, startTick: audioStart, trackId: audioTrack.id, existing: previous ? { id: previous.id, revision: previous.revision, startTick: previous.startTick, volume: previous.volume } : undefined });
      if (!sound) return "unsent";
      try {
        await sendTimeline(sync.index, [sound, command]);
      } catch {
        return "caption-failed";
      }
      await refresh(projectId);
      return "caption";
    },
    async editCaption(projectId: string, shotId: string, next: { text: string; startTick: number; endTick: number }) {
      const sync = syncOf(projectId);
      await sync.flush();
      await refresh(projectId);
      const snapshot = snapshots.get(projectId);
      const captionId = speechCaptionId(shotId);
      const stored = captionId ? snapshot?.captions?.find((item) => item.id === captionId) : undefined;
      if (!snapshot || !stored) return false;
      if (next.text === stored.text && next.startTick === stored.startTick && next.endTick === stored.endTick) return true;
      const command = captionEditCommand({ caption: { id: stored.id, revision: stored.revision, startTick: stored.startTick, endTick: stored.endTick, text: stored.text }, text: next.text, startTick: next.startTick, endTick: next.endTick });
      if (!command) return false;
      await sendLeasedCommand(deps.session, sync.index, command);
      await refresh(projectId);
      return true;
    },
    async saveCreationBasis(projectId: string, options?: { retryRefusedEdits?: boolean }): Promise<Snapshot> {
      await save(projectId, options);
      const sync = syncOf(projectId);
      const saved = snapshots.get(projectId);
      if (!saved || saved.project.id !== projectId || sync.hasPendingEdits) throw new Error("保存失败：请先完成当前修改的保存");
      return saved;
    },
    async readFilm(projectId: string) {
      const expectedBranch = snapshots.get(projectId)?.project.branchId;
      const source = await getSnapshot(projectId);
      if (source.project.id !== projectId || expectedBranch && source.project.branchId !== expectedBranch) throw new Error("时间线读取范围已改变，请重新打开");
      // Inspecting the timeline must neither flush pending edits nor recreate
      // clips the author deliberately removed. Assembly is an explicit action.
      return presentFilmTimeline(timelineInput(source));
    },
    async assembleFilm(projectId: string, isCurrent: () => boolean = () => true) {
      const sync = syncOf(projectId);
      await sync.flush();
      if (!isCurrent() || disposed) throw new Error("已离开原剪辑，没有继续组接。");
      await refresh(projectId);
      if (!isCurrent() || disposed) throw new Error("已离开原剪辑，没有继续组接。");
      let snapshot = snapshots.get(projectId);
      if (!snapshot) return null;
      const planned = filmAssemblyCommands(timelineInput(snapshot));
      if (!planned) return null;
      if (planned.length) await sendTimeline(sync.index, planned, isCurrent);
      await refresh(projectId);
      snapshot = snapshots.get(projectId);
      return snapshot ? presentFilmTimeline(timelineInput(snapshot)) : null;
    },
    async editFilm(projectId: string, commands: PlannedCommand[], isCurrent: () => boolean = () => true) {
      const sync = syncOf(projectId);
      await sync.flush();
      if (!isCurrent() || disposed) throw new Error("已离开原剪辑，没有继续提交。");
      if (commands.length) await sendTimeline(sync.index, commands, isCurrent);
      await refresh(projectId);
      const snapshot = snapshots.get(projectId);
      return snapshot ? presentFilmTimeline(timelineInput(snapshot)) : null;
    },
    async removeReference(projectId: string, entityId: string) {
      const sync = syncOf(projectId);
      const item = sync.index.entities[entityId];
      if (item?.type !== "reference" || !item.boardItemId) throw new Error("找不到这张参考图");
      await sendCommand(deps.session, sync.index, { type: "board.item.delete", payload: { id: item.boardItemId }, entityIds: [entityId], expected: { [item.boardItemId]: item.boardItemRevision ?? 0 }, refetchAfter: true });
      await sync.refresh();
    },
    pendingProjectIds(): string[] {
      return [...syncs].filter(([, sync]) => sync.hasPendingEdits).map(([id]) => id);
    },
    async flushAll() {
      assertCurrent();
      await Promise.all([...syncs.values()].map((sync) => sync.flush()));
    },
    flushNow() {
      if (disposed || !sessionScopeMatches(deps.session)) return;
      for (const sync of syncs.values()) sync.flushNow();
    },
    resumeAll() {
      if (disposed || !sessionScopeMatches(deps.session)) return;
      for (const sync of syncs.values()) void sync.revalidate().catch(() => undefined);
    },
    dispose() {
      disposed = true;
      stopScope();
      for (const id of [...syncs.keys()]) release(id);
    },
  };
}

export type ProjectStore = ReturnType<typeof createStore>;
