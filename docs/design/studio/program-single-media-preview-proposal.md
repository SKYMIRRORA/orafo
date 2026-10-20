# 同一固定计划的单媒体节目预览提案

2026-09-23。仅设计评估，未改产品、运行媒体计算、启动 worker、创建业务对象或发布。本提案不替代 Entity 正在进行的真实输出时钟诊断，不表示 Root 已批准实现。

## 1. 建议

**值得做一个有界原型：用已有 RenderFromPlan 为同一份固定 RenderPlan 生成完整 MP4，浏览器以一个可见 video 同时播放其画面和节目混音。** 字幕、黑场、叠加、图片与占位也由该计划的服务端渲染产生；浏览器不再用单独静音源视频追赶音频代理。

它能消除应用层两个独立 HTML 媒体元素的启动、seek、缓冲和时间读数耦合。它不能仅凭架构证明显示器与扬声器的物理零延迟，也不能据此把完整 §6.4 或未支持的转场/变换标为完成。

第一片建议同计划、同输出尺寸、同编码设置，不改变当前 90 秒、128 MiB 等预算；预算不够时明确失败。低清属于后继独立 rendition 合同，不能悄悄改 plan.output 或套用原 planDigest。若实测短片也普遍无法在预算内完成，应在原型阶段报告，不扩大 deadline 使其看起来通过。

## 2. 现有证据与官方依据

`evidence/timeline-playback-ui-20260923/v6-no-eager-seek.json` 记录同一同步调用段已发起双端播放，随后某次 DOM 采样 audio.currentTime=0.098667、video.currentTime=0.026172，差 0.072495 秒，现有控制器据此暂停。它证明当前实现停止和两个 DOM 读数不同；尚未证明用户实际听到的声音领先屏幕 72.495 毫秒。不能把连续工具读取、play Promise 完成或人为重设 currentTime 当作物理同步证据。

官方依据（本次实际核查）：

- HTML 标准把单个 video 的画面、关联音频与同一媒体播放位置关联，要求关联音频与该位置同步。由此推断单个复合资源可移除应用自行同步两元素的环节；标准不承诺某台设备的固定端到端误差。[WHATWG media](https://html.spec.whatwg.org/multipage/media.html#the-video-element)
- requestVideoFrameCallback 的 mediaTime 是提交画面的媒体 PTS；expectedDisplayTime 是预计展示时间。回调可能晚一个显示刷新周期，因此不能把回调执行时刻直接当像素物理出现时刻。[WICG 视频帧回调规范](https://wicg.github.io/video-rvfc/)
- getOutputTimestamp 提供音频上下文时间与 performance 时间的映射；上下文 currentTime 与输出时间之差不可靠地代表输出延迟。现有诊断应区分元素时间、音频渲染时间、输出时间和帧 PTS。[W3C Web Audio](https://www.w3.org/TR/webaudio/#dom-audiocontext-getoutputtimestamp)
- 已有 `+faststart` 将 MP4 索引前移，适用于生成完成后开始普通 HTTP/Range 播放；它不等于边生成边可安全播放的流式合同。[FFmpeg MOV/MP4](https://ffmpeg.org/ffmpeg-formats.html#mov_002c-mp4_002c-ismv)
- FFmpeg `-fs` 可能使实际文件略大于指定值，且被提前截断的输出不能当作完成。因此它只能是编码限制的一部分，不能单独证明严格磁盘上限或完整结果。[FFmpeg -fs](https://ffmpeg.org/ffmpeg.html#Main-options)

## 3. 与规格 §6.4 的对应

主文档 `ORAFO-完全重构开发命令.md:1057` 明确支持服务端代理渲染，并要求浏览器和导出消费同一版本计划。末段禁止用单个源 video 冒充完整时间线；本方案的 video 是**全节目合成输出**，源选择、混音、字幕等已经在服务端按固定计划执行，属于该条允许的代理路线。

| 要求 | 本片可承担 | 仍需独立完成/证明 |
| --- | --- | --- |
| 播放、暂停、拖动定位、时间码 | 同一资源时间轴，复用现有控件与原身份恢复 | 真实浏览器 seek、末帧、缓冲、键盘/触屏验收 |
| 音画同步 | 去掉双元素同步控制，音画同 MP4 | 带标记合成片的真实展示/声音证据，不能只比 DOM 数字 |
| 循环区间 | 一条资源可复用明确区间语义 | 当前未因本提案实现；循环接缝不能承诺采样级无缝 |
| 低清代理切换 | 单独 rendition 可扩展 | 当前同尺寸原型不算低清切换完成 |
| 同计划预览/导出 | 共享 RenderFromPlan 与同一计划身份 | 固定时间码画面、字幕和音频一致性实测 |
| 多轨变换、转场、透明度、音量曲线 | 当前计划已支持的能力真实合成 | v2 当前只支持其受限能力；未支持功能继续明确拒绝，不能伪装完成 |
| worker 固定修订导出、多种交付格式 | 与预览保持明确分离 | 真实 Temporal 导出及各格式自身验收仍必须完成 |

## 4. 复用链路与不能直接替换的一行代码

现有 `backend/internal/media/render_plan.go` 的 RenderAudioPlan 与 RenderFromPlan 已共用 renderV2、buildAudioGraph、audioEncoding。完整路径已有多画面叠加、黑场、静帧、字幕/固定字体、占位、H.264/AAC、帧数/尺寸核验和音频采样核验。**复用完整路径，不另写近似浏览器合成器。**

但 `PreviewManager.compute` 直接从 RenderAudioPlan 改成 RenderFromPlan 不足以安全完成：

1. 音频内层 deadline 是 90 秒，完整渲染内层是 45 分钟。外层现有 90 秒 context 必须覆盖原件复核、渲染、faststart、probe、PCM 测量和发布；不得将后台导出上限带进预览。
2. `renderV2` 的 128 MiB 结果检查只在 audioOnly 分支。完整 MP4 需要独立的预览执行预算，正式导出不能被误加相同小上限。
3. 缓存路径、URL、MIME、DTO、codec 检查、孤儿回收目前固定 `.m4a` / audio。仅换渲染器会遗留 MP4、错发 MIME 或误用音频旧票据。
4. 音频工作预留是 8 MiB；完整渲染会复制实际字体、生成 ASS/filter，不能假设字体和所有临时文件落在同一预留内。
5. 两种代理必须共用一个调度/磁盘预算域。另建两个各自“全局 2”的 manager 实际会放大到 4 个计算。

## 5. 命名、身份与 DTO 兼容

产品名称建议“节目预览”或“合成预览”，状态为“准备节目预览”。不称 AI 生成、已导出、已归档素材。技术路径建议增量新增：

```text
POST   /projects/{projectID}/render-preview/program/prepare
GET    /projects/{projectID}/render-preview/program/requests/{requestID}
DELETE /projects/{projectID}/render-preview/program/requests/{requestID}
GET    /projects/{projectID}/render-preview/program/tickets/{ticketID}
DELETE /projects/{projectID}/render-preview/program/tickets/{ticketID}
GET    /projects/{projectID}/render-preview/program/tickets/{ticketID}/file
```

请求仍固定 `{branchId, planDigest, requestId}`，服务器只接受已缓存且当前权限/修订仍有效的计划。第一片固定一种 `program-mp4-original-v1` rendition，不接受任意编码参数或服务端默认改变尺寸。

新增 `ProgramPreviewResponse`，保留 actor/workspace/project/branch、request/ticket、四态 preparing/ready/failed/cancelled、创建/到期时间、statusUrl、retryAfterMs、reason。计划证明字段复用现有结构和实际 planDigest，不把 AudioPreviewResponse 的 proxy 改成联合类型迫使旧客户端误读。

ready 的 proxy 明确提供：

- kind=program、container=mp4、MIME=video/mp4、videoCodec=h264、pixelFormat=yuv420p。
- 实际 SHA/bytes、同源 URL、width/height、25/1 帧率、frameCount、timebase/outputDurationTick、programZeroTick=0。
- audioCodec=aac-lc、192000 bit/s、48000 Hz、2 声道、intended samples、已测 encoder delay/padding。延迟信息用于核验，不能据此再偏移整个 video.currentTime。
- rendition ID/digest，绑定 renderer/toolchain/profile、完整计划摘要和实际编码参数；第一片输出尺寸等于 plan.output。
- 明确 `captions: burned-in`，字幕覆盖/字体来自计划；不再叠加另一套 HTML 字幕造成重影。
- 可检查的预算摘要/预算版本，区别当前“输入允许一小时”和“保证一小时代理可完成”。

旧 `/audio` 及 AudioPreviewResponse v1、旧 request journal 和未知回执保持原语义。新客户端使用带 kind/rendition 的新 journal 命名空间。旧 uncertain 只查原 `/audio/requests/ID`；不能将它改作 program 请求或自动重 POST。严格旧 RenderPlan parser 不宜突然收到新字段；第一片可保持现有计划 DTO 和保守 capabilities，不把 fullPreviewExportParity 改 true。新增能力由 program 端点自己的版本合同表达。

## 6. 预算与可行性边界

| 预算 | 建议首片保持的规则 |
| --- | --- |
| 输入计划 | 沿现有一小时、150 Clip、4 GiB source/probe 限制，完整编译或明确拒绝 |
| 准备 | 外层 90 秒包含全部工作；尚未完成的票据 120 秒 |
| 发布文件 | 实际完整 MP4 ≤128 MiB；不得切掉后半片或降音质满足上限 |
| 并发 | audio+program 合计每 API 进程最多 2 个、每 workspace 最多 1 个；共享者不重复计渲染 |
| 票据 | 活跃全局128/workspace32/actor16、保留身份1024；按现生命周期核算 |
| TTL | ready/终态15分钟；活动客户端也守过期，不因全部已缓冲就继续无限播放 |
| 磁盘 | 两种派生合计2 GiB预算，计已有孤儿、在途文件、mux临时和实际字体/ASS/filter；与原件隔离 |

这里的“全局”目前是一个 API 进程的 PreviewManager，不包括另一实例或 Temporal worker 的 CPU。不要写成跨主机全局配额。首片维持现部署单 API；多实例需要独立共享调度合同。

容量测算：192 kbps 音频一小时约82.4 MiB；128 MiB总上限留给视频的平均码率约106 kbps（还未扣容器开销）。因此不能同时承诺现有 H.264 CRF23画质、一小时、128 MiB全部成功。90秒能完成多长视频也取决于尺寸、层数、源解码和CPU，没有现成性能证据。首片对超限明确不可用，保留当前计划和用户输入，不自动回退双元素、不自动新建长时后台导出。

需新增预览专用执行策略，而非更改正式导出：固定编码器/profile不变，给进程明确时间和输出停止条件，结束后完整验证实际size/frames/duration/audio，再发布。`-fs`可能略超上限，必须作为提前停止手段并将不完整结果失败清理；若要声称在途磁盘严格2 GiB，需受限工作目录/文件系统配额等硬边界及峰值证据，不能把每隔一段时间stat或事后size检查称作硬上限。这是原型前需Root锁定的预算实现点。

不要把整片 MP4读入内存；保留streaming hash、文件Range和流式PCM计数。解码器内存/线程也需测：现有ffmpeg线程参数不等于所有输入解码的进程级CPU/RAM硬配额。

低清后继需独立显示“低清合成代理”，保留parentPlanDigest和精确renditionDigest。不能直接改p.Output再沿用原摘要。完整画面先按原布局合成再缩放最容易维持版式，但不必然节省合成成本；重新按小尺寸编译可能改变字号舍入/换行，必须单独做字幕和采样帧验证。第一片不强行同时解决它。

## 7. 生命周期、权限与本地产物撤销

复用当前 ticket/interest 模式。缓存键必须增加 kind/rendition/profile，不能让同plan的.m4a与.mp4互相命中。请求、状态、取消、每个Range/条件请求均绑定精确 actor/workspace/project/branch和当前计划修订；响应前再次核验，不能因为缓存命中跳过权限。原件 resolver 仍核每份源的SHA/size，包括被覆盖或静音的源。

瞬态播放沿现有读取权限判断：有权读取的viewer/只读位置会话不应仅因canEdit=false被拒绝，已归档项目仍按既有可读规则处理；这不授予任何业务提交或导出权限。新准备POST仍要CSRF和明确用户动作，但不申请编辑lease、不自动回放作品journal。

- 同一plan+rendition/profile可共用派生字节；不同用户有独立票据，任一用户撤销不能取消仍有合法interest的另一个用户。
- 最后一个interest取消/过期，停止自己的计算并清理未完成文件；ready内容允许按既有闲置/到期回收。失败与cancelled票据不复活。
- 权限/账号/项目方案/计划变更时，客户端立即pause、移除src、load并卸载旧媒体，单向generation拒绝晚回包。服务器每次新读/Range重检；已经送达浏览器/正在发送的字节不能承诺远程追回。
- 不注册Asset/Take、不写media_exports、不创建Run/Temporal工作流、不增加项目修订、不自动采用、不生成来源证明。仅本地派生缓存可能有文件写入，不能宣传为“绝对零写”。
- 使用固定自有cache根和随机文件名，hash/尺寸核验后才ready；新增MP4后孤儿回收必须精确匹配自有文件，不泛删目录或扫用户原件。路径/链接校验、工作目录上限和Windows已开文件删除失败都要保留重试清理记录。
- API重启使瞬态票据不可用，返回明确原身份not-found；客户端停止并要求用户再次明确播放，不自动POST、补任务或复用另一个plan。

## 8. 播放器与交互

使用一个DOM可见video、一个src、一次play Promise。第一片优先其原生音频输出，不为了沿用旧架构再把音频拆到另一个元素；volume=1、playbackRate=1，源gain/速度已在合成中应用。若为了测量或gate把video音频转入Web Audio，必须另测该输出路径的延迟，不能把经过它的证据当未接图的原生播放。

挂载不准备、不播放。明确Play先读/恢复同票据，核计划、metadata和实际解码；停放到期望节目位置，seeked+可用帧后才一次play。准备过久导致浏览器拒绝自动播放时保留ready-paused，让用户再次明确Play，不能循环重试。

暂停只停一个资源。拖动定位在暂停/静音准备状态设置其currentTime，展示同一节目时间码；播放中不做周期性currentTime纠偏，不再拿两个独立DOM时间差触发失败。缓冲/解码错误、真实权限失效仍即时停止并显示原因。末尾采用计划frameCount/outputDurationTick规则，不显示不存在的末后一帧。

选择Clip只影响编辑上下文，不切换正在使用的节目src。节目包含的图片、间隙、多层、音轨上的视频不再交给前端另选源；服务端画面已明确。字幕编辑仍保留正文控件，但节目画面只显示已保存计划中的烧录结果，未保存输入不能悄悄进预览。

现有已批工具条和输入控件可以复用；新增准备/超限/格式状态或质量切换控件必须按用户要求先设计图、自评、Root像素审后实现。此文不是UI图稿批准。

## 9. 具体修改面建议

| 文件/模块 | 最小职责 |
| --- | --- |
| 新 `backend/internal/domain/program_preview.go` | 独立program DTO、rendition和预算身份；复用精确计划证明 |
| `backend/internal/media/preview.go` +必要新 `preview_program.go`/`preview_budget.go` | 内部kind/策略、共用票据/并发/磁盘、mp4路径/回收；旧audio外部行为保持 |
| `backend/internal/media/render_plan.go` | 增量预览执行policy/预算包装，仍调用完整renderV2；正式RenderFromPlan语义保持 |
| `backend/internal/media/plan_service.go` | 共用调度生命周期，Close停止自己的预览；不新增general worker |
| `backend/internal/httpapi/render_plan.go`/`render_plan_openapi.go` | 新program端点、video/mp4、实际Range/条件读取；严格query/body错误处理 |
| `backend/openapi.json`、`backend/generated/api.d.ts` | 从最终合同生成并核对；此提案不生成文件 |
| 新 `studio/src/programPreviewModel.ts`/`programPreviewClient.ts`/`programPreviewIntent.ts` | 严格program格式、独立身份恢复；提取共享小内核可选，不机械复制后漂移 |
| 新 `ProgramPreviewController.ts`/`TimelineProgramPreview.tsx` | 单媒体生命周期与可见播放器；沿用scope epoch和未知回执保护 |
| `useTimelineProgram.ts`、`Timeline.tsx` | 新策略的窄接线，播放中不再同时挂旧源画面和audio代理；已保存编辑/冲突逻辑不扩改 |
| 既有纯音频模块 | 保留旧API与未知回执核验；不能用本次替换顺便删除既有恢复路径 |

第一片预计中等改动，不是一个播放顺序补丁。数据库不需新表/迁移；不需改export workflow或已冻结job来试活。使用独立候选/显式overlay，当前失败v5/v6记录保持。

## 10. 必需新增的真实验收

1. **同计划合成**：真实公共API/PG创建明确合成fixture，至少两层视频、图片、黑场、音轨视频、固定旧Take、源入出点、变速、gain/mute及带固定字体字幕。只准备瞬态program proxy，证明Asset/Take/Run/media_exports/项目修订没有新增。
2. **媒体一致性**：同计划完整导出与program proxy实际ffprobe尺寸、25fps帧数、节目长度、音轨、样本/priming/padding；固定时间码对照帧像素/字幕与解码音频。禁止只比总时长或截图轮播。共享编码不代表不同平台文件SHA天然相同，记录工具链后按实际结果定论。
3. **浏览器单时钟**：Root真实CUA连续播放短片全程、跨Clip/图/黑场/字幕边界，暂停、明确seek、回首/末帧；实际DOM只有一个节目音画资源，零后台隐藏audio。用带flash/click标记的真实媒体及rVFC/PTS/输出诊断说明测量范围；只读currentTime不能单独证明硬件同步。
4. **权限与竞态**：等待准备/metadata/play期间关闭、撤权、A→B→A、迟到401/200；ready全部缓冲后撤权/到期仍停；Range、If-None-Match、同计划跨用户票据、取消最后/非最后interest、旧unknown只GET。不得依赖模拟DOM通过而跳过实际API。
5. **预算**：audio+program合计2/每workspace1、128MiB完整结果边界、超90秒覆盖后处理、2GiB已有/孤儿/在途/字体、256工作条目、取消进程退出、失败不发布截断MP4、磁盘压力不碰原件。真实记录CPU/RAM/峰值disk和清理，不把limit常量当证明。
6. **浏览器/控件**：桌面+390/320，所有真实按钮≥44px、无横溢出；不支持codec/被阻play/离线/503明确状态，键盘focus与原草稿保持；未实现低清/循环不画假入口。
7. **部署兼容**：旧audio未决身份可原路GET，旧页面更新不自动新POST；新program DTO不能被旧parser当音频；API重启后原ticket404不触发补发。正式Linux镜像的FFmpeg/profile及真实CUA须单独验收。

## 11. 下一步决策

建议 Root 先完成 Entity 的输出时钟诊断，再决定是否授权单MP4原型。即便当前双元素差异部分来自时钟报告方式，单MP4仍有减少交接状态和统一字幕/叠加的价值；是否值得代价由短片准备耗时、预算命中率及真实播放证据决定。

若批准，先锁定program DTO/共享预算/同尺寸身份和清理策略，再做后端短合成片原型；真实帧/声音与生命周期通过后，才设计并接入正式播放器。不能通过放大40ms阈值、播放中seek、削减可见画面或篡改证据让旧方案通过，也不能把尚未实现的低清、循环和全规格兼容一并宣布完成。
