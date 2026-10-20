# 单 MP4 节目预览客户端

## 范围和事实

本轮新增五个独立产品模块。节目使用 `/render-preview/program` 的 `kind=program`、`rendition=program-mp4-original-v1`，播放同一固定 RenderPlan 生成、已烧录字幕的完整 MP4。浏览器只创建一个原生 video；该元素同时输出画面和文件内的节目声音。没有 AudioContext、第二音频元素、逐 Clip 增益、HTML 字幕叠加或播放中的跨元素时间纠偏。

原双元素 v5/v6 的真实浏览器失败保留在 `evidence/timeline-playback-ui-20260923/`；输出时钟诊断保留在 `evidence/program-av-output-clock-diagnosis-20260923/`。这次独立模块测试通过不覆盖或改写那些失败，也不是实际浏览器音画、扬声器输出或设备精度的通过证明。

## 模块及接线

- `programPreviewModel.ts` 对 Go `domain/program_preview.go` 的全部字段做严格检查。scope、固定计划版本/摘要、请求/票据、独立路由、真实文件身份和输出尺寸/帧/样本/编码必须相符。旧 audio 回执不能代替 program 回执。
- `programPreviewClient.ts` 仅显式 `prepare` 发送一次 POST；读取和取消分别使用原 request/ticket 的 GET/DELETE。独立请求不自动重试。所有 await 由调用者的单向 generation/scope guard 保护。
- `programPreviewIntent.ts` 为 actor/workspace/project/branch/kind/rendition 使用独立 Web Lock 和本机记录。争用者读取原身份；未知结果只核验原请求。损坏记录保留；确定未派发的取消只删除本调用身份。
- `ProgramPreviewController.ts` 导出 controller、media/environment 类型和 `createBrowserProgramPreviewEnvironment(host)`。公开 `subscribe/getSnapshot/attachPlan/requestPlay/pause/seek/recover/invalidate/dispose`。controller 不接受 owner/editor 限制；是否可读由服务端、当前 scope 和页面授权决定，归档/viewer 不被客户端误禁。
- `programPreviewLegacy.ts` 读取旧 audio 本机记录并 GET 原请求。所有结果都保留旧记录，不自动 prepare、cancel、clear、迁移或续播。它与新 program 的明确播放独立。

snapshot 包含 `state/currentTime/duration/planDigest/requestId/ticketId/message/expiresAt/hasMedia`。`hasMedia` 仅在真实 metadata 尺寸、时长和暂停定位核对后为 true。只有回执 ready 而未加载文件时仍为 false，页面应显示占位。普通暂停保留已经解码、仍有效的静音画面；失效、离页、版本变化或票据过期销毁资源。

`ready-paused` 可能是原请求只读恢复完成，不能据此宣称已有可见画面。UI 必须结合 `hasMedia`。native controls 不启用，页面使用一个节目 transport。原件/弹窗播放意图与离页应调用 pause 或 invalidate；Root 的 hook 负责导航、可见性、离线和当前 snapshot 的连接。

## 生命周期与边界

明确 Play 后先固定并持久保存 requestId，再发送 prepare。准备最多等待 120 秒。ready 后只读重核原 ticket，核对完整回执，再加载 MP4 metadata 和用户选定的节目位置。一个持续 20 秒期限覆盖 metadata、定位和唯一一次 `video.play()`。

首次 starting 期间的 waiting/stalled 仍由同一原生元素和原 play Promise 等待，期限不重置，不增加第二次 play；播放已开始后的 waiting/stalled/seeking 立即静音暂停，需要再次明确操作。HTML video 原生缓冲同时涉及其声音和画面，不用旧双元素的同步假设。播放进度来自唯一 video.currentTime，没有独立递增时钟。

暂停使旧 Promise 失效，立即 mute/pause 精确元素。保留帧还安装原生 play 拦截，阻止绕过下一次明确 Play。已过期或 seeking/readyState 不足的帧不保留。下次 Play 总是 GET 重核，然后重新准备自己的元素。旧 Promise、旧元素事件和旧取消回执不能操作新元素。

直接媒体读取失败后先移除视频，再最多自动做一次原 ticket GET，期限 20 秒。401/403/404 或版本失效清除保护内容；GET200 仍显示媒体失败，不重挂、不循环请求。主动 recover 同样有 20 秒期限，超时保留原请求身份。旧 audio 的只读核验也有 20 秒期限。

metadata 的 duration 只作为解码检查。允许服务端声明的尾部 AAC padding 和 2ms 容器表示精度；不能少于节目长度 2ms。它不替代 SHA/服务端实际编码结果，也不证明物理屏幕/声卡同步。

## 验证

`evidence/program-preview-modules-20260923/final-tests/`：95/95 单元测试、0 跳过，studio TypeScript 检查 exit 0；本轮 11 个源文件执行前后 SHA 相等。包含严格 DTO、真实 API wrapper 的 HTTP/晚401 guard、跨 tab claim、GET-only legacy、未知回执、取消与 late Promise、暂停保留帧、metadata/codec/seek/play 超时、单个缓冲时钟、权限清理、过期和媒体失败有界核验。

这些测试使用受控 EventTarget/HTTP doubles，不启动浏览器、不访问业务 API、不创建项目、不调用模型。完整页面接线和真实浏览器验收由 Root 后续完成。

最终权限增补版本为 `final-tests-v2/` 的 98/98 PASS、tsc exit0，见同目录 `frozen-files-v2.json`。新增三项回归明确：重播GET或主动recover遇通用项目404时清计划和画面；仅确切 `render_preview_not_found` 可以保留已核对计划，且必须下一次明确Play才创建新请求。旧95项与v1清单作为历史证据保留。

## v3 恢复与暂停画面收尾

Root裁决后，`checking` 表示原GET正在执行，重复核验不另发请求；`awaiting` 表示GET证实服务器仍在准备而本地已经停止执行。awaiting只提供下一次明确GET，不自动poll，也不允许另发Play/POST。真正用户Play发起的 `preparing` 仍执行原有限轮询/取消流程。Timeline初次定位须跳过unknown/checking/awaiting，不能用自动seek取消刚恢复的原身份。

暂停保留的video同时监听严格原entry身份的error。若用户暂停后定位导致Range或解码失败，立即清除旧画面、显示failed，再做同一20秒有界原ticket GET；旧entry错误不能打断新播放。GET200也不自动重挂/播放，通用404撤销计划。

最终 `final-tests-v3/` 为125/125 PASS（102模块+23 hook集成），tsc7.0.2 exit0、12源前后SHA一致。最终清单 `frozen-files-v3.json` 包含5产品和7测试/fixture。新的hook集成测试使用正式 `useTimelineProgram.integration.test.ts`；原双元素hook测试由Root先保留到DEV legacy目录，再替换主文件。测试仍不是真实React DOM/浏览器证据。
