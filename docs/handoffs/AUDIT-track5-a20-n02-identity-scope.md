# AUDIT Track5 A20-N02 scope→first-request identity

| 项 | 状态 |
|---|---|
| 配置/范围锁定身份（PersonalRuntimeScope + profileRevision） | **FIX** |
| 首次请求身份贯通；mismatch → 阻断 | **FIX** |
| unordered（未锁定先请求）→ 阻断 | **FIX** |
| duplicate（重放/双开 nonce）→ 阻断 | **FIX** |
| missing（空/缺 revision 或不完整）→ 阻断，不 invent | **FIX** |
| 配置锁定 ≠ 执行授权（executionAuthorized 恒 false） | **FIX** |
| 阻断保留草稿；recover 不生成替代身份 | **FIX** |
| stub chat / mock botbot messaging | PARK KEEP |
| push / PR / CloudAgent / Kane ping | 无 |
| vitest | **12 passed** |

## Tip lineage

| Tip | base / note |
|---|---|
| preview integrate | `ce2dbfbfb` BotDetailShell live GET |
| **A20-N02** | this tip — 身份贯通 thin honesty |