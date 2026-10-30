# gptsovits-v2 价目方案（2026-10-30 已按原门批准并实施）

2026-10-30，R-1029-04 进度前进配套。适配器已入库（audio.sovits / gptsovits-v2，恢复提交 2cb02e00）。2026-10-30 用户明确批准本方案，价目已实施：未批准前 QuoteCall 返回 price_unavailable 不发引擎的安全兜底仍保留（空文本、未配置引擎时不派发）。

## 1 现状依据（2026-10-30 源码事实）

- 价目权威在 `backend/internal/pricelist/pricelist.go`（版本 api-cost-2026-10-19）。配音分支 `case "speech"` 目前只认 `qwen3-tts-flash` 前缀：`rounded(Characters, 800, 10_000)`，即 800 里/万字符。
- **本地引擎先例**：qwen-image-2.1（本机图像）在 `qwenImageQuote` 里按 1 里/张计价，源码注释写明「The local model has no supplier invoice; one li keeps an unpriced model from being sent for free.」——自托管引擎无供应商发票、收最低额防免费发送，是本工程已有的定价惯例。
- gptsovits-v2 是自托管引擎：无供应商账单，只有本机 GPU 电费/折旧/运维成本。因此沿用本地先例，不套用商业 TTS 单价。

## 2 方案

| 项 | 值 |
| --- | --- |
| 计费单位 | 字符（与现有 speech 计价同维度，UsageCertainty 已是 characters_known_price_unknown） |
| 单价 | 1 里/千字符（沿用 rounded 四舍五入到千；不足 1 里按 1 里，单次最低 1 里） |
| 单次上限 | ≤2000 字符（适配器 validateCatalogAudio 现有上限，不新增上限维度） |
| SKU | `speech.sovits.local` |
| 价目版本 | 已起用 sovits-local-2026-10-30，不改 api-cost-2026-10-19 旧版本 |
| 双轨计费 | 不挂订阅/按量双轨；billingForLegacyChannel 对 audio.sovits 保持 BillingUnknown（本地引擎没有供应商侧账单） |

## 3 实施回执（已批准）

- `pricelist.go` 的 `case "speech"` 已增加 gptsovits-v2 前缀分支：`item("speech.sovits.local", c.Model, rounded(int64(c.Characters), 1, 1_000), true)`，版本 sovits-local-2026-10-30，Characters<1 仍 price_unavailable。
- 配套测试 TestSovitsLocalSpeechQuote 先红后绿：红例为「这个模型还没有公开单价」（price_unavailable），实施后 40 字报 1 里、1500 字报 2 里、空文本拒绝；pricelist 整包 exit0。
- 注：整包验证期间并行会话遗留的未完成 probe.go（11:12，引用了不存在的 unavailable）阻断包编译，本轮临时移至 .local 取红绿证据后原样放回，该缺陷非本轮引入。
- 主站确认框沿原「写出本次积分和价目版本」链路（R-1015-03/R-1019-04），不另开 UI。

## 4 授权链与验收（原门）

- **批准**：价目新增/改价须用户明确批准后才实施；实施后仍只改 pricelist 与测试两处，发布走唯一 CLI 共享部署窗口。
- **验收**：pricelist 单测红绿；主站一次真实报价显示本次积分与价目版本；真实引擎单次合成后账表只记本地用量、0 供应商账单；费用/采用/unknown 原门不变。
- 之后若 GPU 成本摊薄需要调价，同样按本门重新批准并新起价目版本，不静默改价。

## 5 边界

本方案不改变：引擎未配置时 available=false；输出仍进未采用候选、人工采用；unknown 只查原 ID。未经批准不实施、不把「库里有」写成「能走」。
