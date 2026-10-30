# Canvas acceptance ledger — Batch17 (o6)

AS_OF: 2026-10-30 Asia/Singapore · reconcile feat-c D6-01～05 against tip `fe0769970` (+ residual `8fa506548`). Local only — do not push.

Scope: D6-01～05 (分层动画 limits / abandon / prefs / honest adopt / designs empty↔error). Read-only evidence; no production edits to layer-animation*.

Hard avoid: poster/workbench export; feat-b (D5-05..09 / 制作卡·端口·五批); never rewrite feat-c owned files; never push. Do not swallow parallel feat-a dirty/unrelated files into this commit.

## Tips

| SHA | Role |
| --- | --- |
| `3aa5e569e` | feat-c first wire: limits / abandon / prefs / honest adopt / designs retry |
| `fe0769970` | feat-c follow-up: projects/capability gates + prepareBlockedReason + 大渲染/成片/GPU note |
| `8fa506548` | feat-c residual: dead unreachable blocked shell removed; handoff `R-1030-feat-c-d6-01-05-handoff.md` |
| `cdedd66fb` | Batch16 tip (Batches 8–13) |
| `610a1c900` | feat-a W06 on tip (not Batch17 scope — do not restage) |

ID note: feat-c handoff remaps D6-02/03/05 differently from this Page’s canvas titles. **This ledger follows canvas titles**; evidence symbols still cover every row.

## Vitest (cohort)

```
cd web
npx vitest run --passWithNoTests \
  lib/orafo/layer-animation-ui.test.ts \
  lib/orafo/canvas-batch17-evidence.test.ts
# -> expect: layer-animation-ui 8 PASS + batch17 evidence 6 PASS
```

Thin source-scan: `web/lib/orafo/canvas-batch17-evidence.test.ts` (scans existing symbols only; does not modify feat-c production).

## Matrix (canvas titles)

| ID | title | status | evidence |
|----|-------|--------|----------|
| D6-01 | 分层动画丢弃服务器 limits | **done GREEN** | `animationLimitsForUi` + workbench «以服务端 limits 为准» + vitest limits case @ `3aa5e569e`+tip |
| D6-02 | 分层动画旧请求锁死无放弃 | **done GREEN** | `animationIntentNeedsAbandon` + «放弃当前请求，回到编辑» + vitest abandon case |
| D6-03 | 分层动画偏好写进无人读的 localStorage | **done GREEN** | `read/writeAnimationAuthoringPrefs` + `shouldArchiveUnreadDraftHistory()===false` + vitest prefs/archive |
| D6-04 | 分层动画视频候选无采用入口 | **done GREEN** (honest block) | `animationAdoptBlockedReason` + disabled «采用到画板节点» + `aria-describedby`; **product adopt-to-canvas path not implemented** (copy Take id) — do not fake Fixed adopt |
| D6-05 | 分层设计读失败与空态并存 | **done GREEN** | `designsListEmptyNotice` + error≠empty + «重新读取设计列表» + vitest |

Bonus honesty (not separate canvas IDs): `projectsListEmptyNotice` / `capabilityAuthoringGate` / `animationPrepareBlockedReason` @ `fe0769970`; dead-shell fix @ `8fa506548`.

## Blockers (explicit; do not fake)

1. **大渲染 / 成片 / GPU** — capability-blocked shell notes them; engines out of scope (DD-成片 / large render remain open).
2. **adopt-to-canvas product path** — honest disabled control only; node adopt not landed.
3. Out of Batch17: feat-b D5-05..09 / 制作卡·端口·五批; mod-5 poster export; feat-a files.

## Notes

- 0 downgrades of prior done items; D6-01～05 open → done on Page.
- Partials elsewhere (M-时间线 / DD-宫格 / DD-拉片) untouched.
- Did not stage dirty shared-tree / feat-a scratch files.
- Page `c57ce0ae` order **5h** + AS_OF after commit.

## Commit tip

(filled after commit) — docs(canvas): Batch17 acceptance reconcile ledger (feat-c D6-01～05)

Base before this commit: current HEAD (includes `8fa506548`). Local only — do not push.
