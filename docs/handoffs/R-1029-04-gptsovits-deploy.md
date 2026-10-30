# GPT-SoVITS 自托管部署与预设音色说明（R-1029-04 P1）

2026-10-30。目的：把 audio.sovits 通道从「库里有」接到真实红绿。本文件是部署说明，不实施；实际部署/重启由唯一 CLI 执行，本轮 0 部署。

## 1 前置与资源

- GPU 主机：GPT-SoVITS v2 需要 CUDA，建议显存 ≥16G（8G 可跑低配模型但吞吐有限）；本机开发箱无此引擎时，通道如实显示 available=false。
- 网络：适配器只接受 https，或 `ORAFO_ALLOW_HTTP_PROVIDER=true` 时接受内网 http；引擎只监听回环/内网、不暴露公网。
- 模型与参考音频：放服务端磁盘；**参考音频永不经过 ORAFO 请求**（适配器只发预设音色名）。

## 2 部署步骤（操作方：唯一 CLI/运维）

1. 固定版本安装：`git clone https://github.com/RVC-Boss/GPT-SoVITS`，记录固定提交 SHA 与安装时点；按 README 装依赖与模型权重（权重来源与许可逐条登记）。
2. 启动 api_v2：`python api_v2.py -a 127.0.0.1 -p 9880`（或配反向代理 https + 令牌）。
3. 预设音色：在服务端为每个音色配置参考音频与 prompt_text，音色名只用字母/数字/中文短名（≤100 字符），列表写入 `ORAFO_SOVITS_VOICES`（逗号分隔）。
4. ORAFO 环境变量（backend 侧）：
   - `ORAFO_SOVITS_BASE_URL`（如 `http://127.0.0.1:9880`，尾斜杠可省）
   - `ORAFO_SOVITS_VOICES`（如 `宁国女帝,少年将军`）
   - `ORAFO_SOVITS_API_KEY`（可选；只有代理侧配了令牌才填）
   - `ORAFO_ALLOW_HTTP_PROVIDER=true`（内网 http 时才需要）
5. 由唯一 CLI 重启 API/worker 后，能力目录应出现 audio.sovits available=true。

## 3 对接契约（与适配器实现一致）

- 请求：`POST {base}/tts`，JSON `{"text": "...", "text_lang": "zh"|"en", "voice": "<预设名>", "media_type": "base64"}`。
- 响应（任一）：`{"code":0,"data":{"audio":"<base64 WAV>","sample_rate":32000,"duration":2.1}}` 或 `{"audio":"<base64 WAV>"}`；拒绝时 `code` 非 0/200。
- 结果约束：16 位 PCM WAV、采样率 8k–48k、≤8MiB、≤10 分钟，否则适配器按 PROVIDER_AUDIO_INVALID（confirmed_failed）拒收。

## 4 验收清单（先红后绿）

1. 未配置时 audio.sovits available=false（先红，已由单测覆盖）；
2. 配置后 available=true，目录出现 gptsovits-v2；
3. 白名单外音色（含路径类输入）not_dispatched，不触达引擎；
4. 单条真实合成 WAV 校验通过，结果进未采用候选、人工采用；
5. 引擎拒绝/超时分别 confirmed_failed/unknown_outcome，不自动重派；
6. 账表 0 供应商账单（本地引擎无账单）；
7. 每步同次登记台账；共享部署唯一 CLI。

## 5 安全与合规

- 参考音频只存服务端；ORAFO 侧永远不转发调用者路径。
- api_v2 不回环外暴露；内网也建议加令牌（代理层）。
- 许可：GPT-SoVITS 代码 MIT；模型权重来自第三方，逐条核对许可（含非商用风险）；声音克隆仅限用户授权素材，沿用「固定授权 snapshot」习惯；不自动发布。
- 引擎与权重落地后记录 SHA 摘要（对齐 R-1021-22 摘要冻结习惯），变更即阻断旧准备。
