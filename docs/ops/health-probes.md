# Health probes (X10)

Backend liveness / readiness / version live **outside** `/api/v1`.

| Path | Purpose |
| --- | --- |
| `GET /health/live` | Process up (liveness) |
| `GET /health/ready` | Dependencies ready (readiness) |
| `GET /health/version` | Build / version identity |

**Do not** probe `GET /api/v1/health` — that path is not the documented health contract.

## `/health/ready` payload (beyond DB/assets)

When PostgreSQL and asset store pass, the JSON also reports:

| Field | Meaning |
| --- | --- |
| `billingPaymentReady` / `billingPaymentMissing` | Checkout URL + webhook secret (same rules as `BillingPaymentReady`) |
| `decisionAvailable` / `decisionMissing` / `decisionReason` | System One Decision diagnostics (G-02) |
| `sandboxConfigured` / `sandboxMissing` | Node and/or Python sandbox env (opsready) |
| `objectStoreReady` / `objectStoreMissing` / `objectStoreOptional` | Optional S3; empty endpoint is optional-not-ready, not a hard fail |
| `opsSummary` | Single-line operator summary from `opsready.Report.Summary` |

Load balancers may still treat HTTP 200 as ready; use the structured fields for operator dashboards.

Constants for UI / docs cross-checks: `web/lib/orafo/health-probes.ts`.

When wiring load balancers or k8s probes, point at `/health/live` and `/health/ready` only.