# R-1031 Track B A21-N01 — platform-console sample honesty

## Ticket
A21-N01 — 参数台采样覆盖、水位与部分读取诚实化（A14-06 残项）

## Verdict
**THIN_SLICE**

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `fe207cbbd`); resolve with `git rev-parse HEAD`.

## Scope done
- Pure helper `web/lib/orafo/platform-console-sample-coverage.ts`: authorized scope, sample window (24 / 200), truncation flags, lastCheckedAt, partial-fail unscanned ids, empty≠no-todos copy, ops caveat, continue-read merge dedupe by id, unknown keeps original id. `fullRangeEnum: false` always; lines never claim 全量覆盖 / 全部覆盖.
- Wired `loadPlatformConsole` to consume `projects/page` `hasMore`/`nextCursor`, per-project run `nextCursor` as `hasMoreRuns`, merge+cap with `runsTruncatedByCap`, attach `sampleCoverage` on `ConsoleSnapshot`.
- UI: Ledger empty/note use coverage helpers; Ops stuck section shows `consoleSampleOpsCaveat`.

## Not done / PARK
- No continuous scheduler / full-range enum (blocker kept explicit).
- creation-shares / workspace-activity PARK (out of scope).
- Did not touch WO-09 home files; did not collide with feat-a A21-N03 / mod-5 / WO-10.
- Continue-read is merge helper + hasMore/cursor exposure; no auto page-walker (thin slice).

## Files
- `web/lib/orafo/platform-console-sample-coverage.ts` (new)
- `web/lib/orafo/platform-console-sample-coverage.test.ts` (new)
- `web/lib/orafo/platform-console.ts` (wire)
- `web/components/platform-console.tsx` (wire)
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/platform-console-sample-coverage.test.ts lib/orafo/platform-console.test.ts
```
**15 passed** (6 new + 9 existing platform-console).

## AC one-liner
授权范围/采样窗口/截断/最后核对可见；续读去重；中途失败与未扫描可辨；空样本不推断全范围无待办；unknown 保原 ID；无全量枚举能力不标全量覆盖。

## Bans respected
No payment/G-04/Decision/GPU/Comfy/deepseek/face; no push/PR; local commit only.
