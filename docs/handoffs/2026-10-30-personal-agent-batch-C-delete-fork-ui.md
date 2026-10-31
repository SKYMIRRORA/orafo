# Batch C — R16 delete confirm + fork UI (personal conversations)

- Date: 2026-10-30 (Asia/Singapore)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Feature commit: `090f8dd3f` — `feat(personal-agent): delete confirm + fork UI for personal conversations (R16)`
- Tip commit: local docs handoff HEAD on branch (no push); confirm with `git log -1 --oneline`
- No push

## Scope delivered

1. **Delete confirmation UI** (personal path only) → `DELETE /runtime/personal/conversations/{id}` with CAS `{expectedRevision}`; prunes list; opens next conversation when current deleted.
2. **Fork UI** from a completed turn (`succeeded`/`failed`/`cancelled` + valid `historyOrder`) → `POST .../forks` with `{id,requestId,throughTurnId,expectedSourceDigest}`; client digest `personal_fork_prefix_v1`; loads older prefix first (≤64 pages); **zero new Run**.
3. **Read tip** remains soft status only (no hard scroll sync).
4. **Member mode**: delete/fork hidden in UI; runtime throws no-op (no writes).

## Files touched

| Path | Change |
| --- | --- |
| `web/lib/orafo/personal-agent-runtime.ts` | deletion/fork types, digest helper, `deleteConversation`, `forkConversation`, error codes |
| `web/lib/orafo/use-personal-agent-runtime.ts` | export delete/fork on controller |
| `web/components/assistant/personal-agent-workspace.tsx` | delete confirm + fork CTA |
| `web/components/assistant/personal-agent-workspace.css` | delete/fork styles |
| `web/lib/orafo/personal-agent-runtime.test.ts` | mock DELETE/forks + R16 cases |
| `web/lib/orafo/personal-agent-workspace.test.ts` | personal vs member UI |

## Forbidden (honored)

- No edits to `conversation-history*`
- No archive / mod-3 / payment / Meter / shared migrate / 8089
- No push; no asking Kane

## Verification

| Check | Result | Notes |
| --- | --- | --- |
| vitest `personal-agent-runtime.test.ts` + `personal-agent-workspace.test.ts` | **PASS** 90/90 | EXIT=0 (~1.6s); includes 4 R16 delete/fork cases + 2 UI cases |
| 隔离 (delete/fork CAS + member no-write) | **隔离已验** (unit/mock) | Mock server CAS revision + member personaId rejects without writes |
| 主台 / dual-account browser | **主台未验** | Will not fake 主台 green |
| Fork digest vs harness Go | **隔离部分已验** | Client digest matches documented `personal_fork_prefix_v1` shape; live harness HTTP not re-run this batch |

## Honest leftover for main desk / Batch D

All **主台未验**. Parent handles Batch D. Do not treat unit PASS as desk green.
