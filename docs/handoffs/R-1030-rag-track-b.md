# R-1030 RAG Track B · rag-2 Batch1 审计与交接

时区：Asia/Singapore（2026-10-30）  
工作树：`orafo/.local/rag2-20261030` · 分支 `rag2/track-b-ui`  
范围：创作知识库 **管理面 + 检索对话入口**（列表 / 导入 / 详情选择 / 检索框与结果 / 空态 / 读取失败 / 无权限诚实）  
禁区：payments · G-04 · Decision · GPU · harness · o6 canvas locks · mod-* · personal-agent-workspace · **后端 knowledge packages（不改）** · **不 push / 不 PR**

## 1) 当前状态（审计）

| 表面 | 已有能力 | 缺口（Batch1 前） |
| --- | --- | --- |
| `KnowledgeLibrary`（`view=knowledge` 创作知识库） | 热梗列表、筛选、详情、导入、核验、model_input 许可、选灵感写短剧；空态/读取失败已有中文文案 | 无独立「知识检索」对话入口；列表空态文案未抽成可测 surface |
| `web/lib/orafo/knowledge.ts` | memes CRUD / refresh / automation / permission journal | 无 `POST /knowledge/retrieve` 客户端 |
| 导航 | `page.tsx` 已挂 `knowledge` = 创作知识库 | — |
| 检索 API（Track A） | 契约在 sibling 工作树起草：`POST /knowledge/retrieve`，`purpose=model_input`，keyword stand-in | **本工作树后端未含路由**；UI 须对未接线诚实，禁止伪装成功 |

设计依据：`docs/design/2026-10-23-创作团队系统/03-语料知识库与创作机制.md`（rights: analyze/index/model_input…）、`docs/design/2026-10-18-drama-trend-knowledge.md`、`docs/help/articles/knowledge-and-inspiration.md`、`docs/testing/2026-10-26-knowledge-inspiration-permission.md`。

设计标准 libtv：本批开始时本工作树 **无** `docs/design/2026-10-30-frontend-design-standard-libtv.md`；视觉对齐既有 studio 暗色卡片，未另造设计系统。

## 2) 本批交付（诚实薄片）

| 项 | 状态 | 说明 |
| --- | --- | --- |
| 审计交接本文 | shipped | 表面 / 缺口 / 接线结论 |
| `knowledge-retrieve.ts` | shipped | 请求/响应类型、客户端、`knowledgeRetrieveSurface` / 错误映射、列表空态 surface |
| `KnowledgeLibrary` 检索面板 | shipped | 查询框 + 结果区；404→「检索接口尚未接线」；`knowledge_permission_unavailable` / 401·403 **绝不**标成 model_input 成功 |
| 列表空态/失败文案 | shipped | 改走 `knowledgeLibraryListSurface`，与既有文案对齐并可测 |
| vitest | shipped | `knowledge-retrieve.test.ts` |
| 用户文案 | shipped | 中文产品语；无 tip / worktree / SHA / 内部轨名 |

**接线结论**：客户端按 Track A 契约调用真实 `POST /knowledge/retrieve`。因本仓库 tip **尚未合入** Track A 路由，运行时常见 404 → 用户可见 **「检索接口尚未接线」**（`modelInputSucceeded=false`）。不是假成功；列表/导入仍走既有 memes API。

## 3) 变更文件

- `web/lib/orafo/knowledge-retrieve.ts`（新）
- `web/lib/orafo/knowledge-retrieve.test.ts`（新）
- `web/components/knowledge-library.tsx`（检索面板 + list surface）
- `web/components/knowledge-library.css`（检索面板样式）
- `docs/handoffs/R-1030-rag-track-b.md`（本文件）

未改：backend · payments · G-04 · Decision · GPU · harness · o6 / mod-* / personal-agent-workspace。

## 4) 给 Track A（rag-1）的 UI 契约假设

| 项 | UI 期望 |
| --- | --- |
| 方法/路径 | `POST /api/v1/knowledge/retrieve`（经现有 `api` 前缀） |
| Body | `{ query: string, purpose: "model_input", limit?: 1..20 }`；空 query → `invalid_argument` |
| 200 | `{ status: "ok" \| "no_hit", engine: "local_keyword_standin", query, purpose, hits[], matchedDocuments, deniedOrUnknownMatched }` |
| Hit | `{ chunkId, field, text, score, reference: { knowledgeId, revision, documentDigest, permissionRevision, permissionDigest } }` |
| 无词面命中 | 200 + `status=no_hit` + `hits=[]`（UI：`no-hit`） |
| 有命中但无 model_input 许可 | **错误** `code=knowledge_permission_unavailable`，**不得**带正文；UI：`permission-unavailable`，`modelInputSucceeded=false` |
| 未部署路由 | 404 → UI：`not-wired`（「检索接口尚未接线」） |
| 无会话/无权限 | 401/403 → UI：`no-permission` |
| Cache | `Cache-Control: private, no-store`（UI 不缓存成功假象） |

## 5) 下一批建议

1. Track A 路由合入后，用真实 200/no_hit/permission_unavailable 做一次浏览器核对。
2. 可选：检索结果旁展示 `deniedOrUnknownMatched` 计数（仍不展示正文）。
3. 若 design-std libtv 合入，再对齐检索面板间距/字号 token。
4. E2E：未接线 / 无命中 / 无许可 / 有命中打开原条目。

## 6) Blockers / 需 orafo管理员拍板

- 工程：检索 **端到端** 依赖 Track A 合入；本批 UI 已对未接线诚实。
- 产品：检索入口是否也要出现在短剧创作区旁（本批只在知识库页内）；若需要，请 orafo管理员定位置与文案。
- 产品：Batch1 仅 `purpose=model_input`；其他 purpose 是否后续开放，请管理员定，UI 暂不提供切换。

## 7) 验证命令（本地）

```text
npx vitest run lib/orafo/knowledge-retrieve.test.ts lib/orafo/knowledge.test.ts
```

（在 `web/` 目录执行）
