# 个人智能体当前源码完整复验与14个条件跳过补齐

2026-10-20，R-1020-35。用户要求逐项解释14项、能补齐的全部补齐，再完整验收个人智能体。本轮指定范围已完成，原14项全部实际补齐；10月18日旧结果按历史保留，不替代本轮通过。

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
| 10 | 600秒实际渲染技术交付 | `TestFilmDeliveryRealTenMinutes` | 60镜/音频/字幕实际1080p FFmpeg，音频为合成440Hz测试音；非模型创作质量 | 新跑通过；最终Media整包也通过 |
| 11 | S3持久卷重启恢复 | `TestSeaweedPersistentVolumeRestart` | 仅本轮独占容器身份与端点，禁止重启旧硬编码其他容器 | 新跑通过 |
| 12 | 真实runsc隔离挑战 | `TestRealRunscIsolationChallenges` | 独立已验证Linux runsc profile与隔离根 | 新跑通过 |
| 13 | 真实runsc媒体检查 | `TestRealRunscMediaInspect` | 同一真实runsc能力与固定媒体检查链 | 新跑通过 |
| 14 | 授权原JPEG字节与方向 | `TestReferenceOriginalJPEGOrientationSmoke` | 已授权原始JPEG及来源，不能合成冒充 | 新跑通过 |

## 本轮验收范围

当前源码建立新的不可变副本，API/worker/前端使用同一输入，分别记录before/copy/after逐文件hash。完整Harness、个人记忆/会话/权限相关数据库与HTTP测试、全后端构建和生成规范、NPM全套/类型/构建/五个真实浏览器流程均新执行。原六项与四Canvas仍要求实际通过。其它业务不据个人专项声称当前整仓全绿。

共享主服务、样例和其它owner容器不修改；只清理本轮精确owner/ID资源。用户已在本轮分别确认两张图与一次TTS共326积分上限，以及一次原音频ASR最高¥0.05；只安全复用已配置通道，不公开凭据，不追加调用。ASR普通价目仍保持未登记，不因此开放普通入口。原件必须查来源与hash；真实runsc不能用普通Docker代替。600秒专项即使通过，也只证明技术交付，不证明10分钟模型作品。

## 执行结果

原14项均已有本轮实际通过记录；报价修复后的完整Harness、52项补集、Media整包、前端与浏览器均通过，本轮自有运行服务已清理。具体事件、原skip理由和每次RED保存在[逐项矩阵](../../evidence/personal-agent-acceptance-20261020/skip-supplements/summary.json)。600秒原用例157.36秒跑完，实际600.000秒、1920×1080、H264/AAC、15000帧；原60路视频、60路音频（合成440Hz测试音）、60条字幕、2880万音频采样及尾端440Hz判据均保留。根代理另核成片SHA、ffprobe和第60镜字幕原帧，见[独立产物检查](../../evidence/personal-agent-acceptance-20261020/review/root-film-artifact-verification.json)。这是合成媒体技术专项，不是10分钟模型作品。

本轮真实浏览器发现“制作一张”未被工作细节单识别，已补Go/TS动作词及否定、讨论、缺画面、多张边界，并添加真实HTTP与数据库回归。600秒原用例则先暴露逐条字幕耗尽整份计划20秒预算，再暴露60路解码自动线程耗尽实际PID限制；分别采用最多四项真实字幕并行实测，以及明确每路解码/输出编码线程限制。均保留原预算、素材数量和完整交付判据。

初始5012文件基线已逐字节核验；修复后从该基线仅叠加审阅过的源码/夹具差异另建final-input。旧完整Harness已官方停止并标为superseded partial（231顶层/249子项通过，另3个其它Film历史回执条件跳过），不能计为最终完整结果。报价修复后的完整Harness580个顶层与663个子项全部通过，52项补集的52个顶层与53个子项也全部通过，均0失败/0跳过；新NPM/类型/构建、五个浏览器流程、CAS与小说条件补测已实际通过，团队自有运行服务均已清理。预检或重复运行不累加进整包数量。

另有3个新出现的Film条件检查，已找到实际保存的v2 snapshot、3个原Run与spool/checkpoint、实际planner回执，用原字节在最终生产源码上离线重跑，3个顶层与3个子项全过，零HTTP、零工程改写、零供应商调用。见[原件来源](../../evidence/personal-agent-acceptance-20261020/review/extra-film-originals/provenance.json)与[实际结果](../../evidence/personal-agent-acceptance-20261020/review/extra-film-originals/actual.result.json)。历史图片有拒绝结果，该兼容性检查不改判图片质量。

最终固定媒体源码整包`./internal/media -count=1`新跑101个顶层与259个子项，共360项通过，0失败、0跳过，包含第二次真实600秒原用例。最终原件回归5个顶层与4个子项也通过。媒体、S3与runsc自有资源已精确清理，其他容器未因清理改变，详见[补齐侧稳定汇总](../../evidence/personal-agent-acceptance-20261020/skip-supplements/summary.json)。

## 新发现的费用确认遗漏

根代理在五流程已通过后独立实看最终确认截图，发现单图提案未显示模型、积分和价目版本；后端也只接收messageId/expectedRevision，随后才由工人核价。这个旧验收没有覆盖到的真实遗漏已确认，[原截图/契约记录](../../evidence/personal-agent-acceptance-20261020/review/fee-confirmation-gap.json)保留。

现已复用既有报价服务，把原提案的模型、数量、尺寸、SKU、积分、价目版本和quoteToken持久保存并显示；确认及工人首次派发前分别核对批准报价。缺失、篡改、跨提案、变价或配置改变会拒绝，旧未报价待审提案需重新准备；旧已确认和未知任务只保留原child/operation，不静默重报价或重发。真实PG新跑34项通过，50个个人核心及3个图文渲染预检共230项通过，均0失败/0跳过。50个核心属于完整Harness子集；3个Graphic属于Media整包，分别按同名去重，不重复计数。[独立费用闸门审阅](../../evidence/personal-agent-acceptance-20261020/review/personal-quote-feegate-readonly-review.json)核对了实际PG事件及派发前零计量拒绝。

新五流程浏览器实际5通过、0失败/跳过/重试，包含真实确认HTTP200后丢弃响应、原提案身份在刷新后恢复、原child暂停/继续、候选落库且未采用，以及320/390手机报价与草稿回读。原提案恢复没有自动confirm POST；人工同messageId重放返回同一child。精确只读账本证明该child仅1个attempt、1个hold，冻结25、结算25、终态无占用，公开余额净扣25，重放及刷新没有多扣。这25积分属于隔离测试账本，供应商是本机回环夹具，没有增加商业调用或主工作室消费。整页另有无派发的报价预览POST，不能把“原任务仅GET恢复”泛化成整页全部请求只有GET。见[真实浏览器结果](../../evidence/personal-agent-acceptance-20261020/frontend/playwright-quote-v2-report.json)、[单次结算](../../evidence/personal-agent-acceptance-20261020/frontend/image-child-billing-readonly-proof.json)和[根代理实看](../../evidence/personal-agent-acceptance-20261020/review/root-final-fee-visual-review.json)。此前新测试误用turn/proposal状态词、重载时误找首页入口的失败都保留，仅修测试断言/导航，没有降低费用、恢复或产物判据。

默认NPM中的小说条件项另外经受限origin adapter实际请求本轮独占API通过，原测试和120秒预算不变，129次真实HTTP、0Run写入、供应商调用数不增；没有读取共享主登录。适配运行因Vitest配置合并还重复跑了原2012项，不能新增计数，有效Web为2013项。CLI默认四个条件项由真实CLI/MCP两项和Linux POSIX两项分别补测。Node脚本42项、类型检查、生产构建、冻结OpenAPI与CLI目录生成检查均通过。原件JPEG是授权下载原字节，未包含EXIF旋转样本；MOV原件本身是历史合成夹具，不冒充相机原片。

## 最终输入身份

报价生产源为5015文件，whole SHA `e158f84d44615f367bd9cedbe2f96d29fd72b87e95c4961465aee4297d2c7fb2`；实际Go源2183文件，SHA `f6eda906eb6511bf0d32df19e566e619392ae0c8c72cba06934dafc3d7e998b4`。浏览器重载导航仅改测试helper，另派生whole `e8ada00d3d8c77a42ce0664942cd5e1ae492d9fb69f2f4beab73e1bbf7dccec8`，其余5014文件与所有生产构建字节相同。[根代理逐文件核对](../../evidence/personal-agent-acceptance-20261020/review/root-final-quote-v2-source-verification.json)同时检查父/子10030个实际文件、唯一helper差异及五个真实通过事件；旧密封输入不回写。

媒体整包使用较早固定Go源，但[618项Go媒体依赖闭包核对](../../evidence/personal-agent-acceptance-20261020/review/media-quote-source-equivalence.json)证明报价修复没有改动Media Go源、测试、embed、传递依赖及模块图；受审whole差异也未改外部renderer脚本或字体资产。[外部源与profile收据对照](../../evidence/personal-agent-acceptance-20261020/review/media-external-input-source-equivalence.json)另核35个renderer/字体文件及1个相关DDL、Artboard和Graphic v1/v2原profile载荷、原字体与模块SHA，均相同，因此不以无关报价修改重跑600秒。闭包证明不扩大为整个后端、外部运行环境或二进制等价声明；没有另做Node/Chromium二进制字节比较。并行会话继续修改主工作区，本轮通过仅绑定上述固定输入；本任务未部署或重启共享主服务，不声称后来main HEAD或全仓一次测试通过。

## 本批真实调用授权

[授权记录](../../evidence/personal-agent-acceptance-20261020/paid-authorization.json)：MiniMax image-01一张25积分，Seedream5.0 Pro参考图一张300积分，千问Cherry配音一次1积分，三次合计326积分；用户另批准原配音音频≤60秒ASR一次、最高¥0.05。ASR按[MiniMax官方国内价](https://platform.minimax.cn/docs/pricing/overview)2.50元/小时核算，普通应用price_unavailable不变。预算不能挪作额外调用，未知不重发；真实测试直连网关的费用另审计，不冒充平台积分结算或用户听审/采用。

本轮四种商业POST确各1次，均成功，随后已移除独占测试环境中的临时真实凭据并关闭对应测试开关；没有追加调用。原配音实际2.56秒，ASR识别通过，按上述供应商单价估算¥0.00177778，未核供应商最终账单。两张图的请求/尺寸/hash和原字节已核，MiniMax返回864×1536 JPEG，Seedream返回1536×656 PNG；前者虽沿用旧测试的.png文件名，未为改扩展名转码或再次生成。两图已独立目视检查，音频仅技术与转写核对，没有冒充人工听审。见[真实调用清单](../../evidence/personal-agent-acceptance-20261020/skip-supplements/paid/summary.json)与[根代理独立检查](../../evidence/personal-agent-acceptance-20261020/review/root-paid-call-and-image-verification.json)。

## 最终结果与清理

| 范围 | 本轮实际结果 | 证据 |
| --- | --- | --- |
| 完整Harness整包 | 580顶层＋663子项，共1243通过，0失败/跳过；包级exit0 | [原始结果](../../evidence/personal-agent-acceptance-20261020/backend/harness/personal-harness-final.result.json) |
| 个人相关四包补集 | 52顶层＋53子项，共105通过，4包exit0，0失败/跳过 | [原始结果](../../evidence/personal-agent-acceptance-20261020/backend/supplemental/personal-supplemental-final.result.json) |
| Media完整包 | 101顶层＋259子项，共360通过，含第二次600秒实际渲染 | [原始结果](../../evidence/personal-agent-acceptance-20261020/skip-supplements/media-final/final-media-full.result.json) |
| Go全部已选专项去重 | 769顶层＋1003子项，共1772通过，0失败/未补齐条件；按各自声明源组合，非一次全仓命令 | [精确矩阵](../../evidence/personal-agent-acceptance-20261020/effective-go-test-matrix.json) |
| Web / CLI / Node脚本 | 有效唯一2013 / 168 / 42通过；默认5项条件均有实际补测，重复运行不新增计数 | [前端汇总](../../evidence/personal-agent-acceptance-20261020/frontend/summary.json) |
| 浏览器与费用恢复 | 5流程通过，0失败/跳过/重试；320/390与单次结算已核 | [独立审阅](../../evidence/personal-agent-acceptance-20261020/review/final-frontend-fee-and-recovery-independent-review.json) |
| 类型 / 生产构建 / 后端构建 / 生成规范与CLI目录 | 全部通过；后端为go build ./...，不是go test ./... | [后端汇总](../../evidence/personal-agent-acceptance-20261020/backend/backend-acceptance-summary.json) |

表中Go各段有交叠，不能按行相加。完整Harness＋52为632顶层/716子项；与Media及其余补齐用例合并，再加入OpenAPI静态专项净新增26顶层/12子项，才是总矩阵769/1003。原14、50核心、PG34、Graphic3及Film原件旁证均不再额外累加。

完整Harness原日志最大相邻事件间隔为5406.213秒，Go包自报用时3042.785秒，具体间隔原因未确证；原测试进程及2h超时参数保持，最终正常退出。外层等待52的调度进程因墙钟到期退出时尚未启动补测，随后按同源原命令实际跑完52项；这次调度等待错误单列，不算业务测试失败。见[时间间隔与等待记录](../../evidence/personal-agent-acceptance-20261020/backend/watcher-initial-wait-timeout/diagnosis.json)。

后端最后3个自有容器已精确移除，57983释放；清理窗口43个其他容器的完整ID、运行状态和StartedAt逐项相同，4个生产profile路径未被写入。前端7个自有进程、测试PG与2个测试namespace已清，受保护监听与共享Temporal身份保持；原件/媒体/S3/runsc补齐环境也已清理。静态输入、原始RED、回执及只读依赖引用保留用于复验。见[后端清理](../../evidence/personal-agent-acceptance-20261020/backend/quote-cleanup-after.json)、[前端清理](../../evidence/personal-agent-acceptance-20261020/frontend/cleanup-result.json)及[机器总表](../../evidence/personal-agent-acceptance-20261020/verification-summary.json)。
