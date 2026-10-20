import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

export function checkComposeText(text) {
  const errors = [];
  if (!text.includes("postgres:18.6-alpine@sha256:")) errors.push("PostgreSQL 镜像没有固定到 18.6 的摘要。");
  if (!text.includes("temporalio/auto-setup@sha256:")) errors.push("Temporal 镜像没有固定摘要。");
  if (!text.includes("127.0.0.1:55432:5432")) errors.push("PostgreSQL 要只绑在 127.0.0.1:55432。");
  if (!text.includes("127.0.0.1:7240:7233")) errors.push("Temporal 要只绑在 127.0.0.1:7240。");
  if (text.includes("0.0.0.0:55432") || text.includes("0.0.0.0:7240")) errors.push("数据库或队列不要对所有网卡开放。");
  if (!/^  postgres:/m.test(text) || !/^  temporal:/m.test(text)) errors.push("本机编排需要 postgres 和 temporal 两个服务。");
  if (!text.includes("orafo-v1-postgres:/var/lib/postgresql")) errors.push("PostgreSQL 18 的数据卷要挂在 /var/lib/postgresql。");
  if (!/^  (api|worker|studio|nginx):/m.test(text)) return errors;
  errors.push("本机编排不负责 API、worker 或网页；那些进程由 npm run dev 在宿主启动。");
  return errors;
}

export function checkMigrationNames(names) {
  const errors = [];
  const seen = new Set();
  for (const name of names) {
    if (!/^\d{3}_[a-z0-9_]+\.sql$/.test(name)) errors.push(`迁移文件名不符合 001_name.sql：${name}`);
    if (seen.has(name)) errors.push(`迁移文件名重复：${name}`);
    seen.add(name);
  }
  if (names.length < 80) errors.push("迁移文件数量少得不正常，目录可能不是当前工程。");
  return errors;
}

export function checkDeploy(directory = root) {
  const errors = [];
  const composePath = path.join(directory, "deploy", "compose.dev.yaml");
  const migrationDir = path.join(directory, "backend", "migrations");
  if (!existsSync(composePath)) errors.push("缺少 deploy/compose.dev.yaml。");
  else errors.push(...checkComposeText(readFileSync(composePath, "utf8")));
  if (!existsSync(migrationDir)) errors.push("缺少 backend/migrations。");
  else errors.push(...checkMigrationNames(readdirSync(migrationDir).filter((name) => name.endsWith(".sql"))));
  if (!existsSync(path.join(directory, "deploy", "sandbox", "README.md"))) errors.push("缺少沙箱部署说明 deploy/sandbox/README.md。");
  return errors;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const errors = checkDeploy();
  if (errors.length) {
    console.error(errors.join("\n"));
    process.exit(1);
  }
  console.log("deploy ok");
}
