# R-1026-08 用户管理优化与主线交付

现行源码交付已推进到4ff20972投递截止修复、4271364d证据与4564ec65收据；4564的Source quality40650803695、Features40650803640、Plan40650803449均已实际成功。一次性结果、邀请DB真实截止、独立窗口生命周期及最新deadline门已入主线，不再列实施中。共享服务/实际绑定404与另一机ACK继续由原任务维护，推送或本轮R19验收不冒这些已完成。

## 首批实现与验证（历史）

下文C392/2fed/e114及“候选未推/实施中”均保原阶段语境，后续修复与实际回执见同页各日期小节。

用户原话：「好好优化用户管理模块 并提交到主分支」。本轮实际实施现有成员/邀请/本人key业务与界面，验证后正常合入GitHub master并回读，不只给方案。

基线为独立工程树的b6efb4342d107670f9b0f1a48782d66ee6d8544b：R07第二轮安全/草稿修复检查点23c66a44，加正常保留最新菜单6a599432。新任务分支codex/user-management-20261026，原shared384f/81与R12原合并仍保留；前轮39后端/14普通App等专项及未完成的统一CI按R07交接分别留证，当前不冒称两检查点已推主线。

设计与系统关联见[用户管理设计](../design/2026-10-26-user-management.md)。root负责集中记录、集成、普通App与最终验证/提交；后端子任务负责原数据/HTTP与合同，前端子任务负责account-access、invite-accept与直接专项，独立治理审查复核权限/套餐/原ID和最终源码。金菜单与原业务入口保留，不接共享部署/商业调用。

首批当时定位的具体缺口（后续已按以下证据修复）：key撤销没有统一凭据写权限；邀请接收密码核对与原尝试门分离；普通角色可借第二owner绕编辑席；成员CAS可省；创建邀请码/key首响丢失无原ID核对；两个管理Dialog的初读/晚写和会话失效围栏不足，角色/停用/撤销缺确认且loading/error/空态混淆。需先实际反例、再修复与验证，代码存在不等于已完成。

原阶段实施记录的wire、红绿、scope/原ID、隔离清理、合后CI及Git回读现已在本页后续日期逐项保存，不再把该旧停点当当前状态。最终权限/套餐/所有者既有数据、原Run/费用与unknown保持，不能用元数据核对重造一次性内容或自动重复创建。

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

## 2026-10-27 继续开发完善

用户原话：「继续开发完善」。沿R-1026-08推进，不新造需求号；先保GitHub最新9c7c294ee14eac1121a859af572444911b284c6d，于本任务独立树创建codex/user-management-followup-20261027。主线已接联系人登录/默认双关闭、注册与初始化尝试门、现行页面/本地工具及迁移编号检查，不能以旧auth或生成物回盖。上一轮E=e1145cec源码40451154903三job与进度40451154939已completed/success，是上一轮实际回执，不借作本批通过。原3个分支阻断已在fresh计划登记/处理，本机现动态0阻断、19提醒，保原接收与运行关口。

本轮新查两项：同窗口未保存的一次性密钥/邀请结果会被下一次创建覆盖（真实组件两红，A原资源仍有效）；邀请接受在初验active后等待名称锁/慢验证时可能越过到期点，最终消费没有真实数据库时钟门（待真实PG红例）。前端仅处理首次结果明确保存后再手动新建，取消保原内容与新输入；后端最终消费前核真实expiry、失败整事务回滚。root负责需求/设计/排程/集成与最终App/CI，子任务各自独占account-access与members/专项。共享服务、真实账号、原件/Run/费用/unknown和已有owner门槛保持；不新增收费/外发/所有权移交。

当前实施中；准确红绿、锁等待同步点、共享attempt/联系人相邻回归、普通App三宽与最终主线回读随实际补记。

### 本轮冻结与真实验收

后端真实红：同名812942 advisory锁被占，查询pg_locks证实accept已等待，数据库clock_timestamp已越expires_at后放锁，旧实现201并users/members/sessions1→2。修后一个CTE的同一次DB时钟作最终expiry与accepted_at，0行expired并沿原tx rollback；新旧账号到期均409，users/members/sessions/audit/accepted字段/Set-Cookie无新增，原attempt hits=1保留；有效旧账号正常201且消费时间不早于放锁前DB采样。新1顶层/3子例39.479s通过，邻近10顶层/2子与setup/register/联系人默认关闭5顶层通过，总16不同顶层/5子项、0fail/skip，不称全Go套件。

前端两真实组件红→7绿，含两类×三宽与旧账号确认不能清新结果；27专项/type/diff过。handler+按钮双门，复制不解锁、取消逐字保A与B输入、明确保存确认只清RAM且0POST，B仍须手动提交。普通生产App原11+新6共17条36.2s全过（0retry/skip），完整4629Web/3旧skip+Studio、类型/2835构建、33交付检查、Go1.26.10全build通过；整仓npm最终171脚本/385CLI（4旧skip）/4629Web及Studio通过。

实际API形状未改，无迁移或双TS变化。基线9c7的CLI runtime digest自身陈旧（79b8→实际06cca8，harness源0diff），已仅重生catalog并核817/744/2159、0补充/未注册、22文件仓库外offline包与audit0。首个npm170/171因源码位移后的投影陈旧被正确拒绝；恢复R19细项时短签名锚点也被拒绝，修为完整原行并顺序重建后全部通过。当前投影123/128/860/379，plan22/236结构过；无伪造另一机ACK或真实页面证据。

专用PG仍原a8831d9dec8c/55501/同名卷，最终仅public、0其他连接/0advisory锁，60秒正常stop/exit0保卷。5408及普通App5399测试服务已自停；原shared81/R12保护再核全过。本轮仅覆盖同窗第二创建和原Dialog关闭确认，没有新增或验收所有SPA离开/整页刷新的专门secret离开闸门，不能据此声称所有离开都保全。

独立审查确认fresh原三引用阻断已处理；另恢复R19反馈/联系的真实未整合前端与记录缺口，只按库里有/queued登记，不合旧整页、不冒该功能已修完。详情见恢复的原R19交接。提交前后到954633b0迁移启动拆分，正常保留合包及精确新CI按下一节实查；旧各轮数字不借作新源码终态。

### 正常保留启动新合同并补齐只读证明

本轮R08源C=7573379ab7c70a73377d0ae13c42134492ea7cc4，正常合954为6196ffe2；四个R08源码在迁移修复期间保持原seal。合包额外查到head-only门的真实物理139/同号遗漏两红，现只读全filename/checksum与固定alias证明已过pure6top10sub、PG1top10sub和全Go build。不会由启动检查自动修库；完整证据与边界写原R07交接。共享运行/原账户/Run/费用/unknown保持。最后789订阅卡片更新将正常保留，合后新包/检查及最终主线CI按实际记录，不借旧轮绿色冒新合包已验。

### 最终合包本地验收（推送前）

业务源7573379a、启动只读完整性源c5e1cc4637fdef3608de805145f3e6444cd6284a，正常保954/6196及789的订单卡片。后到789产品仅billing两源，原订单map、权限/支付/取消逻辑逐字保留且CSS局部；合后同生产包R08 App17再次35.8秒全过、三宽订单空态/CTA零创建、pending/paid/cancelled、owner取消和editor只读3例13.2秒过。首轮临时billing夹具在同page第二次prepare/editor时错误期待首页，旧弹窗仍在；改用独立browser context隔离身份后，同包原断言全部过，没改产品或放宽断言/时间。两轮失败/通过均保留。

最终4629Web/3旧skip+Studio、完整类型/2835构建过；原full npm171Node/385CLI4旧skip/4629Web通过，后到954开发脚本与release49专项再过。Go1.26.10全build、迁移pure6top10sub/PG1top10sub、原R08 PG16top5sub分层保留；没有按源相同冒重跑全部PG或全CLI。817目录/744路径/2159schema、23任务236审阅结构、123模块129需求860细项379关系与帮助14篇检查过，运行数据未入暂存。所有本任务自有服务已停，原shared81/R12保护全过。

排程保R08可见性/另一机ACK未证，迁移代码核验与旧运行维护窗口分开；R19旧前端缺口库里有/queued没有冒成已开发。源码交付后精确SHA与终态Source/Features CI按本轮真实回读，写此段时尚未执行推送，不能把本地通过称远端CI已绿。

### 本轮真实Git交付

2026-10-27，普通atomic推GitHub master与codex/user-management-followup-20261027，两个ls-remote均精确回读71460578fb7bce46ff022628b0d04a6aefe47099。R08源757、迁移证明源c5e及后到789均为此D祖先；无force/无Gitee推送/无原shared或R12写入。随后的文档回执沿Git历史保存，不让文件自引未来自身SHA。写此回执时最后Source/Feature CI尚未完成，最终结果必须按最后回执提交逐job/逐step实查；33必跑PG与Linux生产App须success，不借各轮历史通过冒新终态。共享部署、另一机ACK/视觉与R19queued边界保持。

### 首个最终CI被新依赖公告阻断

E=eaf3af1e的后端在govulncheck真实失败（GO-2026-6860、实际council HTML解析路径可达）；PG33和后续步骤因此skipped，不记通过。已窄升x/net0.62及四项必要传递依赖，保Go1.26.10与六源不变，扫描0可达/0已导入包、全build和相关纯/旧密码兼容已过；新精确主线CI仍须重新实跑。官方来源、未导入OpenPGP公告及旧C4候选边界见R07原交接本轮新公告节。未操作共享服务。

### F终态失败后的窗口生命周期与CI容量修复

F=eec2d815 的Source40627293989终态失败：Windows成功，Ubuntu生产App16/17（保存后重开窗口不可见），后端33项中32项完成，httpapi包180.053秒整体超时，最后expiry顶层未完成、contact delivery未跑。Features40627294005与最新watch40627294142成功；govuln、Cookie、领域/网络和新Ensure PG确实在F通过。失败日志、Go JSON和分项回执保留，不能称F整链通过。

生产组件稳定复现两种退休回调影响新窗口：A关闭后B重开，A原root-close或已保存关闭回调迟到可关闭B/丢B一次性内容。每次open生命周期现在有独立frame及Dialog primitive，当前pending身份仍能主动关闭，退休回调不能改后继窗口。此受控红绿与Linux自然失败分层：固定F在本机bundled Chromium原1280连跑12次全过，尚未自然复现Linux单次失败，不能声称已确证该次失败根因。

PG到期专项在原httpapi包第149.619秒才开始，new_account_expires已过，existing子例第14秒被包预算终止；没有单独测试断言fail。CI将此真实截止专项独立调用，两个调用仍各保3分钟包上限，原其余32项和该项拼接同一JSON，原33必跑/任何skip失败的检查保持。没有缩短真实截止等待、加重试、放宽断言或增加原超时。Linux浏览器失败时上传合成夹具截图/trace回执7天，便于保留远程失败现场。

本轮新源独立类型/2835模块构建已过，普通App新19项在bundled Chromium全部42.5秒通过，Edge与正式确定性生命周期回归另记实际结果；精确新主线Source/Features仍待推送后实查。共享运行版、另一实体机ACK、视觉评阅与R19 queued边界保持。

最终新增正式生命周期6项已在真实React StrictMode/Radix中核：固定F旧组件4项退休回调反例失败、2项pending关闭正控通过；新源6/6通过，root独立复跑24.0秒亦6/6，0skip/retry。只捕获primitive公开props回调，不在生产加调试入口或镜像guard；两种窗口各测旧root、旧保存关闭及当前pending关闭。正式构建可在仓库外TEMP运行，CI已接独立命令，失败证据归父App目录。首版夹具曾用role查找真实modal遮挡的背景身份控制而失败，改为调用该夹具DOM原handler；该草稿失败保留，不混作产品红。

新源完整npm再次171工程脚本、385 CLI通过（4旧skip）、4629 Web通过（3旧skip）及Studio通过，类型/2835模块构建过；普通生产App19项分别在bundled Chromium42.5秒、Edge42.2秒全部通过，0skip/retry。目录仍817/744/2159、0补充/未登记；features/docs/plan结构/diff已过。

提交前fresh fetch发现8517f8f0主页统一性的仅文档回执，按正常merge保留其原用户要求、验证和排程，不覆盖别的任务记录；该提交没有产品源码差异。合后再生成/核投影，最终准确GitHub head与Source/Features必须实查终态，不能把此处本地通过当已远程通过。

2026-10-28合后回执：生命周期窄修与正式6例源9c49f2276859226ee080689cc0833f0138a963c6，正常保origin/master的8517f8f005f37499371b4eb4683bbc03fade9cc1仅文档回执。memory追加记录两边均保，plan仅顶层updatedAt冲突取当前时刻，R05任务字段与R08任务独立保留；四份投影按合后原需求/模块/源码重新生成，不任选旧生成物。两后端业务、迁移证明与依赖源均无变化，前端两冻结源与正式五文件hash无漂移，故不借此合文档声称重跑产品或Go；精确新master/任务分支和CI仍在最后交付时实查。

推送前又到af462b41（R05仅文档最终回执），再次正常保其修订的同origin IAB191条目观察、Git双ref回读和排程交付字段，未借用为本任务验收。产品/后端/正式测试零新差异；仅memory纠正行与顶层时间、生成投影冲突分别保现行值/重生。新主线CI仍以最后正常push的精确head实查。

2026-10-28，G=f355fabf9d552dee60410682acf3902c6fdbdac0已普通atomic推master/任务分支并精确双ref回读。watch40647730823真实失败delivery-missing-task-record：根把deliveryCommit误指source9c49，而9c49内任务仍记旧source757；包含新source9c49记录的首个真实提交是48fca6f5229005f82749df4f4e7c35753b7b6bc8。仅纠正交付指针到48f，source保持9c49，原权限/产品/正式测试无变。指针门未放宽，真实可见与另一机ACK仍未知。G Source40647730679与Features40647730699按其实际终态保留，最终新回执提交CI必须另行完整实查。

2026-10-28，H=0061beae已正常双ref交付；进度CI40648139699成功，watch40648139628因新并行部署文档分支5f94744d未审而失败，未冒全绿。审阅确认5f94744d仅R02协调/边界与排程文档，无产品/Go/SQL/e2e变化，现正常整合其最新进行中记录，保CLI唯一共享维护权和用户原授权来源；本R08集成未启停共享服务、迁移或调用模型。R02与R05/R1028记录按各自现行行同时保留，生成投影重生；产品13源/正式测试hash保持。最后新提交的源码、进度与watch必须完整实查终态。

2026-10-28排程合包核验：后到f932424e仅剧本设定器设计交付记录，产品源码无变；正常合入并保新24项排程。设计source333d0c7e原delivery27e95a83尚无该新增任务记录，改指真实已含source/任务记录且在主线的f932424e；只校正历史交付证据，不改变设计只定规则、原负责人、实现/部署和另一机接收边界。与R08原交付指针问题同门裁决，不弱化检查。

### I投递截止失败与真实修复

2026-10-28，I=3eb1a759已正常推master/任务分支并精确双ref回读。Source40648625550的backend122683630091真实通过PG33顶层/61含子项/0skip和漏洞门，但contact delivery随后TestSMTPContextCancellationInterruptsConnection失败；Linux122683629871整组成功，生产App19与正式生命周期6实过。Windows在发现后端失败时仍在全量回归，按最终官方状态另记，不冒整条Source绿。

真实机制：SMTP socket deadline可先到，而context取消计时器回调尚未调度，旧Send只看ctx.Err，仍会进入发送transport。两确定性email/phone反例保Err为nil而Deadline已过去，旧源都触transport一次；修复源4ff20972f557ab1f401ba4e2a028fcfecaf492ea在入口及派发前兼核实际deadline，过期一律在发出前拒绝，不改已提交DATA后的unknown/accepted分类、TLS/目的/单次发送或默认关闭规则。原取消测试逐字保持，没有加sleep/重试或放宽超时。

全联系投递包10顶层/48子例、0fail/skip，旧取消与新截止各100次共200顶层/200子例10.617秒均过，Go1.26.10全build成功。测试仅自有loopback/合成配置，不使用真实验证码通道或共享数据。最终新源码/准确CI仍须完整实跑；此前33 PG和Linux通过分别保为I时点证据。

最新源码检查点4ff20972f557ab1f401ba4e2a028fcfecaf492ea之后，完整任务记录提交为4271364dd6fa5530e8d7a23e41151db90c04775f（含source4ff、原需求及固定交接）。本次交付绑定该真实记录提交，未将尚无新source记录的源码检查点当交付；待正常推送并核新精确CI，不自引用未来提交，也不把两机ACK或共享运行当完成。

提交前新见refs/remotes/origin/codex/login-binding-404-20261028@eca748b7a4b8f32b0c4ce1f87b04e6f98cbcb5a7：相对主线仅package.json与check-contact-auth.mjs/.test.mjs三文件，属于另一项正在处理的真实API缺路由检查。现按精确HEAD retain保留由原负责人继续；这里只核分支/文件范围，未冒其脚本已深审、其真实接口已通过，也未执行其主站检查或替其部署。后续HEAD前进继续由原审查门提示，不以本记录自动放行新提交。
