# 2026-10-30v live-reverify W06-return-keep archive->open->return/keep

## Meta

| Field | Value |
| --- | --- |
| Batch | 2026-10-30v |
| Kind | **live fixture + live re-verify** (no product code tip) |
| Agent | 33 |
| Branch | `fix/live-reverify-w06-e09-e16-5b28-20261030` |
| Worktree | `C:\Users\qianye\Documents\ChatGPT\orafo\.local\live-reverify-5b28-20261030` |
| machineId | `583d2104-269e-477d-9cd5-7954f6caa835` |
| Start HEAD | `d1e2df12ecb39e4462438830e939b1640b806378` |
| Prior residual | PARTIAL `b15ca0944` (30r; no archive row) |
| Kit SoT | `957c379df` / `.local/live-verify-20261030/results-30p.json` **unchanged** |
| listDenied | PASS `f4a95cdd6` / 30t -- **unchanged** |
| E19 | PASS `1cc3e65d2` -- untouched |
| W05 | PASS 30u -- untouched |
| Live | Vite :5175 + API :8790; postgres `orafo-v1-postgres-1` :55432 |
| Push | NO |

## Verdict

| ID | Verdict | Evidence |
| --- | --- | --- |
| W06-return-keep | **PASS** | Live `#storage` archive tab row=1 open-project=1; open -> `#editor/ecc7b70b-...`; return `#storage` keeps search=`w06keep-probe` media=`image` order=`newest` |
| Overall 30v | **PASS** | Honest live round-trip with minimal archive-row fixture; **not** a new product Fixed tip (keep helper already shipped) |

## Fixture (minimal archive-row)

| Field | Value |
| --- | --- |
| Tables | `projects` + `assets` on `orafo-v1-postgres-1` (`127.0.0.1:55432/orafo`) |
| Account | user `860522b8-ad09-45c1-8de5-97ecd082832f` / workspace `3d05db81-1859-4eaa-ba35-5c5788c8da65` |
| projectId | `ecc7b70b-9ca4-55e7-b9a6-0b3029bdf497` |
| project name | `W06-fixture-archive-row` |
| project status | `archived` |
| assetId | `a06f1570-0000-4000-8000-202610310006` |
| asset | `W06-fixture-archive.png` image/png size=2048 |
| Meta / SQL | `.local/live-verify-20261030/w06-archive-row-fixture.json` + `.sql` |
| API preflight | `GET /storage/files` -> archived items=1 (`projectStatus=archived`, openable `projectId`) |

Not a real uploaded blob (`storage_key=w06-fixture-archive-row`). Seeded for live UI only. Pattern mirrors httpapi storage_space_test (insert asset + `UPDATE projects SET status=archived`).

## Method

1. Create/reuse blank project `W06-fixture-archive-row` for live owner account.
2. Insert minimal image asset; set project `status=archived`.
3. Confirm via API login + `GET /storage/files` archived item.
4. Playwright live: `.local/live-verify-20261030/live-verify-w06-return-keep.spec.ts` + `playwright.w06rk.config.ts` against `http://127.0.0.1:5175` (msedge).
5. Assert archive row -> leave `#storage` via open-project -> return -> filter/search draft kept; JSON SoT carries product verdict.

## Live evidence (SoT)

- JSON: `.local/live-verify-20261030/w06-return-keep-results.json` (= `results-30v-w06-return-keep.json`)
- at=`2026-10-30T18:04:08.187Z` (UTC) -> **2026-10-31 02:04:08 Asia/Singapore**
- Playwright line: `1 passed` (14.4s) -- harness exit is not sole SoT; JSON carries **PASS**

### W06-return-keep -- **PASS**

| Step | Result |
| --- | --- |
| Sign-in | CLEAR (local test account) |
| `#storage` host | visible=true |
| Archive tab @default | rows=1 open-project=1 emptyVisible=false |
| Filter set | search draft=`w06keep-probe`, media=`image`, order=`newest` (query empty commit so archive row retained) |
| sessionStorage keep | present before leave + after return |
| Archive -> open project | before=`#storage` after=`#editor/ecc7b70b-9ca4-55e7-b9a6-0b3029bdf497` |
| Return `#storage` | search=`w06keep-probe` media=`image` order=`newest` |

Artifacts:

- `w06rk-storage-entry.png`
- `w06rk-archive-default.png`
- `w06rk-filter-set.png`
- `w06rk-archive-tab.png`
- `w06rk-after-project-nav.png`
- `w06rk-return-storage.png`
- `w06rk-return-files-tab.png`
- `playwright-w06rk-30v-stdout.txt`

## Product code

**None.** Filter keep helper (`web/lib/orafo/storage-space-filters.ts`) already writes session keep; this batch only supplied live archive-row data and re-verified the round-trip.

Do **not** tip new product Fixed. Prior PARTIAL `b15ca0944` is superseded by this live PASS residual close.

## Classification vs 30p kit

| ID | 30p kit | 30v (this tip) | Note |
| --- | --- | --- | --- |
| W06 `#storage` (capacity/tabs/archive click) | **PASS** | unchanged | `results-30p.json` still SoT for kit surface |
| **W06-return-keep** | OPEN residual -> 30r PARTIAL | **PASS** | Live archive->project leave + filter/search keep proven |
| E09 / E16 | PASS | untouched | - |
| Overall vs 30p kit | PASS | **kit PASS remains; residual PASS** | Playwright soft pass != product code tip |

## Forbidden zones

Untouched: payment, G-04 Decision enable, MuseTalk GPU, MiniMax paid, shared deploy, Drama Available fake-complete, canvas big redesign, DeepSeek, channel-keys/o3, fake green, ResilientImage/`--ds-*`, E13+.

## Push

NO / do not push