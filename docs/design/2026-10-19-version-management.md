# 版本管理

2026-10-19。发行身份这一层已经接到代码：仓库根 `VERSION` 是 `0.4.0`，五处常量与它相同，`GET /health/version` 和参数台运维页会读它。还没有 `v0.4.0` 标签。工作区不干净时显示串带 `.dirty`，这一版不能写成已交付。作品修订、迁移校验、价目冻结和方法哈希仍走原来的协议，冲突码没有改。

核对时改过四点。`/health/version` 留在 `/health` 下，不进 `/api/v1`，所以 CLI 目录的操作数不变。数据库读不到时 `migration` 为 `unavailable`，`migrationHead` 留空，不把仓库里最新的迁移文件名填进去。`dirty` 和 `commit` 只在进程启动时看一次，之后改文件要重启才变；打标签以 `npm run release:check` 当时的 git 状态为准。网页和 API 各自报自己的提交，参数台在两边不一致时写出来。

R1 到 R6 的顺序仍以 [ORAFO 需求](../superpowers/specs/2026-10-13-orafo-v1-design.md) 第 3.0 节为准。社区专项不因本文改写成 R1 验收已通过。进度仍看 [功能与进度](2026-10-19-features-and-progress.md)。

## 1. 现在各用各的号

| 平面 | 回答的问题 | 现行落点 | 现行缺口 |
| --- | --- | --- | --- |
| 发行 | 这台机器上的网页、API、CLI 是哪一次提交 | 仓库根 `VERSION` 与五处常量都是 `0.4.0`。`GET /health/version` 报提交和迁移头 | 还没有 Git 标签。脏工作区的显示串不能写成已交付 |
| 产品列车 | 哪一条出片链路排在前面 | 需求第 3.0 节的 R1–R6 | 一次构建可以同时带着 R1 页面和尚未开入口的后续迁移 |
| 作品修订 | 这次写入看见的是不是刚刚读到的那一版 | `revision`、`expectedRevisions`、`revision_conflict` | 客户端不得用新修订号自动重试，这条要维持 |
| 采用与字节 | 画面用哪一份结果，文件有没有换过 | `takes`、`assets.sha256`、引用冻结 | 生成成功只产生候选，采用另算一次命令 |
| 方法与价目 | 执行承诺哪一版规则，钱按哪本价目冻 | `major.minor.patch` 加哈希；`api-cost-2026-10-19` | 首页技能卡仍只写提示词，不读发布版本 |
| 迁移 | 这台库执行过哪些 SQL，文件后来有没有被改 | `001`–`090`，校验和，咨询锁 `84722341` | 已执行文件不能再改内容 |
| 验收副本 | 某一次检查看过哪棵树 | `evidence/` | 同名文件不另算现行版本 |

Git 在 `master`。可见历史只有两次提交，HEAD 是 `351fdd6`，没有标签。`backend/`、`docs/`、`packages/` 和 `web/` 的大部分文件还在工作区。报价清单已经写明，这些改动还不是正式版本。

`GET /health/live` 仍只返回 `{"status":"alive"}`。提交、迁移头和价目在 `GET /health/version`。`evidence/` 里的同名文档是某次验收的冻结输入。

## 2. 发行

发行只回答一件事：网页、API 和 CLI 是不是同一次提交打出来的。

权威文件是仓库根的 `VERSION`，内容一行，形如 `0.4.0`。下面五处必须与它相同，发布检查不一致就拒绝打标签。

- 根 `package.json` 的 `version`
- `web/package.json` 的 `version`
- `packages/cli/package.json` 的 `version`
- `packages/cli/src/version.mjs` 的 `CLI_VERSION`
- Go 构建信息里的发行号

第一次可指认的发行用 `0.4.0`。`0.1.0` 和 `0.3.0` 从未对应 Git 标签，不补写成历史发行。[CLI 0.3.0 契约](2026-10-18-cli-complete.md) 保留当天的名字。新的发行说明另写，不把那份契约改名。

运行时另外带一条记录，由构建注入，不由页面自己编：

| 字段 | 来源 | 现行例子 |
| --- | --- | --- |
| `release` | `VERSION` | `0.4.0` |
| `commit` | 进程启动时 `git rev-parse` 的前 12 位。看不出时为空 | 空字符串不拿仓库文件名冒充 |
| `dirty` | 进程启动时的 `git status --porcelain`。看不出时为 `null` | `true` 表示当时有未提交差异 |
| `migrationHead` | 库里已执行迁移的最大序号文件名 | 库读不到时为空 |
| `migration` | 这次有没有读到迁移账 | `available` 或 `unavailable` |
| `commandSchema` | 命令信封 | `1` |
| `apiPrefix` | 路由前缀 | `/api/v1` |
| `priceCatalog` | `pricelist.Version` | `api-cost-2026-10-19` |

显示串按工作区状态区分：

| 工作区 | 显示串 | 能否写成已交付 |
| --- | --- | --- |
| 有未提交差异，并且看到了提交 | `0.4.0-dev+<commit>.dirty` | 否 |
| 有未提交差异，但没有看到提交 | `0.4.0-dev.dirty` | 否 |
| 干净，但提交上没有 `v0.4.0` 标签 | `0.4.0-dev+<commit>` | 否 |
| 注释标签 `v0.4.0` 指向的那一次提交，工作区干净 | `0.4.0` | 可以，并写上完整 SHA |
| 提交或工作区差异没有看出来 | `0.4.0-dev` | 否 |

`GET /health/live` 继续只报存活，给进程探针用。另加 `GET /health/version`，返回上表整条记录。参数台的运维页读这一条，并放上网页构建时写下的同一组字段。两次启动各自观察仓库。提交不同时，页面写明不一致。

兼容只约束发行号：

| 变动 | 升哪一位 |
| --- | --- |
| 命令 `schemaVersion` 升高，`/api/v1` 被替换，或新迁移让上一份二进制无法打开已有库 | 主版本 |
| 新增用户能看见的行为，旧客户端已经在发的命令仍被接受 | 次版本 |
| 缺陷修复，命令信封不变，已有列的含义不变，价目编号不变 | 修订 |

R1 第 8 节验收还没关掉、并且还没有 `v1.0.0` 标签时，发行停在 `0.y.z`。这段时间的次版本可以带不兼容改动，发行说明必须逐条列出。`1.0.0` 表示 R1 验收通过之后的第一份标签，不表示 R2 开工。

发行说明放在仓库根的 `CHANGELOG.md`。每个标签一节，只记相对上一份标签的行为、迁移文件范围、价目编号，以及哈希变过的内置方法。`evidence/` 的目录名不写进发行号。

打标签的顺序固定为：工作区干净，五处版本常量一致，CHANGELOG 有这一节，迁移只追加新文件，然后 `git tag -a vX.Y.Z`。标签打在提交上。日常仍在 `master` 提交。隔离验收继续用独立数据库和端口。

CLI 以后若单独离开仓库分发，仍带同一个发行号，不另起一条 `0.x`。只改 CLI 文案也会升产品修订号。包还没有发到登记处之前，这个代价小于三套号各写各的。

## 3. 作品修订

作品修订回答的是并发写入。它已经在命令事务里。

`projects.revision`、`branches.revision` 和各业务行的 `revision` 从 1 起，类型是 `bigint`。命令信封的 `schemaVersion` 固定为 1，并带 `expectedRevisions`。`commandTx.load` 对已有资源执行 `SELECT … FOR UPDATE`。缺预期返回 `revision_required`。数值不一致返回 `revision_conflict`，附上当前行和提交时的预期，本事务不写。同一 `commandId` 再次到达时返回原来的回执，不把旧命令再执行一遍。`entity_revisions` 按命令追加快照，后续命令不改已经写下的快照。

客户端收到 `revision_conflict` 后留下还没提交的草稿，重新读取，由人决定是否再提交。客户端不把响应里的新修订号填回原命令自动重试。撤销走 `undo_conflict`，不靠把 `expectedRevisions` 改大来绕过。

社区评论、成员资料和个人记忆沿用各自的 `expectedRevision`。冲突同样拒绝写入。这些修订不并进工程的 `entity_revisions`。公开评论不推动项目或分支修订，规则见 [社区与推荐](2026-10-18-community-recommendation.md)。

## 4. 采用、候选和字节

`takes.status` 取 `candidate`、`accepted`、`rejected`。`selected` 表示当前采用。生成成功只插入未采用候选。采用是单独的显式命令，可以撤销。新的生成结果不把已经采用的行改成自己。

素材以 `assets.sha256` 识别字节。校验不符返回 `checksum_mismatch`，已登记原件保持不动。

提交生成时冻结引用，至少包括 `bindingRevision`、`sourceEntityRevision`、`takeRevision` 和 `sha256`。运行中上游再改，不改这次已经提交的输入。结果仍进候选，并标基于旧版本。导出读取当时采用的 take 和排版。渲染计划的 `snapshotRevision` 等于提交时的项目修订。

固定字幕读原 `media_exports` 快照。`/exports` 的 SRT 是当前分支。两份字幕各读各的来源。

## 5. 方法、价目和渲染格式

方法身份是标题加 `major.minor.patch`，正则是 `^[0-9]+\.[0-9]+\.[0-9]+$`。正文以 `methodSkillHash` 固定。哈希变了就必须升方法版本。在途运行继续用准入时的哈希。实验失败不改默认版本。首页上的技能卡目前只把提示词写入输入，不读取这套发布版本。

价目编号是 `pricelist.Version`，现行字符串是 `api-cost-2026-10-19`。报价响应带这个编号。`billing_holds.price_version` 写下冻结当时服务端使用的编号和积分数。以后更换价目文件，不改已经写下的冻结行。确认失败只退该行冻结的积分。结果未知保持原运行编号，不退，也不换新编号重发。

渲染格式按镜头上真实存在的字段选择。普通视频、声音和字幕用既有格式。`visual`、`audioFades`、`pictureMotion` 以及后来的 `graphic` 各自有特征门槛。缺字段就停在较低格式。测试不补空字段去要求更高格式。

命令信封的 `schemaVersion` 维持 1，直到有一次单独列出的不兼容变更。API 前缀维持 `/api/v1`。MCP 继续用现有协议日期握手。CLI 发行号不拿去填协议版本。

## 6. 迁移

文件名是 `NNN_name.sql`。下一号是现有最大号加一，三位补零。现行最大是 `090_community_popularity.sql`。

已执行文件只在 `schema_migrations.checksum` 为空时补记一次。校验和先去掉 BOM，再把 CRLF 收成 LF，然后做 SHA-256。其后文件内容与记录不一致，`decideMigration` 失败，后面的文件不再执行。迁移事务持有 `pg_advisory_xact_lock(84722341)`。

要改库行为就追加新文件。`migrationHead` 是发行记录里的一个字段。两个提交可以有同一个迁移头。

## 7. 一次标签要留下的话

以尚不存在的 `v0.4.0` 和其后的 `v0.5.0` 为例。标签说明和 `CHANGELOG.md` 写同一段：

- 显示串，以及提交的完整 SHA
- 迁移从哪一号到哪一号。没有新文件就写迁移头仍是哪一个
- 价目编号变了还是没变
- 命令 `schemaVersion` 仍是 1，或已经升到下一整数
- 内置方法里哈希变了的版本号
- 不兼容项。`0.y` 可以有不兼容，但必须出现在这一节
- 产品列车写到哪一节验收。第 8 节场景表没关掉，就不写 R1 已交付

## 8. 可核对的例子

1. 两个页面同时改同一镜头。后到的命令带着旧的 `expectedRevisions`。服务端锁住该行、比较之后返回 `revision_conflict`。库里的标题仍是先写入的那一版。后一个页面上还没提交的文字留在输入框里。
2. 工作区有未提交的 `web/` 改动。`/health/version` 的 `dirty` 为真，显示串带 `.dirty`。报价和验收不把这次进程写成 `0.4.0` 已交付。
3. 价目常量换成新编号之后，新的冻结行写新编号。旧的 `billing_holds.price_version` 仍是 `api-cost-2026-10-19`。退款按该行记下的积分，不按新价重算。
4. 有人修改了已经记过校验和的 `090_community_popularity.sql`。进程停在这份迁移，`091` 不会执行。
5. 内置方法正文改了一个字，哈希变了，版本字符串仍是原来的 `major.minor.patch`。方法校验拒绝这个身份。`npm run release:check` 不扫描方法哈希，打标签前仍要在发行说明里写上变过的哈希。
6. 镜头没有 `pictureMotion` 字段。渲染计划停在实际字段对应的格式。

## 9. 发行身份已经接到的范围

下面四步已经在代码里。`npm run release:check` 在工作区不干净时失败，脚本不打标签。`npm test` 只核对常量和显示串，不要求工作区干净。

1. 根目录 `VERSION` 是 `0.4.0`。根包、网页包、CLI 包、`CLI_VERSION` 和 Go `Release` 与它相同。`2026-10-18-cli-complete.md` 的文件名没改。
2. `GET /health/version` 返回第 2 节的记录。数据库不可达时 `migration` 为 `unavailable`。`GET /health/live` 的响应保持不变。开发进程在 `backend/` 目录启动，向上找到仓库根再读 git。`-X` 仍可在打包时覆盖提交和脏标记。
3. `npm run release:check` 核对五处常量、`CHANGELOG.md` 的 `## 0.4.0` 和工作区是否干净。
4. 参数台运维页展示发行显示串、网页与 API 的提交、迁移头和价目。两边提交不同时写明。

改 `VERSION` 之后要重启 API 和网页开发服务，启动之后的文件改动不会改已经记下的 `dirty`。作品修订、迁移校验、价目冻结和方法哈希继续走现行代码。

## 10. 不收进发行号的东西

技能收藏的本机键、片场在这台浏览器里的状态、Hooks 的 `localStorage`，都没有服务器修订。换浏览器之后不在，不叫一个发行版本。

分支在创建项目时就有一条。页面不把分支当成日常的版本选择。

不引入按功能长期存在的发布分支，也不给网页、API、CLI 各做一条语义版本序列。
