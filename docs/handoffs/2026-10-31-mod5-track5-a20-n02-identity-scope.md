# Track5 A20-N02 配置/范围 → 首次请求身份贯通（thin honesty）

- **日期**：2026-10-31 21:48 Asia/Singapore（UTC+8）
- **分支**：`mod5/a20-n02-identity-scope`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-a20-n02-20261031\orafo`
- **base**：preview `ce2dbfbfb`（bot-integrate-20261031）
- **勿 push**；未 ping Kane；无 CloudAgent；无 PR
- **Outcome**：**FIX tip**（薄片）
- **STOP**：未启动 A20-N04

## 身份字段（沿用现有合同，未另造）

| 字段 | 来源 |
|---|---|
| `projectId` / `branchId?` / `targetObjectId?` | `PersonalRuntimeScope` |
| `profileRevision` | `personalAgent.profileRevision`（compose 无 turn 时对齐 harness Go zero `0`，不 invent 项目） |
| `memberPersonaId?` | 成员路径 `member.personaId` |
| `binding: workspace \| project` | 空 scope → 显式 workspace（自由讨论），不是缺省 invent 项目 |
| `requestNonce` / `pendingNonce` / `committedNonce` | 首次请求防双开 / 重放 |

## 库结论

| 面 | 证据 | Verdict |
|---|---|---|
| buildScopeIdentity 拒缺 revision / 空 projectId | `agent-scope-first-request-honesty.ts` | **FIX** |
| lock ≠ executionAuthorized | `executionAuthorized: false` 恒定 | **FIX** |
| unordered / identity_mismatch / duplicate / missing | `assertScopeFirstRequest` + data-attr | **FIX** |
| recoverOriginal 不 invent | `recoverOriginalScopeIdentity` | **FIX** |
| PAW chooseScope → lock；send → assert → acknowledge | `personal-agent-workspace.tsx` | **FIX**（薄接线） |
| botbot / live messaging | stub/mock | **PARK KEEP** |

## 交付

1. `web/lib/orafo/agent-scope-first-request-honesty.ts` + `.test.ts`
2. PAW：`chooseScope` 锁定；`send` 门禁；`data-scope-identity-kind`；草稿保留
3. 本文档 + AUDIT

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/agent-scope-first-request-honesty.test.ts
```

**12 passed**

## 禁区 / 未做

- 勿 invent openInAgent / resultRef / payment / G-04 / Decision / GPU / harness
- 无 xiaopai deep；无 live messaging；stub chat PARK KEEP
- 未启动 A20-N04
- 勿 push

## Tip SHA

（commit 后回填）