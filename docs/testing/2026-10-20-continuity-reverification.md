# 原连续性作品持久化复验记录

2026-10-20。沿用 R-1018-09、R-1018-10。最新检查点20:07新加坡时间：有效参考4/4、六张首帧均正式审阅采用6/6，S4点灯视频通过并明确采用，视频通过1/6；S1视频被供应商确认失败、2500冻结退回，原单保留不重派，S5视频在途。三句TTS已真实成功，采用操作进行中，未先记保存完成；离线ASR存在差异，人工听感未验。**无本轮30秒MP4、v1/v2/SRT/ZIP，完整30秒、仅第三镜重做和最终工程回开尚未通过**。10分钟仍只有既有600秒技术合成证据，本轮没有付费制作10分钟剧情作品。本文记录实际进展与停止条件，不改变普通入口权限或五档。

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
| S3初版 | Run `7e44f6f9-2b7f-45cf-acce-d0bc7de66a3b`，Take `cc521e04-62fd-5d0c-b9a6-cd0229a11389`，SHA `730f11c3b34f2c959482bc2a294e0aa09961f6b61b3d6602dbf098207518006f`；双脚被裁出画面，后来已正式退回，未采用 | 拒绝记录在rev6保存，不再停留于19:05的未审阅状态 |
| S3第二候选 | Run `1b071d17-d5af-45ee-918c-0c8f4fba7c1f`，Take `731bb7bd-4bfd-5f80-bff4-2f93576d446a`，Asset `c1583981-e217-5201-9436-0b23e8dd2cba`，SHA `aa4d21d0c8df976b57cb2f6f2b0add236dfa7f5e8e5eead23420da37555c0f44`；仍裁脚，正式退回 | 两次真实失败保留，不改图或补造审阅 |
| S3第三候选 | 完整properties仅framing的CAS澄清后，Run `fdcd2887-deca-42d5-aa29-de54a859bc17`，Take `fbbb736d-4f16-5767-a2a7-a47b976e54bf`，Asset `bfad4ff7-5aec-57ad-a270-93580087ada4`，SHA `aae57f3ddbca4daad6f1f1b014f7d334bd37e211fefeafdb6b49727137921d42`；机器人双脚落台阶下街面、女孩仍在肩上，实看后正式审阅采用 | 功能性完整站位通过；模型未精确遵循35%画面占比，不能声称像素bbox通过 |
| S4初版 | Run `deb1101a-689b-48e0-a952-ba07c555d5ce` 真图在手未触键时壁灯提前亮；正式退回，未采用 | 原实际输入审计未发现终态或整段brief泄漏，不能编造根因 |
| S4修复 | Run `9a3944d1-f33d-4d09-af30-1a3bf5acd409`，Take `3d29dadd-7c88-518e-a589-c2f5d35ea862`，Asset `db2e7c91-b021-5c61-b52f-756bd038a483`，SHA `0c4933a23b91de83a66b85010b2d5d6fd3ab2c1edd8ea9e02c3bab95bf5dc462`；手未接触时灯灭，已正式审阅采用 | 已作为S4固定首帧进入真实视频 |
| S5 | Run `421f5914-0419-410b-ba0d-a303c693b67d`，Take `9554af3e-8b3b-5b98-8be6-0ed4d2c0b701`，Asset `35ec1e97-313a-5c2a-9196-b6c2c66203a8`，SHA `91e9e6beb18a585000441cbd26bedeeceb8aefec218714c14d50bdf229e16172`；手垂、头微低、灯已亮，已正式审阅采用 | 20:06快照核approved与selected；静帧不证明后续动作 |
| S6 | Run `0ec1767c-7c90-4c4f-8d80-ebc1d400952f`，Take `3f816dae-bd81-5291-8873-fd692d8cfac5`，Asset `a52c07c2-434b-5e0c-9e1c-b16a4502b543`，SHA `768d47a0c6af1947acadae1ee56ba9eac71dc8cf79b6726178b2119500040873`；完整全身街面、门垫与亮灯关系，正式审阅采用 | 20:06快照核approved与selected；不以旧工程候选替代 |

独立审图建议留在 `.local/continuity-chain-20261020/reviews/shot01-repair-independent-b0cd7d27.json`、`shot02-repair-independent-46661642.json`；独立建议自身没有写正式review/adoption。S4输入追查见同目录 `shot04-provider-input-audit-deb1101a.json`，它只确认观察到的真实输入，不保证模型必然遵守。

S3与S6的构图澄清分别使用正式CAS `f1903ff5…`、`bd733890…`，保留完整properties，只改framing，要求人物约占35%、下留20%积水街面；该提示用于解决可观察站位，不把数字提示当作模型精确执行保证。S3第三候选的实际审阅见同目录 `root-s3-final-firstframe-review.json`。

### 4.2 第一段真实点灯视频

S4首帧视频Run `12f3620c-6424-4b51-8fa0-9917e8927312`，Take `26697663-0f53-52aa-9341-30ae8285ffe4`，Asset `2e8efb1d-14af-5277-a81c-fa52d79ffa59`，原MP4 SHA `5a4029c1457f0c992be52724e38584e70b20cf6550d864940005c2536c6bacd9`、3,119,540字节、1344×768、5.167秒。原Run明确引用固定首帧binding `febdcbf9-b104-4326-8a01-4ee624d4a031`，source为上表S4首帧Take、Asset与SHA，未以自由16:9请求替代绑定。

操作方实看[25帧密集抽样](../../evidence/continuity-chain-20261020/live/final-independent-qa/S4-dense/S4-contactsheet-25-frames.png)及0.8/2.2/2.4秒原帧：约1.0秒已接触开关，2.2秒灯仍灭，2.4秒暖亮；约3.2秒离手，4.2秒手垂下，灯继续亮。门、台阶、灯罩形状和开关位置保持，未提前亮灯或增员。审阅结论保存于 `reviews/root-s4-video-review.json`，正式CLI `take.select` 命令 `e72d2156-dc3c-4795-98b8-115b6854bba6` 已明确采用，`receipts-media-005` 中视频Take为selected。

该镜按接触—响应—松手因果通过，终态没有明显掌心朝灯姿态这一限制保留；不称逐帧无瑕。原模型音轨尚未获准交付，后续画面时间线仍须静音。本段原文件不是30秒1080p成片。S4当前selected槽是视频，原首帧以固定binding保留，首帧通过数不从当前图片selected数量机械推断。

### 4.3 S1供应商确认失败与S5原单在途

S1原视频Run `18e78e8e-23ab-4631-aad7-b89d0c615095` 为 `failed/confirmed_failed`。沿原供应商ticket `454426345316623` 一次只读GET确认真实 `1026 / content blocked by moderation`，证据见[原任务诊断](../../evidence/continuity-chain-20261020/live/s1-video-terminal-diagnostic.json)。供应商没有说明是文字、首帧像素或其他规则触发，不能归因为具体角色、动作或内容类别，也不能把确认失败称为unknown。

原2500积分冻结已退回，`live/billing-after-s1-video-failure.json` 回读余额15267、在途slot为0；这份账面回读不推定供应商账单费用。原Run、ticket与错误保留，没有改词、换模型或重发。已向用户询问保留动作待复核，或明确改用产品原生静态首帧运镜；20:07尚未得到选择，不能先执行替代方案或把静帧当原动作视频通过。其他不依赖该选择的镜头继续。

S5视频 `6305e103-9d8b-4f96-9622-0864bf1fae34` 已明确确认2500积分，20:06快照为running，继续只查原单；不将受理、原首帧通过或其他视频成功当作S5结果。

### 4.4 三句真实TTS与离线听写边界

三句均使用同一配置 `Cherry / Chinese`，各1积分、合计3积分真实成功；相同配置不证明听感声线完全相同。三句尚不写作全部采用保存完成，20:06快照三个TTS Take均未selected，随后UI选择采用仍在操作中。

| 镜头与原对白 | 原Run / Take | 实际原WAV | 无提示离线ASR |
| --- | --- | --- | --- |
| S1「我家在哪儿呀？」 | `dc0fcac2-19e3-4014-ba9a-dbddbf75166c` / `cd774e1b-1871-5725-b69d-3bb23bde816e` | 1.200秒，SHA `ed1d7cca7497f1a16a013ed66df3d405cc14f1ee3ad534940290756a1e42168c` | 「我家在哪呀」，少了“儿” |
| S3「谢谢你，替我挡雨。」 | `42575fba-9bfd-45c4-9b74-e1be2e25fcd0` / `b535994c-47bf-5da3-8b24-fe1a5889a2e8` | 2.560秒，SHA `59b19d5883e1de6ad59393cf72f5e9217f7c34a6f3dbac39a907a58e781d3725` | 「谢谢你,替我当雨。」，挡/当为同音差异，不能凭ASR断定实际发错音 |
| S6「你也有家吗？」 | `05c94153-aaed-4649-abf4-38bc970ef91d` / `8c6e99d7-3fb4-5de6-804b-a27f1dc034dd` | 1.280秒，SHA `037f3c457f47fdfe8a7dc660e8da0ceb33ba949a36f2da9912d1ead088996ed6` | 「你也有家吗?」，仅标点差异 |

三个原WAV均为24kHz、单声道、16位PCM。离线核对使用既有FFmpeg/whisper.cpp small中文模型，每个原件只执行一次，无prompt/grammar/目标词表，无新增下载、HTTP或供应商请求，原音频和模型SHA保持。记录位于 `.local/continuity-chain-20261020/reviews/tts-offline-asr-2026-10-20T11-59-01-404Z/verification.json` 与 `summary.json`。逐字相同0/3，忽略标点空白后1/3；它不证明三句逐字通过，也不证明人声自然度、情绪、音色一致、口型或人工听感。

### 4.5 后续动作和文件验收条件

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

### 5.1 供应商错误脱敏与v5冻结升级

供应商确认失败的code与有限原因现经脱敏、长度限制后沿既有错误持久化，保留 `confirmed_failed`、`retryable=false` 和原ticket查询语义，不保存原始error或泄露密钥、URL与控制字符。9项专项通过，见[脱敏检查](../../evidence/continuity-chain-20261020/video-failure-diagnostic/verification.json)与[最终v5包](../../evidence/continuity-chain-20261020/video-failure-diagnostic/v5-final-package.json)。这两份为部署前快照，不回写其 `implementedButNotDeployed` 或 `ready_not_started`；后续实际v5升级另由以下回读证明。

中间v4包交付后又被并发构建覆盖了磁盘二进制。保留manifest不等于原二进制完整保留；已停止中间API、该阶段0新生成，随后在新目录冻结v5，今后已交付包不可原目录重建。`live/v5-upgrade-proof.json` 记录实际启用v5后，27个原Run与项目snapshot前后深等，billing除观察时间外深等、当时在途slot0、余额15264，没有重发；freeze SHA `c11de10135cf76f8591dc9f2895631a3268ec94664e45a1206d3a928850ae496`。通用脱敏已部署v5，不伪称旧Run已被重写补入新错误字段。UI“可以重试”字样的窄修仍在进行，20:07尚未部署，不把它当作重发授权。

## 6. 专项测试额度与费用边界

新门廊请求 `acd842ca-a28e-49d8-b6da-39905f4a564e` 因本测试账户仅67积分，在派发前失败，`usageCertainty=not_dispatched`，没有供应商调用，不是未知任务。原失败保留，后续门廊使用明确确认的新请求。

在核对本轮自有持久PG、fixture owner与工作室后，操作方写入24小时有效的10000 developer测试积分，grant `4c882d05-ae65-4bc5-9c7c-c7dc3d80ebbc`。事前intent、SQL摘要和API前后快照分别保存在 `live/bounded-fixture-credit.intent.json`、`live/billing-before-bounded-fixture.json`、`live/billing-after-bounded-fixture.json`。实际回读余额67→10067，原allowance仍67，topup仍0、subscription仍null、paymentReady仍false；档位仍unsubscribed，并发1、每10分钟10次。

这是隔离专项fixture额度，不是现金充值、订单支付、普通会员权益、提价或扩档。它不免除真实供应商费用，后续模型收费沿用户本轮授权和每批实际报价确认；不能把应用内测试积分当作已支付现金或金额硬预算。

后续实际H3报价为每段5秒2500积分，六镜首版加仅C3第二版共七段报价合计17500积分，另有余下首帧与配音。向用户说明后，本隔离fixture再加24小时10000 developer积分，grant `0e9396c5-50bd-41ca-a253-a78ab0911062`，有效期2026-10-20T11:25:10.379467Z至次日同刻，两笔测试grant合计20000。第二笔API前后余额6267→16267，记录在 `live/billing-before-video-fixture-supplement.json`、`live/billing-after-video-fixture-supplement.json`，事前intent与SQL SHA `e879e1662b7ef37e162c8ec9e99c3da0bcfc5168c13707541f6c7099d02c4561` 留存。

API的 `subscriptionCredits` 6200→16200包含developer额度，字段名不能解释为已订阅：`subscription=null`、`tier=unsubscribed`、`topupCredits=0`、`paymentReady=false`仍不变。并发1、每10分钟10次，原S4视频operation slot也未改变；这笔额度没有提并发、释放在途冻结或形成现金支付。17500是七段报价合计，不是七段已经全部生成、结算或验收通过。

## 7. 本轮检查及证据边界

下表是不同范围的检查，**不相加为一个总通过数**。部分回归集合覆盖相同文件，测试通过也不代表真实作品通过。

| 范围 | 已有结果 | 证据与限制 |
| --- | --- | --- |
| 旧证据封存工具 | 5项通过 | `scripts/seal-film-recovery.test.mjs`；实际旧封存仍缺一份完整文字响应，不能标完整恢复 |
| 原Run回执捕获工具 | 8项通过 | `scripts/capture-film-receipts.test.mjs`；原始与canonical回执、分页、attempts、inputs、events和前后快照均保存，不保存Cookie或凭据 |
| 旧启动存储guard | 37项通过、0跳过 | [验证报告](../../evidence/continuity-chain-20261020/legacy-startup-guard/verification.json)、[原始TAP](../../evidence/continuity-chain-20261020/legacy-startup-guard/tests-final.tap)；全部命令与元数据IO为stub，0真实Docker/SQL/namespace/服务/供应商请求，不能称真实旧启动演练 |
| 工作室容量前端 | 3文件41项通过 | 私有 `.local/continuity-chain-20261020/capacity-verification/summary.json`；并集去重、原ID占位、每项前鲜读、缺失/读失败拒新派发、已知失败停止后项 |
| 工作室容量真实PostgreSQL | 3项通过、0跳过 | 独立库 `orafo_continuity_capacity_test`、随机测试schema；未写真实验收项目，原始 `postgres-capacity.log` 在同一私有证据目录 |
| 原首帧复用真实PostgreSQL | 1父与3子组合通过、0跳过 | 私有 `capacity-verification/fixed-frame-regression-2026-10-20T11-39-05-240Z/` 保存jsonl/summary/verification；真实隔离PG、0真实供应商，运镜复用原未selected首帧，构图/起态变化拒旧帧；不与容量3项合计 |
| 类型、合同和CLI | 类型检查及对应OpenAPI合同、catalog检查通过 | 以上述容量摘要记录的范围和时点为准；不据此宣称持续变化的共享整仓全通过 |
| 重新登录与轮询反馈 | 4文件30项通过 | [验证记录](../../evidence/continuity-chain-20261020/auth-reauthentication-fix/verification.json)；包含容量回归，与下行组合重复，不相加；真实登录焦点矩阵未全验 |
| 过期依赖读取与严格生成阻断 | 组合84项通过，类型/构建通过 | [白屏记录](../../evidence/continuity-chain-20261020/dependency-read-crash/verification.json)；含auth与capacity回归；真实CUA旧稿可编辑且拒发见截图 |
| 新规划约束 | 前阶段3文件84项通过；后阶段完整Vitest 137文件2066项通过、1项跳过，studio通过 | 最新 `reviews/review-helper-and-framing-verification-20261020.json` 说明参数在 `&&` 后的studio命令，实际没有缩小Vitest；不冒称另一轮targeted84，不相加，不用测试代替真实画面 |
| 私有命令operator | 最终7项回归通过 | session.base归一化、会话专用认证及properties整体替换遗漏保护；较早 `operator-auth-fix-validation-20261020.json` 仅记录当时5项，不反写旧摘要 |
| 私有审阅准备工具 | 5项通过 | 上述review-helper验证报告；核原SHA、完整properties、原审阅无操作、来源过期拒批准及字节/身份/人已实看门禁，0实际命令或模型请求，不当正式采用 |
| 私有生成fallback工具 | 10项stub检查通过 | [验证记录](../../evidence/continuity-chain-20261020/film-generation-fallback/verification.json)；固定输入与报价二次核对、事前持久化和原ID取回，不当真实收费生成已通过 |
| 供应商失败原因脱敏 | 9项通过 | [最终v5包](../../evidence/continuity-chain-20261020/video-failure-diagnostic/v5-final-package.json)记录6父/3子；一次原ticket GET为只读诊断，无供应商POST，已部署事实另看升级证明 |
| 离线三句ASR | 3次均完成，文本有差异 | 每原件一次、无提示、0供应商请求、原件不变；精确文本0/3、忽略标点空白1/3，不等同人工听感或声线一致通过 |
| 新脚本默认覆盖 | 50项通过并加入默认test | 即本表封存5、捕获8、guard37的合并执行，不能再计50个新增检查；0真实服务/模型动作 |
| 当前真实页面容量 | 已观察最多1项及第一镜单项确认 | `receipts-keyframe-001` 保存第一镜原Run及4/4采用快照；不能反写早先 `uiAcceptancePassed=false` 的实现阶段摘要 |
| 新环境持久化 | 真实停启marker、dump及隔离还原marker一致 | [环境预检](../../evidence/continuity-chain-20261020/environment-preflight.json)，不代替全部业务数据的终包还原验收 |
| 600秒技术媒体 | 既有真实FFmpeg专项 | [10分钟技术记录](2026-10-18-ten-minute-technical-chain.md)；7个合成源文件复用到120个source身份，非60镜真实生成，不代表创作质量 |

上述首帧复用PG专项使用 `orafo_continuity_capacity_test` 随机schema，完成后两个自有schema均清理，真实容器仍运行，生产源码未改。首轮测试误期待JSON明确排除的二进制 `Reference.Data` 导致失败，不能归为生产缺陷；该次原始raw输出未保留，摘要如实保留缺口。改正测试断言后完整1父/3子通过，最终日志SHA `1848270425774af8b55549cbba1cc9835d826ab658e0ac53c6c60a2793863eec`，只断言本地回环1 image/2 video POST，真实供应商调用0；不冒充本轮仅C3真实重做已经完成。

参考阶段原回执 `receipts-reference-002/handoff.json` 的SHA为 `c60a35714a5eddbb07cce7b26bb83c1c18e1d00c7460795bea9be6d47f8ff85d`。首帧在途阶段 `receipts-keyframe-001/handoff.json` 的SHA已独立读回核对为 `a3b9eb187fd6ce05b7cbf6b4ac7916f1f20b6c12a7ed4c775274bc3a5096d3c7`。后者 `captureComplete=true`、`allObservedRunsTerminal=false`、`fullFilmAccepted=false`、`dispatchAllowed=false`；捕获完整不等于任务终态、允许再调模型或作品完成。

随后完整原回执 `receipts-keyframe-003/handoff.json` 为14个Run、11成功/3派发前失败，SHA `99f63e140a3aae882eac6aaf6150412fb45c2906a3556a3262aaee6dc563f2bb`。该捕获早于积分不足、新门廊及S3/S4新任务。19:05的18个Run来自稍后的inspection快照，不冒充这些新增Run的原始回执已经全部封存；后续仍须补完整capture。

`receipts-keyframe-004` 保存18个终态Run（14成功/4 not_dispatched），目录153件、manifest151项，handoff SHA `51d5b8287bdbea69f462a3a05173ce8a28aaec348ab7727bfead09a93807dd6b`。该快照在S4图片采用之前，后来19:23 inspection补核selected=true；不能单靠早期capture证明后续采用。

最新 `receipts-media-005` 于19:34捕获22个Run（17成功/4 not_dispatched/1 image在途），目录185件、manifest183项，handoff SHA `b40883994ee01da77fd20b6988059486b80ce2b0adee385200fef470d978bee5`；含S3第三候选与S4视频selected事实。上述两批manifest所有条目均逐件离线核size/SHA，0不匹配。S5在该capture后返回成功的观察与19:36 inspection另留；不反写capture中的running，不据 `captureComplete=true` 称全部运行终态或作品完成。

`receipts-media-006` 于19:47捕获24个终态Run（19成功/5失败），目录201件、manifest199项，handoff SHA `4478eaa4b6e90b2aad6b323109f362aa3cc7feffbdaa5b293cd52bdb911e9d20`；199项size/SHA逐件离线读回全同。它早于三句TTS和S5视频，5失败包含4个派发前失败与1个S1供应商confirmed_failed，不能统称5个not_dispatched。稍后20:06 inspection为28Run（22成功/5失败/1 video在途）；不得用006冒充该时点全部新增原回执已完整封存。

## 8. 当前结论与下一次记录条件

已完成新持久化预检、旧证据不完整封存、六镜方案保存；至20:07有效参考4/4、首帧审阅采用6/6，S4真实点灯视频通过并明确采用，视频通过1/6。S1确认失败、冻结退回且未重派，原动作与静态替代的用户选择待答；S5视频在途。三句真实TTS成功，采用未先记完成，离线ASR差异与人工听感未验保留；无新30秒MP4/v1/v2/SRT/ZIP。v5升级保留27原Run与snapshot/billing的深等证明，软件修复、临时误替换及完整属性恢复、两笔共20000的专项fixture额度分别留证；旧三单继续待核账。完整30秒/C3及10分钟真实作品均未通过。

接下来只在取得实际结果后前进：六首帧逐张实看审阅；六视频逐镜检查；三句TTS与字幕；首版真实文件；冻结首帧只改S3；第二版及最终ZIP回开。每一关独立保留证据，不从「按钮可点」「节点存在」「已报价」或技术测试替代作品验收。普通成片入口和10分钟真实创作能力均不因本报告升档。

## 9. 2026-10-21续做检查点

以上10月20日各时点的原文保持，后续现状以本节为准。仍沿用 R-1018-09、R-1018-10，没有以局部审阅版本替换完整30秒、仅C3修改或10分钟目标。

### 9.1 当前作品与供应商复核状态

六张首帧均已正式审阅采用，C3–C6四段真实视频已逐段审阅并明确采用，视频通过4/6。三次TTS真实成功，三条caption形式的采用已保存原句及时间；离线ASR差异、人工听感与音色一致性未验的边界保持。无本轮完整30秒/v1/v2/MP4/SRT/ZIP，不把四段采用当作完整成片。

用户已明确选择S1保留原动作，等待供应商复核。当前只有待发送材料 `.local/continuity-chain-20261020/reviews/s1-provider-review-request.txt`，**未提交申诉，没有供应商受理或复核结果回执**；不能写成已经进入供应商复核。原S1仍为确认失败，保留原动作、原Run与ticket，不改词、换模型或重派，也没有采用原生静态运镜替代。

S2首次视频Run `30624dce-aede-4721-a404-23e1bb711279`、原ticket `454470726246656` 也返回1026内容审核失败，`failed/confirmed_failed`，`usageCertainty=unreported`。两单触发项均不明，应用冻结退回不当供应商现金退款；S1选择不扩成S2或其他任务的重发授权。旧工程三个unknown继续待核账，不因新失败或局部媒体通过改判。

| 已采用视频 | 原Run / Take / Asset | 原件SHA256与实看结论 |
| --- | --- | --- |
| C3到家 | `5e4d5c10-ad51-4a2d-b9c7-871199625229` / `42424caf-6915-5e3b-b191-f92e642a2ad3` / `85dcc892-a67b-5b00-8a93-12b68eb235b8` | `cd6a93985b913c064e63a40cd424273fdddc668be3ae4a4f37929a1bc2589a6b`；女孩从肩上落到街面，再上台阶到平台回望；机器人留台阶下，壁灯保持灭，造型和门廊锚点保持 |
| C4点灯 | `12f3620c-6424-4b51-8fa0-9917e8927312` / `26697663-0f53-52aa-9341-30ae8285ffe4` / `2e8efb1d-14af-5277-a81c-fa52d79ffa59` | `5a4029c1457f0c992be52724e38584e70b20cf6550d864940005c2536c6bacd9`；接触仍灭、随后亮灯、离手持续亮，保留掌心朝灯终态不明显的限制 |
| C5遮光 | `6305e103-9d8b-4f96-9622-0864bf1fae34` / `3d54b74b-04c3-5da3-8c7e-bea40c155a78` / `f8465223-653b-5d5d-b903-244923efd3a7` | `a0846629889ca2eafc820ded342ad0aa6431f1bc4b8eb67516268dd4741ef12b`；从手垂头低到抬手遮光，壁灯持续亮，人物与门廊相对位置保持 |
| C6回望 | `c38d3532-72aa-47cc-8b7f-dd7e69b3353f` / `139285aa-cba9-53f4-8b6d-9cd621c66cd8` / `68fa83ef-419c-5c12-9344-12ab65d504e7` | `07ab00e5dc55ad816360ffe4eade0ec0020977e69241e96db219f93a15d75463`；机器人转头、女孩抬臂指向它，机器人双脚仍在街面，墙灯暖亮、机器人眼与头灯冷蓝保持 |

新增逐段实看记录为 `reviews/root-s3-v1-video-review.json`、`root-s5-video-review.json`、`root-s6-video-review.json`，均引用各25帧抽样；四个视频Take在最新封存快照中selected=true。抽样不能证明每一中间帧无瑕、精确数值身高比例或解剖手别。原模型音轨继续排除交付，仍需在实际审阅版本时间线核静音，不从候选采用推断已经正确混音。

### 9.2 S5沿原任务取回，没有重新生成

S5曾是 `waiting_input/accepted_pending`，原ticket `454430318297404` 一次只读GET确认供应商已成功。沿正式控制端点，仅向同一原Run `/inputs` 提交一次稳定message `77a203dd-a6a0-4142-8922-d4185b1a50ce`；事前intent已落盘，核对原工程/分支/目标、accepted_pending attempt、ticket、step与planRevision。后端按原请求与原票据GET、下载、探测和登记，没有新建Run或供应商生成POST，也没有手动插入素材。

路径说明见[原票据取回核查](../../evidence/continuity-chain-20261020/live/s5-original-retrieval-path-review.json)，其部署前说明不冒充实际执行；正式请求、receipt与回读在 `.local/continuity-chain-20261020/S5-original-retrieval-prepared/`。第二次仅GET看到原input已applied且原Run成功，未重复提交。这里的“继续取回”不等于新生成，也不允许把未知结果换ID重派。

### 9.3 三句原caption已保存，听感结论仍留空

封存快照中三条caption仍是原句：

| Caption | 原句 | 30秒原时间线范围 |
| --- | --- | --- |
| `0744468b-eceb-5b9d-8067-738af29144c5` | 我家在哪儿呀？ | 0.000–1.200秒 |
| `3ee6556c-2fbe-55ec-bf6c-16a76364640a` | 谢谢你，替我挡雨。 | 10.000–12.560秒 |
| `a87574c3-e4d8-5815-92f2-c2773c2bf561` | 你也有家吗？ | 25.000–26.280秒 |

它们没有按ASR输出删“儿”或把“挡”换成“当”。caption采用保存、WAV原件成功、音频时间线使用、人工听感和最终字幕文件导出是不同事实；本节不把caption保存升级为三句逐字听感、声音入片或SRT已经交付。原离线ASR每原件仅一次、无提示、0供应商调用的证据保持。

### 9.4 web-v6与独立20秒审阅版本的边界

web-v6已通过HTTP核对实际部署，失败提示不再无条件诱导重试、未知仅核原ID；[53项源检查](../../evidence/continuity-chain-20261020/video-failure-presentation/verification.json)、类型与构建通过仍是部署前证据。CUA后续失联，**未视觉复验实际新文案或登录交互**，不能把HTTP返回静态资源当浏览器验收。

当前另行准备C3–C6独立20秒产品审阅版本，用于核四段顺序、原视频静音、实际声音与字幕位置。它不当完整30秒v1，不做只改C3的第二版基线，也不覆盖S1/S2失败。独立分支暴露canonical身份重映射问题，修复仍在进行，尚未取得本轮修复通过或实际20秒导出证据。不能以手工拼片、伪装成功或改原工程身份绕过该问题。

### 9.5 最新封存与当前停止条件

`receipts-media-007` 于2026-10-20 23:24新加坡时间捕获31个全终态Run：25成功、6失败，其中4个not_dispatched、2个视频confirmed_failed，无新unknown。manifest255项、目录257件，全部逐件size/SHA离线读回一致，handoff SHA `a0ffb224f2a27e54c51a091453eee3ba47889ad642c88f712cda45fd003be288`。快照已核C3–C6四视频selected与三句原caption保存。捕获完整仍不等于整片通过，旧三unknown另账保留。

当前继续处理独立20秒版本的分支重映射与产品导出；完整30秒仍缺S1/S2通过，S1用户选择等待但无已提交复核回执。仅C3修改、30秒两版文件、SRT/ZIP与整工程回开均未通过。10分钟仍只保留既有600秒合成技术链，未验真实创作质量，专项不放开普通生成、采用或交付权限。

### 9.6 00:27业务数据恢复检查点

旧前台API、worker和web后来均已消失，原因与停止者未确证；上述web-v6 HTTP部署事实不表示此时web仍在线。原PostgreSQL容器ID和named volume仍运行。核定31个Run均终态、0活跃后，仅沿原v5冻结launcher恢复API，没有重派任务；00:26新加坡时间读取的完整snapshot与007的snapshot-after深等。

随后在 `.local/continuity-chain-20261020/live/checkpoint-2026-10-20T16-27-39-834Z/verification.json` 留下真实 `pg_dump` 和新隔离数据库restore probe：dump为1,547,559字节，SHA `8d3624b27468786cdc9fbe244fba0fd10ff773c1cf6f42bfd0eb82ac3f8f638a`。原库检查前后与还原库均31Run、0活跃、相同marker和行指纹 `494aaa0502b38dcc2fed0bbe7a576f07`，23份媒体SHA核对一致，原库0写入、0生成POST。这次验证覆盖当前真实业务Run与媒体，区别于早期仅marker的预检；**不是旧tmpfs临时库恢复**，也不等于产品备份管理或最终工程ZIP回开已经交付。

当时余额7789，日切allowance增加25；不能把当前余额的全部变化归因于两笔developer grant或推算成供应商现金费用。恢复API和检查点不代替worker/web恢复、分支修复、20秒审阅文件或完整30秒验收，后续仍须逐项实证。

### 9.7 01:20最终检查点：分支与原首帧复用

以下为2026-10-21 01:20新加坡时间的最新结论；9.1–9.6保留较早时点，不把后来结果反写成当时已经完成。目标仍为原完整30秒、只改第三镜和10分钟；本次取得的是**C3–C6独立20秒两版局部复验**，没有以局部作品替换原目标。

v6 API/worker恢复在原持久PG与namespace，升级前后完整snapshot及31个原Run深等，0重发。正式fork暴露两层问题：后端遗漏`filmStageSource`中的typed实体引用；前端按新relation UUID顺序编译历史参考，误把原已审首帧标过期。后端仅重映射分支逻辑entity/scene/actor引用，原始source、asset、Run身份及旧分支不改；5个顶层检查是4个真实PG加1个纯检查，不是5个PG。四组实际snapshot调用真实TS canonical comparator共19断言，原3项TS测试另有记录，不能相加成业务验收数。

前端仅在历史候选比较时按原`referenceAssetIds`顺序、逐项SHA及相同关联owner重建参考；只允许完整固定角色声明块调序，正文、参考编号、构图、起态等仍逐字核。新生成保持当前顺序，不重写旧prompt/proof；完整canonical source、图片identity及正式review仍共同守门。6文件89项、类型/构建通过，含缺proof/digest、错owner/SHA、引用缺失/重复、同SHA跨owner歧义、撤销审阅/关联/设计等反例，不与前述PG和旧回归重叠相加。

真实fork C3再以保存的GET和一次fresh读取走`snapshotToProject → filmProductionItems → requireFilmBatchReady`及正式首帧GET，12项均通过：选中的是视频，原图片虽未selected，仍从confirmed/fixed binding恢复已审首帧。精确frame Take为`58d49a45-1d28-5d8e-a169-824d5bcd6a43`，asset仍`bfad4ff7-5aec-57ad-a270-93580087ada4`、SHA仍`aae57f3ddbca4daad6f1f1b014f7d334bd37e211fefeafdb6b49727137921d42`。该验证1次认证、5次GET，没有Runtime/领域生成或供应商写入；旧BLOCKED反例保留。证据为`evidence/continuity-chain-20261020/film-fork-source/{verification,frontend-retained-order-verification,actual-c3-live-fixed-readiness}.json`。

当前隔离QA运行v6 API58952、worker28772及web-v7；v7实际JS SHA为`5402684b68f9507b852f3f01185ae49b8b12c6e4c47f415978ae9e971465a582`。HTTP资源核对不代替浏览器视觉复验，CUA失联边界保持；本次没有起停共享主服务。

### 9.8 两个独立20秒产品原生审阅版本

两版各通过14条正式commands装配原C3/C4/C5/C6：0/5/10/15秒开始，各5秒，四picture gain为0；仅原C3与C6两条TTS gain为1，对应原句caption在0–2.56秒和15–16.28秒。没有旁白、音乐或原模型视频音轨混入。每版通过原生冻结计划、Render及固定字幕下载，不是离线手工拼片。

| 局部版本 | 正式分支 / Render | 固定计划与实下载文件 |
| --- | --- | --- |
| 20秒v1 | `a922b4d5-42b0-4e7d-bca4-9dbbc8901c2e` / `190e2412-7419-47d1-855a-b6382d468df9` | plan `d314a5bbee1b667327347137527d7a6541a8f6bcb9b02fa6f2187501df075ba9`；MP4 23,185,212B，SHA `31d877f480fbec4384475300c8ba84bce38c4a392e23879b757ad3d062f7b546` |
| 20秒v2 | `1d7ad769-0e32-407f-83db-26d643e322ed` / `af8a1bbb-3796-49e6-b770-77150a07614c` | plan `f4d161ae15777934693ea806be48d69302a60a95ec6c0ebe79d72e07cae2b32a`；MP4 23,480,659B，SHA `2d729bbdf79c480f31b0df3d4da84c90fab39562a50a7c99facaa0b18c267ca8` |

两版实际视频均20.000秒、1920×1080、H264/yuv420p、AAC、25fps、500解码帧；全部PTS从0至19.96、步长40ms，全解码无错误。源模型视频约1344×768、5.167秒，最终1080p来自正式渲染，不能声称模型原生1080p细节。文件及下载证明位于`evidence/continuity-chain-20261020/final-review20-v1/`和`final-review20-v2/`；文档代理已分别读实际文件核大小/SHA，不仅转述回执。

### 9.9 只改C3运镜、一次新任务与原票据取回

先冻结v1，再对原main正式CAS，仅将`properties.filmContinuity.camera.movement`改为“缓慢同侧横移，保持原首帧、人物动作、行进方向与五秒时长。”。`live/c3-v2-movement-operation-001/only-movement-proof.json`核其余实体字段及全takes/bindings/clips/captions深等，该改稿步骤0生成POST。原固定首帧Take/asset/SHA不变，两个fork的物理UUID不同，不拿UUID直接相等代替逻辑映射。

2500积分报价核对后，仅一次Runtime POST创建C3v2 Run`764a5378-e322-4646-af9b-39fbc33c0150`。它先为waiting_input，沿原ticket`454501415104908`，只向同Run提交一次稳定resume message`dffe4149-e173-43c6-b2b9-c6ede0377dd5`后取回成功，没有第二个生成Run或新的供应商生成POST。结果Take`0e1bc573-e3b0-5f6d-a6c6-5da1fc3d4dd1`、asset`cae1e09d-5f3d-5b92-8104-72d0e1f198c2`，原MP4 SHA`9ccf1e9f03e6361cb6e90235637ece817048e05194111355dba6f78622ea94bf`。

root及独立审阅分别核25帧与6张原尺寸关键帧，已正式审阅并明确采用；原肩坐起态、落街面后上台阶、机器人留街面、门廊和灭灯状态保持，同侧轻移可见。T-07小字略漂、未精确逐级踏步、无精确运镜位移/数值头身比证明等限制保留，不称逐帧无瑕或人工听感通过。原C3 v1候选及其审阅仍保留。

### 9.10 两版真实文件比较

`final-review20-v2/v1-v2-comparison.json`为实际已导出文件的离线比较，`programContractPass`、`decodedPixelsOnlyC3`和`inputsUnchanged`均true。它按原C3–C6逻辑身份核四源asset/SHA、两原TTS、四原首帧、saved node及使用时点；v2只有C3视频源和允许的运镜字段改变。C4–6解码SHA完全相同，SSIM均1；C3解码SHA不同、SSIM为0.683381，`reencodingDifferencesOutsideC3`为空。不同源/时序与解码像素仍分别判断，没有用SSIM掩盖源差异。

两版全轨AAC解码为48kHz双声道s16le，各3,842,048B，包含512 sample尾padding，未裁轨；整段PCM逐字节相同，SHA均`7da49bf1d69d19c1511ba4b5e5612a28ef4fe0c53898365153d2b76a26e4e71c`。两份固定SRT各113B、逐字节相同，SHA均`fdd25394300f4d88be464a65b3e9fc4d07fd58dd16219f541834b29433f54985`，恰为两原句及时点。该比较不证明口型、音色和主观听感，也不补回未进入局部版本的S1。

私有20秒helper的22项合同测试与两份小尺寸合成拒绝反例是工具自验，不能再算作22项真实成片通过；旧写死30秒/6段的比较脚本未改，也未用于此20秒结果。

### 9.11 工程ZIP仅离线核查通过

v2产品工程ZIP为114,285,386B，SHA`2000cc74b7e3e93bc822933930285b25f1546f53dae94097424e4e70cd104c1b`。`project-zip-verification-proof.json`已核CRC、26份媒体的SHA/size、entities/takes/relations/clips/captions/tracks/referenceBindings七类图对象和资产元数据、credential字段扫描，原包未改，0网络/供应商请求。下载证明另核原Render仍succeeded及导出前后快照范围不变。

未实际import，不恢复原Render/Runtime jobs；离线归档核对不冒充工程回开、全库还原或完整30秒最终交付。ZIP核查工具本身不负责20秒时长或v1/v2差异，这两项分别引用9.8/9.10的真实媒体证据。

### 9.12 最终原回执与持久化检查点

`receipts-media-008`于01:19新加坡时间保存32个全终态Run：26成功、6失败（4派发前失败、2供应商confirmed_failed）。**manifest263项、目录265文件**，文档代理逐项核size/SHA，0差异；handoff SHA为`8b7e318b4bdd90babeab2e5071a074e2eac1dd2f0f007fab9b958baf7f7e4b57`。本库0待核不覆盖旧临时工程三unknown的另账状态，也不把captureComplete当fullFilmAccepted或dispatchAllowed。

01:20最终`live/checkpoint-2026-10-20T17-20-02-130Z/verification.json`记录真实业务pg_dump和独立新数据库实际restore：dump为2,336,658B，SHA`a9c31a14959e6aa857fc6ca04400bf8348b54be68a5c32ac6d72d047e5211777`；原库检查前后与还原库均32Run、0活跃、相同marker及行指纹`44e9edfc2de56c43e02c8ccd4e4338e1`，26本机媒体SHA全部同，原库0写、0新生成。不是旧tmpfs恢复，也不是ZIP实际导入。最终应用余额5289、free档并发1；两笔developer fixture、日切allowance与实际应用结算分别留证，不推算为现金充值、订阅或供应商发票。

本次在C3–C6的20秒局部版本内完成真实两版与仅C3变化的文件复验；**完整30秒仍缺S1/S2视频通过，10分钟真实创作质量未过，普通闸门不升档**。S1保留原动作等待复核的用户决定不变，尚未提交申诉/无受理，S1/S2原票据1026失败不改词、换模型或重发；旧三unknown继续待核账。仍需完整30秒、主观视听质量、真正工程import/回开及真实10分钟目标各自独立验收。

### 9.13 隔离提交视图与既有来源校正

提交候选以原HEAD加本任务局部改动构造，不使用共享工作区混合生成的脑图文件。严格构建发现HEAD本来已有三处断锚；本任务D-PROD-174由本轮真实记录校正，其余D-CNL-024、D-MDV-005独立记录最小来源校正，不导入其他会话未提交实现，不改它们的功能、五档或权限，也不新建需求编号。

D-CNL-024仅定位到HEAD既有费用/用量等义表行。D-MDV-005定位到HEAD README的“全文/代码复制”整段高层现状，同时明确补上：该来源不能证明并发迟到回执条件已验收，完成标准不等于全部已通过；首版检查仅保留其历史范围。本次没有新增或复验R38实现，没有补造规范表行、删除细项或放宽生成器校验。四份投影从此隔离来源集合重新生成；文档机械检查不作为真实媒体、用户视觉认可或普通能力升档的证据。

## 10. 2026-10-29接续：原工程包实际回开

本轮用户“继续”，按[固定交接](../handoffs/R-1018-09-continuity-and-ten-minute.md)接续R-1018-09/10。10月21日的未import是当时事实；现在这份原v2 ZIP经唯一operation首次POST201，建立新项目898e52da-95dc-5db9-ac71-e6ca8e9f6c73/分支7a876360-2e85-5f8c-9199-626d63d18a06，正式GET刷新完整snapshot相同。26媒体经产品GET核大小/SHA，169项typed身份映射、人物/场景/起止状态/动作fixture及4画面+2声音+2字幕保持；六首帧binding回到proposed，不伪造当前批准或复活旧Run。

再次原生GET导出120,261,551B ZIP，SHA15d315350405c4f3455e77eb69a724b2a46095d3f18ac212d5db16aad5ada68c；CRC、26媒体和包内图与fresh GET全同。新PG只有1工程/1导入，Run/attempt/hold/admit/order/media_export均0；旧原卷未启动，原备份仍原SHA，本轮没有模型或供应商调用。离线导入图比较0差异/七项测试与HTTP/DB证据分列，不把私有helper当普通产品质检。

本机证据位于新独立工作树的.local/continuity-reopen-20261029/：import-intent/receipt/after/source、imported-media-byte-proof、import-graph-verification-002及reexport-download-proof/verification；不随Git传送。CUA导航/Runtime.evaluate超时，未取得实页或主观视听证据。十分钟分段的当前状态、四类实际首派入口与同原意图未发送恢复已经补齐；相关13文件258项中257通过、0失败、1原历史回执缺失按条件跳过；其中实际film-run首派74/74、原长段35/35、journal40/40，TypeScript及独审通过。完整30秒仍缺C1/C2新可信结果，未查今日上游，不自动改动作/词/模型或重派；旧unknown和真实10分钟边界保持。

### 10.1 长片当前状态、异步首派与父意图冻结

已应用段核当前typed起终态、动作主体/目标/手/阶段、站位姿态持物、方向跳时、实际关联及镜长，不能只信旧plan或对白。camera framing/movement与展示摘要不作下一段状态，仍由原图像/视频新鲜度判断。数组关联按集合核，不因无创作意义的关系顺序误拦。

继续、明确截断后新方案、格式修复和派发前重建四入口，均在能力读取、原回执GET、journal锁与同子认领等待之后，紧邻实际createRun同步重核。明确0调用的新prepared意图可保存localNotDispatched；恢复先持久清许可，再核同Run/goal/range/来源。响应丢失后无许可，只GET原任务；不能由旧prepared、unknown或404推断未发送。

独审发现父source/goal/range/shotIds在claim等待中变化仍可进入实际调用，原15变体中11个产品错误调用得到证实；另两处夹具修正与已有成功拦截分别保历史，不混算成漏洞。最终父输入在原GET前深拷贝，prepare锁内先核同份才存子replacementParent，claim后最终同步再核；父正常状态/时间/替代链接更新仍允许。父source与child.source不要求相等，合法camera-only三路正控通过。旧子无新父快照时仅清本地许可后原GET，不猜快照。

相关13文件258项中257通过、0失败、1原历史回执缺失按条件跳过；其中实际film-run首派74/74、原长段35/35、journal40/40，TypeScript及独审通过。这258项包含上述子集，不能叠加计数；七项私有导入图工具测试另列。唯一skip为缺evidence/continuity-chain-20261018/live/pre-dispatch-memory-failure.json的旧可选回执例，通用派发前合同35/35通过。新最终verification SHA050150a4f3792b2c2d56771f971cfa098888e60535a7203a0765a241f14677c8；较早197/217轮结果保留为历史，不当最终组合。

源码C=d84cf16731d726c31b4cae55f4b423113931a5bf，本轮后续文档D与主线交付按固定交接记录。新工作树的当前客户端守卫和隔离API回开不当服务端多端事务冻结、共享页面部署、付费质量或用户认可。
