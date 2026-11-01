# 知识入库与上传进度诚实

## 任务与分工

| 字段 | 填写 |
| --- | --- |
| 需求编号、现行要求来源 | R-1101-14。2026-11-01 Heidi 要求在预览 tip `cc3fcb322` 上专做 knowledge ingest/upload（入库/上传进度）空、加载、失败的诚实薄片。rag-2 面，非 TOP6。 |
| 任务目标与完成标准 | 带来源导入的进度分开还没发送、正在保存、上次没核对完、会话存不下、无权、保存失败、结果未确认、专用上传未实现。模型输入允许的关键词分块把 knowledge_unavailable、无权、无效、冲突、未确认、未实现，以及回执已核对但原卡片没重读，各自一句。回执不是 ready。定向 vitest 通过。本地 tip，零 push。 |
| 系统位置与实际接入 R-1023-04 | 用：导入表单进度，以及模型输入许可里的关键词分块进度。放：热梗知识库页。上游：现有带来源导入、拆解保存，以及模型输入命令（允许在同一次请求里写关键词分块）。下游：同一页的进度行。接线：`knowledgeIngestUploadProgress`、`knowledgeGrantIngestFailure`。验收：定向 vitest；未点登录后的知识库页。 |
| 未授权 / 未验收范围 | 未点登录后的 `#knowledge`。未启停 API、worker 或数据库。未发布主站。费用、采用、unknown 不动。列表、检索、index-status 徽章、专用上传映射、重新入库、分块列表均未重做。TOP6、支付、G-04、Decision 假启用、GPU/Comfy 口型、deepseek-harness、人脸、画布深层、WO-10、bot 对 bot、goals#18 均未做。未派 A37-N06，未重开 Batch19。 |
| 负责人、机器、开发工具 | E66 My Machines worker `cursor-agent-worker-e4e7975b44`，机器 DESKTOP-E66ZZ2F，工作区 `C:\Users\qianye\Documents\ChatGPT\orafo`，Cursor。 |
| 更新时间 | 2026-11-01，Asia/Shanghai（UTC+8）。 |
| 统一开发计划条目 | 无新 plan 条目。本刀是预览分支上的本地诚实薄片，不改排程五档。 |
| 轮流 / 已明确分工的并行模式 | 独立工作树，不推送，不代替预览分支集成人。 |
| 当前分支、基线提交 | `cursor/knowledge-ingest-honesty-3e7f`，父提交 `cc3fcb322416bc5b7d3116c7869cee91409fa83f`。工作树 `.local/knowledge-ingest-honesty-20261101`。 |
| 当前主仓与保留的历史远程 | origin=`https://github.com/SKYMIRRORA/orafo.git`。本刀零 push。 |
| 分支上游与默认推送目标 | 本分支未设置上游，也未推送。 |
| 允许修改的文件 / 模块 | 导入进度与许可分块进度的呈现、知识库页接线、进度样式、对应测试，以及本刀台账、README、AGENTS、CLAUDE、模块进度、交接、STATUS、cerebrum、memory、buglog。 |
| 并行任务、共用文件负责人、集成人 | 并行仍在跑的 projects-list、composer、workspace-activity、PG CLEAR、soft-preview apply/reject 未碰。主仓脏文件未碰。 |

## 关键对话上下文

- 用户要求把活放在独立工作树，对齐预览 tip `cc3fcb322`，专做入库/上传/ingest 状态面。已合的列表、检索、index-status、account-controls、director-notify 不要重做。
- 已确认决定：做带来源导入进度，以及模型输入允许这条真正写关键词分块的路径。专用文件上传仍是未接线，不假造上传百分比或入库队列。

## 为什么是这一刀

列表空失败、检索四态、搜索栏过期和入库徽章 ready/failed/unknown 已在预览 tip 上。导入表单仍把任何一句状态都标成失败，保存过程中进度行是空的。模型输入「允许」才在同一次请求里写关键词分块，失败时只显示原始错误；回执已经核对、原卡片没重读时，整次会被写成没受理。

## 行为

| 情况 | 表面 |
| --- | --- |
| 还没填完就保存 | `empty`，还没发送 |
| 正在保存带来源导入 | `loading`，不是专用上传进度 |
| 上次导入留在表单里 | `stale` |
| 浏览器存不下这次提交 | `session-blocked`，尚未发送 |
| 无权修改知识库 | `no-permission` |
| 记录冲突或字段无效 | `fail`，分别标 conflict / invalid |
| 结果暂未确认 | `uncertain` |
| 专用文件上传未实现 | `not-implemented`，failed 为 false |
| 条目已保存 | 页面说明加上「还不是可检索入库（ready）」 |
| 正在提交模型输入许可 | `loading` |
| 允许回执已核对且原卡片重读成功 | `grant-accepted`，回执不是 ready |
| 撤回回执已核对 | `withdraw-accepted`，分块已清除 |
| 回执已核对，原卡片没重读出来 | `card-reread-uncertain`，不把许可写成没受理 |
| `knowledge_unavailable` | `ingest-failed`，分块没有写入 |
| 401/403 | `no-permission` |
| 字段无效或找不到原卡片 | `invalid` |
| 冲突 | `conflict` |
| 408/425/429、5xx、网络、身份已变、本地尚未发送 | `uncertain` |
| 未实现 | `not-implemented` |

各句都声明没有入库队列，也没有专用文件上传。入库徽章仍等 index-status 自己的读取。

## 验证

| 命令 | 结果 |
| --- | --- |
| `vitest run lib/orafo/knowledge-retrieve.test.ts lib/orafo/knowledge.test.ts lib/orafo/knowledge-import-intent.test.ts`（在工作树 `web/`） | 104 passed |
| `vitest run lib/orafo/surface-a11y-smoke.test.ts` | 9 passed / 1 failed |

失败项仍是侧栏源码不含「工作室总览与最近创作入口」。这是 WEB5 常驻导航留下的既有断言，本差没有改 `studio-sidebar.tsx`。

`http://127.0.0.1:5173/` 返回 200 `text/html`。没有登录，没有打开知识库页面，没有把正在跑的开发服务切到本工作树，没有启停共享服务。

## 提交与交付

| 字段 | 填写 |
| --- | --- |
| 已提交 / 尚未提交的文件 | 本交接与源码同一提交。主仓脏文件不在本提交。 |
| 交付提交 / 当前可核对的提交 | 父提交 `cc3fcb322416bc5b7d3116c7869cee91409fa83f`。tip SHA 以提交后的 `git rev-parse HEAD` 为准，不写进本文件。 |
| 推送分支与结果 | 未推送。 |
| GitHub 远端回读 / Gitee 是否操作 | 未推送，未回读。Gitee 未操作。 |
| 接收端实际取到的提交与时间 | 待接收端核对。 |
| 页面与实际服务版本 | 源码在独立工作树。5173 首页 200 只说明当时有前端在响应，不是本刀已上主站。 |
| README、台账、模块、CLAUDE、AGENTS | 已在本提交更新。热梗知识库五档仍是有边界。 |

## 下一个接手者从哪继续

- 登录后的知识库页还没有用本刀源码点过导入和允许。
- 专用 `POST /knowledge/upload`、重新入库、分块列表仍是未实现，保持原样。
- 入库徽章仍只认 index-status 的 ready、failed、unknown。
