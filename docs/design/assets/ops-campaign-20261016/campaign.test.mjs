import assert from "node:assert/strict";
import "./campaign.js";

const { buildPack, gateCopy, resolveScene } = globalThis.OrafoCampaign;

const page = {
  kicker: "短剧 · 三十秒",
  title: "一句想法，开成六个镜头",
  lede: "每镜五秒。你改其中一镜，其余五镜留在原处。",
  cta: "开一条三十秒的",
  close: "三十秒，六个镜头，每镜五秒。"
};

assert.deepEqual(resolveScene(""), { id: "story30", fallback: false });
assert.deepEqual(resolveScene("poster"), { id: "poster", fallback: false });
assert.deepEqual(resolveScene("ecommerce"), { id: "story30", fallback: true });

assert.equal(gateCopy("一句想法，开成六个镜头").ok, true);
assert.equal(gateCopy("从分镜到成片，全搞定").ok, false);
assert.equal(gateCopy("从分镜到成片，全搞定").hits[0].fact, "成片导出");
assert.equal(gateCopy("可灵也能做").hits[0].fact, "模型不在价目");
assert.equal(gateCopy("Seedance 2.5 已经接上").ok, false);
assert.equal(gateCopy("澄怀每月 110 元").hits[0].fact, "只在价目页");
assert.equal(gateCopy("Seedance 2.0 五秒 480P").ok, true);

assert.equal(buildPack({ passed: false, scene: "story30", page, momentTitle: "六个镜头，改一镜" }), null);
assert.equal(buildPack({ passed: true, scene: "story30", page, momentTitle: "这是一句超过十四个字的朋友圈标题" }), null);
assert.equal(buildPack({ passed: true, scene: "story30", page, momentTitle: "可灵来了" }), null);

const pack = buildPack({
  passed: true,
  scene: "story30",
  page,
  momentTitle: "六个镜头，改一镜",
  extraRejected: [{ text: "可灵也能做", fact: "模型不在价目" }]
});
assert.equal(pack.factBook, "2026-10-16");
assert.equal(pack.link, "/lp/qiaodong?c=camp_qiaodong&s=story30&cr=wx_moments_01");
assert.equal(JSON.stringify(pack.page).includes("全搞定"), false);
assert.equal(JSON.stringify(pack.page).includes("可灵"), false);
assert.equal(pack.rejected.some((item) => item.text.includes("全搞定")), true);
assert.equal(pack.rejected.some((item) => item.fact === "模型不在价目"), true);
assert.equal(pack.rows[2].status, "扩批");

console.log("campaign ok");
