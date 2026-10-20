// Copies the "示例 ·" projects from the old 8089 studio into the local Go backend.
// The old studio is only read: login plus GET requests, never any write.
import { readFileSync } from "node:fs";
import path from "node:path";
import { createInterface } from "node:readline/promises";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const args = process.argv.slice(2);
const flag = (name, fallback) => {
  const index = args.indexOf(name);
  return index >= 0 ? args[index + 1] : fallback;
};
const dryRun = args.includes("--dry-run");
const sourceOrigin = flag("--source", "http://127.0.0.1:8089");
const targetOrigin = flag("--target", "http://127.0.0.1:8790");
const prefix = /^示例\s*·/;

function client(origin) {
  let cookie = "";
  let csrf = "";
  return {
    async request(method, pathname, body, headers = {}) {
      const init = { method, headers: { ...headers, ...(cookie ? { cookie } : {}), ...(csrf && method !== "GET" ? { "x-csrf-token": csrf } : {}) } };
      if (body instanceof FormData) init.body = body;
      else if (body !== undefined) {
        init.body = JSON.stringify(body);
        init.headers["content-type"] = "application/json";
      }
      const response = await fetch(`${origin}/api/v1${pathname}`, init);
      for (const value of response.headers.getSetCookie?.() ?? []) if (value.startsWith("orafo_session=")) cookie = value.split(";")[0];
      return response;
    },
    async login(name, password) {
      const response = await this.request("POST", "/auth/login", { name, password });
      if (!response.ok) throw new Error(`${origin} 登录失败（${response.status}）：${(await response.text()).slice(0, 200)}`);
      csrf = (await response.json()).csrfToken;
    },
  };
}

async function json(response, label) {
  if (!response.ok) throw new Error(`${label}（${response.status}）：${(await response.text()).slice(0, 300)}`);
  return response.json();
}

async function targetCredentials() {
  if (process.env.ORAFO_TARGET_NAME && process.env.ORAFO_TARGET_PASSWORD) return [process.env.ORAFO_TARGET_NAME, process.env.ORAFO_TARGET_PASSWORD];
  const rl = createInterface({ input: process.stdin, output: process.stdout });
  const name = await rl.question("本机 ORAFO 账号名称：");
  const password = await rl.question("密码：");
  rl.close();
  return [name.trim(), password];
}

async function main() {
const login = JSON.parse(readFileSync(path.join(root, ".local", "deployment-login.json"), "utf8"));
const source = client(sourceOrigin);
await source.login(login.name, login.password);
const page = await json(await source.request("GET", "/projects/page?status=active&sort=updated&limit=50"), "读取 8089 项目列表");
const samples = page.projects.filter((project) => prefix.test(project.name ?? ""));
console.log(`8089 上找到 ${samples.length} 个示例项目：`);
for (const project of samples) console.log(`  · ${project.name}（${project.kind}）`);
if (dryRun || !samples.length) return;

const target = client(targetOrigin);
const [name, password] = await targetCredentials();
await target.login(name, password);
const existing = new Set((await json(await target.request("GET", "/projects/page?status=active&sort=updated&limit=50"), "读取本机项目列表")).projects.map((project) => project.name));

for (const project of samples) {
  if (existing.has(project.name)) {
    console.log(`跳过（已存在同名项目）：${project.name}`);
    continue;
  }
  try {
    const archive = await source.request("GET", `/projects/${project.id}/export?format=zip`);
    if (!archive.ok) throw new Error(`导出失败（${archive.status}）`);
    const form = new FormData();
    form.append("file", new Blob([await archive.arrayBuffer()], { type: "application/zip" }), "project.zip");
    form.append("name", project.name);
    const result = await json(await target.request("POST", "/projects/import", form), "导入");
    console.log(`已迁入：${project.name} → ${result.project?.id ?? result.projectId ?? result.id ?? "（未返回编号）"}`);
  } catch (error) {
    console.log(`失败：${project.name}：${error instanceof Error ? error.message : error}`);
    process.exitCode = 1;
  }
}
}

await main().catch((error) => {
  console.error(error instanceof Error ? error.message : error);
  process.exitCode = 1;
});
