# R-1026-01 CodeGraph 两机安装

## 任务与分工

| 字段 | 现行记录 |
| --- | --- |
| 需求编号、现行要求来源 | R-1026-01，本次聊天的用户直接要求 |
| 任务目标与完成标准 | 在本机和 `qianye@10.88.0.6` 安装用户指定的 CodeGraph，核对两机版本、Codex 接入、原配置保留和 MCP 握手/工具发现 |
| 系统位置与实际接入 R-1023-04 | 开发环境安装，不新增产品功能。直接使用者为两机开发工具；上游为指定 GitHub 正式发布包，下游为 Codex 的本地 MCP。复用各机 npm、Codex 用户配置，CLI/MCP 负责本地代码图检索；真实项目索引与业务验收单列 |
| 未授权 / 未验收范围 | 不改其他开发工具，不初始化真实 ORAFO 索引，不改共享服务、数据库、模型调用或原费用/采用/unknown 权限；当前 Codex 会话重新载入与真实工程查询未验 |
| 负责人、机器、开发工具 | 根 Codex 负责本机与最终集成；远端子代理仅安装/验证 `qianye@10.88.0.6`；文档子代理仅编辑独立最新工作树 |
| 更新时间 | 2026-10-26，Asia/Singapore；两机系统时区不同，不直接沿用远端日志日期 |
| 轮流 / 已明确分工的并行模式 | 本次安装与文档分工并行，集中记录及 Git 由根串行负责 |
| 当前分支、基线提交 | 独立集成工作树 `C:/Users/qianye/.codex/worktrees/codegraph-install/orafo`，detached HEAD，基线=`81ee1f20`，来自本次 fetch 的 `origin/master`；根只集成本任务记录，普通推送最新主线，不切换原工作区分支 |
| 当前主仓与历史远程 | `origin=https://github.com/SKYMIRRORA/orafo.git`；不向 Gitee 推送，不新建历史远程 |
| 分支上游与默认推送目标 | 集成树 detached，无上游；唯一明确目标为 GitHub `origin/master`，普通推送拒绝非快进，不强推 |
| 允许修改的文件 / 模块 | 本交接、台账、README、AGENTS、CLAUDE、现有工程协作进度说明、cerebrum 偏好、STATUS 及生成投影；个人配置/包/证据仅留各机 |
| 原目录保护 | 原 `C:/Users/qianye/Documents/ChatGPT/orafo` 起始 HEAD=`2041f1a5`，有 46 项 tracked 改动，落后当时最新主线 283 提交；不在原目录强行快进、覆盖、暂存或合收他人改动 |

## 关键对话上下文

来源为本次可见聊天，以下仅是本需求的原文节选与操作摘要，不代表其他聊天全文。

> https://github.com/colbymchenry/codegraph.git 本机和qianye@10.88.0.6上都装下这个skill

用户明确授权两机安装。只读核查发现该仓库没有独立 `SKILL.md`，实际为 CLI 与 MCP；因此采用上游正式安装方式，不虚构可由 skill-installer 复制的技能目录。上游正式版 `1.6.2` 的 npm `gitHead` 与 `v1.6.2` 标签一致，为 `6560052a6f856855d3f71eee838fd66ccfa4285d`；当前 main 的 `69af19ac` 不当本轮发布来源。

代理落实方式为仅配置 Codex 全局接入，先备份现有配置、关闭可选遥测，并用绝对运行程序与入口路径避免 Windows PATH/`.cmd` 依赖。安装不是工程索引授权；没有 `.codegraph/` 的工程按新加载的 CodeGraph 规则跳过该工具，索引由用户决定。

## 当前进展与证据

进度为有边界。两机均已安装，并按各机最终 Codex 配置完成 MCP 握手与工具发现。验证只用独立临时微型项目，不是对真实 ORAFO 建索引或查询的验收。

安装命令为 `npm install -g @colbymchenry/codegraph@1.6.2 --registry=https://registry.npmjs.org`，首次运行设 `CODEGRAPH_TELEMETRY=0`，再执行 `codegraph telemetry off` 和 `codegraph install --target=codex --location=global --yes`。安装仅写各机 Codex 配置和全局 AGENTS 标记段；正式记录不保存两机配置正文或秘密。

| 验证命令 / 实际操作 | 环境与范围 | 实际结果 | 未覆盖部分 |
| --- | --- | --- | --- |
| 正式发布核对 | GitHub 标签与 npm 官方 registry | 1.6.2，发布 SHA 如上；npm 发布薄包无 install/postinstall，使用 Windows 预编译平台包 | 不将当前 main 当已发布内容 |
| 备份及原配置比较 | 本机 Codex 用户配置 | 备份 `C:/Users/qianye/AppData/Local/codegraph-install-backup-20261026-163550`，其中 `verification.json` 保留验证摘要；原其他配置语义保持 | 备份仅留本机，不入 Git |
| `--version`、遥测状态 | 本机 CLI | 1.6.2，遥测 JSON `enabled=false` | 无真实工程索引 |
| 按最终 Codex command/args 启动 MCP | 本机独立临时微型项目，禁 daemon/watch | initialize 与 tools/list 通过，返回唯一工具 `codegraph_explore`，进程 exit 0；runtime SHA256=`b3094d0b49f9ad602262a9921551737bb97637c05dd357a06ae98188d7290aa3` | 当前聊天/重开后的 Codex UI 实际载入未验 |
| 安装、配置保留与 MCP 验证 | `qianye@10.88.0.6`，Windows，独立临时微型项目 | 已安装 1.6.2、关闭遥测并仅接 Codex；原其他配置比较通过。按最终配置 initialize 返回 codegraph 1.6.2 / protocol 2024-11-05，tools/list 返回 `codegraph_explore`，关闭 stdin 后 exit 0，无常驻进程；备份留远端 `C:/Users/qianye/AppData/Local/codegraph-install-backup-20261026-013536` | 不操作真实远端 ORAFO/运行服务，既有 Codex 会话重连未验 |
| `features:build` / `features:check` | 本独立文档树 | 通过：117 条模块/范围、108 条需求、792 条细项及 334 条细项关系；核对并刷新 D-BASE-144/145 的原模块行锚点 | 仅文档投影，不等于业务测试；历史未核项保持 |
| `data:home:check`、差异检查 | 本任务明确暂存范围 | 通过，暂存仅本任务文档、锚点及投影，无运行数据/媒体/测试产物；`git diff --check` 通过 | 不收原目录 WIP、配置、二进制或本机证据 |

本任务不改变作品对象、业务接口或门禁，故功能与进度账及操作细项不新增对象/操作。模块进度仅在现有工程协作区补说明，不创建产品模块。

## 下一个接手者从哪继续

- 文档投影已通过；交付提交按 Git 历史及本任务最终回执核对，不据安装事实推断远端已拉取源码记录。
- 下一会话或重开 Codex 加载 MCP 后，用户决定要索引哪个工程，再在该工程运行 `codegraph init`；本轮没有对真实 ORAFO 运行该命令。
- 两机个人配置不随 Git 同步，不复制登录、秘密或完整用户目录；配置恢复使用各机自己的备份。
- 不把安装或临时 MCP 验证写成真实工程已索引、共享站已部署或产品业务已通过。

## 提交与交付

| 字段 | 当前记录 |
| --- | --- |
| 提交范围 | 本任务文档、必要来源锚点和生成投影，由根明确路径暂存；原目录他人修改保留 |
| 交付提交 / 当前可核对提交 | 起始主线 `81ee1f20`；交付用 `git log --all --grep=R-1026-01` 核对，不为嵌入自身 SHA 改写历史 |
| 推送目标与结果依据 | GitHub `origin/master`；实际结果以本任务最终回执与 GitHub ref 回读为准 |
| GitHub 回读 / Gitee | 根在普通推送后回读 ref；Gitee 未操作 |
| 接收端实际取到的提交与时间 | 本轮直接远端安装不代表该机已拉取文档提交，待接收端另核 |
| 同步位置 | 台账 R-1026-01、README 当前边界、AGENTS/CLAUDE 清单、模块进度工程协作区、cerebrum 偏好与 STATUS；生成投影由根构建 |

## 接续记录

| 时间 | 负责人 / 工具 | 基于提交 | 做了什么、证据和下一步 |
| --- | --- | --- | --- |
| 2026-10-26，Asia/Singapore | Codex 根与安装/文档子代理 | `81ee1f20` | 两机安装及按最终配置的独立 MCP 握手/工具发现通过，均退出 0；文档在最新独立树登记，根继续投影检查与 Git 交付 |

验证过程中的暂态问题已修复：远端 PowerShell 测试脚本的数组拼接与可展开 here-string 转义曾导致脚本失败，修正后按实际配置的最终 MCP 验证通过。文档构建首轮发现新增模块说明使原精确来源锚点失效，人工确认只追加安装说明后同步 D-BASE-144/145，原进度与业务条件不改，随后 build/check 均通过。
