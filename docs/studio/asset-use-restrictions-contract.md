# 素材使用记录与固定交付检查合同 v1

2026-09-21。Root 实施合同。对应 PF18.4；当前生产基线为 backend 366 / frontend 483。本文是待实施合同，不是验收结论。已上线使用位置与替换影响保持独立。

## 1. 产品语义

每份精确 Asset（项目、ID、SHA256、大小）有独立、项目共享的使用记录。相同字节不共享记录或例外。记录的是用户提供的条件和材料，不作真实性或法律许可判断。原有 assetMetadata.purpose 继续只是整理备注。

缺少资料显示“未登记”；不得推导许可或侵权。只执行明确结构化条件；自由文字留给人核对。适用范围为正式交付 freeze / seal / 固定包新下载及 provided 事实旁的检查；不声称已覆盖原件 GET、技术导出、备份、模型输入或外部发布。现有 distribution=workspace-internal-download 不改变。

## 2. AssetUseValues（有类型，schemaVersion=1）

| 字段 | 精确语义 |
|---|---|
| sourceName / sourceUrl / creator | 来源名称、HTTP(S) URL、作者或供应方；均用户输入，不自动访问 URL |
| sourceNotes | 用户提供的来源说明，至多 4000 Unicode 字符 |
| proofs | 0–10 条，稳定 UUID、title ≤200、text ≤4000、url ≤2048；text/url 至少其一。首片无文件附件、PDF、抓取、OCR 或模型判断 |
| purposes | `{mode: unspecified|unrestricted|only, values: []}`；only 使用不重复有限枚举 internal_review / client_delivery / public_distribution，至少一项；其它 mode 的 values 必为空 |
| commercialUse | unspecified / allowed / forbidden；独立于用途，不能把内部查看自动认定非商业 |
| originalDistribution | unspecified / allowed / forbidden；针对交付文件直接提供该 Asset 字节或源工程实际携带的原件，嵌入成片不等同提供该原件 |
| validFrom | 空或 RFC3339 绝对时刻，含偏移；起点包含 |
| expiry | `{mode: unspecified|none|at, at: string}`；仅 at 模式有 RFC3339 时刻，截止不包含；明确无截止与未填不同 |
| timeZone | 有时间时必填有效 IANA zone；存储保留原输入及规范 UTC，显示时明确 zone/offset；日期不暗中转为 00:00，夏令时歧义需明确偏移 |
| restrictionsText | ≤4000，未结构化的其他条件。非空时本次交付需要人工核对这段原文；不自动推断 |

sourceName / creator ≤300，sourceUrl ≤2048。所有文本有效 UTF-8、无 NUL；总序列化 ≤64KiB。URL 仅 http/https 且无 userinfo。没有主机抓取。禁止未知字段/枚举、重复 proof ID、矛盾时间、隐式截断。

记录头有稳定 ID、assetId/sha256/size、revision、登记人/时间、valuesDigest、来源审计。初始未知记录不得伪造人工登记。每次更改须说明 reason ≤1000，CAS 独立修订并追加历史；同值 ABA 也使旧检查失效。历史内容恢复产生当前操作者的新修订，不能复活旧人的签名。首片不做删除/撤回，修正显式新修订。owner/editor 可登记；viewer/reviewer 只读；归档禁止新写。

## 3. 导入 / 导出与证明范围

声明是独立 typed 数据，不进入作品依赖递归 scan。完整工程及固定 source-project 仅携带所含 Asset 的记录与文字/URL，明确界面告知“源工程包含这些来源记录”；无 URL 网络请求。不默认将证明全文放入成片交付 manifest。源工程投影固定当前记录副本及独立 digest，不修改旧 render snapshot，prepared proof 与事务内重算一致。

导入按显式 Asset ID 映射保存原声明和 scope 审计。原允许项为待核对的来源记录，已知禁止、期限与文字条件持续呈现和检查；不能导入成新的许可、例外或审核批准。导入人是新记录登记人，旧人只存在来源审计。旧 ZIP 无记录为未知。历史 audit 原 digest/命名空间保留，不当活动图边重写。新字段无法识别时明确拒绝，不静默丢限制。

## 4. DeliveryUseContext

随交付草稿保存并 CAS：`purpose: unspecified|internal_review|client_delivery|public_distribution`；`commercial: unspecified|yes|no`。初值 unspecified，不从 Brief 自由文字推导。实际 distribution 仍内部下载，purpose 表示用户声明的预期用途。更改 context 属于修改草稿，必须形成新固定版本，不改旧包。

结构化规则需要而 context 缺失时为 context_incomplete，须先填写，不能靠例外替代缺失事实。无记录或未声明条件只显示 unknown，不强迫用户承认并不存在的冲突。用户给了资料不代表已核验许可。

## 5. 固定依赖与检查

同一 evaluator 输出算法版本、checkedAt、dependencyDigest、contextDigest、policyDigest（含完整 revision/content 身份）、coverage、逐原件/文件结果、最早失效时间。状态分开：satisfied / conflict / not_yet_valid / expired / unknown / manual_review / context_incomplete / unavailable。satisfied 文案只称“已登记的显式条件未发现冲突”。

- 视频：精确 media_exports.snapshot 内实际 renderer 读取的 Clip → Take → Asset；固定范围/速率、SHA/size，与 report 交叉核对；不使用当前采用或 round 当前图。重复路径保留。
- 封面：精确直接 Asset；旧扁平 PNG 无可信来源清单时标构成未核验，不倒推当前 layers。未知构成不自动证明冲突或完全通过。
- 源工程：ZIP 实际携带的全体原件（含候选/隐藏依赖）按 originalDistribution 检查；Proof 文字不扩大该集合。
- 字幕：明确来源 anchor 才纳入可核验依赖；手写正文/固定字体等边界必须保留 coverage。
- Notes：固定用户正文，不从任意文本扫描虚构引用。

缺失必需依赖、损坏身份、读取失败或硬扫描上限不能以空结果放行。覆盖已知集合与未知派生分开展示。资产身份先去重锁定，明细不因去重丢位置。

当前读取预算为单次最多 5000 个独立原件身份、完整记录累计最多 8 MiB；采用有序流读取。超限返回明确 413 与不可用检查，不返回截断集合，也不把未读取原件计作通过。单条 values 64 KiB、完整记录 128 KiB、sourceAudit 最多 50 条的限额仍独立适用。

freeze 在业务事务中重算，seal 再核当前记录和时间，下载在 ZIP 准备后、响应开始前短事务终检当前身份/权限/时间；Range/条件请求同样检查且 no-store。项目聚合锁与声明写入同序，检查前后不留“新建未知记录”竞态。时间采用服务端数据库当前时刻。不要锁住整个大文件传输，也不承诺召回已经传输的字节。

已提交幂等回执按原结果读取/回放，不把历史成功当新下载许可；未知结果先 GET 原回执，404 不自动重发。旧包 manifest/files/SHA 不变；无历史检查就标 legacy_unchecked，当前补充检查另列。新检查不追加进旧 ZIP 破坏确定性。

## 6. 人工核对与专门例外

自由条件需人工核对时，owner/editor 可为本次固定目标提交明确理由；记录 exact check digest + policy revisions + context + dependencies + delivery ID。不会转为全局许可。缺 context 或不可读取依赖不能人工跳过。

已知 conflict / not_yet_valid / expired 只能由**当前 workspace owner**记录专门例外；角色只提供产品操作权，表单还必须填写“有权作此决定的依据”、具体理由与明确有效截止。不得用普通“已阅读”确认放行。

freeze 可在同一命令原子携带 useDecision：服务器核对预览 check digest，将例外绑定 payload.id 的确切 DeliveryRevision。只能覆盖本次逐项明确列出的资产/冲突；全局 wildcard 禁止。保存 owner、basis、reason、expiresAt、policy revision/content digest、dependency/context digest、delivery ID、允许动作 freeze/seal/download。例外到期、记录修订变化、当前 owner 权限撤销、使用目标变化或显式撤销后不再适用。后续需要新决定时可对同一固定 DeliveryRevision 追加专门决定，不改 manifest/固定文件/原检查。

例外与撤销留独立不可变事件，不能通用 undo；editor 不可代 owner，导入/复制不继承。有效例外保留原冲突及决定并列，不把红项改为外部授权事实。单次最多检查实际受影响项目内集合，明确有界且不可部分放行。

## 7. provided 事实

已经实际提供的人工陈述可以如实登记，即使今天出现冲突/到期；保留 existing 技术文件与事实身份校验，新增当前检查作为独立记录，不能用新增 ready 混同并禁止记事实。providedAt/recordedAt 区分；没有当时资料不能因填早日期伪造当时已通过。此动作不发送消息/文件，也不代表当前还能提供。更正仍追加事件。

## 8. UI 与实施分工

Canvas：先按官方参考和本合同用 built-in imagegen 生成原件查看/编辑/历史、交付上下文与检查/专门决定、390/320关键状态；自行审图后报 Root，Root 亲见像素批准才改产品 UI。样式沿当前已审 ORAFO 体系，长身份换行、44px 操作，未知/失败/只读/撤权/离线与恢复覆盖。

Prompt：持久使用记录、迁移 038、domain typed DTO/验证/pure evaluator、command/查询、snapshot/工程导入导出挂钩与测试。可改自己的 policy HTTP 新文件及必要注册，先向 Root/Entity报精确类型/API合同。不要改 delivery 既有文件。

Entity：固定 delivery 依赖、上下文/决定、freeze/seal/download/provided 接入及相关 backend DTO/测试、delivery TypeScript 合同；不要改 Prompt 正在负责的共享 commands/store/archive 注册点，发精确补丁需求给 Prompt/Root。先对齐 evaluator 方法与 DTO。

Root：协调合同、审图、TS AssetUse 合同/查询与提交适配、集成审查和正式验证/冻结发布。registry仅 Root。当前生产与受保护项目不用于开发写入。各代理先列拥有文件与共享挂钩，防止覆盖。

## 9. 必须验收

真实 PG/HTTP 验证：独立原件/分支、CAS/ABA/撤权/归档、URL不请求、文字及proof限额、旧ZIP/映射/不丢限制、不继承例外；旧render采用分离、候选成片与sourceZIP差异、时间边界/临发过期/并发改记录、全套幂等未知回执、owner权限/例外rev/context/期限/撤销、旧manifest/ZIP稳定、provided事实不伪造历史。浏览器实看桌面/390/320、真实保存历史重载/交付阻止与明确例外/未知回执只读恢复。失败用例与未覆盖边界须保留。
