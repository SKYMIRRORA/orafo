# 2026-10-27 安全复核与修复

本次接续 R-1026-07。初始源码为 GitHub `origin/master=2b18ba789cf671121b59a041fd09ed12c344de01`，实施目录为独立 `branch-audit-20261027` 工作树。原本机和第二电脑的工作目录、数据库、模型调用与运行服务不在本文件的通过范围内。公共计划和交付回执由本轮总交接负责。

## 实际修复

### 反向代理后的会话 Cookie

复核了旧问题 `session-cookie-secure-proxy-20261020`。原代码仅凭 `r.TLS != nil` 设置 Secure，TLS 在代理终止、API 收到 HTTP 时无法强制安全 Cookie；退出时另造的清除 Cookie 也没有 Secure。

新增 `ORAFO_COOKIE_SECURE`，API 启动时解析一次并保存在 `Server.SecureSessionCookies`。`true` 强制 Secure；未设置或 `false` 保留当前本地 HTTP 开发兼容。直接 TLS 始终 Secure，不能被 `false` 降级。非法布尔值在打开数据库前使启动退出，日志只写变量名与固定错误，不回显变量内容。

初始设置、注册、登录、续期、接受邀请、切换工作室及退出使用同一 Cookie 策略。保持原名称、host-only、`Path=/`、HttpOnly、SameSite=Lax 和 30 天期限。代码不信任客户端的 `Forwarded`、`X-Forwarded-Proto`。本轮没有替部署目录修改环境变量；生产反代仍须配置 HTTPS 与 `ORAFO_COOKIE_SECURE=true` 后按实际版本部署核对。

依据：[Go Request.TLS](https://pkg.go.dev/net/http#Request) 表示 API 收到连接的 TLS 状态；[MDN Set-Cookie Secure](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie#secure) 说明该属性限制浏览器通过 HTTPS 发送 Cookie。配置项提供可信的服务端强制策略，不把任意转发头当作代理授权。

### Go 标准库与 HTTP/2 安全版本

使用官方 `govulncheck v1.9.0`、`https://vuln.go.dev` 数据库对当前 `backend` 的 `./...` 做源码符号扫描。初始工具链为 `go1.26.4 windows/amd64`，`x/net v0.58.0`。扫描输出有 931 条 finding，其中 859 条包含可达函数，按公告去重为 23 组。标准库命中全部 23 组，`x/net/http2` 另命中其中 4 组，两者不能相加当作 27 个不同漏洞。

JSON 协议会输出供工具处理的原始事件，进程 exit 0 不能作为“零漏洞”的依据；本轮解析了 `finding` 的函数、模块、版本与调用轨迹，未将数据库返回的已修历史 OSV 都算作本项目漏洞。调用可达也不等于每一条都已构造端到端攻击。

| 官方公告 | 当前源码触达范围 | 1.26 系列修复下限 |
| --- | --- | --- |
| [GO-2026-4970](https://pkg.go.dev/vuln/GO-2026-4970) | os 根目录与符号链接处理 | 1.26.5 |
| [GO-2026-5856](https://pkg.go.dev/vuln/GO-2026-5856) | crypto/tls ECH | 1.26.5 |
| [GO-2026-5026](https://pkg.go.dev/vuln/GO-2026-5026) | 标准库 IDNA 校验 | 1.26.6 |
| [GO-2026-5972](https://pkg.go.dev/vuln/GO-2026-5972) | encoding/asn1 递归 | 1.26.6 |
| [GO-2026-6088](https://pkg.go.dev/vuln/GO-2026-6088) | encoding/xml 解码 | 1.26.6 |
| [GO-2026-6089](https://pkg.go.dev/vuln/GO-2026-6089) | net/http 明文 HTTP/2 超时 | 1.26.6 |
| [GO-2026-6090](https://pkg.go.dev/vuln/GO-2026-6090) | crypto/tls 握手后消息 | 1.26.6 |
| [GO-2026-6091](https://pkg.go.dev/vuln/GO-2026-6091) | html/template JavaScript 正则上下文 | 1.26.6 |
| [GO-2026-6218](https://pkg.go.dev/vuln/GO-2026-6218) | net/url 相对路径解析 | 1.26.6 |
| [GO-2026-6599](https://pkg.go.dev/vuln/GO-2026-6599) | html/template 连续模板表达式 | 1.26.9 |
| [GO-2026-6600](https://pkg.go.dev/vuln/GO-2026-6600) | html/template yield 上下文 | 1.26.9 |
| [GO-2026-6603](https://pkg.go.dev/vuln/GO-2026-6603) | HTTP/2 Trailer 内存限制；含 x/net | 1.26.9；x/net 0.60.0 |
| [GO-2026-6604](https://pkg.go.dev/vuln/GO-2026-6604) | Windows os.Root 目录 junction | 1.26.9 |
| [GO-2026-6605](https://pkg.go.dev/vuln/GO-2026-6605) | HTTP/1 CONNECT 客户端同步 | 1.26.9 |
| [GO-2026-6607](https://pkg.go.dev/vuln/GO-2026-6607) | TLS ECH 引用校验 | 1.26.9 |
| [GO-2026-6608](https://pkg.go.dev/vuln/GO-2026-6608) | MIME 头内存限制 | 1.26.9 |
| [GO-2026-6609](https://pkg.go.dev/vuln/GO-2026-6609) | HTTP Range 大小限制 | 1.26.9 |
| [GO-2026-6610](https://pkg.go.dev/vuln/GO-2026-6610) | HTTP/2 客户端帧相关头校验 | 1.26.9 |
| [GO-2026-6611](https://pkg.go.dev/vuln/GO-2026-6611) | HTTP/2 窗口变化 CPU 消耗；含 x/net | 1.26.9；x/net 0.60.0 |
| [GO-2026-6612](https://pkg.go.dev/vuln/GO-2026-6612) | HTTP/2 流控返还；含 x/net | 1.26.9；x/net 0.60.0 |
| [GO-2026-6613](https://pkg.go.dev/vuln/GO-2026-6613) | HTTP/1 CONNECT 服务端同步 | 1.26.9 |
| [GO-2026-6617](https://pkg.go.dev/vuln/GO-2026-6617) | HTTP/2 HPACK 编码竞争；含 x/net | 1.26.9；x/net 0.60.0 |
| [GO-2026-6809](https://pkg.go.dev/vuln/GO-2026-6809) | crypto/x509 失信中间证书 | 1.26.10 |

共同最低安全组合为 Go 1.26.10 和 `golang.org/x/net v0.60.0`。官方[下载目录](https://go.dev/dl/)与[版本记录](https://go.dev/doc/devel/release#go1.26.minor)已列出 1.26.10。保持 1.26 系列，未跨到 1.27，也没有降级或忽略公告。

`backend/go.mod` 最低 Go 版本升至 1.26.10，`x/net` 从 0.58.0 升至 0.60.0，`go.sum` 记录对应官方模块校验。工具链通过进程内 `GOTOOLCHAIN=go1.26.10` 取得，未替换全局安装或旧服务二进制。CI 从 go.mod 选版本，并新增固定 `govulncheck v1.9.0` 的普通文本退出状态检查和 Cookie 专项回归。

专用 Python sandbox 构建镜像及隔离渲染测试编译镜像固定为官方 `golang:1.26.10@sha256:24a707af49702fa44f02785475d02fb752f6982d3e9c0afb7696e1f0204e7ce9`。摘要用 `docker buildx imagetools inspect golang:1.26.10` 从官方注册表实读。没有重建或替换运行中的容器，不能据源码默认值宣称旧部署已免受上述问题影响。

## 验证记录

| 验证 | 本轮实际结果 | 范围 |
| --- | --- | --- |
| `npm audit --package-lock-only --json` | info/low/moderate/high/critical 全部 0 | 当前锁文件公告，不是全系统无漏洞证明 |
| Cookie 30 天、传输策略、配置解析与启动失败检查 | Go 1.26.10 的 4 顶层、6 子例通过，无失败或跳过；原 1.26.4 通过记录另留 | 包含 HTTP/TLS、强制开关、两方向伪造转发头、真实退出 handler，以及坏配置在数据库前退出且不回显值 |
| Cookie 旧行为负控 | 仅通过私有 Go overlay 恢复旧 Secure/退出决策，相同测试出现 3 个预期失败子例；真实源文件未被改写 | 分别捕获直接 TLS 退出、代理 TLS 登录和强制 TLS 退出的原缺口 |
| `node --test scripts/renderer-test-env.test.mjs` | 15/15 通过，0 skip | 编译镜像固定后原测试环境机制；未启动真实 renderer |
| Go 1.26.10 `go build ./...` | exit 0，通过 | 本轮最低安全版本和 x/net 0.60.0 的最终组合 |
| Go 1.26.10 原 CI 六包回归 | 1150 测试/子例 PASS，6 包 PASS，0 FAIL，13 原外部条件 skip | domain/netpolicy/gateway/webread/knowledge/council；显式关闭模型、真实公网/MTLS、共享数据库和历史 preflight 输入，不把条件跳过算通过 |
| 修复后 Windows 官方公告扫描 | exit 0；0 可达漏洞、0 导入包漏洞，1 条仅 required 模块公告 | Go 1.26.10、x/net 0.60.0、govulncheck 1.9.0；普通文本结果，不以 JSON exit 0 代替 |
| 修复后 Linux 官方公告扫描 | exit 0；0 可达漏洞、0 导入包漏洞，同一条仅 required 模块公告保留 | Windows 原生 scanner 对 Linux/amd64、CGO_ENABLED=0、Go 1.26.10 的源码依赖与调用图做扫描，不执行 Linux 二进制或冒充真实容器部署 |

原始 JSON、普通文本扫描、测试输出和摘要保存在本次工作树被忽略的 `.local/security-review-20261027/`，不把原始调用轨迹和本机路径作为产品资料发布。

Windows 修复后仍提示的模块公告是 [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932)。另在 `backend/cmd/api` 执行 `govulncheck -scan module -show verbose`，实核只报这一条、`x/crypto v0.57.0`、`Fixed in: N/A`；module 扫描按其更宽的判断层级返回 exit 3，不能与完整 symbol 扫描的 exit 0 混为一次失败或一次清零。官方将 `x/crypto/openpgp` 及其子包标为所有版本均不安全且无已知修复版；本项目需要同模块的 bcrypt，但未导入公告所列 OpenPGP 包，完整扫描导入包层与调用层均为 0。此项不能靠无目标升级声称清除，也不能据 module 层提示写成密码哈希调用已中招；后续若要接 OpenPGP，须另选维护中的实现再审查。

## 保留的明确边界

本轮重新核对了鉴权与 workspace 检查、开发者白名单、CLI 持久 intent、上传分片与下载完整性、统一出站地址策略，以及媒体 probe 的协议/格式白名单。已修的固定文件 probe 白名单不再按旧报告重复列为缺失，未新增确定的跨 workspace 绕过结论。

登录限制仍按用户名保留 8 次 / 15 分钟窗口，缺少可信网络来源与全局节流；`middleware.RealIP` 当前也未限制可信代理。这两项应作为同一个后续认证抗滥用任务处理，先固定网络信任边界再设计双维度限制，不能直接使用可伪造转发头做限流依据。本次不改现有 owner 登录窗口或数据库模式。

Temporal 当前连接默认仍依赖本机地址/网络边界，没有据源码连接参数证明远程共享集群已启用 TLS/mTLS。本轮没有改真实集群、namespace 或原运行记录。公网/远程部署应在既有运行维护窗口单独验证。

上述结论限定于本轮源代码与公告数据库时点。真实主服务更新、第二实体电脑构建/接收、现有用户会话与代理配置、商业媒体质量和费用/采用/unknown 门禁各按原任务验收。

## 最小安全冻结 C4

远端b6/23c经固定Git对象取回后，确认25路径中有有效遗漏，未以旧别名忽略。按当前主线窄移植资产发布/私有缓存/消息草稿与媒体取消，保本轮新Cookie、Go1.26.10和CLI私有短锁/原生ACL竞态；CLI只再补Node计时器2147483647毫秒上界，拒绝超大值在第一次账号/Run读取或生成前失败。未整包回灌旧源。C4不含写作139、联系方式140或新配置启用，不改原Run/费用/unknown，不启动原服务。

已知权限、分支和配额拒绝在CAS/S3正式发布前完成；publisher错误回滚资产/Take/command/event，未知commit/远端结果保原operation，不擅自删除可能已有字节。resumable原预占路径保持，不双计。私有assetFile对200/206/304/416及HEAD/IfRange保no-store并重核权限；不承诺收回先前已下载字节。消息仅恢复未提交输入和原revision，publish=false，不恢复批准；媒体暂停阻止下一写，不撤销已派发命令。

本轮实际：owned PG18.6 10顶层+13子例=23 PASS/0FAIL/0SKIP，两工程配额竞态、发布失败回滚/原ID恢复、旧预占不双计和缓存权限均覆盖；旧C3 server overlay两HTTP顶层+6子例共8个真实反例失败，负控false原件保留，两新容器清理。Web专项33 PASS，完整Web4490 PASS/3原条件skip；独立App14浏览器用例全过、0retry/skip，含1280/390/320和账号/刷新/CAS/unknown，部分在fixture中有明确模拟PATCH，实际主站0业务写。CLI计时器先真实红，再两文件66项全绿/0skip；Go全包构建、Web全类型、Go规范/双TS/805目录重生已通过。私有证据统一在本轮.local，source与所有报告不混用作者历史结果。

候选冻结发现Git raw blob、仓库.gitattributes规定的Windows构建投影与现stable迁移CRLF字节不能混称相同。Migrate源码会去BOM并把CRLF归一LF计算checksum；C3/496的122迁移Git tree相同且规范化checksum相同。原raw/投影门拒绝、归档与清理报告保留，先前C3候选已取消且bin为空，不报已构建。最终候选须固定C4的raw来源、实际构建投影、资源验收和二进制SHA，由唯一维护人按fresh现场切换；此节不是部署回执。

## 合入固定10ce的最终组合验收

本轮将已审的原生写作、用户管理、默认关闭的邮箱/手机登录及知识许可修正正常合入，固定上游10ce0e3281ac1926afb26fa3a8f73fc8478ff189；没有把61路径在途候选直接强并，待原作者完成主线交付后按真实新源复核。生产Go无冲突；asset_file_cache_test的add/add保真实Result.Header与HEAD/IfRange加强断言。原生桥先前的锁序疑点追到中心lockProduction→lockDramaKnowledgePlanTx后排除，未当漏洞或作无效修源。

最终组合真实测试分组：资产PG23与消息App14再次全绿、零跳过；成员/联系人9顶层+2子例=11真PG、投递服务9顶层+46子例=55本地TLS/SMTP/HTTPS均全绿；写作两精确顶层+6子例=8、相邻撤回/unknown来源PG5、纯检查15全绿。写作两用例没有注知识/记忆pin，相邻来源回归另列，不冒同一完整商业链。所有新PG容器与静态预览均精确清理，无共享服务/数据库或真实提供商写入。

全Web4560 PASS/3原条件skip，Go全包构建、全类型与生产构建通过，Go规范/双TS/CLI从实际组合重生为817操作/744路径/2159schema，注册缺/多0；最终Windows源码公告扫描0可达/0导入包，未使用OpenPGP仅模块公告继续保留。CLI完整收尾另按随后实际日志登记。

管理/联系人/知识UI另实跑11+17+19=47例全绿、0skip/retry。首轮管理11例在严格unhandled断言发现两个新增GET缺mock，已只补contacts空列表与methods默认关闭的精确响应、保原断言并用公开配置复验。模拟管理账本有18写，其他fixture也有明确POST/PUT，不能说fixture零写；真实原站未写。Linux CI补消息/联系人浏览器，PG镜像固定本轮实测摘要，新增真实response及联系人PG必跑列表与loopback投递检查，缺顶层或skip会报失败。

源码最新组合包含最终139写作与140联系人；旧139_contact或较早140隔离候选库不能直接复用，正式全功能升级要从实际138完整新备份预演。最小安全C4=c91f0523382dcd1610515cd3354c8c30a2d5db7e有独立manifest/资源74检查/Go1.26.10双bin/CLI离线包，不含139/140；不拿两种候选互相冒名，均不因源码验收自动切换运行。

最小候选总清单本机私有路径C:/Users/qianye/.orafo/platform/candidates/R-1027-01-p0-C4-c91f0523382d-20261027/candidate-manifest.json，SHA256194bbe65bad00ba2ff6b4c579989f6f253b890d2c7f8e6b1909969ebc1728d6a；独立verify为verified-not-deployed。API/worker实际Go1.26.10/x-net0.60并绑定C4，CLI22文件805/57/9工具；runtime迁移122/head138字节等原stable、规范化checksum一致。旧stable二进制仍Go1.26.4，跨聊天协调与唯一维护窗口未获本聊天直接授权前不启停。

最终C5完整CLI实际385 PASS/4原条件skip；后到e189只加普通本地工作台Web，合后68定向与4628全Web/3原skip、全类型/2835构建通过，backend/CLI仍C5字节范围。客户端SSR/恢复测试不当新工作台端到端UI验收，迁移139/140与最小安全C4仍分列。
