# R-1031 feat-a batch-41 — A22-N06 A1→B→A2 late-reply isolation INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A22-N06** — A₁→B→A₂ 迟到回包隔离
**Start tip:** `ff67bcf1ea9afb0b65220a98816ff6b7887ed579` (`ff67bcf1e`) — batch-40 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~22:10+08
**No push. No PR.**

## Goal
When the user switches Agent/conversation **A₁ → B → A₂**, a late/stale response that belonged to A₁ (or B) must **not** land in / corrupt A₂ (or the wrong active target). Honest empty/error if applicable. Download expansion entries **PARK KEEP**. Forbidden zones unchanged.

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| Personal runtime epoch/view | `web/lib/orafo/personal-agent-runtime.ts` | KEEP — `epoch` / `view` / `readVersion` / `disposed` drop late GETs; `this.current(epoch)` throws on account/agent dispose; tests cover dispose + late page + late poll |
| Agent remount | `use-personal-agent-runtime.ts` + `agent-studio.tsx` `key=…:personaId` | KEEP — persona/session.generation remints client; effect cleanup `dispose()` |
| Persona mismatch on body | `conversation()` / `detail()` personaId check | KEEP — wrong member head refused |
| Send receipt apply | `send` checks `currentConversationId === conversationId` before `acceptDetail` | KEEP for that path |
| **`acceptDetail` itself** | `personal-agent-runtime.ts` `acceptDetail` | **GAP** — publishes `detail` / pendingRunIds / unknownSubmission from `next.conversation.id` **without** re-checking active `currentConversationId` / agent / epoch. Callers usually gate via view/epoch, but the apply sink has no shared predicate; A₁→B→A₂ contract is not named or unit-tested as a pure helper |
| Session A→B→A (auth) | `session-isolation-regression.test.ts` | Adjacent KEEP — account-scope, not chat agent/conversation switch |
| Xiaopai generation token | `xiaopai.tsx` `generation` ref | KEEP for page-assistant apply; personal path delegates to runtime |
| Node conversation history | `node-conversation-history.ts` `valid(epoch,view,read)` | Adjacent KEEP — canvas node threads, not AgentStudio A₁→B→A₂ |
| Download entry expansion | poster / conversation / workbench blob downloads | **PARK KEEP** — do not wire |

## Gap (actionable honesty thin slice)
No pure `web/lib/orafo/` helper encodes “does this late reply still match the active agent/conversation/epoch/request?”. `acceptDetail` is the shared apply sink and lacks that re-check. Extract helper + wire sink so A₁→B→A₂ (and B→A₂) late packets cannot corrupt the active target even if a caller race slips past view guards.

## Slice
1. Pure helper `active-chat-reply-isolation.ts`: decide apply vs drop for active vs incoming `{ conversationId, agentId, epoch, requestId? }` with honest reject reasons.
2. Wire `acceptDetail` to no-op when helper says drop (conversation / agent mismatch; epoch always current at sink so conversation/agent are the residual).
3. Vitest: late A₁ ignored after switch to B then A₂; matching current still applies; epoch / id / agent / request mismatches.

## Out of scope / parked
- Download poster/conversation/workbench entry expansion — PARK KEEP
- TransferCenter / browser-download inventory — KEEP (batch-39/40)
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Inventing new stream transport / abortController wiring beyond apply-guard
