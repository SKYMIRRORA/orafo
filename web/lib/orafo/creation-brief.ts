import { visualStyles, type Mode, type PosterCount } from "@/lib/studio";
import type { CreativeMode, ScriptTask } from "./script-assistant";

export type CreationChoice = { mode: CreativeMode; task?: ScriptTask };

export type CreationStart = {
  title: string;
  prompt: string;
  kind: Mode;
  style: string;
  ratio: string;
  count?: PosterCount;
  duration?: 30 | 60 | 90 | 600;
  mode: CreativeMode;
  task?: ScriptTask;
  scriptInstruction?: string;
  paintFirst: boolean;
  explicit: boolean;
  hold: boolean;
  summary: string;
  notice: string;
  cover?: string;
};

const STORY_RATIOS = new Set(["16:9", "9:16", "1:1", "2.35:1"]);
const POSTER_RATIOS = new Set([...STORY_RATIOS, "3:4", "4:5", "4:3"]);
const STARTED = "orafo:creation-started";

const STYLE_ALIASES: [RegExp, string][] = [
  [/水墨/, "水墨国风"],
  [/吉卜力/, "吉卜力"],
  [/像素/, "像素游戏"],
  [/粘土|定格/, "粘土定格"],
  [/赛璐璐/, "赛璐璐"],
  [/手绘/, "手绘动画"],
  [/3D|三维/, "3D 动画"],
  [/超现实/, "超现实"],
];

function storage(): Storage | null {
  try {
    return typeof sessionStorage === "undefined" ? null : sessionStorage;
  } catch {
    return null;
  }
}

function startedMap(): Record<string, true> {
  const raw = storage()?.getItem(STARTED);
  if (!raw) return {};
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    return parsed as Record<string, true>;
  } catch {
    return {};
  }
}

/** When beginCreation receives a hold brief, surface this notice instead of silently dropping it. */
export function holdCreationNotice(brief: Pick<CreationStart, "hold" | "notice">): string | null {
  if (!brief.hold) return null;
  const notice = brief.notice.trim();
  return notice || "请先说清楚要做的短剧、广告、图片、视频或电影，再开始创作。";
}

export function creationStarted(projectId: string, kind: "script" | "paint"): boolean {
  return startedMap()[`${projectId}:${kind}`] === true;
}

export function markCreationStarted(projectId: string, kind: "script" | "paint") {
  const store = storage();
  if (!store) return;
  const next = startedMap();
  next[`${projectId}:${kind}`] = true;
  try { store.setItem(STARTED, JSON.stringify(next)); } catch { /* 私密浏览仍靠当次页面记住 */ }
}

export function creationLabel(mode: CreativeMode, task?: ScriptTask) {
  if (mode === "director") return "导演执导";
  if (mode === "screenwriter" && task === "adaptation") return "故事改编";
  if (mode === "screenwriter" && task === "original") return "原创剧本";
  if (mode === "screenwriter") return "剧本编导";
  return "全能创作";
}

export function asksForCurrentPicture(text: string) {
  return /^(?:出图|生成(?:这张|当前)?(?:画面|图片)|就按这个生成)$/.test(text.trim());
}

export function asksForScriptPreparation(text: string) {
  const value = text.trim();
  if (!value || /[?？]/.test(value)) return false;
  const compact = value.replace(/\s+/g, "");
  const fromScript = /已有剧本|从剧本|这一章|当前章节|当前剧本|根据(?:这|当前|同组|本)?(?:份|个|篇)?剧本/.test(compact);
  const produce = /制作准备|关键帧|视觉稿|人物图|角色图|场景图|设定图|人物设计|角色设计/.test(compact);
  const writing = /写|改写|小传|大纲|正文/.test(compact) && !/制作准备|关键帧|视觉稿|人物图|角色图|场景图|设定图/.test(compact);
  return fromScript && produce && !writing;
}

function spokenCount(text: string): PosterCount | undefined {
  if (/九张|9\s*张|九宫格/.test(text)) return 9;
  if (/六张|6\s*张/.test(text)) return 6;
  if (/四张|4\s*张/.test(text)) return 4;
  if (/一张|1\s*张|单张/.test(text)) return 1;
  return undefined;
}

function spokenDuration(text: string): 30 | 60 | 90 | 600 | undefined {
  if (/(?<!\d)600\s*秒|六百秒|(?<!\d)10\s*分钟|(?<![一二三四五六七八九十百千万])十分钟/.test(text)) return 600;
  if (/90\s*秒|一分半|九十秒/.test(text)) return 90;
  if (/60\s*秒|一分钟|六十秒/.test(text)) return 60;
  if (/30\s*秒|半分钟|三十秒/.test(text)) return 30;
  return undefined;
}

function spokenRatio(text: string): string | undefined {
  if (/竖屏|9\s*[:：]\s*16|手机画面/.test(text)) return "9:16";
  if (/2\.35|宽银幕/.test(text)) return "2.35:1";
  if (/4\s*[:：]\s*5/.test(text)) return "4:5";
  if (/4\s*[:：]\s*3/.test(text)) return "4:3";
  if (/3\s*[:：]\s*4/.test(text)) return "3:4";
  if (/方图|1\s*[:：]\s*1|正方形/.test(text)) return "1:1";
  if (/横屏|16\s*[:：]\s*9/.test(text)) return "16:9";
  return undefined;
}

function spokenStyle(text: string, current: string) {
  const named = visualStyles.find(style => text.includes(style));
  if (named) return named;
  return STYLE_ALIASES.find(([pattern]) => pattern.test(text))?.[1] ?? current;
}

function titleFrom(text: string, fallback: string) {
  const cleaned = text.replace(/^(?:请|帮我|给我|麻烦你?)?(?:做|生成|创作|写|来)(?:一)?(?:条|个|部|张|份)?/, "").replace(/^[，,\s]+/, "").trim();
  const cut = cleaned.split(/[，。！？\n]/)[0]?.trim() ?? "";
  const title = Array.from(cut || fallback).slice(0, 18).join("");
  return title || fallback;
}

function scriptInstruction(task: ScriptTask) {
  return task === "adaptation"
    ? "请把当前文稿改写成可拍摄剧本，保留人物、因果和结局。这一步只写故事大纲、人物设定和背景设计。"
    : "请写一部原创剧本。这一步只写故事大纲、人物设定和背景设计。";
}

function isHold(text: string) {
  if (/^(?:你好|在吗|谢谢|嗨|hi|hello)[!！。.\s]*$/i.test(text)) return true;
  if (!/[?？]/.test(text) || /(?:帮我|请|给我)/.test(text)) return false;
  return /(?:如何|怎么|怎样|能否|能不能|是不是|什么是|哪些)/.test(text);
}

function safeRatio(kind: Mode, preferred: string, spoken?: string) {
  const allowed = kind === "image" ? POSTER_RATIOS : STORY_RATIOS;
  if (spoken && allowed.has(spoken)) return spoken;
  if (allowed.has(preferred)) return preferred;
  return kind === "image" ? "1:1" : "16:9";
}

export function resolveCreation(input: {
  text: string;
  choice: CreationChoice;
  style: string;
  ratio: string;
  count?: PosterCount;
  duration?: 30 | 60 | 90 | 600;
  explicitKind?: Mode;
}): CreationStart | null {
  const text = input.text.trim();
  if (!text) return null;
  const base = {
    title: "未命名作品",
    prompt: text.slice(0, 4000),
    kind: "image" as Mode,
    style: input.style,
    ratio: input.ratio,
    mode: input.choice.mode,
    paintFirst: false,
    explicit: false,
    hold: false,
    summary: "",
    notice: "",
  };
  if (isHold(text)) {
    return { ...base, hold: true, notice: "先说你想做的短剧、广告、图片、视频或电影。也可以直接讲一句故事。" };
  }

  const count = spokenCount(text) ?? input.count ?? 1;
  const durationSpoken = spokenDuration(text);
  const adaptWords = /改编|改成剧本|根据这个故事|故事改编/.test(text);
  const originalWords = /原创剧本|写(?:一)?(?:部|个)剧本|写成剧本/.test(text);
  const filmWords = /电影|院线|长片/.test(text);
  const shortWords = /短剧|短片|微电影|漫剧|动画故事/.test(text);
  const adWords = /广告|宣传/.test(text);
  const videoWords = /视频|动起来|广告片|宣传片/.test(text);
  const imageWords = /图片|插画|海报|画一|配图|封面|照片|一张图/.test(text);
  const fifteen = /15\s*秒|十五秒/.test(text);

  let work: "image" | "video" | "short" | "film" | "original" | "adaptation" | "direct" = "image";
  let explicit = false;
  if (adaptWords || (input.choice.task === "adaptation" && !originalWords)) {
    work = "adaptation";
    explicit = adaptWords || input.choice.task === "adaptation";
  } else if (originalWords || input.choice.task === "original") {
    work = "original";
    explicit = true;
  } else if (filmWords) {
    work = "film";
    explicit = true;
  } else if (shortWords) {
    work = "short";
    explicit = true;
  } else if (adWords) {
    work = videoWords || fifteen ? "video" : "image";
    explicit = true;
  } else if (videoWords || (fifteen && !shortWords && !filmWords)) {
    work = durationSpoken === 600 ? "short" : "video";
    explicit = true;
  } else if (imageWords) {
    work = "image";
    explicit = true;
  } else if (input.choice.mode === "director") {
    work = "direct";
  } else if (input.choice.mode === "screenwriter") {
    work = "original";
    explicit = true;
  } else if (/然后|突然|最后|故事|主角|一个人|他们|她|他/.test(text)) {
    work = "short";
  }

  // R-1029-05 A-01：文字没有命中任何作品关键词（落到默认图片）时，首页
  // 显式选择的类型优先于猜测，不再静默落回图片工程；关键词与故事启发仍
  // 优先于按钮选择。
  if (input.explicitKind && !explicit && work === "image") {
    if (input.explicitKind === "video") work = "video";
  }

  const style = spokenStyle(text, input.style);
  const adStyle = (work === "image" || work === "video") && adWords && style === "电影写实" ? "商业广告" : style;
  const storyDuration = durationSpoken ?? (work === "film" ? 90 : input.duration ?? 30);
  const ratioSpoken = spokenRatio(text);

  if (work === "original" || work === "adaptation") {
    const task: ScriptTask = work === "adaptation" ? "adaptation" : "original";
    const summary = task === "adaptation" ? "故事改编" : "原创剧本";
    return {
      ...base,
      title: titleFrom(text, task === "adaptation" ? "未命名改编" : "未命名剧本"),
      kind: "agent",
      style: adStyle,
      ratio: safeRatio("agent", input.ratio, ratioSpoken),
      duration: storyDuration,
      mode: "screenwriter",
      task,
      scriptInstruction: scriptInstruction(task),
      explicit,
      summary,
      notice: task === "adaptation"
        ? "已开始故事改编。人物、场景与分镜会写入工程，可在制作短剧中继续首帧、视频和配音，再到时间线导出。"
        : "已开始原创剧本。大纲与分镜会写入工程，可在制作短剧中审阅素材，再到时间线剪辑和导出。",
    };
  }

  if (work === "video") {
    return {
      ...base,
      title: titleFrom(text, adWords ? "未命名广告视频" : "未命名视频"),
      kind: "video",
      style: adStyle,
      ratio: safeRatio("video", input.ratio, ratioSpoken),
      duration: 30,
      mode: input.choice.mode === "director" ? "director" : "general",
      explicit,
      summary: "4 个 4 秒镜头",
      notice: "已开始 4 个 4 秒镜头。在制作短剧中生成并采用首帧、视频和声音，然后到时间线剪辑和导出。",
    };
  }

  if (work === "short" || work === "film" || work === "direct") {
    const duration = storyDuration;
    const summary = duration === 600 ? "10分钟作品，分10段规划、60镜制作" : work === "film" && duration === 90 ? "90 秒电影短片" : `${duration} 秒短剧`;
    return {
      ...base,
      title: titleFrom(text, work === "film" ? "未命名电影短片" : "未命名短剧"),
      kind: "agent",
      style: adStyle,
      ratio: safeRatio("agent", input.ratio, ratioSpoken),
      duration,
      mode: work === "direct" || input.choice.mode === "director" ? "director" : "general",
      explicit,
      summary,
      notice: duration === 600 ? "已开始10分钟作品。统一角色与场景设定，分10段保存分镜；制作时每批最多4项，可逐镜恢复和重做。" : work === "film" && duration === 90
        ? "已开始 90 秒电影短片分镜。在制作短剧中继续人物场景、首帧、视频和配音，再到时间线导出。"
        : `已开始 ${duration} 秒短剧分镜。在制作短剧中审阅并采用素材，再到时间线剪辑和导出。`,
    };
  }

  const pages = spokenCount(text) ?? count;
  return {
    ...base,
    title: titleFrom(text, adWords ? "未命名广告" : "未命名画面"),
    kind: "image",
    style: adStyle,
    ratio: safeRatio("image", input.ratio, ratioSpoken),
    count: pages,
    mode: "general",
    paintFirst: pages === 1,
    explicit,
    summary: pages === 1 ? "一张画面" : `${pages} 张图文`,
    notice: pages === 1 ? "已开始一张画面。" : `已开始 ${pages} 张图文方案。方案写好后可以逐张出图。`,
  };
}
