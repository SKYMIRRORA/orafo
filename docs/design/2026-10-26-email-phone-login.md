# 邮箱与手机登录 R-1026-09

2026-10-26，America/Los_Angeles。用户要求：“设计好邮箱登录和手机登录方案 管理员可以配置启用支持邮箱登录和手机登录 默认先不启用 设计好你开发完善 并更新到主分支”；随后要求想到周全、开发周全。源码和隔离整链验收已完成，验证、主线交付与真实渠道启用分别记录在[任务交接](../handoffs/R-1026-09-email-phone-login.md)。

2026-10-28接续：用户明确“配置文件写好示例 使用合成数据打通验证流程 完善交互设计”，沿R-1026-09同目标进度前进。本轮配置示例、专用真实本地TLS投递整链及两阶段交互已完成、有边界；14项默认合成检查、普通App七链和24浏览器通过，先前mock证据另留历史。当前进度见文末同日接续与固定交接。

## 用处、位置与接线

| 系统关联 | 设计与实际接入 |
| --- | --- |
| 用处 | 已有创作者可用已验证邮箱或手机号收验证码进入原账户，保留原工程、工作室、订阅与权限。管理员选择是否开放渠道，安装升级不自动开放。 |
| 位置与能力 | 复用 AuthGate、个人中心、开发管理、现有 PostgreSQL 会话与 CSRF。验证码不是注册、密码重置或 MFA；不另建账户体系。 |
| 上游 | 服务端管理员 allowlist、TLS SMTP / HTTPS 短信转发服务、独立 OTP 密钥与持久配置；账户密码注册及邀请流程保持原语义。 |
| 下游 | 验证成功建立原 30 天浏览器会话，进入同一工作台；不会自动创建用户、合并用户或授权工作室。 |
| 接入 | 登录页按真实可用渠道呈现方式；个人中心“登录与安全”绑定/替换/解除；开发管理“登录方式”分别保存邮箱与手机开关。接口如下。 |
| 验收 | 隔离新库从默认关闭，经管理员启用、原账户密码复核绑定、验证码登录到读取同一用户/工作室，再核关闭与旧码失效；真实渠道投递另验。 |

## 身份、开关与数据

邮箱验证码与短信验证码均为便利登录方式。新用户仍使用原账户密码注册，可选邀请码；登录后先绑定地址。公开页说明只适用于已绑定地址，不根据用户名、显示名或个人资料邮箱猜测关联。每人每种渠道最多一个地址；同渠道地址全局唯一。

邮箱仅接受 ASCII 邮箱，整体小写，无点号或 `+tag` 合并。手机接受 E.164（`+` 和国家区号），大陆 11 位手机号规范化为 `+86`。绑定、替换与解除均需浏览器会话、当前工作室有效成员身份、CSRF；绑定/替换请求验证码以及解除必须再次验证当前账户密码。验证码绑定原用途与原用户，不得将绑定码用于登录或替别人绑定。

| 对象 | 权威内容与约束 |
| --- | --- |
| auth_login_settings | 单行、revision CAS、email_enabled=false、phone_enabled=false；仅服务端 allowlist 产品管理员可写。工作室 owner、套餐和浏览器“开发人员”偏好不授予管理权。 |
| auth_verified_contacts | user_id、method、规范化 address、verified_at；(user_id,method) 主键与 (method,address) 唯一约束，不复制用户或工作室。 |
| auth_contact_codes | 随机 challenge ID、用途、渠道、原地址、可空原用户、设置 revision、原工作室成员ID/单调revision快照、HMAC 摘要、pending/delivered/failed/consumed、五分钟失效时间；无明文验证码。 |
| auth_contact_limits | 数据库持久限流，跨进程与重启保持；地址、来源和全局费用上限分别计数，重发不清失败次数。 |
| auth_contact_audit | 设置/绑定/解除的操作者、渠道、设置版本和时间；不记录验证码、密钥或供应商正文。 |

管理员修改任一开关后设置版本前进，原版本所有未用验证码立即失效，包括再次开启后也不能恢复；原已登录会话继续有效。原密码入口始终保留。发送配置未就绪不能开启，公开入口只显示开关启用且本机渠道就绪的方式；验证时再次检查当前就绪状态和数据库开关/原版本。保存冲突保草稿，要求明确重读，不覆盖别处配置。

验证码同时固定签发时的原成员ID与单调revision；验证只接受仍有效、版本未变的原成员，停用再启用也不复活旧码。不用updated_at比较代替版本，因为事务开始时间可能早于验证码、提交却更晚。绑定码还固定原工作室；全站设置保存复核当前浏览器主体所属工作室仍有效，不能借另一工作室的成员身份使用已失效会话。密码复核与原密码登录、邀请接受共用同一失败次数窗口，正确证明后依原规则清零，不能多开一次猜测预算。

## 请求、发送与恢复

| 操作 | 输入 | 输出 | 完成标准与失败边界 |
| --- | --- | --- | --- |
| 读取可用登录方式 | GET /auth/methods | password=true、email、phone | 公开无凭据、无内部地址，默认两个渠道 false。 |
| 管理渠道 | GET / PUT /auth/login-settings | 设置、就绪原因；PUT 带 expectedRevision 和两个布尔值 | 当前管理员浏览器与 CSRF，未就绪拒启，CAS 冲突不写。 |
| 申请登录码 | POST /auth/code/request，method/address | challengeId、expiresAt、retryAfter=60 | 校验格式与限流后一次发送，未绑定地址同样发送等形消息以避免账户枚举，不创建账户。 |
| 验证码登录 | POST /auth/code/login，challengeId/code | 原用户 Session 与 HttpOnly Cookie | 当前设置/用途/地址归属有效，码一次消费与新会话同事务；无绑定、过期、错误或重放统一拒绝。 |
| 查看已绑定地址 | GET /auth/contacts | 仅当前用户已验证地址 | 受保护，不通过公开用户名或资料查询联系人。 |
| 申请绑定码 | POST /auth/contacts/code，method/address/password | 原绑定 challenge 回执 | 密码再次核验与当前成员权限，验证码固定原用户/用途；发送不等于绑定。 |
| 明确绑定/替换 | POST /auth/contacts，challengeId/code | 当前已验证 Contact | 消费验证码与唯一地址保存同事务；别人已占用拒绝，不合并账户。 |
| 明确解除 | POST /auth/contacts/{method}/remove，password | removed=true | 再验证密码，撤销此地址相关待用码；保原密码入口及原会话。 |

验证码用 CSPRNG 产生六位数字、五分钟有效，HMAC-SHA256 绑定 challenge/用途/渠道/地址/码。发送失败或未知结果将原挑战标为失败，保已耗发送限额；系统不自动重发。浏览器丢响应时等待一分钟再由本人明确取新码，不将未知当成功，也不重复原外发。输入地址或登录方式变化时丢弃旧表单回执；已发邮件/短信不能撤回，但原码仍受数据库失效门限制。

发送默认每地址一分钟一次、十五分钟五次，每实际来源十五分钟二十次，全站一天一千次。验证还受地址十五分钟八次与来源十五分钟一百次限制；重发、重启和新 challenge 不能清次数。过期代码与旧限流行做有界清理。OTP、密码与供应商原错误不得写日志或返回浏览器，响应 no-store。

来源限流在 chi.RealIP 之前保留真实连接地址。仅部署者明确配置的 `ORAFO_AUTH_TRUSTED_PROXY_CIDRS` 可提供 X-Forwarded-For，并由右向左跳过可信代理；默认忽略任意伪造转发头。使用反向代理时须写实际可信网络，不能信任整个互联网。

## 部署配置与默认关闭

以下配置通过服务端环境提供，浏览器仅显示就绪原因和开关，不显示密钥。配置读取后本进程固定；改配置需受控重启，所有 API 副本必须使用同一 OTP 密钥与数据库。未提供任何发送凭据时，迁移和服务启动仍正常，两个渠道均不可启用。

| 配置 | 用途 |
| --- | --- |
| ORAFO_DEVELOPER_USER_IDS | 现有服务端产品管理员 UUID allowlist；普通工作室所有者无权设置全站登录。 |
| ORAFO_AUTH_OTP_SECRET | 至少 32 字节的随机独立密钥，用密码生成器产生；不复用用户密码或供应商凭据。更换后旧验证码无法通过。 |
| ORAFO_AUTH_SMTP_HOST / PORT | 正式 SMTP 主机，465 隐式 TLS 或 587 强制 STARTTLS；证书与主机名验证，不降级明文。 |
| ORAFO_AUTH_SMTP_USER / PASSWORD / FROM | 邮箱服务授权账号、密码与发信地址；不得写入 Git 或浏览器。 |
| ORAFO_AUTH_SMS_URL / TOKEN | 受信任运营者配置的 HTTPS 短信发送转发服务和 bearer 凭据；不是最终用户传入的 URL。 |
| ORAFO_AUTH_TRUSTED_PROXY_CIDRS | 可选，仅真实可信反向代理网络，以逗号分隔；没有时使用连接对端限流。 |

短信转发合同：一次 POST，Authorization: Bearer，JSON 含 recipient/code/purpose/expiresInSeconds=300；只有 HTTP 2xx 且 JSON `accepted:true` 才确认受理。服务应将它映射为真实短信供应商的已审批验证码模板，按自身合同计费并做好日志脱敏；不接收重定向，不将供应商内部错误回传给用户。邮件和短信配置就绪只证明本地配置可用，不等于外部投递或用户收到；真实供应商发送需要单独验收。

## 验收与当前边界

必须覆盖默认关闭零外发、普通 owner / bearer / CSRF 拒绝、未就绪拒启、CAS 冲突、原账户两渠道绑定与登录、用途/用户串用、未知地址不注册、错误/过期/重放/并发单消费、重发不清失败数、关闭再开旧码不复活、原密码/邀请/30 天会话与私有账户数据边界。专项结果在交接中更新，不用测试投递冒充真实渠道。

本轮真实普通页面连接独立API/PostgreSQL，已完成默认关闭、管理员依次启用、密码复核绑定邮箱/大陆手机号、双渠道登录、刷新恢复和停用旧码七组整链；只有发送服务模拟，5次模拟发送、0模型Run，最终两个开关均false。另有17浏览器回归（1280/390/320）及真实本地TLS SMTP/STARTTLS/HTTPS协议专项，详见交接。错误密码/绑定码返回业务400，不把有效会话误作过期；确定未发送的400可立即纠正，网络/供应商未知与限流仍保留等待。修改一个渠道时，另一已开启渠道暂未就绪不阻止停用；只有false到true要求服务就绪。

设计依据：[OWASP Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)、[OWASP Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)、[NIST SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html)。邮箱与短信验证码不宣称抗钓鱼 MFA 或高保证级别。

## 2026-10-28 配置示例、合成整链与交互接续

本节为同目标接续的完成记录，整体有边界。原源码交付130b0d48与上述mock隔离验收保留历史；本轮真实本地TLS合成14项、普通App七链、24浏览器与固定源码验证已通过，仍不冒真实第三方投递或用户视觉认可。主线另有唯一CLI维护方的404恢复时点证明，当前运行可达性另见交接；本轮不启停共享API、worker或数据库。

### 配置示例与加载路径

仓库提供不含真实凭据的[登录配置示例](../../backend/auth-login.env.example)。所有配置槽为空，注释示例不是已配置服务。`npm run setup:auth-env`仅向已存在的`backend/.env.local`追加缺失的空槽，保原文件内容与既有值；已存在的空值也不改写，不生成密钥，不创建缺失配置文件，不启动或重启服务。配置由原维护入口单负责人编辑，避免并发追加。`npm run test:auth-config`只验证补缺与隔离规则，不代表发送服务已联通。

| 启动方式 | 实际配置来源 | 使用边界 |
| --- | --- | --- |
| 普通`npm run dev` | 读取`backend/.env.local`，文件中同名值覆盖父shell，空值也会覆盖 | 修改shell变量不能假定覆盖本地文件；确认需要该开发档后才启动，不能接管正在使用的共享主服务。 |
| `npm run dev:test` | 在组装普通测试环境后清空全部`ORAFO_AUTH_*` | 不继承shell或本地配置中的真实邮件/短信服务；专用合成验收另建自己的测试发送配置。 |
| 直接运行Go API或二进制 | 仅接收该进程环境，不自动加载`.env.local` | 部署者通过自己的服务环境注入；复制示例或编辑文件不等于运行进程生效。 |
| 固定`dev-runtime-controller` | 原维护窗口审核并冻结的私有运行配置入口 | 由唯一CLI维护者做原版本/数据保护后的受控更新；不把普通dev的文件更新当成固定运行配置已更新。 |

密钥由部署者私下生成并保存在服务端，同一数据库的所有API副本使用同一随机OTP密钥，不混用各副本临时密钥。轮换前先关闭两个渠道，等已发验证码过期且所有在途发送/验证结束，再由唯一维护窗口统一更新副本；更换后旧验证码失效，不能把轮换当成清会话或清限流。密钥、SMTP授权密码、relay token不入Git、日志、截图或浏览器持久存储。

SMTP仅465隐式TLS或587强制STARTTLS，证书/主机名校验保持，不能为方便接通关闭验证。短信relay为运营者控制的HTTPS地址，一次POST，固定JSON含`recipient`、六位`code`、`purpose`与`expiresInSeconds:300`，须2xx和`accepted:true`才确认；拒绝重定向、URL查询凭据和自动重发。`ORAFO_AUTH_TRUSTED_PROXY_CIDRS`只填实际可信代理的精确网络，直连留空；不得用`0.0.0.0/0`或`::/0`把任意转发头当真实来源。配置就绪只证明本地格式与必需字段，不证明外部供应商受理、投递或收件箱到达。

### 合成验收与界面完善结果

专用`npm run test:auth-synthetic`已完成并实际通过：独占容器PostgreSQL、实际API、本地TLS SMTP和HTTPS短信接收端使用合成账户/地址，经过原Service、真实证书校验、网络受理与数据库状态。当前工具的SMTP走465隐式TLS；原587强制STARTTLS另有先前55项协议专项，不能将两者合称本次14项覆盖。默认模式与普通App的serve模式均已通过并清理；它们证明本地链路，不冒充真实第三方供应商、手机号或收件箱。命令、信任和证据边界见下文与交接。

| 本轮操作 | 输入 | 输出 | 完成结果与边界 |
| --- | --- | --- | --- |
| 补齐配置空槽 | 既有私有`.env.local`与空值示例 | 只追加缺失的空登录项 | 不覆盖旧字节/值、不启服务或渠道；加载方式与固定维护入口写清，正式凭据与受控生效另由部署者完成。 |
| 合成本地投递整链 | 专用PG/API、本地TLS邮件与HTTPS短信端、合成账户 | 发送受理、验证码消费、原账户会话与隔离验证摘要 | 14项已核默认关闭、权限/CSRF、独立启用、绑定、双登录、未知地址不注册、过期/重放/停用与原会话/密码回退；普通App七链另通过，本地真实TLS而非mock，外部投递另验。 |
| 两阶段绑定交互 | 当前密码与新地址，再输入该次验证码 | 明确的收件地址、阶段、倒计时和成功/失败反馈 | 发码后固定原challenge与地址；更换地址需新码，旧绑定到成功前保留；两阶段、收件地址、焦点、过期/未知与重发状态经24专用浏览器及普通App七链验证，用户视觉认可另列。 |
| 管理员当前生效与本页草稿 | 服务器设置快照与尚未保存的选择 | 可区分的已生效/未保存状态及真实就绪原因 | 页面分别显示服务器已生效和本页未保存；CAS冲突保选择、重新读取需明确，24专用浏览器已核；checkbox草稿不冒充服务器启用。 |

实际交互：第一阶段填写地址和当前密码，第二阶段明确显示本次收件地址、验证码输入、五分钟有效期与重发等待。成功发码后焦点进入验证码，返回/取消/完成回到合理入口；不隐式重发、自动提交或采用。已知未发送的400可立即纠正，网络未知/供应商未知/429继续保持等待；验证码过期不可提交，明确重新获取时才发新请求。本轮24项专用浏览器和普通App七链已通过；新视觉仍待用户评阅，旧17项回归保持历史，不混作本轮证据。

### 可重复运行与安全收尾

前置：本机Go1.26.10（匹配`backend/go.mod`）、已启动的本地Docker Engine/默认本地context，以及已缓存的Linux `postgres:18.6-alpine`镜像。工具不自动拉镜像、不使用远端Docker、不继承发送服务凭据或代理/Go overlay；当前实现固定已核的context/endpoint/engine与镜像ID。Go未在常用路径时私下设置`ORAFO_GO_EXECUTABLE`为匹配版本的可执行文件。

从仓库根目录执行：

```powershell
npm run test:auth-config
npm run test:auth-synthetic:guard
npm run test:auth-synthetic
npm run test:contact-auth
```

默认合成工具使用internal专有网络，不发布host端口；PG与发送端仅在其自有容器内部，完成后清理自有容器/网络。`test:contact-auth`是已入库可重复执行的24项专用浏览器命令；本轮普通App七链检查脚本在ignored `.local`，不能冒称为已入库普通App E2E命令。

显式UI联调模式只向主机loopback发布API，先确认示例端口空闲：

```powershell
npm run test:auth-synthetic -- --serve --api-port=8849 --ui-origin=http://contact-auth.localhost:5351
```

`serve`只启动专有后端，不自动启动Web或打开产品渠道；终端ready提供API与private/report路径。UI需另用隔离Web档连接该API并使用固定`contact-auth.localhost:5351` origin，不能复用共享主台。测试CA只装在该子进程信任池，仍校验完整证书链/名称与TLS；不改系统CA或生产信任、不使用insecure skip verify。

正常在runner终端Ctrl+C，或由持私有control proof的本轮操作者明确stop，让runner验证最终双关闭、四Run账表0并收尾。若中断后确有遗留，保持原本地Docker context与engine，使用ready输出的**本次完整run目录**安全清理：

```powershell
npm run test:auth-synthetic -- --cleanup="C:\path\to\orafo\.local\auth-synthetic\<runId>"
```

清理仅检查并操作本工具标签/ID对应的容器与网络；context/engine漂移、目录/文件被换为link或junction时拒绝，不能改用整目录递归删除或删全部Docker对象。`private.json`只保存在ignored `.local/auth-synthetic/<runId>`，报告不含秘密；正常收尾通过持有的文件描述符将private安全截为空文件，保留报告与历史失败。最终本轮默认14项和普通App七链均为前后email/phone=false，`runtime_runs`/`runtime_attempts`/`provider_usage`/`billing_holds`全0，`ownedRuntimeRemoved=true`；不把数据0当共享主站零写证明。
