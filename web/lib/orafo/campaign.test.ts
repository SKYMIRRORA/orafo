import { describe, expect, it } from "vitest";
import { buildReleasePack, countCopy, judgeMaterial, judgeSlot, landingVisibleText, priceVisibleText, readCampaignRequest, releaseDocument, resolveScene } from "./campaign";

describe("campaign fact pack", () => {
  it("opens a short-drama address on one claim and one button", () => {
    const text = landingVisibleText("story30");
    expect(text).toContain("一句想法，开成六个镜头");
    expect(text).toContain("开一条三十秒的");
    expect(text).not.toContain("做一张主图");
    expect(text).not.toContain("开通");
    expect(text).not.toContain("43 段");
  });

  it("keeps a finished-film slogan out of the release pack and names the blocked fact", () => {
    const pack = buildReleasePack({ scene: "story30", claim: "从分镜到成片，全搞定", wechatTitle: "六个镜头，改一镜", douyinSafeZone: false, samplePassed: true });
    expect(pack.ready).toBe(false);
    expect(pack.pageTitle).toBe("一句想法，开成六个镜头");
    expect(JSON.stringify(pack.rows)).not.toContain("从分镜到成片");
    expect(pack.rejected[0]?.reason).toContain("成片 MP4 导出");
  });

  it("marks a 15-character moment title as overflow and blocks the sample", () => {
    const title = "这是一句超过十四个字的朋友圈标题";
    expect(countCopy(title)).toBeGreaterThan(14);
    expect(countCopy("六个镜头，改一镜")).toBe(8);
    expect(countCopy(" 六个镜头 ")).toBe(6);
    expect(judgeMaterial({ channel: "wechat", copy: title }).status).toBe("溢出");
    const pack = buildReleasePack({ scene: "story30", claim: "一句想法，开成六个镜头", wechatTitle: title, douyinSafeZone: false, samplePassed: true });
    expect(pack.rows[0]?.status).toBe("溢出");
    expect(pack.ready).toBe(false);
    expect(pack.rows[2]?.status).toBe("待扩批");
  });

  it("marks Douyin copy inside the top and bottom safe zone as overflow", () => {
    expect(judgeMaterial({ channel: "douyin", copy: "前三秒", textInSafeZone: true }).status).toBe("溢出");
    const pack = buildReleasePack({ scene: "story30", claim: "一句想法，开成六个镜头", wechatTitle: "六个镜头，改一镜", douyinSafeZone: true, samplePassed: true });
    expect(pack.rows[1]?.status).toBe("溢出");
    expect(pack.ready).toBe(false);
  });

  it("states that the two price columns cannot be added, and keeps checkout off both pages", () => {
    const price = priceVisibleText();
    expect(price).toContain("43 段");
    expect(price).toContain("4,000 张");
    expect(price).toContain("不能相加");
    expect(price).not.toContain("立即开通");
    expect(landingVisibleText("poster")).not.toContain("开通");
    expect(landingVisibleText("story30")).not.toMatch(/MiniMax|doubao|seedream/i);
  });

  it("returns the default scene for an unknown address parameter", () => {
    expect(resolveScene("music")).toBe("story30");
    expect(readCampaignRequest("/lp/orafo", "?s=music&c=week&cr=1").scene).toBe("story30");
    expect(readCampaignRequest("/lp/film90", "").scene).toBe("film90");
  });

  it("releases the extra channel only after both sample rows pass", () => {
    const waiting = buildReleasePack({ scene: "story30", claim: "一句想法，开成六个镜头", wechatTitle: "六个镜头，改一镜", douyinSafeZone: false, samplePassed: false });
    expect(waiting.ready).toBe(false);
    expect(waiting.rows[2]?.status).toBe("待扩批");
    const ready = buildReleasePack({ scene: "story30", claim: "一句想法，开成六个镜头", wechatTitle: "六个镜头，改一镜", douyinSafeZone: false, samplePassed: true });
    expect(ready.ready).toBe(true);
    expect(ready.rows[2]?.status).toBe("扩批");
    expect(ready.note).toContain("渠道后台");
    const file = releaseDocument(ready, "story30");
    expect(file?.page.title).toBe("一句想法，开成六个镜头");
    expect(JSON.stringify(file)).not.toContain("从分镜到成片");
    const priced = buildReleasePack({ scene: "story30", claim: "大约 43 段", wechatTitle: "六个镜头，改一镜", douyinSafeZone: false, samplePassed: true });
    expect(priced.ready).toBe(false);
    expect(priced.pageTitle).not.toContain("43 段");
    expect(releaseDocument(priced, "story30")).toBeNull();
  });
});
