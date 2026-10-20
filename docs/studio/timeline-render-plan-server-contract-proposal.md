# 服务端权威 RenderPlan v2：最小贯通合同提案

2026-09-22，只读合同草案，核心方案与 HTTP/limiter 已由 Root 裁定，预算/末帧策略也已获最终批准。未改产品、数据库、服务、worker、冻结候选或当前指针；未发业务请求或模型调用。范围来自主规格 §6.3–6.4 与 [声音差异诊断](timeline-audio-parity-gap-and-contract.md)，不降低完整规格要求。

## 1. 建议结论

由 Go 服务端从授权的已保存方案快照和核验过的原件生成唯一 `RenderPlan`。浏览器读取该计划；新导出把同一个计划冻结进现有 `media_exports.options` JSONB；worker 消费其中明确的画面层、字幕和声音贡献，不能再从原快照重新选择另一套输入。`snapshot` 原列继续保留完整创作与交付依据。无需增加数据库列或迁移。

Root 已裁定采用同一 FFmpeg 声音编译器生成的**全片、固定计划音频代理**，代理与正式导出使用完全相同的 audio filter builder 和编码设置；浏览器以唯一 DOM audio 为节目时钟，画面和声音都消费此计划，视觉 video 始终 muted。它解决本次声音贡献、0..4 增益、变速、声道、限幅的一致性；它不是完整画面/字幕一致性的完成证明。不另做声称等价的 Web Audio limiter。

音频代理是派生缓存，不注册 Asset/Take、不创建 Runtime Run、不自动采用素材。全片渲染后才能提供 Range；不能把任意 seek 窗口重置 atempo/limiter 后拼接成同一混音。超过代理预算明确不可用；不自动换成已知不一致的旧声音路径。

## 2. 当前链路核对

| 源码 | 现状与本片影响 |
| --- | --- |
| `backend/cmd/api/media.go:38–122` | Render POST 读取 SnapshotBranch、Validate，再把 snapshot/options 写 media_exports；request_hash 是当时 snapshot+options。没有预览计划、客户端 expected digest 或媒体探测；snapshot 获取和最终 insert 之间只有 production gate，没有显式 snapshot revision CAS |
| `backend/internal/media/render.go:69` | `Probe` 每次起 ffprobe；仅取 codec_type/宽高/帧数和 format.duration，缺精确 stream index、声道、采样率、PTS/timebase |
| `render.go:183–248` | 轨道顺序+片段起点排序后独立 Resolve/Probe 每个 Clip；音频从所有 hasAudio 且 !muted 片段混合。重复使用同一 Asset 会重复全文件校验和探测；`[i:a]` 没有持久明确 stream index |
| `render.go:275–304` | 固定 25 fps、48 kHz stereo；sum normalize=0 + alimiter limit=.95/level=false，其余 limiter 参数依赖默认值。最终 -t 裁剪，输出仅检查时长范围、尺寸、nb_frames |
| `backend/internal/assets/service.go:303–367` | 音视频导入时已有 `metadata.probe` 全 ffprobe JSON，去掉 format.filename；图片走 Go 解码，未必有 probe。历史/导入 metadata 没有当前 probe schema、执行器版本及可信缓存签名 |
| `assets/service.go:372–429` | Resolve 每次权限读取后对实际本地文件做完整 SHA/size；可物化远端文件、隔离坏 cache；本地命中时远端存在也走 PutFile。它不是无存储副作用的纯 SQL 读取 |
| `backend/internal/media/workflow.go:61–161` | worker 读取冻结 snapshot/options；已有成功任务直接返回；中断 spool 只要 report 能解析、输出 Probe 成功就复用，没有计划/输出 SHA 绑定 |
| `packages/timeline-core/src/render.ts` | v1 编译器未被当前 Timeline/Go 消费；不能再把此纯函数存在当作端到端一致性 |
| `backend/internal/media/caption_layout.go:297` | styled caption final validation 会实际 rasterize 字幕；只有本次调用内 map 去重，没有跨请求结果缓存 |
| `backend/internal/data/delivery_use_dependencies.go` | 使用原冻结 render snapshot 核对 Clip/Take/Asset，并交叉核对旧 report.clipIds/assetIds。新增计划不能改变历史交付 manifest，旧报告字段仍须保留 |

现有 snapshot 包含项目共享 assets、当前分支 Clips/Tracks/Takes/字幕等；读取使用 RepeatableRead。新端点仍需读取结束后在当前连接重新检查权限；不能仅靠开始时的 CheckProject，在慢探测期间撤权后返回旧内容。

## 3. 精确 DTO 草案

以下是字段合同，不是落盘 TS 产品实现。所有整数必须是有限的 JS-safe 整数；有理数规范化、分母正数；禁止 NaN/Infinity、重复 ID、未知语义版本。`Rational` 的乘法/比较用 Go big.Rat 或受检整数，不经过浮点累计。

```ts
type Rational = { numerator: number; denominator: number };
type TickRange = { startTick: number; endTick: number; timebase: 1000 };
type SourceRange = {
  start: Rational; end: Rational; timebase: 1000;
}; // 源 tick 可以是分数，不在 Clip→源映射中提前舍入
type ResourceRevision = { id: string; revision: number };

type RenderPlanV2 = {
  schemaVersion: 2;
  compilerVersion: 'orafo-render-plan-v2';
  planDigest: string;
  scope: {
    workspaceId: string; projectId: string; projectRevision: number;
    branchId: string; branchHeadRevision: number;
    timelineId: string; timelineRevision: number;
    snapshotDigest: string;
  };
  executionProfile: {
    id: 'ffmpeg-timeline-v2'; rendererVersion: 'orafo-ffmpeg-plan-v2'; digest: string;
    probeSchemaVersion: 1; ffmpegBuildDigest: string;
    ffprobeBuildDigest: string; captionEngineVersion: string;
  };
  output: {
    mode: 'animatic' | 'final'; width: number; height: number;
    frameRate: { numerator: 25; denominator: 1 };
    pixelFormat: 'yuv420p'; container: 'mp4'; videoCodec: 'h264';
    programDurationTick: number; timebase: 1000;
    frameCount: number; outputDurationTick: number;
    audioSampleCount: number;
  };
  tracks: Array<ResourceRevision & {
    kind: string; order: number; muted: boolean; locked: boolean;
  }>;
  sources: Array<{
    assetId: string; projectId: string; sha256: string; size: number;
    mimeType: string; probeDigest: string;
    streams: Array<{
      index: number; type: 'video' | 'audio'; codec: string;
      timebase: Rational; startPTS: number; durationPTS: number;
      sampleRate?: number; channels?: number; channelLayout?: string;
      width?: number; height?: number; frameRate?: Rational;
    }>;
    image?: { format: 'png' | 'jpeg' | 'gif'; static: true;
      width: number; height: number; orientation: number };
  }>;
  usages: Array<{
    usageId: string; usageRevision: number;
    entityId: string; entityRevision: number;
    takeId: string; takeRevision: number; assetId: string;
    trackId: string; trackRevision: number;
    program: TickRange; source: SourceRange;
    playbackRate: Rational; gainLinear: number;
  }>;
  visuals: Array<{
    usageId: string; streamIndex: number | null;
    zOrder: number; frameStart: number; frameEndExclusive: number;
    fit: 'contain'; pad: '#11151b'; sampleAspectRatio: Rational;
    opacity: 1; transform: 'identity'; transition: 'none';
  }>;
  audio: {
    policyVersion: 'ffmpeg-audio-bus-v2'; policyDigest: string;
    sampleRate: 48000; channels: 2; channelLayout: 'stereo';
    sampleFormat: 'float64'; mix: 'sum'; normalize: false;
    gap: 'zero'; gainRange: [0, 4];
    contributors: Array<{
      usageId: string; sourceAssetId: string; streamIndex: number;
      programStartSample: number; programEndSampleExclusive: number;
      gainLinear: number; muted: boolean;
      channelMatrix: number[][]; // 明确输入声道到 [L,R] 的系数
      tempo: { engine: 'ffmpeg-atempo-v1'; stages: Rational[] };
    }>;
    limiter: {
      engine: 'ffmpeg-alimiter-v2'; limit: 0.95;
      inputGain: 1; outputGain: 1; autoLevel: false;
      attackMs: 5; releaseMs: 50; autoRelease: false; autoReleaseLevel: 0.5;
      latencyCompensation: true;
    };
    tail: 'flush-then-trim-pad-to-output-sample-count';
  };
  captions: Array<{
    id: string; revision: number; startTick: number; endTick: number;
    timebase: 1000; text: string; style: object | null;
    sourceAnchor: object | null; // 复用已存在的严格 typed Caption DTO
  }>;
  fonts: Array<{ id: string; sha256: string; rendererVersion: string }>;
  placeholders: Array<{ usageId: string; program: TickRange; title: string }>;
  capabilities: {
    audioPreview: 'server-proxy';
    visualPreview: 'supported-subset';
    fullPreviewExportParity: false;
  };
};
type RenderPlanResponse = {
  scope: { workspaceId: string; userId: string };
  checkedAt: string;
  plan: RenderPlanV2;
  access: Array<{ assetId: string; url: string }>;
  limits: { clips: 150; maxDurationTick: 3600000;
    maxSourceBytes: number; maxProbeCount: number; deadlineMs: number };
};
```

`tracks.kind`、字幕 style/sourceAnchor 在最终 domain 必须复用既有枚举/typed DTO，不把 `string/object` 原样作为任意扩展入口。这里只省略它们的已有字段。占位不制造 Take/Asset：放入 placeholders，不进入 usages/sources/audio；final 有占位直接失败。

Root 已明确批准 v2 `latencyCompensation=true` 并纳入摘要，旧 job 保留原 limiter 算法；其余参数在表中全部显式固定。此配置尚未实现或通过本轮音频实测，须用脉冲、AAC priming/尾部证据验证后才能标同步通过。

### 摘要规则

服务端以 typed canonical JSON 生成 SHA256。对象固定字段、所有集合使用规定排序，规范化有理数，字符串 UTF-8；去掉 `planDigest` 自身、response.actor/checkedAt/access URL/运行耗时。TS 不再独立编译或猜摘要，只严格解析并消费服务端计划。

`snapshotDigest` 首片用本次固定的完整 Snapshot canonical JSON，不在里面增加临时时间戳；新 options 保存的计划必须对应同列 snapshot。这样 policy/无关编辑可能让当前计划失效，属于保守重取，不能静默沿用。后续若改为媒体投影摘要必须换明确版本，不能暗换算法。`sourceDigest` 可单独为排序后的 assetId/SHA/size/probeDigest 集合摘要，供代理/报告使用，但不能代替 scope/snapshot。

## 4. 编译和音频语义

1. 验证完整 project/workspace/branch/timeline 身份、revision 和每个 Track/Clip/Take/Entity 关系；Asset 是项目共享原件，不能把 branch 空字段误认跨分支合法 Take。固定 `Clip.takeId` 是真值，绝不用当前 selected Take 替换。
2. 支持首片服务端已保存的 timebase/sourceTimebase=1000、rate ∈ [1/8,8]、静态 gain∈[0,4]。拒绝不支持的 timebase、非正 rate、源越界、缺 Track、重复 ID；不 clamp 或用默认值掩盖坏历史数据。
3. 半开区间 `[start,end)`。`source(t)=sourceIn+(t-start)*rate` 用精确分数；源结束不先四舍五入成毫秒。48k 输出采样点恰好为毫秒 tick×48，先明确裁源、时间重基、atempo stages、声道矩阵、gain、重采样、按采样延迟、实例精确 trim/pad，最后求和与 limiter。过滤顺序也属于版本。
4. mono 明确复制到 L/R（系数各 1），stereo 明确 identity；多声道、未知 layout、异常时间戳首片返回 unsupported，后续版本定义 downmix，不依赖 FFmpeg 自动混配猜值。只有实际 probe 存在的被选 audio stream 才进入 contributors；无声是核验后的空集合。
5. stream 选择建议最低有效 stream.index；按 probe 明确记录，并用 `[input:streamIndex]` 引用。若不支持多个音轨选择的业务 UI，规则必须在计划可见；不得浏览器选默认流而 worker选另一个。attached-picture/disposition 要排除为动态画面来源，图片本身单独处理；不支持的多流/动画输入应报错。
6. 所有含音频的 usage 独立贡献一次，包括被遮挡/处在音频轨的视频。muted 为零贡献、保持画面，locked 只管编辑。为解释静音，contributors 可保留 `muted=true` 元数据，但渲染器不创建其有声分支；volume=0 保留零增益。播放顶部视觉 video 必须 muted，防双重声音。
7. 视觉顺序确定为 track.order、track.id、clip.startTick、clip.id；现稳定排序隐含输入顺序，在 v2 必须明确同序规则。画面遮挡不参与声音集合。图层/变换/转场/字幕要来自计划；首片只有既有 identity/contain/none，不接受非空 keyframes/fade/automation/nested/graphic 后忽略。
8. 时长建议 programDurationTick=max Clip.end；25fps frameCount=ceil(duration/40)，outputDurationTick=frameCount×40。节目末尾到最后整帧补黑/静音，audioSampleCount=outputDurationTick×48；各 usage 到自身 end 即停止。输出总长度允许的编码容差另记 report，不能改变逻辑样本范围。该末帧取整是 v2 明确改变，旧任务仍旧算法，须 Root 批准。
9. 字幕使用同一批准的样式与固定来源，包含字体 SHA 和排版引擎版本。未样式化的旧字幕若依赖系统 Microsoft YaHei，应在 v2 解析成服务器确定的字体身份或报字体不可用，不能以同名字体代表同字节。浏览器字体/字幕栅格化未验证前，只声明声音一致范围。

## 5. HTTP 及最终权威边界

### 5.1 计划 GET

建议 `GET /projects/{projectID}/render-plan?branchId=...&mode=final&width=1280&height=720&projectRevision=...&branchHeadRevision=...&timelineRevision=...`。所有参数严格唯一，branch 必填；scope 从登录取，不接受客户端素材列表/原件 URL/完整计划。

权限为当前有项目读权限即可，包含 viewer/归档项目。流程是授权快照读取→校验期望 revision→去重 Resolve/probe→编译→当前权限及 scope/revision 再核。慢 I/O 不持有项目写锁。任一步撤权/删除 403/404，revision 变化 409，不能发旧计划或旧 URL。所有响应 no-store；同 scope 前次计划在 503 时可保留但必须显示尚未核验，不能自动发声。

只允许已保存状态。浏览器存在未提交 timeline journal/本机输入时必须明确当前计划对应保存版本或先显式保存；GET 不能触发 replay/lease/presence/命令。它不为远端推断“接受本机剪辑”。

### 5.2 新导出 POST

保留 `/projects/{id}/render`，新客户端新增明确请求版本 2、稳定 render id、branchId、output 参数及 expected `planDigest/snapshotDigest/projectRevision/branchHeadRevision/timelineRevision`。客户端只交期望身份，不是可信计划正文。**Root 已裁定新建请求一律服务端编译并保存 v2，包括没有 expectedDigest 的旧客户端；只有已经持久存在的旧 job 使用 legacy。** 无 expectedDigest 只是不核对浏览器前次预览身份，不能免去服务端实际快照和最终事务 CAS。

服务端重新生成同版本计划；先完成真实原件验证和探测，再在短事务按统一顺序锁 project/member/branch，重核当前权限、可制作状态、全部期望 revision 与摘要，最后存入 `snapshot` 与 `options={schemaVersion:2,mode,width,height,renderPlan:...}`。mode/width/height 顶层保留兼容既有 delivery 查询。期间变化返回 409 且 0 queued row；原稿不自动重新冻结。

稳定 id 的已存在请求应先按原 actor/scope/规范化请求身份读取，完全相同返回原任务，不读取最新 snapshot 后产生无关冲突；不同计划/参数使用相同 id 返回 idempotency_conflict。对旧请求保留旧 hash 规则，不能重算后改写。网络结果未知仍按原 render id GET，禁止后台自动重发不同身份。

### 5.3 声音代理瞬态准备协议（Root 已批准）

计划仍为 GET。代理准备建议由用户明确 Play 触发 `POST /projects/{id}/render-preview/audio/prepare`，body 为 `{branchId,planDigest,requestId}`；每次按当前权限检查缓存计划，或按相同当前 scope 重建，未知/过期摘要 409，不接受任意 snapshot/blob 参数。这个 POST 创建进程内、短 TTL 的计算 interest ticket，不创建领域 Command、业务 Run、Asset/Take、项目 revision 或 Temporal workflow。

准备中返回 202，已完成返回 200 ready；具体字段统一使用 §5.4 的 `AudioPreviewResponse`，不另造近义字段。客户端按给定有限 retryAfterMs 读 GET status。整个节目只从同一计划调用 `RenderAudioPlan` 一次，缓存完成后提供媒体 URL 和 Range。

AAC 参数（48 kHz、stereo、192k 与明确 profile/encoder/profile digest）与正式 MP4 中声音完全相同，m4a 仅是不带视频的容器。priming/skip/padding、节目零点必须由真实产物检测，不能填理论 0 冒充同步通过；上面 programZeroSample=0 指应用完编码延迟后的节目基准。可另外生成仅用于测试的 PCM 观测文件，但不能把它与正式导出采用不同编码说成已验证同路径。

`DELETE /projects/{id}/render-preview/audio/tickets/{ticketId}` 只撤销当前 actor 的这一份 interest；其余用户/标签页仍在使用同缓存任务时不能被一并取消。最后一个 interest 撤销则中断未完成子进程、删除其私有 temp；已完成缓存由 TTL/容量回收，后续独立请求仍可按权限复用。客户端暂停/换 scope 立即停本地 audio，不等待 DELETE 成功；取消失败亦不得自动播放，ticket 到期终止无主任务。requestId 只用于同 actor/scope 准备幂等，不可跨 actor 认领；同 ID 不同 plan 冲突。服务重启丢失未完成 ticket 时 GET 明确 404/expired，不暗建新任务。

丢失准备响应时尚不知道 ticketId，须提供 `GET /projects/{id}/render-preview/audio/requests/{requestId}?branchId=...` 读取原请求，以及同路径 DELETE 释放自身 interest。当前 actor/workspace/branch 必须匹配；GET 404/expired 不自动 POST 重建。旧 scope 的迟到 cleanup 不能借新账号发送 DELETE。客户端 proxy playbackRate 固定 1，不再叠加 Clip gain/rate，避免二次处理。

准备允许服务端受限派生文件缓存写，必须文档明确，不叫零 I/O；GET status 不会启动任务，媒体 GET 只服务完成产物。缓存 key 包含 workspace + planDigest + executionProfileDigest + format。每个请求重新权限检查，传输前再检查；Range、IMS、缓存命中均不可绕过。Root 要求每次还检查当前作品版本与 plan scope，变化返回 stale 409，不自动换计划或重播。缓存本身不是授权。不能把 actor cookie/proof 正文或私有本地路径放入计划/URL。ticketId 不在 query 中携带认证凭据，仍需 session。已发送字节无法收回，权限准入边界是本次响应开始；前端在全局撤权/范围变化事件中立即停当前 audio，不能宣称已解码缓冲可由服务器回收。

Root 批准首片异步代理上限 1 小时节目、150 clips、48k stereo、90s 计算 wall、每 workspace 1 个并发渲染；ticket 活跃 TTL 建议 2 分钟、完成产物 TTL 15 分钟且缓存总量受限。计划仍可支持 1h 正式导出；超代理预算明确 `render_preview_budget`，不声称长片已提供一致预览。节目最长 1 小时与现有正式导出一致，预算内计算失败必须明确失败；不能部分成功。

### 5.4 供 Prompt 接线的固定路由、字段和状态

所有地址均带 `/api/v1` 前缀。`P=/projects/{projectID}/render-preview/audio`；不允许客户端控制 cache 文件名或目录。

| 方法与路径 | 输入 / 作用 |
| --- | --- |
| POST `P/prepare` | 严格 body `{branchId,planDigest,requestId}`，其余参数禁止；完整 actor+workspace+project+branch+requestId 幂等 |
| GET `P/tickets/{ticketId}?branchId=...` | 返回同一个准备状态，不启动计算、不换计划 |
| DELETE `P/tickets/{ticketId}?branchId=...` | 撤销此 actor 的 interest，幂等返回 cancelled 状态；共享任务不能被一个 caller 越权取消 |
| GET `P/requests/{requestId}?branchId=...` | 未知准备响应的原身份恢复；找不到返回404，不自动 POST |
| DELETE `P/requests/{requestId}?branchId=...` | 尚不知道 ticketId 时释放自己的同请求 interest |
| GET `P/tickets/{ticketId}/file?branchId=...` | 只服务该 ready ticket 绑定的文件；Range/条件请求仍先重核权限和版本，全部响应 no-store |

```ts
type AudioPreviewState = 'preparing' | 'ready' | 'failed' | 'cancelled';
type AudioPreviewResponse = {
  schemaVersion: 1;
  scope: { workspaceId: string; userId: string;
    projectId: string; branchId: string };
  requestId: string; ticketId: string;
  status: AudioPreviewState;
  plan: {
    schemaVersion: 2; planDigest: string; snapshotDigest: string;
    projectRevision: number; branchHeadRevision: number;
    timelineId: string; timelineRevision: number;
    compilerVersion: 'orafo-render-plan-v2';
    rendererVersion: 'orafo-ffmpeg-plan-v2';
    executionProfileDigest: string; audioPolicyDigest: string;
    sourceDigest: string;
  };
  createdAt: string; expiresAt: string;
  statusUrl: string; retryAfterMs: number; // preparing=1000，其他=0
  reason: null | { code: string; message: string };
  proxy: null | {
    url: string; sha256: string; size: number;
    mimeType: 'audio/mp4'; codec: 'aac-lc'; container: 'm4a';
    bitRate: 192000; sampleRate: 48000; channels: 2;
    durationSamples: number; programZeroSample: 0;
    encoderDelaySamples: number; paddingSamples: number;
  };
};
```

这里只允许 ready 返回非空 proxy；其他状态必须 null。failed/cancelled 必有原因，终态不会自动重试。delay/padding 若探测不能确定，则任务 failed/unsupported，不能填 0。`durationSamples` 是去除 encoder priming/padding 后的计划节目样本数，不是 AAC packet 容器时长乘采样率的近似。

| HTTP / code | 行为 |
| --- | --- |
| 202 preparing / 200 ready、failed、cancelled | 同一 typed 状态；终态 failed 是已知计算结果，非 POST 是否接纳未知 |
| 400 invalid_argument | 无效/未知/重复字段、非 UUID requestId、摘要格式错误 |
| 409 idempotency_conflict | 同 actor/scope/requestId 的 body 与原记录不同 |
| 409 render_plan_changed | 当前作品 revision/plan scope 已变；返回当前请求的 IDs 与受检 revision，不返回另方案内容 |
| 409 render_preview_not_ready | file 请求尚未 ready；不返回半成品文件 |
| 404 render_preview_not_found | 进程重启、从未创建、到期回收或不属于当前 actor 的 ticket/request；不泄露他人存在性 |
| 403 forbidden / 404 not_found | 当前权限失效/项目不再可见；不返回旧 proxy URL |
| 413 render_preview_budget | 明确节目时长、输入字节、缓存或其它硬预算不支持 |
| 429 render_preview_busy | 有界计算槽/interest数量满，含 retryAfter；不无界排队 |
| 503 render_plan_unavailable / render_preview_unavailable | 探测或准备基础依赖暂不可用，保留请求身份，GET恢复结果；不改旧 job |

失败/取消 reason 可用 `user_cancelled`、`interest_expired`、`render_deadline`、`source_unavailable`、`source_changed`、`permission_revoked`、`render_failed`、`output_invalid`；前端显示短说明并可展开，不能吞错后继续播放。HTTP 错误仍沿现 domain.Error 形状，details.scope 仅含本请求已授权 IDs 和 requestId/planDigest；尚未验证的客户端 scope 不能伪装可信回传。

建议明确预算：全局 2 / workspace 1 个计算槽，最多全局128/workspace32/actor16个活跃 interest，超出429；prepare计算最多90s，未完成ticket最多120s；ready/终态ticket最长15min，派生磁盘缓存上限2GiB、LRU+TTL回收，单文件128MiB，plan内存cache最多128份/总128MiB。所有输出在配置的固定 preview-cache 根下以服务端随机文件名/内容摘要创建，拒绝链接越界；不使用项目名、原件名或 client requestId 拼路径。只删除经创建登记且解析路径在该根内的自有临时/缓存文件；磁盘满与取消保留有界原因记录。过期后不留公开媒体URL。

## 6. probe/cache 与 GET 成本

**已有**：导入时 probe 元数据、内容寻址原件本地缓存、可取消 cache mutex、全文件 SHA/size 校验。**没有**：可复用的 versioned probe memo、计划缓存、全片声音代理、可信跨请求 caption layout cache。

首片建议每请求先按 `(assetID,SHA,size)` 去重 Resolve，每个不同字节只执行一次 typed probe。新增内存有界 LRU/singleflight 可按 `(workspace,SHA,size,probeSchemaVersion,ffprobeBuildDigest)` 缓存非敏感媒体事实；当前 asset 项目身份和权限每次核对，不能把另项目同字节缓存命中当作访问许可。历史 metadata.probe 仅作诊断候选，不能无需核验作为权威 cache。

probe 必须扩充真实 index/codec/channel/sample_rate/time_base/start_pts/duration_ts/disposition；20 秒单原件导入 timeout 不适合作 GET 每原件串行预算。建议计划 GET 整体 20s、最多 150 unique inputs、最多 4 GiB 需核验原件字节、最多 2 个探测并发、单 probe 5s、probe 输出每项 256 KiB、最终 plan 2 MiB；均可由明确服务配置降低。预算不够返回 unavailable/limit，不能发少了某声源的“完整计划”。这些是初值提案，实施时要实测大素材热/冷缓存成本。

即使 probe memo 命中，现 Resolve 的全文件 hash 仍 O(总源字节)，冷缓存还有下载，且远端 PutFile 可能有额外检查。不能宣称新 GET 是常数成本。若后续引入可信 immutable file identity/hash cache，必须另外验证文件变化、取消、权限和磁盘损坏边界；本片不暗改 Resolve。

final styled caption layout 现会起 FFmpeg，不能藏在“便宜 probe GET”预算外：计划可分清结构校验/排版可执行性，或缓存受信的排版结果并计入相同 deadline。若不能在预算内完成 final 的真实能力判定，应明确 unsupported/unavailable，不先回 final-ready 再在 worker 才发现字体/边界不支持。

## 7. worker、spool 和历史兼容

只向 options 添加字段**不够**：旧 worker 的 Options.Unmarshal 忽略未知字段，会把 v2 当作旧快照重新渲染。Root 已同意 v2 使用独立 workflow `orafo.media.export.plan.v2` / queue `orafo-media-plan-v2`，dispatcher 按持久 options.schemaVersion 分流。新 worker 同时保留 v1 队列和处理路径；滚动升级/回滚时旧 worker 不能消费 v2。API 只有 v2 能力已部署时接新请求。无数据库迁移。

已成功旧 job：原 snapshot/options/report/asset/交付 manifest 全保留，不重渲染、不补假的 planDigest。未完成旧 job/retry：明确 legacy 算法继续；重构时保留 legacy renderer/helper 的实际行为，不让共用函数变更偷偷换 limiter/排序。旧输出读数不标本次一致性。

v2 worker 只消费持久 plan：校验 canonical digest、同列 snapshotDigest、execution profile、固定关系与实际源 SHA/size/probe；不拿当前 selected Take 或当前项目 snapshot 重新编译。当前项目继续编辑不应令已接纳固定 job 静默换计划；但撤权、归档等制作权限仍按既有门禁处理。

v2 spool 需要 report 包含 planDigest/snapshotDigest/sourceDigest/executionProfileDigest/outputSHA/size；重启只在全部精确匹配且解码核验通过时复用。现“report 能解析 + Probe 成功”不能证明输出属于该计划。原 request/report 路径按 render id 固定，temp 必须独占并原子发布；复用与重试不注册第二个候选。

报告保留旧 `clipIds/assetIds/snapshotRevision/durationSeconds/width/height/frames/...` 字段供现交付来源核对，并追加：

```ts
{
  renderPlan: { schemaVersion: 2, compilerVersion, planDigest,
    snapshotDigest, sourceDigest, executionProfileDigest },
  audio: { policyVersion, policyDigest, sampleRate: 48000, channels: 2,
    intendedSamples, decodedSamples, contributorUsageIds,
    sourceStreams: [{ usageId, assetId, streamIndex }],
    limiterLatencyCompensated, measuredOffsetSamples },
  output: { sha256, size, codec, container },
  toolchain: { ffmpegBuildDigest, ffprobeBuildDigest, captionEngineVersion }
}
```

`measuredOffsetSamples` 只有真实测量才填写，不能把配置 true 冒充通过。旧 report 不新增字段也合法。新交付可交叉核对 plan/source 集合；不能因追加报告字段去改已封包历史 manifest。现 delivery 的逐 Clip 依赖仍是保守固定输入范围，本片不要偷偷按 gain=0/mute 剔除已知用途限制。

## 8. 明确错误与必要验收

| 类别 | 建议错误 / 行为 |
| --- | --- |
| 已保存身份变化 | 409 render_plan_changed，丢弃“已核验”状态，保留未提交草稿；不自动新 POST |
| 未知计划/执行版本、曲线/转场/声道/时间基准不支持 | 422 render_plan_unsupported，列完整使用 ID 和原因；无部分合成成功 |
| 字节缺失/哈希/固定引用损坏 | 409 原件/身份错误，停止整个对应计划，不用占位替成 final |
| deadline、探测/缓存依赖临时失败 | 503 render_plan_unavailable；不生成任务或空贡献“成功” |
| 明确资源预算超限 | 413 render_plan_limit / render_preview_budget；指出适用预算 |
| 撤权/项目不可见 | 401/403/404，清当前媒体与敏感正文，未完成只读响应不得发布 |

必要测试不以纯 DTO 单测替代：

1. 同快照连续 GET 的计划/摘要一致，时间戳/URL 不参与摘要；跨方案、旧 revision、错 asset SHA/size、重复 ID、坏 rational 全拒绝；GET 0 domain changes。
2. real GET plan→POST expected digest→worker，用 440/880 两视频和图片遮挡证明独立音频；上/下层 mute、全 mute、locked、同 Take 多 Clip、gain .5/1/2/4；比对浏览器实际节目总线与真实导出解码音频。
3. rate .5/2、sourceIn、trim/split、前后空隙及 exact end；帧末向上取整静音尾部；limiter高幅/脉冲/尾部/编码 priming，明确采样同步与幅度容差。
4. probe去重、budget返回不能漏贡献，warm/cold缓存成本、撤权/换scope/取消后0残留发声、0业务写；大文件慢hash cancellation沿用真实Resolve测试。
5. GET后改gain/轨道静音/固定Take/任何参与revision，旧 POST409无row；相同renderID未知回执重读命中旧job；同ID另计划冲突。
6. 旧成功job/manifest字节不变、旧queued走v1；v2不能被旧worker消费；restart复用只有matchingplan/outputSHA，坏spool不能发布；原件全等。
7. 字幕/字体/非支持keyframes明确拒绝或只声明已验证子集；不能因声音通过就关闭整个 §6.4/PF13.2/PF14.5。

## 9. 建议最小文件归属

| 文件 | 作用 |
| --- | --- |
| 新 `backend/internal/domain/render_plan.go` + tests | typed v2 DTO、safe number/rational/strict解码、稳定摘要，不依赖客户端 |
| 新 `backend/internal/media/plan.go` / `probe.go` + tests | 唯一 compiler、typed实探测/有界memo/固定语义；与现 Probe 解耦legacy |
| 新 `backend/internal/media/render_plan.go` / `audio_plan.go` + tests | `RenderFromPlan` 与 `RenderAudioPlan` 共用同一音频 graph；旧 render.go 保留legacy |
| 新 `backend/internal/data/render_plan_basis.go` + PG tests | 授权一致快照+最终recheck、短事务接纳CAS/幂等；不在cmd/api散写多套规则 |
| `backend/cmd/api/media.go`、新 plan/proxy handler、`internal/httpapi/server.go`/OpenAPI/generated | GET plan、受限代理GET、版本2 POST/status；已存v1请求兼容 |
| `backend/internal/media/workflow.go`、`backend/cmd/worker/main.go` | v1/v2队列注册与分流、plan消费、spool proof、新report |
| 新前端 plan client/model、Timeline 独立声音控制器 | 仅消费服务端DTO/代理，权限和scope代次、准确暂停；由 Prompt/Root 分工，不在本只读任务编辑 |
| 独立真FFmpeg/HTTP/worker/browser验收脚本与证据 | 原件与计划摘要、实际录音/输出比较、0越权写和旧数据不变 |

Root 已裁定权威计划、服务器声音代理、同 builder/AAC192k/48k/stereo 编码、显式 Play POST 准备及 GET/DELETE interest 协议、v2独立队列、limiter latency=true、新无digest请求仍编译v2。Root 最终批准：固定25fps，ceil末帧补黑/静音；代理最长1小时，90s计算/120s未完ticket/128MiB文件，其余文档预算全部批准。全规格剩余曲线/转场/图形/嵌套/更多格式仍保留在需求中。


## 10. 实现补充与实测裁决（2026-09-22）

- DTO 已落为 `backend/internal/domain/render_plan.go`，空集合一律 `[]`；没有字幕来源时 `sourceAnchor` 是空对象。PNG/JPEG 的实际图像探测可同时返回 `image` 和 video stream；其 durationPTS 可为 0，不推断声音。含方向矩阵、非零流起点、APNG/GIF/SVG、非 mono/stereo 声道暂明确 `render_plan_unsupported`，未忽略后继续。
- 恒等 `playbackRate=1/1` 在计划中仍记录数学恒等 stage；实际共用 filter builder 使用 `anull`。真实 FFmpeg 证明 `atempo=1` 的 WSOLA 会把稀疏脉冲提前/拆峰，故不能把该滤镜当作逐样本恒等。`latency=true` 单独测量保持脉冲原位置；修正后代理与成片脉冲均回到实际输入样本。
- 缓存对全部留存 ticket 另设 1024 上限，避免快速取消绕过活跃 interest 上限。磁盘核查包含进程重启遗留字节和在途预留，按受限自有根清理；计算中额外预留 8 MiB 工作文件。已准备的其他 caller 不受单个 DELETE 影响。取消/过期之后同 requestId 仍读取原身份，不能自动复活。
- 末次 ticket lookup 再检查真实到期时间；真实 PostgreSQL 锁等待跨过 expiry 的测试返回 not_found，而非 ready。Range/条件处理只能发生在权限、当前计划、票据有效期、完整代理 SHA 核验之后。
- 真实音频结果详见 `evidence/plan-audio-parity-real-20260922/README.md`。13 组代理/最终输出音轨 PCM 与 AAC 包字节一致；增益最大偏差 0.05555 dB；修复后受测脉冲偏差 0 样本。AAC 真实编码延迟 1024 样本、实际 padding 单独记录。浏览器音响、设备延迟、整个视觉渲染一致性不属于此项声学通过。

- 最终轨道裁决：只有 video/image 轨产生 Visual；audio/dialogue/music/sfx 轨中的视频只贡献其真实音轨。未消费的视频流长度不限制声音范围；声音仍由实际首个音频流长度严格核对。所有含音频的原件，包括被遮挡 video/image 轨，仍独立贡献声音。旧 job 的 legacy 渲染保留原行为。
- v2 字幕必须处于 ceil 后节目范围内；越界返回具体 captionId、startTick/endTick、outputDurationTick 和 timebase，不裁切原字幕或隐式延长作品。

- v4 发布守卫：同 exportID 的重叠 activity 使用不同随机 attempt 目录；完整 report 只指向本次不可覆盖产物，恢复时仅读取完整 SHA/size/plan/profile 一致的历史产物。既有 media_exports.report 在 running 时暂存 executionAttempt；asset.import 的内部证明在项目锁及当前成员锁内、同事务核验当前 attempt/state/scope/实际 Asset SHA/size，素材与正式 succeeded/report 原子提交。旧 attempt 整笔拒绝；稳定命令回放也走该守卫。无新 schema、无长时间渲染事务、无进程内互斥假设。
