# 连续使用的资源测量方案

依据主规格 §20.2：连续 30 分钟浏览、拖动与预览，记录堆、纹理和解码器峰值；当前测量器先执行 3 分钟通路验证，不把它当作 30 分钟验收。

## 可复跑的只读脚本

`node scripts/measure-canvas-sustained.mjs --minutes=3` 在 8089 对明确允许的已归档合成 1000 对象项目运行。`--minutes=30` 留给排定的独立窗口，当前尚未执行。通过真实大纲搜索/点击跨位置，再用真实缩放控件与鼠标平移，打开已有素材版本和大图预览并关闭。只允许 GET/HEAD 和短期 presence 心跳；其他页面 API 写请求会阻止并使结果不能通过。开始、结束读取同一项目完整 snapshot 的 SHA256 必须一致。

每秒保存原始 `samples.ndjson`，每分钟保存摘要与实际截图，操作轨迹写 `actions.ndjson`。记录操作系统、CPU、RAM、Chrome、CDP SystemInfo 的 GPU 信息以及页面实际加载的 JavaScript 文件和 SHA256。没有强制 GC；记录的是采样观察峰值，无法捕获所有采样间尖峰。脚本独立副本与 SHA 同时保存，后续比较须使用相同版本和操作流程。

## 指标与范围

| 指标 | 取得方式 | 解释限制 |
| --- | --- | --- |
| JS 堆、embedder heap、backing storage | CDP `Runtime.getHeapUsage`，辅以 `Performance.getMetrics` | 只覆盖当前 renderer target 可报告的内存；不是浏览器或系统总内存。 |
| DOM 节点、文档、事件监听器 | CDP `Memory.getDOMCounters`；另数当前挂载 DOM | CDP DOM 包含分离节点，增多可能等待 GC；不凭短跑的两点差值判定泄漏。 |
| 图片数量、解码尺寸与唯一 URL | 实际 HTMLImageElement 的完成状态和 naturalWidth/Height | 像素和是观察到的元素尺寸，不是浏览器实际解码缓存或 GPU 纹理字节。 |
| 媒体状态与丢帧 | HTMLMediaElement / getVideoPlaybackQuality、CDP Media 事件 | 当前夹具没有视频/声音；player 观察数不等于当前活动解码器数。 |
| GPU 纹理实际峰值 | 未取得 | SystemInfo 能描述设备，不提供此页面精确纹理字节；明确保持未覆盖。 |

CDP 指标依照官方 [Performance](https://chromedevtools.github.io/devtools-protocol/tot/Performance/)、[Memory](https://chromedevtools.github.io/devtools-protocol/tot/Memory/) 和 [Media](https://chromedevtools.github.io/devtools-protocol/tot/Media/) 协议。该脚本不修改产品与资源配置，不开放新的接口或特权。

## 当前夹具与后续重媒体方案

当前已归档夹具含 1000 个摆放、3000 条普通关系、200 个 Take，共用一份 32×20、117B 合成 PNG。它适合检查对象/React组件/预览反复挂载后的增长，**不能证明 200 份图片或视频解码的持续资源预算**。只读限制也意味着没有持久化的节点拖动；画布拖动仅为视口平移。脚本沿用默认选中邻接关系显示，3000 是数据中的关系量，不是同时显示的关系路径数。

下一阶段建议创建独立、名称显式为合成测试的 1000 对象工程包，在合法 import/asset 通道登记 **200 份不同 SHA 的 1280×720 PNG**。图中绘制醒目“合成性能测试”和序号，像素内容由确定性生成器得到，不使用用户作品或模型。先核对每份实际解码与总字节，再分两批比较同尺寸/不同内容下重复预览的缓存增长。为此另用经过确认的fixture manifest扩展脚本允许列表；按稳定遍历覆盖全部200个媒体身份后再循环，不能只反复查看五个位置便宣称200原件均受测。每次测试拥有独立项目，结束归档；保留 fixture manifest 和原件 SHA，不修改当前示例项目。

视频应另建小规模明确标记的 FFmpeg 合成片段（例如 12 份 6 秒 720p、固定帧率 H.264），逐一记录 ffprobe/解码验证并通过同一文件通道导入。按实际播放器策略逐次播放、关闭和跨位置切换，采集每个 player 事件与 frame counters。它用于验证当前策略的同时播放上限、关闭后资源释放迹象和错误恢复，不能把创建 200 个 Take 当作 200 个并发解码器。精确纹理/解码器峰值仍需追加可归属到 renderer/GPU 的平台诊断，拿不到就明确保留未验。

后续已经创建独立 192 图 + 8 视频夹具，并完成新版 8089 的 30 分钟运行；方案和结果另见 [200 原件持续测量](canvas-sustained-media.md)。本文件保留原单微型图 smoke 的历史范围。

## 2026-09-21 三分钟 smoke 结果

首轮只运行 11 秒便因测量脚本使用旧的 `.take-compare` 类名停止；实际素材版本工作面已打开，修正为 `.take-compare-workspace` 后复跑。失败记录保留，项目完整快照 SHA 仍一致，不当作产品故障或完整测量。

有效运行 [sustained-2026-09-21T02-38-59-714Z](../evidence/performance/sustained-2026-09-21T02-38-59-714Z/README.md) 完成 **186.27 秒、26 轮、186 份采样**。每轮均实际定位、缩放、鼠标平移、打开同一采用 Take 的大图并关闭。它访问五个明确不同画布位置，各位置复用相同的一个 PNG。

- JS used heap 采样峰值 88.00 MiB，embedder heap 159.00 MiB，backing storage 2.30 MiB；CDP DOM 峰值 41,495，监听器峰值 14,838。
- 前三段固定 60 秒窗口的 JS 堆最低值分别 20.97、22.58、20.65 MiB；DOM / 监听器均发生回落。只证明这段 workload 内能观察到回收，不能证明完整 30 分钟没有无界增长。
- 采样间隔最大 1,015.8 ms；采集自身中位 4.15 ms、最大 52.87 ms。每分钟截图也带来诊断开销，不能把本次数据当纯应用耗时。
- Media 域可用但没有 player 事件或媒体元素，符合 PNG-only 夹具；解码器/GPU纹理峰值未覆盖。
- 页面错误、领域写请求和采集错误均为 0；观察到 462 次既有 presence 临时请求。初末 snapshot SHA256 一致，JS 五个实际响应原文件/哈希及测量脚本哈希已离线复核。

复核命令为 `node scripts/analyze-canvas-sustained.mjs sustained-2026-09-21T02-38-59-714Z`。`analysis.json` 使用 `[0,60)、[60,120)、[120,180)` 固定时间窗口；在线 minute JSON 在跨越分钟的采样完成后生成，包含该边界采样，因此最低值或样本数可略不同。超过 180 秒的最后一轮操作仍包含在全程峰值和完整原始记录内。
