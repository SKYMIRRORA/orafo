# R-1021-15 时间线 0–4 增益预览窄修

更新：2026-10-26 01:00 America/Los_Angeles。来源为用户“继续、全权处理”同目标下，总交接第 11 项的 root 分工摘要；不是新增模型、采用或导出授权。

## 范围与接入

- 独立树 `C:/Users/qianye/.codex/worktrees/unfinished-timeline-audio/orafo`，分支 `codex/timeline-audio-preview-20261026`，基线 `211864ada1bcba59a8936eb841b6970f2b79065f`。原共享树、R12 合并和用户数据均未操作。
- 普通 Workbench 原 FilmTimeline 的音量 UI 允许 0–4，旧 SyncedMedia 将叠加静音/淡入淡出的结果写入 HTMLMediaElement.volume 时截到 1。本批只改预览；片段原值、时间基、命令、保存/CAS、FFmpeg 导出图和冻结协议没有改变。
- 新 `timeline-audio-preview.ts` 每个时间线持有一个 AudioContext，媒体元素经独立 GainNode 混入同一个 master。只在该时间线自己的播放点击/快捷入口请求 resume；不设置宿主全局音频权限。
- 来源白名单只包含本源 blob 和精确同源 `/api/v1/assets/{UUID}/file`（不接受 query/hash/凭据）。当前 assetFile 直接 ServeContent，不重定向。外域、任意同源路径等继续原生播放，不新增 crossOrigin/fetch，不将不具备 CORS 许可的媒体接入必然静音的 Web Audio 源。
- 不可放大的来源或浏览器保持原生 0–1 预览；原值大于 1 时显示明确限制，导出仍使用原增益。支持的来源首次播放前提示“点击播放后启用0–4”，不提前声称来源不支持。
- 原淡入淡出、轨道静音、sourceIn、速度与定位仍用于每帧 effective gain/time。超出既有受检时基/增益范围会停止并说明，不改写片段凑通过。
- Workbench 仅向 FilmTimeline 传既有 lifetimeSignal/current-owner 检查；原 scope key 和暂停隐藏边界保持。没有新增 API、迁移、模型或后端服务。

## 生命周期合同

同一媒体 DOM 用 WeakMap 缓存源节点；register 的独立 lease 防旧 cleanup/播放 promise 干扰新拥有者。旧 promise 成功或失败都须核该元素的当前 lease、播放代际、时间线当前范围。失败过的源创建不在同一元素上重试。

StrictMode/Activity 的 effect cleanup 先暂停、断开和 suspend；DOM 仍 connected 时保留 context/source 缓存。cleanup 的微任务只有在该代际仍退休、DOM 已移除且无新 bind 时才关闭 context。真正卸载关闭旧 context，重新挂载的真实新 DOM 可创建新 context。owner abort 会暂停且禁止旧界面重新启动。没有关闭 context 后在同一个元素上重建源。

## 实际验证与边界

测试为实际 FilmTimeline 组件的自有静态页面，不是共享主台或真实用户工程。固定 Headless Edge 156.0.0.0、React 19.2.6；5324 只服务冻结前端，5325 只服务本次合成 WAV 且不带 ACAO。没有 API/worker/PG/模型；所有用例断言 pageerror 为 0、非 GET/HEAD 网络请求为 0。没有据此宣称数据库余额/业务表摘要或主观听感已验。

| 验证 | 实际结果 |
| --- | --- |
| 修改前实际波形红例 | 1/2/4 的 RMS 分别 0.0035376252 / 0.0035379967 / 0.0035381690，基本等幅，1 个真实失败保留 |
| 最终 WAV 1/2/4 | RMS 0.0035376252 / 0.0070752504 / 0.0141532670，约 1:2:4；HTML volume 保持 1，真实增益来自 GainNode |
| 最终真实合成 MP4 音轨 | 原始/4 倍真实图输出约 4 倍；所有同元素 source 创建次数均 1，已移除的旧元素源已断开，同时间线一个 context |
| 静音/淡入淡出/定位/两轨 | 静音 RMS <0.00001；双不同频率低幅音混合约 sqrt(2) 倍；2.5s 淡入和17.5s 淡出幅度与原公式窗口一致，实际媒体 currentTime 同步 |
| 原始与替换 DOM 的身份 | Activity 的标记 DOM 显示后仍同一个、源计数不增；真正卸载旧 context=closed，重开新 DOM 新 context=running；URL/scope 切换旧源断开 |
| 生产组件包 App | 15/15 PASS，16.788628s，0 skip/retry/flaky/unexpected；含 1280、390、320 的正常放大与外域受限操作、旧 play resolve/reject、旧 resume、owner abort、浏览器能力失败 |
| 开发组件包 StrictMode | 1/1 PASS，3.055076s；独立记录 mounts=2/cleanups=1，证明确实发生开发 replay；同 DOM Activity 和实际卸载均通过 |
| 纯回归 | 10 文件105例 PASS，其中新增音频9例；含旧 timeline、草稿、命令 journal/recovery、film-export/entry、replace-take/caption |
| 标准构建 | `npm run build` 实际 exit0，含 tsc，2748模块；已有大 chunk 警告保留 |

初始生命周期批 9/11、第二批10/11、首个15例批14/15与所有 trace/日志保留。视频的初始夹具留位不足曾令预览覆盖夹具按钮，已仅调整夹具留位；另初期断言“整个会话总源数永远为1”未区分真实新 DOM。最终强判据是同一 DOM 源恰一次、旧 DOM 的源确已断开、Activity 明确同 DOM 不增源和同时间线只一个 context，不丢弃异常样本冒充旧批全绿。最终视频可观察到两个不同的初始 DOM，当前只有一个 connected，两个源分别只创建一次。

幅度测量：合成 48kHz/480Hz、低峰值0.005 的 WAV；MP4 为黑帧和同量级正弦 AAC。测试在实际 master→destination 并联 AnalyserNode/零增益支路，保留原 destination 连接；每档等待100ms，8个RAF取2048样本 RMS 中位数。旧包无产品 context，红例用测试专属 tap 观测旧 HTML 音量路径（legacyTap=true）；新包严格要求产品图且 legacyTap=false。这里只证明图内技术幅度，不能代替设备实际响度、削波/响度标准、用户原片同步质量或主观试听。外域不绕浏览器安全界线采样，只验原生播放进度、volume=1、无 crossOrigin/MediaElementSource 且明确提示，不能声称外域也具备 4 倍。

## 可复跑入口与本机原件

```powershell
# 全部路径在上面的独立树运行；只静态前端，无 API/worker。
$env:ORAFO_TIMELINE_AUDIO_BUILD = Join-Path (Get-Location) '.local/timeline-audio/replay-dist'
node node_modules/vite/bin/vite.js build -c e2e/timeline-audio.vite.config.ts

# 固定本机 FFmpeg9.0.2，仅生成自己的低幅测试 MP4，不读取用户素材。
& 'C:/Users/qianye/.workbuddy/binaries/ffmpeg/ffmpeg-9.0.2-essentials_build/bin/ffmpeg.exe' -hide_banner -loglevel error -f lavfi -i 'color=c=black:s=64x64:r=10:d=25' -f lavfi -i 'sine=frequency=480:sample_rate=48000:duration=25' -af 'volume=0.04' -c:v libx264 -pix_fmt yuv420p -c:a aac -b:a 96k -shortest -y .local/timeline-audio/replay-low.mp4
$env:ORAFO_TIMELINE_AUDIO_DIST = $env:ORAFO_TIMELINE_AUDIO_BUILD
$env:ORAFO_TIMELINE_AUDIO_EVIDENCE = Join-Path (Get-Location) '.local/timeline-audio/replay-app'
$env:ORAFO_TIMELINE_AUDIO_VIDEO = (Resolve-Path .local/timeline-audio/replay-low.mp4).Path
node node_modules/@playwright/test/cli.js test -c e2e/timeline-audio.config.ts

# StrictMode 真 replay 必须另外以 NODE_ENV=development 构建到另一个目录；
# 运行同 config -g 'StrictMode Activity'，设 ORAFO_TIMELINE_AUDIO_STRICT_REPLAY=1。
```

固定证据根 `.local/timeline-audio/`：

- `before-dist`/`red`：修改前冻结包、失败原件；`lifecycle*`、`video-diagnostic`、`diagnostic`、`final-app`、`sealed-app` 等探索失败/阶段绿不删除。早期相对 outDir 误放的自有构建原字节保存在 `relative-output-first`，不作为最终包。
- `final2-dist`/`final2-app`：最终生产组件3文件包/15例全部结果与 WAV/MP4/fade JSON、三宽截图。results.json SHA256 `a73f9cdf65b8f2ba68b0da01415d91b4f7d4097dc007c394da79eac733e2b814`。
- `strict-final2-dist`/`strict-final2`：最终开发包及真 replay JSON，results SHA256 `12c32dbc2a8b797dc065ad5970ba473b4a8c8ff232b0dcff74be265d10c57c35`。
- `standard-final2-build.log`、`related-final2-unit.log`；标准完整 App 201 文件在本树 `web/dist`。本批不是该完整 App 的全页媒体验收。
- `final-manifest.json`：原始字节 SHA256 清单，含3生产源、测试、旧/新组件包及标准201文件包；清单 SHA256 `d5f6c1bfa0069d13b73c200d087cf11056c1d57c53a48295d7bd6dc43b366b57`。`final-receipt.json` 汇总真实报告/波形，原件不提交。

生产源 raw SHA256：

| 路径 | SHA256 |
| --- | --- |
| `web/lib/orafo/timeline-audio-preview.ts` | `b45e4f89bc71d8ec5c5067d5692d80b4a8ef695273a552b5a99f5ce3efe25d35` |
| `web/components/timeline/film-timeline.tsx` | `dda98c7c95b49b8c445142ec8caf99b04c4cbfa2d6d44a86c3c0fab11aae03bc` |
| `web/components/workbench.tsx` | `74aaa304687ef68369568dfdc54ad380c4fdbf0d6d66448c51feee49d15d66ea` |

## 依据与交付

[HTML media规范](https://html.spec.whatwg.org/dev/media.html)规定原生 volume 的0–1范围；[Web Audio 1.0](https://www.w3.org/TR/webaudio-1.0/)说明媒体元素路由、GainNode 和跨域源的静音安全限制。[React Activity文档](https://react.dev/reference/react/Activity)说明隐藏会清理 effects 但保留 DOM/state；本批没有只凭当前文档推断安装版本，另用实际19.2.6开发包 replay/Activity 实验验证。

只显式提交三生产路径、音频单元、静态夹具/spec/config 和本交接。root 统一 cherry-pick/整合/中央台账与主线推送，本分支无上游、不单独推共享分支。5324/5325均已结束；不留下常驻服务。未宣称整项第11组、主台部署、真实原片音量与同步、商业成片听感、智能剪辑/帧准确/重采样或新导出协议完成；这些仍按原交接分别验收。

## 2026-10-26 合后复核与隐藏卸载补修

本轮独立sync-completion树审阅集成363b9078后，补真实Activity隐藏→直接卸载反例：audio DOM已移除而context仍suspended，首红保留。退休阶段观察DOM移除，重bind立即取消观察，真正移除关闭context并释放observer。旧late-play固定总source2断言出现15/16红，改核每DOM一次、当前live1、退休source断开及context代次；旧失败未抹。

最终10文件106单元、整仓tsc及标准Vite2748模块退出0；生产组件16/16 UI（16773.816ms），开发真实StrictMode/隐藏卸载2/2（4070.362ms）。新实测幅度1:2.00057:3.99927。结果分别.local/timeline-audio/integrated-final-app/results.json（SHA812d6541b88f369c015b33e023f297592e63d1202c421a4c54008c43d6dc80fa）、integrated-strict/results.json（SHA6bf82fc9803720255d4fc010aac0fbe8a2a60d1b66674e07b29a6903d04d3b9f）；原hidden-red/integrated-app与全部波形保留本机。外域仍明确原生0–1；未共享部署、未证明设备/原片听感或专业全视听一致。
