# Health probes (X10)

Backend liveness / readiness / version live **outside** `/api/v1`.

| Path | Purpose |
| --- | --- |
| `GET /health/live` | Process up (liveness) |
| `GET /health/ready` | Dependencies ready (readiness) |
| `GET /health/version` | Build / version identity |

**Do not** probe `GET /api/v1/health` — that path is not the documented health contract.

Constants for UI / docs cross-checks: `web/lib/orafo/health-probes.ts`.

When wiring load balancers or k8s probes, point at `/health/live` and `/health/ready` only.
