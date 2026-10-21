import type { Project } from "@/lib/studio";
import { filmShotContinuityIssues, parseFilmContinuity, type FilmCharacterContinuity, type FilmContinuity, type FilmContinuityBoundary, type FilmSceneContinuity, type FilmShotContinuity } from "./film-continuity";

export type FilmPromptStage = "character-reference" | "scene-reference" | "keyframe" | "video";
export const FILM_IMAGE_PROJECTION_VERSION = 2;
export type FilmPromptReference = { entityId: string; assetId: string; takeId?: string; sha256?: string; title: string };
export type FilmPromptActor = { id: string; name: string; design: FilmCharacterContinuity };
export type FilmCompiledPrompt = { prompt: string; sourceDigest: string; diagnostics: string[] };
export type FilmStagePromptInput = { stage: FilmPromptStage; continuity: FilmContinuity; actors?: FilmPromptActor[]; scene?: { id: string; name: string; design: FilmSceneContinuity }; references?: FilmPromptReference[]; previousState?: FilmContinuityBoundary; duration?: number };

const appearance = (design: FilmCharacterContinuity) => [design.identity, design.silhouette, design.face, design.palette, design.clothing, ...design.distinctiveFeatures].join("；");
const fixtureDesign = (design: FilmSceneContinuity, natural = false) => design.fixtures.map(fixture => `${natural ? "" : `${fixture.id}=`}${fixture.description}，${fixture.placement}${fixture.movable ? "" : "，固定安装不可手持"}`).join("；");
const fixtureControls = (design: FilmSceneContinuity, natural = false) => design.fixtures.filter(fixture => fixture.controlsFixtureId).map(controller => {
  const target = design.fixtures.find(fixture => fixture.id === controller.controlsFixtureId);
  return `${natural ? controller.description : `${controller.id}（${controller.description}）`}控制${natural ? target?.description : `${target?.id}（${target?.description}）`}`;
}).join("；");
/** Lossless comparison key, not a security token or a claimed cryptographic hash. */
export function filmStageSourceDigest(source: unknown): string { return `film-stage-v1:${JSON.stringify(source)}`; }

export function compileFilmStagePrompt(input: FilmStagePromptInput): FilmCompiledPrompt {
  let design: FilmContinuity;
  try {
    design = parseFilmContinuity(input.continuity);
    if (input.scene) parseFilmContinuity(input.scene.design, "scene");
    for (const actor of input.actors ?? []) parseFilmContinuity(actor.design, "character");
  } catch { return { prompt: "", sourceDigest: "", diagnostics: ["连续性设计字段缺失或无效，请先补齐"] }; }
  const diagnostics: string[] = [], refs = input.references ?? [];
  const lines = [`统一视觉样式：${design.visualStyle}。`];
  let source: unknown;
  if (input.stage === "character-reference" && design.kind === "character") {
    lines.push("独立角色素材：只画一个角色，完整全身、正面自然站姿、居中，面向镜头，清晰展示脸部；面部特征严格保持在设计指定的部位，不移到躯干或其他部位。均匀纯浅灰背景。", `固定身份：${appearance(design)}。`, "直接数字绘画，不画纸张、设定纸、画框、分栏、多视图、标题、标注、签名、文字或水印；不画场景或其他人物，仅保留上述固定穿戴与机体部件，不加剧情道具。");
    source = { projectionVersion: FILM_IMAGE_PROJECTION_VERSION, stage: input.stage, design };
  } else if (input.stage === "scene-reference" && design.kind === "scene") {
    lines.push("无人环境参考图，完整保留建筑与陈设；无人物、机器人、路人、剪影、动物或剧情动作。", `空间基准：${design.layout}。地标：${design.landmarks.join("；")}。`, `固定陈设：${fixtureDesign(design, true)}。`, `基础环境光：${design.lighting}。这一张图唯一的陈设状态：${design.fixtures.map(fixture => `${fixture.description}：${fixture.initialState}`).join("；")}。`, "只画上述当前状态，不展示其他时刻或动作结果。不镜像布局、不移动或更换固定灯具/门窗，不画纸张、标注、签名、文字或水印。灯具发光仅遵从当前陈设状态，基础环境光不得覆盖陈设开关与发光状态。");
    if (fixtureControls(design, true)) lines.push(`固定控制关系：${fixtureControls(design, true)}。控制器与受控物分别位于上述保存位置；本图只画各自当前状态，不表现触碰、按下或提前发生控制结果。`);
    source = { projectionVersion: FILM_IMAGE_PROJECTION_VERSION, stage: input.stage, design };
  } else if ((input.stage === "keyframe" || input.stage === "video") && design.kind === "shot") {
    const scene = input.scene, actors = input.actors ?? [], names = new Map(actors.map(actor => [actor.id, actor.name]));
    if (!scene || scene.id !== design.sceneId) diagnostics.push("缺少本镜已关联场景的连续性设计");
    if (scene) diagnostics.push(...filmShotContinuityIssues(design, scene.design, actors.map(actor => actor.id), input.previousState));
    if (actors.some(actor => actor.design.visualStyle !== design.visualStyle)) diagnostics.push("角色与本镜视觉样式不一致");
    const natural = input.stage === "keyframe", fixtures = new Map(scene?.design.fixtures.map(fixture => [fixture.id, fixture.description]));
    const stateText = (state: FilmShotContinuity["startState"]) => [
      ...state.actors.map(actor => `${names.get(actor.actorId) ?? actor.actorId}：${actor.position}，${actor.pose}，朝向${actor.facing}${actor.heldFixtureIds?.length ? `，仅持${actor.heldFixtureIds.map(id => natural ? fixtures.get(id) ?? id : id).join("、")}` : "，不携带额外道具"}`),
      ...state.fixtures.map(fixture => `${natural ? fixtures.get(fixture.fixtureId) ?? fixture.fixtureId : fixture.fixtureId}=${fixture.state}`),
    ].join("；");
    lines.push(...actors.map(actor => `唯一角色「${actor.name}」固定外形：${appearance(actor.design)}。`));
    if (scene) lines.push(`同一场景「${scene.name}」：${scene.design.layout}；地标${scene.design.landmarks.join("、")}；陈设${fixtureDesign(scene.design, natural)}；基础光线${scene.design.lighting}。`);
    if (scene && fixtureControls(scene.design, natural)) lines.push(`固定控制关系：${fixtureControls(scene.design, natural)}。控制器与受控物各自保持保存位置${natural ? "；本图不表现触碰或提前发生控制结果" : ""}。`);
    if (refs.length) lines.push(`有序参考：${refs.map((ref, index) => `图${index + 1}为「${ref.title}」`).join("；")}。保留对应身份与建筑形状，只按下述起始状态调整姿态与陈设状态。`);
    lines.push(`景别：${design.camera.framing}。画面方向：${design.screenDirection}。`);
    if (input.stage === "keyframe") {
      if (!refs.length) diagnostics.push("本镜缺少实际已采用参考");
      if (refs.length > 3) diagnostics.push("当前多图出图最多消费3张有序参考");
      lines.push(`只画视频开始前的一瞬：${stateText(design.startState)}。`, "所有人物与陈设保持这一瞬的状态，不提前画下一动作或其结果，不加其他人，不更换外形、服装、灯具，不镜像空间。不画文字、标签、签名或水印。灯具发光仅遵从本镜起始陈设状态，场景参考的旧光照与基础环境光不得覆盖本镜状态。");
      source = { projectionVersion: FILM_IMAGE_PROJECTION_VERSION, stage: input.stage, style: design.visualStyle, actors, scene, startState: design.startState, framing: design.camera.framing, screenDirection: design.screenDirection, references: refs.map(({ takeId: _takeId, ...ref }) => ref) };
    } else {
      if (!Number.isSafeInteger(input.duration) || (input.duration ?? 0) < 4 || (input.duration ?? 0) > 15) diagnostics.push("视频镜长必须经过当前能力协商（4至15整数秒）");
      const action = design.action, target = action.target?.kind === "actor" ? names.get(action.target.id) : action.target?.id;
      lines.push(`使用已确认首帧，起始状态：${stateText(design.startState)}。`, `在${input.duration ?? "指定"}秒内完成：${action.actorId ? names.get(action.actorId) ?? action.actorId : "场面"}${action.verb}${target ? `，目标${target}` : ""}；手部${({ left: "左手", right: "右手", both: "双手", none: "无手部动作" } as const)[action.hand]}；动作阶段${action.phase}。`, `结束状态：${stateText(design.endState)}。`, `运镜：${design.camera.movement}。先保持首帧起态，再发生动作，最后达到终态；不在首帧提前达成结果。保持人物身份、固定陈设、屏幕方向与数量，不生成额外对白、旁白或音乐。`);
      const controller = scene?.design.fixtures.find(fixture => action.target?.kind === "fixture" && fixture.id === action.target.id && fixture.controlsFixtureId);
      if (controller) {
        const controlled = scene!.design.fixtures.find(fixture => fixture.id === controller.controlsFixtureId)!, from = design.startState.fixtures.find(fixture => fixture.fixtureId === controlled.id)?.state, to = design.endState.fixtures.find(fixture => fixture.fixtureId === controlled.id)?.state;
        if (from !== to) lines.push(`控制动作因果：操作目标为${controller.id}（${controller.description}，${controller.placement}），由此控制${controlled.id}（${controlled.description}）从${from}到${to}；不把受控物当作需要直接触碰的动作目标。`);
      }
      source = { stage: input.stage, design, actors, scene, duration: input.duration, references: refs };
    }
  } else diagnostics.push("节点设计类型与生成阶段不匹配");
  const prompt = lines.join("\n");
  const limit = input.stage === "video" ? 7000 : 1500;
  if (Array.from(prompt).length > limit) diagnostics.push(`阶段说明超过${limit}字，请缩短设计字段；没有截断身份或动作状态`);
  return { prompt, sourceDigest: filmStageSourceDigest(source), diagnostics: [...new Set(diagnostics)] };
}

type Designed = { filmContinuity?: FilmContinuity };
export function hasFilmContinuity(project: Project): boolean { return [...project.characters, ...project.scenes, ...project.shots].some(card => !!(card as Designed).filmContinuity); }

export function compileFilmImagePrompt(project: Project, cardId: string, references?: FilmPromptReference[]): FilmCompiledPrompt | null {
  const character = project.characters.find(card => card.id === cardId), scene = project.scenes.find(card => card.id === cardId), shot = project.shots.find(card => card.id === cardId);
  const card = character ?? scene ?? shot;
  if (!card || !hasFilmContinuity(project)) return null;
  const design = (card as Designed).filmContinuity;
  if (!design) return { prompt: "", sourceDigest: "", diagnostics: ["节点缺少连续性设计，不能把旧摘要当生成依据"] };
  if (character || scene) return compileFilmStagePrompt({ stage: character ? "character-reference" : "scene-reference", continuity: design });
  if (!shot || design.kind !== "shot") return { prompt: "", sourceDigest: "", diagnostics: ["镜头连续性设计类型不匹配"] };
  return compileFilmProjectShot(project, shot.id, "keyframe", references ?? filmProjectImageReferences(project, shot.id));
}

export function filmProjectImageReferences(project: Project, shotId: string): FilmPromptReference[] {
  const shot = project.shots.find(shot => shot.id === shotId), cards = [...project.characters, ...project.scenes], refs: FilmPromptReference[] = [];
  for (const id of [...(shot?.characters ?? []), ...(shot?.scenes ?? [])]) {
    const card = cards.find(card => card.id === id), assetId = card?.image.match(/\/api\/v1\/assets\/([0-9a-f-]{36})\/file(?:[?#]|$)/i)?.[1];
    if (!card?.takeId || !assetId || refs.some(ref => ref.assetId === assetId)) continue;
    refs.push({ entityId: card.id, assetId, takeId: card.takeId, title: card.title });
  }
  return refs;
}

export function compileFilmProjectShot(project: Project, shotId: string, stage: "keyframe" | "video", references?: FilmPromptReference[]): FilmCompiledPrompt {
  const shot = project.shots.find(shot => shot.id === shotId), design = (shot as Designed | undefined)?.filmContinuity;
  if (!shot || design?.kind !== "shot") return { prompt: "", sourceDigest: "", diagnostics: ["本镜缺少完整起止状态与运镜设计"] };
  const scene = project.scenes.find(scene => scene.id === design.sceneId), sceneDesign = (scene as Designed | undefined)?.filmContinuity;
  const actors: FilmPromptActor[] = [], diagnostics: string[] = [];
  for (const id of shot.characters ?? []) {
    const character = project.characters.find(character => character.id === id), identity = (character as Designed | undefined)?.filmContinuity;
    if (!character || identity?.kind !== "character") diagnostics.push("本镜角色缺少固定身份设计");
    else actors.push({ id, name: character.title, design: identity });
  }
  const earlier = project.shots.slice(0, project.shots.findIndex(item => item.id === shotId)).reverse().find(item => (item as Designed).filmContinuity?.kind === "shot" && ((item as Designed).filmContinuity as FilmShotContinuity).sceneId === design.sceneId);
  const previousDesign = (earlier as Designed | undefined)?.filmContinuity as FilmShotContinuity | undefined;
  const previousState = previousDesign ? { sceneId: previousDesign.sceneId, state: previousDesign.endState, afterShot: project.shots.findIndex(item => item.id === earlier?.id) } : undefined;
  const result = compileFilmStagePrompt({ stage, continuity: design, actors, ...(scene && sceneDesign?.kind === "scene" ? { scene: { id: scene.id, name: scene.title, design: sceneDesign } } : {}), references, previousState, duration: shot.duration });
  return { ...result, diagnostics: [...new Set([...diagnostics, ...result.diagnostics])] };
}

export function requireFilmCompiledPrompt(result: FilmCompiledPrompt): string {
  if (result.diagnostics.length) throw new Error(result.diagnostics.join("；"));
  return result.prompt;
}

/** Relation rows have no creative ordering: a fork can change their UUID sort.
 * Historical comparison may reorder only the complete, currently compiled
 * identity declarations. Every other character of the request remains exact,
 * including reference numbering, state, action and camera instructions. */
export function filmRetainedPromptMatches(project: Project, targetId: string, current: string, retained: unknown): boolean {
  if (typeof retained !== "string") return false;
  if (current === retained) return true;
  const shot = project.shots.find(shot => shot.id === targetId), design = shot?.filmContinuity;
  if (!shot || design?.kind !== "shot") return false;
  const declarations = (shot.characters ?? []).map(id => {
    const actor = project.characters.find(actor => actor.id === id);
    return actor?.filmContinuity?.kind === "character" ? `唯一角色「${actor.title}」固定外形：${appearance(actor.filmContinuity)}。\n` : "";
  });
  if (!declarations.length || declarations.some(value => !value) || new Set(declarations).size !== declarations.length) return false;
  const prefix = `统一视觉样式：${design.visualStyle}。\n`;
  const header = prefix + declarations.join("");
  if (!current.startsWith(header) || !retained.startsWith(prefix)) return false;
  let remaining = retained.slice(prefix.length);
  const unused = new Set(declarations);
  while (unused.size) {
    const matching = [...unused].filter(value => remaining.startsWith(value));
    if (matching.length !== 1) return false;
    remaining = remaining.slice(matching[0].length); unused.delete(matching[0]);
  }
  return remaining === current.slice(header.length);
}
