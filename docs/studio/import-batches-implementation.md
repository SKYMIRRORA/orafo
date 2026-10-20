# 目录导入与逐项重复核对

## 实现范围

PF18.1 的导入子单元。设计依据为 `design/asset-organization-contract.md`、`asset-organization-import-v2.png` 与已审的 `asset-organization-mobile-flow-v1.png`。素材资料批量整理和素材集合由其他子单元实现；本文件不把它们记作已完成。

`UploadTasks` 默认进入 `ImportBatches`。画布和素材库使用相同项目、方案、完成刷新与打开对象回调；旧上传记录仍可单独读取和续传，新增文件转入批次。`readOnly` 由项目归档状态传入；账户角色和服务端当前权限另行检查。

每次文件/目录选择按相对路径稳定排序，建立完整有序清单，包括稳定 batchId、itemId、相对路径、原文件名、大小、类型。一个 IndexedDB 事务保存全部清单后才 POST；服务端一个数据库事务登记全部项，返回逐项失败。收到真实清单回执后才开始完整文件 SHA 与传输。1000 项是单批上限，首个不支持文件不会丢弃其余项。

浏览器不保存可继续读取的 File 句柄，不声称刷新后仍在上传。目录重选先按相对路径和大小定位，再完整 SHA 核验；单文件重选有用户明确指定的原项，验证原文件名、大小和完整 SHA。路径/大小无法唯一匹配时必须逐项选择。原 uploadId 由已冻结 itemId 派生，新内容不能复用；不能靠文件名判断相同字节。

## API 与数据库

036 迁移由资产整理单元统一提供，包含 import_batches、import_batch_items 以及 upload_sessions 的目录/批次关联列。

| 接口 | 行为 |
| --- | --- |
| GET/POST `/import-batches` | 当前授权项目/方案中的本人最近 50 批；完整创建清单 |
| GET `/import-batches/{id}` | 有序项、修订、原上传身份、已确认字节与终态 |
| POST `…/items/{itemId}/inspect` | 固定完整 SHA，检查已有项目素材与本批较早项 |
| POST `…/items/{itemId}/decision` | 带预期修订和确切重复来源记录 keep / skip / cancel |
| 既有 `/uploads` 接口 | 固定批次项范围创建分片会话，已确认分片续传与真实原件检查 |

`manifest_hash` 防止原 batchId 被替换清单；同一清单重试返回原身份。批次回执不确定时保留本机原清单，显式“核验原批次”先 GET；服务器确实没有批次且用户仍可编辑时，复用原 batchId 与完整原清单提交创建，不换身份。此机制属于上传清单，不是素材整理领域命令的未知回执机制。

相对路径规范化反斜杠，拒绝绝对目录、盘符、UNC、NUL、空段、`.`/`..`、换行、超长段与超过 32 层。无效路径不原样保存到项记录；保留项身份和失败原因。存储键由服务端产生，不使用这些目录文字。

查重仅在当前授权项目和本人原批次进行。SHA+大小相同产生待核对；文件名相同但内容不同作为独立提示。失败、取消、跳过及过期来源不能作为可跳过依据。批内来源项在决定事务中持有共享行锁；无效来源或过期 revision 不会先取消上传。

“跳过”独立终态，没有可用 Asset/Take；“保留另一份”明确产生独立上传、Asset、Entity、Take 与 BoardItem 身份，不改变已有采用或引用。底层相同字节存储可以复用。

仅上传前查重不足以防并发。在已有项目命令锁内，`guardImportBatch` 在任何 Entity/Take/BoardItem 插入前再次检查 SHA+大小及批次权限范围。另一批抢先登记时，原会话进入待核对，完整已传字节和 uploadId 保留。决定与目标上传互斥，并以事务更新 item 与 session；在素材登记之后到达的旧取消/跳过不能获胜。

完成、失败、取消、过期同步到项记录。既有真实完成事务成功、但上传回执写入前进程结束时，GET 可用确定的 Asset/Take 身份恢复原结果。权限撤回和归档阻止服务端写入，原本人记录仍可读取。

## 已验证

- `scripts/test-import-batches.mjs` 使用真实 PostgreSQL 隔离 schema 和临时原件目录，不携带供应商环境。
- 最后后端证据 `evidence/import-batches-backend-2026-09-21T05-34-14-472Z/result.json`：8 项 PASS，零跳过。包括 100 项完整清单与路径脱敏/顺序、相同清单重放、权限/归档、批内与已有素材精确重复、同名不同内容、skip/keep 独立身份、最终登记并发守卫、无效决定无取消副作用、失败/过期来源、旧上传断点与真实完成回执恢复（包括 checking 已过期但 Asset 已提交的场景），以及与旧 upload Create 一致的 300 字节/空白文件名验证。最后一项先复现失败，保留 05:33 FAIL 证据，再做两处服务端输入验证修复。
- `npm run typecheck` 通过。独立源码审查补充了关闭窗口的同步停止标志、最新权限检查，以及过期 checking 仍 GET 原上传身份恢复已提交回执。
- `evidence/import-batches-2026-09-21T05-26-04-763Z`：native v22 的真实 100 文件目录流程 5 组 PASS，95 完成 / 3 失败 / 1 取消 / 1 跳过。一个本机 hash 暂态错误通过显式单项核验/继续恢复，原始错误如实记录；没有把它写为首次全部成功。
- `evidence/import-batch-layout-2026-09-21T05-31-39-202Z`：2 组控件/回执补充 PASS，390 两完整选择和确认按钮均可见/中心命中，真实 skip 丢回执通过 GET 恢复，无第二次决定 POST。实现代理与根代理均亲看桌面/手机截图通过。
- 05:09 首轮、05:12 窄屏视觉失败与 05:19 单项 worker 失败证据均保留，不冒充通过截图。Mantine 9 尺寸改为数值 1280，避免 `min(...)` 被当作命名 token；核对页主动回到顶部。

## 当前发布边界

100文件和手机UI运行于`.local/backend-build-2026-09-21T04-53-57-425Z`的native v22。新版8089另有[生产4组定点PASS](../evidence/import-batch-layout-production-2026-09-21T06-06-31-740Z/README.md)，包括最后basename修复的直接API边界、真实4文件原件SHA/重复/手机/回执重载。未重跑100文件长链，不将其改称生产。PF18.1合并资料整理/集合子单元的[真实覆盖登记](asset-organization-implementation.md)仍保持partial。

## 验收脚本与边界

`scripts/e2e-import-batches.mjs` 仅接受 5174 或 8089，使用对应私有登录配置，独立时间戳证据目录。`import-batch-fixture.mjs` 制作 100 个明确合成测试文件：真实 PNG、WAV、MP4 和文本，含两份刻意重复、同名不同内容、三种失败及一项明确取消。来源字节/SHA 清单写入证据目录；不调用付费模型，不把这些文件作为媒体吞吐性能证明。

浏览器验收会创建专属 `[验收] 100份目录导入` 项目和临时 editor；结束归档项目并停用临时成员。既有用户项目、示例与原件不作修改。生产验收须由根代理部署后单独授权运行，native 结果不冒充生产验收。

## 生产定点准备

`scripts/e2e-import-batch-layout.mjs` 只接受 `http://127.0.0.1:5174` 或 `http://127.0.0.1:8089`，自动选择对应私有登录文件；生产写入独立 `evidence/import-batch-layout-production-<UTC>`，不覆盖任何 native 结果。根代理完成035/036发布并通知后运行：

```powershell
$env:ORAFO_IMPORT_BATCH_ORIGIN='http://127.0.0.1:8089'
node scripts/e2e-import-batch-layout.mjs
```

四个实际原件验证整批清单先保存、相同字节审阅、独立同名异内容、390完整控件、真实skip丢回执恢复和重载同批。另以直接API清单验证大于300 UTF-8字节名称、空白名称独立失败，后续有效项保留并显式取消；这个边界检查不是Windows原生文件选择器验收。记录实际原件SHA、3份Asset/Entity/Take/BoardItem未采用状态、实际生产JS响应字节及SHA。仅一个专属验收项目，结束归档；0供应商调用。不重跑100文件或把4份定点当全部压力/格式验收。
