# Batch D — member vs personal client boundary

- Date: 2026-10-30 (Asia/Singapore)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Feature commit: `2577f3479` — `feat(personal-agent): tighten member vs personal client boundary (Batch D)`
- Tip commit: local docs handoff HEAD on branch (no push); confirm with `git log -1 --oneline`
- No push

## Scope delivered

Tighten **member vs personal** client boundary after Batch C (delete/fork UI hide + runtime no-op). Did **not** expand council/DAG/智囊团.

1. **Shared fence** `web/lib/orafo/personal-member-boundary.ts`
   - `isMemberAgentNamespace` — AgentStudio `:member:` draft namespaces
   - `personalPrivateMutationRefused(kind)` — stable refuse copy for delete/fork/profile/memory
   - `conversationIsMemberBound` — non-empty `personaId` on a conversation row
2. **Runtime** — `deleteConversation` / `forkConversation` refuse when `options.personaId` set **or** when the target row/detail is member-bound; throws before any mutating HTTP.
3. **Workspace** — settings button and `onMemoryIntent` path gated with `!member` (miswired callbacks ignored under member preview).
4. **Settings / memory-intent** — light namespace refuse only: if `namespace` contains `:member:`, load/write profile & memory short-circuit with refuse copy (no HTTP). **Not** a mem-1/mem-2 memory-management rewrite.
5. **Tests** — member path asserts no personal-private mutating HTTP (`DELETE` conversation, `POST` forks, `/personal-agent/` mutations).

## Files touched

| Path | Change |
| --- | --- |
| `web/lib/orafo/personal-member-boundary.ts` | new shared fence helpers |
| `web/lib/orafo/personal-member-boundary.test.ts` | unit coverage for helpers |
| `web/lib/orafo/personal-agent-runtime.ts` | delete/fork refuse via helpers + member-bound row check |
| `web/lib/orafo/personal-agent-runtime.test.ts` | member delete/fork no-write assertions tightened |
| `web/lib/orafo/member-agent-runtime.test.ts` | never issues personal-private mutating HTTP |
| `web/lib/orafo/personal-agent-workspace.test.ts` | miswired `onSettings` ignored under member |
| `web/components/assistant/personal-agent-workspace.tsx` | `!member` for settings + memory-intent |
| `web/components/assistant/personal-agent-settings.tsx` | member-namespace refuse on profile/memory load+write |
| `web/components/assistant/personal-memory-intent.tsx` | member-namespace refuse on memory load+write |

## Not touched (by design)

- `use-personal-agent-runtime.ts` — already forwards `personaId`; runtime owns the fence
- `member-agent-runtime*` / `member-conversation-scope*` / `member-target-picker` — no product API changes needed beyond the new member-runtime test
- `conversation-history*` (mod-3)
- council / DAG / 智囊团
- payment / G-04 / Decision / GPU / Meter

## mem-* collision (honest)

| Area | Action |
| --- | --- |
| Memory management pages / API owned by mem-1/mem-2 | **Skipped wholesale rewrite** |
| Settings + memory-intent under `:member:` namespace | Light refuse fence only; document gap |
| Gap | If mem-* later mounts personal memory UI under a member draft namespace without `:member:` in the string, this fence will not catch it — mem-* owns that track |

## Forbidden (honored)

- No `conversation-history*` edits
- No council/DAG expansion
- No payment / G-04 / Decision / GPU / Meter
- No mem-* memory UI/API wholesale fight
- No push; no asking Kane

## Verification

| Check | Result | Notes |
| --- | --- | --- |
| vitest `personal-member-boundary.test.ts` | **PASS** 3/3 | from `web/` |
| vitest `personal-agent-runtime.test.ts` | **PASS** (full file) | includes member delete/fork no-write |
| vitest `member-agent-runtime.test.ts` | **PASS** (full file) | includes personal-private mutating HTTP refuse |
| vitest `personal-agent-workspace.test.ts` | **PASS** 8/8 | includes miswired settings under member |
| Combined targeted suites | **PASS** 93 + 8 = **101** green | EXIT=0; run from `web/` with repo vitest aliases |
| 隔离 (member no personal-private mutating HTTP) | **隔离已验** (unit/mock) | Mock HTTP; no live dual-account |
| 主台 / dual-account browser | **主台未验** | Will not fake 主台 green |

## Honest leftover for main desk / Batch E

All **主台未验**. Parent handles Batch E. Do not treat unit PASS as desk green.