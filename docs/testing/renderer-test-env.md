# 隔离 Canvas / PostgreSQL 回归环境

`scripts/renderer-test-env.mjs` 为真实 Go 集成测试建立四个独占 Linux 容器：运行器、PostgreSQL、Temporal 和 SeaweedFS。真实 Node Canvas、固定字体、Chromium 与 FFmpeg 都在运行器中执行；生产 `backend/renderer/renderer-profile.json` 不会被生成或覆盖。

## 前提

这份脚本面向本机已有依赖缓存的复验环境，不能从裸仓库自动取得全部 renderer 依赖。需要 Docker Desktop Linux engine、Node、Go，以及以下本地镜像：

- `orafo-graphic-release-union:20261011-v2`，提供 `/opt/orafo-renderer`、Node、Canvas、字体、Chromium、FFmpeg 和依赖清单。仓库没有包含这份镜像的全部字体/依赖构建材料。
- `golang:1.26`、`postgres:18.6-alpine`。
- `temporalio/admin-tools:1.31.0`、`chrislusf/seaweedfs:4.47`。

主机 `go env GOMODCACHE` 也必须已缓存冻结 `go.mod` 中固定版本的 `.info/.mod/.zip`。本轮准备阶段实际使用了 `https://proxy.golang.org` 补齐旧传递依赖的模块元数据；脚本配置为先查本地 file proxy、再查该 HTTPS fallback，不能称为完全离线构建。测试执行阶段使用 `GOPROXY=off`、`-mod=readonly`。每次环境把基础镜像的不可变 image ID、Go/FFmpeg 版本、renderer/font 摘要保存到自己的 manifest 和证据目录，不能只依赖可变 tag 比对环境。

Council、productdev 测试还会在自己的临时目录调用真实 Git。新的 `up` 仅在本轮派生镜像内检查 Git；缺失时通过该镜像的 apt 仓库安装 Git，不修改基础镜像或宿主。因此首次构建还可能需要 Debian/Ubuntu 软件仓库网络，安装日志保存在 `image-build.log`，包及其依赖成为新派生镜像身份的一部分。安装发生在 renderer profile 生成前。准备阶段生成 `git-runtime.json`，记录实际版本、包版本、可执行程序、git-core、模板及 ELF 动态依赖的逐文件 SHA256、权限和合并摘要；每次 Go 启动前重新核对。缺失或摘要变化直接拒绝派发 Go，不能靠跳过临时 Git 测试通过。旧环境缺 Git 时应保留 ENOENT 失败，结束当前运行后建立新环境并 fresh 重跑；不能在 active full 过程中补装并把前后结果当同一 runtime。

主机还需已安装语法检查器使用的 `typescript`、`postcss` 及其固定依赖 `nanoid`、`picocolors`、`source-map-js`。快照只读取这五个已安装包的明确运行文件，不运行 npm 安装、包脚本或复制整个 `node_modules`；未知的新增包依赖会使准备失败。实际包版本与全部复制文件摘要进入源码快照证据。

## 使用

在仓库根运行。`up` 输出私有 manifest 路径，后续命令始终使用它；以下 PowerShell 示例中的 `$testManifest` 替换为该路径。

```powershell
node scripts/renderer-test-env.mjs --help
node scripts/renderer-test-env.mjs up
$testManifest = '.local/renderer-tests-20261018/<环境ID>/manifest.json'
node scripts/renderer-test-env.mjs status --manifest $testManifest
```

准备过程在独占镜像的 `/opt/orafo-renderer-test` 生成 base/graphic v1/graphic v2/comic 各自 profile。v1、v2 目录分别配置，不能用一个 profile 冒充两个版本。容器使用非 root 用户。PG 随机绑定一个 loopback 端口；Temporal 和 S3 共用这台专属 PG 的网络命名空间，不发布主机端口。

生产媒体 Graphic V6 还要求每版目录对应的固定 profile 摘要。`up` 分别执行两版真实 CLI `--profile`，再核对各自 `renderer-profile.json` 原始字节 SHA256，写入 `ORAFO_GRAPHIC_RENDERER_PROFILE_DIGEST` 与 `ORAFO_GRAPHIC_RENDERER_V2_PROFILE_DIGEST`。摘要不是 base profile 摘要，两版不能互换。公开 `graphic-profiles.json` 记录实际版本、目录、摘要、字体/模块和容器身份；其它私有字段保留。

旧环境只配目录而漏配摘要时，媒体测试会在真正渲染前报“动态包装渲染器尚未配置固定目录与摘要”。等待当前回归完整收尾后可执行下面命令。它持同一环境锁并拒绝 activeRun，重新核验专属 runner/PG 身份及两版真实 profile，再原子补齐私有测试配置；原失败日志必须保留，之后使用新 label fresh 重跑媒体整包。该命令不会生成或修改任何生产 profile：

```powershell
node scripts/renderer-test-env.mjs graphic-profiles --manifest $testManifest
node scripts/renderer-test-env.mjs test --manifest $testManifest --label media-with-graphic-pins --storage-profile local -- -p 1 ./internal/media -count=1 -parallel=1 -timeout 2h -json
```

完整 backend 模块先复制到忽略目录，再迁入运行器的 Linux 原生文件系统。`.bin/.data/.env*`、缓存、私钥和构建产物不进入快照；`skills`、SQL、embed 及测试资源保留。快照保留仓库根布局，并额外精确复制十个真实根依赖：`VERSION`、`scripts/lib/release-display-cases.json`、`scripts/check-product-sources.mjs`，以及 `docs/design/2026-10-21-drama-agent-spec/contracts/` 下的 `common.schema.json`、`fixtures.json`、`operations.json`、`rework.json`、`roles.json`、`roles.schema.json`、`tasks.json`。该目录其它脚本、文档和任意新文件不会自动纳入；缺任何必需文件直接失败，不生成替代 fixture。语法检查脚本的五个 Node 包运行文件在这份私有仓库根的 `node_modules` 中，避免读取活目录的依赖。

新快照清单标记 `repository-root-v1`，所有文件按仓库相对路径（含 `backend/`）记录 SHA256 并共同生成一个摘要。`snapshot.directory` 仍指向 backend，`rootDirectory` 指向冻结仓库根；Go cwd 保持 backend。Linux native copy 复制同一冻结仓库根，按同一清单核对全部文件 SHA256、合并摘要与文件总数，根依赖和 Node 包同样参与校验。旧 backend-only manifest 仍能按原布局读取，但不能据此宣称已包含新根依赖；不能补写 active snapshot、原清单或旧失败结果。

Go module/cache 也迁入 Linux 原生目录，以避免 Windows bind mount 的 9P 元数据开销。依赖缓存身份由冻结快照 `go.mod` 与 `go.sum` 的 SHA256 决定，源冻结身份则覆盖上述全部输入。其他改动冻结后，执行下面命令生成新的完整快照，再开始最终回归：

```powershell
node scripts/renderer-test-env.mjs snapshot --manifest $testManifest
```

`test --storage-profile local|s3` 默认使用 `local`。本地模式从 Go 子进程环境删除 `ORAFO_TEST_S3`、全部 `ORAFO_S3_*`；两种模式均删除会重启其他容器的 `ORAFO_TEST_S3_RESTART`。私有配置中的 S3 凭据保留，切换模式不修改它们。模式在启动子进程时固定，并写入 `activeRun` 与结果文件的 `storageProfile`，不能在同一次运行中切换。显式 `s3` 模式缺少专用配置时直接失败，不能静默跳过契约。

这项隔离保留两种不同故障前提：本地权威源文件损坏必须被拒绝；S3 模式则能用哈希与大小完全匹配的远端原件恢复损坏的本地缓存。把全部测试强制放在 S3 模式会错误改变本地损坏测试的前提；不能因此放宽原损坏断言或生产恢复校验。本轮首次完整 Go 尝试确曾暴露这类配置串扰，原始两项失败和中断记录需保留，不能当作完整通过。

七项专项包括四项 Harness Canvas、两个目录契约和像素 oracle 负例：

```powershell
node scripts/renderer-test-env.mjs test --manifest $testManifest --label canvas-catalog --storage-profile local --require-canvas-four -- -p 1 ./internal/harness -run '^(TestInterviewCover.*|TestLongVideoCoverActualCanvas.*|TestActualCanvasTextOracleRejectsMissingTitleDespiteColorfulSource|TestAuthorSkillCatalogPGAllVersionsFamiliesAndOriginalGuards|TestBuiltinDraftPGExplicitRevisionKeepsOriginalRequest)$' -count=1 -parallel=1 -timeout 30m -json
```

最终完整 Go 回归使用单一 Go 进程，避免多个 FFmpeg、编译器及数据库 fixture 互相争用。Harness 整包可能超过十分钟，因此显式使用两小时超时：

```powershell
node scripts/renderer-test-env.mjs test --manifest $testManifest --label full-go-local --storage-profile local --require-canvas-four -- -p 1 ./... -count=1 -parallel=1 -timeout 2h -json
```

本地全量中的 S3 专用 skip 必须单独列出，再使用显式 S3 模式运行对象存储契约、HTTP 缓存恢复、大文件上传，以及共用 S3 upload fixture 的导入/集合/MCP 测试。覆盖数量以实际冻结源码和 JSON 回执为准；这组规则不授权独立的持久卷重启专项。品牌库用例包含“损坏本地权威原件后必须拒绝发布”的断言，独立使用 `local` 模式：

```powershell
$s3Pattern = '^(TestSeaweed(ImmutableRangeSignedExpiryAndCORS|MultipartCompleteRetryAbortAndPresignedPut|AssetCacheRecoveryAndAuthorization)|TestResumable.*|TestAssetCollectionsManagementHTTPReadOnlyRecovery|TestMCPReadUploadInspectionDoesNotReconcileAndRetainsHTTPRecovery|TestImportBatch.*)$'
node scripts/renderer-test-env.mjs test --manifest $testManifest --label s3-expanded-fixed-profile --storage-profile s3 -- -p 1 ./internal/objectstore ./internal/httpapi -run $s3Pattern -count=1 -parallel=1 -timeout 2h -json
node scripts/renderer-test-env.mjs test --manifest $testManifest --label brand-kit-local-authority --storage-profile local -- -p 1 ./internal/httpapi -run '^TestBrandKitsHTTPFixedVersionsGeometryArchiveAndProof$' -count=1 -parallel=1 -timeout 2h -json
node --test scripts/renderer-test-env.test.mjs
```

本轮原 `s3-expanded` 实际为 14 pass、1 fail、0 skip，退出码 1；原始 [结果](../../evidence/renderer-tests-20261018/20261018074139-253ceef7/s3-expanded.result.json) 和 [JSONL](../../evidence/renderer-tests-20261018/20261018074139-253ceef7/s3-expanded.go-test.jsonl) 保留。唯一测试失败是品牌库 `brand_kit_test.go:222` 的 `physical source corruption accepted`：该用例将已上传 PNG 的本地文件改为损坏字节，而 S3 模式按登记 SHA256 和大小从完整远端原件修复缓存，发布因而合法成功。本地全量中该项已经通过，但仍须用上面的新 label 独立 fresh 补跑。最终分别核对 14 项 S3 和 1 项本地结果，不能把原失败轮写成通过，也不能称 15 项都通过了 S3 模式。业务恢复校验与原损坏断言均保持。

每次运行使用新 label。重复 label 会在 Go 派发前拒绝。所有修改 manifest 的命令都持有原子文件锁；`up` 在独占创建环境目录后立即取得同一把锁，覆盖子目录、manifest/private 配置、native/Graphic/Temporal/S3 装配，直到最终 `ready` 写入和完成消息返回。装配期间保持非 ready 状态；成功和失败都在 `finally` 释放锁。运行期间锁覆盖整个 Go 进程，竞争命令明确失败。`status` 只读。manifest 本身采用同目录临时文件及 rename 原子更新。纯本地测试以注入装配函数和真实独立 Node 进程验证 preparing、assembling、ready 尚未返回三个阶段的争锁拒绝，以及成功/失败后的释放，不会启动或重建测试容器。

## 结果与证据

每个环境的可分享证据位于 `evidence/renderer-tests-20261018/<环境ID>/`，随机凭据只存于 Git 忽略的 `.local/renderer-tests-20261018/<环境ID>/environment/`。不要复制或提交私有目录、DSN 或私有配置。

- `<label>.go-test.jsonl` 保存脱敏 Go JSON 事件，`<label>.stderr.log` 保存脱敏 stderr，`<label>.result.json` 保存进程退出码、有效退出码和测试/包统计。顶层测试与子测试分开统计；总 test 数包含子测试，不能把两者再次相加。无测试文件的包单独列出。
- `--require-canvas-four` 强制 `-count=1`，只承认 `orafo/internal/harness` 中四个精确测试名的实际 `pass` 事件。任何缺失、skip 或 fail 都使有效退出码失败，即使 Go 退出 0；构建失败也不算测试通过或跳过。
- 四项目标中两个成功流程真实渲染 PNG；另两个分别检验 unknown/原子失败与排队取消，要求不调用渲染。PNG 前景 oracle 验证原始文字层边界内指定颜色及足迹分布，并拒绝多色背景、框外字和小白块；它不进行 OCR，也不证明每个字符的语义识别。
- `interview/` 与 `long-video/` 保存采访封面、长视频横竖封面、原帧/裁片和输入文字/前景足迹 JSON，供人工实看。
- `renderer-profile.json`、`source-native-verification.json`、`module-proxy-index.json` 记录环境和源码证据。源快照清单也逐文件记录摘要。
- `storage-probe-*.json/log` 来自生产 `objectstore` 实现的真实 signed Ensure、不可变 PutFile、HEAD、Materialize 精确字节、覆盖 412、DELETE 预检。只收到匿名 HTTP 403 不能判断存储可写。
- `runner-defensive-verification.json` 与 `lock-contention-verification.json` 保存重复 label、非 fresh 运行及锁竞争拒绝证据。

S3 为独占小型测试配置：`master.volume_growth.copy_1=1`、128 个 volume 槽位、单卷 64MiB。原默认 grow7 与 max5 会令新 bucket 没有可写卷，这种失败属于环境容量错误，不应放宽业务不可变条件。确需重建本轮测试 S3 时，以下命令先核验 owner/id、归档脱敏日志，再重建并执行 signed preflight；会清除该独占容器内的测试对象，运行中不允许操作：

```powershell
node scripts/renderer-test-env.mjs storage --manifest $testManifest --recreate
node scripts/renderer-test-env.mjs verify-lock --manifest $testManifest
```

## 覆盖边界与清理

本环境具备真实 PG、Temporal、S3、Canvas/graphic v1/v2/comic、FFmpeg、`ORAFO_AUDIO_DELIVERY_REAL=1` 和 `ORAFO_MEDIA_DURATION_REAL=1`；S3 只注入显式 `s3` 测试运行。本地全量与 S3 专项分别汇报。仍应逐条报告实际 JSON 中的 skip：付费 live image provider 门禁、需要保存的历史 UI fixture，以及特殊重启门禁不能凭环境已建立而算通过。普通 renderer run 不启用 `ORAFO_TEST_S3_RESTART`；独立持久卷重启专项须另行绑定完整容器 ID、owner/id 标签、持久卷及固定回环端口，并在重启前后核对身份和原件。普通 Temporal worker replacement 与媒体工作进程 kill/restart 应按各测试实际执行的分支和原始日志判断，不能由一个可选环境变量推断所有进程恢复测试均已运行或均未运行。

检查完成且确认无需再查看图片后清理：

```powershell
node scripts/renderer-test-env.mjs down --manifest $testManifest
```

`down` 仅删除 manifest 中 owner/id 匹配的四个容器，保留日志、源码快照和本轮镜像供追溯。不会停止共享端口上的服务，不会删除其他容器、镜像、卷或用户项目。凭据与 `.local` 源快照仍属本机私有资料，证据归档后可按明确的本轮环境目录单独清理。
