import type { Project, Shot, StoryCard } from "@/lib/studio";
import { filmSceneControlIssues, filmShotContinuityIssues, parseFilmContinuity, parseFilmFrameState, type FilmPlanBible, type FilmPlanCard, type FilmPlanOutline, type FilmPlanRange, type FilmSceneContinuity, type FilmShotContinuity } from "./film-continuity.ts";
export type { FilmPlanRange, FilmPlanBible, FilmPlanOutline } from "./film-continuity.ts";

export const FILM_PLAN_REJECT = "方案没有读出来，可以再试一次";

export type FilmMode = "video" | "story";

export type FilmDuration = 30 | 60 | 90 | 180 | 600;

export type FilmPlan = {
  schemaVersion?: 2; visualStyle?: string; outline?: FilmPlanOutline[];
  title: string;
  synopsis: string;
  characters: FilmPlanCard[];
  scenes: FilmPlanCard[];
  shots: { title: string; prompt: string; line: string; speaker: string; duration: number; characters?: string[]; scenes?: string[]; filmContinuity?: FilmShotContinuity }[];
};
export type FilmPlanRequirements = { dialogueCount?: number; allowNarration?: boolean };

function chineseNumber(value: number): string {
  const digits = "零一二三四五六七八九";
  if (value < 10) return digits[value];
  if (value < 100) return `${value < 20 ? "" : digits[Math.floor(value / 10)]}十${value % 10 ? digits[value % 10] : ""}`;
  const rest = value % 100;
  return `${digits[Math.floor(value / 100)]}百${!rest ? "" : rest < 10 ? `零${digits[rest]}` : rest < 20 ? `一${chineseNumber(rest)}` : chineseNumber(rest)}`;
}
/** Only exact explicit constraints are extracted; approximate dialogue counts are left unset. */
export function filmPlanRequirements(brief: string): FilmPlanRequirements {
  const counts: number[] = [];
  for (const match of brief.matchAll(/(?:仅|只)(?:有|保留|需要|允许|要|设)?\s*([0-9]+|[零〇一二两三四五六七八九十百千万]{1,12})\s*句\s*(?:人物)?对白/g)) {
    if (/(?:不|别|不要|不能|不是|并非)$/.test(brief.slice(0, match.index))) continue;
    const token = match[1].replaceAll("两", "二").replaceAll("〇", "零");
    if (/[千万]/.test(token)) throw new Error("明确对白数量超过360句，请缩小作品范围；没有提交请求。");
    const value = /^\d+$/.test(token) ? Number(token) : Array.from({ length: 1000 }, (_, i) => i).find(i => chineseNumber(i) === token);
    if (value === undefined) continue;
    if (value > 360) throw new Error("明确对白数量超过360句，请缩小作品范围；没有提交请求。");
    counts.push(value);
  }
  if (new Set(counts).size > 1) throw new Error("一句话包含互相冲突的明确对白数量；没有提交请求。");
  return { ...(counts.length ? { dialogueCount: counts[0] } : {}), ...(/(?:无|没有|不要|不加|不设|不含|不需要)\s*旁白/.test(brief) ? { allowNarration: false } : {}) };
}

function dialogueIssues(shots: FilmPlan["shots"], requirements?: FilmPlanRequirements, range?: FilmPlanRange): string[] {
  const issues: string[] = [];
  if (requirements?.allowNarration === false) shots.forEach((shot, i) => { if (shot.line?.trim() && shot.speaker === "旁白") issues.push(`第${(range?.start ?? 0) + i + 1}镜：明确要求无旁白，line不得由旁白说出`); });
  const expected = requirements?.dialogueCount;
  if (expected !== undefined) {
    if (!Number.isSafeInteger(expected) || expected < 0 || expected > 360) return [...issues, "对白数量约束必须是0至360的整数"];
    const count = shots.filter(shot => shot.line?.trim() && shot.speaker !== "旁白").length;
    if (range) {
      const prior = range.priorDialogueCount ?? (range.start === 0 ? 0 : undefined);
      if (!Number.isSafeInteger(prior) || prior! < 0 || prior! > 360) issues.push("后续分段缺少已确认的全片对白数量，不能猜测剩余额");
      else if (prior! + count > expected) issues.push(`全片仅允许${expected}句对白，之前已用${prior}句，本段${count}句超过剩余额`);
      else if (range.start + range.count === range.total && prior! + count !== expected) issues.push(`最后一段结束后全片必须恰有${expected}句对白，实际${prior! + count}句`);
    } else if (count !== expected) issues.push(`全片必须恰有${expected}句对白，实际${count}句`);
  }
  return issues;
}

/** A paid continuation must still use the exact saved design of the first part. */
export function filmPlanBibleIssues(project: Project, bible: FilmPlanBible): string[] {
  const issues: string[] = [];
  for (const [kind, expected, actual] of [["人物", bible.characters, project.characters], ["场景", bible.scenes, project.scenes]] as const) {
    for (const card of expected) {
      const matches = actual.filter(current => current.title === card.name);
      if (matches.length !== 1) { issues.push(`${kind}「${card.name}」已改名、缺失或重名，不能继续使用冻结设定`); continue; }
      try {
        const expectedDesign = parseFilmContinuity(card.filmContinuity, kind === "人物" ? "character" : "scene");
        const actualDesign = parseFilmContinuity(matches[0].filmContinuity, kind === "人物" ? "character" : "scene");
        if (JSON.stringify(expectedDesign) !== JSON.stringify(actualDesign)) issues.push(`${kind}「${card.name}」设计已变化，请先明确重建方案`);
      } catch { issues.push(`${kind}「${card.name}」缺少可核对的冻结连续性设计`); }
    }
  }
  return issues;
}

const TITLE_MAX = 60;
const SYNOPSIS_MAX = 500;
const NAME_MAX = 40;
const PROMPT_MAX = 1500;
const LINE_MAX = 200;
const CARD_MAX = 4;

function reject(): never {
  throw new Error(FILM_PLAN_REJECT);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function unwrap(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed.startsWith("```")) return trimmed;
  const fenced = trimmed.match(/^```(?:json)?[ \t]*\r?\n?([\s\S]*)\r?\n?```$/i);
  if (!fenced) reject();
  return fenced[1].trim();
}

function readString(value: unknown, max: number | null, required: boolean): string {
  if (value === undefined) {
    if (required) reject();
    return "";
  }
  if (typeof value !== "string") reject();
  const text = value.trim();
  if ((max !== null && text.length > max) || (required && text.length === 0)) reject();
  return text;
}

function readCards(value: unknown): { name: string; prompt: string }[] {
  if (!Array.isArray(value) || value.length < 1 || value.length > CARD_MAX) reject();
  return value.map((item) => {
    if (!isRecord(item)) reject();
    return {
      name: readString(item.name, NAME_MAX, false),
      prompt: readString(item.prompt, PROMPT_MAX, false),
    };
  });
}

function readNames(value: unknown, names: ReadonlySet<string>): string[] | undefined {
  if (value === undefined) return undefined; // Older plans have no typed references.
  if (!Array.isArray(value) || value.length > CARD_MAX) reject();
  const refs = value.map((item) => readString(item, NAME_MAX, true));
  if (new Set(refs).size !== refs.length || refs.some((name) => !names.has(name))) reject();
  return refs;
}

function readShots(value: unknown, spec: { count: number; seconds: number }, names: ReadonlySet<string>, sceneNames: ReadonlySet<string>): FilmPlan["shots"] {
  if (!Array.isArray(value) || value.length !== spec.count) reject();
  return value.map((item) => {
    if (!isRecord(item)) reject();
    const speaker = readString(item.speaker, NAME_MAX, false);
    if (speaker !== "旁白" && !names.has(speaker)) reject();
    if (typeof item.duration !== "number" || item.duration !== spec.seconds) reject();
    const line = readString(item.line, LINE_MAX, false);
    const characters = readNames(item.characters, names);
    const scenes = readNames(item.scenes, sceneNames);
    if (line && speaker !== "旁白" && characters && !characters.includes(speaker)) reject();
    return {
      title: readString(item.title, null, false),
      prompt: readString(item.prompt, PROMPT_MAX, true),
      line,
      speaker,
      duration: spec.seconds,
      ...(characters !== undefined ? { characters } : {}),
      ...(scenes !== undefined ? { scenes } : {}),
    };
  });
}

export function filmShotSpec(mode: FilmMode, duration: FilmDuration): { count: number; seconds: number } {
  if (mode === "video") return { count: 4, seconds: 4 };
  switch (duration) {
    case 30:
      return { count: 6, seconds: 5 };
    case 60:
      return { count: 12, seconds: 5 };
    case 90:
      return { count: 15, seconds: 6 };
    case 180:
      return { count: 36, seconds: 5 };
    case 600:
      return { count: 60, seconds: 10 };
    default: {
      const unreachable: never = duration;
      return unreachable;
    }
  }
}

export function filmPrompt(mode: FilmMode, duration: FilmDuration, sentence: string, range?: FilmPlanRange): string {
  const spec = range ?? filmShotSpec(mode, duration);
  const requirements = filmPlanRequirements(sentence);
  const label = mode === "video" ? "视频" : "故事";
  return [
    `[[film-plan:${mode}:${spec.count}]]`,
    "[[film-continuity:v2]]",
    `你是虚构${label}的编剧与分镜导演。请从用户的一句话原创一个可制作的完整方案，直接完成创作。`,
    "这不是信息抽取、表单填写或输入完整性审核。用户无需提供title、synopsis、人物设定、场景设定或其他JSON字段值；请在一句话限定内自行创作这些细节，不追问，不返回input_missing、status或缺少字段说明。",
    `镜头数：${spec.count}。每镜 ${spec.seconds} 秒。`,
    `一句话：${sentence}`,
    "只返回完整方案JSON，不要解释，不要用Markdown。顶层schemaVersion必须是JSON数字2，不是字符串，也不是状态对象。",
    "下面仅为输出结构示例，不是待处理输入，也不是用户还须填写的材料。示例中的人物名、场景名、身份、状态与故事细节都须依据用户一句话原创替换。",
    filmPlanOutputShape(range?.total ?? spec.count, spec.seconds),
    `outline的start是从0开始的镜头索引，不是秒数；count是镜头数量，每项1至6镜，后一项start必须等于前一项start+count，连续覆盖全片${range?.total ?? spec.count}镜。`,
    `characters 和 scenes 各 1 到 4 个，名称非空且在同类中唯一。shots 的长度必须是 ${spec.count}。每个 shot 的 duration 必须是 ${spec.seconds}，prompt 必填。每镜 characters 和 scenes 必须明确列出实际在场的角色名和场景名，只能引用上面的名称，空镜人物可为[]。speaker 是「旁白」或在本镜 characters 中的角色名。`,
    "line仅写实际说出的原句，不写人物名、动作或声音说明；静默镜头line为空字符串。用户要求无旁白时不得补旁白。叙事动作、起止状态、空间方向和镜头运动写入filmContinuity；prompt仅为可读摘要，不作阶段生成依据。",
    ...(Object.keys(requirements).length ? [`必须满足已明确的作品约束：${JSON.stringify(requirements)}。dialogueCount只统计非空line且speaker不是旁白的镜头，每个镜头最多一句。${range && requirements.dialogueCount !== undefined ? `这是全片总数，之前已确认${range.priorDialogueCount ?? 0}句，本段最多使用剩余${requirements.dialogueCount - (range.priorDialogueCount ?? 0)}句；最后一段结束时全片必须恰好达到总数。` : "不得自行增加或减少指定对白数量。"}`] : []),
    "必须schemaVersion=2。prompt只作摘要，实际生成只消费filmContinuity。全体visualStyle逐字同一份，设计字段简短具体（每字段建议10至40字），不写纸张/设计稿版式/签名。人物固定形体、眼脸、配色、衣着与识别点；场景固定空间和灯具等陈设外形/位置/允许状态。",
    "角色设计必须能在远景和侧面辨认。silhouette写清固定站立身高或可比较的尺度、头身比；同场人物还要约定相对身高，远近、弯腰与镜头切换不能改变角色本体比例。非人角色要分别写清头部眼脸、躯干标识和四肢形态，避免把胸灯等标识误写成眼睛；不要用多个互相矛盾的造型方案。场景layout与fixture.placement使用同一组固定空间锚点，明确门内或门外、台阶上或下、墙面左右及高度，后续镜头不得自行换方位或款式。",
    "演员的position明确脚底所在平面和与交互对象的距离，pose明确手与目标的接近、接触或离开关系；检查短臂、后退一步等条件下能否实际触及，不用模糊的护住、举起替代可见姿态。角色自带的眼灯、头灯、胸灯与场景灯具分别命名，并在每镜pose中明确自带灯的首终发光状态，不能从参考图继承不合本镜的光态。上述固定尺度与部件身份写入同一角色设定，后续分段逐字复用，不能到下一段重新设计。",
    "scene.lighting只定义基础环境光，不写可变灯具开关或发光结果；灯具发光仅由fixtures当前状态决定。",
    "所有scene.fixtures[].id必须匹配^[a-z][a-z0-9_-]*$，例如desk_left、laptop_right；不得用camelCase或中文。所有fixtureId、heldFixtureIds及fixture动作目标逐字引用这些id。",
    "如果设定存在开关、按钮等控制器，必须把控制器与受控物分别定义为同场景fixtures，controller.controlsFixtureId填写受控物slug；不要把开关埋在灯具description中。关系不能自指、悬空或成环。起终态列出全部物件；非timeJump镜内受控物状态改变时，action.target必须指直接控制器而非灯等受控物。无控制器则省略controlsFixtureId。",
    "fixture.description只写不随动作改变的材料、形状和结构，不把暖黄发光、敞开或已按下写成永久外观。allowedStates使用可见且简短的状态描述，例如灯具用‘灭，灯芯暗色无亮点’和‘亮，灯芯暖黄发光’，首终态逐字引用，避免只有抽象开关值而缺少实际画面状态。",
    "每镜只在一个sceneId场景中，sceneId与actorId先填名称，必须与characters/scenes的name对应。startState/endState演员与本镜characters完全一致、陈设与场景fixtures完全一致。action写主体、动作、目标、左右手和阶段。起态是动作发生前，终态才是结果，开灯等必须先未亮后点亮。固定movable=false陈设禁止heldFixtureIds。",
    `按每镜${spec.seconds}秒安排实际可拍的动作，只设一个主要动作。手部交互的起态应已接近目标但尚未接触，写清使用哪只手、接触、受控物响应、离开及终态，避免在同一短镜中同时远距离走位、转身和操作。camera.framing必须覆盖执行者、交互目标及需要看见的结果；控制器与受控物应在该机位同时可见，不能靠画外变化证明因果。连续动作保持同侧机位和行进方向，演员position明确脚底所在平面，不以含混的“门前”“台阶旁”代替。`,
    "需要核对落脚、承托或身体接触关系的镜头，camera.framing须完整容纳相关人物、动作起终端点及地面或其他支撑接触面，四周留画边安全距离，不裁去关键头、手、脚，不把端点贴在画边。按该镜实际核对需要选择足够景别，不把所有镜头强制远景；表情或不需核对脚底的细节镜头仍可近景。camera.framing最多80字符，只写简明构图与必要留边，动作细节写入action和起终态。",
    "action.phase只能是prepare、perform、complete、hold，不能填写rise、step等动作名；起身、转头、迈步等状态变化用perform。hold要求startState与endState逐项完全相同。action.hand只能是none、left、right、both，默认none。target仅在真正交互时指向该对象；步行、说话、等待等不相关动作不要复制街灯或其他陈设作target，也不要凭空增加左右手动作。没有交互对象就省略target。",
    'action.target若存在必须是对象：人物用{"kind":"actor","id":"本镜人物名"}，物件用{"kind":"fixture","id":"该场景物件slug"}；禁止字符串或null。每个演员的actorId必须填写，不允许只写姿态。控制器例为{"id":"button","description":"方形按钮","placement":"右墙腰高","movable":false,"initialState":"松开","allowedStates":["松开","按下"],"controlsFixtureId":"lamp"}，其中lamp必须另有完整定义。',
    "distinctiveFeatures只写永久外观，不把伞、纸袋等可转移道具写成人物固有识别点；确需这些道具时，定义为movable fixtures并在起止heldFixtureIds和姿态中保持归属一致。首帧必须是动作开始前，开伞镜不能在起态就已举着展开的伞；摘要须与typed在场演员、动作和状态相符。",
    "相邻或返回同场景时，上一镜endState.fixtures须等于本镜startState.fixtures；只有明确timeJump=true+timeJumpReason才可跳时。只改运镜时只改camera.movement，不改角色、起终态、动作。",
    ...(range ? [`全片${range.total}镜，本次仅第${range.start + 1}至${range.start + range.count}镜，每镜${range.seconds}秒；严禁返回整片${range.total}镜。`, range.bible ? `冻结Bible，逐字复用；可省略characters/scenes/visualStyle/outline，解析器会复用原件，若返回则必须逐字一致：${JSON.stringify(range.bible)}` : `先给全片outline，每项{start,count,summary}，start从0开始，每段最多6镜，连续覆盖${range.total}镜；本次只返回首段镜头。`, ...(range.previousStates?.length ? [`已出现各场景的最新终态：${JSON.stringify(range.previousStates)}；返回场景也必须从对应最新陈设状态衔接，不重置为初态。`] : []), ...(range.previousState ? [`前段最后一镜终态：${JSON.stringify(range.previousState)}；从此衔接，不倒退或提前完成。`] : [])] : []),
    `现在从用户一句话进行虚构创作并输出完整JSON，shots精确${spec.count}镜，每镜duration=${spec.seconds}；不得把输出结构示例当作缺失输入而拒绝创作。`,
  ].join("\n");
}

function filmPlanOutputShape(total: number, seconds: number) {
  const style = "统一美术样式", actor = "角色名", scene = "场景名";
  const frame = { actors: [{ actorId: actor, position: "位置", pose: "当前姿态", facing: "朝向", heldFixtureIds: [] }], fixtures: [{ fixtureId: "fixture1", state: "初态" }] };
  return JSON.stringify({ schemaVersion: 2, title: "依据一句话原创的作品名", synopsis: "原创故事的起因、行动与结局", visualStyle: style, outline: Array.from({ length: Math.ceil(total / 6) }, (_, index) => ({ start: index * 6, count: Math.min(6, total - index * 6), summary: `第${index + 1}段原创事件` })), characters: [{ name: actor, prompt: "人物摘要", filmContinuity: { schemaVersion: 1, kind: "character", visualStyle: style, identity: "身份", silhouette: "体型", face: "固定眼脸形状", palette: "固定配色", clothing: "固定衣着", distinctiveFeatures: ["识别点"] } }], scenes: [{ name: scene, prompt: "场景摘要", filmContinuity: { schemaVersion: 1, kind: "scene", visualStyle: style, layout: "空间方位", lighting: "基础光线", landmarks: ["地标"], fixtures: [{ id: "fixture1", description: "固定物外形", placement: "固定位置", movable: false, initialState: "初态", allowedStates: ["初态", "终态"] }] } }], shots: [{ title: "本镜原创事件", prompt: "摘要", characters: [actor], scenes: [scene], line: "", speaker: actor, duration: seconds, filmContinuity: { schemaVersion: 1, kind: "shot", visualStyle: style, sceneId: scene, startState: frame, endState: frame, action: { actorId: actor, verb: "保持站立并观察", hand: "none", phase: "hold" }, camera: { framing: "景别", movement: "运镜" }, screenDirection: "方向", timeJump: false } }] });
}

type FilmPlanShot = { id: string; kind?: string; prompt: string; image: string; takeId?: string };

export function applyFilmPlan<T extends { shots: FilmPlanShot[] }>(project: T, plan: FilmPlan): T {
  const cards = project.shots.filter((shot) => shot.kind !== "poster");
  if (plan.shots.length !== cards.length) return project;
  const prompts = new Map<string, string>();
  cards.forEach((shot, index) => {
    const next = plan.shots[index]?.prompt ?? "";
    const adopted = shot.image.trim() !== "" || !!shot.takeId;
    if (shot.prompt !== "" || adopted || next === "") return;
    prompts.set(shot.id, next);
  });
  if (prompts.size === 0) return project;
  return {
    ...project,
    shots: project.shots.map((shot) => (prompts.has(shot.id) ? { ...shot, prompt: prompts.get(shot.id) ?? shot.prompt } : shot)),
  };
}

/** Concrete repair feedback; the parser below remains the single acceptance oracle. */
export function filmPlanDiagnostics(raw: string, spec: { count: number; seconds: number }, requirements?: FilmPlanRequirements, range?: FilmPlanRange): string[] {
  let value: unknown;
  try { value = JSON.parse(unwrap(raw)); } catch { return ["返回值必须是完整方案JSON，当前文本不是可解析JSON"]; }
  if (!isRecord(value)) return ["顶层必须为方案对象，不得返回状态、数组或null"];
  const data = range?.bible ? { ...value, visualStyle: value.visualStyle ?? range.bible.visualStyle, characters: value.characters ?? range.bible.characters, scenes: value.scenes ?? range.bible.scenes, outline: value.outline ?? range.bible.outline } : value;
  const issues: string[] = [], add = (text: string) => { if (!issues.includes(text)) issues.push(text); };
  if (data.schemaVersion !== 2) add("顶层schemaVersion必须为JSON数字2，不能返回input_missing/status对象");
  const cardRows = (key: "characters" | "scenes") => {
    const rows = data[key];
    if (!Array.isArray(rows) || rows.length < 1 || rows.length > CARD_MAX) { add(`${key}必须包含1至4个命名对象`); return []; }
    const names = rows.map(row => isRecord(row) && typeof row.name === "string" ? row.name.trim() : "");
    if (names.some(name => !name || name.length > NAME_MAX) || new Set(names).size !== names.length) add(`${key}.name必须非空、唯一且不超过40字`);
    rows.forEach((row, index) => {
      const path = `${key}[${index}].filmContinuity`;
      try { parseFilmContinuity(isRecord(row) ? row.filmContinuity : undefined, key === "characters" ? "character" : "scene"); } catch { add(`${path}不满足严格结构：核对必填字段、长度、枚举、重复项与未知字段`); }
      const design = isRecord(row) && isRecord(row.filmContinuity) ? row.filmContinuity : undefined;
      if (design && design.visualStyle !== data.visualStyle) add(`${path}.visualStyle必须与顶层visualStyle逐字一致`);
      if (key === "scenes" && Array.isArray(design?.fixtures)) design.fixtures.forEach((fixture, fi) => {
        if (!isRecord(fixture)) return;
        if (typeof fixture.id !== "string" || !/^[a-z][a-z0-9_-]*$/.test(fixture.id)) add(`${path}.fixtures[${fi}].id必须是小写slug（如fixture_1），不得大写；所有fixtureId和action.target.id引用须同步一致`);
        if (Array.isArray(fixture.allowedStates) && !fixture.allowedStates.includes(fixture.initialState)) add(`${path}.fixtures[${fi}].initialState不在allowedStates中`);
      });
      if (key === "scenes" && Array.isArray(design?.fixtures) && design.fixtures.every(isRecord)) for (const issue of filmSceneControlIssues({ fixtures: design.fixtures as FilmSceneContinuity["fixtures"] })) add(`${path}：${issue}`);
    });
    return rows.filter(isRecord);
  };
  const characters = cardRows("characters"), scenes = cardRows("scenes"), names = new Set(characters.map(row => row.name));
  const rows = data.shots;
  if (!Array.isArray(rows)) { add(`shots必须是精确${spec.count}镜的数组`); return issues; }
  if (rows.length !== spec.count) add(`镜数错误：必须${spec.count}镜，实际${rows.length}镜`);
  const boundaries = new Map((range?.previousStates ?? []).map(state => [state.sceneId, state.state]));
  if (range?.previousState) boundaries.set(range.previousState.sceneId, range.previousState.state);
  rows.forEach((row, index) => {
    const label = `第${(range?.start ?? 0) + index + 1}镜`, path = `shots[${index}].filmContinuity`;
    if (!isRecord(row)) { add(`${label}必须为镜头对象`); return; }
    if (row.duration !== spec.seconds) add(`${label}duration必须为数字${spec.seconds}秒`);
    const cast = Array.isArray(row.characters) ? row.characters : [], linkedScenes = Array.isArray(row.scenes) ? row.scenes : [];
    if (!Array.isArray(row.characters) || new Set(cast).size !== cast.length || cast.some(id => !names.has(id))) add(`${label}characters必须是不重复的已定义角色名数组`);
    if (linkedScenes.length !== 1 || !scenes.some(scene => scene.name === linkedScenes[0])) add(`${label}scenes必须明确关联一个已定义场景`);
    if (row.speaker !== "旁白" && !names.has(row.speaker)) add(`${label}speaker必须为已定义角色名或旁白`);
    if (typeof row.line === "string" && row.line.trim() && row.speaker !== "旁白" && !cast.includes(row.speaker)) add(`${label}有对白，但speaker未关联到本镜characters；必须明确该人物实际在场及对应起止演员状态，或删除本镜多余对白`);
    if (typeof row.line !== "string" && row.line !== undefined || typeof row.line === "string" && row.line.length > LINE_MAX) add(`${label}line只能是一句不超过200字的原句，静默用空字符串`);
    let parsed: FilmShotContinuity | undefined;
    try { parsed = parseFilmContinuity(row.filmContinuity, "shot") as FilmShotContinuity; } catch { add(`${path}结构无效：核对actor集合、hold起终态、fixture slug、action关联、枚举及必填字段`); }
    const design = isRecord(row.filmContinuity) ? row.filmContinuity : undefined;
    if (!design) return;
    if (design.visualStyle !== data.visualStyle) add(`${path}.visualStyle必须与顶层visualStyle逐字一致`);
    if (design.sceneId !== linkedScenes[0]) add(`${label}filmContinuity.sceneId必须等于本镜scenes唯一名称`);
    const action = isRecord(design.action) ? design.action : undefined, target = isRecord(action?.target) ? action.target : undefined;
    if (action && !["prepare", "perform", "complete", "hold"].includes(String(action.phase))) add(`${path}.action.phase只能是prepare、perform、complete、hold；起身、转头或迈步等变化用perform`);
    if (!parsed && action?.phase === "hold" && JSON.stringify(design.startState) !== JSON.stringify(design.endState)) add(`${path}.action.phase为hold但startState与endState不同：将${path}.action.phase从hold改为perform，保留已写起终态和动作；不要继续用hold，也不要改动未报错镜头`);
    if (action?.actorId !== undefined && !cast.includes(action.actorId)) add(`${label}action.actorId不在本镜characters中，不能让缺席角色执行动作`);
    if (target?.kind === "actor" && !cast.includes(target.id)) add(`${label}action.target的角色未在本镜关联`);
    if (target?.kind === "fixture" && (typeof target.id !== "string" || !/^[a-z][a-z0-9_-]*$/.test(target.id))) add(`${path}.action.target.id必须与场景中小写fixture slug完全一致`);
    const sceneRow = scenes.find(scene => scene.name === design.sceneId), scene = sceneRow && isRecord(sceneRow.filmContinuity) ? sceneRow.filmContinuity : undefined;
    const definitions = Array.isArray(scene?.fixtures) ? scene.fixtures.filter(isRecord) : [];
    for (const phase of ["startState", "endState"] as const) {
      const state = isRecord(design[phase]) ? design[phase] : undefined;
      const actors = Array.isArray(state?.actors) ? state.actors.filter(isRecord) : [];
      if (actors.length !== cast.length || actors.some(actor => !cast.includes(actor.actorId))) add(`${label}${phase}.actors必须与本镜characters完全一致`);
      const fixtures = Array.isArray(state?.fixtures) ? state.fixtures.filter(isRecord) : [];
      if (fixtures.length !== definitions.length || fixtures.some(fixture => !definitions.some(def => def.id === fixture.fixtureId))) add(`${label}${phase}.fixtures必须完整列出所属场景的所有陈设，不得遗漏或新增未定义陈设`);
      for (const [fi, fixture] of fixtures.entries()) {
        if (typeof fixture.fixtureId !== "string" || !/^[a-z][a-z0-9_-]*$/.test(fixture.fixtureId)) add(`${path}.${phase}.fixtures[${fi}].fixtureId必须与场景中小写fixture slug完全一致`);
        const definition = definitions.find(def => def.id === fixture.fixtureId);
        if (definition && (!Array.isArray(definition.allowedStates) || !definition.allowedStates.includes(fixture.state))) add(`${label}${phase}陈设状态不在对应allowedStates中`);
      }
      for (const actor of actors) if (Array.isArray(actor.heldFixtureIds) && actor.heldFixtureIds.some(id => !definitions.some(def => def.id === id && def.movable === true))) add(`${label}${phase}演员持有未定义或固定不可移动的陈设`);
    }
    if (parsed && scene) {
      try {
        const sceneDesign = parseFilmContinuity(scene, "scene");
        if (sceneDesign.kind === "scene") {
          const previous = boundaries.get(parsed.sceneId);
          filmShotContinuityIssues(parsed, sceneDesign, cast.filter((id): id is string => typeof id === "string"), previous ? { sceneId: parsed.sceneId, state: previous, afterShot: index } : undefined).forEach(issue => add(`${label}：${issue}`));
          boundaries.set(parsed.sceneId, parsed.endState);
        }
      } catch { /* Scene schema diagnostics above identify the actual malformed fields. */ }
    }
  });
  const countable = rows.filter(isRecord).map(row => ({ line: typeof row.line === "string" ? row.line : "", speaker: typeof row.speaker === "string" ? row.speaker : "" })) as FilmPlan["shots"];
  dialogueIssues(countable, requirements, range).forEach(add);
  try { parseFilmPlan(raw, spec, range, requirements); } catch { if (!issues.length) add("方案未通过严格解析：请核对title/synopsis、完整outline、冻结Bible与全部typed字段"); }
  return issues;
}

export function parseFilmPlan(raw: string, spec: { count: number; seconds: number }, range?: FilmPlanRange, requirements?: FilmPlanRequirements): FilmPlan {
  let data: unknown;
  try {
    data = JSON.parse(unwrap(raw));
  } catch (error) {
    if (error instanceof Error && error.message === FILM_PLAN_REJECT) throw error;
    reject();
  }
  if (!isRecord(data)) reject();
  if (data.schemaVersion !== undefined && data.schemaVersion !== 2) reject();
  if (range && (!Number.isSafeInteger(range.start) || !Number.isSafeInteger(range.count) || range.start < 0 || range.count < 1 || range.count > 6 || range.start + range.count > range.total || range.count !== spec.count || range.seconds !== spec.seconds || range.start > 0 && !range.bible || range.priorDialogueCount !== undefined && (!Number.isSafeInteger(range.priorDialogueCount) || range.priorDialogueCount < 0 || range.priorDialogueCount > 360))) reject();
  if (range?.bible) data = { ...data, visualStyle: data.visualStyle ?? range.bible.visualStyle, characters: data.characters ?? range.bible.characters, scenes: data.scenes ?? range.bible.scenes, outline: data.outline ?? range.bible.outline };
  if (!isRecord(data)) reject();
  const characters = readCards(data.characters);
  const scenes = readCards(data.scenes);
  if (new Set(characters.map((card) => card.name)).size !== characters.length || new Set(scenes.map((card) => card.name)).size !== scenes.length) reject();
  const plan: FilmPlan = {
    title: readString(data.title, TITLE_MAX, false),
    synopsis: readString(data.synopsis, SYNOPSIS_MAX, false),
    characters,
    scenes,
    shots: readShots(data.shots, spec, new Set(characters.map((item) => item.name)), new Set(scenes.map((item) => item.name))),
  };
  if (data.schemaVersion === 2) {
    plan.schemaVersion = 2; plan.visualStyle = readString(data.visualStyle, 120, true);
    for (const [key, kind] of [["characters", "character"], ["scenes", "scene"]] as const) {
      plan[key] = plan[key].map((card, index) => {
        if (!card.name || !isRecord((data[key] as unknown[])[index])) reject();
        const design = parseFilmContinuity(((data[key] as unknown[])[index] as Record<string, unknown>).filmContinuity, kind);
        if (design.visualStyle !== plan.visualStyle || design.kind === "shot") reject();
        return { ...card, filmContinuity: design };
      });
    }
    const total = range?.total ?? spec.count;
    const outline = data.outline;
    if (!Array.isArray(outline) || !outline.length || outline.length > 60) reject();
    let covered = 0;
    plan.outline = outline.map(item => { if (!isRecord(item) || item.start !== covered || !Number.isSafeInteger(item.count) || Number(item.count) < 1 || Number(item.count) > 6) reject(); const row = { start: covered, count: Number(item.count), summary: readString(item.summary, 200, true) }; covered += row.count; return row; });
    if (covered !== total) reject();
    if (range?.bible && JSON.stringify({ visualStyle: plan.visualStyle, characters: plan.characters, scenes: plan.scenes, outline: plan.outline }) !== JSON.stringify(range.bible)) reject();
    const boundaries = new Map<string, NonNullable<FilmPlanRange["previousState"]>>();
    if (range?.previousStates !== undefined && (!Array.isArray(range.previousStates) || range.previousStates.length > 4 || new Set(range.previousStates.map(state => state?.sceneId)).size !== range.previousStates.length)) reject();
    const seed = (boundary: NonNullable<FilmPlanRange["previousState"]>) => {
      if (!boundary || !Number.isSafeInteger(boundary.afterShot) || boundary.afterShot < 0 || boundary.afterShot > (range?.start ?? 0)) reject();
      const scene = plan.scenes.find(scene => scene.name === boundary.sceneId)?.filmContinuity;
      const state = parseFilmFrameState(boundary.state), knownActors = new Set(plan.characters.map(card => card.name));
      if (scene?.kind !== "scene" || state.actors.some(actor => !knownActors.has(actor.actorId) || actor.heldFixtureIds?.some(id => !scene.fixtures.find(fixture => fixture.id === id)?.movable)) || state.fixtures.length !== scene.fixtures.length || state.fixtures.some(item => !scene.fixtures.find(fixture => fixture.id === item.fixtureId)?.allowedStates.includes(item.state))) reject();
      const before = boundaries.get(boundary.sceneId);
      if (before && (before.afterShot !== boundary.afterShot || JSON.stringify(before.state) !== JSON.stringify(state))) reject();
      boundaries.set(boundary.sceneId, { sceneId: boundary.sceneId, state, afterShot: boundary.afterShot });
    };
    for (const boundary of range?.previousStates ?? []) seed(boundary);
    if (range?.previousState) seed(range.previousState);
    plan.shots = plan.shots.map((shot, index) => {
      const source = (data.shots as Record<string, unknown>[])[index], design = parseFilmContinuity(source.filmContinuity, "shot") as FilmShotContinuity;
      const scene = plan.scenes.find(scene => scene.name === design.sceneId)?.filmContinuity;
      if (design.visualStyle !== plan.visualStyle || !shot.characters || shot.scenes?.length !== 1 || shot.scenes[0] !== design.sceneId || scene?.kind !== "scene" || filmShotContinuityIssues(design, scene, shot.characters, boundaries.get(design.sceneId)).length) reject();
      boundaries.set(design.sceneId, { sceneId: design.sceneId, state: design.endState, afterShot: (range?.start ?? 0) + index });
      return { ...shot, filmContinuity: design };
    });
  } else if (range) reject();
  if (dialogueIssues(plan.shots, requirements, range).length) reject();
  return plan;
}

export type FilmPlanConflict = { targetId: string; field: "structure" | "characters" | "scenes" | "prompt" | "notes"; reason: string };
export type FilmDialogueRef = { shotId: string; text: string; speakerId: string | null };
export type FilmPlanApplication = { project: Project; changed: boolean; conflicts: FilmPlanConflict[]; dialogueRefs: FilmDialogueRef[] };

const sameIds = (a?: string[], b?: string[]) => JSON.stringify(a ?? []) === JSON.stringify(b ?? []);
const hasMedia = (card: StoryCard | Shot) => !!(card.image.trim() || card.takeId || ("video" in card && card.video));
const sameSource = (a: StoryCard, b?: StoryCard) => !!b && a.title === b.title && a.prompt === b.prompt && a.image === b.image && a.takeId === b.takeId;
function placeholder(card: StoryCard, kind: "characters" | "scenes") {
  return !card.prompt.trim() && !hasMedia(card) && !card.messages?.length && (kind === "characters" ? /^人物\s*\d+$/ : /^(?:场地|场景)\s*\d+$/).test(card.title);
}

/** Explicitly apply a production plan. Media adoption and the original script are never changed.
 * `source` is the project captured before planning; shot rows bind to its IDs, not a later display order.
 * The returned Project persists through the existing store/diff, including normal relation commands.
 */
export function applyFilmPlanObjects(project: Project, plan: FilmPlan, options: { source?: Project; createId?: () => string; shotIds?: readonly string[] } = {}): FilmPlanApplication {
  const source = options.source ?? project;
  const allSourceShots = source.shots.filter((shot) => shot.kind !== "poster");
  const sourceShots = options.shotIds ? options.shotIds.map(id => allSourceShots.find(shot => shot.id === id)).filter((shot): shot is Shot => !!shot) : allSourceShots;
  const conflicts: FilmPlanConflict[] = [];
  const unchanged = (): FilmPlanApplication => ({ project, changed: false, conflicts, dialogueRefs: filmDialogueRefs(project) });
  if (project.id !== source.id || options.shotIds && (new Set(options.shotIds).size !== options.shotIds.length || sourceShots.length !== options.shotIds.length) || sourceShots.length !== plan.shots.length || sourceShots.some((shot) => !project.shots.some((current) => current.id === shot.id && current.kind !== "poster"))) {
    conflicts.push({ targetId: project.id, field: "structure", reason: "分镜结构已变化，没有把旧方案按当前位置套进新分镜。" });
    return unchanged();
  }
  const createId = options.createId ?? (() => crypto.randomUUID());
  const resolveCards = (kind: "characters" | "scenes", planned: FilmPlan["characters"]) => {
    const cards = project[kind].slice();
    const names = new Map<string, string>();
    const claimed = new Set<string>();
    for (const item of planned) {
      if (!item.name.trim() || names.has(item.name)) {
        conflicts.push({ targetId: project.id, field: kind, reason: "角色或场景名称缺失/重复，没有按位置猜测身份。" });
        continue;
      }
      const matches = cards.filter((card) => card.title === item.name);
      if (matches.length > 1) {
        conflicts.push({ targetId: project.id, field: kind, reason: `「${item.name}」有多个同名对象，请先明确引用。` });
        continue;
      }
      let card: StoryCard | undefined = matches[0];
      if (!card) card = cards.find((candidate) => !claimed.has(candidate.id) && placeholder(candidate, kind) && sameSource(candidate, source[kind].find((before) => before.id === candidate.id)));
      if (card) {
        const cardId = card.id;
        claimed.add(cardId);
        const before = source[kind].find((old) => old.id === cardId);
        if (!hasMedia(card) && sameSource(card, before) && !card.prompt.trim()) {
          const next = { ...card, title: item.name, prompt: item.prompt, ...(item.filmContinuity ? { filmContinuity: item.filmContinuity } : {}) };
          cards[cards.findIndex((current) => current.id === cardId)] = next;
          card = next;
        }
      } else {
        // Identity is allocated once; subsequent applications match the saved name and retain it.
        const offset = cards.length;
        card = { id: createId(), title: item.name, prompt: item.prompt, ...(item.filmContinuity ? { filmContinuity: item.filmContinuity } : {}), image: "", messages: [], position: kind === "characters" ? { x: 24 + offset * 188, y: 200 } : { x: 24 + offset * 240, y: 508 } };
        cards.push(card);
      }
      names.set(item.name, card.id);
    }
    return { cards, names };
  };
  const characters = resolveCards("characters", plan.characters);
  const scenes = resolveCards("scenes", plan.scenes);
  const plannedShots = new Map(sourceShots.map((shot, index) => [shot.id, { before: shot, row: plan.shots[index], index }]));
  const shots = project.shots.map((shot): Shot => {
    const target = plannedShots.get(shot.id);
    if (!target) return shot;
    const { before, row, index } = target;
    // An adopted visual or concurrent edit is not permission to rewrite the shot's production facts.
    if (hasMedia(shot) || shot.prompt !== before.prompt && shot.prompt !== row.prompt || shot.duration !== before.duration || !!shot.prompt.trim() && shot.prompt !== row.prompt) {
      if (shot.prompt !== row.prompt) conflicts.push({ targetId: shot.id, field: "prompt", reason: "已有画面/采用或分镜内容已变化，保留当前分镜。" });
      return shot;
    }
    let next = shot;
    const set = (patch: Partial<Shot>) => { next = { ...next, ...patch }; };
    if (!shot.prompt.trim() && row.prompt.trim()) {
      const seedMovement = ["缓慢推进", "固定镜头", "横向移动", "缓慢拉远"][index % 4];
      const unchangedSeedMovement = !hasMedia(before) && !before.prompt.trim() && shot.movement === before.movement && (!before.movement.trim() || before.movement === seedMovement);
      set({ prompt: row.prompt, ...(row.title.trim() ? { title: row.title } : {}), ...(unchangedSeedMovement ? { movement: "按描述" } : {}) });
    }
    const resolve = (kind: "characters" | "scenes", refs: string[] | undefined, names: Map<string, string>) => {
      const actual = refs ?? (names.size === 1 ? [...names.keys()] : undefined);
      if (!actual || actual.some((name) => !names.has(name)) || new Set(actual).size !== actual.length) {
        conflicts.push({ targetId: shot.id, field: kind, reason: "方案未明确这一镜的角色/场景引用，没有从描述或轮换位置猜测。" });
        return;
      }
      const ids = actual.map((name) => names.get(name)!);
      if (!sameIds(shot[kind], before[kind])) {
        if (!sameIds(shot[kind], ids)) conflicts.push({ targetId: shot.id, field: kind, reason: "这一镜的引用已被修改，保留当前关联。" });
      } else if (!sameIds(shot[kind], ids)) set({ [kind]: ids });
    };
    resolve("characters", row.characters, characters.names);
    resolve("scenes", row.scenes, scenes.names);
    if (row.filmContinuity) {
      const design = row.filmContinuity;
      const actorId = (id: string) => characters.names.get(id) ?? "";
      const remap = (state: FilmShotContinuity["startState"]) => ({ ...state, actors: state.actors.map(actor => ({ ...actor, actorId: actorId(actor.actorId) })) });
      const bound: FilmShotContinuity = { ...design, sceneId: scenes.names.get(design.sceneId) ?? "", startState: remap(design.startState), endState: remap(design.endState), action: { ...design.action, ...(design.action.actorId ? { actorId: actorId(design.action.actorId) } : {}), ...(design.action.target?.kind === "actor" ? { target: { kind: "actor", id: actorId(design.action.target.id) } } : {}) } };
      if (!bound.sceneId || bound.startState.actors.some(actor => !actor.actorId) || bound.endState.actors.some(actor => !actor.actorId)) conflicts.push({ targetId: shot.id, field: "structure", reason: "连续性引用未能绑定实际人物/场景" });
      else if (JSON.stringify((shot as Shot & { filmContinuity?: unknown }).filmContinuity) !== JSON.stringify((before as Shot & { filmContinuity?: unknown }).filmContinuity) && JSON.stringify((shot as Shot & { filmContinuity?: unknown }).filmContinuity) !== JSON.stringify(bound)) conflicts.push({ targetId: shot.id, field: "structure", reason: "连续性状态已被修改，保留当前设计" });
      else set({ filmContinuity: bound } as Partial<Shot>);
    }
    if (row.line.trim()) {
      const speakerId = row.speaker === "旁白" ? null : characters.names.get(row.speaker);
      if (speakerId === undefined || speakerId !== null && !(next.characters ?? []).includes(speakerId)) {
        conflicts.push({ targetId: shot.id, field: "notes", reason: "说话人没有明确关联到本镜，没有填写台词或伪造旁白。" });
      } else if ((shot.notes ?? "") !== (before.notes ?? "") && shot.notes !== row.line) {
        conflicts.push({ targetId: shot.id, field: "notes", reason: "台词已被修改，保留当前正文。" });
      } else if (!(shot.notes ?? "").trim()) set({ notes: row.line, dialogueSpeakerId: speakerId });
      else if (shot.notes === row.line && shot.dialogueSpeakerId === undefined) set({ dialogueSpeakerId: speakerId });
    }
    return next;
  });
  const changed = shots.some((shot, index) => shot !== project.shots[index]) || characters.cards.some((card, index) => card !== project.characters[index]) || characters.cards.length !== project.characters.length || scenes.cards.some((card, index) => card !== project.scenes[index]) || scenes.cards.length !== project.scenes.length;
  const next = changed ? { ...project, characters: characters.cards, scenes: scenes.cards, shots } : project;
  return { project: next, changed, conflicts, dialogueRefs: filmDialogueRefs(next) };
}

export function filmDialogueRefs(project: Project): FilmDialogueRef[] {
  return project.shots.flatMap((shot) => shot.kind !== "poster" && shot.notes?.trim() && shot.dialogueSpeakerId !== undefined ? [{ shotId: shot.id, text: shot.notes, speakerId: shot.dialogueSpeakerId }] : []);
}
