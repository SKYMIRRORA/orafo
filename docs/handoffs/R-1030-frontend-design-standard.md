# R-1030 前端设计标准（LibTV）handoff

- 日期：2026-10-30（Asia/Singapore）
- 分支：`design/libtv-frontend-standard`
- Worktree：`.local/design-std-20261030`
- 代理：design-std
- **勿 push**（本批默认）

## 交付

| 路径 | 说明 |
| --- | --- |
| `docs/design/design-system.md` | 权威正文（色板、字体、间距、组件态、暗色卡片、空错载、a11y、Do/Don't、映射） |
| `docs/design/2026-10-30-frontend-design-standard-libtv.md` | 日期指针 → design-system |
| `web/styles/design-tokens.css` | `--ds-*` 可执行骨架 |
| `web/app/globals.css` | 增加对 design-tokens 的 `@import` |
| `web/components/canvas/canvas-tokens.css` | `--canvas-raised` 对齐 `#2e2e2e` |
| 本 handoff | 采用与迁移原则 |

## 如何采用

1. **新壳层 UI**：优先 `var(--ds-*)`；若组件已在 globals 语义下，继续 `--bg` / `--surface*` / `--seal` 亦可，二者应同色语义。
2. **画布 / 工作台**：只用 `--canvas-*`；不要为了「统一」把节点改成 `--ds-*` 以致破坏作用域。
3. **改色**：先改 `design-system.md` 或同步记录偏差 → 再改对应 CSS → 本地目视相关表面。
4. **文案态**：空 / 错 / 载 / 未知跟标准 §5，与假完成禁令一致。
5. **品牌**：somart / 梦绘星图；口号「创造你眼中的世界」；图标避通用眼 / 相机。

## 旧页迁移原则

- **不**借本批大刷全站 class；按页面触碰时替换硬编码色与魔法间距。
- 壳层与画布分层保留；跨层只通过语义别名桥接（参见 account-card-theme）。
- 禁区：支付 / G-04 / Decision / GPU；勿大改画布业务逻辑。
- 全站迁完、对比度 CI、图标换新——后续批。

## 验证（本批）

- 文件存在且 UTF-8 中文可读。
- `canvas-tokens.css` 中 `--canvas-raised: #2e2e2e`。
- `globals.css` 含 `design-tokens.css` 的 import，且位于其它组件 import 之前或紧随 tailwind 之后、不打断既有层叠意图。
- 未 push。

## 残余

全站 token 迁移、浅色主题、自动对比度门禁、图标资产治理、把历史 `#75DCCA` 调研色从文档读者心智中清除（正文已声明以 `#aaf5d9` 为准）。

## Batch2 试点（非全站）

- tip: 见本批后续提交（CSS 试点 e301c71ad；本文档同批补记）。
- **试点文件**：web/components/account-card-theme.css（账号卡片壳层；被账号中心 / 安全面板等 ccount-card-surface 消费，非画布）。
- **做法**：将 --account-surface-* 的色 / 边 / 焦点 / 圆角 / 字体改为优先 ar(--ds-*)，并保留 ar(--bg|/surface|/seal…) 与 hex 回退，避免旧构建缺 --ds-* 时崩色。
- **未改**：ccount-center.css 内零星硬编码（如 #ffffff08）、会员金 --account-surface-gold、画布、支付相关页。
- **迁移注意**：
  1. 先改共享主题桥（本文件），再按页清硬编码。
  2. 壳层用 --ds-*；画布仍只用 --canvas-*。
  3. 回退链建议：--ds-* → 旧 globals → hex。
  4. 目视账号卡 / 账号中心首屏与焦点环即可；不做对比度 CI、不做浅色、不换图标。

## Batch3 试点 + CLEAR

- **试点文件**：web/components/workspace-settings.css（设置 / 偏好壳层外观；非画布、非 account-card-theme）。
- **做法**：关键色 / 背景 / 描边 / 文字 / 强调色优先 ar(--ds-*)，保留原 globals + hex 回退（约 61 处映射）。
- **未改**：业务文案逻辑、account-card-theme（Batch2 已改）、画布、登录安全业务流、支付 / G-04 / Decision / GPU。
- **CLEAR**：设计标准 Batch1–3 试点轨结束；全站分批迁 --ds-* 由管理员另派或多轨分担。本 WT 默认勿 push。

## Site-1 / 全站分批第1批（home / community / inspiration）

- **日期**：2026-10-30 Asia/Singapore
- **tip**：4bf283c66d00088d8376100313e209656495f477 (`4bf283c66`)
- **范围**：壳层非画布 — home / community / 灵感（studio-library）；不改 canvas、支付、G-04、Decision、GPU。
- **触达文件**：
  - `web/components/studio-home-ia.css`
  - `web/components/studio-home-polish.css`
  - `web/components/studio-home-sections.css`
  - `web/components/studio-shell.css`
  - `web/components/studio-library.css`（灵感 ≈ library 非画布）
  - `web/components/community/community.css`（`--community-*` 桥到 `--ds-*`）
  - `web/components/campaign-landing.css`（关键 hex → `--ds-*` + hex 回退）
- **模式**：`var(--ds-*, var(--existing, #hex))` 或 `var(--ds-*, #hex)`；优先 `--ds-*`，回退 globals/hex；不发明新 token 名。
- **Community 桥**：`--community-bg/surface/raised/line/text/muted/mint` → `--ds-bg/surface/surface-2/line/text/text-3/accent`（各带 hex 回退）；消费侧仍用 `--community-*`。
- **校验**：无双重包裹 `var(--ds-x, var(--ds-x, …))`；无 `--canvas-*` 泄漏进壳层；所用 `--ds-*` 均已在 `design-tokens.css` 定义。
- **未改**：画布 CSS、支付、G-04、Decision、GPU；本 WT 默认勿 push。

## Site-2 / account-settings-login-developer shells (non-canvas)

- **Date**: 2026-10-30 Asia/Singapore
- **Scope**: account / workspace-settings / login-security / developer non-canvas shell CSS -> `--ds-*` same fallback pattern; no canvas leak; no invented tokens; independent WT; no push.
- **Skipped (already Batch2/3)**:
  - `web/components/account-card-theme.css` (Batch2)
  - `web/components/workspace-settings.css` (Batch3)
- **Also skipped**:
  - `web/components/assistant/personal-agent-settings.css` (assistant product area, outside Site-2 admin scope)
  - canvas CSS; payment / G-04 / Decision / GPU
- **Remapped files**:
  - `web/components/account-access.css` (font-sans + accent hex)
  - `web/components/account-center.css` (bare shell vars + font-sans)
  - `web/components/account-security-panel.css` (font-sans only; colors already via `--account-surface-*` from Batch2 theme)
  - `web/components/login-security.css`
  - `web/components/legacy-account-pages.css`
  - `web/components/developer-center.css` (incl. closest-map `panel`/`muted-foreground`/`surface-raised` -> existing `--ds-surface` / `--ds-text-3` / `--ds-surface-2`)
  - `web/components/developer-agent-directory.css`
  - `web/components/developer-agent-media.css` (shell aliases on dark overrides / local `--dam-*`)
  - `web/components/developer-agent-runner.css` (shell aliases on local `--dar-*`)
- **Pattern**: `var(--ds-*, var(--existing[, #hex]))` or `var(--ds-*, #hex)`; only names from `design-tokens.css`.
- **Audit notes**: no `#141414`/`#212121`/`#2e2e2e`/`#363636` hardcodes left in these shells that needed remap; remaining custom hex are product-local (e.g. purple media/runner chrome, gold warnings) and stay as hex. No double wraps; no `--canvas-*` introduced.
- **CLEAR**: Site-2 remaps + docs on this WT tip; no push.

## Site-3 / help-personal-transfer shells + mod-4 candidate table

- **Date**: 2026-10-30 Asia/Singapore
- **Scope**: Non-canvas help / personal-center / transfer shell CSS -> existing `--ds-*` + fallback; docs-only **candidate** table for mod-4 near-miss gaps (canvas-surfaces / creation-skill-panel / creation-mode-menu). No push. No new invented `--ds-*` unless exact LibTV/authority match (none promoted this tip).
- **Skipped (already Batch2/3 / Site-2)**:
  - `web/components/account-card-theme.css` (Batch2)
  - `web/components/workspace-settings.css` (Batch3)
  - Site-2 remapped account / login-security / developer shells
- **Also skipped**:
  - `web/components/assistant/personal-agent-settings.css` — inspected; no bare shell globals / `#aaf5d9` to wrap; product-local greens (`#c8ebd3` etc.) stay hex (**needs design decision**, not promoted)
  - `web/components/assistant/personal-agent-workspace.css` — product `--paw-*` surface, outside this shell batch
  - canvas CSS remaps (candidates documented only); payment / G-04 / Decision / GPU
- **Remapped files**:
  - `web/components/help-center.css` (local `--help-*` aliases + bare shell vars / seal / font-sans)
  - `web/components/help-support.css`
  - `web/components/legacy-help-center.css`
  - `web/components/function-help.css` (`--ring` focus -> `--ds-accent` + fallback)
  - `web/components/personal-center.css` (shell vars + solid `#aaf5d9`; membership gold / legacy avatar / alpha `#aaf5d926` stay product-local)
  - `web/components/transfer-center.css` (font-sans + seal accent tab underline)
- **Pattern**: `var(--ds-*, var(--existing[, #hex]))` or `var(--ds-*, #hex)`; only names from `design-tokens.css`.
- **Candidate table**: see `docs/design/design-system.md` section 15.1 (dim / type-hint already covered by `--ds-text-4` / `--ds-font-size-sm`; recording red / brief green / shadows / skill greens / destructive fills = needs design decision).
- **CLEAR**: Site-3 remaps + candidate docs on this WT tip; no push.

## Site-4 / token aliases + settings-shell batch

- **Date**: 2026-10-30 Asia/Singapore
- **Scope**: Part A admin decisions on section 15.1 (no new hues) + Part B next non-canvas settings-adjacent / shell-chrome remaps. Independent WT. No push. No CloudAgent. No PR.
- **Part A aliases** (`web/styles/design-tokens.css`):
  - `--ds-success: var(--ds-accent)` — brief / skill greens map to accent hue family (no new green)
  - `--ds-recording: var(--ds-danger)` — recording UI shares danger red with destructive
  - `--ds-brief: var(--ds-success)` — thin alias for brief labels
  - Comments document recording vs destructive, brief vs skill vs accent
  - **Shadows**: `--ds-shadow-1/2` **NOT** added — LibTV redesign doc + reference assets have no measurable card shadow values; remain section 15.1 **candidates**
- **Section 15.1 status**: dim / type-hint confirmed OK; recording / brief / skill greens / destructive **promoted** (alias/map); shadows **still candidate**
- **Skipped (already Batch2/3 / Site-1..3)**:
  - `account-card-theme.css` (Batch2), `workspace-settings.css` (Batch3)
  - Site-1 home/community/inspiration; Site-2 account/login-security/developer; Site-3 help/personal/transfer
- **Also skipped**:
  - canvas CSS remaps (aliases ready; no canvas file edits this tip)
  - payment / billing-center; G-04; Decision (`decision-workbench.css`); GPU
  - `creative-media-review.css` (canvas fallbacks — avoid canvas leak)
  - `ui-surface-polish.css` / `creative-team-center.css` / `director-console.css` / `creation-resource-hub.css` / `asset-library.css` / `skill-detail.css` (deferred next shell batch)
  - assistant personal-agent product CSS (Site-3 stance)
- **Remapped files**:
  - `web/components/storage-space.css`
  - `web/components/model-management.css`
  - `web/components/platform-messages.css`
  - `web/components/message-reading-polish.css`
  - `web/components/auth-gate.css`
  - `web/components/activity-notices.css`
  - `web/components/platform-console.css`
  - `web/components/skill-library.css`
  - `web/components/light-appearance.css`
  - `web/components/knowledge-library.css`
- **Pattern**: `var(--ds-*, var(--existing[, #hex]))` or `var(--ds-*, #hex)`; only names from `design-tokens.css` (incl. new aliases).
- **Docs**: `docs/design/design-system.md` section 15.1 updated + section 16 Site-4 note.
- **CLEAR**: Site-4 remaps + aliases on this WT tip; no push.
## Site-5 / docs authority wrap (GREEN checklist + audits)

- **Date**: 2026-10-30 Asia/Singapore
- **Scope**: Docs-only 权威文档收口 after design-system §16. Independent WT. No push. No CloudAgent. No PR. No canvas remaps. No payment/G-04/Decision/GPU. No inventing tokens. Shadows stay candidate (admin). Leftover shell hex **list only** — no hard-migrate.
- **Base tip**: Site-4 `43cbc7b3c46990e336caa06a9b1c233916308b83` (`43cbc7b3c`)
- **Docs**:
  - `docs/design/design-system.md` — new **§17** (17.1 主线可 GREEN 条件; 17.2 spacing/radius/font audit; 17.3 邻壳漏网 hex pointer)
  - this handoff Site-5 section
- **Token file**: untouched (default docs-only; no exact missing-name invent; shadows not added)
- **§17.1 GREEN wait summary** (tracks must wait on this tip / design-system+tokens on this branch):
  1. Canvas remaps (aliases ready; files deferred) — no canvas `--ds-*` GREEN until dispatched remap
  2. Shadow near-miss — `--ds-shadow-*` still candidate; no unified shadow GREEN
  3. Deferred Site-4 shells (`skill-detail`, ui-surface-polish, creative-team-center, creation-resource-hub, asset-library, director-console if present)
  4. §17.3 leftover-hex offenders — migrate only on future dispatch
  5. New shell CSS — must use `--ds-*` + fallback; bare LibTV greys = not GREEN
  6. personal-agent product greens — design decision pending (Site-3 stance)
  7. Push/merge consumers — branch not pushed; merge not authorized
  8. Banned surfaces — N/A for design-std GREEN
- **Already OK to consume `--ds-*` on this tip**: Batch2–3 + Site-1..4 remapped shells listed in §17.1
- **§17.2 spacing/radius/font verdict**: core 4px space grid, type scale xs–2xl, radii sm–full, control/touch heights **already in** `design-tokens.css`. Gaps stay **candidate/local**: globals 10px/6px radius, type 13/20px, LibTV ~17px menu, canvas space-5 naming (24 vs ds-5=20), canvas dialog radius 20px, shadows. No new token values invented.
- **§17.3 leftover-hex top offenders** (list only): `globals.css`, `skill-detail.css`, `feature-progress.css`, `project-archive-import.css`, `creative-tools.css`, `markdown-viewer.css`, `assistant/xiaopai.css`, plus residual `#343434` in `transfer-center.css` / `personal-center.css`
- **CLEAR**: Site-5 docs wrap on this WT tip; no push.

## Site-6 / exact-map leftover hex (§17.3)

- **Date**: 2026-10-30 Asia/Singapore
- **Base tip**: Site-5 `d0abbaa4c996f06fb77a9a65b91b0d817c1c4ac5` (`d0abbaa4c`)
- **Scope**: Exact-map §17.3 leftover LibTV/shell greys to existing `--ds-*` only. Independent WT. No push. No CloudAgent. No PR. No canvas CSS. No payment/G-04/Decision/GPU. Shadows stay candidate. No inventing tokens.
- **Token maps used** (all pre-existing in `design-tokens.css`):
  - `#343434` → `--ds-surface-3` (fallback exact; closest vs LibTV `#363636`/`#2e2e2e` is surface-3, not invent)
  - `#363636` → `--ds-libtv-divider`
  - `#1a1a1a` → `--ds-bg-elev`
  - `#141414` → `--ds-bg`
  - `#292929` → **no exact** `--ds-*` (near `--ds-surface-2` `#2e2e2e`) — skip / still listed
- **Remapped files**:
  - `web/app/globals.css` (skill chrome `#363636`, graph/node `#1a1a1a`, poster `#141414`)
  - `web/components/transfer-center.css` (`#343434` upload progress track)
  - `web/components/personal-center.css` (`#343434` mode-switch track)
  - `web/components/skill-detail.css` (`#363636` / `#343434` CSS wraps only; **no** feat-c / JS / component logic)
  - `web/components/feature-progress.css` (trivial exact `#343434`)
  - `web/components/creative-tools.css` (trivial exact `#363636`)
  - `web/components/assistant/xiaopai.css` (trivial exact `#141414`)
- **Skipped (still listed in §17.3)**:
  - `web/components/markdown-viewer.css` — `#292929` not exact
  - `web/components/project-archive-import.css` — `#292929` not exact
  - skill-detail near-miss greys (`#303030` `#383838` `#333` `#2c2c2c` `#2d2d2d` `#202020` `#191919` …)
  - creative-tools near `#333`
  - canvas CSS; payment / G-04 / Decision / GPU
- **Pattern**: `var(--ds-*, #hex)`; no double wraps; no `--canvas-*` introduced into shell files
- **Docs**: `docs/design/design-system.md` §17.3 status table + §18 Site-6 note; this handoff
- **CLEAR**: Site-6 exact-map remaps + docs on this WT tip; no push.
