# ORAFO 假完成 / 未完成 / 质量不足 审计

- **审计日**：2026-10-29（Asia/Singapore）
- **仓库**：`C:\\Users\\qianye\\Documents\\ChatGPT\\orafo`
- **分支 / HEAD**：`master` @ `6ecbbf1afdc62cc7b3744c838ba32ec867547452`
- **范围**：frontend (`web/`) + backend (`backend/`) 只读；对照 `docs/design`、`docs/studio`、`docs/handoffs`
- **方法**：TODO/FIXME/stub/假完成类关键词；设计文档 vs 实现；gateway 工厂 / model catalog / DualTrack / Hailuo / Decisions；web 路由与 API；通道钥匙多钥刚合入后的剩余缺口
- **原则**：每条有源码或文档证据；不发明问题；**设计刻意不做**与真实债分开；不改代码

---

## 汇总计数

| kind | P0 | P1 | P2 | P3 | 合计 |
|------|----|----|----|----|------|
| 假完成 | 0 | 4 | 2 | 0 | **6** |
| 未完成 | 0 | 1 | 5 | 1 | **7** |
| 质量不足 | 0 | 2 | 2 | 1 | **5** |
| 设计刻意不做 | 0 | 0 | 0 | 5 | **5** |
| **合计** | **0** | **7** | **9** | **7** | **23** |

```json
{
  "audit_date": "2026-10-29",
  "head": "6ecbbf1afdc62cc7b3744c838ba32ec867547452",
  "counts_by_kind": {
    "假完成": 6,
    "未完成": 7,
    "质量不足": 5,
    "设计刻意不做": 5
  },
  "counts_by_severity": { "P0": 0, "P1": 7, "P2": 9, "P3": 7 },
  "counts_by_kind_severity": {
    "假完成": { "P0": 0, "P1": 4, "P2": 2, "P3": 0 },
    "未完成": { "P0": 0, "P1": 1, "P2": 5, "P3": 1 },
    "质量不足": { "P0": 0, "P1": 2, "P2": 2, "P3": 1 },
    "设计刻意不做": { "P0": 0, "P1": 0, "P2": 0, "P3": 5 }
  },
  "finding_ids": ["F-001","F-002","F-003","F-004","F-005","F-006","F-007","F-009","F-010","F-011","F-012","F-013","F-014","F-015","F-016","F-017","F-018","F-019","F-020","F-021","F-022","F-023","F-024"]
}
```

> 注：共 23 条。编号保留至 F-024；无 F-008（原提纲单价/连通刻意不做并入 F-020/F-021）。

---

## 真实债（按严重度）

### P1

#### F-001 — DualTrack 双计费库未接入生产派发
- **area**: both | **module**: `backend/internal/gateway/billing_channel.go`, `billing_production_boundary_test.go`
- **kind**: 假完成 | **severity**: P1
- **evidence**: `billing_channel.go:10-12`：「Dual-track selection/failover below is a standalone library, **not connected to production factories or dispatch**」。`TestSingleBillingProductionDoesNotCallDualTrackHelpers` 用 AST 禁止生产文件引用 `DualTrack` / `runBillingFailover` / `resolveMiniMaxTrack` 等。`resolve*` / `runBillingFailover` 仅定义于 `billing_channel.go`，无生产调用方。
- **impact**: 订阅/按量 failover 在库与测试里存在，真实生成仍走单通道；易误以为双计费已生产可用。
- **suggested next**: 明确是否要双轨派发；要则接线工厂并改边界测试，不要则去掉「双计费已就绪」暗示。

#### F-002 — 千问文字轨 endpoints=nil，目录永不可 Ready
- **area**: backend | **module**: `backend/internal/gateway/model_catalog.go:57-61`
- **kind**: 假完成 | **severity**: P1
- **evidence**: `qwen3.8-max` / `qwen3.8-flash` / `qwen3.7-max` / `qwen3.7-plus` / `qwen3.6-flash` 的 `endpoints` 均为 `nil`；同文件 MiniMax 文字为 `[]string{"text.generate"}`。Ready 仅在「启用资料 + 端点能力对上」时成立。
- **impact**: 模型台可「已记录」千问文字，但永远不会「已接入」；无 DashScope 文字生产通道可对上。
- **suggested next**: 补 `text.generate` + DashScope 文字适配，或从 official 菜单标为「仅资料」。

#### F-004 — Decisions / Jev SystemOne：SDK 有、Runtime 不可用
- **area**: both | **module**: `backend/internal/gateway/decision.go`, `model_catalog.go:95-96`
- **kind**: 假完成 | **severity**: P1
- **evidence**: `decision.go:212`：「SystemOne … **not a Runtime entry point**」。`decisionCapability` 硬编码 `Available: false`，`Verification: "sdk_only_runtime_unavailable"`。`DecisionEnabled()` 默认 false。目录 `wait: "运行待接入"`。前端文案：「决策 SDK 已在库里；生产调用尚未开放」。
- **impact**: 能力目录出现决策模型，启用资料≠可跑。
- **suggested next**: 接 Runtime/报价/Meter/unknown，或 UI 明确「协议预览不可派发」。

#### F-005 — 通道钥匙多钥已合入，Reload 只灌主钥；双轨副钥仅 env
- **area**: backend | **module**: `backend/internal/gateway/channel_keys.go:336-356`
- **kind**: 质量不足 | **severity**: P1
- **evidence**: `ReloadChannelKeysFromEnv` 注释：「**Dual-track second keys stay in env only; production dispatch remains single-channel**」。函数体只把 primary `ORAFO_*_API_KEY` 写入 Gateway；订阅/令牌槽可 PUT 进 `.env.local`，不进生产 Channel。
- **impact**: 模型台可保存副钥掩码，热更后生产仍只用主钥；多钥 UX 半接通。
- **suggested next**: UI 标明「副钥仅登记、不派发」，或真正接线 DualTrack（与 F-001）。

#### F-006 — 模型台展示双计费 / billingModes，生产仍单通道
- **area**: both | **module**: `model_catalog.go` billingForLegacyChannel；`model-management.tsx` 双计费筛选
- **kind**: 质量不足 | **severity**: P1
- **evidence**: Desk 暴露 `billingModes`/`activeBilling`（密钥前缀分类）；UI 有「双计费」筛选。生产边界与 Reload 仍强调 single-channel。
- **impact**: 「双计费」计数易被当成生产 failover 已通。
- **suggested next**: 改为「已识别计费前缀（未启用双轨派发）」或完成 F-001。

#### F-010 — 支付 checkout 仅环境 URL，未配置时无付款链
- **area**: both | **module**: `backend/internal/httpapi/billing.go`, `web/lib/orafo/billing.ts`, 控件清单
- **kind**: 未完成 | **severity**: P1
- **evidence**: `billingCheckout()` 读 `ORAFO_BILLING_CHECKOUT_URL`；空则 `paymentReady=false`、`checkoutUrl=""`。控件清单：「支付 checkout 仍未接」。
- **impact**: 可下单/预约，无配置时无法完成真实付款。
- **suggested next**: 接支付核销，或 `paymentReady=false` 时禁用购买并说明。

#### F-019 — 千问文字在目录，通道钥匙仅 MiniMax 文字槽
- **area**: both | **module**: `channel_keys.go` slots vs `model_catalog.go` qwen text
- **kind**: 假完成 | **severity**: P1
- **evidence**: `text-primary`/`text-subscription` Vendor=`minimax`；无 aliyun/dashscope 文字槽；千问文字五行无 endpoints（F-002）。
- **impact**: 菜单有阿里云文字，钥匙与派发只有 MiniMax 文字轨。
- **suggested next**: 与 F-002 同批补轨或标注不可派发。

### P2

#### F-003 — Hailuo 仅图标，无视频 Provider
- **area**: frontend（backend 缺失）| **module**: `web/lib/orafo/model-icon.ts:26`, `web/public/model-icons/hailuo.svg`
- **kind**: 假完成 | **severity**: P2
- **evidence**: 命中主要为 icon 映射与 SVG；`video_providers` / officialModels / channel-keys 无 Hailuo。
- **impact**: UI 能显示海螺图标，能力/派发不存在。
- **suggested next**: 接 API 并入 catalog，或删除未接线图标规则。

#### F-007 — 「连通性测试在通道/设置」有文案，未见独立探测 API
- **area**: both | **module**: `model-management.tsx:286`, `model-management.ts:90`, 模型管理设计 §通道钥匙
- **kind**: 未完成 | **severity**: P2
- **evidence**: 模型台明示测试不在本页、在通道/设置。对 httpapi/gateway 与 channel/settings 相关文件检索 Probe/连通/channel test，**未发现**独立通道连通探测处理器。
- **impact**: 用户被引导去测连通，可能找不到等价能力。
- **suggested next**: 通道页做只读探测，或改正文案为「以实际执行为准」。

#### F-009 — Wan / Seedance / Vidu：适配器+夹具有，真实出片证据不足
- **area**: backend | **module**: `docs/studio/provider-integrations.md`
- **kind**: 质量不足 | **severity**: P2
- **evidence**: 「用本地夹具验过请求和只读查询，**还没有真实出片记录**」。Vidu 价目留空不发；Wan Prime 未入价目不发。
- **impact**: 换 provider 后目录可变「已接入」，商业可用性未真实验收。
- **suggested next**: 受控真实出片+价目，或 Ready 旁标「仅协议/夹具」。

#### F-011 — 全局连续自动生成仍未开放（仅自动准备偏好）
- **area**: frontend | **module**: `director-settings.tsx`, `composer-picks.ts`, 控件清单
- **kind**: 未完成 | **severity**: P2
- **evidence**: 「只保存准备偏好，不会自动派发…没有连续运行」。连续自动生成仍未开放。
- **impact**: 「自动」需读说明才知不会连派。
- **suggested next**: 连跑单独立项；否则保持「自动准备偏好」文案。

#### F-012 — Lib/General 图片 endpoints=nil，永久已记录
- **area**: backend | **module**: `model_catalog.go:72-77`
- **kind**: 假完成 | **severity**: P2
- **evidence**: `lib-image-*` / `general-image-*` 的 `endpoints: nil`。
- **impact**: 菜单占位像待接供应商。
- **suggested next**: 标「资料占位」或移出默认 official 列表。

#### F-013 — 模型状态页音视频用量暂未采集
- **area**: both | **module**: `model-status.tsx`；`module-progress` 报价行
- **kind**: 未完成 | **severity**: P2
- **evidence**: 控件清单 `not_collected`；进度：「音视频用量还没按秒、按句采集进项目用量」。
- **impact**: 用量展示与积分结算脱节。
- **suggested next**: 按回执写入秒/句，或说明「仅积分账本为准」。

#### F-014 — 部分已接模型缺价目（如 asr-1.0）
- **area**: backend | **module**: `module-progress` 听写行
- **kind**: 质量不足 | **severity**: P2
- **evidence**: 「`asr-1.0` 没有单价，不发给供应商」。
- **impact**: 通道可配置、报价永拒——半接通。
- **suggested next**: 补价目或目录不标可发送。

#### F-015 — 创作团队目录已接，完整专业线仍有边界
- **area**: both | **module**: R-1023-07 交接、`2026-10-24-unfinished-tasks.md` §7
- **kind**: 未完成 | **severity**: P2
- **evidence**: 制作记忆/导演采用新链、完整跨岗专业线仍待；「不以角色目录齐全代替生产验收」。
- **impact**: 36 岗看起来齐全，部分岗位不可派发或仅隔离验收。
- **suggested next**: 按岗「可派发/仅目录」矩阵 + 主台验收。

#### F-018 — 分层动画未接；UGC 口型偏技术样例
- **area**: both | **module**: `module-progress`；未完成任务 §4
- **kind**: 未完成 | **severity**: P2
- **evidence**: 「分层动画未接」；口型技术小样不能代替商业质量。
- **impact**: 工具入口与交付质量不对齐。
- **suggested next**: ready 对齐真实引擎；商业质量单列。

### P3

#### F-016 — `getServerComposerModels()` 恒返回空
- **area**: frontend | **module**: `web/lib/orafo/composer-picks.ts:60-62`
- **kind**: 质量不足 | **severity**: P3
- **evidence**: `return EMPTY`；偏好仅 localStorage。
- **impact**: 跨设备不同步；函数名暗示服务端源。
- **suggested next**: 接偏好 API，或改名/删除。

#### F-017 — R-1020-34 四套图标已下载未接入界面
- **area**: frontend | **module**: `module-progress` 图标行
- **kind**: 未完成 | **severity**: P3
- **evidence**: 「四套已整套下载，未接入界面」。
- **impact**: 资源闲置。
- **suggested next**: 换皮或归档说明。

---

## 设计刻意不做（非技术债）

#### F-020 — 模型台不展示/编辑单价
- **kind**: 设计刻意不做 | **severity**: P3（记档）
- **evidence**: 模型管理设计「不做：单价」；UI「这页不写单价金额」；无单价则报价拒绝。
- **suggested next**: 保持；价目另页。

#### F-021 — 连通性测试不放在模型台
- **kind**: 设计刻意不做 | **severity**: P3
- **evidence**: 设计与 UI 明示不在模型台。与 F-007 区分：不在模型台是刻意；通道页是否真有探测是另一债。
- **suggested next**: 保持边界；补 F-007。

#### F-022 — 会员有效期内不可立刻换档
- **kind**: 设计刻意不做 | **severity**: P3
- **evidence**: 账单中心/控件清单：有效期内暂不支持换档；可预约到期后档位。
- **suggested next**: 保持；支付链见 F-010。

#### F-023 — 暂不支持安装第三方插件
- **kind**: 设计刻意不做 | **severity**: P3
- **evidence**: 创作工具目录明确不支持第三方安装。
- **suggested next**: 保持。

#### F-024 — 「暂未确认 / 暂未找到回执」多为 unknown/CAS 闸门
- **kind**: 设计刻意不做 | **severity**: P3
- **evidence**: `2026-10-28-未完成控件清单.md` 第三节：丢 POST 后只 GET 原 ID，禁止自动重派。
- **suggested next**: 排期勿把此类当功能债。

---

## 已核查、本轮不记为债

| 主题 | 结论 |
|------|------|
| Temporal | 真实 client/workflow/activity 广泛使用；`production_cancel_placeholder` 是取消结算修复，非空 stub |
| migrate CLI | `backend/cmd/migrate` + migrations + ledger 存在 |
| 登录/联系人限流 | `claimLoginAttempt`、`contactClaimLimits` 已实现 |
| DualTrack 前缀分类 | 供目录展示有意；缺的是派发（F-001/F-005） |
| MiniMax 文字/图/H3、DashScope TTS 等 | 有真实证据链，非假完成 |

---

## 建议排期

1. **P1-A 诚实性**：F-002 + F-019 + F-004 + F-006 文案
2. **P1-B 钥匙与支付**：F-005 + F-001 产品二选一；F-010
3. **P2**：F-007、F-009/F-014、F-003、F-015
4. **P3 / 设计**：保持 F-020–F-024；F-016/F-017 低优先

---

## 证据索引

- `backend/internal/gateway/billing_channel.go`
- `backend/internal/gateway/billing_production_boundary_test.go`
- `backend/internal/gateway/channel_keys.go`
- `backend/internal/gateway/decision.go`
- `backend/internal/gateway/model_catalog.go`
- `backend/internal/httpapi/billing.go`
- `web/components/model-management.tsx` / `web/lib/orafo/model-management.ts`
- `web/lib/orafo/model-icon.ts` / `web/public/model-icons/hailuo.svg`
- `web/lib/orafo/composer-picks.ts`
- `web/components/canvas/director-settings.tsx`
- `docs/studio/provider-integrations.md`
- `docs/design/2026-10-20-model-management.md`
- `docs/design/2026-10-28-未完成控件清单.md`
- `docs/design/2026-10-20-module-progress.md`
- `docs/handoffs/2026-10-24-unfinished-tasks.md`
