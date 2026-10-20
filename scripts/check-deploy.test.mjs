import test from "node:test";
import assert from "node:assert/strict";
import { checkComposeText, checkDeploy, checkMigrationNames } from "./check-deploy.mjs";

test("当前仓库的本机部署入口是完整的", () => {
  assert.deepEqual(checkDeploy(), []);
});

test("本机编排只放数据库和队列，镜像与端口固定", () => {
  const good = [
    "postgres:18.6-alpine@sha256:abc",
    "temporalio/auto-setup@sha256:def",
    "127.0.0.1:55432:5432",
    "127.0.0.1:7240:7233",
    "  postgres:",
    "  temporal:",
    "orafo-v1-postgres:/var/lib/postgresql",
  ].join("\n");
  assert.deepEqual(checkComposeText(good), []);
  assert.equal(checkComposeText(good + "\n  api:").length, 1);
  assert.ok(checkComposeText(good.replace("127.0.0.1:55432:5432", "0.0.0.0:55432:5432")).length > 0);
});

test("迁移文件名用三位编号，重复前缀可以，整名不行", () => {
  const names = Array.from({ length: 80 }, (_, index) => `${String(index + 1).padStart(3, "0")}_item.sql`);
  names.push("005_other.sql");
  assert.deepEqual(checkMigrationNames(names), []);
  assert.equal(checkMigrationNames([...names, "005_other.sql"]).length, 1);
  assert.equal(checkMigrationNames([...names, "5_bad.sql"]).length, 1);
});
