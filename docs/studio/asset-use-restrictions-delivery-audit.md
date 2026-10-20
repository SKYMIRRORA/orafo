# 素材使用声明与固定交付链：只读审计

审计日期：2026-09-21。范围为当前源码的 `deliveryPreflight → freeze → review → seal → download / provided`，以及确定交付依赖所必需的导出来源。本文是实施提案，**没有修改产品、迁移或 registry，没有请求生产接口、创建项目、运行渲染或模型，也没有执行测试**。测试结论只列出已有测试源码覆盖，不能当作本轮运行结果。

主规格 PF18.4 明确要求“保存用户提供的用途限制、来源证明和期限，交付时检查显式限制”（主规格第 3032 行）；PX18 的跨项目使用位置不等于该交付检查已经实现。素材声明、品牌与整理字段的完整 gap 由 [另一份只读审计](asset-use-restrictions-gap.md) 负责，本文聚焦真实文件依赖和事务边界。Root 本轮已裁决：新 freeze / seal / 提供下载重查当前条件；历史 manifest 不改；provided 保留事实并另记检查；旧扁平 PNG 仅检查直接 Asset 且明示构成未核验；显式禁止 / 过期须有权者针对当前声明修订及本 delivery 的专门例外，普通风险确认不得放行。以下按该裁决收敛，最终字段与接口仍由 Root 统一。

## 1. 结论与优先缺口

当前交付链能够固定实际文件、简报、指定审核决定和可重复下载的包；**尚无把用户限制绑定到这些文件实际来源的检查**。不能用“有 SHA”“本轮已批准”或素材整理的 `purpose` 宣称已获得某种用途许可。

| 优先级 | 已确认缺口 | 后果与最小修复方向 |
| --- | --- | --- |
| P1 | `deliveryPreflight`、freeze、seal、download、provide 均不读取结构化素材用途声明 | 增加独立、版本化的用户声明与同一服务端 evaluator；所有新动作分别核验，不能只加前端警告 |
| P1 | MP4 只保存固定 render ID、输出 Asset 与 report；未固定完整、带原件 SHA / 大小 / 来源层级的交付依赖凭据 | 从该次 `media_exports.snapshot` 编译依赖，按实际输出类别固定 manifest；禁止用当前采用 Take 或当前项目图替代 |
| P1 | 设计画板与图像编辑输出 PNG 走普通 upload，无冻结 layer / recipe 来源凭据 | 旧封面不能可靠还原来源；标记 lineage 未覆盖。新输出须登记完整、服务端核验过的来源快照，不能从当前 layers 倒推 |
| P1 | 期限变化不需要资源 revision 变化；文件准备与写事务 / HTTP 发包之间可能经过很长时间 | CAS 之外必须使用服务端当前时间，在最终提交或开始下载前重查期限；客户端旧 `ready` 不作准入依据 |
| P2 | 源工程依赖集合、成片消费输入、生成参考依赖不是同一集合 | 分类别计算；缺边、未知派生来源、扫描超限必须输出 coverage，不能静默删去后显示全部通过 |
| P2 | 已封包历史、当前可再次下载、人工“已实际提供”混成一个合规状态会产生错误 | 保留历史检查快照和原 manifest；另返回当前检查。过去的事实记录与未来是否允许提供分别表达 |

本片的可靠范围应是“按已声明规则检查已知、冻结的依赖”。没有用户声明不能推导无限许可；保存证明的字节和 SHA 只证明文件身份，不证明其真实性或适用性。自然语言未映射成可执行条件的部分继续显示“待人工核对”，不借模型自动转为已确认事实。

## 2. 当前链路、数据与守卫

### 2.1 持久身份

`022_delivery_revisions.sql` 定义：

- `delivery_drafts`：每 project / branch 唯一，保存 Brief ID、revision、原文结构与 bindings，自身 revision。
- `delivery_revisions`：每 project / branch 的递增 ordinal，固定 draft / Brief / project 修订、files、review round、操作者。没有后续编辑交付文件的命令。
- `delivery_packages`：每 DeliveryRevision 最多一包，保存 manifest JSON 原字符串与 SHA。下载时重建外层 ZIP，并非 seal 时持久保存外层 ZIP 文件。
- `media_exports`：保存一次正式 / 预演导出的完整 snapshot、options、输出 Asset、report 与状态。render 请求 ID 与 snapshot + options hash 幂等。

### 2.2 实际入口和判断

| 阶段 | 当前服务端行为 | 当前 CAS / 幂等及限制 |
| --- | --- | --- |
| 保存绑定 | `delivery.saveDraft`，`data/delivery.go:458`。video / subtitles / source-project 必须 renderId；cover 只选 Asset；notes 固定正文。语言由人填写 | 新 draft expected 0；已有 draft 和 Brief revision CAS；Brief 改版需显式 rebase |
| 预检 | GET delivery，`DeliveryContext:374` 使用只读 Repeatable Read；`deliveryPreflight:192` 检查 Brief、格式、数量、实际参数、当前指定审核人、固定字幕来源等 | GET 不写领域事实；没有权利声明 revision、用途上下文 digest 或期限结论。预检不是后续执行许可 |
| 文件准备 | POST freeze 先 `DeliveryReplay`；否则 `DeliveryPreparation`、`verifyDeliveryFiles`，创建 SRT / notes / source ZIP 的 staging | 物理 Resolve + SHA / size；会物化本地缓存或对象存储 staging。此时不产生 DeliveryRevision，但不是绝无存储写入 |
| 冻结 | `freezeDelivery:502` 在 Execute 内锁项目，CAS project / draft / Brief，重新执行预检，并比对仅服务端可传入的 prepared proof | 原子写辅助 Asset、固定 DeliveryRevision、ReviewRound、指定审核人和命令回执。HTTP staging 旧结果不能越过事务内身份重算 |
| 审核 | `review.decide` 作用于本固定 round | 只允许当前有效指定审核人；审核文件质量的批准不能自动成为素材使用授权 |
| 封包 | `sealDelivery:590`，CAS DeliveryRevision / ReviewRound，要求 approved、全部 required reviewer 当前有效且批准；核对每文件物理 proof 与数据库 SHA / size | 固定 schemaVersion 1 manifest，`distribution=workspace-internal-download`。同 DeliveryRevision 另起包 ID 返回 already_packaged；同 command ID 回放原结果 |
| 下载 | GET `delivery/{id}/download`，HTTP `delivery.go:235` | 验 project / branch 访问，固定 manifest SHA，再 Resolve / hash 全部文件，建临时 ZIP，固定顺序/时间戳，最后 `ServeContent`。没有用途 / 期限终检，也不产生 provided 事实 |
| 已提供 | POST lifecycle/provide，HTTP `project_lifecycle.go:48`；`manageLifecycle:190` | 私有文件 proof；project CAS、tracked branch、当前 work digest、当前固定包 ID + manifest SHA、Brief / draft 基线、人工接收方/方式/含时区实际时间/证据与确认。只记录已经发生的事实，不发文件/消息，不确认接收 |
| 更正事实 | `project.lifecycle.correctProvision`，`project_lifecycle_commands.go:247` | 追加 correction / void，锁原事件，拒绝已有后继，保留原包身份与事件链；不原地改历史 |

固定审核的 `round.snapshot` 是 freeze 时的当前完整作品图，再附 `deliveryTarget.files`（`delivery.go:567`）。**它不必等于某个较早 render 的输入 snapshot**。交付依赖必须沿每个 file 的 render ID 取旧 render 来源，不能为了方便只扫 round.snapshot。

### 2.3 共同事务与恢复

`Store.Execute`（`commands.go:30`）使用普通 `Pool.Begin`，显式 `projects ... FOR UPDATE`，验证 branch，锁并重查当前 membership；不是全局 Serializable。项目内命令共用聚合锁。`x.load(..., expected=true)` 比较客户端 expected revision 并严格检查 branch。提交统一增加 project / branch revision，写 changes、domain event、outbox、command result 后 commit。

命令幂等 fingerprint 包含完整语义 envelope，只排除可续期 `EditLeases`。相同 ID 不同内容拒绝；已提交的相同请求返回原结果，且在归档新写阻挡之前处理回放。当前角色仍须有写权才能重试 POST；已有回执的 GET 则可在 viewer / reviewer 权限下读取，404 表示未知而不是“从未提交”。freeze / seal 不能通用 undo；生命周期事实也不能用通用 undo 擦除。

以上是很好的接入边界：新增规则要在业务事务里重算，同时保留原幂等回执顺序。限制收紧或过期后，读取 / 回放已经成功的 freeze / seal / provide 回执仍应如实返回其历史成功；**回执成功不得被当作新的下载准入**。首次未提交成功的重试必须重新检查当前条件。

## 3. 到底检查哪些依赖

### 3.1 输出类别必须分开

| 输出 | 可用来源 | 正确集合与不能声称的内容 |
| --- | --- | --- |
| 正式 MP4 | 精确 `media_exports` 的 immutable snapshot + options + report + output Asset | 冻结 Clip → 同 snapshot Take → Asset；保存 Clip/Take/track/timeline、节目与源范围、速率、SHA/size。不能按今天 selected Take 重解 |
| SRT | 同一个已绑定 video render 的 frozen captions | 固定 cue 正文/范围；有明确 source anchor 的 cue 才能沿原 transcript/usage/asset 身份核验来源。手写 cue 没有依据时明确手写，不虚构原媒体 |
| Cover PNG/JPG | 绑定的精确 Asset 身份 | 至少检查该 Asset 声明。若为派生 PNG，还需要该 PNG 自己的不可变来源关系；当前 entity/layer 不是旧字节的证明 |
| 可编辑源工程 ZIP | `DeliverySourceProject(render.snapshot)` + 实际 `buildArchiveFile` 产物 | 检查包中**实际包含的全部原件**、正文/字体等可识别资源及再分发条件；不能因未出现在成片里就跳过候选/隐藏层原件 |
| Notes TXT/MD | 固定的用户正文 | 不从正文随便解析 AssetID 形成“证明”。有用户显式声明的引用才纳入来源；缺乏来源依据如实标记 |

### 3.2 当前 renderer 的真实能力

`media/render.go` 的 `Validate` / `Render` 从冻结 snapshot 的 Clips 读取固定 Take，再 resolve Asset。report 仅有 ClipIDs / AssetIDs、输出参数和 snapshot revision，没有原件 hash、精确时间映射、完整派生链或 renderer 语义版本。可用 report 交叉验证来源列表，不能单独充当完整凭据。

当前 renderer 会 resolve 所有非 placeholder Clip；轨道 `muted` 控制音频混合，但有视频流的输入仍按实际编译路径叠画面。它不是图层合成 renderer，也不扫描当前 design layers / 当前 ReferenceBinding。最小保守检查集合可命名“本次导出消费的源输入”，包括被 resolve 的固定 Clip 原件，不能把“进入输入”夸成每个像素 / 声音都可见。若要精确排除静音/完全遮挡输入，须由实际编译计划记录采用的媒体分量，不在审计器另猜一套 renderer 语义。

字幕样式使用 `caption_layout.go` 的固定字体目录 / ID，不是普通素材 Asset。若将字体许可纳入声明，需给该类资源独立身份；不能因没有 AssetID 就宣布不存在来源限制。

### 3.3 层、派生来源与历史盲区

`studio/src/editors.tsx:51` 的画板 renderer 跳过 hidden layer，再画文本/图片。输出（142–143）保存图后生成 PNG，并通过普通 upload 注册候选；图像编辑输出（217）同样普通 upload。没有由服务器绑定的 output SHA → frozen layer IDs / source Asset SHA / recipe revision 清单。当前源图之后改变、删层或改采用，无法准确恢复旧 PNG 组成。

`media/workflow.go:155` 用无 provenance 的 RegisterOperationInBranch 注册成片；固定输入留在 media_exports 中。一般 Asset register 的 take provenance 只有 operationId、`source=import_or_provider`、输出 SHA（`assets/service.go:251`）；明确传入的 provider provenance 才进入 metadata。不能仅凭这几个字段把任意扁平文件递归归因到全部参考素材。

最小可靠约束：

1. 新内部派生产物登记 `outputAssetID+SHA+size → sourceManifestDigest+producerVersion`，来源边保存实际冻结 ID / revision / byte identity；服务端核对 scope，不能信任浏览器自报任意“无依赖”。
2. 将直接消费输入、已证明派生输入、用户声明来源分开；仅对规则明确覆盖派生用途的边传播约束，不自作版权推论。
3. 旧 cover / 任意导入派生物没有清单时，仅检查直接 Asset 的已知声明，并明确 `lineage_unknown` / 构成未核验。用户可以补充其明确声明或证明，但这不等于系统验证了历史渲染链。未知保留，不能从今天的 layer 图伪造回填，也不能从缺资料推导违法或可商用。
4. 旧 render 没有 producer version：只在已证实兼容的输入格式和 report 一致时计算已覆盖的固定 Clip 依赖；其余标记 legacy 未覆盖。不要把新编译语义强套所有历史 render。

### 3.4 源工程、分支和跨项目

`delivery_source.go:14` 克隆**旧 render snapshot**，去掉 history / reviews / checkpoints / comments，扫描可编辑 graph 的资产引用与 metadata provenance 闭包，另加入 BrandKit pins 中的原件。候选、设计资料、未进时间线的资源仍可能被带出；源 summary 会如实标“未放入此时间线”。100 MiB 上限或缺依赖时失败，不能删件凑包。该函数适合源工程再分发集合，不适合 MP4 贡献集合。

声明建议沿项目共享 AssetID（与 036 metadata 的项目共享范围一致），不是 branch 自己另造同一个 Asset 的许可。检查使用范围仍固定在 delivery 的 project / branch 与其 render snapshot：同一素材在 A/B 分支可因用途不同得出不同结论。其他分支新增/删除位置不能改写旧交付来源。

同 SHA 的不同 Asset、跨项目复制、普通 ZIP 导入只证明字节相同，**不证明同一用途声明可以跨 scope 继承**。导入可携带历史声明及证明来源，但在新 workspace / project 必须明确适用身份与确认状态。现有 ArchiveSnapshot 把所有分支 delivery records 放入 audit，重新导入不建立活动 DeliveryRevision 或批准；应沿用该历史隔离。不能把当前 workspace impact 的有界分页（不扫描历史）当成全部旧 delivery 的依赖索引。

## 4. 最小可实施的数据合同

不在本任务占迁移。可复用已有 JSON 历史字段保存新增检查快照，但**仍需要真正版本化的用户声明持久资源**；不是在 metadata.purpose 塞自由文本后 string-match。

建议冻结三份不同记录：

1. **AssetUseDeclaration**：project / AssetID / SHA / size、稳定声明 ID 与单调 revision、用户原文、明确适用用途/禁止项、带时区 `validFrom` / `validUntil`、状态、证明说明、填写人/时间。撤销或更正追加新 revision，保留旧值。首片 proof 只接受用户文本 / HTTP(S) 链接，无附件上传能力；禁止自动打开 URL、抓取、OCR、模型推断。将来真实附件另设计其 AssetID/SHA/size / 权限，不能先放一个不可用附件按钮。
2. **DeliveryUseContext**：draft 对应的 Brief ID / revision，以及用户明确确认的目的、渠道、内部查看/下载或提供原件等动作和必要接收范围。Brief Channel/Goal 只能作为可见初值；不能从自然语言自行认定“商业/非商业”。服务端规则需要而未提供的字段返回 incomplete。不得修改旧 manifest 的 `workspace-internal-download` 来伪称外部发布。
3. **DeliveryUseCheck**：检查算法版本、实际依赖 manifest 及 digest、输出 file/render 身份、context digest、逐依赖声明 revision 和当时内容 digest、checkedAt、最早失效时间、coverage、逐项结果与理由。依赖清单保留每处路径，资产去重只用于计数/锁定，不能丢同 Asset 在两个文件里不同用途的明细。

使用 RFC3339 明确时区，将有效区间定义为 `[validFrom, validUntil)`；未声明期限与“无期限许可”是不同状态。初片不自动理解“活动结束”“仅本季”等含糊期限。结果至少区分：已声明规则均满足、显式冲突、已到期/未生效、未声明、待人工核对、依赖覆盖不全、读取失败。`Ready` 必须明确指哪一层；不得用“技术文件齐备”盖过显式用途冲突。哪些未声明场景允许继续内部审核，交给产品裁决，界面不能显示全部用途通过。

### 4.1 来源证明与导入 / 导出投影

推荐维护一个有类型的声明 DTO 与两个明确的导出投影，不把 AssetUseRecord 任意 JSON 丢进 `DeliverySourceProject.scan`。现 collector 会递归识别 `*assetId(s)` 或 `/api/v1/assets/...`，未来 proof 附件若采用这些字段很容易被错误当作品原件打包。即使首片只有文字/HTTP(S)，也应把声明记录整体作为独立类型跳过作品依赖扫描，再显式导出其限制记录。

| 路径 | 首片建议携带什么 | 明确排除什么 |
| --- | --- | --- |
| 完整可编辑项目 ZIP | 与实际导出的 Asset 集合对应的已知声明、修订、原始作用域/字节身份、用户 proof 文本/URL；声明其为来源记录 | 不自动抓取 proof URL，不引入未打包资产或不可访问项目的证明；不把来源批准转成新项目批准 |
| 固定 source-project ZIP | 只投影本次工程包实际包含原件对应的声明与 proof 文本/URL，并冻结“使用了哪些声明”检查结果 | 不带整个 workspace 的证明库；不因证明引用把额外原件/附件加进包；不使用当前作品图替换旧 render 图 |
| 成片固定交付 manifest | 规则身份、检查结论、证明存在/来源身份的必要说明；若没有明确选择提供，不默认附上详细证明正文/URL | 不把审核人可见资料自动当成接收者可见附件；不因引用了证明就对外抓取、公开或发送它 |

固定 render 可能早于声明系统。冻结 source-project 时可由服务端在派生的工程导出投影中加入**当前已知声明的固定副本**，同时明确原 render snapshot digest 与 use-record projection digest 是两个概念；不能偷偷改原 media_exports.snapshot。prepared source proof 应绑定最终投影 digest，事务内重算，避免 ZIP stage 与 freeze 之间声明变化仍混入旧文件。

导入应由同一 schema parser 显式接收声明投影，按真实 import ID 映射将原 AssetID 指到新 AssetID，同时保存来源 AssetID / SHA / scope。proof 文本和 URL 是数据，不能被通用 ID 重写器当图边改写；非 Asset 附件引用首片不支持。图校验只要求映射后的直接资产真实存在，不要求 URL 对应的外部对象存在。

完整工程的 `audit.json` 还包含其他分支与历史 delivery。那些旧 manifest / 检查中的源 ID 属于历史证据，不要求都出现在此次可编辑图的 Assets 中，也不能为了通过图校验删除旧限制。应保留历史命名空间和原 digest，明确不参与活动图边校验；只有本次导出原件对应的活动声明投影才映射成新项目引用。固定 source-project 已排除旧交付/审核大图，继续保持这一分离，避免“补声明”重新引入递归包。

声明的“用户允许”不能经复制自升为本工作区授权；已知限制也不能因 `imported_unconfirmed` 一并丢弃或显示为空白。保留原文与明确禁止/期限的来源提示，对本工作区适用性待有权者确认；其有效性未确定时显示待核对，不能默认无约束。限制是否保持阻挡的精确导入语义由 Root / Prompt 的统一合同裁决。老导入器若不识别新增必需声明段，包 schema / capability 检查应明确拒绝，而非静默丢段后宣称完整导入。

这是首片最小取舍：proof 文本/URL 随**明确的工程资料导出**可移植，成片包默认只带检查所需摘要；真实证明附件、选择性披露和跨项目证明共享后续实现。无需为首片新增 PDF 解析或任何网络抓取。

## 5. 限制变更、CAS 与时间的可靠接入

### 5.1 Preview 与新写操作

预检继续只读 Repeatable Read，返回规范化 dependency/context/policy digest、checkedAt、validUntil、缺口。时间预算、原件数量、闭包深度/环、未知来源类型必须有上限；一旦超限，返回 incomplete，不能拿截断结果准许 freeze。前端倒计时只负责提示，到点撤下旧“可用”结论；最终权威仍在服务器。

freeze 前的耗时 staging 可继续在事务外完成。随后在 Execute 聚合锁内：

1. 验固定项目/分支、draft / Brief / context CAS；读取相应旧 render 与实际生成文件 proof。
2. 重新构建 dependency manifest，并校验请求确认的摘要；摘要来自服务器重算，不信任客户端列表。
3. 锁定所有使用声明的当前 head。声明新建/修改也必须遵守同一聚合/资源锁；**缺声明时只锁不存在的 policy 行不能防并发插入**，应锁已有 Asset 身份或同项目聚合。跨项目 provenance 若允许读取，需固定全局锁顺序，不能先锁项目A又反向锁B制造死锁；第一片可把无法完整锁定的跨项目链明确标未知。
4. 持锁读取权威当前时间（推荐 DB `clock_timestamp()`，不要在排队前用一次 `now()`/客户端时间），执行规则，立即写不可变 check + DeliveryRevision + review。项目锁确保同项目声明改动与 freeze 有确定先后；时间判断以最终准入点为准，不声称跨过期点之后仍永久有效。

声明同内容被改走又改回，revision 仍应增长，旧预览不能因 digest 恰好回到原值绕过 CAS（ABA）。同理用户 context 改回也要确认真实 revision。显式声明修改的 undo 如将来支持，应产生新的声明 revision，不能倒退覆盖历史。

### 5.2 freeze 后、seal 前

seal 读取**固定交付文件与固定依赖**，不要重扫当前时间线替换它们；对比当前 declaration heads / 期限。初片最可靠规则是：相关声明或用途 context 相对送审检查发生变化，返回 `restrictions_changed` 并展示差异，要求明确建立新的检查/送审版本。即使新声明更宽，也不能偷偷把旧审核记录的依据改成新声明。无相关变化才继续原 DeliveryRevision / round CAS 和真实文件 proof。

seal check 可独立保存于新包 manifest，同时保留 freeze check；expiry 到达时即使所有 revisions 不动也应阻止新 seal。内容审批与用途检查分别列出，任何一方通过不覆盖另一方失败。

已提交同 command 的回执恢复不重做已发生动作；新 command 的封包请求必须走当前检查。普通 `/commands` 仍须无法伪造 physical/prepared 证明及 use-check 证明。不能新增一个只在 HTTP handler 起效、通用命令可旁路的校验。

### 5.3 显式例外不是普通风险确认

Root 已明确：显式禁止 / 到期不能靠通用“我知道风险”继续。最小专门例外应绑定当前声明 ID + revision、本次稳定 DeliveryRevision ID（freeze 前即可生成）、dependency digest、use context digest、允许动作和自身期限，保留明确理由、有此权限的批准者及时间；不扩大普通 editor 的权限，也不预设 owner 自动有权改变外部来源事实。

执行端重核例外权限与当前 revision，任一声明更正、context 改变、文件替换、例外撤销或例外期满均失效；不可复用到另一个 delivery / branch / workspace。例外是可追溯的产品决定，不删除原禁止项，不把来源证明改写成“已证实授权”。当前缺信息仅为 unknown，不要求用户为一个系统没有发现的违法结论作例外。具体角色能力、签名与接口由 Root 最终统一。

## 6. 下载、期限与历史文件

### 6.1 最小下载准入顺序

现 download 会先校验全部实际文件，再构建可能很大的 ZIP，最后才发响应。因此只在最初 FixedDelivery GET 时检查期限不够。

建议：固定包读取与临时 ZIP 构建 → **新开的短事务**读取当前权限 / policy head → 在既有 Asset/声明头上取得必要共享锁并重核 scope、当前声明 revision 和用途中止状态 → 构建对该旧包固定 dependency 的当前检查 → DB 当前时间终检 → 确定本次下载准入 → 发响应。不能复用从 ZIP 构建前一直保留的 Repeatable Read 快照来假装读到了最新限制。

需要明确的产品语义是“在本次下载准入时符合当前声明”。若要求 policy 更新与响应开始严格排序，应把短锁保持到已作出 HTTP 响应开始决定，随后释放；不要将数据库锁持有到大文件传输完成。即使如此，也不能承诺网络最后一个字节发送时仍未过期，或召回已经发送的文件。若要求全程到期停止，必须另设计可中断传输及边界，不能顺手宣称已经具备。

每次 Range / 重试下载都必须重新通过同一准入；检查响应和受限下载建议 `private, no-store`，不让 304 / 缓存绕过检查。GET 不自动新增项目 command、DeliveryRevision 或 provided；如将来要持久下载审计，需单独定义事件语义，下载请求/开始/完整传输/接收确认不能混称。

### 6.2 已封包历史不重写

- 已保存 manifest JSON / SHA、固定 files、review decisions、早期 use-check 原样保留；新声明、期满、用户撤销不反向把旧检查改成“当时失败”。
- 当前 GET详情并列展示“当时的检查”与“当前再次操作的检查”。当前阻止下载时仍可在权限允许下查看旧记录和原因；不能静默生成换过文件的新 ZIP。
- 旧包没有 use-check 时记为 `legacy_unchecked`，不批量回填为已通过。允许算只读当前补充检查，但不能写回旧 manifest。若新政策要求同意不同用途，则新 DeliveryRevision，不盗用旧批准。
- 准入通过时下载仍返回相同包字节，不把新的 checkedAt 追加进 ZIP 破坏重复下载确定性。当前检查若需展示，放到独立接口 / 响应元数据。

### 6.3 不能夸成全产品文件防泄露

现原件 `/assets/{id}/file`（`httpapi/server.go:464–490`）依照成员权限读取，缓存 `private,max-age=3600`；当前工程 ZIP/JSON/SRT/VTT、浏览器本地 PNG 下载、render 成功后的直接 Asset URL 也是独立取文件路径。只给固定包增加检查并不能封住这些入口，也无法让已下载的 bytes 失效。

最小片若只承诺“正式交付检查显式限制”，应写清这一范围。若某明确规则连“下载原件/共享源工程/内部查看”也禁止，就必须把相应动作接入统一 evaluator，并区分读页面、预览、原件导出，不能未经设计一刀切关闭全部素材读取。完整 PF18.4 的剩余范围继续登记，不因交付页首片降格。

## 7. provided 是事实，不是权限证书

现 `project.lifecycle.provide` 的 `providedAt` 允许任意非未来、含时区时间，写 `human-record-only`。下载包不自动变为提供，记录提供也没有文件/消息发送。这一事实应保持。

推荐分别保存：

- `recordedAt`：服务器何时保存人工陈述。
- `providedAt`：人所述实际发生时间。
- `deliveryRevisionId + manifestSHA`：当时实际文件身份。
- 当时可用声明记录、期限条件的回溯检查，以及记录时的当前检查；不知道当时有效声明时明确 unknown，不因用户把时间填早就证明合法。

**Root 已裁决的推荐合同**：对“我已经提供过”的真事实，今天已过期不阻止如实留下事件；另外保存本次检查结果/提示、记录者、记录时间和实际时间，不能抹掉事件或把它显示为当前可再次提供。检查只表述与已声明条件的冲突 / unknown，不推导法律结论。现生命周期 `preflight.Ready` 会天然阻塞这类事实，应将未来新增用途检查与技术文件/事实身份条件分开。保留事实状态，与“当前用途条件满足”并列；新外部发送功能若以后实现，应在真正派发前阻止，不靠事后事实登记充当派发闸门。

限制记录若发生更正，历史检查可以显示“后来出现的新证据”，但不能悄悄改写旧检查快照。`correctProvision` 的追加链可复用该思路，原 delivery identity 不变。已提供不代表接收确认，也不代表任何法律真实性判断。

## 8. 可独立落地顺序与验收

### 建议最小贯通片

1. 版本化 Asset 用户声明、来源证明引用和明确时间；保留未知。最初 scope 沿项目 Asset 共享，不按 SHA 全 workspace 自动继承。
2. 新正式 render 的可核验固定 Clip 消费输入 manifest，加上 cover 的直接 Asset 和 source ZIP 实际附件集合。历史派生 PNG 缺来源明确 incomplete；补齐新 PNG 输出来源合同后再宣称 layer 全贯通。
3. 交付草稿显式 UseContext 与预检 → freeze 不可变 check → seal 当前变化/时间检查 → download 临发准入。回执 GET 保留；不得隐式生成/转录/重新渲染。
4. provided 事实与检查并存、历史包新旧对照；按 Root 已定事实语义接入生命周期。其它直接导出入口及未知派生扩展继续列为 PF18.4 缺口。

### 必需测试（本轮仅规划，未运行）

| 类别 | 必需断言 |
| --- | --- |
| 固定身份 | 两 branch 同 entity 先后采用不同 Take，交付旧 render 仍检查旧 Clip Take / SHA / 源范围；当前 graph、旧 round snapshot、同 SHA 不同 Asset 都不能串 |
| 输出差异 | MP4 的未用候选不冒称成片输入；source ZIP 实际携带的候选 / hidden 原件必须受再分发条件检查；缺依赖/100 MiB/闭包超限不得部分放行 |
| 派生层 | 新层输出清单与实际 output SHA 绑定；删/隐藏/改层后旧 PNG 来源不变；旧普通上传 PNG 必须显示未覆盖而非推断当前层 |
| 事务竞态 | 预览后声明改动、ABA、缺声明并发新增、Brief / context变化、staging期间收紧、seal前撤销：最终事务拒绝且无新 round/package/command残留；staging存储清理单独核对 |
| 期限 | 不改 revision 等到 expiresAt；冻结/封包/ZIP准备前后跨期限；恰等期限边界；时区/夏令时明确偏移；未来生效；客户端改时钟不影响服务端判定 |
| HTTP | ZIP准备期间改限制，最后准入拒绝且0包字节；准入后规则修改按定义排序；Range重试、条件请求、缓存不能拿旧通过绕过；已开始传输不可召回的边界明确 |
| 幂等与未知 | 成功后限制过期，GET原回执仍成功且0写；同command同语义回放原结果，新command重新检查；同ID异payload拒绝；丢回包GET404不自动再发 |
| 专门例外 | 普通风险确认不能越过显式禁止/过期；有权者例外仅对应当前声明revision/本delivery/context/dependency，跨版本、跨包、过期、撤销均失效 |
| 历史 | 新声明不改旧 manifest/SHA/文件/审核；允许下载的旧包字节完全相同；旧无check包标legacy；ZIP导入保留历史但无新许可、批准或活动交付 |
| 证明投影 | proof文本/URL不进入作品依赖collector、不自动访问；工程导出/导入保留已知限制与ID映射，成片包不默认暴露证明正文；未支持schema不得静默丢声明 |
| 事实 | 当时有效今天过期、当时未知后来补证、回填过早时间、修改/作废事实：保留原事件，不伪造“当时已核验”；事实记录不发外部消息 |
| 权限 | viewer只能读已有记录；归档项目新写拒绝但历史可读；撤权在终检前拒绝；证明文件不越权泄露、不自动加入源ZIP |

已有测试源码可继续复用：`delivery_test.go` 的固定文件/回放/CAS/跨branch/撤权/字幕同源，`delivery_extended_test.go` 的固定工程图/说明/私有proof，HTTP extended 的真实FFmpeg与旧包字节稳定，以及 receipt 和 lifecycle 测试。新增测试必须覆盖真实存储与事务竞争；不能用“预检返回一条红字”的单元测试替代整条链。

## 9. 主要源码定位

- `backend/internal/data/delivery.go:192,374,434,458,502,590,667`
- `backend/internal/httpapi/delivery.go:81,104,176,195,235`
- `backend/internal/data/commands.go:30,202,988`
- `backend/internal/data/delivery_source.go:14,195`
- `backend/internal/media/render.go:93`（Validate）、`:144`（Render）
- `backend/internal/media/workflow.go:60,155`、`backend/cmd/api/media.go:72,93,103`
- `backend/internal/httpapi/export.go:117`（buildArchiveFile）、`backend/internal/data/archive.go:687`
- `backend/internal/data/project_lifecycle_commands.go:190,247`、`backend/internal/domain/project_lifecycle.go:117`
- `backend/internal/httpapi/project_lifecycle.go:48`、`backend/internal/httpapi/server.go:464`
- `studio/src/editors.tsx:51,142,217`、`backend/internal/assets/service.go:251,372`

行号为本次源码读取得到的导航参考；后续实现移动代码时以函数名为准。本文提出的 evaluator、声明 revision、依赖 manifest 和下载终检均**尚未实现**。
