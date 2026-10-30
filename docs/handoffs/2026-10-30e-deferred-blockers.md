# 2026-10-30e deferred blockers (honesty + surface deepen)

Standing skips — **do not** claim shipped. Payment rails intentionally parked (Kane: 支付先放着).

| Item | Status | Blocker / this batch |
| --- | --- | --- |
| Unified ledger API (BL2 body) | Not started | Honesty copy only (`billing-ledger-honesty.ts`) |
| Real payment rails | Parked | Kane: 支付先放着 |
| ED5 heavy e2e | Deferred | More cheap vitest smokes only |
| PR#5 / wave1 full merge | Deferred | Open PR docs/.wolf heavy; no tiny unique Go/web+tests delta this batch |
| Drama deep WIP | Skipped | Surface honesty note on plan composer; no deep WIP merge |
| MiniMax paid path | Blocked | `external-capability-gates` + `docs/ops/external-capability-gates.md` |
| MuseTalk GPU | Blocked | Same gates; lipsync form footnote when engine unavailable |
| Shared deploy | Blocked | Same gates + handoff |

Shipped this batch (honesty / a11y / smokes):
- `web/lib/orafo/external-capability-gates.ts(+test)`
- `web/lib/orafo/drama-surface-honesty.ts(+test)` wired into drama task-plan note
- Sidebar tipDetails deepen (首页/项目/3D导演台/消息/帮助)
- Personal-agent + director tab `aria-controls` / `tabpanel` / roving `tabIndex`
- `web/lib/orafo/surface-a11y-smoke.test.ts`
- page-design-audit E16 note update (director/PAW association readable; full arrow-key matrix still 待验)

Follow-up: `docs/handoffs/2026-10-30f-deferred-blockers.md`（UI gate wiring + drama multi-panel honesty + X6/X8/X11 close-as-far-as-code）。
