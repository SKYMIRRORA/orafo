# 固定交付的素材使用检查

2026-09-22。对应 Root 的 `asset-use-restrictions-contract.md`，为后端实现与隔离验证说明，尚未部署或完成本轮 UI 验收。用户声明不等同于许可认证。

## 1. 固定目标与两层检查

`delivery_revisions.use_dependencies/use_context/use_check` 保存送审时的作品来源、用途与检查。既有 manifest、文件、审核和已提交回执不回写。新检查通过 `FixedDelivery.currentUseCheck` 独立返回；有包时 `currentUseAction=download`，未封包时为 `seal`。

来源层精确身份为 requirement、文件角色、Render ID/冻结 snapshot SHA、Asset ID/SHA/size，以及实际 Clip→Take 的位置/修订、轨道、时间线、节目区间、源区间与速率。同一原件出现多个真实路径时保留全部路径，只有读取和锁定记录时去重。使用旧导出自己的输入，不取当前采用、当前 Clip 或送审时的全新作品快照。成片报告存在时逐项比对 clipIds 和 assetIds；缺报告只作有边界的旧来源检查，明确保留 coverage 说明。

封面直接检查精确原件，不倒推扁平 PNG 的旧图层。字幕有可信 anchor 才跟随冻结转录、句段、Take、Asset SHA、时基和范围；手写字幕及字体边界单独说明。Notes 是固定人工文字，不从任意 ID 字串推导依赖。源工程按实际携带的全部原件检查，包含候选；文字证明不扩展作品依赖。

生成 SRT、Notes、source ZIP 的 Asset ID 由 freeze 事务创建。为避免更改已核对的固定来源，seal/download/provided 的**当前检查**另增加 `package_file` 层，读取实际固定文件的 ID、SHA、size 和当前使用记录。没有把新 UUID 填回历史依赖后重算原 digest。

- `dependencyDigest/policyDigest` 对应固定作品来源层。
- `fileDependencyDigest/filePolicyDigest` 对应当前包内生成文件层；`fileDependencyCount/fileAssetCount` 给出真实范围。
- finding 带 `layer=source|package_file`；key 绑定路径、精确 Asset、记录 ID/revision/valuesDigest、规则 code/field。
- `checkDigest` 包含算法、两层 digest、用途 digest 和完整决定账本摘要，不含 checkedAt、倒计时或随时间变化的状态。每次执行独立读取数据库当前时刻。

未登记的生成文件不会取消已经明确针对来源项的 freeze 决定。旧决定也不能匹配新生成文件的条件。后加决定若包含包内文件，会保存并比较整个文件层 digest；任何被检查文件身份或记录修订变化都会使该决定失效。两层都有逐项 finding，不能靠忽略字段获得全局放行。unknown 保持“未登记/未明确”，不被改写成法律许可或违规。

## 2. 原件记录投影与源工程

通用 source collector 跳过整个 typed `assetUseRecords`。收集完真正作品依赖后，只投影所含 Asset 的当前记录。旧 media export snapshot 不动；作品图的 `snapshotSha256` 与记录副本的 `useRecordsDigest` 分开计算。API staging proof 带两种摘要，freeze 事务持项目锁时重新读取并比较，记录在准备后改变会拒绝本次固定。证明只携带文字/URL，不访问链接、不抓 PDF、不引入虚假原件。

完整工程的导入导出、038 eager record 创建、使用记录 CAS/历史及未知头由 Prompt 的独立实现负责。这里不重复制造导入批准；源 ZIP 的 typed 声明按相同导入合同保留。

## 3. 事务、决定与时钟

新草稿保存 `useContext`，`lifecycleBindingsMatch` 同时比较上下文。改变用途须形成新固定版本。`technicalReady` 保留文件/简报的技术准备状态；`ready` 还要求使用条件当前可执行。Preparation 可为待人工核对或专门例外准备字节，但 context_incomplete/unavailable 不能继续。

freeze 在既有项目聚合事务下校验预览 digest、锁定原件记录、核对实际文件并建立审核。写固定行前再次用 `clock_timestamp()` 求值，避免准备期间期限变化。seal 在指定审核与文件校验后再求值。新 UI 必须提交 digest；仅所有相关记录完全未登记时保留旧客户端无 digest 的兼容。

`delivery.useDecision` 为固定版本追加 manual_review/exception；`delivery.revokeUseDecision` 追加撤销事件。freeze 也可原子附带 useDecision，绑定 payload.id。决定保存精确 finding、用途/依赖/政策摘要、动作、操作者及 membership revision。例外需要当前 owner、依据、理由和未来截止；普通人工核对不能覆盖明确冲突或期限。缺少事实和不可读取依赖不可例外。降权后恢复 owner 不复活旧决定；记录同值 ABA 也使旧决定失效。共享通用 undo 守卫由 Prompt 注册。

下载先验证文件 SHA 并生成确定性 ZIP。开始响应前，短事务按项目→当前成员→记录顺序检查当前身份、政策、决定与数据库 wall clock；最多等待 10 秒，超时/取消为不可用。Range 和条件请求也走此入口，错误不能带附件头或 ZIP 数据，读取响应 no-store。锁只到本次开始提供的准入边界，不锁整个文件传输，也不承诺召回已传输字节。

交付清单、固定版本与已提交回执读取使用有界上下文；清单/固定版本为 Repeatable Read。返回前从当前 Pool 再核项目权限，避免旧 RR 快照在撤权后仍发布敏感内容。回执 GET 只读，404 不派发命令。

## 4. 已提供是事实

`project.lifecycle.provide` 继续核对当前固定文件、审核/清单基线与实际字节，但不以新增使用 ready 阻止登记过去真实发生的事情。事件单独记录当前检查、recordedAt、操作者，以及它不证明 providedAt 当时条件的说明。今日过期不改写过去审核或提供事实；这个动作本身不发送文件或消息。原事实更正仍追加事件。

仅内部 `snapshotLifecycleBasis` 不载使用记录，供 lifecycle 的技术基线及 provide 自身验证；它不用于正常 Snapshot、工程导出、送审、封包或下载。损坏的政策记录使 currentUseCheck 明确 unavailable，事实仍可保留。普通 Snapshot 和新的固定交付继续严格拒绝损坏记录。source ZIP 的当前使用记录投影读取失败也与技术原件图状态分开，不能误用新增 ready 拒绝旧事实。

## 5. 已执行证据

- `evidence/backend-snapshot-2026-09-22T02-52-39-546Z`：原交付/生命周期 15 项真实 PG/HTTP PASS，0 skip。
- `evidence/backend-snapshot-2026-09-22T02-57-26-730Z`：新增四项首轮 3 PASS/1 FAIL。失败为测试手写字幕缺 workspace/project/branch/revision，源工程验证正确拒绝；补完整范围，没有放宽产品检查。
- `evidence/backend-snapshot-2026-09-22T03-00-15-503Z`：四项领域 + 一项 HTTP PASS，0 skip。
- `evidence/backend-snapshot-2026-09-22T03-03-39-805Z`：扩大到 23 项交付及生命周期真实 PG/HTTP，全 PASS、0 skip，含 ZIP 文件层和冻结 Take/候选来源。
- 初次只编译发现本文件 unused `encoding/json`，删除后 data/httpapi 编译 PASS。该次工具输出没有独立 log，不能当保留的完整测试日志。
- `npm run typecheck` 已执行 PASS，工具输出为 tsc exit 0；未因此宣称新 UI 已验收。

- `evidence/backend-snapshot-2026-09-22T03-07-06-555Z`：data 10 PASS，HTTP 包因并行新增 policy 测试的切片比较编译失败；没有把这个目录登记为通过。Prompt 后续已修该测试，原证据保留。
- `evidence/backend-snapshot-2026-09-22T03-16-06-106Z`：最终交付/原生命周期 28 条测试结果全 PASS，0 FAIL/0 SKIP，包含三个撤权子测试。覆盖新 owner 决定、source/包内文件分层、来源与候选、坏记录下事实保留、账本导出及导入不继承、临发过期/并发变化、原有实际 ZIP 与生命周期回归。
- `evidence/asset-use-delivery-backend-20260922/frozen-files.json`：11 个产品文件 + 4 个测试文件，全部与冻结候选逐 SHA 比较通过。TypeScript DTO 含在 11 个产品文件内。
- `evidence/backend-snapshot-2026-09-22T03-18-44-959Z`：独立生成最终候选的 OpenAPI deterministic/current 定点 1 PASS，0 FAIL/0 SKIP。

所有测试使用独立 PG schema 和测试临时原件，0 模型/ASR/真实供应商调用；未部署、未改生产项目或 registry。最终候选 `.local/backend-build-2026-09-22T03-17-22-488Z` 与 03:15:56 已测候选只有独立生成的 OpenAPI JSON 差异；没有变更共享 backend-build-current 指针或覆盖工作树的旧生成 JSON。

## 6. 实际覆盖和限制

新领域测试覆盖缺上下文、missing digest、禁止/unknown、精确 SRT/ZIP 新条件、同值修订 ABA、撤销/owner 权限 ABA、旧成功回执、重复 GET 不改 manifest、源工程 proof 不扩大依赖、当前采用与固定 Clip 分离、候选成片/工程差别、scope 损坏、数据库 wall clock、provided 事实与今日过期分离。

HTTP 使用真实 PNG 字节完成 freeze→review→seal→download，检查普通/Range/条件请求的限制；在 ZIP 已准备后的项目锁阻塞至实际期限，确认没有提前写附件头/ZIP 字节。并发政策模拟使用相同聚合锁下的隔离 PG 事务，不把它说成生产并发或真实供应商结果。

数据层 media fixture 是具备真实身份链的元数据，不声称它们都经过编码器。既有 HTTP 交付回归验证真实 PNG/ZIP，媒体编译器的广泛回归由完整套件另负责。尚未跑本次整后端完整套件、新 UI 像素、原生服务或生产验收。旧扁平图的内部来源、未导入为 Asset 的字体、原件直接 GET、普通技术导出、备份、模型输入和外部提供不在本片防线内；未知来源不会自动变成许可或违法结论。
