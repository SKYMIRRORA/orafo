# R-1029-02 全面开发完整 — 执行交接

2026-10-29 建立。用户原话：把缺失、做的不够好的部分全面开发完整。执行队列＝[页面设计审计](../design/2026-10-28-page-design-audit.md)64项剩余（先P1后P2）＋[未完成任务总交接](2026-10-24-unfinished-tasks.md)32组。台账行 R-1029-02，分支 `codex/full-completion-20261029`。

## 边界（与总交接一致，不重复询问）

- 共享部署/迁移/发布仍唯一 CLI；付费模型、支付渠道、用户视觉与另一实体 ACK 按原门；费用/采用/unknown 原 ID 不改。
- 每项：先红后绿（vitest/Go 定向/普通 App 可行部分），同次登记台账/README/CLAUDE/AGENTS 清单，实际提交推送并双 ref 回读；不以文档、检查或静态 disabled 冒充已开发。

## 进度

### 已闭环（源码+测试通过，主站共享发布与视觉另验）

1. **G01 未知 hash 提示**：`web/app/page.tsx` 新增 `unknown-route-notice` 轻量说明（「链接 #xxx 无法识别，已回到首页。未发送的草稿和当前内容都保留」＋知道了关闭）。不 replaceState，后退与草稿保持。
2. **G02 未知开发者入口**：`resolveDeveloperRoute` 对不再匹配的 `developer/*` 返回 `{tool:null,hash:'#developer',unknown:true}`，页面提示「已不存在或已改名」并展示六工具总览；旧书签（`#transfers`、`#developer/agents/<id>` 等）映射不变。
3. **G05 开发者中心总览**：`DeveloperOverview`（六项名称/用途/真实入口卡片，不虚构运行统计），`#developer` 即总览；工具页保持六工具顶栏。

验证：`developer-navigation.test.ts` 6/6 通过（新增 unknown/总览断言）；全 Web vitest 5218 通过/1 原 skip；web typecheck 通过（顺带修复后到合并带入的 `personal-agent-workspace.tsx` `time(undefined)` 一行类型错误，机械修正）。

### 第二批（C12/W07，源码+测试通过）

4. **C12 剧本编辑器文稿内查找**：新增 `lib/orafo/script-editor-find.ts` 纯函数（字面/大小写、CRLF 原始偏移、上限、循环步进、钳制）＋工具栏查找入口＋查找条（Enter 下一处、Shift+Enter 上一处、Esc 关闭、命中计数）。查找只定位不改稿；编辑态关闭后回到打开前的光标；阅读态给全部块加锚点后可滚动命中。
5. **W07 传输台刷新保筛选**：`retainTransferProjectFilter` 保留仍在新列表中的项目筛选，仅切换账号/工作室或目标项目离开列表时回退「全部」。

验证：find 6 项与 transfers 筛选断言通过，全 Web vitest 5225 通过/1 原 skip，web typecheck 绿。

### 下一项（按队列）

- W05 待核对导入直达原操作核对；W10 约可生成数量按当前价目快照；W11 订单检索/分页/完整 ID；W14 本人反馈检索分页。
- E09 十二项专用工具普通完整表单三宽矩阵（按项补验）；E05 片场键盘路径。
- 其余 P2 按审计表顺序，32 组总交接按原执行清单接续。

## 交付记录

- 2026-10-29 第一批（G01/G02/G05）：提交 `21bbc9261429fc221dafd165055039108cfb7856` 已 atomic 推 GitHub master 与 `codex/full-completion-20261029`，两 ref ls-remote 精确回读同 SHA。合包验证：web typecheck 绿、vitest 5218 通过/1 原 skip、features:check 通过（143 现行需求）、plan:validate 0 阻断；docs:check 断链 5 条全部指向并行会话 R-1029-03 尚未入库的[智能体模块全面分析](../design/2026-10-29-智能体模块全面分析.md)，与本批无关，随其登记入库后消除。并行会话在共享清单/台账/README 的 R-1029-03 行按原文保留，未接管其三个新文档。


## 10-29 source E并行源码整合复核

2026-10-29，R-1026-02 source E 固定635整合：正常合入635317f9136145d8475c7ff69f5deb954f31b598，保双方作者及C2邀请兼容、时间与未知路由修复；E另含C2冻结后新增的查找、传输筛选及各页功能文案，不是pure-doc或C2同字节候选。四处P2已窄修：错误保持caller的原任务恢复指引、字面查找保原UTF16索引、阅读命中定位最近前置块、Enter保持查找框焦点不改正文。pure16、既有8组78项、studio、完整类型及Vite2899模块/20.82秒均exit0；同一隔离夹具四case原源全部失败（exit1），最终源4/4通过（exit0）：连续Enter保查找焦点/正文0改写，Esc只关查找、保整体与原光标，三类多行块锚均定位；API/程序传输0、原源/夹具零漂移，自有浏览器和服务器均已关闭。 后端/CLI/脚本/锁文件严格同C2，目录845/2289/767及手写排名不变，不重跑Go或重生catalog。C2 e91da7f826ee0ac2597ddc39667e32c142e0517b仍是R08唯一冻结运行候选，E只待主root正常Git发布及双ref回读。

C12原源复现Enter两次改稿、Esc落到整体关闭及段落/列表/代码第二行不定位；查找工具函数Unicode偏移和通用错误丢失原任务恢复指引亦有原红。原源pure16中3失败/13通过（exit1），窄修后16通过（exit0）；上述组件反例来自自有离线夹具，不是actual主站复现。既有78项、studio与最终type/build各自范围分列，全Web历史5225/1skip不借作E全量证明。

D此前atomic发布被non-FF拒、两个远端ref均未变，旧C0/C2/D证据保原时点。最新已获12:02Z运行回执为actual82017 dirty/head145、364表/129账本，非本源集成/CLI所apply；R3旧稳定后失败，q窗与邀请已关闭撤回，恢复仅方案未授权reset，本轮收费0，后续actual以唯一CLI新回执为准。源码检查不替专业模型、原生修稿/复验/CAS采用、视觉及另一机ACK。
