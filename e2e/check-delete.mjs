import { chromium } from "@playwright/test";

const base = "http://localhost:5174";
const browser = await chromium.launch({ channel: "msedge" });
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
await page.goto(base + "/#projects");
await page.waitForSelector(".auth-card, .dashboard");
if (await page.locator(".auth-card").count()) {
  await page.getByLabel("名称", { exact: true }).fill("测试工作室");
  await page.getByLabel("密码", { exact: true }).fill("orafo-test-pass");
  await page.getByRole("button", { name: "登录" }).click();
}
await page.locator(".project-card").first().locator(".project-open").click();
await page.waitForSelector("article.graph-shot");
const shots = page.locator("article.graph-shot");
console.log("shots", await shots.count());
const last = shots.last();
const id = await last.getAttribute("data-node");
const box = await last.boundingBox();
console.log("last shot", id, JSON.stringify(box));
await last.locator(".free-frame").click({ button: "right", position: { x: 12, y: 12 } });
const items = await page.getByRole("menuitem").evaluateAll((els) => els.map((e) => `${e.textContent}|disabled=${e.getAttribute("aria-disabled") ?? e.getAttribute("data-disabled")}`));
console.log("menu", JSON.stringify(items));
const del = page.getByRole("menuitem", { name: /删除/ });
console.log("delete box", JSON.stringify(await del.boundingBox()));
await del.click();
await page.waitForTimeout(800);
console.log("after mouse click: still there", await page.locator(`article.free-node[data-node="${id}"]`).count(), "menu open", await page.getByRole("menu").count());
if (await page.getByRole("menu").count()) {
  await del.focus();
  await page.keyboard.press("Enter");
  await page.waitForTimeout(800);
}
console.log("still there", await page.locator(`article.free-node[data-node="${id}"]`).count(), "menu open", await page.getByRole("menu").count());
await browser.close();
