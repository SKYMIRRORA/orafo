# 节目音画时钟核验与可行路径

2026-09-23。只读分析与 DEV 观察补充，不批准更改正式同步判据，不宣称浏览器音画一致。

## 已证事实

三份原生失败各自保留在 `evidence/timeline-playback-ui-20260923/`：

- `v5-event-diagnostic.json`：两端 play 调用相隔约 0.9 ms，但程序自己的定位同步触发 readyState=1，下一次检查先错误拒绝准备中的画面。
- `v6-internal-seek-timeout.json`：初始 27.527 ms 合法误差触发了多余定位，实际等待约 71 ms，严格限制正确停止。
- `v6-no-eager-seek.json`：取消全部播放中定位后，初始 video=0 / audio=0.029333 s；约 70 ms 后 video=0.026172 / audio=0.098667 s，DOM 时钟差 72.495 ms，两端 readyState=4。同步调用 play 不能保证两个独立 HTML 媒体时钟共享输出起点。

这证明当前控制器无法完成该实机的普通播放；单凭这些 DOM 值，尚不能判定用户实际看到的画面比实际听到的声音落后 72.495 ms。没有理由增加容差或引入固定 72-ms 补偿。

## 路径一：输出与视频帧时间戳

### 这些 API 能回答什么

`getOutputTimestamp()` 把一个 AudioContext 样本位置与同源 performance 时间相配，表示输出设备正在呈现的估计位置。对于相近的 context 样本 `c`，可用 `timestamp.performanceTime + 1000 × (c − timestamp.contextTime)` 估算输出时刻。规范同时明确指出，`ctx.currentTime − timestamp.contextTime` 不能当成可靠的输出延迟估计，context.currentTime 本身可能非均匀递增。尚未处理首个音频块时两值可为零。[Web Audio 规范](https://webaudio.github.io/web-audio-api/#dom-audiocontext-getoutputtimestamp)

`baseLatency` 仅覆盖 AudioDestination 到宿主音频子系统的处理延迟，不等于完整图和声卡延迟。`outputLatency` 是另一段设备输出的估计值；没有 API 时必须记为未知，不用 0 代替。[baseLatency](https://developer.mozilla.org/en-US/docs/Web/API/AudioContext/baseLatency)、[outputLatency 规范](https://webaudio.github.io/web-audio-api/#dom-audiocontext-outputlatency)

视频 rVFC 的 `mediaTime` 标识交给合成器的帧，`presentationTime` 和 `expectedDisplayTime` 提供提交及预计显示时间。回调可能晚于对应刷新；它不是相机拍屏或已校准显示器响应测量。应比较 metadata 自带的预计显示时间，不能拿收到回调时的 now 当帧实际开始显示。[requestVideoFrameCallback 规范](https://wicg.github.io/video-rvfc/)、[MDN 使用说明](https://developer.mozilla.org/en-US/docs/Web/API/HTMLVideoElement/requestVideoFrameCallback)

### 当前补充的 DEV 数据

只在 Vite DEV、127.0.0.1/localhost:5174 启用。现有 Timeline `data-program-diagnostic` 升为 version 2，保持 512 条上限与丢弃计数，50 ms 合批更新 DOM，无磁盘存储、无上传：

- 每条事件配对真实 `audioOutput`，含读取前后 performance 边界、contextTime 前后、mediaTime、context 状态、采样率、baseLatency、outputLatency、原始 outputTimestamp 与 gate 状态。缺 API、抛错、无有效时间戳明确记录。
- `video-frame` 保留真实 rVFC 字段、ownerStarted、固定 usage ID、按该 usage 的源区间与 rate 换算的节目秒。一次 owner 最多注册 512 次回调；停止时取消，旧 owner 回调不能重启或改变播放。
- 不将这些观测返回到 sync、gate、seek、计划或回执逻辑。原 40-ms 正式门保持，可能仍在 0.1 秒内停止；这种短记录不能证明整片稳定。

类型检查及 40 个聚焦控制流测试通过。尚未以新的时间戳得出实机结论。

### 缺少的关键映射

即使输出时间戳可用，它的坐标是 **AudioContext 样本**；RenderPlan 的坐标是 **节目样本**。MediaElementAudioSourceNode 没有提供一个能直接证明两者样本对应关系的公开固定起点。直接用同一瞬间的 media.currentTime 与 ctx.currentTime 相减，再减 baseLatency，是未经验证的假设。

可验证的候选方法是：对同一 epoch 的真实 gate 后 PCM，以原始绝对 context frame 和同计划离线 PCM 做明确的样本匹配，求出节目样本与 context 样本的映射；然后用 outputTimestamp 映射到 performance 时刻，并与 rVFC 的预计显示时刻比较。映射必须覆盖启动、稳定区、暂停重播、seek、换段和尾部，不能沿用上一段 epoch 的偏移。

当前两条稳定正弦有周期歧义，只有加入已知起点、连续区间及实际边缘约束时才能缩小匹配候选；中段幅度一致并不证明开头或整体绝对同步。既有 v6 PCM 分析缺少尾部且开头有差异，不能把其映射套在这轮播放。v7 新录音仍需真实采集与完整性核验。

**判断**：路径一适合诊断实际差异来自哪里，也可能支撑经过实测校准的输出时钟；目前不足以作为这批可发布同步实现。必须先取得真实 output/rVFC 配对，再决定是否有可靠且可维护的 MediaElement→context 映射。若没有，保持明确失败，不能自动减延迟后自称通过。

## 路径二：同一计划的单个瞬态音画 MP4

若路径一仍无法支持单帧同步，较小而可靠的产品方向是复用 RenderFromPlan 输出完整节目预览：单个原生 video 同时播放已混合声音与画面，让同一媒体流水线管理其音画。不要把其声音再接入会增加独立延迟的 AudioContext 图后仍假称单一输出时钟；开发测量支路需要单独说明。当前正式成片已有相同 plan、声音 graph 和编码，实际完整输出的验证也应复用。

开始实现前需独立冻结以下合同，而非仅把现有 audio URL 改后缀：

1. 瞬态类型明确为 program-av，按固定 planDigest、renderer/profile、输出尺寸、mode 绑定；旧 audio 票据、旧 job 和旧媒体响应保持各自语义。不得把旧 audio 准备身份恢复成另一类 MP4。
2. 保持用户明确准备、按原 requestId 幂等/GET 核验、当前权限及 revision 复核、过期失效、无 Asset/Take/Run/项目 revision 写入，以及无供应商调用。
3. 使用一个可听 video，替换独立音频加原件画面，字幕若已渲染进文件就不重复叠加 HTML 字幕。源素材监视器和全局暂停仍互斥。
4. 重新裁决准备时间、并发、磁盘和单文件预算。现音频 128 MiB / 90 s 预算不能被默认为一小时完整视频也可满足；超限明确拒绝，不能偷偷裁短、降格或不完整成功。
5. 实测同计划音轨 PCM/packet 与成片一致、视频帧与字幕一致、seek/Range/撤权/缓存过期/未知回执和跨页停止。单媒体 DOM currentTime 只是控制基准，仍不等于物理扬声器与显示器延迟测量。

本文件仅给出取舍与合同准备，没有实现 MP4 预览路由、启动计算、改变播放器正式判据或发布。
