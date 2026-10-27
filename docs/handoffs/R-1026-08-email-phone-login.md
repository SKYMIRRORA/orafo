# R-1026-08 邮箱与手机登录交接

2026-10-26，America/Los_Angeles。本轮用户原话：“设计好邮箱登录和手机登录方案 管理员可以配置启用支持邮箱登录和手机登录 默认先不启用 设计好你开发完善 并更新到主分支”；补充：“继续 记得想到周全 开发的周全一点”。本文件是本轮摘要，不冒充完整聊天。

- 目标与设计：[邮箱与手机登录](../design/2026-10-26-email-phone-login.md)，复用原账户/工作室与 30 天会话。
- 授权：设计、开发、验证并交付 GitHub master；不启用真实外发渠道、不冒充共享服务已部署。
- 工作区：`C:\Users\qianye\Documents\ChatGPT\orafo-login-methods`，分支 `codex/r1026-login-methods`，初始基线 `6dbd3854`。原目录 `orafo` 的 master、未提交开发和运行数据保持原现场。
- 分工：数据层/迁移、投递模块、前端分别独立文件；主代理负责 HTTP、整合、文档、验证和推送。GitHub origin 为日常主仓，Gitee 未操作。

## 已确认决定

邮箱与手机开关独立且默认 false。管理员由现有服务端 `ORAFO_DEVELOPER_USER_IDS` 授权，普通 workspace owner 无权修改。使用已绑定验证码登录，先原账户密码登录后绑定/替换/解除；不自动注册或按昵称合并。SMTP 与 HTTPS 短信转发服务由部署环境配置，未就绪不可开启。OTP 一次发送、五分钟有效、数据库限流；失败或未知不自动重发，关开版本失效。

## 证据与剩余项

| 检查 | 环境与结果 | 边界 |
| --- | --- | --- |
| 基线与远程 | fresh fetch origin；独立工作树基于 6dbd3854 | 未改原共享脏树 |
| PostgreSQL | 新专用 `orafo-contact-auth-20261026-pg`，127.0.0.1:55453；每例独立 schema | 仅合成账户，原主库/卷保持 |
| 数据与接口 | 同一独立库真实data回归16项通过、0跳过；HTTP回归16项含子例通过、0跳过，新增错误私有证明400后整链再验12.746s通过 | 包含原密码/邀请码/会话/权限；不是共享部署 |
| 正常页面整链 | `http://contact-auth.localhost:5351`→本轮独立8849/API→专用PG，7组整链通过；5次模拟发送、0模型Run，最终email/phone均false | 仅投递模块mock，其余为正常AuthGate/个人中心/开发者中心及真实后端；不是第三方真实收信 |
| 页面回归与构建 | 17/17 Playwright通过，1280/390/320及键盘/草稿/CAS/跨账号；完整tsc+Vite2828通过；全前端4490通过/3原跳过，studio附加检查通过 | 独立验证；新视觉待用户评阅 |
| 加密投递 | 9顶层/46子例共55项本地协议测试通过、0跳过；含真实TLS/STARTTLS SMTP、HTTPS、证书/跳转/取消/重复发送边界 | 只本地TLS模拟服务，无外部邮件/短信；Windows无gcc/CGO，未跑-race |
| 合同与CLI | OpenAPI/类型/814个实际注册操作及CLI目录已重建并check通过；全CLI381通过/4原条件跳过 | 不把API合同当真实外发 |
| Go构建与静态 | Go1.26.10 `go build ./...`通过；新投递包go vet通过，受影响包`go vet -composites=false`通过 | 默认完整vet被原story_method_source_test.go的21处跨包未具名字段告警阻挡，文件未改，未称全vet通过 |
| 真实邮件 / 短信 | 未运行；渠道保持关闭 | 无真实发送凭据或投递验收 |
| 主线提交与远端回读 | 待本轮验证后写实际 SHA | 不把本地修改冒充已交付 |

接手时先查本文件和最新台账。开发完成后仍需部署者提供正式发送服务配置、受控更新 API 与迁移，再由管理员明确启用并做小范围真实投递验收；源码交付不代表本机主页面/另一台电脑或服务已运行新版。

## 实际修复与保留边界

集成基线更新：提交前主线新增原生写作流程`ed8982e5`（含`139_drama_writing_plan_handoff.sql`），本任务在自己的独立分支正常合并、保双方源码和记录。登录迁移顺延为`140_contact_auth.sql`，原139登录仅本轮先前隔离测试使用、未共享部署；最终按140新库复验。初始功能提交`edcdccbf`保留，不改写主线历史。合后重新生成双方OpenAPI/类型/CLI目录与功能投影，再做构建及回归。

复跑：根目录`npm run build`、`npm run test -w orafo-web`、`npm run test:cli`，登录专用浏览器套件运行`npx playwright test -c e2e/contact-auth.config.ts`（先由该配置构建独立夹具，不混进默认共享主站e2e）。后端在`backend`下运行`go test ./internal/contactdelivery -count=1`；data/httpapi真实专项先设置专用`ORAFO_TEST_DATABASE_URL`再运行`go test ./internal/data ./internal/httpapi -run 'TestContact|TestLogin|TestRegister|TestSession|TestHTTPOptionalRegistration|TestInvitations|TestInvitationExpiry' -count=1`，不得指向用户运行数据库。

- 私有绑定/解除输错密码或验证码不再触发全局401会话恢复，使用`contact_verification_failed`业务400；当前会话和草稿保持。
- 已知未发送的400不会误等60秒，网络/供应商未知、429保持等待且单次POST；用途/账号/地址变化不接旧回执。
- 手机前端验证与后端大陆11位→+86、E.164 8–15位规则已对齐；邮箱别名和点号不合并。
- 管理员关停一项不被另一项的发送服务故障耦合阻挡；焦点刷新权限时不丢管理员未保存选择。
- SMTP取消捕获原始不可变连接，保TLS证书/主机校验，无明文回退；中文正文quoted-printable，不依赖8BITMIME。DATA明确受理后QUIT丢失不重发，受理回执丢失保未知。
- 早期复用旧依赖导致tsc失败，改为独立npm install:ci后全构建通过；浏览器时钟/主机代理及本地服务器取消测试夹具问题已修，保原失败日志在.local。新OpenAPI测试曾将路径parameters当操作，修测试后真实HTTP/完整路由合同通过；未修改他任务源码来掩盖告警。
- 原目录、其他worktree、共享API/worker/DB与数据不变；本轮Vite5351已停止，8849及专用PG在最终验证后仅停止本任务进程/容器。`.local`与截图、测试数据库/凭据不入Git。
