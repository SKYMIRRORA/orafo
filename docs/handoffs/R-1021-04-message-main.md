# R-1021-04 消息剩余问题：部署与验证收口

2026-10-21（America/Los_Angeles）；最终验收及 helper 清理结束于 2026-10-22T06:42:46Z。本稿供集中集成人更新该需求记录，不直接改共享六账、合并现场或自行推送。

用户要求“继续把消息功能剩下的问题处理完，后端修复也部署好，完整验证一遍”，并明确允许协调后继续部署。已与 R06/R12 串行协调；R12 为唯一主 API/worker/Web 切换操作者。本聊天只在明确交窗后，对新建专用工作室进行消息验收。

## 已实现并上线

- 同模型未来消息到开始时刻才接替旧信；接替前原信和已读状态保留，归档替代不复活已被接替的前信。
- 已生效开始时间不可迁移；兼容 datetime-local 同分钟回写，保留服务器原秒值。草稿只填结束时间可保存、归档；发布仍执行时间校验。
- 未来时段置顶不超过三条；取消未来替代须事务检查旧置顶恢复后的数量，失败保留原记录及审计。
- 创建固定 clientRequestId；原键原内容重放返回同一条当前记录，改内容冲突409。所有者可按原 ID 查询，成员和外工作室越权被拒。
- 前端发送前保存按工作室/用户隔离的待核对提交；未知结果冻结编辑，刷新仍有恢复入口。创建显式以原键找回草稿；编辑、发布、归档未知结果按原 ID GET 核对。
- 保留 R20 消息视觉、搜索/类型/管理状态筛选、Markdown 阅读与预览、未保存离开保护、手机列表返回；打开不自动已读，成员分别点“知道了”。批量已读保留成功批次数量并处理剩余未读。

实际主 API `/health/version` 为 `e247986bd5d3`、`dirty=false`、`113_platform_message_archive_time.sql`。完整后端提交 `e247986bd5d3756d46236e6e7a7d5288edb9010d`，94 SQL / 298 表。098 原 checksum 保留，追加113前向修复。

5173 实际为 Vite 开发服务，使用 R12 冻结 `frozen-v2-20261022T052631Z/snapshot` 源码。5231 验收代理使用该冻结源构建的 `dist-final`，直接连接真实主8790 API、独立 localhost 子域及 fixture 登录。**不能写成5173同字节生产dist、原5173既有登录全链实测、实体手机验收或全库零变化。** 最终 helper 5231/5227 已停止；主5173/8790原监听身份及健康版本不变。

## 实际验证

| 项目 | 结果及准确范围 |
| --- | --- |
| 最终主 API | 44检查 / 211HTTP，全部符合预期，含400/403/404/409反例；16条测试消息全归档；真实等待10.246秒的定时接替通过。 |
| 主 API 边界 | 含113仅结束时间折扣/活动草稿归档、归档未来替代恢复置顶超限回滚、同键找回/冲突、旧revision、成员/跨工作室权限、跨人已读重置、40唯一ID/重复/41拒绝、三置顶、旧信不复活。 |
| 最终真实页面 | 同冻结源生产构建 + 主8790；桌面1280×720。Markdown标题/表格/链接预览、未保存取消保留、创建/PATCH/发布成功丢响应后的恢复、刷新恢复入口、成员无管理控件、打开不已读、两人独立已读及确认归档均实际操作。 |
| 窄屏 | 实际 iframe `innerWidth`390/320、`innerHeight`844；clientWidth385/315，scrollWidth不超clientWidth；列表筛选、长正文最后一段可达、返回保留搜索。未验实体设备或本轮窄屏编辑器。 |
| 批量部分失败 | 另一个无DB的真实组件 HTTP fixture，桌面1280×720，85→首40成功/第二批失败→余45，重试40+5→0，未读空态实见；此项不冒充真实主库85条。 |
| 离线检查 | 兼容候选消息12顶层（9真实PG+3纯）；最终联合候选43顶层/44子测试无fail/skip、API/worker构建；消息前端3文件39检查和strict TypeScript。集中方报告最终最小前端集成整仓tsc、39检查、2498模块Vite构建通过，须依其最终回执/提交记Git身份。 |

真实UI原记录 `e85e6675-6769-4be8-bc27-e3fc3a6a69f4`：第一次create断开连接被浏览器透明重试，同键同ID/rev1，原现象保留。之后单次 PATCH提交rev2丢响应→显式GET；单次publish rev3丢响应→刷新→显式GET；跨人已读后确认归档rev4。第二条独立需要的创建恢复草稿 `df76d782-bd64-48de-a2d0-f3d815ac8020`，键 `afebc58f-c520-425e-a8b3-e428f711869c`：201上游提交、成功响应body截断→输入/保存/发布冻结→刷新仍保留→显式同键重放得到同ID/rev1→确认归档rev2。未以新编号替代任何未知请求。最终精确SQL回读18条均archived，保留归档审计记录。

## 原数据与费用保护：有归因的差量

原始 `main-verification-comparison.json` 保留 `protectedUnchanged=false`：14→16条 billing_grants，其他10保护表及94迁移相同，未改原快照或删除费用来消差。

新增两条均属于专用 fixture 工作室 `abc44314-9b3b-40f5-b990-01492184a0bc`，正常完整App第一次 GET `/api/v1/billing`触发 `BillingAccount → ensureAllowances`：

- `4d85f4f2-9148-44b4-badd-c01d69b1d9c0`：daily25，period20261022；source=allowance、order_id=NULL。starts_at为上海当天日界 `2026-10-21T16:00Z`，不是插入时刻。
- `bc97bbb1-f279-4694-8ce6-50f71774de3c`：trial3000，period0；source=allowance、order_id=NULL，starts_at=`2026-10-22T06:25:23.22475Z`，七天到期。代理第一次GET billing完成于06:25:23.240Z。

源码 e247 `backend/internal/data/billing.go:55` 在返回账户前先提交赠额事务；`billing_meter.go:241`按workspace+daily日期/workspace trial唯一键防重。赠额不是付费消费，没有新订单或模型任务。本聊天未改收费规则、原账户或原冻结记录。

用R12最后主台UI基线 `e247-after-ui.private.json`（SHA256 `452374ed36348e75934fa793fc2f925dbd478ada55a51561e375e85718af954a`）按原主键和 `md5(to_jsonb(row)::text)`逐行独立比对：14原grant、6hold、7hold_slice、5usage、4run、6attempt全部原样；原账户余额2402948、held32、settled45保持。原unknown同ID/状态和32冻结也因原行比对得到保护。其余项目/资产/事件/outbox等以10表count+全行聚合检查；这些独立查询不当全库事务快照、文件/外部供应商状态证明。

## 精确证据与前端交付范围

本聊天根目录：`C:/Users/qianye/Documents/Codex/2026-10-21/http-localhost-5173-messages-http-localhost/`。

| 文件（相对上述目录） | SHA256 |
| --- | --- |
| `work/messages-complete/live-api-main-receipt.json` | `11ea2b3fe50a47bbd0b44155a267cecf8eb35f2281ced0e3d3bd3b196d1dbcfe` |
| `outputs/message-main-browser-evidence.json` | `60243a7cd3f7971eea95802c417138dbfcdd9b838e1d5a308e862b8c28a86c06` |
| `work/messages-complete/main-verification-reconciliation.json` | `144548128122c9d657184ec86f6599ba99f841d01954c5ed8f3e2f83912e05d1` |
| `work/messages-complete/original-protection-audit.json` | `c6a5c028b9f24d786269d68723e46f11f1d3e7600ed8774d9efe2efab3f29839` |
| `work/messages-complete/helpers-stopped-final.json` | `b62cb5d577308bb58a993da236986d45af1e543f4a4eb49be113e48a2af1f802` |
| `outputs/message-frontend-source/frontend-source-manifest.json` | `b813b519b8a1e16197c2fd4a0bdf0b6d47cda9d7bd4c660d2c11f81be738332a` |
| `outputs/message-frontend-source/frontend-dependency-addendum.json` | `86184e6da6c35687b8c8b11616d2a1263661e3cc31b6eb9b5c8a421a8010c36c` |

`outputs/message-final-validation.json`汇集before/after原失败、独立归因、最终18条及上述回执的完整路径/SHA。所有JSON已扫描本轮cookie/CSRF/password/token值，未含实际凭据。私有auth、数据库dump、完整原业务快照不得入库或发布。

必要源码为六路径：`web/components/platform-messages.tsx`、`.css`、`web/lib/orafo/messages.ts`、`messages.test.ts`，以及 `web/app/workspace-reading.css` 和 `web/app/page.tsx`最小消息hunk。四文件与CSS取冻结源原字节；page只纳消息key/namespace、CSS import和仅messages的is-workspace-reading，不整页覆盖其他工作。两Markdown测试为共享既有内容，集中方已用现行版本跑39检查，不整包收作本任务。保留R20视觉依赖，源码manifest与addendum各自冻结不覆盖。

集中集成人实际可写 canonical 为 `general-creation-integration/orafo`；`emotion-message-integration`的e247树为运行冻结源，勿改来追canonical。最终Git交付提交由集中方一次完成，本稿不声称新前端均包含于e247后端提交；本聊天没有暂存、提交、推送或接管共享合并。用户视觉认可、真实手机及全仓非消息业务测试不在本轮通过范围。

集成人复核说明：源稿SHA e9096e6284949b3211846fc6c7798f3b2682f8e7d4976d7bc07d5415fb23a609已校验后纳入。最终11份文件原始SHA均独立命中；原14费用行审计由R04真实执行，集成人核同算法审计代码、固定baseline与冻结结果，没有查主库。结果JSON未保留完整current14 key/hash数组，故不能仅据该JSON再次独立重算旧14行；未发现行变化证据，不掩盖这项留证粒度。最终代码测试与Git结果见集中主台交接和实际Git回读。


## 2026-10-22 GitHub 完整交付接续

用户先要求“继续把 Gitee 仓库容量超限的问题处理好，把这次修改完整推送上去，保留现有代码和数据，别影响当前部署”，随后明确给出 https://github.com/SKYMIRRORA/orafo.git 并要求“推到github看一下”。本轮按后续指定地址先完成 GitHub 交付，未把它记为 Gitee 容量问题已经解决。

已确认 GitHub 为现有空的私有仓库，初次全历史上传期间，远端master由空变成原Gitee的f0ef10d1，首次请求因分支已存在被拒；失败回执保留。核f0ef为c203祖先后，以原c203普通快进推送成功并回读 `master`/`HEAD` 均为源提交 `c2033ebb1dde6034513e4feea47641e18877caf0`，完整61次历史，tree `ee3fb2a5bd8a54e5181fcb58cd1f4da599edd3eb`。消息及兼容后端、最小六前端路径、39专项/类型/构建和已有验收记录均沿该已验证提交；此次只同步Git与记录，不重新运行业务或模型。后续这份交接记录的提交是普通文档追加，不重写源提交。

推送使用明确 HTTPS URL，不修改 `origin`（仍为原Gitee SSH地址）、不强推、不删分支、不执行GC或清空仓库；GitHub保持私有，未改变任何访问权限。Gitee原9分支引用和本地其他工作树保留。首次全量传输较大来自既有设计参考图片，消息本次28文本文件约2MiB，删除现行图片不能释放已可达历史；没有据此改写历史。

完整可恢复Git备份位于本聊天 `work/gitee-capacity/backups/orafo-all-refs-20261022.bundle`，1,014,286,030字节、SHA256 `c33ef5e914a08d143cb7c97843c0ef68014998ff308957866e0cee66c51ab8a7`；bundle verify通过，33引用含9个原Gitee分支、c203/384/e247、stash和worktree HEAD。未提交工作区、数据库、媒体、凭据和私有验收产物保持本机原样，不纳入GitHub提交，也不假称bundle包含运行数据库或已做完整恢复演练。

本轮开始实际主服务已经由外部任务推进为 `384f300dd7c3.dirty` /113，API8790 PID14444、Web5173 PID40304；不能沿旧e247/PID把当前部署归因成本轮切换。推送前后健康版本和两监听身份相同，本轮没有服务启停、部署脚本或数据库操作。精确本机原始推送/回读见本聊天 `work/github-push/`；GitHub可拉取与Gitee仍超限、源代码同步与运行数据迁移分别记录。
