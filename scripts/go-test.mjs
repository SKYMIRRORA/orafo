import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { envPath, readLocalEnv } from "./init-local-env.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const compose = ["compose", "-p", "orafo-v1", "-f", path.join(root, "deploy", "compose.dev.yaml"), "--env-file", envPath];

function psql(sql) {
  return spawnSync("docker", [...compose, "exec", "-T", "postgres", "psql", "-U", "orafo", "-d", "orafo", "-tAc", sql], { encoding: "utf8", stdio: "pipe" });
}

function main() {
  if (!existsSync(envPath)) {
    console.error("[go-test] 没有找到 backend/.env.local，请先运行 npm run dev。");
    return 1;
  }
  const exists = psql("SELECT 1 FROM pg_database WHERE datname='orafo_gotest'");
  if (exists.status !== 0) {
    console.error("[go-test] 连不上 orafo-v1 的 PostgreSQL，请先启动 Docker Desktop 并运行 npm run dev。");
    return 1;
  }
  if (exists.stdout.trim() !== "1" && psql("CREATE DATABASE orafo_gotest").status !== 0) {
    console.error("[go-test] 无法创建测试数据库 orafo_gotest。");
    return 1;
  }
  const password = encodeURIComponent(readLocalEnv().POSTGRES_PASSWORD ?? "");
  const env = { ...process.env, ORAFO_TEST_DATABASE_URL: `postgres://orafo:${password}@127.0.0.1:55432/orafo_gotest?sslmode=disable` };
  const result = spawnSync("go", ["test", ...process.argv.slice(2)], { cwd: path.join(root, "backend"), env, stdio: "inherit" });
  if (result.error) {
    console.error("[go-test] 无法运行 go test，请确认 Go 已安装并在 PATH 中。");
    return 1;
  }
  return result.status ?? 1;
}

process.exitCode = main();
