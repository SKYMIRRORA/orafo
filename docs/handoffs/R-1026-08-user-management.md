# R-1026-08 用户管理优化与主线交付

现行交付：原C392、媒体/CLI父链b6/23c和R02已通过2fed49e3正常合主线，e1145cec已记录GitHub双ref精确回读。下列“候选未推”只指当时检查点；本轮代码文档审阅已接该交付，当前共享部署、可见性与另一机ACK仍未由推送证明。

用户原话：「好好优化用户管理模块 并提交到主分支」。本轮实际实施现有成员/邀请/本人key业务与界面，验证后正常合入GitHub master并回读，不只给方案。

基线为独立工程树的b6efb4342d107670f9b0f1a48782d66ee6d8544b：R07第二轮安全/草稿修复检查点23c66a44，加正常保留最新菜单6a599432。新任务分支codex/user-management-20261026，原shared384f/81与R12原合并仍保留；前轮39后端/14普通App等专项及未完成的统一CI按R07交接分别留证，当前不冒称两检查点已推主线。

设计与系统关联见[用户管理设计](../design/2026-10-26-user-management.md)。root负责集中记录、集成、普通App与最终验证/提交；后端子任务负责原数据/HTTP与合同，前端子任务负责account-access、invite-accept与直接专项，独立治理审查复核权限/套餐/原ID和最终源码。金菜单与原业务入口保留，不接共享部署/商业调用。

当前已核具体缺口：key撤销没有统一凭据写权限；邀请接收密码核对与原尝试门分离；普通角色可借第二owner绕编辑席；成员CAS可省；创建邀请码/key首响丢失无原ID核对；两个管理Dialog的初读/晚写和会话失效围栏不足，角色/停用/撤销缺确认且loading/error/空态混淆。需先实际反例、再修复与验证，代码存在不等于已完成。

实施中。精确wire、修复路径、红绿、scope/原ID与覆盖范围、PG/浏览器隔离清理、合后CI和Git实际回读随后追加。最终权限/套餐/所有者既有数据、原Run/费用与unknown保持，不能用元数据核对重造一次性内容或自动重复创建。

## 已完成候选与实际专项

后端用原membership/token/invitation及同事务workspace_audit：严格正数CAS；通用角色不转入/转出owner；已有多owner/最后active-owner保留；current active cookie/write-scope可停本人key、read-scope不可；邀请接收复用原attempt计数。创建optional clientRequestId落原record id，同actor/ws/规范参数先查原metadata再核新增额度，原过期/撤销不续命、不再返回secret。精确GET为/members/{id}、/invitations/{id}、/auth/tokens/{id}；不造重复别名或新迁移。

接口与目录已从当前Go源码按序重生：Go contracts→OpenAPI→缓存openapi-typescript7.10.1双TS→CLI目录/check，实际808操作/737路径/2151schema、0补充/未注册。root初次先跑CLI而漏Go生成时静态JSON旧、检查正确拒绝3GET缺文档；后证最终源本有全部method，不修改无证据的产品方法。已加New(nil,nil)实际公开文档/Chi walk验证三GET和原DELETE/PATCH，2纯例通过6.933s。

| 验证切片 | 实际结果 | 口径 |
| --- | --- | --- |
| 后端既有/新管理、并发与合同 | data7顶层24.327s，HTTP9顶层+2子43.611s，0fail/skip | 包含新CID仅1份secret、参数/actor/ws冲突、低额原metadata、失效、viewer/reviewer停本人key、read负控、CAS/多owner/共享attempt；不是全Go套件 |
| accountMode接收增量 | 5顶层26.362s，0fail/skip | 含旧auto/新建/既有/并发新名和用户/成员计数，和上行有重叠，不机械相加 |
| 核心管理组件 | 2真产品红（初读覆盖新key、旧secret回灌）→7场景绿；独立channel2场景绿 | 真实组件与受控HTTP，仅useSession夹具；非普通App/PG |
| 邀请hash目标 | 2真产品红→最终2绿，4.9s | 旧preview不回退新目标，旧accept不导航/改CSRF、不向新邀请POST；原unknown登录核对 |
| 旧AuthForm入口 | 3真产品红→3绿；auth/account相关44单元与Web类型通过 | 注册带码显式new，表单mode/字段/卸载guard与原authIntent同时成立才激活/通知/onDone |
| 普通App | 同一生产包10条首轮通过；同包读取错误一例修夹具后单独通过，合计11个不同场景 | 1280/390/320、CAS确认/冲突、last-owner、邀请/key一次性显示且不落storage、失响只GET、旧回复不回灌、非owner自撤key、storage失败0POST、独立初读和重试 |

普通App受检891前端输入前后0漂移。其唯一两轮失败来自夹具只注入一次503，而原HTTP客户端会安全重试GET一次；随后针对可见刷新连续两个503耗尽原重试才检查错误/手动重读，同包通过，未改产品、断言、timeout或skip。三宽均核弹窗边界/整体与局部滚动/长名无横溢，截图供评阅，不当用户视觉认可。

后端第一次CAS409测试错按嵌套error读取顶层code，后列表/单条createdAt错用字符串等同判断合法不同时区；修正的是测试oracle，原失败与最终同组通过均保。专用postgres:18.6-alpine，容器orafo-user-management-20261026（a8831d9dec8c）、loopback55501与同名新卷；所有随机schema已清到只剩public，两次均60秒正常stop/exit0，原卷保留，无worker/model/S3/共享数据或费用动作。

R07检查点23c66a44及选定金菜单6a599均已正常保留合成b6ef。当前所有候选仅在本任务分支，统一npm/build/Go/数据检查、准确新CI与GitHub master推送尚待完成和回读，不能把本节专项当最终主线已交付。

## 统一检查与后到主线

本任务候选完整npm检查已通过：127脚本、372CLI通过（4项原条件跳过）、4518Web通过（3项原条件跳过），Studio通过；类型与2824模块生产构建通过。另33前端交付/受控更新检查、全Go build、808操作/737路径/2151schema目录、22文件仓库外离线CLI包、依赖审计0、帮助14篇、122模块/117需求/850细项/376关系投影及数据留家/diff检查通过。新增管理UI截图已实看1280/320，内容滚动可达与44px动作不当用户视觉认可。

提交前fresh主线已前进到6dbd3854bbefe8582a51f0c4e06ce70cafc62744，含会话cookie加固、CLI原锁观察、六页按用途设计和开发计划。需正常合并保留、重生合同及投影，并对受影响页面/业务复核；上段数字是合前封存，不能代替新组合验证。原shared81与R12 index/status/MERGE保护再次全通过。最终推送与精确CI待实际回读。

最后补验：创建首响/并发同ID replay与精确metadata GET的private,no-store已在同一真实PG用例及两子例全部通过（0skip），专用PG只public并正常exit0停机保卷。截图发现短屏签发后成功结果位于滚动区上方，现以当前Dialog/身份/原结果ID围栏仅聚焦并滚到本次只读结果，不复制、不持久化；27专项和类型通过，三宽普通App新增完整入视野/焦点断言，合后统一重建验证。

## 合并后交付验证

本轮业务源C为39249097dabb7155a70db5237b54ddb9674364f0；先正常保6dbd合为9711f515，再保后到ed8982e5bd943d1b8a16c029aa3ca4204223dc50的原生写作桥与139迁移。两次均只在独立任务树合并，原gold菜单、最新六页/Cookie/CLI native锁与R07上传/缓存/草稿保护完整保留。两个Web冲突按双边逐字比：账户页仅保新的本人key提示，消息页保retainCompose及fresh六处主题变化；集中日志按ID三方保全，计划保R08和原生写作两边事实/全部原ACK。

6dbd组合完整npm为155脚本、385CLI通过（4旧条件skip）、4518Web通过（3旧条件skip）与Studio；第一次错误是根在投影重生时并行启动npm，release检查正确拒当时旧投影，原失败保留，顺序修正后整套通过。第二次真正后到业务无R08/CLI源交集，合后重跑4544Web/3原skip+Studio、完整类型/2829模块生产构建及同包11普通App（23.2秒，0fail/skip/retry），三宽首响结果完整可见与焦点通过。33交付/受控更新再次通过；Go1.26.10全build与6顶层/6子项纯Cookie/合同两次均通过。Go合同→双TS→CLI重生808操作/737路径/2155schema，0补充/未注册；外部22文件离线包、依赖0、帮助14篇、122模块/119需求/852细项/376关系通过。

CI完整保主线govulncheck/Cookie/编译和Linux输入条测试，另接Linux生产App11场景与专用PostgreSQL18.6的16个必跑顶层回执；缺项或任意skip均失败。139迁移没有在本轮纯Go例冒充PG已过，最终真实PG CI必须完成后才确认。计划仅14项/232审阅结构通过；本机动态检查另有原CLI/office源分支待审，原两机接收/认证和业务阻碍保持，不为消除提醒伪签。

代码验证与共享部署分开：本任务未替换共享API/worker/前端、未碰原账户/Run/费用/unknown、未应用真实迁移，未称用户视觉认可。提交推master的精确SHA与readback见随后的真实Git回执；最终CI按该提交的Actions实查。

## 真实Git交付回执

2026-10-27，本任务普通atomic推GitHub master与codex/user-management-20261026，两个ls-remote都精确回读2fed49e313d8f9f2a4786724e5de732f96cb631e。该D已包含业务源C39249097、R07检查点23c66a44、gold6a599与最新ed898主线；无force、无Gitee推送或原工作树写入。随后本条仅文档回执E沿Git历史续交，D仍为可验证交付祖先，不让文件自引未来自身SHA。

截至写这份回执，准确源码/进度CI尚在运行，未写成通过；最终结论须查询最终回执提交对应Source quality和Feature progress integrity的completed/success，真实PG16及Linux App步骤必须成功。Development plan watch原office/CLI待审与另一机认证/业务阻碍分列，不能假定该watch已绿。共享运行源不随本次Git推送切换。
