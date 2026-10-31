# §8.1 tip / banner violation inventory (2026-11-01)

**Scan tip:** `tip/tip-violation-inventory-20261101` @ parent `1709b1fa12d696fbf78ef44add922615e8db93a2`  
**Rubric:** `docs/design/design-system.md` §8.1 (D0–D3, allow list, H1–H6, §8.1.4 checklist)  
**Scope:** `web/` components / app / helpers. **No visual CSS/JSX changes in this tip.** Wiring / stow / delete → feat/mod (or land existing TipBatch UI tips).  
**Ban zones skipped (not scanned for product fix):** payment / G-04 / Decision / GPU / auth-gate / platform-console / billing / login-security / channel-keys.

## TipBatch sibling reference (not ancestors of this tip)

| Batch | Tip SHA (sibling) | Intent |
| --- | --- | --- |
| TipBatch1 | `ce3518cf9` / merge lineage on `tip/tipbatch2-nonbot-8.1-20261031` | sidebar tipDetail hover refine; drop account support lead; council long-rule → details |
| TipBatch2 | `b26ae4750` | canvas-start disclosure; workspace-anchors details; model-status details; media-studio ready omit |
| TipBatch2 (council obs) | `efcd9f199` | council-observation process helpers stow |
| TipBatch3 | `7a2aa879b` | creation/PA/settings/council/drama/help/KL/local/messages process tips → details |
| TipBatch4 | `cd83da638` | node-prompt studioHint gate; drama-rework process notes stow |

**Honesty rule used here:** if TipBatch already stowed a surface on a sibling tip **and** this tree already matches (no residual always-on), mark **留 / 收纳已做**. If TipBatch has a patch but **this tree still always-on**, list as **open 收纳|删** with TipBatch owner hint (feat/mod should land or re-apply).

---

## Open violations (handoff rows)

| # | path | H-pattern | brief evidence | 建议 | owner hint |
| --- | --- | --- | --- | --- | --- |
| 1 | `web/components/account-center.tsx` | H6 / H3 | Support section always shows lead `<p>回到创作，或查找使用说明。</p>` under title「创作与支持」 | **删** | TipBatch1 (`ce3518cf9`) / `feat/*` |
| 2 | `web/components/account-center.tsx` | H6 | Always-on `account-footnote` under membership/storage links | **收纳** (details / ?) or **删** if redundant with billing entry | `feat/*` |
| 3 | `web/components/account-center.tsx` | H2 | Always-on `#account-display-note` muted explainer under display-name field (non-validation) | **收纳** | `feat/*` |
| 4 | `web/components/canvas/canvas-start.tsx` | H1 / H4 / H6 | Always-on `.canvas-start-hint`「双击画布 自由生成节点」; no disclosure / once gate | **收纳** | TipBatch2 (`b26ae4750`) |
| 5 | `web/components/canvas/workspace-anchors.tsx` | H1 / H2 | Multiple always-visible `.anchors-hint` process explainers (shot props, create form, ops, reference editor, voice editor, empty media copy) | **收纳** (→ `details`); keep empty/loading/error/notice | TipBatch2 (`b26ae4750`) |
| 6 | `web/components/model-status.tsx` | H1 / H6 | Always-on `.model-status-hint` process/ledger explainers (e.g. lines ~87–88, ~104, ~110); not behind disclosure | **收纳** | TipBatch2 (`b26ae4750`) |
| 7 | `web/components/canvas/media-studio.tsx` | H1 | `.media-studio-hint` always rendered; when model selected/ready still shows `studioHint(selected)` process chrome | **收纳** (omit when ready; keep empty/unselected honesty) | TipBatch2 (`b26ae4750`) |
| 8 | `web/components/council-observation.tsx` | H1 / H2 | Always-on `.council-helper` budget / capability / catalog process paragraphs (ObservationBudget, catalog, settings, reading section intros) | **收纳** | TipBatch2 `efcd9f199` + TipBatch3 |
| 9 | `web/components/council.tsx` | H1 / H6 | Long always-on `.council-helper` / `.council-note` process copy (engine notes, carryover, repair intros, settings heading blurb) beyond empty/error honesty | **收纳** (→ `details` per TipBatch1) | TipBatch1 (`ce3518cf9`) |
| 10 | `web/components/help-support.tsx` | H1 / H6 | Always-on `.help-support-note` process strips (mailto behavior; draft storage policy) | **收纳** | TipBatch3 (`7a2aa879b`) |
| 11 | `web/components/knowledge-library.tsx` | H1 / H3 / H6 | Heading subtitle process line; `knowledge-upload-unimplemented-note`; `knowledge-retrieve-purpose-note` always-visible helper chrome | **收纳** | TipBatch3 (`7a2aa879b`) |
| 12 | `web/components/assistant/personal-agent-settings.tsx` | H1 / H2 | Always-on `.pa-note` retrieval-scope process explainer under controls | **收纳** | TipBatch3 (`7a2aa879b`) |
| 13 | `web/components/local-utility-workbench.tsx` | H1 / H6 | Always-visible `lu-instructions`「使用说明」block | **收纳** | TipBatch3 (`7a2aa879b`) |
| 14 | `web/components/local-tools.tsx` | H1 / H6 | Side / preparation process note chrome (TipBatch3 target) | **收纳** | TipBatch3 (`7a2aa879b`) |
| 15 | `web/components/platform-messages.tsx` | H2 | Always-on `#platform-message-markdown-hint` / `.platform-message-field-hint` under body control | **收纳** | TipBatch3 (`7a2aa879b`) |
| 16 | `web/components/canvas/drama-completion.tsx` | H1 / H6 | Always-on `.drama-note` process copy outside gaps/status honesty | **收纳** | TipBatch3 (`7a2aa879b`) |
| 17 | `web/components/canvas/drama-rework-panel.tsx` | H1 / H6 | Always-on process `.drama-note` (policy / director / prep explainers) | **收纳** | TipBatch4 (`cd83da638`) |
| 18 | `web/components/creative-admin.tsx` | H1 / H6 | Always-on `.creative-admin-lead` coach copy (e.g.「用一句话说目标即可…」); also second lead near persist | **删** or **收纳** | `feat/creative-admin` / `feat/*` |
| 19 | `web/components/creation-resource-hub.tsx` | H1 / H6 | Always-on `.crh-entry-note` decorative/process callout distinguishing skills/tools/plugins | **收纳** | `feat/*` |

---

## 留 (诚实空错 / allow list / 收纳已做 on this tree)

| path | H-pattern | brief evidence | 建议 | owner hint |
| --- | --- | --- | --- | --- |
| `web/components/studio-sidebar.tsx` | was H1; now D1 | `tipDetail` only inside `TooltipContent` (hover); not always-on strip. TipBatch1 further shortens `aria-label` (optional residual, a11y not visual) | **留**(收纳已做); optional aria trim | TipBatch1 optional |
| `web/components/function-help.tsx` (+ call sites) | — | `FunctionHelp` / `?` opener → docs / tutorial (D1 allow) | **留** | — |
| `web/components/canvas/node-prompt.tsx` | — | `.node-prompt-hint` only when `model && !model.ready` (blocking honesty); TipBatch4 further aligns ready omit (already omitted here) | **留** | TipBatch4 mostly satisfied |
| `web/components/model-status.tsx` | — | `.model-status-hint` when `missing` config / not_collected measurement — allow-list blocking / honesty | **留** | — |
| `web/components/canvas/workspace-anchors.tsx` | — | loading / error / status / empty honesty lines (not process essays) | **留** | — |
| `web/components/council*.tsx` / observation | — | empty findings, missing tools/sources, alert helpers, pending repair status | **留** | — |
| `web/components/help-support.tsx` | — | draft saved / submitted `role="status"`; empty/error list honesty | **留** | — |
| `web/components/assistant/personal-agent-settings.tsx` | — | namespace not ready honesty `.pa-note` | **留** | — |
| `web/components/canvas/conversation-history.tsx` | — | SSE connect/closed `.node-trajectory-sse-banner` blocking status | **留** | — |
| `web/components/creative-admin.tsx` | — | `.creative-admin-persist-note` `role="status"` local persist honesty | **留** | — |
| `web/styles/design-tokens.css` | H5 | Comment forbids inventing `--ds-tip-*` / tip-surface; **no** tip chrome tokens found in scan | **留** (H5 CLEAR) | — |
| Ban-zone files (`auth-gate`, `platform-console`, …) | — | Skipped per dispatch | N/A | — |

---

## 待定

| path | H-pattern | brief evidence | 建议 | owner hint |
| --- | --- | --- | --- | --- |
| `web/components/canvas/drama-rework-panel.tsx` | mixed | TipBatch4 left required guidance / gaps / adopt-evidence warnings as residual; separate honesty vs process | **待定** | TipBatch4 / drama feat |
| `web/components/canvas/canvas-start.tsx` | H2? | Per-entry `<small>{detail}</small>` under each start button (short labels vs muted explainers) | **待定** | `feat/*` |
| `web/components/account-center.tsx` | H3? | Short section subtitles under「工作室」etc. vs true helper chrome | **待定** | `feat/*` |
| `web/components/council.tsx` | mixed | Some `.council-helper` double as empty-state honesty and process; fold carefully | **待定** | TipBatch1 / council |
| `web/components/creative-admin.tsx` | H6? | `.creative-admin-demo-note` owner/demo acceptance path copy | **待定** | creative-admin |
| `web/components/canvas/node-prompt.tsx` | — | `AudioReferenceBanner` contextual strip during audio-ref flow | **待定** | canvas feat |
| `web/components/platform-messages.tsx` | — | Truncation / compat `.platform-message-note` range honesty vs process | **待定** | TipBatch3 residual |

---

## Counts (this tip inventory)

| 建议 | open rows | notes |
| --- | --- | --- |
| **删** | 1 (+ optional lead in #18) | account support lead definite; creative-admin-lead may 删 or 收纳 |
| **收纳** | 17 | includes TipBatch1–4 residuals still always-on on this tip tree |
| **留** | 12 | honesty / D1 / sidebar already hover / H5 clear / ban skip |
| **待定** | 7 | drama guidance, short labels, mixed council/helpers |

**Open violation total (删+收纳 primary handoff):** **19** rows in open table (counting #18 as 删|收纳).  
**Verdict for this docs tip:** **CLEAR-by-inventory** — scan + handoff file only; **no** component CSS/JSX visual changes; TipBatch UI landings remain feat/mod work.

## §8.1.4 gatekeeper paste (this tip)

| Check | Result | Note |
| --- | --- | --- |
| D0 默认无常驻 tip / helper chrome | 需修 (inventory) | Open table; not fixed in this tip |
| D1 长说明已收纳 | 需修 (inventory) | TipBatch patches exist on siblings; residual on tree |
| D2 同视图 ≤1 条主提示 | 需修 (inventory) | e.g. model-status / council / anchors multi-hint |
| D3 诚实空错优先 | PASS (spot) | Empty/error paths largely separate; do not stack when folding |
| 允许名单 | PASS (spot) | FunctionHelp / blocking empty / validation kept as 留 |
| H1–H6 未命中 | 需修 (inventory) | See open table |
| 未发明 `--ds-tip-*` | PASS | H5 CLEAR |

## Handoff instruction

1. Prefer **landing TipBatch1–4** UI tips (or cherry-pick their file hunks) before inventing a parallel stow.  
2. For rows without TipBatch coverage (#2–3, #18–19, 待定), open `feat/*` / mod track; **do not** invent tip tokens (H5).  
3. design-std this tip: docs inventory only; **never push** from worker.

