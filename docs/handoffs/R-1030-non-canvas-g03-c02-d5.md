# 第二十批交接：非画布 G-03 / C-02 / D5-01（2026-10-30 Asia/Singapore）

分支：`fix/backend-module-defects-followup-2026-10-30`（本地，未 push/PR）
范围：仅非画布。未触碰 page.tsx / studio-sidebar / canvas / `.tmp-o6-*` / B-03 / D1–D6。未伪完成 G-04 / Decision。

## 本批目标与结果

### 1. G-03 — 库里有（本批核实，不重做）
- **目录占位诚实**（backend `model_catalog.go` Placeholder 不进公开选单 + web FALLBACK 对齐）：已在 R-1030 catalog follow-up / 当前 tip 具备。
- **消息深链 G-03**（MS2）：handoff 已记 Fixed（master `3ca172ee`）。
- **本批动作**：核实后标「库里有」；不改 catalog 脏工作区（并行 Comfy 接线 diff 未动）。

### 2. C-02 — 服务端技能收藏持久化（本批落地，待迁移窗口）
服务端偏好字段 + CAS omit-preserve（对齐 composerModels），**不改 page.tsx**（并行脏/避免指令）：

| 路径 | 作用 |
|------|------|
| `backend/migrations/153_account_starred_skill_ids.sql` | `starred_skill_ids jsonb` |
| `backend/internal/data/account_controls.go` | `StarredSkillIds *[]string` + Normalize + 读/写 SQL + 旧客户端缺字段保现值 |
| `backend/internal/httpapi/account_controls.go` | PUT decode |
| `backend/internal/httpapi/supplemental_api_openapi.go` | 可选 `starredSkillIds` schema |
| `backend/internal/data/account_controls_test.go` | `TestNormalizeStarredSkillIds` |
| `backend/internal/data/starred_skills_preferences_compat_pg_test.go` | 旧客户端保星 / 显式空数组清空（需 PG） |
| `web/lib/orafo/account-controls.ts` | 类型 / sanitize / toServer / 回执核对 |
| `web/lib/orafo/composer-picks.ts` | 已登录走 account preferences；不可用时回退本机 `orafo.skills.starred` |
| `web/lib/orafo/starred-skills-preferences.test.ts` | 归一化与 toServer 单测 |

### 3. D5-01 — 诚实切片：文档化（无画布 UI）
- **已有**：`entity.update` 写入 `entity_revisions`；小说记录经 `novel-store` → `entity.update`，历史快照在库。
- **仍缺**：公开只读「旧总纲/旧集回看」HTTP API；画布侧回看 UI（**o6 / canvas**，本会话不碰）。
- **本批**：不伪称服务端回看已完成；不新造无 UI 的半截 API。

## 验证
```
cd backend && go test ./internal/data/ -count=1 -run "TestNormalizeStarredSkillIds|TestNormalizeComposer|TestNormalizeAccountPreferences"
cd web && npx vitest run lib/orafo/starred-skills-preferences.test.ts lib/orafo/composer-picks.ts
```
- 本机无 `ORAFO_TEST_DATABASE_URL`：PG compat 未跑。
- **迁移 153** 需 CLI/共享库窗口后，C-02 端到端才在真实偏好表生效。

## 剩余
- C-02：`page.tsx` 本机收藏接线改走 `writeStarredSkillIds` / account CAS（避免指令未改）；部署迁移 153。
- D5-01：entity revision 只读 API + canvas 回看 UI（o6）。
- G-04 / Decision 产品启用：仍不做、不伪完成。
- 不 push / 不开 PR。
