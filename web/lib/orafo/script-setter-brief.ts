import { canvasScriptRequest } from "./script-classification";

export type SetterTagKey = "audience" | "roles" | "era" | "hooks";

export type ScriptSetterBrief = {
  audience: string[];
  roles: string[];
  era: string[];
  hooks: string[];
  look: string | null;
  structure: string | null;
  span: number;
};

type Choice = { id: string; name: string; line: string; still?: string };

export const emptySetterBrief = (): ScriptSetterBrief => ({
  audience: [],
  roles: [],
  era: [],
  hooks: [],
  look: null,
  structure: null,
  span: 1,
});

export const setterAudiences: readonly Choice[] = [
  { id: "male", name: "男频", line: "冲突靠规则、地位和一次翻盘，要落成看得见的动作。" },
  { id: "female", name: "女频", line: "冲突靠关系、身份和情感定价，这一场要有人做出接或不接的选择。" },
  { id: "broad", name: "泛人群", line: "不押频道，先让这一件事在画面里自己说得懂。" },
  { id: "overseas", name: "出海", line: "少用本地梗。身份、礼法和规则要在这一场里自己交代。" },
  { id: "senior", name: "银发", line: "节奏留得下，人物关系写清楚，少用网络黑话。" },
  { id: "other", name: "其他", line: "受众按补充那一句，不要自己再猜一群人。" },
];

export const setterRoles: readonly Choice[] = [
  { id: "nobody", name: "小人物", line: "没有头衔，靠一件具体的活被看见。" },
  { id: "worker", name: "打工人", line: "身份压在一份差事和一句交代上。" },
  { id: "strong-woman", name: "女强", line: "她自己做决定，不替别人把位子让出来。" },
  { id: "flawed", name: "不完美成长型", line: "先露出一个短处，这一场把这个短处用出去。" },
  { id: "pro", name: "专业型", line: "用一行职业动作解决问题，不靠身份宣言。" },
  { id: "genius", name: "天才", line: "能力要当场看见，不要只靠旁白宣布。" },
  { id: "pair", name: "双强", line: "两个人各自有本事，这一场谁也不替谁做完。" },
  { id: "sly", name: "腹黑", line: "嘴上顺着，手上留一手，这一手要被看见。" },
  { id: "lotus", name: "黑莲花", line: "表面无辜，实际把亏转给别人。" },
  { id: "loyal", name: "忠犬", line: "把一件事做到底，不另起一条心机线。" },
  { id: "obsessed", name: "病娇", line: "在乎只落在一个人和一件物上，不扩散成全员。" },
  { id: "blessed", name: "福宝", line: "别人因为这个人得到一个具体的好处。" },
  { id: "miss", name: "大小姐", line: "身份先被礼法看见，再被她自己的选择改写。" },
  { id: "young-master", name: "少爷", line: "家里的位子还在，这一场他要自己迈出去。" },
  { id: "prince", name: "王爷", line: "权力在场，但不能只靠称谓压人。" },
  { id: "princess", name: "王妃", line: "婚约和名分在场，选择要由她说出来。" },
  { id: "emperor", name: "皇帝", line: "一句旨意要改到这一场的具体事情。" },
  { id: "general", name: "将军", line: "军令和一个人的去留绑在一起。" },
  { id: "cultivator", name: "修士", line: "法术只服务这一场的一个目的。" },
  { id: "dragon", name: "龙王", line: "非人身份要先被一件人间的事拦住。" },
  { id: "doctor", name: "医者", line: "诊断或一剂药改变这一场的去向。" },
  { id: "lawyer", name: "律师", line: "一条能说出口的规则决定谁输谁赢。" },
  { id: "detective", name: "警探", line: "只追这一场里的一条异常。" },
  { id: "teacher", name: "教师", line: "一个学生或一句话把他卷进这件事。" },
  { id: "model", name: "模特", line: "镜头和被看本身就是这一场的压力。" },
  { id: "other", name: "其他", line: "身份按补充那一句，不要再添一个主角。" },
];

export const setterEras: readonly Choice[] = [
  { id: "ancient", name: "古代", line: "服饰、建筑和礼仪先锁住，不出现现代器物。" },
  { id: "modern", name: "现代", line: "场景是当下的城市或室内，不用古装礼法解释冲突。" },
  { id: "invented", name: "架空", line: "规则可以自定，这一场只启用一条，并在画面里交代。" },
  { id: "apocalypse", name: "末世", line: "短缺要看得见，人物先处理生存。" },
  { id: "republic", name: "民国", line: "服饰和街巷停在民国，不混入当代电子产品。" },
  { id: "eighties", name: "年代", line: "器物和说话方式停在八十到九十年代。" },
  { id: "near-future", name: "近未来", line: "只多一件现在还没有的器具，其余生活仍像今天。" },
  { id: "parallel", name: "平行世界", line: "两个世界的规则在这一场里碰一次。" },
  { id: "crossing", name: "多时空穿越", line: "人物带着上一处的一件物或一句话进入这一处。" },
  { id: "other", name: "其他", line: "时代按补充那一句。" },
];

export const setterHooks: readonly Choice[] = [
  { id: "relic", name: "器物金手指", line: "一件物品当场改变局面，不解释成百科。" },
  { id: "collect", name: "收集升级", line: "这一场只收成一件，并看见因此多出来的能力。" },
  { id: "build", name: "基建生存", line: "先把一个能住人的地方或一套供给做出来。" },
  { id: "skill", name: "专业碾压", line: "用一行职业本事压过对方，不靠辱骂。" },
  { id: "mask", name: "马甲大佬", line: "表面身份和真实本事在这一场对上。" },
  { id: "marry-first", name: "先婚后爱", line: "婚约已经在，感情要在这一场发生一个变化。" },
  { id: "revenge", name: "重生复仇", line: "人物知道上一次的结果，这一场只改其中一件事。" },
  { id: "doted", name: "团宠被爱", line: "周围的人用一个具体行动把这个人护住。" },
  { id: "homage", name: "IP二创", line: "只用类型上的熟悉感，不点名、不复述某一部已有作品的正文。" },
  { id: "save", name: "双向救赎", line: "两个人各自拿出一件事，互相把对方从原位上拉开。" },
  { id: "isekai", name: "穿越异世", line: "只写刚落地的这一场，不先讲整个世界。" },
  { id: "underdog", name: "扮猪吃虎", line: "先被看低，再在这一场露出一手。" },
  { id: "trade", name: "亲历行业细节", line: "用一个行内动作推进，不堆术语。" },
  { id: "growth", name: "真实成长", line: "人物承认一个损失，并因此换一种做法。" },
  { id: "rule", name: "规则禁忌", line: "开场只给一条不能破的规则，这一场结掉它的一个后果。" },
  { id: "puzzle", name: "单元解谜", line: "一条谜在这一场里解开，不另开第二条。" },
  { id: "culture", name: "文化元素新用", line: "一件传统器物或礼节参与冲突，不做成说明书。" },
  { id: "mix", name: "风格混搭", line: "两种味道只碰一次，不要平均铺开。" },
  { id: "spectacle", name: "视觉奇观", line: "一个看得清的大场面服务这件事，不单独展览。" },
  { id: "hidden", name: "隐藏身份", line: "这一场有人认出，或差一点认出。" },
  { id: "swapped", name: "真假千金", line: "两个身份的落差要在一件具体的事上撞上。" },
  { id: "contract", name: "契约婚姻", line: "契约条款在这一场被用到或被打破。" },
  { id: "child", name: "萌宝助攻", line: "孩子的一个动作改变大人的决定。" },
  { id: "son-in-law", name: "赘婿逆袭", line: "上门的位子先被看轻，再靠一件事翻过来。" },
  { id: "system", name: "系统傍身", line: "系统只发布这一场的一个任务，不展开面板说明。" },
  { id: "bicker", name: "欢喜冤家", line: "两人对着干，结尾仍站在同一件事上。" },
  { id: "ordinary", name: "普通人的处境", line: "不给金手指，压力来自钱、工作和家人里的一件。" },
  { id: "ensemble", name: "群像时代切片", line: "几个人各看一镜，都碰到同一件时代里的事。" },
  { id: "age-gap", name: "姐弟恋", line: "年龄差带来的一句评价要被两个人自己接住。" },
  { id: "book", name: "穿书", line: "人物知道原故事的一个节点，这一场改掉它。" },
  { id: "loop", name: "时间循环", line: "只写这一圈和上一圈不同的那一下。" },
];

export const setterLooks: readonly Choice[] = [
  { id: "custom", name: "自定义", line: "画风按补充那一句。" },
  { id: "court", name: "冷峻宫廷权谋", line: "光线偏冷，衣料和殿宇压住人，少用暖色柔光。", still: "/script-setter/guofeng.jpg" },
  { id: "suspense", name: "国产冷调悬疑", line: "走廊、冷光和一块看不清的阴影，颜色收着。", still: "/script-setter/suspense.jpg" },
  { id: "urban", name: "都市写实", line: "夜色、窗和真实的室内光，不加成仙气。", still: "/script-setter/urban.jpg" },
  { id: "romance", name: "柔光古装言情", line: "柔光、浅色衣料，人物距离比布景更重要。", still: "/script-setter/female.jpg" },
  { id: "film", name: "日系青春胶片", line: "窗边的自然光，留一点停顿，颜色像旧胶片。", still: "/script-setter/film.jpg" },
  { id: "product", name: "产品静物", line: "光打在一件产品上，人物不抢这件东西。", still: "/script-setter/ad.jpg" },
  { id: "mist", name: "夜雾仙侠", line: "雾、冷色和一件兵器，动作要看得清。", still: "/script-setter/male.jpg" },
];

export const setterStructures: readonly Choice[] = [
  { id: "three", name: "三幕式", line: "这一场按建置、对抗、收束来排，收束时把这一场的账结掉。" },
  { id: "five", name: "五幕式", line: "这一场里要看见铺垫、上升、转折、回落和收束，不要把五段写成五集。" },
  { id: "hero", name: "英雄旅程", line: "人物离开原位，碰到一条规则，再带着一个变化回来。" },
  { id: "parallel", name: "平行结构", line: "两条线在这一场里各走一步，并在结尾碰一次。" },
  { id: "cross", name: "交叉结构", line: "同一件事从两个人的眼里各看一镜，再回到同一动作。" },
  { id: "nonlinear", name: "非线性结构", line: "可以倒叙一镜，结尾要回到现在这一下。" },
  { id: "ring", name: "环形结构", line: "结尾回到开场的同一物件或同一句话，含义要变。" },
  { id: "unit", name: "单元结构", line: "这一场自己结掉，不把答案留到后面。" },
];

const catalogs: Record<SetterTagKey, readonly Choice[]> = {
  audience: setterAudiences,
  roles: setterRoles,
  era: setterEras,
  hooks: setterHooks,
};

export const setterLimits: Record<SetterTagKey, number> = {
  audience: 2,
  roles: 5,
  era: 2,
  hooks: 3,
};

function named(list: readonly Choice[], ids: readonly string[]) {
  return ids.map(id => list.find(item => item.id === id)).filter((item): item is Choice => !!item);
}

export function toggleSetterTag(brief: ScriptSetterBrief, key: SetterTagKey, id: string): { brief: ScriptSetterBrief; error: string | null } {
  const catalog = catalogs[key];
  if (!catalog.some(item => item.id === id)) return { brief, error: "这个选项不在名单里" };
  const current = brief[key];
  if (current.includes(id)) return { brief: { ...brief, [key]: current.filter(item => item !== id) }, error: null };
  if (current.length >= setterLimits[key]) return { brief, error: `${key === "audience" ? "目标受众" : key === "roles" ? "角色设定" : key === "era" ? "时代背景" : "核心看点"}最多 ${setterLimits[key]} 项` };
  return { brief: { ...brief, [key]: [...current, id] }, error: null };
}

export function chooseSetterLook(brief: ScriptSetterBrief, id: string | null): ScriptSetterBrief {
  if (id && !setterLooks.some(item => item.id === id)) return brief;
  return { ...brief, look: brief.look === id ? null : id };
}

export function chooseSetterStructure(brief: ScriptSetterBrief, id: string | null): ScriptSetterBrief {
  if (id && !setterStructures.some(item => item.id === id)) return brief;
  return { ...brief, structure: brief.structure === id ? null : id };
}

export function setSetterSpan(brief: ScriptSetterBrief, span: number): ScriptSetterBrief {
  const next = Number.isFinite(span) ? Math.min(20, Math.max(1, Math.round(span))) : 1;
  return { ...brief, span: next };
}

export function setterChipText(key: SetterTagKey | "look" | "structure", brief: ScriptSetterBrief, keywordFallback = ""): string {
  if (key === "look") return setterLooks.find(item => item.id === brief.look)?.name ?? "自动";
  if (key === "structure") {
    const name = setterStructures.find(item => item.id === brief.structure)?.name;
    if (brief.span > 1 && name) return `${name} · ${brief.span}集`;
    if (brief.span > 1) return `${brief.span}集`;
    return name ?? "分镜";
  }
  const names = named(catalogs[key], brief[key]).map(item => item.name);
  if (names.length) return names.join("、");
  return key === "hooks" && keywordFallback ? keywordFallback : "自动";
}

function linesOf(brief: ScriptSetterBrief) {
  const lines: string[] = [];
  const roles = named(setterRoles, brief.roles);
  if (roles.length) lines.push(`角色：${roles.map(item => item.name).join("、")}。这一场的主要人物只从这些身份里取，每人有一个看得见的动作。${roles.map(item => `${item.name}：${item.line}`).join("")}`);
  const eras = named(setterEras, brief.era);
  if (eras.length) lines.push(`时代：${eras.map(item => item.name).join("、")}。${eras.map(item => item.line).join("")}`);
  const hooks = named(setterHooks, brief.hooks);
  if (hooks.length) lines.push(`看点：${hooks.map(item => item.name).join("、")}。${hooks.map(item => item.line).join("")}`);
  const look = setterLooks.find(item => item.id === brief.look);
  if (look) lines.push(`画风：${look.name}。${look.line}只写进分镜的光线、色彩和镜头，这一步不出画面。`);
  const structure = setterStructures.find(item => item.id === brief.structure);
  if (structure) lines.push(`结构：${structure.name}。${structure.line}`);
  if (brief.span > 1) lines.push(`篇幅尺度是 ${brief.span} 集。这一次只写一场可拍的分镜，不把后面的集写出来。`);
  return lines;
}

export function canvasSetterRequest(categoryId: string, keywords: readonly string[], extra = "", brief = emptySetterBrief()): { text: string | null; error: string | null } {
  const base = canvasScriptRequest(categoryId, keywords, extra);
  if (!base.text) return base;
  const safe = { ...brief, span: setSetterSpan(brief, brief.span).span };
  const audience = named(setterAudiences, safe.audience);
  const needsNote = safe.look === "custom" || [...audience, ...named(setterRoles, safe.roles), ...named(setterEras, safe.era)].some(item => item.id === "other");
  if (needsNote && !extra.trim()) return { text: null, error: "选了其他或自定义，再补一句" };
  let text = base.text;
  if (audience.length) text = text.replace(/给谁看：[^\n]+/, `给谁看：${audience.map(item => item.name).join("、")}。${audience.map(item => item.line).join("")}`);
  const lines = linesOf(safe);
  if (!audience.length && !lines.length) return base;
  if (lines.length) text = text.replace("按这个类型写成可拍的分镜脚本。", `${lines.join("\n")}\n按这个类型写成可拍的分镜脚本。`);
  return { text, error: null };
}
