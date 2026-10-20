# 时间线预览与导出声音一致性：只读诊断及下一片建议

2026-09-22。此文是待 Root 裁定的开发合同建议，不是实现完成说明。诊断没有修改产品、冻结 388 / 523 候选、数据库、当前指针或服务；没有供应商调用、业务 API 写入或浏览器操作。

## 1. 原规格与现状

主规格 `../ORAFO-完全重构开发命令.md` §6.3（1040–1049）要求多轨、轨道静音、音量、非破坏源范围和空隙静音；§6.4（1057–1068）明确浏览器与服务端消费同一版本化 RenderPlan，按固定时间码和音频片段验证一致性。标准播放器只承担素材播放，不能把单个 video 当完整多轨预览。

`../docs/design/ORAFO-用户需求与产品版图深设计.md:256` 区分画布单一试听焦点和明确序列播放中的混音。因此节目同时混多个声源不违反“一个有声播放焦点”：节目总线是一个焦点，源素材监视器与节目应互相暂停。

| 位置 | 当前真实行为 | 结论 |
|---|---|---|
| `studio/src/Timeline.tsx:33–35` | 当前活动 Clip 按轨序选最后一个 video/image 为 visual | 画面选择也间接决定唯一可听视频 |
| `Timeline.tsx:94` | 只有 visual video 使用 SyncedMedia；另遍历的仅 `audio/*` 原件 | 下层视频或被图片覆盖的视频仍存在时间线内，但声轨没有挂载 |
| `Timeline.tsx:87,113` | 编辑范围 0..4；实际元素音量截到 0..1 | 保存为 2 的增益，预览只按 1 播放 |
| `backend/internal/media/render.go:241–247` | 每个实际 Probe 有声且轨道未静音的 Clip 都经过源裁切、atempo、volume、延迟后进入混音 | 包括下层视频声轨；使用真实 Clip.volume |
| `render.go:275` | `amix normalize=0` 后 `alimiter limit=.95 level=false` | 浏览器独立媒体元素没有同一总线限幅；限幅器默认延迟尚未补偿 |
| `packages/timeline-core/src/render.ts` | 有 schemaVersion 1 的编译函数和 activeClipsAt | 当前 Timeline 和 Go 渲染器均未消费它；源码检索仅定义/测试引用 |
| `activeClipsAt` | 保留已静音的视频以继续显示画面 | 返回的是活动画面/片段集合，不能直接当可听集合 |
| Track、`track.update`、时间线 UI | 只有 locked / muted，没有 solo | 独听目前是未实现能力，不是两端已实现的不同解释 |

轨道锁定控制编辑，不能让声音消失。固定 Clip.takeId 是取材真值，当前采用 Take 的变化不能替换声音。已有代码在这一点仍使用 Clip 的固定 Take，本次不应扩改采用机制。

## 2. 已执行的证据与限制

目录 `evidence/timeline-audio-parity-diagnosis-20260922/`。实际生成了 160×160 H.264/AAC 合成视频（红色 440 Hz、蓝色 880 Hz、低幅 440 Hz）和带 220 / 660 / 1320 Hz 段落标记的 PCM 原件，记录实际 SHA、size、ffprobe。程序只操作该新证据目录。

`inspect-plan.mjs` 直接调用现有 compileRenderPlan / activeClipsAt / timelineToSource / trimClip。原件为真文件，但 ID 为本地合成标签，未上传、未入业务库。`reproduce.py` 执行源代码中服务端的音频滤镜顺序，并用当前 UI 的声源选择与 0..1 截值做对照计算。**后者是逻辑模拟，不是实际浏览器录音；前者不是调用 media.Render / API 导出的产品回归。** 足以证明源选择/增益差异，但修复验收仍需要真实浏览器与真实服务端成片。

| 夹具 | 服务端滤镜计算 | 当前 UI 选择逻辑模拟 |
|---|---|---|
| 两视频同时活动，低幅 440 + 880 Hz | 两分量约 0.04005 / 0.03991 | 440 约 0.00000051，880 约 0.03991 |
| 上层视频轨静音 | 保留下层 440 Hz，约 0.04005 | 全静音 |
| 下层视频轨静音 | 仅 880 Hz | 同为 880 Hz，对照通过 |
| 图片盖住两视频画面 | 保留两条视频的声音 | 全静音 |
| 低幅 440 Hz，Clip.volume=2 | RMS 为预览的 2.00053 倍，+6.02292 dB | 被截为 1 倍 |
| 全轨静音 | 峰值 0 | 峰值 0 |
| 入点 1s、速度 2、节目 0.5–1.0s | 取源 1–2s 的 660 Hz，前 0.5s 为静音 | 对应计算相同；并未验证浏览器变速实际行为 |

增益夹具刻意低于限幅阈值，避免把混音限幅误认为 2 倍未生效。这里的“低幅源”是安静但有声的素材，不是全零音频。

现有 limiter 的独立脉冲计算也发现：48 kHz 输入 sample 24000 经相同滤镜后出现在 24239，延后 239 samples（4.97917 ms）；靠近末尾的 sample 47900 被最终 `-t 1` 截掉。`ffmpeg -h filter=alimiter` 实际输出确认 attack 默认 5 ms、latency 默认 false。此为滤镜级事实，不是对完整 AAC 文件端到端延迟的测量。修改 limiter 之前须把编码延迟、trim、flush 和输出时长一起纳入验证，不能只把一个选项改为 true 就宣称所有同步问题解决。

7 组计算断言和共享函数检查通过。最初 Python 环境没有 numpy，导入即失败、未产出媒体；已保留 preflight 记录，改为标准库数学投影后执行。所有读取的产品源码 SHA 在计算前后相同。

## 3. 最小统一语义

### 3.1 声音与画面独立选择

- 有效活动区间统一为 `[startTick, startTick + durationTick)`；画面遮挡只影响画面。
- 音频贡献由“有效 media Clip、固定 Take / Asset、真实有声 stream、活动区间、轨道未静音”决定，包含每个 video/* 与 audio/* 原件的声音；图片和占位没有声音。
- 每个 Clip 使用实例恰好贡献一次。顶部 video 画面本身强制不直通声卡，避免又在独立声音路径里播放同一份声轨导致 +6 dB。
- mute 移除该轨声音、保留画面；locked 不改变声音。volume=0 为零；volume 0..4 是线性倍率，不是 dB。不得使用 `HTMLMediaElement.volume` 的 0..1 截值冒充 1..4 倍增益。
- 源时间公式仍为 `sourceIn/sourceTimebase + (program-start)/timebase × rate`。空隙零填充；结束时严格停止，不循环、不拖出最后声音；静音、遮挡不改变 Clip 源映射。

### 3.2 一个实际消费的版本化计划

不要仅再加一个前端 helper，然后仍让 Go 独立重猜快照。建议在现有 RenderPlan 上定义下一版可序列化音频段，最小包含：

```
schemaVersion / compilerVersion / planDigest
projectId / branchId / timelineId / timelineRevision
fixed snapshot identity + track revisions + pinned Take/Asset SHA/size
sampleRate / channel layout / explicit mix and limiter policy
audioContributors[]:
  usageId, trackId, takeId, assetId, exact stream index
  program interval, source interval, rational playback rate
  static gain, effective track mute
```

服务器从授权的固定快照和真实媒体探测生成/校验计划，preview 与 export 都取得并消费这一份不可变计划，worker 记录 planDigest。客户端上送计划不能绕过权限、媒体合法性、预算或最终导出检查。新请求必须核对项目/方案/素材修订；原冻结成片和交付不做静默重渲染或重新绑定。

浏览器可用一个节目声音总线：每实例独立媒体节点、GainNode 实现 0..4、单一程序时钟和明确清理；该路径只有通过其支持矩阵的 codec / rate / 混音策略才可标为一致预览。未支持的限幅器、动态曲线或解码组合需使用消费同一 RenderPlan 的服务端代理预览，并明确状态。默认 DynamicsCompressor 与 FFmpeg alimiter 并不等价，不能用“都限幅”作为一致证明。

为先解决本次两个缺陷，可以先做“全声源 + 正确线性增益”的局部修复，但其记录只能写此范围通过，不能据此关闭 §6.4 的完整 RenderPlan/曲线/转场一致性要求。

### 3.3 独听的边界（待 Root 裁定）

首片建议不新增项目持久化 solo 字段或伪入口。若后续加入独听，建议定义为明确的**本机节目监听覆盖**：选定 solo 集合非空时仅听其中未静音轨，mute 优先；清除后恢复节目混音，原 muted/Clip 记录不改。界面必须说明当前独听不改变最终导出，导出核对使用无监听覆盖的计划。

若 Root 选择“solo 也改变作品输出”，则必须新增领域字段、Command/CAS、撤销、归档导入、RenderPlan 和 Go/TS 双端解释，不能只用组件 state。两种模式不能暗中混用；本次合成输入可以复用验证两者，但没有把 solo 写成已通过的产品功能。

### 3.4 本机播放和安全边界

明确点击播放才 resume AudioContext / play；只读位置导航、组件挂载、SSE 刷新和线上恢复不得启动声音。暂停、拖头、切项目/方案、关闭源监视器或卸载需停止相应实例，并防旧 Promise 完成后复活。源监视器与节目总线仍共享单一可听焦点；浏览器拒播/解码失败要可见，不能继续吞错误后显示“正常播放”。只读播放不需要业务 Command 或编辑 lease。

## 4. 建议文件范围

| 范围 | 最小改动意图 |
|---|---|
| `packages/timeline-core/src/render.ts` + 新的音频计划/取样纯函数及测试 | 版本化贡献集合、区间/倍率/固定来源、确定性排序和 canonical digest |
| `studio/src/Timeline.tsx` + 独立节目声音组件/控制器 | 画面永远不额外发声；所有贡献实例一次；正确增益、共同播放时钟、清理与错误状态 |
| `backend/internal/media/render.go` + 明确计划 DTO/compiler | 实际消费同一冻结计划，保留真实 Probe 和权限；显式混音/限幅/延迟策略 |
| media 导出持久证据与只读 preview-plan / proxy 路由（若采用服务端权威计划） | 记录 planDigest、代理身份与固定 snapshot，不复用导出完成状态假称浏览器预览一致 |
| 合成媒体验收脚本 | 复用本目录输入；录制浏览器节目总线与实际 Go/worker 输出，再做时域与频域比较 |

不改原件、现有 Take 采用、ClipReplacement 映射、用户项目、业务归档或本轮来源/交付检查的冻结语义。淡入淡出、关键帧、ducking、分轨导出仍是后续明确范围；如果输入已经包含未支持曲线，则应明确不能按静态 gain 宣称完整一致。

## 5. 下一片有意义的验收矩阵

1. 使用本目录 440 / 880 Hz 两个真视频，异轨重叠；浏览器总线录音和实际导出均同时检出两频率。顶部视频不重复贡献；画面更换为图片不删声音。
2. 下层 mute、上层 mute、全 mute、volume=0、locked 组合；按音频频率判定，不靠按钮颜色或元素存在证明。
3. 低幅源 gain 0.5 / 1 / 2 / 4，比值分别相符；2 相对 1 接近 +6.02 dB。另加会触发总线限幅的高幅重叠，不能把过载与低幅增益用同一断言。
4. 如批准 solo：lower-only 440、upper-only 880、mute+solo 优先级、清除恢复；明确本机监听与最终导出对照，不写回 muted。
5. 标记源 220/660/1320 Hz，sourceIn=1s、rate=2、节目 start=.5s/duration=.5s；应听到 660 而不是错误源段，前后是静音。再测 rate=.5、trim/split、两次复用同 Take 不串音。
6. 逐帧/逐采样起止边界：最后一帧/最后声音不能滞留；显式测 limiter lookahead 补偿、AAC priming、编码尾部与精确导出长度。对齐后的稳定窗口幅度误差可先约定 ≤0.25 dB；同步容差需 Root 定为明确采样/毫秒值，不以现 UI 的 180 ms seek 阈值代替验收标准。
7. 用户点击播放后快速暂停/拖头/换 scope，延迟 play Promise、加载失败、离线、只读定位/卸载都不能引起后台声音。验证 0 非授权业务写。
8. 同 planDigest、原件 SHA、固定 Take 与软件/编解码版本记录齐全；完整后端回归、实际浏览器音频录制、最终 MP4 解码及原件不变检查分别提供证据，不互相代替。

当前只完成只读诊断与本地可复现输入。具体实现与视觉设计需进入下一独立增量，不并入已冻结发布。
