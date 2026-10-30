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
| vitest | shipped | `knowledge-retrieve.test.ts` + `knowledge.test.ts` → **37 passed** |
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
- Batch5 tip HEAD：`df6d95580d597278a08fe4c5e470fc6197da30b6`


---

## Batch6（2026-10-30 Asia/Singapore）— 详情/列表空错残留诚实 + 软归档占位

### 管理员裁定（本批锁定，未改）

| 项 | 裁定 |
| --- | --- |
| 主台 Track A retrieve / E2E | **延期** — 保持 **主台未验**；不伪造绿 |
| 硬删除 | **等 Track A** — DELETE 仍 `not_implemented`；UI 不把 404 当已删除 |
| 全站 `--ds-*` / payment / G-04 / Decision / GPU / harness | **不碰** |
| 短剧创作区旁检索入口 | **不加** |
| purpose | 仍固定 `model_input`；**无切换** |
| 引擎 | 关键词检索替身 / `local_keyword_standin`；禁止向量 RAG |

### Soft-archive vs rag-1 Batch5 tip

- 核对 `.local/rag1-20261030`：committed tip 仍为 Batch4 `77d8cc84cb56b6adb84dd5437e84cff397189b1e`；Batch5（OpenAPI honesty + soft archive 文档 + DELETE/upload `not_implemented`）仅在 **未提交工作区**，**无 Batch5 tip SHA**。
- 因此本批软归档 UI = **honest placeholder（待后端）**：按钮禁用并标「归档这条记录（待后端）」；详情注记说明不会假装归档成功 / 不会把 404 当已归档。
- **未**把占位伪装成接线成功。待 rag-1 Batch5 tip 提交后，将 `KNOWLEDGE_SOFT_ARCHIVE_UI_MODE` 切到 `wired` 再走真实 `PATCH status=archived`。

### 交付

| 项 | 状态 | 说明 |
| --- | --- | --- |
| unavailable vs no_hit | shipped | 文案互斥区分；200 空 hits 且 `indexFailedMatched>0` → 客户端映射 `unavailable`（非 no_hit） |
| `indexFailedMatched` | shipped | 结果区旁注保持；unavailable 也可展示 matchStrategy 注 |
| 列表空库诚实 | shipped | empty 详情明确：空库 ≠ no_hit ≠ unavailable |
| 详情空错诚实 | shipped | 待补充 ≠ 检索无命中 ≠ 索引不可用；软归档占位注记 |
| 软归档 UI | **placeholder** | 待后端；404/`not_implemented` → `deleteNotImplemented`，永不假成功 |
| Batch1–5 诚实 | 保持 | 403 permission / standin / matchStrategy / purpose 无切换 |
| vitest | shipped | `knowledge-retrieve.test.ts` + `knowledge.test.ts` → **35 passed** |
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

（在 `web/` 执行）→ **35 passed**（Asia/Singapore 2026-10-30）。

### 测点（Batch6）

1. 软归档按钮文案含「待后端」、`disabled`、不触发 `review(..., archived)`。
2. 详情 `data-soft-archive-mode=placeholder` 注记：不假装归档成功 / 不把 404 当已归档。
3. retrieve `kind=no-hit` 且 `indexFailedMatched=0` → `data-empty-distinction=no_hit`；文案含「不是索引不可用」。
4. retrieve 空 hits + `indexFailedMatched>0`（或 HTTP 400 `knowledge_unavailable`）→ `kind=unavailable` / `data-empty-distinction=unavailable`；文案含「不是无命中」；`modelInputSucceeded=false`。
5. `indexFailedMatched>0` 旁注仍展示且不声称检索成功。
6. 列表空库详情含「不等于检索无命中 / 不等于索引不可用」。
7. 详情「待补充」注：不是检索无命中、不是索引不可用。
8. DELETE/`not_implemented`/404 → `deleteNotImplemented`；永不「已删除成功」。
9. 403 `knowledge_permission_unavailable` / 关键词替身 / matchStrategy 注 / purpose 固定无切换 — Batch1–5 回归。
10. 用户可见文案无 tip / worktree / SHA / rag-* / Batch* 内部词。

### Residuals / 需 orafo管理员

1. **主台 E2E** 仍延期（**主台未验**）。
2. rag-1 **Batch5 tip 提交后**再把软归档从 placeholder 切到 wired（真实 PATCH archived）；硬删除仍等 Track A。
3. 全站 `--ds-*` 仍归 design-std。
4. 非 `model_input` purpose 仍不开放 UI 切换。

### 本地 tip（不 push）

- Batch5 tip HEAD：`df6d95580d597278a08fe4c5e470fc6197da30b6` / substantive `58ca088600791f3d1d85396d79b58e3d64ceeb71`
- Batch6 substantive：（superseded by WIRE `dba35b42267615077fa2666541c736b369f476e2`；placeholder parent `383174f1e2a5fab781cd16fbe701c8e1ee43ff34`）
- Batch6 tip HEAD：（placeholder era；WIRE tip `9047462431fd3d3112044977107d9b4e8141867e`）


---

## Batch6 follow-up（2026-10-30 Asia/Singapore）— soft-archive **WIRE**

### Alignment（Track A tips — BOTH）

| Tip | SHA | Contract used by Track B |
| --- | --- | --- |
| Soft-archive + stubs | `050c2b5e44b7c6275d10296d8f6d60cffe5224e0` | `PATCH /knowledge/memes/{id}` `status=archived` → real soft archive；`DELETE …/memes/{id}` → 404 `not_implemented`；`POST /knowledge/upload` → 404 `not_implemented` |
| Error codes + archived exclusion | `1dee7127e7d34bcc5c71514db989b7c50199aa0d` | OpenAPI `x-orafo-knowledge-error-codes`；default/`status=verified` list 不含 archived 为 live；retrieve corpus = verified+unexpired only；`status=archived` 仅管理视图 |

Placeholder tip `383174f1e2a5fab781cd16fbe701c8e1ee43ff34`（Batch6 empty-error honesty + soft-archive **placeholder**）为本 follow-up 的 **parent**，已被本批 **WIRE** 提交 supersede（不 amend）。

### 产品 UX（空 / 加载 / 失败 / archived）

- 软归档按钮：`KNOWLEDGE_SOFT_ARCHIVE_UI_MODE='wired'` → 可提交 → 真实 `knowledge.review(..., 'archived')`（PATCH）；成功/失败诚实映射；**永不**假装硬删除成功。
- 硬删除 / 专用上传：工具栏注记 + failure map → `not_implemented` / 404 诚实空态；继续用「带来源导入」与软归档。
- 列表：`filter=archived` 空态用管理视图文案（`archivedFilterEmpty*`），**不等于**普通空库，也不等于 retrieve `no_hit` / `unavailable`。
- 检索：`knowledge_unavailable` / `indexFailedMatched` ≠ `no_hit`；archived 条目不在可检索语料（后端 tip；前端不伪造 hits）。

### Error-code 客户端廉价映射（对齐 tip `1dee7127e7…`）

| Error.code | HTTP | Client surface |
| --- | --- | --- |
| `knowledge_permission_unavailable` | 403 | retrieve → permission-unavailable |
| `knowledge_unavailable` | 400 | retrieve → unavailable |
| `not_implemented` | 404 | manage upload/delete → notImplemented copy |
| `invalid_argument` | 400 | retrieve empty-query / upload invalid |
| `forbidden` | 403 | no-permission |
| `not_found` | 404 | retrieve not-wired；delete → notImplemented honesty |
| `revision_conflict` | 409 | manage conflict；retrieve load-error+retry |
| `unauthenticated` | 401 | no-permission（与 unauthorized 同路径） |

### 交付

| 项 | 状态 | 说明 |
| --- | --- | --- |
| 软归档 UI | **wired** | PATCH status=archived；诚实 success/fail |
| DELETE / dedicated upload | shipped | 404 `not_implemented` 空/失败态 |
| archived 列表空态 | shipped | 管理视图 ≠ 空库 |
| Error-code aliases | shipped | revision_conflict / unauthenticated 等 |
| Batch6 placeholder 诚实空错 | 保持 | unavailable vs no_hit；详情待补充注 |
| vitest | shipped | `knowledge-retrieve.test.ts` + `knowledge.test.ts` → **37 passed** |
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

（在 `web/` 执行）→ **37 passed**（Asia/Singapore 2026-10-30）。

### 测点（Batch6 WIRE）

1. `KNOWLEDGE_SOFT_ARCHIVE_UI_MODE==='wired'`；按钮可点、文案「归档这条记录」、触发 `review(..., 'archived')`（PATCH）；详情 `data-soft-archive-mode=wired`。
2. 软归档失败：403/401/`unauthenticated` → 无权限文案；409/`revision_conflict` → 冲突；404/`not_implemented` → 硬删除未实现；**永不**「已删除成功」。
3. 专用上传 `not_implemented` → `uploadNotImplemented`；工具栏注记含 dedicated-upload + hard-delete。
4. 列表 `filter=archived` 且 0 条 → 管理视图空态（≠ 空库 title）。
5. 默认/已核验筛选不把 archived 当 live（client `filterKnowledgeMemes` + 后端 tip）。
6. retrieve `no_hit`（indexFailed=0）与 `unavailable`（indexFailed>0 / `knowledge_unavailable`）互斥；不伪造 hits。
7. retrieve `unauthenticated`→no-permission；`revision_conflict`→load-error+retry。
8. 403 `knowledge_permission_unavailable` / 关键词替身 / matchStrategy / purpose 固定 — Batch1–5 回归。
9. 用户可见文案无 tip / worktree / SHA / rag-* / Batch* 内部词。
10. placeholder 路径仅作测试/回退：`knowledgeSoftArchiveSurface('placeholder')` 仍禁用。

### Residuals / 需 orafo管理员

1. **主台 E2E** 仍延期（**主台未验**）。
2. 硬删除 / 二进制专用上传仍等 Track A 实现（当前诚实 404）。
3. 全站 `--ds-*` 仍归 design-std。
4. 非 `model_input` purpose 仍不开放 UI 切换。

### 本地 tip（不 push）

- Batch5 tip HEAD：`df6d95580d597278a08fe4c5e470fc6197da30b6` / substantive `58ca088600791f3d1d85396d79b58e3d64ceeb71`
- Batch6 placeholder（superseded parent）：`383174f1e2a5fab781cd16fbe701c8e1ee43ff34`
- Batch6 WIRE substantive：`dba35b42267615077fa2666541c736b369f476e2`
- Batch6 WIRE tip HEAD：`9047462431fd3d3112044977107d9b4e8141867e`
- Align Track A：`050c2b5e44b7c6275d10296d8f6d60cffe5224e0` + `1dee7127e7d34bcc5c71514db989b7c50199aa0d`

---

## Batch7(2026-10-30 Asia/Singapore) — CLEAR inventory（无实质 UI 缺口）

### 对齐 Track A Batch7 tip（retrieve/list CLEAR）

| Tip | SHA | Contract used by Track B |
| --- | --- | --- |
| Track A Batch7 CLEAR | `e141fa47ff7bc3e6822e1d1cfb6a38db3971670f` | Final retrieve/list contract below |
| Soft-archive + stubs (prior) | `050c2b5e44b7c6275d10296d8f6d60cffe5224e0` | PATCH `status=archived`; DELETE/upload → 404 `not_implemented` |
| Error codes + archived exclusion (prior) | `1dee7127e7d34bcc5c71514db989b7c50199aa0d` | `x-orafo-knowledge-error-codes`; live list/corpus hides archived |
| Track B Batch6 WIRE tip HEAD | `8261c3209d0cedec365ab6a913c36a880abe1fb5` | Soft-archive UI already wired; starting point this batch |

**Track A final contract（UI 已对照，无缺口）**：

| Item | Track A | Track B UI |
| --- | --- | --- |
| engine | `local_keyword_standin` | copy/engine label；从不宣称向量 RAG |
| matchStrategy | `strpos_and_tsvector_simple`（CJK=strpos only，非分词器） | `KNOWLEDGE_RETRIEVE_MATCH_STRATEGY` + 诚实 note |
| 200 | `ok` \| `no_hit` | surface `ok` / `no-hit`；`modelInputSucceeded` 仅 hits |
| 403 | `knowledge_permission_unavailable` | `permission-unavailable`；`modelInputSucceeded=false` |
| 400 | `knowledge_unavailable` \| `invalid_argument` | `unavailable` / `empty-query`；indexFailed>0 ≠ no_hit |
| 404 | `not_implemented`（hard DELETE + dedicated upload） | manage failure map + 入口 `knowledgeUnimplementedManageNote`；从不假造成功 |
| soft-archive | PATCH `status=archived` | `KNOWLEDGE_SOFT_ARCHIVE_UI_MODE='wired'` → `review(..., 'archived')` |
| live corpus / list | verified+unexpired；default/verified 隐藏 archived | client filter + archived 空态标题；`filter=archived` ≠ 普通空库 / ≠ no_hit |
| OpenAPI | `x-orafo-knowledge-error-codes` + `x-orafo-knowledge-retrieve-outcomes` | UI 按运行时 code/status 映射；不解析 OpenAPI 扩展表 |

### Gap sweep 结论

对 knowledge list + retrieve entry 的 empty · loading · fail · archived · upload/delete `not_implemented` 做薄扫后：**无真实产品缺口**。不发明工作。

已覆盖（Batch1–6 + 本批对照）：

1. list：loading / load-error / no-permission / empty corpus / filtered-empty（含 query、status、**archived manage-view**）
2. retrieve：idle / loading / ok / no-hit / unavailable / permission-unavailable / no-permission / not-wired / load-error / empty-query
3. archived ≠ ordinary empty；no_hit ≠ unavailable（`data-empty-distinction` + copy）
4. soft-archive WIRE；hard-delete / dedicated-upload 诚实 `not_implemented`（失败映射 + 导入入口 note）
5. purpose 固定 `model_input`；无 purpose switch；knowledge-library `--ds-*` 试点不扩 sitewide
6. 主台未验保持 **WAITING**

### 本批改动

| 项 | 状态 | 说明 |
| --- | --- | --- |
| UI / CSS / retrieve client | **无代码改动** | 对照 Track A `e141fa47…` CLEAR 后无缺口 |
| handoff | shipped | 本 CLEAR inventory + Track A tip 记录 |
| vitest | shipped | `knowledge-retrieve.test.ts` + `knowledge.test.ts` → **37 passed** |
| 主台验收 | **WAITING** | 未验；不假装 E2E |

### 测点（Batch7 CLEAR）

1. HEAD 起于 Batch6 WIRE tip `8261c3209d…`；本批无 web 源码 diff。
2. `KNOWLEDGE_SOFT_ARCHIVE_UI_MODE==='wired'`；`KNOWLEDGE_RETRIEVE_MATCH_STRATEGY==='strpos_and_tsvector_simple'`；purpose=`model_input`。
3. Error-code 映射仍覆盖：permission_unavailable / knowledge_unavailable / not_implemented / invalid_argument / forbidden / not_found / revision_conflict / unauthenticated。
4. archived filter empty → `archivedFilterEmptyTitle`（管理视图，非空库 / 非 no_hit）。
5. 导入入口展示 dedicated-upload + hard-delete `not_implemented` note；失败路径不假造成功。
6. retrieve `data-empty-distinction`：no_hit vs unavailable。
7. 用户可见文案无 tip / worktree / SHA / rag-* / Batch* 泄漏。
8. 主台未验 = WAITING。
9. vitest：**37 passed**（Asia/Singapore 2026-10-30）。
10. bans：no push / no amend / no payments / G-04 / Decision / GPU / harness / sitewide `--ds-*` / purpose switch。

### Residuals / 仍留给 admin 的 Track A·产品合同问题

1. **主台 E2E / 联调验收** — Track A retrieve/list 已 CLEAR，但 Track B **主台未验**（WAITING）。是否安排一次对着 tip `e141fa47…` 的联调？
2. **hard DELETE / dedicated `POST /knowledge/upload`** — 仍为 404 `not_implemented`（产品诚实）。是否有排期实现，或长期保持 stub？
3. **非 `model_input` purpose** — Track A 未开；UI 保持固定。若未来加 analyze/index，需 Track A 合同 + UI 再开开关（当前禁止发明）。
4. **sitewide `--ds-*`** — 仍等 design-std；本轨仅 knowledge-library 试点。
5. **OpenAPI `x-orafo-knowledge-retrieve-outcomes`** — UI 不消费该扩展，只跟运行时。是否需要帮助文案/测点显式挂 outcomes 表，还是维持现状？
6. **CJK=strpos only** — UI note 已写明非分词器。若 Track A 日后换 segmenter，需显式新 tip 再改 UI。

### 本地 tip（不 push）

- Batch6 WIRE tip HEAD（本批起点）:`8261c3209d0cedec365ab6a913c36a880abe1fb5`
- Align Track A Batch7 CLEAR:`e141fa47ff7bc3e6822e1d1cfb6a38db3971670f`
- Batch7 CLEAR substantive/docs tip:`2b4b0a75f93af2828236b9920686cf3c6a08fcae`
- Batch7 tip HEAD:`6e91bc0d1599ddd20dc65025db2fc438e9ec9a82`


---

## Batch8（2026-10-30 Asia/Singapore）— 主台薄烟雾 + Track A tip 对齐（无假绿）

### 对齐 Track A tips

| Tip | SHA | Note for Track B |
| --- | --- | --- |
| Track A Batch7 CLEAR | `e141fa47ff7bc3e6822e1d1cfb6a38db3971670f` | Boundary / outcomes；retrieve/list CLEAR |
| Track A Batch8 CLEAR-by-inventory | `08c924329c63e82f49de6c868f03b79ed1b80b49` | CLEAR inventory + grant-ingest OpenAPI；无新 retrieve 字段 |
| Track A Batch9 parked | `c345ebd5f97ff4d25ab1fa6a1836d66ac718e160` | OpenAPI sync（PATCH error-codes）；**主台烟雾 checklist**；Track A parked |
| Track B Batch7 tip HEAD（本批起点） | `afc721a9fa3f8220ff7bd8db2afab9f63bfd5252` | Batch7 CLEAR + tip SHA backtick restore |

运行时行为以 Batch7/8 tips 为准；Batch9 提供 checklist + OpenAPI 薄同步，不要求新 UI 字段。  
**Contract 未变**：`purpose=model_input`；`matchStrategy=strpos_and_tsvector_simple`（CJK=`strpos` only）；hard DELETE / dedicated upload 仍 **404 `not_implemented`**。UI 不发明 purpose 切换 / sitewide `--ds-*` / CJK 变更 / embedding·multi-axis·硬删成功。

### 主台薄烟雾（按 Track A Batch9 checklist，诚实探测）

Checklist 源：`rag1` `docs/handoffs/R-1030-rag-track-a.md` Batch9（keyed `e141fa47…` / `08c92432…`；cite `c345ebd5…`）。

#### A. 可达目标探测

| Target | Path | HTTP / body | Note |
| --- | --- | --- | --- |
| orafo-studio FRONT `:8089` | `GET /` | **200** HTML | FRONT 可达 |
| orafo-studio API proxy `:8089` | `GET/POST /api/v1/knowledge/*` | **502** empty | 主台 API 代理后端未就绪 |
| suyuan `:8080` | `GET /healthz` | **200** `env=prod` | **非 orafo**；勿当主台 |
| suyuan `:8080` | knowledge retrieve/list/upload/DELETE/PATCH | **404** empty | 无关产品 |
| live-verify API `:8790` | `GET /api/v1/knowledge/memes` | **401** | memes 路由在；需会话 |
| live-verify `:8790` | `POST /api/v1/knowledge/retrieve` | **404** empty | **未挂** Track A retrieve |
| live-verify `:8790` | `POST /api/v1/knowledge/upload` | **404** empty | 非 `not_implemented` JSON 体（路由未挂） |
| live-verify `:8790` | `DELETE …/memes/{id}` | **405** | 非 Batch5 stub |
| live-verify `:8790` | `PATCH …/memes/{id}` | **401** | soft-archive 路径在；未做已认证联调 |
| FRONT vite `:5175` | live-reverify WT | **200** | 无关 WT |

#### B. Checklist 条目 vs 本批结果

| # | Checklist（A Batch9） | 主台/本机结果 | Verdict |
| --- | --- | --- | --- |
| 1 | Retrieve `no_hit` 200 + engine/matchStrategy | 主台 API 502；live-verify retrieve 404 | **阻断** — 未跑到业务体 |
| 2 | Retrieve bad-args → 400 `invalid_argument` | 同上 | **阻断** |
| 3 | Retrieve denied → 403 `knowledge_permission_unavailable` | 同上 | **阻断** |
| 4 | Retrieve index-failed → 400 `knowledge_unavailable` | 同上 | **阻断** |
| 5 | Soft-archive：list/corpus 不把 archived 当 live | studio 502；live-verify PATCH 401（无会话） | **阻断** — 未完成已认证联调 |
| 6 | DELETE → 404 `not_implemented` | live-verify **405**（未挂 stub）；studio 502 | **阻断**（本机非 tip 栈） |
| 7 | upload → 404 `not_implemented` | live-verify 404 empty（非 tip 体）；studio 502 | **阻断** |
| 8 | OpenAPI error-codes + retrieve-outcomes（retrieve/list/PATCH/DELETE/upload/grant） | 主台未取到 OpenAPI | **阻断** 主台；见下 rag1 in-process |
| 9 | 禁区：不冒烟 embedding / multi-axis / CJK FTS / 硬删成功 / 专用上传成功 | 遵守 | **OK**（未碰） |

#### C. rag1 WT route-presence（不等于主台联调）

对 tip `c345ebd5…`（含祖先 `08c92432…` / `e141fa47…`）in-process：

```text
go test ./internal/httpapi/ -count=1 -run "KnowledgeRetrieveHTTPBoundary|KnowledgeUploadAndHardDeleteNotImplemented|KnowledgeHTTPArchivedExcluded|KnowledgeTrackAError|KnowledgeRetrieveOpenAPI|KnowledgeOpenAPI|KnowledgePermission|KnowledgeUnavailable|KnowledgeNotImplemented|KnowledgeModelInputOpenAPI"
```

→ **GREEN**（Asia/Singapore 2026-10-30）。覆盖 checklist 1–8 的单元/HTTP 形状；**不是**主台浏览器/已认证联调。

**总判**：**主台未验（WAITING）**。不伪造 E2E 绿。未 merge / 未 push。

### Outcomes 产品文案

- 运行时映射已覆盖 ok / no_hit / 403 / 400 / 404 等；Batch9 无新 retrieve 字段。
- **本批无 web 源码改动**（无小缺口，不从 OpenAPI 发明状态）。

### 本批改动

| 项 | 状态 | 说明 |
| --- | --- | --- |
| UI / CSS / retrieve client | **无代码改动** | 对照 A Batch7–9 无产品缺口 |
| 主台烟雾 | **WAITING** | checklist 1–8 主台阻断见表 |
| rag1 route-presence | shipped（证据） | tip `c345ebd5…` HTTP/OpenAPI tests GREEN |
| handoff | shipped | 本 Batch8 段 + checklist 对照 |
| vitest | shipped | `knowledge-retrieve` + `knowledge` → **37 passed** |

### 测点 / 阻断（Batch8）

1. HEAD 起于 `afc721a9f…`；无 web diff。
2. 烟雾按 A Batch9 checklist；主台 **WAITING**。
3. Cite tips：`e141fa47…` + `08c92432…` + parked `c345ebd5…`。
4. purpose / CJK / hard-delete·upload stub / bans 保持。
5. vitest **37 passed**。
6. no push / no amend / no fake green。

### Residuals / 需 orafo管理员

1. **主台 E2E** — 将 Track A tip（≥`e141fa47…`，推荐挂 `08c92432…` 或 parked `c345ebd5…`）挂进可代理主台 API 后，按 Batch9 checklist 1–8 做**已认证**联调。
2. hard DELETE / dedicated upload — 长期 stub 或排期？
3. 非 `model_input` purpose — 等 A；UI 不发明。
4. sitewide `--ds-*` — 等 design-std。
5. CJK segmenter — 等 A 新 tip。
6. OpenAPI outcomes 是否进帮助 — 维持运行时映射，除非管理员要求显式挂表。

### 本地 tip（不 push）

- Batch7 tip HEAD（起点）：`afc721a9fa3f8220ff7bd8db2afab9f63bfd5252`
- Align Track A Batch7：`e141fa47ff7bc3e6822e1d1cfb6a38db3971670f`
- Align Track A Batch8：`08c924329c63e82f49de6c868f03b79ed1b80b49`
- Align Track A Batch9 parked：`c345ebd5f97ff4d25ab1fa6a1836d66ac718e160`
- Batch8 docs tip:016ff635fd8bf99a065be8f03b81c304dea84c7c
