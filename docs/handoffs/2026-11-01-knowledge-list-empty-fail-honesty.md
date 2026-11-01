# 知识库列表空失败诚实

## 任务与分工

| 字段 | 填写 |
| --- | --- |
| 需求编号、现行要求来源 | R-1101-07。2026-11-01 Heidi 要求在预览分支上选 1–2 个非 TOP6、非禁区的诚实薄片，把平台页面做深。本刀选知识库列表的空与失败。 |
| 任务目标与完成标准 | 空库、来源或日期筛选为空、已归档管理视图为空、读取失败、无权、读取中彼此分开。确认写入后列表没刷新时，提示写明操作已成功。专用上传 `not_implemented` 不并进普通字段错误。定向 vitest 通过，本地 tip，零 push。 |
| 系统位置与实际接入 R-1023-04 | 只动知识库管理列表的前端表面：`web/lib/orafo/knowledge-retrieve.ts`、其测试，以及空态虚线样式。不改检索合同、入库状态接口、费用或采用。 |
| 未授权 / 未验收范围 | 未点登录后的知识库页。未启停 API、worker 或数据库。未发布主站。费用、采用、unknown 不动。TOP6、支付、G-04、Decision 假启用、GPU/Comfy 口型、deepseek-harness、人脸、画布深层、WO-10、bot 对 bot、goals#18 均未做。 |
| 负责人、机器、开发工具 | E66 My Machines worker，工作区 `C:\Users\qianye\Documents\ChatGPT\orafo`，Cursor。 |
| 更新时间 | 2026-11-01，Asia/Shanghai（UTC+8）。 |
| 统一开发计划条目 | 无新 plan 条目。本刀是预览分支上的本地诚实薄片，不改排程五档。 |
| 轮流 / 已明确分工的并行模式 | 独立分支，不推送，不代替预览分支集成人。 |
| 当前分支、基线提交 | `cursor/knowledge-list-empty-fail-honesty-4ccb`，父提交 `00012397bdf21b870c58a8e61f146c234b8402bd`。 |
| 当前主仓与保留的历史远程 | origin=`https://github.com/SKYMIRRORA/orafo.git`。本刀零 push。 |
| 分支上游与默认推送目标 | 本分支未设置上游，也未推送。 |
| 允许修改的文件 / 模块 | 知识库列表表面、对应测试、空态样式，以及本刀台账、README、AGENTS、CLAUDE、模块进度、交接、STATUS、cerebrum、buglog。 |
| 并行任务、共用文件负责人、集成人 | 预览分支上已有大量未提交临时文件和 OpenWolf 笔记。本刀不收编那些文件。 |

## 关键对话上下文

- 用户原话要求选一条缺口最大、能在本地 tip 和测试里验证的薄片。优先项包括设置偏好、检索对齐、API 空失败、软预览后续、预览页缺数据。硬约束是零 push，并且不要重做 Batch19/33、Batch47，不要实施 TOP6。
- 已确认决定：做知识库列表空失败，不新开检索四态，不重做软预览保存文案。

## 为什么是这一刀

Batch33 已把检索四态合上，并留下知识库列表测试里的既有红项：刷新未确认文案缺失、已归档空被写成筛选空、读取中被写成空库、专用上传未实现被写成普通 invalid。页面已经把 `clientFiltersActive`、`filterArchived` 和这些文案键传进去，函数和文案没有接上。设置偏好和候选预览也有缺口，但没有这一簇现成的红测试。Batch19/33 检索合同、Batch32 入库状态、Batch47 软预览保存保持原样。

## 行为

| 情况 | 表面 |
| --- | --- |
| 正在读取，且还没有可见行 | `loading`，标题是「正在读取知识库」 |
| 已有可见行时再次读取 | 仍是 `ready`，不改成空库 |
| 全部筛选、没有搜索、没有来源或日期条件、零行 | `empty` |
| 搜索无结果，或状态筛选无结果 | `filtered-empty`，各用原来的标题 |
| 来源或日期筛选为零行 | `filtered-empty`，标题「当前来源或日期下没有记录」 |
| 已归档管理视图为零行 | `archived-empty`，不显示「带来源导入」 |
| 读取失败 / 401·403 | `load-error` / `no-permission`，优先于筛选 |
| 软归档、核验、导入已成功，列表刷新失败 | 对应「已成功，但列表刷新暂未确认」 |
| `POST /knowledge/upload` 返回 `not_implemented` | `not-implemented` |
| 普通 400 | 仍是 `invalid` |
| 重命名遇到 `not_implemented` | 仍是 `invalid`，本刀不改重命名映射 |

已归档空有单独的入库对照句，不并进 Batch32 那四句空库、读取失败、无权、筛选空。

## 验证

| 命令 | 结果 |
| --- | --- |
| `npx vitest run lib/orafo/knowledge-retrieve.test.ts`（在 `web/`） | 57 passed |
| `npx vitest run lib/orafo/knowledge.test.ts lib/orafo/knowledge-import-intent.test.ts` | 24 passed |
| `npx vitest run lib/orafo/surface-a11y-smoke.test.ts` | 9 passed / 1 failed |

失败项仍是侧栏源码不含「工作室总览与最近创作入口」。这是 WEB5 常驻导航留下的既有断言，本差没有改 `studio-sidebar.tsx`。

`http://127.0.0.1:5173/` 返回 200 `text/html`。没有登录，没有打开知识库页面，没有启停共享服务。

## 提交

- 父提交：`00012397bdf21b870c58a8e61f146c234b8402bd`
- 实质：`cdf300bf8130517040446d8d0f66d6308eb3fa0c`
- 本交接提交是 tip。文件里不回写 tip 自身的 SHA。
- 零 push。工作区里原有的 `.wolf/memory.md`、anatomy，以及大量 `.tmp-*` 未纳入提交。A37 先前写在 STATUS 和 cerebrum 里、尚未提交的两处笔记仍留在工作区，不并进本 tip。

## 还停着

热梗知识库五档仍是有边界。专用上传、硬删除、多库选择、重新入库和分块列表仍是未实现。登录后的知识库实页、主站发布、用户视觉另验。
