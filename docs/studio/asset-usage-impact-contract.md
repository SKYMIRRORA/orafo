# PF18.4 / PX18：当前跨项目素材使用只读合同

状态：首片实施合同。2026-09-21。承接 `asset-cross-project-usage-gap.md`。PF18.3 智能建议不在此范围。旧 usages API 保持兼容，不新增替换、采用、导入、生成或原件改写动作。

## 接口边界

数据层新增 `Store.AssetUsageImpact(ctx context.Context, p Principal, anchorAssetID string, limit int, cursor string) (domain.AssetUsageImpactResult, error)`。HTTP 接入、参数白名单、no-store 和状态映射由根任务另接，不修改当前 server/OpenAPI。

范围固定为当前 workspace 的可访问项目。受权锚 AssetID 决定原件 SHA256+size，不接受任意 SHA 探测。每个匹配 Asset 保留自己的 project/AssetID：`exact` 或 `same_bytes` 只说明独立原件的字节关系，不继承授权、来源证明、限制、默认采用或联动替换。

owner/editor/viewer 均按现有有效 workspace membership 读取；归档仍可读。逐项目采用当前 CheckProject 策略，在同一合作取消预算内、读取结束后再核对权限。撤权不得发布旧授权结果；当前系统未具有独立项目私有 ACL，不宣称有。

## 首片覆盖

- `asset`：原件库存（含没有 Take 的同字节独立原件）；不计实际使用。
- `take`：真实候选/版本库存，selected 状态原样；不计实际使用。
- `clip`：精确 ClipID/revision、timeline/track/锁、原/节目时间基准、rate、固定 Take。源出点用有理数字符串避免舍入。
- `board`：当前 adopted Take 对应 BoardItem，含隐藏状态；属于 current 展示。
- `layer`：design/panel 中实际引用目标 Asset 的图片 layer；每层稳定 ID 分开。
- `binding`：confirmed fixed/current ReferenceBinding。fixed 使用保存的原来源身份，current 使用当前实际选中来源；保留 sourceRevision 与当前变化状态。引用读取不是宣称本次生成已获得准入。
- `transcript`：保存的固定 transcript 原件来源范围，核对实际 Asset SHA、时长、1000ms 基准、项目/branch/Take/entity 绑定；不因采用改变而改成另一原件，不运行 ASR。

品牌 pin 与品牌来源证明首片明确 `notScanned`，不信任 metadata.brandSource。普通 layer 的 AssetID 位置仍可读取，但不授予品牌来源证明。字幕、collections、全部历史/交付/checkpoint、任意 provenance/派生图、外部下载副本也明确 `notScanned`。`complete` 仅表示已声明当前类型的有界读取完成。

每条带 project/branch/Asset/稳定 resource 身份、相关修订、category（inventory/location/dependency）、精确 surface locator。计数区分原件、候选库存、展示位置与输入依赖。只读位置导航不是写授权；未来修改仍回原项目/branch 经现有权限、归档、lease、CAS、映射准入。

## 有界读取与分页

根任务已认可限额：默认页50、最大100；同字节 Asset 2000、项目200、branch1000、关系扫描10000行、原始JSON总扫描8MiB；单条JSON512KiB用于限制异常超大记录。5秒是协作取消预算，不宣称硬实时。

数据投影使用只读 repeatable-read 事务，不拉完整 project snapshot。10000 行与字节上限约束返回给应用并处理的关系记录；数据库执行 count、排序、join、哈希时可能访问更多物理行，其执行由查询 deadline 协作取消约束，不能表述为“数据库最多扫描10000物理行”。超限或坏记录返回 partial/明确 coverage；坏 JSON 同样消耗扫描预算并进入原始字节摘要，不把坏记录丢掉后宣称全量。可识别其他合法记录时继续读取；权限无法重核或DB执行超时则失败，不能发布旧权限下结果。

投影版本为 `current-usage-sha256-size-locations-first-v2`。先有界预读 Asset 身份，但输出位置与依赖优先：clip、board、layer、binding、transcript，随后 take 候选库存、最后 asset 原件库存。各关系类型内部按 projectId、branchId、resourceId，再按实际层序；原件库存维持锚原件优先、projectId/AssetID 稳定顺序。take 关系查询同样置于末尾，不能让大量候选先耗尽预算而挡住真实使用位置。本页分组不假称完整项目组。

只保留本页 items；身份映射最多2000项，扫描产生完整有界摘要与计数。cursor 严格 canonical JSON/base64 解码，绑定 schemaVersion、projectionVersion、workspace、anchorAssetID/SHA/size、limit、offset 和 digest；query及覆盖相关原始记录变化（包括非命中关系、坏记录字节、授权内项目/branch修订）使旧页 `usage_impact_stale`，不能混合不同版本。无剩余合法条目时不生成空转 cursor。

超限 coverage 不声称未扫描内容的具体使用数。历史未扫描不能推导“可删除”或“仅影响这些位置”。原件在线可读性不在此次DB只读投影中重测。

## 错误码供 HTTP 接入

| 错误 | 数据层构造 | 建议 HTTP |
| --- | --- | --- |
| UUID、limit、cursor编码/身份/版本错误 | `domain.E("invalid_argument", ...)` | 400 |
| 锚不可见/不存在 | 原 `Store.Asset` / `CheckProject` 的 `not_found` | 404 |
| 读完后权限已失效 | `domain.E("forbidden", ...)` | 403；不附项目内容 |
| 同身份分页的读取摘要变化 | `domain.E("usage_impact_stale", ...)` | 409 |
| 预算取消/超时导致无法安全结束 | `domain.E("usage_impact_unavailable", ...)` | 503；可重新GET |
| DB基础设施错误 | 保留内部 error，由HTTP安全通用映射 | 500/503，不输出SQL/凭据 |

无依赖 `assetsearch` 包，避免层倒挂。错误与结果均不承诺任何自动替换或重试写操作。

## 测试边界

新增真实隔离 PostgreSQL 测试覆盖两个项目同字节不同AssetID、另workspace隔离、归档与viewer/撤权、分支克隆、单Take多Clip、当前采用与固定Clip/Binding/Transcript分离、design/panel图层、旧页摘要变化、坏JSON与限额partial、GET型调用前后snapshot/命令/任务计数不变。数据层夹具可写真实保存元数据，不冒充媒体解码、真实ASR或生产UI验收。

### 数据层定点结果

最终位置优先 v2：`evidence/asset-usage-impact-data-2026-09-21T12-13-29-045Z/result.json`，11 个顶层测试 PASS、0 FAIL、0 SKIP。其中10项使用随机独立 schema 的真实 PostgreSQL，1项为 canonical cursor 纯测试。仅提供数据库测试环境，无供应商环境、无模型调用、无生产写入。

- 两项目相同 SHA+size 的独立原件、另一 workspace 排除、同名不同字节排除；项目归档可读，viewer 可读，撤权失效。
- 真数据库锁同步“已过读取准入，正在关系读取时撤权”，末尾核验返回403且结果为空；没有用仅调用前撤权代替中途撤权。
- 分支克隆、同Take多Clip、精确时间位置、两种设计容器独立层；当前采用变化不会把固定 Clip、fixed Binding 或 transcript 变为新原件。
- media Clip 跨范围 Take、Take 缺少本范围 Entity、confirmed Binding 来源或目标损坏标 invalid/partial；另一 workspace 的记录正文变更不改变当前投影 digest。合法未采用 BoardItem、无 Asset 的固定文字引用不会被误判损坏。
- 坏 JSON、超大记录原始字节摘要；非命中关系变化仍使旧页409；分页内容、计数与摘要稳定，读取前后快照与任务/命令计数不变。
- 超过2000个同字节原件和10000个Take时仍先展示真实Clip；102个项目能完整读取，200项目/1000 branch上限明确partial。应用仅保留当前页 items，未声称做过堆内存性能基准。

历史结果保留：`11-58-41-351Z` 是最初7项通过；`12-07-09-287Z` 与 `12-09-41-405Z` 各保留一个测试夹具错误（分支必填字段缺失、同SQL参数UUID/text推断冲突），修正后 `12-11-15-962Z` 的11项已过。最后 `12-13-29-045Z` 对位置优先 v2 再完整执行本单元11项。上述均为 `evidence/asset-usage-impact-data-<时间>/`，不能把历史通过当最终排序的证据。

HTTP 原件上传/下载、OpenAPI、端到端 UI 和生产发布由主任务接入验收，未由本数据层结果代称通过。该首片不构成 PF18.4/PX18 全部能力完成。
