# 2026-10-26 项目文档覆盖审计与接续清单

2026-10-26，R-1023-04 G5接续：私有原Run去向到原件/采用/精确usage已在合fcae9069/51f20b1e后的包完成隔离验收，4438Web、素材74/trace22/HTTP1与最终2页面通过；完整thread/Production和公开来源撤回、共享部署仍待接或待验。现行证据见[固定R04交接](R-1023-04-conversation-assets-integration.md)，下方原盘点及hash按当时冻结保留。


2026-10-26本轮现行结论：已按下列发现完成manual WebMCP、devhost、情绪ABA、智能剪辑底部和三处媒体探针窄修，并修Claude旧Gitee规则、CLI/帮助/进度旧说明；恢复遗漏的两需求、两模块、31操作与31bug历史。最终4274Web/3原skip、同包33App、21实际媒体项、CLI169/4原skip与合同/构建检查通过。全项目覆盖现为1223互异文本路径（1222字节扫描、anatomy只定向），方法与批次详见正文；源码/文档提交和实际运行、实体双机、付费/作品评阅仍分列。先读[本轮执行收口](R-1024-03-doc-review-completion.md)，下方发现表保其审计时点，不再将已修条目重复开发。

关联 R-1021-09、R-1024-03。用户要求先同步 GitHub，再认真检查项目文档、更新现况，并继续完成未完与缺陷。本页是本轮文档审计的可追查记录；业务五档仍来自原需求台账、模块进度和对象闸门，不另建完成率。

## 现场、方法与阅读范围

- Root 已取得 fresh GitHub master `81ee1f20`，在 `C:/Users/qianye/.codex/worktrees/sync-main-delivery-20261026/orafo` 的 `codex/doc-review-completion-20261026` 继续。首次成功审计时，该自有任务树已接情绪候选，HEAD 为 `99ca04b66144279845aea8521fe08f4487c694a7`；这不是再次推送或部署的证明。
- 本审计代理只新建本页，不修改其他集中账、索引、Git 引用、个人 `config.toml`、服务或数据；Root 负责其余任务与最终合包。原共享目录、R12 既有合并及其他活跃树均不接管。
- `.codegraph` 实际不存在，按本次入口约定跳过 CodeGraph，不生成索引。读取前搜索 OpenWolf anatomy，先核 `CONTRIBUTING.md`、`AGENTS.md`、`OPENWOLF/STATUS/cerebrum` 与相关 buglog；现有 anatomy 部分只记录到 10-25，缺条目用 Git tracked 清单定位，不将缺索引当文件不存在。
- 第一阶段枚举范围为 Git tracked 的 `docs/**` 和仓库根 `.md/.txt/.rst`；第二阶段已扩展到全仓项目文本，见下方补充覆盖。独立 vendor 仓库、未跟踪 evidence、本机 `.local`、凭据和数据库不进入本页清单。工程源码只为复核具体文档断点定向只读，不作整仓安全审计。
- 第一阶段覆盖分三层：全部文本字节的 UTF-8/行数/标题/状态词和本地链接扫描；399 份主文档候选按目录、首段、标题和最后边界分批分拣；对现行协作、四份权威账、固定交接、帮助、运维及已知断点定向深读。**这不等于逐字人工审阅全部 1122 份文本，更不等于全部原始资产已目视、所有链接已联网验证或业务已经验收。**

首次完整扫描为 30348 个受管路径，其中 1122 份文本文档，共 14347708 字节、116321 行，未发现 UTF-8 替代字符。591 个 `.md`、531 个 `.txt`；其余 29226 项以 SVG、PNG、JSON、HTML、脚本和资产为主，仅枚举分类，没有逐张查看或执行。末尾按当次受检字节生成完整文本清单、摘要及分类计数；本页本身不回填到它自己的清单。

## 怎样判断哪份文档当前有效

| 层 | 用它回答 | 本轮处理 |
| --- | --- | --- |
| 当前用户要求、CONTRIBUTING 与工具入口 | 仓库、协作、操作权限和保留边界 | GitHub 为唯一日常主仓；旧 Gitee 与旧分支身份保留。源码同步不等于运行服务或另一电脑已更新 |
| 需求台账、模块五档、对象闸门、细项目录 | 功能现在到哪、还卡哪一关 | 核同编号与原证据；不从父模块继承五档，不按目录条目数算完成率 |
| 同任务固定交接中较晚的实际回执 | 合入了什么、哪个运行源部署了什么 | 以任务、源哈希、部署身份、环境和实际断言绑定；较晚日期不自动覆盖另一环境 |
| 设计主册、分册、开发合同 | 长期目标、对象与下一步验收 | 设计完整不当功能已接；文首旧范围不当今天进度。给过时入口补现行指向，保原历史 |
| testing、studio 部署/验收日志 | 某一次运行真正验证了什么 | 固定版本、失败、条件跳过、未知任务和费用原件保留；不得拼成一次全绿 |
| archive、参考材料、图稿提示词、生成投影 | 历史追溯、设计依据与阅读便利 | 不升级为当前规则；投影从权威源重新生成，不手改 |

## 现行主题的定位与核对

| 主题 | 已定位的主入口 | 现况及真正剩余 |
| --- | --- | --- |
| 多电脑、多工具与 Git | [协作规范](../../CONTRIBUTING.md)、[家里接手指令](home-development-prompt.md)、[本轮32组](2026-10-26-sync-and-remaining-work.md) | 最新主线已是 GitHub；原共享旧副本的 Gitee 文案不是主线缺陷。sync 检查只读，显式 fetch 只更远端引用；第二台实体电脑执行与数据恢复仍需其现场 |
| 需求、模块与监督 | [记法](../design/需求与进度规范.md)、[台账](../design/2026-10-需求台账.md)、[模块](../design/2026-10-20-module-progress.md)、[对象闸门](../design/2026-10-19-features-and-progress.md) | `#features`、私有投影和 features/deploy CI 已有实现及历史成功回执；历史缺关联、未核五档与细项不能靠全局替换补成完成 |
| 团队、知识与协作 | [团队主册](../design/2026-10-23-创作团队系统/README.md)、[R07](R-1023-07-creative-team-center.md)、[R25-03](R-1025-03-project-collaboration.md) | R07知识/记忆/导演和多人协作兼容R2/head136已有本机发布；不等于当前 canonical 全包部署。主册旧两岗/未部署段落需明确历史范围；项目ACL、文字共编、私人便笺、通用连续编排及知识到媒体仍缺 |
| 会话、草稿与恢复 | [会话设计](../design/2026-10-21-conversation-cache/README.md)、[core](R-1021-16-cache-core.md)、[持久草稿](R-1025-02-durable-creation-drafts.md)、[话题归档](R-1021-16-node-conversation-archive.md) | 服务器草稿、搜索、节点/剧本导出与私有话题归档已有；个人归档/删除、固定轮分支、附件原件、阅读位置和跨设备仍分别缺。不能把sessionStorage/RAM/IndexedDB混成同一种持久保证 |
| 个人智能体、Council与原unknown | [个人智能体](R-1020-35-personal-agent-main.md)、[原529](R-1021-06-main-activation-attempt.md)、[Council执行](R-1021-06-product-team-execution.md) | 免费生命周期、metadata原ID恢复、输入所有权、IDB槽与人工历史已有；原529仍45已结另32held，导演94在错误库未匹配不能报已退；真实模型质量与旧任务恢复另验 |
| 小说、剧本与情绪 | [DOCX](R-1020-08-novel-docx-import.md)、[EPUB](R-1020-08-novel-epub-import.md)、[情绪比较](R-1021-12-emotion-comparison.md) | DOCX/EPUB严格文本已入主线；PDF只有资格探针，不能开普通导入。情绪人工比较及ABA尾修需沿本轮实际提交和回归收口；媒体区域/区间和观众反馈仍不由文字差异测试代验 |
| 资产、空间与专用工具 | [三页](R-1021-18-account-storage.md)、[三页设计](../design/2026-10-21-assets-account-storage-study.md)、[人物/口型](R-1021-22-creative-tools.md) | 三页正常主链和窄屏已有主台证据；有效viewer/bearer、500MiB/503主台补验仍缺。MuseTalk技术推理已发生，但动态UGC、长期跨镜品质、标准Dockerfile完整复现不因小样通过而完成 |
| 剪辑、音量与交付 | [音量修复](R-1021-15-timeline-audio-preview.md)、[原计划合同](../studio/timeline-render-plan-server-contract-proposal.md)、[ZIP](R-1021-14-archive-reopen.md) | 0–4预览与隐藏卸载已由上一批窄修，不能关闭全RenderPlan/帧精度/重采样/跨轨字幕/JL。工程发布journal和预留已补，SQL/S3仍独立效果，未知不自动过期或物理删除 |
| 帮助、开发者与外部接口 | [帮助维护](../help/README.md)、[帮助覆盖](../help/coverage.md)、[外部Agent](../studio/external-agent.md)、[开发者中心](R-1023-09-developer-center.md) | 帮助正文/导出同源；Apifox项目/真实联系渠道仍缺组织资料。开发者权限已有本机发布，旧10.88.0.6目标不可继续排；CLI目录不等于每个操作已真实写入 |
| 环境、部署、备份和固定Canvas | [隔离renderer](../testing/renderer-test-env.md)、[备份恢复](../studio/backup-restore.md)、[运行诊断](../studio/doctor.md)、[R12](R-1018-12-workspace-browser-collaboration.md) | 旧Compose/8789/8089/固定PID只是原环境；不照旧命令重启。原7Canvas失败需原镜像/profile材料，不用现有不同版本替代；素材provided-index核验不等于完整备份时点 |
| 长期专业制作与品牌 | [通用创作主册](../design/2026-10-21-通用创作平台/README.md)、[模块设计](../design/模块设计方案.md)、[品牌](R-1020-39-brand-icon.md) | 长期能力继续按真实垂直链接线；品牌定名、视觉和商业作品质量待用户评阅。9月底领域合同不覆盖10月后新工作台事实 |

## 本轮发现的实际源码问题

下表区分已确认触发点、正在修复与仍待环境合同。Root 的最终提交、测试和生成物回执应补在原固定任务与本轮执行入口；本页不预填成功。

| 优先级 | 问题与证据 | 下一步与验收 |
| --- | --- | --- |
| P1 | WebMCP创建入口声明不生成，但普通创建默认走自动规划；原R12兼容运行源有manual窄修，canonical不能凭历史回执推定也有。Root本轮已在`web/app/page.tsx`候选显式传`manual` | 真实普通App走注册工具→创建原项目，核零模型/Runtime请求、原输入与账号围栏。只创建不能被当成开始生成 |
| P1 | 启动器可传开发host，而`web/vite.config.ts`旧server配置没有消费该值；本轮候选已加入`ORAFO_DEV_HOST` | 最小实际配置解析/启动参数回归，确认未设值保持原默认，不能为了跨机读源码自动暴露API/启动共享服务 |
| P1 | 智能剪辑节点为poster；`NodePrompt`显示“打开时间线”，但Workbench只给非poster传`onOpenTimeline`，点击走可选空callback。卡片`edit-timeline`已接，不代表底部入口也通 | 仅给已识别智能剪辑节点传原只读`openTimeline`；核真实按钮打开原时间线、原稿/片段不改、零生成/自动assemble。源码和页面通过后再更新帮助141旧限制 |
| P1 | [10-20安全审计](../testing/2026-10-20-security-and-gaps-audit.md)的上传/社区媒体探针白名单缺口在受检新源仍存在：`assets/service.go`的ffprobe、`community_http.go`的ffmpeg/ffprobe三处 | 复用本仓受控解码参数，补protocol/format范围及真实允许格式/拒绝外部资源回归。当前没有端到端攻击证据，不把风险推断写成事故 |
| P2 | 同一安全审计的反代cookie合同仍未闭合：`server.go`使用无条件`RealIP`且`Secure`只看`r.TLS` | 需要显式可信代理/HTTPS部署合同再实施，不能盲信X-Forwarded-For/Proto。当前本机loopback场景与未来HTTPS反代分别验 |
| P2 | Worker的Temporal Dial仍未带TLS，默认loopback边界尚在 | 远程/共享Temporal需独立配置身份与真实连通；不因文档审计给本机自动扩网或静默改变连接 |
| P2 | 同步代理发现细项目录27条、buglog31条历史成果可能未完整汇合 | Root按原ID、来源提交与实际正文逐条三方合并，保同ID双方补充；不得直接用旧整文件覆盖新主线，也不把恢复历史条目当新业务实现 |

## 文档矛盾、失效引用与修订建议

全量词法扫描检查了4506处相对Markdown落点，810处在当前clone内不存在。**810不是810个产品缺陷**：大部分指向按项目约定留在家里电脑的evidence、媒体和9月底冻结目录，也含历史源码迁移路径及示例。未将它们联网、恢复本机原件或批量改成当前文件。

| 文件/位置 | 已核问题 | 准确处理 |
| --- | --- | --- |
| `R-1021-06-main-activation-attempt.md`原“运行准备” | 链到不存在的`R-1021-06-runtime-readiness.md` | 同任务存在[R06主台启用](R-1021-06-main-activation.md)，确实包含早期准备与后续状态；改标签/链接到该文件。原实施仍链接执行交接 |
| `R-1021-16-cache-core.md`原“实施说明” | `2026-10-22-cache-architecture/implementation-core.md`不在tracked项目 | 没有同名等价原稿；明确原实施稿缺失，提供[现行会话设计](../design/2026-10-21-conversation-cache/README.md)及本core实际回执。不要造空文件或假称找回原稿 |
| `R-1021-18-assets-page.md`及三页设计的“原资产设计” | `2026-10-21-assets-page.md`不存在，共两处 | 明确原单页设计缺失；当前使用[后续三页设计](../design/2026-10-21-assets-account-storage-study.md)和[R18现行交接](R-1021-18-account-storage.md)，不把后续方案冒充原稿 |
| `模块设计方案.md`的正式进度、小说、会话、情绪/过程旧进度段 | 一些段落仍写“只定规则/CI未实施”；与较新模块表和回执不同 | 文首补本轮现行入口，说明这些是旧设计阶段；必要时对未标日期段加历史标签。不要回改10-16/10-18当天快照或重写长期验收标准 |
| 创作团队`README.md`及`功能可见范围.md` | 旧三岗/未部署/10.88.0.6表述没有全面随R07、R25-03推进 | 先指向15/16册现行发布及固定交接，核当前受限岗位/知识媒体边界；不能全篇替换成“已完成/全开放” |
| `需求与进度规范.md`的“当前命令尚未接CI”旧句 | 86行已明确说明10-25接CI且下述是旧交付时点 | 这不是仍缺CI的证据。可以给旧句加历史标签提高可读性；不能删掉现行解释再报告缺陷 |
| 帮助的Word/EPUB、服务器草稿及智能剪辑说明 | 普通帮助按已部署能力写，canonical增量未必已发布；其中底部剪辑入口确有漏接 | 更新时绑定实际页面能力和部署范围，保局部支持格式限制，别因为源码支持EPUB就声称所有主台已可用；本轮入口修复通过后改相应限制 |
| `docs/studio/deployment-acceptance.md`、`api-backend.md`、`release-source.md` | 保留9月底/10月初8789/8089、rebuild与旧包manifest | 归为特定部署/交付历史，不照抄成当前启动方案。用户需搬迁源码与恢复运行数据分别执行 |
| 根README四个evidence/MP4/SRT链接 | 原件按规则不随Git，clone内落点缺失 | 保留原证据身份并注明本机资料；不能添加空媒体或伪造远程地址，也不能据此说原作品不存在 |

## 未覆盖与后续验收

- 没有逐字人工审阅所有图稿提示词、全部长篇规格/参考汇编和全部历史冻结回执；没有逐张查看SVG/PNG或运行文档中的脚本。文末清单标记的是机器文本覆盖，不能解释成每页内容质量认可。
- 没有验证所有外链的当前可达性、第三方价格/产品版本或参考资料真实授权；未取得材料不补造。Markdown词法扫描不等于解析渲染器或精确验证全部标题锚点。
- 没有用本机原件补齐被Git排除的evidence，没有读另一实体电脑的工作区/数据/账号。另一台只有在实际fetch、核交付SHA、安装锁依赖、隔离启动和原数据恢复后才可报同步验收。
- 没有启动/重启共享服务、迁移主库、调用付费模型、改配置或替用户评阅视觉/作品。原unknown、费用、候选与采用保持原身份。
- 本轮机器工具曾遇到Python商店占位、Node默认1MiB缓冲、Windows不接受`/*.md`的pathspec、PowerShell旧管道编码破坏中文正则、以及不展开的rg Windows通配路径。均发生在审计读取/辅助解析阶段，保留工具失败，不当产品失败或已完成扫描；后续用已有Node、显式32MiB缓冲/UTF-8和Git受管路径完成。未安装Python或修改个人配置。

## 全仓补充覆盖（第二阶段）

Root指出“所有项目文档”还包括docs目录外的运行README、CLI、脚本/工具入口和项目方法包。本阶段已扩展Git tracked全仓的`.md/.txt/.rst`，不是将上一节1123份直接说成全仓。当前HEAD为`6c9e3e7e094e2fff6fd35bfe3a419e948a58a79e`，原docs+根清单继续作为第一阶段原件；Root的后续修复与本页收口另按实际提交。

- docs+根以外枚举101份，排除第三方vendor许可1份；项目范围新增100条路径，其中99份做完整字节/标题/状态词/相对链接轻扫，共986340字节、6034行。
- 唯一没有整份读取的是`.wolf/anatomy.md`，按项目明确规则只定向grep；它仍入覆盖清单，不能把检索限制伪装成全文审阅。新增扫描未发现UTF-8替代字符或缺失相对Markdown落点；不是外链联网或标题锚点全验。
- 第一阶段1123路径与新增100路径互不重复，合计1223份项目文本路径，其中1222份有字节扫描、1份索引只定向检索。另深读`.cursor/rules/git-sync.mdc`与`openwolf.mdc`两份工具入口（扩展名不在上述统计中）。
- `backend/README.md`实际不存在；没有新建空文件假补。backend当前运行约定从根README/CONTRIBUTING、`deploy/README.md`及`backend/docs/minimax-text-thinking.md`衔接。此次tracked清单没有独立scripts/plugins目录的Markdown/文本README；存在的项目工具说明已包含下表。不展开嵌套gitlink、第三方vendor或锁依赖目录。

| 新增目录 | 受管文本路径 | 语义处理 |
| --- | ---: | --- |
| `.claude` | 7 | 项目自动规则/命令/协议；命令文本作为待审文档，不因此执行 |
| `.wolf` | 5 | 状态/学习/协议按时点，anatomy仅定向检索 |
| `backend` | 66 | 后端配置、字体许可与固定运行方法包；版本原件不改写 |
| `deploy` | 7 | 本机、sandbox/Python/workspace、webread、人物口型和视频引擎实际运行前提 |
| `fixtures` | 1 | 合成剪辑夹具说明，不当产品或真实用户质量 |
| `packages` | 2 | CLI及外部Agent调用/认证/原ID/预算/文件合同 |
| `tools` | 1 | PDF隔离探针操作说明，不当普通导入 |
| `web` | 9 | 订阅对照、来源和许可，不当正式视觉已认可 |
| `画布设计` | 2 | 两份空参考文本，只登记，不当创作方法已存在 |

### 新增定向深读与发现

已定向读完7份deploy文档（主README、sandbox README/PYTHON/WORKSPACE、webread、ugc-lipsync、video-enhancement），CLI README207行和agent-instructions89行、PDF probe README79行、后端思考配置/固定字幕字体说明，以及项目工具规则和来源/许可说明。固定story-short各版本、旁白字幕、系列适配和访谈方法文本全部轻扫；它们是运行/原件合同，不是给本审计代理自动执行的指令。未改任何固定方法包/字体/许可，不以旧版本prompts改写现行Run。

| 问题/文件 | 已确认现况 | Root准确修订建议 |
| --- | --- | --- |
| `.claude/rules/git-sync.md:8` | 全仓globs自动规则仍写origin为Gitee、固定本机SSH路径及“不要改git config”，与当前CONTRIBUTING、同目录openwolf和Cursor规则冲突 | 归一为读取CONTRIBUTING/AGENTS的共享入口，明确GitHub日常origin，保留Gitee历史；删除个人SSH路径和绝对禁止仓库配置的旧句。只按已授权条件核仓库配置，不改全局/凭据 |
| `packages/cli/README.md:1`及`agent-instructions.md:42` | 仍声称“当前生成积分扣除未接通”，与现行Runtime/Meter及已记录真实held/settled矛盾 | 写清CLI自身不扣分，费用由服务端原报价/批准/Meter按实际结果决定，budget不是货币硬保证；不把目录覆盖当账户权限或支付可用 |
| `packages/cli/README.md:203`及`agent-instructions.md:86` | 笼统写当前没有MP4 render plan，未区分后来的原身份导出链与CLI是否有可直接发送的合格计划 | 保持“不自行拼计划/不绕渲染门禁”，按当前部署、真实prepare回执和已有导出恢复合同表述；不改成“所有普通导出均通过” |
| `deploy/sandbox/PYTHON.md`原095/8812、WORKSPACE原8814与webread原8816 | 专项实例与冻结迁移/镜像前提均明确；不能改数字就当新机器可执行 | 保留原测试环境身份与PKI、profile/checksum前提，当前运行以固定R12交接与实际manifest为准，不照旧示例启停现有服务 |
| UGC标准Dockerfile与真实镜像 | README已明确标准构建未复验、实际替代镜像及tag覆盖纠正；不能把Docker build示例当成功回执 | 保该边界，后续以不可变image ID和真实构建/动态材料验证；本轮不运行Docker或神经链 |
| PDF probe README | 每条结果productionEligible:false，未知Catalog资格反例仍在 | 保探针与普通导入分开，不因工具README可运行升档或执行不可信PDF |

以上表格记录发现时的原文与行号。Root随后已将`.claude/rules/git-sync.md`归一到CONTRIBUTING/GitHub并移除个人SSH路径和绝对禁止仓库配置的旧句；CLI两份文档的扣费与RenderPlan表述也已在本轮候选校准。Root回报对应CLI最终169PASS/4原条件skip、命令exit0；首轮缺本树CLI依赖导致的8文件import失败原件保留，后续仅在本树用junction复用已有同锁依赖，没有安装或改包版本。本审计代理未代跑这些CLI检查，最终Git交付与集中校验由Root留证；本附录raw摘要仍代表扫描时字节，不冒充其后修订字节。

新增相对Markdown落点没有普通低风险错链，未为凑修复数编造替代文件。补充阶段没有重跑已封媒体21项，也没有修改生产源、服务或数据。媒体后续已完成的窄修详见[固定交接](R-1024-03-media-probe-policy.md)，不能从本页第一阶段“发现时仍缺”推断它最终仍未修。

新增文本清单摘要（path、raw SHA或明确的索引检索模式）：`548add9e277434ced72acda0f754fb3a2bc69fd6b406b3e0c51ab46fcc39d37a`。正文按当前扫描字节留证，不承担发布签名。

<details>
<summary>docs/根以外的新增项目文本覆盖（100条路径）</summary>

| 受检路径 | 行数/读取方式 | raw SHA-256前12位 |
| --- | ---: | --- |
| `.claude/commands/designqc.md` | 27 | `c5b5dd869f30` |
| `.claude/commands/handoff.md` | 17 | `d2d9f1d596fd` |
| `.claude/commands/reframe.md` | 42 | `90a8e085298c` |
| `.claude/commands/security-audit.md` | 41 | `4ae95dbbea95` |
| `.claude/rules/git-sync.md` | 17 | `eda85d020a3b` |
| `.claude/rules/openwolf.md` | 15 | `d7a417a4cf2a` |
| `.claude/skills/openwolf/SKILL.md` | 48 | `5387a13c6fa9` |
| `.wolf/OPENWOLF.md` | 45 | `322456d0128b` |
| `.wolf/STATUS.md` | 867 | `1e39aa4841e3` |
| `.wolf/anatomy.md` | 仅定向检索 | 不读取整索引 |
| `.wolf/cerebrum.md` | 1361 | `92f2b6fe2510` |
| `.wolf/memory.md` | 1491 | `cf6a9a7bae7a` |
| `backend/docs/minimax-text-thinking.md` | 31 | `16e0c748fd92` |
| `backend/internal/captionfonts/README.md` | 12 | `7cca8a9dc974` |
| `backend/internal/captionfonts/assets/OFL-NotoSansSC.txt` | 94 | `e35ffdebb222` |
| `backend/internal/captionfonts/assets/OFL-NotoSerifSC.txt` | 95 | `64538aaa923b` |
| `backend/internal/harness/interview_program_skill/SKILL.md` | 30 | `c1eac01c2341` |
| `backend/skills/narration-caption/SKILL.md` | 21 | `d47fd15c2b42` |
| `backend/skills/narration-caption/prompts/alignment-review.md` | 2 | `d4dc66dfce0b` |
| `backend/skills/narration-caption/prompts/reading-review.md` | 2 | `66b1915a2d4f` |
| `backend/skills/narration-caption/references/limits.md` | 2 | `582115e31990` |
| `backend/skills/narration-caption/references/recovery.md` | 2 | `d48ed0ce2f45` |
| `backend/skills/series-adaptation/SKILL.md` | 17 | `f5f9715b1346` |
| `backend/skills/series-adaptation/prompts/adaptation.md` | 6 | `9249c4ecd3cf` |
| `backend/skills/series-adaptation/prompts/translation.md` | 6 | `4b7948f536bc` |
| `backend/skills/series-adaptation/resources/protection-rules.md` | 9 | `b59e5a1d7f5b` |
| `backend/skills/series-adaptation/resources/recovery.md` | 6 | `186be13df94c` |
| `backend/skills/series-adaptation/templates/package-manifest.md` | 6 | `f31598226867` |
| `backend/skills/series-adaptation/templates/variant-review.md` | 6 | `725843803e2c` |
| `backend/skills/story-short-v0.2.0/SKILL.md` | 23 | `b017933defa2` |
| `backend/skills/story-short-v0.2.0/assets/README.md` | 4 | `1ea5d8a11fce` |
| `backend/skills/story-short-v0.2.0/prompts/shot-v1.md` | 3 | `78645781cca7` |
| `backend/skills/story-short-v0.2.0/prompts/structure-v1.md` | 3 | `fc9572f78a59` |
| `backend/skills/story-short-v0.2.0/prompts/visual-direction-v1.md` | 3 | `ad97a3be47c1` |
| `backend/skills/story-short-v0.2.0/prompts/voice-cues-v1.md` | 3 | `4bf4068760fd` |
| `backend/skills/story-short-v0.2.0/references/production-rules.md` | 10 | `fc1c4f0bca4c` |
| `backend/skills/story-short-v0.2.1/SKILL.md` | 28 | `7f34258e3099` |
| `backend/skills/story-short-v0.2.1/assets/README.md` | 4 | `1ea5d8a11fce` |
| `backend/skills/story-short-v0.2.1/prompts/shot-v1.md` | 3 | `78645781cca7` |
| `backend/skills/story-short-v0.2.1/prompts/structure-v1.md` | 3 | `fc9572f78a59` |
| `backend/skills/story-short-v0.2.1/prompts/visual-direction-v1.md` | 3 | `ad97a3be47c1` |
| `backend/skills/story-short-v0.2.1/prompts/voice-cues-v1.md` | 3 | `4bf4068760fd` |
| `backend/skills/story-short-v0.2.1/references/production-rules.md` | 10 | `fc1c4f0bca4c` |
| `backend/skills/story-short-v0.2.2/SKILL.md` | 32 | `b08de14aa505` |
| `backend/skills/story-short-v0.2.2/assets/README.md` | 4 | `1ea5d8a11fce` |
| `backend/skills/story-short-v0.2.2/prompts/shot-v1.md` | 3 | `78645781cca7` |
| `backend/skills/story-short-v0.2.2/prompts/structure-v1.md` | 5 | `8c5982ef811a` |
| `backend/skills/story-short-v0.2.2/prompts/visual-direction-v1.md` | 3 | `ad97a3be47c1` |
| `backend/skills/story-short-v0.2.2/prompts/voice-cues-v1.md` | 3 | `4bf4068760fd` |
| `backend/skills/story-short-v0.2.2/references/production-rules.md` | 10 | `fc1c4f0bca4c` |
| `backend/skills/story-short-v0.2.3/SKILL.md` | 34 | `abed36d2c8fc` |
| `backend/skills/story-short-v0.2.3/assets/README.md` | 4 | `1ea5d8a11fce` |
| `backend/skills/story-short-v0.2.3/prompts/shot-v1.md` | 5 | `f154067ba611` |
| `backend/skills/story-short-v0.2.3/prompts/structure-v1.md` | 5 | `8c5982ef811a` |
| `backend/skills/story-short-v0.2.3/prompts/visual-direction-v1.md` | 5 | `8c23c8189cf8` |
| `backend/skills/story-short-v0.2.3/prompts/voice-cues-v1.md` | 3 | `4bf4068760fd` |
| `backend/skills/story-short-v0.2.3/references/production-rules.md` | 10 | `fc1c4f0bca4c` |
| `backend/skills/story-short-v0.2.4/SKILL.md` | 34 | `cb9ea2bb0ade` |
| `backend/skills/story-short-v0.2.4/assets/README.md` | 4 | `1ea5d8a11fce` |
| `backend/skills/story-short-v0.2.4/prompts/shot-v1.md` | 5 | `f2b769970049` |
| `backend/skills/story-short-v0.2.4/prompts/structure-v1.md` | 5 | `8c5982ef811a` |
| `backend/skills/story-short-v0.2.4/prompts/visual-direction-v1.md` | 3 | `e5a0ff07f071` |
| `backend/skills/story-short-v0.2.4/prompts/voice-cues-v1.md` | 3 | `4bf4068760fd` |
| `backend/skills/story-short-v0.2.4/references/production-rules.md` | 10 | `fc1c4f0bca4c` |
| `backend/skills/story-short-v0.2.5/SKILL.md` | 34 | `15a96b8ce8d3` |
| `backend/skills/story-short-v0.2.5/assets/README.md` | 4 | `1ea5d8a11fce` |
| `backend/skills/story-short-v0.2.5/prompts/shot-v1.md` | 5 | `f2b769970049` |
| `backend/skills/story-short-v0.2.5/prompts/structure-v1.md` | 5 | `8c5982ef811a` |
| `backend/skills/story-short-v0.2.5/prompts/visual-direction-v1.md` | 3 | `e5a0ff07f071` |
| `backend/skills/story-short-v0.2.5/prompts/voice-cues-v1.md` | 3 | `4bf4068760fd` |
| `backend/skills/story-short-v0.2.5/references/production-rules.md` | 10 | `fc1c4f0bca4c` |
| `backend/skills/story-short/SKILL.md` | 24 | `ad4a515b897d` |
| `backend/skills/story-short/assets/README.md` | 3 | `498cd8c5d6c2` |
| `backend/skills/story-short/prompts/shot-v1.md` | 3 | `624ecd166490` |
| `backend/skills/story-short/prompts/structure-v1.md` | 3 | `274613babdea` |
| `backend/skills/story-short/prompts/visual-direction-v1.md` | 3 | `29409050aded` |
| `backend/skills/story-short/prompts/voice-cues-v1.md` | 3 | `06f9a72b78dc` |
| `backend/skills/story-short/references/production-rules.md` | 5 | `d9598f6fe3a7` |
| `deploy/README.md` | 33 | `7eff75b956ca` |
| `deploy/sandbox/PYTHON.md` | 91 | `66ad8073be82` |
| `deploy/sandbox/README.md` | 199 | `559ea7c19614` |
| `deploy/sandbox/WORKSPACE.md` | 79 | `1edb4b18e7c3` |
| `deploy/ugc-lipsync/README.md` | 100 | `e6e548943982` |
| `deploy/video-enhancement/README.md` | 55 | `6f3b97f7fd0d` |
| `deploy/webread/README.md` | 20 | `568be4ec6dbf` |
| `fixtures/paper-edit-existing-20261004-v1/README.md` | 20 | `e1c4101fa481` |
| `packages/cli/README.md` | 207 | `56bd07082363` |
| `packages/cli/agent-instructions.md` | 89 | `443e8557a129` |
| `tools/novel-pdf-probe/README.md` | 79 | `765d6a15ef3a` |
| `web/dev/subscription-review/README.md` | 30 | `eb57ebf6d8d5` |
| `web/dev/subscription-review/variants/a-notes.md` | 20 | `65b4a4345b6c` |
| `web/dev/subscription-review/variants/b-notes.md` | 45 | `7be9c65a0a80` |
| `web/dev/subscription-review/variants/c-notes.md` | 11 | `8ba76fd05592` |
| `web/lib/orafo/THIRD_PARTY_CREATION_SKILLS.md` | 39 | `b8f2d7f14f98` |
| `web/lib/orafo/THIRD_PARTY_LOCAL_UTILITIES.md` | 47 | `361d812e769b` |
| `web/public/fonts/OFL-NotoSansSC.txt` | 94 | `1efbdc9cb2d9` |
| `web/public/images/SOURCES.md` | 15 | `2c204d3f95ae` |
| `web/public/licenses/local-utilities.txt` | 40 | `f5627778f6cb` |
| `画布设计/skill/1.txt` | 1 | `e3b0c44298fc` |
| `画布设计/skill/libtv.txt` | 1 | `e3b0c44298fc` |

</details>

## 文本覆盖清单

以下每项列路径、行数与当次raw SHA-256前12位，用于说明实际扫描了哪些字节；完整覆盖摘要不承担发布签名。历史/参考/生成组不升级为现行规则。

<!-- document-inventory:generated -->

清单生成时HEAD：`6c9e3e7e094e2fff6fd35bfe3a419e948a58a79e`。受检文本 1123 份 / 14357436 字节 / 116378 行；raw清单合并SHA-256：`1a86cd066697e2b485d8e9af6161543788b80f4e2918a812c5c0ea9bbfa1943e`。本页不自包含；并行任务后续变更另留其回执。

| 分类 | 文本份数 |
| --- | ---: |
| 根协作与主规格 | 7 |
| 其他项目入口、架构与迁移说明 | 5 |
| 历史存档，不作现行规则 | 8 |
| 设计、需求与领域合同，须区分日期与权威 | 194 |
| 设计参考与资产文字，不作现行规则 | 12 |
| 可再生进度投影，不手改 | 2 |
| 早期图稿、设计过程与提示词，不作现行进度 | 701 |
| 固定任务与跨机交接，按任务最新回执阅读 | 73 |
| 普通帮助正文与维护 | 16 |
| 领域、运维与发布历史，非自动重启指令 | 82 |
| 早期执行计划与长期需求，不覆盖较新决定 | 12 |
| 测试环境与特定版本验收 | 11 |

<details>
<summary>根协作与主规格（7份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `AGENTS.md` | 398 | `5ad3872b06bd` |
| `CHANGELOG.md` | 12 | `9b76bdea5d7d` |
| `CLAUDE.md` | 398 | `d236814760cd` |
| `CONTRIBUTING.md` | 219 | `1cdbcd48df8d` |
| `Claude-Fable-5.1.md` | 2196 | `cdc297b793f7` |
| `ORAFO-完全重构开发命令.md` | 3282 | `72db45f35975` |
| `README.md` | 360 | `aff06ddb3e62` |

</details>

<details>
<summary>其他项目入口、架构与迁移说明（5份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/ORAFO-功能清单-报价.md` | 464 | `f594410616fc` |
| `docs/astra-migration.md` | 66 | `9e3223ef02be` |
| `docs/dependency-matrix.md` | 24 | `6d9a731beeb8` |
| `docs/go-backend-recovery-20261013.md` | 38 | `d22161d29a21` |
| `docs/stack-decision.md` | 30 | `6e3c7ce77ba5` |

</details>

<details>
<summary>历史存档，不作现行规则（8份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/archive/ORAFO-完全重构开发命令.主方案重审前.2026-09-15.md` | 2277 | `fab10fdfab58` |
| `docs/archive/ORAFO-完全重构开发命令.产品博士补全前.2026-09-15.md` | 1620 | `8eeed36c520b` |
| `docs/archive/ORAFO-完全重构开发命令.竞品与六大系统深化前.2026-09-15.md` | 2459 | `d8070fac5085` |
| `docs/archive/ORAFO-完全重构开发命令.重写前.2026-09-15.md` | 910 | `d69911665a9e` |
| `docs/archive/制作现场与专业编辑深化前.2026-09-15/ORAFO-完全重构开发命令.md` | 2914 | `0c9bae8b6a87` |
| `docs/archive/制作现场与专业编辑深化前.2026-09-15/ORAFO-提示词智能体Skill记忆Harness深设计.md` | 783 | `eb4cda4f16b9` |
| `docs/archive/制作现场与专业编辑深化前.2026-09-15/ORAFO-用户需求与产品版图深设计.md` | 391 | `c7f73497f3d1` |
| `docs/archive/制作现场与专业编辑深化前.2026-09-15/ORAFO-画布与制作工具深设计.md` | 501 | `b9b706c0dc88` |

</details>

<details>
<summary>设计、需求与领域合同，须区分日期与权威（194份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/design/2026-10-15-ai-assist-everywhere.md` | 460 | `54c79fca28c8` |
| `docs/design/2026-10-15-libtv-creation-workflow-study.md` | 145 | `da6824f90a7d` |
| `docs/design/2026-10-15-libtv-feature-audit.md` | 65 | `1fd47b83eaf3` |
| `docs/design/2026-10-16-evolution-run-evidence.md` | 54 | `6ef117d6efa0` |
| `docs/design/2026-10-16-evolution-source-coverage.md` | 91 | `f4d6c9105086` |
| `docs/design/2026-10-16-libtv-workflow-redesign.md` | 160 | `69ed77134594` |
| `docs/design/2026-10-16-ops-materials-pages-ads.md` | 160 | `ed12a1f3eb45` |
| `docs/design/2026-10-16-pricing-credits-membership.md` | 283 | `bc72b6711903` |
| `docs/design/2026-10-16-requirements.md` | 137 | `420962ddef8d` |
| `docs/design/2026-10-16-system-evolution-plan.md` | 369 | `c752f58eb116` |
| `docs/design/2026-10-17-billing-implementation.md` | 58 | `a2d3de7cd39f` |
| `docs/design/2026-10-18-ai-native-platform/00-overview-v1.md` | 225 | `780a5e18e8e0` |
| `docs/design/2026-10-18-ai-native-platform/00-overview-v2.md` | 217 | `c229689552d2` |
| `docs/design/2026-10-18-ai-native-platform/00-overview.md` | 177 | `4b798482a425` |
| `docs/design/2026-10-18-ai-native-platform/01-agent-harness.md` | 329 | `bf53f79bec5e` |
| `docs/design/2026-10-18-ai-native-platform/02-capabilities-mcp-skills.md` | 235 | `ae92030a2d68` |
| `docs/design/2026-10-18-ai-native-platform/03-context-memory-prompts-evals.md` | 346 | `e13ccaa96cf7` |
| `docs/design/2026-10-18-ai-native-platform/04-delivery-roadmap.md` | 226 | `ef126f551159` |
| `docs/design/2026-10-18-ai-native-platform/05-execution-protocol.md` | 361 | `29d57b56343b` |
| `docs/design/2026-10-18-ai-native-platform/06-context-memory-protocol.md` | 332 | `50591f974f77` |
| `docs/design/2026-10-18-ai-native-platform/07-capability-skill-release-protocol.md` | 369 | `f6e7c6ced365` |
| `docs/design/2026-10-18-ai-native-platform/08-agent-planning-evaluation.md` | 271 | `b5eff2c863d8` |
| `docs/design/2026-10-18-ai-native-platform/09-creation-delivery-blueprints.md` | 362 | `07faccd4c658` |
| `docs/design/2026-10-18-ai-native-platform/10-node-graph-and-authoring.md` | 420 | `8df31021089e` |
| `docs/design/2026-10-18-ai-native-platform/11-creative-tool-use-and-orchestration.md` | 367 | `daa5f31ce33d` |
| `docs/design/2026-10-18-ai-native-platform/12-project-requirements-and-build-plan.md` | 244 | `ff5c2c9508dd` |
| `docs/design/2026-10-18-canvas-elegance-audit.md` | 55 | `0a4bb8ec2155` |
| `docs/design/2026-10-18-canvas-execution-states.md` | 58 | `ee43f295fe4c` |
| `docs/design/2026-10-18-canvas-interaction.md` | 40 | `acdb134d7438` |
| `docs/design/2026-10-18-canvas-states-verification.md` | 46 | `f0d25b371c74` |
| `docs/design/2026-10-18-canvas-surfaces-audit.md` | 46 | `17167b9143e0` |
| `docs/design/2026-10-18-cli-audit.md` | 42 | `ace56c7bc7d5` |
| `docs/design/2026-10-18-cli-complete.md` | 74 | `c56473d44d8d` |
| `docs/design/2026-10-18-community-recommendation.md` | 352 | `793dac6b375e` |
| `docs/design/2026-10-18-drama-trend-knowledge.md` | 127 | `0d9df866f534` |
| `docs/design/2026-10-18-membership-permissions.md` | 144 | `857a789c8d68` |
| `docs/design/2026-10-18-personal-agent-rebuild.md` | 170 | `8c41eb2b3a1b` |
| `docs/design/2026-10-18-personal-agent.md` | 104 | `be2b41544f5c` |
| `docs/design/2026-10-18-progress.md` | 54 | `e1c81bf918e1` |
| `docs/design/2026-10-18-requirements.md` | 71 | `b870bfe023ad` |
| `docs/design/2026-10-18-sandbox-agent/00-architecture.md` | 155 | `46ce5287d502` |
| `docs/design/2026-10-18-sandbox-agent/01-sandbox-protocol.md` | 138 | `4f5f7f8b131c` |
| `docs/design/2026-10-18-sandbox-agent/02-delivery-and-evaluation.md` | 128 | `757c88421d74` |
| `docs/design/2026-10-18-sandbox-agent/current-agent.md` | 171 | `bb5488e5570d` |
| `docs/design/2026-10-18-sandbox-agent/current-sandbox.md` | 112 | `98ffc2f02232` |
| `docs/design/2026-10-18-sandbox-agent/manus-research.md` | 140 | `5265480c9922` |
| `docs/design/2026-10-19-agent-work-details.md` | 145 | `613ba24cf3d5` |
| `docs/design/2026-10-19-canvas-log.md` | 85 | `1bad6714190d` |
| `docs/design/2026-10-19-canvas-review.md` | 48 | `54cd57928957` |
| `docs/design/2026-10-19-closed-run-resume.md` | 38 | `309e8f7233ba` |
| `docs/design/2026-10-19-features-and-progress.md` | 790 | `961f09a171c4` |
| `docs/design/2026-10-19-popularity.md` | 26 | `f635c0127c5d` |
| `docs/design/2026-10-19-version-management.md` | 157 | `1c02df489303` |
| `docs/design/2026-10-20-agent-tools-research.md` | 336 | `de7852aea424` |
| `docs/design/2026-10-20-art-film-brand-redesign.md` | 64 | `14bcca75e9ce` |
| `docs/design/2026-10-20-canvas-agent-tools.md` | 60 | `10ea1387fe98` |
| `docs/design/2026-10-20-canvas-agent-wave2-main.md` | 64 | `179219cf195c` |
| `docs/design/2026-10-20-canvas-agent-wave2.md` | 60 | `6499dd3d143f` |
| `docs/design/2026-10-20-canvas-frontend-design.md` | 333 | `40a3f4ef77e0` |
| `docs/design/2026-10-20-canvas-progress.md` | 80 | `5a7e1b639d81` |
| `docs/design/2026-10-20-et-brand-concepts.md` | 28 | `5a1dcac03a9b` |
| `docs/design/2026-10-20-feature-progress-module.md` | 285 | `80bba502cd79` |
| `docs/design/2026-10-20-knowledge-main-drama-acceptance.md` | 68 | `fb4b46106166` |
| `docs/design/2026-10-20-libtv-novel-detail-study.md` | 210 | `4b83ee7e2bdb` |
| `docs/design/2026-10-20-libtv-novel-research.md` | 152 | `344783edd62e` |
| `docs/design/2026-10-20-markdown-viewer.md` | 122 | `0ca593823c8e` |
| `docs/design/2026-10-20-model-management.md` | 107 | `7270fc981ba0` |
| `docs/design/2026-10-20-module-progress.md` | 256 | `5c9e69192d1f` |
| `docs/design/2026-10-20-novel-libtv-implementation.md` | 75 | `e040cb287441` |
| `docs/design/2026-10-20-novel-to-drama.md` | 268 | `42e4db3efafa` |
| `docs/design/2026-10-20-platform-messages.md` | 55 | `ced5dc41b5e1` |
| `docs/design/2026-10-20-project-council.md` | 320 | `01b95c669d86` |
| `docs/design/2026-10-20-script-skill-recommend.md` | 42 | `98de27c83887` |
| `docs/design/2026-10-20-skill-authoring-standard.md` | 168 | `9b60e1ec0d27` |
| `docs/design/2026-10-20-skill-detail-redesign.md` | 247 | `cf1ac7d243a7` |
| `docs/design/2026-10-20-热梗汇编.md` | 1091 | `d0ba4d7030a3` |
| `docs/design/2026-10-20-热门小说一千部.md` | 4232 | `6a6e61485569` |
| `docs/design/2026-10-20-红果热播短剧300.md` | 1090 | `17104e5b1335` |
| `docs/design/2026-10-21-assets-account-storage-study.md` | 278 | `3788eb61e9b4` |
| `docs/design/2026-10-21-canvas-icon-standard.md` | 81 | `16d55dbe6979` |
| `docs/design/2026-10-21-conversation-cache/README.md` | 313 | `292053d3bcc9` |
| `docs/design/2026-10-21-conversation-cache/research.md` | 27 | `b8bbeb588738` |
| `docs/design/2026-10-21-creation-process/README.md` | 173 | `bac38d876844` |
| `docs/design/2026-10-21-creation-process/archive-reopen.md` | 53 | `ab85dd4bf78a` |
| `docs/design/2026-10-21-creation-process/editing.md` | 128 | `602be2099886` |
| `docs/design/2026-10-21-creation-process/implementation.md` | 91 | `460eef65e2ca` |
| `docs/design/2026-10-21-creation-process/research.md` | 51 | `207f93187ef8` |
| `docs/design/2026-10-21-creative-tools.md` | 79 | `16975b00acff` |
| `docs/design/2026-10-21-drama-agent-spec/00-开发总则.md` | 55 | `b017a7b50849` |
| `docs/design/2026-10-21-drama-agent-spec/01-共享协议.md` | 87 | `b99e2ad73027` |
| `docs/design/2026-10-21-drama-agent-spec/02-接入与存储.md` | 232 | `985b4d33ecb0` |
| `docs/design/2026-10-21-drama-agent-spec/03-工具与任务索引.md` | 178 | `3b3250c6c362` |
| `docs/design/2026-10-21-drama-agent-spec/04-验证与验收.md` | 83 | `e97c2d64a662` |
| `docs/design/2026-10-21-drama-agent-spec/README.md` | 44 | `a51b7f11ef4b` |
| `docs/design/2026-10-21-drama-agent-spec/contracts/requirements-dev.txt` | 3 | `e8eb075fe561` |
| `docs/design/2026-10-21-drama-agent-spec/roles/art.md` | 77 | `fadf597d3077` |
| `docs/design/2026-10-21-drama-agent-spec/roles/continuity.md` | 77 | `2e66d4ba0fc9` |
| `docs/design/2026-10-21-drama-agent-spec/roles/director.md` | 713 | `8c6664b3f089` |
| `docs/design/2026-10-21-drama-agent-spec/roles/edit_delivery.md` | 72 | `2a3cb0ab4c7e` |
| `docs/design/2026-10-21-drama-agent-spec/roles/episode_writer.md` | 433 | `ee98aba878cf` |
| `docs/design/2026-10-21-drama-agent-spec/roles/final_qc.md` | 69 | `a347797700eb` |
| `docs/design/2026-10-21-drama-agent-spec/roles/head_writer.md` | 472 | `0d7d72031a07` |
| `docs/design/2026-10-21-drama-agent-spec/roles/producer.md` | 59 | `f10f5c47375b` |
| `docs/design/2026-10-21-drama-agent-spec/roles/release.md` | 52 | `1cf511b04fb3` |
| `docs/design/2026-10-21-drama-agent-spec/roles/script_reviewer.md` | 387 | `fb4f71395364` |
| `docs/design/2026-10-21-drama-agent-spec/roles/shot_execution.md` | 76 | `f819b44cddf0` |
| `docs/design/2026-10-21-drama-agent-spec/roles/sound.md` | 80 | `f16287e258ed` |
| `docs/design/2026-10-21-drama-agent-spec/roles/source_analyst.md` | 414 | `078161989940` |
| `docs/design/2026-10-21-drama-agent-spec/roles/topic_planner.md` | 348 | `e3a0cbb19576` |
| `docs/design/2026-10-21-drama-production-wave1.md` | 123 | `ec22086aa4c1` |
| `docs/design/2026-10-21-emotion-creation-wave1.md` | 71 | `7969364a1d24` |
| `docs/design/2026-10-21-home-data.md` | 36 | `09b4a1a4eefb` |
| `docs/design/2026-10-21-product-team-execution.md` | 63 | `918cb2a77cb8` |
| `docs/design/2026-10-21-sandbox-agent-research/01-manus-evidence.md` | 188 | `6fe8054d2982` |
| `docs/design/2026-10-21-sandbox-agent-research/02-sandbox-gap.md` | 249 | `7de7a08a00df` |
| `docs/design/2026-10-21-sandbox-agent-research/03-agent-gap.md` | 257 | `8a5537c60ab5` |
| `docs/design/2026-10-21-sandbox-agent-research/04-system-design.md` | 241 | `391d3df1cfc1` |
| `docs/design/2026-10-21-sandbox-agent-research/05-evaluation.md` | 103 | `0aa2eb4f01ec` |
| `docs/design/2026-10-21-sandbox-agent-research/README.md` | 80 | `d667629d1490` |
| `docs/design/2026-10-21-产品团队.md` | 139 | `70f50fb46e47` |
| `docs/design/2026-10-21-全能创作电影语言补充.md` | 68 | `f03db3e028e2` |
| `docs/design/2026-10-21-剧本分类.md` | 19 | `4e8d8dc53b23` |
| `docs/design/2026-10-21-剧本编导与全能创作.md` | 63 | `351a1bbaa479` |
| `docs/design/2026-10-21-情绪创作系统/01-国内平台与作品.md` | 174 | `71af3b6e97c4` |
| `docs/design/2026-10-21-情绪创作系统/02-情绪机制与跨媒介工艺.md` | 204 | `4f1c648de440` |
| `docs/design/2026-10-21-情绪创作系统/03-现状核对与接入建议.md` | 143 | `c221fe473fe3` |
| `docs/design/2026-10-21-情绪创作系统/04-平台设计与开发规格.md` | 229 | `019b952df51d` |
| `docs/design/2026-10-21-情绪创作系统/05-原创案例与逐步验收.md` | 81 | `4712df72fd1a` |
| `docs/design/2026-10-21-情绪创作系统/06-创作工具对照与来源.md` | 52 | `8347a3ccda48` |
| `docs/design/2026-10-21-情绪创作系统/07-长视频漫画与音乐补充.md` | 64 | `c1102a3a85ff` |
| `docs/design/2026-10-21-情绪创作系统/08-国内长视频补充.md` | 57 | `ec2417ecd4e2` |
| `docs/design/2026-10-21-情绪创作系统/README.md` | 158 | `773d7d2e7d1f` |
| `docs/design/2026-10-21-爆款机制解析.md` | 98 | `8f6669a18407` |
| `docs/design/2026-10-21-短剧制作研究依据.md` | 107 | `bdbcef6440ef` |
| `docs/design/2026-10-21-短剧制作系统修订.md` | 295 | `e6a7cfb839cb` |
| `docs/design/2026-10-21-短剧智能体分工.md` | 66 | `ebc16d003bd5` |
| `docs/design/2026-10-21-短剧智能体协作设计.md` | 285 | `a5d6ba548c6f` |
| `docs/design/2026-10-21-通用创作平台/01-总体架构.md` | 105 | `9d5e07d6f494` |
| `docs/design/2026-10-21-通用创作平台/02-模块设计.md` | 262 | `6b421030d041` |
| `docs/design/2026-10-21-通用创作平台/03-五类工作流.md` | 139 | `f8d0eebff5b6` |
| `docs/design/2026-10-21-通用创作平台/04-数据与接口.md` | 164 | `9b86ce658268` |
| `docs/design/2026-10-21-通用创作平台/05-编排与质量.md` | 104 | `5cda55c6770b` |
| `docs/design/2026-10-21-通用创作平台/06-交互与实施.md` | 90 | `44b595da3cd3` |
| `docs/design/2026-10-21-通用创作平台/README.md` | 50 | `3ec5eb9a3663` |
| `docs/design/2026-10-21-通用创作平台/architecture-baseline.md` | 132 | `bc5c9b6f064e` |
| `docs/design/2026-10-21-通用创作平台/research-2026-10-24.md` | 36 | `4d9acce12e74` |
| `docs/design/2026-10-21-通用创作平台/research-commerce.md` | 176 | `8747b5ab74f9` |
| `docs/design/2026-10-21-通用创作平台/research-libtv.md` | 122 | `cd6cb35f49ca` |
| `docs/design/2026-10-21-通用创作平台/research-platforms.md` | 73 | `d11fbc8bb873` |
| `docs/design/2026-10-21-通用创作平台/research-story.md` | 104 | `36cb6c1b33e0` |
| `docs/design/2026-10-21-通用创作平台/spec/00-索引与合同约定.md` | 85 | `2f4cf12020a0` |
| `docs/design/2026-10-21-通用创作平台/spec/01-核心与执行开发规格.md` | 468 | `2a14eed4ed7b` |
| `docs/design/2026-10-21-通用创作平台/spec/02-商品与图层开发规格.md` | 1349 | `59399b625b2b` |
| `docs/design/2026-10-21-通用创作平台/spec/03-叙事与时序开发规格.md` | 1484 | `1d962dce8a2d` |
| `docs/design/2026-10-21-通用创作平台/spec/04-操作与页面状态.md` | 175 | `41a580f07e70` |
| `docs/design/2026-10-21-通用创作平台/spec/05-五场景执行追踪.md` | 167 | `f86cdca0fd6c` |
| `docs/design/2026-10-21-通用创作平台/spec/06-实现落点与迁移顺序.md` | 271 | `68ed81064e9a` |
| `docs/design/2026-10-21-通用创作平台/spec/07-实施任务与验收追踪.md` | 451 | `0bdbccdbdec3` |
| `docs/design/2026-10-21-通用创作平台/spec/08-源码差距与职责边界.md` | 185 | `29a1b1afe15e` |
| `docs/design/2026-10-21-通用创作平台/spec/09-计划编译与增量返工开发规格.md` | 222 | `c3bf9988997c` |
| `docs/design/2026-10-21-通用创作平台/spec/10-五场景交付与实施决策.md` | 326 | `cdabb4d00770` |
| `docs/design/2026-10-21-通用创作平台/spec/contracts/README.md` | 29 | `74c67ba40aa5` |
| `docs/design/2026-10-21-通用创作平台/spec/contracts/command-result-contracts.md` | 97 | `4838699c336f` |
| `docs/design/2026-10-21-通用创作平台/spec/contracts/commerce-contracts.md` | 163 | `b2d84daaddd8` |
| `docs/design/2026-10-21-通用创作平台/spec/contracts/core-extensions-contracts.md` | 104 | `2578188506c9` |
| `docs/design/2026-10-21-通用创作平台/spec/contracts/requirements-dev.txt` | 2 | `d3819fcad592` |
| `docs/design/2026-10-21-通用创作平台/spec/contracts/story-contracts.md` | 112 | `5aa7882db251` |
| `docs/design/2026-10-22-ugc-character-identity.md` | 40 | `a164e7e3e89a` |
| `docs/design/2026-10-22-功能可见范围.md` | 145 | `7ace181dc80a` |
| `docs/design/2026-10-23-system-integration-review.md` | 456 | `3c7cbbbd397b` |
| `docs/design/2026-10-23-创作团队系统/01-创作团队与岗位提示词.md` | 382 | `5a98d4e9b9c8` |
| `docs/design/2026-10-23-创作团队系统/02-制作流程与三十秒示例.md` | 206 | `f5617d4b0fb6` |
| `docs/design/2026-10-23-创作团队系统/03-语料知识库与创作机制.md` | 247 | `f7443090acbd` |
| `docs/design/2026-10-23-创作团队系统/04-研究与证据.md` | 70 | `03c599a972e7` |
| `docs/design/2026-10-23-创作团队系统/05-关系画布与开发者总览.md` | 94 | `c1ff2a70d747` |
| `docs/design/2026-10-23-创作团队系统/06-数据合同与实施验收.md` | 141 | `4041ceed852c` |
| `docs/design/2026-10-23-创作团队系统/07-创作决策与系列叙事.md` | 138 | `8fb01b7eaeeb` |
| `docs/design/2026-10-23-创作团队系统/08-视听生产与交付体系.md` | 184 | `011f10750f4c` |
| `docs/design/2026-10-23-创作团队系统/09-创作工作台与团队运营.md` | 243 | `379a12503671` |
| `docs/design/2026-10-23-创作团队系统/10-体系架构与功能闭环.md` | 168 | `8624834b0a09` |
| `docs/design/2026-10-23-创作团队系统/11-板块职责与系统接入.md` | 129 | `5c6d90b400ed` |
| `docs/design/2026-10-23-创作团队系统/12-岗位目录与专业能力.md` | 215 | `f850449dfd26` |
| `docs/design/2026-10-23-创作团队系统/13-团队编排与协作协议.md` | 180 | `fb054391e23a` |
| `docs/design/2026-10-23-创作团队系统/14-角色智能体合同与管理.md` | 135 | `b45505dc22b0` |
| `docs/design/2026-10-23-创作团队系统/15-开发者团队中心实施.md` | 173 | `bfccbc4f2806` |
| `docs/design/2026-10-23-创作团队系统/16-人与智能体项目协作.md` | 282 | `7486e46fcb08` |
| `docs/design/2026-10-23-创作团队系统/README.md` | 154 | `3fd12db4af62` |
| `docs/design/2026-10-25-professional-agent-runtime.md` | 74 | `31d2037eee00` |
| `docs/design/2026-10-需求台账.md` | 562 | `f32d0aca1640` |
| `docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md` | 1030 | `183418f769a2` |
| `docs/design/ORAFO-用户需求与产品版图深设计.md` | 547 | `3628951d9faf` |
| `docs/design/ORAFO-画布与制作工具深设计.md` | 708 | `0d653327cf88` |
| `docs/design/模块设计方案.md` | 1203 | `e08323583c1f` |
| `docs/design/需求与进度规范.md` | 107 | `c1d6f77f1a71` |

</details>

<details>
<summary>设计参考与资产文字，不作现行规则（12份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/design/assets/2026-10-20-et-brand/prompts-v2-art-film.md` | 33 | `d8c8ffac9c8a` |
| `docs/design/assets/2026-10-20-et-brand/prompts-v2-symbol-refinement.md` | 11 | `ae43d2da33fa` |
| `docs/design/assets/2026-10-20-et-brand/prompts-v3-distinct-open-frame.md` | 23 | `a34b5017a7d8` |
| `docs/design/assets/2026-10-20-et-brand/prompts-v3-negative-space-cleanup.md` | 13 | `8b255022fdc6` |
| `docs/design/assets/2026-10-20-et-brand/prompts-v4-angular-window.md` | 22 | `2e6cf1feb0f9` |
| `docs/design/assets/2026-10-20-et-brand/prompts-v4-wordmark-refinement.md` | 19 | `55afa4adbc78` |
| `docs/design/assets/2026-10-20-et-brand/prompts-v5-fold-gap-refinement.md` | 25 | `55de78fc68eb` |
| `docs/design/assets/2026-10-20-et-brand/prompts.md` | 38 | `c959cf1f8366` |
| `docs/design/icons/README.md` | 124 | `21dfdb1546c6` |
| `docs/design/refs/2026-10-20-ai-control-icons/README.md` | 17 | `6c109a00c146` |
| `docs/design/refs/2026-10-21-libtv-1.5-short-film/article.md` | 183 | `edf176c08a25` |
| `docs/design/refs/2026-10-21-libtv-1.5-short-film/index.md` | 64 | `770c57f56e6f` |

</details>

<details>
<summary>可再生进度投影，不手改（2份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/design/feature-progress/功能细项.md` | 14506 | `22bdcb4cecfe` |
| `docs/design/feature-progress/工程脑图.md` | 1239 | `2557e7ed8d82` |

</details>

<details>
<summary>早期图稿、设计过程与提示词，不作现行进度（701份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/design/studio/asset-collections-management-contract.md` | 27 | `98ce3668ccb1` |
| `docs/design/studio/asset-collections-management-review.md` | 64 | `4dc133113263` |
| `docs/design/studio/asset-organization-contract.md` | 73 | `1fa70989e390` |
| `docs/design/studio/asset-organization-review.md` | 31 | `52021d609f1d` |
| `docs/design/studio/asset-reference-20260928/prompt-v1.txt` | 4 | `fbc73f783d69` |
| `docs/design/studio/asset-reference-20260928/prompt-v2.txt` | 6 | `6ad3e40f106c` |
| `docs/design/studio/asset-reference-20260928/root-review.md` | 22 | `ded533937cbc` |
| `docs/design/studio/asset-search-contract.md` | 27 | `54cb0c1dc352` |
| `docs/design/studio/asset-search-review.md` | 30 | `37efde03e2bd` |
| `docs/design/studio/asset-usage-impact-contract.md` | 75 | `f6888479d15d` |
| `docs/design/studio/asset-usage-impact-location-session-contract.md` | 26 | `ef25950a4d5b` |
| `docs/design/studio/asset-usage-impact-self-review.md` | 21 | `54d1bbf8d03b` |
| `docs/design/studio/asset-use-creative-self-review.md` | 64 | `e85cdecd6350` |
| `docs/design/studio/asset-use-restrictions-reference.md` | 119 | `46aa682b45d2` |
| `docs/design/studio/assistant-ux-requirements.md` | 166 | `2da2c1d0873d` |
| `docs/design/studio/audio-delivery-entry-brief-review-v1.md` | 23 | `fac07b5a13a6` |
| `docs/design/studio/audio-delivery-review-v1.md` | 42 | `6ef54c172c48` |
| `docs/design/studio/audio-detach-root-review-20260923.md` | 12 | `11d1797d9075` |
| `docs/design/studio/audio-fades-history-contrast-root-review-20260924.md` | 6 | `e1fc0889de09` |
| `docs/design/studio/audio-fades-inherited-root-review-20260924.md` | 12 | `296f81c894ad` |
| `docs/design/studio/audio-fades-root-review-20260924.md` | 21 | `fe9630e6d717` |
| `docs/design/studio/brand-kit-review.md` | 58 | `589a1a53295b` |
| `docs/design/studio/brief-reference-review.md` | 48 | `b763ac7d95a4` |
| `docs/design/studio/brief-script-creative-review-20260922.md` | 88 | `04f279aecd01` |
| `docs/design/studio/canvas-media-review.md` | 24 | `52758b9805e0` |
| `docs/design/studio/canvas-mobile-toolbar-contract.md` | 63 | `34f4959cb49c` |
| `docs/design/studio/canvas-relation-keyboard-focus-contract.md` | 42 | `8e5fd9cd2b07` |
| `docs/design/studio/canvas-relations-contract.md` | 75 | `9b911913f06b` |
| `docs/design/studio/canvas-short-landscape-contract.md` | 63 | `07934cb7c5a5` |
| `docs/design/studio/caption-layout-review.md` | 66 | `44e501d1333e` |
| `docs/design/studio/character-package-ui-20261005-v1/budget-storage-states-desktop-v1.prompt.txt` | 6 | `899c01e918d7` |
| `docs/design/studio/character-package-ui-20261005-v1/budget-storage-states-desktop-v2.prompt.txt` | 2 | `b278abfe856a` |
| `docs/design/studio/character-package-ui-20261005-v1/budget-storage-states-desktop-v3.prompt.txt` | 2 | `d1b66d584a6e` |
| `docs/design/studio/character-package-ui-20261005-v1/consistency-mobile-v1.prompt.txt` | 8 | `522b9f9084b8` |
| `docs/design/studio/character-package-ui-20261005-v1/consistency-mobile-v2.prompt.txt` | 6 | `938409fb9975` |
| `docs/design/studio/character-package-ui-20261005-v1/consistency-mobile-v3.prompt.txt` | 2 | `3836bf58c104` |
| `docs/design/studio/character-package-ui-20261005-v1/consistency-review-desktop-v1.actual-prompt.txt` | 2 | `2282ad4473d3` |
| `docs/design/studio/character-package-ui-20261005-v1/consistency-review-desktop-v1.prompt.txt` | 10 | `3255adcb6938` |
| `docs/design/studio/character-package-ui-20261005-v1/consistency-review-desktop-v2.prompt.txt` | 2 | `b53078098f3c` |
| `docs/design/studio/character-package-ui-20261005-v1/consistency-review-desktop-v3.prompt.txt` | 2 | `1f06b43b66b5` |
| `docs/design/studio/character-package-ui-20261005-v1/controls-contract-v1.md` | 118 | `004938cbfd94` |
| `docs/design/studio/character-package-ui-20261005-v1/directions-desktop-v1.prompt.txt` | 4 | `8c049c3bcb79` |
| `docs/design/studio/character-package-ui-20261005-v1/directions-desktop-v2.prompt.txt` | 2 | `252e4667e94c` |
| `docs/design/studio/character-package-ui-20261005-v1/directions-desktop-v3.prompt.txt` | 2 | `c908a61f66cd` |
| `docs/design/studio/character-package-ui-20261005-v1/editors-desktop-v1.prompt.txt` | 5 | `ff42c6bea92e` |
| `docs/design/studio/character-package-ui-20261005-v1/editors-desktop-v2.prompt.txt` | 2 | `40772ed02ab9` |
| `docs/design/studio/character-package-ui-20261005-v1/errors-recovery-desktop-v1.prompt.txt` | 8 | `1ea95037b64e` |
| `docs/design/studio/character-package-ui-20261005-v1/errors-recovery-desktop-v2.prompt.txt` | 2 | `a62d155f026e` |
| `docs/design/studio/character-package-ui-20261005-v1/fixed-reference-reuse-desktop-v1.prompt.txt` | 4 | `68de9fce440d` |
| `docs/design/studio/character-package-ui-20261005-v1/identity-mobile-v1.prompt.txt` | 8 | `da1fd52ea70e` |
| `docs/design/studio/character-package-ui-20261005-v1/identity-mobile-v2.prompt.txt` | 2 | `26d63a2dd18d` |
| `docs/design/studio/character-package-ui-20261005-v1/identity-mobile-v3.prompt.txt` | 2 | `d44d0504a3fa` |
| `docs/design/studio/character-package-ui-20261005-v1/identity-mobile-v4.prompt.txt` | 2 | `56b3f1a0f429` |
| `docs/design/studio/character-package-ui-20261005-v1/identity-review-desktop-v1.prompt.txt` | 12 | `8d253c154d1e` |
| `docs/design/studio/character-package-ui-20261005-v1/initial-plan-desktop-v1.prompt.txt` | 7 | `ee129521ccb8` |
| `docs/design/studio/character-package-ui-20261005-v1/initial-plan-desktop-v2.prompt.txt` | 2 | `eec714d86fbb` |
| `docs/design/studio/character-package-ui-20261005-v1/input-desktop-v1.prompt.txt` | 9 | `991136a5f0fc` |
| `docs/design/studio/character-package-ui-20261005-v1/input-states-desktop-v1.prompt.txt` | 6 | `c6655e8df471` |
| `docs/design/studio/character-package-ui-20261005-v1/input-states-desktop-v2.prompt.txt` | 2 | `1ce5e067309f` |
| `docs/design/studio/character-package-ui-20261005-v1/package-manifest-desktop-v1.prompt.txt` | 10 | `904fad7f50b4` |
| `docs/design/studio/character-package-ui-20261005-v1/package-manifest-desktop-v2.prompt.txt` | 2 | `ffe6aa630e14` |
| `docs/design/studio/character-package-ui-20261005-v1/plan-budget-desktop-v1.prompt.txt` | 10 | `c596e2b23fe7` |
| `docs/design/studio/character-package-ui-20261005-v1/plan-budget-desktop-v2.prompt.txt` | 2 | `d003dd652fb6` |
| `docs/design/studio/character-package-ui-20261005-v1/progress-redo-desktop-v1.prompt.txt` | 5 | `cf251a08fddf` |
| `docs/design/studio/character-package-ui-20261005-v1/progress-redo-desktop-v2.prompt.txt` | 2 | `eb4803e937d2` |
| `docs/design/studio/character-package-ui-20261005-v1/received-recovery-desktop-v1.prompt.txt` | 8 | `b3869a43b86a` |
| `docs/design/studio/character-package-ui-20261005-v1/received-recovery-desktop-v2.prompt.txt` | 1 | `4cb3ccf44ba9` |
| `docs/design/studio/character-package-ui-20261005-v1/review-conditions-desktop-v1.prompt.txt` | 7 | `bf30e685a1dc` |
| `docs/design/studio/character-package-ui-20261005-v1/review-conditions-desktop-v2.prompt.txt` | 2 | `a62e9981ee7e` |
| `docs/design/studio/character-package-ui-20261005-v1/review-conditions-desktop-v3.prompt.txt` | 2 | `7a15bd1123b7` |
| `docs/design/studio/clip-picture-contract-proposal-20260923.md` | 165 | `faa80f189502` |
| `docs/design/studio/clip-picture-root-review-20260923.md` | 41 | `c18eebeb0b83` |
| `docs/design/studio/clip-rate-root-review-20260923.md` | 29 | `6698a2660d71` |
| `docs/design/studio/clip-replacement-review.md` | 32 | `4e747c7795fd` |
| `docs/design/studio/collaboration-review.md` | 33 | `ed5653fb9647` |
| `docs/design/studio/collections-review.md` | 52 | `97009ed1723f` |
| `docs/design/studio/comic-creation-manual-20261006-v1/create-desktop-prompt-v1.txt` | 2 | `829313756a6b` |
| `docs/design/studio/comic-creation-manual-20261006-v1/panel-desktop-prompt-v1.txt` | 2 | `0e663dea0ec4` |
| `docs/design/studio/comic-creation-manual-20261006-v1/panel-mobile-prompt-v1.txt` | 2 | `ee696e2262e7` |
| `docs/design/studio/comic-visual-story-20261006-v1.md` | 49 | `ebc63cca9125` |
| `docs/design/studio/comic-visual-story-20261006-v1/architecture-contract-v1.md` | 142 | `0fdca3e649af` |
| `docs/design/studio/comic-visual-story-20261006-v1/architecture-contract-v2.md` | 149 | `1ad29e5f8e05` |
| `docs/design/studio/comic-visual-story-20261006-v1/renderer-contract-v1.md` | 38 | `12e132f4c87c` |
| `docs/design/studio/comic-visual-story-20261006-v1/renderer-http-contract-v2.md` | 25 | `aba66b62a7fc` |
| `docs/design/studio/comic-visual-story-candidate-prompt-v1.txt` | 2 | `8abd7551ffcb` |
| `docs/design/studio/comic-visual-story-crop-shared-prompt-v1.txt` | 8 | `ccb58d11e919` |
| `docs/design/studio/comic-visual-story-delivery-prompt-v1.txt` | 2 | `c26f04d14e06` |
| `docs/design/studio/comic-visual-story-layout-prompt-v1.txt` | 2 | `4a2aefcec43d` |
| `docs/design/studio/comic-visual-story-layout-prompt-v2.txt` | 2 | `bdee165df05a` |
| `docs/design/studio/comic-visual-story-mobile-prompt-v1.txt` | 2 | `bb01849f0c17` |
| `docs/design/studio/comic-visual-story-preparation-prompt-v1.txt` | 2 | `e07e4656d1ab` |
| `docs/design/studio/comic-visual-story-recovery-prompt-v1.txt` | 6 | `564bd481ffb0` |
| `docs/design/studio/comic-visual-story-review-prompt-v1.txt` | 2 | `fdc52abe7050` |
| `docs/design/studio/comic-visual-story-review-prompt-v2.txt` | 2 | `9866ba7fe34f` |
| `docs/design/studio/comic-visual-story-text-prompt-v1.txt` | 2 | `03b18a174dc3` |
| `docs/design/studio/context-compaction-20261005-v1/contract-draft-v1.md` | 140 | `9594a7fd6a55` |
| `docs/design/studio/context-compaction-20261005-v1/implementation-notes-v1.md` | 46 | `076d8d0ea8fc` |
| `docs/design/studio/context-compaction-20261005-v1/root-review-addendum-v2.md` | 14 | `b6e55d5b136d` |
| `docs/design/studio/context-compaction-ui-20261005-v1/contract-v1.md` | 45 | `4225638f1cd1` |
| `docs/design/studio/context-compaction-ui-20261005-v1/implementation-notes-ui-v1.md` | 16 | `0c1510bd62c1` |
| `docs/design/studio/context-compaction-ui-20261005-v1/prompt-desktop-v1.txt` | 11 | `d037c51fd629` |
| `docs/design/studio/context-compaction-ui-20261005-v1/prompt-desktop-v2.txt` | 22 | `2ee1266d1e39` |
| `docs/design/studio/context-compaction-ui-20261005-v1/prompt-mobile-v1.txt` | 7 | `a3c519453b4a` |
| `docs/design/studio/context-compaction-ui-20261005-v1/prompt-mobile-v2.txt` | 10 | `77a2fcd2eef6` |
| `docs/design/studio/context-compaction-ui-20261005-v1/prompt-states-v1.txt` | 11 | `d8460c58fee9` |
| `docs/design/studio/context-compaction-ui-20261005-v1/prompt-states-v2.txt` | 2 | `64fda04d29fa` |
| `docs/design/studio/creative-decisions-20261005-v1/contract-draft-v1.md` | 161 | `1daa56bb685c` |
| `docs/design/studio/creative-decisions-20261005-v1/contract-v2.md` | 77 | `0dbd6ab13304` |
| `docs/design/studio/creative-decisions-20261005-v1/integration-addendum-v3.md` | 22 | `a5b32932206e` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/cancel-and-storage-v1.prompt.txt` | 8 | `211726bba4c6` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/cancel-and-storage-v2.prompt.txt` | 2 | `ee738a91e88f` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/controls-and-behavior-draft-v1.md` | 125 | `e3e0451ba6a3` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/decision-book-v1.prompt.txt` | 10 | `326341990821` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/decision-book-v2.prompt.txt` | 2 | `d7debcd0b691` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/decision-book-v3.prompt.txt` | 2 | `99ecd4f9beea` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/decision-book-v4.prompt.txt` | 2 | `d230b5555f85` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/desktop-decisions-v1.prompt.txt` | 10 | `11f2d1e447cf` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/desktop-decisions-v2.prompt.txt` | 2 | `1301ba3faa9d` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/management-controls-v1.prompt.txt` | 10 | `313c699e5f49` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/management-controls-v2.prompt.txt` | 2 | `9d6c592806fa` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/mobile-decisions-v1.prompt.txt` | 6 | `d73dc8c487e9` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/mobile-decisions-v2.prompt.txt` | 2 | `2a7c4a375701` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/plan-required-matters-v1.prompt.txt` | 6 | `649588b22a8c` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/plan-required-matters-v2.prompt.txt` | 2 | `4e287b2c09d0` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/question-editor-v1.prompt.txt` | 10 | `9530ed85d7f5` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/question-editor-v2.prompt.txt` | 2 | `404a7ba4cab8` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/recovery-states-v1.prompt.txt` | 10 | `aa2bc8ab5513` |
| `docs/design/studio/creative-decisions-ui-20261005-v1/recovery-states-v2.prompt.txt` | 2 | `329cef2877b6` |
| `docs/design/studio/delivery-checklist-review.md` | 43 | `bfde9d568a13` |
| `docs/design/studio/delivery-extended-review.md` | 51 | `034f77794d1a` |
| `docs/design/studio/domain-history-review.md` | 41 | `7bb48e5612c1` |
| `docs/design/studio/domain-visual-review.md` | 29 | `549dc7ef69d5` |
| `docs/design/studio/editor-visual-review.md` | 73 | `77ea7df24883` |
| `docs/design/studio/entity-details-contract.md` | 75 | `329eceb1ee90` |
| `docs/design/studio/entity-details-research.md` | 38 | `a4f43ef3cc65` |
| `docs/design/studio/entity-details-review.md` | 49 | `9cbc34c9faf8` |
| `docs/design/studio/film-caption-resegment-v1/desktop-v1/prompt.txt` | 17 | `b685860ce704` |
| `docs/design/studio/film-caption-resegment-v1/desktop-v2/prompt.txt` | 7 | `d64c4c0589d3` |
| `docs/design/studio/film-caption-resegment-v1/mobile-v1/prompt.txt` | 12 | `ce1af1040d17` |
| `docs/design/studio/film-caption-resegment-v1/saved-undo-v1/prompt.txt` | 4 | `4821d9aa4af7` |
| `docs/design/studio/film-caption-resegment-v1/states-v1/prompt.txt` | 7 | `0b562d4f90bb` |
| `docs/design/studio/final-review-register.md` | 134 | `dab4920d6e58` |
| `docs/design/studio/generated/collections-controls-v1.prompt.txt` | 2 | `b68bf10e55fb` |
| `docs/design/studio/generated/collections-desktop-v1.prompt.txt` | 2 | `4edea149201c` |
| `docs/design/studio/generated/collections-desktop-v2.prompt.txt` | 2 | `8843b400dbba` |
| `docs/design/studio/generated/collections-mobile-v2.prompt.txt` | 2 | `7519234159be` |
| `docs/design/studio/generated/collections-states-v1.prompt.txt` | 2 | `d742866b66dc` |
| `docs/design/studio/harness-text-proposal-20260928/prompt-v1.txt` | 8 | `e29aaeffc7d5` |
| `docs/design/studio/harness-text-proposal-20260928/recovery-prompt-v1.txt` | 12 | `fa1a7d0275ed` |
| `docs/design/studio/harness-text-proposal-20260928/recovery-review-draft-v1.md` | 17 | `8b402c228732` |
| `docs/design/studio/harness-text-proposal-20260928/recovery-root-review-v1.md` | 15 | `6f7a39b96f06` |
| `docs/design/studio/harness-text-proposal-20260928/root-review-v1.md` | 19 | `7746dea4bc3b` |
| `docs/design/studio/harness-text-proposal-20260928/start-prompt-v1.txt` | 2 | `3c11e99bcca3` |
| `docs/design/studio/harness-text-proposal-20260928/start-prompt-v2.txt` | 8 | `bc831012a0cd` |
| `docs/design/studio/harness-text-proposal-20260928/start-root-review-v2.md` | 8 | `f1779fcab351` |
| `docs/design/studio/interaction-contracts.md` | 162 | `089501308f01` |
| `docs/design/studio/interview-program-20261008-v1/audio-review-prompt-v1.txt` | 15 | `695d42b4c191` |
| `docs/design/studio/interview-program-20261008-v1/audio-review-prompt-v2.txt` | 6 | `54ee82e70bf0` |
| `docs/design/studio/interview-program-20261008-v1/cover-package-prompt-v1.txt` | 2 | `e40c747f42cc` |
| `docs/design/studio/interview-program-20261008-v1/cover-package-prompt-v2.txt` | 2 | `8d06dc22154d` |
| `docs/design/studio/libtv-oiioii-reference-20260922.md` | 31 | `57d14b023e47` |
| `docs/design/studio/local-drafts-review.md` | 34 | `8f0c08e680a4` |
| `docs/design/studio/material-start-20261003/controls-v1-prompt.txt` | 2 | `b047b461cf92` |
| `docs/design/studio/material-start-20261003/controls-v1-review.md` | 14 | `4980f47c69f1` |
| `docs/design/studio/material-start-20261003/prompt-v1.txt` | 12 | `0832ab03a6bd` |
| `docs/design/studio/material-start-20261003/prompt-v2.txt` | 2 | `94a1a9eddbd4` |
| `docs/design/studio/material-start-20261003/prompt-v3.txt` | 2 | `6a97d169bf6d` |
| `docs/design/studio/material-start-20261003/root-review-v1.md` | 14 | `43567b296a8a` |
| `docs/design/studio/material-start-20261003/root-review-v3.md` | 25 | `ca025970ecc2` |
| `docs/design/studio/media-production-review.md` | 43 | `1144db69befc` |
| `docs/design/studio/method-install-theme-20261005-v1/prompt-v1.txt` | 2 | `a7ff7325bf4d` |
| `docs/design/studio/narration-caption-method-20261005-v1/contract-v1.md` | 99 | `a9b1ed7ca626` |
| `docs/design/studio/narration-caption-method-20261005-v1/controls-v1.md` | 15 | `453cf9a83e29` |
| `docs/design/studio/narrative-first-film-next-v1/contract-draft.md` | 96 | `492344db5810` |
| `docs/design/studio/narrative-first-film-next-v2/contract-addendum-v1.md` | 238 | `aaca653c1db9` |
| `docs/design/studio/narrative-first-film-next-v2/contract-draft.md` | 98 | `abecca649f0b` |
| `docs/design/studio/narrative-first-film-next-v2/contract-reference-rejection-addendum-v4.md` | 10 | `67a3b6c08f75` |
| `docs/design/studio/narrative-first-film-next-v2/contract-speech-reading-addendum-v2.md` | 20 | `bdc22f9f3952` |
| `docs/design/studio/narrative-first-film-next-v2/contract-transcript-start-addendum-v3.md` | 10 | `f8506ee4bb82` |
| `docs/design/studio/narrative-first-film-next-v2/design-image-inputs.md` | 56 | `300a4d630f08` |
| `docs/design/studio/narrative-first-film-next-v2/mock-animatic-v1/generation-prompt.txt` | 8 | `e2d4b06df248` |
| `docs/design/studio/narrative-first-film-next-v2/mock-animatic-v1/independent-self-review-v1.md` | 16 | `1eda38c226d5` |
| `docs/design/studio/narrative-first-film-next-v2/mock-animatic-v1/prompt.txt` | 7 | `b5c311f5f3ba` |
| `docs/design/studio/narrative-first-film-next-v2/mock-animatic-v2/independent-self-review-v1.md` | 16 | `15d0c7a43197` |
| `docs/design/studio/narrative-first-film-next-v2/mock-animatic-v2/prompt.txt` | 2 | `7a83b2fb5feb` |
| `docs/design/studio/narrative-first-film-next-v2/mock-animatic-v3/independent-self-review-v1.md` | 14 | `2fa28722bb0e` |
| `docs/design/studio/narrative-first-film-next-v2/mock-animatic-v3/prompt.txt` | 4 | `9e9b3ae27f39` |
| `docs/design/studio/narrative-first-film-next-v2/mock-delivery-v1/generation-prompt.txt` | 8 | `3c3a86746cb1` |
| `docs/design/studio/narrative-first-film-next-v2/mock-delivery-v1/independent-self-review-v1.md` | 14 | `0eb9edc516ac` |
| `docs/design/studio/narrative-first-film-next-v2/mock-delivery-v1/prompt.txt` | 7 | `6ad580280657` |
| `docs/design/studio/narrative-first-film-next-v2/mock-desktop-v1/independent-self-review-v1.md` | 16 | `d483d4ff286f` |
| `docs/design/studio/narrative-first-film-next-v2/mock-desktop-v1/prompt.txt` | 17 | `c2a512ad6c22` |
| `docs/design/studio/narrative-first-film-next-v2/mock-desktop-v1/self-review.md` | 22 | `01bbed1c5e34` |
| `docs/design/studio/narrative-first-film-next-v2/mock-desktop-v2/independent-self-review-v1.md` | 14 | `2adecd3a463f` |
| `docs/design/studio/narrative-first-film-next-v2/mock-desktop-v2/prompt.txt` | 9 | `85a916a843bb` |
| `docs/design/studio/narrative-first-film-next-v2/mock-direction-risk-v1/independent-self-review-v1.md` | 16 | `01617c5cfcb7` |
| `docs/design/studio/narrative-first-film-next-v2/mock-direction-risk-v1/prompt.txt` | 7 | `7b158d13517c` |
| `docs/design/studio/narrative-first-film-next-v2/mock-direction-risk-v2/independent-self-review-v1.md` | 14 | `3ad476c0a822` |
| `docs/design/studio/narrative-first-film-next-v2/mock-direction-risk-v2/prompt.txt` | 2 | `c805d83c0d78` |
| `docs/design/studio/narrative-first-film-next-v2/mock-local-redo-v1/generation-prompt.txt` | 8 | `54df345d4021` |
| `docs/design/studio/narrative-first-film-next-v2/mock-local-redo-v1/independent-self-review-v1.md` | 16 | `d5e50b3a63da` |
| `docs/design/studio/narrative-first-film-next-v2/mock-local-redo-v1/prompt.txt` | 7 | `87f5236d9e3a` |
| `docs/design/studio/narrative-first-film-next-v2/mock-local-redo-v2/independent-self-review-v1.md` | 14 | `e729460e7b61` |
| `docs/design/studio/narrative-first-film-next-v2/mock-local-redo-v2/prompt.txt` | 2 | `6a5d74139cea` |
| `docs/design/studio/narrative-first-film-next-v2/mock-mobile-core-v1/independent-self-review-v1.md` | 14 | `38e7f8b2bd2e` |
| `docs/design/studio/narrative-first-film-next-v2/mock-mobile-core-v1/prompt.txt` | 8 | `75bd1a43dc78` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-making-v1/independent-self-review-v1.md` | 16 | `98402c5f5aa6` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-making-v1/prompt.txt` | 7 | `0e07d1f55e30` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-making-v2/independent-self-review-final-v2.md` | 11 | `002c5e8c2f7b` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-making-v2/independent-self-review-v1.md` | 14 | `1d710b5eb664` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-making-v2/prompt.txt` | 2 | `af44961c8cbd` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-recovery-v1/generation-prompt.txt` | 8 | `b19ad740a097` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-recovery-v1/independent-self-review-final-v2.md` | 11 | `d3812cb67b7e` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-recovery-v1/independent-self-review-v1.md` | 14 | `504b11e2807e` |
| `docs/design/studio/narrative-first-film-next-v2/mock-states-recovery-v1/prompt.txt` | 7 | `0a853876c235` |
| `docs/design/studio/narrative-first-film-next-v2/mock-voice-v1/generation-prompt.txt` | 8 | `3cb8bae7224f` |
| `docs/design/studio/narrative-first-film-next-v2/mock-voice-v1/independent-self-review-v1.md` | 16 | `aebfa91350da` |
| `docs/design/studio/narrative-first-film-next-v2/mock-voice-v1/prompt.txt` | 7 | `48ea783cc5e4` |
| `docs/design/studio/narrative-first-film-next-v2/mock-voice-v2/independent-self-review-v1.md` | 16 | `0b573e225d59` |
| `docs/design/studio/narrative-first-film-next-v2/mock-voice-v2/prompt.txt` | 2 | `ec1403504da7` |
| `docs/design/studio/narrative-first-film-next-v2/mock-voice-v3/independent-self-review-v1.md` | 14 | `e054f68d4a5e` |
| `docs/design/studio/narrative-first-film-next-v2/mock-voice-v3/prompt.txt` | 2 | `30982466682b` |
| `docs/design/studio/narrative-start-first-batch-v1/contract.md` | 156 | `7f348b3ea5a4` |
| `docs/design/studio/paper-edit-existing-20261004/prompt-desktop-v1.txt` | 12 | `35b952afa545` |
| `docs/design/studio/paper-edit-existing-20261004/prompt-desktop-v2.txt` | 9 | `23f1f9150b0c` |
| `docs/design/studio/paper-edit-existing-20261004/prompt-mobile-v1.txt` | 11 | `138f76595d13` |
| `docs/design/studio/paper-edit-existing-20261004/prompt-mobile-v2.txt` | 9 | `cd71d011404d` |
| `docs/design/studio/paper-edit-existing-20261004/prompt-states-v1.txt` | 13 | `8c2f4e37886d` |
| `docs/design/studio/paper-edit-existing-20261004/prompt-states-v2.txt` | 7 | `6017f7b6d2de` |
| `docs/design/studio/paper-edit-existing-20261004/root-review-v1.md` | 27 | `ccb3b85aed4d` |
| `docs/design/studio/paper-edit-existing-20261004/self-review-v2.md` | 39 | `5275cf18ed3b` |
| `docs/design/studio/paper-edit-review.md` | 39 | `d43b454553d3` |
| `docs/design/studio/picture-motion-export-recovery-review-v1.md` | 21 | `1efc77f6ea70` |
| `docs/design/studio/picture-motion-review-v1.md` | 30 | `72acc3867c2f` |
| `docs/design/studio/preview-range-root-review-20260924.md` | 23 | `d856267f11a8` |
| `docs/design/studio/preview-range-root-review-v2-20260924.md` | 19 | `7178bc1641d7` |
| `docs/design/studio/product-setup-entry-20261005-v1/contract-v1.md` | 22 | `b1a4e830591d` |
| `docs/design/studio/product-setup-entry-20261005-v1/desktop-v1.prompt.txt` | 2 | `9fb902f22495` |
| `docs/design/studio/product-setup-entry-20261005-v1/mobile-v1.prompt.txt` | 2 | `ff3e57504ce6` |
| `docs/design/studio/product-setup-entry-20261005-v1/mobile-v2.prompt.txt` | 1 | `d2a6985d5f7f` |
| `docs/design/studio/product-setup-entry-20261005-v1/states-v1.prompt.txt` | 2 | `5f8f89fa7070` |
| `docs/design/studio/product-setup-entry-20261005-v1/states-v2.prompt.txt` | 1 | `7464505db139` |
| `docs/design/studio/product-visual-contract-20261005-v1/contract-addendum-v2.md` | 29 | `6fdc970e95c5` |
| `docs/design/studio/product-visual-contract-20261005-v1/contract-draft-v1.md` | 218 | `b08afc1aab13` |
| `docs/design/studio/product-visual-contract-20261005-v1/method-execution-contract-v3.md` | 38 | `3ecf07fdbc43` |
| `docs/design/studio/product-visual-demo-20261005-v1/prompt.txt` | 2 | `28113952c9b3` |
| `docs/design/studio/product-visual-renderer-20261005-v1/activity-binding-addendum-v2.md` | 26 | `0e5f9db8caa9` |
| `docs/design/studio/product-visual-renderer-20261005-v1/activity-binding-contract-v1.md` | 26 | `c92c3ac8506f` |
| `docs/design/studio/product-visual-renderer-20261005-v1/dependencies-and-integration-v1.md` | 42 | `3dadaebf4108` |
| `docs/design/studio/product-visual-ui-20261005-v1/admission-desktop-v1.prompt.txt` | 2 | `945ab0a46543` |
| `docs/design/studio/product-visual-ui-20261005-v1/admission-desktop-v2.prompt.txt` | 2 | `e4017caf09e8` |
| `docs/design/studio/product-visual-ui-20261005-v1/composition-desktop-v1.prompt.txt` | 4 | `047db11a3b17` |
| `docs/design/studio/product-visual-ui-20261005-v1/composition-mobile-v1.prompt.txt` | 2 | `02dc1f89ad45` |
| `docs/design/studio/product-visual-ui-20261005-v1/composition-mobile-v2.prompt.txt` | 2 | `d789d4626648` |
| `docs/design/studio/product-visual-ui-20261005-v1/direction-desktop-v1.prompt.txt` | 2 | `b9b2bec9de03` |
| `docs/design/studio/product-visual-ui-20261005-v1/failed-desktop-v1.prompt.txt` | 9 | `8f27561d18bc` |
| `docs/design/studio/product-visual-ui-20261005-v1/failed-desktop-v2.prompt.txt` | 8 | `55c97a827516` |
| `docs/design/studio/product-visual-ui-20261005-v1/generation-desktop-v1.prompt.txt` | 10 | `4431f8b3fa27` |
| `docs/design/studio/product-visual-ui-20261005-v1/input-desktop-v1.prompt.txt` | 2 | `f199133b8b60` |
| `docs/design/studio/product-visual-ui-20261005-v1/input-mobile-v1.prompt.txt` | 13 | `d8e58e98cd80` |
| `docs/design/studio/product-visual-ui-20261005-v1/input-mobile-v2.prompt.txt` | 11 | `1fcf27c2fd7f` |
| `docs/design/studio/product-visual-ui-20261005-v1/package-complete-mobile-v1.prompt.txt` | 8 | `e44ef7e51b99` |
| `docs/design/studio/product-visual-ui-20261005-v1/package-complete-mobile-v2.prompt.txt` | 1 | `45233ec76407` |
| `docs/design/studio/product-visual-ui-20261005-v1/package-complete-mobile-v3.prompt.txt` | 2 | `2bbc75ed009c` |
| `docs/design/studio/product-visual-ui-20261005-v1/package-desktop-v1.prompt.txt` | 4 | `26ce8f95aa31` |
| `docs/design/studio/product-visual-ui-20261005-v1/package-desktop-v2.prompt.txt` | 8 | `af2e9df4e2d9` |
| `docs/design/studio/product-visual-ui-20261005-v1/review-desktop-v1.prompt.txt` | 4 | `4e39202b51d9` |
| `docs/design/studio/product-visual-ui-20261005-v1/review-mobile-v1.prompt.txt` | 11 | `5de48c82127d` |
| `docs/design/studio/product-visual-ui-20261005-v1/stale-mobile-v1.prompt.txt` | 7 | `3319627cfc2b` |
| `docs/design/studio/product-visual-ui-20261005-v1/state-controls-draft-v1.md` | 20 | `17a2ac4f8a7f` |
| `docs/design/studio/product-visual-ui-20261005-v1/unknown-desktop-v1.prompt.txt` | 10 | `9f9465e28c24` |
| `docs/design/studio/production-plan-review.md` | 12 | `e30ec44543ee` |
| `docs/design/studio/program-single-media-preview-proposal.md` | 158 | `4c11dc749653` |
| `docs/design/studio/program-single-media-states-review-20260923.md` | 25 | `1b12c2ab15d5` |
| `docs/design/studio/project-conflict-independent-review.md` | 22 | `0793d5cad06b` |
| `docs/design/studio/project-conflict-review.md` | 20 | `8ce0320fd56e` |
| `docs/design/studio/project-creation-recovery-review-v1.md` | 16 | `959212ef9a47` |
| `docs/design/studio/project-creation-states-review-v1.md` | 6 | `2023dc195066` |
| `docs/design/studio/project-lifecycle-review.md` | 81 | `87b2db305c16` |
| `docs/design/studio/project-list-lifecycle-review.md` | 40 | `b794198b2907` |
| `docs/design/studio/prompt-authoring-contract.md` | 113 | `55938ca65c2a` |
| `docs/design/studio/prompt-authoring-review.md` | 59 | `c2334cb4ac91` |
| `docs/design/studio/prompt-experiment-contract.md` | 80 | `a3a0e4314caa` |
| `docs/design/studio/prompt-experiment-review.md` | 53 | `c453fc32fd1d` |
| `docs/design/studio/prompt-register.md` | 334 | `611e78ff75d8` |
| `docs/design/studio/prompts-20260915.md` | 20 | `960d6a94827e` |
| `docs/design/studio/prompts/asset-collections-availability-v1.txt` | 17 | `9533ec6539ae` |
| `docs/design/studio/prompts/asset-collections-desktop-v1.txt` | 14 | `58fd04db33f5` |
| `docs/design/studio/prompts/asset-collections-desktop-v2.txt` | 4 | `87300fd9fabc` |
| `docs/design/studio/prompts/asset-collections-lifecycle-v1.txt` | 17 | `4c6b8d75be21` |
| `docs/design/studio/prompts/asset-collections-lifecycle-v2.txt` | 6 | `4127892756eb` |
| `docs/design/studio/prompts/asset-collections-members-v1.txt` | 11 | `12a75eb9ffd6` |
| `docs/design/studio/prompts/asset-collections-mobile-flow-v1.txt` | 11 | `f65b4e265b0a` |
| `docs/design/studio/prompts/asset-collections-mobile-order-v1.txt` | 11 | `3d57ae6ed5e7` |
| `docs/design/studio/prompts/asset-collections-mobile-order-v2.txt` | 6 | `d13bbae4ec52` |
| `docs/design/studio/prompts/asset-collections-order-v1.txt` | 9 | `96cc556b9457` |
| `docs/design/studio/prompts/asset-collections-receipts-v1.txt` | 13 | `4aeaa70a2dbd` |
| `docs/design/studio/prompts/asset-collections-receipts-v2.txt` | 6 | `e0b2611ef928` |
| `docs/design/studio/prompts/asset-organization-controls-v1.txt` | 6 | `3544d06544d5` |
| `docs/design/studio/prompts/asset-organization-controls-v2.txt` | 2 | `66e74153d86f` |
| `docs/design/studio/prompts/asset-organization-desktop-v2.txt` | 6 | `a3f13dcbd646` |
| `docs/design/studio/prompts/asset-organization-desktop-v3.txt` | 2 | `ab0e3d333413` |
| `docs/design/studio/prompts/asset-organization-import-v1.txt` | 4 | `ee30510487ca` |
| `docs/design/studio/prompts/asset-organization-import-v2.txt` | 2 | `9a84ca177f67` |
| `docs/design/studio/prompts/asset-organization-mobile-flow-v1.txt` | 5 | `be59068556c6` |
| `docs/design/studio/prompts/asset-organization-mobile-v1.txt` | 6 | `175eb39cc76a` |
| `docs/design/studio/prompts/asset-organization-mobile-v2.txt` | 2 | `86bfb19240fc` |
| `docs/design/studio/prompts/asset-organization-states-v1.txt` | 8 | `d210b6b97ea9` |
| `docs/design/studio/prompts/asset-organization-states-v2.txt` | 2 | `679988ad6e6e` |
| `docs/design/studio/prompts/asset-search-desktop-v1.txt` | 10 | `0013b8d4b52f` |
| `docs/design/studio/prompts/asset-search-desktop-v2.txt` | 2 | `62839f77bbe3` |
| `docs/design/studio/prompts/asset-search-mobile-states-v1.txt` | 7 | `720103942ae3` |
| `docs/design/studio/prompts/asset-search-mobile-v1.txt` | 6 | `972db0a7bc96` |
| `docs/design/studio/prompts/asset-search-mobile-v2.txt` | 2 | `e1d7d8c58fdf` |
| `docs/design/studio/prompts/asset-search-states-v1.txt` | 7 | `6ec25663f0f1` |
| `docs/design/studio/prompts/asset-search-states-v2.txt` | 2 | `7d53627c7e56` |
| `docs/design/studio/prompts/asset-usage-impact-controls-v1.txt` | 49 | `8f9128f6ca63` |
| `docs/design/studio/prompts/asset-usage-impact-desktop-v1.txt` | 24 | `4089b26cdd41` |
| `docs/design/studio/prompts/asset-usage-impact-desktop-v2.txt` | 32 | `51cffac231c1` |
| `docs/design/studio/prompts/asset-usage-impact-identity320-v1.txt` | 17 | `e8835351051a` |
| `docs/design/studio/prompts/asset-usage-impact-location-session-v1.txt` | 12 | `103964f198fa` |
| `docs/design/studio/prompts/asset-usage-impact-mobile320-v1.txt` | 26 | `8cf54bd9c99f` |
| `docs/design/studio/prompts/asset-usage-impact-mobile320-v2.txt` | 30 | `51eddbd58f65` |
| `docs/design/studio/prompts/asset-usage-impact-mobile320-v3.txt` | 13 | `0833db018a6a` |
| `docs/design/studio/prompts/asset-usage-impact-mobile390-v1.txt` | 18 | `e712a8fe9521` |
| `docs/design/studio/prompts/asset-usage-impact-mobile390-v2.txt` | 20 | `19a196f63d7b` |
| `docs/design/studio/prompts/asset-usage-impact-mobile390-v3.txt` | 22 | `bbb168cce67e` |
| `docs/design/studio/prompts/asset-usage-impact-states-v1.txt` | 15 | `8ed670c7caec` |
| `docs/design/studio/prompts/asset-use-creative-controls-v1.txt` | 6 | `c5e9664479b7` |
| `docs/design/studio/prompts/asset-use-creative-controls-v2.txt` | 6 | `b4520c4b1bad` |
| `docs/design/studio/prompts/asset-use-creative-desktop-v1.txt` | 16 | `b25686f4921c` |
| `docs/design/studio/prompts/asset-use-creative-edit-v1.txt` | 8 | `197a033793c8` |
| `docs/design/studio/prompts/asset-use-creative-history-v1.txt` | 4 | `e126ffb846e2` |
| `docs/design/studio/prompts/asset-use-creative-history-v2.txt` | 2 | `6d966a51472a` |
| `docs/design/studio/prompts/asset-use-creative-mobile390-v1.txt` | 4 | `4eac890e45cc` |
| `docs/design/studio/prompts/asset-use-creative-states320-v1.txt` | 10 | `42390a7293e6` |
| `docs/design/studio/prompts/asset-use-creative-states320-v2.txt` | 2 | `bbe7f421849f` |
| `docs/design/studio/prompts/asset-use-editor-desktop-v1.txt` | 8 | `fd2a5d990dd6` |
| `docs/design/studio/prompts/asset-use-editor-desktop-v2.txt` | 2 | `86fdd18e77e1` |
| `docs/design/studio/prompts/asset-use-record-desktop-v1.txt` | 10 | `0f8bfac1c97e` |
| `docs/design/studio/prompts/audio-delivery-checklist-v1.txt` | 9 | `7936bac0296b` |
| `docs/design/studio/prompts/audio-delivery-controls-states-v1.txt` | 10 | `b0b455372052` |
| `docs/design/studio/prompts/audio-delivery-desktop-mobile-v1.txt` | 10 | `0fc36362173b` |
| `docs/design/studio/prompts/audio-delivery-entry-brief-v1.txt` | 2 | `37e2de134d61` |
| `docs/design/studio/prompts/audio-detach-desktop-mobile-v1.txt` | 8 | `85af15818062` |
| `docs/design/studio/prompts/audio-fades-desktop-mobile-v1.txt` | 18 | `cb440e8f90b0` |
| `docs/design/studio/prompts/audio-fades-inherited-v1.txt` | 10 | `5436b7c75462` |
| `docs/design/studio/prompts/brand-kit-controls-v1.txt` | 7 | `6329c4e99412` |
| `docs/design/studio/prompts/brand-kit-controls-v2.txt` | 2 | `c75b6496ed15` |
| `docs/design/studio/prompts/brand-kit-desktop-initial-brief.txt` | 7 | `ee17b0a6449b` |
| `docs/design/studio/prompts/brand-kit-desktop-v1.txt` | 2 | `a1d15b1d0c62` |
| `docs/design/studio/prompts/brand-kit-desktop-v2.txt` | 2 | `0e8eb4f60aaa` |
| `docs/design/studio/prompts/brand-kit-mobile-v1.txt` | 5 | `0ee5f6bd7872` |
| `docs/design/studio/prompts/brand-kit-mobile-v2.txt` | 2 | `a1974cace886` |
| `docs/design/studio/prompts/brand-kit-placement-v1.txt` | 3 | `b5d9e77e9cea` |
| `docs/design/studio/prompts/brand-kit-states-v1.txt` | 5 | `f8109d002804` |
| `docs/design/studio/prompts/brand-kit-states-v2.txt` | 2 | `a404e14a9e22` |
| `docs/design/studio/prompts/brief-change-desktop-v1.txt` | 2 | `2127300ddae6` |
| `docs/design/studio/prompts/brief-creative-controls-v1.txt` | 12 | `fe701ef62645` |
| `docs/design/studio/prompts/brief-creative-controls-v2.txt` | 9 | `90348086e177` |
| `docs/design/studio/prompts/brief-creative-desktop-v1.txt` | 19 | `96a64efbd61f` |
| `docs/design/studio/prompts/brief-creative-desktop-v2.txt` | 7 | `907aa34b75c6` |
| `docs/design/studio/prompts/brief-creative-mobile390-v1.txt` | 12 | `1e0c8cd0a11d` |
| `docs/design/studio/prompts/brief-reference-states-v1.txt` | 2 | `7d9eba005f39` |
| `docs/design/studio/prompts/brief-structured-desktop-v1.txt` | 2 | `2b407c846873` |
| `docs/design/studio/prompts/canvas-mobile-short-focus-v1.txt` | 8 | `38027e282954` |
| `docs/design/studio/prompts/canvas-mobile-toolbar-v1.txt` | 12 | `434cc2bde3ec` |
| `docs/design/studio/prompts/canvas-mobile-toolbar-v2.txt` | 9 | `39a52dcd6638` |
| `docs/design/studio/prompts/canvas-relation-keyboard-focus-v1.txt` | 7 | `da145851fc5a` |
| `docs/design/studio/prompts/canvas-relations-desktop-v1.txt` | 8 | `6ed4b64115c1` |
| `docs/design/studio/prompts/canvas-relations-desktop-v2.txt` | 8 | `2babdf412b91` |
| `docs/design/studio/prompts/canvas-relations-desktop-v3.txt` | 7 | `a2113cf35ad7` |
| `docs/design/studio/prompts/canvas-relations-desktop-v4.txt` | 8 | `51ca1eaa57ea` |
| `docs/design/studio/prompts/canvas-relations-desktop-v5.txt` | 3 | `4534e9cffc22` |
| `docs/design/studio/prompts/canvas-relations-mobile-v1.txt` | 8 | `f44e95e6f4be` |
| `docs/design/studio/prompts/canvas-short-landscape-568-v2.txt` | 7 | `33314fab35f1` |
| `docs/design/studio/prompts/canvas-short-landscape-568-v3.txt` | 3 | `d202a87928ed` |
| `docs/design/studio/prompts/canvas-short-landscape-568-v4.txt` | 1 | `b3aa14752ebb` |
| `docs/design/studio/prompts/canvas-short-landscape-760-v2.txt` | 5 | `bf7ff4d13420` |
| `docs/design/studio/prompts/canvas-short-landscape-v1.txt` | 17 | `7dc955895da8` |
| `docs/design/studio/prompts/caption-creative-desktop-v1.txt` | 2 | `6f87adf9f67a` |
| `docs/design/studio/prompts/caption-creative-mobile-states-v1.txt` | 2 | `b7ea3f2458df` |
| `docs/design/studio/prompts/caption-creative-mobile-states-v2.txt` | 2 | `76b31512dc7a` |
| `docs/design/studio/prompts/caption-layout-desktop-v1.txt` | 7 | `6697a8f7aaee` |
| `docs/design/studio/prompts/caption-layout-mobile-detail-v1.txt` | 2 | `ba810379bced` |
| `docs/design/studio/prompts/caption-layout-mobile-v1.txt` | 6 | `67471767a16d` |
| `docs/design/studio/prompts/caption-layout-states-v1.txt` | 9 | `e838c809bbce` |
| `docs/design/studio/prompts/clip-picture-critical-controls-v3.txt` | 9 | `b502f98724c6` |
| `docs/design/studio/prompts/clip-picture-desktop-mobile-v1.txt` | 10 | `54d71224f9b9` |
| `docs/design/studio/prompts/clip-picture-mobile-recovery-v2.txt` | 10 | `e9e961c3e832` |
| `docs/design/studio/prompts/clip-rate-desktop-mobile-v1.txt` | 16 | `06761513ee5b` |
| `docs/design/studio/prompts/clip-replacement-desktop-v1.txt` | 9 | `2c1d8bd6c983` |
| `docs/design/studio/prompts/clip-replacement-mobile-v1.txt` | 10 | `ff957b0430d5` |
| `docs/design/studio/prompts/clip-replacement-mobile-v2.txt` | 2 | `cbe611273d89` |
| `docs/design/studio/prompts/clip-replacement-states-v1.txt` | 11 | `7e7ff51fe21a` |
| `docs/design/studio/prompts/collaboration-desktop-v1.txt` | 11 | `ca4bc74f2c6a` |
| `docs/design/studio/prompts/collaboration-mobile-v1.txt` | 8 | `4fcf9811c2ae` |
| `docs/design/studio/prompts/collaboration-mobile-v2.txt` | 2 | `62ebb547ac44` |
| `docs/design/studio/prompts/collaboration-states-v1.txt` | 11 | `9954dd089d87` |
| `docs/design/studio/prompts/collaboration-states-v2.txt` | 2 | `3cac6dffd038` |
| `docs/design/studio/prompts/creative-home-libtv-oiioii-v1.txt` | 12 | `e486fc9487e4` |
| `docs/design/studio/prompts/creative-workbench-libtv-oiioii-v1.txt` | 14 | `2f93ce5043d1` |
| `docs/design/studio/prompts/delivery-checklist-desktop-v1.txt` | 2 | `c70f902cbd87` |
| `docs/design/studio/prompts/delivery-checklist-mobile-v1.txt` | 2 | `b04426d1fcae` |
| `docs/design/studio/prompts/delivery-checklist-mobile-v2.txt` | 2 | `823a553cc48b` |
| `docs/design/studio/prompts/delivery-checklist-states-v1.txt` | 2 | `a328934642b7` |
| `docs/design/studio/prompts/delivery-extended-controls-v1.txt` | 2 | `19f751babdea` |
| `docs/design/studio/prompts/delivery-extended-desktop-v1.txt` | 2 | `3267b07b4a6c` |
| `docs/design/studio/prompts/delivery-extended-mobile-v1.txt` | 2 | `67fb15c8fc63` |
| `docs/design/studio/prompts/delivery-extended-mobile-v2.txt` | 2 | `9ba79926a4d7` |
| `docs/design/studio/prompts/delivery-extended-states-v1.txt` | 2 | `f2661618c59a` |
| `docs/design/studio/prompts/delivery-fixed-review-desktop-v1.txt` | 2 | `9be13e3002a4` |
| `docs/design/studio/prompts/delivery-recovery-states-v2.txt` | 12 | `f53ce9fb9f84` |
| `docs/design/studio/prompts/delivery-uncertain-picture-v1.txt` | 2 | `8d43d59ce0fa` |
| `docs/design/studio/prompts/delivery-use-check-desktop-v1.txt` | 12 | `846477cdbc35` |
| `docs/design/studio/prompts/delivery-use-check-desktop-v2.txt` | 2 | `fa299f0d462c` |
| `docs/design/studio/prompts/delivery-use-creative-decision-v1.txt` | 8 | `d03cd5ffe2a0` |
| `docs/design/studio/prompts/delivery-use-creative-decision-v2.txt` | 4 | `f19800db4b25` |
| `docs/design/studio/prompts/delivery-use-creative-desktop-v1.txt` | 12 | `fca28ac4e633` |
| `docs/design/studio/prompts/delivery-use-creative-history-v1.txt` | 6 | `8cb5571f160c` |
| `docs/design/studio/prompts/delivery-use-creative-history-v2.txt` | 2 | `81fa4275e165` |
| `docs/design/studio/prompts/delivery-use-creative-mobile-v1.txt` | 6 | `85cc90001091` |
| `docs/design/studio/prompts/delivery-use-creative-mobile-v2.txt` | 2 | `09c5567d4a4e` |
| `docs/design/studio/prompts/editor-brief-v1.txt` | 3 | `4dd14f9aeafa` |
| `docs/design/studio/prompts/editor-brief-v2.txt` | 2 | `05f261b331b9` |
| `docs/design/studio/prompts/editor-canvas-v4.txt` | 4 | `0586757a7c23` |
| `docs/design/studio/prompts/editor-design-v4.txt` | 8 | `7c5570078ce0` |
| `docs/design/studio/prompts/editor-design-v5.txt` | 3 | `e793faabdd7e` |
| `docs/design/studio/prompts/editor-design-v6.txt` | 2 | `0443a05398ca` |
| `docs/design/studio/prompts/editor-image-mask-v1.txt` | 4 | `848fca58cfe4` |
| `docs/design/studio/prompts/editor-image-mask-v2.txt` | 2 | `9e86c52679a8` |
| `docs/design/studio/prompts/editor-media-controls-v1.txt` | 8 | `6c83d6ec9dc9` |
| `docs/design/studio/prompts/editor-media-controls-v2.txt` | 2 | `edf5373fe4c0` |
| `docs/design/studio/prompts/editor-script-v1.txt` | 3 | `98a52a1adc1e` |
| `docs/design/studio/prompts/editor-script-v2.txt` | 2 | `d0cd4c56fbfe` |
| `docs/design/studio/prompts/editor-storyboard-v1.txt` | 3 | `7a0947b4fe65` |
| `docs/design/studio/prompts/editor-storyboard-v2.txt` | 2 | `3df9ec692e3d` |
| `docs/design/studio/prompts/editor-timeline-v1.txt` | 5 | `6477bc8189a1` |
| `docs/design/studio/prompts/editor-timeline-v2.txt` | 2 | `f8860b96e512` |
| `docs/design/studio/prompts/editor-timeline-v3.txt` | 2 | `3e1bb06ba2f1` |
| `docs/design/studio/prompts/entity-details-actions-v1.txt` | 6 | `47480ae09f8a` |
| `docs/design/studio/prompts/entity-details-desktop-v1.txt` | 9 | `2838645d9a44` |
| `docs/design/studio/prompts/entity-details-desktop-v2.txt` | 2 | `3d9d9f98d709` |
| `docs/design/studio/prompts/entity-details-desktop-v3.txt` | 2 | `75217683fbe5` |
| `docs/design/studio/prompts/entity-details-mobile-v1.txt` | 4 | `64e4fb8d6fae` |
| `docs/design/studio/prompts/entity-details-state-editor-v1.txt` | 5 | `74b6711778e4` |
| `docs/design/studio/prompts/entity-details-state-editor-v2.txt` | 2 | `b64f520ae926` |
| `docs/design/studio/prompts/entity-details-states-v1.txt` | 8 | `009eaac9775e` |
| `docs/design/studio/prompts/entity-details-types-controls-v1.txt` | 4 | `2e2a4f9a589c` |
| `docs/design/studio/prompts/entity-details-types-controls-v2.txt` | 2 | `2af20afcab7b` |
| `docs/design/studio/prompts/local-drafts-concurrency-v1.txt` | 8 | `ad23ed991377` |
| `docs/design/studio/prompts/media-production-desktop-v1.txt` | 4 | `ee12a0414734` |
| `docs/design/studio/prompts/media-production-mobile-v1.txt` | 2 | `b90b42dd9e5b` |
| `docs/design/studio/prompts/media-production-mobile-v2.txt` | 2 | `9cbe8b351c2f` |
| `docs/design/studio/prompts/media-production-states-v1.txt` | 3 | `c538f8122e3a` |
| `docs/design/studio/prompts/media-production-states-v2.txt` | 2 | `d0e82bc941d3` |
| `docs/design/studio/prompts/paper-edit-desktop-v1.txt` | 2 | `3e6fed87821e` |
| `docs/design/studio/prompts/paper-edit-mobile-v1.txt` | 2 | `a33dec7e3223` |
| `docs/design/studio/prompts/paper-edit-states-v1.txt` | 2 | `c1590292acf9` |
| `docs/design/studio/prompts/paper-edit-states-v2.txt` | 2 | `f3ead8cae0f1` |
| `docs/design/studio/prompts/preview-range-desktop-mobile-v1.txt` | 2 | `66ea6d2c9ba8` |
| `docs/design/studio/prompts/preview-range-modal-desktop-mobile-v2.txt` | 2 | `60b4579bea8a` |
| `docs/design/studio/prompts/production-create-mobile-v1.txt` | 2 | `58c9b05a7c2a` |
| `docs/design/studio/prompts/production-handoff-mobile-v1.txt` | 2 | `4fe4f7a22806` |
| `docs/design/studio/prompts/production-handoff-mobile-v2.txt` | 2 | `1fe3f302e614` |
| `docs/design/studio/prompts/production-plan-desktop-v1.txt` | 2 | `a72d2798d4de` |
| `docs/design/studio/prompts/production-plan-desktop-v2.txt` | 2 | `1242a2aa5fde` |
| `docs/design/studio/prompts/program-single-media-states-v1.txt` | 11 | `c091ea81e192` |
| `docs/design/studio/prompts/program-single-media-states-v2.txt` | 2 | `afafbbf1244a` |
| `docs/design/studio/prompts/project-conflict-desktop-v1.txt` | 3 | `053e12dea433` |
| `docs/design/studio/prompts/project-conflict-mobile-v1.txt` | 4 | `c31167f01dbc` |
| `docs/design/studio/prompts/project-conflict-mobile-v2.txt` | 2 | `9caed022f711` |
| `docs/design/studio/prompts/project-creation-recovery-v1.txt` | 7 | `583b3507c48f` |
| `docs/design/studio/prompts/project-creation-states-v1.txt` | 5 | `3035a09eba59` |
| `docs/design/studio/prompts/project-lifecycle-actions-v1.txt` | 8 | `f8c992314611` |
| `docs/design/studio/prompts/project-lifecycle-controls-v1.txt` | 8 | `01061000ba2f` |
| `docs/design/studio/prompts/project-lifecycle-controls-v2.txt` | 2 | `f3ea8c855081` |
| `docs/design/studio/prompts/project-lifecycle-states-v1.txt` | 10 | `2a2883174fd5` |
| `docs/design/studio/prompts/project-list-lifecycle-mobile-v1.txt` | 9 | `e5f014ade3ef` |
| `docs/design/studio/prompts/project-list-lifecycle-mobile-v2.txt` | 2 | `d98db414bef3` |
| `docs/design/studio/prompts/project-list-lifecycle-v1.txt` | 14 | `2800c7a88446` |
| `docs/design/studio/prompts/project-list-lifecycle-v2.txt` | 11 | `4eb3edf76381` |
| `docs/design/studio/prompts/project-overview-desktop-v1.txt` | 11 | `13c8b184afa5` |
| `docs/design/studio/prompts/project-overview-mobile-v1.txt` | 8 | `9676ae433483` |
| `docs/design/studio/prompts/project-provision-record-v1.txt` | 5 | `6ec96fc8790b` |
| `docs/design/studio/prompts/prompt-author-controls-v1.txt` | 16 | `d890dee83489` |
| `docs/design/studio/prompts/prompt-author-controls-v2.txt` | 2 | `441fdc3db794` |
| `docs/design/studio/prompts/prompt-author-desktop-v1.txt` | 26 | `a64cd7f9f455` |
| `docs/design/studio/prompts/prompt-author-desktop-v2.txt` | 8 | `f705bd5dfdc8` |
| `docs/design/studio/prompts/prompt-author-mobile-v1.txt` | 11 | `48477e9d65a4` |
| `docs/design/studio/prompts/prompt-author-mobile-v2.txt` | 9 | `163eea50d500` |
| `docs/design/studio/prompts/prompt-author-mobile-v3.txt` | 2 | `4ecd6a013374` |
| `docs/design/studio/prompts/prompt-author-run-controls-v1.txt` | 15 | `f628524cf6f6` |
| `docs/design/studio/prompts/prompt-author-states-v1.txt` | 51 | `57f4f49c812a` |
| `docs/design/studio/prompts/prompt-experiment-controls-v1.txt` | 2 | `b91f5fb8325e` |
| `docs/design/studio/prompts/prompt-experiment-controls-v2.txt` | 2 | `d1f6fcaa4acd` |
| `docs/design/studio/prompts/prompt-experiment-controls-v3.txt` | 2 | `5ca603eb4452` |
| `docs/design/studio/prompts/prompt-experiment-mobile-v1.txt` | 2 | `7285c6b07d43` |
| `docs/design/studio/prompts/prompt-experiment-results-v1.txt` | 2 | `46c6d0c273b5` |
| `docs/design/studio/prompts/prompt-experiment-results-v2.txt` | 2 | `79873a333ce1` |
| `docs/design/studio/prompts/prompt-experiment-results-v3.txt` | 2 | `7a032ff451e0` |
| `docs/design/studio/prompts/prompt-experiment-results-v4.txt` | 2 | `bbc03e0221f4` |
| `docs/design/studio/prompts/prompt-experiment-setup-v1.txt` | 2 | `da277adf52a1` |
| `docs/design/studio/prompts/prompt-experiment-setup-v2.txt` | 2 | `c88b1b4960ac` |
| `docs/design/studio/prompts/prompt-experiment-states-v1.txt` | 2 | `7ecce8308962` |
| `docs/design/studio/prompts/prompt-experiment-states-v2.txt` | 2 | `874cc72b68d5` |
| `docs/design/studio/prompts/pronunciation-controls-v1.txt` | 14 | `f134b5c4fafd` |
| `docs/design/studio/prompts/pronunciation-desktop-v1.txt` | 28 | `2454f9045a7e` |
| `docs/design/studio/prompts/pronunciation-local-draft-v1.txt` | 2 | `9be3ba82898e` |
| `docs/design/studio/prompts/pronunciation-mobile-v1.txt` | 22 | `dbfaa09af436` |
| `docs/design/studio/prompts/pronunciation-mobile-v2.txt` | 10 | `0c1417ea7c14` |
| `docs/design/studio/prompts/pronunciation-mobile-v3.txt` | 11 | `c8694f10519d` |
| `docs/design/studio/prompts/pronunciation-recovery-withdraw-v1.txt` | 8 | `00280fe4d52a` |
| `docs/design/studio/prompts/pronunciation-states-v1.txt` | 34 | `76c248ef327f` |
| `docs/design/studio/prompts/reference-generation-desktop-v1.txt` | 10 | `b7ddcb9bfed4` |
| `docs/design/studio/prompts/reference-generation-desktop-v2.txt` | 7 | `386a303ae502` |
| `docs/design/studio/prompts/reference-generation-mobile-v1.txt` | 9 | `1ae78f34ef71` |
| `docs/design/studio/prompts/reference-generation-mobile-v2.txt` | 8 | `f4d10ebba5fa` |
| `docs/design/studio/prompts/reference-understanding-desktop-v1.txt` | 2 | `f9187c0f2811` |
| `docs/design/studio/prompts/reference-understanding-desktop-v2.txt` | 2 | `fd38dedfc089` |
| `docs/design/studio/prompts/runtime-assistant-v1.txt` | 10 | `6050ec51cd56` |
| `docs/design/studio/prompts/runtime-assistant-v2.txt` | 2 | `398af608fa3e` |
| `docs/design/studio/prompts/runtime-center-v1.txt` | 14 | `535d19301ee9` |
| `docs/design/studio/prompts/runtime-center-v2.txt` | 2 | `52060d68bfdb` |
| `docs/design/studio/prompts/runtime-memory-v1.txt` | 10 | `3740128bae04` |
| `docs/design/studio/prompts/runtime-method-v1.txt` | 9 | `5f8323a0f9a3` |
| `docs/design/studio/prompts/runtime-prompt-v1.txt` | 8 | `b6592af1aeeb` |
| `docs/design/studio/prompts/runtime-prompt-v2.txt` | 2 | `7cfaeb18eec9` |
| `docs/design/studio/prompts/runtime-states-v1.txt` | 9 | `ac1c8d2b6494` |
| `docs/design/studio/prompts/runtime-states-v2.txt` | 2 | `fefa94d5577f` |
| `docs/design/studio/prompts/script-coverage-desktop-v1.txt` | 7 | `5af4410290b0` |
| `docs/design/studio/prompts/script-coverage-desktop-v2.txt` | 2 | `8a671a5e66db` |
| `docs/design/studio/prompts/script-coverage-mobile-v1.txt` | 5 | `a8e20556a8bc` |
| `docs/design/studio/prompts/script-coverage-mobile-v2.txt` | 2 | `c1abe06c1785` |
| `docs/design/studio/prompts/script-coverage-states-v1.txt` | 9 | `168b73be0ab3` |
| `docs/design/studio/prompts/script-coverage-states-v2.txt` | 2 | `43204bc6d1df` |
| `docs/design/studio/prompts/script-creative-controls-v1.txt` | 12 | `fb5396478408` |
| `docs/design/studio/prompts/script-creative-controls-v2.txt` | 7 | `453fa57f3cda` |
| `docs/design/studio/prompts/script-creative-desktop-v1.txt` | 28 | `3bcd2182caf9` |
| `docs/design/studio/prompts/script-creative-desktop-v2.txt` | 7 | `10acc9c9a952` |
| `docs/design/studio/prompts/script-creative-mobile320-v1.txt` | 10 | `676f97269738` |
| `docs/design/studio/prompts/script-creative-mobile320-v2.txt` | 10 | `cc2fdf3698f9` |
| `docs/design/studio/prompts/script-creative-mobile320-v3.txt` | 14 | `e766de9ac4ec` |
| `docs/design/studio/prompts/script-file-import-desktop-v1.txt` | 16 | `fa285f6e20af` |
| `docs/design/studio/prompts/script-file-import-desktop-v2.txt` | 2 | `3181ce6e11ce` |
| `docs/design/studio/prompts/script-file-import-mobile-v1.txt` | 12 | `571eb4d44d0c` |
| `docs/design/studio/prompts/script-file-import-states-v1.txt` | 10 | `175358d9ef92` |
| `docs/design/studio/prompts/script-structured-desktop-v1.txt` | 9 | `943dbe81150d` |
| `docs/design/studio/prompts/script-structured-desktop-v2.txt` | 2 | `8ec59c9228fd` |
| `docs/design/studio/prompts/script-structured-desktop-v3.txt` | 2 | `1ae27c0d5382` |
| `docs/design/studio/prompts/skill-install-dependency-v1.txt` | 2 | `261fd21eb34d` |
| `docs/design/studio/prompts/skill-install-desktop-v1.txt` | 5 | `80517dc700f6` |
| `docs/design/studio/prompts/skill-install-desktop-v2.txt` | 2 | `1da01eff4915` |
| `docs/design/studio/prompts/skill-install-legacy-confirm-v1.txt` | 4 | `ac8915bdb82f` |
| `docs/design/studio/prompts/skill-install-legacy-confirm-v2.txt` | 2 | `09874c49f6ac` |
| `docs/design/studio/prompts/skill-install-mobile-v1.txt` | 2 | `c031419359ba` |
| `docs/design/studio/prompts/skill-install-mobile-v2.txt` | 2 | `24b5ab01c823` |
| `docs/design/studio/prompts/skill-install-states-v1.txt` | 9 | `9df8c956bd02` |
| `docs/design/studio/prompts/skill-install-states-v2.txt` | 9 | `91668a9995c2` |
| `docs/design/studio/prompts/skill-install-upgrade-v1.txt` | 2 | `27ec747cd2ba` |
| `docs/design/studio/prompts/skill-install-upgrade-v2.txt` | 2 | `5c9c986cffe2` |
| `docs/design/studio/prompts/timeline-creative-desktop-v1.txt` | 2 | `d379a64f10f0` |
| `docs/design/studio/prompts/timeline-creative-desktop-v2.txt` | 2 | `3c617fa568e9` |
| `docs/design/studio/prompts/timeline-creative-mobile-states-v1.txt` | 2 | `60e80764ae40` |
| `docs/design/studio/prompts/timeline-creative-mobile-states-v2.txt` | 2 | `c9b81edaff75` |
| `docs/design/studio/prompts/timeline-creative-state-controls-v3.txt` | 2 | `df81e8da5fc5` |
| `docs/design/studio/prompts/timeline-waveform-desktop-mobile-v1.txt` | 8 | `d15e61f3b593` |
| `docs/design/studio/prompts/timeline-waveform-desktop-mobile-v2.txt` | 2 | `2d541628488b` |
| `docs/design/studio/prompts/transcript-desktop-v1.txt` | 2 | `01920bf29f9e` |
| `docs/design/studio/prompts/transcript-desktop-v2.txt` | 2 | `756bcb81c188` |
| `docs/design/studio/prompts/transcript-mobile-v1.txt` | 2 | `d586c81ccfec` |
| `docs/design/studio/prompts/transcript-states-v1.txt` | 2 | `c2563ed7cdce` |
| `docs/design/studio/prompts/transcript-states-v2.txt` | 2 | `e1d805d1a2cf` |
| `docs/design/studio/prompts/upload-tasks-desktop-v1.txt` | 10 | `c8082c75ed17` |
| `docs/design/studio/prompts/upload-tasks-desktop-v2.txt` | 2 | `2fc382e2d4f4` |
| `docs/design/studio/prompts/upload-tasks-mobile-v1.txt` | 5 | `fc500f9f1fa6` |
| `docs/design/studio/prompts/upload-tasks-mobile-v2.txt` | 2 | `eced3313a5a7` |
| `docs/design/studio/prompts/upload-tasks-states-v1.txt` | 10 | `ec1a6389838b` |
| `docs/design/studio/prompts/voice-configuration-mobile-v1.txt` | 14 | `5946f02c93e6` |
| `docs/design/studio/prompts/voice-configuration-mobile-v2.txt` | 2 | `1f025f697512` |
| `docs/design/studio/prompts/voice-configuration-mobile-v3.txt` | 2 | `876c5eda8ad7` |
| `docs/design/studio/prompts/voice-imported-originals-v1.txt` | 2 | `47a96530b570` |
| `docs/design/studio/prompts/voice-studio-desktop-v1.txt` | 16 | `08ef1641c58a` |
| `docs/design/studio/prompts/voice-studio-desktop-v2.txt` | 2 | `a9fd13efdd8b` |
| `docs/design/studio/prompts/voice-studio-mobile-v1.txt` | 7 | `d11edc557f03` |
| `docs/design/studio/prompts/voice-studio-states-v1.txt` | 7 | `1090fad3055e` |
| `docs/design/studio/pronunciation-review.md` | 47 | `8157ae360c02` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/controls-states-v1.prompt.txt` | 12 | `a69c0d0067db` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/controls-states-v2.prompt.txt` | 9 | `d1278c75d5f8` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/controls-states-v3.prompt.txt` | 2 | `9be260aa9552` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/controls-states-v4.prompt.txt` | 2 | `25bf77baca5d` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/design-notes.md` | 66 | `5a8a9dcd49ad` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/desktop-main-v1.prompt.txt` | 13 | `eeff5aa83eb8` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/desktop-main-v2.prompt.txt` | 2 | `f3f4c389f93c` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/mobile-main-v1.prompt.txt` | 11 | `e71d35a5272c` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/mobile-main-v2.prompt.txt` | 2 | `89bd12574f71` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/mobile-main-v3.prompt.txt` | 15 | `46bc493794fb` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/mobile-main-v4.prompt.txt` | 16 | `7c572ce018e0` |
| `docs/design/studio/protected-image-edit-next-20261004-v1/self-review-v1.md` | 32 | `184f92d3281c` |
| `docs/design/studio/reference-generation-review.md` | 52 | `ebb761e4695d` |
| `docs/design/studio/reference-video-analysis-20261005-v1/contract-draft-v1.md` | 44 | `9716d267b997` |
| `docs/design/studio/reference-video-analysis-20261005-v1/contract-runtime-slice-v1.md` | 34 | `0d78f58c938d` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/adoption-dialog-v1.prompt.txt` | 2 | `c7076b43c1b9` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/adoption-dialog-v2.prompt.txt` | 2 | `44d99b23ca1a` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/adoption-mobile-v1.prompt.txt` | 2 | `bbe6d08870be` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/controls-contract-v1.md` | 36 | `8671639e14cd` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/history-progress-desktop-v1.prompt.txt` | 2 | `3c8f08c5a0ca` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/input-desktop-v1.prompt.txt` | 8 | `2e2299110665` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/observations-desktop-v1.prompt.txt` | 2 | `aa9289a3aa64` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/rewrite-desktop-v1.prompt.txt` | 2 | `424c1f4b9f11` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/segments-desktop-v1.prompt.txt` | 5 | `90a2a4b50080` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/segments-desktop-v3.prompt.txt` | 2 | `db8ba98a60a5` |
| `docs/design/studio/reference-video-method-ui-20261005-v1/sound-desktop-v1-prompt.txt` | 2 | `ecb8a43fe47d` |
| `docs/design/studio/research-live-workspace-20261006-v1/desktop-prompt-v1.txt` | 2 | `e187ebc75b04` |
| `docs/design/studio/research-live-workspace-20261006-v1/mobile-prompt-v1.txt` | 2 | `7d64ed9b0816` |
| `docs/design/studio/research-method-ui-20261005-v1/check-translate-desktop-v1.prompt.txt` | 8 | `fccb576221ac` |
| `docs/design/studio/research-method-ui-20261005-v1/check-translate-desktop-v2.prompt.txt` | 3 | `16a7fd7145f7` |
| `docs/design/studio/research-method-ui-20261005-v1/draft-desktop-v1.prompt.txt` | 5 | `626b770f2e62` |
| `docs/design/studio/research-method-ui-20261005-v1/evidence-desktop-v1.prompt.txt` | 8 | `5a3a0727254d` |
| `docs/design/studio/research-method-ui-20261005-v1/input-desktop-v1.prompt.txt` | 8 | `f2599afe0ece` |
| `docs/design/studio/research-method-ui-20261005-v1/input-mobile-v1.prompt.txt` | 7 | `3c7725531c79` |
| `docs/design/studio/research-method-ui-20261005-v1/input-mobile-v2.prompt.txt` | 3 | `4d03f6d02c37` |
| `docs/design/studio/research-method-ui-20261005-v1/input-review-recovery-v1.prompt.txt` | 5 | `8034b65f7de8` |
| `docs/design/studio/research-method-ui-20261005-v1/input-review-recovery-v2.prompt.txt` | 5 | `4d7de8145875` |
| `docs/design/studio/research-method-ui-20261005-v1/outline-desktop-v1.prompt.txt` | 6 | `3f38dda1d3a3` |
| `docs/design/studio/research-method-ui-20261005-v1/outline-desktop-v2.prompt.txt` | 3 | `12c8398ae8be` |
| `docs/design/studio/research-method-ui-20261005-v1/package-desktop-mobile-v1.prompt.txt` | 6 | `6fc45d832c4e` |
| `docs/design/studio/research-method-ui-20261005-v1/refresh-import-controls-v1.prompt.txt` | 5 | `a297d88d2fb5` |
| `docs/design/studio/research-method-ui-20261005-v1/shot-controls-v1.prompt.txt` | 9 | `26b6f3ffcc54` |
| `docs/design/studio/research-method-ui-20261005-v1/shot-controls-v2.prompt.txt` | 2 | `5be6a7389a2d` |
| `docs/design/studio/research-method-ui-20261005-v1/source-dialogs-v1.prompt.txt` | 5 | `76020aa965dd` |
| `docs/design/studio/runtime-visual-review.md` | 48 | `c45152882121` |
| `docs/design/studio/script-coverage-review.md` | 43 | `16dda2fc2813` |
| `docs/design/studio/script-file-import-review.md` | 42 | `4e60626f259d` |
| `docs/design/studio/seedream-protected-edit-20261005-v1/contract-v1.md` | 44 | `0efddb76ff57` |
| `docs/design/studio/seedream-protected-edit-20261005-v1/implementation-v2.md` | 32 | `584d6980e649` |
| `docs/design/studio/seedream-protected-edit-20261005-v1/implementation-v3.md` | 14 | `2255b37daf14` |
| `docs/design/studio/seedream-story-multireference-20261006-v1/contract-proposal-v1.md` | 63 | `283278a262ee` |
| `docs/design/studio/seedream-story-multireference-20261006-v1/reference-desktop-prompt-v1.txt` | 2 | `17f5f102e655` |
| `docs/design/studio/seedream-story-multireference-20261006-v1/reference-mobile-prompt-v1.txt` | 2 | `e65c70dd7492` |
| `docs/design/studio/series-adaptation-method-20261005-v1/contract-v1.md` | 128 | `da47487ecb71` |
| `docs/design/studio/setting-image-source-fidelity-20261005-v1/proposal-v103.md` | 38 | `17fd5774d19e` |
| `docs/design/studio/skill-install-contract.md` | 87 | `cc157b3e6f10` |
| `docs/design/studio/skill-install-review.md` | 43 | `4b87cdc52ee4` |
| `docs/design/studio/skill-invocation-core-20261004-v1/contract-v1.md` | 164 | `26ab49614c53` |
| `docs/design/studio/skill-invocation-core-20261004-v1/implementation-notes-v1.md` | 14 | `49fe17b50487` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/controls-and-states-v1.md` | 72 | `40a01c05b3fc` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/controls-states-v1.prompt.txt` | 9 | `97213996bf41` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/controls-states-v2.prompt.txt` | 2 | `a616f7d1752a` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/controls-states-v3.prompt.txt` | 2 | `6f3a04f6da35` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/desktop-inputs-v1.prompt.txt` | 3 | `7ab9892f9117` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/desktop-inputs-v2.prompt.txt` | 2 | `d7b8c8bef914` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/desktop-inputs-v3.prompt.txt` | 2 | `23b8511e553f` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/desktop-inputs-v4.prompt.txt` | 2 | `283154e1be52` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/desktop-studio-v1.prompt.txt` | 3 | `929beb9b6b8e` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/desktop-studio-v2.prompt.txt` | 2 | `e5a8d8a9cff5` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/desktop-studio-v3.prompt.txt` | 2 | `a368dec8fbab` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/mobile-studio-v1.prompt.txt` | 3 | `660833a8a9d5` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/mobile-studio-v2.prompt.txt` | 2 | `cc269d2dc2dc` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/preview-results-v1.prompt.txt` | 5 | `d7ba629e7624` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/preview-results-v2.prompt.txt` | 2 | `48fcd8595863` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/recovery-states-v1.prompt.txt` | 6 | `c62e06aa7bca` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/recovery-states-v2.prompt.txt` | 2 | `e98b41622b50` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/recovery-states-v3.prompt.txt` | 2 | `fb3f2e68941f` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/recovery-states-v4.prompt.txt` | 2 | `4e72bdb284dc` |
| `docs/design/studio/skill-invocation-ui-20261005-v1/scope-v1.md` | 26 | `8d7faf435a87` |
| `docs/design/studio/story-candidate-import-20261006-v1/contract-implementation-v2.md` | 35 | `4e7b8710d028` |
| `docs/design/studio/story-candidate-import-20261006-v1/contract-v1.md` | 29 | `12d672edfed5` |
| `docs/design/studio/story-candidate-import-20261006-v1/prompt-mobile-v1.txt` | 2 | `d3a27fd463a8` |
| `docs/design/studio/story-candidate-import-20261006-v1/prompt-v1.txt` | 9 | `846aaecf9645` |
| `docs/design/studio/story-image-v3-20261005-v1/contract-v1.md` | 33 | `e2902cc9d956` |
| `docs/design/studio/story-method-history-next-20261005-v1/contract-v1.md` | 64 | `a0048194f0a8` |
| `docs/design/studio/story-method-package-20261005-v1/contract-draft-v1.md` | 192 | `21619eaafae9` |
| `docs/design/studio/story-method-package-20261005-v1/slice1-source-plan-v1.md` | 51 | `b37a581bfa79` |
| `docs/design/studio/story-method-package-20261005-v1/slice2-execution-plan-v1.md` | 156 | `b978d38b0676` |
| `docs/design/studio/story-method-package-20261005-v1/slice2-lock-order-addendum-v1.md` | 49 | `b099875239bc` |
| `docs/design/studio/story-method-ui-20261005-v1/design-notes-v1.md` | 26 | `c85e0cd1601b` |
| `docs/design/studio/story-quality-redo-20261005-v1/prompt-v1.txt` | 2 | `222909403ff8` |
| `docs/design/studio/story-start-20261004/prompts/desktop-v1.txt` | 11 | `b3485df7d737` |
| `docs/design/studio/story-start-20261004/prompts/mobile-v1.txt` | 9 | `cfff8d277d5f` |
| `docs/design/studio/story-start-20261004/prompts/mobile-v2.txt` | 5 | `002d8952bbdc` |
| `docs/design/studio/story-start-20261004/prompts/recovery-v1.txt` | 6 | `133dc10c76a0` |
| `docs/design/studio/story-start-20261004/prompts/states-v1.txt` | 8 | `be35d5fe2666` |
| `docs/design/studio/story-subjects-20261005-v1/desktop-v1.prompt.txt` | 8 | `8bd515ee78a6` |
| `docs/design/studio/story-subjects-20261005-v1/mobile-review-v1.prompt.txt` | 6 | `8ae6c4247de3` |
| `docs/design/studio/story-subjects-20261005-v1/mobile-v2.prompt.txt` | 13 | `f86aab5577a7` |
| `docs/design/studio/take-compare-visual-review.md` | 38 | `4bdc7cfcfdc3` |
| `docs/design/studio/text-revision-20260928/history-prompt-v1.txt` | 2 | `5e18767ea24a` |
| `docs/design/studio/text-revision-20260928/history-root-review-v1.md` | 17 | `8ed4bc61098a` |
| `docs/design/studio/text-revision-20260928/prompt-v1.txt` | 4 | `fc0189f64ca5` |
| `docs/design/studio/text-revision-20260928/root-review-v1.md` | 23 | `5a26f0f476fa` |
| `docs/design/studio/text-revision-20260928/states-prompt-v2.txt` | 7 | `773feec9b65e` |
| `docs/design/studio/text-revision-20260928/states-root-review-v2.md` | 18 | `40174b65982c` |
| `docs/design/studio/timeline-waveform-root-review-20260923.md` | 20 | `ed99e1863967` |
| `docs/design/studio/transcript-review.md` | 26 | `a6a797484e5b` |
| `docs/design/studio/ui-inventory.md` | 390 | `ec8a9fc5ee02` |
| `docs/design/studio/upload-tasks-review.md` | 75 | `7104470874e6` |
| `docs/design/studio/visual-review.md` | 92 | `aae8daed5705` |
| `docs/design/studio/voice-imported-originals-review.md` | 43 | `503fe9bea500` |
| `docs/design/studio/voice-local-drafts-review.md` | 20 | `d124321b3a3b` |
| `docs/design/studio/voice-studio-review.md` | 42 | `c43e3ea32ae7` |

</details>

<details>
<summary>固定任务与跨机交接，按任务最新回执阅读（73份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | 324 | `225e55523229` |
| `docs/handoffs/2026-10-26-sync-and-remaining-work.md` | 123 | `c15aaeb61367` |
| `docs/handoffs/R-1016-07-assets-only-receipts.md` | 74 | `6d37002dee16` |
| `docs/handoffs/R-1016-07-console-observations.md` | 66 | `334ee06aa153` |
| `docs/handoffs/R-1018-01-model-management.md` | 66 | `107f486ecb44` |
| `docs/handoffs/R-1018-08-image-batch-admission.md` | 78 | `b4fa66e82a28` |
| `docs/handoffs/R-1018-08-image-batch-ui.md` | 132 | `a0db0dfe677e` |
| `docs/handoffs/R-1018-12-python-development.md` | 59 | `713cbbc61045` |
| `docs/handoffs/R-1018-12-sandbox-agent-research.md` | 72 | `b0453846c614` |
| `docs/handoffs/R-1018-12-workspace-browser-collaboration.md` | 232 | `172dc3cb1f36` |
| `docs/handoffs/R-1019-06-community.md` | 93 | `74ff4d90b021` |
| `docs/handoffs/R-1020-08-novel-docx-import.md` | 65 | `720ccfbb1315` |
| `docs/handoffs/R-1020-08-novel-epub-import.md` | 66 | `2653e029d111` |
| `docs/handoffs/R-1020-08-novel-pdf-probe.md` | 57 | `719a83ff9c7b` |
| `docs/handoffs/R-1020-33-skill-detail.md` | 70 | `a52747fec4a1` |
| `docs/handoffs/R-1020-35-personal-agent-main.md` | 83 | `c5ddb47573a5` |
| `docs/handoffs/R-1020-39-brand-icon.md` | 87 | `3f76a3fcba89` |
| `docs/handoffs/R-1021-02-cinematic-language.md` | 10 | `7fd9e5a51a62` |
| `docs/handoffs/R-1021-04-12-compatible-release.md` | 110 | `a7162cfb2e90` |
| `docs/handoffs/R-1021-04-12-main-upgrade.md` | 143 | `e459eebef03e` |
| `docs/handoffs/R-1021-04-message-main.md` | 80 | `53c544be8bf7` |
| `docs/handoffs/R-1021-06-main-activation-attempt.md` | 96 | `8245156f1244` |
| `docs/handoffs/R-1021-06-main-activation.md` | 99 | `fc45c740d50f` |
| `docs/handoffs/R-1021-06-product-team-execution.md` | 120 | `78fcccffdd10` |
| `docs/handoffs/R-1021-09-conversation-context.md` | 56 | `0370d24a117d` |
| `docs/handoffs/R-1021-09-development-collaboration.md` | 88 | `b07cc301e0e3` |
| `docs/handoffs/R-1021-09-feature-completion-audit.md` | 213 | `cf977ea9e92f` |
| `docs/handoffs/R-1021-11-general-creation.md` | 70 | `8dff2eb443b2` |
| `docs/handoffs/R-1021-12-canvas-icons.md` | 77 | `00db67bc25bf` |
| `docs/handoffs/R-1021-12-emotion-comparison.md` | 50 | `6a7290a05444` |
| `docs/handoffs/R-1021-12-emotion-creation.md` | 91 | `788c01aaa8a4` |
| `docs/handoffs/R-1021-12-emotion-main.md` | 132 | `d2247216d6da` |
| `docs/handoffs/R-1021-12-emotion-wave1.md` | 111 | `5d9b88853026` |
| `docs/handoffs/R-1021-13-general-creation.md` | 184 | `5605385d41d3` |
| `docs/handoffs/R-1021-14-archive-reopen.md` | 59 | `a19e2cfca9c5` |
| `docs/handoffs/R-1021-14-creation-process-implementation.md` | 129 | `ece7e4112b37` |
| `docs/handoffs/R-1021-14-creation-process.md` | 77 | `ff8f44b564c1` |
| `docs/handoffs/R-1021-15-timeline-audio-preview.md` | 86 | `e1a2ac1b9307` |
| `docs/handoffs/R-1021-16-cache-core.md` | 134 | `22d70722552d` |
| `docs/handoffs/R-1021-16-conversation-cache.md` | 71 | `40a49d8b8b1c` |
| `docs/handoffs/R-1021-16-node-conversation-archive.md` | 74 | `e5948f277eb3` |
| `docs/handoffs/R-1021-16-node-transcript-export.md` | 68 | `cfb639b162b1` |
| `docs/handoffs/R-1021-17-membership-cards.md` | 517 | `d935d004d5c8` |
| `docs/handoffs/R-1021-18-account-storage.md` | 156 | `ef1ba934933e` |
| `docs/handoffs/R-1021-18-assets-page.md` | 112 | `cb2c8d48250a` |
| `docs/handoffs/R-1021-22-creative-tools.md` | 120 | `a8a4e6505525` |
| `docs/handoffs/R-1023-01-creative-team-design.md` | 261 | `bf936851e386` |
| `docs/handoffs/R-1023-01-github-publish.md` | 52 | `a1758baa28a0` |
| `docs/handoffs/R-1023-02-github-default.md` | 29 | `2477857fc799` |
| `docs/handoffs/R-1023-03-local-consolidation.md` | 51 | `14b8c342ddd1` |
| `docs/handoffs/R-1023-04-conversation-assets-integration.md` | 449 | `f7c89a6051db` |
| `docs/handoffs/R-1023-04-system-design.md` | 107 | `fe0b7e583f89` |
| `docs/handoffs/R-1023-05-go-validation.md` | 117 | `6db36275b12e` |
| `docs/handoffs/R-1023-06-node-relations.md` | 79 | `de4792d2dc37` |
| `docs/handoffs/R-1023-07-creative-team-center.md` | 225 | `3ece098554c6` |
| `docs/handoffs/R-1023-08-tools-dify-redesign.md` | 309 | `d0b4b70dfcd1` |
| `docs/handoffs/R-1023-09-developer-center.md` | 186 | `3455d967ebc4` |
| `docs/handoffs/R-1023-10-creation-skills.md` | 243 | `66bd7160b796` |
| `docs/handoffs/R-1023-11-help-apifox.md` | 353 | `cd94f0f4497d` |
| `docs/handoffs/R-1024-01-resource-tags.md` | 209 | `e8f5384dc848` |
| `docs/handoffs/R-1024-02-dify-local-utilities.md` | 93 | `bc4761b4caeb` |
| `docs/handoffs/R-1024-03-brief-tx-loader.md` | 47 | `eabc1de86db4` |
| `docs/handoffs/R-1024-03-canvas-header-reachability.md` | 31 | `4edc59bffb7c` |
| `docs/handoffs/R-1024-03-canvas-structure-performance.md` | 169 | `aaf7ba7e0214` |
| `docs/handoffs/R-1024-03-pin-reference-tx.md` | 42 | `750f80ea5b89` |
| `docs/handoffs/R-1024-03-runtime-dependency-status.md` | 10 | `d90d912a2e67` |
| `docs/handoffs/R-1024-03-unfinished-completion.md` | 266 | `4a2d2cf55cd4` |
| `docs/handoffs/R-1025-01-creation-resources.md` | 239 | `66dbec0bf534` |
| `docs/handoffs/R-1025-02-durable-creation-drafts.md` | 85 | `335116a20bdb` |
| `docs/handoffs/R-1025-03-project-collaboration.md` | 190 | `f38367709b38` |
| `docs/handoffs/R03-runtime-dependency-contracts.md` | 37 | `de5cb665c7b8` |
| `docs/handoffs/TEMPLATE.md` | 65 | `76232cdadc9c` |
| `docs/handoffs/home-development-prompt.md` | 149 | `8f357d4c24ba` |

</details>

<details>
<summary>普通帮助正文与维护（16份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/help/README.md` | 95 | `8c88b0446c14` |
| `docs/help/articles/account-and-billing.md` | 98 | `bf0518f8ed6f` |
| `docs/help/articles/assets-and-references.md` | 93 | `c4349b9963f3` |
| `docs/help/articles/canvas.md` | 114 | `1af24abbdc98` |
| `docs/help/articles/director-3d.md` | 88 | `634640c02603` |
| `docs/help/articles/editing-and-delivery.md` | 156 | `1ebfd3273088` |
| `docs/help/articles/getting-started.md` | 107 | `12ec6cbf3ba7` |
| `docs/help/articles/history-and-sharing.md` | 70 | `5e783208cd2b` |
| `docs/help/articles/knowledge-and-inspiration.md` | 111 | `97b0ac06f317` |
| `docs/help/articles/messages-and-notifications.md` | 67 | `f0947ed4e734` |
| `docs/help/articles/preferences-and-shortcuts.md` | 96 | `ced22db9c595` |
| `docs/help/articles/projects-and-reopen.md` | 95 | `5c86334d93ea` |
| `docs/help/articles/recovery.md` | 73 | `34af186f9080` |
| `docs/help/articles/scripts-and-skills.md` | 100 | `f5239dbf0c51` |
| `docs/help/articles/tools-and-plugins.md` | 123 | `3e9113894e1e` |
| `docs/help/coverage.md` | 120 | `7ca927808088` |

</details>

<details>
<summary>领域、运维与发布历史，非自动重启指令（82份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/studio/acceptance-progress-20261005.md` | 419 | `3a794344fac7` |
| `docs/studio/api-backend.md` | 53 | `cee792ef7684` |
| `docs/studio/api-collaboration.md` | 110 | `212438068962` |
| `docs/studio/api-resumable-uploads.md` | 33 | `366fae70aa94` |
| `docs/studio/api-storage-import.md` | 42 | `a67ec4525d3b` |
| `docs/studio/api-structured-scripts.md` | 54 | `f7e420c8b3dc` |
| `docs/studio/archived-entry-audit-20260921.md` | 45 | `42e51383e3cb` |
| `docs/studio/asset-collection-management-proposal.md` | 115 | `3cf03cf6fcf9` |
| `docs/studio/asset-collections-management-implementation.md` | 42 | `806fdd27b88d` |
| `docs/studio/asset-collections-root-review-20260921.md` | 34 | `cecdc14a249e` |
| `docs/studio/asset-collections-transaction-contract-proposal.md` | 48 | `8ec9971ed705` |
| `docs/studio/asset-cross-project-usage-gap.md` | 161 | `edd82774e45b` |
| `docs/studio/asset-delivery-use-ui-review-20260922.md` | 40 | `582ce1229ab6` |
| `docs/studio/asset-organization-implementation-plan.md` | 125 | `bab7df3ddca5` |
| `docs/studio/asset-organization-implementation.md` | 39 | `be6003ed4649` |
| `docs/studio/asset-portal-production-verification.md` | 51 | `84847a200285` |
| `docs/studio/asset-search-gap-and-contract.md` | 124 | `ba086574a013` |
| `docs/studio/asset-search-implementation.md` | 44 | `1e8b113d7d34` |
| `docs/studio/asset-search-root-review-20260921.md` | 55 | `0114ca679b26` |
| `docs/studio/asset-usage-impact-contract.md` | 70 | `927fff6b7a9f` |
| `docs/studio/asset-usage-impact-root-review-20260921.md` | 75 | `5edc2de3a4e7` |
| `docs/studio/asset-usage-location-navigation-proposal.md` | 51 | `1b158227785c` |
| `docs/studio/asset-usage-readonly-navigation-audit.md` | 114 | `619c510b624b` |
| `docs/studio/asset-use-restrictions-contract.md` | 87 | `3ca1f0ff76f7` |
| `docs/studio/asset-use-restrictions-delivery-audit.md` | 241 | `42c235c85c97` |
| `docs/studio/asset-use-restrictions-delivery-implementation.md` | 69 | `f47ccbffdbe7` |
| `docs/studio/asset-use-restrictions-gap.md` | 161 | `a1e465c1ab39` |
| `docs/studio/backup-restore.md` | 127 | `25c2191604f1` |
| `docs/studio/brand-kit-contract.md` | 70 | `be32f5acd962` |
| `docs/studio/brief-script-creative-public-fixture-guide-20260922.md` | 117 | `4a32fe9b499c` |
| `docs/studio/browser-acceptance.md` | 90 | `adcdcdf8f18f` |
| `docs/studio/builtin-draft-revision-root-review-20260921.md` | 36 | `db353d4e1fa0` |
| `docs/studio/canvas-all-relations-ab-plan.md` | 64 | `810ccb6aa433` |
| `docs/studio/canvas-initial-mount-analysis.md` | 51 | `ba8726c8c3d6` |
| `docs/studio/canvas-inspector-sizing.md` | 28 | `db54e5058baf` |
| `docs/studio/canvas-next-performance-scope.md` | 40 | `8ecd45b53b56` |
| `docs/studio/canvas-performance.md` | 40 | `490fa93c1ba1` |
| `docs/studio/canvas-relations-profile-plan.md` | 41 | `fdd3fef31b5d` |
| `docs/studio/canvas-shared-svg-proposal.md` | 52 | `160912f9c220` |
| `docs/studio/canvas-sustained-measurement.md` | 46 | `a0470788a8cc` |
| `docs/studio/canvas-sustained-media.md` | 82 | `f34b4c4729d1` |
| `docs/studio/caption-creative-design-review-20260922.md` | 14 | `278f82002eb5` |
| `docs/studio/delivery-revisions.md` | 56 | `5b70c36e6b78` |
| `docs/studio/deployment-acceptance.md` | 85 | `fd7233323998` |
| `docs/studio/doctor.md` | 26 | `800b45835f1b` |
| `docs/studio/editor-core-contract.md` | 72 | `a508cb891979` |
| `docs/studio/entity-details-implementation.md` | 46 | `a1605f421442` |
| `docs/studio/external-agent.md` | 194 | `de5b0f444207` |
| `docs/studio/harness-gap-audit-20260921.md` | 26 | `781c6427370f` |
| `docs/studio/harness-implementation.md` | 168 | `bf6e367c41f4` |
| `docs/studio/image-edit-implementation.md` | 69 | `f7c3dbae1178` |
| `docs/studio/implementation-decisions.md` | 30 | `64b17500a5d4` |
| `docs/studio/import-batches-implementation.md` | 66 | `35d314b794b5` |
| `docs/studio/media-runtime.md` | 32 | `7af3dcc15135` |
| `docs/studio/method-install-root-review-20260921.md` | 44 | `bc72eeaaac66` |
| `docs/studio/paper-edit.md` | 41 | `d734cacd808b` |
| `docs/studio/production-plan-implementation.md` | 21 | `20dc2562dfa7` |
| `docs/studio/professional-creative-design-root-review-20260922.md` | 75 | `b9800b9458c0` |
| `docs/studio/program-preview-client-implementation-20260923.md` | 48 | `a697f8688083` |
| `docs/studio/project-list-pagination-contract.md` | 62 | `67d9fec7adf6` |
| `docs/studio/project-list-pagination-proposal.md` | 79 | `78f3616464f0` |
| `docs/studio/prompt-authoring-implementation.md` | 22 | `f3eab065f3ed` |
| `docs/studio/prompt-experiment-implementation.md` | 39 | `036ab13fe824` |
| `docs/studio/pronunciation-dictionary-implementation.md` | 48 | `846b9fd97f7e` |
| `docs/studio/pronunciation-dictionary-research.md` | 81 | `33b92f9cef18` |
| `docs/studio/proposals/script-coverage-domain.md` | 106 | `0cad74514eef` |
| `docs/studio/proposals/skill-install-boundary.md` | 55 | `52b96c5e30b6` |
| `docs/studio/provider-integrations.md` | 41 | `15ff93a9fb9e` |
| `docs/studio/reference-input-adapter-research.md` | 89 | `d3792ed2a0e5` |
| `docs/studio/release-source.md` | 42 | `59948db2fd5d` |
| `docs/studio/requirements-matrix.md` | 803 | `b2001f3f0fea` |
| `docs/studio/sentence-voice-implementation.md` | 48 | `18417ac9e08a` |
| `docs/studio/skill-install-implementation.md` | 30 | `f22db6626d9b` |
| `docs/studio/timeline-audio-parity-gap-and-contract.md` | 111 | `557bfbd935a9` |
| `docs/studio/timeline-av-clock-feasibility-20260923.md` | 58 | `a9edfaf672b2` |
| `docs/studio/timeline-creative-design-review-20260922.md` | 23 | `f5ebaa19a561` |
| `docs/studio/timeline-edit-contract.md` | 29 | `9b77daa64a8b` |
| `docs/studio/timeline-program-audio-client-plan.md` | 303 | `2b3938fcb52d` |
| `docs/studio/timeline-render-plan-backend-implementation.md` | 48 | `2a8f5c61ddce` |
| `docs/studio/timeline-render-plan-server-contract-proposal.md` | 343 | `8afd2542f035` |
| `docs/studio/work-location-implementation.md` | 42 | `b80edbe0695f` |
| `docs/studio/work-location-production-plan.md` | 26 | `2fd05f3e208e` |

</details>

<details>
<summary>早期执行计划与长期需求，不覆盖较新决定（12份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/superpowers/plans/2026-10-13-r1-m0-web-on-go.md` | 210 | `a67fe8e6734b` |
| `docs/superpowers/plans/2026-10-14-r1-m1-single-card-generation.md` | 647 | `243ca7f19012` |
| `docs/superpowers/plans/2026-10-15-r1-m2-poster.md` | 239 | `701189aa9146` |
| `docs/superpowers/plans/2026-10-15-r1-m3-film.md` | 270 | `8a385cb9efdb` |
| `docs/superpowers/plans/2026-10-16-r1-m4-library.md` | 22 | `704ec0dddb0b` |
| `docs/superpowers/plans/2026-10-16-system-evolution-foundation.md` | 37 | `ad96801706f3` |
| `docs/superpowers/plans/2026-10-16-system-evolution-run-evidence.md` | 25 | `84425b6c2941` |
| `docs/superpowers/specs/2026-10-13-orafo-v1-design.md` | 378 | `66e2b6d460af` |
| `docs/superpowers/specs/2026-10-15-future-creative-platform-vision.md` | 94 | `745cfafee8bd` |
| `docs/superpowers/specs/2026-10-15-libtv-inspired-design-spec.md` | 1625 | `8badfdd52635` |
| `docs/superpowers/specs/2026-10-15-long-form-content-strategy.md` | 751 | `9d6a5ff9512c` |
| `docs/superpowers/specs/2026-10-15-orafo-strategic-vision.md` | 652 | `3fc8e4d64894` |

</details>

<details>
<summary>测试环境与特定版本验收（11份）</summary>

| 受检路径 | 行数 | raw SHA-256前12位 |
| --- | ---: | --- |
| `docs/testing/2026-10-18-cli-media-regression.md` | 92 | `8bcf8b9aab7d` |
| `docs/testing/2026-10-18-film-continuity-and-ten-minute-acceptance.md` | 125 | `5992535eb502` |
| `docs/testing/2026-10-18-personal-agent-reacceptance.md` | 130 | `f4efefcce1e2` |
| `docs/testing/2026-10-18-sandbox-agent-acceptance.md` | 130 | `a03cbe4e78b9` |
| `docs/testing/2026-10-18-ten-minute-technical-chain.md` | 128 | `85088a5142cf` |
| `docs/testing/2026-10-20-continuity-reverification.md` | 321 | `67518f0c4f54` |
| `docs/testing/2026-10-20-personal-agent-acceptance.md` | 83 | `81078aef076c` |
| `docs/testing/2026-10-20-security-and-gaps-audit.md` | 152 | `74d64f9d9aab` |
| `docs/testing/2026-10-21-execution-workbench-acceptance.md` | 79 | `46a68651352e` |
| `docs/testing/personal-agent-e2e.md` | 104 | `1669459aaa01` |
| `docs/testing/renderer-test-env.md` | 110 | `a71eda6ffc47` |

</details>

## 本轮最终组合验收（Git发布另记）

最终产品前端包为本树`.local/doc-review-final/dist`：完整4274Web/3原skip+Studio、整仓tsc/标准Vite2751模块通过；同包情绪25、WebMCP5、智能剪辑3共33普通App通过。剪辑用例准备阶段严格等待本人/原节点草稿唯一PUT的revision1→2回执及“草稿已保存到服务器”，随后打开/关闭时间线无工程/生成/assemble/采用写；不能把早期短窗口零写观察泛化。

媒体21实际技术项/0skip通过，API主程序仅编译通过；CLI803操作/735路径/2129schema校验与169测试通过、4原skip保留。默认PATH缺Go、CLI缺其workspace依赖及一次嵌套npm传参错误的失败均保留，分别只用既有Go临时PATH、本树只读dependency junction与正确workspace命令修复，未改全局配置/安装依赖。features119/109/823/358与帮助14篇检查通过。

已完成的现行文档修订还包括Claude自动加载规则统一GitHub、CLI扣费/Meter与受限RenderPlan说明、D-EMO-005人工切片状态、帮助正文/function-map/coverage，以及4处文档引用；恢复31历史操作/31旧bug与两需求两模块。全项目审计为1223互异路径（1222字节扫描，anatomy只定向），两Cursor规则另深读。清单SHA表示各批读取时点，非当前发布恢复清单，不据此覆盖新文档。

1123初轮和后续扩展计数、旧失败及原历史快照均保留。正确旧库/新付费/供应商未知核账、实体第二电脑、共享部署、支付渠道、完整备份和专业生产后续代码以及用户作品/视觉评阅仍按[本轮执行收口](R-1024-03-doc-review-completion.md)与32组关口处理，不冒称全部完成。

## 后来取到的远端文档

发布前又取ffbabe9a，保留其R-1026-01安装/索引新交接、R09及时维护、接手与对话更新，并定向读当前边界；最初1223路径清单仍是其读取时点，不冒称覆盖了后来提交的哈希。合后119/110/823/358，实际双边保留与Git回执见[执行收口](R-1024-03-doc-review-completion.md)。
