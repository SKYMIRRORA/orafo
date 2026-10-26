# R-1021-15 智能剪辑节点的时间线入口接线

2026-10-26，America/Los_Angeles。沿 R-1024-03 未完成任务接续，本切片只修普通画布内智能剪辑节点的底部入口。五档沿原任务，不把本专项提升为完整智能剪辑或成片能力已验。

**现行补验：** 下文初轮“零业务 HTTP 写入”是未等待 500ms 草稿自动保存的有限观察。root 最终合包复验在 1280 捕获合法 `PUT /api/v1/cache/drafts`，旧零写断言有时序缺陷。现已只修测试夹具，严格核对这一份未发输入的保存请求与原 revision 回执，等待保存完成后再验证时间线。最终三宽各恰好一次已核草稿 PUT，工程、生成、自动补齐、采用及其他写入为 0；生产源和最终包没有再改。准确现行结果见本页末节。

## 任务与分工

| 字段 | 现行记录 |
| --- | --- |
| 用户要求与来源 | 本轮用户要求先同步 GitHub、认真核对全部文档并完成未完成项；以下接线与验收范围由 root 在该授权内认领，不当用户逐字指定实现 |
| 目标 | 选中真实智能剪辑节点后，底部“打开时间线”按钮能调用已有只读时间线入口；桌面、390、320 可操作，未发输入保留 |
| 工作目录 / 分支 | `C:/Users/qianye/.codex/worktrees/sync-main-delivery-20261026/orafo`，`codex/doc-review-completion-20261026`；非原共享部署目录 |
| 基线与并行 | root 本轮以 GitHub `81ee1f20` 接续，情绪及 PDF 成果随后正常集成；本切片开始前等待情绪代理完成 25 个最终 UI 并停写生产源。Git HEAD 后续由 root 推进，受检源与包以本机 manifest 的确切 SHA 为准 |
| 文件归属 | 本代理只改 `web/components/workbench.tsx` 的 `NodePrompt.onOpenTimeline` 一处条件；新增 `e2e/edit-node-timeline.config.ts`、`e2e/edit-node-timeline.spec.ts` 和本交接。中央登记、buglog、Git 与最终同包验收由 root 负责 |
| 同步边界 | origin 为 GitHub，默认推送 origin/simple；本任务分支受检时尚无上游。本代理未修改远程或上游、未暂存或提交 |

## 问题与实际接入

`isEditNode` 明确把标题为“智能剪辑”或“智能剪辑节点…”的 poster 识别为剪辑节点。`NodePrompt` 对这种节点显示“打开时间线”，但 Workbench 只为非 poster 节点传入 callback，因而该按钮虽然可点，却没有动作。

现改为：选中节点为非 poster，或被现有 `isEditNode` 识别时，均传入原 `openTimeline`。后者只调用 `onReadFilm` 读取现有时间线；没有改 `assembleTimeline`、生成、采用、导出或编排流程，没有新业务接口和样式。

系统关联六项：用途为接通已有可见按钮；位置为现有 Workbench → NodePrompt → FilmTimeline；上游为已选真实节点及原项目时间线；下游为原只读时间线视图和原关闭动作；接入复用 `isEditNode` 与 `openTimeline/onReadFilm`，不增加任务或状态；验收使用冻结普通 App、真实浏览器点击和严格 HTTP 写入台账。

## 实际验证

普通 App 使用 Edge 临时上下文、自有 loopback 5325 和 `help-test-fixtures` 的明确 GET 夹具。快照保留一个真实 design 实体及已有空画面轨，通过产品映射成为智能剪辑 poster；没有直接渲染替代组件、注入 callback、修改 React 状态或调用隐藏入口。

| 轮次 | 实际结果 |
| --- | --- |
| 修复前旧包 | `.local/emotion-comparison/dist`，1280/390/320 共 3 项均在真实底部按钮点击之后失败：时间线 region 未出现。0 passed / 3 failed，22,001.931 ms，原截图、trace、台账和 JSON 保留于 `.local/edit-node-timeline/red-old-package/` |
| 标准构建 | `npm run build -w orafo-web -- --outDir ../.local/edit-node-timeline/dist`，包括完整 TypeScript；2751 模块，actual exit 0。新目录没有覆盖旧情绪包。原包体大小、动态/静态同源导入及 outDir 位于 web 外的提示保留 |
| 修复后初轮同包 | `node node_modules/@playwright/test/cli.js test -c e2e/edit-node-timeline.config.ts`，1280/390/320 共 3 项全部通过，5,002.455 ms；0 skip/retry/flaky/unexpected/runner error，actual exit 0。该轮没有等待草稿保存 debounce，零写只代表当时观察窗口，不作为最终完整写入断言 |
| 初轮逐项保护 | 底部按钮位于视口内；打开原时间线并等待读取结束，关闭后能返回，再打开创作对话仍为原未发输入。三例当时捕获的 HTTP 业务写入、未处理请求、pageerror、popup、外跳均为 0；快照不变。后续合法草稿保存的确切核对以下节为准 |
| 目视 | 本专项代理目视本机 1280 与 320 截图，确认显示原时间线及已有空轨；不是用户视觉认可或专业剪辑品质验收 |

最终普通包为 `.local/edit-node-timeline/dist`，入口 JS 为 `index-DVwElL8a.js`。201 个包文件的 manifest 摘要为 `23ae4b7e6b3a689a74de068987ac1e3f8a7aaa1cfdc9f1199d0436d54b0192b9`；受检 Workbench raw SHA256 为 `e5a81282e9c3455aa68a1b7d18cb25f31ad1a100baa5db4618f2c8a70b5fd6a4`。

`.local/edit-node-timeline/final-manifest.json` 保存六份源码/测试、201 个包文件、红绿报告及逐三宽台账；该 manifest SHA256 为 `aafc062026089f765f8e2116f9bb280f55ddc7518cae178329b96ff4160dc79b`。最终 App 报告 SHA256 为 `ef0c0d791c5a9f17af6a664ea65bb3f47a30bc6dfb5384518beccb41a8182d6d`。截图、trace、包和日志只保留本机，不入 Git。

## 剩余边界与交付

本轮没有连接共享主台/API、运行真实素材剪辑、自动补齐轨道、创建 Runtime、收费、采用或重新派发 unknown。这里只证明已有入口可读并保稿，不代表帧准确剪辑、导出、真实音轨听感或总任务全部通过。

本代理已停止修改生产源和 spec；root 可使用本新包统一复验情绪与 WebMCP 等受影响入口，再更新中央记录、检查数据边界、正常提交推送。原共享 `384f300d` 工作区、R12 原合并及运行数据均未动。受检 5325 预览已随测试结束退出。最终交付 SHA、推送与远端回读以 root 后续 Git 回执为准，本代理没有预写成功。

## 最终合包的草稿保存确认与时序断言修正

root 在 `.local/doc-review-final/dist` 最终包复验时，`.local/doc-review-final/edit` 取得 2 PASS / 1 FAIL，7,106.039 ms。1280 已能打开时间线，唯一失败为旧 `writes=[]` 断言捕获 `PUT /api/v1/cache/drafts`；这是填写未发创作助手输入后原有的服务器草稿自动保存，不是时间线自动补齐、生成或采用。保留该失败与初轮旧包三处真实回调缺失的失败，不能将二者混称产品回归。

本次只修改 `e2e/edit-node-timeline.spec.ts` 与本交接，按实际 `InputDraftClient.flush`、`parseDraft` 和 `draftProvenanceForManifest` 合同增加明确的唯一草稿 PUT 夹具：

- 先用普通 UI 选中智能剪辑节点，再填写助手未发输入。只接受 `/api/v1/cache/drafts` 的一次 PUT；其他 POST、PUT、DELETE 等均交原严格拒绝路径，并完整保留在写入台账。
- 请求必须含且仅含原九个 WriteBody 字段；核对原 authority/data epoch、项目/分支/选中节点 scope、完整输入、request/device UUID、CSRF，以及由真实 `conversationReferenceManifest` 和 `draftProvenanceForManifest` 算出的分类与来源摘要。
- 只接受 `expectedRevision=1`，回同一已读 draft ID、本人工作室与作者、原 scope/text/device/provenance，ACK 为 revision 2。等待确切 PUT 响应完成并核回执，再等待真实界面显示“草稿已保存到服务器”，才收起对话、点击时间线、关闭并重新核对原输入。
- 保存后的同 scope GET 回读原 ACK，不以任意缓存写、重新 POST 或放宽次数来绕过。最后严格断言每例写台账恰为这一份已核草稿 PUT，工程/Runtime/自动补齐/采用及其他写入均为 0。

修夹具期间两轮曾错误把 `data-draft-field` 的 scriptId 当作实际节点 scope，各为 3 个测试断言失败，保留于 `draft-ack-final/` 与 `draft-ack-selected-node/`。产品该 DOM 标记不是 CacheTarget，实际 scope 由原 hook 决定；现改为选中节点状态与确切请求正文断言，没有改产品。随后 1280 聚焦一次通过，最终三宽另在新目录完整重跑。

最终命令仍为本专项 Playwright 配置，`ORAFO_EDIT_TIMELINE_DIST` 指向 root 的 `.local/doc-review-final/dist`，`ORAFO_EDIT_TIMELINE_EVIDENCE` 指向新的 `.local/edit-node-timeline/draft-ack-sealed`。**1280/390/320 共 3 PASS，6,966.789 ms，0 skip/retry/flaky/unexpected/runner error，actual exit 0。** 三份证据各恰 1 份经过上述核对的草稿 PUT；原输入/快照保持，其他写入、未处理请求、pageerror、popup、外跳均为 0。自有 5325 预览已结束，没有占用情绪 5323 或 WebMCP 5324。

新报告 SHA256 为 `704108a49062f791c9a012c918c24835363452376af9ec0457dbbb1790e6f5bd`；新 manifest `.local/edit-node-timeline/draft-ack-sealed/manifest.json` SHA256 为 `3d8d74278c6bf62c2a44f05a2701fa66cd24c64ad54d5bb5cdfc1c0184fa66da`，记录 8 份合同/源码/测试和 root 最终 201 个包文件。该新包摘要采用 manifest 中的逐文件算法，为 `eca463fc613304812311feb1eafaa1ca6484610f1d8a94ffd4b018487f94e7f9`，不与初轮包含字节数字段的包摘要混用。旧 manifest 保持原样，代表旧阶段；不能因本次 spec 变化而重写原证据。
