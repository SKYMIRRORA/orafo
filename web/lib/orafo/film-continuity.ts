export type FilmCharacterContinuity = {
  schemaVersion: 1; kind: "character"; visualStyle: string;
  identity: string; silhouette: string; face: string; palette: string; clothing: string; distinctiveFeatures: string[];
};
export type FilmFixture = { id: string; description: string; placement: string; movable: boolean; initialState: string; allowedStates: string[]; controlsFixtureId?: string };
export type FilmSceneContinuity = {
  schemaVersion: 1; kind: "scene"; visualStyle: string;
  layout: string; lighting: string; landmarks: string[]; fixtures: FilmFixture[];
};
export type FilmActorState = { actorId: string; position: string; pose: string; facing: string; heldFixtureIds?: string[] };
export type FilmFixtureState = { fixtureId: string; state: string };
export type FilmFrameState = { actors: FilmActorState[]; fixtures: FilmFixtureState[] };
export type FilmShotContinuity = {
  schemaVersion: 1; kind: "shot"; visualStyle: string; sceneId: string;
  startState: FilmFrameState; endState: FilmFrameState;
  action: { actorId?: string; verb: string; target?: { kind: "actor" | "fixture"; id: string }; hand: "left" | "right" | "both" | "none"; phase: "prepare" | "perform" | "complete" | "hold" };
  camera: { framing: string; movement: string }; screenDirection: string;
  timeJump: boolean; timeJumpReason?: string;
};
export type FilmContinuity = FilmCharacterContinuity | FilmSceneContinuity | FilmShotContinuity;
/** Planner references are names; applyFilmPlanObjects resolves them to saved entity IDs. */
export type FilmPlanCard = { name: string; prompt: string; filmContinuity?: FilmCharacterContinuity | FilmSceneContinuity };
export type FilmPlanOutline = { start: number; count: number; summary: string };
export type FilmPlanBible = { visualStyle: string; characters: FilmPlanCard[]; scenes: FilmPlanCard[]; outline: FilmPlanOutline[] };
export type FilmContinuityBoundary = { sceneId: string; state: FilmFrameState; afterShot: number };
export type FilmPlanRange = { start: number; count: number; total: number; seconds: number; shotIds?: readonly string[]; bible?: FilmPlanBible; previousState?: FilmContinuityBoundary; previousStates?: FilmContinuityBoundary[]; priorDialogueCount?: number };

export const FILM_CONTINUITY_INVALID = "人物、场景或镜头的连续性设计不完整，请先补齐设计与起止状态。";

export function isFilmContinuity(value: unknown): value is FilmContinuity {
  try { parseFilmContinuity(value); return true; } catch { return false; }
}

function bad(): never { throw new Error(FILM_CONTINUITY_INVALID); }
function object(value: unknown, keys: readonly string[]): Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value)) bad();
  const row = value as Record<string, unknown>;
  if (Object.keys(row).some(key => !keys.includes(key))) bad();
  return row;
}
function text(value: unknown, limit = 120): string {
  if (typeof value !== "string" || !value.trim() || value.length > limit) bad();
  return value.trim();
}
function list<T>(value: unknown, max: number, read: (value: unknown) => T): T[] {
  if (!Array.isArray(value) || value.length > max) bad();
  return value.map(read);
}
function strings(value: unknown, max = 4, limit = 60) { const values = list(value, max, value => text(value, limit)); unique(values); return values; }
function unique(values: string[]) { if (new Set(values).size !== values.length) bad(); }
function fixtureId(value: unknown): string { const id = text(value, 40); if (!/^[a-z][a-z0-9_-]*$/.test(id)) bad(); return id; }
export function parseFilmFrameState(value: unknown): FilmFrameState {
  const row = object(value, ["actors", "fixtures"]);
  const actors = list(row.actors, 4, value => {
    const actor = object(value, ["actorId", "position", "pose", "facing", "heldFixtureIds"]);
    const heldFixtureIds = actor.heldFixtureIds === undefined ? undefined : strings(actor.heldFixtureIds, 4, 40);
    if (heldFixtureIds) for (const id of heldFixtureIds) fixtureId(id);
    return { actorId: text(actor.actorId, 100), position: text(actor.position, 80), pose: text(actor.pose, 100), facing: text(actor.facing, 60), ...(heldFixtureIds ? { heldFixtureIds } : {}) };
  });
  const fixtures = list(row.fixtures, 6, value => { const fixture = object(value, ["fixtureId", "state"]); return { fixtureId: fixtureId(fixture.fixtureId), state: text(fixture.state, 40) }; });
  unique(actors.map(actor => actor.actorId)); unique(fixtures.map(fixture => fixture.fixtureId));
  return { actors, fixtures };
}

export function parseFilmContinuity(value: unknown, expectedKind?: FilmContinuity["kind"]): FilmContinuity {
  if (!value || typeof value !== "object" || Array.isArray(value)) bad();
  const raw = value as Record<string, unknown>;
  if (raw.schemaVersion !== 1 || expectedKind && raw.kind !== expectedKind) bad();
  const common = { schemaVersion: 1 as const, visualStyle: text(raw.visualStyle, 120) };
  if (raw.kind === "character") {
    const row = object(raw, ["schemaVersion", "kind", "visualStyle", "identity", "silhouette", "face", "palette", "clothing", "distinctiveFeatures"]);
    return { ...common, kind: "character", identity: text(row.identity, 180), silhouette: text(row.silhouette, 100), face: text(row.face, 100), palette: text(row.palette, 80), clothing: text(row.clothing, 100), distinctiveFeatures: strings(row.distinctiveFeatures, 4, 60) };
  }
  if (raw.kind === "scene") {
    const row = object(raw, ["schemaVersion", "kind", "visualStyle", "layout", "lighting", "landmarks", "fixtures"]);
    const fixtures = list(row.fixtures, 6, value => {
      const fixture = object(value, ["id", "description", "placement", "movable", "initialState", "allowedStates", "controlsFixtureId"]);
      const id = fixtureId(fixture.id); if (typeof fixture.movable !== "boolean") bad();
      const allowedStates = strings(fixture.allowedStates, 8, 40), initialState = text(fixture.initialState, 40); unique(allowedStates);
      if (!allowedStates.length || !allowedStates.includes(initialState)) bad();
      const controlsFixtureId = fixture.controlsFixtureId === undefined ? undefined : fixtureId(fixture.controlsFixtureId);
      return { id, description: text(fixture.description, 100), placement: text(fixture.placement, 80), movable: fixture.movable, initialState, allowedStates, ...(controlsFixtureId === undefined ? {} : { controlsFixtureId }) };
    });
    unique(fixtures.map(fixture => fixture.id));
    if (filmSceneControlIssues({ fixtures }).length) bad();
    return { ...common, kind: "scene", layout: text(row.layout, 180), lighting: text(row.lighting, 100), landmarks: strings(row.landmarks, 4, 80), fixtures };
  }
  if (raw.kind === "shot") {
    const row = object(raw, ["schemaVersion", "kind", "visualStyle", "sceneId", "startState", "endState", "action", "camera", "screenDirection", "timeJump", "timeJumpReason"]);
    const action = object(row.action, ["actorId", "verb", "target", "hand", "phase"]), camera = object(row.camera, ["framing", "movement"]);
    if (!["left", "right", "both", "none"].includes(String(action.hand)) || !["prepare", "perform", "complete", "hold"].includes(String(action.phase)) || typeof row.timeJump !== "boolean") bad();
    let target: FilmShotContinuity["action"]["target"];
    if (action.target !== undefined) { const item = object(action.target, ["kind", "id"]); if (item.kind !== "actor" && item.kind !== "fixture") bad(); target = { kind: item.kind, id: item.kind === "fixture" ? fixtureId(item.id) : text(item.id, 100) }; }
    const timeJumpReason = row.timeJumpReason === undefined ? undefined : text(row.timeJumpReason, 120);
    if (row.timeJump && !timeJumpReason || !row.timeJump && timeJumpReason) bad();
    const startState = parseFilmFrameState(row.startState), endState = parseFilmFrameState(row.endState), actorIds = new Set(startState.actors.map(actor => actor.actorId));
    const actorId = action.actorId === undefined ? undefined : text(action.actorId, 100);
    if (endState.actors.length !== actorIds.size || endState.actors.some(actor => !actorIds.has(actor.actorId)) || actorId !== undefined && !actorIds.has(actorId) || target?.kind === "actor" && !actorIds.has(target.id) || action.hand !== "none" && actorId === undefined || action.phase === "hold" && JSON.stringify(startState) !== JSON.stringify(endState)) bad();
    return { ...common, kind: "shot", sceneId: text(row.sceneId, 100), startState, endState,
      action: { ...(action.actorId === undefined ? {} : { actorId: text(action.actorId, 100) }), verb: text(action.verb, 160), ...(target ? { target } : {}), hand: action.hand as FilmShotContinuity["action"]["hand"], phase: action.phase as FilmShotContinuity["action"]["phase"] },
      camera: { framing: text(camera.framing, 80), movement: text(camera.movement, 160) }, screenDirection: text(row.screenDirection, 100), timeJump: row.timeJump, ...(timeJumpReason ? { timeJumpReason } : {}) };
  }
  return bad();
}

/** Directed controller -> controlled relation. Slugs remain local to the scene,
 * including after project import; they are never entity UUID references. */
export function filmSceneControlIssues(scene: Pick<FilmSceneContinuity, "fixtures">): string[] {
  const issues: string[] = [], fixtures = new Map(scene.fixtures.map(fixture => [fixture.id, fixture]));
  for (const fixture of scene.fixtures) {
    const target = fixture.controlsFixtureId;
    if (target === undefined) continue;
    if (typeof target !== "string" || !/^[a-z][a-z0-9_-]*$/.test(target)) issues.push("控制关系的目标必须为小写陈设slug");
    else if (target === fixture.id) issues.push("控制器不能控制自己");
    else if (!fixtures.has(target)) issues.push("控制器引用的受控物必须在同一场景中");
  }
  for (const fixture of scene.fixtures) {
    const visited = new Set<string>(); let id: string | undefined = fixture.id;
    while (id !== undefined && fixtures.has(id)) {
      if (visited.has(id)) { issues.push("陈设控制关系不能形成循环"); break; }
      visited.add(id); id = fixtures.get(id)?.controlsFixtureId;
    }
  }
  return [...new Set(issues)];
}

export function filmShotContinuityIssues(shot: FilmShotContinuity, scene: FilmSceneContinuity, actorIds: readonly string[], previous?: FilmContinuityBoundary): string[] {
  const issues: string[] = [], actors = new Set(actorIds), fixtures = new Map(scene.fixtures.map(fixture => [fixture.id, fixture]));
  issues.push(...filmSceneControlIssues(scene));
  if (shot.visualStyle !== scene.visualStyle) issues.push("镜头与场景的视觉风格不一致");
  for (const state of [shot.startState, shot.endState]) {
    if (state.actors.length !== actors.size || state.actors.some(actor => !actors.has(actor.actorId))) issues.push("起止演员与本镜角色关联不一致");
    if (state.fixtures.length !== fixtures.size || state.fixtures.some(fixture => !fixtures.get(fixture.fixtureId)?.allowedStates.includes(fixture.state))) issues.push("场景陈设状态缺失或超出已定义状态");
    for (const actor of state.actors) for (const id of actor.heldFixtureIds ?? []) if (!fixtures.get(id)?.movable) issues.push("固定陈设不能变成手持道具");
  }
  if (shot.action.actorId && !actors.has(shot.action.actorId) || shot.action.target?.kind === "actor" && !actors.has(shot.action.target.id) || shot.action.target?.kind === "fixture" && !fixtures.has(shot.action.target.id)) issues.push("动作主体或目标没有实际关联");
  if (shot.action.hand !== "none" && !shot.action.actorId) issues.push("手部动作缺少已关联演员");
  if (shot.action.phase === "hold") {
    const actorState = (state: FilmFrameState) => state.actors.map(actor => ({ ...actor, heldFixtureIds: [...(actor.heldFixtureIds ?? [])].sort() })).sort((a, b) => a.actorId.localeCompare(b.actorId));
    if (JSON.stringify(actorState(shot.startState)) !== JSON.stringify(actorState(shot.endState))) issues.push("保持阶段的演员状态不能发生变化");
  }
  for (const end of shot.endState.fixtures) {
    const from = shot.startState.fixtures.find(fixture => fixture.fixtureId === end.fixtureId)?.state;
    // A switch may control another fixture; require an explicit actor/target,
    // rather than pretending that the action target is always the changed item.
    if (from !== end.state && (!shot.action.actorId || !shot.action.target || !["perform", "complete"].includes(shot.action.phase))) issues.push("陈设发生变化但没有对应的动作主体、目标与完成阶段");
    const controllers = scene.fixtures.filter(fixture => fixture.controlsFixtureId === end.fixtureId);
    if (from !== end.state && !shot.timeJump && controllers.length && (shot.action.target?.kind !== "fixture" || !controllers.some(controller => controller.id === shot.action.target?.id))) issues.push(`受控陈设${end.fixtureId}改变状态时，动作目标必须是其直接控制器${controllers.map(controller => controller.id).join("或")}`);
  }
  if (previous?.sceneId === shot.sceneId && !shot.timeJump) {
    const before = new Map(previous.state.fixtures.map(fixture => [fixture.fixtureId, fixture.state]));
    if (shot.startState.fixtures.some(fixture => before.get(fixture.fixtureId) !== fixture.state)) issues.push("上一镜终态与本镜起始陈设状态不连续");
  } else if (!previous && !shot.timeJump && shot.startState.fixtures.some(fixture => fixtures.get(fixture.fixtureId)?.initialState !== fixture.state)) issues.push("场景首次出现的起态与初始陈设状态不一致");
  return [...new Set(issues)];
}

export function filmPlanRanges(total: number, seconds: number, batchSize = 6): FilmPlanRange[] {
  if (![total, seconds, batchSize].every(Number.isSafeInteger) || total < 1 || total > 360 || seconds < 1 || seconds > 15 || batchSize < 1 || batchSize > 6) bad();
  return Array.from({ length: Math.ceil(total / batchSize) }, (_, index) => ({ start: index * batchSize, count: Math.min(batchSize, total - index * batchSize), total, seconds }));
}
