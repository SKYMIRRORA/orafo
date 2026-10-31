# Track5 A24-N05 静态样稿保留示例属性 (thin honesty)

- **日期**: 2026-10-31 Asia/Singapore (UTC+8)
- **分支**: `mod5/a24-n05-static-sample-example-attrs`
- **WT**: `C:\Users\qianye\.codex\worktrees\mod5-a24-n05-20261031\orafo`
- **base**: A22-N05 HEAD `b7f32854aba95dc638d15a2c12744187697cddda` (code tip `5b8451555`)
- **勿 push**; 勿 ping Kane; 勿 CloudAgent; 勿 PR
- **Outcome**: **FIX tip** (本地)
- **STOP**: 本 run 不启动 A23

## 规则（静态样稿 ≠ 用户/生产稿）

| 轴 | 字段 / attr | 规则 |
|---|---|---|
| object flags | `isExample: true` · `sample: true` | 静态样稿出口必须 stamp；clone/render 必须 retain |
| DOM | `data-example="true"` · `data-sample-kind="static"` | UI 永不把样稿当 live user content |
| assess | `attrs_retained` / `attrs_stripped` / `not_a_static_sample` | strip 后不得 present-as-live |
| gate | `gatePresentAsLiveUserContent` | sample + presentAsLive → block |
| label | `staticSampleExampleLabel()` → `文字示意 · 示例样稿` | 展示层明示示例 |

## 范围

| 项 | 路径 | Verdict |
|---|---|---|
| 纯 lib + gate | `static-sample-example-attrs-honesty.ts` | **FIX** |
| skill guide 出口 stamp | `skill-content.ts` `getSkillGuide` → `markStaticSampleDraft` | **FIX** |
| showcase / SkillSample wire | `skill-detail.tsx` retain + dataProps + label | **FIX** |
| tests | honesty + skill-content + markdown-integration | **FIX** |
| stub chat / mock botbot | — | **PARK KEEP** |

## 改动

1. `web/lib/orafo/static-sample-example-attrs-honesty.ts` + `.test.ts`（纯 lib）
2. `web/lib/orafo/skill-content.ts`: example 类型加 `isExample`/`sample`; `getSkillGuide` stamp
3. `web/components/skill-detail.tsx`: `retainExampleAttributes` + `{...staticSampleExampleDataProps()}` + label
4. `skill-content.test.ts` / `markdown-integration.test.ts`: 断言 attrs 保留
5. 本 handoff + AUDIT + TIP + R

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run \
  lib/orafo/static-sample-example-attrs-honesty.test.ts \
  lib/orafo/skill-content.test.ts \
  lib/orafo/markdown-integration.test.ts
```

**30 passed** (3 files; honesty 15 + skill-content 7 + markdown-integration 8)

## 保留方式 / PARK

- `markStaticSampleDraft` 在 `getSkillGuide` 出口写入 `isExample`/`sample`
- `retainExampleAttributes` 在 SkillSample clone 时重贴 attrs（防 render/copy 丢失）
- DOM: `data-example="true"` + `data-sample-kind="static"` on showcase section + sample articles
- `gatePresentAsLiveUserContent` 拦截「样稿当 live」
- 无 payment / G-04 / Decision / GPU；无 xiaopai deep
- stub chat / botbot **PARK KEEP**
- 独立 WT 自 A22-N05 HEAD `b7f32854a`
- **A23 NOT started**
- **勿 push**

## Tip SHA

- **code tip**: `f36a0ac8d74e1d7f6de6e3d93849ec0fd73edc02`
- **base**: `b7f32854aba95dc638d15a2c12744187697cddda` (A22-N05 HEAD; code `5b8451555`)
- **docs tip / HEAD**: `c6baf8dfd041c870b56a673a708ce62295ffefd1` (short `c6baf8dfd`)
