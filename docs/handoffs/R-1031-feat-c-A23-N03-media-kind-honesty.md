# R-1031 feat-c A23-N03 — 未识别非状态枚举不冒充已知类型

## Slice
- Ticket: A23-N03
- Branch: feat-c/honesty-empty-error-20261030
- Scope: MIME → media-kind label honesty in workspace-activity summary/share/history asset rows

## Fix
- Added `web/lib/orafo/media-kind-honesty.ts`: `classifyMediaKind` / `honestMediaKindLabel`
  - known: `image/*`→图片, `video/*`→视频, `audio/*`→音频
  - unrecognized MIME: raw trimmed value (not 文件/图片/视频/音频)
  - missing/blank: 未知
- Wired `workspace-activity.tsx`: local `mediaKind` false-default-to-文件 replaced with `honestMediaKindLabel` (3 call sites: share preview, share assets, history assets)

## Tests
`cd web && npx vitest run lib/orafo/media-kind-honesty.test.ts` → 4 passed

## Out of slice / PARK
- Icon ternary unknown→Music2 in same file: renderer expansion ban — leave
- Other MIME false-maps (sandbox-inspection→音频, film-timeline/community→图片): not this consumer
- A22-N03 workspace-activity runCount-as-任务数 residual: different axis; leave
- WO-10 PARK KEEP; no Home→list→detail→supervise
- No push / no PR

## Confirm
Local commit only. Known mappings preserved; unknown MIME no longer folds into 文件.