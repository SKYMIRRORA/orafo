# Track5 A22-N05 事件时间不被读取/刷新时间代填（thin honesty）

- **时间**：2026-10-31 Asia/Singapore（UTC+8）
- **分支**：`mod5/a22-n05-event-time-vs-read-refresh`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-a22-n05-20261031\orafo`
- **base**：A22-N02 HEAD `7c091d3a97350317e981133f0c488d71ab0b1b3c`（code tip `3b7fd7781`）
- **勿 push**；勿 ping Kane；勿 CloudAgent；勿 PR
- **Outcome**：**FIX tip**（本地）
- **STOP**：未启动 A24-N05 / A23

## 语义（诚实；事件轴 ≠ 读取/刷新轴）

| 轴 | 字段 | 行为 |
|---|---|---|
| event_* | `occurredAt` / `createdAt` / ProcessStep.`time` | 仅来自事件发生/创建墙钟；缺失 →「时间未记录」 |
| read_* | `fetchedAt` / `refreshedAt` / `readAt` / `asOf` / `Date.now` | 仅作读取水位；**永不**代填事件时间 |
| `parseEventOccurrenceTime` | blank / invalid / ≤0 | → `undefined`（诚实缺失；不返回 0 / Date.now） |
| `formatEventOccurrenceTime` | missing | → `时间未记录` |
| `formatReadWatermarkTime` | asOf 等 | → `读取截至 …`（与事件时间文案分离） |
| outcome `read_as_event_time` | 把读取/刷新字段当事件时间 | 诚实阻断；`eventMs` 不泄漏 |
| outcome `event_time_missing_honest` | 事件时间缺失且有/无读取水位 | 显示缺失；不代填 |
| `allowClaimEventTime` | true 仅当 `event_time_known` ∧ `orthogonal_ok` | read_present / asOf / now 不置位 |

## 验收

| 项 | 位置 | Verdict |
|---|---|---|
| 纯 lib 双轴 + gate | `event-time-vs-read-refresh-honesty.ts` | **FIX** |
| workspace-activity `date()→0` 消除 | `workspace-activity.ts` → `parseEventOccurrenceTime`；`time`/`updated` 可为 `undefined` | **FIX** |
| ProcessStep `<time>` data-attr | `workspace-activity.tsx` + `resolveEventDisplayTime` | **FIX** |
| coverage.asOf 读取水位 | `formatReadWatermarkTime` + `data-read-watermark="asOf"` | **FIX** |
| personal-agent 事件 `<time>` | `formatEventOccurrenceTime` + data-attr on `occurredAt` | **FIX** |
| stub chat / mock botbot | - | **PARK KEEP** |

## 改动

1. `web/lib/orafo/event-time-vs-read-refresh-honesty.ts` + `.test.ts`（纯 lib）
2. `web/lib/orafo/workspace-activity.ts`：`date()` → `parseEventOccurrenceTime`；缺省不填 0；排序 missing last
3. `web/lib/orafo/workspace-activity.test.ts`：missing createdAt → undefined
4. `web/components/canvas/workspace-activity.tsx`：事件 format + asOf 水位文案 + data-attr
5. `web/components/assistant/personal-agent-workspace.tsx`：`time()` → shared missing label + data-attr
6. 本 handoff + AUDIT + TIP + R

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run \
  lib/orafo/event-time-vs-read-refresh-honesty.test.ts \
  lib/orafo/workspace-activity.test.ts
```

**25 passed**（2 files；N05 honesty + workspace-activity）

## 约束 / PARK

- 勿用 Date.now / fetch / refresh / asOf 代填事件发生时间；勿 payment / G-04 / Decision / GPU
- stub chat / botbot PARK KEEP
- 独立 WT 自 A22-N02 HEAD `7c091d3a9`；未改 N02 tip
- **未启动 A24-N05 / A23**
- 勿 push

## Tip SHA

`5b8451555a0770526acc6bc96a65ba6778695157` (short `5b8451555`)

- **code tip**: `5b8451555a0770526acc6bc96a65ba6778695157`
- **base**: `7c091d3a97350317e981133f0c488d71ab0b1b3c` (A22-N02 HEAD; code `3b7fd7781`)
- **docs tip / HEAD**: `fd4217ae32533ada80fdc01c018a504a56cafba4` (short `fd4217ae3`)
