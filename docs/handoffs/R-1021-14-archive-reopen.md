# R14/R15 完整工程包回开交接

2026-10-21，America/Los_Angeles。用户在首批真实接线及`793e4b27`验收补丁后明确“继续”；本记录只覆盖后续ZIP回开及字幕镜像兼容，不重写旧整链/媒体证据。

## 范围与协作

专属树`C:/Users/qianye/.codex/worktrees/creation-process-implementation/orafo`，`codex/creation-process-implementation`，开始头`793e4b277b949d86c2a10f52c9a20698a9e8f977`。开始fetch后本地干净；origin/master仍`85e4d38f`，唯一集成人正在整合并行批次，本任务不自行合master，不碰原共享树MERGE_HEAD/index或共享服务。

主代理负责新ZIP服务/helper及Page/Workbench/CanvasProjectBar接线；design_review负责Dialog/样式与真实handler共用入口；audit_flow_editing负责固定ZIP跨空工作室真实回读和浏览器独立API；research_videos负责import.go字幕镜像兼容及新真实HTTP回归。archive.go/data helper不再改，保R12情绪单点。全局六账/Wolf/生成投影交“补全全能创作电影技巧”`01a15f35-f658-7be1-84d6-5c38f2f7acc8`串行消费本轮增量。

## 产品行为

[实施说明](../design/2026-10-21-creation-process/archive-reopen.md)为现行具体合同。普通ZIP上传必须明确确认；metadata先保存再POST，unknown只核原操作，不自动换身份。成功后显式打开；打开失败不重导，完成关闭只刷新列表，动态保留读取期间新加载/编辑的同步实例与Production。原JSON草稿另留并区分命名，持久化前剥离三项一次执行标记。含待复核字幕的合法工程可回开，仍不能正式导出字幕。

## 当前实际验证

- 前端ZIP helper/入口/渲染3文件19项专项及最终全Web150文件2218项通过、原2文件3项条件跳过、0失败；类型和生产构建通过。最终独立只读审查通过。命令在web：`node ../node_modules/vitest/vitest.mjs run --reporter=dot`、`node ../node_modules/typescript/bin/tsc --noEmit`、`node ../node_modules/vite/bin/vite.js build --logLevel error`。
- 最终正常Go编译（未禁vet）联合回归7顶层/11子例真实PG+ffprobe HTTP全部PASS/exit0/0skip，最终日志本机`.local/creation-process-verification/fixed-zip-reopen-primary-combined.log`。其中8个字幕篡改拒绝例；WAV为本轮合成PCM，转录为合法锚点夹具，不是ASR。
- 固定ZIP实际两个空schema/不同媒体root；源后改不影响固定包，新工作室身份/PNG hash与206/Take/四段时间线/编辑回读/原key幂等及Run0。最终测试更新模板原主script并断言仅一个script；先前`fixed-zip-reopen-regression.log`及`unreviewed-import-final.log`只保留历史，不代替最终联合日志。
- 实际UI（本轮Vite5198/API8896，非共享）：空列表导入ZIP→完成→新列表工程→打开→原PNG自然640×360→四段16秒时间线→名称改为“工程回开后继续编辑”→刷新保留。工程`4200754f-ce47-5376-aaa9-831f35922a6a`，独立HTTP/SQL回读revision2、工程/导入记录各1、Run0；非敏感回读`.local/creation-process-verification/reopen-browser/ui-reopen-readback-receipt.json`。
- V2固定包实际另导入并点“打开工程”，到工程`10df61e5-163a-57ea-8f5c-2a7063d75c1e`“完整工程多画布回开”；菜单显示主画布/第二画布，切第二后原图片完整解码640×360，4段16秒时间线可读。返回列表显示2份工程，V1原工程未改，V2不当空库验收。浏览器API无Runtime/模型/工人，最终独立持久化回读另见下段。
- 最终独立只读SQL回读在本机`ui-reopen-final-readback.json`：两工程/两导入/Run0，V2主script为第二画布、双画布/四段16000tick、640×360原资产和执行标记已清。根于2026-10-21 17:50 America/Los_Angeles再次只读核两工程/两导入/Run0/V2存在，回执`ui-reopen-final-counts.json`；数据未重建或删除。
- 真实390×720及320×680 viewport根无横滚，Dialog左右各10，370/300宽、523.61/571.69高，按钮字段可达。窄屏登录覆盖截图不当窗口视觉证据。最终改用本轮专属`http://orafo-reopen.localhost:5198`，实际1280×720成功截图在本机`.local/creation-process-verification/reopen-browser/import-dialog-final.png`及`imported-second-board-timeline.png`。会话失效可能与并行同IP跨端口cookie有关，属推断，未确证根因；未改正式cookie/认证/主机配置。

## 工具与首次失败

Go1.26.4缓存缺vet.exe，连-vet=off也在test启动解析前失败；从同版本本机ZIP仅提取缺失vet并核与包内hash一致，不下载、不改版本/配置，最终正常编译含vet。字幕首夹具缺完整transcript/usage锚点，被ValidateArchiveGraph正确拒绝，已改完整WAV+锚点再实测。回开首夹具scope漏script被拒、PS未引用-test.v参数错误，均保旧日志后修正，不抹首失败。

根首次File/FormData测试错误假定同一File对象，实际append(filename)可克隆包装；改核文件名及完整字节，未改产品。首次Store净化用例继承上一用例持久拒绝mock，改为本例显式成功ACK，未改产品。首次读取privatefixture误用web cwd下.local路径，无凭据输出；后从正确绝对目录读取。默认Vite的**/.codex/** deny误挡managed worktree整目录，本轮仅在忽略.local配置复用应用源码/代理并限定本机允许路径，不修改生产Vite配置。首次浏览器登录因本轮runner未允许5198 Origin被拒，后只改本轮runner来源名单复用原库/账号，实际登录200。

夹具误建第二主script造成页面取空主script是验收不足；最终PG测试已修正，浏览器源仅更新原主script，误加历史对象保留、目标V1不改。V2最终UI已核，不改产品全局选择规则。工具/媒体/ZIP/登录信息/测试exe/证据全部留.local，不暂存；不把隔离账号输出到聊天。

最终验收标签页已关闭，视口先前已恢复默认1280×720。结束核5198/8896无监听、原API PID不存在，原Vite工具会话也已结束；没有按旧PID杀其他进程。专属Docker标签核对后停止`orafo-creation-test-20261021`，Exited0，保留数据和容器。共享5173/8790及其他服务未操作。

提交前逐路径暂存20个源码/测试/交接文件，`git diff --cached --check`通过。当前工具上下文无npm命令，直接执行原检查脚本`node scripts/home-data.mjs check`通过，确认无运行数据/证据/媒体/测试产物入暂存。首次本机psql误用默认postgres角色被拒，随后从本轮容器元数据读取实际角色执行只读查询，不改DB角色/认证。

## 最终回执与后续边界

本批源码与UI验证已完成；准确SHA以任务分支Git及远程回读为准。集中六账/Wolf/操作目录/投影增量为[archive-reopen-integration.json](../design/2026-10-21-creation-process/archive-reopen-integration.json)，不得重放上一批已消费载荷。主服务未部署，非真实跨物理机，也不扩大费用/采用/unknown/首帧/普通交付；智能剪辑模型提案、公开方法复制、R16删除水位及导出/导入体积预检仍保留原缺口。

业务与交接载荷提交`f3cbaed2fff1383952c6da1f872482606f89f7e0`已推送至`origin/codex/creation-process-implementation`，远程`ls-remote`全SHA一致、当时工作树干净。已向唯一集成人发送该SHA、增量路径、最终测试/SQL回执和Page/Workbench/Store/import.go合并注意事项，请其在当前冻结合并后串行接入；未自称master已合入。本段为后续纯文档回执，不改变业务源码或验证结论。
