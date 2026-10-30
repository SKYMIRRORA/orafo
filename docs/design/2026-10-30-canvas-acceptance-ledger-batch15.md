# 画布验收对账 · Batch15（o6）

AS_OF: 2026-10-30 15:40 Asia/Singapore · tip `9460af5d0`（基线 Batch14 ledger `b04ae4a21`；本机 tip 已含 Track B thin slice，未 push）
范围：Batches 4–7 已标 done 的 P2 为主，26 条（D2-06/07/08、D1-06～09、D3-03～09、D4-07～10、A-06/A-07、B-08）。
规则：证据=vitest 文件+用例名（本批已跑通）或只读 code 指针；缺证据才降级。未改 poster-*/poster-export、未改 workbench 图文/海报顶栏导出分支；未碰 feat-b（D5-05～09/制作卡）与 feat-c（D6-01～05/layer-animation）。

## Vitest（本批）

```
cd web
npx vitest run --passWithNoTests \
  lib/orafo/canvas-composer-gates.test.ts \
  lib/orafo/canvas-node-chrome.test.ts \
  lib/orafo/node-look.test.ts \
  lib/orafo/composer-picks.test.ts \
  lib/orafo/media-library-quota.test.ts \
  lib/orafo/canvas-honest-labels.test.ts \
  lib/orafo/film-image-review.test.ts \
  lib/orafo/editor-draft.test.ts \
  lib/orafo/editor-draft-status.test.ts \
  lib/orafo/creation-brief.test.ts \
  lib/orafo/compose-ratio.test.ts \
  lib/orafo/media-studio-audio.test.ts \
  lib/orafo/script-classification.test.ts \
  lib/orafo/drama-task-plan.test.ts \
  lib/orafo/platform-console.test.ts \
  lib/orafo/canvas-batch15-evidence.test.ts
# -> 16 files / 133 tests PASS
```

本批新增薄片证据：`web/lib/orafo/canvas-batch15-evidence.test.ts`（source-scan：D4-07/08、B-08、D3-07/09、D1-08、D2-07、D4-09）。

## 对账表

| ID | pri | status | evidence |
|----|-----|--------|----------|
| D2-06 | P2 | done GREEN | vitest canvas-node-chrome.test.ts locked look pills；node-look.test.ts |
| D2-07 | P2 | done GREEN | vitest canvas-batch15-evidence.test.ts NodeVideoPreview play/pause |
| D2-08 | P2 | done GREEN | vitest canvas-node-chrome.test.ts nodeCandidateSlice/MoreCount (D2-08) |
| D1-06 | P2 | done GREEN | vitest canvas-composer-gates.test.ts polishAudioDescription |
| D1-07 | P2 | done GREEN | vitest canvas-composer-gates.test.ts composerInputLocked |
| D1-08 | P2 | done GREEN | vitest canvas-batch15-evidence.test.ts paste→addReferenceFile |
| D1-09 | P2 | done GREEN | vitest canvas-composer-gates.test.ts titleTargetsForSelection |
| D3-03 | P2 | done GREEN | vitest media-studio-audio.test.ts studioComposeAudioField (D3-03) |
| D3-04 | P2 | done GREEN | vitest composer-picks.test.ts writeComposerModel("audio") |
| D3-05 | P2 | done GREEN | vitest media-library-quota.test.ts formatLibraryUploadQuota |
| D3-06 | P2 | done GREEN | vitest canvas-honest-labels.test.ts D3-06 打开素材库 |
| D3-07 | P2 | done GREEN | vitest canvas-batch15-evidence.test.ts setKind clears pending+confirm |
| D3-08 | P2 | done GREEN | vitest film-image-review.test.ts filmImageApproveBlockedReason |
| D3-09 | P2 | done GREEN | vitest compose-ratio.test.ts + batch15-evidence D3-09 |
| D4-07 | P2 | done GREEN | vitest canvas-batch15-evidence.test.ts accepted===false 才不写「已交给」；script-classification.test.ts helpers |
| D4-08 | P2 | done GREEN | vitest canvas-batch15-evidence.test.ts chooseCandidate 无 changeTaskType |
| D4-09 | P2 | done GREEN | vitest canvas-batch15-evidence.test.ts change() clears lastValidated；drama-task-plan.test.ts draft |
| D4-10 | P2 | done GREEN | vitest editor-draft.test.ts + editor-draft-status.test.ts 空正文不写可继续 |
| A-06 | P2 | done GREEN | vitest creation-brief.test.ts holdCreationNotice |
| A-07 | P2 | done GREEN | vitest platform-console.test.ts activityNotices + nextAction「不重新发送」；activity-notices.tsx 接线 |
| B-08 | P2 | done GREEN | vitest canvas-batch15-evidence.test.ts writeProjectMeta flush→toast；rename/favorite 共用 |

## 降级

无（均有 vitest；未发明证据）。D4-08 旧 box 草稿曾见 changeTaskType，本机 tip 已确认 chooseCandidate 仅 setRead。

## Batch14 GREEN-code 加强（可选）

未另加 Batch14 薄片；D1-03/D3-06 已在 canvas-honest-labels；其余仍保留 Batch14 GREEN-code。

## Batch16 tip

下批对账：Batches 8–13 已 done（含台账边界薄片 M-* / D6-06～10 / D5-01～04 等）；仍避 feat-b/c 与 poster 导出。