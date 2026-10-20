# 项目目录分页合同 v2

2026-09-22。基于 `project-list-pagination-proposal.md` 的 Root 裁决，实现后端与独立客户端；App/首页接线和部署由 Root 另行完成。旧 `/projects` 不变。

## HTTP

`GET /api/v1/projects/page`，全部成功/错误 no-store。请求仅接受一次出现的 status/kind/q/sort/limit/cursor；未知、重复或编码异常拒绝。默认 all/all/空查询/updated/50；limit 1–100。q trim 后最多 200 码点、800 UTF-8 字节，拒控制字符；名称字面大小写不敏感子串搜索，百分号、下划线、反斜杠不作为通配符。

```ts
type ProjectPage = {
  scope: { workspaceId: string; userId: string };
  projects: Project[];
  query: {
    status: 'all' | 'active' | 'archived';
    kind: 'all' | 'blank' | 'visual' | 'narrative' | 'audio';
    q: string;
    sort: 'updated' | 'name';
    limit: number;
  };
  nextCursor: string | null;
  hasMore: boolean;
  catalogDigest: string;
  matchedCount: number;
  checkedAt: string;
};
```

scope 由认证后的服务端 Principal 写入，不接受客户端 scope 参数；空目录也必须有真实 workspaceId/userId。错误响应不带旧目录或 scope 数据。

筛选在 SQL LIMIT 前完成。updated 按 updated_at DESC、id DESC；name 按 name COLLATE C ASC、id ASC。每页读取 limit+1 判定下一页，matchedCount 来自同一只读事务。读取末尾用同 deadline 新 Pool 查询再次检查成员。

版本 `workspace-project-catalog-v2` 游标绑定 actor/workspace、membership ID/revision/role、空/read/write 权限标记、查询/limit、目录摘要、真实末项、首次起算15分钟期限。游标 canonical base64url JSON 最长8192字节，不包含会话令牌、CSRF或供应商密钥，也不授予权限。每页流式散列完整目录，应用预算50000行/16MiB、协作deadline5秒。跨页目录或成员修订变化409 `project_list_changed`；非法/跨范围/过期游标400；撤权403；不能完整读取503 `project_list_unavailable`。不会把失败转为空页。

Project 当前列表 DTO 保留 Go 实际15字段，包括 tags 数组；defaultBranchId 可能为空字符串、branchHeadRevision 可能为0（完整Snapshot才补齐）。客户端不能假造这些值，亦不能因目录字段未补齐拒绝真实项目。status 保留原非空/空字符串类型，active 筛选只按 != archived，不偷换生命周期状态。

## 完整目录客户端

```ts
type ProjectDirectoryScope = { workspaceId: string; userId: string };
function fetchCompleteProjectDirectory(
  scope: ProjectDirectoryScope,
  options: { signal?: AbortSignal; isCurrent: () => boolean }
): Promise<Project[]>;
```

客户端固定查询 all/all/q空/updated/limit100，最多500请求页、50000项目。isCurrent 必传，应包含调用方单向递增 generation 与账号/workspace 校验，不能只比较可返回原值的字符串来抵挡 A→B→A。每次请求前与每次 await 后重查 guard/signal，失效抛 AbortError。scope 在开始时复制，后续调用方修改输入对象也不能重新解释已发请求。

每页严格核对字段、权威scope、完整查询、DTO身份/整数/日期、摘要、matchedCount及游标标记。全程拒绝重复项目ID，包括相同修订的重复；不静默去重。验证跨页更新时间及ID顺序，时间比较保留微秒/纳秒精度。仅在 terminal nextCursor=null 且实际累计数量等于 matchedCount 时返回整个数组；没有半份结果回调、缓存读写或自动重试。

HTTP 400/401/403/409/503保持ApiError；同200各页摘要/总数变化视为409要求重新读取。网络异常原样抛出。上层仅在真实离线策略下使用既有 cachedProjects，不能把400/403/409/503或DTO失败转换成缓存成功。上层负责账号变化时撤销旧query及清理不再受权的显示。

## 冻结与证据

初版后端冻结保留在 `evidence/project-list-backend-20260922/frozen-files.json`。v2另存 `frozen-files-v2.json` 与 `client-frozen-files-v2.json`，未覆盖政策冻结或初版分页。

v2真实PG/HTTP38项（12顶层）通过，0失败/跳过，证据 `evidence/project-list-backend-2026-09-22T04-14-08-723Z/result.json`。客户端54项模拟HTTP定点通过及studio tsc通过，证据 `evidence/project-list-backend-20260922/client-tests-v2-final2.json`。500页/50000项目上限为客户端模拟数据验证，不冒充真实50000项目数据库或生产性能验收。
<!-- Frontend v3 request-scope supplement: 2026-09-22 -->

## 前端 v3：迟到认证响应的请求边界

完整目录客户端向共享 `api` 传可选的同一请求代次守卫。共享 `api` 在请求前、fetch 完成/失败后、成功/失败 JSON body 完成后重新核验；401/403 全局认证事件发生前必须仍属于当前请求。旧账号、旧角色或 A→B→A 的旧代次回应只产生 `AbortError`，不能先清除新会话再由上层忽略。未使用第三参数的既有 API 调用保持行为。此补丁不声称已经修复其他认证入口的异步时序。
