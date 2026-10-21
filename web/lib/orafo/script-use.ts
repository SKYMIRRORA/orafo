import type { CreativeMode, ScriptTask } from "./script-assistant";

export type InspirationRole = "开场" | "升级" | "回收";

export type InspirationUse = {
  id: string;
  title: string;
  mechanism: string;
  role: InspirationRole;
  evidence: string;
  titleOnly: boolean;
};

export type ScriptCanon = { outline: boolean; characters: boolean; episodes: boolean };

const ROLES: InspirationRole[] = ["开场", "升级", "回收"];
const HEAT = /在读\s*[\d.]*\s*万|完播率|热播指数|播放(?:量|增量)?\s*[\d.]*\s*[万亿]?/g;

function clean(value: unknown): string {
  return typeof value === "string" ? value.replace(HEAT, "").replace(/\s{2,}/g, " ").trim() : "";
}

function snapshotArray(prompt: string): unknown[] {
  const key = prompt.indexOf('"inspirationSnapshot"');
  if (key < 0) return [];
  const bracket = prompt.indexOf("[", key);
  if (bracket < 0) return [];
  let depth = 0;
  let quote = false;
  let escaped = false;
  for (let i = bracket; i < prompt.length; i++) {
    const char = prompt[i];
    if (quote) {
      if (escaped) escaped = false;
      else if (char === "\\") escaped = true;
      else if (char === '"') quote = false;
      continue;
    }
    if (char === '"') quote = true;
    else if (char === "[") depth += 1;
    else if (char === "]") {
      depth -= 1;
      if (depth === 0) {
        try {
          const parsed = JSON.parse(prompt.slice(bracket, i + 1)) as unknown;
          return Array.isArray(parsed) ? parsed.slice(0, 3) : [];
        } catch {
          return [];
        }
      }
    }
  }
  return [];
}

export function readInspirations(prompt: string): InspirationUse[] {
  return snapshotArray(prompt).flatMap((item, index) => {
    if (!item || typeof item !== "object") return [];
    const row = item as Record<string, unknown>;
    const title = clean(row.title);
    const mechanism = clean(row.mechanism);
    if (!title && !mechanism) return [];
    const titleOnly = !mechanism || /未提供剧情|只有剧名|中段不在/.test(mechanism);
    return [{
      id: clean(row.id) || `material-${index + 1}`,
      title: title || "未命名材料",
      mechanism,
      role: ROLES[index] ?? "回收",
      evidence: clean(row.evidenceState).slice(0, 80),
      titleOnly,
    }];
  });
}

function sectionReady(document: string, pattern: RegExp): boolean {
  const lines = document.split(/\r?\n/);
  let fenced = false;
  const headings: { title: string; start: number; end: number; level: number }[] = [];
  lines.forEach((line, index) => {
    if (/^\s*(```|~~~)/.test(line)) fenced = !fenced;
    if (fenced) return;
    const match = /^(#{1,6})\s+(.+?)\s*#*\s*$/.exec(line);
    if (match) headings.push({ title: match[2], level: match[1].length, start: index + 1, end: lines.length });
  });
  for (let i = 0; i < headings.length; i++) {
    const next = headings.slice(i + 1).find(heading => heading.level <= headings[i].level);
    headings[i].end = next ? next.start - 1 : lines.length;
  }
  return headings.some(heading => {
    if (!pattern.test(heading.title)) return false;
    const body = lines.slice(heading.start, heading.end).join("").replace(/待补充|待生成|TODO|TBD/gi, "").replace(/[\s\p{P}\p{S}]/gu, "");
    return Array.from(body).length >= 40;
  });
}

export function scriptCanon(document: string): ScriptCanon {
  return {
    outline: sectionReady(document, /故事大纲|剧情大纲|全剧大纲|总纲|故事梗概|概要设计|故事简述|outline/i),
    characters: sectionReady(document, /人物|角色|persona|character/i),
    episodes: sectionReady(document, /分集(?:剧本|正文|大纲)|分场剧本|episodes?/i),
  };
}

export function generalNeedsScript(instruction: string, document: string): string[] {
  const compact = instruction.replace(/\s+/g, "");
  const fromScript = /根据(?:这|当前|同组|本|已有)?(?:份|个|篇)?剧本|从剧本|按(?:这|当前)?(?:份)?剧本|已有剧本/.test(compact);
  const produce = /画面|镜头|视频|出图|关键帧|制作/.test(compact);
  const asking = /[?？]|如何|怎么|为什么|讨论|分析/.test(instruction);
  if (!fromScript || !produce || asking) return [];
  const canon = scriptCanon(document);
  if (canon.outline && canon.characters) return [];
  const missing = [canon.outline ? "" : "故事大纲", canon.characters ? "" : "人物小传"].filter(Boolean);
  return [`${missing.join("和")}还没有可拍摄的正文。先由剧本编导写完，再按文稿做画面。不要用一句话灵感铺成成片。`];
}

export function materialLines(input: { mode: CreativeMode; task?: ScriptTask; prompt: string; document: string }): string[] {
  const inspirations = readInspirations(input.prompt);
  const canon = scriptCanon(input.document);
  if (input.mode === "screenwriter") {
    const lines = [
      "梗和爆款资料的用法：每条材料只承担一个作用，顺序是开场、升级、回收。待核验、无实时热度、在读和播放数字不能写进剧情，也不能说因此会火。",
      "只有剧名、没有机制的材料，在 issues 写明中段不在材料里，document 不要按题面补情节。",
    ];
    if (input.task === "adaptation") lines.push("故事改编以已有文稿里的人物、因果和结局为准。材料只改一个动作的用法，不改结局，不换题材。");
    if (!inspirations.length) lines.push("这次没有选中的梗或爆款材料。不要自称用了热梗。");
    lines.push(`已有正文：故事大纲${canon.outline ? "有" : "无"}，人物小传${canon.characters ? "有" : "无"}，分集剧本${canon.episodes ? "有" : "无"}。`);
    return lines;
  }
  if (input.mode === "general") {
    if (canon.outline && canon.characters) {
      return ["全能创作根据剧本：画面、声音和镜头必须点名来自故事大纲、人物小传或分集剧本里的哪一段。不得新增文稿没有的人物、结局或关键情节。这一步不生成媒体，不声称已经出图或出片。"];
    }
    return ["全能创作：故事大纲和人物小传还没有可拍摄正文。可以讨论一句灵感，但不要把它铺成分镜、视频或成片方案。"];
  }
  return ["导演执导只调度文稿里已经写出的人物和情节，不新增结局，不把热度数字写进方案。"];
}
