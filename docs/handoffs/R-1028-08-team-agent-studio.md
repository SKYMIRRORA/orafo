# R-1028-08 创作团队与成员智能体工作台

> GitHub候选接收：runtime/UI 尚未合入本轮主线；本页保留作者原正文与阶段报告，不代表本机独立验收或已部署。固定 source C 为 `e1e5543c41d3f1828b148b1dad56084c8812c9cb`（`origin/codex/team-agent-studio-20261028`）；Git 交付 D 尚未登记，不补造接收签名。

本轮接收判断见文末[本轮 GitHub 接收与待集成关口](#本轮-github-接收与待集成关口)。下面各阶段“当前”“本任务”“最终”均指原作者与当时冻结输入，不能替代本轮主线合后验证。

## 任务与分工

- 2026-10-28，Asia/Singapore，用户要求团队和智能体页面同步优化，每成员具备 Dify App 风格详情、提示词/工具/参数、历史多轮对话及分步资源调用。
- 基线 origin/master `f27d3f98bd2f668c9d14e7df2facb5b5c05e1a53`，独立工作树 `C:/Users/qianye/.codex/worktrees/team-agent-studio/orafo`，分支 `codex/team-agent-studio-20261028`。
- 已读 CONTRIBUTING/OpenWolf/需求规范；开工 sync:fetch 完成，plan:check 的既有 8 阻断/23 提醒不当本任务通过。
- 根集成与集中记录；runtime 负责后端不可变角色会话、配置合同及测试；agent_ui 负责共享详情、智能体目录与会话客户端；team_ui 负责团队目录、配置编辑器和路由。共用文件按此分工串行整合。
- 主目录原未提交修改保留。仅导入与本次相关的 11 份前端源作为视觉基线，均已核 base→origin/master 无上游差异：agent directory、developer center/navigation、resource tags、runner/media CSS、team CSS。其他 WIP 不接管。

## 系统接入

[设计与六项检查](../design/2026-10-28-team-agent-studio.md)。绑定角色会话复用原消息/Run/Harness，不复制执行账；专业制作沿原 Production/报价/采用。对话工具只开放实际注册适配器，原费用、权限、来源与 unknown 原 ID 规则保持。

## 当前进展与验证

2026-10-28：共享成员详情、团队目录、配置分区与绑定 persona 的持久多轮已实现。首轮独立源码验收已完成下表；当前继续补刷新后的项目/对象选择与真实正常 App 整链，最终源尚未冻结。未发真实收费调用，未变共享数据库/运行进程。

| 验证 | 当前实际证据 | 边界 |
| --- | --- | --- |
| 完整前端 | 4778 通过、3 个原条件跳过；另 Studio 脚本通过；完整类型/2849 模块构建通过 | 此为刷新范围补缺之前的输入，最终更新后另核 |
| 严格普通 App 夹具 | 4 项通过，1440/390/320，无横溢；目录、深链、均分顶栏、配置跨区保存/刷新、不自动启用、两轮历史/草稿、旧服务零 POST | 真实 Go catalog DTO，其余接口是严格合成夹具，不能代后端链路 |
| 实际 PG/HTTP/工具循环 | 新成员两轮读取、历史、原 ID/配置冻结、撤权/Meter 阻派已过 | 完整相关回归与子任务收尾审查仍在进行；自有 PG 与 loopback provider，不是商业模型 |
| 审查后修复 | 图片子 Run 发布、素材检查子 Run 启动/发布均继承持久成员父任务；原 unknown 只查原 ID | 子任务对抗测试正在补验，原发现记录保留 |

前端原条件跳过为授权本地 S6 原视频、保留的成片 predispatch 证据、授权本地原著合同各一项；不算通过。首轮浏览器夹具 cwd/精确 limit 参数、ProjectRow.name 类型错误和初版提示词首屏布局问题都留原失败并修复。相关 Go 回归首次出现自有 PG 锁容量不足，以及新来源变更测试误把实际 blocked 断言为 requires_input；前者只调整 owned PG 容量并串行复测，后者按真实阻断结果收紧测试，不放宽产品门槛。

用户已在本聊天直接授权联系「将平台生成功能全面接入 CLI」并协调上线。该维护方已接收本任务，保持唯一 shared 生命周期/SQL/apply；当前固定 6d615 API/124/head140 与 actual997/v1 前端窗口不以 141/142 为前置。本任务在原窗口结束后另做 fresh 备份、恢复预演与兼容更新，不能把当前候选说成主站已上线。

## 交付

### 最终验收，2026-10-28 Asia/Singapore

已正常合 origin/master `3121992b`，保后到身份围栏、帮助及原 WIP。完整前端 **4828 pass / 3 原条件 skip / 0 fail**，Studio、完整类型与构建通过。三项 skip 精确为授权本地 S6 原视频、保留 predispatch 证据、授权本地原著合同各一项，不冒通过。首轮 4778 仅为合新主线及项目/对象补缺之前的来源结果。

**5 项严格普通 App** 通过（23.7 秒）：1440/390/320、两目录/深链/均分导航、同一配置跨提示词/工具/参数保存、不自动启用、旧服务零 POST、真实对象明选/刷新恢复/失权重选。使用真实 Go catalog DTO，其余合成接口不冒真实后端。

**正常 App→真实 Go HTTP→隔离 PG→工具→回复→刷新** 通过（浏览器31.8秒）：1 会话、3 次明确发送、3 个原 Run、6 次 loopback 供应商请求；第二/三轮实际读到历史，刷新后第三轮保原项目/分支，另一成员为空，两目录共享同一角色历史。0 API 路由模拟/外部请求/页面错误。最终后端逐 ID 回读为 3 succeeded Run/3 turn/6 attempt/3 实际 project_list 回执，0 worker error；23 项生产源 SHA 前后无漂移。Activities 驱动不冒 Temporal 验收，loopback 不冒商业模型质量。

相关 Go PG/HTTP 覆盖角色冻结、原 ID、未知恢复、来源变更、Meter 撤权，以及旧个人上下文/历史/工具循环/图像提案/单连接。初次 owned PG 锁容量不足失败保留，仅调整自有 PG 并串行后重验；来源测试误把正确 blocked 断为 requires_input，已收紧断言。最终子任务 **3 顶层/15 子例、0 fail/skip、131.445秒**；另图片 **1 顶层/2 子例、43.394秒**。撤权后真实执行及原步恢复 0 发布/1 供应商调用，原 PNG 留 spool；旧项目权限真实 Sink 对照能登记1候选，证明原缺口。素材检查覆盖启动前、返回后撤权及未知只GET原操作。原误断言 response_received 的红例保留，改核真实 spool+dispatching，不改产品迎合测试。

OpenAPI、两份 TS 合同与 CLI catalog 已同步，后者按真实注册路由核到825操作/750路径；CLI目录、生成器和合同35项通过。features/docs/plan/data检查及最终Git验证随收据核对。源码通过、主站发布、另一实体ACK和用户评阅分别记录。

证据（私有，不入 Git）为 `.local/member-agent-ui/{web-tests-merged.json,build-merged.log,browser-merged.log,cli-tests.log,results/}`、`.local/member-agent-live/{browser-proof,backend-proof,final-counts,cleanup}.json`、`.local/member-agent-runtime/{broad-summary,final-regression-summary,children-final-summary,final-owned-production-sha256}.json`；子任务原 JSONL 由 `backend/.local/` 仅归档到根 `.local/member-agent-runtime/`。

### 私有兼容与主站窗口

维护方封存基线 manifest SHA `8aa6d1b9807013031cfbd84826e7f9d363ff0665ff525ec122038abbe20f8c6b`，sourceDigest `b86af5fcd66fb575c44a75cdf113b2a937956bd296cc945ac85f64abae929e50`，1047源/Web998。逐字节核原清单后，只在私有副本三方整合19项 UI，7项已等价/保留，其他基线字节保持。五处冲突已独审，保 actual 页头、会话身份围栏与原配置/制作；成员目录和新路由用新版。actual生成类型保留，成员客户端用严格手写DTO；新canonical完整合同另随Git。

私有兼容应用类型、2848模块构建及真实隔离后端原3轮历史回看通过，0 API写/新供应商请求/外部请求/页面错误。归档不含根测试输入和host配置，因此该类型检查仅应用源；canonical完整类型/全部测试另已验。首次工作区Zod解析别名、归档外测试输入及默认提示词尚未回读的夹具红例保留，未放宽业务schema。候选在 `.local/member-agent-release/compatibility/`，不等于未来actual运行基线。

唯一维护方已接收用户直接协调授权，当前窗不以141/142为前置；后续须 fresh备份/恢复预演/兼容核验及同源API/worker/migrate更新，再核真实主站用户交互。本任务0shared生命周期/SQL/apply；原用户项目/Council/WIP/unknown/费用/采用保持。隔离API监听归零，自有schema归零，PG仅正常停止自有容器并保卷/证据。主站部署、另一实体接收、商业品质和视觉仍待各自验收。

### Git 收据

source SHA、正常推送与远端回读在后续收据补记，不自引尚未创建的提交。源码交付不代表主站已更新。


## 本轮 GitHub 接收与待集成关口

2026-10-28，本轮只读接收 GitHub 候选 `e1e5543c41d3f1828b148b1dad56084c8812c9cb`。它含真实 runtime/UI、生成合同与迁移142等85路径增量；本轮仅保留本页和[设计原文](../design/2026-10-28-team-agent-studio.md)，运行源码、页面、迁移与测试尚未合入本轮主线。候选继续 retain，源码能力在本轮登记为“库里有（远端候选未合页）”；作者所报隔离验收并未转换成本机独立通过、共享部署或用户认可。Git C 固定为上述完整 SHA；尚无含同 C/handoff 任务记录并经本轮核对的 Git D，本轮不补造 D/E 或两实体接收签名。

需求沿原设计的“原话摘要”保留：团队和智能体页面同步优化，成员具有 Dify App 式详情、真实提示词/工具/参数、历史多轮与分步资源调用。这是实施要求，不能降回只设计；“一切资源”仍须实际适配器和原权限/费用/来源门。作者交接所述直接协调 CLI 授权保其来源，本轮未取得完整原对话，未据摘要补写逐字原话或推断任何未见的聊天禁合约束。本轮 retain 是当前集成决策。

1. **角色入口与页面门已确认错位。** 在固定 C 中，`web/components/studio-sidebar.tsx:161` 将功能进度入口按 developer 展示；`web/lib/orafo/developer-navigation.ts:27` 新增的 `resolveFeaturesRoute` 及对应测试要求 owner 本身不能打开，但 `web/app/page.tsx` 的功能进度 hash 分支仍直接进入页面，未调用该 helper；`web/components/feature-progress.tsx:10` 仍按 `role === 'owner'` 放行。因此 nonowner developer 看到入口却被页面拒绝，owner 非 developer 仍可用 hash 直达，与候选 helper/测试不一致。采用前须沿原权限规范统一真实入口、hash、页面门与正反例；本轮不替用户选择新权限规则，也不为配合测试放宽或替换主线现行门。

2. **新浏览器用例尚未成为新 CI 必跑门。** 固定 C 的 `e2e/member-agent.config.ts:9` 与 `e2e/member-agent-live.config.ts:16` 均写死 `channel: 'msedge'`；live 配置还依赖原作者本机忽略的 fixture 与 owned Go/PG 环境。该85路径增量没有新增 workflow 接线。本轮未运行这两套测试；作者的5项严格普通 App与正常 App→Go HTTP/PG三轮报告按上文来源保留。采用前须核实际 CI 平台、浏览器与精确隔离环境，将相应正反例接入必跑验证；不能把本机配置存在、条件跳过或作者报告当最终准确主线 CI 已覆盖。

3. **迁移142和发布次序独立。** 候选新增 `backend/migrations/142_member_agent_conversations.sql`，未在本轮主线或共享数据库实施。继续用户已选的“先完成当前维护”次序与唯一 CLI 维护人的生命周期/SQL/apply 所有权；原作者所列6d615、124/head140、actual997/v1和1047源兼容包均是其冻结时点，不覆盖后到维护候选或作为当前现场证明。当前窗口结束后，须以维护方最终不可变 API/Web/worker/migrate 与原数据重新冻结，fresh 备份/恢复预演后再核141/142兼容更新和实际页面。旧私有候选、源码入库或先前124预演均不等于本成员页已发布，不恢复旧预演 dump 到主库。

4. **guard 到最终 publish 的并发交错仍未独立验证。** 作者已报告子任务启动/返回后的撤权、原操作恢复、spool与真实 Sink 对照，但本轮没有获取并执行“guard 已通过、最终发布尚未发生时并发撤权”的确定性交错证明。此项只列待验证边界，不据静态检查认定漏洞，也不记为已验证不存在问题。后续应以精确暂停点与原发布路径复核，并保原 Run/子任务/来源/unknown和用量归因。

5. **作者证据原件与本机接收分开。** 上文4828Web/3原skip、5严格App、3轮6次loopback、3top/15sub撤权与私有兼容结果均为作者报告；其 `.local/member-agent-ui/`、`.local/member-agent-live/`、`.local/member-agent-runtime/` 和 `.local/member-agent-release/compatibility/` 原件未随本轮 Git 接收取得。本轮只核已提交文本和固定 Git 对象，未下载/读取这些私有报告、截图、三bin或发布候选，不代其签本机复验。普通隔离工具循环不冒 Temporal 或商业供应商验收，用户视觉、作品品质、共享部署及另一实体 ACK 仍各自待核。
