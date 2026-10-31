# ORAFO 前端设计标准（LibTV）

2026-10-30 · design-std Batch1。以 LibTV 工作台视觉 / 交互密度为权威，对照现行 web 样式落文档与可执行 token；**不是**抄竞品文案或品牌。

- 品牌：英文 **somart** / 中文 **梦绘星图**；口号「创造你眼中的世界」。图标避开通用眼睛、相机符号（本标准只记约束，本批不改图标资产）。
- 权威输入：[`2026-10-15-libtv-inspired-design-spec`](../superpowers/specs/2026-10-15-libtv-inspired-design-spec.md)、[`2026-10-16-libtv-workflow-redesign`](./2026-10-16-libtv-workflow-redesign.md)、[`libtv-reference` 预览](./assets/libtv-reference-20261016/orafo-reference-workspace.html)、以及 docs/design 下其它 libtv 研究。
- 可执行层：[`web/styles/design-tokens.css`](../../web/styles/design-tokens.css)（跨层骨架）、[`web/app/globals.css`](../../web/app/globals.css)（应用壳）、[`web/components/canvas/canvas-tokens.css`](../../web/components/canvas/canvas-tokens.css)（画布）、[`web/components/account-card-theme.css`](../../web/components/account-card-theme.css)（账户卡，继承壳层）。
- 同批指针：[2026-10-30-frontend-design-standard-libtv.md](./2026-10-30-frontend-design-standard-libtv.md)。采用说明：[R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md)。

本文件只定视觉、交互密度与 token 约定，**不宣称**业务能力、成片质量或共享部署已就绪。禁区：支付 / G-04 / Decision / GPU。勿借机大改画布业务实现。

---

## 1. 原则

1. **暗色优先**：默认 `color-scheme: dark`；浅色主题不在本标准范围。
2. **LibTV 层次**：主底 → 面板 / 输入 → 抬升卡片 → 分隔；白灰字为主，阅读留白优先于堆砌控件。
3. **强调色克制**：薄荷绿仅用于主操作、当前项、局部图标与焦点；禁止大面积薄荷绿按钮底、选中整块铺色或装饰带。
4. **两套表面、一套骨架**：画布工作台用 `--canvas-*`；应用壳（首页、账户、侧栏等）用 globals `--bg` / `--surface*` / `--seal`。跨层语义别名放在 `design-tokens.css` 的 `--ds-*`，组件最终仍落在所在层变量上。同一表面禁止混用两套硬编码色。
5. **组件管布局，token 管值**：色、间距、圆角、控件高、阴影、动效时长只通过变量引用。
6. **诚实空错**：空态、加载、失败、未知与「假完成」禁令一致——只反映真实状态，不用装饰性进度或占位成功冒充完成。

---

## 2. 色板与暗色卡片语言

### 2.1 LibTV 工作台权威（2026-10-16 对照截图）

| 角色 | Hex | 用途 |
| --- | --- | --- |
| 主底 | `#141414` | 工作台主背景 |
| 面板 / 输入 | `#212121` | 项目素材区、底部输入 |
| 卡片 | `#2e2e2e` | 抬升表面、文稿大卡 |
| 分隔 | `#363636` | 线与分区（也可用白 alpha 线） |
| 正文 | 近白 / 浅灰 | 阅读正文 |
| 强调 | 薄荷（局部） | 图标、状态点、主操作 |

### 2.2 画布 token（`canvas-tokens.css`）

作用域：`.workspace-v2`、`.canvas-surface`、`.canvas-menu`、`.canvas-tooltip`、`.composer-pick`。

| 变量 | 值 | 对照 |
| --- | --- | --- |
| `--canvas-bg` | `#141414` | = 主底 |
| `--canvas-panel` | `#212121` | = 面板 / 输入 |
| `--canvas-raised` | `#2e2e2e` | = 卡片（Batch1 由 `#292929` 对齐） |
| `--canvas-hover` | `#343434` | 悬停抬升 |
| `--canvas-line` | `#ffffff14` | 弱分隔 |
| `--canvas-line-strong` | `#ffffff29` | 强分隔 |
| `--canvas-text` | `#f0f0f0` | 正文 |
| `--canvas-muted` | `#a0a0a0` | 次文 |
| `--canvas-dim` | `#8c8c8c` | 更弱 |
| `--canvas-accent` | `#aaf5d9` | 产品薄荷绿（现行确认；非照搬竞品色值） |
| `--canvas-accent-ink` | `#14281f` | 强调上的字 |
| `--canvas-danger` | `#f0b6a8` | 危险 |
| `--canvas-warning` | `#e7cf9d` | 警告 |
| `--canvas-focus` | `#d9d9d9` | 焦点环（中性优先） |

### 2.3 应用壳 token（`globals.css`）

注释约定：暗底沿用素源暗房；炭黑 + 薄荷绿，**主操作和当前项才用**。

| 变量 | 摘要 | 说明 |
| --- | --- | --- |
| `--bg` / `--background` | `oklch(0.215 0.012 75)` | 壳层主底（≠ 画布 `#141414`，分层有意） |
| `--bg-elev` | 微抬 | 顶栏 / 微浮 |
| `--surface` / `--card` | 卡片底 | 暗色卡 |
| `--surface-2` / `--secondary` | 次表面 | |
| `--surface-3` | 再抬升 | |
| `--text` … `--text-4` | 四级字色 | |
| `--line` / `--line-strong` | 分隔 | |
| `--seal` / `--primary` | `#aaf5d9` | 薄荷绿 |
| `--seal-ink` / `--primary-foreground` | `#143028` 一带 | 强调字 |
| `--danger` / `--destructive` | 红系 | |

### 2.4 跨层骨架（`design-tokens.css`）

`--ds-*` 为文档与新壳层对齐用的语义名，默认映射到 globals；画布页面继续用 `--canvas-*`，不要在画布节点里改写为 `--ds-*` 除非明确做桥接层。

早期规格稿（2026-10-15）中的 `#75DCCA` 等为调研提案色；**产品现行强调色以 `#aaf5d9`（`--seal` / `--canvas-accent`）为准**，避免双套强调色并存。

### 2.5 暗色卡片语言

1. 卡片 = 抬升底 + 1px 弱边 + 圆角（壳层 `--r-lg` / 画布 `--canvas-radius-panel`）。
2. 层次：页面底 < 面板 < 卡片 < 菜单 / 对话框（阴影用 `--canvas-shadow-*` 或壳层 `--shadow`）。
3. 文稿大卡横向承接产物，阅读留白优先。
4. 素材卡偏密：缩略 + 紧凑标签；勿做成彩边装饰墙。
5. 禁止：大面积薄荷绿底、厚彩边、把参考站文案 / 品牌当成本产品文案。

---

## 3. 字体层级

| 层级 | 建议尺寸 | 用途 |
| --- | --- | --- |
| xs | 11px | 角标、极次要 |
| sm | 12px | 辅助说明、标签 |
| base | 14px | 壳层控件默认 |
| md | 16px | 正文 / 对话（触屏输入 ≥16px） |
| lg | 18px | 对话强调段、小节标题 |
| xl | 24px | 页标题 |
| 2xl | 32px | 极少用于营销首屏 |

- 栈：`var(--font-sans)`（应用注入；规格建议含系统 UI + `Noto Sans SC` / `Microsoft YaHei`）。
- 等宽：ID、hash 用 `--font-mono`（若已注入）。
- 行高：标题偏紧 ~1.25；正文 ~1.5；长读 ~1.75。
- 画布对话正文按 LibTV 原图尺度约 **16–18px**；节点工具菜单文字约 **17px**。
- `letter-spacing: 0`（画布约定）。

可执行：`--ds-font-size-*`、`--ds-line-height-*` 见 `design-tokens.css`。

---

## 4. 间距 / 圆角 / 描边

### 4.1 间距（4px 网格）

| Token | 值 |
| --- | --- |
| `--ds-space-1` … `4` | 4 / 8 / 12 / 16 |
| `--ds-space-5` | 20 |
| `--ds-space-6` / `8` / `10` / `12` | 24 / 32 / 40 / 48 |

壳层现行 `globals` 有 `--space-1`…`4`、`6`、`8`、`12`（**无** `--space-5`）；画布有 `--canvas-space-1`…`6`。新代码优先 `--ds-space-*` 或所在层已有变量，勿再发明第三套魔法数。

### 4.2 圆角

| 用途 | 建议 | 壳层 / 画布 |
| --- | --- | --- |
| 控件 | 8px | `--r-sm` / `--canvas-radius-control` |
| 面板卡 | 12px | 近 `--r-md`–`lg` / `--canvas-radius-panel` |
| 对话框 | 16–20px | `--r-xl` / `--canvas-radius-dialog` |
| 胶囊 | 9999px | 少用 |

### 4.3 描边

- 弱：白 6–8% alpha 或 `--canvas-line` / `--line`。
- 强：白 16–18% 或 `--canvas-line-strong` / `--line-strong`。
- 焦点：中性环（画布 `--canvas-focus`）或壳层 seal 环（账户卡）；offset 约 3px。

### 4.4 工作台密度（LibTV）

- 故事板约 **65% / 35%**；左区正文与输入约占左区 **66%**，正文最大宽约 **1080px**。
- 顶栏约 **44–56px**；触控目标 ≥ **44px**。
- 「工作流 / 故事板」为同一画布二选一，勿做成第三种常驻三栏。

---

## 5. 组件态

| 态 | 视觉 | 文案 / 行为 |
| --- | --- | --- |
| Default | 表面 + 正文 | — |
| Hover | `--canvas-hover` 或高一级 `--surface-*` | 不改变数据 |
| Focus-visible | 2px 环 + offset 3px | 键盘可达 |
| Disabled | 降对比 + `not-allowed` | 不伪造可点 |
| Primary | 小面积 seal / accent | 每视图主操作宜少 |
| Danger / Warning | danger / warning token | 破坏性需确认（产品规则） |
| Loading | 中性指示；可取消则露出取消 | **禁止假进度百分比**；只显示真实可确认状态 |
| Empty | 说明缺什么 + 一个真实下一步 | 不用假列表 / 假图表充数 |
| Error / Failed | 失败色 + 原错误要点 | 可重试仅针对失败项 |
| Unknown | 「仍待查清」类文案 | 只查询原任务，不自动重发 |

与「假完成 / 诚实空错」一致：没有真实结果就不写「已完成」「已导出」「已生成」；阻塞要写清缺的能力或权限，不用截图替代交付。

### 5.1 按钮

- 主按钮：强调色小面积或描边 + 强调字，避免整屏薄荷绿块。
- 次按钮：表面抬升 + 弱边。
- 文字按钮：muted 字，hover 加深。
- 高度：壳层偏 `--ctrl` 32px；画布控件 `--canvas-control-height` 40px；触屏热区 ≥44px。

### 5.2 输入

- 底：面板色（`--canvas-panel` / `--surface`）；边：弱线；焦点：焦点环。
- 错误：danger 边 + 下方真实校验句；保留用户已输入内容。
- 触屏字体 ≥16px。

### 5.3 导航与内容区

- 顶栏短、动作少；主导航与「显示方式」分组清晰（见 redesign）。
- 内容区优先阅读与素材浏览；参数进节点 / 编辑器，不默认塞满首屏。
- 窄屏：故事板内「对话 / 素材」切换；保持二选一显示方式。

---

## 6. 动效克制

| Token | 值 |
| --- | --- |
| `--canvas-duration` / `--ds-duration` | 140ms 量级 |
| 缓动 | `cubic-bezier(.2, .7, .2, 1)` 一类 |

- `prefers-reduced-motion: reduce` 时时长归零。
- 不做长时无意义循环动画冒充「正在生成完成」。
- 切换工作流 / 故事板：不提交生成、不丢未发送输入。

---

## 7. 无障碍对比度下限

- 正文对主底：目标 **≥ 4.5:1**（正常字）；大号标题 ≥ 3:1。
- 次文（`--canvas-muted` / `--text-3`）仅用于非必要说明；关键操作与错误不得只用色差区分。
- 焦点环须可见，不依赖 hover  alone。
- 触控目标 ≥44×44 CSS px。
- 本批不引入自动对比度 CI；改色时人工对照暗底抽检。

---

## 8. Do / Don't

**Do**

- 用所在层 CSS 变量；新壳层对齐 `--ds-*` 或 globals。
- 空 / 错 / 载 / 未知写真实状态与下一步。
- 薄荷绿点缀主操作与当前项。
- 品牌写作 somart / 梦绘星图；口号「创造你眼中的世界」。
- 图标选有辨识度的几何 / 绘星方向，避开通用眼睛、相机。

**Don't**

- 大面积薄荷绿铺底或整列选中高亮块。
- 硬编码与 token 冲突的 hex（除非临时探针并马上删）。
- 在画布表面直接使用壳层 oklch，或在壳层页面散落 `#141414` 系列。
- 用骨架屏、假列表、假「100%」宣告完成。
- 抄 LibTV / 竞品产品文案或品牌资产；参考的是布局密度与层次。
- 本轨改支付、G-04、Decision、GPU 或大改画布业务逻辑。

---

## 9. 与现行文件映射

| 文件 | 职责 | 迁移原则 |
| --- | --- | --- |
| `web/styles/design-tokens.css` | `--ds-*` 骨架；Batch1 新建并由 globals 引入 | 新壳层优先；旧页逐步替换魔法数 |
| `web/app/globals.css` | 壳层权威运行时值 | 保持；与 `--ds-*` 对齐时改一处映射即可 |
| `web/components/canvas/canvas-tokens.css` | 画布权威运行时值 | 只对齐文档色值，不改业务选择器逻辑 |
| `web/components/account-card-theme.css` | 账户卡语义别名 → globals | 继续继承，勿分叉第二色板 |

已知有意差异：壳层 oklch 主底 ≠ 画布 `#141414`；`--seal-ink` 与 `--canvas-accent-ink` 微差。全站统一数值不在 Batch1。

---

## 10. Batch1 变更摘要

1. 本标准定稿入库。
2. 新增 `web/styles/design-tokens.css`，globals `@import` 引入。
3. `--canvas-raised`：`#292929` → `#2e2e2e`。
4. handoff：`docs/handoffs/R-1030-frontend-design-standard.md`。

残余：全站页面迁到 `--ds-*`、对比度自动化、图标资产替换、浅色主题——均不在本批。

## 11. Batch2 试点

web/components/account-card-theme.css 将账号卡 --account-surface-* 桥到 --ds-*（保留 globals/hex 回退）。全站迁移仍不在本批。详见 [R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md)。

## 12. Batch3 试点与 CLEAR

web/components/workspace-settings.css 关键表面色桥到 --ds-*（保留回退）。设计标准试点轨 **CLEAR**；全站迁移另派。详见 [R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md)。

## 13. Site-1 全站分批第1批

home / community / inspiration（非画布）：`studio-home-*`、`studio-shell`、`studio-library`、`community.css`（`--community-*`→`--ds-*` 桥）、`campaign-landing` 关键 hex。模式同试点：`var(--ds-*, …)` 回退。详见 [R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md)。

## 14. Site-2 account / settings / login / developer shells

Date: 2026-10-30 Asia/Singapore. Non-canvas shells under account, workspace-settings, login-security, and developer: wrap remaining bare globals / accent hex with existing --ds-* + fallback (same pattern as Site-1 / Batch2-3). Skipped already-done account-card-theme.css (Batch2) and workspace-settings.css (Batch3). No new token names; no --canvas-* leakage. Details: [R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md).

## 15. Site-3 help / personal / transfer shells + mod-4 candidate tokens

Date: 2026-10-30 Asia/Singapore. Non-canvas shells: help / personal-center / transfer (plus settings-adjacent personal-agent-settings inspect). Pattern: `var(--ds-*, var(--existing[, #hex]))`. No new `--ds-*` names. No `--canvas-*` leak. Details: [R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md).

### 15.1 Candidate tokens (mod-4 near-miss; docs only)

Gaps left in canvas-surfaces / creation-skill-panel / creation-mode-menu with no dedicated `--ds-*` yet. **Candidates only** — do not invent colors; promote to `design-tokens.css` only when an exact LibTV/authority match already exists.

| Gap | Where (file / area) | Current value | Mapping / status |
| --- | --- | --- | --- |
| dim | `canvas-tokens.css` `--canvas-dim`; `canvas-surfaces.css` `--text-4: var(--canvas-dim)` | `#8c8c8c` | Exact match to existing `--ds-text-4` - use that; **no new token** (confirmed OK) |
| type-hint | `globals.css` `--type-hint`; `canvas-surfaces.css` menu shortcut / node-edit-hint `font-size` | `12px` | Exact match to existing `--ds-font-size-sm` - use that; **no new token** (confirmed OK) |
| recording red | `creation-mode-menu.css` `.composer-mic.is-recording`; also `canvas-composer.css` | `#8d3a3a` (bg) + `#fff` | **Promoted (alias)**: use `--ds-recording` (= `--ds-danger`). Recording and destructive share danger red; different uses documented in token comments. Canvas remaps deferred. |
| brief green | `creation-mode-menu.css` `.home-brief` | `#9fb0a6` | **Promoted (alias)**: use `--ds-brief` (= `--ds-success` = `--ds-accent` hue family). No new green hue. Canvas remaps deferred. |
| menu / dialog shadow | `canvas-surfaces.css` menus/modals; `creation-mode-menu.css`; `canvas-tokens.css` `--canvas-shadow-menu` / `--canvas-shadow-dialog` | e.g. `0 12px 36px #0000004d`, `0 16px 48px #00000066`, `0 12px 36px #00000050` | **Still candidate** - LibTV redesign doc / reference assets have no measurable card shadow values; do **not** invent `--ds-shadow-1/2`. Keep canvas-local. |
| skill saved green | `creation-skill-panel.css` `.creation-skill-saved` | `#afe1c4` | **Promoted (map)**: map to `--ds-success` (alias of `--ds-accent`). Document skill vs brief vs primary accent in comments. Canvas remaps deferred. |
| skill primary button | `creation-skill-panel.css` footer `.primary-button` | bg `#b8edce` / hover `#d0f7df` / ink `#17251d` | **Promoted (map)**: bg/ink -> `--ds-success` / `--ds-accent-ink` (same hue family as seal). Hover stays product-local until measured. Canvas remaps deferred. |
| skill compare accent | `creation-skill-panel.css` `.creation-skill-compare section:last-child > span` | `#a2ddbc` | **Promoted (map)**: map to `--ds-success` / `--ds-accent`. Canvas remaps deferred. |
| skill focus ring | `creation-skill-panel.css` textarea/button `:focus-visible` | `#b4f1d0` | **Promoted (map)**: map to `--ds-accent` / `--ds-success`. Canvas remaps deferred. |
| destructive menu ink | `canvas-surfaces.css` menu item `[data-variant="destructive"]` | `#e3aaa3` | **Promoted (map)**: map to `--ds-danger` (recording/destructive share). Canvas remaps deferred. |
| confirm danger fill | `canvas-surfaces.css` `.canvas-danger` | `#b65f59` | **Promoted (map)**: map to `--ds-danger` / `--ds-recording` family. Exact fill shade may remain canvas-local until measured; semantic color is danger. Canvas remaps deferred. |

LibTV authority anchors remain `#141414` / `#212121` / `#2e2e2e` / `#363636` + cyan accents; product seal `#aaf5d9`. Site-4 promoted aliases only (no new hues; shadows stay candidate).

## 16. Site-4 token aliases + next non-canvas shells

Date: 2026-10-30 Asia/Singapore. Part A: admin decisions on section 15.1 — map recording/destructive to `--ds-danger` (thin `--ds-recording`); map brief/skill greens to `--ds-success` (= `--ds-accent` hue family, thin `--ds-brief`); **no** `--ds-shadow-*` (not measurable from LibTV refs). Part B: settings-adjacent / shell-chrome remaps with `var(--ds-*, var(--existing[, #hex]))`. No canvas remaps. No payment/G-04/Decision/GPU. Details: [R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md).
## 17. Site-5 权威文档收口（主线可 GREEN 条件 + audits）

Date: 2026-10-30 Asia/Singapore. Docs-only wrap after §16. No new `--ds-*` hues. No `--ds-shadow-*`. No canvas remaps. No payment / G-04 / Decision / GPU. No hard-migrate of leftover shell hex (list only). Details: [R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md).

### 17.1 主线可 GREEN 条件（tracks / modules must wait on this tip）

Other tracks may **not** claim design-std / `--ds-*` / shell-token **GREEN** until the conditions below are satisfied relative to **this tip** (design-std Site-5 on `design/libtv-frontend-standard`: design-system + `design-tokens.css` Batch1–Site-4 aliases). Derived from R-1030 + §15.1 + Site-1..4 deferred lists — not new process.

| # | Track / module | Must wait because | GREEN only when |
| --- | --- | --- | --- |
| 1 | **Canvas remaps** (`creation-mode-menu`, `creation-skill-panel`, `canvas-surfaces`, `canvas-composer`, related) | Site-4 promoted aliases (`--ds-recording` / `--ds-brief` / `--ds-success` / `--ds-danger` maps) but **canvas file remaps deferred** (§15.1 / §16) | A dispatched canvas remap batch lands **on or after** this tip; still keep `--canvas-*` runtime; no invented hues |
| 2 | **Canvas / shell shadow near-miss** | `--ds-shadow-*` **still candidate** (admin: LibTV refs not measurable); canvas keeps `--canvas-shadow-menu` / `--canvas-shadow-dialog`; shell keeps `--shadow` | Do **not** claim unified shadow-token GREEN; promote only after measurable LibTV values exist |
| 3 | **Deferred Site-4 shell batch** (`skill-detail.css`, `ui-surface-polish.css`, `creative-team-center.css`, `creation-resource-hub.css`, `asset-library.css`, `director-console` if present) | Explicitly deferred in Site-4; `skill-detail` still has palette hex (see §17.3) | Remap with existing `--ds-*` + fallback on/after this tip; list-only hex in §17.3 is **not** a migrate |
| 4 | **邻壳 leftover-hex offenders** (§17.3) | Site-1..4 skipped these hardcodes; Site-5 lists only | Claim shell palette GREEN only after a future dispatched migrate; do not invent tokens mid-flight |
| 5 | **Any new shell / module CSS** consuming surface palette | Authority is `--ds-*` (+ layer fallback) on this branch | New code uses `var(--ds-*, …)`; bare `#141414` / `#212121` / `#2e2e2e` / `#363636` (and close shell greys) without fallback = not GREEN |
| 6 | **Assistant personal-agent product greens** | Site-3: product-local greens (`#c8ebd3` etc.) stay hex; **needs design decision**, not promoted | Not GREEN via `--ds-*` until admin maps to existing hue family (same rule as brief/skill) |
| 7 | **Push / merge consumers** | This WT **not pushed**; merge **not** authorized | Do not claim “design-system on master” GREEN until authorized push/merge |
| 8 | **Banned surfaces** (payment / billing rails, G-04, Decision workbench, GPU / MuseTalk hardware paths) | Standing ban in design-system intro + R-1030 | **N/A** — out of design-std GREEN scope; business blockers stay in deferred-blockers handoffs |

**Already unblocked on this tip (may consume `--ds-*` with fallback):** Batch2 `account-card-theme`, Batch3 `workspace-settings`, Site-1 home/community/inspiration, Site-2 account/login-security/developer, Site-3 help/personal/transfer, Site-4 settings-adjacent shells (storage/model/platform-messages/auth-gate/activity/console/skill-library/light-appearance/knowledge-library). Consumers of those files depend on this branch tip (or later) for the fallbacks.

### 17.2 Spacing / radius / font audit vs `design-tokens.css`

Status only. **Do not invent** new token values. Shadows remain candidate (see §15.1).

| Axis | Already in `design-tokens.css` | Still candidate / gap (no invent) | N/A |
| --- | --- | --- | --- |
| **Spacing** | `--ds-space-1`…`4`, `5`(20), `6`/`8`/`10`/`12` (4px grid) | globals lacks `--space-5` (bridge via `--ds-space-5` OK); canvas `--canvas-space-5` = **24px** while `--ds-space-5` = **20** / `--ds-space-6` = **24** — naming mismatch, keep canvas-local; do not rename inventively | Magic layout percents (65/35, 1080px max) stay density guidance (§4.4), not tokens |
| **Radius** | `--ds-radius-sm` 4 / `md` 8 / `lg` 12 / `xl` 16 / `full` | globals `--r-md: 10px`, `--radius-sm: 6px` have **no** exact `--ds-*` twin; canvas `--canvas-radius-dialog: 20px` (doc allows 16–20) has no `--ds-radius-2xl`; keep shell/canvas-local until authority measures one value | Capsule `9999px` already `--ds-radius-full` |
| **Font size** | `--ds-font-size-xs`…`2xl` (11/12/14/16/18/24/32) + line-heights | globals `--type-ui: 13px`, `--type-title: 20px`; LibTV menu ~**17px** (§3) — **no** matching `--ds-font-size-*`; map nearest existing or keep local; do not add 13/17/20 without measured authority | `--type-hint: 12px` = `--ds-font-size-sm` (confirmed §15.1) |
| **Font stack** | `--ds-font-sans` / `--ds-font-mono` | — | Product icon fonts / skill art typefaces stay local |
| **Control / touch** | `--ds-control-height` 40 / `-sm` 32 / `--ds-touch-size` 44 | — | — |
| **Shadows** | **None** (`--ds-shadow-*` not promoted) | Still **candidate** (§15.1); canvas `--canvas-shadow-*`, shell `--shadow` | — |

**Verdict:** Spacing grid + core type scale + control heights are **in tokens**. Remaining gaps are **shell/canvas local mismatches** (10px/6px radius, 13/17/20px type, canvas space-5 naming, dialog 20px) and **shadows** — document only; default remains docs-only (no token file edit this tip).

### 17.3 Leftover hex (Site-5 list → Site-6 exact-map status)

Non-canvas scan for leftover LibTV/shell palette hardcodes (`#141414` `#212121` `#2e2e2e` `#363636` and close greys `#1a1a1a` `#292929` `#343434`) that Site-1..4 skipped. Excludes `design-tokens.css` fallbacks, canvas CSS, payment/G-04/Decision/GPU.

**Site-6 (2026-10-30 Asia/Singapore):** exact-map only to existing `--ds-*` with `var(--ds-*, #hex)` (or existing-shell fallback pattern). No invented tokens. No `--ds-shadow-*`. No canvas CSS. `#343434` → `--ds-surface-3` (token fallback exact `#343434`; verified vs LibTV `#363636`/`#2e2e2e` — not those). `#363636` → `--ds-libtv-divider`. `#1a1a1a` → `--ds-bg-elev`. `#141414` → `--ds-bg`. `#292929` has **no** exact `--ds-*` hex (near `--ds-surface-2` `#2e2e2e`) — **left listed**.

| File | Status | Map / leftover |
| --- | --- | --- |
| `web/app/globals.css` | **Mapped (Site-6)** | `#363636` → `--ds-libtv-divider`; `#1a1a1a` → `--ds-bg-elev`; `#141414` → `--ds-bg` |
| `web/components/transfer-center.css` | **Mapped (Site-6)** | `#343434` progress track → `--ds-surface-3` |
| `web/components/personal-center.css` | **Mapped (Site-6)** | `#343434` mode-switch track → `--ds-surface-3` |
| `web/components/skill-detail.css` | **Mapped (Site-6) CSS only** | `#363636` → `--ds-libtv-divider`; `#343434` → `--ds-surface-3`. Near-miss locals (`#303030` `#383838` `#333` `#2c2c2c` `#2d2d2d` `#202020` `#191919` etc.) **not** exact — left as hex. **No** feat-c / JS / component logic change |
| `web/components/feature-progress.css` | **Mapped (Site-6)** trivial exact | `#343434` tabs/modules/records → `--ds-surface-3` |
| `web/components/creative-tools.css` | **Mapped (Site-6)** trivial exact | `#363636` support-tools border → `--ds-libtv-divider`; near `#333` left |
| `web/components/assistant/xiaopai.css` | **Mapped (Site-6)** trivial exact | `#141414` preview frame → `--ds-bg` |
| `web/components/markdown-viewer.css` | **Still listed** | `#292929` inline code bg — no exact `--ds-*` |
| `web/components/project-archive-import.css` | **Still listed** | `#292929` file/button bg — no exact `--ds-*` |

Deferred Site-4 files with **0** of these palette hex on scan: `ui-surface-polish.css`, `creative-team-center.css`, `creation-resource-hub.css`, `asset-library.css` (may still use bare globals - future remap batch, not this list). `director-console.css` **missing** in this WT path.

## 18. Site-6 exact-map leftover hex

Date: 2026-10-30 Asia/Singapore. Admin exact-map pass on §17.3 leftovers. No new `--ds-*` hues. No `--ds-shadow-*`. No canvas remaps (separate batch). No payment / G-04 / Decision / GPU. No inventing `#343434` as a new token (uses existing `--ds-surface-3`). Details: [R-1030 handoff](../handoffs/R-1030-frontend-design-standard.md).
