# WEB4 tip inventory execution

2026-11-01，Asia/Singapore。R-1026-05 同目标进度前进，源码候选，五档仍有边界。

## 范围与依据

- 工作树仅 `C:/Users/qianye/Documents/ChatGPT/orafo-wt-web4-20261101`，基线 `f936b4e76`。
- 权威清单 `docs/design/tip-violation-inventory-20261101.md`，管理员 tip `11b643b8e`；待定7按已批准 `563bdf2abea3c20caf99dd02d9bb04357d594a89` 附录逐行执行。附录从本机 Git 对象读取，未改写权威清单。
- 当前树没有 WEB2 指定交接文件，按用户要求忽略；没有 `.codegraph/`，未创建索引。
- 只收敛 tip/banner/helper 呈现。说明原文、业务条件、调用、权限、恢复、费用、采用、PARK 证据保持；没有支付/G-04/Decision/GPU·Comfy/deepseek-harness/face 功能改动，没有 bot↔bot 新能力。
- 原生关闭的 `details/summary` 收纳说明；未新增 CSS 或 tip token。画布入口细节用 `title` 收纳，原按钮标签及点击处理保持。
- 零 push，未提交，未合并，未部署，不碰 N1 main honesty cwd，不启停其他工作。初始已有未跟踪 inventory 文件保持原样。

## Open inventory 19 行

下表路径均以 `web/components/` 为根。已满足表示当前 HEAD 已执行，不重复改动。

| 行 | 路径 / 对象 | 权威裁决 | 本轮执行 |
| --- | --- | --- | --- |
| 1 | account-center.tsx 支持 lead | 删 | 已满足，HEAD 已无该段，保持删除 |
| 2 | account-center.tsx account-footnote | 收纳或冗余时删 | 收纳至「工作室资源说明」，原文保持 |
| 3 | account-center.tsx account-display-note | 收纳 | 收纳至「显示名称说明」，原 id、输入说明关联、校验和冲突提示保留 |
| 4 | canvas/canvas-start.tsx 双击提示 | 收纳 | 原生关闭的「画布操作说明」；不增加存储写入 |
| 5 | canvas/workspace-anchors.tsx 过程说明 | 收纳 | 按 TipBatch2 窄取本镜道具、新建、操作记录、版本引用、跨工程原件、系统声线、试听说明七处；空/错/加载/notice 不动 |
| 6 | model-status.tsx 用量/账本/状态解释 | 收纳 | 调用记录、额度、账本范围、用量口径、状态含义、目录说明折叠；missing 和 not_collected 原位保留 |
| 7 | canvas/media-studio.tsx studioHint | 收纳，ready 省略 | 取 TipBatch2 条件：ready 正常模型不渲染；空/未选/unready/placeholder/fixtureOnly/purchasable=false 保持真实提示 |
| 8 | council-observation.tsx 过程说明 | 收纳 | 已满足，HEAD 已有观测预算、目录、调用上限、观测能力、外部来源、调度计费、回执摘要 details，文件未改 |
| 9 | council.tsx 过程说明 | 收纳 | 原协作规则已满足；补报告更新、讨论流程、修订流程、报告依据、接续记录、历史行动和设置范围 details；未改决定控件、回执和恢复 |
| 10 | help-support.tsx 过程 strips | 收纳 | 按 TipBatch3 收纳邮件说明和草稿/提交范围；saved/submitted status、空错保留 |
| 11 | knowledge-library.tsx 副标题/导入/检索 | 收纳 | 副标题「使用说明」、导入与管理范围、检索用途和创作 footer 折叠；来源失败、范围截断、许可及未核验材料警告保留 |
| 12 | assistant/personal-agent-settings.tsx 检索说明 | 收纳 | 按 TipBatch3 折叠检索范围；namespace 未就绪提示不动 |
| 13 | local-utility-workbench.tsx lu-instructions | 收纳 | 按 TipBatch3 将 section/h2 改 details/summary；边界及本机保存原文保留 |
| 14 | local-tools.tsx 准备侧栏说明 | 收纳 | 按 TipBatch3 收纳「后续步骤」；准备和生成确认行为不动 |
| 15 | platform-messages.tsx Markdown field hint | 收纳 | 按 TipBatch3 移入 textarea placeholder，去掉常驻 span 及其 aria-describedby；textarea 标签保留 |
| 16 | canvas/drama-completion.tsx 过程说明 | 收纳 | 按 TipBatch3 收纳完成证据及读取说明；实际 gaps/status 不动 |
| 17 | canvas/drama-rework-panel.tsx 过程说明 | 收纳 | 按 TipBatch4 收纳全文候选、准备、准备按钮、工序流程四处；必读 guidance/gaps/adopt 警告不动 |
| 18 | creative-admin.tsx 两处 lead | 删或收纳 | 删两处重复教练文案；当前项目、persist status、demo honesty 不动 |
| 19 | creation-resource-hub.tsx crh-entry-note | 收纳 | 收纳至「资源目录说明」，资源分工原文不改 |

## 留表 12 行

| 行 / 对象 | 结果 |
| --- | --- |
| L1 studio-sidebar.tsx tipDetail tooltip | skipped（留），文件未改 |
| L2 function-help.tsx 与调用 | skipped（留），FunctionHelp 内容/调用未改 |
| L3 canvas/node-prompt.tsx unready 提示 | skipped（留），文件未改，未取 TipBatch4 的 node-prompt 补丁 |
| L4 model-status.tsx missing/not_collected | skipped（留），原条件和段落保持 |
| L5 canvas/workspace-anchors.tsx loading/error/status/empty | skipped（留），仅选取过程段落折叠 |
| L6 council*.tsx / observation 空发现、缺工具/来源、alert、pending repair | skipped（留），条件和内容保持，未隐藏回执或恢复指引 |
| L7 help-support.tsx saved/submitted status 与空错 | skipped（留），保持原位 |
| L8 personal-agent-settings.tsx namespace not ready | skipped（留），保持原位 |
| L9 canvas/conversation-history.tsx SSE banner | skipped（留），文件未改 |
| L10 creative-admin.tsx persist-note status | skipped（留），保持原位 |
| L11 styles/design-tokens.css H5 | skipped（留），文件未改、零新 token |
| L12 ban-zone files | skipped（禁区），零功能改动 |

## 获批待定7附录

| 行 / 对象 | 默认裁决 | 执行 |
| --- | --- | --- |
| A1 drama-rework guidance/gaps/adopt-evidence residual | 留 | skipped（留），四处过程收纳以外原必读/状态/采用警告未动 |
| A2 canvas-start 每入口 detail | 收纳 | 移到 button title，去掉 small/悬空 aria-describedby；label、aria-label、onClick 保持 |
| A3 account-center 短 section 副标题 | 删 | 删除工作室副标题；支持副标题 HEAD 已删除，标题/卡片/链接保留 |
| A4 council mixed helpers | 收纳 | 过程说明按 open9 折叠；空发现、无行动、无讨论、缺来源及真实回执保持 |
| A5 creative-admin demo-note | 留 | skipped（留），demo 控件附近原段落不动 |
| A6 node-prompt AudioReferenceBanner | 留 | skipped（留），整个文件未改 |
| A7 platform-messages truncation/compat note | 留 | skipped（留），只处理 open15 字段提示 |

## 验证与限制

- 本工作树独立 `npm ci --ignore-scripts --no-audit --no-fund` 完成，未修改锁文件。npm 将 CLI bin 换行投影变为 LF 后已核内容等同 HEAD，并恢复本树原 CRLF 投影，最终该文件无 Git 差异。
- 定向 Vitest 五文件共 66 项：65 通过，1 失败。`council-render.test.ts` 非 owner 壳断言 `xiaopai-inline-launcher` 得空字符串。临时只替换本树 council.tsx 为 HEAD 并 finally 恢复候选后，同文件复跑仍 13 通过/1 同断言失败，确认该红在 HEAD 也存在；未改测试、未修禁区/无关壳。
- 类型检查、最终差异检查结果在下方收口记录补齐。首轮发现两个 details 未闭合（编码管道中间稿），已修；没有把首轮红记为绿。
- 只做源码/本地验证，无主站浏览器、发布或用户视觉认可。没有对任何业务五档升档；任务未被现存无关断言阻塞，验证保留已知红。


## 最终收口

- 权威 inventory 工作树 blob `e6ccd0b0e3c68efd1a714e04d391652fcab0837e` 与管理员 `11b643b8e` 中该文件完全一致。附录只从 `563bdf2ab` 对象读取，没有覆盖原未跟踪清单。
- `npm run typecheck` exit 1，保留既有红。通过 TypeScript compiler host 对本轮16个组件做 HEAD 内存覆盖，候选与 HEAD 各71条诊断、文件/错误码/消息逐条完全一致；修改文件诊断为0。本地对比脚本及全量诊断在 `.local/web4-type-check.cjs`、`.local/web4-type-comparison.json`（不提交）。
- 最后修改的16个 TSX 用 TypeScript parser 解析，0语法错误。最终 `git diff --check` exit 0。
- 五文件定向验证最终仍65通过/1既有失败；创作 footer 收纳后单独重验 `knowledge-render.test.ts` 1/1通过。没有将既有失败改成 skip 或全绿。
- 已同步 R-1026-05 进度说明到原需求台账、README、CLAUDE、AGENTS 和本树 OpenWolf 接续记录；模块五档不变。无新增业务需求号。
- 19开放项均执行或核实已满足；12留项和附录4留项跳过改动，附录其余删1/收纳2已执行。无清单执行阻塞项；全仓类型红、单项既有测试红、主站/视觉未验继续显式保留。
- 交付为未提交工作树差异；零 push、零主站发布、零模型请求，不操作其他树或进程。下一步由集成方按本交接审查源码，再在其授权窗口集成与视觉核验。
