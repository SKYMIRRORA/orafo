# Track C D6-01～05 acceptance handoff (layer-animation)

Date: 2026-10-30 (Asia/Singapore UTC+8)
Author: feat-c / Track C
Audience: orafo 主控；Fixed reconciliation → agent **33**（主控升 Fixed；**本 handoff 不编辑** `docs/design/feature-progress/*`）
Branch: `fix/backend-module-defects-followup-2026-10-30`
**Never push / no PR.**

## Tips (evidence SHAs)

| Tip | Role |
| --- | --- |
| `3aa5e569efcba252043f97f455411d6712650278` (`3aa5e569e`) | First wire: limits / abandon / honest adopt / designs empty↔error+retry / prefs / no unread draft-history |
| `fe0769970` (full `fe0769970…` on branch) | Follow-up: projects empty/error/loading + capabilityAuthoringGate + prepareBlockedReason + 大渲染/成片/GPU blocked note |
| Post-`fe0769970` local tip at handoff write | Dead unreachable duplicate blocked shell removed so gate=`open` reaches authoring UI (see «Residual fix») |
| Baseline named in brief | ~`fe0769970` |

Do **not** upgrade fake status in o6 `docs/design/feature-progress/*` from this handoff.

## D6-01～05 red/green matrix

Green = verified by code and/or vitest this track. Red = blocker / not done / 待验.

| ID | Item | Evidence (file:symbol / test + tip) | Status |
| --- | --- | --- | --- |
| D6-01 | capability.limits → UI duration/fps/maxTracks (no invented caps when limits present) | `web/lib/orafo/layer-animation-ui.ts`:`animationLimitsForUi`; wired in `web/components/layer-animation-workbench.tsx` (limits copy «以服务端 limits 为准»); vitest *reads duration/fps/track caps from capability.limits* @ `3aa5e569e` / `fe0769970` | **GREEN** |
| D6-02 | Designs list: empty vs error vs loading + retry (no fake empty on error) | `designsListEmptyNotice` + `designsLoadState`; workbench loading «正在读取设计列表…» / empty notice / error+«重新读取设计列表»; vitest *keeps designs load error distinct from an honest empty list* @ `3aa5e569e`+`fe0769970` | **GREEN** |
| D6-03 | Stuck intent without cancel → explicit abandon | `animationIntentNeedsAbandon`; workbench button «放弃当前请求，回到编辑»; vitest *blocks fake adopt and offers abandon only when cancel is unavailable* @ `3aa5e569e` | **GREEN** |
| D6-04 | Honest adopt-to-canvas block (no fake «采用到画板») | `animationAdoptBlockedReason`; workbench disabled «采用到画板节点» + `aria-describedby="layer-animation-adopt-reason"`; vitest same adopt case @ `3aa5e569e` | **GREEN** (honest block disclosure). **RED / blocker**: adopt-to-canvas product path itself **not implemented** (copy tells user to copy Take id → timeline / 素材库) |
| D6-05 | Projects load empty/error/loading + capability authoring gate + prepare freeze reason (no silent dead freeze) | `projectsListEmptyNotice` / `projectsLoadState`; `capabilityAuthoringGate` (loading/error/blocked/open shells + «重新读取动画能力»); `animationPrepareBlockedReason` + freeze `aria-describedby="layer-animation-prepare-reason"`; blocked note marks **大渲染/成片/GPU**; vitest projects/gate/prepare cases @ `fe0769970` | **GREEN** (UI honesty). **RED / blocker**: 大渲染 / 成片 / GPU engines remain out of scope |

Related prefs / no fake archive (bundled with first wire, not a separate D6 id): `readAnimationAuthoringPrefs` / `writeAnimationAuthoringPrefs` / `shouldArchiveUnreadDraftHistory()===false`; vitest *falls back when capability is missing, and never invents unread draft-history archives* + prefs case @ `3aa5e569e`.

## Vitest

At tip `fe0769970` (and still expected after residual fix; helpers unchanged):

```bash
cd web
npx vitest run lib/orafo/layer-animation-ui.test.ts
```

**Result: 8 pass** (`layer-animation-ui.test.ts`).

## Blockers (explicit; do not fake Fixed)

1. **大渲染 / 成片 / GPU** — called out on capability-blocked shell; no fake entry on this page.
2. **adopt-to-canvas** — honest disabled control + reason only; no node-adopt implementation this track.
3. Out of Track C scope (yield): o6 feature-progress ledger edits; feat-b mains; poster-*; payment/G-04/Decision/GPU/harness; canvas heavy; mod-5 export; D6-06～10 (canvas/timeline — other tracks).

## Residual fix (this handoff wave)

- **Bug @ `fe0769970`**: after `authoringGate === 'blocked'` return, a second unconditional return re-rendered a blocked-like shell (without GPU note) plus a stray `}`, making the open authoring `return` unreachable when capability was available.
- **Fix**: delete only that dead duplicate return + stray brace; keep real blocked shell (with 大渲染/成片/GPU note) and the open authoring shell.
- File: `web/components/layer-animation-workbench.tsx` only.

## Track C residual empty/error/load scan → CLEAR (post-fix)

Checked (markers present; no further safe thin slice left for feat-c):

| Surface | Empty / error / load honesty |
| --- | --- |
| `layer-animation-workbench.tsx` + `layer-animation-ui.ts` | projects/designs/capability loading·error·empty·retry; prepare/adopt reasons; abandon; limits — wired; dead shell fixed |
| `product-visual-workspace.tsx` | history empty copy; `role="alert"`/`status`; readonly notice path (prior Track C) |
| `creative-tools.tsx` / `creative-media-source.tsx` | loading option labels; empty asset notes; error + «重新读取» / «重新读取素材» |
| `creative-video-form.tsx` / `ugc-lipsync-form.tsx` | receipt error alerts; executing status; pending read buttons |
| `character-identity-panel.tsx` | empty 人物库 / 人物节点 notes; loading selects; refresh aria-labels |

Avoided (not feat-c): o6 `feature-progress/*`, feat-b, poster-*, payment/G-04/Decision/GPU/harness, canvas heavy, mod-5 export, D6-06～10.

**CLEAR** for remaining 有边界 empty/error/load honest thin slices on Track C / creative tools / layer-animation / product-visual / related studio UI this track owns — after residual dead-shell fix.

## Files touched this wave (stage only these)

- `docs/handoffs/R-1030-feat-c-d6-01-05-handoff.md` (this file)
- `web/components/layer-animation-workbench.tsx` (dead-shell removal)

## Commit intent

Local commit(s) only; **no push**.
