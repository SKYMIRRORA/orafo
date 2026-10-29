# 多电脑、多账号、多工具开发协作

2026-10-27，R-1027-01现行开发接手入口为 [docs/development/README.md](docs/development/README.md)，具体排程、分支审阅快照和双机接收记录统一在 [plan.json](docs/development/plan.json)。原业务五档、需求台账和任务固定交接保持权威。开工先 `npm run sync:fetch`、再 `npm run plan:check`；长任务每天留下可接续记录，完成后审阅合主线、推送回读，再由接收机取同一SHA。`npm run plan:validate` 已接文档CI，日常动态检查用完整本机引用；两者都不自动合并或部署。

本轮原两机开发目录都保留未提交内容。需要最新源码时使用独立目录，禁止整树覆盖、为消提醒删分支，或将源码接收冒充页面已更新。界面任务结束仍须按本文件末节核对实际5173版本和真实页面；依赖新后端/迁移时先接原兼容条件。计划里无人认领、超期、未合、待接收及待页面证据的事项保持显式，费用或unknown阻碍不得靠重派清除。

适用需求 R-1021-09、R-1020-40、R-1023-02，更新于 2026-10-26（Asia/Singapore）；保留 2026-10-22（America/Los_Angeles）来源副本回执。适用于家里和当前电脑、不同账号，以及 Codex、其他 AI 开发工具、IDE 和命令行。代码与已提交的项目记录通过 Git 交接；使用哪种工具不改变项目约定。

用户已明确指定 GitHub 为主仓：`origin` 为 `https://github.com/SKYMIRRORA/orafo.git`，主分支 `master`，日常只从 GitHub 拉取、向 GitHub 推送。按 R-1021-09 的保留要求，原 Gitee 仓库和 `gitee` 远程保留，地址 `git@gitee.com:SKYMIRRORA/orafo.git`，仅供历史识别及明确恢复旧任务；停止 Gitee 推送，不自动回退、双推、同步、清理或改写旧历史。旧交接中的 Gitee 默认地址只代表当时配置。

[R-1023-02](docs/handoffs/R-1023-02-github-default.md)承接“日常只用 GitHub”及统一提交身份，取代 R-1023-01 中保留 Gitee 为 `origin` 的子决定；原首次上传事实、保留现有历史和数据边界不变。这里保留 `gitee` 名称不代表重新启用它作为日常推送目标。

默认继续执行 R-1020-40 的轮流开发流程；明确分工后可使用下文的任务分支和指定集成模式。R-1027-01已实际按此模式审阅两机分支、保全旧目录并在独立工作树集成，记录见[当前开发入口](docs/development/README.md)与[本轮交接](docs/handoffs/2026-10-27-integration-review.md)。已核源码、接收回执、GitHub认证、页面和后端运行各按自己的证据判断，不再沿用旧阶段“未创建协作分支”作为现状；未覆盖的新工具或运行环境仍须单独核对。

R-1023-03来源副本现场校准（历史）：该副本当时origin fetch/push均为GitHub，默认origin/simple，统一仓库级身份已确认。保留的gitee远程、引用和工作树数量属于各自副本当时现场，不能套用到当前机器；新克隆不为停用的Gitee新建远程，已有备份/旧仓历史保留。该任务获批备份后整合原未提交源码与残留冲突；部署、模型、费用和采用权限不因此增加。

2026-10-26，R-1021-09本轮接收入口：[GitHub已推需求总汇](docs/handoffs/R-1021-09-requirements-from-other-computer.md)。跨机接手须同时核任务分支里的后续原话和固定交接，不能只比master或缺编号；同号不同目标按来源SHA消歧，不把旧阶段覆盖最新实施/部署记录。此次范围由用户选定为已推GitHub记录，另一机未提交内容不报已同步。

## 每个工具开始前都读什么

1. 读本文件和根目录 `AGENTS.md`，了解协作及项目要求。
2. 读 `.wolf/OPENWOLF.md`、`.wolf/STATUS.md`，确认当前交接和禁止重复的错误。写代码前按协议查 `.wolf/cerebrum.md`；读陌生文件前先查 `.wolf/anatomy.md` 的对应路径，不通读索引。
3. 按本次需求编号读 `docs/design/2026-10-需求台账.md` 的现行行与最近进度，以及这次任务的设计、交接文件。当天快照和旧聊天只用于追溯。
4. 检查当前目录、分支、提交、工作区差异和远程，再说明本轮要动的文件与验证方法。工作区里的他人改动要保留。

已有工具入口为 `AGENTS.md`、`CLAUDE.md`、`.cursor/rules/git-sync.mdc` 和 `.claude/rules/openwolf.md`。各入口链接本规范，不另抄一套 Git 流程。工具没有自动加载这些文件时，手动打开、附入上下文或在首条任务里要求读取；文件存在不等于工具已读过。

可把下面这段话交给任意有仓库读取能力的开发工具。

需要家里电脑直接拉取、接着开发并提交所有应入库修改时，复制[完整接手指令](docs/handoffs/home-development-prompt.md)。该版本同时说明已有改动、验证、提交范围及推送；不把文档写完当成新机已执行。

2026-10-24，R-1021-09：该固定路径现为七节完整执行指令。家里电脑先读取 GitHub 上接手指令文件的最新版本，再按当次 fetch 的 origin/master 接续；不把旧交付 SHA 当作永久最新。已有修改、分叉或部署占用时保留原目录，按指令另建隔离副本取得最新源码、逐项整合相关 WIP；文档已入仓不代表另一台电脑已执行或数据已迁移。

> 这是 ORAFO 项目。先读 CONTRIBUTING.md、AGENTS.md、.wolf/OPENWOLF.md 和 .wolf/STATUS.md，再查本次需求及任务交接。检查 Git 分支、基线和已有改动，简述当前任务范围、未完成项及验证办法后再动手。不要把旧聊天当现行要求，不覆盖其他任务的修改，不启动真实收费调用或改共享服务。本次任务由我接着指定。

## 功能设计先核对系统关联

R-1023-04。新增或调整功能时，先从用户完整流程判断它的用途和系统位置，按[需求与进度规范的六项必答](docs/design/需求与进度规范.md#功能设计的系统关联检查)写清模块归属、已有能力复用、上下游输入输出、权威对象、实际接入和验收。直接补在该任务已有设计或交接中，不为这项检查另建一套文档。

设计前查现有模块与代码；实施时接入真实页面、接口和数据流程；验收时沿同一任务追到结果被用户或下游模块使用。没有具体用途、接收方或接入路径的部分，先补清、合并或缩小范围。已有功能本身能完成独立任务时，写清直接使用者即可，不硬造跨模块依赖。检查结果是设计与工程依据，不增加一轮用户审批。

## 三种权限分别管理

| 项目 | 用途 | 新电脑怎么处理 |
| --- | --- | --- |
| 开发工具账号 | 使用该工具的模型、会话和配置 | 各自登录；不同账号的聊天和配置不默认共享 |
| GitHub / Git 权限 | 克隆、拉取和推送主仓源码；Gitee 保留旧仓访问 | 使用本机自己的 SSH 密钥或 HTTPS 凭据；GitHub 私有仓库访问者须有权限，Gitee 登录不能代替 GitHub 授权 |
| ORAFO 运行身份与模型凭据 | 访问工作室、数据库和供应商 | 另行配置并核对范围；源码权限不等于运行权限或费用批准 |

不复制整份用户目录、工具登录文件或 SSH 私钥来实现协作。需要 SSH 时，公开密钥登记到获准的 GitHub 或 Gitee 账号，私钥留在各自机器。当前机器的 `C:\Users\qianye` 和 SSH 路径不当作新电脑必须相同的路径。

## 新电脑接手步骤

先准备 Git、Node.js 22.13 以上、Go（以 `backend/go.mod` 的安全版本为准，在仓库执行 `go -C backend version` 核实际工具链）、Docker Desktop 和 FFmpeg。本轮安全下限为 Go 1.26.10，旧系统安装可由 Go 自动取得匹配工具链，不把仓库根的全局版本当实际编译版本。下列命令在新电脑自己的目录执行。

```powershell
git clone https://github.com/SKYMIRRORA/orafo.git
cd orafo
git config --local remote.pushDefault origin
git config --local push.default simple
git remote -v
git status --short --branch
git log -1 --oneline
npm run install:ci
```

克隆失败时先核对 GitHub 私有仓库权限和本机 SSH / HTTPS 配置，不把开发工具账号或 Gitee 登录误当成 GitHub 授权。本次已获用户批准的主仓切换可以修改本仓库的远程、默认推送和主分支上游，不据此修改凭据或全局配置。

R-1023-01 / R-1023-02 已记录用户确认身份 `skymirrora <hrqqianye@163.com>`；R-1023-03记录其来源副本于2026-10-23设置仓库级user.name/email、全局未改。各旧回执仅代表对应副本与时点，不能宣称当前或家里机器已配置。先核实际身份；需要时可按既有授权设置本副本的统一仓库级姓名邮箱，或提交时使用命令级参数，不改全局配置和凭据。文档本身不会替其他电脑设置.git/config。

## 已有副本切换主仓

先检查 `git remote -v`、`git branch -vv`、当前工作区及分支的 `remote` / `merge` / `pushRemote`。多个 Git 工作树通常共用远程配置；切换一次会影响同一仓库的其他工作树，独立克隆和嵌套仓库则不随之切换。

仅当 `origin` 确为上述旧 Gitee 地址、且尚无 `gitee` 远程时执行：

```powershell
git remote rename origin gitee
git remote add origin https://github.com/SKYMIRRORA/orafo.git
git config --local remote.pushDefault origin
git config --local push.default simple
git fetch origin
git remote set-head origin master
# 已有本地 master 且核对主分支后，仅修改其上游，不合并代码
git branch --set-upstream-to=origin/master master
git remote -v
git branch -vv
```

`remote rename` 保留旧远程跟踪引用并更新关联配置。若已是 GitHub `origin` / Gitee `gitee`，只核对，不重复改名。若 `origin` 仍为 Gitee 但 `gitee` 已存在，或地址与预期不同，先保留并核对两套引用和逐分支上游，不直接覆盖或只用 `set-url` 将旧引用误标成 GitHub。

原任务分支的上游可以暂留 `gitee/<task>`，以保留恢复身份；它们的无参数 `git pull` 仍会读取 Gitee，因此日常不要套用该命令，只有明确恢复旧任务才按原身份查询旧源。后续逐分支核对 GitHub 同名分支后再迁移上游，不能一律指向 `origin/master`。`remote.pushDefault=origin` 配合 `push.default=simple` 将默认推送放在 GitHub：旧任务分支会推向同名任务分支，目标不存在时可以创建，不会自动推向 `master`；还需核对是否存在分支 `pushRemote` 或工作树级覆盖。

改远程或执行 `fetch` 不等于已合并。保留当前 HEAD、索引和未提交改动，不自动 stash、reset、checkout 或强推；运行中的部署目录不因为主仓切换而同步、重启或迁移数据。普通新机器与物理双机协作仍需各自验收。

打开项目后按第一节载入规则。要核对项目能否启动，先用隔离测试档。

```powershell
npm run dev:test
```

现有测试档使用独立数据库、Temporal 命名空间以及前端 5174 / API 8791，不加载模型密钥。启动成功只证明这台电脑的测试档可运行，不证明原工作室数据已迁入或付费模型可用。验收页面和账号仍按实际启动结果记录。

普通开发档为 `npm run dev`，前端 5173 / API 8790，会使用本机开发配置。确认需要该档后再使用；不对正在使用的开发库执行 `init-local-env --force`。完整命令看 [README 的运行说明](README.md#运行)。

## 轮流开发，沿用当前默认流程

R-1021-09（2026-10-26）：新版本可先运行 `npm run sync:fetch`，确认GitHub origin后只更新远端引用；`npm run sync:check -- --worktrees`只读列当前及注册工作树的版本差异、未提交计数和进行中Git操作，`--json`输出结构化报告。退出0为受检范围无待处理同步条件，2为需要同步/归属/集成，1为检查错误。命令不合并、清理、切分支、stash或改配置。报告只反映本机快照，第二实体电脑和部署须各自验证；旧副本缺命令先按固定接手指令另取最新副本。当前32组余项看[10-26执行清单](docs/handoffs/2026-10-26-sync-and-remaining-work.md)。

默认远程 `origin` 为 GitHub，主分支为 `master`；日常拉取和推送只用 GitHub，不向 Gitee 推送。Gitee 只保留历史与旧任务身份，不作为自动回退的备用推送目标。切换机器或工具前，先让当前任务落成可交接的提交。

开始时先检查，确认当前处于用于本轮任务的 `master`。

```powershell
git status --short --branch
git diff --stat
git fetch origin
git merge --ff-only origin/master
```

上面的命令只在可安全同步的开发副本逐条执行，确认本地 `master` 能快进到 GitHub 的 `origin/master`。已有本地改动时先辨认归属；无法快进、文件冲突或远程拒绝时保留现场说明，不强行覆盖。不要为同步清空工作区、丢弃改动或自动重置到远程；不要在运行中的部署目录直接套用拉取步骤。

写代码、生成文件、迁移和提交范围见 [代码规范](docs/design/2026-10-27-代码规范.md)。共享目录落后主线且混有其他任务的文件时，先按该规范分类并备份，再快进；不要把旧半成品盖到已更新的 `origin/master`。

完成任务后，运行与修改有关的验证，更新需求和交接，只暂存本轮明确的文件，再提交推送。

```powershell
# 路径与说明是示意，执行时换成本轮实际内容
git add -- path/to/changed-file path/to/task-record.md
git diff --cached
git diff --cached --check
git commit -m "说明本次为什么修改"
git push origin master
```

不使用 `git add .` 收走整个工作区。不强推、不绕过提交检查、不改已经推送的提交。提交成功和推送成功分别记录；推送失败不写成另一台已可拉取。下一台先确认自己取到了交付提交，再继续。

## 同时开发的分工方案

R-1026-07工程审查使用[分支集成与质量规则](docs/design/2026-10-26-engineering-quality.md)：先核完整ref的祖先/等价实现与WIP归属，再在独立树整合真实缺失成果。同步/比较用完整ref防同名标签歧义；中央记录保双方ID，生成文件从合后源码重建。源码质量CI与原文档投影CI分别留证，不把任一绿色检查称为全系统或共享部署通过。

同时开发前，明确每个任务的需求编号、负责人、文件范围、基线、独立分支、验证方法和集成人。没有这些分工时继续轮流做。多个工具在同一台电脑运行时，也遵守同样的文件归属约定。

- 每个任务使用自己的克隆或工作树和任务分支，例如 `codex/home-任务名`、`codex/office-任务名`；其他工具也可沿用这个仓库分支前缀，不把前缀当工具限制。相同本地目录中的多个工具共用 HEAD，不可同时切换分支。
- 同一任务换工具时沿用原任务分支、记录和需求编号；两个独立任务才各开分支，不因换工具再造一套需求。
- 各自提交并推送本任务分支，不把任务分支的 HEAD 直接推到 `master`。原规则中的 `git push origin master` 只用于默认主分支流程；并行方案明确采用后，须先同步各工具规则入口再开工。
- 集成人逐个核对变更、冲突、任务文档和测试，再将结果合到 `master`。合并顺序及采用方式按当次分工记录，不自动强推或重写别人历史。
- 数据库迁移编号、接口/schema、依赖锁文件、公共组件和集中需求文档容易撞车，先划清归属或串行处理。迁移账本键是完整文件名（不是数字前缀），约定与冻结同号例外见 [backend/migrations/README.md](backend/migrations/README.md)。Git 分支隔离源码，不隔离共享数据库、端口、模型调用或部署进程。

逐任务交接文件只是协作记录，不是自动互斥锁。新接手者要核对实际远程分支、提交和当前负责人，不能只凭一份旧文件判断没人正在做。

## 任务交接写到哪里

每个需要跨机器或跨工具接续的任务，复制 [任务模板](docs/handoffs/TEMPLATE.md)，保存为 `docs/handoffs/需求编号-任务名.md`。路径随任务固定，换工具仍更新这份文件。

至少记录以下内容。

- 用户要什么，关联哪个现行需求，哪些事项还没有授权或没有验收。
- 当前负责人 / 机器 / 工具，任务分支、开始基线、允许修改的文件范围和并行任务。
- 实际改了什么、已经跑过哪些验证、结果是什么；未运行的检查明确写出。
- 未完成项、已知问题、下一步和所需环境。涉及真实运行时只记必要的原 Run ID 与状态，不复制密钥或私有正文，不把 unknown 当作可重派。
- 提交与推送结果、交付提交。若交付 SHA 在提交后才产生，可在后续交接补记；另一台用 `git log` 核对实际历史，不为把提交号写进自身提交而反复改写历史。

`.wolf/STATUS.md` 保留全局最新交接摘要并指向任务文件；需求台账、模块五档和对象闸门仍是原来的权威记录，任务文件不另造进度真相。多人同时做时，优先各写任务文件，由集成人协调全局摘要和集中进度文档。

有 OpenWolf hooks 时由 hooks 维护 `.wolf/anatomy.md` 和 `.wolf/memory.md`。没有 hooks 的工具按 `.wolf/OPENWOLF.md` 维护，不假定换工具后仍有相同的自动记录能力。

## 哪些内容能随 Git 同步

| 内容 | 处理方式 |
| --- | --- |
| 已提交源码、锁文件、迁移、设计与交接文档、项目规则 | 经审核后正常提交和拉取 |
| 工具聊天、全局配置、登录、个人技能、插件和 MCP 配置 | 不默认随 Git；按需在各机安装、登录并核对。当前 `.agents/` 和 `.codex/` 被忽略，不能当共享技能入口 |
| `.env*`、SSH 私钥、模型 / 数据库密钥、浏览器会话 | 各机私下配置，不进提交或交接正文 |
| PostgreSQL、Temporal 状态、`backend/.data` 媒体、`.local` | 不随源码同步；新电脑的 localhost 指向新电脑。需要原作品时单独安排备份、恢复或经授权的远程访问，不实时同步数据库文件 |
| `node_modules`、`backend/.bin`、`deploy/sandbox/.runtime`、`__pycache__`、其他构建二进制 / 缓存 / 测试输出、`evidence` | 本机生成，按原项目规则不夹带提交；必要结论写进任务记录 |
| `ComfyUI`、`new-api`、`claude-code`、`deepseek-harness` | 独立嵌套仓库，各自管理远程和提交，不并入 ORAFO |

不要用网盘实时同步一个正在工作的 Git 目录。运行数据迁移须包含数据库和相关媒体的对应关系、备份范围和恢复核对；复制源码或单个 MP4 不代表整工程恢复。

## 固定方法包的旧副本升级（R-1023-05）

本轮固定了发布包和角色方法依赖的检出换行，保留原哈希与canonical锚点。新克隆按仓库属性直接取得正确字节；已有副本只拉取新增.gitattributes时，Git可能保留旧物理换行，甚至仍显示clean。单独restore或checkout-index --force不保证重写这些未变blob。

已有副本若遇到固定包字节不匹配，先完成下面的保全刷新，不能重算发布哈希或忽略校验。九个目录为 backend/skills 下的 story-short、story-short-v0.2.0、story-short-v0.2.1、story-short-v0.2.2、story-short-v0.2.3、story-short-v0.2.4、story-short-v0.2.5、series-adaptation、narration-caption；另含 backend/internal/harness/character_method_package_v1.json 和 character_method_package_v101.json。

1. 暂停同一索引的并行Git写入。对上述明确路径和两份.gitattributes检查工作区差异、暂存差异与unmerged；有自有内容改动或暂存改动就先停下保全。用git ls-files --others -- <上述明确路径>检查包括被忽略文件在内的私有内容，不能只看普通status。
2. 记录git write-tree，解析并核对源绝对路径均在当前工作区、备份目标只在新建.local/fixed-release-refresh-时间戳内。用原生Move-Item -LiteralPath将上述九目录和两文件原件保全到备份对应相对路径，保留备份，不操作其他源码、数据或独立仓库。
3. 路径缺失后，对同一明确路径执行git restore --source=HEAD --worktree -- <路径>重新检出；再用git add --renormalize -- <同一明确路径>更新换行状态。确认git write-tree与步骤2完全一致、这些路径没有暂存或工作区语义差异；不一致就保留现场，不能提交归一化噪音。
4. 执行go -C backend test -p 1 ./skills -run '^TestPublishedPackagesKeepReleaseBytes$' -count=1，再运行相应方法canonical检查。固定包嵌入/磁盘和篡改拒绝必须通过；操作不是发布新版本、替换数据库已安装定义或部署。

私有旧副本实验验证了true/false两种检出设置的保全刷新，187资源的三种设置检出/归档矩阵在[交接](docs/handoffs/R-1023-05-go-validation.md)。跨机器迁移仍先备份实际本地修改；Git状态清洁不等于原始发布字节已正确。

### 固定渲染源码的旧副本刷新（R-1023-05）

`backend/renderer/.gitattributes` 对 `cli.mjs`、`render.mjs`、`request.mjs`、`browser-context.mjs`、`artboard.bundle.js` 精确指定 `text eol=lf`。内置产品视觉方法的受信渲染配置按这五份源码的原始 LF 字节校验；Windows 旧副本的 CRLF 即使语义相同，也会得到不同配置摘要。新检出和归档须保持原发布字节，不能重算内置摘要或放宽校验。

旧副本先检查这五个明确路径的工作区、暂存和 unmerged 状态，存在自有内容改动就先保全，不覆盖。确认目标位于本开发副本、备份为新建 `.local/renderer-byte-refresh-时间戳` 后，记录 `git write-tree` 和各文件原始 SHA，将五个原件用原生 `Move-Item -LiteralPath` 保全到对应备份路径，再对缺失的五个明确路径执行 `git restore --source=HEAD --worktree -- <路径>`。保留备份，核对物理字节等于 HEAD blob、索引树未变，再用专用新环境复验产品视觉测试。正在运行的冻结快照、容器和其他开发副本不随此次刷新修改。

## 数据放在家里电脑

R-1021-11：运行数据、证据、媒体、测试产物和超过 20MiB 的新文件放在家里电脑的数据目录，提交前用 `npm run data:home:check` 拦住，不推进 GitHub、Gitee 或其他源码远程；切换托管平台不放宽数据规则。

家里电脑把仓库外的绝对路径写进 `ORAFO_HOME_DATA` 或 `.local/home-data-root`，再运行 `npm run data:home:place`。说明见 [家里数据](docs/design/2026-10-21-home-data.md)。已推送历史里的大文件不靠改写历史删除。当前电脑还没配置这个目录，也还没把文件放到家里那台电脑。

## 文档及时更新与同步

R-1021-09，2026-10-26。用户再次明确「文档需要及时更新 并做好同步」。需求或决定变化、实现前进、验收结果与阻碍变化时，在同次工作更新对应正文和原任务交接；长任务在可交接节点先记录当前成果、证据、剩余项与下一步，不能把记录全部留到最后。没有变化的部分保留，不为凑更新改写历史快照或抬高进度。

每轮结束前核对本轮用户要求、实际修改与验证，再按下节同步台账、入口和生成投影。完成检查后显式提交本轮文件并推送 GitHub；推送后用 `git ls-remote origin refs/heads/<交付分支>` 回读，核对交付 SHA。远端已前进时先 fetch 并确认交付提交仍在该分支历史中，再按原流程整合，不强推。

文档已更新、本地已提交、GitHub 已含交付提交、接收端已取到分别如实记录。推送或回读失败就在原交接写明停点与下一步，不报同步成功；接收端拉取后填写实际提交与时间，不能由发送端代写已接手。继续沿用原任务文件和[交接模板](docs/handoffs/TEMPLATE.md)中的交付栏，不另建一套进度账。

## 每轮结束的交付约定

新需求、补充和改口同次工作按 [需求与进度规范](docs/design/需求与进度规范.md) 更新台账、受影响模块、README、CLAUDE 与 AGENTS。相同目标的细化沿原编号写进度前进；不把工具自身建议写成用户原话，不回改当天快照。更新操作细项、来源和依赖后，顺序运行。

```powershell
npm run features:build
npm run features:check
```

源码验证按改动选择，命令和未验边界留在任务记录。费用批准、正文采用、固定首帧、unknown 沿原 ID 及真实文件交付的门禁，对所有开发工具同样生效。切换账号、电脑或工具不会增加权限。

最后告知用户本轮结果、验证、仍停着什么、提交号和推送结果。新电脑与其他工具尚未实测的部分继续如实保留，不因文档已写完升成双机协作已验收。

## 对话上下文怎么同步

Git 只带走已经写入并提交的文件，不自动同步开发工具的聊天列表、会话存储、模型内部状态或登录。跨账号、跨工具按任务保存关键对话信息，让另一端在自己的会话中接续。

1. 每轮结束，在对应任务交接中记关键用户原话、已确认决定及改口、未确认建议、实际证据、剩余问题和下一步，标出来源与覆盖范围。用户原话和代理转述分开，不能把建议当成用户选定。
2. 需要保留较多对话背景时，另存与任务关联的对话摘要并在任务文件与 STATUS 中指向它；不建立一份代替全项目台账的聊天真相。示例为[本次协作讨论](docs/handoffs/R-1021-09-conversation-context.md)，仅覆盖当前可见讨论。
3. 更新后按原 Git 规则提交推送。另一端拉取，核对交付提交，读任务与对话摘要，再简述理解和不确定项后继续。接收方工作结束也更新同一任务的记录，形成双向交接；出现 Git 冲突时按原规则保留现场处理。
4. 若需要全文，使用工具确实支持的导出、分享或人工复制，保留说话人、来源及范围；未导出的部分明确缺失。摘要不是逐字导出，不复制整份工具用户目录或凭据来冒充会话迁移。

这是一套开发工具执行的记录约定，当前没有自动全文导出或后台聊天同步服务。OpenWolf hooks 和 memory 不等于完整对话镜像。若使用 Codex 的可用分享入口，[官方说明](https://learn.chatgpt.com/docs/use-chatgpt#share-a-read-only-snapshot-of-a-codex-thread)中的分享是只读快照，后续消息不会更新，也不是共享继续编辑的原会话；入口和访问范围以实际工具与账号为准。


## 开发聊天统一更新本机主页面（R-1026-06）

用户已明确，多Codex聊天改动要汇总到当前电脑 `http://localhost:5173`，不能仅在各自会话预览。工作树隔离源码，提交或推送也不会自动改变正在监听5173的服务。每个前端任务结束前必须核对实际监听源、当前API身份和页面版本；在本任务已经授权的前端范围内完成兼容验证和统一交付，不再将“分支已推”当成“主页面已更新”。需要新后端或迁移的能力仍单独接续，不把最新整包Web挂到缺接口的旧API。

本机现有Vite可用版本化命令 `npm run frontend:live -- plan/apply/status`。各聊天共用实际服务源的 `.local/frontend-live-source/current.json`、发布锁与回执；一次只由一个集成人操作。先冻结当前实际源码字节清单与兼容候选，plan必须显式给出target、baseline、candidate、backup-root和source；核对只含本次UI清单后，apply必须带plan-file与刚审核的expected摘要。完整基线漂移、候选变化或锁冲突均停止，不自动覆盖、接管锁或清空WIP。所有原件先保存在原根 `.local`，失败只回滚仍是本次字节的文件，并保留外部并发修改。

只允许明确的Web TS/TSX/CSS变化，以及命令自产的四字段公开版本sidecar；不借此改包、配置、后端、数据库或Git。更新后同时核对 `http://localhost:5173/frontend-delivery.json`、实际页面和原API/worker进程。主页面的“界面有更新”提示只在焦点/可见状态及45秒间隔读取同源版本，不自动刷新草稿；用户可保存后明确刷新。Vite本身的模块热更新边界另行核对，不据提示组件承诺任意代码变化都不重载。

2026-10-26首批的666文件基线、21文件兼容补丁、回执/备份、独立测试与主站目视见 [R-1026-05/R-1026-06统一交接](docs/handoffs/R-1026-05-ui-and-main-delivery.md)的历史记录；当时静态包新服务启动被自动审批拒绝，首批通过原有Vite交付，这不是后续全部页面交付仍被阻断的结论。2026-10-27六页已沿原Vite兼容流程更新为1d09d812并有682输入/10变更/672保留及实际页面证据，现行来源和版本按同一交接及[整合记录](docs/handoffs/2026-10-27-integration-review.md)核对。静态包通道 `npm run frontend:delivery` 的prepare/status/publish/serve仍只证明相应通道的实际结果，不将包指针冒充正在运行的页面，也不把界面交付当API/worker已包含最新安全修复。Git继续沿本规范，费用、采用、unknown原ID及数据留家不变。

2026-10-27，R-1027-01：Development plan watch在默认主线每日计划检查所有已推refs，并支持手动/携带workflow的分支push；旧分支没有新workflow时，其push不保证触发。检查只读可信master，不自动合并/部署；原始报告保留14天。未推内容仍须原工具每日交接提交，另一机GitHub认证或真实接收失败保持显式，不因中继清除日常认证阻碍。

2026-10-27源码/构建/迁移验收补充：冻结需同时记录Git blob来源和仓库属性定义的实际构建投影，不能把CRLF投影误称源码漂移；Migrate的去BOM/换行归一checksum与原文件字节分别留证。最小安全C4仍122/head138，全功能新源139/140必须按最终文件从fresh实际基线预演。节点提交后允许新在途工作继续，但源码接收SHA/hash/旧稿保护与全局最新分支审阅分列；新在途不得反向抹除已经确认的接收事实。
