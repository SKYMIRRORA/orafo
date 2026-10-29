# R-1026-09 邮箱与手机登录交接

## 2026-10-28 19:10–19:12 SGT 静态切换后复验（现行读取结果）

用户原话：“切换好后再验证一下个人中心，打开主页面我看看”。沿R-1026-09同号继续并进度前进。唯一CLI维护方给出正式frontend-ready后，本任务只读复验本人原本地工作室的个人中心，并已在IAB新标签打开、显示及保留`http://localhost:5173/#home`。本次不写产品源码或共享源，不启停服务、不迁移、不执行绑定、发码、配置、注册、退出或模型调用。先前833/Vite与隔离回归是下节注明时点的历史证据。

| 本次复验 | 实际结果与边界 |
| --- | --- |
| 当前静态版本 | 根直接读取`/__orafo/frontend-delivery`为200：release=`f680b9e1231edf823bed01ca350e538f04c3036f0f8972f3cd08d24af8a05ba7`，source=`b86af5fcd66fb575c44a75cdf113b2a937956bd296cc945ac85f64abae929e50`，currentDigest=`b106e9db5a2e25f051b2b198a04551eab961e0e09e7c96c562c0f0025740e2cc`；原`frontend-delivery.json`不作现行权威。根保存`.local/contact-auth/static-serving-metadata.json`。 |
| API与匿名接口 | 根于11:14:50Z直接核同源及8790的`/health/version`，两端200、commit=`6d61511698ed`、dirty=false、head140。两端canary均退出0：methods200、password=true/email=false/phone=false；匿名contacts401而非404。`authenticatedContacts`与`codeSending`仍not_checked，不伪认证HTTP记录。根误试`/api/v1/health/version`的404属于探针路径错误，正确路径为`/health/version`。私有证据`static-api-version-{web,direct}.json`、`static-canary-{web,direct}.json`。 |
| 本人个人中心 | `#account`于11:10:35.089Z fresh reload，并仅点击原“刷新”；两行尚未绑定、两行管理员暂未开放、两个绑定按钮禁用，has404=false、reading=false、overflow=false，fresh errors[]。本人读取依真实DOM验收，未抓认证HTTP、提取Cookie或把匿名401当本人成功状态。截图与安全摘要`static-after-account.png/json`。 |
| 已打开首页 | 新IAB标签6可见并保留，首页标题、创作输入与卡片正常显示，实际生产脚本`/assets/index-D5S_ug_I.js`，overflow=false、errors[]；截图与摘要`static-home.png/json`。原home标签1仍是此前网络错误的data页，CUA绑定被URL策略拦下，未绕过，改为打开同origin新标签；该旧页不作当前连通失败。原Chrome导入dialog未动。 |
| 维护窗口与范围 | 本人GET/导航窗为11:10:24–11:12:18 UTC，已告CLI维护方用于原会话TTL/Touch归因；其静态稳定报告与本任务实页验收分列，本任务未另跑稳定窗口。这里只确认当前个人中心读取和首页显示，不冒R09真实投递/绑定写、其他新交互、整个平台或R25商业验收通过。 |
| 源码与后续交付 | 根先正常快进main`a8b5d33a`，保后到R09合成投递与其他任务源码、active排程及原source/delivery来源；本次仅补实际读取回执，不将更大任务改成completed或冒另一机ACK。先前本任务最后主线回执`2b5ef9ea9c959529369f640fa2260980719ebc92`已双ref回读；本次记录沿正常Git历史交付，不预填自身SHA。 |

## 2026-10-28 08:37 UTC 首轮404恢复（历史，主线交付已回读）

用户本轮逐字原话：“把个人中心登录绑定接口的404也修好，验证后更新到主页面并提交主分支”。沿原R-1026-09同号继续，不新编号或标被改口。当前GET404已恢复并在本人原工作室主页面验证，解除R-1026-05摘要中的该404边界；旧错误时点和下文10-26源码/隔离验证仍保历史，不倒写旧通过或扩大成全部平台已验。本轮主线交付9ebc84e7已实际推送并双ref回读，后续回执沿正常Git历史。

本轮工作树为`home-unity-final-20261028/orafo`，分支`codex/login-binding-404-20261028`，从main`27e95a83`接续后正常保留新main`4564ec65`形成`0a49c968`，双方contactdelivery与文档事实保留。CLI唯一维护方执行共享生命周期/迁移，根协调并核实际版本、只读HTTP和本人页面；本次仅补最终记录，不写产品源码或actual。Web相对27e95a83全目录零delta，原17浏览器仍对应同源前端。

### 当前已确认发现

| 层次 | 事实与当前状态 |
| --- | --- |
| 主线源码 | 已有contacts/methods真实读取路由与`140_contact_auth.sql`，个人中心UI读取路径正确，不需要以假数据绕过错误。 |
| 修复前运行快照 | API源码前缀496ba、进程91604，迁移138；直连与5173转发均404，主线已有能力不能冒称正在运行。 |
| 当前运行接入 | CLI唯一维护方已完成备份、owned恢复预演、139/140迁移与新API/worker切换；actual=`83333f4b5180aef577ced9ef5f11f4b1cf39e4a9`、Go1.26.10，API34668/worker89220/Sup44216，原Web48500保持。根直接GET health/version核commit/head140/dirty=false；当前359表、124ledger。 |
| 本轮边界 | email/phone继续独立默认false；主站验收不发真实验证码、不改真实绑定或管理员配置，不伪200、不将catch404转换为空contacts/默认已就绪。原本机数据、账户、Run/unknown及费用采用门保持。 |

### 六项系统关联

| 关联 | 本轮安排 |
| --- | --- |
| 用处 | 修复原个人中心“登录与安全”的真实GET404，让用户沿原读取看到本人绑定与渠道状态；现在本人原工作室fresh页面已正常显示，未以空绑定或伪200掩盖错误。 |
| 位置与能力 | 原邮箱/手机登录模块与个人中心，复用已入主线contacts/methods路由、账户会话和SQL140；修实际API/schema接入缺口，不新建第二套绑定、验证码或管理员配置。 |
| 上游 | 当前登录用户/工作室会话、服务端管理员身份、原账户与schema状态；只依真实接口回执，不从前端fallback伪造已绑定、渠道开关或发送就绪。 |
| 下游 | 用户在个人中心读本人绑定与可用渠道，未来仍须原密码复核、验证和明确绑定动作；登录页继续按原管理员开关及发送就绪判断，本轮不启用外部渠道。 |
| 接入 | 沿唯一CLI维护窗口按既有备份、迁移证明、API版本和HTTP回读流程接入当前源码/schema，保前置迁移与本机原数据。主页面继续调用原真实路由，权限、草稿、Run/unknown、绑定CAS及一次性消费规则不变。 |
| 验收 | 已核actual版本/schema、双地址匿名canary和本人原工作室refresh/fresh DOM，404已消失、渠道双false，未发真实码或写绑定/管理员配置。本人200按源成功分支与真实DOM组合验收，未独立抓认证HTTP或Cookie；早期隔离测试、当前工程回归、维护方保全稳定与本人实页分列。独立static最终前端和商业验收不冒通过。 |

【LOGIN-BINDING-404-QA】23项Node只读canary合同、13项联系人helper及原17浏览器18.8秒通过。`npm run test:contact-auth`明确先build1914模块28.41秒再跑原断言；首次漏build的17导航失败保留于results-missing-build-20261028，原断言未放宽。并入main4ff sender截止期补丁后，根专项Go `TestExpiredDeadlineRejectsBeforeDeliveryTransport`通过2.129秒，不冒全Go。前端web相对27e95a83零delta，原17仍同源。实际API/5173初始methods404日志保修前证据；恢复后两个地址的匿名canary均PASS，详情见下表，不以隔离通过替代实页。

【LOGIN-BINDING-404-LIVE】实际恢复已核。CLI唯一维护方完成备份/owned预演/139140与API切换，原Web保持；根在ready后直接核health/version、双地址匿名canary与本人原工作室页面。维护方提供的保全、两段稳定和default-off只读证明分别保存，不冒根另跑稳定窗口；原本机数据、Run/unknown及费用采用门保持。

| 实际验收 | 结果与证据边界 |
| --- | --- |
| 双地址只读HTTP | `127.0.0.1:8790/api/v1`与`localhost:5173/api/v1`均PASS：`/auth/methods`200，password=true/email=false/phone=false；无Cookie的`/auth/contacts`401，已不是404。`authenticatedContacts`和`codeSending`仍为not_checked，属于匿名工具边界。证据为`.local/contact-auth/live-after-api.json`、`live-after-web.json`。 |
| 本人主页面 | IAB本人原本地工作室`#account`仅刷新及fresh reload，404消失，两行“尚未绑定/管理员暂未开放”，两个绑定按钮禁用，0溢出。本人读取按真实DOM与源内成功200分支组合验收；IAB没有network捕获工具，未伪造本人HTTP日志或取Cookie。08:37:58Z fresh reload后new console errors[]；旧08:26 Vite model-management HMR错误保历史。最终`.local/contact-auth/live-fresh-account.png`及`live-fresh-console.json`，原before图保留。 |
| 渠道与真实操作 | 维护方08:35:21Z READ ONLY证明emailEnabled=false/phoneEnabled=false/revision1；auth_contact_audit、codes、limits、verified_contacts均0，login_settings为1。未注册、未发真实码、未绑定、未改管理员配置、未调模型；不把匿名canary或DOM恢复当真实投递/绑定写已验。 |
| 关键源码范围 | 根核本轮6个关键生产路径（HTTP/data/contactdelivery service/139140/server）HEAD与actual API833源码Git逐字同；833另有5个harness预算文件属于维护方，不冒整个API新树均已纳入本分支。 |
| 保持的独立关口 | 本次GET修复已在主页面正常；R16独立static最终前端、R25商业验收保持原分工与边界，不冒全部平台、生产链或商业质量通过。 |

| 维护方证明 | 实际结果与私有引用 |
| --- | --- |
| 迁移数据保全 | SHA256=`b3037a6c58aaa607e33926f54fb8d9ed980fef5f3cd7e8ef078a1396488811d8`，pass=true；报告时点原354表17081行字段/MD5保留，旧122ledger含applied_at不变，当前359表/124ledger，0errors/0paid。根引用保存在`.local/contact-auth/runtime-preservation-reference.json`，不把该时点证明扩为后续任何SQL零写。 |
| 稳定窗口 | SHA256=`af9ca55f8ddf34c48f4ff81014c2d88ef1b8d3bbe7286170d543cf4880004276`；warmup60295ms，加独立60134ms，restart0，14samples由维护方提供。根仅保存/核摘要，未冒另跑稳定；副本`.local/contact-auth/runtime-stability-proof.json`。 |
| 默认关闭 | 08:35:21Z真实READ ONLY，双false/revision1及上述五表计数；原报告SHA256=`e26a308b89e953efdefe563ec722fbf17fcaf8930ed59991e884f141699454aa`，副本`.local/contact-auth/runtime-default-off-proof.json`。 |

【LOGIN-BINDING-404-GIT】工程工具eca748b7、准备记录071ba67，以及正常保留main4564ec65的合并0a49c968均已推本任务分支`codex/login-binding-404-20261028`，未据此称本轮已交main。当前实际404已修复；已正常atomic push主分支master及任务分支，远端双ref回读均为9ebc84e7a60997cdedc858f7ec5a5b9097ab99f8。本回执的后续整理沿正常Git历史提交，不预填自身SHA；真实外部投递/绑定写、独立static前端和商业验收、另一机源码ACK仍分别保原边界。

## 2026-10-26 原始实施与验证记录（历史）

2026-10-26，America/Los_Angeles。本轮用户原话：“设计好邮箱登录和手机登录方案 管理员可以配置启用支持邮箱登录和手机登录 默认先不启用 设计好你开发完善 并更新到主分支”；补充：“继续 记得想到周全 开发的周全一点”。本文件是本轮摘要，不冒充完整聊天。

## 2026-10-28 配置示例、合成整链与交互接续

- 用户原话：“配置文件写好示例 使用合成数据打通验证流程 完善交互设计”。同目标进度前进，沿R-1026-09，不新编号、不标改口。
- 本轮基线`4564ec652e0e9b427ae7ab1f68f3cfcd315c3122`，独立`codex/r1026-login-methods`接续；源码checkpoint为`3a4001a0ab500c5337fa6b5fb6e3f552bd75842a`，之后正常保留main`2b5ef9ea`的文档/工具记录。新delivery待实际推送回读后由主代理补，不自引未来SHA。既有130b0d48/473b9168与404恢复9ebc84e7分别保留原阶段收据。
- 已完成、有边界：空配置示例/保旧补缺，普通测试档清真实发送变量；实际本地TLS SMTP/HTTPS短信合成链；地址/密码→验证码两阶段、焦点/收件地址/过期和管理员已生效/未保存区分。配置加载、同库同密钥轮换、TLS/relay与可信CIDR合同见[同日设计补充](../design/2026-10-26-email-phone-login.md#2026-10-28-配置示例合成整链与交互接续)。
- 所有新发送都发给专有本地合成端，经过原发送模块、TLS证书校验和真实网络，不是mock。默认与普通App两类合成运行最终均双false、四Run账表0且自有容器/网络已清理；本轮无共享服务启停、迁移或真实外部投递。用户视觉认可、真实供应商/收件箱/手机号投递仍另验。

| 本轮检查 | 实际结果 | 证据边界 |
| --- | --- | --- |
| 示例/补缺与测试隔离 | 5项配置专项通过；仅向既有文件补缺失空槽，保旧字节/值，普通dev文件覆盖shell、直接Go不自动加载、固定运行沿唯一维护配置入口 | 不启停、不自动填密钥、不启用渠道，不把配置格式就绪当外部投递成功 |
| 本地默认合成链 | run`58ad968892d4b2ddd17a05a7`：14/14通过，SMTP5/认证5、HTTPS SMS2，7条TLS连接最低TLS1.3；默认internal网络/0host发布，最终双false，四Run账表全0，ownedRuntimeRemoved=true | `.local/auth-synthetic/58ad968892d4b2ddd17a05a7/report.json`；本次SMTP为465 TLS，587 STARTTLS保留前一轮55项专项证明 |
| 普通App真实整链 | run`20eb3238b5b5c5698074c9ea`七链PASS，SMTP3/认证3、HTTPS SMS2、最低TLS1.3，4个前端文件hash无漂移；明确stop后runner三项收尾PASS，双false/四表0/ownedRuntimeRemoved=true | `.local/auth-synthetic/20eb3238b5b5c5698074c9ea/report.json`；普通App脚本在ignored .local，不冒已入库E2E命令 |
| 新交互与工程回归 | 24专用浏览器、4629Web/3旧skip、整仓类型/Vite2835通过；两阶段、焦点、地址、过期和管理员草稿已核 | 新视觉待用户认可；旧17浏览器与旧mock七组保留其历史时点 |
| 工具安全与后端 | 9项Node守卫（含Windows真实junction与Docker context/engine漂移）、5配置、4Go命令、全Go build、817catalog通过；独立复核两项P2关闭 | 早先4轮Docker发布/exec护栏失败均0发送，报告仍保本机，未覆盖或删除 |
| 共享主站当前只读边界 | incoming维护方08:37恢复实证完整保留上节。本轮根最后只读探测127.0.0.1:8790与localhost:5173均REQUEST_FAILED/not_received，未收到响应 | 无法复现此前时点；不能写仍404/401、当前主站已验或本轮已部署，待唯一维护人核；本轮未为此启停或修共享服务 |

默认运行与serve、guard及安全cleanup的可复制命令见[设计中的运行说明](../design/2026-10-26-email-phone-login.md#可重复运行与安全收尾)。前置Go1.26.10、本地Docker及cached Linux postgres:18.6-alpine；private仅在ignored本次run目录，报告无秘密，正常清理用持有FD将private截为空文件。测试CA仅在该子进程信任池，系统与生产信任不变。源报告的commit字段为执行时HEAD4564ec65，同时保存当次backendDigest与binarySHA256；后续3a4001a0冻结同一已验源码，不能把报告字段倒写成新SHA。

## 前一轮目标与源码记录（保留历史）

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
| 数据与接口 | 最终固定合并树、140迁移新schema：data19顶层通过，HTTP18顶层/26含子例通过，共45个结果、0失败/跳过 | 包含原密码/邀请码/30天会话、成员/密钥管理与新旧证明失效；不是共享部署 |
| 正常页面整链 | 最终合并源码contact-auth.localhost:5351→本轮8849/API→专用PG，7组整链通过，9.6s；5次模拟发送、0模型Run，最终email/phone均false | 仅投递模块mock；原成员版本、当前主体、Cookie/CSRF和数据库为真实路径 |
| 页面回归与构建 | 最终17/17浏览器通过；完整tsc+Vite2832通过；全前端4560通过/3原跳过、studio附加检查通过 | 含1280/390/320、表单签名/草稿/CAS/跨账号；新视觉待用户评阅 |
| 加密投递 | 9顶层/46子例共55项本地协议测试通过、0跳过；含真实TLS/STARTTLS SMTP、HTTPS、证书/跳转/取消/重复发送边界 | 只本地TLS模拟服务，无外部邮件/短信；Windows无gcc/CGO，未跑-race |
| 合同与CLI | 双方OpenAPI及backend/web两份类型已重建，817实际注册操作完整；最终固定树CLI385通过/4原条件跳过 | 早期一次运行跨遇源码合并而9项因冲突标记失败，原日志保留；本行只记最终固定树的完整重跑 |
| Go构建与静态 | 最终Go1.26.10 build ./...及受影响包vet -composites=false通过，新投递包默认vet通过 | 早期默认完整vet被原story_method_source_test.go的21处未具名字段告警阻挡，原文件未改，未冒称默认全vet通过 |
| 真实邮件 / 短信 | 未运行；渠道保持关闭 | 无真实发送凭据或投递验收 |
| 主线提交与远端回读 | 已实际push origin HEAD:master，代码交付130b0d48f7bd15f865a414d3e97e73d008cd660f；git ls-remote精确回读相同 | source=473b9168c274646ce6b4fde064485af471ef3207，不代表共享部署或另一台电脑已拉取 |

接手时先查本文件和最新台账。开发完成后仍需部署者提供正式发送服务配置、受控更新 API 与迁移，再由管理员明确启用并做小范围真实投递验收；源码交付不代表本机主页面/另一台电脑或服务已运行新版。

## 实际修复与保留边界

后到对齐集成：最终登录/成员安全源码`473b9168c274646ce6b4fde064485af471ef3207`已通过上述固定树验收，本轮继续正常合入`4efa67af39911c1c9b6b2b9381b6d555dc7cc6bf`的知识UI与文档对齐；邮箱/手机核心、SQL140和后端/API/CLI业务源码保持。知识组合前端与新增`docs:check`由主代理续验，不能把既有45后端/4558Web/385CLI通过误记为后到知识UI已测试。计划已固定sourceCommit为473b9168，实际推送回读后再登记deliveryCommit；本段不提前宣称主线交付。

后到用户管理的兼容补强：共享原密码失败次数窗口；验证码保存原成员ID/revision快照，停用再启用、甚至updated_at故意变早仍拒绝旧码；设置保存验证当前工作室而不是“任何一个仍活动工作室”。原型两个真实PG红例先保留，修改后3个PG专项与实际HTTP停用/启用及旧Cookie/bearer/验证码回归通过；前端保原邀请accountMode:new及表单isCurrent校验，4558专项测试和17浏览器已通过。最终固定树全检查由本轮后续回执补记。

编号校正：本任务原本地临时编号R-1026-08尚未推送时，最新主线已正式登记并交付R-1026-08用户管理。本轮邮箱/手机登录现行编号顺延R-1026-09，原目标未变、不记被改口，初始功能提交edcdccbf及历史证据保持；用户管理R-1026-08不改号。

第二次集成：在已含原生写作流程的0c925069上继续正常合并最新主线e1145cec，保用户管理、会话围栏与私有媒体安全修复。前一合包32项真实data/HTTP、4516Web/3原跳过、tsc+Vite2830均通过；55投递协议、17浏览器和七组正常页面整链为本任务先前独立证据。当前最新合包构建、合同与回归由主代理续验，不将先前绿色冒充此轮已通过。

集成基线更新：提交前主线新增原生写作流程`ed8982e5`（含`139_drama_writing_plan_handoff.sql`），本任务在自己的独立分支正常合并、保双方源码和记录。登录迁移顺延为`140_contact_auth.sql`，原139登录仅本轮先前隔离测试使用、未共享部署；最终按140新库复验。初始功能提交`edcdccbf`保留，不改写主线历史。合后重新生成双方OpenAPI/类型/CLI目录与功能投影，再做构建及回归。

复跑：根目录`npm run build`、`npm run test -w orafo-web`、`npm run test:cli`，登录专用浏览器套件运行`npx playwright test -c e2e/contact-auth.config.ts`（先由该配置构建独立夹具，不混进默认共享主站e2e）。后端在`backend`下运行`go test ./internal/contactdelivery -count=1`；data/httpapi真实专项先设置专用`ORAFO_TEST_DATABASE_URL`再运行`go test ./internal/data ./internal/httpapi -run 'TestContact|TestLogin|TestRegister|TestSession|TestHTTPOptionalRegistration|TestInvitations|TestInvitationExpiry' -count=1`，不得指向用户运行数据库。

- 私有绑定/解除输错密码或验证码不再触发全局401会话恢复，使用`contact_verification_failed`业务400；当前会话和草稿保持。
- 已知未发送的400不会误等60秒，网络/供应商未知、429保持等待且单次POST；用途/账号/地址变化不接旧回执。
- 手机前端验证与后端大陆11位→+86、E.164 8–15位规则已对齐；邮箱别名和点号不合并。
- 管理员关停一项不被另一项的发送服务故障耦合阻挡；焦点刷新权限时不丢管理员未保存选择。
- SMTP取消捕获原始不可变连接，保TLS证书/主机校验，无明文回退；中文正文quoted-printable，不依赖8BITMIME。DATA明确受理后QUIT丢失不重发，受理回执丢失保未知。
- 早期复用旧依赖导致tsc失败，改为独立npm install:ci后全构建通过；浏览器时钟/主机代理及本地服务器取消测试夹具问题已修，保原失败日志在.local。新OpenAPI测试曾将路径parameters当操作，修测试后真实HTTP/完整路由合同通过；未修改他任务源码来掩盖告警。
- 原目录、其他worktree、共享API/worker/DB与数据不变；本轮Vite5351已停止，8849及专用PG在最终验证后仅停止本任务进程/容器。`.local`与截图、测试数据库/凭据不入Git。

## 最终固定树复验

- 当前待提交集成包含原生写作主线ed8982e5、用户管理/安全主线e1145cec及本任务全部修复；R08用户管理保留，邮箱/手机现行R09。最终后端45项/前端4558/CLI385及构建全通过；55投递协议测试对应未改变的发送模块，17浏览器与正常页面七组均对应最终登录源码。
- 新增三个PG数据回归及一个实际HTTP回归先记录红例再修复：共享密码失败预算，成员ID/revision防停用启用ABA，当前工作室管理员主体，以及旧Cookie/bearer/绑定码/登录码在停用后保持失效。
- 验收日志和截图仅本机.local/contact-final-*及.local/contact-auth/real-ui-final-merged；首次冷Vite导航在任何auth请求前超时，保原记录，后续仅本地夹具超时调整后七组全过。
- 已完成配置默认关闭、未配置服务拒启、真实绑定/替换/解除、独立启停、限流/费用上限、过期/重放/成员变化与未知发送保护；未发送真实邮件/短信，未更新共享API/worker/主数据库。Git交付按下一节实际回读补记。

最终交付组合再保主线4efa67af的知识库权限及文档校准。邮箱/手机Go与UI核心源码和SQL140相对473b9168保持完全相同；新增组合全前端4560通过/3原跳过、tsc+Vite2832通过，docs:check743份Markdown/6274目标零断链、features及18任务/235审查计划校验通过。45后端、385CLI、55投递、17浏览器和最终正常页面七组对应未变化的登录源码，不冒称重跑其他模块的商业效果。

## Git实际交付回执

记录时间2026-10-27T05:14:49.386Z。最终登录实现source=473b9168c274646ce6b4fde064485af471ef3207；集成delivery=130b0d48f7bd15f865a414d3e97e73d008cd660f，已正常推送GitHub origin/master，并以git ls-remote精确回读相同SHA。交付含原生写作、用户管理、安全和后到知识/文档主线，未强推或改写历史。计划email-phone-login已按真实source/delivery闭环；本收据作为其后文档提交保留，不自嵌自身SHA。原本机master仍384f300d及原WIP，未代替它完成现场合并。

最终数据：4560Web通过/3原跳过，385CLI通过/4原跳过，45后端通过/0跳过，55投递协议通过，17浏览器及最终普通页面七组通过，tsc/Vite2832与Go完整构建通过；817合同目录、features、docs:check和排程结构通过。所有新测试无跳过；旧条件跳过和默认vet原告警单列不掩盖。自有Vite5351/API8849和专用PG55453已停止，证据/测试卷留本机；共享API/worker/主库与真实外部收信未部署或执行。

## 本轮源码实际推送回执 2026-10-28T09:21:05.332Z

最终实现source=17ff3750c11237e6e97338be06f040064c279753（checkpoint3a4001a0后正常保留2b5ef9ea，含最后GOENV=off构建隔离）。已正常atomic push GitHub master与codex/r1026-login-methods，git ls-remote双ref精确回读同一17ff3750。本收据不自引未来提交号；最终delivery将在包含本source计划记录的收据推送后补记。

最终root Node合同208项通过/零跳过，配置5与synthetic守卫9另通过；新Go cmd4与整仓Go build、实际817注册目录通过，24浏览器/4629Web（3原skip）和2835模块类型/构建及真实普通App七链通过。最后补GOENV=off后default native14再次通过，报告.local/auth-synthetic/2292db9b50111f9b3824af24/report.json：TLS1.3、SMTP5/SMS2、四运行/费用表0、前后双false、ownedRuntimeRemoved=true。features、docs索引零断链、plan结构和data:home:check通过；不据此宣称GitHub Actions全绿。

本轮只读shared两址未收到响应的事实保持，未启停共享服务或修改真实发送配置；自有5351/8849无监听，专用容器与网络已清理，private保空文件、证据留ignored .local。另一实体机器取得新源码与用户视觉认可未代签。

## 本轮交付闭环 2026-10-28T09:22:24.349Z

source=17ff3750c11237e6e97338be06f040064c279753，delivery=c30beedc66d8bee5e78545d786e37aab9a2eb16d。delivery内已包含同一source的R09排程与固定交接；已正常atomic推GitHub master和codex/r1026-login-methods，并git ls-remote双ref精确回读c30beedc。当前这份后续收据沿普通Git历史，不自引自身未来SHA。源码/配置示例、native14与普通App7及新交互24的本轮工作已交付；plan active只保留真实主站可见性/当前连通性及requiredReceivers接收这几项独立关口，不能用本机隔离证据或同机两个名称代签。最后所有检查沿本轮冻结源，CI未报全绿；本轮没有真实邮件/短信或共享启停。
