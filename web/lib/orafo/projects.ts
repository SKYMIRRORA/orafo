import type { PlannedCommand } from "./diff";
import { api, OrafoApiError } from "./http";
import { getSessionScope, sessionIdentity } from './session-scope';
import type { SyncIndex } from "./mapping";
import type { AssetRow, CommandResult, ProjectRow, Session, Snapshot, TakeRow } from "./types";

const STILL_END_SCALE_BP = 12500;

export type StillFrameClip = {
  id: string;
  entityId?: string | null;
  kind?: string;
  trackId?: string;
  takeId?: string | null;
  startTick?: number;
  durationTick?: number;
  revision?: number;
  timebase?: number;
  playbackRate?: { numerator?: number; denominator?: number };
  visual?: { version?: number; scaleBP?: number; opacityBP?: number; position?: { xBP?: number; yBP?: number }; crop?: { leftBP?: number; topBP?: number; rightBP?: number; bottomBP?: number } };
  pictureMotion?: { version?: number; timebase?: number; interpolation?: string; basisDurationTick?: number; offsetTick?: number; end?: { scaleBP?: number; position?: { xBP?: number; yBP?: number } } };
};

export type StillFrameInput = {
  poster: boolean;
  capabilities?: { id: string; available: boolean }[];
  shotId: string;
  takeId?: string;
  durationSeconds: number;
  mimeType?: string;
  tracks: { id: string; kind?: string; order?: number }[];
  clips: StillFrameClip[];
  newClipId: string;
};

export function stillFrameOffered(input: { poster: boolean; takeId?: string; capabilities?: { id: string; available: boolean }[] }) {
  return !input.poster && !!input.takeId && !input.capabilities?.some((item) => item.id === "video.generate" && item.available);
}

function neutralVisual() {
  return {
    version: 1,
    crop: { leftBP: 0, topBP: 0, rightBP: 0, bottomBP: 0 },
    position: { xBP: 0, yBP: 0 },
    scaleBP: 10000,
    opacityBP: 10000,
  };
}

function pushMotion(durationTick: number) {
  return {
    version: 1,
    timebase: 1000,
    interpolation: "linear-bp-v1",
    basisDurationTick: durationTick,
    offsetTick: 0,
    end: { position: { xBP: 0, yBP: 0 }, scaleBP: STILL_END_SCALE_BP },
  };
}

function unitRate(rate?: { numerator?: number; denominator?: number }) {
  return !rate || (rate.numerator === 1 && rate.denominator === 1);
}

function sameCenteredPush(clip: StillFrameClip, durationTick: number) {
  const visual = clip.visual;
  const motion = clip.pictureMotion;
  const crop = visual?.crop;
  const end = motion?.end;
  return visual?.version === 1 && visual.scaleBP === 10000 && visual.opacityBP === 10000 && visual.position?.xBP === 0 && visual.position.yBP === 0
    && crop?.leftBP === 0 && crop.topBP === 0 && crop.rightBP === 0 && crop.bottomBP === 0
    && motion?.version === 1 && motion.timebase === 1000 && motion.interpolation === "linear-bp-v1" && motion.basisDurationTick === durationTick && motion.offsetTick === 0
    && end?.scaleBP === STILL_END_SCALE_BP && end.position?.xBP === 0 && end.position.yBP === 0;
}

function motionCommand(shotId: string, usageId: string, revision: number, durationTick: number): PlannedCommand {
  return {
    type: "clip.picture-motion.set",
    payload: { usageId, visual: neutralVisual(), pictureMotion: pushMotion(durationTick) },
    entityIds: [shotId],
    usageIds: [usageId],
    expected: { [usageId]: revision },
    refetchAfter: true,
  };
}

function durationTickOf(seconds: number) {
  const tick = Math.round(seconds * 1000);
  return Number.isSafeInteger(tick) && tick >= 1 && tick <= 3_600_000 ? tick : 0;
}

export function stillFrameCommands(input: StillFrameInput): PlannedCommand[] | null {
  if (!stillFrameOffered(input)) return null;
  const takeId = input.takeId?.trim() ?? "";
  if (input.mimeType !== "image/png" && input.mimeType !== "image/jpeg") return null;
  const pictureTracks = input.tracks
    .filter((track) => track.kind === "video" || track.kind === "image")
    .sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.id.localeCompare(b.id));
  const track = pictureTracks.find((item) => item.kind === "video") ?? pictureTracks[0];
  if (!track) return null;
  const pictureIds = new Set(pictureTracks.map((item) => item.id));
  const pictureClips = input.clips.filter((clip) => clip.entityId === input.shotId && !!clip.trackId && pictureIds.has(clip.trackId));
  const media = pictureClips.find((clip) => clip.kind === "media" && clip.takeId === takeId);
  if (media) {
    const durationTick = media.durationTick ?? 0;
    if (durationTick < 1 || (media.timebase != null && media.timebase !== 1000) || !unitRate(media.playbackRate)) return null;
    if (sameCenteredPush(media, durationTick)) return [];
    return [motionCommand(input.shotId, media.id, media.revision ?? 1, durationTick)];
  }
  if (pictureClips.some((clip) => clip.kind === "media")) return null;
  const placeholder = pictureClips.find((clip) => clip.kind === "placeholder");
  const place = (id: string, startTick: number, durationTick: number, revision: number | null): PlannedCommand => ({
    type: "clip.upsert",
    payload: {
      id,
      entityId: input.shotId,
      takeId,
      kind: "media",
      trackId: placeholder?.trackId ?? track.id,
      startTick,
      sourceInTick: 0,
      durationTick,
      sourceTimebase: 1000,
      timebase: 1000,
      playbackRate: { numerator: 1, denominator: 1 },
    },
    entityIds: [input.shotId],
    expected: revision == null ? {} : { [id]: revision },
    refetchAfter: true,
  });
  if (placeholder?.trackId) {
    const durationTick = placeholder.durationTick ?? 0;
    if (durationTick < 1 || (placeholder.timebase != null && placeholder.timebase !== 1000)) return null;
    const revision = placeholder.revision ?? 1;
    return [place(placeholder.id, placeholder.startTick ?? 0, durationTick, revision), motionCommand(input.shotId, placeholder.id, revision + 1, durationTick)];
  }
  if (placeholder) return null;
  if (pictureClips.length > 0 || !input.newClipId) return null;
  const durationTick = durationTickOf(input.durationSeconds);
  if (durationTick < 1) return null;
  const startTick = input.clips.filter((clip) => clip.trackId === track.id).reduce((end, clip) => Math.max(end, (clip.startTick ?? 0) + (clip.durationTick ?? 0)), 0);
  return [place(input.newClipId, startTick, durationTick, null), motionCommand(input.shotId, input.newClipId, 1, durationTick)];
}

type ProjectPage = { projects: ProjectRow[]; nextCursor?: string; hasMore?: boolean };
function operationScope(session?: Session) {
  const original=getSessionScope();
  const assertCurrent=()=>{const current=getSessionScope();if(current.generation!==original.generation||['suspended','anonymous'].includes(current.phase)||session&&current.phase==='active'&&current.identity!==sessionIdentity(session))throw new OrafoApiError(401,{code:'auth_scope_changed',message:'账号或工作室已变化，原操作没有继续发送。'});};
  assertCurrent();return{assertCurrent,namespace:`${original.identity ?? 'unknown'}:${original.generation}`};
}

export async function listProjectRows(status: "active" | "archived"): Promise<ProjectRow[]> {
  const {assertCurrent}=operationScope();
  const rows: ProjectRow[] = [];
  let cursor = "";
  for (let page = 0; page < 40; page += 1) {
    const query = new URLSearchParams({ status, sort: "updated", limit: "50" });
    if (cursor) query.set("cursor", cursor);
    const body = await api.request<ProjectPage>("GET", `/projects/page?${query}`);
    assertCurrent();
    rows.push(...(body.projects ?? []));
    if (!body.hasMore || !body.nextCursor) break;
    cursor = body.nextCursor;
  }
  return rows;
}

export function getSnapshot(id: string) {
  return api.request<Snapshot>("GET", `/projects/${encodeURIComponent(id)}`);
}

export function createProjectRow(input: { name: string; kind: string; description: string }, operation?: { operationId: string; actorId: string; workspaceId: string }) {
  return api.request<ProjectRow>("POST", "/projects", operation ? { ...input, actorId: operation.actorId, workspaceId: operation.workspaceId } : input, { "Idempotency-Key": operation?.operationId ?? crypto.randomUUID() });
}

function commandBody(identity: { workspaceId: string; actorId: string }, index: Pick<SyncIndex, "projectId" | "branchId">, command: PlannedCommand, commandId: string, correlationId: string) {
  return {
    schemaVersion: 1,
    commandId,
    correlationId,
    type: command.type,
    workspaceId: identity.workspaceId,
    projectId: index.projectId,
    branchId: index.branchId,
    actor: { kind: "user" as const, id: identity.actorId },
    scope: { entityIds: command.entityIds, ...(command.usageIds?.length ? { usageIds: command.usageIds } : {}) },
    expectedRevisions: command.expected,
    payload: command.payload,
  };
}

const presenceClients = new Map<string, { clientId: string; clientToken: string; leaseToken: string; sequence: number }>();

function collaborationSecret() {
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  return [...bytes].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

async function presenceClient(index: Pick<SyncIndex, "projectId" | "branchId">, assertCurrent: () => void, namespace: string) {
  assertCurrent();
  const key = `${namespace}:${index.projectId}:${index.branchId}`;
  const client = presenceClients.get(key) ?? { clientId: crypto.randomUUID(), clientToken: collaborationSecret(), leaseToken: collaborationSecret(), sequence: 0 };
  client.sequence += 1;
  presenceClients.set(key, client);
  await api.request("PUT", `/projects/${index.projectId}/presence/${client.clientId}`, {
    clientToken: client.clientToken,
    branchId: index.branchId,
    sequence: client.sequence,
    state: { surface: "canvas", activity: "viewing", selection: [] },
  });
  assertCurrent();
  return client;
}

// keepalive lets a command that is already on its way finish even if the page is reloaded or closed.
export function sendCommand(session: Session, index: SyncIndex, command: PlannedCommand, assertViewCurrent?: () => void) {
  const {assertCurrent: assertSessionCurrent} = operationScope(session);
  const assertCurrent = () => { assertSessionCurrent(); assertViewCurrent?.(); };
  assertCurrent();
  return api.request<CommandResult>("POST", `/projects/${index.projectId}/commands`, commandBody({ workspaceId: session.workspace.id, actorId: session.user.id }, index, command, crypto.randomUUID(), crypto.randomUUID()), {}, { keepalive: true, ...(assertViewCurrent ? { assertCurrent } : {}) }).then(result => { assertCurrent(); return result; });
}

type LeaseProof = { resourceKind: string; resourceId: string; clientId: string; token: string; generation: number };

export type PreparedLeasedCommand = ReturnType<typeof commandBody>;
export type PreparedLeasedCommandGuards = { isCurrent?: () => boolean; beforePost?: () => void; deliveryAction?: 'freeze' | 'seal' };
const locallyNotDispatched = new WeakSet<Error>();
const notDispatchedCauses = new WeakMap<Error, unknown>();
/** Only the live sender can attest this; serialized flags and HTTP errors cannot. */
export function isPreparedCommandNotDispatched(error: unknown): boolean { return error instanceof Error && locallyNotDispatched.has(error); }

/** Freeze the semantic command before acquiring any ephemeral edit lease. */
export function prepareLeasedCommand(identity: { workspaceId: string; actorId: string }, index: Pick<SyncIndex, "projectId" | "branchId">, command: PlannedCommand, ids: { commandId: string; correlationId: string } = { commandId: crypto.randomUUID(), correlationId: crypto.randomUUID() }): PreparedLeasedCommand {
  return JSON.parse(JSON.stringify(commandBody(identity, index, command, ids.commandId, ids.correlationId))) as PreparedLeasedCommand;
}

// Lease proofs are transport-only; the caller journals the unmodified body.
export async function sendPreparedLeasedCommand(body: PreparedLeasedCommand, guards: PreparedLeasedCommandGuards = {}) {
  let dispatched = false;
  try {
  if (guards.deliveryAction && body.type !== `delivery.${guards.deliveryAction}`) throw new Error('交付操作与原命令不符，没有发送。');
  const {assertCurrent, namespace} = operationScope();
  const expectedIdentity = body.workspaceId + ':' + body.actor.id;
  const check = () => {
    assertCurrent();
    const live = getSessionScope();
    if (live.phase === 'active' && live.identity !== expectedIdentity) throw new OrafoApiError(401, {code:'auth_scope_changed',message:'账号或工作室已变化，原剪辑没有继续发送。'});
    if (guards.isCurrent && !guards.isCurrent()) throw new Error("已离开原剪辑，没有继续发送。");
  };
  const index = { projectId: body.projectId, branchId: body.branchId };
  check();
  const requirements = await api.request<{ required?: { resourceKind: string; resourceId: string }[] }>("POST", `/projects/${index.projectId}/commands/lease-requirements`, body);
  check();
  const required = requirements.required ?? [];
  const editLeases: LeaseProof[] = [];
  if (required.length) {
    const client = await presenceClient(index, check, namespace);
    check();
    for (const resource of required) {
      const path = `/projects/${index.projectId}/edit-leases/${encodeURIComponent(resource.resourceKind)}/${encodeURIComponent(resource.resourceId)}`;
      const lease = await api.request<{ generation: number }>("GET", path);
      check();
      const receipt = await api.request<{ proof?: LeaseProof }>("POST", path, {
        operationId: crypto.randomUUID(),
        action: "acquire",
        clientId: client.clientId,
        clientToken: client.clientToken,
        token: client.leaseToken,
        expectedGeneration: lease.generation,
      });
      check();
      if (!receipt.proof) throw new Error("lease");
      editLeases.push(receipt.proof);
    }
  }
  check(); guards.beforePost?.(); check();
  dispatched = true;
  const path = guards.deliveryAction ? `/projects/${index.projectId}/delivery/${guards.deliveryAction}` : `/projects/${index.projectId}/commands`;
  const result = await api.request<CommandResult>("POST", path, { ...body, ...(editLeases.length ? { editLeases } : {}) }, {}, { keepalive: true });
  check(); return result;
  } catch (error) {
    if (!dispatched) { const local = new Error(error instanceof Error ? error.message : "原剪辑尚未派发。"); locallyNotDispatched.add(local); notDispatchedCauses.set(local, error); throw local; }
    throw error;
  }
}

// Existing callers keep the same fresh-identity and lease behavior.
export async function sendLeasedCommand(session: Session, index: SyncIndex, command: PlannedCommand) {
  const {assertCurrent} = operationScope(session);
  try { return await sendPreparedLeasedCommand(prepareLeasedCommand({ workspaceId: session.workspace.id, actorId: session.user.id }, index, command), {isCurrent:()=>{assertCurrent();return true;}}); }
  catch (error) { if (error instanceof Error && notDispatchedCauses.has(error)) throw notDispatchedCauses.get(error); throw error; }
}

export function uploadAsset(projectId: string, input: { branchId: string; entityId?: string; file: Blob; name: string; purpose?: "mask"; sourceAssetId?: string; assertCurrent?: () => void }) {
  input.assertCurrent?.();
  const form = new FormData();
  form.append("file", input.file, input.name);
  form.append("branchId", input.branchId);
  if (input.purpose === "mask") {
    form.append("purpose", "mask");
    form.append("sourceAssetId", input.sourceAssetId ?? "");
  } else if (input.entityId) form.append("entityId", input.entityId);
  const path = `/projects/${encodeURIComponent(projectId)}/assets`, headers = { "Idempotency-Key": crypto.randomUUID() };
  return input.assertCurrent
    ? api.request<{ asset: AssetRow; take: TakeRow | null; entityId: string }>("POST", path, form, headers, { assertCurrent: input.assertCurrent })
    : api.request<{ asset: AssetRow; take: TakeRow | null; entityId: string }>("POST", path, form, headers);
}

export async function duplicateProjectRemote(id: string, name: string, operationId: string = crypto.randomUUID()): Promise<{ id: string; idMap: Record<string, string> }> {
  const {assertCurrent}=operationScope();
  const archive = await api.requestBlob('GET',`/projects/${encodeURIComponent(id)}/export?format=zip`);
  assertCurrent();
  const form = new FormData();
  form.append("file", archive, "project.zip");
  form.append("name", name);
  // B-05：同一次复制重试复用原 operationId 作为导入幂等键，避免多出一份副本。
  const result = await api.request<{ project?: { id?: string }; projectId?: string; id?: string; idMap?: Record<string, string> }>("POST", "/projects/import", form, { "Idempotency-Key": operationId });
  assertCurrent();
  const created = result.project?.id ?? result.projectId ?? result.id;
  if (!created) throw new Error("复制完成但没有拿到新项目编号");
  return { id: created, idMap: result.idMap ?? {} };
}
