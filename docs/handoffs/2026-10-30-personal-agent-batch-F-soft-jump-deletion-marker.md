# Batch F — soft jump + DeletionMarker pending write (honest thin slices)

- Date: 2026-10-30 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before F: `4236f995b` (Batch E ledger)
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (vitest unit/mock + harness PG deletion gate). **主台未验**.

## Investigation (three open areas)

| Area | Decision | Why |
| --- | --- | --- |
| hard-scroll / relativeOffset | **Ship soft jump + offset PUT path**; hard-scroll stays residual | R16 / design: tip is「提示非硬同步」. Auto scrollTop from remote tip would fight product. Personal UI gap was: tip display-only + `relativeOffset` always `0`. |
| DeletionMarker full chain | **Ship pending marker write + in-session soft refuse**; async/export/outbox stay residual | Personal DELETE already had sync tombstone + deletionEpoch. Thin slice: same-tx `pending` marker row + client knownDeletions refuse. Not the worker. |
| node delete · fork | **Residual only** | No personal-node client path distinct from mod-3 `conversation-history*`. Inventing node UI there is forbidden. Node still `archived` only. |

## Shipped thin slices

### 1) Soft jump-to-read-tip + relativeOffset persist path (personal workspace/runtime)

- Tip banner: status text「提示非硬同步」+ button「跳到该序号」(user-initiated `scrollIntoView` to `data-turn-id`; clears `followLatest`). **Not** auto hard-scroll on open.
- `reportReadThrough(anchorTurnId?, relativeOffset?)` now forwards finite offset (else `0`).
- Helpers: `normalizeReadRelativeOffset`, `turnIdForReadSeq`.

### 2) DeletionMarker pending write + soft refuse (personal delete path)

- Migration `159_personal_conversation_deletion_marker.sql`.
- `DeletePersonalConversation` inserts `processing_state='pending'` in the same transaction as the sync tombstone.
- Client `knownDeletions` map: soft-refuse `openConversation` / read-state report after in-session DELETE.
- **Still not claimed:** async cleanup worker, export revoke, outbox tombstone sweep, cross-device attach reject beyond existing sync gate.

## Files

| Path | Change |
| --- | --- |
| `backend/migrations/159_personal_conversation_deletion_marker.sql` | new marker table |
| `backend/internal/harness/personal_deletion.go` | pending marker INSERT |
| `backend/internal/harness/personal_deletion_test.go` | assert `pending` row |
| `web/lib/orafo/personal-agent-runtime.ts` | helpers, relativeOffset PUT, knownDeletions |
| `web/components/assistant/personal-agent-workspace.tsx` | soft jump tip + `data-turn-id` |
| `web/components/assistant/personal-agent-workspace.css` | tip jump styles |
| `web/lib/orafo/personal-agent-runtime.test.ts` | Batch F unit cases |
| `web/lib/orafo/personal-agent-workspace.test.ts` | tip markup case |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| vitest (web suite including personal-agent-runtime/workspace) | **PASS** (5459 passed) | **隔离已验** (unit/mock) |
| `go test ./internal/harness/ -run TestPersonalConversationDeletionGate` | **PASS** (~5.4s) | **隔离已验** (harness PG) |
| Shared main desk / dual-account browser | not run | **主台未验** |
| Hard-scroll auto sync | not shipped | residual by design |
| DeletionMarker async / export / outbox | not shipped | residual |
| Node delete/fork | not shipped | residual |

## Forbidden (honored)

- No mem-* deep redesign; no `conversation-history*` edits
- No payment / G-04 / Decision / GPU / deepseek-harness
- No fake 主台验收; no five-tier fake upgrade
- No push

## Residuals after F

1. Hard-scroll auto sync (product still tip-not-hard; soft jump only)
2. DeletionMarker async cleanup, export revoke, outbox tombstones
3. Node conversation delete / fork
4. 主台 dual-account for A–F paths
5. mem-* management pages (Batch D light fence only)
