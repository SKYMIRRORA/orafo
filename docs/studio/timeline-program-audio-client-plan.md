# 节目声音代理：客户端控制器与真实录音验收方案

2026-09-22。Root 已选择 **服务器权威 RenderPlan v2 + 同计划完整节目声音代理**。Entity 负责服务器 DTO / 编译 / 共享滤镜 / 缓存契约。本文件最初为只读方案；Root 随后批准独立客户端模块，当前实现与接线说明见 §9。未改产品页面或业务数据，实际浏览器录音仍待贯通验收。

前置诊断为 `timeline-audio-parity-gap-and-contract.md` 与 `evidence/timeline-audio-parity-diagnosis-20260922/`。本文件不把此前 FFmpeg 计算写成浏览器录音，也不声称全量 §6.4 已完成。

## 1. 选择与成本

| 路线 | 必须解决的问题 | 本轮结论 |
|---|---|---|
| 浏览器多源 + 精确 DSP limiter | 除 limiter 外，还有浏览器解码选 stream、采样转换、音高保持变速、开始/seek 调度、双声道状态、块边界、lookahead 和尾部 flush；只移植一个 limiter 仍不能得到 FFmpeg 全链一致 | 不作为本轮一致性路径。中长期需同算法实现和跨浏览器数值验收 |
| 同计划服务器音频代理 | 复用 Go 的真实 stream 选择、裁切、atempo、线性增益、混音、限幅和编码；新增有界准备、授权缓存、原身份恢复及 Range 播放 | **采用**。浏览器仅有一条节目音频，不自行再混轨、不再施加 Clip gain |

FFmpeg `alimiter` 使用 lookahead，参数含 attack/release/level/latency；latency 同时影响延迟补偿和 EOF 尾部。普通 DynamicsCompressor 的参数相似不代表同一算法或时序。本轮代理与最终导出必须调用同一个 Go 音频链，并固定相关参数和 renderer version。[FFmpeg alimiter 官方说明](https://ffmpeg.org/ffmpeg-filters.html#alimiter)

完整代理先按整个固定计划准备，然后在已准备文件中 seek。不能把每个试听窗口当一个新的 filter 状态，也不能只加 5 ms preroll 就声称 atempo / limiter 已恢复正确状态。资源上限、缓存大小、并发和 deadline 由服务器合同明确返回；超限是可见阻塞，不能自动降级为旧的单 video 声音。

这是派生媒体计算，不调用模型供应商，不创建 Take、模型 Run 或项目修订。客户端不能把“准备代理”显示成 AI 生成或记作模型次数。若服务器使用已有本地媒体调度，其任务种类和回执仍需与作品导出/制作区分。

## 2. 官方文档给出的实际约束

- `createMediaElementSource` 把一个 audio/video 元素的声音重新送进 AudioContext 图；播放和暂停仍由原元素控制。设计上每个元素只由一个控制器持有、创建一份 source，避免重复节点/输出路径。[MDN createMediaElementSource](https://developer.mozilla.org/en-US/docs/Web/API/AudioContext/createMediaElementSource)
- 元素的 volume 是 0..1；GainNode 的 gain 是乘到采样上的线性倍率，因此未来本地多源路径可以表达 0..4，不能靠元素 volume 截值。本轮代理已经包含这些倍率，客户端再乘一次会产生错误。[MDN volume](https://developer.mozilla.org/en-US/docs/Web/API/HTMLMediaElement/volume)、[MDN GainNode](https://developer.mozilla.org/en-US/docs/Web/API/GainNode)
- `play()` 返回 Promise，可能延迟并因自动播放政策或不支持格式拒绝；按钮状态必须依据真实结果。`AudioContext.resume()` 也有异步结果，不能把调用发起当作已播放。[MDN play](https://developer.mozilla.org/en-US/docs/Web/API/HTMLMediaElement/play)、[MDN resume](https://developer.mozilla.org/en-US/docs/Web/API/AudioContext/resume)
- Web Audio 对未经授权的跨源媒体会输出静音；普通 video 能播放不证明它能进入可检查的音频图。代理应由同源、当前权限核验过的 URL 提供，禁止客户端回退到未知跨域原件。[Web Audio 跨源规则](https://www.w3.org/TR/webaudio/#MediaElementAudioSourceNode-security)
- `close()` 释放系统音频资源，但已有对象引用也要清理；`load()` 会重置媒体加载并终止挂起的播放。停止顺序仍需控制器自己的代次和资源所有权。[MDN close](https://developer.mozilla.org/en-US/docs/Web/API/AudioContext/close)、[MDN load](https://developer.mozilla.org/en-US/docs/Web/API/HTMLMediaElement/load)

这些是平台约束；以下控制器和容差为本项目设计，不是 MDN 对本产品的通过证明。

## 3. 消费服务器真值

Entity 的 [服务器合同 §3 / §5.4](timeline-render-plan-server-contract-proposal.md) 定义 v2 scope / snapshotDigest、固定 usage/take/assetSHA/size、真实 Probe stream index / codec / sampleRate / layout / 源范围、独立 audio.contributors、0..4 gain、trackMuted，以及 48 kHz stereo / sum normalize=false / 完整 limiter policy。Root 已固定 AAC-LC / 192000 bit/s / 48000 Hz / stereo，v2 alimiter 显式 latencyCompensation=true 并纳入摘要；旧 v1 job 保留原语义。客户端不从 MIME、当前采用 Take 或可见图层重建声音计划。

### 3.1 必须能够核对的响应身份

| 层 | 客户端校验 |
|---|---|
| 权限范围 | workspace / actor / project / branch 与当前请求完全一致；cursor/cache/planDigest 都不是授权 |
| 计划 | schemaVersion、compiler/rendererVersion、snapshotDigest、planDigest，有限的时间基准/区间/有理数；未知版本不能显示为正常预览 |
| 代理 | 同 planDigest / audioPolicyDigest 的代理身份、真实 SHA/bytes、container/codec、sampleRate/channels、精确 durationSamples 或等价时长/零点补偿字段 |
| 播放定位 | 文件中的 programme zero、限幅延迟/编码起始补偿已经明确处理；不能由客户端猜 5 ms 偏移 |
| 可用状态 | preparing/ready/stale/failed/unavailable 等真实状态；ready 必须具备完整代理身份和可播放 URL |

字段使用 Entity §5.4 的 `AudioPreviewResponse`，不另起并行接口。它的 response.schemaVersion=1 包装 plan.schemaVersion=2，两者不能混为一谈；实际 actor 在 response.scope.userId。plan 还要核对 executionProfileDigest / audioPolicyDigest / sourceDigest。`proxy.durationSamples` 是移除编码 priming/padding 后的节目长度；encoderDelaySamples / paddingSamples 必须是服务器探测得到的非负安全整数，不能由客户端填 0。durationSamples 应与已核对计划 output.audioSampleCount 对应。客户端请求不携带供应商身份、模型参数或费用授权。

### 3.2 准备、查询与取消的明确协议

`P=/api/v1/projects/{projectId}/render-preview/audio`。仅用户明确点击 Play 才能 POST，普通预加载和 GET 不能启动全片 FFmpeg。

| 请求 | 客户端规则 |
|---|---|
| GET `/api/v1/projects/{projectId}/render-plan` | 固定 branch / 期望已保存 revision / 输出参数；严格解析 RenderPlanResponse，scope 正确且已保存计划才可用于准备 |
| POST `P/prepare`，body `{branchId,planDigest,requestId}` | 在此播放操作首次 dispatch 前生成一个 UUID；同 actor/workspace/project/branch/requestId 身份不变。202 preparing、200 ready/failed/cancelled 都是已取得真实状态 |
| GET `P/tickets/{ticketId}?branchId=...` | 只读原 ticket；preparing 时按有界 retryAfterMs 轮询，用户暂停/离开/过期立即停止轮询。每次 await / timer 之后复核单向代次 |
| GET `P/requests/{requestId}?branchId=...` | POST 响应丢失、还不知道 ticketId 时仅按原 requestId 恢复；不能创建另一份准备来掩盖未知结果 |
| DELETE ticket 或 request 路径 | 只撤自己的 interest；先同步停本机，再尽力取消。若已换账号或 scope，不能借新会话去取消旧身份，服务器 TTL 负责收尾 |
| GET `P/tickets/{ticketId}/file?branchId=...` | 只播放 ready 返回的同源媒体；Range/条件请求也由服务端重新核验权限、当前作品版本和同计划，缓存不能替代授权 |

ticket 和 request URL、statusUrl、proxy.url 必须精确匹配本次 project/branch/ticket 的规范路径、当前 origin，禁止 userinfo、额外 query、fragment 和重定向到其它源；不能直接执行服务器字符串中的任意 URL。凭据由现会话提供，不进入 URL 或本机 journal。

客户端保留这次原 requestId / planDigest / scope 和是否已 dispatch 的瞬态记录。POST 接纳未知时，提示仍在核验，GET 404/expired 只表明当前查不到原票据；不得自动 POST。只有下一次真实用户点击、重新核对当前计划并明确开始新准备，才可建立新的 requestId；这不是自动重试或重新生成作品。取消后的 requestId 不复活。该记录不是领域 Command/Run，也无需借用制作命令的持久 journal；若希望刷新后恢复，应另定最小带 actor/scope 的 session 存储，不默认在挂载时读到身份就准备或播放。

401/403、409 stale、404 expired、413 budget、429 busy、503 unavailable 各自保留真实含义。429 的 retryAfter 只能用于可见的等待提示，不能自动创建下一 POST。GET status 本身遇临时失败可保留原身份供用户核验，不能读不到就返回 ready。Root 最终批准代理支持 1 小时 / 150 clips、90 秒计算、未完成 ticket 120 秒、128 MiB 单文件；已就绪 TTL 15 分钟和其余预算使用服务器合同。客户端按响应限额校验，并在初始准备等候 120 秒无回包时停本机、保留原身份供 GET 核验。

### 3.3 失效与错误

- 新保存的 Clip gain/mute/trim/Take/轨道或计划相关修订改变，立刻停止旧声音并标为需要更新；不能让新画面继续配旧代理。
- 晚到旧 scope/旧 actor/旧请求结果只能丢弃。单向 epoch 防 A→B→A；不仅比较字符串 key。
- 401/403 清代理 URL、计划内容和媒体节点；已有 `api` 的 scopeGuard 要在全局事件前生效。404、409 和未知格式分别保留准确错误，不能当成“没有声轨”。
- 409 只提供明确重新核对；失败、连接恢复、SSE 刷新、回到页面均不能自动重新准备或播放。GET status/request/file 均不得重算，服务重启/过期返回 not found 后也只等待新的用户操作。
- `<audio>` 的 error 不携带可供业务直接读取的 HTTP 403/409；先同步停声，再由“核验原回执”操作对同一 ticket 做 guarded GET 取得可读原因。不能凭 `MediaError` 猜撤权或当作静音计划；这次核验也不能重新准备。
- 过去已经下载到本机的字节不能被远程撤回；收到撤权/会话失效后，当前应用停止并释放其所有可听副本。服务器每次代理字节/Range 请求均需当前权限，不能只在创建时检查。

## 4. 单一节目声音控制器

建议独立 `ProgramAudioController`，由 Timeline 所属 scope 创建和销毁；React 只订阅状态，不在每次 tick render 中调用 play。控制器内部持有一个真实 DOM `<audio>`、一个 AudioContext / source、一个 master gate，以及资源表、epoch、AbortController。

```
完整节目声音代理 <audio volume=1 loop=false>
  → MediaElementAudioSourceNode
  → master gate（0 或 1，仅传输启停，不重做作品混音）
  → destination
  ↘ 有界验收 tap / MediaStreamDestination（仅验收附接）

visual <video muted playsInline>：只显示画面，按节目音频时钟定位
```

代理中已应用所有 Clip 的 0..4 倍率、mute、变速和 limiter。gate 不能用来“编辑当前片段音量”；现有 gain 编辑保存后必须形成新计划和代理。也不添加第二个 compressor/limiter 来“保护音量”，否则再次改变已确认节目声音。

### 4.1 可实现接口边界

控制器需要 attachValidatedPlan、requestPlay、pause、seek、invalidate、dispose，以及只读 subscribe/getSnapshot。业务 scope/canRead、代理客户端、资源创建器和 clock 可注入以测试；组件不直接写内部媒体属性。

`requestPlay` 是唯一可开始准备/播放的入口，必须由可见用户操作发起。挂载只接收计划描述，不请求代理准备、不播放。节目 scope 的变化创建新所有者；同 scope 的暂停/seek 使用递增 transport epoch。

| 状态 | 进入条件 | 可听性/后续 |
|---|---|---|
| idle / stale | 新页面、计划改变 | gate=0，不准备 |
| preparing | 用户请求播放，准备响应未就绪 | gate=0，显示准备状态，可取消 |
| ready-paused | 代理身份及 metadata 通过 | gate=0；用户请求仍有效时可尝试播放，否则等待点击 |
| starting | 已完成代理/画面定位与 resume，正在调用 play | 同步受保护地 arm gate 后调用 play；UI 尚未确认正常播放，拒绝/取消立即 gate=0 |
| playing | 当前 epoch 的 resume+play 成功，媒体没有 seeking/waiting/error | gate=1，音频为主时钟 |
| seeking / buffering | seek 或实际媒体 waiting | 先 gate=0、暂停；未恢复同步不冒称 playing |
| blocked / failed | 拒播、codec、权限、网络或格式失败 | gate=0，明确原因；0 自动重启 |
| disposed | 卸载/换 scope | 永久无效；关闭资源，晚回不得改变任何新控制器 |

### 4.2 异步防护与资源所有权

每个请求捕获 `{controllerId, scopeEpoch, transportEpoch, planDigest, entryId, playTicket}`。每次 await 后、发起 GET/prepare 前、设置媒体 src 前、resume/play 前、开启 gate 前都复核当前 live scope、signal 和同一 ticket。

停止是同步优先：先递增 epoch、取消播放意图、gate=0，再 pause 元素、abort 当前 fetch、取消 transport RAF/timer。不能先等待 DELETE 或 Context 的清理 Promise 再关声音。普通暂停/seek 可保留同 scope、未过期的 ready 文件和节点；取消 preparing 则撤自己的 interest。invalidate / 权限失效 / scope 变化 / dispose 才清 src 并 load、取消所有节点监听、断开节点/关闭 Context/释放引用和本地 object URL。不能在每次暂停都 close Context 后又复用已关闭的节点。

关键区别：同一元素可能已被后一次有效 Play 使用。旧 `play()` Promise 晚回不能无条件 pause 该元素；只有 entry.playTicket 仍属于旧请求时才可清理它，若它已属于新 ticket，只丢弃旧结果。旧 Context 的清理也只处理旧所有者，不能 suspend/close 新 Context。错误显示同样受 epoch 限制。

准备成功后如果旧“播放意图”已因取消、seek、scope 改变、权限或 source monitor 播放而失效，保持暂停；没有“成功就自动播放”的无条件回调。第一下点击可以在用户事件内尝试 resume 音频权限，但后续 play 仍可能拒绝；拒绝后如实显示需重新点击，禁止循环重试。

启动顺序不能吞掉开头样本：先准备好文件、proxy/visual 的目标定位、Context resume，再最后复核 ticket，同一同步段中 arm gate=1 并调用 proxy.play()；随后 Promise/playing 事件只负责确认 UI 状态，拒绝则立即 gate=0。不能在音频已开始推进后才因 Promise 成功打开 gate，否则前一段会被静音。准备/定位/resume 尚未完成时始终 gate=0；arming 不等于“已播放”状态。保留延迟 Promise 的真实浏览器测试，验证首标记未丢失。

未完成准备的 pause/seek 撤销自身 interest；ready 后普通暂停/seek 可以保留未过期 ticket，但下次明确 Play 先 GET 重新核验同计划和权限。已 cancelled 的 ticket 永远不复活。离开/失效时释放 interest；本地 expiresAt 保守定时停止，不能因为已缓冲整份文件且没有新 Range 请求就忽略票据过期。具体 TTL 仍读服务器，设备时钟异常时停止并核验，不自行延长。

### 4.3 seek 与时钟

单一 proxy audio 的 currentTime 是节目时间真值；RAF 只采样它更新画面/播放头，不再用 performance.now 累加另一条节目时钟。媒体 waiting/stalled/seeking 时停止推进，不能在没有声音时让时码自行前进。

用户 seek 会使旧播放 ticket 失效、先静音并暂停，再设 programme 目标时间；等同 epoch 的 seeked/metadata 条件完成后保持暂停，下一次明确点击才播放。相同时间的 seek 不保证触发事件，需同时检查现有 seeking/readyState/时间范围，不能只永远等待一次 seeked。

visual video 固定 muted，不参与音频输出；按同计划源映射定位。画面 seek/加载未满足同步要求时应显示缓冲并停节目，不能悄悄播放另一份声音。`getOutputTimestamp` 可辅助记录 AudioContext 时间与 performance 时间的对应，但不能把一个时间戳当作实际扬声器端到端同步证明。[MDN getOutputTimestamp](https://developer.mozilla.org/en-US/docs/Web/API/AudioContext/getOutputTimestamp)

### 4.4 接住现有全局暂停路径

当前 App、Workbench、CanvasNodeMedia、TakeCompare、ClipReplacement 等主要通过 DOM `querySelectorAll('audio,video').pause()` 关闭其他试听。把 proxy 元素放在脱离 DOM 的 new Audio、或者只依赖 Worklet 会绕开这些路径。

保留一个不带独立控件的 DOM audio，并监听外部 pause，是必要的兼容桥接，但不是充分的取消机制。HTML 标准只在 `paused` 从 false 变 true 时排入 pause 事件；preparing 时本来就是 paused，既有 pause-all 不会产生事件，因此不能阻止晚到的 prepare 回调开声。[HTML 媒体暂停步骤](https://html.spec.whatwg.org/multipage/media.html#internal-pause-steps)

最小接线是 Timeline 导航/只读位置切换/打开替换/SourceMonitor 请求均直接同步调用 controller.pause 或 invalidate，卸载和 scope 变化始终 dispose。同时 document 捕获其它媒体的 play 事件使本控制器失去播放意图，排除自己的 proxy 和仅显示画面的 muted visual 节点；这样其它现有播放器实际播放也会终止 preparing，而不依赖 proxy 是否已开始。节目播放之前也要暂停源监视器。

仍需审每个仅调用 pause-all 的导航入口：若该动作不会卸载 Timeline、也不会触发其它媒体 play，就必须额外发出取消播放意图的最小通知，不能假设 DOM pause 覆盖了它。不要 patch 全局 HTMLMediaElement.prototype。pause 事件是异步排入队列，内部暂停的识别须关联 entry/transport 及待处理事件，不能只用调用前后瞬时 boolean；晚旧 pause 事件不能暂停新 Play。**不可在下一 RAF 因 React playing=true 再次调用 play。**

统一全局播放焦点服务可以后续整理；本片需要的只是这些明确取消入口和有界 capture listener，销毁时必须移除。

## 5. Codec / rate / 监听的明确边界

- 前端只判断代理实际 codec/container 的可解码性；canPlayType 非空只是初筛，loadedmetadata / error / play 是实际结果。多音轨选择由服务器计划处理，客户端不猜默认 audio track。
- 代理的 playbackRate 固定 1；源 Clip 的速度已经在服务器应用。浏览器 `preservesPitch` 只能说明浏览器自己的变速倾向，不证明与 atempo 算法等价，因此本轮不用于节目音轨变速。[MDN preservesPitch](https://developer.mozilla.org/en-US/docs/Web/API/HTMLMediaElement/preservesPitch)
- 一份已混成的代理无法在本机精确独听某个源轨。首片没有 solo 按钮；以后若提供，需同权威计划派生明确的监听子集/分轨代理及单独监听身份，不覆盖原 planDigest/导出选择。
- 48 kHz、stereo 及 limiter policy 不支持时保持阻塞；不回退到单个视觉 video 的声音。无音频计划仍是明确的完整静音节目，不等于代理失败。
- 同 plan 的未编码参考 PCM、代理编码文件、最终 MP4 解码波形不应简单要求文件 SHA 相等。若代理与最终复用同一已编码音轨可比其 packet 身份；否则比较共享音频链参考 PCM 和最终有损编码的预先定义容差，记录 AAC priming/容器 edit list/采样零点，禁止人为对齐任意大偏移来掩盖错误。

## 6. 真实浏览器录音：不需要麦克风

可在**实际节目总线**旁接 MediaStreamDestination，再用 MediaRecorder 记录；没有 getUserMedia，因此不采集用户房间声音。MDN 直接演示这种音频图录制路径。测试先用 isTypeSupported 选择确实支持的 MIME 并记录 recorder.mimeType；任何 unsupported/空 blob 都是失败，不能静默通过。[MDN createMediaStreamDestination](https://developer.mozilla.org/en-US/docs/Web/API/AudioContext/createMediaStreamDestination)、[MDN isTypeSupported](https://developer.mozilla.org/en-US/docs/Web/API/MediaRecorder/isTypeSupported_static)

MediaRecorder 的 Opus/AAC 包可能带编码延迟，所以用于实际用户路径的有声性、频率、增益和暂停证据；精确 sample 时序另在同一运行中的节点链上附接只读 PCM AudioWorklet tap。tap 输出和输入一一对应，只转移有界样本块到测试页，不能替换源、伪造声音或改产品增益。按实际块长度处理，不硬编码 128；记录序号、currentFrame/sampleRate、丢包计数，达到 10 秒或 8 MiB 后停止并报清楚。工作台正常运行不永久记录作品。[MDN AudioWorklet process](https://developer.mozilla.org/en-US/docs/Web/API/AudioWorkletProcessor/process)

建议先开发模块真实浏览器 harness 注入 recorder observer，再对已编译应用使用仅验收的被动图节点 tee 记录同一实际输出；若最终不能附接编译页面，必须把模块验收和编译页面验收分开写，不能冒充生产录音。

这证明浏览器实际解码和节目音频图，不证明用户扬声器、操作系统音量或外部设备线路质量；不使用系统回环录音作为唯一验收，避免混入其他应用声音。

## 7. 分层验收与停止条件

### A. 无浏览器纯状态/异步测试

延迟 prepare/auth/metadata/resume/play/seeked 各阶段，插入取消、暂停、卸载、A→B→A、撤权、旧资源到期。断言 gate=0、旧 callback 不改新 UI、不清新 ticket、不追加准备请求。特别覆盖“旧 play 晚回、新 Play 已接管同元素”“旧 cleanup 晚回、新 Context 已运行”“proxy 尚 paused 的 preparing 阶段外部抢占”“旧 pause 事件排队后用户新点 Play”。每次 ready 判定必须校验同 scope/digest/codec 和 duration；不能把错误 DTO 显示为就绪。

协议测试应真实保留丢失 202 后的原 requestId：GET 找回同 ticket，GET404不自动 POST；相同 ID 不同 body409、同 digest 两个 interest 取消其中一个不伤另一个，取消最后一个终止正在计算的进程。过期/重启/notfound 后 0 自动准备，只有新的用户动作可再次进入准备。只读状态重查不记为模型或业务写。

### B. 真实 Chrome 音频图 + 实际 Go 输出

复用上一诊断目录的合成原件，但使用新专属 fixture 与明确普通上传。通过当前编译 UI 明确点击播放，记录真实代理请求/同 planDigest/原件 SHA；MediaRecorder + PCM tap 录制：

1. 440/880 视频重叠、图片覆盖视频；两频率均在，top video 无重复 +6 dB。
2. 上/下轨 mute、全 mute、gain 0、锁轨；按声音测量断言，不靠控件状态。
3. 低幅 gain 0.5/1/2/4，2 对 1 为 +6.02 dB 附近；独立高幅重叠验证 limiter，不能只用低幅输入证明完整 DSP。
4. 220/660/1320 标记源的入点/2 倍速/trim/split/重复 Take，用频率和节目时刻同时证明正确源段。
5. 中部和最后 2 ms 的脉冲、代理随机 seek 后同一节目采样区间、EOF 尾部；不得丢最后声样本。分开记录未编码音频链一致性与 AAC 最终文件容差。
6. 播放中快速暂停、拖头、换项目/branch、打开 source monitor、只读定位、离线、删除 DOM 和延迟 play Promise；旧声音不能复活。下载 Range 收到 403 后必须停止。

首个验收建议稳定窗口增益误差 ≤0.25 dB；不可听分量相对有效音至少衰减 40 dB。采样边界、AAC 补偿、画面同步的最终毫秒/样本阈值由 Root 与 Entity 固定后再写断言；本文件不把未测硬件/浏览器性能承诺成 1 sample 精度。

### C. 资源和生产回归

记录准备时间、代理真实大小、支持时长、Range/expiry/权限、请求取消后 FFmpeg 是否结束，以及连续播放/停止/换 scope 后节点、Context、listener、blob URL 数量回落。全程 0 模型调用、0 Take / Run / 项目 revision 变化。现有 protected originals / waiting Run 保持。

失败即保留原计划/代理身份和诊断，不自动另建制作或换模型。性能或 codec 不支持就明确阻塞，不把低质量后备路径称为一致预览。

## 8. 模块职责

- `studio/src/programAudioModel.ts`：严格 v2 / proxy DTO、scope/digest 与状态机纯规则。
- `studio/src/programAudioClient.ts`：Entity 最终协议的 scopeGuard 请求、prepare/原身份读取和 Range URL 检查。
- `studio/src/ProgramAudioController.ts`：单一媒体元素/图、播放 ticket、停止/seek/清理。
- `studio/src/Timeline.tsx`：只接控制器与状态，visual 永远 muted、取消旧 tick→play 副作用；SourceMonitor 接互斥暂停。
- 独立 unit + browser recording 脚本；先审 App/Workbench 等暂停入口是否卸载 scope，只有仍保留 Timeline 且仅 pause-all 的入口才补明确 cancel-intent 接线，不扩改正常编辑行为。

Root 已批准模块实现；Timeline / CSS / UI 接线仍由 Root 独占。当前模块验收不等于完整预览、最终导出或供应商生成质量通过。

## 9. 已实现接口与页面接线

### 实际模块

- `programAudioModel.ts` 定义 RenderPlanResponse / RenderPlanV2 / AudioPreviewResponse；严格验证已保存身份、修订、固定 Take/Asset/stream、增益、静音、半开区间、25 fps 末帧、独立声音贡献、完整 limiter policy 和同源路径。当前 Go 图片 probe 可同时有 image 与 durationPTS=0 的 video stream；小于一帧的片段可能有 0 可见帧但有实际音频样本，解析器均按真实语义接受。
- `programAudioClient.ts` 导出 `readRenderPlan`、`createProgramAudioTransport`。所有请求 no-store + API 第三参数 scope guard；同 requestId 同步 claim 后禁止第二次 POST；未知只能原 request GET。原 ticket 的 plan/source 摘要、创建时间、终态、ready 文件不能变成另一份结果。
- `ProgramAudioController.ts` 导出控制器和 `createBrowserProgramAudioEnvironment(host)`。每个 controller 一个 AudioContext，每次明确 Play 拥有新的 DOM audio/source/gate entry；旧 play / pause 事件 / cleanup 永远不操作新元素。就绪 ticket 可在暂停后复用，但下一次 Play 先 GET 核验。dispose 释放全部节点、Context、监听和 timer。

页面需要提供当前真实登录 scope 和**单向的代次守卫**。不能仅以 `projectId===旧projectId` 代替，否则 A→B→A 会错误复活。viewer / 归档只读播放是否可用由读权限决定，不把 canEdit 当作播放权限。

```ts
import { readRenderPlan } from './programAudioClient';
import { ProgramAudioController, createBrowserProgramAudioEnvironment } from './ProgramAudioController';

// 在 DOM host 已挂载后创建；每次 scope/generation 变化销毁旧实例并新建。
const controller = new ProgramAudioController({
  scope: { workspaceId, userId, projectId, branchId },
  origin: window.location.origin,
  isCurrent: () => mounted && capturedGeneration === liveGeneration && scopeCanRead(),
  environment: createBrowserProgramAudioEnvironment(audioHost),
  pauseOtherMedia: () => stopSourceMonitorIntent(),
  isProgramVisual: target => ownedMutedVisualElements.has(target),
  prepareVisuals: async (seconds, plan, guard) => {
    // 按 plan 的固定 usage/source 区间定位实际 muted video。
    // 每个 await 后检查 guard，结束时所有必要画面已就绪；不可直接空成功。
    await seekMutedVisuals(seconds, plan, guard);
  },
});

const request = new AbortController();
const response = await readRenderPlan({
  workspaceId, userId, projectId, branchId,
  projectRevision, branchHeadRevision, timelineId, timelineRevision,
  mode, width, height,
}, { signal: request.signal, isCurrent: () => capturedGeneration === liveGeneration });
controller.attachPlan(response); // 仅接收计划，无 prepare / play。

// 只有可见用户事件调用；不要放在 effect、online 或 SSE 回调。
await controller.requestPlay();
controller.pause();               // preparing 时也同步撤销意图。
controller.seek(programSeconds);  // 保持暂停，下次显式 Play 才定位并发声。
await controller.recover();       // 仅 GET，成功也不自动播放。
controller.invalidate();          // 保存改动、权限/范围变化；随后重新读取计划。
controller.dispose();            // 卸载。
```

React 可用 `useSyncExternalStore(controller.subscribe, controller.getSnapshot)`。snapshot 提供 state / currentTime（秒）/ duration / planDigest / requestId / ticketId / message / expiresAt；playing 才显示播放态，preparing、starting、unknown、buffering、blocked、failed 不得画成正常播放。初始 Play 是用户行为，因此同一仍有效意图可以等到 preparing→ready 后启动；任何明确暂停/seek/外部播放/代次变化都会撤销该意图。

`isProgramVisual` 必须只认可本控制器的画面元素，不能笼统排除所有 muted 视频。打开替换、进入只读位置、改 scope、关闭节目页直接调用 pause/invalidate/dispose，不依赖 already-paused 元素发事件。全局 auth-expired / permission-refresh 会停止并清计划；外部媒体 play capture 会停止准备中的节目。没有监听 online 去自动重启。

API 应用层 `render_plan_changed` 使旧计划失效；原 GET 的明确 `render_preview_not_found` 可结束该票据并允许之后的新用户点击。HTML 400/404/409、idempotency_conflict、网络失败不证明原准备没有接纳，保留 unknown 和原 ID。v4 使用独立的瞬态声音准备记录保留未核验身份，不写业务命令 journal，也不创建制作身份。

ready 后有一个连续的 20 秒启动截止，覆盖 AudioContext.resume、媒体加载/定位、画面定位和 media.play 的全部等待，只有实际开始播放才清除。任何一个 Promise 永不结束也会关闭 gate、销毁本次媒体 entry、结束调用并显示启动受阻；保留已经确认的 ready 票据供下一次明确 Play 核验。暂停或范围失效同样立即结束等待，迟到 Promise 不能重新发声，也不会留下未处理拒绝。

### 已验证与尚待验证

`evidence/program-audio-modules-20260922/` 保留各轮结果。当前 95 项纯/真实 API mock-fetch 延迟测试通过，tsc 通过。测试含 Go DTO 静态对照、原 scope late401/403、单ID并发只一POST、404恢复、POST等待超时、准备阶段外部抢占、旧 play/旧 pause 与新 entry、权限/过期/seek/缓冲、开头 gate 顺序，以及 resume/画面定位/play 分别永不结束时的连续启动截止；没有浏览器、真实服务请求或业务写入。

尚未执行本文件 §6–7 的真实 Chrome MediaRecorder/PCM tap、真实 Go 代理与最终输出比较、浏览器解码/同步容差验收。测试用可控 EventTarget/媒体 port 证明控制流，不能冒充实际音频播放证据。Root 接线后应按同计划原件执行这些验收，再登记已通过范围。

## 10. 可选总线观察与开发录音实验页（v3 历史实现）

本节记录最初 v3 观察接口及录音器。当时的实例销毁直接丢弃未交付末批行为已由开发录音器 v7 修复，当前行为见 §12 和 `evidence/program-audio-capture-v7-20260923/README.md`。原始 v6 PCM 与缺尾分析保持历史事实，不用修复后的实现推断旧录音完整。

播放器环境工厂新增可选第二参数 ProgramAudioBusObserver；不传时保留原 source → gate → destination。观察者收到实际 AudioContext、AbortSignal、仅连接 gate 后支路的 connect(destination) 和 readClock()。它不能取得或设置 gate 增益。返回值可以是 cleanup 或 Promise<cleanup>。entry.resume 先同步调用 AudioContext.resume 以保留用户激活，再同时等观察者初始化；gate 打开前分支必须准备好。初始化失败会阻止本次播放，已销毁实例的迟到 cleanup 立即执行。

开发入口为 http://127.0.0.1:5174/program-audio-lab.html。仅 DEV 和本机 5174 允许渲染；Vite 默认 index 构建入口不变，普通页面不引入 lab。该页嵌入真实 TimelineView，传真实 session/doc，editable=false、unresolved=false（只读取服务器已保存快照，不加载或改本机编辑 journal），command 始终抛错且不请求业务 API。读取按钮只 GET auth/session 与精确 project/branch；随后真实播放器自行 GET plan、由用户 Play 触发瞬态代理准备。

录音支路为 gate → AudioWorklet → destination，Worklet 输出全零，避免重复播放。它采集实际 stereo f32 样本，48000 Hz、最多 2880000 帧（60 秒），主线程也独立检查序号、连续 context frame、字节数、有限样本和硬上限。初始化最长 10 秒；外层播放仍有连续启动截止。明确准备录音只 arm，不自动 Play；没有麦克风或 getUserMedia。

PCM 保留准备阶段的真实静音，JSON 记录真实绝对 context frames 以及每批接收时的 mediaTime / paused，后者是主线程观测时刻，不能当作逐样本硬件时钟。结束按钮等待 Worklet flush 回执，最多 2 秒；实例销毁时立即断开并仅保留已收到样本，标记 entry-disposed，可能缺最后未发送的一批，不伪称完整尾部。下载前以实际 PCM 字节计算 SHA256。全部只是浏览器 Web Audio 总线证据，不是声卡或扬声器回录。

轨道语义同时与服务器 v2 对齐：video/image 轨上的可见媒体才加入 visuals；audio/dialogue/music/sfx 轨上的视频文件只贡献其实际声音流。声音贡献仍独立于画面遮挡。

source-manifest-v3 纳入该可选接口、上述解析修正与独立 dev 文件。118 项模块测试和 tsc 通过，包括原 95 项、观察分支生存期、PCM 预算、真实 Worklet 源码的独立 JS VM 计算及四种音频轨道。VM 测试不等于真实浏览器录音。Go 实际 13 组代理/成片声音一致性另见 evidence/plan-audio-parity-real-20260922/README.md；这里没有启动浏览器、请求业务服务或替代 Root 的 CUA 验收。

## 11. v4 未核验准备身份与离线接线回归

离线接线测试发现，旧 `pause()` 在 POST 失回包后的 unknown 状态清掉了 interest；打开外部弹窗会触发该路径，取消 DELETE 的结果尚未确认时就能再建请求。v4 暂停先同步关闭 gate、结束旧播放意图，但保留 unknown 与原 ID。取消只有取得当前 scope 的明确 cancelled 回执才清原记录；取消失败仍只能核验原请求。

`programAudioIntent.ts` 在 prepare POST 前，以 Web Lock 登记每 workspace/user/project/branch 的一个本机未决身份。内容仅包含原 requestId、创建时刻和经过严格 parser 的固定计划/同源原件路径，不含 session、CSRF 或供应商配置。单记录上限为 4 MiB UTF-8；浏览器存储不可用、记录损坏或无 Web Locks 时禁止新派发，不覆盖原记录。这个记录不授权服务器操作，服务器仍每次核验当前权限、计划修订和票据。

同 scope 重建控制器后，读取当前计划时恢复原 ID，先 GET 原请求。原记录即使属于旧作品修订也不替换成新计划或自动准备；明确 not-found/plan-changed 才结束它。GET ready 仅进入已就绪且暂停，下一次显式 Play 才发声。GET/DELETE 的清理在锁内重核调用代次，并仅删除匹配的原 ID；若另一窗口已有更新的未决记录，保留并显示新 pending。正在等待 Web Lock、且此活跃调用可以严格证明没有进入 POST 的身份可以精确清除，不留永久 GET404 死角。

退出 scope 后旧回包不能清除新的记录或触发声音。v4 只对启用该版本之后登记的请求提供跨页面恢复；不能凭空恢复旧版本已经丢失的身份。服务器瞬态票据的 TTL 不等于浏览器可自行认定请求未接纳，持久记录仍需明确 GET/DELETE 回执解开。

新接线测试使用确定性的离线 hook 生命周期调度器和媒体 ports，调用真实 useTimelineProgram/controller/parser/transport；没有 React DOM、浏览器或真实 HTTP。它们覆盖 A→B→A、修订/权限、外部弹窗/pagehide/hidden、unknown、结束后从零再播、图片和视频加载门闩、旧回调、跨窗口锁与较新 pending 保留。这些是控制流回归证据，不能替代 Root 的 CUA 画面/声音录音与真实服务验收。

## 12. v5 画面启动与时钟所有权；开发录音器 v7（v5 实机失败保留）

真实普通时间线的六次连续 DOM 读取发现，原 v4 静音节目视频持续比节目音频 `currentTime` 落后约 78–81 ms。对应代码先等待声音 `play()`，再发布 playing 状态，最后由 React effect 调用视频 `play()`；这条顺序不能保证同时启动。原 150 ms 定位阈值是实现选择，未获准作为音画验收容差。本轮采用固定 25 fps 的一帧 40 ms 目标，不用测试 double 替代浏览器测量。

`prepareVisuals` 现在返回可选 `ProgramVisualPlayback { start, sync, stop }`。准备只核验当前计划与实际 DOM 的 plan/usage 身份、加载和定位；控制器随后在同一同步执行段调用 visual.start、gate(1)、audio.play，并一起等待两端 Promise。原连续 20 秒启动截止覆盖所有准备和两端播放承诺。失效、暂停、seek 先关 gate，再停止本次画面 handle；迟到的旧 handle 或 Promise 不得停止新播放。

播放期间，画面 handle 直接消费实际节目 audio.currentTime，16 ms 调度检查，按使用位置的 rate 换算为节目秒。偏差超过 40 ms 停音；20–40 ms 的内部小定位有独立标记，不能把自身 seeking 误判为用户操作，但真实 waiting、stalled、error 仍停音，定位也只有 40 ms 结算时间。React 的滞后 playhead 不再倒退正在播放的视频。画面 usage 变化时，允许同一已授权播放意图接续已就绪的新图片、间隙或已定位视频；对应 React DOM 交接最多一帧，错误身份、未就绪或超时拒绝继续，不以旧画面代替新位置。

`evidence/program-visual-start-v5-20260923/` 保留 4 个产品文件和 2 个测试文件的独立冻结。177 项产品相关回归及现存 v7 录音器 46 项回归共 223 项通过，类型检查通过。其证据是离线控制流与真实源代码执行，不证明实际浏览器、视频呈现时钟或声卡的同步。后续真实浏览器结果须另记，不能把这轮通过数登记为真实 A/V PASS。

开发录音器 v7 与本轮产品 v5 是独立产物，未加入产品 overlay。entry 结束仍同步切断观察分支，但原 port 最多保留 500 ms，等待 Worklet flush 实际部分缓冲与顺序 ACK；按原录音 ID/epoch、连续 frame、packet count、有限样本和总量验证，不补零。超时或无效尾批标记不完整；确认 ACK 也只证明 Worklet 所报告样本已收到，不等于完整节目或扬声器回录。独立 46 项测试与三文件源码清单见 `evidence/program-audio-capture-v7-20260923/`。v6 实际缺尾 896 帧的录音及对照仍保留在 `evidence/program-audio-independent-comparison-20260923/`。

## 13. v6 取消合法误差内的播放中定位（当前候选，实机待验）

§12 的 v5 控制流测试通过，但真实浏览器失败，不能作为已完成验收。第一份事件 trace 证实 currentTime 主动定位同步降低 readyState，接下来的检查错误地先报缓冲；修正顺序后，第二次仍发现定位带来超过 40 ms 的真实等待。第二次定位之前，video=0.012473 s、audio=0.04 s，实际差 27.527 ms，本就在批准的一帧范围内。事件及失败证据见 `evidence/program-visual-start-diagnosis-20260923/README.md`。

Root 最新裁决覆盖 §12 的播放中纠偏设计：**取消播放期间全部主动 video.currentTime 纠偏与 pendingSeek 豁免**。同步调用两端 play、双 Promise 截止和实际 audio-master 监视保持；≤40 ms 自然播放，>40 ms 先关闭声音 gate、停止两端，不自动定位后继续播放。只有明确暂停/seek/下次 Play 的无声准备阶段可设置 currentTime。新画面也只能在精确身份及位置已就绪时交接，不能以这项变更容忍错误 Clip、gap 或其他 scope。

只读诊断限定 Vite DEV 与 loopback:5174，最多 512 条事件，50 ms 合批更新既有 Timeline DOM 的 data-program-diagnostic；不存本机持久数据、不上传。它记录实际媒体 clock/ready/seeking/buffered 与控制调用顺序，用于找因果，不等于校准后的实际视频呈现/声卡时钟。当前新回归用真实 27.527-ms 状态证明不会调用定位 setter；41 ms 则停，40 项聚焦测试通过。完整复测及实际浏览器结果需最终另登记。
