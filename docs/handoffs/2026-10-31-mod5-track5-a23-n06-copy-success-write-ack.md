# Track5 A23-N06 复制成功须等写入回执 (thin honesty)

- **日期**: 2026-10-31 Asia/Singapore (UTC+8)
- **分支**: `mod5/a23-n06-copy-success-write-ack`
- **WT**: `C:\Users\qianye\.codex\worktrees\mod5-a23-n06-20261031\orafo`
- **base**: A23-N04 HEAD `4918b72b3b077dedcba7f1b3c2ce6c4f7078bad9` (code tip `a5ab51445`)
- **勿 push**; 勿 ping Kane; 勿 CloudAgent; 勿 PR
- **Outcome**: **FIX tip** (本地)
- **STOP**: 本 tip 完成后 idle（A28 无 mod-5 tickets）

## 规则（复制成功 ≠ fire-and-forget）

| 轴 | 字段 / attr | 规则 |
|---|---|---|
| writeState | `pending` / `acked` / `failed` | 成功 UI 只认 `acked` |
| gate | `gateCopySuccess` | allowSuccess **仅** writeState===acked |
| pending | — | pending ≠ success；禁止提前 toast.success |
| failed | — | failed ≠ 静默成功；须可理解失败反馈 |
| DOM | `data-copy-success-write-ack` | pending/acked/failed |

## 范围

| 项 | 路径 | Verdict |
|---|---|---|
| 纯 lib + gate | `copy-success-write-ack-honesty.ts` | **FIX** |
| workbench 节点复制 | `copySelection` 等写入回执再 toast | **FIX** |
| tests | honesty vitest | **FIX** |
| stub chat / mock botbot | — | **PARK KEEP** |

## 改动

1. `web/lib/orafo/copy-success-write-ack-honesty.ts` + `.test.ts`（纯 lib）
2. `web/components/workbench.tsx`: `copySelection` 去掉 fire-and-forget `toast.success`；等 `clipboard.writeText` 回执后再 success；无 API / reject → error note
3. 本 handoff + AUDIT + TIP + R

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run \
  lib/orafo/copy-success-write-ack-honesty.test.ts
```

**14 passed** (1 file)

## 保留方式 / PARK

- `gateCopySuccess.allow` 只在 `acked`
- `resolveCopyWriteAckState`：无 write API → failed；settled fulfilled → acked
- UI: success toast 仅 gate.allow；失败用 `COPY_FAILED_NOTE` / `COPY_UNAVAILABLE_NOTE`
- 无 payment / G-04 / Decision / GPU；无 xiaopai deep
- stub chat / botbot **PARK KEEP**
- 独立 WT 自 A23-N04 HEAD `4918b72b3`
- **勿 push**

## Tip SHA

- **code tip**: `2de0c80b8f324b6e782cf1a5447354583a5e80ab`
- **docs tip / HEAD**: `ccd44ddccfc83c92cb23b2c5bdbc560703cef404` (short `ccd44ddcc`); HEAD `ccd44ddccfc83c92cb23b2c5bdbc560703cef404`
- **base**: `4918b72b3b077dedcba7f1b3c2ce6c4f7078bad9` (A23-N04 HEAD; code `a5ab51445`)
