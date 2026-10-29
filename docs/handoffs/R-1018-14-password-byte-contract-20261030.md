# R-1018-14：密码 UTF-8 字节契约

2026-10-30（Asia/Singapore），继续原 CLI/MCP 完整覆盖和真实校验任务，不新增需求编号。主站固定 C2 的实际部署回执另见 [2026-10-29 UTC 部署记录](R-1018-14-c2-deployment-20261029.md)；本文件只记录后续密码契约修复，不重置账号或扩大业务权限。

## 已复现的问题与设计

Go 的既有密码验证按原字符串 UTF-8 字节计数。旧 OpenAPI 的 `minLength` / `maxLength` 按 Unicode 字符计数，不能表达该规则。真实离线探针已复现：四个「密」是 12 字节，新账号或省略邀请模式被旧 CLI 误拒；25 个「密」是 75 字节，旧已有账号契约却可放过。ASCII、中文和 emoji 的边界均须分开验证。

修复复用原平台认证和 CLI/SDK/MCP 共用 JSON Schema 校验工厂。Go OpenAPI 明确声明 `x-orafo-min-utf8-bytes` / `x-orafo-max-utf8-bytes`，客户端三种 JSON/multipart/raw 校验实例统一注册两关键字；按原 UTF-8 字节比较，不裁剪、归一化或改写请求。标准字符串长度只保粗界限 1–72 字符。登录方式返回对象中布尔 `password` 不变。

| 入口 | 原规则，仍然保持 |
| --- | --- |
| `/auth/setup`、`/auth/register` | 10–72 字节 |
| `/auth/login` | 1–72 字节，继续支持旧账号 |
| `/invitations/accept` | 显式 existing 为 1–72；new 和省略模式为 10–72；原模式/账号所有权分支保持 |
| `/auth/contacts/code`、`/auth/contacts/{method}/remove` | 原密码 1–72；原 Cookie/CSRF/当前本人校验保持 |

不修改服务器实际密码规则、密码哈希、会话、角色、模型、账本或数据库。OTP 登录与完成绑定使用原 challenge/code，不添加密码。普通登录 UI 与联系入口仍以实际服务端校验为准，不泛称所有页面均已在浏览器实施完整字节校验。

## 当前实施与验收停点

独立 `codex/cli-utf8-contract-20261030` 从固定 e91 C2 建立，正常合入两份同基线 P 固定资源字节与 K 严格原包校验提交，保原历史。复用原精确锁依赖，仅建本树依赖目录 junction，不安装、改写共享依赖。旧 C2 计划动态检查的 26 项阻断、74 项提醒保留，不冒当前主线计划通过。

原三实例关键词与六入口 CLI/MCP 字节矩阵取得真实红例（首轮依赖缺失另列），再实施修复。2026-10-29 UTC 已真实完成以下检查，不沿用原 845 或源码 U1 的旧绿色结果：

- Go 1.26.10 正式生成契约 exit0；五项精确 Go 元数据/路由/边界检查 PASS、0fail/skip，包含六入口与邀请分支专用检查。
- 845 操作、767 路径、2289 schema 重新生成且 unregistered=0；注册路由与 runtimeSources 摘要和原 C2 相同，catalog source SHA256 更新为 `2c5486c35422938e6d79843a65b2ca5ed0b630a76bac56fb340843bab4e8a41f`。
- 固定 openapi-typescript 7.13.0 生成两份类型 exit0，原始输出一致，SHA256 `1262b95d971536e2d278a66654342b6d7b9e3f2b908c800628e4b63af3929278`。一次错误假定的工具路径缺失另保；实际使用现存固定缓存工具，没有下载或安装。
- 两文件定向回归 30/30 PASS、0fail/skip；覆盖六入口、八模式、ASCII/中文/emoji/NFD 原串的上下界，JSON/multipart/raw 共用校验、CLI/MCP 合法 dryRun 与非法写前拒绝、原串不变和密码/token 不泄漏。只有 injected fetch/自有临时合成 session，没有真实认证请求。
- 同一 28 文件完整普通 CLI 后继回归真实 exit0：411 tests、407 PASS、0fail、4 条件 skip。首轮因 private runner 的 PATH 为空，两个 icacls.exe 用例及 git 版本观测失败（404pass/3fail/4skip、exit1），原件保留；只为 child 固定 System32 与 Git/cmd 两个已存在工具目录后完整重跑，未改测试或任何全局路径。第二轮 16:53:42–16:58:13Z，报告 SHA256 `3e0bba4ae5f2e470376f340f5a80a9615d197dab27c5380d2b834c4755b3b839`。护栏记录 198 次自有回环连接、6 次已关闭自有端口拒绝，外网/主站端口尝试为0；四 skip 仍是两 POSIX 条件和两 live opt-in，不冒已运行。
- 严格正式包校验 exit0：22 文件逐源字节核对，精确三 SSE 与全部目录通过，八个 Node 进程网络尝试/实际调用均0。新 `orafo-cli-0.4.0.tgz` 为325,499字节，SHA256 `7cd96ca5b86cbee33934bc27c6ddead832c27ff0fa41094f31abeafee604e7d3`；包验汇总 SHA256 `e70b31281d24b4fa553ab059b575aedb631d973706d076fac7ef42cde0b39cc8`。遵守仓库 VERSION 同步规则，发行基线仍0.4.0，以原包和目录摘要区分补丁，不假称发布了新标签。

独立 candidate `C:/Users/qianye/.orafo/candidates/cli-utf8-bytes-845-20261030-5dbdd03e` 已逐份封存22份包源、原tar、包验、六依赖来源及9份具名元数据源/测试，34文件 staging 摘要 `3be7049772d802969fc06760b89a479f1c9a123e4cf656bd7c7f4feca6df9837`。组件全局安装、实际新 stdio/CLI 字节边界和主线后继860合包仍待独立回执；不将 staging 当安装成功。

原账号恢复仍仅为 [方案](../design/2026-10-29-local-account-recovery.md)，没有执行密码重置。既有 Codex MCP 长连接是否刷新另验；不以新 stdio 进程替代旧连接。共享 API/worker/Web 与 head145 保持，后到 146–152 不由本组件部署执行。

## 2026-10-30 后继U860源码组合验收

2026-10-30（新加坡；实跑10-29 UTC），R-1026-02/R-1018-14密码UTF-8字节契约已在新U源码闭合：正常合固定98b4f56efd9170d23aed36c2bace48c9955924a4，产品提交1d91e12f81d2c0cb0b5a556ba3b241a2bf428cd2，保U860及七份146–152 SQL来源、强K与全部既有UI。六入口及邀请new/省略分支采用正式vendor byte元数据，三AJV实例按原串Buffer.byteLength校验，existing/login原1–72、新建/setup/new/省略原10–72字节不改，Boolean登录方式password不变。正规Go→catalog→双types均实际0，860/781/2350、全部原860 ID/手写排名/反馈分页保持；Go5顶11含/0skip、定向92/0skip、全CLI411=407pass/0fail/4原skip、完整type26.223秒与新2930模块生产build8.640秒均exit0。

此为新U源代码验收：主站API仍C2 e91/head145，本工作没有安装全局CLI、替换运行Go API/Web、执行PG/Ensure/146–152、发模型/费用或改账号。C作者原845组件资格、原red2六选5fail与PATH三项infra红各保时点；本U不借旧C2/U1绿色。独立全局组件安装/新stdio及既有817宿主刷新由唯一维护方另据回执，不能从本源码推定成功；专业本人/独立QA写scope、M3→native/recheck→原稿CAS仍缺门，恢复仅方案/0reset，原6/25/4096/7800不扩。最终只待root任务ref精确回读与CLI最后实读新diff/summary后决定master，未据源码自行发布。 新组合完整CLI报告SHA256 `1e46478c58f17d39a703bc9ec48273dfeb62b29f56a6f8c5d663e85edec8bff0`，28网络回执/198自有连接/6关闭自有端口拒、主站与外网0；与上文C845同数仍为不同源实跑，旧red2六选5fail及PATH3infra红保原件。详细完整SHA/来源见[R02新U段](R-1026-02-main-acceptance.md)。
