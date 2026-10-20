# 个人智能体当前源码完整复验与14个条件跳过补齐

2026-10-20，R-1020-35。用户要求逐项解释14项、能补齐的全部补齐，再完整验收个人智能体。当前执行中，不复用10月18日通过结果。

## 上轮14项分别是什么

上轮去重结果是10个顶层测试与4个子项，不是14个独立产品缺陷。以下精确身份来自原始去重矩阵，旧skip事件及原理由保存在本轮request-and-original-skips.json。

| 序号 | 检查内容 | 精确测试名 | 原先缺少的前提 | 本轮结果 |
| --- | --- | --- | --- | --- |
| 1 | 原UI保存字幕样式回归 | `TestGraphicV6ActualSavedCaptionProjectionRegression` | 原始UI snapshot与当时拒绝的render plan | 新跑通过 |
| 2 | 真实图片供应商 | `TestLiveImage` | 真实MiniMax/Seedream路由及本批收费确认 | 新跑通过 |
| 3 | 真实旁白生成及ASR | `TestNarrationRegenerationRealProviderCandidateUnadoptedAndASR` | 真实TTS/ASR路由及本批收费确认 | 新跑通过 |
| 4 | 旧纸剪辑v2实际候选/提交 | `TestPaperExistingHTTPRealCandidateAndCommittedMedia/2` | 精确原MOV SHA与既有工程夹具 | 新跑通过 |
| 5 | 旧纸剪辑v3实际候选/提交 | `TestPaperExistingHTTPRealCandidateAndCommittedMedia/3` | 同一精确原MOV | 新跑通过 |
| 6 | 旧纸剪辑v4实际候选/提交 | `TestPaperExistingHTTPRealCandidateAndCommittedMedia/4` | 同一精确原MOV | 新跑通过 |
| 7 | 旧纸剪辑v5实际候选/提交 | `TestPaperExistingHTTPRealCandidateAndCommittedMedia/5` | 同一精确原MOV | 新跑通过 |
| 8 | 旧纸剪辑原回执与持久拒绝 | `TestPaperExistingHTTPOriginalReceiptAndDurableRejection` | 同一精确原MOV | 新跑通过 |
| 9 | 旧纸剪辑候选篡改与撤权 | `TestPaperExistingHTTPCandidateTamperAndRevokedAccess` | 同一精确原MOV | 新跑通过 |
| 10 | 600秒真实成片技术交付 | `TestFilmDeliveryRealTenMinutes` | 60镜/语音/字幕真实1080p FFmpeg，非模型创作质量 | 新跑通过；最终Media整包也通过 |
| 11 | S3持久卷重启恢复 | `TestSeaweedPersistentVolumeRestart` | 仅本轮独占容器身份与端点，禁止重启旧硬编码其他容器 | 新跑通过 |
| 12 | 真实runsc隔离挑战 | `TestRealRunscIsolationChallenges` | 独立已验证Linux runsc profile与隔离根 | 新跑通过 |
| 13 | 真实runsc媒体检查 | `TestRealRunscMediaInspect` | 同一真实runsc能力与固定媒体检查链 | 新跑通过 |
| 14 | 授权原JPEG字节与方向 | `TestReferenceOriginalJPEGOrientationSmoke` | 已授权原始JPEG及来源，不能合成冒充 | 新跑通过 |

## 本轮验收范围

当前源码建立新的不可变副本，API/worker/前端使用同一输入，分别记录before/copy/after逐文件hash。完整Harness、个人记忆/会话/权限相关数据库与HTTP测试、全后端构建和生成规范、NPM全套/类型/构建/五个真实浏览器流程均新执行。原六项与四Canvas仍要求实际通过。其它业务不据个人专项声称当前整仓全绿。

共享主服务、样例和其它owner容器不修改；只清理本轮精确owner/ID资源。用户已在本轮分别确认两张图与一次TTS共326积分上限，以及一次原音频ASR最高¥0.05；只安全复用已配置通道，不公开凭据，不追加调用。ASR普通价目仍保持未登记，不因此开放普通入口。原件必须查来源与hash；真实runsc不能用普通Docker代替。600秒专项即使通过，也只证明技术交付，不证明10分钟模型作品。

## 执行结果

原14项均已有本轮实际通过记录；补齐侧Media整包及自有资源清理已完成，个人图片费用修复后的完整回归与团队资源清理仍在进行。具体事件、原skip理由和每次RED保存在[逐项矩阵](../../evidence/personal-agent-acceptance-20261020/skip-supplements/summary.json)。600秒原用例157.36秒跑完，实际600.000秒、1920×1080、H264/AAC、15000帧；原60路视频、60路语音、60条字幕、2880万音频采样及尾端440Hz判据均保留。根代理另核成片SHA、ffprobe和第60镜字幕原帧，见[独立产物检查](../../evidence/personal-agent-acceptance-20261020/review/root-film-artifact-verification.json)。这是合成媒体技术专项，不是10分钟模型作品。

本轮真实浏览器发现“制作一张”未被工作细节单识别，已补Go/TS动作词及否定、讨论、缺画面、多张边界，并添加真实HTTP与数据库回归。600秒原用例则先暴露逐条字幕耗尽整份计划20秒预算，再暴露60路解码自动线程耗尽实际PID限制；分别采用最多四项真实字幕并行实测，以及明确每路解码/输出编码线程限制。均保留原预算、素材数量和完整交付判据。

初始5012文件基线已逐字节核验；修复后从该基线仅叠加审阅过的源码/夹具差异另建final-input。旧完整Harness已官方停止并标为superseded partial（231顶层/249子项通过，另3个其它Film历史回执条件跳过），不能计为最终完整结果。最终完整Harness、个人相关补测、NPM/类型/构建、五个新浏览器流程和资源清理尚在进行，结果将按最终冻结源身份分别入账。

另有3个新出现的Film条件检查，已找到实际保存的v2 snapshot、3个原Run与spool/checkpoint、实际planner回执，用原字节在最终生产源码上离线重跑，3个顶层与3个子项全过，零HTTP、零工程改写、零供应商调用。见[原件来源](../../evidence/personal-agent-acceptance-20261020/review/extra-film-originals/provenance.json)与[实际结果](../../evidence/personal-agent-acceptance-20261020/review/extra-film-originals/actual.result.json)。历史图片有拒绝结果，该兼容性检查不改判图片质量。

最终固定媒体源码整包`./internal/media -count=1`新跑101个顶层与259个子项，共360项通过，0失败、0跳过，包含第二次真实600秒原用例。最终原件回归5个顶层与4个子项也通过。媒体、S3与runsc自有资源已精确清理，其他容器未因清理改变，详见[补齐侧稳定汇总](../../evidence/personal-agent-acceptance-20261020/skip-supplements/summary.json)。

## 新发现的费用确认遗漏

根代理在五流程已通过后独立实看最终确认截图，发现单图提案未显示模型、积分和价目版本；后端也只接收messageId/expectedRevision，随后才由工人核价。这个旧验收没有覆盖到的真实遗漏已确认，[原截图/契约记录](../../evidence/personal-agent-acceptance-20261020/review/fee-confirmation-gap.json)保留。正在补原提案冻结报价、明确显示与quoteToken批准绑定、确认和派发前核价、缺失/变价/篡改拒绝；旧confirmed回执仍只回原child。原五流程通过不能替代修复后的新验收，完整Harness在稳定新源后启动。

## 本批真实调用授权

[授权记录](../../evidence/personal-agent-acceptance-20261020/paid-authorization.json)：MiniMax image-01一张25积分，Seedream5.0 Pro参考图一张300积分，千问Cherry配音一次1积分，三次合计326积分；用户另批准原配音音频≤60秒ASR一次、最高¥0.05。ASR按[MiniMax官方国内价](https://platform.minimax.cn/docs/pricing/overview)2.50元/小时核算，普通应用price_unavailable不变。预算不能挪作额外调用，未知不重发；真实测试直连网关的费用另审计，不冒充平台积分结算或用户听审/采用。
