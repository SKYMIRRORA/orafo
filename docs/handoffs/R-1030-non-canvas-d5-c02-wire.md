# 非画布续批：D5-01 只读回看 API + C-02 FE 接线（2026-10-30 Asia/Singapore）

分支：`fix/backend-module-defects-followup-2026-10-30`（本地，未 push/PR）
基线：在 `c80b125a8` 之上（此前 tip `ab9a16045` 已含 C-02 server CAS + mig 153 + G-03/D5 docs）。
范围：仅非画布。未做 canvas UI / B-03 / D1–D6 画布回看。未伪完成 G-04 / Decision / payment。

## 1. D5-01 — 诚实只读 entity revision 回看 API（服务端/测试）

已有：`entity.update` → `commandTx.record` 写入 `entity_revisions`。
本批新增（无画布 UI）：

| 路径 | 作用 |
|------|------|
| `backend/internal/data/entity_revisions.go` | `EntityRevision` / `ListEntityRevisions` 只读 |
| `backend/internal/httpapi/entity_revisions.go` | `GET .../entities/{id}/revisions` 与 `.../revisions/{revision}` |
| `backend/internal/httpapi/entity_revisions_openapi.go` | OpenAPI 合同 |
| `backend/internal/data/entity_revisions_test.go` | PG 只读回看（需 `ORAFO_TEST_DATABASE_URL`） |
| `backend/internal/httpapi/entity_revisions_openapi_test.go` | OpenAPI 只读合同 |

约定：`Cache-Control: private, no-store`；要求 `branchId`；不恢复 head；删除修订的 snapshot 可为 JSON null。

## 2. C-02 — FE 接线（独立 hook + page 消费）

| 路径 | 作用 |
|------|------|
| `web/lib/orafo/use-starred-skill-ids.ts` | `useStarredSkillIds(validIds)` + 旧 page 作用域 localStorage 一次性迁移 |
| `web/lib/orafo/use-starred-skill-ids.test.ts` | 迁移单测 |
| `web/app/page.tsx` | 当时工作树对该文件 clean，改为走 hook（不再写 `orafo.skills.starred.v1.*`） |

画布 `composer-picks` 已能 `readStarredSkillIds`；写路径主要在首页 hook。未改 canvas（o6）。

## 3. 迁移 153 本机安全做法（不自动跑共享库）

`153_account_starred_skill_ids.sql` 为 **ADD COLUMN ... DEFAULT '[]'**，对空/已有 `account_preferences` 行可向前兼容。

本机（**仅自己的 DATABASE_URL**）：

```
cd backend
# PowerShell:
$env:DATABASE_URL="postgres://..."
# 可选：$env:ORAFO_MIGRATIONS_DIR="migrations"
go run ./cmd/migrate
```

或根目录：`npm run db:migrate`（同样需要已设置 `DATABASE_URL`）。

**不要**对他人共用库执行。生产/共享环境由独立迁移窗口按 `backend/migrations/README.md` 执行；API/worker 默认 `EnsureMigrated` 只读校验，不会自动补跑。

## 验证（本机已跑）

- `go test ./internal/httpapi/ -count=1 -run TestEntityRevisionsOpenAPIReadonlyContract` → **PASS**
- `go test ./internal/data/ -count=1 -run TestEntityRevisionRevisitReadonlyPG` → **SKIP**（未设 `ORAFO_TEST_DATABASE_URL`；设后可跑真 PG）
- `npx vitest run lib/orafo/use-starred-skill-ids.test.ts` → **PASS**（2）

## 剩余非画布（本批后）

- D5-01 **画布回看 UI**（B-03 / D1–D6 / workbench timeline 等）：仍 o6，本批不做
- C-02：本机窗口用**自己的** `DATABASE_URL` 应用迁移 153 后，端到端账号偏好才真正落库；共享库勿动
- G-04 / Decision 产品启用 / payment：仍不做、不伪完成
- 并行他人脏树（`.wolf` / harness / model_catalog / `.tmp-o6-*` / studio-sidebar 等）：勿碰
