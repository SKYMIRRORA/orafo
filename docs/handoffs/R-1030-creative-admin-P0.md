# R-1030 创作管理员 P0 — 开发者开工 Brief

> 日期：2026-10-30（Asia/Singapore）  
> 规格正文：`docs/design/2026-10-30-创作管理员-P0.md`  
> Page 对齐：「创作管理员全案」→ **P0 开发规格**  
> 范围：**先读规格再写代码**；本 handoff 是编码轨开工清单（本提交仅 docs）

---

## 0. 一句话

在项目里做出**唯一**的「创作管理员」会话入口：用户目标语言下单 → 四态进度 → 行动历史可回放 → 对内 Brief 派工；复用 council 观察/行动/权限；个人智能体不替代调度。

---

## 1. 成功标准（必须全部满足）

对照规格验收表（与 Page 一致）：

| # | 验收项 | 通过标准 |
| --- | --- | --- |
| 1 | 单一入口 | 项目内能找到且只找到一个创作管理员入口 |
| 2 | 目标下单 | 一句话创建任务并进入进行中（`running`） |
| 3 | 四态可见 | 进行中 / 要你拍板 / 已完成 / 卡住 文案正确 |
| 4 | 行动历史 | 至少能看到派工与完成/卡住两条 |
| 5 | 决策卡 | `needs_you` / `blocked` 可选白话选项并续跑 |
| 6 | 禁区 | 无支付、无 G-04/Decision 启用、无 GPU；UI 不暴露 tip/worktree |
| 7 | 与个人助手分清 | 个人助手入口仍在，不承担全项目调度 |

另：

- `AdminTask`：`goal`、`status`、`summary`、`createdAt`、`updatedAt`；`blocked`⇒`reason`+`nextStep`；`done`⇒`howToTry`。
- Brief 对内完整；用户侧默认折叠为「执行计划」一句话。
- 决策卡 2–4 个白话选项；无内部轨名。

---

## 2. 禁止项

- 改支付 / 额度发放路径。
- 启用 G-04 / Decision **产品开关**。
- GPU / MuseTalk / harness 假完成或 merge 冒充绿。
- 对用户展示 tip SHA、worktree、锁文件、子智能体原始聊天。
- 让个人智能体入口承担全项目调度，或拆掉个人助手入口。
- 子智能体直达用户确认。
- 污染 tip：误 stage 他人文件；整库脏树乱提交。
- **默认勿 push / 勿开 PR**（除非管理员另授）；干净分支上只交本轨文件。
- 本 handoff 所附 docs 提交**不得**夹带业务代码；编码另开 tip。

---

## 3. 建议改动文件（实勘后可微调）

### 前端（优先）

- `web/components/studio-sidebar.tsx` — 单一入口「创作管理员」
- `web/components/council.tsx` — 管理员会话壳 / 挂载点
- `web/components/council-action-history.tsx` — 复用行动历史展示
- `web/components/council-observation.tsx` — 观察对齐（若需）
- `web/lib/orafo/council-action-history.ts` — 事件类型扩展（dispatch / accept / …）
- `web/lib/orafo/` 新增任务状态模块（建议名 `admin-task.ts` + `*.test.ts`）— 四态文案、字段校验、决策续跑
- 新建轻量 UI 组件（任务列表/详情/决策卡），放在 `web/components/` 且命名体现 creative-admin / admin-task，避免散落无入口

### 后端（薄层）

- `backend/cmd/api/council.go`（及既有 council 路由测试）
- `backend/internal/council/`（service / execution / observations 等按需）
- `backend/internal/data/council*.go` — AdminTask / Brief / 行动事件持久化
- OpenAPI 与生成物：仅在编码轨按仓库惯例同步

### 文档（已在本 docs tip）

- `docs/design/2026-10-30-创作管理员-P0.md`
- `docs/handoffs/R-1030-creative-admin-P0.md`

---

## 4. 建议实现切片顺序

1. **类型与文案**：`AdminTask` + 四态中文映射 + `blocked`/`done` 字段校验单测。
2. **入口**：侧栏/智囊团旁单一「创作管理员」；确认个人助手入口仍在。
3. **下单 → running**：一句话创建任务；列表可见。
4. **行动历史**：写入 `dispatch`；完成或卡住再写一条；UI 可回放。
5. **Brief 对内**：存完整字段；用户侧只显示「执行计划」一句。
6. **决策卡**：`needs_you` 选项 → 写回 → `running`；补测。
7. **禁区扫尾**：文案与路由断言无 tip/worktree/支付/G-04 启用/GPU。

---

## 5. Git 规则（编码轨）

- 从干净 worktree 开工（勿在脏主仓直接改）。
- 分支名建议：`feat/creative-admin-p0-YYYYMMDD`（与 docs 分支分离）。
- 只 stage 本轨文件；提交信息写清验收项。
- 默认不 push；汇报 tip SHA、工作树路径、本地验证命令与结果。

---

## 6. 回报模板（编码轨完成时）

```text
tip: <full sha>
worktree: <path>
入口：<如何点到创作管理员>
四态证据：<测或截图要点>
行动历史：<派工 + 完成/卡住>
决策续跑：<选项 → 状态>
禁区自检：无支付/G-04启用/GPU；无 tip/worktree 文案
个人助手：入口仍在且非调度
未做 / 阻断：...
```

---

## 7. 参考

- 规格：`docs/design/2026-10-30-创作管理员-P0.md`
- Page：创作管理员全案（P0 开发规格验收表）
- 既有 council：R-1020-31；勿顺手开 Decision/G-04
- 个人智能体：独立轨；不替代本入口

## 8. Batch 进度与本地验证（编码轨）

> 更新：2026-10-30（Asia/Singapore）Batch5 — migration 编号冲突修复 **158** + Transition owner/demo 诚实薄片；**勿 push**。

### 已落地 tip（本地 worktree，未 push）

| Batch | tip（短） | 内容 |
| --- | --- | --- |
| docs | `1de854ce6` | P0 规格 + 本 handoff |
| Batch1 | `ce49729a2` | council permissions on overview |
| Batch2 | `554f66fcf` | 单一入口 + AdminTask 四态 + 历史 + needs_you（FE 域） |
| Batch3 | `e7de9da3` | AdminTask 持久化：原 migration 153（已在 Batch5 重编号为 **158**）+ store + HTTP/OpenAPI + FE API（API 不可用时标注 local fallback） |
| Batch4 | `10908715d` | 隔离临时 Postgres 上跑通 store/HTTP+CSRF；本 handoff 补 howToTry / residual |
| Batch5 | （本 tip） | 重编号 `158_admin_tasks.sql`（避开 main 153 starred）；Transition 明确标为 owner/demo，非真实 agent 闭环 |

### Numbering lock（勿另起数字）

- **153** = account starred（main）
- **154–156** = personal-agent
- **157** = rag knowledge
- **158** = admin_tasks（本轨）
- 勿把 158 应用到共享/线上库；勿动 personal-agent / mod-3 / 共享 live PG。

### howToTry（产品语言；UI 勿暴露 tip/worktree）

1. 开发者白名单 + 当前工作区 **owner** 浏览器会话（与 council 同边界；Bearer 拒绝）。
2. 打开任一项目 → 侧栏/智囊团旁点 **「创作管理员」**（个人助手入口仍在且不承担全项目调度）。
3. 输入一句话目标 → 创建进行中任务，可见派工行动历史（journal 记录；**不是**真实智能体派工闭环）；Brief 用户侧折叠为「执行计划」。
4. **Owner / 演示路径**：进行中任务下用「演示：要你拍板 / 卡住 / 完成」人工推进四态（UI 标明非真实智能体闭环）→ 要你拍板（2–4 白话选项）→ 选一项续跑回进行中；已完成须填「怎么试用」；卡住须填原因 + 下一步。
5. 后端已 migrate **158** 且会话可用时走 API；不可用时 UI data-persist=local 标为本机会话缓存（sessionStorage），**不静默假装已持久化**。
6. 本地验证 AdminTask 持久化（**仅临时库**，勿迁共享/线上库）：
   - 起隔离容器示例：docker run -d --name orafo-admin-task-b5-YYYYMMDD -e POSTGRES_USER=orafo -e POSTGRES_PASSWORD=orafo -e POSTGRES_DB=orafo -p 127.0.0.1:<free>:5432 postgres:16-alpine
   - **仅测试进程**设 ORAFO_TEST_DATABASE_URL=postgres://orafo:orafo@127.0.0.1:<free>/orafo?sslmode=disable（fixture 会在该库 migrate，含 **158**）
   - go test ./internal/data/ -run TestAdminTaskStore -count=1 -v
   - go test ./internal/httpapi/ -run TestAdminTask -count=1 -v（含 OpenAPI + HTTP Auth/CSRF create/continue/transition）
   - 测完可 docker rm -f 该容器；**禁止**对 55432 / orafo-v1-postgres / 其它共享栈执行 migrate

### Batch5 实测（本机）

- 重编号：`backend/migrations/153_admin_tasks.sql` → `158_admin_tasks.sql`；全文检索无残留 153_admin_tasks 路径依赖。
- Transition：FE data-demo-path=owner-transition + data-agent-loop=false；文案标明 Owner/演示、非真实智能体闭环；BE/FE 注释同步诚实边界。
- 临时库：Docker orafo-admin-task-b5-20261030 → 127.0.0.1:55551（postgres:16-alpine，用户/库 orafo）；测完已 docker rm -f。
- ORAFO_TEST_DATABASE_URL：**仅**上述 go test 进程环境变量；未写入共享 .env / 生产配置；**未**触碰 orafo-v1-postgres-1:55432。
- TestAdminTaskStoreCreateListContinueTransition PASS
- TestAdminTaskStoreRejectsBannedGoal PASS
- TestAdminTaskOpenAPI PASS
- TestAdminTaskHTTPAuthCSRFCreateContinue PASS

### Residual（诚实未完成 / 边界）

1. Transition **仍是** owner/demo 表面，**不是**真实 agent dispatch/expand 闭环（本 Batch 只把边界标清楚，不假装已接通）。
2. API 不可用时仍用 **标注的** sessionStorage fallback（data-persist），跨设备/清会话会丢本地副本。
3. 共享/线上库 **未** 应用 migration **158**（本轨硬停：仅临时库）。
4. 仍禁止：支付 / G-04·Decision 产品启用 / GPU / harness；勿动个人助手与 mod-3 归档路径。
5. 分支相对 origin 仍 ahead/behind；**默认不 push**。
6. 临时 Docker PG 测完后应清理；勿与 orafo-v1-postgres-1:55432 等共享栈混用。

### Blockers

- 无（Batch5 目标：158 重编号 + Transition owner/demo 诚实薄片 + handoff）。若仅有共享/线上库可用 → **停**、不 migrate、向管理员报阻断。
