# R-1023-07 开发者创作团队中心

2026-10-24 Asia/Singapore。用户原话“跟着文档把创作团队系统搞完 开发者可以好好的配置跟踪优化创作团队”。沿原R-1023-07实施进度前进，关联R-1021-07/R-1021-13，不是新的需求编号或改口。

基线为本聊天任务分支ecf4faba（包含主线86ca7248），已fetch核对、正常ff检查主线上游为祖先；旧共享目录及运行服务不接管。本树`codex/creative-team-design`唯一实施。与已获人类授权的“强化功能设计的系统集成”聊天协调确认，其G4已收口且只占用119，本任务认领120。

系统关联六项与合同见[实施合同](../design/2026-10-23-创作团队系统/15-开发者团队中心实施.md)。根集成公共入口、drama实际冻结配置/编译、合同生成和集中记录、独立PG/HTTP/页面与Git；配置代理负责creativeteam核心/120/data配置/API，观测代理负责原任务trace/人工evaluation/比较API，前端代理负责团队中心与可靠操作恢复。所有代理均不启服务、调用模型或操作Git。

本轮开发者管理闭环源码已接通，并通过下述真实隔离验收；Git回执随后记录。36具名职责/三个专业档与旧14执行role区分；真实二岗四任务四工具不因显示或保存变可用。RoleRevision=1、Gateway ConfigurationID、独立岗位配置修订和team recipe修订分列。新定义必须真正进入新prepare/admit、固定task/generation并影响实际专业提示词；旧Run只能原版本，不能只保存表单。

本轮拟验收配置CAS/原回执、发布与旧任务冻结、配方固定定义、脱敏且原作者scope的运行链、人评不生成/采用/发布、普通owner403与Developer撤销、真实浏览器配置→任务→跟踪→评价→改进/回滚。费用、共享部署、unknown原ID、采用与私有正文权限保持。未完成项目不提前报通过，实际命令/失败/证据和提交随后接续。

## 已接通的实际流程

开发者从“开发者中心→创作团队”进入，服务端显式allowlist和每次fresh session核权，不用owner、套餐或本机查看深度推断权限。36职责/3专项/8配方模板保留已注册role/task/operation的实际可用性。当前二岗四任务四工具能执行，其他职责只能维护草案；模型策略固定现有工作室text.generate，知识和记忆检索明确disabled，不能借配置扩权。

定义与配方分别保存不可变修订，草稿head与activation指针独立CAS，原维护命令在发送前可靠写本机journal。保存→合同校验→零模型试装配→明确启用才改变新任务；停止/退役/激活旧版本均留原回执。校验和stage不是语义质量评测。400/403/409准入前失败可无command行；GET原ID不存在仍未知，前端保稿且不自动重新POST或换ID。编辑和评价稿按actor/workspace及原对象隔离，晚回执不得清掉更新的草稿。

drama prepare/admit固定definitionRef/可选recipeRef、专业快照和sourceDigest；task/generation另固定memberId。新旧版本都进入真实编译和实际供应商请求，RoleRevision=1及Gateway ConfigurationID原意保持。发布新版本不覆盖旧任务；配方固定旧definition引用不会自动漂移。限额和工具只能收窄原合同，不改已批准预算。停止在Meter等待后的最后本地发送检查生效，不持DB锁跨网络；原unknown仍按原attempt回读且不新派发。

运行页沿Production/Run/attempt/原工具/读取/交接/finding/返工/候选与采用元数据投影，严格原作者和工程分支，旧generation不取当前task状态。分页有coverage，不把原100/500窗口冒充完整历史。模型/工具私有payload不整包返回。token用量与held/settled积分各取原表，非金额或产能估计。人工评价只绑定原任务代次和实际定义引用，不能采用、关闭独立finding或发布；比较仅本页真实观察，输入相同也不宣称因果变好。

## 实际验证与证据

证据均留本树忽略目录.local/creative-team-verification，不提交数据库、会话、媒体、浏览器产物或日志。

| 验证 | 实际结果 |
| --- | --- |
| 配置核心 | 4项目录/结构、9项真实PG、2项管理HTTP通过；不可变版本、两种CAS、原命令并发恢复、分页、不可用岗、固定配方与跨workspace引用/撤权拒绝 |
| Runtime | runtime-regression.jsonl记录33顶层/68含子例通过、0skip；另原unknown停用回读专项独立记录。新prepare配置变化拒绝旧准入，已admit v1在v2生效后仍编译v1；原legacy编译hash保持、专业/工具/限额篡改拒绝；Meter等待期间停用0请求且原attempt not_dispatched收尾 |
| 数据与HTTP合同 | admin-observation-contracts.jsonl中data14顶层通过；HTTP66顶层与子例通过，旧Snapshot fixture一项失败单列修复后2项复验通过；opt-in浏览器fixture在普通合同命令条件skip，实际单独启动/运行见下一行，未当漏验通过 |
| 真实页面与模型wire | 隔离API8886、Vite5287、独立PG55633。正常HTTP两次save/validate/stage/activate→真实prepare/admit→ExecuteStep读取和候选→Production交付。4次仅本地确定性供应商请求，实际wire顺序v1/v1/v2/v2，均actualSystemContainsFrozenPrompt=true；无付费模型。页面2项10.289秒0skip/0retry，实际保存丢响应→刷新保稿→仅GET原ID恢复、启停/回滚、trace/人评/比较及1440/390/320几何通过，查看/配置/评价未增加原Run集合；根目视5张中桌面/320长稿图，视觉仍待用户评阅 |
| Web与CLI | 完整Web类型、3文件33测试及生产构建通过（Vite3.55秒）；OpenAPI 711操作/650路径/1918schema与实际路由对齐，两份TS和CLI离线目录已再生；CLI169通过/4原条件skip。完整Go所有包编译检查单独通过，不等于全业务测试全过 |

失败原件保留：A-core-first.jsonl的撤权夹具SQL同参数uuid/text推导，改独立参数后2项修复通过；browser-fixture.log漏/v1返回404未派模型，改原路由后真实fixture通过；UI首轮fresh会话epoch变化造成旧核验返回false，开发者中心改成fresh session对象变化重核，第二轮2项通过；CLI首次缺工作区局部ajv-formats，复用已有同版本依赖的忽略junction后169通过；Snapshot旧反射fixture漏现行显式referenceBindings=[]，仅补真实输入/空数组断言，原产品过滤不改。详见buglog和本机原始日志，不掩盖首轮失败。

## 进度和剩余关

R-1023-07及D-ADC-001/002/003/005/006只按已验部分升“有边界”，D-ADC-004知识/制作记忆仍“只定规则”。集中台账、模块、对象、README、协作清单与脑图已同步；旧角色/流程设计不批量升档。普通共享主站未部署，新增120不能直接对不符现行迁移链的库盲跑。后续应沿本版部署/回读维护身份与配置，再按原合同逐岗接真实工具、知识记忆检索和独立质量评测，不能靠勾选模型/目录宣称已可执行。费用、正文/媒体采用、首帧、真实交付和unknown恢复边界不扩大。

## 合后最终核验

业务提交83785ea5，正常合入GitHub cac5b580（含帮助真实入口、保稿与订阅上线记录）。六个Markdown日志冲突保双方正文，buglog逐ID三方核原条目完整、777条去重记录保全，四份进度投影重建为113模块/100需求/757细项/312关系；业务源码无冲突，未操作原共享checkout或服务。

合后完整类型/生产构建（Vite3.58秒）、3文件33专项与两条真实页面再次通过，页面耗时11.222秒、0skip/0retry。新隔离schema http_fb10a743重新走实际配置→prepare/admit→4次loopback模型wire→候选/追踪/人评，随后明确stop，fixture正常PASS（86.80秒，package91.126秒）并自动移除schema/API8886。此前单独新增的“停用后原unknown照原ID返回、1原attempt/0新增发送”真实HTTP断连专项也PASS（5.66秒）。不把两次UI验收的4+4本地wire混称收费调用或独立8岗。

原第二fixture在页面通过后等待根收口、遭Go默认10分钟timeout，原日志/数据库只含本次夹具；已将精确自有http_9283824a schema先备份到.local/.../browser-second/original-fixture.sql再删除。本轮最终fixture用-timeout 30m且页面后及时stop正常清理，不扩大业务deadline或靠延时掩盖产品失败。合并投影初次因conflicted旧snapshot无法JSON解析而停；预置本次已提交的四个可再生投影后重建成功，初次Node git-show默认1MiB缓冲ENOBUFS也留证并改显式大缓冲，不改业务来源或丢双方台账。

只清理本任务自己的临时API/浏览器预览/独立PG，媒体、证据、备份和运行数据留本机忽略目录。最终Git普通merge/推送与回读另按真实历史补记，未部署共享主站。


2026-10-24 Git交付已核：业务83785ea5正常合cac5b580得到82d2e23616518e427dadec5175acc4550b6524cb，GitHub任务分支和master均实际推送并ls-remote回读同SHA。按并行集成人流程在忽略目录delivery-master建独立master checkout，从GitHub主线安全快进已验整合提交后普通push；原共享master/源WIP/运行服务未接管。最终源码、测试和数据边界保持，回执提交本身以Git历史为准。
