# 2026-10-30t live-reverify listDenied (studio-home / forbidden wire)

## Meta

| Field | Value |
| --- | --- |
| Batch | 2026-10-30t |
| Kind | **live re-verify** (no product code tip) |
| Agent | 33 |
| Branch | `fix/live-reverify-w06-e09-e16-5b28-20261030` |
| Worktree | `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\live-reverify-5b28-20261030` |
| machineId | `583d2104-269e-477d-9cd5-7954f6caa835` |
| HEAD at verify | `1cc3e65d2eadc42a5d8baccf415fa088f5b9c574` (E19 PASS tip) |
| listDenied code tip | `f4a95cdd62e0525f39ab10fa0af391c7fb7b800e` (unchanged; ancestor of HEAD) |
| Kit SoT | `957c379df` / `.local/live-verify-20261030/results-30p.json` **unchanged** |
| W06-return-keep | keep PARTIAL `b15ca0944` — **not re-run** |
| Live | Vite :5175 + API :8790 |
| Push | NO |

## Verdict

| ID | Verdict | Evidence |
| --- | --- | --- |
| listDenied / studio-home forbidden | **PASS** | Live route fulfill 403 on `**/api/v1/projects/page**` → `#home` `section.home-primary-cta[role=alert]` kicker=当前账号没有权限查看这些项目; body distinguishes empty vs load-fail; **no** 再试一次 / 新建 in primary CTA |
| listDenied / ProjectAssetLibrary | **PASS** | `#assets/` empty-state `role=alert` h2=当前账号没有权限查看这些项目; actions=[]; no retry/create |
| unit `project-list-state` | **PASS** | vitest 11/11 (forbidden phase + 401/403→forbidden) |
| Overall 30t | **PASS** | Honest live wire confirmation; **not** a new product Fixed (wire already tipped `f4a95cdd6`) |

## Method

1. Preflight unit: `npx vitest run web/lib/orafo/project-list-state.test.ts` → 11 passed.
2. Playwright live: `.local/live-verify-20261030/live-verify-listDenied.spec.ts` + `playwright.listDenied.config.ts` against `http://127.0.0.1:5175` (msedge).
3. Intercept list API with **403** JSON (`code:forbidden`) so live account permission does not hide the wire.
4. Assert studio-home + `#assets/` library surfaces; screenshots saved.

## Artifacts

| Path | Note |
| --- | --- |
| `.local/live-verify-20261030/results-30t-listDenied.json` | SoT (= `listDenied-results.json`) at=2026-10-30T17:39:14.549Z → **2026-10-31T01:39:14 Asia/Singapore** |
| `.local/live-verify-20261030/listDenied-home-forbidden.png` | home forbidden alert |
| `.local/live-verify-20261030/listDenied-assets-library-forbidden.png` | library forbidden alert |
| `.local/live-verify-20261030/playwright-listDenied-rerun-stdout.txt` | Playwright 1 passed |

## Honesty / non-claims

- Do **not** retip product code; wire tip remains `f4a95cdd6`.
- Do **not** claim W06-return-keep Fixed (still PARTIAL; no archive row).
- Kit W06/E09/E16 PASS at `957c379df` unchanged.
- Playwright line "1 passed" is harness exit; product verdict is the JSON SoT above.

## Push

NO / do not push
