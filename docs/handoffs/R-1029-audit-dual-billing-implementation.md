# 10-29审计实施：通道副钥真实选轨

2026-10-29，承接 `docs/audits/2026-10-29-fake-complete-audit.md` 的 F-001 / F-005 / F-006。源码起点为本轮独立工作树的 `origin/master`，具体提交与统一需求编号由根集成记录；本文件不替代中央台账。

## 系统接入与行为

通道管理者可以保存主钥、订阅钥和按量钥。旧行为仅把副钥写入环境而不参与实际通道选择；本轮将完整、同模型的副轨接入 Gateway 工厂与钥匙热更。正常完整主轨保持优先。主轨缺少完整配置时，在报价、模型准入及原 Run / Attempt / Meter 之前固定一个完整副轨，随后复用原派发、积分冻结、严格输出与原回执链。

- 复用现有 `Channel`、`DualTrack.Ordered`、价格/模型准入、原 `OperationID`、`channelFingerprint`，不建立另一套业务账本。
- 上游权威是明确配置的模型、端点与凭据。副轨模型必须与主槽已配置模型完全相同；无端点或模型的钥匙不会凭空开放能力。外供应商前缀和 DashScope key/host 不匹配不进入副轨。
- 下游继续使用原 Gateway 的一个选定通道，Runtime 在原入口报价、准入、派发和接收结果。目录只显示与当前选定模型一致的有效轨，`activeBilling` 对应实际选定轨；它不代表供应商账单或已经结算。
- Reload 先恢复启动时的主槽端点/模型模板，再刷新钥匙和重新选轨，防止先前副轨端点吸收主钥。千问文字槽根据明确模型或 DashScope 端点使用 `sk-` / `sk-sp-`；MiniMax 限制继续生效。
- 媒体回执重启恢复先核原配置指纹。主钥恢复后，仍可在显式保留的副轨中找到精确原账号/模型指纹，以 Gateway 副本 GET 原回执；不改共享通道、不转发下载凭据、不重发 POST。找不到原账号时保留待核。

## 有意保持的门

本轮没有把独立库 `runBillingFailover` 接进生产。任何已经发出的 POST，包括 HTTP 401/429、断线、5xx、空音频或坏输出，都不会在这个原 Attempt 内自动向第二账号再次 POST。未知状态仍只恢复原回执。原生产边界测试由禁止所有双轨类型改为禁止生产调用旧的自动 HTTP failover / 自动默认工厂库，并保留原失败与未知行为的实际网络断言。

因此 F-005 的副钥前置选择链已经接通，F-001 的完整跨 HTTP 失败自动 failover 仍是部分完成。后一能力需要持久的独立候选/派发身份、逐次 Meter/固定报价/模型准入和崩溃恢复设计，本轮不把新增第二个 HTTP 请求藏进已批准的原 Attempt。F-006 的多轨目录现在有实际前置选轨依据，但不能称自动重发已开放。

另修复 `DualTrack.Ordered` 在 MiniMax H3 不支持订阅时仍把订阅作为最后兜底的错误；没有合法按量轨时不产生订阅候选。对原来完整、明确配置的主轨不进行静默切换。

## 实际验证

2026-10-29，独立工作树本地 loopback 测试，0 真实供应商调用、0 共享服务/数据库/环境文件操作。

`go -C backend test ./internal/gateway -run 'Test(SingleBilling|DualTrack|Production|SecondaryReceipt|GlobalToken|CatalogExcludes|DashScopeTextKey|ReloadChannel|ListChannel|ApplyChannel|Classify|KeyHost)' -count=1` 返回 exit 0，包耗时 2.659s。

覆盖：订阅/按量副轨各实际一次原 Operation POST；恢复主钥后的原主端点；另一模型/无端点/外供应商拒绝；仅全局令牌钥不开放未配置模态；目录排除另一模型轨；未知/断线/500/401/429 均无第二 POST；原副轨回执重启后仅 GET；错账号不请求；空音频不重发；无副轨默认端点和模型注入；掩码与 vendor 专属前缀校验。

本轮完整 gateway 包第一次运行尚有 Decisions 并行新增 Runtime 对旧测试期望的冲突，已交该实现负责人处理，不能把这次 exit 1 报全包通过。最终同包完整验证由根集成记录补充。

## 未验收部分

真实供应商付费、主站部署/共享生命周期、实体第二电脑和用户视觉均未执行。此项只交源码与上述本地协议链验证，原 Run / unknown / held、费用确认、模型停用、采用与发布门保持。
