# Manus 官方公开架构研究

核验日期为 2026-10-18，时区为 Asia/Singapore。本文是沙箱与智能体设计的证据附录，记录官方已公开的机制、边界与本项目可借鉴的设计方向。它不代表拿到了 Manus 内部实现，也不代表已经完成与 Manus 的同条件实测。

## 1. 最新基线与日期校正

截至核验日，官方帮助中心将 Manus 2.0 列为当前版本。官方博客索引明确标注其发布于 **2026-09-28**。同一文章的搜索结果却显示“1.1 years ago”，因此采用官网正文、索引和帮助中心日期，不采用搜索引擎生成的相对发布日期。[博客索引](https://manus.im/blog)、[当前版本说明](https://help.manus.im/en/articles/17190150-what-is-new-in-manus-2-0)

| 公开材料 | 官网可核实的日期 | 日期依据 |
| --- | --- | --- |
| Context Engineering | 2025-07-18 | 正文有完整年月日和作者 |
| Introducing Wide Research | 2025-07-31 | 官方博客索引 |
| Wide Research: Beyond the Context Window | 2025-10-29 | 官方博客索引 |
| Understanding Manus sandbox | 2026-01-14 | 官方博客索引 |
| Introducing Cloud Computer | 2026-04-30 | 官方博客索引 |
| Projects That Learn From Every Task | 2026-05-06 | 官方博客索引 |
| Scheduled Tasks 2.0 | 2026-05-18 | 官方博客索引 |
| What is the Cloud Computer? | 2026-06-05 | 帮助中心正文 |
| Introducing Branch | 2026-07-09 | 官方博客索引 |
| Introducing Plan Mode | 2026-07-22 | 官方博客索引 |
| Introducing Manus 2.0 | 2026-09-28 | 官方博客索引 |
| What is new in Manus 2.0? | 更新日期未精确给出 | 页面仅显示相对更新时间，不反推具体日期 |
| Cloud Computer 功能页 | 未公开精确日期 | 作为核验日可见的产品说明 |

## 2. 可证实的架构事实

以下各条概述均基于对应一手来源。引号内只保留定位机制所需的短语，不能把产品宣传数字当作独立实验结果。

### S1. Cascade 与 Manus 2.0

Cascade 是新的内部 agent harness，按需引入专业能力，并保留项目中不同成果的联系。官方报告单一测试配置较旧系统少用 23.2% tokens、少耗时 28.2%、成本低 32%；帮助中心明确这不是总体平均值。Studio 强调用户手改后智能体继续处理同一项目。[发布说明](https://manus.im/blog/introducing-manus-2-0)、[口径说明](https://help.manus.im/en/articles/17190150-what-is-new-in-manus-2-0)

定位短引为 “in-house agent harness”。

### S2. 临时沙箱

Manus 公开描述为每任务分配独立云 VM，含网络、文件、浏览器和软件工具。空闲会休眠，重唤醒保留文件；长期休眠后可能回收，再建时仅恢复部分重要文件。不可恢复错误会重建环境。分享与协作对沙箱访问权不同，协作会停用 Connectors。[沙箱说明](https://manus.im/blog/manus-sandbox)

定位短引为 “fully isolated cloud virtual machine”。文中留存天数属于该文的产品政策，不能直接变成本项目固定常量或安全保证。

### S3. Cloud Computer

Cloud Computer 是跨任务持久、可持续运行进程的独立云机器，与临时沙箱和本地 Desktop 分开。任务按需求选择环境，同一云机器可延续文件和已安装工具；它并非每次对话都自动选用的默认环境。[首发说明](https://manus.im/blog/manus-cloud-computer)

定位短引为 “Every task starts in a temporary sandbox”。

### S4. 当前云机器产品边界

功能页写明云机器文件和工具在订阅有效时跨任务保留，可查看资源状态。Linux 提供 SSH 与 Web terminal。该页已描述浏览器和命令行工具；2026-06-05 帮助页仍写仅 CLI、无 GUI，两页有粒度或时间差异，无法据此确定远程桌面实现。[当前功能页](https://www.manus.im/features/cloud-computer)、[较早帮助页](https://help.manus.im/en/articles/15392111-what-is-the-cloud-computer)

定位短引分别为 “Files stay between tasks” 和 “without a graphical user interface”。

### S5. 2025 年的上下文工程

该文公开的机制包括稳定提示前缀、追加式历史与确定序列化、可用工具状态约束、文件外置与可恢复压缩、近期重述目标、保留失败观察，以及避免重复轨迹诱导。该文描述过 logits masking，但不能直接视为 2026 Cascade 的完整实现。[工程文章](https://manus.im/blog/Context-Engineering-for-AI-Agents-Lessons-from-Building-Manus)

定位短引为 “Make your context append-only”。

### S6. Wide Research 的分工边界

2025-07-31 说明子智能体是完整通用 Manus 实例。2025-10-29 进一步公开主控分解任务，各子体拥有 VM、完整工具、独立网络与空上下文；协调和结果汇总经过主控，子体彼此不通信。[首发说明](https://manus.im/blog/introducing-wide-research)、[详细架构](https://manus.im/blog/manus-wide-research-solve-context-problem)

定位短引分别为 “general-purpose Manus instance” 和 “all coordination flows through the main controller”。

帮助中心在核验日写最多同时 20 个子任务，并标明自动判断并行；历史架构文章中的数百项例子不能据此读成当前所有账户都可并发数百个子体。[功能帮助](https://help.manus.im/en/articles/11960169-what-is-wide-research)

### S7. 自动化承接任务上下文

Scheduled Tasks 2.0 支持延续原任务或新建独立任务、使用 Project 文件/技能/指令、查看运行历史和选择执行环境。2.0 又加入连接服务的事件触发；帮助中心列出 Schedule、Triggered task 和 Advanced automation (Beta)。[定时任务升级](https://manus.im/blog/manus-schedules)、[当前自动化说明](https://help.manus.im/en/articles/17190150-what-is-new-in-manus-2-0)

定位短引为 “continue in the same task”。

### S8. 分支、项目记忆和人工对齐

Branch 从所选消息继承此前文件、指令和历史，然后独立展开，带来源路径。[Branch](https://manus.im/blog/manus-branch)

Project 可从对话提出指令、文件或技能更新，授权后才生效。[Project 学习](https://manus.im/blog/manus-projects-self-updating)

Plan Mode 由用户手动启用，可中途暂停并生成可编辑计划，等确认或关闭计划后再执行。[Plan Mode](https://manus.im/blog/manus-plan-mode)

定位短引分别为 “isolated copy of the context”、“apply them only after approval” 和 “Plan Mode is manual”。

### S9. Cue 与 Wide Research 需要分别理解

Cue 是与 Manus 共用基础设施的独立产品。官方说明每个智能体有自己的邮箱、电话号码、钱包和电脑，可在群聊中交接工作。公开说明没有证明它与 Wide Research 使用相同的通信协议或任务运行时。[Manus 2.0 的 Cue 说明](https://manus.im/blog/introducing-manus-2-0)

定位短引为 “a new standalone app”。

## 3. 从公开机制得到的设计启示

本节为本项目的独立设计建议，具体机制尚需本仓架构评审和实现验证。表中结果均是预期目标。

| 可复用方向 | 建议具体机制 | 它要解决的本项目问题 |
| --- | --- | --- |
| 把智能体执行与环境管理分开 | 执行租约指向环境，环境按 task/project/service 分配生命周期；持久产物单独保存 | 中断后任务进度和创作成果可恢复，运行机器可被替换 |
| 把文件系统变成可追溯外部记忆 | 原始观察落对象存储，摘要保存对象 ID、SHA-256、来源、创建时间和版本；按需读回 | 多媒体报告过大时控制 context，同时避免摘要无法验证 |
| 把创作语义作为共享契约 | 角色、场景、镜头、时间线、素材来源及已采用版本形成类型明确的图；智能体提出局部 patch | 多智能体修改有共同语义，避免重做一镜污染角色和其它镜头 |
| 按需启用专业能力 | 稳定 dispatcher 暴露有限入口，能力目录按任务检索；执行端独立检查租约和权限 | 避免全部工具塞进每轮 context，同时保留服务端验证 |
| 并行以交付件为边界 | 子任务携带目标、输入版本、输出 schema、预算和截止时间；结果进入待合并区 | 并发研究、画面、对白可独立运行，合并前能检查版本和来源 |
| 多智能体写入须可仲裁 | 每个子体独立工作目录或分支；合并检查 base revision、实体字段和资产摘要 | 两个子体同改镜头时显式冲突，不以最后写入悄悄覆盖 |
| 执行过程保存足够证据 | 记录工具请求、策略裁决、响应摘要、外部票据、产物 hash；恢复时检查已有外部效果 | 网络超时后知道是否已受理，不因重试重复付费或提交 |
| 环境重建与任务恢复分别验收 | 替换环境只恢复允许的文件与配置；从执行日志续接任务；旧凭据重新签租约 | 环境能启动不等于任务正确继续，防止把重建当成功恢复 |
| 用户与智能体共同编辑 | 人工改动发布新 revision；后续 agent patch 以该 revision 为基准，含影响预览 | 保留用户已经满意的素材与剪辑，局部调整可核对 |
| 自动化成为正式运行入口 | 每次触发含事件 ID、去重键、授权范围、run ID、时区和错过策略 | Webhook 重复投递、时区变化、断线补跑都能解释 |
| 项目学习先形成有来源的候选 | 候选记忆带适用项目、证据引用、旧值、新值和失效条件，按授权决定采纳 | 防止单次失败或模型自述被升级为长期约束 |

“稳定 dispatcher”是为本项目提出的实现方向。2025 的固定工具定义原则和 2026 的按需能力说明可能相容，但官方没有披露二者如何衔接，本文不替 Manus 补写内部实现。

## 4. 公开资料不能证明的内容

- 当前虚拟化供应商、hypervisor、容器层、宿主内核、是否使用 E2B、Firecracker、gVisor 或 Kata；“VM”这一产品表述不能证明具体技术栈。
- Cascade 的源码、planner/executor/critic 拓扑、模型路由、调度协议、缓存键、工具检索算法和实际 context 裁剪阈值。
- 安全隔离经过何种攻击测试，网络出站和云元数据访问如何控制，凭据如何签发、注入、撤销与脱敏。
- 环境快照是否应用一致、是否保存进程/内存、恢复如何处理未完成外部请求、exactly-once 是否成立。
- 子体是否可以共享可写磁盘、并发冲突如何消解、事件投递是什么一致性、任务取消怎样传递。
- Cue 与 Wide Research 的内部实现是否已经统一。两份产品材料给出的交互能力不同，不能自行拼成同一张实现架构。
- 官方单一配置的效率数字能否复现到本项目。没有同任务、同模型、同预算、同工具与重复次数的评测，就不能宣称已超过 Manus。

## 5. 有机会做强的方向与证明方法

本项目已有图文音视频、镜头与时间线语义，竞争方向应首先落在创作可靠性和可验证执行。下列是拟定验收目标，不是已获得的效果。

| 目标 | 需要的对照证据 |
| --- | --- |
| 改一镜只影响一镜 | 同一固定项目执行指定局部编辑，比较其它镜头、角色设定、素材引用和音轨版本，验证修改边界 |
| 页面关闭后可续跑 | 在受理前、受理后、产物下载中、合并前分别断线；重连后核对同一 run 和外部票据，没有重复收费 |
| 环境丢失后可恢复 | 杀掉独立测试 worker 或删除测试环境，重建后验证文件 hash、任务游标、执行去重与最终产物 |
| 子任务出错不污染主项目 | 注入错误来源和过时 revision，要求拒绝合并并指出具体证据；正常分支仍能继续 |
| 预算与速度可以解释 | 统一记录端到端完成率、人工干预次数、总费用、首个可用结果时间、P50/P95 和重试成本 |
| 事实来源可以追查 | 抽查研究结论与原始证据对应，计算支持率、错误引用率、遗漏率，不能只评报告篇幅 |
| 操作范围确实被约束 | 独立测试租户间、项目间、文件路径、网络目的地、凭据和过期租约访问，验证服务端拒绝 |

应保存固定任务集、冻结输入、模型版本、工具版本、费用记录和失败样本。先证明自己的指标达标，再在可获得 Manus 合法测试访问时开展公平对照；研究公开文章本身不构成优越性证据。

## 6. 复核范围与引文纪律

本次仅采用 manus.im、www.manus.im 和 help.manus.im 的一手页面，未将二手拆解、泄漏 prompt 或流传架构图当事实。每个来源仅短引定位机制，论述以压缩摘要为主。产品页的营销性绝对结论与未经呈现的方法学数字不被升级为工程事实。

后续实施前应再次核对产品政策、并发限制、持久机器的删除与续费条款；这些内容可能变化。本文保存的是 2026-10-18 可见的公开资料判断。
