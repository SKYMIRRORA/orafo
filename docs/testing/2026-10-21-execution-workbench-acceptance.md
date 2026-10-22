# R-1018-12 后续执行工作台验收

2026-10-21，America/Los_Angeles。当前整链验收中，最终结果以[本轮交接](../handoffs/R-1018-12-workspace-browser-collaboration.md)及本机冻结证据为准。

用户要求联网浏览、持久工作区和多智能体真正接入项目，不能停在首批。本轮实现W3/W4/W5；W6登录/发布/购买/凭据效果、真实收费、共享主服务部署和采用权限保持原门槛。

## 验收对象与独立性

Python实际计算由独立8814的gVisor/runsc执行。网页由8816的Broker经证书验证DNS-over-TLS解析、地址检查、IP固定及HTTPS读取后，在独立无网Chromium容器生成真实DOM、正文与PNG；该容器隔离不冒充浏览器已在gVisor运行。

协作仍用现有Production/Creative/Gateway/Meter、task/generation与候选主权，研究员、分析员和独立审阅者分别走模型请求与工具循环。验收的模型端是显式本地HTTP协议夹具，不联商业供应商；工具必须读取真实8814/8816原Run及实际字节。夹具通过只证明编排、恢复和回执合同，不能证明商业内容质量。

测试记录分开，不将顶层与子例、专项与整链、旧证据与新版本计数相加。旧首批8798/8812与共享5173/8790不由本轮更新。

## 已完成的专项与链路

| 层 | 已核对范围 | 证据与边界 |
| --- | --- | --- |
| W3工作区 | 31项，含真实mTLS/runsc检查点读入、成功保存后的新owner租约移交、restore后的新任务、旧epoch真实成功但零artifact发布、CAS、撤源、损坏/过期与保留期清payload | `evidence/sandbox-extended-20261021/workspace-receipt.json`；31项零失败零跳过 |
| 扩展Python数据面 | 21项，含旧profile契约、只读workspace、原operation幂等、mTLS拒绝与独立输出验证 | 同上回执；零失败零跳过，不代替旧媒体profile当前实跑 |
| W4浏览器 | 公开两页真实DNS/TLS→Broker→Chromium；HTML/DOM/正文/PNG、敌意JS不执行、子资源阻断，URL/IP/DNS混合答案/重定向/协议/重启unknown反例 | `evidence/webread-20261021`与webread专项；最终profile及服务源码由交接固定 |
| 真实业务W3/W4 | API→Temporal→独立mTLS：41保存→新Run读取42→恢复41→新Run再次42；两URL共九资源逐字节SHA/MIME、原ID回读无新派单 | `evidence/execution-workbench-chain-20261021/summary-1792640842803.json`为第一独立库；后续发生外部容器退出，新库重验另记，不能冒充原库恢复 |
| W5编排专项 | 三岗六次本地HTTP模型请求及回执交接、局部返工、finish保留候选、报价/范围/预算、并发单派、原Run恢复、源失效、准入outbox崩溃和取消晚回执 | `collaboration_test.go`、`collaboration_controls_test.go`；首轮8顶层与12边界子例，不冒充实际工具整链最终通过 |
| 前端Python兼容 | 80项，新增optional workspace/epoch/manifest与实际contextInputs核对、撤源隐藏；旧请求不变 | 真实页面验收另记；不能由静态组件或类型通过推定UI通过 |

## 与研究24项的覆盖对应

[原规格](../design/2026-10-21-sandbox-agent-research/acceptance-cases.json)仍全部保留`planned_not_run`，避免把一个近似场景等同完整故障集合。下表记录本批局部覆盖，未覆盖项保持未验。

| 用例 | 本批覆盖 | 尚未覆盖 |
| --- | --- | --- |
| E01旧契约 | 旧Python/媒体JSON和输出权限的Go/HTTP回归，旧媒体不能带代码/workspace | 原库历史媒体Run和当前旧媒体真实profile未重跑 |
| E02幂等/丢响应 | 原ID/载荷冲突、并发准入、服务journal、工作区command回执、协作本地准入outbox | 不扩为所有连接器的重放保证 |
| E03隔离 | 真实runsc计算及网络、挂载、凭据、身份反例；真实浏览容器无网无脚本 | 浏览器不在gVisor，任意代码/任意网络不开放 |
| E04资源 | 当前Python内存/PID/目录/输出/日志上限与受限浏览器页面/时限专项 | 原规格全部主机计数及每个io.Copy变体未逐项重做 |
| E05初始化崩溃 | daemon强杀/重启原操作与本轮已列真实点 | watchdog-ready前后全部初始化切点仍未逐一全覆盖 |
| E06旧epoch | 旧writer发送/发布拒绝，真实guest成功但无旧epoch产物，写租约移交/CAS | 凭据grant/外部已受理效果与跨机器接管未做 |
| E07产物 | 独立封存、类型/字节/SHA、额外文件/链接/不安全输出验证 | 任意归档展开能力未开放 |
| E08授权 | 原素材代次与cp来源继承、撤源拒发/发布/读，作者工程分支隔离 | 全部外部连接器的grant版本未做 |
| E09前端乱序 | 旧Python的撤源锁存、异步选择、结果隐藏及新增cp读取检查 | 新三工具真实页面乱序与低权限最终结果见交接，未验前不推定 |
| E10出口 | HTTPS/规范URL、私网/元数据/混合DNS/IP重绑定与逐跳显式目标检查 | 泛化网络代理和任意端口未开放 |
| E11同域泄露 | 只允许显式公开GET，无cookie/上传/body；子资源全阻断 | 双账号登录上传场景属于W6未实现 |
| E12浏览器凭据 | 无登录状态，浏览器不挂宿主目录/用户Chrome，导出仅固定资源 | vault、双账号storageState和已登录checkpoint未做 |
| E13动作批准 | 网页仅只读；Python/协作冻结代码、来源、报价与版本 | 人工接管后外部网页动作批准未做 |
| E14外部效果 | 原sandbox/web operation的unknown只GET；内部DB准入同原IDoutbox可恢复 | 发布/购买等不可重放效果未开放 |
| E15检查点 | 真文件读入/restore、profile/CAS/撤源/过期/损坏阻断，不自动重派原Run | 整台电脑/内存/socket恢复与跨机缺镜像场景未做 |
| E16上下文 | 冻结原来源/依赖candidate代次、实际模型request/render摘要与撤源闸门 | 通用长期记忆删除、双用户缓存全部变体未做 |
| E17压缩 | 原响应DB持久化、原工具Run及预算身份恢复 | 长会话压缩消融与所有关键事实保留评测未做 |
| E18工具发现 | 新三岗只允许固定工具/冻结参数，模型不能改程序或URL范围 | 同模型全工具/动态发现成功率对照未做 |
| E19协作 | 原task/generation单派、依赖快照、暂停/取消屏障，不写权威正文 | 两岗同时写权威稿因本profile不提供而不适用 |
| E20返工 | analyst/reviewer按依赖换代、researcher原Run/候选保持 | 通用finding对象绑定和跨生产岗位全图未验 |
| E21预算 | 固定目录报价批准、聚合call/token/credit预留及未知保留、并发拒超额 | 真实供应商价变/账单、商业质量与全故障账务未验 |
| E22媒体语义 | PNG只作文件摘要；音视频有限测量边界保持 | 整片视觉、对话听辨和音视频语义未做 |
| E23成片 | 本profile不采用或导出作品 | 六镜头C3/C4保护、真实MP4/PCM/字幕整链不在本批 |
| E24发布回滚 | 原身份/配置不可用拒绝，独立栈与版本证据；中断后新库另记 | 多机器、原历史库缺件恢复、主服务开关回滚未验 |

## 最终验收待收口

新隔离库的W5真实工具三岗整链、原响应无本地spool恢复、返工/预算/停止证明，以及真实页面桌面/390/320、下载和刷新恢复仍由本轮交接逐项收口。既有Git合并不接管，未提交不报已交付版本；共享迁移按完整basename与checksum核账，不修改已执行迁移来消除错误。
