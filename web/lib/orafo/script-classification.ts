import { scriptCanon } from "./script-use";

export type ScriptCategory = {
  id: string;
  name: string;
  audience: string;
  opening: string;
  keywords: readonly string[];
};

export const scriptCategories: readonly ScriptCategory[] = [
  {
    id: "female-relation",
    name: "女频关系",
    audience: "被婚约或亲缘定价的人",
    opening: "这一集只演她退出上一世替她写好的位子。第一动作是不跟原来那个人走。",
    keywords: ["甜宠", "虐恋", "退婚", "先婚", "重逢", "真假千金"],
  },
  {
    id: "male-rule",
    name: "男频规则",
    audience: "用一个职业动作重读规则的人",
    opening: "先写一条把人排除在外的规则，再给一个看得见的动作：挖、交、摇，或按规则处理不该被当成游戏的东西。这一集把这笔账结掉。",
    keywords: ["玄幻", "脑洞", "战神", "赘婿", "都市", "上交"],
  },
  {
    id: "guofeng",
    name: "古装国风",
    audience: "先看懂身份和礼法的人",
    opening: "服饰、建筑和道具先锁住。冲突落在一个身份或一件礼上。",
    keywords: ["仙侠", "武侠", "宅斗", "权谋", "古言"],
  },
  {
    id: "suspense",
    name: "悬疑",
    audience: "先看懂一条排除规则的人",
    opening: "开场只给一条异常规则。这一集结掉它的一个后果，不要同时开第二条谜。",
    keywords: ["灵异", "规则", "追查", "反转"],
  },
  {
    id: "urban",
    name: "都市情感",
    audience: "被一句话定价的人",
    opening: "一场戏只留一句已经说出口的价，以及她接不接。不要把多年的日子再讲一遍。",
    keywords: ["离婚", "闪婚", "职场", "家庭"],
  },
  {
    id: "ad",
    name: "广告短片",
    audience: "只要记住一个卖点的人",
    opening: "只有一个产品和一句卖点。不编人物前史。",
    keywords: ["产品", "品牌", "卖点", "使用"],
  },
  {
    id: "film",
    name: "电影感短片",
    audience: "愿意看光线和停顿的人",
    opening: "少对白。一个空间，一个情绪，最后一个收束镜头。",
    keywords: ["少对白", "城市", "关系", "离别"],
  },
];

const HEAT = /在读\s*[\d.]*\s*万|完播率|热播指数|播放(?:量|增量)?\s*[\d.]*\s*[万亿]?/;

export type KeywordChoice = { keywords: string[]; error: string | null };

export function chooseKeywords(categoryId: string, picked: readonly string[], custom = ""): KeywordChoice {
  const category = scriptCategories.find(item => item.id === categoryId);
  if (!category) return { keywords: [], error: "先选一个分类" };
  const keywords: string[] = [];
  for (const word of picked) {
    if (!category.keywords.includes(word) || keywords.includes(word)) continue;
    keywords.push(word);
    if (keywords.length === 3) break;
  }
  const extra = custom.trim();
  if (!extra) return { keywords, error: keywords.length ? null : "再选至少一个关键词" };
  if (!/^[\u4e00-\u9fffA-Za-z0-9]{2,8}$/.test(extra) || HEAT.test(extra)) {
    return { keywords, error: "自己写的关键词用 2 到 8 个字，不写在读或播放量" };
  }
  if (keywords.length >= 3 && !keywords.includes(extra)) return { keywords, error: "关键词最多三个" };
  if (!keywords.includes(extra)) keywords.push(extra);
  return { keywords, error: null };
}

export function canvasScriptRequest(categoryId: string, keywords: readonly string[], extra = ""): { text: string | null; error: string | null } {
  const category = scriptCategories.find(item => item.id === categoryId);
  if (!category) return { text: null, error: "先选一个类型" };
  const picked: string[] = [];
  for (const word of keywords) {
    if (!category.keywords.includes(word) || picked.includes(word)) continue;
    picked.push(word);
    if (picked.length === 3) break;
  }
  const note = extra.trim();
  if (note && HEAT.test(note)) return { text: null, error: "补充里不写在读、完播率或播放量" };
  return {
    text: [
      `类型：${category.name}。`,
      picked.length ? `关键词：${picked.join("、")}。` : "",
      `给谁看：${category.audience}。`,
      `开场：${category.opening}`,
      note ? `补充：${note}` : "",
      "按这个类型写成可拍的分镜脚本。每一镜写清景别、人物、动作和台词。",
      "题材保持这一类。正文不出现在读、完播率或播放量。",
    ].filter(Boolean).join("\n"),
    error: null,
  };
}

export function screenwriterBrief(categoryId: string, keywords: readonly string[]): string | null {
  const category = scriptCategories.find(item => item.id === categoryId);
  const choice = chooseKeywords(categoryId, keywords.filter(word => category?.keywords.includes(word)), keywords.find(word => category && !category.keywords.includes(word)) ?? "");
  if (!category || choice.error || choice.keywords.length < 1) return null;
  return [
    `分类：${category.name}。`,
    `关键词：${choice.keywords.join("、")}。`,
    `给谁看：${category.audience}。`,
    `开场：${category.opening}`,
    "请一次写完故事大纲、人物小传和背景设定，用这三个二级标题。每栏正文去掉标点后不少于 40 字。",
    "场景和道具先留着，不要铺空标题。这一步不写后面的集。",
    "关键词只决定这一集里的一个动作。题材保持这一类。正文不出现在读、完播率或播放量。",
  ].join("\n");
}

const CANON: { name: string; pattern: RegExp }[] = [
  { name: "故事大纲", pattern: /故事大纲|剧情大纲|全剧大纲|总纲|故事梗概|概要设计|故事简述|^outline$/i },
  { name: "人物小传", pattern: /人物小传|人物设定|角色设定|人物设计|角色小传|^人物$|^角色$|^人设$/ },
  { name: "背景设定", pattern: /背景设定|背景设计|世界观|时代背景|世界设定/ },
  { name: "场景设计", pattern: /场景设计|场景设定/ },
  { name: "道具设计", pattern: /道具设计|道具设定/ },
  { name: "分集剧本", pattern: /分集剧本|分集大纲|分集设计|分场剧本|^episodes?$/i },
];

export type ArrangedScript = {
  document: string;
  ready: boolean;
  missing: string[];
  notes: string[];
};

function plainCount(text: string) {
  return Array.from(text.replace(/待补充|待生成|待完善|暂未填写|暂无内容|TODO|TBD/gi, "").replace(/[\s\p{P}\p{S}]/gu, "")).length;
}

function stripHeat(text: string) {
  return text.replace(new RegExp(HEAT.source, "g"), "").replace(/[ \t]{2,}/g, " ").trim();
}

function headingTitle(title: string) {
  return title.replace(/[*_`]/g, "").replace(/^\s*(?:[\d一二三四五六七八九十]+[、.．]\s*)?/, "").trim();
}

function canonName(title: string) {
  const text = headingTitle(title);
  return CANON.find(item => item.pattern.test(text))?.name ?? null;
}

type Block = { name: string | null; title: string; body: string };

function blocksOf(raw: string): Block[] {
  const lines = raw.replace(/\r\n?/g, "\n").split("\n");
  const headings: { title: string; line: number; level: number }[] = [];
  let fenced = false;
  lines.forEach((line, index) => {
    if (/^\s*(```|~~~)/.test(line)) fenced = !fenced;
    if (fenced) return;
    const match = /^(#{1,6})\s+(.+?)\s*#*\s*$/.exec(line);
    if (match) headings.push({ title: match[2].trim(), line: index, level: match[1].length });
  });
  if (!headings.length) return [{ name: null, title: "", body: raw.trim() }];
  const blocks: Block[] = [];
  const preamble = lines.slice(0, headings[0].line).join("\n").trim();
  if (preamble) blocks.push({ name: null, title: "", body: preamble });
  headings.forEach((heading, index) => {
    const end = headings[index + 1]?.line ?? lines.length;
    blocks.push({ name: canonName(heading.title), title: headingTitle(heading.title), body: lines.slice(heading.line + 1, end).join("\n").trim() });
  });
  return blocks;
}

function looseSplit(text: string) {
  const match = /(?:^|\n)\s*(?:人物小传|人物设定|角色设定|人物|角色|人设)\s*[：:]?\s*(?:\n|$)/.exec(text);
  if (!match || match.index === undefined) return { outline: text.trim(), characters: "" };
  return { outline: text.slice(0, match.index).trim(), characters: text.slice(match.index + match[0].length).trim() };
}

export function arrangeScriptForGeneral(raw: string): ArrangedScript {
  const source = stripHeat(raw.replace(/\r\n?/g, "\n").trim());
  if (plainCount(source) < 2) return { document: "", ready: false, missing: ["故事大纲", "人物小传"], notes: ["还没有可以整理的正文。"] };
  const blocks = blocksOf(source);
  const buckets = new Map<string, string[]>();
  const loose: { title: string; body: string }[] = [];
  const headed = blocks.some(block => block.title);
  if (!headed) {
    const split = looseSplit(blocks[0]?.body || source);
    if (split.outline) buckets.set("故事大纲", [stripHeat(split.outline)]);
    if (split.characters) buckets.set("人物小传", [stripHeat(split.characters)]);
  } else {
    for (const block of blocks) {
      const body = stripHeat(block.body);
      if (plainCount(body) < 2) continue;
      if (block.name) {
        const list = buckets.get(block.name) ?? [];
        list.push(body);
        buckets.set(block.name, list);
      } else if (!block.title) {
        const split = looseSplit(body);
        if (plainCount(split.outline) >= 2) buckets.set("故事大纲", [...(buckets.get("故事大纲") ?? []), stripHeat(split.outline)]);
        if (plainCount(split.characters) >= 2) buckets.set("人物小传", [...(buckets.get("人物小传") ?? []), stripHeat(split.characters)]);
      } else loose.push({ title: block.title, body });
    }
  }
  if (loose.length) {
    const list = buckets.get("故事大纲") ?? [];
    list.push(loose.map(item => `### ${item.title}\n\n${item.body}`).join("\n\n"));
    buckets.set("故事大纲", list);
  }
  const parts: string[] = [];
  for (const section of CANON) {
    const body = (buckets.get(section.name) ?? []).join("\n\n").trim();
    if (plainCount(body) < 2) continue;
    parts.push(`## ${section.name}\n\n${body}`);
  }
  const document = parts.join("\n\n").trim();
  const canon = scriptCanon(document);
  const missing = [canon.outline ? "" : "故事大纲", canon.characters ? "" : "人物小传"].filter(Boolean);
  const notes: string[] = [];
  if (loose.length) notes.push(`这些标题没有单独的栏目，先留在故事大纲里：${loose.map(item => item.title).join("、")}。`);
  if (canon.outline && canon.characters) notes.push("故事大纲和人物小传可以交给全能创作。画面仍要点名出处，这一步不出图。");
  else notes.push(`${missing.join("和")}还不够交给全能创作做画面。整理不会补写情节。`);
  return { document, ready: canon.outline && canon.characters, missing, notes };
}

export function scriptIsBlank(document: string) {
  return plainCount(document) < 2;
}
