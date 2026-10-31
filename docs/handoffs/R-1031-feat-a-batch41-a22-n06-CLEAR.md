# R-1031 feat-a batch-41 — A22-N06 A₁→B→A₂ late-reply isolation CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A22-N06** — A₁→B→A₂ 迟到回包隔离
**Asia/Singapore:** 2026-10-31 ~22:16+08
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**No push. No PR.** Local tip only.

## Tip (feat commit — filled after commit)
- short: 249aa0e8e
- full: `249aa0e8e3223d925fe8e072d5713398871488fe`

## Outcome
**CLEAR** — pure helper + `acceptDetail` wire + Vitest for A₁→B→A₂ / B→A₂ late-reply drop; matching current still applies; epoch/agent/request/id mismatches rejected honestly.

## Files
| Path | Change |
|---|---|
| `web/lib/orafo/active-chat-reply-isolation.ts` | NEW — `decideActiveChatReply` / `shouldApplyActiveChatReply` |
| `web/lib/orafo/active-chat-reply-isolation.test.ts` | NEW — 9 Vitest cases |
| `web/lib/orafo/personal-agent-runtime.ts` | WIRE — `acceptDetail` early return on disposed or helper drop (conversation/agent vs active) |
| `docs/handoffs/R-1031-feat-a-batch41-a22-n06-INVENTORY.md` | NEW inventory |
| `docs/handoffs/R-1031-feat-a-batch41-a22-n06-CLEAR.md` | this CLEAR |

## Vitest
```
cd web; npx vitest run lib/orafo/active-chat-reply-isolation.test.ts
```
- **PASS** — Test Files 1 passed (1); Tests **9 passed (9)**; Duration ~312ms
- Cases: late A₁ after B→A₂ ignored; late B after B→A₂ ignored; matching A₂ applies; epoch mismatch; agent mismatch; requestId mismatch; unconstrained requestId; no active target; null agentId personal match
- Note: `personal-agent-runtime.test.ts` suite **does not load** in this WT (`Cannot find package 'zod'` / `zod MISSING` under `web/node_modules`). Pre-existing env gap — not introduced by this slice. Helper unit tests do not import zod.

## PARK KEEP (unchanged)
- Download poster / conversation / workbench entry expansion — do not wire
- G-04/Decision; payments; GPU; deepseek-harness; o6 canvas; push/PR

## Blockers
None for A22-N06 thin slice. Optional follow-up (not blocking CLEAR): restore `web` deps (`zod`) so `personal-agent-runtime.test.ts` can re-run integration coverage of the `acceptDetail` wire.

## Commit subjects (expected)
1. `feat(feat-a): A22-N06 active chat late-reply isolation (batch-41)`
2. `docs(feat-a): stamp batch-41 A22-N06 CLEAR tip SHA`

