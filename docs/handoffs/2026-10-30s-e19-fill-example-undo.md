# 2026-10-30s E19 fill-example undo (thin alt)

## Meta

| Field | Value |
| --- | --- |
| Batch | 2026-10-30s |
| Suite | **E19** local-utility fill-example + undo (inventory thin alt) |
| Start tip | `b15ca0944df4da297b28701dcd498b22c7d4bad6` (30r W06-return-keep PARTIAL) |
| Branch | `fix/live-reverify-w06-e09-e16-5b28-20261030` |
| Worktree | `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\live-reverify-5b28-20261030` |
| machineId | `583d2104-269e-477d-9cd5-7954f6caa835` |
| Kit PASS remains | `957c379df` / `results-30p.json` **unchanged** |
| listDenied | `f4a95cdd6` (not re-run) |
| Live | Vite `:5175` + API `:8790` |
| Push | **NO** |

## Product tip (this batch)

| Path | Change |
| --- | --- |
| `web/lib/orafo/example-fill-undo.ts` | Prior capture also keeps **options-only** edits when input is empty (was skipped by early return). |
| `web/lib/orafo/example-fill-undo.test.ts` | Covers options-only capture / no-capture when options already match example. |
| `web/components/local-utility-workbench.tsx` | **Unchanged** this tip — fill/撤销示例 wire from `ae0499a23` already present; verified live. |

## Evidence

### Unit

```
npx vitest run lib/orafo/example-fill-undo.test.ts
→ 2 passed (example-fill-undo)
```

### Live (JSON SoT)

| Field | Value |
| --- | --- |
| Spec | `.local/live-verify-20261030/live-verify-e19-fill-example-undo.spec.ts` |
| Config | `.local/live-verify-20261030/playwright.e19.config.ts` |
| Results | `.local/live-verify-20261030/e19-fill-example-undo-results.json` (= `results-30s-e19-fill-example-undo.json`) |
| at (UTC) | `2026-10-30T17:27:25.019Z` |
| at (Asia/Singapore) | **2026-10-31 01:27:25 Asia/Singapore** |
| Playwright line | `1 passed` — **not** product PASS by itself; JSON verdict is SoT |

Live steps (utility-text-chunk @1440):

1. empty input + options 1000/100 → 填入示例 → example applied; **撤销示例** shown; undo restores empty + 1000/100
2. draft `我的草稿E19-prior-keep` + 50/5 → fill → example+20/4; run → result len=408; undo → draft+50/5; `#utility-output` gone
3. tool switch to `#tools/utility-math` clears undo affordance

Artifacts: `e19-entry.png`, `e19-empty-fill.png`, `e19-after-fill.png`, `e19-after-undo.png`, `e19-tool-switch.png`

## Verdict

| ID | Verdict | Reason |
| --- | --- | --- |
| **E19** | **PASS** | Edited input and options recoverable via 撤销示例; result cleared on fill/undo (bound to current input); options-only prior fixed + unit/live proven. Not a data-loss incident claim — UX recovery slice closed. |

## Forbidden (untouched)

payment / G-04 Decision enable / MuseTalk GPU / MiniMax paid / shared deploy / Drama Available fake-complete / canvas big redesign / DeepSeek / channel-keys/o3 / fake green / ResilientImage / `--ds-*`

## Push

NO / do not push

## Notes for parent

- Prefer next leftovers still open in inventory (not E19).
- Kit W06/E09/E16 PASS at 30p remains; W06-return-keep stays PARTIAL (30r).
- Written 2026-10-31 01:27 Asia/Singapore
