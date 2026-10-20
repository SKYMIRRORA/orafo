import type { Project } from "@/lib/studio";

export type SourceBeat = { id: string; start: number; end: number; quote: string };
export type SourceSection = { title: string; headingPath: string[]; start: number; end: number; quote: string; beats: SourceBeat[] };
export type ScriptSourcePin = SourceSection & { version: 1; projectId: string; branchId: string; scriptId: string; documentHash: string; sectionHash: string; offsetUnit: "unicode_scalar" };

export class ScriptPreparationError extends Error {
  constructor(message: string) { super(message); this.name = "ScriptPreparationError"; }
}

const NAMES: Record<string, string> = { outline: "故事大纲", characters: "人物小传", world: "背景设定", scenes: "场景设计", props: "道具设计", episodes: "分集剧本" };
const ALIASES: [RegExp, string][] = [
  [/^(?:故事大纲|剧情大纲|故事梗概|故事简述|概要设计)$/, "故事大纲"],
  [/^(?:人物小传|人物设定|角色设定|人物设计)$/, "人物小传"],
  [/^(?:背景设定|世界观|世界设定|时代背景)$/, "背景设定"],
  [/^(?:场景设计|场景设定)$/, "场景设计"],
  [/^(?:道具设计|道具设定)$/, "道具设计"],
  [/^(?:分集剧本|分集大纲|分集设计|分场剧本)$/, "分集剧本"],
];
const canonical = (text: string) => {
  const value = text.replace(/[*_`]/g, "").trim();
  return NAMES[value] ?? ALIASES.find(([pattern]) => pattern.test(value))?.[1] ?? value;
};

export async function preparationHash(text: string): Promise<string> {
  const bytes = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return [...new Uint8Array(bytes)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

export async function preparationId(seed: string): Promise<string> {
  const hash = await preparationHash(seed);
  return `${hash.slice(0, 8)}-${hash.slice(8, 12)}-5${hash.slice(13, 16)}-a${hash.slice(17, 20)}-${hash.slice(20, 32)}`;
}

type Line = { text: string; start: number; end: number };
function sourceLines(points: string[]): Line[] {
  const lines: Line[] = [];
  let start = 0;
  for (let index = 0; index <= points.length; index++) {
    if (index !== points.length && points[index] !== "\n") continue;
    lines.push({ text: points.slice(start, index).join("").replace(/\r$/, ""), start, end: index });
    start = index + 1;
  }
  return lines;
}

export function extractScriptSection(document: string, section: string): SourceSection {
  const points = Array.from(document);
  const lines = sourceLines(points);
  const headings: { title: string; path: string[]; level: number; start: number; end: number }[] = [];
  const stack: { title: string; level: number }[] = [];
  let fence = "";
  for (const line of lines) {
    const fenced = /^\s*(`{3,}|~{3,})/.exec(line.text)?.[1];
    if (fenced) { if (!fence) fence = fenced[0]; else if (fenced[0] === fence) fence = ""; continue; }
    if (fence) continue;
    const match = /^(#{1,6})\s+(.+?)\s*#*\s*$/.exec(line.text);
    if (!match) continue;
    const level = match[1].length;
    while (stack.length && stack.at(-1)!.level >= level) stack.pop();
    stack.push({ title: match[2], level });
    headings.push({ title: match[2], path: stack.map((item) => item.title), level, start: line.start, end: points.length });
  }
  headings.forEach((heading, index) => { heading.end = headings.slice(index + 1).find((next) => next.level <= heading.level)?.start ?? points.length; });
  const whole = section === "all" || section === "全文" || headings.length === 0;
  const matching = headings.filter((heading) => heading.path.join(" / ") === section || canonical(heading.title) === canonical(section));
  if (!whole && matching.length > 1) throw new ScriptPreparationError("有同名章节，请选择包含上级标题的完整章节路径。");
  if (!whole && !matching.length) throw new ScriptPreparationError("当前章节还没有正文，请先在剧本里写好这一章。");
  const chosen = whole ? { title: "全文", path: ["全文"], start: 0, end: points.length } : matching[0];
  const beats: SourceBeat[] = [];
  let start = -1;
  let end = -1;
  const flush = () => {
    if (start < 0) return;
    while (start < end && /^\s$/.test(points[start])) start++;
    while (end > start && /^\s$/.test(points[end - 1])) end--;
    if (end > start) beats.push({ id: `beat-${start}-${end}`, start, end, quote: points.slice(start, end).join("") });
    start = -1;
  };
  for (const line of lines) {
    if (line.start < chosen.start || line.start >= chosen.end) continue;
    if (!line.text.trim()) { flush(); continue; }
    if (/^#{1,6}\s/.test(line.text)) { flush(); start = line.start; end = line.end; flush(); continue; }
    if (start < 0) start = line.start;
    end = Math.min(line.end, chosen.end);
  }
  flush();
  if (!beats.some((beat) => !/^#{1,6}\s/.test(beat.quote))) throw new ScriptPreparationError("当前章节还没有正文，请先在剧本里写好这一章。");
  if (beats.length > 120) throw new ScriptPreparationError("这一章段落较多，请选择更小的章节后准备制作。");
  return { title: chosen.title, headingPath: chosen.path, start: chosen.start, end: chosen.end, quote: points.slice(chosen.start, chosen.end).join(""), beats };
}

export async function pinScriptSource(project: Project, branchId: string, section: string): Promise<ScriptSourcePin> {
  const source = extractScriptSection(project.script.prompt, section);
  return { ...source, version: 1, projectId: project.id, branchId, scriptId: project.script.id, documentHash: await preparationHash(project.script.prompt), sectionHash: await preparationHash(source.quote), offsetUnit: "unicode_scalar" };
}

export async function sourcePinCurrent(project: Project, branchId: string, pin: ScriptSourcePin): Promise<boolean> {
  if (pin.projectId !== project.id || pin.branchId !== branchId || pin.scriptId !== project.script.id || await preparationHash(project.script.prompt) !== pin.documentHash) return false;
  const quote = Array.from(project.script.prompt).slice(pin.start, pin.end).join("");
  if (quote !== pin.quote || await preparationHash(quote) !== pin.sectionHash) return false;
  try {
    const actual = extractScriptSection(project.script.prompt, pin.headingPath.join(" / "));
    return actual.start === pin.start && actual.end === pin.end && JSON.stringify(actual.beats) === JSON.stringify(pin.beats);
  } catch { return false; }
}

export function verifyBeatCoverage(beats: SourceBeat[], segments: { beatIds: string[] }[]): void {
  const counts = new Map(beats.map((beat) => [beat.id, 0]));
  for (const segment of segments) for (const id of segment.beatIds) {
    if (!counts.has(id)) throw new ScriptPreparationError("分镜方案引用了不存在的原文段落，没有写入任何内容。");
    counts.set(id, counts.get(id)! + 1);
  }
  if ([...counts.values()].some((count) => count !== 1)) throw new ScriptPreparationError("分镜方案有遗漏或重复的原文段落，没有写入任何内容。");
}
