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

## 真实余项与未合分支

- 专业writing plan仍非canonical ScriptDocument；后到`01c8bdeec812d811b72356a7dd2ffc2126e99485`及`ed8982e5bd943d1b8a16c029aa3ca4204223dc50`已交付普通写作双岗v1、独审局改/完整复验、两份已审产物→原生episode.revise→script.recheck→原CAS人工采用，本轮已正常合入。typed selector和绑定reader、双份真实读取/完整closure、来源/权限/费用及采用前重核均保留；新reader不扩旧任务白名单，旧专业/其余岗位与私有混合计划继续developer门。仍待共享迁移139/相容配置部署及真实商业质量，不再把代码闭环列未实施。完整原证据见[R02现行交接](R-1026-02-agent-harness-design.md)。
- 源码Go1.26.10、x/net和Cookie修复不等于运行API/worker496已升级。运行安全升级沿计划P0与原唯一维护窗口，不由本轮启停。
- 6dbd中的开发计划没有最终D2两机ACK；已具体记录的2871接收曾因后到分支检查success=false。新交付只在实际GitHub回读后称主线已推，不把merge标题或旧ACK当新SHA被两机接收。
- 本机`refs/heads/codex/engineering-audit-20261026`的 `b6efb4342d107670f9b0f1a48782d66ee6d8544b` 已完成来源分类：相对6dbd仅23c66a44与b6两提交，共47路径/31业务范围，11个新文件尚未在主线；b6的业务合成均继承23c或已合6a父版。GitHub同名仍2b18，属于用户本轮“先完整同步GitHub已推记录”以外成果，有意retain并排入源码审查；未验证或采用其publication/quota/cache/message-draft代码，不覆盖原WIP。
- `refs/heads/codex/user-management-20261026`在初次同b6核对后已前进 `39249097dabb7155a70db5237b54ddb9674364f0`，父b6、增43路径，完整三提交75路径已分类。原手稿R-1026-08记录用户“好好优化用户管理模块 并提交到主分支”，成员/邀请/key/CAS及原ID恢复仍是原作者未推候选；本轮未验证或代交其源码，另列queued。04:33只读核全部71个GitHub head无23c祖先，不再把此ref写成b6别名或已主线交付。
- 已推Office `refs/remotes/origin/office/local-delta-20261026` 固定 `834ae477e067a75001622df8257e37baf506b31c`（同SHA本机别名`refs/heads/office/local-delta-20261026`）四路径全部hunk已审并retain：真实auth CSS删除旧`.auth-field input`而仅保`.auth-control input`，当前邀请宿主仍直接input，须兼容核与三宽验证；UGC修改与说明相反，把正确双参数z.record回退成单参数，明确不合。两份新手稿只同步来源，旧光学11事实已有历史归档，不复活为现品牌采用决定；必要auth样式继续queued，不冒称视觉/业务已验。
- 新GitHub别名`refs/remotes/origin/office/office-master-20261026`为已审`384f300dd7c32ea09f0e4b4ce9301e146d8e797d`同commit/tree（`109672b92381663ab2425596a0bcbaeab010ecf9`），复用原389路径完整审阅与后继映射保留，无新源码需要重放。发现别名不等于原脏目录快进、未提交内容已推或实体电脑接收。
- G5完整会话/Production导航与公开来源撤回、可信网络认证、实际支付/听审/作品品质和原unknown核账保持原任务边界。成片5680追加费用未批，不新增商业模型调用或自动采用。

## 后到成果与本轮验证

本轮先封修复检查点`f1fdb88fa553fb1dd2dd2ce938d6018fea31c536`，再正常merge后到写作实现与Git交付回执，未重放或改写原历史。后端、正式OpenAPI、两份生成TS与CLI目录相对ed8982业务源无delta；本轮前端生产改动仅知识入口及许可/编辑回调防晚响应。42文字任务/46文字操作、另3媒体授权项、805操作/737路径/2154schema是当前源码；496/616旧部署回执的2150保当时数字，不冒新源已在运行。

初始features:check为121模块/118现行需求/842细项/369关系；历史38模块关联、26五档及14细项待核保留。plan:validate为13排程/229快照、0结构阻断；动态plan:check的后到分支阻断仍真实保留。help导出14篇正文检查通过。Go目录检查在显式设置本机Go路径后完成，805操作/737路径/2150 schema、实际路由805且未注册0，与离线CLI同源。

合后独立实测：

| 检查 | 本轮结果与范围 |
| --- | --- |
| 全前端 | 4505 PASS、3原条件SKIP；273测试文件通过、2文件原条件跳过；Studio场景通过，10.93秒。不是4503作者旧包回执 |
| 知识普通组件页面 | 合后重建独立实际组件包，19 PASS、0 SKIP/RETRY/FLAKY、11.4秒；前段原码7反例预期0/实际1保留。涵盖许可与版本、到期、输入/scope/ABA、许可unknown原ID/reload及编辑ACK/unknown；不是共享PG/供应商或普通App全后端实链 |
| 类型与产品构建 | 合后完整tsc+Vite8.3.5生产构建通过，2827模块；大chunk/novel混合导入原警告保留。没有更新实际主站指针 |
| Go及正式契约 | go build -p2 ./...通过；实际注册路由/catalog check通过，805/737/2154、未注册0，sourceSha b602c02e56b57f86a11d8c75de9c4da10affd988c603ed303fc8310e2c08ac2c；本轮没有重跑作者PG/12App回执 |
| 文档持续检查 | 739份Git Markdown，源码/文档文件目标0断链；275根本机+397历史文档证据引用均单列未核。16项守卫回归全部PASS，包括真实临时Git的未提交文件反例 |
| 邻近与协作检查 | 53项计划/Git/部署/发布/数据检查PASS；知识/帮助122单元与4帮助导出PASS，14篇正文导出检查通过。features与16排程/235审阅记录的plan:validate通过；旧38/26/14待核缺口保留 |

完整知识修复依据、各轮真实失败与最终两个生产源码SHA256见[许可回归](../testing/2026-10-26-knowledge-inspiration-permission.md)。模型许可unknown沿原operation查询；普通内容编辑unknown当前实例不解除block，未伪造reload后的持久编辑command合同。普通prompt缺R07持久来源绑定的限制仍明确，不宣称跨进程派发原子撤回。

原两机D2 ACK没有因R02的deliveryCommit而补齐；本机未推/仍前进的用户管理和登录方式分支保原任务现场，动态检查的未审提醒不通过改字清除。本文为本轮交付记录；实际GitHub主线/任务分支提交及CI状态按随后真实回读登记，不借作者旧4503Web/381CLI/PG数字充本轮结果。本轮不部署服务、不重放unknown、不产生模型费用。
