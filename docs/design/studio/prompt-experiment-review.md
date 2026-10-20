# Prompt 实验 AI02 图稿自审

2026-09-21。**五张最终图已根审通过，首个文字比较范围已实现并实机自审，等待最终实机根审。** 主规格、官方参考、代码差距、冻结/费用/隔离/回执合同见 [prompt-experiment-contract.md](prompt-experiment-contract.md)。本次没有 Go/Docker 构建、浏览器压力或供应商模型请求；图稿由内置 imagegen 生成，原文件保留。

## 初始图稿自审（历史）

| 图 | 自审结论与实施约束 |
|---|---|
| [setup-v2](generated/prompt-experiment-setup-v2.png) | 基线v2与候选v4明确，输入0/false保留，2×2×1=4请求，每次512合计2048，时限与费用未知分开。编译和付费确认分离。已删虚构字数限制。模型示例必须来自能力目录，两版须同一冻结能力；不得引入图上虚构个人账号。 |
| [results-v3](generated/prompt-experiment-results-v3.png) | 两列按同一输入/重复配对，失败单独计数，5种人类判断不简化为胜负。已展示来源后改为只读普通评议，不把toggle隐藏标签当盲评。费用和用量未知不写0；数字和输出为图稿示意，实施来自实际Run。转存需先选实际结果再打开明确目标确认，没有选中则禁用。 |
| [mobile-v1](generated/prompt-experiment-mobile-v1.png) | 390比例确认面板可读，固定版本、共同模型、4次/512/6分钟/2048和金额未知授权同一滚动层。未勾选时开始禁用，返回独立。只批准白色确认面板；底部图示选中工作台/图标与既有外壳不一致，实施沿用已有Methods导航，不复制这个背景。实际44px与底栏避让需后续真实浏览器验。 |
| [controls-v2](generated/prompt-experiment-controls-v2.png) | 数字0/布尔false/缺项不同；每次512与总2048写明；时限不再误叫结果有效期。盲评样本A/B隐藏版本与来源，判断未选时保存禁用；转存目标未核对时禁用。四个面板是独立状态示例，左上缺项不能与右上可开始状态被视作同一实验。盲评开关只能在首次读之前建立真实评议模式；结束盲评要记录揭盲，不能恢复成未见身份。 |
| [states-v2](generated/prompt-experiment-states-v2.png) | 空/缺项/源变化/接纳未知/外部未知/只读离线各自可理解；404只GET、无重发，未知仍占预算。已去掉虚构日期/ID与新侧栏。停止只影响未派发样本，已有外部费用/未知回执继续对账；“重新检查新一轮”是新方案编译，绝非自动付费补做。 |

## 淘汰与修订记录

- setup-v1和results-v1画了规格未定义的500/200字符上限；v2删除，不把生成图误加的约束写进产品。
- controls-v1把制作时限画成“结果有效期”，还把512单次预算写成总token预算；按钮未选择判断仍可保存、转存勾选与禁用矛盾。v2逐项纠正。
- states-v1新增了与既有工作台不符的侧栏和虚构2024实验ID/日期；v2改为纯状态板和原身份折叠，不编造回执事实。
- results-v2仍用盲评toggle，使用户看过基线/候选后可误称盲评；v3显示“普通评议 · 来源已展示”，合同新增匿名服务器projection/首次读取/揭盲持久边界。
- mobile-v1背景导航不是当前方法工作面，仅确认面板可采用；不为一个确认弹窗修改全局外壳。

## 设计阶段的历史范围记录（下文实现进度已更新）

本轮为同项目同定义两文字发布版的比较骨架，尚不能宣称完整实验系统。多因素、跨模型、全部媒体、完整报告可视化与多个输入集管理还未完成。实验隔离索引、共用输入锁、整个矩阵原子准入、真实费用来源、匿名评议投影和转存候选的服务端实现均不存在，必须先实现/验证才可开放按钮。

现有ArtifactSink会登记项目候选，不能直接拿普通Run顶替实验。当前没有可靠货币费率，图里只允许金额未知与次数/token/TTL授权，不支持虚构人民币硬上限。失败、停止、回执unknown或评分都不修改默认，不采用，不自动发布。

## 生成来源

十二张原图、提示词、项目副本和逐文件一致SHA见 [generation record](prompt-experiment-generation-record.json)。全部提示词位于 `design/prompts/prompt-experiment-*.txt`。原图目录是 `C:/Users/qianye/.codex/generated_images/01a0c1c3-8c49-7c03-9dc4-af33b04f7606/`，项目副本为 `design/generated/`。五张最终图已逐一亲看自审，未替代根审或浏览器验收；此时不写入已实施gallery或requirements verified。


## 根审定点修订（2026-09-21）

根代理已亲看setup-v2、mobile-v1白色确认面板、states-v2并通过设计审查，既有外壳沿用。results-v3未选结果但转存像可用；[results-v4](generated/prompt-experiment-results-v4.png)改为灰色禁用，旁边明确“先选择一份结果，再核对转存目标”。controls-v2盲评开始后仍画可逆toggle；[controls-v3](generated/prompt-experiment-controls-v3.png)改为只读“盲评中”及明确“结束盲评并核对来源”，说明揭盲后不能恢复。作者已亲看两张修订，其他区域保持，提交根审。当前最终集合为setup-v2/results-v4/mobile-v1/controls-v3/states-v2。

根代理授权先实施已通过图对应的AI02后端源代码、migration035、原子准入和隔离结果，结果UI等待上述修订图独审。实现/验证状态须另记，不能因开始编码把本图稿当实机验收。

## 最终根审通过与实现准入

2026-09-21根代理已亲看results-v4与controls-v3并通过修订；五张最终图全部通过设计审查，批准结果、盲评及转存UI实施。035后端首次编译通过，正在补充原子准入、隔离结果、匿名网络投影与持久转存的合同测试。上文“实现不存在”是设计阶段的历史记录，不能用于判定当前源码；目前也不据此宣称实机验收或完整AI02完成。

## 实机自审与主流程根审

已亲看 [实际链路](../evidence/prompt-experiments-live/README.md) 的8张桌面/390截图和 [离线撤权](../evidence/prompt-experiments-native/README.md) 的2张截图。按批准布局实现：共同输入紧凑横排、390单列；盲评只有A/B且来源接口不泄映射；揭盲后显式固定版本；未选转存与未确认费用均禁用。网络异常改为用户可读的原回执待核验，390缺项输入完整位于底栏上方且0/false保留。真实mock回执标明本机来源，绝不冒充真实供应商质量。4组实际Temporal链与2组真实成员/离线验收通过；最终根审未写通过前，不登记已实施画廊。

2026-09-21根代理亲看desktop-setup、desktop-blind-results、desktop-revealed-results、mobile-confirmation、mobile-transfer-confirmation五张主实机图，判定整体可读、禁用/永久揭盲/未知费用清楚，主流程根审通过。提出两项小修：全部4完成0待发时不再允许停止；已知seconds单位显示为秒。已按原设计范围修复，并只读取原隔离fixture补拍[桌面与390](../evidence/prompt-experiments-review/README.md)：停止禁用、0秒/否完整可见，整个冻结Plan与Experiment前后JSON完全一致，0新模型请求。作者亲看通过；2026-09-21根代理随后亲看desktop-complete-no-pending与mobile-complete-no-pending两张并通过最后定点根审。所有业务源码冻结，只补审核记录；生产8089验收等待明确部署就绪通知。

## 生产8089复核（2026-09-21）

035/036发布后两组无模型调用验收通过，根代理已亲看[生产四图](../evidence/prompt-experiments-production/README.md)：桌面设置/只读恢复及390离线/只读恢复。真实编译丢回执后viewer仅GET恢复，新的编译服务端403；Run/accept全部转发前阻断，0模型调用。专属项目归档、成员禁用。真实执行主链继续仅引用独立loopback mock，不将其标为生产供应商质量。业务源码冻结未改；首次PASS仅少桌面截图的原记录保留。
