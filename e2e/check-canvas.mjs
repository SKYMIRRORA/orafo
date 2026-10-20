import { chromium } from "@playwright/test";

const base = process.env.ORAFO_E2E_URL ?? "http://localhost:5174";
const out = "e2e/test-results";
const browser = await chromium.launch({ channel: "msedge" });
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
page.on("console", (m) => { if (m.type() === "error") console.log("console error:", m.text().slice(0, 300)); });
page.on("response", (r) => { if (r.url().includes("/api/v1/") && r.status() >= 400) console.log("api", r.status(), r.request().method(), r.url().replace(base, "")); });

await page.goto(base);
await page.waitForSelector(".auth-card, .dashboard", { timeout: 30000 });
if (await page.locator(".auth-card h1", { hasText: "登录" }).count()) {
  await page.getByLabel("名称").fill("测试工作室");
  await page.getByLabel("密码", { exact: true }).fill("orafo-test-pass");
  await page.getByRole("button", { name: "登录" }).click();
}
await page.waitForSelector(".dashboard", { timeout: 30000 });

await page.getByRole("button", { name: "新建创作" }).first().click();
await page.getByPlaceholder("给你的下一部作品取个名字").fill("雨夜送信");
await page.getByPlaceholder(/画面里有谁/).fill("快递员在雨夜送一封没有地址的信");
await page.getByRole("button", { name: /进入创作工作台/ }).click();
await page.waitForSelector("article.free-node", { timeout: 30000 });
const projectId = await page.evaluate(() => location.hash.replace("#editor/", ""));
const read = () => page.$$eval("article.free-node", (els) => els.map((e) => ({ id: e.dataset.node, kind: [...e.classList].find((c) => c.startsWith("graph-") && c !== "graph-node"), left: parseFloat(e.style.left), top: parseFloat(e.style.top) })));
const before = await read();
console.log("project", projectId, "cards", before.length, JSON.stringify(before.map((n) => n.kind)));
await page.screenshot({ path: `${out}/canvas-created.png` });

const shot = page.locator("article.graph-shot").first();
const shotId = await shot.getAttribute("data-node");
const box = await shot.boundingBox();
await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
await page.mouse.down();
await page.mouse.move(box.x + box.width / 2 + 200, box.y + box.height / 2 + 40, { steps: 12 });
await page.mouse.up();
const moved = (await read()).find((n) => n.id === shotId);
console.log("moved in UI", JSON.stringify(moved));
await page.waitForTimeout(2500);

await page.reload();
await page.waitForSelector("article.free-node", { timeout: 30000 });
const after = (await read()).find((n) => n.id === shotId);
console.log("after reload", JSON.stringify(after));
const snap = await page.evaluate(async (id) => (await fetch(`/api/v1/projects/${id}`)).json(), projectId);
const item = snap.boardItems.find((b) => b.entityId === shotId);
console.log("server", JSON.stringify({ entities: snap.entities.length, boardItems: snap.boardItems.length, relations: snap.relations.length, brief: { goal: snap.brief.goal, style: snap.brief.style, ratio: snap.brief.aspectRatio }, item: { x: item?.x, y: item?.y, revision: item?.revision } }));
await page.screenshot({ path: `${out}/canvas-reloaded.png` });
await browser.close();
