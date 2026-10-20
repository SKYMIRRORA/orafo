import { chromium } from "@playwright/test";

const base = process.env.ORAFO_E2E_URL ?? "http://localhost:5174";
const out = process.env.ORAFO_E2E_OUT ?? "e2e/test-results";
const browser = await chromium.launch({ channel: "msedge" });
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
await page.goto(base);
await page.waitForSelector(".auth-card, .dashboard", { timeout: 30000 });
await page.screenshot({ path: `${out}/auth-first.png` });
const heading = await page.locator(".auth-card h1").textContent().catch(() => null);
console.log("first screen:", heading ?? "dashboard");
if (heading === "创建本机账号") {
  await page.getByLabel("名称").fill("测试工作室");
  await page.getByLabel("密码", { exact: true }).fill("orafo-test-pass");
  await page.getByLabel("再输一次密码").fill("orafo-test-pass");
  await page.getByRole("button", { name: "创建并进入" }).click();
} else if (heading === "登录") {
  await page.getByLabel("名称").fill("测试工作室");
  await page.getByLabel("密码", { exact: true }).fill("orafo-test-pass");
  await page.getByRole("button", { name: "登录" }).click();
}
await page.waitForSelector(".dashboard", { timeout: 30000 });
await page.reload();
await page.waitForSelector(".dashboard, .auth-card", { timeout: 30000 });
console.log("after reload:", (await page.locator(".auth-card").count()) ? "auth screen" : "dashboard");
await page.screenshot({ path: `${out}/auth-after.png` });
await browser.close();
