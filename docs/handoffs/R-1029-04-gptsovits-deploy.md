# GPT-SoVITS 预设桥接与部署说明（R-1029-04 P1）

2026-10-30 更新。当前为有边界的适配器源码及本机模拟验证，真实 GPU 合成、声音质量、共享部署和用户验收仍未完成。本轮 0 真实引擎/供应商调用、0 共享服务部署或重启；默认不配置即 `audio.sovits available=false`。

## 2026-10-30 后到整合的当前恢复边界

本轮新请求在唯一POST之前保存原operation、配置指纹与请求摘要；下游响应丢失可以沿原GET恢复，必须核桥journal回显同摘要。旧无ProviderJob或旧无摘要票据仍保原ID人工核对，不从新请求补造绑定；新恢复不第二POST、不借billing通道、不称预派marker已被供应商受理。保22b5已有白名单、inline共用与spool丢失兼容测试。真实GPU、共享服务、费用与品质原边界不变。当前逐项合包证据见[R03本轮交接](R-1024-03-unfinished-completion.md#2026-10-30-自主接续开发)。

## 本轮纠正的协议缺陷

原说明曾把 `{text,text_lang,voice,media_type:"base64"}` 与 JSON 音频响应称为 stock `api_v2` 协议，并把 Go 直接指向 9880。这不成立：[官方 api_v2.py](https://github.com/RVC-Boss/GPT-SoVITS/blob/main/api_v2.py) 要求 `ref_audio_path`、`prompt_lang`，成功返回二进制 WAV。因此原部署步骤不能作为可运行依据。

现行链路是：ORAFO Go → 本仓库 `deploy/gptsovits-bridge/bridge.py` → 同主机官方 `/tts`。Go 只发送既有预设 voice ID、正文、语言、格式和采样率；受限桥接把服务端固定 preset 映射为官方参考字段，核 MIME/PCM WAV 后返回私有 JSON/base64。调用者不能传宿主路径、URL、权重或引擎参数。现行完整步骤、私有 preset 格式、启动命令和恢复边界见 [桥接 README](../../deploy/gptsovits-bridge/README.md)。

本轮同时修正两处真实缺陷：通用 2 MiB JSON reader 原本容不下承诺的 8 MiB WAV/base64，现仅为 SoVITS 设置相符的有限 envelope 上限；空音频/坏 WAV 等不明确结果原会写成 `confirmed_failed`，现保 `unknown_outcome` 与原 operation，不自动重派。

## 部署责任与配置

部署仍由唯一 CLI/运维在既有明确部署授权范围内执行，本文件不代表已部署。先固定官方代码、权重、推理配置与授权参考素材，记录摘要；引擎仅绑定 `127.0.0.1:9880`，桥接仅绑定回环 9881。官方控制/切权重接口不得向产品调用者暴露；桥接不能检测其他运维私自热换权重，变更必须停新请求并更换 `--engine-version` 后重新准备报价。

桥接必须有私有的 preset JSON、reference root、固定 FFmpeg、至少 32 字符随机 base64url token 和持久 state 目录。无配置即退出，不启动服务。preset 的音频路径只在该服务端私有目录，不能入 Git；只接受目录内现有普通文件，参考内容变动会阻派。不要把 token、参考音频、SQLite 回执或测试音频提交入库。

启动桥接后取其输出的 `basePath`（`/v1/<64位摘要>`），再为 API 和 worker 配置：

```text
ORAFO_SOVITS_BASE_URL=http://127.0.0.1:9881/v1/<printed-digest>
ORAFO_SOVITS_API_KEY=<与 ORAFO_SOVITS_BRIDGE_TOKEN 相同的私有令牌>
ORAFO_SOVITS_VOICES=<与 preset 相同的逗号分隔短名>
ORAFO_ALLOW_HTTP_PROVIDER=true
```

不得直接填写 stock 9880，也不接受任意内网/公网 HTTP 地址。Go 要求回环、版本摘要路径、有效 token 和预设列表；桥接另要求 `presets-v1` 协议头。参考/配置/FFmpeg/引擎声明版本/state instance 等变化会生成新路径；现有 channel fingerprint 绑定完整 URL，旧准备不能默默切换新配置。`available=true` 仅代表配置有效，`liveVerified:false` 不因健康读取或模拟测试升为真实引擎验收。

## 冻结的输入、音频与费用合同

- 正文 1–2000 字符；中/英两种语言；voice 短名最多 100 UTF-8 字节，1–128 个服务端预设；不截断正文。
- JSON 最多 16 KiB；PCM16 单/双声道 WAV、8–48 kHz、最多 8 MiB/10 分钟；请求采样率限 8k/16k/24k/32k/48k。桥接按固定 FFmpeg PCM 命令转换为已批准采样率，Go 再核实际采样率、RIFF 长度和帧数据；时长从文件算，不信任上游声明。
- 默认 native 网络/响应 deadline 80 秒、转换 15 秒，Go 最大 120 秒；断开客户端不当作引擎已取消。只有未采用候选交付，原人工采用和发布门禁不变。
- 主线已有本地 SKU `speech.sovits.local`、价目版本 `sovits-local-2026-10-30`；本轮不改价格、Quote/Run/预算合同。本地引擎没有供应商账单不等于用户积分免费，也不跳过合法报价确认。

## 原任务恢复及容量边界

2026-10-30（22b5阶段历史）接续：Go已接已持久gptsovits受理票据的原GET恢复，Runtime按原operation保存该类回执，工人inline/spool丢失后可沿原Run取回同WAV并登记未采用候选；配置/原ID/模型/字数/音频格式和采样率均受检。Gateway38含子例、真实独立PG新旧6顶层通过（无skip），0真实engine/新收费/共享发布。未获受理或未保存ProviderJob的初始POST失联仍保unknown，不自动再POST或猜测成功；私有缓存GET/缺缓存待核不冒真实GPU或主站已验。


桥接先持久写原 operation 的 dispatch 标记，才发唯一一次 native POST；成功原 WAV 写入 SQLite 后才回复。原 ID+同请求只回缓存，改正文等返回 409；`GET <basePath>/operations/<original-id>` 只读原回执，不触发引擎。

官方明确 4xx 拒绝为 `confirmed_failed`；5xx、网络错误、重定向、坏 MIME/截断/坏音频等保 `unknown_outcome`。重启后 dispatching/unknown 也不重发。下游丢响应但桥接已有成功记录，可 GET 回原 WAV；上游丢响应且无原 WAV 不能重建，须保留原 ORAFO Run/operation 和 journal 人工核对，不改成已失败、已取消或新任务。未新增 Runtime 自动重试、自动退款或普通采用入口。

journal 默认最多 32 条终身操作（可配 1–256），剩余空间低于 32 MiB 或满额时停止新操作，原回读仍可用。它是受限 pilot 的 provider 回执，不是财务账本或自动清理服务。保留原 state 及 SQLite sidecars；不要多实例共写、删 unknown 腾空间或清库后拿原 URL 重派。更换 state 会改变配置 URL；归档和后续轮换须先核清原操作。

## 已核与仍待完成

本轮测试使用严格本机 stock 参数/二进制 WAV 模拟，覆盖必需参考字段、实际 FFmpeg 重采样、无 preset/未知 voice/调用者路径/越限/令牌和不安全 endpoint、原响应丢失、重启缓存、5xx/断流/重定向只 POST 一次、原 GET 回读。总 deadline watchdog 还覆盖持续缓慢响应头：断开 socket、回收 timer/连接，原 journal 保 unknown 且同 ID 不重 POST；正常 `Connection: close` 完整音频不误报。Go 专项还覆盖 >2 MiB envelope、WAV 完整性与不明结果不能误判明确失败。精确测试结果以本轮源码冻结回执为准，不复用旧 E 源码证据冒新源全绿。

仍需唯一部署人完成真实 engine/权重/素材与资源确认、独立有限 Run、原报价与积分实账核对、WAV 播放/中文英文声音质量、重启恢复和共享页面验收。未完成前保持有边界；P1 pilot 不升普通模型已可用，不扩大付费或部署授权。
