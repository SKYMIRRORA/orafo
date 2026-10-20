# 项目目录分页最小合同提案

状态：2026-09-22 只读提案，待 Root 裁决。未改产品、数据库、路由或 UI；不并入当前用途条件发布候选。

## 1. 已确认缺陷与影响面

`backend/internal/data/store.go:188` 的 `ListProjects` 只按 `updated_at DESC LIMIT 100` 读取工作区项目，没有稳定的同时间排序、翻页信息或完整性标志。`httpapi/server.go` 返回 `{projects: [...]}`。`studio/src/App.tsx` 将该结果当成整个目录；`WorkspaceLanding.tsx` 在客户端进行归档、名称、类型筛选，并把结果数称作“共 N 个项目”。首页只从这 100 项中找未归档项目。

Root 的真实环境观测是 310 个项目、290 个归档、20 个未归档；最近 100 个全为归档。这里记录 Root 的实机观察，本提案没有重新查询或写入这些项目。当前实现足以解释“暂无进行中的项目”的误报。

影响不止首页。App 还把同一数组交给素材/检索选择器、侧栏和命令搜索。因此不能只补首页后继续把 100 项传作全目录。离线 `cachedProjects` 只来自本机缓存，也从来不是完整工作区目录。

## 2. 推荐首片接口

新增只读 `GET /api/v1/projects/page`。保留旧 `GET /api/v1/projects` 的原响应及语义，避免旧消费者因响应类型改变崩溃；首片新 UI 必须改用新接口。旧接口的兼容保留不代表修好了旧客户端的完整性判断。

查询参数：

- `limit`：默认 50，范围 1–100；非法值返回 400，不能静默截到另一含义。
- `cursor`：服务端产生的不透明游标；首次不传。
- `status=all|active|archived`：active 严格对应现行 UI 的 `status != archived`，不创造新生命周期状态。
- `kind`：all 或既有项目类型；未知值 400。
- `q`：名称的字面子串查询，统一 trim、限定合理长度。`%`、`_`、反斜杠不作为通配符。不要把备注或资产正文混入本片。
- `sort=updated|name`：服务端固定排序，分别为 `(updated_at DESC,id DESC)` 与 `(name COLLATE "C" ASC,id ASC)`。名称排序必须明确与本机 `localeCompare("zh-CN")` 不同，不能前后页各自再次本机排序而假称全局顺序。

建议响应：

```ts
type ProjectPage = {
  projects: Project[];
  query: { status: 'all'|'active'|'archived'; kind: string; q: string; sort: 'updated'|'name'; limit: number };
  nextCursor: string | null;
  hasMore: boolean;
  catalogDigest: string;
  matchedCount: number;
  checkedAt: string;
};
```

筛选与排序必须在 SQL 的 LIMIT **之前**执行。读取 `limit+1` 确认是否还有页；响应最多 limit 条，不用“本页不足所以大概完整”等客户端猜测。首页用 active/updated/limit=3 单独查询，结果为空才可表示当前读取下没有未归档项目。

## 3. 多页一致性与权限

推荐本片用无需迁移的目录摘要，而非让可变 `updated_at` 游标静默漏掉跨页移动的项目：

1. 每次请求使用有界、只读 RepeatableRead 事务。在当前工作区/成员权限范围内，按固定 ID 顺序流式计算项目目录摘要；包括 ID、revision、创建/更新时间、名称、状态、类型这些实际影响本接口的字段。不要积累全部 Project DTO。
2. 同一事务读取该页并计算匹配总数；摘要绑定规范化查询与实际目录。游标绑定 actor、workspace、成员身份/修订、查询、limit、sort、catalogDigest、最后排序键、版本及过期时间。游标不是授权依据，参数始终解码验证，不能拼入 SQL。
3. 后续页的目录摘要不一致返回 `409 project_list_changed`，不把新页接到旧列表。用户保留已读页面并获得“目录已变化，重新读取”的明确入口；不要自动无限重试。
4. 有效读取结束前，在新 Pool 读取上再次核对当前成员权限；撤权后不发布旧事务结果。超时、取消或数据库故障返回 unavailable，不返回空目录。成功和错误均 no-store。

代价明确：首片每页需要 O(项目数) 的小型元数据扫描来计算摘要，但只返回最多 100 条 DTO，无新迁移。用请求 deadline、流式散列和取消检查限制资源；超时显式失败，不能给一个假“完整”页。若未来目录规模使扫描不合适，可另加工作区目录代次，并让所有项目创建/改名/归档/恢复事务原子递增；不要现在凭 `COUNT + MAX(updated_at)` 冒充可靠代次。

若 Root 选择更简的 live-keyset，必须明确它不是稳定目录快照：并发更新会让未读项目移到游标之前，不能宣称全量完整。当前页面已有全局筛选/计数语义，因此本提案推荐摘要失配 409。

## 4. 最小 UI 接线与既有筛选

- Query key 必须包含 actor/workspace/规范化筛选/排序。切工作区或筛选时卸载旧页，晚回响应不能合并到新 scope。
- 使用服务器页序追加，按真实 project ID 去重仅作防御；同 ID 修订冲突应刷新，不能任选一份。只在 `nextCursor=null` 且摘要一致时声称已经读完整个当前查询。
- 未完成时显示“已加载 N 个”，可“加载更多”；不能写“共 N 个”或完整空态。API matchedCount 是该同摘要查询的准确总数，可单独展示。
- 首页 active 查询与主目录独立，不被归档前 100 条遮住。项目名称搜索/类型/归档由服务端执行，旧项目可直接搜到，不要求先手动翻完。
- 截止日期排序及阶段/暂停/负责人等依赖 `useLifecycleSummaries` 的高级筛选仍保留范围，不能移除或仅筛当前页冒充全部。首片可按既有“核对全部”流程依次取完同摘要目录，再有界读取各项目摘要；完成前保留待核对状态，出错不能显示确定零项。另一方案是后续服务端 lifecycle 联合查询，不在本片悄悄替换含义。
- 素材、方法、搜索、命令面板等项目选择器共用可搜索分页源；若暂不能同步迁移，则由兼容聚合适配器逐页获取且暴露 incomplete/error，而不是把首 100 项继续传成完整目录。侧栏显示近期列表可以有意限制，但必须命名为“近期”。
- 离线只标识“本机缓存 N 个”，不发送翻页请求，也不宣称没有其他项目。点击项目仍使用既有身份/权限 GET，目录存在不是后续写入授权。

## 5. 文件边界与验收

推荐独立新增 `domain/project_list.go`、`data/project_list.go`、`httpapi/project_list.go` 及对应真实 PG/HTTP 测试；共享 `server.go` 仅注册静态 `/projects/page`（在参数路由前），OpenAPI 单独小文件接注册。旧 `ListProjects` 暂不改。前端先新增 `projectListClient.ts` / `useProjectDirectory.ts`，再由 Root 分配 App/WorkspaceLanding 的窄接线，避免当前发布文件冲突。

必要验收：

1. 310 项夹具，最近 100 项归档，较老 20 项 active；首页实际显示 active，名称搜索可找到第 101/310 项；不写真实旧项目。
2. 0/1/50/51/100/101/310 项、相同 updatedAt/name 的稳定 ID tie-break；所有页无重复/遗漏，末页 nextCursor=null。
3. cursor 跨 actor/workspace/query/sort/limit、损坏与超期均拒绝；没有跨 scope 返回。
4. 两页之间新建、改名、归档/恢复、更新时间移动均 409；第一页面保留但不冒称最新，重读后排序完整。
5. 真实锁等待后撤权无数据返回；503不变空；离线缓存明确不完整；迟到请求不能污染切换后的工作区。
6. 浏览器首页、主目录筛选、旧项目选择器、加载更多、键盘与 320/390 布局；高级摘要筛选没有因分页悄悄降成页内。

本提案无模型调用，无项目或数据库写入，没有修复任何产品文件。
