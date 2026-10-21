# 个人智能体六项遗留失败修复与完整复验

后续记录：原14项条件跳过已在[2026-10-20复验](2026-10-20-personal-agent-acceptance.md)逐项补齐，并继续按新的固定源码完整验收。下文保留10月18日当时的范围、数量与条件，不能替代后来版本的结果。

2026-10-18。用户要求处理上一轮六项失败，再完整验收。本轮不复用此前通过结果。六项对应修正在共享工程中已落地，本轮复核校验强度并独立重新执行；验收中发现的编译、按钮事件和私人任务游标问题也已修正。

**本轮已完成。原六项全部实际通过，零跳过；完整回归及其修复复验无未解决失败。** 按 `(package, test)` 去重后的后端为 **1653 顶层 + 1972 子项通过，0 未解决失败，10 顶层 + 4 子项条件跳过**。前端全套测试、类型、构建与五个浏览器流程通过，专用服务及容器已清理。

验收采用完整模块基线、最终 Harness 整包和精确规范/存储增量组合。原始全模块运行 exit1 的两项 Film 测试及一项生成规范失败完整保留，各有后续实际通过证据；**没有一次 `go test ./...` 全绿的结论，也不覆盖共享工程此后新增的功能**。逐项结果及源码身份见[机器汇总](../../evidence/personal-agent-reacceptance-20261018/verification-summary.json)。

## 原六项如何修复

| 原失败 | 修正与保留的校验 | 新执行结果 |
| --- | --- | --- |
| `TestAuthorSkillCatalogPGAllVersionsFamiliesAndOriginalGuards` | 移除过期总数 112；核对当前 registry 完整身份集合、每个 family 精确版本数、跨页去重与遗漏；保留 107 历史版本、103 项目 family 夹具及原准入守卫 | 初始专项、首轮完整 Go、最终快照预检均通过 |
| `TestBuiltinDraftPGExplicitRevisionKeepsOriginalRequest` | 移除过期版本数 3；核对全部明确版本/hash、游标、原 `1.0.0` 固定历史 hash、原安装/依赖锁及两次真实本机 HTTP | 同上 |
| 三项 `TestInterviewCover…` | 独立 Linux Node Canvas、固定字体/profile；保留真实合成、并发准入/回执、事务失败和取消；故障与取消用例要求零渲染 | 三项均通过 |
| `TestLongVideoCoverActualCanvasOriginalProductionIndependentRatiosAndImmutableFrames` | 同一真实 renderer 生成横竖两尺寸；保留源帧、裁剪、逐层文字像素、不可变 hash 与改稿后旧图拒审 | 通过 |

原六项加文字像素反例首次新专项 **7/7，0 失败、0 跳过**。原六项在完整 Go 基线及最终组合 Harness 中也全部实际通过。四个 Canvas 精确测试名必须出现实际 `pass`，配置缺失仍失败。反例拒绝无文字、仅彩色来源、小白块或单字大小白块，不能只凭输入包含标题判通过。

两项成功渲染测试共生成三张封面，中文已实看，无缺字方框和遮挡；故障/取消两项正确要求零渲染。像素检查不等于 OCR，这些是合成技术夹具。

## 验收过程中修正的问题

- 首轮完整 Go 暴露三个额外 Graphic 用例缺少固定动态包装渲染器目录/hash。使用官方 `graphic-profiles` 为独立容器生成 V1/V2 固定 pin，未改生产 renderer profile。三项实际渲染预检及随后完整模块内执行全部通过，包括字体、淡入/预览和同轨包装。另实看四张真实 MP4 解码帧，中文完整；原生渲染/像素断言与辅助截图分别记录。
- 长片新增导入缺少原生 Node 直跑需要的 `.ts` 扩展；`film.ts` 两处已补齐。`mapping.ts` 缺少 `parseFilmContinuity` 导入由其开发会话修正。
- 新检查入口令 `openPersonal(inspection?: boolean)` 被直接接到事件/零参数 prop，MouseEvent 可能被当成检查意图。普通打开/展开改成零参数包装，检查仅认 `inspection === true`；浏览器实际验证普通展开仍在“对话”且零次 sandbox POST。
- 新分页先对 raw 行截页，再过滤私人/受限 Run，游标会泄露被隐藏 UUID/时间。现在关闭每批数据库 rows 后复用原全部可见性检查，只按可见 Run 计页/生成游标；保持原 scope 绑定和 keyset，逐批/逐行支持取消。加入跨 owner、普通跨 actor、同 owner child、全隐藏历史、245 可见行稳定分页及单连接测试。四个精确分页用例在安全增量及最终完整 Harness 中均实际通过，含真实 PG/HTTP 与取消检查。

另有一项**共享检查任务的会话标识增量**已修复：个人对话触发的共享 inspection child 复制了私人 conversation UUID，项目成员可从 sessionId 读到该标识；私人正文、记忆及父 Run ID 没有返回。新任务存自己的 child ID，公开投影也保护重放前的旧记录。旧、新 worker 仅在原 parent/tool/owner/scope 和真实父会话完全吻合时兼容重放，原审计 request 字节与 hash 保持不变。

独立副本先实际复现回归失败，修复后精确用例通过；22 顶层与 24 子项共 **46 项通过、0 失败、0 跳过**，87.189 秒。跨成员真实 HTTP 检查三阶段、八个共享读取面及五个私有读取面，报告是实际 JSON、接触表是可解码 PNG，events/inputs 非空；原 Run 的 owner 仍可读，九类错误来源/作用域/session 均拒绝。MaxConns=1 下并发重放只保留一个 child 和一次 dispatch。Sandbox 不创建 runtime_attempts，因此空 attempts 不用于证明供应商 attempt 内容保密。当前完整 Go 的 2057 文件输入保持不变，安全 delta 为三处生产代码加一份回归测试，单独记录，不声称完整基线包含后来修复。

全模块固定基线还暴露两项**长片连续性测试契约错误**。实际 H3 视频请求是 `content[0].text` 与 `role=first_frame` 的 `image_url`，测试误读顶层旧字段；其它反例又被更早的图片引用/通用控制校验阻断，或将精确 `FILM_CONTINUITY_INVALID` 的 `blocked` 误判为失败。旧数据反例原先尝试写入领域不允许的 nil 字段，也改为合法创建旧式 shot 再关联 typed subject。主仓另一开发会话已修正这些契约，本轮不覆盖后续功能，独立移植最小测试差分重新验证。真实原始三顶层复现为 1 过/2 失败；修正后 3 顶层/5 子项均通过，无生产代码变化。所有入场拒绝例继续精确检查 error code、零 Run/Attempt/provider；已受理的原 Run 在派发时正确 blocked、零 Attempt/provider。成功视频精确检查全部上下文 marker 和原始 PNG。

为覆盖后加的生产隐私修复，最终将上述四文件安全差分与单文件 Film 测试差分合并，完整重跑 Harness 包，真实 Canvas 四项全部通过。其它包的 Go 源码不变，沿用全模块基线结果；只将原规范失败一项换用下段静态增量的实际通过，其余 37 顶层/12 子项是独立邻接证据，不相加。HTTP 原 package fail 作为历史已解决事件保留，不伪造该包单次通过。不会把原始两项 Film 和一项规范失败改写成一次 `./...` 全绿。

全模块还查出 **OpenAPI 生成文件漂移**：e6df 冻结时的 `backend/openapi.json` 遗漏 `FilmContinuityRunV1` 及 Run 读取投影，`TestOpenAPIGenerationDeterministicAndCurrent` 真实失败。此前 CLI 的 regenerate/check 是相对保存的规范通过，不能替代 Go 生成器一致性检查。从最终五文件组合建立独立副本，只重生成规范与 CLI 派生目录：8 个精确 JSON 指针变化，1694→1695 schemas，577 操作/537 路径不变。生成器未修改，重复生成字节一致；38 顶层/50 含子项静态 OpenAPI/MCP 测试实际通过、0 跳过，Node 34 和 CLI 161 项通过，保留 CLI 原四项条件跳过。主仓已有 1696 schemas 及后续 Film 增强，本轮保留，不覆写。

## 最终受验输入

验收期间共享工程持续新增 Sandbox、长片连续性及资产约束，影响通用准入、Attempt、产物和数据库触发器。采用不可变副本，API、CLI、web 和全模块 Go 先绑定同一后端基线。后加的五文件差分由组合 Harness 整包独立验证，前端截图不冒充包含后来 Go 补丁；主工程之后的其它修改不混入此轮结论。

| 身份 | 固定值 |
| --- | --- |
| 初始固定基线源码集合 | 3106 输入，`4e654cf3e1098f0ace6559cc2ca5dbadd31a5c35e01cdaa0d95c1f0d3d37863b` |
| 全模块 Go 基线后端 | 2057 文件，`430ca1ed2c72096cf0f7a7ee0dddebe6b7ec86dd48e111b3e6b6bc57c8002d59` |
| 原生 Go snapshot | `e6df7b318911a7984762e63cf6020cb01e3fe7aed9fa640bdaf44e4440791683`；逐文件与上项完全一致 |
| 最终组合 Harness snapshot | 2058 文件，`d5af749e4f6d542a937a830e2f26be84f5c984dd5352e2ffa70c6aa0002a042c`；仅五个 Harness 文件差分，其余 2053 原文件同 hash，1532 个非 Harness 文件完全不变 |
| 规范修正后的最终输入 | 3107 文件，canonical `06e8af97ba5986e37d9341b69ca5291bb9300cfaf41300526e03fa6cff98f06f`；后端 2058 文件 canonical `5a6618d537038f04a2a27463fd7aea5e3a90bd3f6fbdbf115165fe3b78c7e581`。相对 e6 基线共六个后端文件差分及派生 CLI catalog；相对组合输入只变规范 JSON 与 catalog，不再改 Go 代码 |
| 最终生成规范 / CLI | spec SHA `5028ac12b212ab5e7a3dad394f73600b9f411b2f754c4f3b1f6765986a2bf104`；577 操作、537 路径、1695 schemas；四次 regenerate/check 一致 |
| web 固定输入 | 388 文件，`64392d63cca77c1e29f739b98bc1b59753a9555ea621616878c5039958317bff`，构建前后无变化 |
| 受验 web index | `eae6818e6f02b44d33896c002a3c3b4d5df3252b4c408c056e8eb5acff91194e` |
| 全模块基线容器环境 | `20261018093600-63eaf274`；PG loopback 63407，独立 PG/Temporal/S3/runner；Go 1.26.5/Linux |

CLI 生成目录是允许变化的派生产物，变更已单列。Node 依赖复用现有 node_modules；本轮没有调用商业模型。

## 本轮执行矩阵

| 检查 | 实际结果 |
| --- | --- |
| 首次六失败 + 像素反例 | 7 顶层通过、0 失败、0 跳过 |
| 首轮完整 Go（2018 文件旧快照） | 已执行结束，1605 顶层通过、3 失败、23 条件跳过；3 项都是上述 Graphic 配置前提。原六项全部通过。保留 exit1 原始结果，不改写为成功 |
| 最终同源渲染预检 | 10 顶层 + 3 子项通过，0 失败、0 跳过；包含 Graphic 三项、原六项、四 Canvas 与像素反例 |
| 固定基线完整 Go | **已执行完毕，原始 exit1**；09:43:06.860→11:20:46.110 UTC，97 分 39.25 秒；`-p 1 ./... -count=1 -parallel=1 -timeout 3h -json`。1645 顶层通过/3 失败/14 跳过，1969 子项通过/2 失败/4 跳过；15 包实际通过/2 包失败/7 包无测试。失败仅上述两项 Film 及一项规范，子项失败归属 Film；四 Canvas 全部实际通过 |
| 最终组合源码完整 Harness | **已完整通过**；10:21:58→11:01:38 UTC，523 顶层 + 442 子项 = 965 通过、0 失败、1 授权 JPEG 条件跳过。524 顶层身份无遗漏/重复，四 Canvas、原六项、26 项继承必测与新增 P2 隐私用例全部实际通过；源码 d5af 固定、独立环境 `20261018101415-a93afd98`、PG65468 |
| OpenAPI / CLI 生成产物增量 | 已通过；独立真实红 1 fail/0 skip 后生成修正，Go 38 顶层/50 含子项全过、0 skip（Windows Go 1.26.4，纯静态、无 PG/供应商）；Node 34、CLI 161 全过，CLI 原 4 条件 skip；无 TS/UI 源变化，不重复已有 build/browser |
| 完整 Go 必测门禁 | **61/61 实际通过、零跳过**，55 顶层 + 6 音频子项逐名核验。含 185 秒长队列、Series 实际视频、Audio、PictureMotion 与 Graphic HTTP；Canvas 像素反例、新会话隐私与新增 Film 子项另核实际通过 |
| 会话标识局部安全 delta | 原 producer 的真实回归先失败；修复后精确用例与 22 顶层/24 子项相邻合同全部实际通过，0 失败、0 跳过。固定 snapshot `abd5ffe5e7ca5b7ba5bb00d13e109ba550d701667817c804df8a6830672e6d09`，2058 文件；不修改在途完整回归输入 |
| 独立存储专项 | **14 项 S3 + 1 项 fresh local BrandKit，15 个精确顶层身份全部实际通过，零失败/跳过**，均为 e6df 同源。最初全设 S3 得 14 通过/1 失败，健康远端正确修复了 BrandKit 故意损坏的本地缓存；保留该红，按本地权威故障注入前提重跑，不修改生产恢复、hash/size 或 oracle |
| 最终去重后端矩阵 | **1653 顶层 + 1972 子项 = 3625 通过，0 未解决失败，10 顶层 + 4 子项条件跳过**。16 包有实际整包 PASS；HTTP 另记历史 package FAIL 已由唯一规范失败项复验解决，不伪造整包单次 PASS。7 个无测试包另列，不算测试跳过；不累加重复运行 |
| 固定输入 `npm test` | 通过；Node 34、CLI 161、web 78 文件 1325 项与 standalone。CLI 4 项条件跳过另列 |
| 类型 / 生产构建 | 同一不可变输入全部通过 |
| CLI 目录 | 初始基线 1694 schemas 的 regenerate/check 通过；其后 Go 生成器发现漂移，已用上述新生成 1695 schemas 重跑目录与 Node/CLI 全套，不以初始通过替代该修正 |
| 固定输入五浏览器流程 | **5/5，0 跳过、0 重试，83.783 秒**；与新 API/worker 同后端源，14 张新截图 |

浏览器覆盖无项目多轮工具续聊和刷新、记忆更正/停启/遗忘与退出记忆模式、自然记忆先审阅、原文本任务暂停继续和停止、图片先审阅再生成。图片在途暂停后继续同一 child，仅一次图片 HTTP 和一张未采用候选，实际文件 200 且可解码。390/320 触控与草稿保留已检查；普通展开不会误发检查。

真实队列门禁占用四个 activity slot，持有 **192.894 秒**，两项排队任务释放前零 attempt；最终五成功、一取消且取消项零 attempt，真实 PG/Temporal，五次夹具 provider 调用。音频 6 顶层/6 子项、PictureMotion 四项、Graphic HTTP 与三个媒体渲染用例均实际通过，原始事件保留。

CLI 四项跳过为两项 POSIX 平台用例和两项显式启用的 CLI/MCP 端到端套件。Go 剩余 14 个条件跳过的精确名字/原因在去重矩阵中保留，分组如下；不计为通过。新 Sandbox 的真实 OS 隔离和长片创作品质不由上述个人五流程证明。

| 未执行前提 | 顶层 / 子项 |
| --- | --- |
| 原始 UI 保存快照及被拒 render plan | 1 / 0 |
| 授权原 JPEG | 1 / 0 |
| 精确原 MOV 夹具 | 2 / 4 |
| 收费图片及真实配音/ASR | 2 / 0 |
| 显式 600 秒 Film 交付专项 | 1 / 0 |
| 已验证 Linux runsc profile | 2 / 0 |
| 硬编码其它容器的 S3 重启 | 1 / 0 |

## 清理与证据

两轮前端服务均已核对准确进程路径/PID 和容器 ID 后清理。最终 API/worker/mock/Vite 四进程与 PG55440 已移除，10 个 Run 为 9 成功/1 取消、在途 0；10 个保护端口 PID 不变。首轮后端四容器已清理；安全 delta 三个容器已按 owner/ID 移除，PG56397 释放、23 个保护容器与 15 条关键监听记录不变。组合 Harness 环境 a93 三容器也已官方移除、PG65468 释放，22 个保护容器及 35 条原监听不变；同期另一会话新增 API8797 单独记录。

最终基线环境 936 的四个准确 owner/ID 已官方移除，PG63407 释放；清理前后其它容器消失零。音频 alias 仅写自有四容器共享 HostsPath，清理前已恢复原始字节/hash `8dfecba1288f3f7f0d2b43446b7f0b40ea9496b4a2a775dffa37c2b20331bb01`，宿主 hosts 未改。2057 原生源的最终逐文件摘要仍完全一致，生产四处 renderer profile 状态未变。全程未提交 Git。

规范增量没有新建服务或容器。自动审批以 `blocked by policy` 拒绝删除其两条临时 node_modules junction 的命令，动作未执行；链接保留供复验，现有依赖目标目录未改动，未换工具绕过。拒绝回执及留存范围见[清理记录](../../evidence/personal-agent-reacceptance-20261018/contract-delta/cleanup-result.json)。

- [原请求与基线](../../evidence/personal-agent-reacceptance-20261018/request-baseline.json)
- [最终机器汇总](../../evidence/personal-agent-reacceptance-20261018/verification-summary.json)
- [完整后端汇总](../../evidence/personal-agent-reacceptance-20261018/backend/backend-acceptance-summary.json)
- [去重逐项结果与精确跳过理由](../../evidence/personal-agent-reacceptance-20261018/backend/final-package-matrix.json)
- [根代理独立计数与门禁核对](../../evidence/personal-agent-reacceptance-20261018/review/root-final-ledger-verification.json)
- [最终聚合策略独立审计](../../evidence/personal-agent-reacceptance-20261018/review/final-aggregation-policy-readonly-review.json)
- [最终清理独立实测](../../evidence/personal-agent-reacceptance-20261018/review/final-aggregation-cleanup-actual-check.json)
- [14 项 S3 实际结果](../../evidence/personal-agent-reacceptance-20261018/backend/s3/remote14-structured-result.json)
- [BrandKit 本地损坏实际结果](../../evidence/personal-agent-reacceptance-20261018/backend/s3/brand-local-structured-result.json)
- [不兼容全远端前提失败历史](../../evidence/personal-agent-reacceptance-20261018/backend/s3-incompatible-premise/s3-contracts.result.json)
- [最终基线容器清理回执](../../evidence/personal-agent-reacceptance-20261018/backend/current-full-go/cleanup-after.json)
- [真实 MP4 解码帧实看记录](../../evidence/personal-agent-reacceptance-20261018/review/root-graphic-video-frame-visual-check.json)
- [六失败首次新专项](../../evidence/personal-agent-reacceptance-20261018/backend/six-failures/six-failures-and-pixel-oracle.result.json)
- [最终后端与 API 同源核对](../../evidence/personal-agent-reacceptance-20261018/backend/current-source-alignment.json)
- [固定输入完整前端验收](../../evidence/personal-agent-reacceptance-20261018/frontend-current/manifest.json)
- [固定输入前端清理](../../evidence/personal-agent-reacceptance-20261018/frontend-current/cleanup-result.json)
- [分页隐私修复、范围与实际单元结果](../../evidence/personal-agent-reacceptance-20261018/review/run-list-privacy-fix.json)
- [当前完整回归前置独立审查](../../evidence/personal-agent-reacceptance-20261018/review/current-full-preflight-review.json)
- [61 项必须实际通过清单](../../evidence/personal-agent-reacceptance-20261018/backend/current-full-mandatory.expected.json)
- [会话标识安全增量与真实红绿结果](../../evidence/personal-agent-reacceptance-20261018/sandbox-session-delta/summary.json)
- [安全增量独立只读审查](../../evidence/personal-agent-reacceptance-20261018/review/sandbox-session-delta-readonly-review.json)
- [安全增量环境精确清理](../../evidence/personal-agent-reacceptance-20261018/sandbox-session-delta/cleanup-result.json)
- [最终完整 Harness、Film 红绿与清理](../../evidence/personal-agent-reacceptance-20261018/film-continuity-delta/summary.json)
- [最终组合输入及实际结果独立复核](../../evidence/personal-agent-reacceptance-20261018/review/combined-harness-input-readonly-review.json)
- [生成规范 / CLI 增量与真实红绿](../../evidence/personal-agent-reacceptance-20261018/contract-delta/summary.json)
- [规范增量 43 份产物根校验](../../evidence/personal-agent-reacceptance-20261018/review/root-contract-artifact-hash-verification.json)

复现说明见 [独立 renderer 环境](renderer-test-env.md) 和 [个人浏览器执行链](personal-agent-e2e.md)。所有结果绑定上述固定输入与产物；完整回归、必要修复复验及专用环境清理均已结束。
