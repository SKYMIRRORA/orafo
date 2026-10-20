# CLI 完整覆盖后的媒体回归

本轮修复两项实际 FFmpeg 失败，并为四项封面 Canvas 测试补齐独立 Linux 运行环境。六项均已在完整 Go 基线中实际执行并通过；媒体包在补齐 Graphic 环境后整包重跑，358 项通过、0 失败、0 跳过。测试使用真实 FFmpeg、Chromium、固定字体、PostgreSQL 和 Temporal；供应商生成使用本地夹具。

本报告的后端验收范围固定为 2018 个文件，摘要 `9eed19d43116b9e83a70bf3a5c6ba6fc391c5b7309ac25e73ef2c3be73e449cb`。它与最初 2016 文件完整基线仅相差三个已审阅的工作流文件。长期回归期间其他会话新增的 Sandbox、Film 等实现单独记录差异，不能由本轮测试推断其运行安全或产品质量。完整文件索引和两份物理源、Linux native 源的核验见 [源码截止点](../../evidence/cli-media-regression-20261018/task-source-cutoff.json)。

## FFmpeg 修复

V5 图片运动的宽高会逐帧变化时，共享缩放后的 split/copy 路径在本机 FFmpeg 8.1.2 上失败。直接移除 copy 会使不同透明度分支共享可写像素，原先已有逐帧差异证据。

执行器现在直接比较接受计划中已核验的每帧整数宽高。尺寸变化的组使用原有逐 usage 缩放与透明度路径；尺寸固定的组继续共享缩放并复制独立像素。V5 持久化计划、摘要和像素规则的身份保持一致。动态尺寸组的代价是放弃这部分缩放共享。

原两项测试通过，21 个像素场景共 392 帧与独立参考逐字节一致。混合用例的 26 个视频帧和 51 个音频帧连同 PTS 的 framemd5 文件完全一致，实际最终 MP4 也成功生成。详见 [FFmpeg 证据](../../evidence/cli-media-regression-20261018/ffmpeg/verification.json)。

## 专用 Canvas 环境

`scripts/renderer-test-env.mjs` 创建测试专属 renderer 副本、Go runner 和 PostgreSQL，并记录容器身份、镜像 ID、源码快照及原始 Go JSONL。profile 仅在隔离镜像的测试目录生成。生产目录 `backend/renderer/renderer-profile.json` 不会创建或覆盖。

环境依赖本机已缓存的 renderer 发行镜像、Go 编译器镜像、PostgreSQL 镜像与 Go module cache。镜像实际 ID、浏览器及字体摘要记录在运行证据；模块准备阶段确实从 proxy.golang.org 下载过缺失的旧模块元数据，测试阶段才使用 `GOPROXY=off`。这不是裸仓离线安装全部依赖的承诺。凭据保存在忽略目录，公开证据不含数据库密码。

运行时实际版本为 Linux Go 1.26.5、FFmpeg 7.1.5、Node 24.16.0、Chromium 153.0.8010.12，另保留 Windows FFmpeg 8.1.2 的独立像素和整包证据。Graphic v1/v2 须各自通过真实 CLI profile 与原文件 SHA 核对并固定摘要，base profile 不能代替。完整环境命令、存储模式和锁规则见 [环境说明](renderer-test-env.md)。

```powershell
node scripts/renderer-test-env.mjs up
# 使用上一步返回的 manifest 绝对路径
node scripts/renderer-test-env.mjs snapshot --manifest <manifest.json>
node scripts/renderer-test-env.mjs native --manifest <manifest.json>
node scripts/renderer-test-env.mjs test --manifest <manifest.json> --label canvas --storage-profile local --require-canvas-four -- -p 1 ./internal/harness -run '^(TestInterviewCover.*|TestLongVideoCoverActualCanvas.*)$' -count=1 -parallel=1 -timeout 2h -json
node scripts/renderer-test-env.mjs test --manifest <manifest.json> --label full-go --storage-profile local --require-canvas-four -- -p 1 ./... -count=1 -parallel=1 -timeout 2h -json
node scripts/renderer-test-env.mjs down --manifest <manifest.json>
```

源码快照不会在测试运行时替换，重复运行需使用新 label。清理核验容器 owner/id，只移除本轮环境。

四项测试中，两项成功流程真实渲染采访封面及长视频横竖封面，另两项校验准入未知结果与排队取消，正确要求没有发生渲染。成功流程保留 PNG 解码、尺寸、并发原身份、只读回放、不重复渲染、改稿后拒用旧图和历史回执检查。新增逐文字层前景像素检查与无字/局部白块反例；该检查不等于 OCR，完整文案还需查看实际 PNG。

三张实际 PNG 均逐张查看，中文完整、没有乱码或裁切；完整基线产生的图片与已查看归档逐字节一致。证据见 [图片核验](../../evidence/cli-media-regression-20261018/canvas-visual-review.json)。两项旧目录测试同时改为核对当前权威 ID、版本、hash 完整集合，保留历史不可变版本和真实 mock HTTP 请求断言，没有把旧数量直接改成宽松下限。

## 本轮结果

`full-go-local` 完整执行 `-p 1 ./... -count=1 -parallel=1 -timeout 2h -json`，耗时 76 分 19.87 秒。原始结果为 3556 pass、6 fail、32 skip（含子测试），15 包通过、media 1 包失败、6 个包没有测试。四项 Canvas 与两项原 FFmpeg 测试在这次完整运行中全部实际通过。Harness 整包 940 pass，HTTP 整包 511 pass。

这六条新失败都来自 Graphic 环境漏配两版固定摘要，含三个顶层和三个子测试失败。修复独立环境后，`media-task-final` 在上述 2018 文件截止点完整重跑 media，99 顶层加 259 子项全部通过，0 fail、0 skip。保留最初完整运行的 exit 1 与全部失败事件；不把整包复验描述成一次全绿的 `./...` 调用。证据见 [原始完整运行](../../evidence/renderer-tests-20261018/20261018074139-253ceef7/full-go-local.result.json)、[摘要配置](../../evidence/renderer-tests-20261018/20261018074139-253ceef7/graphic-profiles.json)和[媒体完整复验](../../evidence/renderer-tests-20261018/20261018074139-253ceef7/media-task-final.result.json)。

后续补验均读取原始 JSONL，核对精确测试名、唯一 run/pass、进程退出码、源码快照与执行参数。结果按测试身份去重，完整验收矩阵为 **3586 pass、0 fail、10 条可选前提 skip**，其中顶层 1625、子项 1961 通过。这是完整基线加受影响整包复验及显式补跑组成的结果，不能描述成单次全绿命令。

| 后续实际执行 | 通过（含子项） | 失败 | 跳过 |
| --- | ---: | ---: | ---: |
| media 整包 | 358 | 0 | 0 |
| workflows 整包（含真实 185 秒排队） | 43 | 0 | 0 |
| S3 显式存储模式 | 14 | 0 | 0 |
| 品牌库本地原件损坏拒绝 | 1 | 0 | 0 |
| Series 实际视频重排、音频与重新导入 | 1 | 0 | 0 |
| 保存过的真实 UI JSON 原件 | 1 | 0 | 0 |
| HTTP 音频 / Graphic / 图片运动真实链路 | 17 | 0 | 0 |
| Canvas 与目录专项 | 7 | 0 | 0 |

工作流长排队实际耗时 191.35 秒，四个长活动占用执行槽时另两项仍保持运行，随后五项成功、一项排队取消。HTTP 补验为 11 个顶层和 6 个发布防护子项；包含真实 FFmpeg 中断、崩溃 spool 复用、600 秒大 WAV、无效计划拒绝、固定图文导出和重新编辑。Series 使用真实视频/音频重排与独立像素、PCM/频率断言。历史 UI 两个 JSON 与旧真实保存原件逐字节相同，未用合成投影替代。

首次把 15 项全部放进 S3 模式，实际为 14 pass / 1 fail / 0 skip，唯一失败是品牌库的本地原件损坏断言；S3 模式会合法从登记摘要匹配的远端原件恢复。该轮 exit 1 保留，未修改断言或生产恢复规则。后续正确拆为 14 项 S3 模式与品牌库 1 项 local 模式，各自 fresh 通过、0 skip。

| 最终宿主机与客户端检查 | 结果 |
| --- | --- |
| Node 支持测试 | 37 通过 |
| CLI | Windows 161 + Linux POSIX 2 + 实际 CLI/MCP 2，共 165 个不同测试通过 |
| 前端 | 80 文件、1361 项通过，standalone studio 通过 |
| renderer Node | 22 通过 |
| 类型 / 构建 / catalog / 独立打包 / Windows Go 构建 | 全部退出 0 |
| 目录 | 577 个操作、537 条路径、1695 个 schema；全部正式注册、0 supplement、0 未登记操作 |

最终 host 使用独立源码截止点：复制前共享源、私有副本、复制后共享源的 4413 个完整输入逐文件摘要一致；私有目录生成 catalog 后，473 个 host 源文件及完整 backend/docs/fixtures 在六项命令运行前、运行后和汇总时均相同。编译产物 tsbuildinfo 不作为源码。外部已安装依赖通过链接复用，仅核验 package.json 和 installed-lock 元数据稳定，不声称冻结了全部依赖文件字节。工作区包链接指向私有副本，没有回穿共享业务源码。

共享工程持续变化，曾使 catalog 摘要过期、Film 新规范编译未完成及 RunRow.step 类型未同步，所有失败轮次和真实漂移记录保留于 host-attempts。私有首次检查也发现 workspace 局部 ajv-formats 依赖布局缺失，失败保留，补链接后仍在同一冻结源上重新执行全部六项；没有改业务断言。本轮 host 通过仅适用于上述私有截止点，不扩大为之后全部共享 HEAD。独立包安装在仓库外临时目录执行，未发布；包摘要与实际压缩包一致。CLI/MCP 与 POSIX 真实测试的实现文件逐字节匹配私有截止点，只有生成目录在私有后端规范下重新生成。

## 明确未执行的可选测试

最初 32 条 skip 中已实际补验 22 条。仍有 10 条（6 顶层、4 子项），没有计为通过：

- 真实付费图片供应商测试 1 条。
- 指定授权 JPEG 原件测试 1 条。
- 真实 TTS 和 ASR 再生成测试 1 条。
- 精确 SHA 历史 MOV 相关 6 条，含四个版本子项。
- 硬编码重启其他旧 S3 容器的测试 1 条；没有为测试操作其他会话容器。

精确名字与原始 skip 原因在[机器校验结果](../../evidence/cli-media-regression-20261018/verification.json)的 remainingPrerequisiteSkips。需原件或付费服务的测试没有伪造输入、放宽断言或以 skip 冒充 pass。普通媒体工作进程 kill/restart 测试按实际日志执行，不与硬编码外部 S3 重启混为一谈。

## 证据与清理

最终[机器校验结果](../../evidence/cli-media-regression-20261018/verification.json)同时保留原始完整基线 exit 1、修复后整包通过、精确六项结果、去重矩阵、host 日志、源码差异和三张图片摘要。后端截止点之后的并行工作区差异在 source.parallelWorktreeDrift，currentParallelSandboxRuntimeValidated 明确为 false。

仅本轮四个 owner/id 匹配的容器已清理，源码、图片、原始日志、配置身份和证据保留；其他会话服务保持。没有付费模型调用、真实支付、发布或 Git 提交；生产 renderer profile 仍不存在。动态尺寸组按 usage 分别缩放，额外计算量已明确，未据本轮结果宣称性能无回退。
