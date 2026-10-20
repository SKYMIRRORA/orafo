# ORAFO 可搬迁发布源码

这是发布源码包，不是运行环境备份。`source/` 保存两份发布 manifest 合并后的明确文件清单；`portable-manifest.json` 记录每个文件的路径、字节数、SHA-256 和来源；`allowlist.txt` 可直接供代码交付检查使用。包中没有原工作区的绝对路径，也不依赖原 `.local` 或原工作区运行校验。

当前文案修订发布包对应后端 592 / 前端 900 条目，共 1491 个唯一路径和 39 项数据库迁移；2026 年 10 月 3 日完成打包。旧 G1 演练包（1440 个唯一路径、38 项迁移）另行保留。重复的 `backend/generated/api.d.ts` 必须两边字节相同。清单包含编译所需公共 UI 图片、渲染字体、测试源码及历史静态 handoff；**不包含用户业务媒体、数据库、`.env`、密钥、工作区 evidence、node_modules 或未发布的主树文件**。历史 handoff 不等于业务原件。

当前归档为 `.local/orafo-text-revision-source-package-v1.tar.gz`，大小 48,289,717 字节。归档 SHA-256 为 `91fbde632904fd1ac098335137f2a53890f23b73eaa27cac5eb8126977071d4c`，外部可信 manifest SHA-256 为 `0ae146ee74c76535fb9cbe98c0a250959950c3c74bc77a0bb985f2053cd959f8`。固定发布配置为 `config/release-source-text-revision.json`。本包对应已发布的手工文案修订，不包含开发中的 AI 提案流程。

## 校验与搬迁

1. 通过可信渠道保存本次输出的 `manifestSHA256` 和 `archiveSHA256`。清单的自校验不能代替外部可信 SHA。
2. 将 `.tar.gz` 搬到新位置；先核对归档 SHA，然后用系统 tar 解到一个新空目录。归档只有普通文件，无链接、绝对路径和 `..`。解压该工具自行创建并已核验的归档；不要把这些说明当作通用不可信归档解压器。
3. 用 Node.js 22 或更高版本执行；这个命令不需要 pnpm、Go、Docker、原候选目录或网络：

```text
node tools/package-release-source.mjs verify --package . --manifest-sha <外部保存的SHA256>
```

校验要求全部文件字节和清单一致，拒绝额外文件、缺失文件、目录链接、大小写别名和改动后的清单。校验还核对 SQL 迁移数量、合并后的 generated API 和显式 allowlist。不要先在包内安装依赖后再期待“无额外文件”检查通过；先校验，再另建构建 context。

## 固定构建配方与能力边界

- `recipes/Dockerfile.backend` 是本次已验证后端构建使用的原配方，不是主树中从 apt 重新安装 FFmpeg 的配方。`build-lock.json` 记录构建时核验的编译器与原运行时 image ID、依赖获取方式以及已发布产品 image ID。
- 在其他电脑上必须另行取得这些相同的受信任镜像，并核对 image ID 与标签指向。包本身不包含 Docker 镜像、Go/pnpm 下载缓存或操作系统包；它不承诺脱网构建。无法取得相同基础镜像时应明确重新认证工具链，不能把一次标签拉取当作固定身份。
- 后端构建 context 是 `source/`。在**已核对** build-lock 的基础镜像前提下，独立镜像构建可使用 `docker build --target product -f ../recipes/Dockerfile.backend -t <新隔离标签> .`。它会编译 API、worker、backup-assets；不会启动容器或自动迁移数据库。构建前可在新的干净 context 排除 `studio/tsconfig.tsbuildinfo`，这与原前端构建一致；源码包本身保留其 manifest 字节。
- 前端配方在 `source/deploy/Dockerfile.studio`，使用锁文件和 `studio/.deploy-previous-assets/active.json` 指向的静态资源。原 Dockerfile 的 FROM 是标签，`build-lock.json` 另记录该次构建日志实际解析的 Node/nginx registry digest；跨机器构建需确保标签解析到这些 digest，或在独立构建 context 中只将 FROM 固定为对应 digest 后复核。不要在此包中放入新用户媒体或发布环境凭据。
- 本工具只打包和校验，没有执行构建、测试全套、部署、迁移或推广。源文件相同不等于自动复用运行环境或灾备结论；镜像配置时间与构建证明元数据也可能变化。

## 创建包

`create` 接收一个无机器路径的发布配置和显式候选根。它先检查发布记录 SHA 与来源 manifest/count，再按 manifest 逐文件读入和核对，遇到重复目标不一致即拒绝。输出目录与同名归档必须不存在，且不能在输入来源目录内。失败保留新建目录供诊断，不删除任何输入。

```text
node scripts/package-release-source.mjs create --config release-config.json --source backend=<固定后端候选根> --source frontend=<固定前端候选根> --recipe backend-dockerfile=<固定Dockerfile> --release-result <已批准发布记录> --out <不存在的新目录>
```

它不会读取整个工作树，不会合并、覆盖或清理 `rebuild/backend` / `studio` / `packages` 中的用户或并行改动。需要回填主源码树时，应另行按 before-SHA 和经审查的三方合并方案执行。

## 后续发布如何复用

通用核心不写死文件数或迁移数。为下一正式发布派生一个新 `release-config.json`：使用最终后端与前端的 manifest SHA/count、已批准发布记录 SHA、实际 build-lock 与配方 SHA。`expectedUniqueFiles` 是两份 manifest 映射后的唯一路径数，不可简单相加；共享 generated contract 必须一致。保持旧配置和旧包不变，使用新输出目录，重复“打包 → 移动/解包 → 外部 SHA 校验”的演练。开发候选或尚未发布的数据库迁移不能混进现有发布包。
