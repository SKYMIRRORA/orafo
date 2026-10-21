import { scriptCanon } from "./script-use";

export type ScriptScoreItem = {
  name: string;
  score: 0 | 1 | 2;
  evidence: string;
  suggestion: string;
};

export type ScriptScore = {
  audience: string;
  direction: string;
  payoffs: string[];
  items: ScriptScoreItem[];
  ready: number;
  reply: string;
  issues: string[];
};

const FAMILIES = [
  { id: "exit", label: "被婚约或亲缘定过价、想退出的人", pattern: /不嫁|不跟|不要豪门|上一世|重生|离婚|退婚|婆婆|娘家|一百块|远嫁/ },
  { id: "job", label: "用一份俗世职业重读规则的人", pattern: /挖矿|上交|上班|摇人|打金|游戏规则|职业/ },
  { id: "rule", label: "先看懂一条排除规则的人", pattern: /无缘|不算|分品|资格|等级|神通/ },
] as const;

function section(document: string, pattern: RegExp): string {
  const lines = document.split(/\r?\n/);
  let start = -1;
  let level = 0;
  for (let i = 0; i < lines.length; i++) {
    const match = /^(#{1,6})\s+(.+)/.exec(lines[i]);
    if (!match) continue;
    if (start >= 0 && match[1].length <= level) break;
    if (start < 0 && pattern.test(match[2])) {
      start = i + 1;
      level = match[1].length;
    }
  }
  if (start < 0) return "";
  const end = lines.findIndex((line, index) => index > start && new RegExp(`^#{1,${level}}\\s`).test(line));
  return lines.slice(start, end < 0 ? lines.length : end).join("\n");
}

function quote(text: string, pattern: RegExp): string {
  const found = text.split(/[。！？\n]/).find(sentence => pattern.test(sentence));
  if (!found) return "";
  const clean = found.replace(/\s+/g, "").trim();
  return Array.from(clean).slice(0, 42).join("");
}

function marks(text: string, pattern: RegExp): number {
  return (text.match(new RegExp(pattern.source, "g")) ?? []).length;
}

export function asksForScriptScore(instruction: string): boolean {
  if (!/评分|打分|爽点|受众|改进建议/.test(instruction)) return false;
  return !/改(?:一下|一版|成)|重写|起草|写成/.test(instruction);
}

export function scoreScript(document: string): ScriptScore {
  const outline = section(document, /故事大纲|剧情大纲|全剧大纲|总纲|故事梗概/);
  const episodes = section(document, /分集/);
  const opening = outline || document;
  const canon = scriptCanon(document);
  const counts = FAMILIES.map(family => ({ ...family, n: marks(opening, family.pattern) + marks(episodes, family.pattern) }));
  const present = counts.filter(family => family.n > 0).sort((a, b) => b.n - a.n);
  const audience = present.length === 0
    ? "受众还没选定。第一段还没有告诉读者，这场戏是给退出婚约的人、用职业重读规则的人，还是先看懂排除规则的人。"
    : present.length === 1
      ? `受众是${present[0].label}。`
      : `现在有两套受众挤在一起：${present.slice(0, 2).map(family => family.label).join("，")}。一场戏只留一套。`;

  const action = /推回|拒绝|撕开|撕掉|已经醒|挖矿|上交|当众|离婚|退婚|不接|转身走/;
  const actionQuote = quote(`${outline}\n${episodes}`, action);
  const adjectiveOnly = /爽|热血|打脸|高能/.test(opening) && !actionQuote;
  const payoffScore: 0 | 1 | 2 = actionQuote && /。|，/.test(actionQuote) ? 2 : actionQuote ? 1 : adjectiveOnly ? 1 : 0;
  const payoffs = actionQuote
    ? [`爽点是这一下动作：「${actionQuote}」。它给的是${present[0]?.label ?? "还没选定的受众"}。`]
    : ["爽点还停在形容词上。要有一个看得见的动作，改变谁离开、谁付钱或谁按旧规则办事。"];

  const openingHit = FAMILIES.some(family => family.pattern.test(Array.from(opening).slice(0, 80).join("")));
  const cost = quote(opening, /否则|失去|代价|会被|一百|没命|欠/);
  const heat = /在读|完播率|热播指数|播放量/.test(document);
  const episodeResult = quote(episodes, /决定|离开|接过|推回|醒|结|走/);

  const items: ScriptScoreItem[] = [
    {
      name: "第一段契约",
      score: openingHit ? 2 : present.length ? 1 : 0,
      evidence: openingHit ? "开场八十个字里已经有受众能感到的那条规则、判决或退出。" : "开场还在铺人是谁。",
      suggestion: openingHit ? "保持这一种开场，不要再加第二种。" : "第一段只写一条：谁被排除，或哪一个身份同时是赏和罚，或她拒绝哪一个位子。",
    },
    {
      name: "受众单一",
      score: present.length === 1 ? 2 : present.length === 0 ? 0 : 1,
      evidence: present.length === 1 ? `全文只反复指向「${present[0].label}」。` : `检出 ${present.length} 套受众信号。`,
      suggestion: present.length <= 1 ? "继续只服务这一群人。" : `删掉其中一套。留下「${present[0].label}」时，另一套的职业、系统和后宫不要再出现。`,
    },
    {
      name: "爽点是动作",
      score: payoffScore,
      evidence: actionQuote ? `动作落在「${actionQuote}」。` : "没有找到推回、拒绝、上交、当众或已经醒来这类动作。",
      suggestion: payoffScore === 2 ? "这个动作后面只加一个后果，不要再加新身份。" : "把爽、热血或打脸换成一个动作，并写这个动作让谁失去什么。",
    },
    {
      name: "这一集有结果",
      score: episodeResult ? 2 : canon.episodes ? 1 : 0,
      evidence: canon.episodes ? (episodeResult ? `分集里有结果：「${episodeResult}」。` : "分集有正文，结果还没落下来。") : "分集剧本还没有可拍正文。",
      suggestion: canon.episodes ? "这一集用最后一个动作结掉开场那笔账。" : "先写第一集，只演开场那个动作和它的直接后果。",
    },
    {
      name: "代价看得见",
      score: cost ? 2 : /失去|否则|代价/.test(document) ? 1 : 0,
      evidence: cost ? `代价写在「${cost}」。` : "还没有写出不这么做会失去什么。",
      suggestion: cost ? "代价留在同一个人身上，不要换成另一笔身世。" : "在故事大纲里补一句：她或他现在不行动，具体失去哪一件东西或哪一个人。",
    },
    {
      name: "材料干净",
      score: heat ? 0 : 2,
      evidence: heat ? "文稿里还有在读、完播率、热播指数或播放量。" : "文稿没有把榜上的数字写进来。",
      suggestion: heat ? "删掉这些数字。它们不能证明这场戏会留住谁。" : "继续不要把在读和播放量写进剧情。",
    },
  ];
  const ready = items.filter(item => item.score === 2).length;
  const weakest = [...items].sort((a, b) => a.score - b.score)[0];
  const lead = present[0]?.id;
  const direction = present.length > 1
    ? "观众会在两头晃。一会儿想站到被说的人旁边，一会儿又被拉去看升级。这一集只留旁边那一下：她听到那句话时，手有没有停。升级、系统和后宫先拿掉，等她已经走出这间屋，再决定要不要写。"
    : lead === "exit"
      ? "观众先心疼的是她被一句话定价。优化就停在推开的那一下：钱离开掌心之后，屋里谁先开口，她走出去时有没有回头。先别给她一个更强的身份。"
      : lead === "job"
        ? "观众想看的是一件小事把严肃世界办得走样。把挖、交、摇拍清楚，再写旁边的人用看错的眼神看他。他心里可以慌，脸上先别解释。"
        : lead === "rule"
          ? "观众想知道被排除在外的人还敢不敢留在场上。规则说完之后，给他一个很小的动作留下来。先别解释整套等级。"
          : "观众还不知道该站到谁身边。开头先给一句别人已经说出口的话，让人先站到被说的那一边。";
  const reply = [
    direction,
    audience,
    ...payoffs,
    `可拍检查 ${ready}/6。这是文稿里已经写出来的东西，不是热度分，也不预测播完之后的效果。`,
    ...items.map(item => `${item.name} ${item.score}/2。${item.evidence}`),
    `先改「${weakest.name}」：${weakest.suggestion}`,
  ].join("\n");
  const felt = present.length > 1
    ? "这一集只留观众想站过去的那一下，另一套先拿掉。"
    : weakest.suggestion;
  return {
    audience,
    direction,
    payoffs,
    items,
    ready,
    reply,
    issues: [felt, ...items.filter(item => item.score < 2).map(item => item.suggestion)].slice(0, 6),
  };
}
