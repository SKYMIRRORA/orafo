export type ScriptDocumentChild = { id: string; label: string; body: string };
export type ScriptDocumentSection = { id: string; label: string; body: string; children: ScriptDocumentChild[] };
export type ScriptDocumentView = { empty: boolean; prose: string; sections: ScriptDocumentSection[] };

const CATALOG: { key: string; pattern: RegExp }[] = [
  { key: "outline", pattern: /故事大纲|剧情大纲|全剧大纲|故事梗概|概要设计|故事简述/ },
  { key: "characters", pattern: /人物小传|人物设定|角色设定|人物设计|角色小传/ },
  { key: "world", pattern: /背景设定|背景设计|世界观|时代背景|世界设定/ },
  { key: "scenes", pattern: /场景设计|场景设定/ },
  { key: "props", pattern: /道具设计|道具设定/ },
  { key: "episodes", pattern: /分集剧本|分集大纲|分集设计|分场剧本/ },
];

type Heading = { level: number; title: string; line: number; key?: string };

function catalogKey(title: string) {
  const text = title.replace(/[*_`]/g, "").replace(/^\s*(?:[\d一二三四五六七八九十]+[、.．]\s*)?/, "").trim();
  return CATALOG.find((item) => item.pattern.test(text))?.key;
}

function hasSubstance(text: string) {
  const plain = text
    .replace(/```[\s\S]*?```/g, "")
    .replace(/^\s{0,3}#{1,6}\s+.+$/gm, "")
    .replace(/待补充|待生成|待完善|暂未填写|暂无内容|TODO|TBD/gi, "")
    .replace(/[\s\p{P}\p{S}]/gu, "");
  return Array.from(plain).length >= 2;
}

function headingsOf(lines: string[]) {
  const headings: Heading[] = [];
  let fenced = false;
  lines.forEach((line, index) => {
    if (/^\s*(```|~~~)/.test(line)) { fenced = !fenced; return; }
    if (fenced) return;
    const match = /^(#{1,6})\s+(.+?)\s*#*\s*$/.exec(line);
    if (!match) return;
    const title = match[2].trim();
    headings.push({ level: match[1].length, title, line: index, key: catalogKey(title) });
  });
  return headings;
}

function slice(lines: string[], start: number, end: number) {
  return lines.slice(start, end).join("\n").trim();
}

export function readScriptDocument(document: string): ScriptDocumentView {
  const lines = document.replace(/\r\n?/g, "\n").split("\n");
  const headings = headingsOf(lines);
  const seen = new Set<string>();
  const openers = headings.filter((heading) => {
    if (!heading.key || heading.level > 2 || seen.has(heading.key)) return false;
    seen.add(heading.key);
    return true;
  });
  const sections: ScriptDocumentSection[] = [];
  openers.forEach((heading, index) => {
    const end = openers[index + 1]?.line ?? lines.length;
    const body = slice(lines, heading.line + 1, end);
    if (!hasSubstance(body)) return;
    const inner = headings.filter((item) => item.line > heading.line && item.line < end);
    const directLevel = inner.reduce((level, item) => Math.min(level, item.level), 7);
    const direct = inner.filter((item) => item.level === directLevel);
    const children: ScriptDocumentChild[] = [];
    if (heading.key === "episodes") {
      direct.forEach((child, childIndex) => {
        const childEnd = direct[childIndex + 1]?.line ?? end;
        const childBody = slice(lines, child.line + 1, childEnd);
        if (!hasSubstance(childBody)) return;
        children.push({ id: `${heading.key}-${childIndex}`, label: child.title, body: childBody });
      });
    }
    sections.push({ id: heading.key!, label: heading.title, body, children });
  });
  if (sections.length) {
    const preamble = slice(lines, 0, openers[0]?.line ?? 0);
    if (hasSubstance(preamble)) sections[0] = { ...sections[0], body: `${preamble}\n\n${sections[0].body}`.trim() };
    return { empty: false, prose: "", sections };
  }
  const prose = document.trim();
  return hasSubstance(prose) ? { empty: false, prose, sections: [] } : { empty: true, prose: "", sections: [] };
}

export function scriptNodeSummary(document: string) {
  const view = readScriptDocument(document);
  if (view.empty) return "还没有内容";
  if (view.sections.length) return view.sections.map((section) => section.label).join("\n");
  return view.prose.replace(/\s+/g, " ").trim();
}

export function scriptDateLabel(updatedAt: number | undefined) {
  if (updatedAt === undefined || !Number.isFinite(updatedAt) || updatedAt <= 0) return "";
  const date = new Date(updatedAt);
  if (Number.isNaN(date.getTime())) return "";
  const month = `${date.getMonth() + 1}`.padStart(2, "0");
  const day = `${date.getDate()}`.padStart(2, "0");
  return `${date.getFullYear()}/${month}/${day}`;
}
