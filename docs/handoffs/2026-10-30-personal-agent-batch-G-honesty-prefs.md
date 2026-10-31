# Batch G — hard-scroll honesty + DeletionMarker residuals + node refuse + prefs API (mem-2)

- Date: 2026-10-30 / tip early 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before G: `9b5f04a7a` (Batch F)
- Feat SHA: `0e6512522`
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (vitest unit/mock + HTTP prefs CAS). **主台未验**. No five-tier fake upgrade.

## Prefs API contract (for @mem-2)

| Item | Value |
| --- | --- |
| GET | `/api/v1/personal-agent/preferences` |
| PUT | `/api/v1/personal-agent/preferences` |
| Body | `{ "expectedRevision": number, "preferences": { "personalMemoryEnabled": boolean } }` |
| Response | `{ "revision": number, "personalMemoryEnabled": boolean }` |
| Default | unset → `personalMemoryEnabled=true`, `revision=0` |
| CAS | `revision_conflict` (409) when expectedRevision stale; lost-ack same body returns current without bump |
| Independence | Not per-turn `useMemories` on POST messages; not profile/memory authoring revisions |
| Non-禁区 client | `web/lib/orafo/personal-memory-prefs.ts` (+ tests) — mem-2 settings may import this; do **not** only rely on workspace checkbox |
| Workspace | Checkbox now GET/PUT real API; disabled until ready; failures do **not** fake local green |
| Mig | **160** `160_personal_agent_preferences.sql` (new; 157/158/159 untouched) |

Background tips cited: Batch9 `d4b67f6a1`, Batch10 `d8cb18a5c` (WAITING for prefs API — this batch clears that blocker).

## Shipped thin slices

1. **hard-scroll 诚实收口**: tip copy →「仅软跳提示，非硬同步；自动硬滚动未就绪」+ `data-sync="soft-only"`. No fake hard sync.
2. **DeletionMarker async/export/outbox**: code-only honesty helpers + DELETE response `deletionMarker` envelope (`pending` + `not_ready` residuals). Keep mig **159**. No fake full chain.
3. **node delete·fork**: `personal-node-boundary.ts` refuse/confirm headers only. **禁假硬删**. No `conversation-history*` edits.
4. **prefs API** for mem-2 as above.

## Verification labels

| Check | Label |
| --- | --- |
| vitest personal-memory-prefs / deletion-marker / node-boundary / workspace tip | **隔离已验** |
| `go test` HTTP prefs GET/PUT CAS | **隔离已验** (when PG harness up) |
| Shared main desk / dual-account | **主台未验** |
| Hard-scroll auto sync worker | residual (not shipped) |
| DeletionMarker async worker / export revoke / outbox sweep | residual (honesty only) |
| Node hard delete / node fork product | residual (refuse only) |

## Residuals after G

1. Hard-scroll auto sync (still not ready by design)
2. DeletionMarker async cleanup / export revoke / outbox tombstone **workers**
3. Node conversation delete/fork product paths (beyond refuse headers)
4. 主台 dual-account for A–G
5. mem-2 settings UI wiring to prefs module (API ready; their surface)
6. Payment / image / Meter — out of scope

## Tip text for @orafo管理员

Batch G local only (no push): hard-scroll honesty + DeletionMarker residual empty/refuse + node refuse headers + **prefs GET/PUT** (`personalMemoryEnabled`, mig **160**). Feat SHA / docs tip SHA in leave-off. 隔离已验; **主台未验**. Ask before any push.

## Short notify for @mem-2

Prefs blocker cleared under isolation: GET/PUT `/api/v1/personal-agent/preferences` field `personalMemoryEnabled` (default true, CAS revision). Client contract: `web/lib/orafo/personal-memory-prefs.ts`. Workspace checkbox uses same API (no local-only fake green). Wire settings toggle to that module; do not edit `personal-agent-workspace*` for your settings page. **主台未验**.
