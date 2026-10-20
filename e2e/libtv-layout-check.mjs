import { chromium } from "@playwright/test";
import { mkdir } from "node:fs/promises";

const out = "evidence/libtv-workspace-20261016";
await mkdir(out, { recursive: true });
const browser = await chromium.launch({ channel: "msedge" });
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
const notes = [];
page.on("pageerror", error => notes.push(`pageerror ${error.message}`));
await page.goto("http://localhost:5173/", { waitUntil: "networkidle" });
await page.screenshot({ path: `${out}/01-home.png` });
const login = await page.locator(".auth-card").count();
notes.push(`login ${login}`);
if (login) {
  await browser.close();
  console.log(notes.join("\n"));
  process.exit(2);
}
await page.getByRole("tab", { name: "图像", exact: true }).click();
await page.getByLabel("你的创作想法", { exact: true }).fill("一张冬夜车站的静物海报，只用于界面检查");
await page.getByRole("button", { name: "开始创作", exact: true }).click();
await page.getByRole("tab", { name: "故事板", exact: true }).waitFor();
await page.getByRole("complementary", { name: "创作助手" }).waitFor();
await page.getByRole("region", { name: "项目素材", exact: true }).waitFor();
const selected = await page.getByRole("tab", { name: "故事板", exact: true }).getAttribute("aria-selected");
notes.push(`dialogue selected ${selected}`);
const box = await page.evaluate(() => {
  const chat = document.querySelector(".workspace-assistant");
  const library = document.querySelector(".workspace-assets");
  const root = document.querySelector(".free-workspace");
  const chatBox = chat?.getBoundingClientRect();
  const libraryBox = library?.getBoundingClientRect();
  const rootBox = root?.getBoundingClientRect();
  return {
    root: rootBox && Math.round(rootBox.width),
    chat: chatBox && Math.round(chatBox.width),
    library: libraryBox && Math.round(libraryBox.width),
    chatLeft: chatBox && Math.round(chatBox.left),
    libraryLeft: libraryBox && Math.round(libraryBox.left),
  };
});
notes.push(JSON.stringify(box));
await page.screenshot({ path: `${out}/02-dialogue.png` });
await page.getByRole("tab", { name: "工作流", exact: true }).click();
await page.locator("article.graph-shot").first().waitFor();
await page.screenshot({ path: `${out}/03-workflow.png` });
const prompt = page.getByRole("region", { name: "当前节点描述" });
notes.push(`prompt ${await prompt.count()}`);
await page.getByRole("button", { name: "收起对话浮窗", exact: true }).click();
await page.screenshot({ path: `${out}/04-workflow-collapsed.png` });
notes.push(`float hidden ${await page.getByRole("complementary", { name: "创作助手" }).count()}`);
await page.setViewportSize({ width: 390, height: 844 });
await page.getByRole("button", { name: "故事板", exact: true }).click();
await page.screenshot({ path: `${out}/05-mobile-chat.png` });
await page.getByRole("button", { name: "故事板项目素材", exact: true }).click();
await page.screenshot({ path: `${out}/06-mobile-assets.png` });
await browser.close();
console.log(notes.join("\n"));
