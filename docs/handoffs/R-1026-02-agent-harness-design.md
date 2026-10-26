# R-1026-02 智能体优化设计与实施交接

## 任务、授权与现场

- 用户原话先为“你觉得我们工程中智能体设计该怎么优化完善 好好设计”，随后“检查看看有没问题 好好开发一遍”。后一句授权同目标实施，沿R-1026-02进度前进，不新编号。
- 整体有边界；后端新循环/补读/恢复为库里有，普通入口的隔离页面验证不等于共享主台部署。全任务图、全专业独审、媒体观察与团队Experiment适配仍未接。
- GitHub origin/master核查基线65efd8a2a06dc496d68902f416d77faf280610e0；本次接设计提交723ecb18，分支codex/agent-harness-design-20261026。
- 任务工作树C:/Users/qianye/.codex/worktrees/agent-harness-design/orafo。原C:/Users/qianye/Documents/ChatGPT/orafo停在2041f1a5且有其他任务修改，本轮未纳入、重置或切换其分支。
- 根负责原attempt恢复/集成、生成合同、中央记录和Git；三子代理分别实现最后准入及六步收尾、固定材料与历史、原事项和评测候选接线，并交叉复查。
- 无共享服务启停、数据库迁移、真实供应商/商业模型、付费试验、采用、发布或部署。测试仅自有隔离PostgreSQL和loopback假供应商，原余额/批准/unknown与跨人私有范围保持。
- 本记录是关键对话摘要和实际工程交接，不是完整聊天导出。

## 系统关联与实际接线

用途和权威对象见[17册六项系统检查及本次实施](../design/2026-10-23-创作团队系统/17-智能体运行闭环与持续改进.md)。直接使用者仍在个人/画布助手、项目协作和开发者创作团队；没有第二份正文、余额、批准或运行状态。

| 链路 | 实施落点与实际结果 | 未接边界 |
| --- | --- | --- |
| 最后来源准入 | personal_dispatch.go在Meter等待后短事务复核记忆、对象版本、历史继承pin、报告来源、当前权限和控制；事务提交后才HTTP | 本地准入不与外部HTTP原子，不召回已发送内容；旧0不豁免撤权 |
| 六步收尾 | 新PersonalAgent/CanvasAgent binding固定loopPolicyVersion=1；最后一步不提供tools；非法最终工具/重复call/直接媒体保原证据、停止工具/素材登记，无第7次调用 | 旧0原请求策略保持；未知版本在compile/prepare/send/tool及spool finalize均停止，保原回复和用量 |
| 材料补读 | current_objects_list/current_object_read/conversation_history_read真实只读工具；固定revision、Unicode范围、history_order原水位及coverage；原概览只safe text；近期答案和history工具沿原SourceMap继承对象依赖，检查标记同时证明空依赖，不把缺pin视为空 | structured script/speech/media像素仍notRead，末页truncated=false不当全文完整，建议不当用户授权 |
| 原回复恢复 | agent_reply_recovery.go沿原runtime_attempts保存response_received，原operation/call逐条回执；没有spool仍从原回复接续 | 没有重新调模型或新账表；仅已核读/确定身份提案可恢复，外部unknown只查原编号 |
| 存储不确定 | 普通SQL/transport错误原样返回并保原reply；productionAuthority只将真实无行/角色不足视为权限拒绝 | 不以临时故障证明已拒绝或已成功，不为恢复盲目重做有副作用工具 |
| 事项进入文字创作 | ProjectCollaboration→Workbench→DramaReworkPanel类型化导航；本人accepted的当前剧本/scriptDocument事项显式加入准备，目标/保护版本与原稿复核，原输入保留 | Take/Clip/其他实体明确不支持，前端GET不是后台授权；返回只预选原task，关联/正式提交仍原命令 |
| 完成事实 | 原执行、正式提交、局部审核、实际使用分别投影，缺失/不可读/unknown不冒充完成 | 全专业finding和独审返工未新增适配；媒体制作/实际观察/采用继续原独立入口 |
| 固定人评候选 | 已保存人评→最小引用的本机不可变候选修订→白名单JSON→原TeamDefinition版本比较；固定原task/generation/run/input/source/definition及局部artifact用途 | 输入仅摘要引用，不是可重放用例；分页未固定历史snapshot显式保缺口，不偷换PromptDefinition或创建Experiment，不发布或批准 |

评测候选的后续使用仍需重新核当前来源许可。候选没有prompt、正文、自由评论或批准；原人评和原版本管理继续独立可回读。不同版本配置/现有观察并列不构成因果或专业质量结论。

## 发现的问题与修复依据

1. 发送前存在等待期间来源变化窗口，准备时检查不够。现核Meter后最后本地准入，覆盖删除、禁用、更正、权限取消和控制；无关记忆/资料改名不会误杀原有效来源。
2. 原六步上限仍可能在第六步产生工具，最后没有可用输出；新策略保原最多六次，最后无tools，非法调用明确未执行和失败，绝不第七次补答。
3. JSON不保存gateway.Result.Artifacts（json:-），必须在持久化前拒绝文本助手直接媒体，不能在恢复后因字段消失误放行。
4. 原回复/逐工具结果依赖本地spool，不足以跨worker恢复。现在原模型回复先落原attempt，每条原call回执独立追加、已存回执复用。
5. 暂时SQL故障曾被转成永久denied；共享productionAuthority又将任意QueryRow错误当AUTH_REVOKED。现只存可证明的domain/runtime拒绝，两个真实PG表暂不可读用例均能修复后沿原call继续。
6. 未知策略原spool可能绕过compile进入finalize。现先记录实际用量，再停工具/登记/Settle，恢复旧0仍能使用原spool且不重复记用量。
7. 原个人概览可能把script envelope的chat/UI带入；现复用safe text投影。history_order固定上界避免同戳丢轮，旧预览只在可证明原scope/版本时复用，缺pin不继续发送。
8. cacheScopeNamespace故意不含accessEpoch；新导航单独固定/核对权限代次。事项变化保原草稿，不能静默改范围重发。
9. 真实人评候选页面发现读取证据ID是有界call/read哈希标识，不能一律当UUID；现按原entryId/readReceiptId分别保存1–128有界调用标识，领域对象UUID继续严格；无效或缺失读取回执明确阻断。真实PG页面复验通过，原失败报告保留。
10. 提交前追到历史答案对象依赖没有继承：已有memory/report门不足以保护旧对象派生答案。现从原Run保存的attempt/render/配对工具回执聚合最多256个对象依赖，通过原SourceMap及原render hash逐轮携带；不递归查祖先Run、不新增公共字段。来源失效/缺证据时保原用户语句，停止复用相关assistant；同对象不同revision拒绝混发。正控包括两代答案确实进入上下文与分页，反例含Meter后换版/删除且无新provider。
11. 新回归正控还抓到完成Run只读编译缺checked marker，现把本Run已保存答案绑定其原来源；旧测试手工render={}和裸HistoryMessages调用改为真实编译/Hash/Sources，保全部原断言。删除夹具先去本对象board引用，未放宽正式FK。首次2项/随后1项失败报告完整保留。
12. 并行首次编译、slice比较、公开StepResult不返回私有tool messages及strict UI夹具缺memories GET的红例均保留并修正；没有删除断言或把模拟回执冒充真实执行。

错误与教训已记.wolf/buglog.json及cerebrum。设计阶段features链接ENOENT保留历史；本次修复没有回改已记录失败为绿。

## 实际验证

证据保存在任务树.local/r1026-02-execution，不进Git。供应商全部loopback，不加载或输出任何真实模型密钥。

| 检查 | 实际结果 | 范围与限制 |
| --- | --- | --- |
| 新材料与旧Canvas读取专项 | 10顶层/13子例，22.539s，0fail/skip | 真PG、Unicode尾页/原同戳历史/legacy安全预览、3次本地HTTP循环及对象Meter后换版 |
| 六步/最后准入及邻近专项 | 12顶层/23子例，65.681s；补门3顶层/12子例33.855s，均0fail/skip | 包含旧0真实工具白名单、报告pin、原Meter控制/来源和HTTP内资料事务，未跨HTTP持SQL锁 |
| 原回复恢复专项 | 6顶层，17.320s，0fail/skip | 丢spool/原receipt复用、purge/计划/参数冲突、未知工具known denial及project_list真实SQL故障恢复 |
| 未知策略原spool专项 | 1顶层/4子例，23.354s，0fail/skip | personal/canvas×text/tool，未知2不收口/不新provider，旧0继续原spool，真实32 reported tokens单记 |
| 完整个人/画布/Agent邻近回归 | 78顶层/223子例，314.784s，0fail/skip | 包含原媒体相邻守卫；运行时点在最后未知策略及productionAuthority窄修前，后两项由专项补证 |
| production权限及新对象存储恢复 | 12顶层/26子例，62.628s，0fail/skip | productionAuthority窄修后，current_object_read真实projects暂不可读保0receipt，恢复原文 |
| HTTP合同/个人/画布邻近 | 19顶层/44子例，60.504s，0fail/skip | 实际PG与HTTP；不是全后端套件或共享部署验收 |
| 后端全包build | go build -p 1 ./...实际exit0 | 源码编译，不等于全业务测试通过 |
| 完整Web与Studio | 最终4271passed/3原skip，261文件通过/2文件原跳过；类型/生产构建通过 | 包含真实读取ID修正的最终源码，Studio通过；商业模型质量与用户视觉仍未验 |
| CLI与规范 | CLI169pass/4原skip；OpenAPI及两份TS实生；803路由/735路径/2126schema目录生成和check通过 | 无新业务HTTP，生成不代表模型品质；CLI新来源摘要随源码校准 |
| 原事项普通App | 5passed，30.9s，0skip/fail；1440/390/320截图已核 | 真App+静态HTTP；正常每例2次明确mock prepare/admit，未include/返回/失效0新POST；不冒充PG执行 |
| 固定候选真实PG/App | 最终1passed，5.1s，0skip/fail/flaky；真实fixture正常退出PASS，173.23s | 新真实人评/来源ID、候选保存/刷新/父子修订/脱敏JSON/三宽/两原ref比较，浏览器0POST、Run集合不变；Go收尾断言仍仅原4次loopback |
| 需求投影 | features:build/check通过118模块/109需求/798细项/337关系 | 38历史关联、26模块待核档及14细项未核档保持，生成不升业务档 |
| 最终历史来源/个人/原回复联验 | 38顶层/47子例，318.615s，0fail/skip | 原两代历史答案真实可用、对象来源随原SourceMap继承，换版/删除只withhold助手派生内容；Meter后换版0新增provider。含旧0、原记忆/报告/分页及原回执邻近回归 |
| 最终存储故障/策略恢复联验 | 7顶层/4子例，40.158s，0fail/skip | 含数据库写原reply故障保原spool、修复后0次新provider恢复，以及未知策略/旧0原spool兼容 |
| 数据及暂存 | data:home:check与cached差异检查按本轮实际通过回执 | 不收.local证据、媒体、数据、秘密或原目录WIP |

最后补门首轮测试机Docker API/55761暂不可用，失败报告另存；仅在核对原专用容器完整ID、PG18.6及ready后复跑，但Docker再次中断。最终改用本任务新独立native PostgreSQL17.11，loopback55861/私有dataDir，只复用已存二进制，不启动旧数据或共享服务；本组验证版本单列，不冒充18.6最终复验。工具清单刷新时临时函数store丢失导致一次只读Git状态落在原目录，未作修改；后续全部命令固定绝对工作树。

没有真实商业模型质量、团队完整实验、媒体成片、跨机或共享部署验收。本次接口字段只新增binding策略版本；未扩当前Run权限或旧Run工具白名单。

## 设计与操作档位

D-HARN-001通用任务能力/计划仍只定规则；D-HARN-002补读及003原停点恢复为库里有；D-HARN-004全专业核对/返工仍只定规则（只增加原事项事实投影）；D-HARN-005当前剧本事项及006固定候选为有边界。原其他功能档位保持，未因本次专项统一升档。

17/17a/17b顶部已记录实施范围，原卡保完整目标与未接部分。不得把C1/C2、全岗位或收费回归写成已完成。

## 环境、资源与交付

专用测试容器orafo-agent-harness-r102602（postgres:18.6、loopback55761、独立库/随机schema）只服务本任务。真实候选fixture8886、预览5287与静态5311均任务自有，不使用默认5173/8790/共享测试档。最终容器已精确核ID后正常stop为exited；8886/5287/5311均无监听，未动其他服务。第一次真实UI绿后原fixture触Go默认10m超时，失败log保留；新独立fixture显式匹配其人工验收20m生命周期的25m测试上限，按同一严格UI新ID重跑5.1s并立即stop，正常PASS且原4次wire未增，非放宽业务超时。

按明确路径提交源码、测试、设计、交接、需求投影和OpenWolf记录；不提交原目录WIP、.local、node_modules、数据/媒体或独立仓库。只推GitHub任务分支，未自动更新master、未推Gitee。收尾fetch见主线另进f5da0ec4/211864ad（协作拒绝分类/部署回执），没有纳入本任务、覆盖其成果或把其部署归因本轮；下一位集成人按真实分支正常合入。任务提交/推送及远端SHA以实际Git回读为准，不为嵌自身SHA改写提交。

下一步接本分支时先核Git历史和当前来源，未适配能力沿原设计补领域合同；收费内容质量、采用或部署按各自原门禁，不从本次开发授权推定已开放。

最终环境与清理补记：末轮共享Go缓存曾报go/ast、go/parser cannot find package；标准源码存在且go list可读。未清共享缓存，改用本任务独立GOCACHE/GOTMPDIR，保正常vet与全部测试后在独立17.11得到38顶层/47子例零失败零跳过。确切外部缓存异常原因未证明，失败原件保留。Docker原容器已按完整ID再次stop并回读exited；native私有cluster快停60秒未结束，核原PID75760、55861及绝对dataDir后，仅对本次可丢弃测试cluster执行immediate停止，原postmaster.pid消失、端口无监听，未触旧库或共享服务。

2026-10-26第二轮：用户明确‘继续’，沿本编号接任务计划与选定专业审阅闭环。开工先正常合入origin/master=6e1770fd，保EPUB导入、原保存身份及协作部署回执；仅集中记录/生成投影有冲突，正文按双边内容和逐ID三方合并，规范/双TS/CLI目录重生。此处为同步基线，新增计划与审阅接线尚在实施，不据合并报验收或部署。
