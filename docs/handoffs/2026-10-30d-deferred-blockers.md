# 2026-10-30d deferred blockers (honesty gate)

Standing skips — **do not** claim shipped. Payment rails intentionally parked.

| Item | Status | Blocker |
| --- | --- | --- |
| Unified ledger API (BL2 body) | Not started | No half-built backend; only honesty copy on billing manage ↔ model desk |
| Real payment rails | Parked | Kane: 支付先放着 |
| ED5 heavy e2e | Deferred | Cheap vitest smokes only this batch |
| PR#5 / wave1 full merge | Skipped | Open PR is docs/.wolf heavy; production already on master — take unique small deltas only when they have tests |
| Drama deep WIP | Skipped | Surface honesty only; no deep WIP merge |
| MiniMax paid path | Blocked | Needs paid credentials / provider contract — not in-repo without secrets |
| MuseTalk GPU | Blocked | Needs GPU host + model weights; no honest GPU stub without hardware |
| Shared deploy | Blocked | Ops/env secrets + shared host provisioning outside this repo batch |

Related in-repo honesty this batch: `web/lib/orafo/billing-ledger-honesty.ts`, `web/lib/orafo/health-probes.ts`, `docs/ops/health-probes.md`, developer access-denied copy.

Follow-up: `docs/handoffs/2026-10-30e-deferred-blockers.md`（X6/X8/X11 deepen + external capability gates）。
