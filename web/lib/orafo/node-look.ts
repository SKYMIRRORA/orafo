export const IMAGE_RATIOS = ["16:9", "9:16", "1:1", "4:3", "3:4", "4:5", "2.35:1"] as const;
export const VIDEO_RATIOS = ["21:9", "16:9", "4:3", "1:1", "3:4", "9:16"] as const;
export const LOOK_RATIOS = ["1:1", "1:2", "2:1", "9:16", "16:9", "3:4", "4:3", "3:2", "2:3", "5:4", "4:5", "21:9", "9:21", "2.35:1"] as const;
export const IMAGE_COUNTS = [1, 2, 4] as const;
export const VIDEO_DURATIONS = [4, 5, 6, 8, 10, 15] as const;

export const LOCKED_QUALITIES = ["低画质", "标准画质", "高画质", "超高画质", "极致画质"] as const;
export const LOCKED_CLARITIES = ["1K", "2K", "4K"] as const;
export const LOCKED_BACKGROUNDS = ["自动", "保留背景", "透明背景"] as const;

export type LookStudio = "image" | "video";

export function ratioEnabled(studio: LookStudio, ratio: string) {
  return (studio === "image" ? IMAGE_RATIOS : VIDEO_RATIOS).some(item => item === ratio);
}

export function countChoices(count: number) {
  return IMAGE_COUNTS.some(item => item === count) ? [...IMAGE_COUNTS] : [count, ...IMAGE_COUNTS];
}

export function durationChoices(seconds: number) {
  return VIDEO_DURATIONS.some(item => item === seconds) ? [...VIDEO_DURATIONS] : [seconds, ...VIDEO_DURATIONS];
}

export function imageChip(ratio: string, count: number) {
  return `${ratio} · 标准画质 · 2K · ${count}张`;
}

export function videoChip(ratio: string, seconds: number) {
  return `${ratio} · 768P · ${seconds}秒`;
}

export const AUDIO_LANGUAGES = ["中文", "英文"] as const;
export const AUDIO_RATES = ["8k", "16k", "24k", "48k"] as const;
export const AUDIO_FORMATS = ["wav", "mp3", "pcm", "ogg_opus"] as const;
export const AUDIO_OUTPUT_KEY = "orafo.node-audio.output";
export type AudioOutput = { language: (typeof AUDIO_LANGUAGES)[number]; rate: (typeof AUDIO_RATES)[number]; format: (typeof AUDIO_FORMATS)[number] };
export const DEFAULT_AUDIO_OUTPUT: AudioOutput = { language: "中文", rate: "24k", format: "wav" };

export function audioChip(value: AudioOutput) {
  return `${value.language} · ${value.rate} · ${value.format}`;
}

export function readAudioOutput(raw: unknown): AudioOutput {
  const value = raw && typeof raw === "object" ? raw as Record<string, unknown> : {};
  return {
    language: AUDIO_LANGUAGES.find(item => item === value.language) ?? DEFAULT_AUDIO_OUTPUT.language,
    rate: AUDIO_RATES.find(item => item === value.rate) ?? DEFAULT_AUDIO_OUTPUT.rate,
    format: AUDIO_FORMATS.find(item => item === value.format) ?? DEFAULT_AUDIO_OUTPUT.format,
  };
}

const AUDIO_NOTE = "音频规格：";
export const AUDIO_SPEECH_MODELS = ["minimax-speech-2.8-hd", "minimax-speech-2.8-turbo", "eleven-v3"] as const;

export function audioSpeechModel(id?: string) {
  return AUDIO_SPEECH_MODELS.some(item => item === id);
}

export function audioSpeechLanguage(language: AudioOutput["language"]): "Chinese" | "English" {
  return language === "英文" ? "English" : "Chinese";
}

export function audioNote(notes?: string): AudioOutput {
  const line = notes?.split("\n").find(row => row.startsWith(AUDIO_NOTE));
  if (!line) return DEFAULT_AUDIO_OUTPUT;
  const [language, rate, format] = line.slice(AUDIO_NOTE.length).split(" · ");
  return readAudioOutput({ language, rate, format });
}

export function writeAudioNote(notes: string | undefined, output: AudioOutput) {
  const line = `${AUDIO_NOTE}${audioChip(output)}`;
  const rest = (notes ?? "").split("\n").map(row => row.trim()).filter(row => row && !row.startsWith(AUDIO_NOTE));
  return [line, ...rest].join("\n");
}

/** @names stay in the description. The spoken line is the rest. */
export function spokenAudioText(text: string) {
  return text.replace(/@[^\s@]+/g, " ").replace(/\s+/g, " ").trim();
}

/** Local 文A tidy for audio descriptions — collapses noise; not a model rewrite. */
export function polishAudioDescription(text: string): { text: string; changed: boolean } {
  const original = text;
  let next = text.replace(/ /g, " ").replace(/[ \t\f\v]+/g, " ").replace(/\n{3,}/g, "\n\n").trim();
  const stripped = next.replace(/^(?:请|帮我|帮忙)?(?:生成|做|写|来)?(?:一段|一句|一个)?(?:音频|配音|语音|旁白|口播)?(?:描述|文案)?[：:,，\s]*/u, "").trim();
  if (stripped) next = stripped;
  next = next.replace(/\s+([，。！？；、,.!?])/g, "$1").replace(/([，。！？；])(?!\s|$)/g, "$1 ").replace(/ +/g, " ").trim();
  if (!next) return { text: original, changed: false };
  return { text: next, changed: next !== original };
}

export type RecipeSource = "picture" | "links";
export type PromptRecipe = { group: string; id: string; label: string; text: string; ratio?: (typeof IMAGE_RATIOS)[number]; count?: (typeof IMAGE_COUNTS)[number]; source?: RecipeSource };

const sheet = "只生成一张图，不要拆成多张文件，也不要在画面里写说明文字。";

export const PROMPT_RECIPES: PromptRecipe[] = [
  { group: "分镜叙事", id: "schedule", label: "调度故事板", text: "按故事板调度这一镜：写清景别、机位高度、人物站位、视线方向，以及这一格和前后格如何衔接。" },
  { group: "分镜叙事", id: "board", label: "故事板", ratio: "16:9", count: 1, text: `${sheet}画成故事板的一格，主体占画面中部，动作方向清楚，背景只留能认出场地的信息。` },
  { group: "分镜叙事", id: "grid25", label: "25宫格连贯分镜", ratio: "1:1", count: 1, source: "links", text: `${sheet}一张图内分成 5 行 5 列。阅读顺序从左到右、从上到下。25 格是同一场面连续的一小步，人物身份、服装和场地不变，格与格之间用细线分开。` },
  { group: "分镜叙事", id: "grid4", label: "剧情推演四宫格", ratio: "1:1", count: 1, source: "links", text: `${sheet}一张图内分成 2 行 2 列。左上是起因，右上是发展，左下是转折，右下是这一段的落点。四格人物和场地一致。` },
  { group: "分镜叙事", id: "after3", label: "画面推演 - 3秒后", count: 1, source: "picture", text: "以已经采用的画面为上一刻。画出大约 3 秒之后：身份、服装和场地不变，只推进动作、姿态和视线。" },
  { group: "分镜叙事", id: "before5", label: "画面推演 - 5秒前", count: 1, source: "picture", text: "以已经采用的画面为下一刻。画出大约 5 秒之前：身份、服装和场地不变，动作停在到达这一刻之前。" },
  { group: "质感调节", id: "portrait", label: "人像质感调节", ratio: "3:4", count: 1, source: "picture", text: "按已经采用的画面整理人像。皮肤和五官清楚，光线柔和，不改身份、年龄和服装。" },
  { group: "质感调节", id: "grade", label: "电影级光影校正", source: "picture", text: "按已经采用的画面做光影校正。明暗层次分开，高光不过曝，主体和背景的色彩关系稳定，不改构图和身份。" },
  { group: "空间与机位", id: "pano", label: "720全景", ratio: "2.35:1", count: 1, text: `${sheet}画成一条左右连续的宽幅全景，地平线水平，主要物体在左右边缘能够接上。这是一张宽图，不是可拖动的全景文件。` },
  { group: "空间与机位", id: "nine", label: "多机位九宫格", ratio: "1:1", count: 1, source: "links", text: `${sheet}一张图内分成 3 行 3 列。九格是同一瞬间的九个机位：远景、中景、近景、俯拍、仰拍、左侧、右侧、过肩、背面。人物和场地一致。` },
  { group: "设定图", id: "face3", label: "角色脸部三视图", ratio: "16:9", count: 1, source: "links", text: `${sheet}同一张脸并排三个头像：正面、四分之三侧、正侧。浅灰底，五官位置对齐，不要文字。` },
  { group: "设定图", id: "char", label: "角色设定图", ratio: "3:4", count: 1, source: "links", text: `${sheet}角色设定图，全身正面站立，服装层次和识别点清楚，浅灰底，不要文字标注。` },
  { group: "设定图", id: "turn", label: "角色三视图", ratio: "16:9", count: 1, source: "links", text: `${sheet}同一角色并排全身三视图：正面、侧面、背面。同一套服装，身高对齐，浅灰底，不要文字。` },
  { group: "设定图", id: "scene", label: "场景设定图", ratio: "16:9", count: 1, source: "links", text: `${sheet}场景设定图，同一空间的完整全景，地面、墙面和主要陈设的位置清楚，不要人物。` },
  { group: "设定图", id: "product", label: "产品设定图", ratio: "1:1", count: 1, source: "links", text: `${sheet}产品设定图，主体居中，正面轮廓清楚，背景干净，不要额外文字和人手。` },
];

export function recipeGroups() {
  const groups: { name: string; items: PromptRecipe[] }[] = [];
  for (const recipe of PROMPT_RECIPES) {
    const group = groups.find(item => item.name === recipe.group);
    if (group) group.items.push(recipe);
    else groups.push({ name: recipe.group, items: [recipe] });
  }
  return groups;
}

export function applyRecipe(text: string, recipe: string, limit: number) {
  if (text.split("\n").some(row => row.trim() === recipe)) return { text: Array.from(text).slice(0, limit).join(""), added: false };
  const next = text.trim() ? `${recipe}\n${text.trim()}` : recipe;
  if (Array.from(next).length > limit) return { text, added: false };
  return { text: next, added: true };
}

const RECIPE_MARK = "画面方案：";

export function readRecipe(text: string) {
  const label = text.split("\n").map(row => row.trim()).find(row => row.startsWith(RECIPE_MARK))?.slice(RECIPE_MARK.length).trim();
  return PROMPT_RECIPES.find(item => item.label === label) ?? null;
}

export function stripRecipe(text: string) {
  const known = new Set(PROMPT_RECIPES.map(item => item.text));
  return text.split("\n").filter(row => {
    const trimmed = row.trim();
    return trimmed !== "" ? !trimmed.startsWith(RECIPE_MARK) && !known.has(trimmed) : true;
  }).join("\n").replace(/\n{3,}/g, "\n\n").trim();
}

export function writeRecipe(text: string, recipe: PromptRecipe, limit: number) {
  const body = stripRecipe(text);
  const line = `${RECIPE_MARK}${recipe.label}`;
  const current = readRecipe(text);
  if (current?.id === recipe.id && body === stripRecipe(text)) {
    const kept = text.split("\n").map(row => row.trim()).includes(line);
    if (kept) return { text: body ? `${line}\n${body}` : line, added: false };
  }
  const next = body ? `${line}\n${body}` : line;
  if (Array.from(next).length > limit) return { text, added: false };
  return { text: next, added: true };
}

export function recipeReferenceIds(input: { prompt: string; ownAssetId?: string; linkedAssetIds?: string[]; base?: string[] }) {
  const recipe = readRecipe(input.prompt);
  const picture = recipe?.source === "picture" && input.ownAssetId ? [input.ownAssetId] : [];
  const linked = recipe?.source === "picture" || recipe?.source === "links" ? input.linkedAssetIds ?? [] : [];
  return [...picture, ...linked, ...(input.base ?? [])].filter((id, index, all) => !!id && all.indexOf(id) === index);
}

export function compileRecipeGoal(input: { style: string; prompt: string; prefix?: string; links?: string[] }) {
  const recipe = readRecipe(input.prompt);
  const author = (recipe ? stripRecipe(input.prompt) : input.prompt).trim();
  if (!recipe) return author ? `${input.style}风格。${input.prefix ?? ""}${author}` : "";
  const links = recipe.source === "links" || recipe.source === "picture" ? (input.links ?? []).filter(Boolean) : [];
  const parts = [`${input.style}风格。`, input.prefix ?? "", recipe.text, links.length ? `保持已连接的设定：${links.join("、")}。` : "", author ? `画面内容：${author}` : ""];
  return parts.join("");
}

export const CAMERA_BODIES = ["Panavision DXL2", "ARRI Alexa 35", "RED V-Raptor", "Sony Venice 2"] as const;
export const CAMERA_LENSES = ["Arri Signature Prime", "Cooke S7/i", "Zeiss Supreme Prime", "Panavision Primo"] as const;
export const CAMERA_FOCALS = [24, 35, 50, 85] as const;
export const CAMERA_APERTURES = ["f/1.4", "f/2", "f/2.8", "f/4", "f/8"] as const;

export type CameraPick = { body: string; lens: string; focal: number; aperture: string };

export const DEFAULT_CAMERA: CameraPick = { body: CAMERA_BODIES[0], lens: CAMERA_LENSES[0], focal: 35, aperture: "f/4" };

export function cameraBody(pick: CameraPick) {
  return `${pick.body}，${pick.lens}，${pick.focal}mm，${pick.aperture}。`;
}

const CAMERA_LINE = /^(.+)，(.+)，(\d+)mm，(f\/[\d.]+)。$/;

export function readCamera(text: string): CameraPick | null {
  const body = readMarked(text, "摄影机");
  const match = CAMERA_LINE.exec(body);
  if (!match) return null;
  const focal = Number(match[3]);
  if (!CAMERA_BODIES.some(item => item === match[1]) || !CAMERA_LENSES.some(item => item === match[2]) || !CAMERA_FOCALS.some(item => item === focal) || !CAMERA_APERTURES.some(item => item === match[4])) return null;
  return { body: match[1], lens: match[2], focal, aperture: match[4] };
}

export function writeCamera(text: string, pick: CameraPick | null, limit: number) {
  return replaceMarkedLine(text, "摄影机", pick ? cameraBody(pick) : null, limit);
}

export const VIDEO_MODES = [
  { id: "default", label: "默认模式", detail: "按这一镜自己的描述来" },
  { id: "explain", label: "讲解视频", detail: "画面跟着要讲的内容走，不另加口播人" },
  { id: "ads", label: "批量广告", detail: "同一主体，每条只换一个开口" },
  { id: "talk", label: "口播视频", detail: "人对着镜头说，场景保持稳定" },
  { id: "mix", label: "素材混剪", detail: "用已有画面重组，不另造新的主体" },
] as const;

export function readVideoMode(text: string) {
  const body = readMarked(text, "成片方式");
  return VIDEO_MODES.find(mode => mode.id !== "default" && body.startsWith(`${mode.label}。`))?.id ?? "default";
}

export function writeVideoMode(text: string, id: string, limit: number) {
  const mode = VIDEO_MODES.find(item => item.id === id) ?? VIDEO_MODES[0];
  return replaceMarkedLine(text, "成片方式", mode.id === "default" ? null : `${mode.label}。${mode.detail}`, limit);
}

export function readMarked(text: string, key: string) {
  const prefix = `${key}：`;
  return text.split("\n").find(row => row.startsWith(prefix))?.slice(prefix.length) ?? "";
}

export function replaceMarkedLine(text: string, key: string, body: string | null, limit: number) {
  const prefix = `${key}：`;
  const kept = text.split("\n").filter(row => !row.startsWith(prefix)).join("\n").replace(/\n{3,}/g, "\n\n").trim();
  const next = body ? (kept ? `${prefix}${body}\n${kept}` : `${prefix}${body}`) : kept;
  if (Array.from(next).length > limit) return text;
  return next;
}

export type MovementItem = { id: string; label: string; glyph: string };

export const STYLE_NOTES: Record<string, { note: string; ink: string }> = {
  "电影写实": { note: "自然光，场景像实拍", ink: "#8e98a4" },
  "手绘动画": { note: "笔触和色块，轮廓清楚", ink: "#c4a574" },
  "3D 动画": { note: "体积和材质，像定好的模型", ink: "#7f93b8" },
  "超现实": { note: "比例和空间可以偏离日常", ink: "#9a7eb0" },
  "商业广告": { note: "主体干净，背景让出品", ink: "#d0d0d0" },
  "吉卜力": { note: "柔和天空和日常场景", ink: "#8fb39a" },
  "水墨国风": { note: "留白、墨色和纸面", ink: "#b7b7b7" },
  "赛璐璐": { note: "平涂色块，阴影分区", ink: "#d28b7c" },
  "粘土定格": { note: "手工质感，轻微停格", ink: "#c49a6c" },
  "像素游戏": { note: "低分辨率色块，边缘硬", ink: "#6f8f6a" },
};

export const MOVEMENTS: MovementItem[] = [
  { id: "describe", label: "按描述", glyph: "text" },
  { id: "lock", label: "固定镜头", glyph: "still" },
  { id: "follow", label: "跟随拍摄", glyph: "follow" },
  { id: "orbit-up", label: "盘旋抬升", glyph: "orbit" },
  { id: "orbit-down", label: "盘旋下降", glyph: "orbit" },
  { id: "tilt-up", label: "镜头上摇", glyph: "tilt-up" },
  { id: "tilt-down", label: "镜头下摇", glyph: "tilt-down" },
  { id: "pan-left", label: "镜头左摇", glyph: "pan-left" },
  { id: "pan-right", label: "镜头右摇", glyph: "pan-right" },
  { id: "crane-up", label: "镜头上升", glyph: "crane-up" },
  { id: "crane-down", label: "镜头下降", glyph: "crane-down" },
  { id: "truck-left", label: "镜头左移", glyph: "truck-left" },
  { id: "truck-right", label: "镜头右移", glyph: "truck-right" },
  { id: "dolly-in", label: "镜头前推", glyph: "dolly-in" },
  { id: "dolly-out", label: "镜头后移", glyph: "dolly-out" },
  { id: "zoom-in", label: "变焦推进", glyph: "zoom-in" },
  { id: "zoom-out", label: "变焦拉远", glyph: "zoom-out" },
  { id: "push", label: "缓慢推进", glyph: "dolly-in" },
  { id: "pull", label: "缓慢拉远", glyph: "dolly-out" },
  { id: "lateral", label: "横向移动", glyph: "truck-right" },
  { id: "orbit", label: "环绕镜头", glyph: "orbit" },
  { id: "descend", label: "俯拍下降", glyph: "crane-down" },
];

export function readList(raw: string | null, allow?: ReadonlySet<string>, limit = 24) {
  if (!raw) return [];
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    const names: string[] = [];
    for (const item of parsed) {
      if (typeof item !== "string") continue;
      const name = item.trim();
      if (!name || Array.from(name).length > 16 || names.includes(name)) continue;
      if (allow && !allow.has(name)) continue;
      names.push(name);
      if (names.length >= limit) break;
    }
    return names;
  } catch {
    return [];
  }
}

export function toggleName(list: string[], name: string) {
  return list.includes(name) ? list.filter(item => item !== name) : [...list, name].slice(0, 24);
}

export function rememberName(list: string[], name: string, limit = 8) {
  return [name, ...list.filter(item => item !== name)].slice(0, limit);
}

export function addName(list: string[], name: string) {
  const next = name.trim();
  if (!next) return { ok: false as const, reason: "先写一个运镜名称" };
  if (Array.from(next).length > 16) return { ok: false as const, reason: "名称最多 16 个字" };
  if (list.includes(next) || MOVEMENTS.some(item => item.label === next)) return { ok: false as const, reason: "这个名称已经有了" };
  if (list.length >= 24) return { ok: false as const, reason: "最多保存 24 个自己的运镜" };
  return { ok: true as const, names: [...list, next] };
}
