# Track5 A23-N04 截取正文不称全文 (thin honesty)

- **日期**: 2026-10-31 Asia/Singapore (UTC+8)
- **分支**: `mod5/a23-n04-excerpt-not-full-text`
- **WT**: `C:\Users\qianye\.codex\worktrees\mod5-a23-n04-20261031\orafo`
- **base**: A24-N05 HEAD `9676430ceb0e649b35b6afec07ab096120010462` (code tip `f36a0ac8d`)
- **勿 push**; 勿 ping Kane; 勿 CloudAgent; 勿 PR
- **Outcome**: **FIX tip** (本地)
- **STOP**: 本 run 不启动 A23-N06

## 规则（截取正文 ≠ 全文）

| 轴 | 字段 / attr | 规则 |
|---|---|---|
| metadata | `truncated: true` ONLY | 绝不凭短文本推断截取 |
| assess | `excerpt_honest` / `full_text_claim_on_excerpt` / `full_body_ok` | 截取 + 全文声称 → block |
| gate | `gateFullTextClaim` | truncated 时 allowFullTextClaim=false |
| label | `excerptBodyPreviewNote()` | 含「截取正文／预览」；**不含「全文」** |
| DOM | `data-excerpt-body="excerpt"` | 截取预览明示节选 |

## 范围

| 项 | 路径 | Verdict |
|---|---|---|
| 纯 lib + gate | `excerpt-full-text-claim-honesty.ts` | **FIX** |
| asset-library 截取注记 | 去掉「下载原件可查看全文」→ `excerptBodyPreviewNote()` | **FIX** |
| workspace-assets 预览注记 | 统一 `excerptBodyPreviewNote("compact")` + data-attr | **FIX** |
| tests | honesty vitest | **FIX** |
| stub chat / mock botbot | — | **PARK KEEP** |

## 改动

1. `web/lib/orafo/excerpt-full-text-claim-honesty.ts` + `.test.ts`（纯 lib）
2. `web/components/asset-library.tsx`: 截取 chrome 改用 honesty note（不再写「全文」）
3. `web/components/canvas/workspace-assets.tsx`: rail + detail 预览注记共用 helper
4. 本 handoff + AUDIT + TIP + R

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run \
  lib/orafo/excerpt-full-text-claim-honesty.test.ts
```

**12 passed** (1 file)

## 保留方式 / PARK

- `isExcerpt(truncated)` 只认显式 `truncated === true`
- `gateFullTextClaim` 拦截截取正文上的「全文／完整内容／full text」声称
- UI: `excerptBodyPreviewNote` + `data-excerpt-body="excerpt"`
- 保留既有完整阅读路径（下载／打开原件）；**不新增**全文接口或展开加载
- 无 payment / G-04 / Decision / GPU；无 xiaopai deep
- stub chat / botbot **PARK KEEP**
- 独立 WT 自 A24-N05 HEAD `9676430ce`
- **A23-N06 NOT started**
- **勿 push**

## Tip SHA

- **code tip**: `a5ab514455bf30c353cdd525e0a4857afd4ee433`
- **base**: `9676430ceb0e649b35b6afec07ab096120010462` (A24-N05 HEAD; code `f36a0ac8d`)
- **docs tip / HEAD**: `9a0f5eeb729085d0e2a59c0c7307217df0e5ec62`
