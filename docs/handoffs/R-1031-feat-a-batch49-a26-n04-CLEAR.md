# R-1031 feat-a batch-49 — A26-N04 联网信号不冒充 API 健康 CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A26-N04** only (not A27 / A28 / A29)
**Parent tip:** `a38dea9fdd0aa8cfa2003f307efd0969a3a4b3be` (`a38dea9fd`) — batch-48 A26-N02 CLEAR tip
**Feature tip:** ``74203284160f85d8134b2e240a04b11b103c8b4a` (`742032841`) — A26-N04 helper + wire`
**CLEAR tip:** ``a12f929163bc95952188068e44415691b124632a` (`a12f92916`) — batch-49 A26-N04 CLEAR stamp`
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:50+08
**No push. No PR.**

## Goal
联网信号不冒充 API 健康 — browser/network online signal must **not** be presented as API health / backend OK. Honest: **online ≠ API healthy**.

## Done
1. **INVENTORY** — `docs/handoffs/R-1031-feat-a-batch49-a26-n04-INVENTORY.md`
   - Live `navigator.onLine` consumers: **none** in `web/` / `backend/`
   - Historical evidence JSON only (publish-era offline gate) — not live
   - GAP (adjacent): `auth-gate.tsx` catch always blamed “API 已启动” even when browser offline
   - KEEP: `admissionCopy` / `health-probes` / tool-directory receipts / platform-messages list-fetch “已连接”
   - soft PARK: platform-messages CSS `is-online`; auth-gate phase name `"offline"`
   - PARK KEEP: download expansion + prior soft PARKs
2. **Helper** — `web/lib/orafo/online-not-api-health.ts`
   - `readBrowserNetworkSignal` / `mayClaimApiHealthy` / `browserOnlineImpliesApiHealthy` (always false)
   - `presentBrowserNetworkOnly` — never API-healthy claim
   - `connectivityFailureTitle` / `connectivityFailureMessage` — offline → browser-scoped copy; online/unknown → API-unreachable wording
3. **Wire** — `web/components/auth-gate.tsx`
   - Offline phase gains `title`; catch path reads browser signal and routes title/message through helper (no new probes/retries)
4. **Vitest** — `web/lib/orafo/online-not-api-health.test.ts` — **7 passed**

## Tests
```
cd web ; npx vitest run lib/orafo/online-not-api-health.test.ts
# Test Files  1 passed (1)
# Tests  7 passed (7)
```

## PARK / KEEP
- Download poster / conversation / workbench expansion — **PARK KEEP**
- platform-messages CSS `is-online` rename — soft PARK
- auth-gate phase enum `"offline"` rename — soft PARK
- listProjectRows / prior soft PARKs — stay
- Forbidden zones unchanged (G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR)

## Out of scope
- No new health probes, requests, retries, or recovery
- No A25 refresh success/fail handling
- Do **not** start A27, A28, or A29
- **No push**

## Verdict
**CLEAR** — thin honesty knife landed; browser online alone cannot claim API healthy; auth-gate offline browser copy no longer upgrades to “API 未启动”.
