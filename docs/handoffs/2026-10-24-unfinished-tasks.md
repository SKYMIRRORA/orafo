# ORAFO 未完成任务总交接

2026-10-26，R-1023-04 G5/I03进度前进：私有原Run去向已从原候选/生成历史/当前过程/已核会话接入，实际登记原件、原采用与当前选用及精确usage分别核对，fresh读取原时间线后定位。恢复树Go专项22项、真实HTTP1项及普通页面2条已通过；完整thread/Production导航、公开分享sourceEpoch/outbox撤回、共享部署及商业质量仍分别待接或待验，不把本批私有读链记为G5全部完成。[现行交接](R-1023-04-conversation-assets-integration.md)。

2026-10-26现行核对：[双机同步与32组剩余执行清单](2026-10-26-sync-and-remaining-work.md)区分已入主线、原活跃尾修、当前部署与真实未完。下方旧时点保留历史；DOCX/EPUB、多图准入、#features/CI及多项修复已有新证，不再从旧列表重复开发。

2026-10-25第三批接续：纯正文DOCX、当前保存话题JSON/Markdown导出、同卡2..4图整批准入、IndexedDB跨页操作槽和标准Brief/固定参考事务复用已合候选；最新统一验收与实际Git交付见[R03执行交接](R-1024-03-unfinished-completion.md)。下列32组仍按各自关口收口，源码/隔离证据不代替共享部署、材料、实体跨机或用户品质评阅。

2026-10-25接续：用户已在R-1024-03授权全权完成本表32组，源码汇合、节点关系、模型资料、正式进度和归档恢复已向前推进；现行逐项执行及仍未验条件见[固定执行交接](R-1024-03-unfinished-completion.md)。以下为10-24整理及后来各原任务补记，不将本批代码/隔离验证当全部完成或共享部署。

整理日期：2026-10-24，America/Los_Angeles。接收人：项目所有者及后续开发工具。关联 R-1021-09，沿原任务交接要求继续，不新增业务开发授权。

用户原话：「把没做完的任务写成文档 统一交给我」。下面集中列出尚需接续的工作、已做部分、下一步和完成标准。可以直接把本文交给下一位开发者；无需逐个翻旧聊天才能知道从哪里继续。

## 先看这六件事

1. **保住现有现场，再接集成。** 原目录仍有其他任务源码和运行数据；R12 的独立集成树还在合并。不要用旧目录整文件覆盖最新主线，也不要接管它的合并。
2. **已推源码不等于已经上线。** 会话服务器草稿、图标、制作记忆、导演采用、道具与跨子工程整合等，分别核分支、主线、实际运行版本。
3. **优先完成已有成果的主台验收。** 工具人物/口型页面、个人智能体、资产低权限等仍缺具体实测；正常资产三页和消息主 API 已有通过记录，不从头重做。
4. **原未知结果先查原任务。** 产品团队的 529、导演的 94 积分预留、旧连续性任务及其他 unknown 都保留原 ID；不能另建任务冒充恢复。
5. **收费按各任务原批准管理。** R12 的最多 12 次 / 3504 积分仍待明确批准；其他任务已用完的商业额度不能挪来使用。
6. **方案与视觉评阅单列。** 设计稿待评阅不等于全部开发已经获批；自动测试通过不等于用户认可视觉或作品质量。

以下顺序是建议接续顺序，没有承诺工期。任务的五档仍以原台账为准；本文不另计算完成率。

## 交接基线与现场

| 范围 | 本轮核对结果 | 接手时的处理 |
| --- | --- | --- |
| GitHub 主线快照 | `c5a4e889c6dcf6f2400590c5d935837aff692522`；已 fetch，并与远端 master 回读一致 | 后续先取当次最新版本，不能永久锁定此 SHA |
| 原共享目录 | `C:/Users/qianye/Documents/ChatGPT/orafo`，HEAD `384f300d`，与本轮冻结主线分叉，本地 1 / 远端 178；有其他任务改动 | 本轮只读；没有清理、切分支、合并、暂存或接管这些差异 |
| 本文工作树 | `C:/Users/qianye/.codex/worktrees/unfinished-tasks-handoff/orafo`；初次文档分支 `codex/unfinished-tasks-handoff-20261024`，本次主线集成 `codex/integrate-unfinished-handoff-20261024` | 只修改本次总交接及登记文档；提交与推送以末尾交付记录为准 |
| 部署记录 | 根目录记录过 R12 受控 v6；更晚 GitHub 记录了开发者管理、36 岗文字及 9 岗 10 通道媒体的兼容发布 | 都是各自验收时点；不能按早期 R18/R12 二进制、PID 或迁移清单回退后来部署 |
| 本轮即时探测 | 对本机 `127.0.0.1:8790/health` 的只读请求被拒绝连接 | 当前服务可达性需接手重新核对；本文没有启动、重启或修复服务，也不据历史报告声称此刻健康 |
| 同步目标 | GitHub 为唯一日常主仓，原 Gitee 仅保留旧仓和历史 | 不再因旧交接中的 Gitee 推送失败回退日常同步目标 |

来源优先采用同一任务较晚的实际回执。根目录台账、独立树和主线存在时间差；下面已经按内容校准，不能仅凭一份较新的汇总文件倒推所有任务状态。

## 一 待集成部署与原任务收口

### 1 源码汇合与运行版本核对

关联 R-1021-09、R-1023-02/03，协调 R-1018-12。

- **已有成果：** 日常主仓已切 GitHub；集中整理源码和历史冲突曾完成过一轮。当前仍有后续独立工作。
- **未完成：** R12 集成树未提交推送；R18/R22 等在原目录的晚到改动需要按路径确认是否已纳入；会话服务器草稿、图标等独立成果另见下文。
- **下一步：** 由原集成人冻结本轮输入、保全 dirty 与 index、逐项比对已纳入/未纳入文件，完成受影响回归，再提交推送并回读。部署按运行负责人交接串行进行。
- **完成标准：** 每份成果能指到提交、主线是否包含、实际部署是否包含和验收回执；遗漏明确列出。不能用「已同步全部」代替逐项归属。
- **接续入口：** [最新版接手指令](home-development-prompt.md)、[集中整理记录](R-1023-03-local-consolidation.md)。

### 2 沙箱 浏览 工作区 三岗协作

关联 R-1018-12。

- **已经完成：** 受控主台 v6 的免费网页下载、Python 41→42、检查点恢复与停止链有真实记录；三库各自快照隔离恢复、行数和哈希一致。不能再写成只做了隔离首批。
- **未完成：** 固定 Canvas 的 7 个失败及相关条件跳过尚无新通过回执；按原版本/哈希恢复依赖的后续验证仍待收口。真实 MiniMax 三岗含局部返工整链未执行。W6 登录外部效果、物理跨机灾备及商业质量未验。
- **下一步：** 先由原负责人补 Canvas 剩余验证及最终集成检查。商业整链只在原报价明确批准后准入：最多 12 次、3504 积分、每次最多 2048 输出 token，不暗增计划。
- **完成标准：** 逐身份记录通过/失败/跳过；真实链核工具回执、原 child、返工依赖、结案和账本保护。不能把跨版本专项拼成一次完整全绿。
- **接续位置：** `C:/Users/qianye/.codex/worktrees/r12-main-integration/orafo`，其 `docs/handoffs/R-1018-12-workspace-browser-collaboration.md` 的现行段优先。原 `b7f835c4…` 报价准入仍为 0，原 unknown/held 保留。

### 3 会话服务器草稿成果集成

关联 R-1021-16、R-1023-04。

- **已经完成：** 个人/节点/剧本存档、55 轮历史翻页、原任务恢复、服务器草稿保存、冲突保留两份及双标签账号隔离已在独立环境验过；3068 项前端通过，3 项条件跳过。
- **未完成 / 诚实状态（2026-10-30 复核）：** 个人游标分页、节点归档/搜索/草稿/导出等主线能力已在 master 侧落地（见 [产品接线状态](R-1021-16-product-wiring-status.md)）。B5 已说明 PR5 全量合并不安全、仅挑了 adversarial 晚结算测试；**不要再把「整支 wave1 未合入」写成唯一缺口**。
- **下一步：** 个人同步删除（154）、read-state（155）、个人服务端 fork lineage（156 POST forks）已接（见接线状态）；剩余大项：DeletionMarker 异步清理（pending+诚实空错已有，见 Batch F/G）、节点删除/fork 产品（拒绝头已有，禁假硬删）、fork 历史前缀自动合并、个人删/fork UI 深化、硬滚动同步（Batch K when-present + Batch L tip-not-ahead relativeOffset restore 已有；无条件全量/连续 persist 仍残）、跨设备附件、20/40/4000 全量迁离。工程内嵌 `forkConversationThrough` ≠ 服务端 fork。
- **完成标准：** 空本地缓存仍可从服务器找回个人/节点记录；冲突不覆盖本机输入；账号 A→B 后旧内容与晚到响应不能进入 B；删除后晚到回执不得复活正文。
- **分支位置（历史）：** `codex/conversation-history-wave1`；现行以 master + [B5](B5-conversation-history-wave1-merge.md) + [接线状态](R-1021-16-product-wiring-status.md) 为准。

仍缺大项：DeletionMarker mixed/cron 全链路/节点删除、fork 历史前缀自动合并/节点 fork、个人删/fork UI 深化、无条件全量硬滚动（K+L 薄切片已有）、DeletionMarker mixed-kind 诚实态、跨设备附件原件同步。节点侧归档/搜索/导出与个人游标分页、个人同步删除闸门、个人 read-state、个人服务端 fork lineage **不能再写成未实现**；删除水位与晚到回执不得复活已删除正文。

### 4 十项工具 长期人物 UGC口型

关联 R-1021-22。

- **已经完成：** 十项入口和参数、原 ID 恢复；RIFE/Real-ESRGAN 真实小样；人物固定版本、基准引用与实际参考消费；MuseTalk 非 root 真实 0.4 秒技术小样和 PG/HTTP 恢复。不能再写 MuseTalk 从未推理。
- **未完成：** 正常完整页面的桌面/390/320、表单/报价/取消/运行中停止/刷新恢复；动态 UGC、商业口型及跨镜人物一致性质量；标准 Dockerfile 完整可复现构建。迁移 123 只在隔离库验证，未随本任务部署主台。30 秒/4K/GPU 等大规模能力未验。
- **下一步：** 按用户「页面稍后检查」安排补真实浏览器；先验证普通表单与原操作查询，再用合适动态素材做质量评阅。集成人先核兼容发布与迁移范围。
- **完成标准：** 三个引擎的 ready 与真实来源、输出摘要、原 ID、取消状态一致；结果仍为未采用候选。0.4 秒静态肖像的下半脸平滑不能作为商业对嘴合格证据。
- **来源：** 原目录 `docs/handoffs/R-1021-22-creative-tools.md` 的 10-24 技术收口。

### 5 个人智能体主台完整验收

关联 R-1020-35。2026-10-30/31 Batches A–N 审计交接：`2026-10-30-personal-agent-batch-{A,B,C,D}-*.md`、[Batch E ledger](2026-10-30-personal-agent-batch-E-ledger.md)、[Batch F soft-jump + DeletionMarker pending](2026-10-30-personal-agent-batch-F-soft-jump-deletion-marker.md)、[Batch G honesty + prefs](2026-10-30-personal-agent-batch-G-honesty-prefs.md)、[Batch H DeletionMarker async cleanup](2026-10-31-personal-agent-batch-H-deletion-marker-async.md)、[Batch I export revoke](2026-10-31-personal-agent-batch-I-export-revoke.md)、[Batch J outbox tombstone](2026-10-31-personal-agent-batch-J-outbox-tombstone.md)、[Batch K hard-scroll when-present](2026-10-31-personal-agent-batch-K-hard-scroll.md)、[Batch L relativeOffset restore](2026-10-31-personal-agent-batch-L-relative-offset-restore.md)、[Batch M mixed-kind honesty](2026-10-31-personal-agent-batch-M-mixed-kind-honesty.md)、[Batch N unconditional hard sync](2026-10-31-personal-agent-batch-N-unconditional-hard-sync.md)、[Batch O node sync tombstone 硬删薄片](2026-10-31-personal-agent-batch-O-node-hard-delete.md)、[Batch P continuous scroll-persist same-seq PUT](2026-10-31-personal-agent-batch-P-continuous-scroll-persist.md)、[Batch Q node sync-fork 薄片](2026-10-31-personal-agent-batch-Q-node-fork.md)、[Batch R CLEAR-by-inventory parked](2026-10-31-personal-agent-batch-R-parked-clear-inventory.md)、[Batch S dual-account desk checklist + push unlock](2026-10-31-personal-agent-batch-S-dual-account-desk.md)。**五档不假升：隔离证据 ≠ 主台验收。**

- **已经完成：** 固定源码验收与主台临时记忆新增、更正、启停、重复启用拒绝、刷新回读；验收两条记忆最后均停用。
- **隔离已验 / 隔离部分已验（2026-10-30/31 A–Q；均标 主台未验；Batch R = parked CLEAR-by-inventory；Batch S = dual-account checklist + local re-PASS / push unlocked）：**
  - A 记忆闭环：`compilePersonal` 围栏+工具路径（正文非自动注入属设计）；NL 意图单元；harness PG 遗忘/撤回；历史 fallback+工具（见 Batch A）。
  - B §5 切片：HTTP 审阅生命周期与跨账号隔离；Command GET/unknown；ForgetPurges；data PersonalAgent/Memory（见 Batch B）。**未本轮实测** 原报价/Meter/支付。
  - C 个人会话删除确认 + fork UI（unit/mock）；阅读 tip 仍为软提示非硬滚动（见 Batch C）。
  - D member vs personal 客户端边界（unit/mock）；member 下拒个人私写；settings/memory-intent 仅轻量 `:member:` 命名空间拒绝，未打 mem-*（见 Batch D）。
  - F 软跳到上次读到 + `relativeOffset` PUT 路径；DeletionMarker **pending** 同事务写入（mig **159**）+ 会话内 soft refuse（unit/mock + harness PG）。**仍非**硬滚动自动同步；**仍非** DeletionMarker 异步清理/导出撤权/outbox 扫墓；节点删/fork 未做（见 Batch F）。
  - G hard-scroll 诚实收口（「仅软跳提示…自动硬滚动未就绪」）；DeletionMarker async/export/outbox **空错/拒绝态**（code-only，保留 mig **159**）；node delete·fork **拒绝头**（禁假硬删）；**prefs GET/PUT** `/personal-agent/preferences` 字段 `personalMemoryEnabled`（mig **160**）+ 非禁区 `personal-memory-prefs.ts` 供 mem-2；workspace 勾选改走真实 API（见 Batch G）。
  - H DeletionMarker **async cleanup 薄 worker**：`ProcessPersonalDeletionMarkerOnce` 仅处理空 `affected_refs`（pending→processing→done / `ran_empty`）；export revoke / outbox 仍 `not_ready`；**不宣称全链路**；硬滚动 auto sync 仍 residual（产品仍 soft-only）（见 Batch H）。
  - I DeletionMarker **export revoke 薄 worker**：`ProcessPersonalDeletionMarkerExportRevokeOnce` 仅处理全为 `kind=export` 的非空 `affected_refs`（pending→processing→done / `ran_refs`，`backup_expiry_status=export_refs_revoked`）；outbox/mixed 仍 pending；**不宣称全链路**；硬滚动 auto sync 仍 residual（A）（见 Batch I）。
  - J DeletionMarker **outbox tombstone 薄 worker**：`ProcessPersonalDeletionMarkerOutboxTombstoneOnce` 仅处理全为 `kind=outbox` 的非空 `affected_refs`（pending→processing→done / `ran_refs`，`backup_expiry_status=outbox_refs_tombstoned`）；export/mixed 仍 pending；**不宣称全链路**；硬滚动 auto sync 仍 residual（A）（见 Batch J）。**仍非**硬滚动 worker / mixed 扫墓 / cron 全链路 / 节点硬删产品。
  - K hard-scroll **when-present** 薄切片：tip-ahead + DOM 已在 → one-shot rAF；软跳 CTA 保留；`data-sync` 诚实升级（见 Batch K）。
  - L **relativeOffset restore**（tip NOT ahead）：persisted `anchorItemId` + fraction → when-present 恢复；tip-ahead 路径仍 `relativeOffset:0`；`data-sync` ∈ `relative-offset-restore` / `awaiting` / `applied`；re-PUT measured offset；**不宣称**无条件全量硬同步 / 连续 scroll-persist（见 Batch L）。
  - M DeletionMarker **mixed-kind 诚实态**：`classifyAffectedRefs` / `honestyForAffectedRefs` + harness `InspectPersonalDeletionMarkerMixedKindOnce`；mixed → `partial`、unknown → `refused`、unreadable → `error`、empty → `empty`；**停留 pending**，不宣称 done / full-chain / cron（见 Batch M）。
  - N **无条件 open-path hard sync**：`planUnconditionalHardSync`（tip-ahead OR relative-offset）+ when-present 应用；DOM 缺失 → awaiting；umbrella `data-unconditional-*`；软跳 CTA 保留；连续 scroll-persist = helper + debounce only（same-seq PUT 仍 residual）；**不宣称**跨设备/主台全量（见 Batch N）。
  - O 节点会话**同步墓碑硬删薄片**：mig **161** `deleted/deletion_epoch/deleted_at` + harness `DeleteNodeConversation` + HTTP DELETE honesty（syncTombstone=applied；DeletionMarker/cron/full-chain=not_ready）；list/archive/GET/write gate；workspace `data-node-hard-delete=sync-tombstone`。**仍非** DeletionMarker cron/全链路；**仍非** continuous persist PUT 产品完成；节点 fork 仍拒绝；勿碰 mem-2 / conversation-history*（见 Batch O）。
  - P **continuous scroll-persist same-seq PUT**：`shouldSkipSameSeqReadStatePut` allows same lastReadSeq relativeOffset/anchor update; honesty empty/skipped/applied/conflict/error; debounce 280ms + `data-continuous-scroll-persist=*`; **not claimed** DeletionMarker cron/full-chain / cross-device/desk GREEN (see Batch P).
  - Q **node sync-fork 薄片**：mig **162** fork lineage + harness `ForkNodeConversation` + POST `/node-conversations/{id}/forks` honesty（syncFork=applied；DeletionMarker/cron/full-chain=not_ready）；client `data-node-fork=thin-prefix`；**不宣称** DeletionMarker cron/全链路 / 主台 dual-account GREEN（见 Batch Q）。
  - R **CLEAR-by-inventory parked**（docs-only）：扫描后无可本地个人智能体诚实薄片；仅剩 DeletionMarker cron/full-chain **禁假升**、主台 dual-account/跨设备 **WAITING**（**无** agent-33 tip/steps）、mem-2 / conversation-history* 勿碰、payment/image/Meter 另轨、mig 159–162 勿 push。CLEAR K–Q tips：K `edfeb7772` / L `dfa15c925` / M `2506e5599` / N `4689858cc` / O `008159066` / P `e77a15c78` / Q `daf67b42b`（见 Batch R）。
  - S **dual-account desk checklist + push unlock**（docs + local harness）：主台双账号验收清单（隔离/遗忘 H–J+M / history·read-state / hard-scroll K–N+P / node tombstone O / node fork Q / prefs G / delete·fork UI C / member D）；本地 go test harness+httpapi exit 0、vitest 131 PASS；live desk = **WAITING-33-live**（agent 33 持有浏览器）；admin 解锁 push mig 159–162 + K–Q；**不宣称** DeletionMarker cron/full-chain / dual-account GREEN（见 Batch S）。
- **未完成（主台未验及大项；Batch S：push 已解锁；双账号 desk 进行中由 agent 33）：** 共享主台 / 双账号浏览器上的 NL 记忆审阅→POST、模型实际读取记忆正文、零费用遗忘后新 Run 无旧文；原报价确认、图像任务及费用/刷新找回（不冒充已恢复）；DeletionMarker **cron 全链路**（async cleanup 空 refs = Batch H；export revoke = Batch I；outbox tombstone = Batch J；mixed-kind 诚实态 = Batch M；仍非 cron / 完整删除链）、跨设备/主台全量硬滚动仍残（Batch N 无条件 open-path when-present 已有；Batch P same-seq PUT thin slice shipped; cross-device/desk hard sync still residual）、节点 fork 薄片已交付（Batch Q mig 162 + POST forks honesty；DeletionMarker cron/全链路仍残）；mem-* 记忆管理页改写（prefs API 已就绪，见 Batch G / mem-2 接线）。两项冲突/读取提示只有本机修复草案。
- **下一步：** Batch S 已交 checklist + 本地 harness；**agent 33** 继续主台双账号浏览器验收；零费用生命周期与双账号隔离先验。合并列车见 push/PR。支付/图像商业恢复与旧任务另轨。沿用户决定，原负责人完成集成后再安排受控部署。
- **完成标准：** 原报价与批准绑定，unknown 沿原 child 查询；关闭/遗忘后没有继续消费失效记忆；草稿和晚到响应不串用户。旧商业额度已经耗尽，新增调用另报实际报价。**不能把隔离 unit/PG PASS 写成主台已验。**
- **来源：** 原目录 `docs/handoffs/R-1020-35-personal-agent-main.md`，主台预检及未验清单；A–P 审计 tip 见各 handoff；E ledger `4236f995b`；F `9b5f04a7a`；G `147ec20cf`；H `105950252`；I feat `96217c360`；J feat `6814b6a57`；K feat `3c9ad83e7`；L feat `5b9a51238`；M feat `70de144c7`；N feat 见 Batch N tip；O feat see Batch O tip; P feat see Batch P tip; Q feat see Batch Q tip; R = CLEAR-by-inventory parked docs tip; S = dual-account desk checklist + push unlock (confirm `git log -1`)。

### 6 产品团队原529任务与真实自主执行

关联 R-1021-06、R-1020-31。

- **已经完成：** v3 开发/隔离检查/跨日报接续已有代码和独立证据；主台配置保存/刷新与重启回读已验。不能继续写「只有角色讨论」。
- **未完成：** 获批试跑 3 次成功，第 4 次上游 529；该商业链尚未进入实际自主改码/检查。原 45 积分已结、32 预留待核；旧工作室/旧任务恢复、商业开发质量未验。
- **下一步：** 只核原运行、供应商票据和结算；AI/日程原关闭状态保持。未经新批准不能另起第二次试跑或换模型补跑。
- **完成标准：** 原 unknown 有明确终态或继续如实待核；不能把 77 当最终费用。真正改码/检查要留修改、检查命令、结果、恢复及跨日报原任务证据。
- **来源：** [主台试跑交接](R-1021-06-main-activation-attempt.md)；独立树 `C:/Users/qianye/.codex/worktrees/product-team-execution/orafo`。本地恢复提交 `e73bafe2` 未被本轮冻结 master 包含；即使主线有同类实现，也需核是否包含该恢复记录。

### 7 创作团队 制作记忆与导演采用的新批次

关联 R-1023-07、R-1024-01、R-1021-07。

- **已经完成：** 岗位/配方不可变修订、CAS、校验/试装配/启停、追踪和人工评价；三岗六任务八工具；项目共享软偏好与制作经验、完整批次明确选用、实际 attempt 消费与失效/遗忘清理已入主线。
- **未完成：** 新制作记忆、导演采用链及 121/122 没有随本机 99 迁移兼容集上线；知识检索、硬事实/SourcePins、强制记忆、岗位私人便笺和自动质量灰度未开。完整跨岗专业生产线仍未验。
- **下一步：** 单独制定增量兼容发布和主台验收，核旧 Run 不换配置/检索；不要用已上线的 36 岗目录与运行入口推定新记忆链也已上线。
- **完成标准：** 从确认制作记忆、明确选择、准备、实际读取追到新原任务；停用/争议/遗忘使直接和跨岗引用按规则失效，旧任务与私有内容保持原边界。
- **来源：** [创作团队验收交接](R-1023-07-creative-team-center.md)。

### 8 道具 文字返工和跨子工程成果部署

关联 R-1023-04、R-1021-07、R-1020-09/10。

- **已经完成：** G3a 完整候选回套→独立复验→原正文人工采用；G3b 道具→指定镜头→真实参考字节；G4 受原著与真实 handoff 证明约束的跨制作子工程桥、ZIP 回开/复制均已在隔离整链验证并推主线。
- **未完成：** 共享 API/worker/主台整批升级及部署后复验；部分关闭报告聚合、纯实体/create 采用；通用跨项目媒体授权、小说道具持有人/状态账；原规划商品视觉切片已于10-25完成隔离真实页面2条、实际PNG/内层ZIP回开和原ID恢复，其共享部署/商业质量及其他领域方法仍待做。三类直接物理删除父 prop/Take/source note 的故障注入未由原 49 项覆盖。
- **下一步：** 保已有同源素材和报价准入，协调发布后验原命令、陈旧稿拒绝、独立复验、采用与撤回；通用跨工程授权另按范围建设。
- **完成标准：** 不是只在面板看到道具，须核指定镜头实际消费绑定字节；不是 task accept 就等于正文采用。不能把旧 MATERIALIZATION_REQUIRED/REVIEW_RESOLUTION_REQUIRED 结论当成仍未修。
- **来源：** [现行整合交接](R-1023-04-conversation-assets-integration.md)，优先顶部时间线/剪辑、G4/G3b/G3a新阶段。

## 二 已有产品能力的具体余项

### 9 全岗位媒体制作与专业质量

关联 R-1024-01。

36 岗专业文字和 9 岗 10 媒体通道已有本机发布及真实文件回看链；不能再列「音视频全部未接」。仍需商业供应商实际制作连通与专业内容质量、实见观察、完整跨岗生产线；音乐、音效、专业动画/绑定/合成/调色仍缺。先按每岗明确来源、输出、质量标准、返工和成本止损再验。三项媒体操作目前是 `user_confirmed_media` 授权元数据，不能当模型已能自主调用。来源：[岗位与媒体交接](R-1024-01-resource-tags.md)。

### 10 创作过程 保存分享与工程ZIP

关联 R-1021-14。

过程分页、命名版本/比较、脱敏分享发布/到期撤回、ZIP 导入并明确打开、双画布/媒体/时间线已有实现和验收，不能重新列为只定规则。剩余是普通主台专项复验、公开方法复制、与会话删除水位/outbox 派生撤回衔接、实体跨机恢复。**数据库与对象存储发布尚非原子；最终发布或 Commit 失败可能留下正式 CAS/远端孤儿，完整预留和回收协议未闭合。** 下一步用失败注入验发布失败可追踪与可恢复，不能顺手物理清理用户原件。来源：[实施交接](R-1021-14-creation-process-implementation.md)、[ZIP回开交接](R-1021-14-archive-reopen.md)。

### 11 剪辑 声音字幕与冻结导出

关联 R-1021-15、R-1020-03。

选段、插入覆盖、移动/滑移、本轨波纹预览、声音字幕、锁定/静音及真实短片/局部替换已有。2026-10-25 R04原Take选材→单处精剪/原ID恢复/明确撤销→真实Temporal 1080p MP4、固定SRT和完整ZIP普通回开已完成隔离页面验收，125/本批前端未共享部署；不再泛称普通MP4从未接通。仍缺或未验：智能模型剪辑提案、帧准确与重采样、新冻结导出协议、跨轨字幕随动/JL、普通 Runtime 交付、主台专项与跨机；FFmpeg 9.0.2 参数兼容问题需按实际环境解决。配音默认声线按角色区分、整轨采用、字幕随配音时间与样式、按秒/句用量采集继续逐项核。完成须核真实播放、保存回读及输出文件，不能以音量字段存在当听感与同步通过。来源：台账 R15、模块「配音/字幕/时间线」、R14 实施记录。

### 12 小说到连续剧与真实长书质量

关联 R-1020-08/09/10。

TXT/MD/Fountain、全书分块、资料、全部集数编排、唯一 ScriptDocument、制作交接和受限道具真实引用已有。**DOCX/EPUB HTTP 预览已接线**（`novelimport` + `httpapi` novel preview）；**PDF 仍不支持**。Word 以 DOCX 为准。真实长书的覆盖、事实、身份、时间线和道具状态质量，连续三集/整季真实模型与媒体质量仍未验。下一步先用明确授权的完整书稿核遗漏/冲突/引文/分集覆盖，再验多集连续制作。不能把 mock/HTTP 或道具窄链当全书改编质量通过。来源：台账 R08/09/10、模块「小说导入/改编/分集」。

### 13 真实连续性作品与普通交付边界

关联 R-1018-09/10、R-1016-03、R-1015-04。

C3–C6 两版 20 秒正式 Render 证据保留；完整 30 秒仍缺 S1/S2，原 1026 失败及旧 unknown 先查原票据，不重发。600 秒真实创作未完成；主观听感、小字和精确踏步尚有限制。普通 MP4 与图文 PNG/JPG/ZIP 的产品授权、画板配置及真实交付验收仍按原闸门，顶栏草稿 JSON 不等于专业交付。完整工程 ZIP 的回开已有后续实现，不能继续泛称 ZIP 从未能打开；原连续性验收包自身是否回开另核。完成标准是实际成片/图件及回开、来源与费用一致，不拿合成媒体顶替真实创作。

### 14 资产 个人中心 存储的剩余补验

关联 R-1021-18。

三页、整理/撤销、回收还原、跨工程未采用复用、51 份分页/归档、24MiB 原 ID 续传/取消、PNG/MP4 播放下载和 1280/390/320 已在主台核过。剩余：有效 viewer 会话与 bearer 的主台权限验收；免费档邀请/签发密钥的 400 不能绕过。500MiB 与单工程 503 恢复仍是旧隔离证据，若要主台覆盖需专用材料和故障窗口。视觉仍待用户。来源：原目录 `docs/handoffs/R-1021-18-account-storage.md` 的 10-24 收口。

### 15 消息中心的剩余范围

关联 R-1021-04、R-1020-38。

消息主 8790 的创建/PATCH/发布丢响应、刷新原 ID、成员权限、打开不已读、两人独立已读和归档已通过；390/320 长文与返回也有独立 origin 真实后端证据。**不再列最终主 API/真实发布完全未验。** 还需原 5173 既有登录会话全链、实体手机/当前窄屏编辑器和用户视觉评阅。Markdown 当前版本的持久化收件详情、原生剪贴板逐字及异常/并发专项与本任务一起核；旧未保存预览不能代替。来源：[消息主台交接](R-1021-04-message-main.md)。

### 16 情绪创作后续

关联 R-1021-12。

意图、节拍、信息顺序及确定性局部结构审校四项已在正常 5173 及 390/320 验过。剩专用 ScriptDocument 多块/rawCRLF 主台路径、后八项、图像区域/音视频区间、实见观察与观众反馈；结构/引用检查不证明语义和情绪效果。下一步沿现有入口与权威正文扩展，保草稿/CAS/引用失效与重定位，作品质量由实际观看/收听评阅。来源：[情绪主台交接](R-1021-12-emotion-main.md)。

### 17 三创作技能与通用Skill

关联 R-1023-10、R-1020-33。

对白、角色和第 5 次导演分镜均有真实 M3、审阅、明确采用保存及刷新回开记录；不能再列导演采用未做。原导演 unknown/held94 仍需沿原 ID 核账，5 次中 4 笔已结 95；第 6 次未授权。多块结构化对白、正式连续性卡、媒体和通用 SkillInvocation、作者编辑/导入/发布仍有限制。旧 Skill 详情 manual 路径还缺真实 HTTP 建工程后零 Run 停住、刷新恢复、主壳手机及复制逐字；第七版视觉待评阅。来源：[三技能固定交接](R-1023-10-creation-skills.md)、模块「技能与热门模板」。

### 18 社区从发布到推荐

关联 R-1019-06。

公开副本、评论/点赞/收藏/关注/屏蔽和推荐代码已有；隔离账号从发布到推荐的完整链尚未走完，权重质量待校准。先验发布/撤回、权限、互动去重、屏蔽、刷新和推荐实际使用，再评内容质量。首页示例墙和「做同款」不能当真实社区运营。来源：模块「社区资料与作品/推荐」。

### 19 会员 支付 权益与批量准入

关联 R-1016-06、R-1018-08、R-1021-17。

最新套餐外框与五档视觉已本机发布，月年价格与原确认流程保持；不能回头按旧三圆框重做。现有建单与待支付订单保留；仍需用户视觉评阅，真实支付到积分/权益入账的完整链、退款与支付适配器、普通账号日/体验额度自动发放，以及批量提交前的整批权限拦截。未配置收银台仍只是待支付订单。下一步先核实际配置与授权交易范围，验失败/重复通知/刷新回读和旧权益不变。

### 20 模型资料 参数台与CLI

关联 R-1018-01、R-1018-14、R-1016-07。

模型停用、说明及缺失名称的持久化写入仍须补齐/验收；停用只阻新请求，不能改旧 Run/报价。参数台还缺队列耗时、worker 心跳、备份时点和单次费用等采集；备份演练通过不等于参数台备份管理完成。CLI/MCP 的目录与合同已持续扩展，剩逐能力真实写入/恢复与 WebMCP 可验证浏览器条件。R-1023-05 已关闭旧 53 个 Go 失败及 1443 个条件跳过的对应缺口，不能再次列旧失败待修；供应商最终账单与实体跨电脑另核。数量、跳过和通过必须带实际执行版本。

### 21 正式功能进度页面与交付监督

关联 R-1020-12/13/20/30。

独立文档脑图和生成/校验已有；正式工作台 `#features`、服务端权限/私有投影与统一 CI/发布阻断尚未接，历史关联及未核细项继续补证。下一步复用原四份账做受权只读页面，再接过期、断链、重复编号等交付失败条件。完成标准含匿名/无权拒绝、来源白名单、刷新和桌面/390/320；不能因本文存在就升成正式产品模块。

### 22 知识 热梗和可用创作资料

关联 R-1020-14/31/32/36、R-1021-01。

热梗/榜单/简介和机制研究已有，但大量条目尚未逐条核验、未成为可用知识；部分短剧只有题名，不能编剧情。继续核来源、时间、可借用机制、适用情境和撤回/过期，再接到实际创作读取。Council 行动完整事件历史、跨日报引用与回访仍需补；旧定时「明日未到」不能照抄成今日阻塞。八段视频号 MP4 未取得属于资料获取缺口，不等于自动获批抓取或导入知识库。

固定 30 秒 MP4/SRT 已有实际产物，不能再列成未出片；剩主观听感、创意视觉/观众效果评阅与原 S6 held340 核账。术语、原创种子及岗位语料新合同仍只定规则，不因资料汇编自动开放。

## 三 页面与设计待评阅

### 23 帮助 联系 传输台与工作室

关联 R-1021-19/20、R-1023-09/11。

- 帮助已扩到 43 主题/14 篇说明、32 受控打开动作和返回原创作保 DOM/RAM 草稿；Apifox 尚无项目/URL，未创建发布。刷新、重启、跨机草稿不因帮助往返而获得保证。
- 联系渠道未配置，反馈 received 仅站内存档；若要实际外联，需真实渠道。主台窄屏/现行视觉与反馈回读按当前版本补验，不重复列成反馈从未落库。
- 传输台仍需实际上传/下载与本浏览器记录完整链；交给浏览器不等于磁盘保存，不是跨端全量。
- 传输台/智囊团/参数台已按改口归开发者中心并验普通 owner 拒绝；后来后台/worker 和今日日报 21 次/305 积分也已有记录，不能沿旧段写仍全关闭。接手先核当前运行权和原配置。
- 下一步集中组织一次真实宿主回看；所有页面视觉仍需用户评阅。来源：[帮助固定交接](R-1023-11-help-apifox.md)、[开发者中心](R-1023-09-developer-center.md)、原目录 R19/R20 交接。

### 24 侧栏 浮层与画布性能

关联 R-1021-21、R-1021-08、R-1020-11、R-1019-02。

侧栏第二版和代表组件手机已验；还需最终主台整壳 390/320、真实非 owner/非零未读、真实设置/建工程链和用户视觉评阅。节点底栏/手机外点关闭、完整媒体状态矩阵、全部动作撤销及 200 卡/500 线 p95 未逐项验完。旧 320 顶栏横溢先在当前版本复现，失败才修。弹出卡内部不关、点另一个控件关闭且该控件动作继续；确认框不跟随空白点击关闭。

R-1020-15 的旧远端画布恢复专项最后由用户确认关机；若继续该专项，先核原数据库/媒体/6 个 Workflow 与变化旧行归因，再部署已做的最小恢复补丁并验跨访问来源刷新原候选。该历史机器的停机不等于当前所有本机部署停机；已耗尽文字额度的部分仅查原任务。

### 25 画布图标分支

122 张重绘、关键区域接入、74 项检查及打包同源已有，`codex/canvas-icon-design` 已推，交付 `aab98154`；本轮冻结 master 不含它。还需集成、主台整壳和每类节点状态验收、用户视觉评阅；3D 导演台及时间线独立工具未全面替换。该分支沿历史 `R-1021-12`，与现行情绪编号撞号，集成前按记录校正规则归一，不能覆盖情绪需求。来源：`C:/Users/qianye/.codex/worktrees/canvas-icon-design/orafo/docs/handoffs/R-1021-12-canvas-icons.md`，聊天《优化画布相关图标》。

### 26 品牌命名 图标与定稿

关联 R-1020-39。

中文「梦绘星图」、英文 **somart** 已固定（2026-10-27 原话，2026-10-30 Kane 再确认）。Elvo / SkyEtch 等仅历史提案。2026-10-30 Kane **否决图标 16/18/19**，方向为**避免通用眼睛与相机符号**；新图标由父代理 GenerateImage 推进，本流不生图。13–15 与 29–34 仍可作非眼/非相机参考，均非定稿。SVG、小尺寸与正式应用未验，**不能替换产品品牌 UI**，不作商标/域名结论。来源：[现行品牌交接](R-1020-39-brand-icon.md) 2026-10-30 节。

### 27 通用创作平台与电影语言方案

关联 R-1021-13、R-1021-02。

通用创作已继续细化到权威对象差距、编译/增量返工、五场景交付与实施决策；电影语言的导演意图、调度、镜头合同、模型适配、声音剪辑和视听验收也有方案。当前新增部分仍只定规则、待评阅。后续从明确首条纵向链及数据/命令/状态/验收合同继续，复用现有道具、团队、导演文字、Comic 静态导出与 Graphic，不重新造平行权威对象；本次总交接不把设计自动转成全面开工。来源：[通用创作交接](R-1021-13-general-creation.md)、[电影语言交接](R-1021-02-cinematic-language.md)。

### 28 节点关系查看

关联 R-1023-06。

一跳高亮、上下游、版本/证据、路径和影响已有合同；业务接口和普通画布未接，仍只定规则。实施时区分计划引用、实际输入、采用和入片；查看不能启动模型、改布局或重派任务。完成标准是能从真实节点追到有权限的原对象与来源，失效引用说明清楚。来源：`docs/design/2026-10-23-创作团队系统/05-关系画布与开发者总览.md`。

### 29 Dify工具与插件页面

关联 R-1023-08、R-1024-02。

R5 插件详情、六项本机文本/JSON/regex/math/SVG/QR 工具已更新并验真实复制/下载/解码及窄屏。剩视觉评阅、外部四候选的真实配置/权限和需要时的连通；本机结果到工程/Agent 的自动流转尚未实现，也未由本次交接自动获批。保持 8 准备/4 禁用和 manual；配置不等于商业连通，受限字段路径非完整 JSONPath，SVG 非 ECharts。来源：[Dify页面交接](R-1023-08-tools-dify-redesign.md)、[六项本机工具](R-1024-02-dify-local-utilities.md)。

## 四 跨电脑与后续能力

### 30 新电脑接手与数据实际放置

关联 R-1021-09、R-1021-11。

规范、七节接手指令、数据留家检查/放置脚本已有；新电脑 Git 权限、锁依赖安装、规则实际载入、隔离测试档、双向续做和数据恢复仍需实操。家里数据目录是否已配置必须现场核，不能沿旧文假设已放过去。完成须核代码交付 SHA、数据库与媒体对应、原 Run 找回及账号隔离；聊天/个人技能/凭据不随 Git 自动迁移。不改写已推送历史，不搬独立嵌套仓库。

### 31 库里已有或仅规则的专业能力

这些是后续范围目录，不是一批已获准立即开发的任务。接续前逐项确认当前适配器、普通入口和真实验收，不能按迁移/路由存在报已交付。

| 方向 | 尚需落实的产品链 |
| --- | --- |
| 商品视觉与品牌资产 | 商品事实/同Asset来源、三画幅/两背景、单张返工、原ID恢复及真实PNG/内层ZIP回开已隔离验收；尚余共享部署/商业质量与品牌母版/角色资产包普通入口 |
| 专业图像 | 调整栈、重打光、全景与实际素材/候选/采用流程 |
| 长内容与音频 | 拉片、纸上剪辑、长视频再剪、访谈播客、分离混音与控制材料 |
| 多形态作品 | 宫格、漫画、MV、动态包装、课程、系列正史/多语言、游戏素材与旁白方法的普通生产链；已存在的 Comic/Graphic 能力保持原边界 |
| 专业编排与上下文 | 提示词作者台、领域方法切片、通用 SkillInvocation、时点记忆/上下文、创作决定/评议、自动多卡助手 |
| 外部制作与交付 | 3D 导演台/外部往返、专业剪辑、性能及可恢复交付；不因本机有接口就开放远程编辑 |

依据为现行模块表「库里有接口，页面不当交付」及三份操作细项。人物口型、道具、过程/ZIP、剪辑等已经在前文单独更新，不能从这张范围表推回「全部没做」。

### 32 语音 获客与版本验收

真人麦克风重录、剧本分类/关键词及推荐在登录编辑器里的实点仍需按原专项补验。获客页布局已验，但作品槽尚非本账号已采用画面，小红书扩批未做；只能使用有权宣传的真实作品。发行身份已有 VERSION 与探针，当前无 `v0.4.0` 标签；正式标签与每条链真实成片验收另行按发布范围完成，不能因本文提交而报正式版本交付。

## 已关闭的旧待办 不要重复开发

| 旧说法 | 当前接续结论 |
| --- | --- |
| 资产三页、回收、复用和批量整理尚未做 | 已主台正常链验收；只补第 14 项列出的范围 |
| MuseTalk 从未实际推理 | 真实技术小样已成功；页面和商业质量仍待验 |
| 消息主 API/真实发布仍未验 | 主 API 与真实页面有界专项已过；补原5173会话等剩余范围 |
| 情绪模块全部只设计 | 四项文字首批已正常主台验收；后续范围另列 |
| 全量历史、工程ZIP回开、剪辑都尚未接线 | 已有相应实现；服务器草稿集成、原子发布、跨机和专业剪辑仍需继续 |
| 道具到镜头、文字返工回套与独立复验仍是断点 | G3a/G3b/G4 隔离链已修并入主线；剩共享发布和扩展 |
| 所有智能体只有静态目录/文字方案 | 36 岗文字、9 岗 10 媒体通道已有兼容上线；商业质量/完整生产线另验 |
| 旧53个Go失败、1443个条件跳过仍全部待修 | R-1023-05 已逐身份补证关闭；保各自版本回执，不虚构一次全量全绿 |
| 仍等待第5次导演分镜批准 | 第5次已成功采用回开；原unknown待核，第6次未授权 |
| 以后还要推Gitee或部署10.88.0.6 | 日常主仓改为GitHub；开发者中心目标已改本机，旧目标不继续排 |

## 保留的权限和不做范围

当前未完成清单不新增付费、自动采用、unknown 重派、物理清理或共享服务起停授权。已有明确授权仍沿原任务有效，不为普通接续重复询问。

手机 App、远程部署、自研模型、多人实时编辑/真实光标、所有权移交、分享后远程改工程等仍按原不做范围；R14 只读过程分享与当前受限连接目录是各自例外，不能泛化成开放公共市场或远程编辑。品牌名称、视觉、创作品质待用户评阅不由开发者自行通过。

## 交给下一位开发者的执行话术

> 接手 ORAFO 前先读 CONTRIBUTING、AGENTS、OpenWolf、STATUS 与本文。取得当次 GitHub 最新代码，同时保留原目录脏树、R12 既有合并和所有运行数据。先核实际服务/冻结目录与负责人，再说明认领本文哪几项、文件范围及验收办法。已经完成的消息、情绪、道具、回套、ZIP 和媒体成果不要重新从零做；待集成分支逐项比对。仅继续已有授权工作，真实收费按原任务报价，unknown 沿原 ID。完成后更新固定任务交接及本总交接的相应结论，显式暂存本任务路径，提交推 GitHub 并回读，分别报告源码、部署、实际验收和待用户评阅。本文本身不授权接管他人的合并或重启服务。

## 来源与覆盖范围

- 主线以 `c5a4e889` 的现行台账、模块表、对象闸门、README 和 `docs/handoffs` 为基础，补最新聊天结果与本机独立树。覆盖 ORAFO 项目；不包含其他项目或无法访问的私有会话。
- 独立成果读取了《核对这些工具是否齐全》《沙箱功能需要做一遍 好好研究manus最新的架构 设计出比manus更强的智能体》《研究并设计对话缓存模块》《重新设计消息页面》《优化画布相关图标》《检查产品团队是否生效》的可见近期结果；这些是摘要核对，不是聊天全文迁移。
- 原目录 R12/R18/R22/R35 的较晚本机记录用于补主线缺项；更晚主线的管理/媒体发布也单列，不能认为两份目录中的运行状态相同。
- 原始总审计的八项工作包已逐项比对后续记录；过时结论在前表明确关闭。三份操作细项保留为逐操作追查入口，不用条目数算完成率。
- 首轮仅做文档整理、只读 Git/聊天/健康检查；本次按用户追加授权进行文档主线合入。历史测试和部署均保留来源，不写成本轮重跑通过。服务拒绝连接、当前不可达环境、未获费用批准和用户待评阅均留在清单。

## 本文交付记录

本文件及 README、AGENTS、CLAUDE、需求进度记录和全局交接在独立文档分支 `codex/unfinished-tasks-handoff-20261024` 维护。`features:build` / `features:check`、暂存数据边界与差异检查已通过，18 个本地链接有效，32 个任务编号连续，986 条可比较进度记录均未改变五档。提交及远端回读按该分支实际 Git 历史核对，不要求交付 SHA 写入它自身的提交；原业务目录和运行数据不随本文提交。

2026-10-24 接续：用户明确要求「把这份总交接文档合入主线并推送到GitHub，方便家里电脑直接读取，别动现有开发和运行数据」。在本独立文档树从 fresh `origin/master`（本次为 `c5a4e889`）正常合入原文档提交 `4878d91b` / `4994da69`，仅加主线发布记录和家里接手入口，再生成校验投影；不在原开发目录切分支或处理 R12 的既有合并。主线固定入口为 [未完成任务总交接](https://github.com/SKYMIRRORA/orafo/blob/master/docs/handoffs/2026-10-24-unfinished-tasks.md)。实际合入提交与远端 master 回读从 Git 历史核对；家里电脑实际读取、继续开发及运行数据恢复仍需在家里现场验收。

合入核对：16 个文件均为文档/生成投影；生成及校验通过，两个交接入口共 23 个本地链接有效，986 条可比较进度没有升降档。原共享目录的 81 项和 R12 集成树的 281 项已变文件原件摘要、两树 HEAD/index/工作状态及 R12 原 MERGE_HEAD 与本轮开始一致；本轮没有部署、服务起停或运行数据操作。
