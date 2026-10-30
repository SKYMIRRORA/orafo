# R-1023-04 会话防丢与素材同源实施交接

2026-10-26 GitHub需求接收：开始51时完整G5尚待合，随后fresh主线fb3c3b0c已承接其源码/合同，本轮正常合入并保下面全部G5回执；来源需求与旧清理停点见[跨机总汇](R-1021-09-requirements-from-other-computer.md)。未共享部署，不取消或重派原任务。

## G5 私有记录互链与恢复接续（2026-10-26 Asia/Singapore，已完成恢复树隔离验收）

用户本轮原话“继续”。沿R-1023-04原系统整合方案推进G5私有记录互链；以下接线范围为沿原目标的实施安排，不把这句原话改写成用户逐项指定新功能，不另造需求编号，也不重做R03已有历史搜索、两跳关系或协作界面。

当前恢复树为 `C:/Users/qianye/.codex/worktrees/g5-record-links-recovery-20261026/orafo`，分支 `codex/conversation-assets-g5-recovery-20261026`，重建基线 `211864ada1bcba59a8936eb841b6970f2b79065f`。原工作树失联后的恢复、验证与本节记录均沿此新树进行；重建完成不等于本批业务验收完成。

| 系统关联检查 | 本轮落点 |
| --- | --- |
| 用处 | 创作者从一条原会话、生成历史、候选或当前创作步骤出发，核对真实产物、采用事实和具体剪辑位置，减少反复找节点、把同名候选或同Take另一处使用误认成原结果。 |
| 位置与能力 | 复用原Run、attempt、登记命令/event、Take/Asset、创作过程及FilmTimeline，新增共享私有只读去向面板与薄导航；不另建结果库、历史档案或执行引擎。 |
| 上游 | 原入口提供原runId及精确workspace/actor/project/branch身份；候选入口额外锁定expectedTakeId。服务端交叉核原attempt产物与登记证明，原会话继续核thread/turn和父子工具回执，不从可写provenance或本机任务缓存证明关联。 |
| 下游 | 用户查看已证原件SHA、当前Take状态与可核采用指针，再明确定位当前节点或精确clip usage；采用事实和本usage使用独立，定位不自动采用、插片或编辑。 |
| 接入 | 原候选、生成历史、当前过程行和原会话复用专用trace GET及原时间线读取。current-author/no-store、精确scope、离页与晚回隔离、fresh导航和旧输入checkpoint均守原门禁；无proof或来源失效明确收起关联，不用读取触发业务POST。 |
| 验收 | 原普通页面生成候选、明确采用、同Take两处组接后，从同一原Run核对真实产物并只定位指定usage；同时核丢GET响应、刷新、撤权/缺源、伪provenance、跨scope晚回和quota保稿。恢复树纯测、后端专项与普通页面2条均已有新回执，最终证据见下文。 |

本批进度有边界。原会话与Production只给已核ID元数据，完整thread/Production导航及公开分享来源水位/outbox派生撤回未开放；商业模型及作品质量未验，未共享部署。以下三段是本轮细项的固定来源正文，最终页面验收回执另行追加，不用旧报告替换恢复后验证。

G5原任务去向：私有GET以原workspace/actor/project/branch/run五项身份固定范围，沿原专用Run可读权限且限原作者；实际attempt产物索引、确定性Sink登记命令与原event/changes交叉核实当前原Take/Asset及SHA，不凭可写provenance、同名或时间接近造关联。当前selected/status与可核take.select原完整回执分别呈现；当前媒体clip使用沿原tick/timebase/rate和修订读取，不造sourceMap。原会话与Production只给已核ID元数据，不复制正文、Prompt或执行请求，不授采用/下载/执行。

G5片段定位：点击后先重新GET原任务去向，源不可读立即清旧关联，原usage/take/revision须仍在当前证明；再GET原FilmTimeline，按精确使用位置与当前修订定位、选中并移动播放头。另一处同Take不能代替已删或已改位置。定位不调用save/assemble/edit；旧局部输入必须先保本机副本，quota或checkpoint失败时保旧片段绑定，字段、预览与确认的handler均阻断旧输入作用于新片段，明确保留副本并重新读取后再继续。

G5当前过程入口：原候选预览、生成历史的独立“查看原任务去向”按钮、当前创作过程行和原会话“查看原任务”复用同一私有面板；原thread/turn及父子工具回执校验保持。过程沿原50项分页和coverage，不另建档案；固定版本历史不冒充当前采用或当前clip位置，原会话/Production完整导航及公开分享来源水位/outbox仍未由本批完成。

### 工作树消失事故与恢复事实

用户确认“正在清理，我会先暂停”。本批活跃的旧工作树 `C:/Users/qianye/.codex/worktrees/conversation-assets-integration/orafo` 中，原源码与 `.git` 标记消失，后续命令已无法将该路径识别为Git工作树。该事实与用户确认分别记录；未据此推定具体清理命令或执行者。团队停止向旧现场写入、清理和重跑，根在工作树外的 `C:/Users/qianye/.codex/recovery/orafo-g5-20261026-074000` 保存仍可取得的日志、独立PG schema dump及进程信息，两个原unknown Run保留，不换ID、不补派。

旧普通页面验收已出现2项FAIL，尚未取得本批最终页面通过回执，不能写成通过。旧源曾汇总的Go22项与Web4257项报告大部随现场丢失，现只作历史记录；剩余日志或旧汇总不能替代恢复树验收，也不能据此把原失败抹去。恢复期间未对原unknown任务作取消、重派或结算。

根从211864ad建立上述新树，团队将可重建的源放入工作树外 `source-recovery` 安全缓冲后再统一复制，重新接回入口与导航。此前未保存各最终源码的独立hash，无法证明重建字节与消失前最终源逐字节相同；本次已核的8个前端认领文件与本次安全缓冲逐字节一致，仅证明本次恢复传递完整。原数据库dump、日志与媒体不随Git提交，恢复源码不当原运行数据或服务已恢复。

### 恢复树首批已验与当时下一步（历史，最终结果见下节）

前端在新树实际重跑6个文件71项，71PASS、0FAIL、0SKIP；覆盖trace严格身份与event序号、expectedTakeId候选证明、fresh导航清旧、Tools输入片段绑定及quota保稿、原编辑草稿/恢复渲染与编辑计划。报告为 `C:/Users/qianye/.codex/recovery/orafo-g5-20261026-074000/validation/frontend-recovered-r1.json`，SHA256 `faee5e50d9d269fc62c191005a09b2a4d9cc4bf1005db37979d7a772b24eeb7f`。同树 `node node_modules/typescript/bin/tsc --noEmit --project web/tsconfig.json` 实际exit0。B在恢复树重新执行的后端22项已通过；这两组新回执与旧源汇总分开，不推算未重跑范围的通过率。

下一步由根在本恢复树核对公共入口与合同、应用四项细节delta并按本节固定正文重新绑定来源行号，随后重建前端、运行真实隔离页面链并保留每轮原报告与截图。最终页面仍须核候选原件与采用、精确第二usage、unknown GET恢复、scope/来源失效及无新执行写入；在取得实际回执前保持待验，不报本批完成、共享部署或商业质量通过。README、STATUS、台账、AGENTS、CLAUDE、特征投影和Git由根串行收口。

## G5 最新执行链合包验收与实际Git回执（2026-10-26 Asia/Singapore）

最终交付与合包复验目录为 `C:/Users/qianye/.codex/worktrees/g5-record-links-delivery-20261026/orafo`，分支 `codex/integrate-g5-record-links-20261026`；旧恢复树及其旧dist不冒充最新同包产物。后续接手先核fresh GitHub与本地修改，不动原shared2041目录或原unknown。

业务与合同已正常合入GitHub master，提交 **fb3c3b0cf171f15ac3983226c9189eab7f52e01b**；origin/master、codex/integrate-g5-record-links-20261026、codex/conversation-assets-g5-recovery-20261026已atomic推送并分别ls-remote回读同SHA。原9a7任务、82d/6bb中间包、远端前进拒绝均保留；合最新51f20b1e的正常merge为c0cfa70c，生成合同补齐为fb3c3b0c，无强推/Gitee操作。这是源码交付，不是共享部署或接收端已取到。

| 最新实际输入与检查 | 结果与工作树外证据 |
| --- | --- |
| 私有去向/实际HTTP | 22PASS=6顶层+16子例，0FAIL/0SKIP；7e9-runtrace-final.jsonl SHA256 9dbd4252b2e915d670e5b772105badc8da41656da366db8272db80aec0103f3a。实际物理输入已合51f；文件名保原轮次。HTTP1顶层PASS，7e9-http-final.jsonl SHA256 afa6a5aa2a30d54990fabab80666b5a344668e03e5ea3d4818d2c6a238076aff，真实PNG/原采用/clip usage和GET前后计数均核。素材74项对应上一节，相关源本轮未变，不重复累计。 |
| 全前端最终 | 原5000ms断言/超时未改，maxWorkers=2完整套件4438PASS/3项原条件SKIP，Studio通过；web-51f-bounded-final.json SHA256 3c69fda746d988d55a3e61b04bc0f6aa5c7e2095e6469c3bdfd106e0d35bf300。首次默认并发4437PASS/1个200批次用例超时/3原SKIP保留；同源单文件84PASS，该用例1055.77ms，独立报告SHA256 dde4fb8262fbe34bd3f4a587ddd407f021896c5eaaa5fc0494692a48a533de31，不将首FAIL销案或写一次全过。 |
| 类型/构建/二进制 | 完整tsc与标准Vite构建9.31秒/exit0，api/worker两cmd实际build exit0，仅外部产物、不执行。 |
| 普通页面最新包 | 2PASS/0FAIL/0SKIP/0retry/0flaky，50.080秒；e2e-51f-final/report.json SHA256 462722952cb5bd47b42fec3fe7cd138d947769428ee486ffe2a15e1d5715c0dd。原候选→明确采用→同Take两处usage→精确U2/选中/seek2秒；原GET两次丢响应、明确重读和历史刷新共4次同Run GET，读取阶段0创作POST/新Run/账目增量，未采用候选仍未采用。 |
| 合同与CLI | 新805操作/737路径/2150schema，全部登记、catalog check通过；CLI169PASS/4原条件SKIP，离仓离线包通过且0生成请求。 |
| 同包输入 | 3929源码/合同/测试文件及201产物，UI前后0漂移；sourceDigest 9c8634370f32ce04659f74d9fed114709ec11a26038e339c6f63fbe74f7d9452；distDigest 6edc7d118038792a91457350b2ff0cc3389823adcc5d31d8a5ca05527b5ec5c4。 |

完整新证据为creation-trace-51f-final-summary.json，SHA256 6f06fa2e5ddad78fbe3e89f215000decd5b3f6444f98d0b71d54b0a258391227。正向原Run a6c631f8-50bf-402b-b0a1-9da4dc069667、Take c9102e05-eaf7-5a17-a526-153a61304a2a、人工采用b6cdbd22-3092-4f1e-a669-bc902332c8b1、U2 27381bde-65a1-4302-b34b-9269998600a9均沿原身份；两份原PNG1024²/5343B，仍同707d0e2c…7e8ee SHA，1440/390截图根已目视。该轮2次真实回环图片制作、0商业调用，不称零供应商请求，不作商业视听质量认可。

最新fixture仅http_06ba3def，已正常stop/PASS；自有8908/5308/55826均再次精确停止，容器/volume和外部证据保留。旧http_105c1dc0两unknown仍各原ID/waiting_external/attempt1/provider_usage1，unknown-preservation-51f-final.jsonl SHA256 51b4966bd2834740ad76d46fe181ba02c4a8fe934f286ec46fc3310471c41372；原dump摘要保持，未补派/释放。原shared2041目录、WIP与服务未操作。本批仍有边界，完整thread/Production导航、公开来源sourceEpoch/outbox撤回仍未接，未共享部署。后续仅补本Git回执的提交不改变上述已验业务输入。

## G5 合最新制作/素材修复后的最终交付包（2026-10-26 Asia/Singapore）

任务分支9a7c39e0da37e340b762907c8c25863c2956db24已推GitHub并实际回读。第一次交付包82d42640向master的atomic推送因主线前进被拒绝，未覆盖远端；随后正常合fcae90694730为dcd909c5，保原文字比较、剪辑节点时间线入口及素材媒体探测限制。以下是该实际合包的新验证，不以先前恢复树报告代替；此前所有失败与首轮通过均按原时点保留。

| 最新合包检查 | 实际结果/外部证据SHA256 |
| --- | --- |
| 素材/媒体限制 | 去重74PASS，0FAIL/未覆盖SKIP；首轮62PASS/1opt-in SKIP保留，显式实际duration12PASS补齐该条件项。fca-media-policy.jsonl 6059007f31c4683c401d6404b88bee50b73164664ac306ff68c8ee7f7a8a6e6c；fca-duration-real.jsonl 51f918b5170efd54d093859714b41c94be3a8cc4b73c31dc30eea7476315f7d9。 |
| 原任务证明 | 22PASS=6顶层+16子例，0FAIL/0SKIP；fca-runtrace-final.jsonl 8ed26064f6c73a345c7646f160ab17c3d81a80427a99a36f8dd0565befefd020。 |
| 真实HTTP链 | 1顶层PASS、0FAIL/0SKIP；fca-http-final.jsonl 421fb92eb3875ba2e8d8275e1d00c9d26e583de454de3de08cc2470e9b9c30f1，5343B真实PNG仍为同707d0e2c…7e8ee SHA；本地供应商请求与原登记/采用实际发生，读取不增量。 |
| 全前端/类型/构建 | 4339PASS、3项原条件SKIP；Studio及tsc通过，标准生产构建3.72秒/exit0。web-fca-final.json 4f2fe38e198df7330a13eacb37c9d85c52bc70dd54c9b09287b7d01693800df1。api/worker两cmd实际build exit0，仅外部输出不执行。 |
| 普通页面 | 2PASS/0FAIL/0SKIP/0retry/0flaky，28.735秒；e2e-fca-final/report.json a8de52c221941aa4880a082a51aea1170c94c169a23dc687f054e8b6b2045472。同Take两处usage精确选中第二处/seek2秒，原GET两次丢响应后的人工重读和历史刷新、Snapshot/Run/账目不变、0创作POST均实核。 |
| 合同/CLI | 804操作、736路径、2140schema全部登记，catalog check及CLI169PASS/4原条件SKIP、离仓离线包通过，0生成请求；未因合同给读取授执行权限。 |
| 同包身份 | 3892源码/合同/测试文件、201产物，UI前后0漂移；sourceDigest 153dca8e60d663b58930846473c010397fc2b135334a5dc3078d5c53c58688dc；distDigest 02d2fa60b1cbf3136df4c3553a49c84e7f07805cb74164e21cb18f493a269351。检出CRLF的raw hash独立记录，规范化Git blob未改，不冒用恢复树LF raw摘要。 |

证据仍在本机工作树外的安全validation目录；creation-trace-fca-final-summary.json SHA256 223c1544fbc72db57dfdd855351741fb1b124181683213166f6dbd8f019a0024，含两份实际PNG与1440/390截图。根已目视两宽页面。本轮2次真实回环图片制作，商业0；读取/导航阶段0新Run/账本/采用。新fixture仅http_ba40744c，已自然stop/PASS；自有8908/5308/55826再次精确停，PG卷保留，旧http_105c1dc0两unknown再次核为原ID/attempt1/usage1，未重派。共享服务、原2041目录WIP未操作。

本批私有互链和使用定位有边界；原thread/Production仅已核ID，完整导航与公开来源水位/outbox撤回仍待接，未共享部署或验商业作品质量。主线最终推送及远端回读回执随后按实际发生补记，不把前述atomic拒绝写成已交付。

## G5 恢复后最终实测与交付边界（2026-10-26 Asia/Singapore）

已从原候选、生成历史、当前创作过程及已核原会话入口接回同一私有原Run去向。实际PNG候选先保持未采用，人工采用后显示原登记命令与可核采用命令；同Take两处usage分别保原ID，明确选择第二处后原时间线精确选中并seek到2秒。查看、重新读取、过程/历史导航和定位不新增生成、采用、组接或费用记录。原会话与Production完整导航、公开分享sourceEpoch/outbox派生撤回仍未接，本批整体有边界；共享未部署，商业供应商与专业作品质量未验。

复审另修原节点定位的异步快照窗口：关闭面板后合法定位仍可继续，离页、Help暂停、账号代次、工程/分支或路由改变后拒绝迟到结果；后一次focus或打开新trace会失效旧pending定位。工具输入的quota失败仍保原A片段副本，不让旧输入配当前B的CAS送出。两项都有真实deferred/handler回归，未只靠disabled视觉。

| 恢复后最终验证 | 实际结果与证据（本机外部安全目录，不入Git） |
| --- | --- |
| 合后Go原任务去向 | ^TestRunTrace：22PASS=6顶层+16子例，0FAIL/0SKIP；backend-merged-final.jsonl，SHA256 4d1f5a6c158ece2ab41387b4dac15f34fe2692f826f2d36e83d49d0c8f175f04。 |
| 实际HTTP制作到采用/使用 | TestCreationTraceHTTPActualCandidateAdoptionAndUsagePG：1PASS，8.17秒，0FAIL/0SKIP；http-merged-final.jsonl，SHA256 2fc621900db6df06abc4af3dfbd8c08bb470d31f4740ceeecaa994bdbd4c382b；真实PNG5343字节/SHA256 707d0e2cf9e9d0e0c2fe1cfa3a5d6704f77575f3ca9e0b5616b89c2b3727e8ee，读取前后Run/attempt/command/Asset/Take/provider_usage及本地供应商次数一致。 |
| 全前端与Studio | 合后最终4325PASS、0FAIL、3项原条件SKIP，Studio脚本通过；web-merged-final.json，SHA256 a0b139d72bbb410163c7e524bf961146ee98ba36bef8a3975d50936af06f2faf。 |
| 类型、构建与二进制 | 完整tsc及生产构建exit0，Vite3.75秒；api/worker两cmd实际build exit0，仅输出安全目录，未执行或部署。 |
| 普通页面最终merged-r2 | 2PASS/0FAIL/0SKIP/0retry/0flaky，25.9秒；e2e-merged-r2/report.json，SHA256 8fe92c15bd9c46a85c3725257300582ea1f59f7ee94289e2e6524caaa680dbf6。原候选→明确采用→两处使用→精确第二usage/选中/seek，过程/历史GET-only；错误恢复与刷新保持原ID、Snapshot/Run/账目一致。 |
| 合同与CLI | 804操作/736路径/2140schema、全部路由已登记，catalog check通过；CLI169PASS/4项原条件SKIP，离仓离线包检查通过，无生成请求。 |
| 同包身份 | 最终3880个源码/合同/测试文件与201个产物，UI前后0漂移；sourceDigest 259b241f609f26a42a0a01f7ce53b7a036bfed4fe89d1dac7f6d540156174433，distDigest fecb316895a84f91d4e74ee834106c9549b22bbc7654b5c43a6833853a6b9081。 |

最终证据根目录为C:/Users/qianye/.codex/recovery/orafo-g5-20261026-074000/validation。1440/390截图已由根目视，原PNG为本地合成技术夹具，不作商业画质认可；每轮页面的2次图片制作均真实HTTP到回环供应商，商业调用0，不称零供应商请求。合后首次merged-r1为1PASS/1FAIL：原Http对失败GET会短暂重读一次，旧故障只丢首GET而第二次已成功，故没有错误提示。仅改e2e故障注入，严格丢同一原Run的两次GET并核原响应，验证alert/清产物；明确人工重读第3GET、刷新历史第4GET，0业务POST断言保持。该轮报告完整保留，不把它写成一次全过；产品和dist未为此改动，测试源的单文件变化及前后seal分别保留。

清理事故产生的原2个unknown测试Run仍各waiting_external、attempt1/provider_usage1，未重派或换ID；unknown-preservation-final.jsonl SHA256 51b4966bd2834740ad76d46fe181ba02c4a8fe934f286ec46fc3310471c41372。旧schema http_105c1dc0的dump SHA256 d02070a3c9beb9042e45e87185c8828fe00bbea144dedf1de1976b26d306a111保持。新fixture schema http_1eca363a已正常stop/PASS并仅清其测试数据，原unknown不在该schema。仅自有API8908、预览5308和PG55826已精确停止，PG容器/volume及外部dump保留；共享主站和原2041目录WIP未操作。

本批先在恢复树提交bf56417e，再正常合fresh GitHub master81ee1f20为d7e377ea，保原EPUB/来源恢复及时间线音频生命周期。异步focus及合同检查点为4e29c70b。最终任务提交、推送和主线正常集成回执由下次实际Git回读追加；本段不预报未发生的交付。

## G4 父来源物理删除补验（2026-10-25 Asia/Singapore）

沿总交接第8项追加免费故障注入，独立树 `codex/parent-source-deletion-20261025` 从 `88d0cf45` 建立。新增 `backend/internal/data/novel_episode_deletion_test.go`，复用原真实分集创建、文稿初始化、服务端关联及道具候选命令。仅写 `testStore` 当次新建的专用 schema，使用自有 PostgreSQL 55442；无 API/worker/供应商或 Runtime 派发，未碰共享数据库、用户原件或生产删除策略。未发现生产绕过，因此本批只补测试与本交接。

三类缺口覆盖6个真实删除场景：父 Take、父 prop，以及 source/canon/canon-review/handoff 四种来源便笺。直接删父 prop 先真实收到 `board_items_entity_id_fkey` 的23503；仅移除本测试道具的 board item 后，仍收到 `takes_entity_id_fkey` 的23503。保留两道外键，再顺序删除本夹具父 Take 与父 prop 才得到物理缺源；不是单独保留 Take 而删 prop，也未删外键或改为级联。便笺同样先移除本测试的 board item，再物理删除原便笺；跨工程来源记录保持原样。

每个场景先建立已人工采用的本地道具与已确认固定镜头引用、另一未采用候选，并在删除前冻结新复用/新采用请求。删除后真实 `VerifyPropAssetOrigin` 拒绝，普通 Snapshot 的两条来源标为 stale，来源发现不再返回已删 prop/Take，便笺缺失显示不新鲜；`ResolveBriefInputs` 将旧固定引用标为 missing/blocking，旧 source_snapshot 和服务端 source_digest 不能继续授予当前使用。新 reuse/take.select 拒绝且原ID回执可读；5类原成功命令的完整 accepted 回执规范摘要不变并可重放，原明确采用仍作为历史保留，未采用候选不被采用，固定引用与两条原授权记录未改写，未生成新候选、Run或attempt。

最终 `go test -work -p 1 -parallel 1 ./internal/data -run '^(TestNovelEpisode|TestPropCanonSources)' -count=1 -json`：10顶层、26子例，共36个PASS，0FAIL/0SKIP，包耗时52.562秒；覆盖本批1顶层/6子例及原分集来源、回执、权限、CAS、ZIP便携/分支和canon来源回归。原始报告保留在 `.local/parent-source-deletion/physical-and-regression-final.jsonl`，SHA256 `782b40e115870f95f4180d93a2207120d4056f942b11c7793064b101fe58945b`。首轮6子例已通过实质守卫与回执检查，但末尾零运行检查使用旧表名 runs/attempts 导致42P01；原失败报告 `physical-first.jsonl` 保留，修夹具为 runtime_runs/runtime_attempts 后才计算最终通过。测试 schema 最终0，自有55442精确容器a02019694a57已正常停止，未改共享PG。没有据此重标旧49份报告，也不把免费数据层补验当商业质量、共享部署或用户验收。

## 时间线与剪辑整合（2026-10-25 Asia/Singapore，已完成隔离验收）

用户本轮原话：“继续按方案推进时间线和剪辑整合，复用现有素材、Take和时间线，把制作结果真正接回剪辑与成片流程，接通真实流程并认真验证，完成后提交推送，不要只停在页面、接口和文档上。”沿R-1023-04同目标进度前进并关联R-1021-15，不另造需求编号。本批落原I09/G0名称收敛、R15已有clip编辑及制作结果交接，原G5记录互链仍按原工作卡保留，不因旧STATUS的简称错位改写原计划。任务树从873e90c0安全FF至fresh GitHub d0988ec2，原共享目录/WIP与运行组保持；本批125前向扩原完整回执，保知识124及商品123原样；后续正常接入cc599208知识与24319282持久草稿/位置及紧凑资源卡片，保双方实现和原稿。

| 系统关联检查 | 本轮落点 |
| --- | --- |
| 用处 | 作者制作得到的真实媒体能在同工程原时间线选材、编辑并生成可播放下载的成片；避免只看候选卡而无法继续制作。 |
| 位置与复用 | 原ProjectProduction/Asset/Take、FilmTimeline与timeline.edit/clip命令、固定RenderPlan/原导出回执；不重造剪辑器、素材副本或成片执行引擎。 |
| 上游 | 当前工程/分支的原Take、实际原件SHA/MIME/时长、当前审阅/采用状态与原Run来源；计划时长和实际源片段区间分开。 |
| 下游 | 原clips/tracks/captions及明确本使用位置的编辑结果，供原固定导出编译、MP4/字幕下载与源工程回开消费；不把进入剪辑当全局自动采用。 |
| 接入 | 先核现有制作入口和素材选择/局部换Take的断点，整合到原只读时间线入口、明确编辑/CAS与原身份恢复。打开/导航不写剪辑或自动装配，旧异步回执不得切回旧scope。 |
| 验收 | 独立PG/真实HTTP/原媒体字节与FFmpeg导出，普通页面从制作结果到明确选材/编辑/保存/刷新/实际MP4，再核原素材/Take与另一使用位置保持；陈旧/权限/原ID未知恢复及完整ZIP按实际覆盖留证。收费模型质量、共享部署、高级跨轨联动/帧准确另列边界。 |

根负责需求/交接、公共store/page接线、合同/生成、独立环境/验收与Git；后端代理核原数据/渲染/门禁，前端代理核原编辑器/入口，验证代理核真实fixture与媒体链。当前只读核查确认原编辑器已有trim/split/slip/volume/fade/insert/overwrite/局部换Take，原导出也存在；不得把这些已有功能重新宣称本轮从零实现。具体认领与验证在本节接续。

### 时间线接线的权威对象与普通入口

剪辑入口：普通工程顶栏“剪辑时间线”、制作模块“镜头计划→打开实际剪辑”、节点“编辑时间线”和原智能剪辑都打开同一FilmTimeline，只读取原clips/tracks/captions；重复打开保持面板，不反向关闭或自动装配。镜头计划仅改shot.duration，不伪装实际裁边；明确组接才执行原命令，作者已删除的使用位置不因查看而复活。

剪辑原件选材：素材列表沿当前原工程/分支Snapshot中的真实Take/Asset，包含未拒绝候选，保原ID、SHA、MIME、时长与原Run来源。作者明确选源区间、轨道和本次使用位置，预览插入/覆盖后确认，使用原timeline.edit；不复制原件、不隐式take.select。已用片段固定原Take，新节点采用不会替换旧片段；局部换Take沿原clip.replaceTake和sourceMap/CAS，仅改点中的usage，其他位置与节点采用保持。

剪辑原命令恢复：timeline.edit、clip.upsert、clip.replaceTake、clip.audio.fades.set、caption.upsert、caption.delete、track.update及这些操作的command.undo沿原命令系统。完整semantic请求含commandID/correlationID/actor/scope/CAS，先逐操作持久保存并读回再派发，租约证明不入semantic/hash。明确ACK核原identity/result；丢响应、404或legacy只能GET原完整canonical/hash/event/result回执，pending阻后续写入。仅live发送器可证最终command POST未调用时记本机not_sent，不靠flag或重开猜。组装仍是顺序批次，已提交前缀不假称整批原子，未知不自动续发余项。125仅前向扩严格完整回执，保123商品资料与124知识独立规则。

剪辑明确撤销：本机已核历史按账号/工作室/工程/分支隔离并分页，待核对身份保留。作者对已保存的原剪辑明确“撤销这次剪辑”，先GET原完整证明与undoneBy，再依原changes资源、scope和原结果修订构造原command.undo新ID，仍走租约/原CAS及持久journal；成功后只读回当前时间线和原证明。陈旧或已撤拒绝重复撤销，不从浏览器快照反演，也不承诺Redo或全部画布手势。

剪辑成片交付：原时间线经原版本选择、服务端固定RenderPlan及当前修订编译，再明确保存唯一原导出身份并读回，才POST原render。await保存/快照/计划及派发前复核scope、原导出指针与剪辑pending；晚返回准备不得覆盖另一窗口原ID。仅live未调用最终POST的证明才把独立not_sent记录保存后释放匹配指针，允许下一次明确新准备；已调用POST后丢ACK或404保unknown原指针且只GET。成片沿真实Temporal/FFmpeg和原Asset发布，下载核bytes/SHA，固定SRT属于同一原导出；完整ZIP导入保原Take/片段/图层来源，不恢复Run/批准或自动开跑。

### 时间线最终真实验收与边界

| 验证 | 实际结果 |
| --- | --- |
| 合后前端全量 | 216文件，3357 PASS/0 FAIL/3既有条件pending；web-drafts-merged.json SHA256 f6cd6e77698a563f443cf842a4bd1b6106ef203050e38ba67b63f7c09f5e5cd4。不改原视频/未派发/小说授权条件跳过。另Studio脚本通过 |
| 类型/构建/程序 | 最终完整tsc及Vite1.67秒通过；API/worker实际编译。合入24319282后backend子树与已验3101133b严格相同，不冒称重复跑Go |
| 合后真实PG/HTTP/Temporal | go-merged-r1.jsonl：22 PASS（7顶层/15子例）/0 FAIL/SKIP；data20.413秒、HTTP11.430秒，其中实际成片/回开顶层4.89秒已经计入22。源码冻结digest 914a7e8814e1cbcdbf06297e506b4eb3c8ae2c33ebcc2f07c42f4282e1e47b86，Linux逐文件SHA一致 |
| 回执与相邻兼容 | 先前真实PG/HTTP21 PASS/0skip及邻接去重126最终PASS保留，2个opt-in由后续独立真实链补验，不累加成全仓通过。原失败夹具日志保留；完整Go全仓未执行 |
| 合同/CLI | 实际Go合同、两份TS与CLI生成734操作/673路径/1994schema、0未注册；目录/离线外部安装检查通过，CLI169 PASS/4既有条件SKIP |
| 最终普通页面Round6 | 2 PASS/0 FAIL/SKIP/RETRY/FLAKY；108.145秒。报告SHA256 62827510ed1dd4d0eaa4cc6c1ba4a21c1e8219c764e423e661a7f70eb2e9e49d。真实1920×1080/4秒H.264/AAC MP4，完整解码和三时点原件像素对照、下载SHA/bytes、固定本版SRT及普通ZIP导入回开均通过 |

页面沿原image-01两候选与原首帧制作/人工采用，再由原MiniMax-H3真实制作视频候选，候选未自动采用。原image/video Take明确选入同一时间线；裁剪、拆分和局部换Take只改U1，另一使用位置、源Asset/Take和节点采用保持。刷新不重建片段；下载沿原RenderPlan→真实Temporal工人→固定Linux FFmpeg发布原Asset。浏览器本例无字幕，因此固定SRT为0条；非空原字幕SRT由上表真实HTTP另验，不用自动转录造字幕。

丢ACK用例由真实原timeline.edit成功后故意中断响应，刷新仅GET同一command完整回执，command POST恰1次，Run/费用/采用不增。明确撤销先遇原client60秒租约保护，证实未发command.undo、原稿不变与not_sent身份；只读等原expiresAt变available后作者再次明确撤销，新undo ID沿原CAS保存、原undoneBy可查，实际时长2000→3000，不自动重试或夺租约。

前五轮原报告保留：Round1旧生成按钮选择器；Round2等候选服务端先落、客户端尚未terminal，原防重派正确拦截，以及pending错误标成整个区域aria-busy；Round3真实浮窗遮住导出、刷新后原租约拒绝立即撤销；Round4累计测试账号积分不足令视频not_dispatched。Round5保留裁剪空档被原render_picture_gap拒绝的真实结果；最终普通页面用原imageA明确预览覆盖2–3秒空档，原U2及其他片段保持。修真实ARIA与共享高度占位，测试等原Run/候选终态和原租约到期；Round6经普通注册给两例各建独立试用工作室，不改旧账本、价格、TTL或重派失败请求。末轮本地供应商4image+1video，商业调用0；合成媒体和技术人工声明不当专业作品质量。累计计数、实际原件SHA及账本另见本机验收摘要。

最终1440/390页面截图已由根目视，导出控件实际elementFromPoint命中，页面无横向溢出；移动条内横向滚动与面板内滚动保持。新持久草稿和视图位置与原命令journal分开，恢复输入不自动执行，旧scope异步不发旧操作。当前迁移125及本批前端未部署共享主台，物理跨机、商业供应商质量、智能模型剪辑提案、帧准确/重采样、跨轨字幕/JL和新渲染协议另列边界。

证据本机保留于.local/integration-verification/timeline-editing、.local/integration-verification/timeline及evidence/renderer-tests-20261018/20261025084621-658bdb40，不随Git。浏览器夹具1643.18秒正常PASS后自行清理schema；自有Vite5280、8880透明代理及manifest所拥PG/runner/Temporal/S3精确停止/移除，共5容器，49256/5280/8880监听均消失，证据/源快照保全，共享服务与目录未动。Git推送回执在本节接续，不能把源码交付当已部署。

最终MP4为39523字节，SHA256 3f06adc7b5b05f84b05456295402cf36fc97b04dc01e233e263017b9c784d3c1。普通工程ZIP为531801字节/12条目，SHA256 fe92ad4a9447840092e6a296ffa2d1619a46aabb4070435dc2d9f4262e34d3e9，含5 Asset/5 Take/4 clip及同SHA成片；回开工程4b0aa6d2-d598-5094-af47-494279b945ac，0复制Run，原件SHA/区间一致，原工程不变。原丢响应command efd83795-86a0-4fda-9b0b-f44f035a2d6a只POST一次；新明确undo63293855-c4f0-4c4f-a78c-c4b93234d8b8。最终轮本地4图/1视频，多轮累计18图/3视频；商业0，恢复期间无新增供应商/费用/采用。

合后HTTP原件为320×180/1秒/4167字节MP4，SHA7b1b1c3bf650fbcedfcfb248af094c92c566cabab0913f14369172b21ff91f35；非空SRT49字节，SHAf46aede0f389aee9a55e54fae8af4242c388c1631d16b4767d57ebbb4aa56532；合后源ZIP139454字节/8条目，SHA8b8b5c0c04e8e7c9acd02b18b2311aed120b06fa0c36181e7a374f8681d86eb5。原5.39秒HTTP与合后4.89秒为两次报告，22节点已含合后顶层，不双算。

最终本机summary timeline-final-evidence-summary.json SHA256 a7891f90acced1042c0622563080b8aaec1957d8bdec3a9c80916f87b50b0187，含最终报告、原失败、源码冻结、媒体摘要、合后HTTP与精确关闭；最终图稿只技术目视，视觉和商业内容质量仍待真实用户评阅。



Git交付：本批实现a2753134、导出派发保护c8c5145f、知识正常合并3101133b，最终持久草稿兼容及真实验收f700e0485d27406ab674a8548ecf9b15adf824e3已普通推GitHub任务分支，并ls-remote逐SHA回读一致。复用已附干净交付树，在fresh24319282上新建codex/integrate-timeline-editing-20261025，正常no-ff合任务，合后完整tree与已验任务严格相同；随后仅补本段回执、STATUS与来源行号/进度投影，业务源码不变，不冒称重复跑PG/页面。最终主线提交及GitHub回读沿本段所在正常合并历史核对。原共享目录/WIP、主台数据库和运行组保持，源码交付不当共享部署。

## 原方案G4商品视觉领域方法（2026-10-25 Asia/Singapore，已完成隔离验收）

用户本轮“继续”，沿系统整合原目标推进，不另造需求编号。本节G4是原核查方案的领域方法切片；下节同名G4为已经交付的跨分集道具续接，不能混算验收。干净任务树从86ca7248安全快进GitHub主线086e2413；复用codex/conversation-assets-integration，原共享目录、现行运行组及其他任务成果保持。

| 系统关联检查 | 本轮落点 |
| --- | --- |
| 用处 | 创作者已有商品原图与资料，却无法从普通技能入口使用已存在的商品视觉方法；本轮补从同一商品制作背景比较、三尺寸和交付的完整路径，减少手抄事实、重复上传和找不到原任务。 |
| 位置与能力 | 原技能目录及图像创作工作区的专用商品流程；沿orafo.product-visual@1.0.0及现有方法安装/冻结、商品资料、Asset/Take、Design、Production、Run/Meter和固定Canvas，不新建执行引擎或商品事实库。模板product-ad与可执行方法明确映射，打开不安装或开跑。 |
| 上游 | 原工程/分支下native product、原上传Take/Asset与实际SHA、原entity-details明确确认的identity版本；安装/依赖锁与能力预览来自原接口。renderer缺失只说明当前不可制作，历史仍可回读。 |
| 下游 | 背景候选供作者比较/明确选择；按尺寸保存原design并实际渲染，逐张人工审阅后下载真实PNG和原工程ZIP，回开验证原素材/可编辑图层。只返工目标，其他已确认输出不被替换。 |
| 接入 | 新薄client/独立工作区挂原技能及已有工程入口；补readiness和必要只读派生投影，写入仍原专用接口/CAS/当前权限。每个原请求先持久化并核对身份，unknown只GET原ID；不借普通image Runtime绕过领域准入、费用或人工采用。 |
| 验收 | 使用独立PG、受信固定Linux renderer和回环图片供应商，从普通页面走商品资料/安装预览、两背景/三尺寸、目标返工、人工审阅、实际PNG/ZIP下载和回开；同时验证刷新原ID、过时源、权限与未配置renderer。收费供应商质量及共享部署单列未验。 |

分工：根负责原需求/交接、隔离环境、真实e2e、公共合同生成与Git；A负责新HTTP/PG页面fixture和后端整链；B负责readiness/来源只读语义、authoring派生及相邻真实阻断；C负责Web client/journal、工作区、原入口与纯测试。共同基线086e2413；生成类型、集中台账和Git由根串行。进度有边界，本批独立真实验收已完成，具体证据见本节收口；不借旧后端路由或跨分集G4代验。

商品视觉来源：创作资源里的“商品展示”先选已有工程，或从图像工程顶栏打开“商品视觉包”。在原生商品上传原图，或明确从本项目原件关联同一Asset为未采用候选，再单独人工采用；保存原entity-details与明确确认分开，未知/明确无不被补写成事实。原件与资料save/confirm的完整回执按原ID恢复，不借当前对象相等猜成功。

商品视觉方法：前端模板product-ad与orafo.product-visual@1.0.0明确分开，目录、版本与依赖预览为读取，安装/启用必须分别明确确认。readiness只报告原固定画板可用性，不授模型、费用或采用。当前两背景、三尺寸和最多0至4张额外背景返工，逐张背景先按原固定模型真实报价再明确确认，保存计划不生成。

商品视觉构图与背景：同一商品事实和原图进入原专用Production；两背景可比较，否决后只返工指定方向，选择背景后分别保存原design的三尺寸图层。初始层ID、几何与字体来自服务端派生，不在前端另编译；每次本尺寸PNG沿原render受理，其他输出与原商品不被替换。

商品视觉人工审阅：检查项由原服务端按固定事实、文案和保护项给出；用户逐张对照原图与实际PNG，明确每项结论、可见性和依据，再保存原review。作者事实不能靠图像证明，未知保持未知；审阅通过不等于跨流程Take自动采用。

商品视觉工程交付：逐尺寸人审后，沿原package登记实际PNG与固定源工程ZIP；外层视觉包包含source.orafo.zip，回开使用普通完整工程导入入口导入内层源工程。回开保原素材字节与可编辑图层，不恢复原Run、方法批准或自动开跑；原生JSON导出不当新增JSON导入。


### 商品视觉最终验收与交付边界

真实入口使用原生product和原entity-details，未复制第二事实库；新增123迁移只扩原save/confirm完整回执白名单，事务中核真实商品、当前归属和同作者。create与detail回执互斥，后续修改或投影删除仍查原证明。first-save仅允许受核对的document插入→版本→document更新链；其他重复变化仍拒绝。原take.reuse仅放宽既有目标为prop或product，原权限/分支/CAS/来源/SHA和人工采用保持。readiness不授费用，未配renderer仍可查历史。authoring层ID、几何、字体和人审项由原服务端派生。

| 实际验证 | 结果与适用范围 |
| --- | --- |
| 合并后前端全量 | web-all-merged.json：204文件，3110 PASS、0 FAIL、3既有条件pending；SHA256 f8d245e5b0e29caec86ea47f13e276e4ebfafab539e92c7da80bd48a574bd253。三项为保留视频/首帧、精确未派发失败、原小说metadata/canonical分集授权夹具，不改成零跳过 |
| 类型与生产构建 | 合并后全类型通过，Vite实际完成1分37秒，build-merged.log；后续仅测试选择器与交接/投影，无产品源变化。API和worker实际编译 |
| 真实Linux PG/HTTP/Canvas | product-visual-core-r2.go-test.jsonl原86 PASS/1旧断言FAIL/1opt-in SKIP；data-final原53 PASS/0 FAIL/0 SKIP。按package+Test取最终结果去重118 PASS/0最终FAIL，保留opt-in跳过；是所选正则范围，非Go全仓通过。HTTP29含原Temporal完整链/丢sink后worker恢复，harness36和最终data53；原始失败报告留存 |
| 旧断言与兼容 | 原reference.update已包装command_rejected；仅修旧测试严格核内部constraint_violation、完整同ID/request/hash及Snapshot不变，生产reference行为未改。商品复用、来源回执、后改/物理删除、当前权限和伪造证明均已验证 |
| 合同/CLI | 实际Go OpenAPI、两份TS和CLI生成核728操作/667路径/1973schema、0未注册；目录/离线包check通过。CLI169 PASS、4既有条件SKIP，不称零跳过 |
| 最终真实页面round4 | 2 PASS、0 FAIL/SKIP/RETRY/FLAKY，errors为空，117.784798秒；完整链100.537秒、丢响应恢复15.998秒。报告SHA256 ad919f61a27b0ef61b5675f68a28a316f08bf6c8d57077f42d57601449e80bdb |

页面完整链实际从A原图/确认资料，到B关联同Asset候选（Asset数1→1、先未采用），再单独采用/确认；A资料与原采用保持。原方法明确安装/启用、原计划两背景、否决浅色后仅浅色generation2，深色不变；三个原Design分别保存并由受信固定Canvas渲染。每张10项人工声明全部accepted，零未知/失败。实际下载1080×1080、1080×1350、1920×1080 PNG；单下载、外包、内层ZIP中字节一致，所有CRC、manifest尺寸/size/SHA核对通过。普通完整工程导入内层source.orafo.zip并真实打开新工程，原件和文字图层可编辑，无Run/方法记录；原工程保留。

原ID恢复用例先把真实admission成功响应故意丢弃，刷新后仅GET同一operation；POST恰1次，供应商0次，canonical摘要重算一致，积分2875→2875、原Run/采用未变。完整链第四轮3次loopback背景（wire-4/5/6），夹具累计6次另含第三轮3次；商业调用0，不能把合成背景或测试人工声明当商业质量。浏览器夹具使用原Activities而非Temporal，Temporal覆盖来自上表另一个真实HTTP测试。

实际PNG SHA256：square149ea0158669167f0904e493a9dba736818df394588a31fcdc1d71676bb1ffb7；portrait0fcdcc98abfa0dff6db04e6f374c5bbab1d496ca805a10565e1cb26fcbdb7e37；landscape73f56086c644680a5d9e01b5cb9a53b16abadfac982582837188019832af77a6。外包49e356499a3caa0b5fe6854e0f0fd5f8f20ecaee90ae3402b30c6e919f20ab3d；内层2575d8f0707b05b0c00e5339b53e7e98df71c30980a74823c1015611a34fa83a。原工程933feacc-3700-5959-9a6e-7b58d33067b4，回开94eddb9d-7481-5490-98b7-acc563fbf151，原恢复操作869cb8ea-3b60-4444-8b76-c5a333c5502c。

固定renderer digest为1dff2502592694e44cb55b00792515686942403363f2684a54a2fa685f14fd02。旧工作树受.gitattributes升级遗留CRLF影响，严格按CONTRIBUTING显式路径备份/restore/renormalize，前后write-tree相同且固定包字节测试通过；未重算发布hash或降校验。最初方法包失败、旧数据白名单失败和物理删除夹具FK失败均保原报告，新增123及夹具顺序修复后实际复验。

浏览器前三轮失败全部保留：round1误把前端image模式当原Project.kind（实际visual）；round2/3对含textarea默认值/select选项的包裹label使用exact定位而超时，只改测试为textbox/combobox语义查询。曾怀疑dialog标题但只读实测四阶段均有唯一H2及可访问名称，未改产品ARIA或CSS。最终第四轮无重试通过。桌面1440与390截图已目视核对，无横向溢出，产品视觉仍待用户评阅。

证据本机保留于.local/integration-verification/product-visual及evidence/renderer-tests-20261018/20261025071356-82e2167e，不随Git。夹具收到stop后1330.71秒正常PASS并自行清理schema；精确停本轮Vite5278、透明TCP代理8878及manifest拥有的PG/runner/Temporal/S3四容器，数据/源码/证据保全，共享服务与原工作区未动。

边界：普通切片仅完整矩形原图contain、固定两背景/三尺寸和0至4次额外背景返工；自动抠图/verified-alpha、品牌母版、任意字体及其他领域方法未开放。整体有边界，未共享部署、未商业供应商质量验收。仅将MIME核验改为复用原Tx，原Asset verifier/部分读取仍可能借Pool，未证明MaxConns=1整链。后续按原方案G5既有时间线/剪辑接线，不把本批通过等同全系统整合完毕。

Git：实现检查点80d953d3，第一次正常合并资源中心和套餐更新71c9e95b，真实验收记录59fef3c8；最终接入100f603d紧凑资源导航与套餐彩边为9340897dab28414eb7d5a8192389b5834bdd848f。任务分支codex/conversation-assets-integration已普通推GitHub并ls-remote逐SHA回读一致。根在独立codex/integrate-product-visual-20261025集成树从fresh100f603d正常no-ff合入该任务，未发生冲突，合后与已验任务完整tree的git diff严格为空；随后仅补本交付回执和进度投影，不重跑或冒称重跑PG/页面。最终主线SHA及推送回读以本段所在正常合并历史核对；原共享目录/运行组未动，源码交付不当已部署。

最终主线再合并：正常接入origin/master100f603d的紧凑资源顶栏与套餐彩边，page三方逐行证明双方修改完整保留（远端7增6删、本地商品完整链无损）。合后实际tsc+Vite2633模块/5.41秒通过，web-delivery.json九文件157 PASS/0 FAIL/0 pending；这是后续布局整合回归，不倒称round4在晚一版顶栏重跑。后端与已验商品源保持不变。集中投影775细项/318关系核过。原972条buglog按ID与base语义三方合并，双方日志保留。

## G4跨制作子工程道具与素材引用（2026-10-24 Asia/Singapore，已完成隔离验收）

用户原话：“继续推进跨制作子工程的道具和素材引用整合，沿用原著来源、原素材和现有引用关系，把道具真正接到分集镜头与创作流程里，接通真实流程并认真验证，完成后提交推送，不要只停在页面、接口和文档上。”沿R-1023-04/R-1020-09/R-1020-10同目标进度前进，接续G3b明确未完成的父子工程链，不造新需求编号。

起点8c1b8a15，原任务独立树codex/conversation-assets-integration清洁，fetch/ff核GitHub主线一致。原目录、共享服务/数据库和其他任务不接管。数据代理负责data/domain/必要迁移及事务测试，Runtime代理负责harness跨来源准入/冻结/派发和测试，前端代理负责原小说交接/参考入口与客户端测试；根负责合同、Snapshot集成/创作失效、集中记录/投影、隔离真实流程与Git。DDL/公共合同/生成与Git串行协调。

系统关联六项：用处是原著已确认道具在各集独立制作工程无需重新上传或按名字重建，且原件和来源可追溯；位置归既有小说分集交接、原生prop/Asset/Take、reference_bindings和Production/Runtime，不新造全局素材库；上游是原著真实source/canon/review记录、原道具/原Take/Asset及已完成分集交接与原创建回执；下游是分集本地道具候选、独立人工采用与本镜固定引用、原报价/明确执行/原Run/未采用结果；接入以服务器真实核对父子身份和当前双工程权限/来源鲜度为界，原Asset不下载再上传，原著资料不复制第二canon，原采用/批准不复制；验收沿原著→真实建立分集子工程→本地道具候选/采用/镜头引用→供应商收到原件字节→原候选回读，并验证改版/撤权/归档/缺源/丢响应/另一集隔离。

已核断点：父子身份目前只在原著handoff/episode note和原project创建回执中，子工程description仅文本，不能据其授权；现G3b来源与素材读取严格同project；子稿合法结构化或继续人工编辑后，不能为关联道具强求仍等于初始raw正文或覆盖回旧稿。以上为起点核查断点，实际桥与最终验证见下文，不将历史核查状态当当前边界。

本轮不调用收费模型、不部署共享服务、不复制Run/费用/批准，不将未知结果改为新ID重派。原费用/采用/首帧/交付门禁保持。最终实际实现、失败和验收/Git回执在本节接续。

### G4权威合同与实际使用

本交接下节G4指G3b跨子工程续接；原核查方案G4商品视觉已在顶部2026-10-25节单独验收，两者证据独立，不据相同简称混算。

- 119仅新增服务端父子来源桥和原件引用证明，复用已有prop、Asset、Take和reference_bindings。原著完整handoff、原project.create与script.initialize成功回执/事件共同证明原子工程身份；description、同名、复制的JSON和客户端provenance均不授予权限。只接原著直接建立的原分集分支，导入/分叉不继承此证明。
- 原著点“建立本集制作并关联原著”，沿原创建/初始化及同一文稿建立来源链接；旧子工程点明确关联才写链接，普通打开只读取。已编辑或结构化的子稿继续是原ScriptDocument，父入口以制作稿只读查看，既有生产元数据不扁平覆盖。交接成功但父索引未保存时，先核原初始化证明，再补原documentRef，不重建子工程。
- 分集“创作参考→本集原著道具来源”读取真实父链接，只列该来源可用的原道具/Take/Asset及当前版本；“关联为本集道具候选”建立本地prop及未采用Take，保留同一原Asset ID、storage_key、SHA和字节。已有本地道具的人工作者说明/属性/已采用Take不被覆盖；新候选仍需单独人工采用，再明确本镜object/fixed/whole/include/confirmed绑定。
- 原道具可来自人工原上传，也可沿原canon三note来源。候选原Take无需先在父工程采用，不能复制父采用/Run/filmReview/批准；原canon不复制为第二正文。原件仍归父工程，快照保实际projectId；使用影响追踪到实际子镜头，普通删除仍受保护。
- novel.episode.link和novel.episode.prop.reuse沿原命令回执协议，完整scope/actor/intent/CAS及原ID恢复。双工程按ID顺序锁定，派发读取父来源采用NOWAIT避免反向锁；当前权限、父链接/原稿/原道具/Take/Asset及当前来源note在准入、Prepare及Meter后的首次发送前复核，失效显式拒绝。已发送unknown仍只查原Run/attempt/provider，不以撤源重派。
- API/worker实际原件读取复用同一窄授权器：只有当前明确shot的完整已确认固定道具绑定通过服务端证明才能读取父原件。不能凭裸asset、未采用候选、另一镜头、global或current绑定获得跨工程派发。人物/场景/道具仍合计最多3图，原收费、首帧、人工采用和交付门禁保持。
- 当前父来源摘要进入使用镜头、创作技能/小拍/画布助手的只读基准，来源变化使旧准备失效且不改另一镜头实体/引用。来源列表累计最多5000行/8MiB，超限显式source_unavailable，不默默截断或扫描全工作室。

### G4验证与交付

以下是实际分批回执，邻接修复、合后浏览器、清理与最终整合另在收口节登记。所有文件保留在本树忽略目录`.local/integration-verification`，不提交运行数据。

| 验证 | 实际结果与范围 |
| --- | --- |
| 新Runtime矩阵 | `cross-project-props/runtime-pg-final.jsonl`6顶层/43子例共49 PASS、0fail/0skip，116.515秒，SHA256 `8145ad9b197cdaff4c890a7e5d8c2b324b712a53ad934dd5e3c3ddf784ebd63a`。真实两图原著候选/已采用两种、三图typed、当前来源三时点变化、撤权/归档/解绑、NOWAIT、原unknown恢复；typed首帧review/video GET只核门禁，未发送视频供应商 |
| 原Runtime兼容 | `cross-project-props/runtime-compatibility-final.jsonl`去重34顶层/81子例共115 PASS、0skip，226.702秒，SHA256 `65e6a022e2d57abf426064eda3d3b2e13eae9ae0b1268d796904aa318119f827`。仅供应商为本地确定性HTTP，不把115都称纯PG |
| 使用局部性 | `g4/runtime-locality-final.jsonl`1顶层PASS/0skip，父来源陈旧阻使用A而普通B仍可制作；该新增例不在旧49报告中，不重复累计 |
| 数据专项/兼容 | `g4/episode-data-pg-final.jsonl`19顶层/31子例共50 PASS/0skip，66.228秒，SHA256 `c928cb2626fec899654f32f2b6f930991742d6e94cb8d62822870774d3b73dbc`。G4新4顶层/11子例，其余35为旧数据/纯例；原证明、已有目标说明/属性/采用保全、新候选、原ID冲突、六种不支持用途、当前成员/许可/使用影响及公开JSON无storageKey已核 |
| HTTP | `g4/http-pg-complete-final.jsonl`4顶层/3子例共7 PASS/0skip，6.647秒；真实权限/严格scope/未关联GET不写/无隐式来源、两旧fence/Snapshot和新OpenAPI合同。新来源GET与普通读不建命令、Take或Asset |
| Domain与前端基线 | `g4/domain-complete-final.jsonl`243顶层/493子例共736 PASS/0skip；`g4/frontend-integrated-final.json`22文件595 PASS/0pending，全类型及Vite页面构建通过。这些是邻接导航/素材控件/归档修复前的基线，后续实际增补和最终构建另列 |
| 合同/CLI | Go OpenAPI、两份同SHA TS及CLI目录实际再生并check：700操作/641路径/1869schema、0未注册。CLI169 PASS、4既有条件skip（Windows权限/符号链接及未选普通CLI/MCP live profile），不声称零skip。API/worker实际编译；后续若改Go仍复编最终树 |

data原ID前置锁窄修在新Runtime49/原115之后：已记录ID交既有child/member/command互斥核canonical，避免换不存在的parent/link先报scope错误；首次新ID仍按双project顺序锁。该变化由上述最终data50、HTTP和后续合后页面覆盖，不倒称旧报告是在晚一版源码上重跑。

尚未准入的校验、权限或找不到parent/link可能没有完整拒绝票据，GET not_found仍是未知，不能据此新ID重发。跨来源直接物理删除父prop/Take/source note的三个故障注入未由49报告验证，不与已跑的改版/撤权/归档/解绑混称。

### G4邻接流程复核

独立只读审阅发现两项实际邻接回归，不能用“跨scope未开放”盖过：第一，handoff/associate等待link或refresh时用户返回画布/切项目，旧Promise仍可能导航旧child；前端现已在真实两处调用的等待前后核mounted、原scope/route和epoch，关闭/停止等待立即使旧导航失效。第二，child Snapshot含真实parent Asset及父许可，而完整导出原样携带parent projectId，现有严格ValidateArchiveGraph使完整ZIP回开和普通复制失败。归档现采用深拷贝的便携投影，保真实出处/许可，将强父canon移为历史、只对这些外来源副本降候选/待核，119服务端证明不继承；原活工程、父Asset和其他local导入行为保持。实际专用PG、原HTTP兼容与浏览器ZIP回开均通过，见下节；缺原件/原SHA改版显式拒绝导出残缺包。原生Snapshot的JSON导出与ZIP共用图，但没有对应普通JSON导入路由；旧Workbench studio JSON为另一合同，本批不新增入口，也不把JSON GET断言称实际回开。

同时核实普通素材库不能对foreign原件新增child全局参考，子工程不能误用父许可编辑入口；保预览、真实原著导航及原解除。原第一次空闲fixture已在业务浏览器执行前正常停止以给归档专项让出PG，32.338秒PASS、schema清理；它不算真实页面整链通过。

### G4实际验收收口与最终整合

| 最终新增验证 | 实际结果 |
| --- | --- |
| 邻接前端 | 8文件76 PASS/0skip，含原著交接两等待窗口、foreign预览/原著导航、禁新增child global与父许可编辑；合后集中33文件698 PASS/0pending，全Web类型和Vite生产页面构建1分3秒通过。页面代码及Go源码在最终浏览器后保持冻结 |
| 归档/分支触点 | `g4/episode-archive-pg-final.jsonl`6顶层PASS/0skip，19.147秒，SHA256 `a4d02115b4ed52a41b5cbc60a5c875b43cfc3a8f35ba46657e272ffdabf6b0bb`。原许可/强来源scope分区、本地已选保全、重复回开、原ID重放、复制容量/publisher、本地fork兼容、foreign分支原子拒绝及SHA改后不导残包已核 |
| 原HTTP ZIP兼容 | `g4/episode-archive-http-final.jsonl`2顶层/3子例共5 PASS/0skip，12.116秒，SHA256 `6fcbbee51ad7e4bca382a4b4aff0093b717fadd955455338d2e51c37fd11b718`。此组原普通HTTP兼容与下一组实际跨源浏览器分开，不凑独立用例 |
| 合后真实页面 | `g4/browser/results-final.json`两条PASS、0skip/0retry/0flaky，18.455447秒，SHA256 `2452b016625c20b90330ce4b6e44c6a4c3629f3597991932dbc68bfd60cfa484`。1440×900真实PG/HTTP/Runtime/Store Meter/候选持久化，仅供应商为本地确定性HTTP；根已目视原著来源/本镜引用、foreign素材库、父端结构稿只读与陈旧来源保稿四场，不当手机或收费视觉质量验收 |
| 原件与原身份 | 原Asset `5dca65e1-1905-5760-a6e9-10357b8c5d66`原字节SHA `3d8466d2e1ef1cac3f9c74462c5e9b575ec62e5d02fb36b711b4f6e0aa080819`与最终`wire-3`解码一致。reuse命令`0d21dc01-8117-41f3-9791-524137e26ee8`、image Run`a934eec0-b2f7-42ed-b45c-c3318a946de3`均只POST一次，丢成功响应后GET原完整身份；结果仍未采用，另一集和B不改。旧wire1/2保留、最终轮只新增wire3；第二条Runtime0且供应商计数不增，不能把累计3误写成全任务仅1次 |
| ZIP普通复制/回开 | 真实GET完整ZIP→原multipart import及同operation重放；包SHA `cf7addf229998c2028ae5cd835700570cc210f4991cb548ea0d4b496149fb1a3`，新本地Asset`aeaf77f2-8764-50ee-ac52-a2338e9868b8`同原SHA。原许可values/digest/history保留、登记来源导入pending、外来源Take未采用/binding proposed，本地已选哨兵及原未采用结果保持，119来源GET为空，零新Run/供应商。该HTTP合同即duplicateProjectRemote实际链；JSON仅真实GET便携图，不冒称新JSON导入 |
| 构建与清理 | 当前最终API/worker均实际复编；合后CLI700/641/1869目录check、4项帮助导出兼容通过。native fixture正常PASS/367.716秒，http_f69b5028与早先http_106d5d20均已清理；核准确data_directory后只停自有PG，preview精确CIM命令核对后停止，8876/5276/55631无监听，数据/证据/产物保留本机 |

便携只是副本：仅登记foreign原件在深拷贝包中归包scope，真实父workspace/project/Asset/SHA/Take及原许可/父canon保历史，不递归改写历史ID。父/外scope强来源转历史、本地scope保留；只降foreign Take/对应binding，原活工程和无关local采用不改。再次导入沿原新Asset/容量/许可pending规则；未知原许可仍未知，不能硬当已批准。含跨源原件直接branch.create明确失败且无副作用，先导出/导入便携副本后再分支；本批未做通用跨项目媒体授权或自动继承。

失败证据完整保留：数据初轮UUID未包JSON、作用域变量和夹具revision读取错误；Runtime初轮handoff描述不符真实格式、typed sink/loader不同storage根；前端初轮重复ID。归档初轮旧metadata为null导致nil-map panic，未进入PG就终止，修空map后才计最终通过。真实页面round1 accessible name空格、round2外部API种镜头后同hash未刷新、round3用完全相同note内容/标题造修订被原no_change400正确拒绝，均只修夹具/显式读取并保原守卫；round4两条已过，最终轮仅补结构稿/陈旧草稿截图并全过。每轮JSON、完整输出目录、原wire1–3和最终manifest全部保留，不让报告指向已清掉的截图。

本地业务检查点`fdeb2a80`，正常合已包含`f0dcf732`帮助/插件与R-1021-17套餐改进的最新主线`5cc28173`为`df1bffb0`，再正常合独立审阅`49bb6f06`为`3f904882`；没有Go/TS业务冲突。两次仅追加上下文/4生成投影冲突，逐ID三方并集最终747原bug记录全保，无同ID不兼容；Markdown独立追加并列保留，共用base不重复，4投影从合后权威源重建。最后归档窄修、原始失败和收口记录随最终正常提交，不推数据或产物；最终投送SHA以本任务Git与远端回读为准，不在本文制造自指提交号。共享主站未部署、无收费模型调用，真实视频供应商/整季/商业质量与通用跨工程授权未验或未开。

2026-10-24 Git实际交付回读：最终业务/验收提交`d76415c9a8896bf2ef68fa0490eb5be889bb53c5`已正常atomic推至GitHub `master`与`codex/conversation-assets-integration`，两远端逐一回读同SHA、工作树清洁。随后只补本段收据及更正合并父节点：`df1bffb0`实际第二父节点为`5cc28173`，不是先前观察的`f0dcf732`。R17的billing-center.tsx/billing-membership.css也在最终合后构建与source-manifest中，源码未改变；不将其远端既有套餐专项验收冒称本轮重跑。本收据不改业务或测试结果，最后收据提交号沿Git历史读取。

## G3b道具引用继续实施（2026-10-24 Asia/Singapore）

用户原话：“继续按方案推进道具引用整合，复用现有素材和引用关系，把道具真正接入镜头和创作流程，接通后认真验证，完成后提交推送，不要只停在页面、接口和文档上。”同一R-1023-04目标进度前进，不新造需求编号，原R-1020-09小说道具目标一并接续。

起始独立树`codex/conversation-assets-integration`在`c5aab04c`清洁，已fetch并快进GitHub `origin/master`的`4e532f05`；原共享目录master2041的脏改/数据/嵌套仓库保留。根代理负责前端Production/fence/语义映射、合同、真实流程验收、集中记录/投影与Git；后端代理独占Runtime/Film解析与派发守卫；前端代理独占canon桥、原参考资料UI/journal及专用浏览器规格；数据代理独占take.reuse/原命令回执/来源CAS/118迁移。不把文档当自动锁。另一聊天“整理智能体创作团队方案”的用户已明确授权跨聊天协调并整合，根实际回读该人类答复后才发协调消息；对方本轮只读审阅，不并行改业务或集中记录，窄缺陷已按实际源码吸收。

系统关联六项：用处是小说已核对道具能在指定镜头实际使用同一已采用参考，减少重建和错图；位置归原小说改编、连续性实体/素材、镜头Production及Runtime参考链，不另建道具资产库；上游为原canon及其来源证据、真实Asset/Take和已采用状态；下游是镜头typed关系、原准备/报价/明确执行、冻结供应商输入和原候选；接入必须核实已有实体类型/迁移并贯通快照/克隆/删除、mapping/diff、普通选择操作和服务端解析/首次派发fence；验收以真实本机隔离PG/HTTP/页面跟踪同一小说道具→原素材/引用→指定镜头prepare/实际本地供应商请求，核版本、权限、上限、解除/改版局部影响与unknown只查原ID。

本轮不自动采用、调用收费模型、部署或接管共享服务；原报价、费用、已派发unknown、首帧和交付门禁继续有效。现有G1/G2/G3a交付不倒改。以下为G3b实际接线，验收回执单列，不把新增接口或纯函数测试当完整页面通过。

### G3b权威合同与实际使用

- 原生`prop`自064迁移已经存在，本轮未再造类型迁移。道具沿现有AuxiliaryCanvas/创作参考编辑，**镜头引用唯一权威是原reference_bindings**：source为prop、target为明确shot、object/fixed/whole/include/confirmed。不另存Project.props、Shot.propsRef、prop_in_shot关系或第二canon。Shot.propReferenceBasis仅是只读失效指纹。
- 小说全书资料中的非UUID canon ID按明确原身份关联原生prop，来源记录保原文锚点、sourceHash/chapterRevision/canonHash和三条原source/canon/review note的实际CAS版本。新建或改来源同事务核实际note类型、标签、envelope、scope与expectedRevisions，不凭名称猜同一物件。每project/branch/script scope最后一条显式关联为当前，旧条保追溯；人工原说明、Takes和采用不被刷新资料覆盖。
- 原“复用已有素材”实际下载后重新上传形成第二Asset。本轮改为`take.reuse`，从同workspace/project/branch原Take和PNG/JPEG原件创建**未采用**候选，沿原asset_id、storage_key与SHA，不复制文件/Run/批准/filmReview。源Take可为未采用上传；源实体/源Take/目标prop三方CAS，随后独立人工take.select，再明确确认本镜固定绑定。
- 普通镜头准备、报价、确认和原image Run共用同一冻结referenceFence；顺序为原人物/场景加确定排序的道具，合计最多3图，重复原件或超限显式拒绝，不裁短。target同时冻结原shot修订及完整propBindings，空集也明确冻结。草案、未确认、current、未采用、陈旧Take/原件/来源note或缺失绑定均不静默降级；无绑定prop不能凭裸asset或nil target绕过。
- Typed FilmContinuity把道具证据并入原Source/SourceDigest/ReferenceOrder，人物和场景原视觉review仍独立有效；道具人工采用及固定绑定不冒充原film视觉审校。实际ReferenceAssetIDs消费已接Brief门禁，旧ReferenceInputs不改role。准入、PrepareAttempt及计费等待后的最后本地派发前复核当前目标、prop绑定、来源pins；typed video同时复核原firstFrame固定绑定。数据库事务与网络不宣称原子，已派发unknown始终原Run/attempt/provider身份恢复、不重派。
- 镜头“本镜道具参考”可核对原prop/Take/Asset/SHA；源对象删除后仍能从目标解除固定绑定，保留原件及别处使用。当前选P被删不借用Q控件或丢RAM草稿；必须主动选Q才切换。原生prop create/update、reuse、采用和引用的未知操作沿原完整命令回执查询，不能凭当前对象相同猜成功；先删后旧update也留下真实拒绝回执，404不授权重建或新ID重发。
- 道具变化会更新使用镜头的草稿/创作技能/小拍上下文指纹。画布助手原可读整branch，继续冻结全部已读创作资料，远处镜头道具变化也会使其旧提案失效；这不改变其他镜头的实体、引用或Run。

### G3b范围和未通过项

本批完整链是**同原著工程内canon→原生prop→同工程指定shot→实际参考字节→原未采用候选**。打开某集独立制作子工程仍不自动跨项目搬Asset、映射父canon或复制采用批准，不把这条子工程链称为贯通。普通prop fork沿原实体/Take/绑定重映、同源Asset；带小说来源的fork必须在新scope重新核对关联，外scope历史不授予fresh，不能靠改名恢复。小说道具持有人/状态账、三集/整季质量、收费模型视觉质量和共享部署未因此完成。

### G3b验证记录

使用本任务自有PG `127.0.0.1:55631`，每批全新隔离schema，DDL串行；页面为生产构建`5276`，原HTTP/Runtime Activities为`8876`。仅模型供应商替换为本地确定性HTTP；实际授权、命令、CAS、Asset原字节、原绑定、报价/Run/attempt和候选持久化不mock。证据留本树`.local/integration-verification/g3b`，不提交运行数据。最终统计与普通Git交付、服务清理回执见下段实际收口。

初轮失败保留：根启动自有PG漏端口参数，cluster只绑`::1:5432`导致55631拒连；核postmaster.pid/CIM确认仅本任务进程后停止并显式改回127.0.0.1/55631，原共享5432未动。data断言修正真实Snapshot大小写及撤权not_found隐私响应；新类型跨代理编译时序失败单列，不当业务已运行。实际Runtime还暴露显式target空集被旧1–3图校验误拦、三图prop已发送来源未计入Brief消费，均按真实语义窄修，保旧无target[]与旧ReferenceInputs合同。首次PG SHA变更被更早原件预检400拒绝，测试承认零Run/零派发的正确早拒，不为固定错误码放宽产品守卫。临时工具的PowerShell rg glob/相对输出目录误用已纠正，不将本机wrapper失败归因业务。

### G3b实际验收收口

实际操作路径为全书资料→明确建立/关联道具→创作参考选择同工程原Take关联未采用候选→人采用→明确目标镜头、道具画面、固定与确认。普通镜头底栏保持原video；画面沿原图片卡的数量设置，再选目标shot、核对“本镜道具参考”并右键“生成”，复用Workbench原报价与runImages，不把目标改成poster迁就测试。

| 验证 | 实际结果与范围 |
| --- | --- |
| 原件复用/来源/回执 | `g3b/take-reuse-pg.jsonl`16项、`g3b/prop-canon-pg-initial.jsonl`9项均PASS/0skip，含同Asset/storage/SHA、三方CAS、并发原ID、未采用原上传、当前三真note、先删后旧update及legacy资格。不是重建旧generic完整回执 |
| Domain | `g3b/domain-final-after-source.jsonl`242顶层/487子例共729 PASS/0skip，包含200条合并引文完整保全；新来源不截引文，不复制第二canon |
| Runtime/Film/Brief | `shot-prop-pg-complete.jsonl`63项与`shot-prop-final-regressions.jsonl`53项按Test名去重为34顶层/81子例共115 PASS/0skip。包含真实PG与纯函数，不把115都称PG。实际普通prop字节、typed三图、全局fixed原图+本镜道具混用的两图SHA/顺序、三note九种时点变化、空集重放与Meter中新增绑定、旧fence/film、普通fork及新scope重关联均通过 |
| 首帧邻接专项 | typed image真实候选证据→人工review→video真实预检fresh/reject/reapprove，以及Meter期间删除原firstFrame绑定均核；未发送视频供应商，不当收费视频/实际视听交付通过 |
| 前端 | `g3b/frontend-barrier-final.json`16文件467 PASS/0pending；`g3b/derived-diff-sync-final.json`3文件82 PASS/0pending，与前组有重叠、不相加冒充独立549。后一组明确仅propReferenceBasis变化不生成关系或实体写入。全Web类型检查通过 |
| 真实页面整链 | `g3b/browser/results-final.json`2 PASS、0skip/0retry/0flaky，24.540837秒。真实PG/HTTP/Runtime Activities/Store Meter/Asset候选持久化，仅外部供应商为本地确定性HTTP。第一条原Run `e9979c92-8e7d-46c3-90ea-dde409308bb5`的真实202响应丢失后客户端只GET同ID，imagePOST和wire各一次，原件SHA一致、原目标候选未采用、B未动；刷新原Take/Asset/绑定修订不变，项目素材中实际结果图可见 |
| 缺源/解除/恢复 | 第二条原reuse命令`0455f586…`只GET完整回执恢复；先证普通删除409/resource_in_use，再以原子文件协议对隔离schema精确注入外部缺源。P原RAM草稿保留禁写、不借Q，目标端解除保原Asset/sourceTake；必须明确选Q才切换。fresh空集Run `619422da…`与wire-4只一次，未把故障注入当普通删除功能 |
| HTTP合同与构建 | 新fence/empty Snapshot合同2项PASS；Go OpenAPI、两份相同TS、CLI目录已再生，699操作/640路径/1866schema、0未注册。API/worker均实际编译，未启动共享worker |
| CLI | 169 PASS，4既有条件跳过：Windows文件权限/符号链接2项，未选择普通CLI/MCP live profile2项；不声称整套CLI零skip或本轮验证了这些端点 |

该真实浏览器报告SHA256为`ca867ed6a5c42583de7992f024c63fcd76121f334d6a2047e9ab009b40708b99`。主代理已目视1440×900实际本镜参考页，能读到原Take/Asset/SHA及核对/解除动作；不扩大到手机或收费生成质量。

恢复原任务只GET；刷新及选镜头会出现原`POST /billing/quote`只读重新核价，测试单列它们并严格证明零新增command/Run/供应商，不能写全页面只GET。普通prop fork保留原分支复制对selected/status的既有行为，本批take.reuse才明确创建未采用候选；不把所有复制一概称为重置采用。同Asset选择器本批仅prop开放，站位图/声线仍可上传，旧项目内下载再上传入口收起，不称这两种资料也已同源复用。

所有失败轮保留：初始JSONB误stale、round2普通shot视频底栏测试假设、round3 fixture漏membership Role导致原输出FINALIZATION_FAILED、round4只读报价误算写入及故障文件非原子发布。候选Sink已按真实worker读取当前Role/权限并使用真实Store Meter，driver区分waiting_input/waiting_external/interrupted，不弱化产品授权；fault请求改临时文件完成后同目录rename，旧请求原样归档，未对已清理旧schema重放。最终第5轮才作为两条整链通过，不将静态list产生的skipped或旧零供应商窗口当验收。

### G3b最终合并与交付

业务提交`b5cf37a8`后，正常合入GitHub主线`6afe525d`为`20ca6d3c`，保留同期帮助中心与插件市场源码；再正常合入独立审阅`ae10b536`为`51c193d9`。无Go生产、迁移、Runtime客户端或道具业务冲突。OpenWolf按三方逐ID保全，最终728唯一bug记录，无同ID双边内容分叉；旧tools单边续记不回退，双方Markdown原行保留。4进度投影从合后权威源重建，113模块/100需求/755细项/308关系，旧待核范围保持。生成器读取旧snapshot时遇冲突标记的本机包装失败已修正为先取已解析快照再实际重建，未丢远端权威源。

合后全Web类型、帮助/工具3文件27测试（0失败/0pending）、CLI目录699/640/1866与帮助8篇同源检查通过。最终实际页面构建1分33秒通过，随后重跑相同两条真实浏览器整链，`g3b/browser/results-merged-final.json`为2 PASS、0skip/0retry/0flaky，报告SHA256=`60bb17922d7c51082abc5db5b5dc111dbcaf66a7aa465c5e3e9a0f3fd9ee0fea`。原通过报告/截图与wire1–4原样保留，新wire另号追加；本轮最终页面使用已合主线全部生产Web代码的构建，不以旧预览替代。Go生产源码与先前115/25/729证据一致，不将合入的元数据或帮助变更说成重新跑过所有Go测试。

专属native fixture经stop文件正常退出并PASS，隔离schema `http_e13a457f`已回查移除；仅本任务preview5276停止。停止PG前`SHOW data_directory`与本工作树`.local/integration-verification/pgdata`绝对路径精确匹配，再fast stop自有55631，原数据保留。8876/5276/55631均无监听；未接管原目录、共享5432/8790/5173或其他服务。`g3b/service-cleanup-final.json`和`g3b/verification-delivery-summary.json`保程序/报告/最终产品源码哈希与实际清理回执，全部留本机，不入Git。

暂存源码/上下文按路径检查，`npm run data:home:check`及差异检查通过；运行数据、原件、证据和产物未入暂存。最后以普通提交推送GitHub master与本任务分支，远端最终SHA以本轮Git历史及实际回读为准，不强推、不把源码交付当共享部署。

## G3a继续实施（2026-10-23）

用户原话：“继续推进文字差异回套，把返工结果真正接回审校和人工采用流程，沿用原稿和原任务，接通真实流程并验证，完成后提交推送，不要只停在接口和文档上。”

这次授权覆盖完整审校及人工采用链，取代下文只读核查中“先只物化”的代理切片建议，同一目标进度前进，不新增需求编号。基线993bbd10；工作树codex/conversation-assets-integration。后端代理独占物化器/测试与admission，前端代理独占专用client/panel及script-editor/workbench入口；主代理负责review处置、原script.save事务桥、HTTP、文档、验收与Git。共享服务不更新，不调用收费模型。

系统关联检查：用途为返工差异真正可审、可被人工写回原稿；位置为既有Production二岗四任务流程；复用原artifact/task/generation/Run和ScriptDocument；上游原finding及冻结基稿，下游独立script.recheck和明确人工采用；接入包括普通剧本页真实入口、持久结果和刷新回读；验收使用隔离PG/HTTP/浏览器并核对原稿身份、未改元数据、陈旧拒绝和原命令恢复。候选投影仅供阅读，采用在完整canonical原稿上按稳定ID改动，不能把有损投影当全稿保存。

### G3a实际接线与边界

- 普通剧本编辑器「文字返工」进入原Production计划。列表先读摘要再按原ID读详情，原问题经原审校binding/受审artifact定位同一编剧task；返工准备和新代次均显示范围、明确批准，旧generation/Run/产物保留。
- 原artifact patch按其原代冻结baseRefId回套完整候选，replace/insert/retire目标唯一、修订/顺序/新ID冲突拒绝，不裁短、不从后来当前稿重建。页面展示原文/改后与完整候选，打开和刷新只GET。
- script.recheck明确冻结全部原finding及当前候选，offer/validate/accept_for_context接真实流程；实际读全候选与基稿，报告范围/引用回执核对，无新问题/缺口/未决且准则有正文支持才在原最终产物事务写专业处置。只允许整组问题同次复验，部分集合拒绝。撤权/归档发生于Run成功到产物提交之间时只保留旧结果，不新写finding或closure。
- 人明确核对后采用，专门来源预约、原script.save、原命令结果同事务；原完整ScriptDocument版本与PG原document字节摘要匹配后按ID改动，保留空块/场次/lineage/主体及其他元数据。采用限已有结构稿episode.revise patch，纯实体/create采用未开；未知场次/人物不凭模型名称绑定，实际引用仍走原save校验。
- 任务accept、专业复验与人工正文采用分开；自己的已完成复验不误拦原任务接收。丢响应只GET原采用回执；同commandId并发/重放只一次版本变动，改意图拒绝；人工新稿抢先则409保留新稿，不新Run或重派。117仅新增采用来源表，归现有runtime文档平面。
- 候选GET带本人原成功采用回执，刷新仍显示“曾人工采用”及原commandId、隐藏重复采用；这是历史事实，不声称当前正文仍等于候选。采用后继续人工改稿保留；本机恢复状态也绑定原plan/artifact，查看B时查询A回执不会误标B。
- 共享API/worker/前端与10.88.0.6未更新，未调用收费模型。商业创作质量、后续十二岗/音视频、多份部分关闭报告聚合、G3b道具迁移仍未验或未接；原费用/unknown/采用/首帧/交付门禁保持。

### G3a验证证据

证据均留本工作树`.local/integration-verification/`，不进Git。真实测试使用自有PG55631；专用native HTTP fixture在全新schema运行原httpapi路由、原Runtime Activities、原Production和原命令，仅外部模型替换为本地确定性HTTP服务，不冒充商业质量。浏览器通过实际构建页面操作，未拦截业务数据/持久化响应。

已完成两条真实浏览器整链：同编剧task第二代返工、完整候选、原问题独立复验、task accept不采用、明确人工采用与刷新原稿；第二条人工新稿抢先后拒绝旧候选。第一条在commands插入点注入PG触发器故障，证明正文/采用预约/命令一起回滚，删除触发器后原ID并发只写一次，再模拟成功丢响应，GET恢复并拒绝同ID异review/digest。空块、未改块、lineage及原文档ID逐项回读一致；打开/刷新无新POST。1440/390/320的真实Dialog边界/横滚检查通过。最终重建及复验统计在本节随后补实际回执，不以早期失败截图或旧二进制替代。

原始失败均已记录：开发Vite冷加载超时改用实际生产构建；定位去translate未配inset导致按钮在视口外；背景muted token导致说明不可读；summary列表无tasks被误过滤；早期测试locator重复、viewport切换瞬时几何、SSR临时非UUID、JSON-schema fixture Go数组均分开修复。源码审计还收口单连接饥饿、部分复验死路、Run.result与完整final proposal、JSONB命令指纹、预约中断窗及最终权限窗口，具体在buglog。

最终追加刷新历史验收时，实际PG/Go回执的`appliedAt`为带`+08:00`的合法RFC3339，客户端原Z-only解析拒绝，导致原采用候选不能打开。按真实响应修为允许明确时区offset并继续拒绝无时区/非法值；初轮1过1失败证据保留为`g3-browser/results-before-offset-fix.json`。最终合并和修后回执须以下方实际结果为准，不把该失败轮算通过。

### G3a合并主线与分版本验收

业务提交`07cc5918`后正常合入固定主线`ade2291abc62b2f276253e5a4d293cb360eabc32`，保留R17订阅、R08工具、R11帮助与R10专用文字Runtime；原目录及其他任务服务不接管。双方anatomy追加并存，buglog按原ID三方合并保657本地/680远端合683条，无同ID双方内容冲突，四进度投影从合后的权威源重建。合入审阅发现用户goal里的creation-skill前缀会覆盖真实drama绑定的工具，改为专用绑定先决定工具，普通三技能旧/畸形协议仍无工具；对应真实Runtime交叉测试和最终浏览器结果接续如下。

| 验证阶段 | 实际回执 |
| --- | --- |
| 合并前原业务与对抗 | `g3-backend-final.jsonl`为49顶层/132子例共181 PASS，0 FAIL/0 SKIP；包含12个真实PG/Postgres顶层，不能将181都称PG。覆盖物化、实际读全问题复验、陈旧/权限/原回执、正常/撤权/归档结算。长驻browser fixture单独运行，明确从该批选择中排除 |
| 持久采用合同补修 | `g3-history-marker-contracts.jsonl`为11顶层/87子例共98 PASS，0 FAIL/0 SKIP；OpenAPI nullable采用历史、真实路由及确定性生成均通过。此后offset/跨候选归属在最终前端和浏览器实核 |
| 合并后前端与帮助 | `g3-frontend-merged-final.json`为11文件164 PASS，0 FAIL/0 pending，含返工、结构保存、工具/价格、帮助/Markdown和三技能；全Web类型通过。帮助导出4项及`help:apifox:check`通过，合并后8篇正文同源。`g3-help/results.json`为6条实际页面回归全过、19.1秒，使用fixture API，不当真实G3持久化验收 |
| 合并后页面构建 | `g3-web-build-merged-final.log`生产构建通过，最终返工浏览器使用该产物；CLI仅来源指纹随后再生，页面未导入CLI目录。帮助复验的本机wrapper初把outDir写在preview选项，服务器未就绪；修为build.outDir后6条通过，原远端产品配置未改 |

最后G3原链、三技能交叉PG、API/worker编译、合同、数据边界与Git回执在完成后追加，不以该表早期版本替代最终源码验收。

最终ade主线组合复验：`g3-backend-merged-final.jsonl`为50顶层/138子例共188 PASS、0 FAIL/0 SKIP，包含新增协议前缀交叉的6个真实Runtime子例；`g3-worker-merge-tests.jsonl`为16 PASS、0 FAIL/0 SKIP。API、通用worker、三技能专用worker均已编译，未启动worker。最终实际G3页面/HTTP/PG两条浏览器为2 PASS、0 SKIP/0 flaky，17.3秒；报告`g3-browser/results.json` SHA256=`16d9bfafb62c406d01c1c302ada5ad36bc0b7af9ce7edaf80bb41b54659df88d`。该轮native fixture完成原Runtime共16次本地确定性供应商调用，业务持久化不mock，零收费模型；后来人工新稿→重开原候选→查看B并查询A原回执全部只GET且保留新稿。主代理已目视`adoption-history-after-manual-edit.png`，明确原采用时间/完整commandId和“当前原稿可能已经继续修改”。Dialog1440/390/320几何与内部横滚继续通过。

合同同源699操作/640路径/1861schema、0补充/0未注册，双TS字节一致，CLI再生及检查通过，runtimeSourcesSha256=`1193dd0380d65ca8810a954f346723f3412cb9c64ba680d08c84fafc91bd6374`。113模块/100现行需求/751细项/305关系投影生成检查通过，原未核项不改写。最终报告和源码哈希摘要、服务清理及普通Git回读在最终同步阶段记录；同期新增df414bec后台通用worker/智囊团改动另做窄兼容核查，不把ade版本测试说成已验其新行为。

### G3a最终同步收口

ade组合及协议隔离修补提交为`faf5888d`。随后正常合入固定`df414becf6c5d4c7194fc9d313a2748e257dd6bf`，只保留其新增worker Sink/日报依赖门与完整交付记录，不改其在其他任务里的真实费用或服务状态。独立审阅确认drama在专用finalize/ProductionFinish收口、不经过新通用Sink；原稿采用仍走原script.save。追加`g3-latest-worker-sink-tests.jsonl`为3顶层/9子例共12 PASS，`g3-latest-council-pending-tests.jsonl`为3顶层/3子例共6 PASS，均0 FAIL/0 SKIP；最新API/通用worker重新编译，未启动。该批无Web/G3业务路径变化，前述164/两browser保其实际冻结时点，不虚称重跑全部主线行为。

`g3-verification-final-summary.json`保留12份最终报告/程序/清理原件SHA与104个本轮合并源码哈希。最终188后端报告SHA256=`9d7d02b0d5b60bfa9f93e8886b0cd7e0a5d070a54e248e829892c7c0ec47952e`；最新API=`c0c3214201bb59e86f81f35ab8f6bf4c9ec63ef9c61a63f814b7366a7defc985`、通用worker=`90497992ebab4f410f67b2907413073d2b5e07b6d28210c572ed223432c42985`、专用worker=`430ad1115132520be2912f783e569363adc0f4aab9dbc5c40e3941a95cbc6296`。本机汇总器曾误把多包Go报告末尾的无测试文件package skip当失败，已分开package与test动作校验，16条真实测试均PASS且不把无测试包计为通过项；原始报告未改。

专属native HTTP fixture正常结束，最终16次本地供应商请求；preview通过原会话停止，PG先核`SHOW data_directory`精确为本任务pgdata再fast stop。`g3-service-cleanup-final.json`记录55631/8876/5276/5278均无监听、原数据保留；本聊天没有改共享API/worker/前端，也没有商业模型调用。原目录和独立仓库未清理/重置。最终暂存按路径、data-home/差异/生成检查，普通提交推送master与任务分支；最终SHA以Git提交历史及本轮远端回读为准，禁止强推或把同期其他任务活动归为本批。

2026-10-23，Asia/Singapore。本聊天负责G1/G2实施、集成与验收；[系统整合方案](../design/2026-10-23-system-integration-review.md)为来源。原审计滞后树/UU已经R-1023-03整理，不套用为本轮现场。

## 用户原话与范围

> 按这个方案开始认真实施，先把会话防丢和素材同源做完整，接通真实流程并验证，再逐步推进后面的整合，不要只停在页面和文档上。

先交付真实持久化/分页/原任务恢复、草稿防丢，以及项目范围的真实素材上传/参考绑定/使用影响。原模型费用、候选采用、首帧、普通交付与共享部署门禁保持；本轮不调用付费模型或更新共享服务。

## 基线与唯一归属

- 工作树 `C:/Users/qianye/.codex/worktrees/conversation-assets-integration/orafo`；分支 `codex/conversation-assets-integration`，起点 `2041f1a5f3b4b7ee8b3d8c606bda5ed28b358214`，开始fetch/快进后与GitHub master一致。原目录当时tracked/index清洁，无UU。
- 复用远程`origin/codex/conversation-history-wave1`的个人/节点历史实现（`a0d626b9`、`c5272e63`），逐文件应用源码，不整分支带入旧集中台账。另参考`7c84648e`缓存架构，未把新增设计自动当可用能力。
- 后端代理独占会话harness、history专属OpenAPI、document_catalog私有表归属、迁移`114_personal_history.sql`/`115_node_conversations.sql`（原最大113，旧095/096有碰撞，不能覆盖）。
- 前端历史代理独占workbench历史窄改、节点/个人client和历史组件、小拍/剧本/节点草稿；素材代理独占page素材、media-library、mapping/Snapshot引用DTO和项目素材组件。root负责总OpenAPI/类型/CLI、公共集成、真实浏览器验收、集中账与Git。
- “整理智能体创作团队方案”聊天的用户已直接授权协调整合，已核原回复。另一聊天只读审阅本批，不写本工作树、不重复G1/G2；其创作团队设计和R06/R07编号由其自己的分支处理，本批不占用这两个号。共享入口、迁移、集中账和Git串行协调。

## 真实验证环境

全新PostgreSQL 17.11集群只绑定`127.0.0.1:55631`，本工作树`.local/integration-verification/pgdata`；会话测试库`orafo_integration`，浏览器API库`orafo_integration_api`。原数据库、服务与媒体未迁移或清理。API `127.0.0.1:8876`、Vite `127.0.0.1:5276`均为本任务独立实例；外部模型通道未配置，自动登录关闭，真实Cookie/CSRF登录。

二进制、日志、截图、测试原件留`.local/integration-verification`，不进Git。node_modules只复用原仓库依赖的本机junction，不提交该链接。服务启动/停止与实际冻结源码身份须在最终接续补记，不能把中间运行API当最终版本。

## 实施进展与验证

- 后端第一轮真实PG：`Test(PersonalHistory|NodeConversation)`共18顶层+2子例，20 PASS/0 FAIL/0 SKIP，38.375秒；覆盖143个人轮/137话题、113节点轮/话题、100k历史索引、并发/CAS/回滚、撤权、MaxConns1、旧长文、删节点读历史。补测旧entity.update短数组写回后43轮canonical与长回复仍在，原Run/outbox不增。此为中间阶段，后续poster兼容和最终源仍需复验。
- 图文编辑小拍旧专用planner也纳入防丢，继续原无工具/原费用/本地提案合同；服务端严校原scope和固定编译内容，不借存档开放任意目标。
- 素材源码校准：原分片上传合同会创建未选中的上传Take，保留其原身份；原审计“上传不强制生成Take”应理解为不伪造模型产物、不派模型、不自动采用，不删除真实已有上传合同。参考用途沿原fixed/confirmed reference.bind/delete，已采用关系分开。
- 前端草稿恢复、侧栏真实素材、浏览器整链与最终检查进行中。未验项目不写通过，未完成前不升普通可用档。

## 验收与交付收尾

必须完成真实登录/持久化/分页/刷新/原请求恢复、长文与旧客户端保护、草稿scope隔离及冲突保留、实际上传→绑定→画布可选→刷新→usage-impact→引用删除拒绝。上传与引用单独可结束，不要求生成或采用。

最终记录前后端检查、数据库零跳过结果、实际浏览器步骤/失败修复、未覆盖边界与服务清理。按路径暂存，data-home检查，提交并推送任务分支；与另一集成人核对master时点后正常集成，不强推或吞并他人改动。源码已冻结并通过下述验证；Git以文末实际回执为准。

## 最终接入与用户流程

G1归原Runtime/创作对话模块。提交的用户原话、原Run/结果和私有thread保存在PostgreSQL；个人、画布、剧本与图文小拍消费同一服务端历史合同。列表/轮次用固定快照游标，超40/100及长文可完整回读。旧版可见短数组不再是完整存档，未迁移原文在原entity.update CAS内受保护，普通正文仍可更新；无tag原生script也能按来源版本导入。删除节点历史使用原标题/类型的独立只读视图，撤权不返回正文，不混当前节点图片或提案。

未发稿单独留在本人/工作室/工程/分支/目标/话题/设备的本机记录。首发UUID发布前同步保稿；发送捕获scope/writer/revision/manifest token，受理只消费该修订，后写同文和空白修改都保留。最低原请求ID不能落盘时阻POST；个人紧凑/完整面板共用controller准备锁，准备前冻结线程。原引用manifest变化时保原文字、显式提示核对，不把编号当已恢复附件。该核对比较当前已读production快照，不承诺所有文字入口每次重新获取全部服务端附件。

G2归原素材与Production模块。侧栏选项目→真实分片上传/校验→原Asset和未选中上传Take→fixed/confirmed项目参考→画布同源读取；usage-impact仍用原完整使用影响查询。新稳定source槽防重复，显式绑定优先于legacy投影；解除通过原reference/board命令CAS并回读，不删原件、不改采用。丢响应只GET完整原命令，即使后来修改或解除仍能确认原结果；缺完整原请求的旧命令保持legacy_unverifiable。

图片实际派发按每卡同一份参考计划报价、确认、发送，包含配方自有图、关联已采用图片和适用全局参考；数量5–9沿原数量确认拆只读报价行，单Run仍一张。确认后引用/版本变化拒绝继续，不默换或裁成3张；不用参考遇原镜头硬关联会明确拒绝。原件SHA、实体/Take、fixed binding或legacy board版本随原Run冻结，在准入和首次attempt事务核对；已派发unknown保原attempt查回执。专用referenceInputs/asset_use_records仍沿原合同，本批不替代其授权。

## 最终验证回执

本机证据根目录为本任务工作树的 `.local/integration-verification`，全部忽略、不入Git。以下均为真实执行结果，不把单元夹具当浏览器或商业质量。

| 层次 | 最终结果与证据 |
| --- | --- |
| 后端原链与对抗 | 47顶层+20子例，共67个最后结果PASS，0未解决FAIL、0 SKIP。原始 `backend-conversation-assets-complete.jsonl`、`backend-final-projection-native-unknown.jsonl`、`backend-reference-receipts-final.jsonl`保留中间fixture失败和修后回执；总汇按同名最后结果去重，不删除旧失败。另原Personal/Canvas/KeepTextDraft邻近124项已过 |
| 前端最终统一复验 | 26文件885 PASS，0 FAIL/0 pending，`frontend-final.json`；涵盖全历史、草稿、账号缓存、准备锁、固定来源计划、报价、原命令、原图片journal及相邻模块 |
| 真实浏览器/API | 编译后的实际页面、真实Cookie/CSRF与专属PostgreSQL，6 PASS、0 SKIP/0 flaky，14.0秒，原报告已另存`browser-initial-test-results.json`，截图在`browser-results/`。没有mock持久化、模型供应商或工具结果 |
| 编译与合同 | 全Web类型通过，Vite2515模块构建通过；API与worker均编译，未启动worker。OpenAPI/TS/CLI重建并检查694操作/635路径/1842schema；CLI166 PASS、4既有平台条件SKIP，0 FAIL |
| 项目账 | features build/check为111模块、95需求、737细项、298关系；旧43未关联/27待五档/14细项待核不改造成完成率。data-home与暂存检查在实际提交前再核 |

六条浏览器流程为：上传PNG→原字节/SHA→固定参考→画布→刷新→解除并保留Asset/Take→usage-impact；浏览器原ID存储配额失败阻POST且保稿；110轮服务端历史逐页读和刷新零Run；61条含长回复旧数组经短写后正文更新且完整导入；删B后原话题只读不带当前节点动作；首发真实thread创建后、messages尚未发送即打开新页/刷新，恢复原UUID草稿和待核对身份，零自动发送。第一条还实测解除来源后旧文字草稿恢复并显示来源变化，未核对时发送禁用。

原始失败分别归因并保留：最初PNG fixture校验失败、visual seed为design却被测试误当script、展开面板重复等“打开”按钮、Windows Move-Item未替换旧exe、测试命令cwd/嵌套依赖、PG53200并发DDL容量。修后使用真实PNG编码、显式script命令、等待launcher状态、严格等待/拷贝/SHA核二进制、正确web工作目录及原嵌套依赖junction、串行PG；不把这些失败误报产品通过。原生script资格已独立补测，不为错误design fixture放宽来源。

`verification-summary.json`汇总上述报告SHA、后端逐例最后状态、编译二进制/页面哈希及114个变更源码哈希，供独立只读复核；browser JSON附件含本任务project/thread/Asset/Take/SHA身份，不含登录凭据。最终浏览器使用的API SHA256为`3e5192594040a2972d65cbfbf9636ff71396510deaa1a96ecb97fcbaed664736`。

## 仍保留的边界与下一批

- 本批是源码和专属隔离环境验收，普通共享API/worker/页面未升级。部署需按原备份、在途Run与账本保护规范单独执行，不能直接重启共享服务。
- 没有真实收费模型调用、付费制作或自动采用；文字质量、商业图像质量、普通首帧和交付不据此通过。物理Asset删除没有普通API；500MB续传唯一素材未新验。
- 草稿本机保留并明确未跨设备同步；附件原件、阅读位置锚点、跨设备草稿、全量正文检索、固定完成轮分支及会话归档/删除/导出仍待相应实现。旧缺失内容不补造，原费用批准不复制。
- G3a文字返工回套与G3b道具引用各接原权威、各自验收，不互当前置；其后领域方法等按原工作卡接续。本批未将这些后续模块记为完成。
- OpenWolf默认max_files=500重扫会裁索引，临时全扫会纳入.local；本任务已精确恢复自行生成的anatomy/config输出，保留基线索引，不提交运行数据索引。新路径以本交接与rg定位，未手改整张anatomy。

## 合并最新主分支后的最终复验

首批业务冻结`0701582cd97e7e6c3988e0501ea514bf1e4925de`已正常推送GitHub任务分支。其后正常合入`origin/master`的`9c098f4933faba53cfd4f3639c810f07addbdea3`，保留R-1023-05固定包/真实Chi路由复查、R-1023-08工具目录、R-1023-09开发者中心；不覆盖并行创作团队设计或原目录活动改动。公共台账/日志按双方内容合并，投影重新生成，未重写历史。

合并页同时保留开发者hash/传输台门禁、G1私有历史与草稿、G2项目素材及账号scope；新增核对个人中心和设置两处退出都先保存真实待同步工程，保存失败不退出，跨入口同步锁不重复保存。后端真实PG复验发现旧`TouchSession`将时间参数推断为interval，已在SET与比较两处显式`::timestamptz`，未过期/不足29天规则不改，实际跨pool重启、剩余两天续满和过期不复活通过。该修正未部署共享服务，失败原日志`backend-merged-pre-touch-session.jsonl`保留。

| 最终集成层次 | 实际回执 |
| --- | --- |
| 追加真实PG/API专项 | 33顶层+125子例，共158 PASS、0 FAIL、0 SKIP，`backend-merged-final.jsonl`；覆盖认证/开发者权限、30天会话、私有历史、参考准入/首次派发/unknown。前述67项和邻近124项为先前冻结结果，分版本保留，不相加冒充一轮全量 |
| 前端统一复验 | 31文件930 PASS、0 FAIL、0 pending，`frontend-page-merge.json`；含开发者导航、账号scope、原双入口退出和本批历史/来源合同。全Web类型通过 |
| 最终程序真实浏览器 | 最终API二进制与2522模块Web编译产物重跑前述六流程，6 PASS、0 SKIP/0 flaky，17.3秒；`browser-test-results.json`及`browser-merged-results/`。API SHA256=`73d0dfddc229c8a244a8e4bdc0c4d85f2709fd2b307e5c80dc2c02a61cccd7f5`，worker仅编译未启动 |
| 合同/CLI | 用合并后的真实Chi路由遍历器生成并检查694操作/635路径/1842schema，两份TS类型完全同源；CLI169 PASS、4既有条件SKIP、0 FAIL，`cli-merged-final.log`。OpenAPI SHA256=`2b032e8d27b16287895c4270ed86fabd3065bd89cd9464c11d0e91746b8cc694` |
| 集中账/独立审阅 | features build/check为112模块/98需求/742细项/298关系，旧41未关联/27模块与14细项待核保留。只读审阅发现README、对象表和D-PROD-147仍写旧设计/20段上限，已按服务端权威校准并再生，不升后续搜索/分支/跨设备档位 |

`.local/integration-verification/verification-merged-summary.json`固定上述报告SHA、154项合并源码SHA及API/worker/页面身份；初版`verification-summary.json`继续指向070冻结证据。Windows终止后曾遇exe暂时占用，未继续启动旧程序，确认旧进程/端口已退出后重新复制并核对SHA才做最终浏览器验证。本机服务按原PID、绝对路径与命令行核身份后清理，数据和证据保留，`service-cleanup.json`记录结果；没有启动worker、调用收费模型或启停共享服务。

最终按路径暂存、data-home和差异检查后普通提交推送。最终合并提交及远端回读由Git记录与本轮交付回执定位；原目录不自动reset或清理，接手从GitHub正常拉取后按本交接部署规范继续。

本地完整业务集成提交为`20a37322`（父070/9c）。推送前master另增`cda707738455d4814a611b3e2cb671ae0e113071`，仅R09部署授权/管理通道阻断记录及生成投影；继续普通合并并完整保双方日志/台账，再生检查。与20a相比业务源码无变化，最终程序和测试证据继续对应同一源码，不因纯文档变更重复派发或扩大验收。实际清理回执确认API27140、preview32640、PostgreSQL56392退出，8876/5276/55631无监听；数据未删，共享服务未动。

## 交付后补充审阅：计费等待后的派发准入

`3f16f9d147b8c092dbe65b85d40ae4d8a76d3906`已普通推送GitHub master及任务分支并回读同SHA，工作树当时干净。随后协作聊天“整理智能体创作团队方案”补充审阅发现普通fenced image在`PrepareAttempt`提交→`gateProvider`的Admit/Reserve等待→`Gateway.Generate`之间缺少一次来源/权限复核；既有测试只改变Prepare前的状态，不能据此宣称计费等待窗口已覆盖。

补修由`codex/creative-team-design`从3f16独占实施和独立PG验证，本聊天只读复核，不并行改Runtime路径或使用其服务。已实现按持久化原fence在计费等待后、实际Generate前查当前权限及版本；发送前拒绝沿原Run/operation/attempt记`not_dispatched`并正常释放hold/slot，不能留下dispatching。已派发unknown/ProviderJob/spool恢复不经过该新发送门，不重派、不误释放真实费用，已调用结果仍保留并沿原结算。

最后准入检查之前已提交的撤权/来源变更应阻止派发；不将一次复核承诺为任意时刻撤权都可撤回网络发送，也不跨计费或网络等待持数据库锁。前述3f16分版本证据继续有效但不代验此窗口；补修的独立回执如下，最终编译/合入回执接续记录。

- 新增真实ExecuteStep专项3顶层+4子例，共7 PASS/0 FAIL/0 SKIP，21.124秒。fake Meter的Reserve回调先确认原attempt已dispatching、原runtime_budget已reserved，再真实解绑/撤权/改Take修订/取消选中，provider trap均0；保留原Run1/attempt1，记not_dispatched，runtime_budget按原失败合同settled，Meter released/actual0并End原operation。另正例核两张原件的顺序和SHA，unknown例核解绑后原attempt字节不变、provider仍1且held。
- 原ReferenceFence/Reference、ProviderGate、Unknown、报价及Canvas撤权邻近回归13顶层+19子例，共32 PASS/0 FAIL/0 SKIP。本聊天独立重算逐例及SHA，未代执行或改变其PG；专属PG为55633/orafo_fence_tests，本任务此前关闭的55631数据未动。
- 新原件已等字节复制到本任务忽略证据目录：`backend-reference-dispatch-gate.jsonl`的SHA256为`ca65c43f792d90217dcf8324a60911c65ebb3ca2fb61b3c1a78db1d02706922c`；邻近`backend-reference-dispatch-adjacent.jsonl`为`e42cf3a82264fc76303f989e476d6896203ab482c33637439079a16e218813ca`。`reference-dispatch-supplement.json`与旧验收摘要分开，不把新结果冒充3f16旧测试。
- 冻结的`activities.go`、`reference_fence.go`、新`reference_fence_dispatch_gate_test.go`原件SHA256依次为`a8e5d0395310031271923aba23eaab79278c326e5652b577e252bf1f7cca2abe`、`ac2b11ae11a07d7996097d019bb115563d4f58f4b7781c39f712b348a1f47551`、`15967eeed905a83e16e0acf28b0aea84e469151e5ad96253330ba02ad030621a`。零收费模型调用，未共享部署；最终编译/提交/服务清理仍以实际回执为准。

## 后续主线a145与派发补丁的同版验证

补修内容提交为`0da37f09`。同期master合入R09本机接续与R10三项创作技能，`a1450abf44e43221eab59c4b6864267360caa505`新增工作台/同步源码及cmd/api后台控制，不能把它当纯文档。本任务树先正常快进a145、保留本交接修改，并完成以下追加验证；3f16的158/930/6仍保留原冻结时点。

| 层次 | 本轮追加结果 |
| --- | --- |
| 最新主线完整Web | 类型通过；176文件2606 PASS、0 FAIL、3原条件SKIP，共2609。原31文件全覆盖且933 PASS（sync新增3条）；R10 creation-skill四文件60、sync33、skill-content6、developer-session16均过。`frontend-latest-main.json` SHA256=`1c4141f7135f77014906c0f404f3c4e97d16d21675fb41f25f5f034e7615acce` |
| 条件与邻近 | 两条因历史continuity-chain证据原件不在该树跳过，另一条未启`NOVEL_LOCAL_CONTRACT=1`，不计通过。独立`node --test scripts/lib/dev-session.test.mjs`24通过、studio Node检查通过；本轮未改R10或其他产品源码 |
| 页面编译 | Vite2527模块通过，`web-latest-build.log`与`web-latest-dist/`单独保留；旧2515/2522构建不覆盖 |
| 组合源码真实浏览器 | a145 Web及cmd/api + 0da两Go派发源，真实Cookie/PG/API重跑同六流程，6 PASS、0 FAIL/0 SKIP/0 flaky，18.6秒。`browser-latest-test-results.json`及`browser-latest-results/`与前两次报告分开 |

组合编译使用Go只读`-overlay`，两份已核SHA源码只复制到忽略证据目录，不修改作者Runtime路径或本任务产品源码。`dispatch-overlay-provenance.json`固定base=a145/patch=0da；构建API/worker成功，实际API SHA256=`4c592284b187d6b3be85e9110c54bef73e1a71d81a85a38eab37dfc7fc2287aa`，worker为`6272e4561bbff966eb4d8fe87e38263fa78c80af496a0db6d24c3631d0a631f1`且未启动。只读核作者当前backend相对a145的差异恰为两Go与新测试，最终合并到手后再比对源码同版；该产物不冒充带最终Git提交号的重新编译。

本轮复用了本任务此前保留的PG55631/API8876/preview5276，API明确`ORAFO_BACKGROUND_JOBS_DISABLED=true`且未配置外部供应商，worker未启。真实浏览器结束后按绝对路径/命令行/PID核身份，API29552、preview26780、PG63464均退出，三端口无监听；`service-latest-cleanup.json`留回执，数据未删、共享服务未动。补修方自己PG55633的清理另见`reference-dispatch-service-cleanup.json`，不混作本任务服务。

补修方已完成`fcb4f73265ff332635cefc2043461486ddd84107`（父0da/a145）的源合并，core三文件SHA不变；在该源上新增cmd/api `BackgroundJobStartup`专项7 PASS/0 FAIL/0 SKIP，API/worker复编通过。之后远端`399f1eb516833eea4cdfc863870da7080a957788`只增加订阅页局部CSS/控件及自身e2e，backend与G1/G2调用入口未变。本轮审读确认其保原退出回调，不重复全套；2606/六流程仍标a145+overlay的原版本，订阅呈现由R-1021-17交接记自身验收，不能把本轮报告说成已重验订阅新视觉。

## 下一批G3a的只读接续核查

在等待上述补测期间，仅核代码、未实施G3a或运行其测试。`drama_agents_store.go`已存原任务绑定及冻结资源，`drama_agents_admission.go`已冻结正文摘要与任务代次；`drama_agents_rework.go`已接finding、复验记录和返工准备的权限/CAS/原命令重放。D-BASE-151的CONTRIBUTING来源183行在当前树唯一且匹配，不重复修复旧断点。

现行真缺是`drama_agents_admission.go`拒绝未物化patch候选，`drama_agents_tools.go`仍拒非空`resolvedFindingIds`。下一最小切片G3a-1应先把原`production_artifacts` patch沿原task/generation/inputDigest及固定baseRefId的`dramaBlockRead`确定性回套为可审校完整候选；原patch保留mode及派生关系，不写ScriptDocument、不自动采用、不新增模型Run/费用。独立复验关闭及普通UI另行接续。

必须用纯回套例及真实隔离PG证明replace/insert/retire顺序、未改块逐字保留、缺基稿/摘要或修订不符/重复目标及ID冲突拒绝、并发与原命令重放同结果、审校实际读取新完整正文，并保旧问题及编剧不能自行关闭。复用`TestDramaProductionPGAgentToolsHandoffAndReworkEndToEnd`、`TestDramaProductionPGPrepareStaleSourceAndConcurrentAdmission`、`TestDramaHTTPPGAdmissionPrivacyAndControls`及原store回执/并发测试；本轮未运行，不借旧报告代验。该链只处理固定文本块/原产物/finding，不消费道具实体、图片或Shot媒体准备，因此与G3b保持独立。

## 最终源码与接续回执

派发补修已随`bd08f7a33c29a5542d438f0e949577197a188e68`正常合入并推送GitHub master及作者任务分支，本任务树正常快进接入，未改core三文件。逐文件核对最终backend相对a145恰为两Go与新测试，原SHA及归一化内容与所测overlay一致；G1/G2的Web/e2e源码仍同a145，另列399的三份Billing呈现/自身e2e差异，不据此重标全套报告版本。

`.local/integration-verification/verification-latest-summary.json`已绑定该业务合并SHA、源码对照、2606/3条件跳过、六条真实流程、7+32补修日志、两套编译产物身份和双方服务清理；`sourceComparisonPending=false`。前述补修待验阶段已由实际执行、编译、源比对及正常发布闭合。最终单文件交接提交与作者随后纯Git回执按正常fetch/合并/推送接续，实际最终SHA另存忽略的交付回执并以Git远端回读为准，不倒改旧冻结证据。

本树最终`features:check`发现预览源SHA与当前检出字节不同，重建后的四份生成投影仅更新换行相关原件SHA/生成时点，模块、需求、745细项和298关系正文未变；按同次工作规则一并提交并复查112/99/745/298通过。未据此改业务文件或重写作者的原件回执，跨树raw SHA与归一化源码同版核对分开保存。

本批完成的是源码与独立真实环境接通和验证；本聊天未部署共享主台、未调用收费模型或自动采用。会话全文搜索、固定轮分支/归档/删除/导出、阅读位置、跨设备草稿/附件和G3之后仍按原工作卡接续，未借本轮通过开放。接手先读本交接及R01补修回执，再按原数据/在途任务/账本保护规范部署，不直接用本机测试二进制替换共享服务。

## 2026-10-26 从另一电脑已推记录同步的G5现况

本节关联R-1021-09及原R-1023-04，来源为 `origin/codex/conversation-assets-g5-recovery-20261026`，固定提交 `9a7c39e0da37e340b762907c8c25863c2956db24`。只同步已推记录，不集成该分支源码，不把旧原件、运行数据或完整会话当作已由Git带回。

### 用户原话、历史清理停点与代理范围

- 来源会话本轮用户原话为“继续”，沿原系统关联与G5计划推进，不另造需求编号。下列原Run去向、字段和导航范围为原目标下的代理实施安排，不冒充用户逐项点名新功能；不重做主线已有历史搜索、两跳关系或协作界面。
- 来源会话另记录用户确认“正在清理，我会先暂停”。同时观察到旧 `conversation-assets-integration/orafo` 的源码及 `.git` 标记消失，无法继续识别为Git工作树；确认原话与现场事实分别记录，不推定具体删除命令或执行者。这是该来源会话的历史停点，不据此取消当前已授权的GitHub需求同步。
- 原团队停止向旧现场写入/清理/重跑，外部安全目录 `C:/Users/qianye/.codex/recovery/orafo-g5-20261026-074000` 保留可取得的日志、独立PG dump和进程信息。原2个unknown测试Run保持原ID，未补派、取消或结算；旧普通页面2项FAIL与部分随现场丢失的Go/Web汇总不改写成通过。
- 恢复树从211864ad重建为 `g5-record-links-recovery-20261026/orafo`。旧最终源码没有独立完整hash，不能证明新字节与消失前逐字一致；新安全缓冲与8个认领前端文件一致只证明本次恢复传递完整，不代表原服务/数据已恢复。

### G5实际链路与恢复后证据

原候选、生成历史、当前过程和已核原会话共用私有原Run去向面板。专用GET按原workspace/actor/project/branch/run及原作者权限固定范围；由实际attempt产物、确定性Sink登记命令/event/changes交叉证明Take/Asset与SHA，不凭可写provenance、同名或时间接近建立关联。原登记、可核采用回执、当前选用状态及当前clip使用分开呈现；会话/Production仅返回已核ID元数据，不复制私有正文、Prompt或执行请求。

定位前先fresh读取同一原Run去向，来源失效清旧关联，再读取原FilmTimeline并核精确usage/take/revision与tick/timebase/rate，选中并seek指定位置。另一处同Take不能代替已删或已改usage；定位不保存、装配、插片或采用。旧局部输入先checkpoint，quota失败保旧片段副本与绑定并围住真正handler；Help暂停、账号代次、工程/分支/路由或较新导航会拒绝晚回。关闭面板本身不使仍获授权的合法定位失效。

恢复分支最终记录22项Go（6顶层/16子例）、1项真实HTTP制作→采用→使用、4325 Web通过/3原skip、类型/构建及API/worker构建。普通页面最终merged-r2为2PASS，约25.9秒，实际核PNG候选、人工采用、同Take两处usage及第二处2秒精确定位，原GET丢响应/人工重读/刷新仍保原ID；3880源/合同/测试及201产物前后无漂移。浏览器全链包含明确采用和组接写入，每批两次真实回环图片供应商请求，商业调用0；只读导航阶段不新增这些业务效果，不能将整个验收写成零写或零供应商调用。

首次merged-r1为1PASS/1FAIL，原因是原Http会短暂重读一次，原故障注入只丢首GET、第二GET已成功而未出现预期错误提示；保失败后仅修夹具连续丢同一Run的两次GET，再核人工第3次GET与刷新第4次GET，未为过例改产品或包。最终证据在上述安全目录的 `validation`；旧schema dump与两个原unknown各waiting_external/attempt1/provider_usage1保留。该分支只停止自有API8908、预览5308、PG55826，容器/volume保留，未操作来源电脑共享主站或其2041目录WIP。本轮没有连接这些地址或运行任何旧命令。

### 主线与剩余关

在 `df4bf8d7` 的语义/逐blob核对中，本分支34个源码/测试路径有12个仍为增量前原blob、21个新增路径缺失、Workbench有较晚主线改动；不是因提交非祖先便判缺失。随后GitHub主线前进至含agent harness实际源码的 `51f20b1e`，共享Workbench须保当前新接线，不能用恢复树整文件回盖；该新主线仍无G5专用 `run_trace_http.go`，本节只同步需求与证据，完整G5代码未由本轮合入。

完整thread/Production导航、公开分享sourceEpoch/outbox派生撤回、共享部署和商业/专业作品质量仍待接或待验。本批是有边界的私有读链，不是G5全目标、另一实体电脑接收或原unknown恢复已完成。

固定来源：`9a7c39e0:docs/handoffs/R-1023-04-conversation-assets-integration.md` 第3–24行是原话与实施范围，第26–38行是清理确认、恢复/旧失败边界，第40–60行是恢复后最终验收、原unknown与Git边界；源码/验证检查点为bf56417e、d7e377ea、4e29c70b及最终9a7c39e0。`git show 9a7c39e0:docs/handoffs/R-1023-04-conversation-assets-integration.md`可读来源原文。本文为有来源的摘要，后续总汇与当前主线定位见[两机需求总汇](R-1021-09-requirements-from-other-computer.md)。

## 2026-10-26 G5 审查与最新主线集成复验

本次工程总审查在独立 `codex/engineering-g5-20261026`，从 `51f20b1e` 正常合入 `origin/codex/conversation-assets-g5-recovery-20261026` 的 `9a7c39e0`。业务源码自动合并；14处中央文档/生成冲突保两方，buglog按持久ID三方合为1247条且无重复，操作来源按字段合并。旧任务目录不整包覆盖当前主线；CodeGraph、R-1026-02有限计划/专业审阅等新主线语义保持。合后Go重新生成OpenAPI及CLI，实际805操作/737路径/2150schema，真实Chi注册805、补充/未注册均0。

本轮审读原actor与workspace/project/branch范围、实际attempt/Sink命令/事件证明、当前Take/clip完整使用集合及最后回复复核，并核浏览器同步session与迟到focus。原结果GET不复制正文或取得新生成/采用权限，unknown只查原ID；登记、历史人工采用、当前selected和真实clip使用保持分别呈现。未发现需要修改G5业务实现的新增确定缺陷。

本轮新验证单列如下，不合并旧报告次数：

- 真实专用PostgreSQL18.6与HTTP：Run trace/权限与来源变更/原node与Production指针/整体行预算/真实候选采用使用/公开合同，7顶层+16子例共23 PASS，0 FAIL/0 SKIP。`go-trace-pg.jsonl`保逐例。
- 五组Web专项：trace/schema/context/render、时间线定位和精剪草稿绑定，65 PASS，0 FAIL/0 SKIP。整仓类型及Vite2729模块构建通过，Go全包编译检查通过；编译检查不是全包业务测试。
- 实际合后构建页面、真实Cookie/API/专用PG两条浏览器链，2 PASS/0 SKIP/0 flaky，21.3秒：原候选→明确采用→两处真实clip使用定位；丢响应→只GET原任务→刷新历史原ID回读。隔离夹具最终2Run/2attempt/2原件/2Take、13命令、2次本地合成图片供应商POST；商业供应商调用0，定位不新增执行或采用。`browser-e2e/report.json`与fixture `summary.json`保原件。
- 合后投影生成/检查：120模块/112需求/831细项/361关系；38历史未关联、26模块及14细项待核保持，不改为完成率。

本机证据均位于本工作树被忽略的 `.local/g5-validation/`。首轮类型检查借到总审查树的新Zod4，原G5合后manifest仍为3.25.76而产生旧`z.record`签名错误；保失败日志，仅在本树忽略目录引用已有3.25.76重验通过，未改总审查树依赖或旧业务源码。命令路径/工具缓冲错误仅为验证操作错误，不当产品缺陷。

自有fixture正常stop文件退出（Go PASS），preview按PID/完整命令行核身份后停止；独立新PG容器 `7a231817ed7c67ecd80a20bb733a3a9cc6ea384ea7ba2d367e345b2daeab68ce` 已stop并回读exited，8908/5308/55884无监听，新卷保留。已有容器、共享服务/数据库和其他工作树不动。此集成交还总审查代理正常合并，未由本子任务push；最终主线与远端交付按总审查交接及Git回读，不当共享部署或专业质量验收。完整thread/Production导航和公开分享来源撤回仍保原待接范围。

## 2026-10-30 原任务打开原会话

G5原会话精确导航（2026-10-30）：当前过程/候选的原任务去向提供“打开原会话”；点击先fresh trace核thread/turn/唯一target，再GET原thread及turns/by-run原Run，逐项核workspace/actor/project/branch/thread/turn/run/target与原轮绑定后打开普通会话并定位原回答。成功前不切旧会话，两次保稿检查阻止本机存储失败丢稿；换账号/范围/路由、关闭后晚回及撤权均拒绝或清私有投影。全链只GET，不创建话题、发送、采用或重派；Production完整导航及公开sourceEpoch/outbox派生撤回仍待后续。

具体本轮验收和交付在[R03固定交接](R-1024-03-unfinished-completion.md#2026-10-30-自主接续开发)，此前2026-10-26仅元数据范围保留为历史。
