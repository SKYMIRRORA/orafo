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
| `KnowledgeLibrary` 检索面板 | shipped | 查询框 + 结果区；引擎标「关键词检索替身」；404/不可达→标注回退；`knowledge_permission_unavailable`→**403**；401·403 **绝不**标成 model_input 成功 |
| 列表空态/失败文案 | shipped | 改走 `knowledgeLibraryListSurface`，与既有文案对齐并可测 |
| vitest | shipped | `knowledge-retrieve.test.ts` |
| 用户文案 | shipped | 中文产品语；无 tip / worktree / SHA / 内部轨名 |

**接线结论**：客户端**主路径**为真实 `POST /api/v1/knowledge/retrieve`（无 mock 主路径）。引擎文案固定为 **关键词检索替身（local_keyword_standin）**，绝不声称向量 RAG。`knowledge_permission_unavailable` 按管理员裁定映射 **HTTP 403**。仅当 HTTP 不可达/404 时显示连不上服务的标注回退（`modelInputSucceeded=false`）。列表/导入仍走既有 memes API。

## 2.1) 管理员 / Track A 纠偏（同分支 follow-up）

| 项 | 裁定 |
| --- | --- |
| 主路径 | 真实 POST retrieve；mock 不作主路径 |
| 引擎展示 | 关键词检索替身 / `local_keyword_standin`；禁止向量 RAG |
| `knowledge_permission_unavailable` | **HTTP 403**（按 code 优先于一般 forbidden） |
| `invalid_argument` | **HTTP 400** |
| `no_hit` | **HTTP 200** + `status=no_hit` |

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
| 有命中但无 model_input 许可 | **HTTP 403** + `code=knowledge_permission_unavailable`，**不得**带正文；UI：`permission-unavailable`，`modelInputSucceeded=false` |
| HTTP 不可达 / 未部署路由 | 404 或 network → UI：`not-wired` / `load-error`（标注回退，非 mock 主路径） |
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

## 8) 本地 tip（不 push）

- Batch1 初提交：`b0bcfe5cca97104190e4c1707270f2184a85d893`
- Follow-up（本纠偏）：`10ba01ce77c1778163916fe234b979ceca7a21e1`
- Batch1 handoff tip：`92557e0905103da6f3e1946e5fd19f4a6712e86c`
- Batch2 tip：c99d679378d669593c65ae5e4b4dbbc17d9b0245
- Batch2 handoff tip：`f6937727191359fb7217bf30a83b89583c8e525a`
- Batch3 tip：`8a1652da4109cab012e306c62d6e8aa0bab17947`

---

## Batch2（2026-10-30 Asia/Singapore）— 管理面薄片 + design-tokens 试点

对齐 Track A tip `2a1f908879745ddbd3d3571d5ee09e414e3021cb`（`.local/rag1-20261030`，未 push）：

| 契约项 | 本批 UI |
| --- | --- |
| `POST /api/v1/knowledge/retrieve` | 仍主路径；字段名不变 |
| `engine` | `local_keyword_standin` / 关键词检索替身；禁止向量 RAG |
| `knowledge_permission_unavailable` | HTTP **403**（code 优先）；`modelInputSucceeded=false` |
| `deniedOrUnknownMatched` | 有命中且计数 >0 时展示诚实旁注（仍不展示被拒正文） |
| PG keyword/tsvector | 后端能力；UI 不改声明为向量检索 |

### 交付

| 项 | 状态 | 说明 |
| --- | --- | --- |
| 列表 / 导入入口 | shipped | 空态/筛空可点「带来源导入」；工具栏导入在空库时强调 |
| 检索结果展示 | shipped | 命中列表 + `deniedOrUnknownMatched` 旁注 |
| design tokens | shipped | 从 design-std 复制 `docs/design/design-system.md` + `web/styles/design-tokens.css`；`globals.css` `@import`；仅 knowledge-library CSS 做 `--ds-*` 试点 |
| vitest | shipped | `knowledge-retrieve.test.ts` + `knowledge.test.ts` |
| 浏览器烟雾 | **主台未验** | 本机前端 :3000=200；对运行中后端 `POST /api/v1/knowledge/retrieve`=**404**（栈未挂 Track A 路由）。未对 rag-1 工作树做交互式浏览器 E2E |

### 变更文件

- `web/lib/orafo/knowledge-retrieve.ts`（`knowledgeRetrieveDeniedNote`）
- `web/lib/orafo/knowledge-retrieve.test.ts`
- `web/components/knowledge-library.tsx`
- `web/components/knowledge-library.css`（`--ds-*` 试点）
- `web/styles/design-tokens.css`（新，自 design-std）
- `web/app/globals.css`（import tokens）
- `docs/design/design-system.md`（新，自 design-std）
- `docs/design/2026-10-30-frontend-design-standard-libtv.md`（新，自 design-std）
- `docs/handoffs/R-1030-rag-track-b.md`（本段）

未改：backend · payments · G-04 · Decision · GPU · harness · o6 / mod-* / personal-agent-workspace。不 push / 不 PR / 不 amend BOM 历史。

### 验证

```text
npx vitest run lib/orafo/knowledge-retrieve.test.ts lib/orafo/knowledge.test.ts
```

（在 `web/` 执行）→ **24 passed**（Asia/Singapore 2026-10-30）。

### Residuals / 需 orafo管理员

1. 运行中本地栈 retrieve=404：需把 Track A Batch2 路由挂进主台后再做浏览器 E2E（200/no_hit/403 permission_unavailable）。
2. 检索入口是否也要出现在短剧创作区旁（仍仅知识库页内）— 待管理员定。
3. 非 `model_input` purpose 仍不开放 UI 切换（与 Track A 一致）。
4. design-tokens 试点仅 knowledge-library；全站 `--ds-*` 归 design-std / 后续批。


---

## Batch3（2026-10-30 Asia/Singapore）— `--ds-*` 续试点 + purpose 诚实说明

### 管理员裁定（本批锁定）

| 项 | 裁定 |
| --- | --- |
| 主台 Track A retrieve 烟雾 | **延期** — 不做假浏览器 E2E；retrieve 仍 404 时保持 **主台未验** |
| 检索入口是否放在短剧创作旁 | **不加** — 仅知识库页内 |
| 全站 `--ds-*` | **归 design-std 范围** — Track B 仅继续 knowledge-library 薄试点 |

### 交付

| 项 | 状态 | 说明 |
| --- | --- | --- |
| `--ds-*` 试点续 | shipped | `knowledge-library.css` 续把 heading / discovery / search / filters / meme / detail / evergreen / purpose 注记接到 `--ds-*`（仍带 shell fallback）；非整页重绘、不全站 |
| 非 `model_input` purpose | shipped | **不提供**用途切换控件；文案诚实说明「当前仅按模型输入用途检索；本页不提供其他用途切换」；请求仍固定 `purpose=model_input` |
| 403 / `local_keyword_standin` / 关键词检索替身 | 保持 | 不声称向量 RAG；`knowledge_permission_unavailable` 仍按 HTTP 403 映射；`modelInputSucceeded` 规则不变 |
| vitest | shipped | `knowledge-retrieve.test.ts` + `knowledge.test.ts`（见验证） |
| 浏览器 | **主台未验** | 与裁定一致：主栈未挂 Track A 时不伪造 E2E |

### 变更文件

- `web/lib/orafo/knowledge-retrieve.ts`（`purposeFixedNote`）
- `web/lib/orafo/knowledge-retrieve.test.ts`（purpose 固定 / 无切换控件断言）
- `web/components/knowledge-library.tsx`（展示 purpose 注记；无 select/switch）
- `web/components/knowledge-library.css`（Batch3 `--ds-*` 续试点 + purpose 注记样式）
- `docs/handoffs/R-1030-rag-track-b.md`（本段）

未改：backend · payments · G-04 · Decision · GPU · harness · o6 / mod-* / personal-agent-workspace。不 push / 不 PR / 不 amend BOM 历史。不在用户文案写 tip / worktree / SHA。

### 验证

```text
npx vitest run lib/orafo/knowledge-retrieve.test.ts lib/orafo/knowledge.test.ts
```

（在 `web/` 执行）

### Residuals / 需 orafo管理员

1. 主台 retrieve 路由合入后的真实浏览器核对仍延期（本批不代验）。
2. 全站 `--ds-*` 仍归 design-std；本批不扩到 knowledge-library 以外。
3. 其他 purpose（非 `model_input`）若未来开放，需管理员另定契约与文案；本批 UI **故意不提供**切换。

### 本地 tip（不 push）

- Batch3 substantive：`8a1652da4109cab012e306c62d6e8aa0bab17947`
- Batch4 tip：`8a26ae5140213859dc240d7151d224d260d515a6`
---

## Batch4（2026-10-30 Asia/Singapore）— 管理面上传/列表/归档失败 + 空库诚实

### 管理员裁定（本批锁定，未改）

| 项 | 裁定 |
| --- | --- |
| 主台 Track A retrieve 烟雾 | **延期** — 保持 **主台未验**；不伪造绿 |
| 检索入口是否放在短剧创作旁 | **不加** |
| 全站 `--ds-*` | **归 design-std** — 仅继续 knowledge-library 薄试点 |

### Track A Batch4 lifecycle

- 核对 `.local/rag1-20261030` tip（当时仍为 retrieve mig/PG 批；**未见**独立 Batch4 upload/list/delete lifecycle 契约）。
- **本批为 UI-only**：对照既有 meme 契约实现诚实态，**不发明**新 endpoint，不把软归档伪装成硬删除成功。

| 既有契约 | UI 映射 |
| --- | --- |
| `POST /knowledge/memes/import` | 上传/导入失败表面（`knowledgeUploadFailureMessage`） |
| `GET /knowledge/memes` | 列表失败 / 无权 / 空库（`knowledgeLibraryListSurface`） |
| `PATCH ... status=archived` | 归档（软删除）失败表面（`knowledgeDeleteFailureMessage`）；文案明确不是硬删除接口 |

### 交付

| 项 | 状态 | 说明 |
| --- | --- | --- |
| 上传失败诚实 | shipped | 403/409/4xx 确定拒绝 vs 不确定未确认；不确定不声称导入成功 |
| 列表失败 / 无权 | shipped | `load-error` / `no-permission`；不把失败当列表已加载 |
| 空库 | shipped | `empty` 文案区分空库 ≠ 检索失败 ≠ 向量索引；筛空注明 ≠ 空库 |
| 归档失败诚实 | shipped | 失败不声称已删除；保留原列表 |
| `--ds-*` 薄续 | shipped | empty / manage-status 接到 `--ds-*`（仍带 fallback）；不全站 |
| 403 / `local_keyword_standin` / 关键词检索替身 / purpose-fixed | 保持 | Batch1–3 规则不变 |
| vitest | shipped | `knowledge-retrieve.test.ts` + `knowledge.test.ts` → **27 passed** |
| 浏览器 | **主台未验** | 与裁定一致 |

### 变更文件

- `web/lib/orafo/knowledge-retrieve.ts`（`knowledgeManageCopy` / upload·delete failure / list surface 空库·无权）
- `web/lib/orafo/knowledge-retrieve.test.ts`
- `web/components/knowledge-library.tsx`
- `web/components/knowledge-library.css`（Batch4 `--ds-*` 薄试点）
- `docs/handoffs/R-1030-rag-track-b.md`（本段）

未改：backend · payments · G-04 · Decision · GPU · harness · o6 / mod-* / personal-agent-workspace。不 push / 不 PR / 不 amend BOM 历史。不在用户文案写 tip / worktree / SHA。

### 验证

```text
npx vitest run lib/orafo/knowledge-retrieve.test.ts lib/orafo/knowledge.test.ts
```

（在 `web/` 执行）→ **27 passed**（Asia/Singapore 2026-10-30）。

### Residuals / 需 orafo管理员

1. 主台 retrieve 路由合入后的真实浏览器核对仍延期（本批不代验；**主台未验**）。
2. Track A 若后续落地独立 lifecycle（真上传/硬删除等），需管理员给出契约后再改 UI；本批刻意不发明。
3. 全站 `--ds-*` 仍归 design-std；本批不扩到 knowledge-library 以外。

### 本地 tip（不 push）

- Batch4 substantive：`8a26ae5140213859dc240d7151d224d260d515a6`

---

## Batch5（2026-10-30 Asia/Singapore）— 检索结果区硬化 + `--ds-*` 薄试点收尾

### 管理员裁定（本批锁定，未改）

| 项 | 裁定 |
| --- | --- |
| 主台 Track A retrieve 烟雾 / E2E | **延期** — 保持 **主台未验**；不伪造绿 |
| 硬删除 / 独立上传 UI | **等 Track A 真实契约** — 继续软归档 `PATCH status=archived` |
| 全站 `--ds-*` | **归 design-std** — 本批仅收尾 knowledge-library 薄试点 |
| 短剧创作区旁检索入口 | **不加** |
| 引擎展示 | 关键词检索替身 / `local_keyword_standin`；禁止向量 RAG |

### Track A Batch4 tip 对齐（rag-1 `77d8cc84cb56b6adb84dd5437e84cff397189b1e`）

| 契约项 | 本批 UI |
| --- | --- |
| `engine` | 仍 `local_keyword_standin` / 关键词检索替身 |
| `matchStrategy` | **必展示** const `strpos_and_tsvector_simple` + 诚实 CJK 注：子串 strpos；`tsvector(simple)` 仅排序脚手架，**不是**分词/NLP 引擎 |
| `indexFailedMatched` | 有计数时展示诚实旁注（不发明命中、不伪装成功） |
| `knowledge_permission_unavailable` | 仍 HTTP **403** → `permission-unavailable` |
| `knowledge_unavailable` | HTTP **400** → 新表面 `unavailable`（允许匹配但分块/索引失败；无假命中） |
| 空库 / 词面未命中 | HTTP **200** `status=no_hit` → 诚实无命中文案（空库 ≠ 检索失败 ≠ 向量） |
| purpose | 仍固定 `model_input` + 无切换注记 |

### 交付

| 项 | 状态 | 说明 |
| --- | --- | --- |
| 检索结果区硬化 | shipped | no_hit / 403 permission / 400 unavailable / load-error / not-wired 文案与状态样式区分；`modelInputSucceeded` 规则不变 |
| `matchStrategy` / `indexFailedMatched` | shipped | 客户端类型 + copy helpers + 结果区展示 |
| `--ds-*` 薄试点收尾 | shipped | knowledge-library.css 检索诚实态 / toolbar / message 接到 `--ds-*`（仍带 fallback）；**不全站** |
| vitest | shipped | `knowledge-retrieve.test.ts` + `knowledge.test.ts` → **29 passed** |
| 浏览器 | **主台未验** | 与裁定一致 |

### 变更文件

- `web/lib/orafo/knowledge-retrieve.ts`
- `web/lib/orafo/knowledge-retrieve.test.ts`
- `web/components/knowledge-library.tsx`
- `web/components/knowledge-library.css`
- `docs/handoffs/R-1030-rag-track-b.md`（本段）

未改：backend · payments · G-04 · Decision · GPU · harness · o6 / mod-* / personal-agent-workspace。不 push / 不 PR / 不 amend BOM 历史。不在用户文案写 tip / worktree / SHA。

### 验证

```text
npx vitest run lib/orafo/knowledge-retrieve.test.ts lib/orafo/knowledge.test.ts
```

（在 `web/` 执行）→ **29 passed**（Asia/Singapore 2026-10-30）。

### Track B UI 范围结论

**CLEAR pending admin residuals** — Track B 知识库管理面 + 检索对话入口的诚实 UI 薄片（列表/导入/归档失败诚实、检索 no_hit·403·400·引擎替身·matchStrategy·indexFailed、purpose 固定、`--ds-*` 薄试点）在本工作树内已交付完毕。

仍留给管理员 / 其他轨（**不**阻塞本轨 UI CLEAR）：

1. **主台 E2E / 浏览器核对** — 延期；**主台未验**（等主栈挂 Track A 后再验，不伪造绿）。
2. **硬删除 / 独立上传 UI** — 等 Track A 真实 lifecycle 契约；本轨继续软归档。
3. **全站 `--ds-*`** — 归 design-std；本轨试点止于 knowledge-library。
4. 非 `model_input` purpose 若未来开放 — 需管理员另定；UI 故意不提供切换。

### 本地 tip（不 push）

- Batch4 tip HEAD：`61132af5013e486387588801fbc6420e380e2a44` / substantive `8a26ae5140213859dc240d7151d224d260d515a6`
- Batch5 substantive：`58ca088600791f3d1d85396d79b58e3d64ceeb71`
- Batch5 tip HEAD：`2384225d8a78752845e43eb2ad96c8143943663a`
