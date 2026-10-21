import type { Skill } from "@/lib/studio";
import { readScriptDocument } from "./script-document";

export type ScriptSkillPick = {
  id: string;
  name: string;
  reason: string;
};

export type ScriptSkillRecommendation = {
  type: string | null;
  picks: ScriptSkillPick[];
};

const STOP = new Set(["时候", "已经", "不要", "可以", "一个", "使用", "我们", "他们", "以及", "或者", "还是", "进行", "通过", "这个", "那个", "以后", "之前", "之后", "用来", "作为", "自己", "什么", "怎么", "没有", "不是", "就是", "还要", "需要", "希望", "直接", "当前", "一份", "一条", "一部", "时用", "后用", "再用", "先把", "再写"]);

function normalize(value: string) {
  return value.normalize("NFKC").toLowerCase().replace(/\s+/g, "");
}

function cuesFor(skill: Skill) {
  const cues = new Set<string>();
  const add = (value: string, windowed: boolean) => {
    const parts = value.split(/[，。、；：,.\s（）()「」《》/或]+/);
    for (const part of parts) {
      const text = normalize(part).replace(/(的时候用|时候用|时用)$/, "");
      if (text.length >= 2 && text.length <= 12 && !STOP.has(text)) cues.add(text);
      if (!windowed || text.length < 2) continue;
      const longest = Math.min(4, text.length);
      for (let size = 2; size <= longest; size += 1) {
        for (let index = 0; index + size <= text.length; index += 1) {
          const slice = text.slice(index, index + size);
          if (!STOP.has(slice)) cues.add(slice);
        }
      }
    }
  };
  add(skill.name, true);
  add([skill.summary, skill.scene, ...skill.needs].join("\n"), false);
  for (const fit of skill.fits ?? []) add(fit, false);
  return cues;
}

function hits(source: string, cue: string) {
  if (/^[a-z0-9]+$/.test(cue)) return new RegExp(`(?:^|[^a-z0-9])${cue}(?:[^a-z0-9]|$)`).test(source);
  return source.includes(cue);
}

export function recommendScriptSkills(sourceText: string, catalog: readonly Skill[], limit = 3): ScriptSkillRecommendation {
  const cap = Math.max(0, Math.min(3, limit));
  const ranked = rankScriptSkills(sourceText, catalog);
  const best = ranked[0];
  if (!best || cap === 0) return { type: null, picks: [] };
  const picks = ranked.filter(item => item.score >= best.score * 0.45).slice(0, cap).map(item => ({
    id: item.skill.id,
    name: item.skill.name,
    reason: item.skill.scene,
  }));
  return { type: picks.length ? best.label : null, picks };
}

const demandMarker = "创作需求：";

export function scriptMatchText(input: { title?: string; document?: string; instruction?: string }, catalog: readonly Skill[]) {
  const idea = extractIdea(input.instruction ?? "", catalog);
  const title = input.title?.trim() ?? "";
  if (idea && !idea.startsWith("请按「")) return [title, idea].filter(Boolean).join("\n");
  return [title, (input.document ?? "").trim().slice(0, 800)].filter(Boolean).join("\n");
}

const manuscriptSections = [
  { id: "outline", label: "故事大纲", pattern: /大纲|方向|题材|立项/ },
  { id: "characters", label: "人物小传", pattern: /人物|角色|人脸|人设/ },
  { id: "world", label: "背景设定", pattern: /背景|世界观/ },
  { id: "scenes", label: "场景设计", pattern: /场景|场地/ },
  { id: "props", label: "道具设计", pattern: /道具/ },
  { id: "episodes", label: "分集剧本", pattern: /分集|分镜|单集|对白|逐场/ },
] as const;

export type ScriptSkillStep = {
  id: string;
  name: string;
  scene: string;
  gap: string;
  instruction: string;
};

export type ScriptSkillPlan = {
  type: string | null;
  filled: string[];
  missing: string[];
  note: string;
  picks: ScriptSkillStep[];
};

function skillText(skill: Skill) {
  return [skill.summary, skill.scene, ...skill.pipeline, ...skill.steps.flatMap(step => [step.title, step.text])].join("\n");
}

function skillSections(skill: Skill) {
  const text = skillText(skill);
  return manuscriptSections.filter(section => section.pattern.test(text));
}

export function planScriptSkills(input: { title?: string; document?: string; instruction?: string; characters?: number; scenes?: number }, catalog: readonly Skill[], limit = 3): ScriptSkillPlan {
  const empty = { type: null, filled: [] as string[], missing: manuscriptSections.map(section => section.label), note: "", picks: [] as ScriptSkillStep[] };
  const source = scriptMatchText(input, catalog);
  const ranked = rankScriptSkills(source, catalog);
  const best = ranked[0];
  const cap = Math.max(0, Math.min(3, limit));
  const view = readScriptDocument(input.document ?? "");
  const filledIds = new Set(view.sections.map(section => section.id));
  const filled = manuscriptSections.filter(section => filledIds.has(section.id)).map(section => section.label);
  const missing = manuscriptSections.filter(section => !filledIds.has(section.id)).map(section => section.label);
  const prose = !view.sections.length && !view.empty;
  const notes = [
    filled.length ? `已经写了${filled.join("、")}` : prose ? "有一段还没分成栏目的正文" : "还没有成栏的文稿",
    missing.length ? `还没有${missing.join("、")}` : "大纲、人物、场景和分集都已有正文",
  ];
  if ((input.characters ?? 0) > 0 && !filledIds.has("characters")) notes.push(`画布上有 ${input.characters} 张角色卡`);
  if ((input.scenes ?? 0) > 0 && !filledIds.has("scenes")) notes.push(`画布上有 ${input.scenes} 张场景卡`);
  const note = notes.join("。") + "。";
  if (!best || cap === 0) return { ...empty, filled, missing, note };
  const qualified = ranked.filter(item => item.score >= 3 && item.score >= best.score * 0.45);
  const idea = extractIdea(input.instruction ?? "", catalog);
  const picks = qualified.map(item => {
    const sections = skillSections(item.skill);
    const open = sections.filter(section => !filledIds.has(section.id));
    const started = /已经有|已有/.test(item.skill.scene) && (filledIds.size > 0 || prose);
    const fresh = /还不知道|方向没选定/.test(item.skill.scene) && filledIds.size === 0 && !prose;
    const gapScore = open.length + (started ? 3 : 0) + (fresh ? 2 : 0);
    const focus = open[0]?.label;
    const gap = focus ? `这一步先写${focus}。` : "这几栏已经有了，这一步只做检查，不重写。";
    const instruction = [
      `请按「${item.skill.name}」只做这一步。`,
      `使用场景：${item.skill.scene}`,
      note,
      focus ? `这一步只补${focus}。已经写下的栏目保持不动。` : "按使用场景检查现有文稿，不要另起一个题材。",
      idea ? `作者的话：${idea}` : "",
    ].filter(Boolean).join("\n");
    return { skill: item.skill, score: item.score + gapScore * 0.35, step: { id: item.skill.id, name: item.skill.name, scene: item.skill.scene, gap, instruction } };
  }).sort((left, right) => right.score - left.score || left.skill.id.localeCompare(right.skill.id)).slice(0, cap).map(item => item.step);
  return { type: best.label, filled, missing, note, picks };
}

function extractIdea(instruction: string, catalog: readonly Skill[]) {
  const text = instruction.trim();
  for (const skill of catalog) {
    const prompt = skill.prompt.trim();
    if (!prompt || (text !== prompt && !text.startsWith(`${prompt}\n`))) continue;
    const at = text.lastIndexOf(demandMarker);
    return at >= 0 ? text.slice(at + demandMarker.length).trim() : "";
  }
  if (text.startsWith("请按「") && text.includes("作者的话：")) return text.slice(text.lastIndexOf("作者的话：") + "作者的话：".length).trim();
  return text;
}

function rankScriptSkills(sourceText: string, catalog: readonly Skill[]) {
  const source = normalize(sourceText);
  if (!source || !catalog.length) return [] as { skill: Skill; score: number; label: string | null }[];
  const cueSets = catalog.map(skill => cuesFor(skill));
  const df = new Map<string, number>();
  for (const cues of cueSets) for (const cue of cues) df.set(cue, (df.get(cue) ?? 0) + 1);
  return catalog.map((skill, index) => {
    const matched = [...cueSets[index]].filter(cue => hits(source, cue) && ![...cueSets[index]].some(longer => longer.length > cue.length && hits(source, longer) && longer.includes(cue)));
    const score = matched.reduce((sum, cue) => sum + (cue.length * cue.length) / (df.get(cue) ?? 1), 0);
    const label = matched.filter(cue => cue.length >= 2).sort((left, right) => right.length - left.length || (df.get(left) ?? 1) - (df.get(right) ?? 1))[0] ?? null;
    return { skill, score, label };
  }).filter(item => item.score >= 3).sort((left, right) => right.score - left.score || left.skill.id.localeCompare(right.skill.id));
}
