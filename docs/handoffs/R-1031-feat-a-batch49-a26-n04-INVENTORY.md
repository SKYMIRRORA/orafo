# R-1031 feat-a batch-49 — A26-N04 联网信号不冒充 API 健康 INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A26-N04** only — 浏览器联网信号 ≠ API / backend 健康
**Start tip:** `a38dea9fdd0aa8cfa2003f307efd0969a3a4b3be` (`a38dea9fd`) — batch-48 A26-N02 CLEAR tip
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:45+08
**No push. No PR.**

## Goal
明确声称「指定 API 已连接／服务正常」的提示，若唯一依据为 `navigator.onLine`，须收窄到该浏览器信号能够证明的范围。Honest: **online ≠ API healthy**.

## Contract (A26 TOP6)
- **Deps:** 必须同时存在具体服务健康宣称 **及** 仅来自 `onLine` 的证据；孤立「在线」字样不足以判错。
- **Bans:** 不新增健康探测、请求、重试或恢复；不处理刷新成败；不抹去其他既有独立健康证据。
- ≠ A25 刷新回执；≠ A22 参数证据类别。

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| `navigator.onLine` live consumers | `web/**/*.ts(x)`, `backend/**` | **无** — `rg navigator.onLine` 在 tip 上零命中。唯一历史摘录在 `docs/design/.../source-evidence-v1.json`（制作输入离线拒交），**已不在 live 源码**。 |
| Auth gate failure phase | `auth-gate.tsx` `kind: "offline"` | **GAP（相邻诚实）** — catch 一律用「无法连接本机服务，请确认 API 已启动」；当 `navigator.onLine === false` 时，把浏览器离线信号升级成「API 未启动」服务结论。反向亦相关：不得把 `onLine===true` 说成 API 健康（本页本就不这么说）。 |
| Platform console admission | `platform-console.ts` `admissionCopy` | **KEEP** — `healthReady` / `apiReached`（能力请求）分立；`apiReached` 且 health unread →「登录会话可用…不能据此判断对象存储」，**不**用浏览器联网冒充探活。 |
| Health probe paths | `health-probes.ts` | **KEEP** — 正式探活 `/health/live|ready|version`；拒绝 legacy `/api/v1/health`。独立证据面，非 `onLine`。 |
| Tool directory connection | `tool-directory.ts` `connectionState` | **KEEP** — 依据引擎 receipt / 读取错误，非 `onLine`。 |
| Platform messages badge | `platform-messages.tsx` `is-online` / 「已连接」 | **KEEP** — 文案跟消息列表 fetch `ready`，属独立请求证据；孤立「在线」类 CSS 名 soft **PARK**（非本刀必改）。 |
| Local tools / capabilities | `local-tool-catalog.ts` `connectionReceipts` | **KEEP** — 配置 receipt，声明「供应商连通性以执行结果为准」。 |
| Download expansion | prior | **PARK KEEP** |
| listProjectRows / prior soft | A23+ | **PARK** stay |

## Gap (actionable honesty thin slice)
无「online → 宣称 API 已连接／服务正常」的 live 正例。最接近的可修面：auth-gate 在 **浏览器离线** 时仍给出 **API 未启动** 服务结论 — 须收窄到联网信号能证明的范围；并固化 helper：**仅 `onLine` 永远不得产出 API 健康宣称**。

## Slice
1. Pure helper `web/lib/orafo/online-not-api-health.ts` — 读浏览器联网信号；`mayClaimApiHealthy` 仅在独立 API 证据为真时允许；离线失败文案不冒充 API 结论。
2. Wire `auth-gate.tsx` 失败默认文案 / 标题经 helper（注入 `navigator` 可读信号；不新增探活请求）。
3. Vitest for helper.

## Out of scope / parked
- Download poster / conversation / workbench expansion — **PARK KEEP**
- platform-messages CSS `is-online` rename — soft PARK
- auth-gate phase 枚举名 `"offline"` 重命名 — soft PARK（用户可见文案本刀已收窄）
- 不新增 `/health/*` 探测、重试、恢复；不改 A25 刷新成败
- listProjectRows / script-assistant cancel-on-abort — prior soft PARK stay
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Do **not** start A27, A28, or A29
