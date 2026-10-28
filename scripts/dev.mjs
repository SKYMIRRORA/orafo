import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import readline from "node:readline";
import { fileURLToPath } from "node:url";
import { checkDeploy } from "./check-deploy.mjs";
import { envPath, initLocalEnv, readLocalEnv } from "./init-local-env.mjs";
import { startMockProviders } from "./mock-providers.mjs";
import { readDevRuntimeController, startDevRuntimeController } from "./dev-runtime-controller.mjs";
import { isolateContactAuthTestEnv } from "./lib/contact-auth-config.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const backend = path.join(root, "backend");
const args = process.argv.slice(2);
const flag = (name) => {
  const index = args.indexOf(name);
  return index >= 0 ? args[index + 1] : undefined;
};
const profile = flag("--profile") ?? "dev";
const noWeb = args.includes("--no-web");
const compose = ["compose", "-p", "orafo-v1", "-f", path.join(root, "deploy", "compose.dev.yaml"), "--env-file", envPath];
const exe = process.platform === "win32" ? ".exe" : "";
const children = new Set();
let stopping = false;
let mockProviders;
let pinnedController;

function fail(message) {
  console.error(`\n[dev] ${message}`);
  process.exit(1);
}

function available(command, commandArgs) {
  return spawnSync(command, commandArgs, { stdio: "ignore" }).status === 0;
}

function docker(commandArgs, quiet = false) {
  return spawnSync("docker", [...compose, ...commandArgs], { encoding: "utf8", stdio: quiet ? "pipe" : "inherit" });
}

async function waitUntil(label, check, timeoutMs) {
  const started = Date.now();
  while (Date.now() - started < timeoutMs) {
    if (check()) return;
    await new Promise((resolve) => setTimeout(resolve, 2000));
  }
  fail(`${label} 在 ${Math.round(timeoutMs / 1000)} 秒内没有就绪，请查看 docker compose -p orafo-v1 logs。`);
}

function profileEnv(base) {
  const env = { ...base };
  env.ORAFO_PROFILE = profile;
  env.ORAFO_DEV_MEMBERSHIP_USER = "";
  if (profile !== "test") {
    if (profile === "dev") {
      try { const local = JSON.parse(readFileSync(path.join(root, ".local/deployment-login.json"), "utf8")); if (typeof local.name === "string") env.ORAFO_DEV_MEMBERSHIP_USER = local.name; } catch { /* First setup has no existing developer account yet. */ }
    }
    if (env.ORAFO_DEV_CAP_IMAGES == null || env.ORAFO_DEV_CAP_IMAGES === "") env.ORAFO_DEV_CAP_IMAGES = "80";
    return { env, webPort: 5173 };
  }
  env.DATABASE_URL = env.DATABASE_URL.replace(/\/orafo\?/, "/orafo_test?");
  env.ORAFO_DATA_DIR = path.join(backend, ".data", "test-assets");
  env.ORAFO_API_ADDR = "127.0.0.1:8791";
  env.TEMPORAL_NAMESPACE = "orafo-test";
  for (const key of Object.keys(env)) {
    if (/^ORAFO_(TEXT|IMAGE|VIDEO|TTS|ASR)_/.test(key)) env[key] = "";
  }
  env.ORAFO_IMAGE_ENDPOINT = "http://127.0.0.1:8799/v1/image_generation";
  env.ORAFO_IMAGE_MODEL = "image-01";
  env.ORAFO_IMAGE_API_KEY = "mock-key";
  env.ORAFO_IMAGE_PROTOCOL = "minimax";
  env.ORAFO_IMAGE_RESPONSE_FORMAT = "base64";
  env.ORAFO_IMAGE_EDIT_ENDPOINT = "http://127.0.0.1:8799/api/v3/images/generations";
  env.ORAFO_IMAGE_EDIT_MODEL = "doubao-seedream-5-0-pro-260628";
  env.ORAFO_IMAGE_EDIT_PROTOCOL = "seedream-5-pro";
  env.ORAFO_IMAGE_EDIT_API_KEY = "mock-key";
  env.ORAFO_TEXT_ENDPOINT = "http://127.0.0.1:8799/v1/chat/completions";
  env.ORAFO_TEXT_MODEL = "MiniMax-M3";
  env.ORAFO_TEXT_API_KEY = "mock-key";
  env.ORAFO_ALLOW_HTTP_PROVIDER = "true";
  env.ORAFO_DEV_CAP_IMAGES = "0";
  return { env, webPort: 5174 };
}

function pipeLines(name, stream, sink) {
  readline.createInterface({ input: stream }).on("line", (line) => sink.write(`[${name}] ${line}\n`));
}

function supervise(name, command, commandArgs, options, restart) {
  let restarts = 0;
  const launch = () => {
    const child = spawn(command, commandArgs, { ...options, stdio: ["ignore", "pipe", "pipe"], windowsHide: true });
    children.add(child);
    pipeLines(name, child.stdout, process.stdout);
    pipeLines(name, child.stderr, process.stderr);
    child.on("exit", (code) => {
      children.delete(child);
      if (stopping) return;
      if (restart && restarts < 30) {
        restarts += 1;
        console.error(`[dev] ${name} 退出（${code}），3 秒后重启（第 ${restarts} 次）`);
        setTimeout(launch, 3000);
      } else {
        console.error(`[dev] ${name} 已退出（${code}）`);
      }
    });
  };
  launch();
}

function shutdown(signal = "SIGTERM") {
  if (pinnedController) {
    try { pinnedController.requestStop(signal); }
    catch (error) { console.error(`[dev] 固定运行版本停止请求未保存：${error.message}`); process.exitCode = 1; }
    return;
  }
  if (stopping) return;
  stopping = true;
  console.log("\n[dev] 正在停止 API、worker 和前端；Docker 依赖保持运行。");
  for (const child of children) child.kill();
  void mockProviders?.close();
  setTimeout(() => process.exit(0), 3000).unref();
}

async function main() {
  // Only the documented dev/test profiles may select a runtime. Unknown or
  // incomplete flags must not bypass the fixed main-workbench controller.
  const profileIndex = args.indexOf("--profile");
  if (args.some(arg => arg.startsWith("--profile="))) fail("请使用 --profile dev 或 --profile test。");
  if (profileIndex >= 0 && (!args[profileIndex + 1] || args[profileIndex + 1].startsWith("--"))) fail("--profile 缺少值；仅支持 dev 或 test。");
  if (!["dev", "test"].includes(profile)) fail("不支持该运行档；仅支持 --profile dev 或 --profile test。");
  const controller = readDevRuntimeController({ root, profile, noWeb });
  if (controller) {
    pinnedController = startDevRuntimeController(controller);
    console.log("[dev] 使用已审固定运行版本；不会重新编译或启动旧源码。");
    const result = await pinnedController.closed;
    process.exitCode = result.code;
    return;
  }
  const [major, minor] = process.versions.node.split(".").map(Number);
  if (major < 22 || (major === 22 && minor < 13)) fail("需要 Node.js 22.13 或更高版本。");
  if (!available("go", ["version"])) fail("没有找到 Go，请安装 Go 1.26 并加入 PATH。");
  if (!available("docker", ["version", "--format", "{{.Server.Version}}"])) fail("Docker 没有运行，请先启动 Docker Desktop。");
  if (!available("ffmpeg", ["-version"])) fail("没有找到 FFmpeg，请安装后加入 PATH。");
  const deployErrors = checkDeploy(root);
  if (deployErrors.length) fail(deployErrors.join("\n"));

  const created = initLocalEnv();
  if (created.created) console.log(`[dev] 已生成 backend/.env.local，复制了 ${created.models} 个模型变量。`);
  else if (created.added.length) console.log(`[dev] 已把 ${created.added.length} 个示例缺项补进 backend/.env.local，未覆盖已有值。`);
  const { env, webPort } = profileEnv(readLocalEnv());
  const apiAddr = env.ORAFO_API_ADDR || "127.0.0.1:8790";
  mkdirSync(env.ORAFO_DATA_DIR, { recursive: true });

  if (docker(["up", "-d"]).status !== 0) fail("docker compose 启动失败。");
  await waitUntil("PostgreSQL", () => docker(["exec", "-T", "postgres", "pg_isready", "-U", "orafo", "-d", "orafo"], true).status === 0, 120000);
  if (profile === "test") {
    const exists = docker(["exec", "-T", "postgres", "psql", "-U", "orafo", "-d", "orafo", "-tAc", "SELECT 1 FROM pg_database WHERE datname='orafo_test'"], true);
    if (exists.stdout.trim() !== "1" && docker(["exec", "-T", "postgres", "psql", "-U", "orafo", "-d", "orafo", "-c", "CREATE DATABASE orafo_test"], true).status !== 0) {
      fail("无法创建测试数据库 orafo_test。");
    }
  }
  const namespace = env.TEMPORAL_NAMESPACE || "default";
  const temporal = (...rest) => docker(["exec", "-T", "temporal", "temporal", "operator", "namespace", ...rest, "--address", "127.0.0.1:7233"], true).status === 0;
  await waitUntil("Temporal", () => temporal("describe", "default"), 240000);
  if (!temporal("describe", namespace) && !temporal("create", namespace)) fail(`无法创建 Temporal 命名空间 ${namespace}。`);
  await waitUntil(`Temporal 命名空间 ${namespace}`, () => temporal("describe", namespace), 60000);

  const bin = path.join(backend, ".bin", profile);
  mkdirSync(bin, { recursive: true });
  console.log("[dev] 编译 Go API 与 worker …");
  const build = spawnSync("go", ["build", "-o", `${bin}${path.sep}`, "./cmd/api", "./cmd/worker", "./cmd/migrate"], { cwd: backend, stdio: "inherit" });
  if (build.status !== 0) fail("Go 编译失败。");

  if (profile === "test") {
    mockProviders = await startMockProviders({ port: 8799 });
    console.log(`[dev] 模拟供应商 ${mockProviders.url}`);
  }

  const processEnv = profile === 'test' ? isolateContactAuthTestEnv({ ...process.env, ...env }) : { ...process.env, ...env };
  console.log("[dev] 先执行数据库迁移 …");
  const migrate = spawnSync(path.join(bin, `migrate${exe}`), [], { cwd: backend, env: processEnv, stdio: "inherit" });
  if (migrate.status !== 0) fail("数据库迁移失败。");
  supervise("api", path.join(bin, `api${exe}`), [], { cwd: backend, env: processEnv }, true);
  supervise("worker", path.join(bin, `worker${exe}`), [], { cwd: backend, env: processEnv }, true);
  if (!noWeb) {
    const require = createRequire(path.join(root, "web", "package.json"));
    const vite = path.join(path.dirname(require.resolve("vite/package.json")), "bin", "vite.js");
    supervise("web", process.execPath, [vite, "--port", String(webPort), "--strictPort"], { cwd: path.join(root, "web"), env: { ...process.env, ORAFO_API_TARGET: `http://${apiAddr}`, ORAFO_DEV_HOST: env.ORAFO_DEV_HOST || process.env.ORAFO_DEV_HOST, ORAFO_DEV_AUTO_LOGIN: profile === 'test' ? 'false' : process.env.ORAFO_DEV_AUTO_LOGIN ?? 'true' } }, false);
  }
  console.log(`[dev] ${profile === "test" ? "测试档" : "开发档"}：${noWeb ? "" : `界面 http://localhost:${webPort} · `}接口 http://${apiAddr}/api/v1`);
}

process.on("SIGINT", () => shutdown("SIGINT"));
process.on("SIGTERM", () => shutdown("SIGTERM"));
main().catch((error) => fail(error instanceof Error ? error.message : String(error)));
