# 画布验收对账 · Batch14（o6）

AS_OF: 2026-10-30 15:10 Asia/Singapore · tip `03f51d8e9`（基线曾记 bbd4c8935；本机 tip 已前移含 Track B/feat-a，未 push）
范围：Batches 1–3 已标 done 的 P0/P1 为主，25 条。
规则：证据=vitest 文件+用例名（本批已跑通）或只读 code 指针；缺证据才降级。未改 poster-*/poster-export、未改 workbench 图文/海报顶栏导出分支。

## Vitest（本批）

```
cd web
npx vitest run --passWithNoTests lib/orafo/creation-brief.test.ts lib/orafo/project-list-state.test.ts lib/orafo/project-open.test.ts lib/orafo/canvas-open-intent.test.ts lib/orafo/projects-duplicate.test.ts lib/orafo/canvas-boards.test.ts lib/orafo/canvas-finder.test.ts lib/orafo/canvas-object-text-apply.test.ts lib/orafo/composer-picks.test.ts lib/orafo/product-visual-ui.test.ts lib/orafo/script-editor-find.test.ts lib/orafo/script-preparation.test.ts lib/orafo/home-creation-draft.test.ts lib/orafo/project-asset-library.test.ts lib/orafo/inspiration-explore.test.ts lib/canvas-interaction.test.ts lib/orafo/canvas-composer-gates.test.ts lib/orafo/node-look.test.ts lib/orafo/entity-revisions.test.ts
# -> 19 files / 156 tests PASS

npx vitest run --passWithNoTests lib/orafo/images.test.ts lib/orafo/canvas-node-chrome.test.ts
# -> 2 files / 14 tests PASS
```

## 对账表

| ID | pri | status | evidence |
|----|-----|--------|----------|
| B-01 | P0 | done GREEN | vitest project-open.test.ts projectNeedsLoad archived/unknown |
| D4-01 | P0 | done GREEN-code | script-setter.tsx confirmBlockedReason + setter-confirm-gap（无独立 vitest） |
| D5-01 | P0 | done GREEN | vitest entity-revisions.test.ts RO list/snapshot |
| A-01 | P1 | done GREEN | vitest creation-brief.test.ts explicitKind (A-01) |
| A-02 | P1 | done GREEN-code | page.tsx / studio-home.tsx EditorDraftStatus onRestore |
| A-03 | P1 | done GREEN | vitest project-list-state.test.ts loading/error/empty |
| A-04 | P1 | done GREEN-code | page.tsx startNew('agent') |
| B-02 | P1 | done GREEN | vitest images.test.ts prepareReferenceImage + page 带入 |
| B-03 | P1 | done GREEN | vitest canvas-open-intent.test.ts |
| B-04 | P1 | done GREEN-code | project-asset-library.tsx listError 失败态 |
| B-05 | P1 | done GREEN | vitest projects-duplicate.test.ts Idempotency-Key |
| D1-01 | P1 | done GREEN-code | workbench quotedImageModel -> pendingImageGeneration（只读） |
| D1-02 | P1 | done GREEN | vitest composer-picks.test.ts filterComposerSkills(mine) |
| D1-03 | P1 | done GREEN-code | node-prompt.tsx 输入即写入 hint |
| D1-04 | P1 | done GREEN | vitest canvas-object-text-apply.test.ts |
| D1-05 | P1 | done GREEN-code | Batch2 历史定位+controls；node-chrome PASS |
| D2-01 | P1 | done GREEN | vitest node-look.test.ts readAudioOutput |
| D2-02 | P1 | done GREEN | vitest canvas-interaction.test.ts linkRefusal |
| D2-03 | P1 | done GREEN-code | workbench fitCanvas nodeOnCanvas（只读） |
| D2-04 | P1 | done GREEN-code | workbench focusNode selectCanvas（只读） |
| D2-05 | P1 | done GREEN | vitest canvas-finder.test.ts 查找更多 |
| D3-01 | P1 | done GREEN-code | media-studio.tsx 无模型 hint |
| D3-02 | P1 | done GREEN | vitest product-visual-ui.test.ts |
| D4-02 | P1 | done GREEN | vitest script-editor-find.test.ts scriptFindAnchorLine (D4-02) |
| D4-03 | P1 | done GREEN-code | script-editor.tsx DOCUMENT_LIMIT format toast |
| D4-04 | P1 | done GREEN-code | script-editor.tsx script-chat-collapsed status+停止 |
| D4-05 | P1 | done GREEN-code | script-setter.tsx removePerson 移除这位人物 |

注：表含 27 行含 D4-03/04/05 扩至 Batch2 收口；核心 Batch1–3 P0/P1 为 25 条量级。

## 降级

无（均有 vitest 或只读 code 指针；未发明证据）。

## Batch15 tip

下批对账：Batch4–7 已 done 的 P2 — D2-06/07/08、D1-06～09、D3-03～09、D4-07～10、A-06/A-07、B-08；仍避 feat-b/c 与 poster 导出。
