globalThis.OrafoCampaign = (() => {
const FACT_BOOK = "2026-10-16";
const DEFAULT_SCENE = "story30";
const SCENE_IDS = ["story30", "poster", "film90", "video4"];

const blocks = [
  { phrase: "从分镜到成片", fact: "成片导出" },
  { phrase: "全搞定", fact: "成片导出" },
  { phrase: "立即开通", fact: "付款开通" },
  { phrase: "开通会员", fact: "付款开通" },
  { phrase: "专业创作者都在用", fact: "没有来源" },
  { phrase: "样样都赢", fact: "没有来源" },
  { phrase: "0.46", fact: "秒价不在价目" },
  { phrase: "187段", fact: "段数不在价目" },
  { phrase: "187 段", fact: "段数不在价目" },
  { phrase: "可灵", fact: "模型不在价目" },
  { phrase: "Kling", fact: "模型不在价目" },
  { phrase: "Happy Horse", fact: "模型不在价目" },
  { phrase: "Seedance 2.5", fact: "模型不在价目" },
  { phrase: "110 元", fact: "只在价目页" },
  { phrase: "43 段", fact: "只在价目页" },
  { phrase: "4,000 张", fact: "只在价目页" },
  { phrase: "4000 张", fact: "只在价目页" }
];

function resolveScene(raw) {
  const id = String(raw ?? "").trim();
  if (SCENE_IDS.includes(id)) return { id, fallback: false };
  return { id: DEFAULT_SCENE, fallback: id.length > 0 };
}

function gateCopy(text) {
  const hits = blocks.filter((item) => String(text).includes(item.phrase));
  return { ok: hits.length === 0, hits };
}

function buildPack({ passed, scene, page, momentTitle, extraRejected = [] }) {
  const title = String(momentTitle ?? "").trim();
  const count = [...title].length;
  const publicText = [page.kicker, page.title, page.lede, page.cta, page.close, title].join("\n");
  const gate = gateCopy(publicText);
  if (!passed || !gate.ok || count < 1 || count > 14 || !SCENE_IDS.includes(scene)) return null;
  const rejected = [
    { text: "从分镜到成片，全搞定", fact: "成片导出" },
    ...extraRejected.filter((item) => item.text !== "从分镜到成片，全搞定")
  ];
  return {
    factBook: FACT_BOOK,
    campaignId: "camp_qiaodong",
    scene,
    page: {
      kicker: page.kicker,
      title: page.title,
      lede: page.lede,
      cta: page.cta,
      close: page.close
    },
    rows: [
      { channel: "微信朋友圈", ratio: "1:1", copy: title, status: "试样" },
      { channel: "抖音", ratio: "9:16", copy: "前 3 秒是桥洞里的灯", status: "试样" },
      { channel: "小红书", ratio: "3:4", copy: "桥洞里点起一盏灯", status: "扩批" }
    ],
    link: `/lp/qiaodong?c=camp_qiaodong&s=${scene}&cr=wx_moments_01`,
    rejected
  };
}

return { FACT_BOOK, DEFAULT_SCENE, SCENE_IDS, resolveScene, gateCopy, buildPack };
})();
