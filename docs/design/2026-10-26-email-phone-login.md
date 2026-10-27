# 邮箱与手机登录 R-1026-09

2026-10-26，America/Los_Angeles。用户要求：“设计好邮箱登录和手机登录方案 管理员可以配置启用支持邮箱登录和手机登录 默认先不启用 设计好你开发完善 并更新到主分支”；随后要求想到周全、开发周全。源码和隔离整链验收已完成，验证、主线交付与真实渠道启用分别记录在[任务交接](../handoffs/R-1026-09-email-phone-login.md)。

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
