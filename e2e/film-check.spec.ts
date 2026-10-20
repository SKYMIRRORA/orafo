import { expect, test, type Page, type Request } from "@playwright/test";
import { resetMock, signIn } from "./helpers";

const PROMPTS = ["模拟画面1", "模拟画面2", "模拟画面3", "模拟画面4", "模拟画面5", "模拟画面6"];

test("短剧时间线校验列出缺首帧，点条目定位镜头，不请求成片渲染", async ({ page }) => {
  const hits: string[] = [];
  page.on("request", (request) => note(hits, request));
  await resetMock();
  await signIn(page);
  await expect(page.getByLabel("你的创作想法")).toBeVisible();
  await page.getByLabel("你的创作想法").fill(`做一条30秒桥洞短剧 ${Date.now()}`);
  await expect(page.getByText("将开始30 秒短剧")).toBeVisible();
  await page.getByRole("button", { name: "开始创作" }).click();
  await page.getByRole("tab", { name: "工作流", exact: true }).click();
  await page.waitForSelector("article.graph-shot", { timeout: 60_000 });
  await expect.poll(async () => {
    const texts = await page.locator("article.graph-shot").allInnerTexts();
    return PROMPTS.filter((prompt) => texts.some((text) => text.includes(prompt))).length;
  }, { timeout: 90_000 }).toBe(6);

  await page.getByRole("button", { name: "预览", exact: true }).click();
  const timeline = page.getByRole("region", { name: "时间线" });
  await expect(timeline.getByRole("button", { name: "校验", exact: true })).toBeEnabled();
  await timeline.getByRole("button", { name: "校验", exact: true }).click();
  await expect(timeline.getByRole("status")).toHaveText(/\d+ 处需要补上/);
  const missing = timeline.getByRole("region", { name: "短剧校验" }).getByRole("button", { name: /缺首帧/ });
  await expect(missing.first()).toBeVisible();

  const count = await missing.count();
  let located = false;
  for (let index = 0; index < count; index += 1) {
    const label = ((await missing.nth(index).innerText()) || "").replace(/\s*缺首帧\s*$/, "").trim();
    const node = page.locator("article.graph-shot.is-timeline, article.graph-shot").filter({ hasText: label });
    if (!(await node.count())) continue;
    await missing.nth(index).click();
    await expect(node.first()).toHaveClass(/is-timeline/);
    located = true;
    break;
  }
  expect(located).toBe(true);

  await timeline.getByRole("button", { name: "导出", exact: true }).click();
  await expect(timeline.getByRole("status")).toHaveText(/\d+ 处需要补上/);
  expect(hits.filter((item) => item.includes("/render") || item.includes("/exports"))).toEqual([]);
});

function note(hits: string[], request: Request) {
  let path = "";
  try {
    path = new URL(request.url()).pathname;
  } catch {
    return;
  }
  if (request.method() === "POST" && (path.includes("/render") || path.endsWith("/exports"))) hits.push(`${request.method()} ${path}`);
}
