# Manus 一手证据复核：沙箱、上下文、协作与可恢复执行

2026-10-21 · R-1018-12 同目标细化研究 · 只定规则。

本轮重新浏览官网、官方帮助中心和官方 API 文档，不以 10 月 18 日研究稿作为事实来源。抓取日为 **2026-10-21**；文中的发布日期仅在页面正文或官网博客索引能找到时填写。官网未给绝对更新时间的文档，统一写“页面未标日期”，不将搜索引擎的 Published/Crawled 字段当发布日。本轮没有登录试用、调用收费 API、运行 Manus 任务或进行独立性能测试。

证据标记：**P** 为官方产品说明或宣称；**E** 为官方公开的工程机制自述；**C** 为当前公开接口合同；**U** 为这次材料尚不能回答的问题；**H** 为本文独立提出的设计或试验假设。E/C 也不等于源码审计或实测通过。各小节的来源摘要保持简短，不摘录长段原文；接口字段仅用于准确识别合同。

## 1. 先核旧稿中的名称、日期和版本

| 待核说法 | 本轮可核结论 | 证据级别与边界 |
| --- | --- | --- |
| Manus 2.0 于 2026-09-28 发布 | 官网博客索引明确写 September 28, 2026；文章标题为 Introducing Manus 2.0，页头写 Monday, September 28。该年该日为周一 | P；是官网当前展示的发布日期，未做历史网页存档验证。[博客索引](https://manus.im/blog)、[2.0 正文](https://manus.im/blog/introducing-manus-2-0) |
| Cascade、Studio、Cue 是旧稿编造的名字 | 三者都出现在 2.0 官网正文；Cloud Computer、Remote Control、Automations、Video Editor、Game Dev 也有正文支持 | P；名称真实不代表内部实现已公开。不得把这些产品名字直接当微服务或进程名称。[2.0 正文](https://manus.im/blog/introducing-manus-2-0) |
| Cloud Computer 在 2.0 才首次出现 | 官网索引另有 2026-04-30 的 Cloud Computer 专文 | P；2.0 中的产品组合与首次公开日期应分开。[Cloud Computer](https://manus.im/blog/manus-cloud-computer)、[博客索引](https://manus.im/blog) |
| 2025 上下文工程文章就是 2.0 源码说明 | 文章正文署 2025/7/18、作者 Yichao “Peak” Ji；2.0 公告另称新一代 harness | E/P；前者用于历史机制，不能跨版本证明现行代码路径。[上下文工程](https://manus.im/blog/Context-Engineering-for-AI-Agents-Lessons-from-Building-Manus) |
| Wide Research 只有一篇不明日期介绍 | 索引分别列 2025-07-31 首发与 2025-10-29 Beyond the Context Window；后文提供更多机制 | E/P；不是 2026 新版本发布日期。[博客索引](https://manus.im/blog)、[架构说明](https://manus.im/blog/manus-wide-research-solve-context-problem) |
| 现在只需研究 API v1 | 当前官方入口指向 v2，明确 v1 deprecated；未列停止服务的确定日期 | C；这是本轮观察到的当前文档，不能倒推 10 月 18 日接口快照。[API 入口](https://open.manus.ai/docs/v2/introduction) |

日期冲突的处置：搜索结果曾把 2.0 文章标成“1.1 years ago”，与官网绝对日期冲突，本文采用官网正文及索引。帮助中心的多语言版本分别出现“本周”“一周前”等相对更新时间，不能据此计算首次发布日期。英文帮助页本轮一次成功读取、后续重开失败；名称核验以稳定可读的官网正文为主，帮助页仅作交叉印证。[帮助中心目录](https://help.manus.im/en/collections/19763651-manus-2-0)、[中文帮助页](https://help.manus.im/zh-CN/articles/17190150-manus-2-0-%E6%9C%89%E5%93%AA%E4%BA%9B%E6%96%B0%E5%8F%98%E5%8C%96)

## 2. 2.0 公开到了哪一层

| 对象 | 官方公开支持 | 不能从中推出 |
| --- | --- | --- |
| Cascade | 按项目需要引入专业能力，保持同一项目关联；官方单一测试配置称 tokens 少 23.2%、时间少 28.2%、成本少 32% | 全任务平均提升；固定基准、样本量、错误率、置信区间；底层调度/模型/压缩算法 |
| Studio | 桌面工作区；Video Editor 提供可编辑时间线，可手动修改后再交回 Agent | 已通过长片、复杂对白、商业交付或独立创作品质评测 |
| Remote Control | 在已连接并获授权的电脑会话中，通过可见工作区操作已批准的文件、浏览器和应用 | 无人值守时无限权限；本机离线仍能操作 |
| Cue | 另一个独立应用，与 Manus 共用基础设施；身份与团队协作属于其产品说明 | 就是 Wide Research；所有账号已全面开放；钱包的逐笔审批、追回或损失上限实现 |

本表为 P，来源均为 [2.0 公告](https://manus.im/blog/introducing-manus-2-0)。公告未公开完整复现实验条件，也不是完整架构白皮书。Cue 公告当时写 early access、邀请制及 iOS 待审核，不能把公告时点的可用范围当作本轮登录实测。

**H：**后续架构设计应把“专业能力按需进入项目”拆成能力发现、材料读取、动作准入三个独立问题。减少模型看到的说明，不应连带省略服务端权限检查。创作能力必须以可编辑工程、真实导出文件及人对作品的评阅验证，不能以“支持视频”四个字结束研究。

## 3. 上下文：能复用的公开机制及跨版本限制

下表全部来自 **2025-07-18 的 E 自述**，不代表已验证 2.0 保持同样实现。[原文](https://manus.im/blog/Context-Engineering-for-AI-Agents-Lessons-from-Building-Manus)

| 机制 | 精简证据摘要 |
| --- | --- |
| 缓存友好装配 | 稳定前缀、确定性序列化、历史动作与观察追加；按推理方能力设缓存断点 |
| 动作空间 | 状态机控制可用动作；文章介绍解码约束及工具名前缀，避免直接删工具定义 |
| 文件外置 | 大材料放文件，模型按需读写；压缩保留可回取 URL 或文件路径 |
| 目标保持 | 更新待办，将目标重新放到近期上下文 |
| 失败学习 | 保留失败观察；避免过度同质的示例形成机械模仿 |

**H：**这几条解决的不是同一件事。缓存是推理成本优化，外置是材料读取策略，压缩是工作集缩减，动作约束是模型选择控制。它们都不能独立充当权限系统、任务持久化或执行回执。

**U：**2025 文章倾向保持工具定义稳定，2.0 又强调按需引入能力。公开材料不足以判断这是分层兼容、会话边界变化还是实现替换。不能同时拼接成“Cascade 已确定采用动态加载 + 原解码屏蔽算法”。同样，保留 URL 不能证明未来可读到同一网页字节；文件路径也不能证明底层文件永不改变。

当前另有三个可直接核的补充合同，不能全部叫“长期记忆”：

| 来源 | 当前公开机制 | 不支持的推断 |
| --- | --- | --- |
| [Skills 文档](https://manus.im/docs/features/skills) | 元数据、触发时的指令、按需资源三级披露；可含脚本，建议使用前审阅 | Skill 自带安全隔离或天然可信；加载说明就是执行授权。文档未标日期 |
| [Task References](https://open.manus.ai/docs/v2/task-references) | 引用历史任务后按需检索/读片段；读取时核访问权；引用跨轮累积，保留最近 20 项，不能显式清空 | 全历史预注入、永久无限引用、来源被撤回后已生成摘要自动消除。文档未标日期 |
| [Projects](https://manus.im/docs/features/projects) | 共享指令/知识文件；项目成员默认只见自己创建的任务。表格称指令更新下次消息生效，文件更新只用于新任务 | 项目目录等于共享会话全文，或所有活跃任务文件同步刷新。末尾又笼统称旧任务不受影响，更新语义存在文字张力，需按字段实测，不能自行消解 |

**H：**ORAFO 的后续设计应分别记录会话原档、冻结送模材料、可重建缓存、经审阅个人记忆和项目知识。每种材料有自己的版本与撤回规则。若只保存压缩摘要，就无法证明原判断用了什么材料；若只保存全量原档但没有按需读取，也没有解决长上下文成本。

## 4. Wide Research 与持久个人 Agent 是两种协作

[2025-10-29 架构文](https://manus.im/blog/manus-wide-research-solve-context-problem)的 E/P 摘要：主控分解独立子任务，每个子 Agent 有独立虚拟机、工具、网络和新上下文，结果由主控汇总；子 Agent 不互相通信。它适合可分割的批量工作。文中“第八九项必然编造”“成本指数增长”“质量不退化/线性扩展”等为厂商概括，未给足以建立普遍规律的实验材料，本文不采作定律。

[当前 Wide Research 文档](https://manus.im/docs/features/wide-research)继续描述独立上下文并行处理及案例回放，属于 P；“第 250 项和第 1 项同样深入”等质量结论尚需逐项对照评测。回放不是随机抽样，也不自动证明失败任务比例、成本与尾部延迟。

[当前 Agents API](https://open.manus.ai/docs/v2/agents-overview)则给个人 Agent 的身份、持久主任务以及子任务查询；文档明确包含 Cue Agent。其子任务可以独立读消息和 stop，属于 C。**U：**未据此公开父停子停规则、子任务唯一键、预算递归传播或并发写冲突处理。

**H：**工程设计应区分“批量独立调查”“跨岗位依赖交接”“长期个人助手”。前者可并行后汇总，后两者还需要明确的输入版本、依赖、写入归属和预算。把一个任务复制给十个角色，不等于有可靠协作；汇总者也可能把正确子结果合错。

## 5. 环境、登录与持久性不能混用

| 环境及来源 | 官方支持的范围 | 尚不能证明 |
| --- | --- | --- |
| [任务 Sandbox](https://manus.im/blog/manus-sandbox)，索引日期 2026-01-14 | P：每任务隔离云 VM，可用网络/文件/浏览器及系统工具；允许 root 类操作。可睡眠唤醒；持续休眠后回收，文中 free 7 天/pro 21 天，只恢复部分产物/上传文件，临时代码不保证恢复。配置可能含任务 token | VM 技术选型、跨租户安全实证、默认禁网、无凭据、全盘永久保存；这些天数也不是本轮核价或 SLA |
| 同页的分享/协作 | P：分享只展示会话与输出；协作可通过 Agent 访问修改沙箱，文中称启用协作后关闭 Connectors | 分享与协作同权；关闭 Connector 会清除早先已导出的秘密或副本 |
| [Cloud Computer](https://manus.im/blog/manus-cloud-computer)，索引日期 2026-04-30 | P：专用持续在线环境，跨任务保留同一磁盘、安装与服务；区别于临时沙箱和本机 | 无限资源、零停机、自动备份/快照一致性、无成本上限或损坏后完整恢复 |
| [Cloud Browser](https://manus.im/docs/features/cloud-browser)，日期未标 | P：云浏览器可登录；验证挑战交人接管后再交回；可管理和清除登录会话。文档称独立实例、会话加密、不存密码；云数据中心 IP 仍可能被网站拦截 | 登录 cookie 不敏感、无需授权、网站一定放行；登录可用不等于交易/发布可自动批准 |
| [Browser Operator](https://manus.im/docs/features/browser-operator)，日期未标 | P：本机浏览器使用既有登录，逐会话授权、专用 tab；关闭 tab 可停止该会话；桌面需在线 | 关闭一个 tab 会停止云任务、全部子任务或外部已提交动作；宣称减少验证不等于保证绕过验证 |
| [Desktop/My Computer](https://manus.im/docs/features/desktop)，日期未标 | P：选择授权文件夹；命令有 Allow Once/Always Allow；可调用本机工具/GPU | 每条命令必重新弹窗，或 Always Allow 无范围/期限；文档的文件夹限制未公开操作系统级强制实现 |

**H：**持久电脑需要与临时任务不同的产品合同：持久卷所有者、共享范围、休眠/回收、环境修复、秘密轮换、资源额度和销毁证明都要单列。UI 中“停止后续决策”“停止这个执行”“暂停触发器”“退出登录”“删除电脑”应分别解释。

## 6. 当前 API 的状态、批准与回读合同

以下是 **2026-10-21 当前公开 C**，页面均未标绝对发布日期。是接口研究，未实际发起请求。

| 页面 | 可核字段/语义 | 明确不应推断 |
| --- | --- | --- |
| [task.create](https://open.manus.ai/docs/v2/task.create) | 异步创建，返回 `task_id` 与 `request_id`；后者说明用于请求排错 | 接收成功等于执行完成；request_id 是调用方幂等键 |
| [task.sendMessage](https://open.manus.ai/docs/v2/task.sendMessage) | 在原任务续聊；非空 connectors 替换选择，省略/空数组保留，清空另用 clear_connectors | POST 超时可无条件重发；空数组必撤销原连接器 |
| [task.listMessages](https://open.manus.ai/docs/v2/task.listMessages) | 游标分页；普通模式不含全部工具事件，verbose 可读更多事件；事件 ID 可定位，start_event_id 与 cursor 互斥 | 默认最新一页就是完整记录；工具 status=success 就是用户目标/作品质检通过 |
| [task.detail](https://open.manus.ai/docs/v2/task.detail) | 返回任务元数据及 `has_running_background_jobs` | 只有会话状态就能判所有执行环境静止 |
| [Task Lifecycle](https://open.manus.ai/docs/v2/task-lifecycle) | running/stopped/waiting/error；stopped 可能仍有后台工作，之后可被唤醒。问题用 sendMessage；动作按待确认 event 与 schema 处理，未知类型不自动批准 | stopped 是不可变终态；“继续”必然等于原副作用重试，或必然无副作用 |
| [task.stop](https://open.manus.ai/docs/v2/task.stop) | 停运行中任务，状态变 stopped，后续仍可续聊 | 全进程已退出、子任务全取消、外部交易撤回，或公开了可验证的终止证明 |
| [task.confirmAction](https://open.manus.ai/docs/v2/task.confirmAction) | 按目标事件/schema 提交 input；confirmed 只表示是否提交确认事件，false 仍等待，true 也不代表外部操作成功 | 批准任意自由文本指令；所有拒绝都能统一用 accept:false |
| [Authentication](https://open.manus.ai/docs/v2/authentication) | API key 为账号完整访问；OAuth 按客户端信任类别和 scope 约束；普通 create_task 客户端的任务访问另有限制 | 所有 key 都是最小权限；项目/branch/素材级授权由 key 自动解决 |

生命周期指南还有一个容易漏的边界：未知或缺失确认信息时可交人决定，文档也提供以普通续聊让 Agent 自行取舍的 fallback；这不构成一套可机器证明的否决协议。本文不把该 fallback 当作 ORAFO 默认策略。**H：**涉及费用、发布或不可逆修改时，应保留待确认状态并展示可审阅的具体动作，不能用“自行判断继续”代替用户批准。[生命周期 fallback](https://open.manus.ai/docs/v2/task-lifecycle#resume-without-a-decision)

### 请求身份与恢复：已知与未公开

[v2 OpenAPI](https://open.manus.ai/docs/v2/openapi_v2.json)的 create/sendMessage 请求体与请求头，本轮未找到公开的调用方幂等键或预先指定任务 ID 合同。这是限定在所查 schema 的 **U**，不是断言服务内部没有去重。该文档也解释了版本别名：请求宜用 standard/lite/max 等稳定档；版本段被忽略，响应保留旧 manus-1.6 形式。因此返回 1.6 别名不能单独证明使用旧引擎，也不能把别名当固定可复现模型版本。

**H：**若创建请求丢回执而未拿到 task_id，公开回读能力不自动解决“到底创建了没有”。集成层必须先承认这种未知，不凭 request_id 猜安全重派。明确拿到原身份后可观察原任务；对副作用的再次执行仍要独立的操作凭据或查询证据。

## 7. 回调与真实产物：公开机制比旧研究更具体

| 来源 | 当前公开支持 | 尚未得到的保证 |
| --- | --- | --- |
| [Webhook Overview](https://open.manus.ai/docs/v2/webhooks-overview) | task_created/task_stopped/task_deleted；区分通知 ID 与问题事件 ID；删除漏通知可另查列表；未知事件应兼容 | 完整事件不丢不重、全局顺序、重试次数/退避期限或所有停止原因同义。示例通知不当 exactly-once 合同 |
| [Webhook Security](https://open.manus.ai/docs/v2/webhooks-security) | RSA-SHA256；签名覆盖时间戳、完整 URL 与原始 body 摘要；校验约五分钟时间窗并获取公钥 | 签名等于动作已完成，或在时间窗内自动防止同一合法事件重复处理 |
| [Attachments](https://open.manus.ai/docs/v2/attachments) | 沙箱路径须匹配消息附件后取下载 URL；URL 会过期，应重新回读。file_uid/version_uid 关联原文件版本；转换下载可能返回派生字节 | 路径可直接请求；临时 URL 可永久存身份；两个 UID 本身是内容哈希或可直接换下载地址；转换后 UID 能证明派生文件字节 |
| [Artifacts](https://open.manus.ai/docs/v2/artifacts) | Library 可列生成产物，与临时上传输入文件分开 | 上传输入和输出拥有同样保留/访问规则 |

**H：**回调身份、任务事件身份、逻辑操作身份、文件版本身份、字节摘要应分别建模。通知用于触发核对，最终交付要落到实际可读取文件；对照测试应保存自己取回字节的哈希，不能用一个 CDN URL 或一句“完成”代替产物。

## 8. 自动化与连接器的实际边界

[Automations 文档](https://manus.im/docs/automations)列 Schedule、Triggered task 和 Advanced automation（Beta）；支持事件/条件因连接器而异，有些源即时送达，有些定期检查；有测试运行、历史 Updates、暂停及原任务入口，可按选项沿同任务继续。重复失败可能使 trigger 暂停。这是 P，不是所有触发器低延迟、恰好一次或无限重试承诺；页面未标日期。

[Custom MCP 文档](https://manus.im/docs/integrations/custom-mcp)允许外部服务暴露工具/资源及自己的业务检查，并要求服务端认证授权。这是可扩展面，不证明每个第三方工具已可信、可撤销、可补偿。**H：**连接器已连通、模型看见工具、动作获准、远端实际执行、原回执可回读应五步分开；关闭日程也不自动撤销已提交的工作。

## 9. 官方 GitHub 与来源排除

本轮从官网/API 文档入口及 GitHub 搜索交叉寻找核心源码，**未找到可以由官方域名反向确认、并公开 Cascade/沙箱完整实现的仓库**。这只描述检索范围，不宣称全网不存在官方仓库。官方当前 [API Skill 页面](https://open.manus.ai/docs/v2/manus-api-skill)给的是网站托管安装源及实时 schema/OpenAPI，不能因此称“官方 harness 已开源”；本轮未安装 Skill。

搜索命中的 [0-SOFT/ManusAPIDocs](https://github.com/0-SOFT/ManusAPIDocs)自称文档镜像，本轮不把它升级为官方工程实现；各种 OpenManus、ai-manus 复刻和带 Manus 名字的下载仓库亦不用于反推官方 VM、代理协议或模型。没有下载或执行任何仓库代码。技术论据以上述官方域名一手材料为准。

## 10. 不应写成 Manus 缺点的未知项

“未公开”与“没有实现”必须分开。下列问题是本轮**未知项清单**，后续设计可以自行提出更明确的合同，但不能据此宣传已经强于 Manus。

| 领域 | 尚需证据才能回答的具体问题 |
| --- | --- |
| 沙箱隔离 | hypervisor/内核隔离方案、挂载可写范围、设备暴露、egress/DNS/元数据服务限制、跨租户攻击测试 |
| 资源与秘密 | CPU/内存/PID/磁盘/日志/运行时的硬限制；秘密进入哪个边界、谁能读取、如何轮换和销毁 |
| 提交与故障 | 丢创建响应、提交后失联、worker/daemon 重启时原操作身份如何保存；查不到回执是否可能重执行 |
| 停止与恢复 | 父停止对子影响、已提交 queued 子任务、后台外部服务、终止证明、恢复读状态与重执行的边界 |
| 来源与权限 | 素材撤回后派发前复验、已压缩摘要/派生报告/缓存的失效传播；跨项目引用和权限变化的事务顺序 |
| 产物 | 内容哈希合同、可变文件/派生下载身份、导入检查、恶意文件与符号链接处理、发布的原子性 |
| 并行协作 | 去重键、依赖失效、共享写入冲突、返工归属、子结果审计、总预算而非各子预算相加失控 |
| 观测与费用 | 全事件缺口检测、用户动作与模型建议的区分、费用未知时的结算/重试及已批准额度传播 |
| 创作品质 | 长任务尾部质量、证据覆盖、复杂对白/叙事连续性、视觉与声音的真人盲评；官方演示不是总体分布 |

## 11. 可评测的能力与对照方法（H，尚未执行）

目标不是比较名词数量，而是把同一任务交到可检查的产物。下面是本研究提出的试验，不是 Manus 或 ORAFO 已经取得的成绩。

| 对照问题 | 固定条件与反例 | 建议记录的实际证据 |
| --- | --- | --- |
| 上下文是否取回正确证据 | 同一材料集；长轨迹早期埋入关键约束，后续追问；修改/撤回一项来源 | 实际送模材料及版本、引文定位、正确率、漏约束率、取回耗时、真实 tokens/缓存命中 |
| 能力加载是否降低成本 | 相同工具集合与任务；少工具/多工具两组；含未授权诱导动作 | 选择错误、未授权准入为零、总花费/时间及完成质量；不只量 prompt 长度 |
| 批量是否只有前几项可靠 | 10/50/100 项固定清单，随机顺序，多次重复；包含无答案项 | 每项来源与缺失值、首尾分层正确率、重复/遗漏、总费用、p50/p95 延迟、汇总错误 |
| 取消是否真的停止 | 决策中、排队后、执行中、已提交远端动作四个切点 | 原操作身份、停止请求/证明时间、仍存进程与后续写入；无法观察的项写不可判断 |
| 故障后是否重复动作 | 提交前后分别断响应，重启执行进程；始终保留原身份 | 原票据回读、实际副作用次数、费用与产物发布次数；不靠 UI 显示 dedup 断言 |
| 登录与授权能否收回 | 固定测试账号/沙箱；接管验证、清会话、撤回工具/来源 | 拒绝发生的边界、旧标签页/缓存是否仍可读；仅使用合成数据，不动真实账户 |
| 持久电脑能否跨期继续 | 预先声明保留物与临时物，再经历休眠/回收/恢复 | 真文件字节、工具版本、服务可达性、丢失项及修复过程；不把重建当无损恢复 |
| 创作能否交付并局部返工 | 同题材、时长、预算、素材、允许模型，人工修改后仅返工一处 | 可编辑工程、实际导出、未改部分差异、成本；匿名随机顺序的人评与失败作品均保留 |

对照必须先冻结版本、权限、预算与成功标准，保留完整失败分母；没有等条件试验，不宣布“全面超过 Manus”。本轮可确认的是公开能力和合同的边界，尚未做登录体验、安全攻击试验或创作质量比较。

## 12. 本轮证据目录与复核入口

以下均在 2026-10-21 实际浏览；日期栏是网页内容日期，不是搜索引擎抓取日期。相同页面在正文多次链接只算一个来源；本稿不复制其正文、代码示例或图片。未标日期的页面可能随时变动，后续开发应重核 schema。

| 来源 | 页面日期 | 本文用途 |
| --- | --- | --- |
| [官方博客索引](https://manus.im/blog) | 各条列绝对年月日 | 版本/文章日期交叉核对 |
| [Introducing Manus 2.0](https://manus.im/blog/introducing-manus-2-0) | 页头 09-28，年取索引 2026 | 产品名称、Cascade、单配置性能、Studio/Cue |
| [2.0 帮助目录](https://help.manus.im/en/collections/19763651-manus-2-0) / [中文条目](https://help.manus.im/zh-CN/articles/17190150-manus-2-0-%E6%9C%89%E5%93%AA%E4%BA%9B%E6%96%B0%E5%8F%98%E5%8C%96) | 条目仅相对更新时间 | 名称交叉印证、获取失败边界 |
| [Context Engineering](https://manus.im/blog/Context-Engineering-for-AI-Agents-Lessons-from-Building-Manus) | 正文 2025-07-18 | 历史工程机制 |
| [Wide Research 架构文](https://manus.im/blog/manus-wide-research-solve-context-problem) | 索引 2025-10-29 | 子环境、中心协调、宣传边界 |
| [Sandbox](https://manus.im/blog/manus-sandbox) | 索引 2026-01-14 | 环境、生命周期、分享/协作 |
| [Cloud Computer](https://manus.im/blog/manus-cloud-computer) | 索引 2026-04-30 | 持久电脑和临时环境区分 |
| [官方产品文档索引](https://manus.im/docs/llms.txt) | 未标 | 页面发现，不作发布日期证据 |
| [Wide Research](https://manus.im/docs/features/wide-research) / [Skills](https://manus.im/docs/features/skills) / [Projects](https://manus.im/docs/features/projects) | 未标 | 当前功能与材料披露 |
| [Cloud Browser](https://manus.im/docs/features/cloud-browser) / [Browser Operator](https://manus.im/docs/features/browser-operator) / [Desktop](https://manus.im/docs/features/desktop) | 未标 | 登录、接管、本机范围 |
| [Automations](https://manus.im/docs/automations) / [Custom MCP](https://manus.im/docs/integrations/custom-mcp) | 未标 | 触发、连接器与扩展 |
| [API v2 入口](https://open.manus.ai/docs/v2/introduction) / [API 文档索引](https://open.manus.ai/docs/llms.txt) / [OpenAPI](https://open.manus.ai/docs/v2/openapi_v2.json) | 未标 | 当前版本、精确 schema/别名 |
| [create](https://open.manus.ai/docs/v2/task.create) / [sendMessage](https://open.manus.ai/docs/v2/task.sendMessage) / [detail](https://open.manus.ai/docs/v2/task.detail) / [listMessages](https://open.manus.ai/docs/v2/task.listMessages) | 未标 | 提交、续聊、原任务与事件回读 |
| [Lifecycle](https://open.manus.ai/docs/v2/task-lifecycle) / [stop](https://open.manus.ai/docs/v2/task.stop) / [confirmAction](https://open.manus.ai/docs/v2/task.confirmAction) | 未标 | 状态、停止、动作批准 |
| [Authentication](https://open.manus.ai/docs/v2/authentication) / [Task References](https://open.manus.ai/docs/v2/task-references) / [Agents](https://open.manus.ai/docs/v2/agents-overview) | 未标 | 访问范围、历史读取、个人 Agent |
| [Webhooks](https://open.manus.ai/docs/v2/webhooks-overview) / [签名](https://open.manus.ai/docs/v2/webhooks-security) | 未标 | 通知、认证和重复处理边界 |
| [Attachments](https://open.manus.ai/docs/v2/attachments) / [Artifacts](https://open.manus.ai/docs/v2/artifacts) / [API Skill](https://open.manus.ai/docs/v2/manus-api-skill) | 未标 | 产物身份、官方集成材料 |

交付范围：只新增本研究文件；未修改运行代码、服务、数据库、Git 状态或共享记录。需求进度、源码现状与后续实施方案由本目录其他文件分别承接，不能把本稿的 H/U 写成已有能力或 Manus 已确认缺陷。
