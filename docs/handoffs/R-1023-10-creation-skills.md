# R-1023-10 创作技能替代调研

2026-10-23，Asia/Singapore。当前进度只定规则。本文记录来源核查与建议，候选尚未引入产品，也未做真实模型质量比较。

## 任务与现场

用户原话节选覆盖本轮两条消息：“找一下比较好用的skill 替代现在的不好用的skill”“我说的是我们的创作技能页面 需要一些比较好用的skill”。第二句纠正代理把目标误解为Codex个人技能；用户目标没有改口。

根代理负责来源核查、候选与集中记录；两个只读代理分别审现有页面和作者仓库。产品普通创作者是直接使用者。研究不涉及安装个人技能或改变产品权限。

原目录为C:/Users/qianye/Documents/ChatGPT/orafo，master=2041f1a5，已有其他任务大量未提交修改。fetch后GitHub origin/master为1fb3fc83f761ac67a8768916b3cb3b509298c611；本轮从该提交建立独立工作树C:/Users/qianye/.codex/worktrees/creation-skill-research/orafo、分支codex/creation-skill-research-20261023，只改本任务记录与生成投影，不快进或暂存原共享目录。

本任务编号为R-1023-10。远端已有R06关系查看、R07开发者总览和R08工具目录，本机在途开发者中心正校正为R09；本轮不接管或重编号其他任务。

## 现有技能实际能力

核查web/lib/studio.ts的12项及web/lib/orafo/replica-skills.ts的8项，共20项。前12项不少核心prompt仅一两句；后8项包含较长流程，但编剧/改写类有重叠。当前web/app/page.tsx的useSkill通过composeSkillPrompt后以manual创建工程，使用动作不自动调用模型。backend/skills的固定领域包是另一条链，不能与前台20项混称已接入。

发现的具体问题包括完整brief仍被强制逐步选择、角色图固定真人灰底站姿、题材被当成独立能力；这属于指令与流程风险，未做质量实测，不能断言20项全部质量差。skill-content.ts对后8项仍标“公开创作流程改写，原始出处待补”，也不能把它们当已安装可溯源原包。

## 首批六候选

建议以下六个产品名称，名称和优先级均为代理建议，用户未选择。表中所述能力来自作者技能正文。

| 产品任务与候选 | 输入与主要产物 | 建议替换或补充 | 适配与限制 |
| --- | --- | --- | --- |
| 故事开发与分集规划：[short-drama-develop](https://github.com/zenstory-ai/drama-skills/tree/main/skills/short-drama-develop) | 想法/小说/梗概或整稿→创作简报、故事引擎与可追溯分集地图 | “爆款级AI剧本创作师”的开发段、“女频一键成片”的改编段 | MIT；长稿索引含Python脚本；应保原材料来源，映射现有正文/Production，文件目录不直接照搬 |
| 单集剧本写作：[short-drama-write](https://github.com/zenstory-ai/drama-skills/tree/main/skills/short-drama-write) | 单集意图/大纲/已有剧本→逐场动作、对白、声音事实和画面文字 | 微短剧创作和泛化改造师的实际写稿段 | MIT；材料足够可直接写或定点改稿，需沿现有版本与明确采用，不复制另一份权威正文 |
| 对白打磨：[sw-dialogue](https://github.com/jtydhr88/screenwriting-skills/tree/main/plugins/screenwriting/skills/sw-dialogue) | 场景、人物目标和原台词→解释腔诊断、潜台词与角色语言修订 | 通用“润色/去AI味”的对白部分 | 技能组织MIT；[NOTICE](https://github.com/jtydhr88/screenwriting-skills/blob/main/NOTICE)明确书籍/剧本引文另有权利。方法需适配并使用原创示例，不能整包复制引文；导入前检查元数据格式 |
| 人物场景道具与连续性：[short-drama-assets](https://github.com/zenstory-ai/drama-skills/tree/main/skills/short-drama-assets) | 当前剧本→人物/造型、地点/视图、道具/状态与跨镜连续性锁 | 真人角色设定/三视图的前置设定，放松全任务固定真人构图 | MIT；此技能只拆视觉事实，不写图片提示词或生成图。图像提示词与真正出图应复用后续已有入口 |
| 导演分镜：[short-drama-storyboard](https://github.com/zenstory-ai/drama-skills/tree/main/skills/short-drama-storyboard) | 剧本与视觉事实→镜头职责、起止状态、空间衔接与关键帧提示词 | 九宫格分镜/剧情分镜的核心拆镜；九格降为可选呈现 | MIT；不生成媒体；需连同相应参考方法适配。冻结文字关键帧不等于实际首帧已生成或采用 |
| 场面调度：[novel-staging](https://github.com/eternityspring/shuohao-skills/tree/main/skills/novel-staging) | 结构化剧本、美术资料、人物表和可选场景图→开场站位/朝向、可拖动俯视报告与JSON | 新补多人场景排站位能力，先作为分镜子步骤 | Apache-2.0；Node≥18标准库；依赖其script/art/outline结构，需适配现有对象。只处理开场时刻，无图仅推算草稿；交互报告尚未接入 |

建议先比较对白、分镜、视觉设定三项，任务边界最清楚；故事开发与写稿随后整合。甜宠、国风、反转和九格更适合作为题材或表现预设，是否合并旧卡仍待内容方案，未删改现有卡片。

Drama Skills有[作者公开产出节选](https://github.com/zenstory-ai/drama-skills/blob/main/docs/real-outputs.md)，可作审稿材料，不能视为ORAFO实测。仓库当前main可变化，实施时应锁具体commit、资源及许可，再校验依赖，不直接远程执行脚本。

## 备选与暂不优先

[shuohao novel-script](https://github.com/eternityspring/shuohao-skills/tree/main/skills/novel-script)提供结构化台词、估时和引用核对，可作为单集写作接配音/字幕时的备选；35字单句、前三拍钩子和时长容差是该套默认，不宜升成所有创作硬要求。[film-production-skills](https://github.com/zhangzhangco/film-production-skills)的来源、稳定ID与分阶段结果合同适合借鉴到后台，不能靠它证明戏剧质量。

[ElevenLabs官方skills](https://github.com/elevenlabs/skills)可做配音、音效与音乐，但需要供应商API key和实际调用链，不能只加卡片就宣称可产音频。[Remotion官方skills](https://github.com/remotion-dev/skills)面向代码视频工程，当前不优先作为普通创作技能替代。现有0xsline/short-drama已被本产品改写参考，不能再当全新引入方案。

## 系统关联六项检查

| 项目 | 接续要求 |
| --- | --- |
| 用处 | 创作者从具体素材得到下一步可使用的稿件、设定或分镜，减少泛化输出和重复确认 |
| 位置与复用 | 归创作技能目录、详情和剧本建议；复用现有完整指令/示例同源、正文版本、画布资产与Production |
| 上游 | 用户本轮要求、明确范围和当前剧本版本；视觉任务引用实际可读设定/图片，不能凭文件名推断已读 |
| 下游 | 开发稿供单集写作，视觉设定供资产准备，分镜/站位供后续生成；只读诊断供用户决定修订，用户审阅后沿原入口采用 |
| 接入 | 映射目录卡、skill-content、composeSkillPrompt与现有输入；脚本产物需合同适配，页面文字模板与后端SkillInvocation分开核。保原Run/费用/采用/首帧和unknown原ID，不新建第二正文或账本 |
| 验收 | 用同一原创60秒、两角色、两场景、一次递物与换装任务，对照旧/候选在事实保留、可拍性、对白区分、连续性、时长容量与下游复用上的表现。输出必须实际可用且可追溯；付费模型对照需另按现有批准执行，本轮未运行 |

## 验证、交付与下一步

已完成本地只读源码核查、作者仓库SKILL.md及许可/依赖核查；未安装外部技能、执行其脚本、调用模型或改共享服务。六候选的戏剧/视觉质量、导入兼容和实际模型输出仍未验；本轮不改普通功能五档。

本轮记录同步台账、README、CLAUDE、AGENTS、模块补注、cerebrum和STATUS。features:build及features:check已通过，112条模块/范围、97条现行需求、739条细项的机械校验通过，原待关联/待核定项保留；不当业务验收。首次检查的模块关联与旧D-BASE-026锚点问题已按原文复核修正，原细项进度不变。git diff --check与显式暂存后的data:home:check通过。未改对象或闸门，故不调整对象账或新增业务细项。

下一步从对白、视觉设定、分镜三项各准备一个适配后的内容候选，沿原创作标准配原创样例、引用和具体下游；再做同素材对照，决定替换项。未经实际接入和验证，不能写成已经好用或上线。提交/推送SHA由Git历史核对，不要求写进自身提交。

### 本轮实际Git回执

研究记录已本地提交f4c669a8。普通推送origin HEAD:master时，GitHub master被并行任务从预期1fb3fc83推进到9a3e1bc3，服务端拒绝更新。按CONTRIBUTING的远程拒绝规则停止推送，不强推、不覆盖或自动合收其他任务；本轮不能报告GitHub已收到调研。独立树和本地提交保留，原共享目录未动；这条回执另作本地提交，待下一次协作同步时读取远端接续。


## 2026-10-23 实施接续

用户明确选对白打磨、角色与视觉设定、导演分镜，要求替换旧技能、真正接入现有流程并验证。属同一R-1023-10进度前进。研究的六候选表保历史，本节为三项实施现状。

工作树复用，创建新分支codex/creation-skill-integration-20261023从最新GitHub origin/master=9a3e1bc3接续，原af11da91研究分支保留。避免在原共享master和其他任务WIP上合收；研究交接复制进本分支，集中记录基于最新远端重建。

实际路径为技能目录/详情→选已有工程→当前文字材料→普通text Runtime Run→严格分型待审结果→明确采用→原store/diff命令→保存/服务端回读。画布顶部、创作输入技能菜单、节点斜杠菜单与剧本编辑器同时进入三项专用面板。选择不自动派模型；原17项manual建工程链不改。

- 对白打磨替换script-rewrite旧内容，现名对白打磨。只允许对白行或引号内的单行精确唯一原句替换，不接受重写全文、改动作/说话人或空串删段。
- cast-sheet旧真人定装设定改为角色与视觉设定，服从当前工程画风，可新建/更新人物与场景文字卡；身份/名称、媒体保持，道具状态写入场景文字。
- shot-prompt改为导演分镜，结果是实际镜头卡、秒数、运镜及当前工程人物/场景ID引用；空镜可以无人但必须有场景。未知引用/跨类ID/重复和同名冒充复用均拒。

运行前保存完整基线，不截断原稿；超过32KB输入拒绝并说明缩小范围。新Run单步文字、8192输出token、零图片/声音/视频预算。原ID及scope、branch、target、sourceHash和goalHash先持久后POST，Web Locks守跨标签单派；超时、未知、关闭重开只GET原Run，只有明确失败或成功后用户显式另做才允许新Run。浏览器journal不存整份剧本。

采用使用专用store.adoptCreationSkill与串行同步轮，fresh回读当前源并逐命令只试一次CAS；候选不进入普通自动保存/rebase队列，手改、远端改变和切换工程拒绝迟到结果。保存失败保同一next草稿、同一对象ID，重试保存不重新分配或重新生成。原slot的成功任务可显式保留记录并另做，unknown不允许丢身份。

现有正式filmContinuity目标的修改不能只改prompt冒充影响生成，因此拒绝在此面板覆盖，转原连续性编辑器。多块canonical正文的普通string保存原来会拒，首批对白在调用前明确停下并提示逐段编辑；普通文本及单raw块走原保存流程。视觉设定/分镜仍可读取这些剧本作素材。

本轮不新建表/迁移、供应商/密钥配置、账本或通用SkillInvocation，不安装外来脚本或带入书籍引文；方法以原创中文适配，来源与许可锁定说明见web/lib/orafo/THIRD_PARTY_CREATION_SKILLS.md。

系统关联沿本文六项检查，实际下游从方案变成现有正文、角色场景和镜头对象；后续媒体继续走原Production。新增D-SKL-009至011同步模块及对象账。验证与最终Git回执在收口追加，真实模型质量、真实PG和主站部署未验。

### 首次实施收口与验证范围（合G1/G2前时点）

本分支已先保全本任务文件与SHA256，再安全快进GitHub最新cda70773；只重放R10记录，保留R05固定包/路由与R09部署交接的新进度，原共享目录未动。保全在忽略的.local/before-base-sync-20261023-1558-b。最终交付SHA及远端回读在Git历史核对。

严格采用专门覆盖首次CAS比较前另一作者改稿的竞争反例：409后不重放、不因flushAll再次写入，同一候选重试也不覆盖；即使调用方误把候选先update进普通队列，也先摘出该候选。丢ACK后完整sameNext可只读确认，零重复命令。聊天、位置与编辑UI不因冻结创作事实而倒退。

多卡/多镜采用沿已有多命令链，**不是数据库原子批次**。部分命令成功而后续失败时明确显示未确认完成，保留同一候选和对象ID；再次核对只接受原source或完整sameNext，partial不自动补写、回滚或覆盖。不要声称失败全部未落库。只有创作简述映射的虚拟script在派Run前明确拦截，提示先写入并保存真实正文。

实际验证如下。

- 最终前端全套162文件通过、2文件跳过；2381测试通过、3原条件跳过，studio脚本通过。新增/相关核心、store与sync四文件112测通过，Run26项、预览4项另含于全套。完整TypeScript及Vite构建通过；大chunk既有警告保留。
- 8项store集成实际走createStore.load→parse/apply→专用adopt→diff命令→全新store.load。内存模拟后端执行实体/关联/位置/CAS修订，覆盖三技能持久回读、422拒绝、陈旧源、首次CAS竞争、丢ACK与误入普通队列反例；不把模拟后端写成真实PG。
- 隔离浏览器使用真实SkillDetail、Panel、请求包装器与原创样稿，逐项生成/审阅/采用；原对白之外保持、角色2→3、分镜1→2，最后POST3/GET原任务1/模拟保存3/其他请求0。导演一次响应丢失后原Run02b44aa8-8cd4-4bbf-9fb1-6ab80227ea95只GET恢复，无新POST。刷新仍见三项内容，并恢复已采用原ID。
- 桌面1280与窄屏390/320实看；320弹窗x12/宽296，正文client/scroll244相等，底部按钮均可达。首次resize过渡中间帧不当稳定溢出；稳定复量通过，无额外CSS改动。截图在忽略的.local/creation-skill-browser，仅隔离UI证据，不当真实项目回执。
- 独立只读核对实际/runtime/runs服务端POST/GET，sessionId、scope、Goal、mode与预算均与包装器核验一致。未增加后端路由/表/迁移。

当前有边界：未调用真实商业模型、未跑真实PG或做收费内容质量对照，未部署/重启10.88.0.6主站；此任务没有改变模型或部署授权。浏览器需支持Web Crypto/Web Locks（HTTPS或localhost安全上下文），缺能力会拒绝新请求；真实主站origin尚未验。多块canonical对白和正式filmContinuity目标修改仍走原编辑器。原费用、采用、首帧、unknown和交付门禁保持。

### PR合并接续（现行收口）

源提交bd02bf69已实际推GitHub任务分支，已创建并附本聊天的[PR #1](https://github.com/SKYMIRRORA/orafo/pull/1)。主仓随后推进3f16f9d1，GitHub报告dirty/不可合并。按CONTRIBUTING先保留现场说明；用户明确回复“处理冲突、验证后合入”，本次已有授权接续，不再因此另问。

在独立树正常merge origin/master=3f16f9d1，保留G1/G2会话草稿、历史、项目素材与退出前保存，以及R05/R08/R09全部新源码和进度。page冲突以新素材/草稿宿主为基，再补三技能入口；STATUS保双方正文，四投影由权威源重建，原共享master/WIP不改。buglog合并后覆盖双方636个原ID，无遗漏。

补齐三处机械合并不会报冲突的交叉问题。

- 采用回读用当前workspace:user的scopedChats；target绑定namespace，切账号或工作室关闭旧面板。
- strict采用在途计入pendingProjectIds，与新退出前保存门禁并存；普通只读refresh仍不当未保存。新稿在首卡命令在途出现，剩余模型命令停发，后续保存新稿且不回滚已完成首卡。
- 当前创作卡被绑定为项目图片参考时，仅归一该绑定自身entityRevision投影，避免本次设定修改升版后误报失败。Take修订/hash、绑定/授权代次、来源身份和外部参考修订、参考删除仍冻结并零命令拒绝。

合并后的最终完整前端174文件通过、2文件跳过；**2606测通过、3原条件跳过**，studio脚本、全类型与Vite构建通过。新增真实store命令模拟由8增至15例；与核心/sync、退出/本机草稿和reference-fence共7文件176例通过。最后候选文案调整后预览4例和完整类型/构建再过。未为合并另外启动PG、worker或收费模型，上游R04的真实PG证据保留其原时点，不冒充本任务三技能真实PG已验。

最终浏览器再核合并后的导演分镜生成/采用，原任务caa58320-b741-4604-b234-0f62b9e0a007及“已采用”提示可见，真实组件使用固定假后端；桌面截图.local/creation-skill-browser/director-final-adopted.jpg。手机几何沿同Panel前述390/320稳定证据，未改布局CSS。隔离服务已由本任务停止。

独立后端只读核对发现普通text Run沿原链会把结果存为Markdown候选Asset/Take并可能升工程修订；**采用前零命令只指前端提案阶段，不声称整个真实Run零工程写入**，正文仍须明确采用。普通Runtime仍有memory.search/skill.load只读工具，单步若无有效JSON会拒绝结果且不重派，真实模型质量未验证。UI已改“尚未采用/已采用”并说明原任务保存运行记录及文字候选，避免把候选存档与正文采用混称。

本轮仍有边界，未部署共享主站或改账号/模型配置；多块canonical对白、正式连续性及多命令非原子边界保持。实际最终合并提交/推送及PR主仓回读由Git历史核对，不能把本段源码与隔离验证当上线。

最终推送前主仓再推进6ab1ebcd（R09本机开发者中心部署/后台开关与验证）。已在既有冲突处理授权内正常合入，保R09最新正文与历史来源；只解决集中记录与重建投影，web树与已验证6bf375a8完全相同，故2606/最终构建证据仍适用。此处R09本机已部署不代表本任务三技能已部署，后端/脚本原验证沿该任务交接，本任务未额外启停或迁移。
