# 非画布 coding-side CLEAR（复扫 2026-10-30 Asia/Singapore）

分支：`fix/backend-module-defects-followup-2026-10-30`  
复扫 tip：`c62c6d090`（本 agent 落地基线仍为 `8e264a102` D5-01 只读 API + C-02 FE hook；CLEAR 收据原 tip `5c58a932`；其后 o6 Batch5–9 已合入同分支；**无 push/PR**）

范围门闩：**NON-CANVAS only**；跳过 G-04 / Decision 产品启用 / payment；跳过 canvas/o6（含制作卡/ports/成片）；跳过 deepseek-harness / GPU；不改编号/内容 migrations **153/154/155**；跳过他人并行脏树；迁移仅私有 `DATABASE_URL`。

## 复扫结论（仍 CLEAR）

对照 `2026-10-28-page-design-audit.md`、R-1029-02、R-1030 non-canvas handoffs、`2026-10-30d-deferred-blockers.md`，以及 tip 上已落地文件：

| 项 | 状态 |
|----|------|
| G-03 目录诚实 | 库里有（先前核实） |
| C-02 服务端 CAS + mig **153** 文件 + FE `useStarredSkillIds` / page 接线 | 编码侧已闭环；**私有库 migrate E2E 仍 blocker** |
| D5-01 只读 HTTP/OpenAPI（本 agent） | `8e264a102` 已合 |
| D5-01 FE 回看（o6 Batch8 `668319c4d`） | 小说失联空态 list/get 旧总纲；客户端 `web/lib/orafo/entity-revisions.ts`；**未改 revisions 服务端** |
| 审计「待验 / 优化建议 / 范围待设计」 | 非已批准薄片，不发明实现 |
| 支付 / GPU / MiniMax / 共享部署 / 统一账本 | 诚实停放 |

对本 agent「可干净提交、有测试、不碰禁区」的非画布缺口：**仍无诚实可继续编码项**（本文件仅刷新状态，无产品行为变更）。

## C-02 测试 / 私有 migrate（本切片）

详见 `docs/handoffs/R-1030-non-canvas-c02-starred-tests.md`：

- **不重复造测试**：PG CAS+list 已有 `backend/internal/data/starred_skills_preferences_compat_pg_test.go`（无 `ORAFO_TEST_DATABASE_URL` → Skip）；另有 normalize / HTTP prefs CAS / FE / OpenAPI 字段。
- **私有库 mig 153**：手写步骤在该 handoff；**未**对本机或共享库执行 migrate；**未**改 153/154/155。

## 剩余 blocker

1. **C-02 E2E**：仅在**私有** `DATABASE_URL` 应用 `153_account_starred_skill_ids.sql`（`cd backend; go run ./cmd/migrate` 或 `npm run db:migrate`），再验账号偏好落库。勿动共享库。**不**改 153/154/155 文件。
2. **其余画布**（D5-05..09、制作卡、timeline/storyboard/ports/成片等）：仍 **o6**（D5-01 FE 回看已由 o6 落地，不再列为本 agent 缺口）。
3. **G-04 / Decision 产品启用 / payment**：仍不做、不伪完成。
4. **站外禁区**：deepseek-harness、MuseTalk/GPU、MiniMax 付费凭证、共享部署密钥窗口。
5. **他人并行脏树**（约 360+ 本地脏路径，含 `.wolf` / harness / design dumps / `.tmp-o6-*` 等）：勿碰。

## 明确不发明

- 不为「测试覆盖率」补空洞用例冒充进展。
- 不把私有库 migrate 写成已在本机执行（未执行）。
- 不接 Comfy/SoVITS/GPU stub、不启 Decision/payment。
