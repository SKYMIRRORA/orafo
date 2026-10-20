import { chromium } from "@playwright/test";

const base = process.env.ORAFO_E2E_URL ?? "http://localhost:5174";
const out = "e2e/test-results";
const browser = await chromium.launch({ channel: "msedge" });
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.on("response", (r) => { if (r.url().includes("/api/v1/") && r.status() >= 400 && !r.url().endsWith("/auth/session")) console.log("api", r.status(), r.request().method(), r.url().replace(base, "")); });
await page.goto(`${base}/#projects`);
await page.waitForSelector(".auth-card, .dashboard", { timeout: 30000 });
if (await page.locator(".auth-card h1", { hasText: "登录" }).count()) {
  await page.getByLabel("名称").fill("测试工作室");
  await page.getByLabel("密码", { exact: true }).fill("orafo-test-pass");
  await page.getByRole("button", { name: "登录" }).click();
}
await page.waitForSelector(".project-card", { timeout: 30000 });
await page.waitForTimeout(1500);
const titles = await page.$$eval(".project-card h3", (els) => els.map((e) => e.textContent));
console.log("projects:", JSON.stringify(titles));
await page.screenshot({ path: `${out}/projects.png` });
await page.locator(".project-card", { hasText: "雾岛春日短片" }).locator(".project-open").click();
await page.waitForSelector("article.free-node", { timeout: 30000 });
await page.waitForTimeout(2500);
const cards = await page.$$eval("article.free-node", (els) => els.map((e) => ({ kind: [...e.classList].find((c) => c.startsWith("graph-") && c !== "graph-node"), img: !!e.querySelector("img[src*='/api/v1/assets/']") })));
console.log("cards:", cards.length, "with adopted image:", cards.filter((c) => c.img).length);
const broken = await page.$$eval("img[src*='/api/v1/assets/']", (els) => els.filter((e) => !e.complete || e.naturalWidth === 0).length);
console.log("broken images:", broken);
await page.screenshot({ path: `${out}/sample-open.png` });
await browser.close();
