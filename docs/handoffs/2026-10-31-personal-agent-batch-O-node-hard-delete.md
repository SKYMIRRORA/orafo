# Batch O — node conversation sync-tombstone hard-delete thin slice

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before O: `4689858cc` (Batch N)
- Feat SHA: `e1941f6d1`
- Docs tip: this handoff commit (`git log -1` / audit)
- **No push. No PR. No origin force.** Local commits only. Mig **159+160** remain local — do not push.
- Evidence: **隔离已验** (harness + vitest honesty). **主台未验** / dual-account **WAITING**. No five-tier fake upgrade.

## Choice

| Option | Decision | Why |
| --- | --- | --- |
| **Node sync-tombstone hard-delete thin slice** (mig 161 + DELETE honesty) | **Shipped** | Admin Batch O authorizes real thin slice with honest empty/error/partial; earlier C/G refuse headers forbade *fake* hard delete, not this real tombstone. |
| Refuse-only / keep Batch G refuse header forever | **Superseded for delete** | Would leave authorized work unfinished; fork remain refuse. |
| Node DeletionMarker table + cron / full-chain | **Refused** | Admin: 禁止假升 DeletionMarker cron / full-chain. |
| Continuous persist PUT gate product-complete | **Deferred** | 有余力再动，否则下一批 — capacity used on node delete. |
| Dual-account / 跨设备 full sync GREEN | **WAITING** | 主台仍 WAITING；勿假 GREEN. |

## Shipped thin slice

1. **mig `161_node_conversation_deletion.sql`**: `deleted` / `deletion_epoch` / `deleted_at` + partial index `deleted=false`. No node DeletionMarker table.
2. **Harness**: `DeleteNodeConversation` CAS on `revision`; idempotent re-delete; honesty helpers (`NodeDeletionHonestyEnvelope` / Empty / Error / Partial) — sync tombstone may be `applied|empty|error|partial`; DeletionMarker/cron/full-chain stay `not_ready` (error → fullChain `refused`).
3. **HTTP**: `DELETE /node-conversations/{threadID}` with `{expectedRevision}`; 200 `{deletion, honesty}`; `NODE_CONVERSATION_DELETED` → 409.
4. **Gates**: ReadOnly includes `c.deleted`; list snapshot `c.deleted=false`; archive list skips Deleted; GET detail / original refuse deleted; archive write refuses deleted.
5. **Client**: `personal-node-boundary` delete `kind=thin` + `data-node-hard-delete=sync-tombstone`; fork still refuse. **No** `conversation-history*` edits (mod-3).
6. Isolation tests: `node_conversation_deletion_test.go` + `personal-node-boundary.test.ts`.
7. Does **not** ship: node DeletionMarker cron/full-chain, continuous PUT product-complete, dual-account/主台 sync, node fork, payment/G-04/Decision/GPU/image/Meter, mem-2 UI.

## Files

| Path | Change |
| --- | --- |
| `backend/migrations/161_node_conversation_deletion.sql` | schema thin slice |
| `backend/internal/harness/node_conversation_deletion.go` | Delete + honesty |
| `backend/internal/harness/node_conversation_deletion_http.go` | DELETE handler |
| `backend/internal/harness/node_conversation_deletion_test.go` | isolation tests |
| `backend/internal/harness/node_conversation_types.go` | Revision + Deleted |
| `backend/internal/harness/node_conversation_repository.go` | columns / ReadOnly |
| `backend/internal/harness/node_conversation_history.go` | list filter |
| `backend/internal/harness/node_conversation_archive.go` | refuse deleted |
| `backend/internal/harness/node_conversation_http.go` | route + GET gates |
| `backend/internal/harness/http.go` | 409 mapping |
| `web/lib/orafo/personal-node-boundary.ts` | Batch O thin honesty |
| `web/lib/orafo/personal-node-boundary.test.ts` | isolation unit |
| `web/components/assistant/personal-agent-workspace.tsx` | `data-node-hard-delete=sync-tombstone` |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 light A–O |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch O note |
| `docs/handoffs/2026-10-31-personal-agent-batch-O-node-hard-delete.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| go test `TestNodeConversationDeletion*` + `TestNodeDeletionHonesty*` | **PASS** | **隔离已验** (harness PG on orafo_gotest) |
| vitest `personal-node-boundary.test.ts` | **PASS** (3) | **隔离已验** (unit) |
| Shared main desk / dual-account | not run | **主台未验** / **WAITING** |
| Node DeletionMarker cron / full-chain | not claimed | residual |
| Continuous scroll-persist PUT product-complete | deferred | residual |
| Fake hard delete / payment / image / Meter / mem-2 | not touched | out of scope |

## Residuals after O

1. Node DeletionMarker table / cron dispatch / async full-chain (explicitly not claimed)
2. Continuous scroll-persist **product-complete** (same-seq PUT gate) — deferred
3. Node fork product path (still refuse on personal surface)
4. Cross-device / main-desk full hard sync; dual-account **WAITING**
5. mem-2 settings UI wiring (API ready since G; **勿碰**)
6. Payment / image / Meter / G-04 / Decision / GPU — out of scope
7. Mig 159+160+161 local only — **do not push**

## Tip text for @orafo管理员

Batch O local only (no push): shipped **node 硬删薄片** — mig 161 sync tombstone + DELETE honesty（empty/error/partial；DeletionMarker cron/full-chain 仍 not_ready）。隔离已验；主台 dual-account / 跨设备 sync 仍 WAITING 勿假 GREEN。continuous persist PUT 延期。勿碰 mem-2 / conversation-history*。红项：DeletionMarker cron、全链路、主台未验、PUT gate、node fork。
