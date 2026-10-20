# 原连续性作品持久化复验记录

2026-10-20。沿用 R-1018-09、R-1018-10。最新核对至19:05新加坡时间：有效人物/场景参考4/4，已审阅采用首帧2/6，S3新候选未审阅，S4修复在途；**0视频、0配音、无本轮MP4，完整30秒、仅第三镜重做、两版MP4和最终工程回开尚未通过**。10分钟仍只有既有600秒技术合成证据，本轮没有付费制作10分钟剧情作品。本文记录实际进展与停止条件，不改变普通入口权限或五档。

## 1. 授权、范围与工程身份

用户明确选择「在新持久化验收项目重跑，接受新增模型费用；保留旧三单为待核账」。这允许新项目重新制作，不把新任务冒充旧单重试，也不把旧未知单改成失败、完成或退款。

原句逐字复用：

> 做一部30秒、6镜各5秒的二维手绘漫剧，16:9，只设送货机器人与迷路女孩两个人物、停电老街与家门廊两个场景，讲暴雨中机器人送女孩回家、女孩给它点灯的故事，无旁白与音乐，仅三句对白。

| 对象 | 本轮固定身份 |
| --- | --- |
| 项目 | `e549a5c5-fa59-5d13-bb05-d9898e4c3461` |
| 分支 | `8d1bc591-7d26-556c-8c62-bb951e36f443` |
| 工作室 | `d487c3d1-465f-4e69-9fa9-940e885baf2e` |
| 持久化容器与卷 | `orafo-continuity-reverify-20261020` / `orafo-continuity-reverify-20261020-pg` |
| 数据库 | `orafo_continuity_chain_live`，端口55445 |
| 工作流namespace | `orafo-continuity-chain-live-20261020` |
| 专项工作台 | [打开本轮工程](http://continuity-20261020.localhost:5191/#editor/e549a5c5-fa59-5d13-bb05-d9898e4c3461) |

浏览器使用本轮独有主机名隔离会话。同一主机名下仅换端口不能隔离 `orafo_session` Cookie。环境预检中的127地址是建立时记录，当前操作入口以上表为准。身份凭据、Cookie、供应商配置和完整日志留在私有目录，不放进本文或公开证据。

## 2. 旧证据保全与新环境持久化

旧临时库随容器退出丢失，PGDATA位于tmpfs且没有持久卷。本专项没有可以恢复整个旧工程的dump或最终ZIP。离线封存保留101件文件、80,845,887字节：18/18媒体原件SHA一致、22份成功spool、36份历史回执、15份审阅采用记录；26个旧Run只有25份精确最终响应。文字Run `24851b6c-21ae-4720-8578-7a0ec77c7275` 的最终完整响应缺失，封存状态为 `INCOMPLETE`，没有 `COMPLETE` 标记。

旧三单仍为 `waiting_external`、`pending`、`dispatchAllowed=false`：

| 原Run | 原镜头 | 当前处理 |
| --- | --- | --- |
| `1cbc4519-f4c6-479b-b26c-45c489c6cb58` | S2 | 保留待核账，无旧单重派 |
| `702618ae-2a7c-4910-a65b-f5db6111e0a0` | S3 | 保留待核账，无旧单重派 |
| `54177446-f43d-418d-933f-261ce43af205` | S4 | 保留待核账，无旧单重派 |

新环境在模型调用前进行了真实停启，marker保留；再将实际 `pg_dump` 还原到隔离库 `orafo_continuity_restore_probe`，核对同一marker。卷与容器均有本专项所有权标签，PGDATA位于自有RW named volume内，没有tmpfs。证据见[环境预检](../../evidence/continuity-chain-20261020/environment-preflight.json)。此检查证明本次持久化与备份还原路径，不等于完整备份管理产品已经交付，也不把marker备份当作后来生成的全部业务数据备份。

共享源码中的092迁移在本库应用后被其他工作修改，启动时校验阻断。本专项恢复精确已应用字节，冻结独立迁移目录，将新增表作为独立093向前应用；未篡改数据库记录的SHA、未跳过校验、未回改共享092。记录见[迁移冻结证据](../../evidence/continuity-chain-20261020/migration-freeze.json)。后续本专项启动仍须使用该冻结目录，不能误回当前共享迁移目录。

## 3. 本轮真实计划与参考图

第一份文字Run `308cd9ff-0a2a-4921-b23e-baf215e93d9b` 虽返回成功，但动作目标类型与大纲索引等不合合同，严格结构门禁拒绝继续媒体。经一次明确的UI结构修复，Run `40112249-3cb7-440f-a70f-1fe38cd0b271` 的六镜typed方案、三句对白及控制关系已保存。原文与修复Run分别留证，不把修复称作首稿一次通过。

通用生成约束已补非人角色头脸与躯干区别、空间锚点、五秒短镜的主动作、准备—接触—设备响应—离开、脚底所处平面、动作目标对象类型与大纲镜头索引。随后按真实反例补固定尺度与头身比、手和目标可触及的几何关系、角色自带灯状态、物件固定外观与可见状态标签分开。正式门廊节点先澄清门闭、门外檐下右墙灯和开关、三级台阶、无室内透光；开关直接控制壁灯。这些约束写入本工程的生成规则和正式节点，不是在成片上补画，不改历史Run的冻结输入；约束存在仍需实际媒体证明。

截至参考阶段完整回执快照 `receipts-reference-002`，共有9个新Run：2个文字成功、4个图片成功、3个图片 `failed/not_dispatched`。这三个失败来自工作室档位并发1的派发前限制，不是供应商429，也不是旧三个未知单。保留原失败记录后，明确逐项新建候选取得四张参考，没有自动换ID重派未知任务。

| 参考 | 成功Run | Take / Asset | 原件SHA256 |
| --- | --- | --- | --- |
| 机器人小灯 | `2cfdc8c8-eed8-4084-8943-790666cee51d` | `d5395a34-9748-5614-8531-7d70bbdd7cc2` / `24fd2762-46ae-5ecc-88f6-10c2d2844969` | `ef89ac2c7b3d5a2924a8901bcc1da11ba5d4a2204d389cdb5dd62df64b1bf0a4` |
| 女孩阿芽 | `4d644ffa-9413-4d34-8a93-86e92ab0d099` | `676eacca-2b50-5eeb-9622-7b26bb2091a0` / `b242501c-bfb3-5aa9-a1b0-d10f10f1453b` | `2285e6969ef1c38d1bd277c703976e656d7639494fb8b8566a77dde49d163b2c` |
| 停电老街 | `190756ae-00c2-4f20-a307-2a61f56b4197` | `358bd08f-8ca8-57f1-a18c-9e5ec216ecc0` / `201efa4f-806f-5776-971a-df9676a83468` | `c690ace5a3edcf39bc20933d6d27e5e54c93f3a4a0a9434f1f6dd22f584e092e` |
| 家门廊初版，后因来源改变过期 | `bce11654-d87a-4eaa-b04d-b23b0070b302` | `cb243d24-600e-50e7-a104-5e9809f8b075` / `4b5434d7-87f0-5c27-8f70-8beea9bed7c2` | `3b68117d8da1a6ede1385aaca6e9bb954f85bfad335b3ce52a217cc2183ee315` |
| 家门廊当前版 | `0eb27cc1-9989-467d-855c-9725877829af` | `658e301a-3da8-50ca-ab53-99b3f0da5a54` / `57f93fb2-3312-5087-894f-722669e2aaa9` | `5972e920dd7bcd75a5ba2116292229874b79ed825ea5fe6863f53e40d9759c3a` |

初次四张原图均经实看、正式审阅和GUI明确采用，`receipts-keyframe-001/snapshot-after.json` 保留当时四个Take的 `selected=true`。后来门廊物件描述与状态词改变，旧门廊参考来源过期，有效参考降为3/4；未因旧Take仍selected就绕过freshness。明确新报价后生成、审阅并采用上表当前版，19:05快照已核其 `selected=true`，有效参考恢复4/4。`reference-002` 和 `keyframe-001` 是更早快照，不能用来证明后来参考仍有效。机器人另有独立实看记录 `.local/continuity-chain-20261020/reviews/robot-reference-independent-ef89ac2c.json`。

参考保持的具体标准包括：机器人圆头双蓝眼与胸牌分开、短身和关节不换型；女孩黑短发、黄雨衣、红靴、绿包保持；老街断电无额外角色；门廊木门关闭、外墙灯与其下开关、台阶与门垫关系稳定。参考合格不等于逐镜、运动或跨镜已经合格。

## 4. 首帧、动作与局部修改的验收关

容量机制更新后，真实页面已显示当前档位最多1项。本轮GUI已明确确认第一镜首帧单项340积分，原Run为 `caeb220b-af99-49d1-a8a3-337921b30835`；其余项目没有自动派发。专用worker退出后，以相同持久库、namespace及冻结二进制恢复，原Run从queued进入running，未再POST或换ID，停止原因未证。`receipts-keyframe-001` 的观察时点为2026-10-20 18:06新加坡时间，共10个Run：1 running、6 succeeded、3 failed/not_dispatched。这里不据此宣称已有图片、已扣费结算或通过视觉审阅。

### 4.1 后续真实反例与当前候选

以下更新覆盖上段18:06的在途状态，保留原观察不回写。19:05私有快照 `live/inspection-2026-10-20T11-05-00.518Z.json` 共18个Run：13 succeeded、4 failed/not_dispatched、1 running。4个派发前失败分别为最初3个并发限制及后来1个积分不足，不混入旧3个未知单。

| 镜头 | 真实结果与正式处理 | 当前结论 |
| --- | --- | --- |
| S1初版 | Run `caeb220b-af99-49d1-a8a3-337921b30835` 真图返回，但手臂没有遮住女孩头顶；正式退回，未采用 | 供应商成功不等于画面通过 |
| S1修复 | Run `de4b6389-32fd-43b5-b38a-9b0a1dd5c630`，Take `b70f6bbb-f805-5f77-a1fc-44abe2459e59`，Asset `653bf706-7485-5fa2-9651-74c04aba3364`，SHA `b0cd7d27b99fa7029734d0db97a16dd755e5b1d31de7ce2fce010d25a9da464c`；手臂遮雨和身份经实看后正式审阅采用 | 首帧通过，不能证明移动或跨镜动作 |
| S2初版 | Run `7e65c995-753f-44c0-998c-3af690608e74` 真图将机器人缩成玩偶；正式退回，未采用 | 尺度反例保留 |
| S2修复 | Run `5bf3a871-346f-4747-b155-022538c96bc5`，Take `1ee8aa18-e8a0-5e93-adf9-854b86514222`，Asset `b8e5a596-18bb-564e-97f4-04c519723fb6`，SHA `466616427cee668c98e4391a3e97bda54d0f86e7a49a6ae9a79c0446307c9666`；准备托举、女孩仍站地面的首态已审阅采用 | 玩偶问题改善，数值站立身高1.3倍未精确证实，运动中仍须复核 |
| S3 | Run `7e44f6f9-2b7f-45cf-acce-d0bc7de66a3b`，Take `cc521e04-62fd-5d0c-b9a6-cd0229a11389`，SHA `730f11c3b34f2c959482bc2a294e0aa09961f6b61b3d6602dbf098207518006f`；已返回但未正式审阅、未采用 | 操作方发现脚被裁出画面，待正式决定，不写通过或已退回 |
| S4初版 | Run `deb1101a-689b-48e0-a952-ba07c555d5ce` 真图在手未触键时壁灯提前亮；正式退回，未采用 | 原实际输入审计未发现终态或整段brief泄漏，不能编造根因 |
| S4修复 | Run `9a3944d1-f33d-4d09-af30-1a3bf5acd409`，明确单项新确认 | 19:05为running，未审阅采用 |
| S5、S6 | 本轮尚无已审阅采用的首帧 | 不以旧工程候选替代 |

独立审图建议留在 `.local/continuity-chain-20261020/reviews/shot01-repair-independent-b0cd7d27.json`、`shot02-repair-independent-46661642.json`；独立建议自身没有写正式review/adoption。S4输入追查见同目录 `shot04-provider-input-audit-deb1101a.json`，它只确认观察到的真实输入，不保证模型必然遵守。

### 4.2 后续动作和文件验收条件

| 镜头 | 已保存方案 | 必须由实际画面验证的重点 |
| --- | --- | --- |
| S1 雨里两个影子 | 两人、停电老街；女孩「我家在哪儿呀？」 | 机器人型号、两人比例、手臂遮雨与行走方向 |
| S2 把女孩举上肩 | 两人、停电老街；无对白 | 举起到右肩动作、接触与位置，不能提前完成 |
| S3 到家了 | 两人、家门廊；「谢谢你，替我挡雨。」 | 起始仍在右肩，机器人脚底仍在台阶下街面，女孩下肩上台阶 |
| S4 墙上的开关 | 女孩、家门廊；无对白 | 手先未接触、按开关后壁灯亮、离键；开关和灯须同框可见 |
| S5 末盏灯亮了 | 女孩、家门廊；无对白 | 继承已亮状态与门廊几何，不能再次凭空亮灯 |
| S6 把光还给它 | 两人、家门廊；「你也有家吗？」 | 机器人仍在台阶下、女孩回望与指向；已澄清角色自带头灯状态，不能自行跳变、换灯具或角色 |

本轮点灯动作在 **S4**，不能把旧工程S6动作验收直接套在这里。六个关键帧须逐张核对实际多参考输入、Take/Asset/SHA、source freshness、正式审阅与明确采用，再逐镜固定首帧生成视频。每条在途或未知任务保留原ID，只查询原任务；确认失败则停止本批后项，不能自动等待后换新ID。

完整首版需六段真实视频、同一女孩声线的三句TTS、三条字幕及实际时间线；画面源自带音轨应在时间线静音，不能把供应商原音轨误作配音。MP4需实测30.000秒、1920×1080、H.264/AAC及字幕时序，画面质量与文件结构分别判定。

首版通过后，只允许S3的 `camera.movement` 改为「缓慢同侧横移，保持原首帧、人物动作、行进方向与五秒时长。」。须冻结相同首帧binding、Take、Asset、SHA，证明其他五镜、对白、声音和字幕未变，只替换S3的时间线使用，再验第二版MP4/SRT/ZIP及隔离工程回开。当前上述成片关尚未完成。

## 5. 依赖修订、真实白屏与纠错记录

灯具固定结构描述改为与亮灭状态无关，允许状态改为「灭，灯芯冷蓝暗色无亮点」「亮，灯芯暖黄发光」后，依赖镜头仍保存旧状态。只读资产比较错误调用严格生成编译器，使真实页面白屏。通用修复将只读诊断与生成校验分开，保持旧Take、URL、采用事实和原状态原文，显示精确依赖诊断；旧状态作为禁选旧值保留，必须明确选择新状态，不能按数组位置自动映射。

过期依赖可读取、可定位和可编辑，但新的首帧或视频生成仍被严格阻断；修正状态后也不能跳过已过期参考的重新审阅。此路径已随 `web-v4` 部署并用实际工程CUA核对：旧值未暗换，选择C3生成前拒发。证据为[白屏修复报告](../../evidence/continuity-chain-20261020/dependency-read-crash/verification.json)、[旧状态编辑截图](../../evidence/continuity-chain-20261020/dependency-read-crash/ui-invalid-state-editor.png)和[生成阻断截图](../../evidence/continuity-chain-20261020/dependency-read-crash/ui-generation-blocked.png)。报告文件是代理部署前的验证快照，其 `notPerformed` 不回写；上述实际浏览器操作是后续证据。

重新登录改为真正Radix模态与焦点管理，制作面板及草稿保留，轮询错误与具体操作错误分开，避免后台轮询覆盖401等操作反馈。该修复已同 `web-v4` 部署；[源检查与30项回归](../../evidence/continuity-chain-20261020/auth-reauthentication-fix/verification.json)不当作完整真实登录、焦点回返浏览器矩阵已验。

四个依赖镜头先后进行了4条正式CAS状态迁移。操作方初次仅提交 `properties.filmContinuity`，而真实实体命令对 `properties` 采用整体替换，造成镜长、对白归属等无关属性丢失，总时长暂降至26秒。这是本次操作错误，不能称命令自动合并。随后按原快照的完整properties另发4条CAS恢复，原错误、纠正请求及回执均保留。`reviews/lamp-state-restoration-proof.json` 读回证明全部无关entity properties深等，六镜均5秒、总计30秒，修复过程没有模型请求。私有operator随后补遗漏原属性的拒绝检查。

## 6. 专项测试额度与费用边界

新门廊请求 `acd842ca-a28e-49d8-b6da-39905f4a564e` 因本测试账户仅67积分，在派发前失败，`usageCertainty=not_dispatched`，没有供应商调用，不是未知任务。原失败保留，后续门廊使用明确确认的新请求。

在核对本轮自有持久PG、fixture owner与工作室后，操作方写入24小时有效的10000 developer测试积分，grant `4c882d05-ae65-4bc5-9c7c-c7dc3d80ebbc`。事前intent、SQL摘要和API前后快照分别保存在 `live/bounded-fixture-credit.intent.json`、`live/billing-before-bounded-fixture.json`、`live/billing-after-bounded-fixture.json`。实际回读余额67→10067，原allowance仍67，topup仍0、subscription仍null、paymentReady仍false；档位仍unsubscribed，并发1、每10分钟10次。

这是隔离专项fixture额度，不是现金充值、订单支付、普通会员权益、提价或扩档。它不免除真实供应商费用，后续模型收费沿用户本轮授权和每批实际报价确认；不能把应用内测试积分当作已支付现金或金额硬预算。

## 7. 本轮检查及证据边界

下表是不同范围的检查，**不相加为一个总通过数**。部分回归集合覆盖相同文件，测试通过也不代表真实作品通过。

| 范围 | 已有结果 | 证据与限制 |
| --- | --- | --- |
| 旧证据封存工具 | 5项通过 | `scripts/seal-film-recovery.test.mjs`；实际旧封存仍缺一份完整文字响应，不能标完整恢复 |
| 原Run回执捕获工具 | 8项通过 | `scripts/capture-film-receipts.test.mjs`；原始与canonical回执、分页、attempts、inputs、events和前后快照均保存，不保存Cookie或凭据 |
| 旧启动存储guard | 37项通过、0跳过 | [验证报告](../../evidence/continuity-chain-20261020/legacy-startup-guard/verification.json)、[原始TAP](../../evidence/continuity-chain-20261020/legacy-startup-guard/tests-final.tap)；全部命令与元数据IO为stub，0真实Docker/SQL/namespace/服务/供应商请求，不能称真实旧启动演练 |
| 工作室容量前端 | 3文件41项通过 | 私有 `.local/continuity-chain-20261020/capacity-verification/summary.json`；并集去重、原ID占位、每项前鲜读、缺失/读失败拒新派发、已知失败停止后项 |
| 工作室容量真实PostgreSQL | 3项通过、0跳过 | 独立库 `orafo_continuity_capacity_test`、随机测试schema；未写真实验收项目，原始 `postgres-capacity.log` 在同一私有证据目录 |
| 类型、合同和CLI | 类型检查及对应OpenAPI合同、catalog检查通过 | 以上述容量摘要记录的范围和时点为准；不据此宣称持续变化的共享整仓全通过 |
| 重新登录与轮询反馈 | 4文件30项通过 | [验证记录](../../evidence/continuity-chain-20261020/auth-reauthentication-fix/verification.json)；包含容量回归，与下行组合重复，不相加；真实登录焦点矩阵未全验 |
| 过期依赖读取与严格生成阻断 | 组合84项通过，类型/构建通过 | [白屏记录](../../evidence/continuity-chain-20261020/dependency-read-crash/verification.json)；含auth与capacity回归；真实CUA旧稿可编辑且拒发见截图 |
| 新规划约束 | 3文件84项通过 | 本轮操作方测试记录，针对尺度、可触及关系、自带灯状态等；不是上一行组合的另一批可累加总量，也不代替真实画面 |
| 私有命令operator | 最终7项回归通过 | session.base归一化、会话专用认证及properties整体替换遗漏保护；较早 `operator-auth-fix-validation-20261020.json` 仅记录当时5项，不反写旧摘要 |
| 新脚本默认覆盖 | 50项通过并加入默认test | 即本表封存5、捕获8、guard37的合并执行，不能再计50个新增检查；0真实服务/模型动作 |
| 当前真实页面容量 | 已观察最多1项及第一镜单项确认 | `receipts-keyframe-001` 保存第一镜原Run及4/4采用快照；不能反写早先 `uiAcceptancePassed=false` 的实现阶段摘要 |
| 新环境持久化 | 真实停启marker、dump及隔离还原marker一致 | [环境预检](../../evidence/continuity-chain-20261020/environment-preflight.json)，不代替全部业务数据的终包还原验收 |
| 600秒技术媒体 | 既有真实FFmpeg专项 | [10分钟技术记录](2026-10-18-ten-minute-technical-chain.md)；7个合成源文件复用到120个source身份，非60镜真实生成，不代表创作质量 |

参考阶段原回执 `receipts-reference-002/handoff.json` 的SHA为 `c60a35714a5eddbb07cce7b26bb83c1c18e1d00c7460795bea9be6d47f8ff85d`。首帧在途阶段 `receipts-keyframe-001/handoff.json` 的SHA已独立读回核对为 `a3b9eb187fd6ce05b7cbf6b4ac7916f1f20b6c12a7ed4c775274bc3a5096d3c7`。后者 `captureComplete=true`、`allObservedRunsTerminal=false`、`fullFilmAccepted=false`、`dispatchAllowed=false`；捕获完整不等于任务终态、允许再调模型或作品完成。

随后完整原回执 `receipts-keyframe-003/handoff.json` 为14个Run、11成功/3派发前失败，SHA `99f63e140a3aae882eac6aaf6150412fb45c2906a3556a3262aaee6dc563f2bb`。该捕获早于积分不足、新门廊及S3/S4新任务。19:05的18个Run来自稍后的inspection快照，不冒充这些新增Run的原始回执已经全部封存；后续仍须补完整capture。

## 8. 当前结论与下一次记录条件

已完成新持久化预检、旧证据不完整封存、六镜方案保存；有效参考恢复4/4，首帧已采用2/6。S3新候选未审阅，S4修复在途，视频0、配音0、无新MP4。软件修复、临时误替换及完整属性恢复、专项fixture额度各自留证；旧三单继续待核账。完整30秒/C3及10分钟真实作品均未通过。

接下来只在取得实际结果后前进：六首帧逐张实看审阅；六视频逐镜检查；三句TTS与字幕；首版真实文件；冻结首帧只改S3；第二版及最终ZIP回开。每一关独立保留证据，不从「按钮可点」「节点存在」「已报价」或技术测试替代作品验收。普通成片入口和10分钟真实创作能力均不因本报告升档。
