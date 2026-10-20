export const FACT_PACK_DATE = "2026-10-16";

export type FactVisibility = "public" | "price" | "blocked";
export type SceneId = "story30" | "poster" | "film90" | "video4";
export type CampaignView = "visit" | "price" | "desk";

export type Fact = { id: string; text: string; visibility: FactVisibility };

export const FACTS: Fact[] = [
  { id: "story30", text: "短剧 30 秒是 6 镜，每镜 5 秒", visibility: "public" },
  { id: "story60", text: "短剧 60 秒是 12 镜，每镜 5 秒", visibility: "public" },
  { id: "film90", text: "电影短片 90 秒是 15 镜，每镜 6 秒", visibility: "public" },
  { id: "video4", text: "点名视频时是 4 镜，每镜 4 秒", visibility: "public" },
  { id: "poster", text: "广告静帧说一张，会出一张图。四张、六张、九张只写方案", visibility: "public" },
  { id: "edit-one", text: "改一个镜头的描述，不改写其余空镜头", visibility: "public" },
  { id: "trial", text: "体验积分 3,000，到账 7 天。够 1 段 Seedance 2.0 五秒 480P，或 120 张 image-01", visibility: "public" },
  { id: "daily", text: "每日 25 积分，等于 1 张 image-01，不够 1 秒 H3", visibility: "public" },
  { id: "chenghuai", text: "澄怀每月 110 元、100,000 积分；约 43 段五秒 480P，或 4,000 张 image-01。两列不能相加", visibility: "price" },
  { id: "tiers", text: "遗世 220、御风 660、凌虚 1,320、羽化 2,640 元/月", visibility: "price" },
  { id: "export-mp4", text: "成片 MP4 导出", visibility: "blocked" },
  { id: "payment", text: "付款开通", visibility: "blocked" },
  { id: "social-proof", text: "用户数、好评、都在用", visibility: "blocked" },
  { id: "second-price", text: "0.46 元/秒、年卡深折", visibility: "blocked" },
  { id: "promo-count", text: "187 段", visibility: "blocked" },
];

export const PRICED_MODELS = ["image-01", "Seedance 2.0"] as const;

const TIERS = [
  { name: "遗世", credits: "200,000 积分", price: "220 元/月" },
  { name: "御风", credits: "600,000 积分", price: "660 元/月" },
  { name: "凌虚", credits: "1,200,000 积分", price: "1,320 元/月" },
  { name: "羽化", credits: "2,400,000 积分", price: "2,640 元/月" },
];

export type SceneCopy = {
  id: SceneId;
  kicker: string;
  title: string;
  lede: string;
  cta: string;
  close: string;
  mid: string;
  midBody: string;
  frames: number;
  frameNote: string;
};

export const SCENES: Record<SceneId, SceneCopy> = {
  story30: {
    id: "story30",
    kicker: "短剧 · 三十秒",
    title: "一句想法，开成六个镜头",
    lede: "每镜五秒。你改其中一镜，其余五镜留在原处。",
    cta: "开一条三十秒的",
    close: "三十秒，六个镜头，每镜五秒。",
    mid: "六个镜头排开",
    midBody: "画面描述先空着，等你写。",
    frames: 6,
    frameNote: "分镜格只说明结构，不是成片。",
  },
  poster: {
    id: "poster",
    kicker: "广告 · 静帧",
    title: "一句卖点，先做一张主图",
    lede: "一张会直接出图。要四张、六张或九张时，先给你方案。",
    cta: "做一张主图",
    close: "先做一张主图。",
    mid: "一张主图",
    midBody: "四张、六张、九张停在方案，不自动出图。",
    frames: 1,
    frameNote: "4:5 试样。正式页换成已采用的静帧。",
  },
  film90: {
    id: "film90",
    kicker: "电影 · 九十秒",
    title: "一句故事，拆成十五个镜头",
    lede: "每镜六秒。你改其中一镜，其余镜头留在原处。",
    cta: "开一条九十秒的",
    close: "九十秒，十五个镜头，每镜六秒。",
    mid: "十五个镜头排开",
    midBody: "镜头按顺序排开，画面描述先空着。",
    frames: 15,
    frameNote: "分镜格只说明结构，不是成片。",
  },
  video4: {
    id: "video4",
    kicker: "视频 · 四镜",
    title: "四个镜头，每镜四秒",
    lede: "每镜四秒。你改其中一镜，其余三镜留在原处。",
    cta: "开四个镜头",
    close: "四个镜头，每镜四秒。",
    mid: "四个镜头排开",
    midBody: "每镜四秒，描述可以逐镜改。",
    frames: 4,
    frameNote: "分镜格只说明结构，不是成片。",
  },
};

const SCENE_IDS = new Set<SceneId>(["story30", "poster", "film90", "video4"]);

const BLOCKS: { pattern: RegExp; factId: string; reason?: string }[] = [
  { pattern: /从分镜到成片|全搞定/, factId: "export-mp4" },
  { pattern: /立即开通|开通会员/, factId: "payment" },
  { pattern: /专业创作者都在用|样样都赢/, factId: "social-proof" },
  { pattern: /0\.46|元\/秒/, factId: "second-price" },
  { pattern: /187\s*段|187段/, factId: "promo-count" },
  { pattern: /110\s*元|43\s*段|4,?000\s*张/, factId: "chenghuai", reason: "已拒绝。这句话只能出现在价目页。" },
];

const UNPRICED_MODEL = /MiniMax|doubao|seedream|qwen|可灵|即梦/i;

export function countCopy(value: string): number {
  return Array.from(value).length;
}

export function resolveScene(value: string | null | undefined): SceneId {
  return value && SCENE_IDS.has(value as SceneId) ? value as SceneId : "story30";
}

export function resolveView(value: string | null | undefined): CampaignView {
  return value === "price" || value === "desk" ? value : "visit";
}

export function readCampaignRequest(pathname: string, search: string): { scene: SceneId; view: CampaignView; campaignId: string; creativeId: string } {
  const params = new URLSearchParams(search);
  const slug = pathname.split("/").filter(Boolean).at(-1);
  return {
    scene: resolveScene(params.get("s") || (slug && slug !== "lp" ? slug : null)),
    view: resolveView(params.get("view")),
    campaignId: params.get("c") ?? "",
    creativeId: params.get("cr") ?? "",
  };
}

export function publicFacts(): Fact[] {
  return FACTS.filter((fact) => fact.visibility === "public");
}

export function landingVisibleText(scene: SceneId): string {
  const copy = SCENES[scene];
  const facts = publicFacts().filter((fact) => fact.id === "trial" || fact.id === scene || fact.id === "edit-one" || (scene === "poster" && fact.id === "poster"));
  return [copy.kicker, copy.title, copy.lede, copy.cta, copy.close, copy.mid, copy.midBody, copy.frameNote, ...facts.map((fact) => fact.text)].join("\n");
}

export function priceVisibleText(): string {
  const priced = FACTS.filter((fact) => fact.visibility === "price" || fact.id === "daily" || fact.id === "trial");
  return ["先用体验积分做一条", ...priced.map((fact) => fact.text), ...TIERS.map((tier) => `${tier.name} ${tier.credits} ${tier.price}`)].join("\n");
}

export function judgeSlot(text: string): { ok: true } | { ok: false; factId: string; reason: string } {
  const hit = BLOCKS.find((block) => block.pattern.test(text));
  if (hit) {
    const fact = FACTS.find((item) => item.id === hit.factId);
    return { ok: false, factId: hit.factId, reason: hit.reason ?? `已拒绝。用到了不可宣传事实「${fact?.text ?? hit.factId}」。` };
  }
  if (UNPRICED_MODEL.test(text)) return { ok: false, factId: "models", reason: "已拒绝。这个模型没有写进可宣传价目。" };
  return { ok: true };
}

export type MaterialChannel = "wechat" | "douyin" | "xiaohongshu";

export function judgeMaterial(input: { channel: MaterialChannel; copy: string; textInSafeZone?: boolean }): { status: "试样" | "溢出"; count: number; limit: number } {
  const limit = input.channel === "wechat" ? 14 : input.channel === "xiaohongshu" ? 20 : 0;
  const count = countCopy(input.copy.trim());
  if (input.channel === "douyin") return { status: input.textInSafeZone ? "溢出" : "试样", count, limit: 0 };
  return { status: count === 0 || count > limit ? "溢出" : "试样", count, limit };
}

export type ReleasePack = {
  ready: boolean;
  pageTitle: string;
  rows: { channel: string; copy: string; status: string }[];
  rejected: { text: string; reason: string }[];
  note: string;
};

export function buildReleasePack(input: {
  scene: SceneId;
  claim: string;
  wechatTitle: string;
  douyinSafeZone: boolean;
  samplePassed: boolean;
}): ReleasePack {
  const scene = SCENES[input.scene];
  const claim = judgeSlot(input.claim);
  const pageClaim = claim.ok ? input.claim.trim() || scene.title : scene.title;
  const rejected = claim.ok ? [] : [{ text: input.claim, reason: claim.reason }];
  const wechat = judgeMaterial({ channel: "wechat", copy: input.wechatTitle });
  const douyin = judgeMaterial({ channel: "douyin", copy: "前 3 秒是镜头", textInSafeZone: input.douyinSafeZone });
  const samplesClear = wechat.status === "试样" && douyin.status === "试样" && claim.ok;
  const expanded = input.samplePassed && samplesClear;
  const xiaohongshu = judgeMaterial({ channel: "xiaohongshu", copy: "桥洞里点起一盏灯" });
  const rows = [
    { channel: "微信朋友圈 1:1", copy: input.wechatTitle.trim() || "（空）", status: wechat.status },
    { channel: "抖音 9:16", copy: douyin.status === "溢出" ? "字进入上下 12% 安全区" : "前 3 秒是镜头", status: douyin.status },
    { channel: "小红书 3:4", copy: "桥洞里点起一盏灯", status: expanded && xiaohongshu.status === "试样" ? "扩批" : "待扩批" },
  ];
  const ready = expanded;
  return {
    ready,
    pageTitle: pageClaim,
    rows,
    rejected,
    note: !samplesClear
      ? wechat.status === "溢出"
        ? "朋友圈标题超出 14 字，发布包不能生成。"
        : douyin.status === "溢出"
          ? "抖音安全区里有字，发布包不能生成。"
          : "主张用了不可宣传的事实，发布包不能生成。"
      : ready
        ? "发布包含这一页、两条试样和拒绝记录。小红书可以扩批。投放仍在渠道后台。"
        : "发布包还没有生成。",
  };
}

export function priceTiers() {
  return TIERS;
}

export function releaseDocument(pack: ReleasePack, scene: SceneId) {
  if (!pack.ready) return null;
  const page = SCENES[scene];
  return {
    factBook: FACT_PACK_DATE,
    campaignId: "camp_qiaodong",
    scene,
    page: { kicker: page.kicker, title: pack.pageTitle, lede: page.lede, cta: page.cta, close: page.close },
    rows: pack.rows,
    link: `/lp/qiaodong?c=camp_qiaodong&s=${scene}&cr=wx_moments_01`,
    rejected: pack.rejected,
  };
}

export function studioEntry(scene: SceneId): { mode: "agent" | "image" | "video"; duration: 30 | 90 } {
  if (scene === "poster") return { mode: "image", duration: 30 };
  if (scene === "video4") return { mode: "video", duration: 30 };
  if (scene === "film90") return { mode: "agent", duration: 90 };
  return { mode: "agent", duration: 30 };
}

const ENTRY_KEY = "orafo.campaign.entry";

export function rememberCampaignEntry(scene: SceneId) {
  try {
    sessionStorage.setItem(ENTRY_KEY, JSON.stringify(studioEntry(scene)));
  } catch {
    /* the studio still opens on its own defaults */
  }
}

export function takeCampaignEntry(): { mode: "agent" | "image" | "video"; duration: 30 | 90 } | null {
  try {
    const raw = sessionStorage.getItem(ENTRY_KEY);
    if (!raw) return null;
    sessionStorage.removeItem(ENTRY_KEY);
    const parsed = JSON.parse(raw) as { mode?: unknown; duration?: unknown };
    if (parsed.mode !== "agent" && parsed.mode !== "image" && parsed.mode !== "video") return null;
    return { mode: parsed.mode, duration: parsed.duration === 90 ? 90 : 30 };
  } catch {
    return null;
  }
}
