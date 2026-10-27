# 代码与文档对齐复核

2026-10-26（America/Los_Angeles；对应10月27日UTC/新加坡记录），沿R-1021-09、R-1024-03继续。用户原话：“检查哪里代码和文档还没对齐 好好梳理一遍 完善一遍 更新到主分支”。

本轮从GitHub已取主线 `6dbd3854bbefe8582a51f0c4e06ce70cafc62744` 建独立 `codex/code-document-alignment-20261026` 工作树。原开发目录81项tracked修改与index SHA256 `32b56122c2e5a933637442b76bcc6d3fd891cf51f5169ae18a681dd17820c377` 保留；R12既有合并、运行进程、数据库、媒体与凭据不接管。本轮范围为已推Git记录和现行源码，不冒另一机未提交聊天已同步。

## 已定位与修正

| 问题 | 源码/实际依据 | 本轮处理 |
| --- | --- | --- |
| 根说明仍说工作区未提交、双机从未实操，进度设计仍说未接CI | GitHub主线已有多轮交付；`.github/workflows/feature-progress.yml`实际执行features:check和plan:validate | 当前说明改为Git状态、源码交付、各机接收、运行版本分别回读。进度设计和D-BASE-125按现有CI纠正，不声称分支保护/本机hook已设置 |
| R07现行导读仍停二岗四任务、知识/记忆disabled；R02已tracked交接自称ignored建议 | 专业目录36项加原6项；专业双来源、窄交审代码与后续验收已在主线 | 更新三份固定交接及相关实施/运行设计，旧批次保日期。原6db时点桥未接，后到01c8/ed898已实现并正常合入，当前说明同步前进 |
| R14顶层写宿主配置/共享部署未做，与同文件后续496/616回执冲突 | 原交接已有全局CLI、Claude/Codex用户MCP、API/worker部署与原会话握手证据 | 当前导读引用真实部署批次。旧隔离/未安装范围按历史保留；新源码安全修复是否进运行二进制另验 |
| 帮助把“打开设置”动作称为“打开个人中心”，混淆完整账号页与设置Dialog | `web/app/page.tsx`的open.settings仍打开原设置；完整个人中心为account view | 校正动作标签、对应帮助正文/章节；保action ID及真实handler，不造六条并不存在的路由 |
| 普通知识灵感送模型路径与“本条能否送入模型”许可说明不一致 | 知识库create回读后构造brief，beginCreation默认automatic并可创建文字Run；旧筛选只拦过期/归档 | 本轮窄修与专项结果见下方验证；保阅读/选择与原文本。此入口回读校验不冒R07持久来源绑定或已派发后的原子撤回保证 |
| 研究正文承诺24项机器用例，主线文件缺失 | 原提交 `384f300dd7c32ea09f0e4b4ce9301e146d8e797d`确有acceptance-cases.json | 按原Git blob恢复，24项仍全部planned_not_run；静态合同存在不当24项业务通过 |
| 设计/实现目录搬迁后源码/文档链接仍按旧目录解析 | 全仓Markdown文件目标扫描及Git清单 | 修可唯一定位的文档/代码相对路径；已退役宿主源码、私有任务记录和外部参考仓库保为明确历史来源文字，不拿当前不同组件冒旧源码 |

## 持续检查

`npm run docs:check`检查Git清单内Markdown的文档/源码文件目标，代码示例不当链接。参考图片/Markdown链接和引用定义都核文件；外链、页内锚点语义及业务行为不由此验证。本机evidence、artifacts、.local和两个历史文档证据目录单列未核，不因为本机恰有同名未提交文件就当Git交付成功。`backend/internal/artifacts`等源码目录不能借同名豁免。

检查接入Feature progress integrity工作流；既有features/help/catalog检查继续各管其投影、正文映射和实际API路由，不用断链检查替代它们。新守卫附文档搬迁、遗漏机器合同、未提交目标、链接解析及证据目录边界的反例回归。

## 现行余项与分支审阅结论

- 专业writing plan仍非canonical ScriptDocument；后到`01c8bdeec812d811b72356a7dd2ffc2126e99485`及`ed8982e5bd943d1b8a16c029aa3ca4204223dc50`已交付普通写作双岗v1、独审局改/完整复验、两份已审产物→原生episode.revise→script.recheck→原CAS人工采用，本轮已正常合入。typed selector和绑定reader、双份真实读取/完整closure、来源/权限/费用及采用前重核均保留；新reader不扩旧任务白名单，旧专业/其余岗位与私有混合计划继续developer门。仍待共享迁移139/相容配置部署及真实商业质量，不再把代码闭环列未实施。完整原证据见[R02现行交接](R-1026-02-agent-harness-design.md)。
- 源码Go1.26.10、x/net和Cookie修复不等于运行API/worker496已升级。运行安全升级沿计划P0与原唯一维护窗口，不由本轮启停。
- 6dbd中的开发计划没有最终D2两机ACK；已具体记录的2871接收曾因后到分支检查success=false。新交付只在实际GitHub回读后称主线已推，不把merge标题或旧ACK当新SHA被两机接收。
- 初审本机`refs/heads/codex/engineering-audit-20261026`的 `b6efb4342d107670f9b0f1a48782d66ee6d8544b` 时，相对6dbd的47路径/31业务范围和11新文件尚未在主线；其publication/quota/cache/message-draft随后由2fed/e114正常进入主线，并经本轮完整组合验证。该旧retain是来源分类过程，现行源码接收队列已完成；实际共享部署仍按原维护窗口核对，不覆盖原WIP。
- 用户管理`39249097dabb7155a70db5237b54ddb9674364f0`（父b6、完整三提交75路径）亦由2fed/e114正常交付主线。R-1026-08成员/邀请/key/CAS和原ID恢复已有源码与本轮11项普通App验收；共享服务及页面可见性仍单列，不能继续把整个模块写成未推候选。后到R-1026-09登录方式也已由10ce交付；140迁移、真实发送与共享部署尚待，双通道默认关闭。
- 已推Office `refs/remotes/origin/office/local-delta-20261026` 固定 `834ae477e067a75001622df8257e37baf506b31c`（同SHA本机别名`refs/heads/office/local-delta-20261026`）四路径全部hunk已审并retain：真实auth CSS删除旧`.auth-field input`而仅保`.auth-control input`，当前邀请宿主仍直接input，须兼容核与三宽验证；UGC diff方向与旧交接相反，但本轮以同锁Zod4.6.7实测两种record都接受numeric limits且拒字符串值，先前“不兼容”的判断不准确，现已更正。保主线显式string-key形式是清晰一致性选择，不称兼容漏洞或必要修复。两份新手稿只同步来源，旧光学11事实已有历史归档，不复活为现品牌采用决定；必要auth样式继续queued，不冒称视觉/业务已验。
- 新GitHub别名`refs/remotes/origin/office/office-master-20261026`为已审`384f300dd7c32ea09f0e4b4ce9301e146d8e797d`同commit/tree（`109672b92381663ab2425596a0bcbaeab010ecf9`），复用原389路径完整审阅与后继映射保留，无新源码需要重放。发现别名不等于原脏目录快进、未提交内容已推或实体电脑接收。
- G5完整会话/Production导航与公开来源撤回、可信网络认证、实际支付/听审/作品品质和原unknown核账保持原任务边界。成片5680追加费用未批，不新增商业模型调用或自动采用。

## 后到成果与本轮验证

本轮先封修复检查点`f1fdb88fa553fb1dd2dd2ce938d6018fea31c536`，再正常merge后到写作实现与Git交付回执，未重放或改写原历史。ed8982阶段的后端/生成合同无额外业务delta；后到e114还带入69路径用户管理/媒体/消息/CLI与测试。本轮正常合源后，后端、正式OpenAPI、两份生成TS与手写CLI业务源相对e114无额外delta，保双方CI门；本任务额外前端生产改动仍仅知识入口及许可/编辑回调防晚响应。42文字任务/46文字操作、另3媒体授权项、该写作批次805操作/737路径/2154schema保其时点；当前用户管理交付后为808/737/2155；496/616旧部署回执的2150保当时数字，不冒新源已在运行。

初始features:check为121模块/118现行需求/842细项/369关系；历史38模块关联、26五档及14细项待核保留。plan:validate为13排程/229快照、0结构阻断；动态plan:check的后到分支阻断仍真实保留。help导出14篇正文检查通过。Go目录检查在显式设置本机Go路径后完成，805操作/737路径/2150 schema、实际路由805且未注册0，与离线CLI同源。

ed898写作阶段独立实测（后到用户管理的最终组合见末节）：

| 检查 | 本轮结果与范围 |
| --- | --- |
| 全前端 | 4505 PASS、3原条件SKIP；273测试文件通过、2文件原条件跳过；Studio场景通过，10.93秒。不是4503作者旧包回执 |
| 知识普通组件页面 | 合后重建独立实际组件包，19 PASS、0 SKIP/RETRY/FLAKY、11.4秒；前段原码7反例预期0/实际1保留。涵盖许可与版本、到期、输入/scope/ABA、许可unknown原ID/reload及编辑ACK/unknown；不是共享PG/供应商或普通App全后端实链 |
| 类型与产品构建 | 合后完整tsc+Vite8.3.5生产构建通过，2827模块；大chunk/novel混合导入原警告保留。没有更新实际主站指针 |
| Go及正式契约 | go build -p2 ./...通过；实际注册路由/catalog check通过，805/737/2154、未注册0，sourceSha b602c02e56b57f86a11d8c75de9c4da10affd988c603ed303fc8310e2c08ac2c；本轮没有重跑作者PG/12App回执 |
| 文档持续检查 | 739份Git Markdown，源码/文档文件目标0断链；275根本机+397历史文档证据引用均单列未核。16项守卫回归全部PASS，包括真实临时Git的未提交文件反例 |
| 邻近与协作检查 | 53项计划/Git/部署/发布/数据检查PASS；知识/帮助122单元与4帮助导出PASS，14篇正文导出检查通过。features与16排程/235审阅记录的plan:validate通过；旧38/26/14待核缺口保留 |

完整知识修复依据、各轮真实失败与最终两个生产源码SHA256见[许可回归](../testing/2026-10-26-knowledge-inspiration-permission.md)。模型许可unknown沿原operation查询；普通内容编辑unknown当前实例不解除block，未伪造reload后的持久编辑command合同。普通prompt缺R07持久来源绑定的限制仍明确，不宣称跨进程派发原子撤回。

原两机D2 ACK没有因R02的deliveryCommit而补齐；用户管理与登录方式的后来源码交付按上述现行结论接续，原任务现场仍保留。动态检查遇到新分支仍须逐SHA审阅，不通过改字清除。本文各段数字保各自冻结阶段；实际GitHub主线/任务分支提交及CI状态按真实回读登记，不借作者旧4503Web/381CLI/PG数字充本轮结果。本轮不部署服务、不重放unknown、不产生模型费用。

## 用户管理后到交付

发布前再次接到e114的完整主线，已逐层审成员/邀请/本人key与CAS/原ID恢复、邀请既有账号分流、暂停媒体与上传publication/配额/私有响应缓存。无新增迁移；139仍仅写作桥待共享升级。角色/套餐/当前membership、owner不自动获得全室key、一次性secret/邀请链接不从metadata重造、停用后旧session/key不复活、no-store不当清除全部既存缓存等边界保持。原作者的真实PG/App证据是各自冻结包证据，本轮新组合结果另行记录。普通帮助同步成员/key/邀请与本机消息编辑、工作室草稿、原提交三层，见[用户管理固定交接](R-1026-08-user-management.md)。

旧e114计划监测的三个具体失败引用CLI631、Office834、Office384，已与本轮235条审阅pin逐SHA核同，按真实分类修复漏归档，不放宽检查器。10ce前登录方式尚未推的旧状态已由后到交付取代；推送不是两机ACK。

## 最终完整组合实测

本任务额外知识源码仍为2259374f（工作字节SHA256 5e4a375961d738fcb66090bd46fd7026a8977fe3df58cf66ce6654a9cc354ec9），辅助判据SHA256 3923d113e16729a8baeaaae37146e07f873aff356d5ac82399d2d111e4656bdf；后端/正式API/CLI源与e114一致，未重写原作者实现。

| 检查 | 本轮e114完整合后结果 |
| --- | --- |
| 全Web与Studio | 4546 PASS、3原条件SKIP，275文件通过/2文件原skip；Studio通过，6.37秒 |
| 类型与生产App | 完整tsc及Vite8.3.5构建通过，2829模块；原chunk/novel导入警告保留 |
| 同一产品包真实App | 用户管理11 PASS/24.6秒、写作9 PASS/23.8秒、消息草稿恢复14 PASS/16.2秒，共34条、0失败；HTTP为隔离夹具，不冒共享PG/Temporal或真实收费 |
| 知识实际组件包 | 新组合重新构建并跑19 PASS/11.5秒，0skip/retry；模型/源编辑unknown与scope ABA均保留，非普通App后端实链 |
| Go/CLI | 全Go编译及实际路由/catalog check通过，808操作/737路径/2155schema；sourceSha 93256d44985f4718bf0136dd6e2b233cfcdde61a0e5b6a8bfd97a6dd8ab5c5b0，未注册0 |
| 文档与排程 | 741 Markdown、6257目标，源码/文档文件目标0断链；672本机证据仍未核。122模块/119现行需求/852细项/376关系，38/26/14原缺口保留；17排程/235审阅的结构检查通过。16守卫+4导出PASS，14篇help检查通过；R08帮助另127相关单元通过 |

三组App均使用本树final-app-dist；后验包清单 201 文件，manifest SHA256 37db4d97184e867b0337be6aad78949b809d6158406d2b98569de6ce1592dd2e。部分隔离App日志有预期的frontend-delivery探针到禁用API端口的ECONNREFUSED，不写成全HTTP无错误。实际服务版本、139部署、商业质量与实体ACK仍未由这些夹具证明。

## 实际Git交付回执

2026-10-27T05:01:33.222Z：完整组合D=bb99b39c43f20de142f752d2aa31133bd9b78ac2已用普通atomic push同时更新GitHub master和codex/code-document-alignment-20261026；随后ls-remote两ref均精确回读该SHA。原检查点f1与01c8/ed898、2fed/e114均保真实祖先，未强推、未覆盖原开发目录或R12合并。本回执后续按正常Git续交，不能自引它尚未产生的提交SHA。

回读时Source quality/Feature progress及计划监测刚进入执行中，未提前报告CI成功；最终状态需读包含本文的交付提交对应Actions。本机b6/392来源审阅队列在该D内已有原sourceCommit与handoff，因此本回执可按真实D登记完成；R08共享可见性任务、原R27两机D2 ACK和认证恢复仍不代签。

## 后到主线的验收契约收口

固定本轮交付4efa的Source quality已由独立分支run40454384718完整成功（Linux、Windows、真实PG），Features40452969810与Plan40452969795也成功；旧master来源run的cancelled不冒success。主线随后10ce完整保本轮54个知识/守卫路径及235原审阅对象，增加R-1026-09邮箱/手机号登录（默认双关、140待共享迁移），原“登录未推”仅本报告D时点历史。其用户管理CI11例的合法contacts/methods GET未进共享夹具，本次按真实DTO补齐且保持所有严格断言，见[专项证据](../testing/2026-10-27-contact-metadata-fixture-alignment.md)。本机补跑CLI初次缺workspace依赖的失败与同锁修复后385/4全量结果也保留；不改产品代码/配置、部署或费用/采用授权。

## 后到恢复源与现行导读最终收口

GitHub计划监测0f run40457479769正确拦住后到e18925dc5788f2d56f5f4f78f28ca58f4d65724f。完整双亲差集29路径审阅后，已窄接7Web本地文稿/PNG工具普通宿主；两份后端同源、三份旧测试变体保更严main，17文档保新事实及两bug ID并重生投影。不是按两父已合就叫等价，也不为消红删除分支或放宽检查器。原作者actual682兼容候选、v3白名单、唯一CLI共享维护窗口与新业务实测仍单列。

统一开发入口、需求总汇三处和需求规范直接校正写作桥/#features/CI的旧现行说法；本报告b6/392及README也直接改为其真实后到交付，避免尾部日志与前部待办互相矛盾。当前实际执行机DESKTOP-N1GVQUH的GitHub读取/fetch/获准push与0f双ref回读均成功，旧认证失败已从当前blocker移除；另一端身份/接收仍独立，不称SSH已复检或原脏树快进。

新本地工具focus106、完整4628Web/3原skip+Studio、类型/2835模块构建、7条真实普通App宿主三宽/unknown原ID/只读/换actor与session晚响应均通过。首轮自有数据/locator/合法GET夹具失败保留；无新真实模型/费用/正文或Take采用。compact composer的延迟技能关闭回焦竞争也已由受控原码1FAIL→修后1PASS和最终6浏览器/4邻近单元/类型实测修复；旧键盘/未知请求断言保持。0f master Source quality40457479735三job成功，而同SHA独立分支40457569431仍捕到焦点失败，两者各据实际状态，不用一次绿色掩盖时序问题。详见[新组合证据](../testing/2026-10-27-recovery-local-tools-and-composer-focus.md)。

本轮文档/排程守卫44项回归通过；最终源码祖先、主线交付与准确CI按实际Git/Actions回读，不提前填未来SHA或把本机证据当另一台已取得。

## 最后源码冻结与交付前检查

实际修复检查点C=535c1a1e6e521ba78559d6c4dfd9e286c5b66355，35个明确路径已提交。合并2d14a839ce92c0ea15ca2f820f9a3ce4048c4e35保e189为第二父；该合并使用显式selective ancestry记录，树与C逐字同为865844a38ee497b82c1644e1d346b8aa6dfe1eee，不从旧分支恢复已审拒绝的测试/中央文档。7Web实现与e189逐blob核同，焦点两路径另经红绿；分支审阅已在实际祖先核对后更新integrated，恢复任务仍active接续共享兼容/实际页面。

最后本地工具宿主整组8/8通过、15.830秒、零skip/retry，含帮助返回读原结果；完整产物印记见专项，不冒焦点补丁已在此前包中覆盖。最终Git-index检查745Markdown/6289目标、源码文档断链0；275+397本机证据引用仍未核。features122模块/120需求/856细项/379关系，38/26/14历史缺口保持；计划18排程/235审阅结构通过，44文档/排程守卫回归与data:home暂存检查通过。

本段记录已发生的本地提交和检查，GitHub主线/任务ref实际推送回读与最终CI随后按准确SHA核验；不自引未来提交、不把本地完成冒推送成功。原81tracked/index32b561及R12既有合并持续保留，未进行真实模型/费用/共享服务操作。

## 后到1fa正常整合

发布前GitHub master前进1fa4976bbf91b4c0f1f451aa83698983abb30f76，已在本任务独立树正常合并，保其新资产测试、CI/跨平台配置、R39明确名称、原维护窗口和全部任务接收条件；7Web逐blob同，本轮焦点修复保留。plan按完整ref/机器与taskID合并为19排程/236审阅，新增工作台visibility与7个原任务的两receiver要求保留，缺ACK不伪填；当前N1认证实证与另一端SSH reset分开。buglog按ID并集保1438原条，再记本轮Office校正和contact CI构建遗漏，未删改旧1424。

contact-auth新CI缺独立build已窄修，fresh输出/ready与HTML核同及17浏览器通过；新main两份资产HTTP测试和作者真实PG证据按实际源分列。R39主设计/交接/细项直接对齐梦绘星图/somart已定、图形待评阅，旧候选转明确历史范围；同锁实测修正Office兼容性误判。原535c1a1e与2d14为前段冻结，不冒最新合成；最终组合Git/CI与检查结果随后按真实交付回读。详见[新组合专项](../testing/2026-10-27-recovery-local-tools-and-composer-focus.md)。

新合源的私有原件实际响应头纯HTTP专项已在Go1.26.10复跑：TestPrivateAssetFileCommittedHeadersPreserveOriginalHTTPBehavior，1顶层加7子例通过、零失败/跳过，覆盖full/head/range/同旧If-Range/304/416与no-store/nosniff；未连PG。最终Git-index检查747Markdown/6301目标、源码文档断链0；672本机证据仍未核。features122/120/856/379及19排程/236审阅结构、暂存数据留家通过。 最后GitHub master/QA分支实际交付与准确CI按随后真实回读登记；本段不把来源作者23PG或其他旧冻结验收当本轮重跑。

## c88真实交付与最后已推维护记录

2026-10-27本轮已实际atomic push并双ref回读源码/文档组合c88ddd659f4455db69128767d0fdf27550e9e63e，GitHub master与QA任务分支当时完全一致。QA源此后冻结，独立Source quality40461158412按该准确SHA校验；本段不提前写成功。

动态计划唯一新增阻断是CLI任务远端489876f04680722f29c3548100b994a9e7aeeff1前进；已完整审旧631→489唯一直接子提交、12个全属文档/OpenWolf/投影的路径，在独立receipt树正常合入。四条新bug ID保留；公共业务/后端/CLI/测试/CI相对c88零变化，重生四投影。来源R14 05:35/06:07检查点明确仍v2、env DACL已收紧但内容hash不变、旧计划/候选失效、v3/Sup3及新账号未启用，不能把私有维护helper当Git已交实现或已部署。完整来源保原R14交接。

计划的completed只说明该项源码/审阅队列结束，recordedComplete还要求真实C→D→E及必要页面证据；19任务/236审阅和两receiver要求保留，缺回执的提醒不删、不造ACK。同一实体N1不重复冒两台签收。最新主线交付与CI仍按实际回读，物理接收/共享部署/品质沿各原任务。
