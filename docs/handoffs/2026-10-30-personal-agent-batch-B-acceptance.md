# Batch B — unfinished §5 acceptance evidence

- Date: 2026-10-30 (Asia/Singapore)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Base handoff tip: `cf977eeaf` then this B commit
- Ephemeral PG: `orafo-pa-audit-B-pg` `127.0.0.1:55491` (not 55432/8089)
- No push

## Checks

| ID | Item | Result | Notes |
| --- | --- | --- | --- |
| B1 | 跨用户隔离 | **隔离已验** · **主台未验** | httpapi `TestPersonalMemoryHTTPReviewedLifecycleAndAccountIsolation` PASS EXIT=0 (~20.7s) |
| B2 | 草稿不串 | **隔离历史已有 / 本轮未复跑 UI** · **主台未验** | R-1020-35 editor-owner; no Playwright this session |
| B3 | 原报价绑定 | **未本轮实测** · **主台未验** | No Meter/payment; will not fake checkout |
| B4 | unknown 原 ID | **隔离已验** · **主台未验** | `TestPersonalAgentCommand*` PASS EXIT=0 (~36.6s) |
| B5 | 旧任务只 GET 原 ID | **隔离部分已验** · **主台未验** | Command GET metadata only; no old paid redispatch |
| A3 leftover | Forget purge / history withdrawal | **隔离已验** | harness `TestPostgresMemoryForgetPurgesCompilerAndSpool` + `TestPersonalMemoryHistoryAndInFlightWithdrawal` PASS EXIT=0 (~27.4s) |
| data | PersonalAgent/Memory | **隔离已验** | `go test ./internal/data/ -run TestPersonalAgent\|TestPersonalMemory` PASS EXIT=0 (~30.2s) |

## Commands

| Command | EXIT |
| --- | --- |
| httpapi Lifecycle+LostACKForget | 0 |
| httpapi TestPersonalAgentCommand | 0 |
| data TestPersonalAgent\|TestPersonalMemory | 0 |
| harness ForgetPurges + MemoryHistory withdrawal | 0 |

## Boundaries

No push; no mod-3 archive edits; no payment/Meter; no shared migrate/8089; no auto-inject redesign.

## Honest leftover for main desk

All **主台未验**. Shared desk / real dual-account browser not run.
