# 已有供应商接入

## 配置与边界

用户明确授权复用 `C:/Users/qianye/projects/SY/SY/backend/.env`。`scripts/import-provider-config.mjs` 只读取授权配置，将选定值写入 Git 忽略的 backend/.env 和 deploy/.env，不修改源文件、不输出密钥。后端向前端只提供能力状态，不返回密钥。

当前配置采用 MiniMax-M3 文字、image-01 图片、MiniMax-H3 视频、DashScope qwen3-tts-flash 语音，以及 MiniMax asr-1.0 转写。同一时间只有 `ORAFO_VIDEO_*` 这一条视频通道。把 provider 和 model 改成下面某一家，目录里对应的那一项才会变成已接入。配置存在只说明可以尝试调用；供应商端的可用性和实际结果须分别验收。Wan 3.0、Seedance 2.5 / 2.0、Vidu Q4 的适配器用本地夹具验过请求和只读查询，还没有真实出片记录。

## 协议事实

- [MiniMax OpenAI 兼容协议](https://platform.minimax.io/docs/api-reference/text-openai-api)：文字结果可能含前置思考段。适配器保留完整 assistant continuation 用于工具回合，作品正文只取最终回答。未结束的思考段不能登记成完整稿件。
- [MiniMax 图片协议](https://platform.minimax.cn/docs/api-reference/image-generation-t2i)：原生 `/v1/image_generation`，请求明确尺寸和 base64，关闭自动提示词优化。返回数据须实际解码。此适配器不把文生图冒充蒙版编辑。
- [H3 创建任务](https://platform.minimax.io/docs/api-reference/video-generation-v2-create)和[查询任务](https://platform.minimax.io/docs/api-reference/video-generation-v2-query)：V2先创建任务号，再只读查询。H3支持4–15秒与768P/2K；H3-Max支持5–15秒与480P/768P。只提供实际支持的画幅、分辨率和时长，未声明可切换生成音轨。
- [万相 3.0 视频生成](https://docs.bailian.console.aliyun.com/zh/model-studio/wan3-video-generation-api-reference)：`ORAFO_VIDEO_PROVIDER=wan`，`ORAFO_VIDEO_MODEL` 为 `wan3.0-video` 或 `wan3.0-video-prime`，`ORAFO_VIDEO_ENDPOINT` 是带业务空间的主机，例如 `https://{WorkspaceId}.cn-beijing.maas.aliyuncs.com`。创建必须带 `X-DashScope-Async: enable`。时长 2–30 秒，分辨率 `480P` / `720P` / `1080P`。首帧用 `media.type=first_frame`，画幅 `adaptive`。输入视频和输出视频都按秒计费；图片不另加秒。标准版按北京刊例原价报价。Prime 和限时 7 折没有写进价目，Prime 因此不会发出。
- [火山方舟创建视频任务](https://ark.volcengine.com/region:cn-beijing/docs/create-video-generation-task-api)：`ORAFO_VIDEO_PROVIDER=seedance`，endpoint 用 `https://ark.cn-beijing.volces.com/api/v3`。模型 `doubao-seedance-2-5-260628` 或 `doubao-seedance-2-0-260128`。2.5 时长 4–30 秒，2.0 时长 4–15 秒，分辨率 `480p` / `720p` / `1080p`。首帧角色是 `first_frame`，画幅 `adaptive`。`ORAFO_VIDEO_DRAFT=true` 只用于 2.5 样片，分辨率只能是 `480p`，价目与 480p 正片相同。报价按 16:9、24 帧、无参考视频的刊例折成每秒厘；带参考视频的 token 另计，这次报价不含那一项。4K 没有写进价目。
- [Vidu Q4 Preview 图生视频](https://platform.vidu.com/docs/api-reference/video-models/vidu-q4-preview/image-to-video)：`ORAFO_VIDEO_PROVIDER=vidu`，`ORAFO_VIDEO_MODEL=viduq4-preview`，endpoint `https://api.vidu.cn`，鉴权是 `Authorization: Token`，不是 Bearer。只接 `POST /ent/v2/img2video`，必须有一张首帧，没有文生视频。时长 3–16 秒，画幅是 `16:9` / `9:16` / `1:1` / `4:3` / `3:4`，不接受 `adaptive`，所以现有短剧首帧按钮不会把它当成已核对的 adaptive 首帧通道。公开信息只有首发优惠「低至 0.09 元/秒」，没有分档刊例，价目留空，不会发给供应商。
- [DashScope TTS](https://help.aliyun.com/zh/model-studio/qwen-tts-api)：同步原生多模态生成接口，传入确切 text/voice/language。600字符以上须明确拆分，不能静默截断。返回的临时音频须归档为资产。分镜台词仍走这一条。
- 音频节点的六个模型各自看自己的密钥，不拿千问代替。`ORAFO_AUDIO_SEED_API_KEY` 调 `POST /api/v3/tts/create`，模型 `seed-audio-1.0`，头是 `X-Api-Key`。`ORAFO_AUDIO_MINIMAX_API_KEY` 和 `ORAFO_AUDIO_MINIMAX_VOICE` 调 `POST /v1/t2a_v2`，模型 `speech-2.8-hd` 或 `speech-2.8-turbo`。`ORAFO_AUDIO_ELEVEN_API_KEY` 与 `ORAFO_AUDIO_ELEVEN_VOICE` 调 Eleven `eleven_v3`；音乐菜单名是 Eleven Music V3，接口模型是官方当前的 `music_v2_5`。`ORAFO_AUDIO_MUREKA_API_KEY` 调 `POST /v1/song/easy-generate`，模型 `mureka-8`，再按任务号查询。没配密钥不会发。配了密钥但价目没有这一档，计费门会拒绝，也不会发。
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

## 双轨派发前选择（R-1029-01）

### 千问文字、海螺与ASR新增源码

千问五个文字资料行已绑定 `text.generate`，复用显式配置的 `ORAFO_TEXT_ENDPOINT/MODEL/API_KEY`，同一时间仍只取实际文字通道模型。OpenAI兼容chat请求使用 `max_tokens` 与非流式 `enable_thinking=false`，不发送MiniMax专属thinking对象；原请求ID、完整结果与token回执保留。主/订阅/按量密钥按实际文字供应商识别。五模型定版价目为 `qwen-text-list-2026-10-29`，公开CNY北京/global定价只是ORAFO报价表，不冒充用户套餐余额或供应商账单。[官方协议](https://help.aliyun.com/en/model-studio/compatibility-of-openai-with-dashscope)、[价目来源](https://help.aliyun.com/en/model-studio/model-pricing)。

海螺新增 `ORAFO_VIDEO_PROVIDER=minimax-hailuo`，配实际 `ORAFO_VIDEO_ENDPOINT/MODEL/API_KEY`，模型为 `MiniMax-Hailuo-2.3`、`MiniMax-Hailuo-02` 或须首帧的 `MiniMax-Hailuo-2.3-Fast`。v1提交后固定原task，查询原file再下载；不把H3 v2改名海螺。仅6/10秒，1080P仅6秒，比例沿模型/首帧自适应。价目 `hailuo-video-list-2026-10-29` 按整条视频计，恢复GET不重发生成，未知用量不拿请求秒数补齐。[任务协议](https://platform.minimax.io/docs/api-reference/video-generation-t2v)、[查询协议](https://platform.minimax.io/docs/api-reference/video-generation-query)、[文件协议](https://platform.minimax.io/docs/api-reference/video-generation-download)。环回请求/查询/重启恢复已验，真实商业出片未验。

`asr-1.0` 新价目 `minimax-asr-list-2026-10-29` 按实际固定裁切音频时长向上取整秒报价，范围1–500秒，复用原Meter与只恢复原回执的转写流程。[MiniMax中文公开价目](https://platform.minimax.cn/docs/pricing/overview)所列2.50元/小时为本次来源。实际隔离PG/音频裁切/重复读取只一次识别已验；不据此启用缺价的千问浏览器听写。三张新价目不改旧M3/原Run冻结，不执行真实付费验收。

副钥已接真实工厂与热重载。完整主通道保持优先；主通道缺失时，才从显式完整、相同模型、主机与密钥相容的轨道在报价前选定。目录可列两种实际配置计费模式，但一次原Run/Attempt仍只发送一条轨。恢复已接受媒体按原账户配置指纹读取原任务；不因密钥变化改用另一账户查票据。

此功能没有开放HTTP失败后的自动跨轨重发。unknown/断线/5xx/401/429均不在Gateway内部多发第二个POST；需要另一次明确准入才能建立新的收费工作。副钥环回派发、热重载原主端点恢复与重启读取原票据已验，真实供应商余额与商业品质未验。见[双轨回执](../handoffs/R-1029-audit-dual-billing-implementation.md)。

### 10-28来源时点（历史，不代表上述新源码）

GitHub 的 f2c0e990 双轨实现已正常保留在提交历史；分类、主机匹配和选择规则保留为协议库。**当前生产保留原先单通道的配置和已有默认行为**：没有接入双轨的订阅优先、额外地址/模型补全或按量回退，也不因新增第二轨环境变量改变现有配置。原音频适配器本来已有的默认地址与模型仍保留，不能把本轮“未新增”说成全项目从无默认值。

模型页的计费标记只读：仅对已就绪的原单通道，用密钥类型推断配置类别；未知类型、停用项和未开放的决策模型不显示。它不是供应商账单、已批准报价或实际结算凭证。API 的可选 billingModes 至多一个值，activeBilling 为同一个原通道类别；不列备用账户，不提供切换按钮，不返回密钥。

| 本地分类规则 | 配置类别 | 边界 |
| --- | --- | --- |
| MiniMax 的 sk-cp- / sk-api- 前缀 | subscription / paygo | 只识别原配置；不验证余额、套餐适用性或厂商实际受理 |
| DashScope 的 sk-sp- / 普通 sk- 前缀 | subscription / paygo | 与 MiniMax 前缀隔离；不自动替换原主机，不承诺配置可调用 |
| 未知或空密钥、未就绪模型 | 不投影 | 不能由资料行或密钥格式推导就绪 |

双轨辅助环境参数、Preferred 与 fallback 谓词目前不接真实生产派发。仅增加开关不足以开放：第二轨必须接入原 Run / operation、每次 attempt、已批准报价及调用预算、模型停用、fresh 权限、provider usage 和 Meter；票据须冻结实际账户指纹，重启与并发后仍只查询原账户的原票据。未知受理、空音频或丢响应不能当作允许第二次 POST 的证据。

本轮审计发现旧实现会自动补地址/模型、内部第二发送不重走上述准入、修改共享 Gateway 通道且重启无法定位已用 paygo 票据，因此保留原单通道行为。后续双轨接入单独排程；库级 helper 测试通过不等于真实运行、费用或恢复整链通过。没有执行真实供应商请求、修改本机环境或部署共享服务。

## 决策模型（System One）

choice / noul / score 已接入独立决策 Runtime，模型管理的决策详情提供实际工程选择、明确报价与确认、原 Run/Attempt 及答案读取。百炼使用 `POST /compatible-mode/v1/systemone`；`ORAFO_DECISION_PROVIDER=jev` 使用兼容的 `POST /v1/systemone`。原画布提案、戏剧/协作工具顺序和 Council 路径保持原有行为，不额外调用决策模型；旧自动编排辅助函数保持 unavailable。目录只有在明确启用、通道有效且具备版本化价格时才报配置可用；主站部署与真实商业答案品质另验。

环境变量（秘钥仅环境，不入仓）：

- `ORAFO_DECISION_ENDPOINT`：必须显式配置。百炼为对应业务空间、地区的根地址或完整 `/compatible-mode/v1/systemone` 地址；Jev 为其 API 根地址或完整 `/v1/systemone` 地址。不猜北京默认地址，不从 TTS endpoint 推断地区。
- `ORAFO_DECISION_MODEL`：默认 `decision-model-preview`
- `ORAFO_DECISION_API_KEY`：独立 SDK 凭据。仅在显式启用且已配置决策 endpoint 的百炼 SDK 中，空值可复用 `ORAFO_TTS_API_KEY`；Jev 必须有独立决策 key。已有 TTS key 不是调用授权。
- `ORAFO_DECISION_PROVIDER`：`bailian`（默认）或 `jev`
- `ORAFO_DECISION_ENABLED`：仅 `true` / `1` / `yes` / `on`（忽略大小写与首尾空格）允许显式 SDK 调用；未设、空值、未知值均关闭。本地环境初始化脚本总是生成 `false`，不因导入旧配置而启用。
- `ORAFO_DECISION_PRICE_VERSION`：独立 Runtime 必须明确价格版本，最长128字节；空值拒发。
- `ORAFO_DECISION_INPUT_CREDITS_PER_MILLION`：独立 Runtime 每百万输入 token 的积分，必须显式正整数，最大1000000000。未设、非法或0均拒发；本轮不填任何真实价目，不把限时免费材料当永久零费用。

显式 SDK 和新独立 Runtime 均受模型停用约束。独立 Runtime 只接受一个有原身份、完整结构化输入与冻结报价的明确请求，必须经真实工作区 Meter；配置、权限或控制变化在发送前复查。失响及不可用的已确认响应保留原 unknown/held，页面重载只读取原 ID。只有材料/报价可核对且本人确认后才提交，不改变原 Council 调用额度。协议环回、真实隔离 PostgreSQL/Store Meter、普通 App UI 的回执及尚未部署/商业品质边界分别见 [F-004实施回执](../handoffs/R-1029-audit-decisions-implementation.md)。

[百炼官方 API](https://www.alibabacloud.com/help/en/model-studio/decision-model-api)列出业务空间对应的北京、新加坡地址和 `usage.input_tokens`；[地区与 API key 配套要求](https://www.alibabacloud.com/help/en/model-studio/get-api-key)须按实际账户核对。[预览说明](https://www.alibabacloud.com/help/en/model-studio/decision-model-preview)的限时免费描述不构成永久零费用或本项目的新增调用授权。当前验收仅 fake-loopback，不外发真实供应商请求。
