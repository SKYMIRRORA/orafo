# 2026-10-31c live-reverify scroll K–N+P vs PA tip (private-only)

## Meta

| Field | Value |
| --- | --- |
| Batch | S.1c scroll desk retest (K / L / N / P) |
| Agent | live-reverify / executor |
| Product tip under test | `bfd96d669f99616f9faeea49ef95cab0307bb331` |
| Product WT / branch | `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030` / `codex/personal-agent-audit-20261030` |
| Notes WT / branch | `C:\Users\qianye\Documents\ChatGPT\orafo\.local\live-reverify-5b28-20261030` / `fix/live-reverify-w06-e09-e16-5b28-20261030` |
| Prior notes tip | `9ee689c91` (S.1b dual-account) |
| machineId | `583d2104-269e-477d-9cd5-7954f6caa835` (DESKTOP-E66ZZ2F) |
| Stack | API `:8790` PA `backend\.bin\live-dual\api.exe`; Vite `:5175` **retargeted to PA tip `web/`** via `.local/live-verify-scroll-20261031/vite.live.config.mts`; mig 159–162 APPLIED |
| Accounts | A = ORAFO 本地工作室 (owner); B = R09普通用户验收_20261023 (owner) — private-only |
| Probe | PA `.local/live-verify-scroll-20261031/scroll-klnp-probe.mjs` (Playwright + MutationObserver for tip-ahead race) |
| Evidence JSON | `docs/handoffs/2026-10-31c-live-reverify-scroll-KLNP-results.json` |
| Seed | conv `928e1a7a-db58-45ec-8bd8-a2e97c21fa94` title `scroll-KLNP-1793430505283` (4 turns) |
| Window (Asia/Singapore) | started ~15:08:24 / finished ~15:08:50 (2026-10-31) |
| Product / PR #18 merge | **NO** |

## Scroll acceptance (honest)

| id | status | evidence (one line) |
| --- | --- | --- |
| K-hard-scroll-tip-ahead | **PASS** | `data-sync=hard-scroll-applied` (also `hard-scroll-when-present`); `data-unconditional-path=tip-ahead`; MutationObserver caught tip-ahead before auto catch-up → relative-offset |
| L-relative-offset-restore | **PASS** | tip-not-ahead; `data-sync=relative-offset-restore`; restore=`armed` (anchor+fraction) |
| N-unconditional-open-path | **PASS** | K: path=`tip-ahead` / sync=`unconditional-hard-sync-applied`; L: path=`relative-offset` / sync=`unconditional-hard-sync` |
| P-continuous-same-seq-put | **PASS** | DOM `continuous-scroll-persist-skipped` (same-seq skip honesty); API putP1=200 putP2=200 (offset PUT still applied at API) |
| **4-scroll-K-N-P** | **PASS** | K=PASS L=PASS N=PASS P=PASS; isolation B get=404/404 |

### Counts (scroll batch)

**PASS 5 · PARTIAL 0 · WAITING 0 · BLOCKED 0 · FAIL 0**

## Rolled dual-account table (S.1b + S.1c)

Prior S.1b rows unchanged; scroll WAITING → PASS:

| id | status | evidence (one line) |
| --- | --- | --- |
| 0-preflight | **PASS** | health 200 + login A/B; mig 159-162 APPLIED; tip bfd96d669 |
| 1a-isolation-memory | **PASS** | POST memories 201; aHasOwn=true leakToB=false |
| 1a-isolation-cross-write | **PASS** | B DELETE A mem → 404; leakToB=false |
| 1b-prefs-cas-isolation | **PASS** | stale CAS → 409; B unaffected |
| 1c-isolation-conversation-cross-get | **PASS** | private create 201; getB → 404 |
| 2a-forget-personal-delete | **PASS** | DELETE 200 honesty; getAfter 404; zombie=false (cron NOT claimed) |
| 2b-deletion-marker-inspect | **PARTIAL** | inspect-HTTP 404 EXPECTED (harness-only) |
| 3-history-read-state | **PASS** | PUT read-state 200; getB/putB → 404 |
| 5a-personal-fork | **PASS** | forkA 400 empty-turn honesty; forkB 404 |
| 5b-node-fork | **PASS** | createNode 201; forkA 400; forkB 404 |
| 6-node-tombstone | **PASS** | DELETE node 200 honesty; cron NOT claimed |
| **4-scroll-K-N-P** | **PASS** | Vite on PA tip; K hard-scroll-applied; L relative-offset-restore; N unconditional tip-ahead+relative-offset; P continuous-scroll-persist-skipped |

### Rolled counts

**PASS 11 · PARTIAL 1 · WAITING 0 · BLOCKED 0 · FAIL 0**

## Method notes

1. Vite killed from live-reverify WT; restarted against PA tip `web/` on `:5175`.
2. Dual-account seed: A creates private conv + 4 turns (202); B puts tip read-state seq=4 on DEVICE_B; A opens with DEVICE_A (null local) → tip-ahead.
3. **K race:** auto `reportReadThrough` / catch-up can flip tip-ahead → relative-offset within ~1s. Probe uses `MutationObserver` from before conversation click; first frames show `hard-scroll-applied` + path `tip-ahead` (honest PASS). Late sample alone would falsely FAIL.
4. L: DEVICE_A local mid-history relativeOffset; tip not ahead → relative-offset restore armed.
5. N: both planner arms observed (`tip-ahead` and `relative-offset` unconditional attrs).
6. P: continuous scroll same-seq path shows `continuous-scroll-persist-skipped` in DOM; separate API PUTs with same lastReadSeq still 200 (skip is UI `shouldSkipSameSeqReadStatePut` honesty, not API reject).
7. Isolation: B cannot GET A's conv/read-state (404/404).

## Remaining blockers / follow-ups

1. **2b PARTIAL (EXPECTED)** — no HTTP inspect by design; do **not** claim DeletionMarker cron/full-chain GREEN.
2. **Not claimed:** full cross-device hard-sync GREEN; only desk honesty paths K/L/N/P when DOM present.
3. **PR #18** — still **no merge**.
4. Product tip unchanged (`bfd96d669`); notes tip only on live-reverify branch.

## Honesty / bans honored

- No invent GREEN; K observed real `hard-scroll-*` before catch-up (not inferred)
- No DeletionMarker cron / full-chain upgrade
- No payment / G-04 / Decision / GPU
- No product merge; **no PR #18 merge**
- Notes tip only; may push notes branch only

## Tip text for admin

Scroll K–N+P desk live vs tip `bfd96d669` / Vite `:5175` PA tip UI: **PASS** (K hard-scroll-applied tip-ahead; L relative-offset-restore; N unconditional both paths; P continuous-scroll-persist-skipped). Rolled dual-account: **PASS 11 / PARTIAL 1 / WAITING 0**. Vite retargeted off live-reverify WT. Notes tip on live-reverify branch. **PR #18 no merge.**