# G-03/G-04 catalog honesty follow-up (local)

Date: 2026-10-30 (Asia/Singapore)
Branch: `fix/backend-module-defects-2026-10-30` (tip aligned with master at `7aafba3b` + icon test fix)

## Already on tip (97043ef4 + 7aafba3b)

- G-01 DualTrack admit≠failover docs/ops + production boundary
- G-02 DecisionDiagnostics + `/health/ready` `decisionAvailable|Missing|Reason`
- G-03 placeholders excluded from public ModelCatalog; frontend FALLBACK/applyCatalog aligned
- G-04 fixtureOnly not purchasable (backend + web pickModel/studioHint/readyUpstream)
- H-01 billingPaymentReady on ready
- D-X2 sqlc quarantine; D-X1 test:backend broaden (partial)
- specialty-sources OpenAPI sessionCookie+bearerAuth (+ focused test)

## This follow-up

- `web/lib/orafo/model-icon.test.ts`: drop desk-only placeholder IDs from fallbackCatalog icon expectation (matches G-03 menu), keep null resolve for `lib-image` / `general-image-pro` if asked.

## Verify

```
cd backend && go test ./internal/gateway/ -count=1
cd backend && go test ./internal/httpapi/ -count=1 -run "TestDramaSpecialtySourcesOpenAPIRequiresPlatformAuth|TestDramaProductionOpenAPIRoutesMatchAuthenticatedHandlers"
cd web && npx vitest run lib/orafo/model-catalog.test.ts lib/orafo/model-icon.test.ts
```

`TestHealthReadyReportsDecisionDiagnostics` needs `ORAFO_TEST_DATABASE_URL` (skips otherwise).

## Not done / next

- Do not mark feature-progress modules complete without product status change
- Real provider production output for fixture-only video (G-04 remaining substance)
- Decision still requires explicit enable+channel+quote (honesty done; product enable is ops)
- Broader CI/httpapi DB suite; 「不做」 stays out of scope
