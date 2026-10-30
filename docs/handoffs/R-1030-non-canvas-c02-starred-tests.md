# C-02 starred skills：测试等价物 + 私有库 mig 153 手写步骤

分支：`fix/backend-module-defects-followup-2026-10-30`  
范围：NON-CANVAS；**不**改 migrations 153/154/155 编号或内容；**不**对共享库执行 migrate；**不** push/PR；不碰 canvas / G-04 / Decision / payment / deepseek-harness。

## 1. 集成 / API 测试骨架 — 已有等价物，不重复新增

任务要求：无 `DATABASE_URL` / `ORAFO_TEST_DATABASE_URL` 时 Skip；有测试库时覆盖 CAS + list。仓库内**已有等价覆盖**，本切片**不**再复制一份同路径用例。

| 层 | 路径 | 覆盖 | Skip 条件 |
|----|------|------|-----------|
| PG 集成（CAS + list） | `backend/internal/data/starred_skills_preferences_compat_pg_test.go` → `TestStarredSkillPreferencesPGOlderClientPreservesStars` | 写入 `starredSkillIds`；旧客户端**省略**字段时 CAS omit-preserve；显式 `[]` 清空；返回 list | 经 `controlsPGOwner` → `testStore`：未设 `ORAFO_TEST_DATABASE_URL` 则 `t.Skip`（仓库惯例；不读生产 `DATABASE_URL`） |
| 单元 normalize | `backend/internal/data/account_controls_test.go` → `TestNormalizeStarredSkillIds` | 非法 id / 去重 / 上限 | 无 DB，常跑 |
| HTTP 偏好 CAS（通用） | `backend/internal/httpapi/account_controls_http_test.go` → `TestAccountControlsHTTPPGPreferencesCASBodyAndScope` | GET/PUT `/api/v1/account/preferences` revision CAS、冲突、跨身份 | `controlsHTTPSession` → `testAPI` → 同测试库 Skip 链 |
| OpenAPI 契约字段 | `backend/internal/httpapi/supplemental_api_openapi.go`（`starredSkillIds` on preference values） | schema 已声明 | 无 DB |
| FE | `web/lib/orafo/starred-skills-preferences.test.ts`、`web/lib/orafo/use-starred-skill-ids.test.ts` | 偏好 DTO / hook / legacy page migrate | vitest，无 PG |

**未重复新增的原因：** data 层 PG 测试已是「有测试库 → CAS + list」的集成骨架；HTTP 层已有 preferences CAS 骨架（字段级 starring 走同一 SaveAccountPreferences omit-preserve）。再写一份同断言会重复维护。

**本机无测试库时预期：**  
`go test ./internal/data/ -run TestStarredSkillPreferencesPGOlderClientPreservesStars` → **Skip**（需 `ORAFO_TEST_DATABASE_URL`）。  
`TestNormalizeStarredSkillIds` → **Pass**（无 DB）。

## 2. 私有 DB 上跑 mig 153（手写步骤 — 未在本机执行）

仅对**你自己的私有** Postgres（`DATABASE_URL` 指向个人实例）。**禁止**对共享/staging/生产库执行。

迁移文件（勿改）：`backend/migrations/153_account_starred_skill_ids.sql`  
内容要点：`account_preferences` 增加 `starred_skill_ids jsonb NOT NULL DEFAULT '[]'` + array check。

### PowerShell（Windows，本机 orafo 根）

```powershell
# 1) 确认指向私有库（示例；换成你的私有 DSN，不要用共享库）
$env:DATABASE_URL = "postgres://USER:PASS@127.0.0.1:5432/orafo_private?sslmode=disable"

# 2) 可选：显式迁移目录（默认 cmd/migrate 会落到 backend/migrations）
# $env:ORAFO_MIGRATIONS_DIR = "$PWD\backend\migrations"

# 3) 只升你的私有库（二选一）
npm run db:migrate
# 或：
cd backend; go run ./cmd/migrate

# 4) 私有库验列（psql 或任意客户端）
# \d account_preferences
# 应见 starred_skill_ids jsonb
```

### bash

```bash
export DATABASE_URL='postgres://USER:PASS@127.0.0.1:5432/orafo_private?sslmode=disable'
# export ORAFO_MIGRATIONS_DIR="$PWD/backend/migrations"
npm run db:migrate
# 或： (cd backend && go run ./cmd/migrate)
```

### 跑 PG 集成测试（隔离 schema，仍要测试 DSN）

```powershell
$env:ORAFO_TEST_DATABASE_URL = "postgres://USER:PASS@127.0.0.1:5432/orafo_test?sslmode=disable"
cd backend
go test ./internal/data/ -run TestStarredSkillPreferencesPGOlderClientPreservesStars -count=1
```

`testStore` 会在该 URL 上 `CREATE SCHEMA test_…`、跑全量 migrate（含 153）、测完 `DROP SCHEMA`。**不要**把共享库 DSN 填进 `ORAFO_TEST_DATABASE_URL`。

### 明确未做

- 本切片**未**设置/未使用任何共享 `DATABASE_URL` 执行 migrate。
- **未**修改 `153` / `154` / `155` 文件。
- **未** push / 开 PR。

## 3. 相关已落地代码（只读索引）

- 列：`backend/migrations/153_account_starred_skill_ids.sql`
- 存储 CAS omit-preserve：`backend/internal/data/account_controls.go`（`SaveAccountPreferences` / `StarredSkillIds`）
- HTTP：`backend/internal/httpapi/account_controls.go`
- FE：`web/lib/orafo/use-starred-skill-ids.ts`（page 接线见既有 C-02 commit）
