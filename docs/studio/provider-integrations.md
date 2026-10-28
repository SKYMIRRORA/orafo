# 已有供应商接入

## 配置与边界

用户明确授权复用 `C:/Users/qianye/projects/SY/SY/backend/.env`。`scripts/import-provider-config.mjs` 只读取授权配置，将选定值写入 Git 忽略的 backend/.env 和 deploy/.env，不修改源文件、不输出密钥。后端向前端只提供能力状态，不返回密钥。

当前配置采用 MiniMax-M3 文字（目录另含 MiniMax-M3.1-Flash）、image-01 图片、MiniMax-H3 视频（目录另含 H3-Highspeed / Lite / Max）、DashScope qwen3-tts-flash 语音（Token Plan 默认 qwen-audio-3.0-tts-plus），以及 MiniMax asr-1.0 转写。同一时间只有 `ORAFO_VIDEO_*` 这一条视频通道。把 provider 和 model 改成下面某一家，目录里对应的那一项才会变成已接入。配置存在只说明可以尝试调用；供应商端的可用性和实际结果须分别验收。Wan 3.0、Seedance 2.5 / 2.0、Vidu Q4 的适配器用本地夹具验过请求和只读查询，还没有真实出片记录。

## 协议事实

- [MiniMax OpenAI 兼容协议](https://platform.minimax.io/docs/api-reference/text-openai-api)：文字结果可能含前置思考段。适配器保留完整 assistant continuation 用于工具回合，作品正文只取最终回答。未结束的思考段不能登记成完整稿件。
- [MiniMax 图片协议](https://platform.minimax.cn/docs/api-reference/image-generation-t2i)：原生 `/v1/image_generation`，请求明确尺寸和 base64，关闭自动提示词优化。返回数据须实际解码。此适配器不把文生图冒充蒙版编辑。
- [H3 创建任务](https://platform.minimax.io/docs/api-reference/video-generation-v2-create)和[查询任务](https://platform.minimax.io/docs/api-reference/video-generation-v2-query)：V2先创建任务号，再只读查询。官方 V2 模型：`MiniMax-H3`（4–15s，768P/2K）、`MiniMax-H3-Highspeed`（4–15s，仅 768P）、`MiniMax-H3-Lite`（4–15s，480P/768P）、`MiniMax-H3-Max`（5–15s，480P/768P）。均优先 paygo。只提供实际支持的画幅、分辨率和时长，未声明可切换生成音轨。Hailuo 系列走不同 `/v1/video_generation`，本适配器未接。
- [万相 3.0 视频生成](https://docs.bailian.console.aliyun.com/zh/model-studio/wan3-video-generation-api-reference)：`ORAFO_VIDEO_PROVIDER=wan`，`ORAFO_VIDEO_MODEL` 为 `wan3.0-video` 或 `wan3.0-video-prime`，`ORAFO_VIDEO_ENDPOINT` 是带业务空间的主机，例如 `https://{WorkspaceId}.cn-beijing.maas.aliyuncs.com`。创建必须带 `X-DashScope-Async: enable`。时长 2–30 秒，分辨率 `480P` / `720P` / `1080P`。首帧用 `media.type=first_frame`，画幅 `adaptive`。输入视频和输出视频都按秒计费；图片不另加秒。标准版按北京刊例原价报价。Prime 和限时 7 折没有写进价目，Prime 因此不会发出。
- [火山方舟创建视频任务](https://ark.volcengine.com/region:cn-beijing/docs/create-video-generation-task-api)：`ORAFO_VIDEO_PROVIDER=seedance`，endpoint 用 `https://ark.cn-beijing.volces.com/api/v3`。模型 `doubao-seedance-2-5-260628` 或 `doubao-seedance-2-0-260128`。2.5 时长 4–30 秒，2.0 时长 4–15 秒，分辨率 `480p` / `720p` / `1080p`。首帧角色是 `first_frame`，画幅 `adaptive`。`ORAFO_VIDEO_DRAFT=true` 只用于 2.5 样片，分辨率只能是 `480p`，价目与 480p 正片相同。报价按 16:9、24 帧、无参考视频的刊例折成每秒厘；带参考视频的 token 另计，这次报价不含那一项。4K 没有写进价目。
- [Vidu Q4 Preview 图生视频](https://platform.vidu.com/docs/api-reference/video-models/vidu-q4-preview/image-to-video)：`ORAFO_VIDEO_PROVIDER=vidu`，`ORAFO_VIDEO_MODEL=viduq4-preview`，endpoint `https://api.vidu.cn`，鉴权是 `Authorization: Token`，不是 Bearer。只接 `POST /ent/v2/img2video`，必须有一张首帧，没有文生视频。时长 3–16 秒，画幅是 `16:9` / `9:16` / `1:1` / `4:3` / `3:4`，不接受 `adaptive`，所以现有短剧首帧按钮不会把它当成已核对的 adaptive 首帧通道。公开信息只有首发优惠「低至 0.09 元/秒」，没有分档刊例，价目留空，不会发给供应商。
- [DashScope TTS](https://help.aliyun.com/zh/model-studio/qwen-tts-api)：同步原生多模态生成接口，传入确切 text/voice/language。600字符以上须明确拆分，不能静默截断。返回的临时音频须归档为资产。分镜台词仍走这一条。
- 音频节点的六个模型各自看自己的密钥，不拿千问代替。`ORAFO_AUDIO_SEED_API_KEY` 调 `POST /api/v3/tts/create`，模型 `seed-audio-1.0`，头是 `X-Api-Key`。`ORAFO_AUDIO_MINIMAX_API_KEY` 和 `ORAFO_AUDIO_MINIMAX_VOICE` 调 `POST /v1/t2a_v2`，模型 `speech-2.8-hd` / `speech-2.8-turbo`（目录可选 `speech-2.6-hd` / `speech-2.6-turbo`）。`ORAFO_AUDIO_ELEVEN_API_KEY` 与 `ORAFO_AUDIO_ELEVEN_VOICE` 调 Eleven `eleven_v3`；音乐菜单名是 Eleven Music V3，接口模型是官方当前的 `music_v2_5`。`ORAFO_AUDIO_MUREKA_API_KEY` 调 `POST /v1/song/easy-generate`，模型 `mureka-8`，再按任务号查询。没配密钥不会发。配了密钥但价目没有这一档，计费门会拒绝，也不会发。
- [MiniMax ASR](https://platform.minimax.io/docs/api-reference/speech-to-text)：音频不超过500秒和50MB，`verbose_json`提供含说话人与来源秒数的segments，word模式给中文字符/英文单词时间。只传json时timestamp_level会被忽略，因此本适配器明确使用verbose_json。

## 回执与恢复

视频生成或语音收到下载地址后，必须先通过调用方 Checkpoint 保存 ProviderJob，再查询/下载。ResumeProvider只执行GET，不重新生成。票据以配置指纹绑定原供应商账号/模型，换配置不能把旧任务号拿到新账号查询。

异步任务未完成或下载失败返回 accepted_pending，并保留原票据；创建POST连接中断且未取得票据返回 unknown_outcome，两者不能混同。前者可恢复原任务只读检索；后者不能自动重发。下载不带模型密钥，拒绝重定向与非公开网络地址，限制文件大小，归档服务进一步用真实媒体探测验证。

## 当前验收证据

- [真实文字与图片技术链](../evidence/real-provider/result.json)：Temporal执行、真实供应商请求ID、真实资产及未采纳Take。
- [修复后文字正文](../evidence/real-provider/final-drafts.json)：真实再次生成后，最终正文不含思考段，下载原件与候选正文一致。
- [图片视觉修订](../evidence/real-provider/image-revision.json)：第一版出现不应存在的文字，拒绝作为合格作品；修订简报后新图经root原图检查通过，旧候选保留。技术成功与视觉通过独立记录。
- gateway测试覆盖原生参数、实际图片解码、文字正文分离、语音回执先落盘后下载、视频只读恢复、换供应商账号拒绝、ASR来源时间边界、无票据不派发、未知生成不重试。
- [真实声音与视频](../evidence/real-media/result.json)：一次语音与一次视频的真实生成均成功，实际文件完成 FFprobe 与全量 FFmpeg 解码，分别为4.96秒与4.458秒。语音提交202回执被故意中止，刷新后原ID只读核验，没有第二次生成POST。该首次脚本最后的播放器定位失败单独保留，不能把此文件整体称为通过。
- [媒体播放器复验](../evidence/real-media/playback-recheck.json)：从制作中心查回上述两条真实记录，音频/视频播放时间都实际前进并可暂停，零页面异常。原始失败没有导致重新生成。
- [窄屏复验](../evidence/real-media/layout-recheck.json)：修复620px弹窗在390px屏幕向两侧溢出后，两个制作表单的实际左右边界均为0至390。
- [真实ASR](../evidence/real-transcription/result.json)：对上述实际4.96秒声音原件调用一次MiniMax asr-1.0，返回原文逐字一致；固定Take、文件hash、原始转录与80–4880毫秒时间保存。桌面/手机均经实际浏览器和原图检查，自动说话人标签没有冒充真人身份确认。
- [真实首帧视频](../evidence/real-first-frame/result.json)：固定已审JPEG原图和Binding修订，H3实际生成一次4.458秒1152×768视频。原件和结果SHA、供应商票据、完整解码及浏览器播放均已核验；0秒/2秒画面由根代理亲看，候选未自动采用，原方案剪辑和采用未变。
- [参考协议与恢复](../evidence/reference-production/README.md)：人物整体身份与视频首帧只开放适配器实际支持的组合，Run保存来源版本和配置指纹。真实Temporal worker中止后只恢复GET；人物参考协议测试不冒充实际生成的人物一致性评审。
- 首帧首次准备阶段的[JPEG拒绝记录](../evidence/real-first-frame/result-initial-refusal.json)保留。修复了把任何EXIF都当旋转图拒绝的过严检查，当前校验真实方向标签、边界和完整解码；首次拒绝未创建Run或供应商任务。
- 模型生成成功不等于所有参考、局部改图、声音目录、长稿分段或多模态路径已完成；这些仍需各自实现及独立验收。

## 双计费模式（MiniMax / 百炼 DashScope）

订阅优先、按量回退。密钥前缀自动分类；**绝不**把 `sk-sp-` 发到 `dashscope.aliyuncs.com`，也**绝不**把普通 `sk-` 发到 Token Plan 主机。

### 密钥分类

| 前缀 | 厂商 | 计费模式 |
|------|------|----------|
| `sk-cp-` | MiniMax Token Plan | subscription |
| `sk-api-` | MiniMax 按量 | paygo |
| `sk-sp-` | 百炼 Token Plan | subscription |
| `sk-`（其它） | 百炼 / DashScope 按量 | paygo |

### 环境变量（向后兼容现有单密钥）

| 用途 | 现有主密钥 | 可选第二轨 |
|------|------------|------------|
| MiniMax 文字 | `ORAFO_TEXT_API_KEY`（`sk-cp-`→订阅） | `ORAFO_TEXT_PAYGO_API_KEY` / `ORAFO_TEXT_SUBSCRIPTION_API_KEY`（及 `_ENDPOINT` / `_MODEL`） |
| MiniMax 出图 | `ORAFO_IMAGE_API_KEY` | `ORAFO_IMAGE_PAYGO_API_KEY` / `ORAFO_IMAGE_SUBSCRIPTION_API_KEY` |
| MiniMax ASR | `ORAFO_ASR_API_KEY` | `ORAFO_ASR_PAYGO_API_KEY` / `ORAFO_ASR_SUBSCRIPTION_API_KEY` |
| MiniMax 视频 | `ORAFO_VIDEO_API_KEY`（`sk-api-`→paygo） | `ORAFO_VIDEO_SUBSCRIPTION_API_KEY`（H3 通常仍走 paygo） |
| MiniMax 语音节点 | `ORAFO_AUDIO_MINIMAX_API_KEY` | `ORAFO_AUDIO_MINIMAX_PAYGO_API_KEY` / `_SUBSCRIPTION_API_KEY` |
| DashScope TTS | `ORAFO_TTS_API_KEY`（paygo 主机） | `ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY` 或 `ORAFO_TTS_SUBSCRIPTION_API_KEY`；主机默认 `https://token-plan.cn-beijing.maas.aliyuncs.com` |
| DashScope 听写 | `ORAFO_DICTATION_API_KEY`（可回退 TTS） | 同上 Token Plan 密钥；订阅模型默认 `qwen-audio-3.0-asr-flash` |
| 千问图像 | `ORAFO_QWEN_IMAGE_API_KEY`（可回退 TTS） | Token Plan 密钥；模型 `qwen-image-3.0-pro` |
| 决策 System One | `ORAFO_DECISION_API_KEY`（可回退 TTS） | **仅 paygo**（兼容主机）；不走 Token Plan |

启用百炼 Token Plan：在 `backend/.env.local` 设置 `ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY=sk-sp-...`（可选 `ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT`）。设好后，TTS / 听写 / 千问图像在支持的模型上优先走 Token Plan，失败（401/402/403/404/429 等）再回退现有 paygo。

### 选择策略

- **默认**：已配置且模型支持订阅时先试订阅，再试 paygo。
- **MiniMax-H3 / 视频**：`PreferPaygo`；H3 视为订阅不支持，有 paygo 时只走 paygo。
- **决策模型**：保持 paygo / System One 兼容 URL。
- 回退只在确认失败类错误上触发；`unknown_outcome` 不重发。

### 各模式模型

| 模态 | 订阅 / Token Plan | 按量 paygo |
|------|-------------------|------------|
| MiniMax 文字 | MiniMax-M3 / MiniMax-M3.1-Flash（`sk-cp-`） | 同模型（`sk-api-`） |
| MiniMax 出图 | image-01 / image-01-live | 同左 |
| MiniMax ASR | asr-1.0 | 同左 |
| MiniMax 视频 | 一般不可用（H3 系列） | MiniMax-H3 / H3-Highspeed / H3-Lite / H3-Max |
| MiniMax 语音节点 | speech-2.8-hd / turbo；目录另含 speech-2.6-hd / turbo | 同左 |
| DashScope TTS | `qwen-audio-3.0-tts-plus` @ token-plan 主机 | `qwen3-tts-flash` @ dashscope.aliyuncs.com |
| DashScope 听写 | `qwen-audio-3.0-asr-flash` | `qwen3-asr-flash` |
| 千问图像 | `qwen-image-3.0-pro` @ token-plan | 同模型 @ dashscope |
| 决策 | — | `decision-model-preview` @ compatible-mode |

官方目录（ModelDesk）另收录百炼 Token Plan 文本白名单 `qwen3.8-max` / `qwen3.8-flash` / `qwen3.7-max` / `qwen3.7-plus` / `qwen3.6-flash` 供对照；当前文字通道仍是 MiniMax OpenAI 兼容，未另开 DashScope 文本轨，这些行默认未 Ready。

## 决策模型（System One）

用于可枚举工程决策（choice / noul / score），**不**走 `text.generate`。百炼 / DashScope TypeSafe System One 为默认；`ORAFO_DECISION_PROVIDER=jev` 时走 Jev 兼容 `POST /v1/systemone`。

环境变量（秘钥仅环境，不入仓）：

- `ORAFO_DECISION_ENDPOINT`：百炼根地址或已含 `/compatible-mode/v1/systemone`；Jev 为其 API 根地址
- `ORAFO_DECISION_MODEL`：默认 `decision-model-preview`
- `ORAFO_DECISION_API_KEY`：空则回退到 `ORAFO_TTS_API_KEY`（与 qwen image 类似）
- `ORAFO_DECISION_PROVIDER`：`bailian`（默认）或 `jev`
- `ORAFO_DECISION_ENABLED`：`false` 可安全关闭；未设时仅在通道配置完整时生效

工程接入：画布提案门禁、戏剧/协作多工具排序、Council 综合置信度；通道缺失或出错时回退原 chat/工具路径。模型管理 modality=`decision` 含百炼与 Jev（typesafe）目录行。

