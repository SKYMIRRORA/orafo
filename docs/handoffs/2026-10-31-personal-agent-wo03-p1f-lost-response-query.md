# WO-03 / P1-F 丢响应后按原操作身份查询结果（personal-agent Bot WT）

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a`
- Branch: `codex/personal-agent-bot-mode-p0a`
- Baseline HEAD before this slice: `a9d6cee9c` (WO-02 docs tip; feat WO-02 `dbe825e44`)
- **Local only. No push. No PR. No GitHub #18 merge. No WO-07. No live acceptances API.**
- Soft gap BotDetailShell edit form: **deferred** (steering); not in scope.
- Admin CLEAR: WO-01/02 honest STUB. Do **NOT** implement live GET `/api/v1/bot-acceptances` in this run.

## AC quote (A18 / WO-03)

1. 请求发出前保留合同规定的原操作身份及目标；刷新后能按既有恢复机制找到该操作。
2. 服务端可能已处理但响应丢失时，显示“结果待核对”，不推断成功或失败。
3. 刷新及“核对原操作”只执行合同规定的读取，不自动重放 accept/reject，不另造操作 ID。
4. 暂未查到、查询失败或仍处理中，均不能直接判定原操作未执行。
5. 获取权威结果后，按同一对象和同一回执更新列表、详情及动作状态。
6. 切换对象后恢复原操作，不得将结果写入当前另一个对象。
7. 覆盖服务端成功后丢响应、请求是否抵达未知、查询失败后恢复、刷新恢复、切换对象后恢复。
8. 若现有接口无法查询原结果，明确记录“原回执查询合同未满足”，不能以再次写请求充当恢复。

## Wire vs stub decision

| Decision | **STUB (honest) / BLOCKED for live close** — no receipt-query / bot-acceptances API |
| --- | --- |
| Evidence | Desk atop WO-02: bots registry EXISTS; **no** pending-acceptance list/detail; **no** decide POST; **no** original-operation receipt query. Admin forbade inventing live GET `/api/v1/bot-acceptances` this run (next knife AFTER WO-03 stub). |
| UI consequence | `#bot-admin/supervise/:id` shows **核对原操作** button **visible but disabled** when `BOT_SUPERVISE_OUTCOME_QUERY_WIRING='not-wired'`. Copy: 原回执查询合同未满足（尚未接线）/ 结果未确认时不会假装已验收或已拒绝 / 不能以再次写请求充当恢复. **No** fake confirmed accepted/rejected. |
| Recovery ≠ replay | `shouldReplaySuperviseDecisionAsRecovery() === false` always; `shouldQuerySuperviseOutcomeByIdentity` requires `wiring==='live'` + explicit query + preserved identity (acceptanceId + intendedAction). |
| Gap to close later | Flip outcome-query (+ decision/list) wiring to `live` when receipt-query lands; wire READ by original identity into shell; keep `resolveRecoveredOutcomeSuccess` / `shouldApplyRecoveredSuperviseOutcome` gates. |

## 拍板 fields（留待后续刀 — 本票不实现 live API）

Admin 拍板记入 handoff only（WO-03 stub 之后才做 live）：

- List pending: `GET /api/v1/bot-acceptances?status=pending`
- POST `/:id/accept|reject`
- Fields: `id` / `bot_id` / `task_id?` / `title` / `summary?` / `created_at` / `status`
- No Decision / G-04 fake；no bot↔bot

## Chinese UX copy (shipped)

- Outcome not-wired title: 原回执查询尚未接线
- Outcome not-wired body: 原回执查询合同未满足（尚未接线）。丢响应后不能以再次写请求充当恢复；结果未确认时不会假装已验收或已拒绝。
- Unconfirmed (live reserved): 结果待核对 / 结果未确认，可按原操作查询。…
- Button label (stub): 核对原操作（未接线）
- No-fake note: 结果未确认时不会假装已验收或已拒绝（未接线、查询失败或合同未满足时均如此）。
- No-replay note: 丢响应后按原操作身份只读查询；不会自动重放 accept/reject，也不会另造操作 ID。

## Scope shipped

| Item | Status |
| --- | --- |
| Outcome-query honesty in `bot-supervise.ts` | Done — wiring `not-wired`; identity; shouldQuery; never-replay; apply/recover gates |
| Detail shell 「核对原操作」 | Done — visible, disabled under not-wired; no fake success |
| BotDetailShell edit form | **Deferred** — untouched |
| Live GET `/api/v1/bot-acceptances` | **Out of scope** (admin) |
| WO-07 / `#home` Agent↔Bot | **Not started** |
| PA `153_account_starred_skill_ids.sql` / #18 | Untouched |
| Vitest | Done — see Verify |
| Fake live / Decision/G-04/payment / bot↔bot / push | **Out of scope** |

## Admin questions (留待核)

1. Receipt query path when live: same GET-by-id as supervise detail, or dedicated outcome-by-operation-identity?
2. Must clientRequestId be part of identity contract, or acceptanceId+action enough?
3. Concurrent lost-response + second explicit decide semantics?

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/bot-supervise.ts` | WO-03 outcome-query wiring + helpers |
| `web/lib/orafo/bot-supervise.test.ts` | WO-03 tests (lost-response does not invent success) |
| `web/components/bot-shell.tsx` | Detail 「核对原操作」 UI (honest stub) |
| `docs/handoffs/2026-10-31-personal-agent-wo03-p1f-lost-response-query.md` | this handoff |

## Verify (desk)

```
cd web
npx vitest run lib/orafo/bot-supervise.test.ts lib/orafo/studio-shell-mode.test.ts
```

Result (2026-10-31 Asia/Singapore): Test Files 2 passed; Tests 35 passed.

## Tip text for orafo管理员

WO-03 / P1-F **STUB** 丢响应后按原操作身份查询结果诚实薄片（local Bot WT only, **no push**）: atop `a9d6cee9c`. **Decision=STUB/BLOCKED** — 无 receipt-query / bot-acceptances API；详情页「核对原操作」**可见但 disabled/not-wired**；**无**假「已验收」/「已拒绝」；`shouldReplay` 恒 false；`shouldQuery` 仅 live+explicit+原操作身份（acceptanceId+intendedAction）；拍板字段记入 handoff，**未**实现 live GET `/api/v1/bot-acceptances`；BotDetailShell edit 仍 deferred；153/#18 未动；**WO-07 未开始**。vitest 35 passed. Feat tip + docs tip = this commit chain (local no push).
