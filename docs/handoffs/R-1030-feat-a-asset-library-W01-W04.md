# Track A media-library acceptance handoff — W01 / W04 (+ W06 真页矩阵)

Date: 2026-10-30 (Asia/Singapore UTC+8)  
Author: feat-a (product-path evidence)  
Audience: orafo管理员; Fixed reconciliation → agent **33**（本文件**不**改 `docs/design/feature-progress/*` Fixed）  
决策对象: orafo管理员（本交接不向 Kane 征求确认）  
硬约束: **无 push/PR**; 不伪完成 W06 / W18 / online recycle bin

## Tip / branch（handoff 写入时）

- Branch: `fix/backend-module-defects-followup-2026-10-30`（相对 `origin/fix/r1029-05-g02-h04-2026-10-30` **ahead 40**）
- Tip SHA: `9460af5d0afd428f8c22eba659f0a75fbe337513` (at handoff commit; W01/W04 ancestors `5c27e2a1b` / `03f51d8e9`; earlier evidence tip was `b04ae4a2154d`)
- W04 commit: `03f51d8e9a15993917419760b76286b62b3543e2`（2026-10-30 15:05:58 +0800）
- W01 commit: `5c27e2a1b864b1f351544d9237eef5fc76ecbf19`（2026-10-30 15:14:42 +0800）
- Tip 在 W01 之后另有无关 Batch14 docs reconcile（`docs(canvas): Batch14 acceptance reconcile ledger`）；本 CLEAR 不依赖该 docs 提交。
- **Never push.** 仅允许本 handoff 本地 commit。

## Scope CLEAR（产品路径证据，非 Fixed bump）

CLEAR = 资产库相关表面的诚实产品路径证据，**不是** feature-progress Fixed 升格：

| Surface | Role |
| --- | --- |
| `media-studio` | Studio 媒体入口 / 相邻诚实（本 handoff 非主提交） |
| `workspace-assets` | 工程 workspace 资产模型 / 过滤 helper |
| `project-asset-library` | 工程作用域库壳 |
| `asset-management` / `asset-library` | Workspace `#assets` 目录、空态/结果态、使用记录 → 打开项目 |

本 CLEAR **不包含**（yield / 勿伪完成）: D5 emotion/novel、D6、制作卡、mod-5 poster、脏 workbench 大改、脏 feature-progress Fixed 编辑、payment/G-04/GPU/harness、**W06 真页矩阵（直至实测绿）**、**W18** loading skeleton、**online recycle bin**。

与 agent **33** 边界: 本文件 = commits / files / vitest / CLEAR / yielded；**仅 agent 33** 回写 Fixed。

---

## W04 — usage 打开项目时，若 entity id 是画布卡片则 focus

- Commit: `03f51d8e9` — `feat-a W04: asset library usage opens project with canvas focus when entity id is a card`
- Red → green: 使用记录原先只打开所属项目（不定位）。现在当 usage `entity.id` 为 UUID 形态画布卡片 id 时，经 `setCanvasOpenIntent({ kind: "focus", projectId, cardId })` 后再 `onOpenProject`；否则诚实 open-project-only hint。
- Backlog（审计）: 「使用记录只回项目，未定位对应候选、片段或卡片」→ 能定位则定位，不能则安全回退。

### Files（产品路径）

- `web/lib/orafo/library-usage-open.ts` — `libraryUsageFocusCardId` / `libraryUsageOpenHint`
- `web/lib/orafo/library-usage-open.test.ts` — 4 cases
- `web/components/asset-library.tsx` — usage 行与「打开所属项目」接线 focus + hint
- Related: `web/lib/orafo/canvas-open-intent.ts`（focus intent；既有 2 tests）

### Copy / behavior（源码核对）

- Locate hint: `打开并定位到画布卡片`
- Open-only hint: `仅打开所属项目（无可用卡片定位）`
- Focus 条件: entity id 匹配 UUID regex；无 entity / 非 UUID → `null`（不设 focus intent）

### Vitest

```bash
cd web
npx vitest run lib/orafo/library-usage-open.test.ts lib/orafo/canvas-open-intent.test.ts lib/orafo/asset-library-scope.test.ts
```

本轮实测（2026-10-30 15:35:56 +0800, Kane `DESKTOP-E66ZZ2F`）:

```text
✓ lib/orafo/canvas-open-intent.test.ts (2 tests)
✓ lib/orafo/library-usage-open.test.ts (4 tests)
✓ lib/orafo/asset-library-scope.test.ts (2 tests)
Test Files  3 passed (3)
     Tests  8 passed (8)
```

W04 子集: **1 file / 4 tests** PASS。

---

## W01 — 空态/结果态说明「未归档 vs 已归档」范围

- Commit: `5c27e2a1b` — `feat-a W01: asset library empty/results state explains active vs archived scope`
- Red → green: 空态/结果态曾暗示「还没有资产」却未说明目录仅为**未归档**项目；已归档文件在存储页。现在 empty/results 说明 active vs archived，并在有 `onStorage` 时提供「打开存储空间」。
- Backlog（审计）: 「资产仅未归档工程，归档文件需转存储页，缺连贯范围切换」→ 说明/切换范围；保持权限与部分读取诚实。

### Files（产品路径）

- `web/lib/orafo/asset-library-scope.ts` — `assetLibraryActiveScopeHint` / `assetLibraryResultsScopeNote`
- `web/lib/orafo/asset-library-scope.test.ts` — 2 cases
- `web/components/asset-library.tsx` — empty `p` / results note / `打开存储空间` 按钮
- `web/components/asset-library.css` — 空态动作区样式（+1）

### Copy（源码核对）

- Empty hint: `上传原件，或在项目中开始创作。此页只列未归档项目中的资产；已归档文件请到存储页查看与导入。`
- Results note（例 n=3）: `3 项资产 · 当前可访问的未归档项目。已归档文件请到存储页查看与导入。`
- Partial-read noun: `已读取资产` when `hasFailures`

### Vitest

W01 子集: **1 file / 2 tests** PASS（计入上方 **3 files / 8 tests** 捆绑复跑）。

---

## W06 — 真页矩阵 storage ↔ project return keep — **待验**

Status: **「待验」** — **勿**升格为 done。勿伪完成 W06 / W18 / online recycle bin。

Backlog: 已列归档文件并能回项目；跨归档跳转和回存储后的位置保持仍需实测。主路径: `web/components/storage-space.tsx`（`onOpenProject` ~L221 文件行；`page.tsx` ~L674 `view==='storage'`）。

### Matrix（可跑时填写）

| Step | Action | Expect | Result |
| --- | --- | --- | --- |
| 1 | App up, logged in | session ok | **未跑** |
| 2 | Open 存储空间 | list/filter/page/scroll 记下 | **未跑** |
| 3 | 从归档文件跳到项目 | project opens (`#editor/<id>`) | **未跑** |
| 4 | 返回存储 | 同 filter / page(cursor) / scroll / 权限空态 | **未跑** |
| 5 | 换 filter/page 再跳转 | keep 一致 | **未跑** |

### Minimal repro（环境就绪后）

1. 启动 frontend + backend（本机常见 web + API 端口；确认 LISTENING）。
2. 登录含**已归档**存储原件、且可从归档行打开项目的 workspace。
3. 打开 `#` / 导航进「存储空间」；记下 filter（query/media/order）、已加载 cursor 页、滚动位置。
4. 点归档文件行的「回到项目」(`onOpenProject`)。
5. 从项目按产品入口返回存储（账户/资产侧「存储空间」或原 hash 导航）。
6. 核对 filter、分页(`nextCursor` 已加载行)、滚动、权限空态是否与跳转前一致。

### Gaps preventing 真页 run（本轮）

- **无服务监听**: `netstat` 在 `:5173` / `:8080` / `:14180` / `:3000` / `:4173` / `:8000` / `:8787` 等预期端口无 LISTENING；探活失败。虽有若干 `node` 进程，**不能**当作可用真页。
- **Web 无本地 env**: `web/.env.local` **不存在**；仅 `backend/.env.local`（含 `DATABASE_URL` / `ORAFO_API_ADDR` 等）与 `backend/.env.example`。未擅自拉起全栈 / 未向 Kane 索登录。
- **无登录会话**: 无可用浏览器 session 做归档跳转矩阵。
- **代码层嫌疑（待真页证伪/证实，不作完成声明）**:
  - `StorageSpace` filter/search/fileRows 仅为 `useState`；**0** `sessionStorage` / `localStorage`；**0** scroll restore。
  - `page.tsx` 以 `view==='storage'&&<StorageSpace key={creationScopeKey} …>` 条件挂载；`onOpenProject` → `#editor/<id>` 离开 storage 会 **unmount**；返回后默认 `emptyFilter`，identity effect 也会 `setFilter(emptyFilter)`。
  - 因此「回存储保持位置」在实现上**很可能未做**；真页矩阵仍须实测后才能标缺陷或 FIXED——本 handoff **只记 待验 + 嫌疑**。

### W06 结论

**待验**（env 不允许真页）。最小 repro 与 gaps 如上。Agent 33：**勿**因本文件把 W06 Fixed。

### W06 code slice (2026-10-30 feat-a; live matrix still pending)

- Confirmed: prior StorageSpace had **no** sessionStorage/localStorage keep; `useState(emptyFilter)` + identity reset; `#editor` unmount via `page.tsx` `view==='storage'&&<StorageSpace ...>` dropped filter/search.
- Approach: **minimal sessionStorage keep** (not honest-prompt) ? smaller honest product slice, mirrors `studio-return`.
- Files: `web/lib/orafo/storage-space-filters.ts` (+ `.test.ts`); call site `web/components/storage-space.tsx` (restore on mount/identity; remember filter+search).
- Vitest: `npx vitest run lib/orafo/storage-space-filters.test.ts` ? **3 passed**.
- Keeps filter `{media,query,order}` + search draft per `workspace:user` scope. Cursor/scroll/page still **not** kept ? live matrix remains pending / 待验 (do not Fixed).


---

## What was yielded

- 未编辑脏 `docs/design/feature-progress/*`（Fixed = agent 33）。
- 未做 D5/D6/制作卡/mod-5/workbench/payment/G-04/GPU/harness。
- **无 push**。
- W06 / W18 / online recycle bin **未**标完成。
- 未启动未授权全栈、未向 Kane 提问。

## Agent 33 ask

仅依据本产品路径证据回写 W01+W04 相关 Fixed / CLEAR 表面；**W06 保持 待验**直至真页矩阵绿。
