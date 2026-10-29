# 安全检查与未完成项

2026-10-20。只读审计，没有改动任何文件。这一轮不启动服务、不调用付费模型、不打印任何密钥值。

审计分四层：依赖与密钥、注入面、认证与授权、构建与测试闸门。工作区当时有 278 个未提交改动，所以结论对应的是"磁盘上的代码"，不是任何一个已发布版本。

## 一、当前红着的三道闸门（本轮实测）

这三项在功能与进度文档里都写成"通过"，现在是红的。

| 闸门 | 命令 | 结果 | 位置 |
| --- | --- | --- | --- |
| 类型检查 / 构建 | `npm run typecheck` | **失败**：`error TS2339: Property 'preset' does not exist on type ...`。`npm run build` 先跑同一条 tsc，所以现在产出不了构建 | [web/components/director/hot-templates.tsx:38](../../web/components/director/hot-templates.tsx#L38) |
| 前端脚本测试 | `npm run test -w orafo-web` | **失败**：`web/scripts/test-studio.mjs:80` 断在"Canvas positions survive reopening a draft"。根因是 `workbook.typeface` 的默认值不一致：内存里的项目没有这个字段，`parseProjects` 补成 `""`，于是序列化/反序列化不再恒等（实测差异只有这一条） | [web/lib/studio.ts:451](../../web/lib/studio.ts#L451) 与 [web/lib/studio.ts:23](../../web/lib/studio.ts#L23) |
| CLI 目录 | `npm test` 的 `test:cli`、`npm run cli:catalog:check` | **失败**：`CLI catalog is stale`。磁盘上的目录仍是 634 操作，重新生成是 **635 操作 / 581 路径 / 1718 schema**，说明 10 月 19 日之后又加了路由，目录没跟上 | `scripts/update-cli-catalog.mjs --check` |

通过的部分：`npm run test:backend`（Go domain）通过；`npm test` 里的 Node 脚本测试通过；CLI 163 通过 / 4 条件跳过（只有目录摘要一条失败）。

`npm run release:check` 失败是预期的（工作区不干净），但顺带确认：**仓库一个 tag 都没有**，`VERSION` 还是未跟踪文件，所以 `0.4.0` 只是磁盘上的字符串。

## 二、安全结论

### 2.1 需要处理（按严重度）

| 严重度 | 位置 | 问题 | 前提 / 触发 | 建议 |
| --- | --- | --- | --- | --- |
| 中 | [backend/internal/data/auth.go:160](../../backend/internal/data/auth.go#L160)（入口 [server.go:113](../../backend/internal/httpapi/server.go#L113)） | 登录失败计数只按用户名（`name_key`）计，8 次 / 15 分钟，**没有 per-IP、没有全局维度**。并发安全（`FOR UPDATE`，已复核），但代价是：知道用户名的人发 8 次错密码就能把唯一 owner 锁 15 分钟，可以无限续；反向也没有 IP 节流 | 任何能连到 API 的人，零凭据 | per-IP + per-account 双桶；owner 改指数退避；若加 IP 维度，先修下面 `RealIP` 那条 |
| 中 | [server.go:481](../../backend/internal/httpapi/server.go#L481)（清除 cookie 在 :487） | session cookie 的 `Secure` 取自 `r.TLS != nil`。TLS 在反向代理终止时 `r.TLS` 为 nil，cookie 就没有 Secure 标志 | 前提是生产放在 nginx/ALB 之后——仓库里没有这份部署配置，属推断 | 不要从 `r.TLS` 推断，加显式开关或只信 `X-Forwarded-Proto`，默认 Secure；登出的清除 cookie 同步改 |
| 中 | [backend/cmd/worker/main.go:44](../../backend/cmd/worker/main.go#L44)、[backend/cmd/api/runtime.go:30](../../backend/cmd/api/runtime.go#L30) | Temporal 客户端 `client.Dial` 不带 TLS / mTLS / API key，信任边界只有默认 `127.0.0.1:7239` | 能连到 `TEMPORAL_ADDRESS` 的任何一方（共享集群、跳板机、本机其他进程）可以注入或篡改 workflow 输入，输入里带 workspace / project / actor 身份 | 加 TLS+mTLS 或 API key；namespace 隔离 |
| 中（防御纵深） | [backend/internal/assets/service.go:321](../../backend/internal/assets/service.go#L321)、[backend/internal/httpapi/community_http.go:329](../../backend/internal/httpapi/community_http.go#L329)、[同文件 :339](../../backend/internal/httpapi/community_http.go#L339) | 用户上传的文件直接进 `ffprobe` / `ffmpeg`，**没有** `-protocol_whitelist` / `-format_whitelist`。同一个仓库里其它解码点都加了（`media/long_video_cover_frame.go:76`、`media/reference_video_probe.go:191`、`media/method_candidate.go:131`、`media/audio_delivery_render.go:149`） | 登录且有上传权限。缺白名单时 demuxer 自动探测可以认 concat/HLS 这类能引用外部资源的容器。**没有构造出端到端链**：入口 `assets/service.go:119-120` 用 `http.DetectContentType` 嗅探前 512 字节，纯文本播放列表会被判成 text/plain 进不到 probe | 与其它调用点对齐，加 `-protocol_whitelist file,pipe` 和格式白名单 |
| 中低 | [backend/internal/data/commands.go:520-584](../../backend/internal/data/commands.go#L520)、[:634-653](../../backend/internal/data/commands.go#L634) | 通用命令引擎把客户端 payload 的 key 当列名拼 INSERT/UPDATE。真正拦住"任意列写入"的只有两件兜底：每个命令自己调 `payload(c, allowed...)`，以及 [server.go:539](../../backend/internal/httpapi/server.go#L539) 那句 `strings.HasPrefix(c.Type, "asset.")` 的前缀拦截 | 现在没有可利用点（`pgx.Identifier.Sanitize` 已读 v5.11.0 源码，逃不出标识符）。风险在于"新增命令忘了调 payload()"就退化成对 `assets.storage_key` 这类列的任意写 | 在 insert/update 内按表反查服务端允许的列集合；把前缀黑名单改成命令类型白名单 |
| 低 | [server.go:644](../../backend/internal/httpapi/server.go#L644) | `assetUsages` 先校验了 workspace（:640），但随后的 `takes JOIN clips WHERE t.asset_id=$1` 没有 project 过滤，会带出这张素材在**同 workspace 其它项目**里的 take/clip/timeline id | 因为成员资格是 workspace 级的，同 workspace 成员本来就能读这些项目，实际不越权。真正越权要等出现项目级 ACL | 查询 join projects 补 workspace 条件，顺手收敛 |
| 低 | [server.go:88-102](../../backend/internal/httpapi/server.go#L88)、[:116](../../backend/internal/httpapi/server.go#L116) | `/health/live`、`/health/ready`、`/health/version`、`/api/v1/openapi.json` 全部无鉴权。version 会暴露提交、dirty、迁移头、价目版本；openapi 暴露 600+ 操作全规范 | 任何网络可达者。当前只绑 127.0.0.1，所以是纵深问题 | 运营端点加 token 或移入鉴权组；openapi 只在开发构建暴露 |
| 低 | [server.go:87](../../backend/internal/httpapi/server.go#L87) | `middleware.RealIP` 无条件信任 `X-Forwarded-For` / `X-Real-IP` | 目前没有 IP 限流或审计依赖它，所以无实际影响；一旦按上面第一条加 IP 维度，它立刻成为绕过点 | 只在配置了可信代理时改写/剥离这些头 |
| 低 | [auth.go:173](../../backend/internal/data/auth.go#L173)、[:191](../../backend/internal/data/auth.go#L191) | session token 存的是 sha256（好），但同一张表里 `csrf_token` 是明文列 | 只有拿到只读 DB 才谈得上；单靠 csrf 不能冒用会话 | csrf 也存哈希，或用 HMAC(session, purpose) 派生 |
| 低 | [backend/internal/data/members.go:413-427](../../backend/internal/data/members.go#L413) | 切 workspace 新建会话但不吊销旧会话；没有空闲超时，也没有"登出全部设备" | 切换后旧 cookie 仍有 7 天效力；凭据泄露时没法一键失效 | 切换时删旧 session；补 logout-all 与 idle timeout |
| 低 | [members.go:339-353](../../backend/internal/data/members.go#L339) | 用户名已存在时回"已有账户需要原密码"，不存在时继续 → 持邀请 token 者可探测用户名是否注册 | 一枚合法 viewer 邀请即可 | 统一错误文案 |
| 低 | [backend/internal/sandbox/server.go:38](../../backend/internal/sandbox/server.go#L38)、[:121](../../backend/internal/sandbox/server.go#L121) | sandbox journal 只按 OperationID 建索引，没有租户维度 | 两个 v4 UUID 相撞才能跨租户，概率可忽略；属纵深 | key 加租户前缀，Get 带 scope 校验 |
| 低 | [.npmrc:1](../../.npmrc#L1) | `audit=false`：装包时永远不报安全公告，已知 high 会被静默放过 | 开发者 / CI 跑 `npm install` | 删掉，或 CI 里显式 `npm audit --audit-level=high` |
| 低 | [.gitignore](../../.gitignore) | `.env*`、`/.local/`、`backend/.data/`、`backend/.bin/` 都实测有效；但缺 `*.key`、`credentials*`、根级 `private.json`（`git check-ignore private.json` 返回未忽略）。而 [scripts/sandbox-test-env.mjs:65](../../scripts/sandbox-test-env.mjs#L65) 正是把机密写进名为 private.json 的文件 | 下一次有人把这份文件放到 `/.local/` 之外，再 `git add -A` | 补三条忽略规则 |

### 2.2 依赖

`npm audit`（根，实测）：critical 0 / **high 4** / moderate 0 / low 0；prod 190、dev 117。

4 条 high 全在 web 的**开发与构建链**，没有一条在生产运行期依赖树里：

- `vite 8.0.13`：Windows 备用路径绕过 `server.fs.deny`（CVSS 7.5）+ launch-editor UNC 泄漏 NTLMv2 哈希。要点在于 [web/vite.config.ts:34](../../web/vite.config.ts#L34) 的 deny 列表正是 `.env`、`*.{crt,pem}`、`**/.local/**`——绕过它等于能读本机密钥文件。修复版本 8.3.4，非 semver-major。
- `postcss 8.5.14`（经 vite、@tailwindcss/postcss）、`source-map-js 1.2.1`、`nanoid 3.3.12`（经 postcss）：都需要攻击者能把 CSS / size 参数喂进构建，本项目 CSS 是一方源码，没有可控入口。

`packages/cli` 单独 audit：0 漏洞。Go 侧 `govulncheck` 没装，Go 的 CVE 状态**未验证**（`gogo/protobuf v1.3.2` 经 temporal 间接引入，上游已归档）。

### 2.3 核实为安全（不要再当漏洞重报）

- **命令注入**：没有一处把参数拼进 shell。renderer 走固定参数 + stdin JSON（`comicrender/renderer.go:75-88`、`artboard/renderer.go:141-163`），ffmpeg/ffprobe 全是 argv 数组，`sh -c` 只出现在 `*_test.go`，CLI 的 PowerShell 脚本是常量、路径走环境变量，`scripts/` 39 个脚本无 `shell:true`。
- **SQL 注入**：全仓字符串拼接只拼表名/列名常量，没有任何 ORDER BY 或分页参数来自请求；参数一律 `$n` 绑定；动态标识符走 `pgx.Identifier.Sanitize`（已读模块源码）。
- **路径穿越**：素材路径有 `Abs + filepath.Rel` 包含性检查（`assets/service.go:40-54`），落盘 key 是服务端算的 sha256 分片，对外发文件全走 `Assets.Resolve` 从 DB 取 key。ZIP 导入有 `archiveEntryName` 拒反斜杠 / 前导斜杠 / `..` / 大小写重复，解压上限 1 GB / 15000 条目，且档案路径永不落盘。
- **SSRF**：知识库抓取与媒体下载都是"先逐个校验解析出的 IP，再直接拨那个 IP"，所以 DNS rebinding 无效；`CheckRedirect` 不跟随；IPv4-mapped IPv6 不绕过；而且这两条链的 URL 都不来自用户。
- **XSS**：全仓 `dangerouslySetInnerHTML` 只有 1 处（`web/components/ui/chart.tsx` 的 shadcn 样板，全仓无使用点）；`innerHTML` / `eval` / `new Function` 为 0；社区 UGC 是 React 文本节点；外部 URL 进 `href` 前过 http/https 白名单。字幕文本进 ASS 前做了转义，不能逃成新的 Dialogue 行。SVG 上传有实质消毒（拒 DOCTYPE、script、`on*`、外部 href，限 10 MiB）并强制 attachment + CSP sandbox。
- **认证与会话**：bcrypt cost 12；CSRF token 在**所有**非 GET 的 cookie 会话请求上强制（`server.go:284-289`，常量时间比较）；CORS 是显式白名单，未知 Origin 直接 403（`server.go:243-257`）；bearer token 只存 sha256、30 天、仅 owner 签发、`json:"-"` 不回显。
- **IDOR 抽查**：项目、素材、导出、个人记忆、token 吊销、成员修改、**分支**（`branchRow` 用 `id=$1 AND project_id=$2`，且 `Branches/BranchDiff` 都带 principal 走 `CheckProject`）全部按 workspace + membership 过滤。子审计把"分支越权"列为未验证项，本轮已核实为安全。
- **公开且会写数据的路由只有 4 条**：`auth/setup`（一次性，并发双 owner 被 advisory lock 挡住）、`auth/login`、`invitations/accept`（token 32 字节、只存 sha256、单次、有到期、行锁）、`billing/payment-webhook`（HMAC-SHA256，±300 秒窗口，secret 不足 32 字节直接 fail-closed）。没有无鉴权的业务写入路由。
- **开发档自动登录只在 dev server**：中间件 `apply: 'serve'`，要求 POST + 回环 + Host 与 Origin 一致，凭据只从被忽略的 `.local/deployment-login.json` 读、从不进浏览器、文件 0600。生产构建里这段代码不存在。
- **沙箱**：强制 mTLS（TLS1.3 + RequireAndVerifyClientCert），共享 token ≥32 字节且常量时间比较；runsc `--network=none`、uid 65532、capabilities 全空、noNewPrivileges、`RLIMIT_NOFILE 128 / NPROC 64 / FSIZE 16MB / CPU 60s`、内存 1 GiB、只读 rootfs、输出 tmpfs 16 MiB 且 ro-remount。
- **密钥**：已跟踪的 112 个文件扫 sk-/AKIA/PRIVATE KEY/`postgres://…@`/Bearer/JWT → 0 命中；未跟踪的 backend/、scripts/、deploy/、packages/ 同样扫过，干净。`deploy/compose.dev.yaml` 要求 POSTGRES_PASSWORD 必填、端口只绑 127.0.0.1、镜像按 digest 钉住；本机口令是 `randomBytes(32)` 生成，没有默认值回退。
- **暴露面**：API 默认绑 `127.0.0.1`，没有 pprof / expvar；dev server 只监听回环，`server.fs.deny` 覆盖 `.env`、`**/.local/**`、`**/backend/**`（10 月 15 日那次 `/@fs` 泄露已修）。

### 2.4 本轮明确没验证的（不要当成已排除）

1. 社区上传 MP4 走 ffmpeg/ffprobe 的解析器漏洞（堆溢出之类）——需要 fuzz 或真实样本。
2. ffprobe 缺白名单能否真变成 SSRF / 本地文件读——需要真实跑一次 ffprobe，本轮只读约束下没跑。
3. 命令层 `CanEdit` 是否对 600+ 命令类型逐类强制（`data/commands.go` 53 KB 未逐条审计）。
4. 渲染/预览票据下载（`tickets/{ticketID}/file`）是否绑 workspace。
5. MCP 工具级授权。
6. LLM 提示注入对工具准入的实际影响。
7. 会员档位到功能的门控、跨 workspace 协作分支的权限判定。
8. 部署配置（反向代理、监听覆盖）仓库里没找到，2.1 里"代理终止 TLS"是按常见部署推断。
9. Go 依赖 CVE（govulncheck 未安装）。

## 三、还没做完的

### 3.1 卡在"仓库里没有的配置/文件"，不是代码没写

| 项 | 证据 | 现在的结果 |
| --- | --- | --- |
| 图文导出 PNG / JPG / ZIP（A-07、A-08、A-09、C-08） | `backend/renderer/renderer-profile.json` 不存在；四个 renderer 的 `readProfile` 都用它，`create-profile.mjs` 才生成 | 导出失败，没有文件 |
| 成片 MP4（B-10、B-11、E-03） | [server.go:204-210](../../backend/internal/httpapi/server.go#L204) 在 `RenderHandler == nil` 时直接回"视频渲染尚未配置" | 时间线检查通过后仍显示"成片导出还没有接上" |
| 用已采用首帧出的视频（M3、B-03） | 网关支持首帧（`gateway/video_providers.go:63` 认 `adaptive`/`required`），但节点底栏那条发的是固定画幅 | 普通入口停住，只有 30 秒授权链跑出过六段 |

这三项按项目自己的决定是"不在仓库里生成那份配置、不用别的图冒充"，所以它们是**等待**，不是漏写。

### 3.2 写完了但没被真实验收过

- **社区**：`089`/`090` 迁移、`backend/internal/community`、`community_http.go`、67 KB 的 `web/components/community/community-app.tsx` 都在。缺的是一次用隔离账号走完发布→评论→点赞→收藏→关注→推荐，以及人气页。`docs/testing` 里没有社区验收报告。
- **10 月 19 日这几刀**（报价接按钮、发行探针、人气值、工作细节单、画布日志、首页 18 号、节点底栏、导演台）：文档自己写的是"已接页面，未在登录后点过"。本轮只验到代码在（例如 `canvasLog` 已经真的被 `web/components/workbench.tsx` 调用，文档里那句"画布页面还没调用"已经过期）。
- **30 秒链**：文件链通过，创意连续性失败（第 2 镜机器人换型、第 4–6 镜门廊灯具漂移、左右手与道具状态不连续、第 5 镜灯提前亮、声线没分角色）。这是产品质量问题，不是接线问题。
- **10 分钟**：三张回执停在 `waiting_external`，没有供应商请求号，不能改本地状态也不能换编号重发。
- **500 MB 续传只留一个素材**（C-03）、**200 卡 500 线拖动 p95 ≤ 50 ms**（C-09）：只有机制，没有测量记录。

### 3.3 明确没做

- 隐式生成标识与可见角标（A-04 规格里有，页面没有）。
- 批量提交前的整批额度拦截（现在超额的后续受理被拒）。
- 退款只退没用掉的部分、每日/体验额度自动发给普通账户、收银台适配器（支付宝/微信/银行卡）。
- 深设计那一层：制作卡与结果集合、类型化端口与 InputBundle、提交前"实际发给模型的输入"对照、五种批处理、宫格切分与拉片证据、尾帧与区间重拍、三维预演进成片、J/L 切、多机位。
- R2–R6 的商品视觉、拉片、漫画、课程、方法平台：库里有接口，R1 页面没有入口（这是刻意的，不是遗漏）。
- 片场：上传模型、全景背景、场景版本、第二机位只让相关控制材料过期。
- 沙箱：远程证书轮换、故障转移、watchdog 前空挂载的自动 GC。

## 四、工程卫生（比上面任何一条都更容易出事）

| 事实 | 影响 |
| --- | --- |
| 278 个未提交改动，其中 **backend/、scripts/、deploy/、packages/ 整体未跟踪**（当前索引只有 112 个文件，全是 `web/*`） | 没有 commit 就没有回滚点。一次误操作 `git checkout` / `git clean` 就能毁掉整个后端。这也是"已跟踪文件里没有密钥"这条结论覆盖面很窄的原因 |
| 仓库 **0 个 tag**，`VERSION` 未跟踪 | `0.4.0` 只是磁盘上的字符串，`release:check` 会一直红 |
| 本机 8790 的 API/worker 是 10/19 13:52 编译并启动的，而 backend 源码最后改动到 10/19 18:22 | 正在跑的开发服务比磁盘代码旧约 4.5 小时。文档里"生成被拒绝后同一镜头可以再生成""/health/version 探针"都还不在这两个进程里。要新行为必须重启这两个进程（不要动别的会话的服务） |
| `docs/design/2026-10-19-features-and-progress.md` 与 `.wolf/STATUS.md` 已落后于代码 | 例如"画布日志还没接到页面"已经不成立；STATUS 里"tsc 那处既有 node-prompt 比较错误"也已经换成 `hot-templates.tsx` 的 `preset` 错误。照文档排期会做重复工 |
| CLI 目录少一个操作 | 任何走 CLI/MCP 的自动化会因为摘要校验失败而停在前一步 |

## 五、建议顺序

1. 先把三道红闸门修掉（三处都是小改）：`hot-templates.tsx:38` 改用判别式直接收窄、`workbook.typeface` 给空串默认、`node scripts/update-cli-catalog.mjs` 重新生成。不修这三条，任何"整仓通过"都写不出来。
2. 把磁盘上的代码提交成一次 commit（哪怕只为有一个回滚点），再谈打 `v0.4.0`。
3. 重启本机 8790 的 API 与它的 worker，让"生成被拒绝后同一镜头可以再生成"和 `/health/version` 生效。
4. 安全项按"最便宜且收益最大"排：`vite` 升到 8.3.4 + `npm audit fix`；`.gitignore` 补 `*.key`/`credentials*`/`private.json`；`ffprobe` 两处补白名单；登录限流加 IP 维度（同时处理 `RealIP` 信任）；cookie `Secure` 改显式开关；Temporal 加 TLS/API key。
5. 社区用隔离账号做一次真实验收并出报告；这是现在唯一"实现完了、一次都没点过"的大模块。
6. 图文导出与成片：等真实画板配置和已编译渲染计划，不要为了过验收临时生成一份。

## 六、这份审计的边界

- 只通过读代码和跑本地测试判定，没有在运行中的服务上做攻击复现，没有起新服务，没有调用付费模型。
- 覆盖率不等于穷举：认证与授权按路由分组 + 抽查判定，命令层 600+ 类型没有逐条看。
- 依赖漏洞是 `npm audit` 的口径；Go 侧没有 govulncheck，CVE 未验证。
- 结论对应"磁盘上的 278 个未提交改动"，不对应任何已发布版本。

## 七、2026-10-20 已修（本节是审计之后补的）

用户确认后把三道红闸门修掉了，没有改业务行为、没有动后端。修完复测：

| 项 | 改动 | 复测 |
| --- | --- | --- |
| 类型检查 / 构建 | [hot-templates.tsx:38](../../web/components/director/hot-templates.tsx#L38) 改成直接用判别式 `item.action.type === 'director'` 收窄，不再依赖布尔变量的别名收窄 | `npm run typecheck` 通过；`npm run build` 通过（tsc + vite，2185 模块，仅剩原有的 chunk 体积告警） |
| 分镜卡新位置 | 修 `workbook.typeface` 之后暴露出第二个失败（见下）。[studio.ts](../../web/lib/studio.ts) 的 `nextShotPosition` 改用固定步长 `SHOT_NEW_CARD_PITCH = 320`，判定也用同一步长 | `web/scripts/test-studio.mjs` PASS |
| 分镜卡的 typeface 默认值 | [studio.ts:501](../../web/lib/studio.ts#L501)、[:529](../../web/lib/studio.ts#L529) 的 `workbook` 补 `typeface: ''`，与 `parseProjects` 的归一化对齐 | 序列化/反序列化恒等；`web` 测试 111 文件 1732 项全过 |
| CLI 目录 | `node scripts/update-cli-catalog.mjs` 重新生成 | `cli:catalog:check` 通过；`npm test` 164 通过 / 4 条件跳过 / 0 失败 |

**被掩盖的第四个问题**：`test-studio.mjs` 在 typeface 那条就停了，所以第 87 行的 "New shots must occupy an empty area" 从来没跑到。竖幅（9:16）卡只有 225 宽，`nextShotPosition` 按自身宽度步进 273 就把新卡放到第三列旁边，而画布约定新卡与已有卡至少隔 310 或一整行加 80。这条在页面上表现为"新加分镜和已有的挤在一起"，现在按固定步长修好。

文档里过期的目录数字也一并改成 635 操作 / 581 路径 / 1718 schema：[功能与进度 §11](../design/2026-10-19-features-and-progress.md)、[模块设计方案](../design/模块设计方案.md) 两处。

还没做：`npm run e2e`（Playwright，需要起服务）与 `npm run test:backend:db`（需要隔离 PG/Temporal）本轮没跑；安全项按第 2.1 节的建议顺序留着，一条都没改。
