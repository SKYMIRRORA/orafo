# R-1029-01 画板分层关键帧动画

用户在审计接续中明确选择“画板分层关键帧动画，可预览并导出视频”。本切片不改旧V6 digest，不把角色动画设计师的文字方案、整图推拉或包装淡入淡出当作角色骨骼动画。

## 系统关联与真实链路

1. 用户从创作工具 `#tools/layer-animation` 进入专用表单，选择实际工程和完整原Design画板。统一目录 `local-tool-catalog` 与 `LocalTools` 专用路由同步登记，不能只挂内层组件。
2. `GET /projects/{projectID}/layer-animation-designs?branchId=` 返回原 entity/revision、完整 `DesignDocumentV1` 和服务端 `RenderDigest(document)`。前端不自算摘要，不改变画板尺寸。
3. 原层ID绑定位置、旋转和透明度的线性关键帧。新动画v1合同严格要求每个数值字段、明确首尾时点，拒绝重复字段、未知层、NaN、陈旧完整画板及不支持的缓动。预览按整数帧采样；导出按同一 `frame*1000/fps` 采样。
4. 准备POST冻结 operationID、scope、Design原版本、图层、原资产SHA/大小/MIME和实际执行器profile到 `layer_animation_runs`。用户明确执行才CAS `prepared→running`。重复execute、reload和unknown不再渲染，只读取原任务；进程失联超过6分钟标unknown。取消在每帧/进程上下文生效。
5. 新本地执行器复用原固定Canvas bundle、字体、完整profile与受限浏览器上下文。Go生成每帧变换，嵌入脚本在单个受控Node/Chrome进程逐帧绘制。Go逐PNG hash与完整解码核对，固定FFmpeg编码，再用FFprobe核宽高、帧数与帧率；执行器前后hash一致。嵌入脚本自身SHA进入新profile。Windows沿原kill-on-close Job、Linux沿原进程树控制取消，不留浏览器子进程。
6. 输出沿 `RegisterLocalOperationInBranchWithProvenance` 进入原 workspace quota→project→CAS 发布事务。原ID命令回执优先，发布guard同事务锁定当前会员、原running任务及完整spec、原Design版本/摘要、图片原件与回收站状态。未通过不发布正式CAS文件或候选。成功只登记原Design的未selected Asset/Take；人工采用仍走原命令与CAS，未自动选择或换稿。

## 当前范围

- 1–5秒页面选择，12或24fps；服务端要求完整帧数，最多120帧。
- 长边最多1920、总2073600像素、偶数宽高，最多64层、16条轨道、每轨32关键帧。
- 图片为同工程已授权PNG/JPEG、方向1，最多16张、单张32MiB、合计64MiB/3200万像素；固定输入最多96MiB，临时PNG帧最多256MiB，成片仍守原素材导入上限。
- 只接受固定字体与左对齐文字。品牌保护层不能设置运动；其他运动层仍按每帧原保护合同校验。没有自动抠图、补底、骨骼、角色表演或自动口型。
- 不调用供应商或模型，不改变费用、原unknown、原采用门或旧V6。新迁移 `145_layer_animation_runs.sql` 和新的API/静态页面仍需沿唯一维护人发布，源码测试不当主站部署。

## 已有实际证据

实际固定Canvas包为本机既有 `C:/Users/qianye/.orafo/canvas-candidates/eec2d815-20261028/windows-native`，仅读使用；原profile digest `08a9f5c33904bcf6dfc6e3258451da3c67dc780f1c11bd6d304a508b644361b5`，Node24.16.0/Chrome153.0.8010.12均核实际二进制。未生成假profile、未下载工具、未修改旧运行包。

- `TestLayerAnimationPGActualOriginalRunCandidateAndRecovery` 实际PG/Canvas/FFmpeg首次通过124.38s：准备/执行、原Design稿保持、未selected候选、新无renderer实例重放不渲染、post-publication unknown GET恢复同Take、陈旧revision失败且候选总数仍1。
- `TestLayerAnimationActualMP4MovesOriginalIndependentLayer` 实际像素通过15.28s。H264 128×96、12fps、12帧、1秒，MP4 2107B。首末解码PNG红色独立层从x8移到约x74，像素质心断言通过，辅助代理逐图实看。
- 以上同一命令exit0，media总155.119s，原profile与manifest前后hash相同。原件、原始日志与runtime收据在本树 `.local/layer-animation-evidence/`，不随Git夹带。
- domain严格帧采样、原稿不变、未知层/缺字段/重复key测试通过。
- 首轮真实组件发现仅 `CreativeTools` 内层登记不够，统一目录的白名单未登记导致退回目录；已补精确 `layer-animation` 条目与专用流判断，未知工具仍拒绝。修后普通App回归另记。
- 独审发现原 `RegisterOperationInBranchWithProvenance` 只对 `text.prepare` 选quota fence，新动画若直接调用会先发布CAS再进guard。已新增显式本地发布入口并接入动画，原provider/resumable保持；修后quota/撤权/取消独立PG回归另记。不能用修前MP4通过冒最终发布围栏已验。

## 接续验证与交付

辅助代理继续独审发布围栏与quota反例；UI代理负责普通App三宽、失响reload、原批次/原operation恢复。实际修后最终同包Go、Web类型/构建、文档投影与Git交付按根任务记录接续。共享主站、真实商业角色动画、用户视觉认可和另一实体机器均不冒本切片已验。

## 发布围栏修后最终同包回执

上述“继续独审”已前进。固定当前10份动画关键生产源码，before/after SHA全部一致；辅助代理独立同一命令最终6/6、exit0、media107.947s：

- 配额拒绝23.67s、运行中取消15.21s。
- 帧脚本已开始后修改原Design revision，16.54s；帧脚本已开始后撤编辑权限，18.54s。真实持行锁让最终发布guard等待并实际读取变更后的状态。
- 原Run/候选/unknown原GET恢复18.62s。
- 实际MP4像素9.16s。

四类拒绝均核0 Asset/Take与Assets.Root 0正式文件。新旧两轮独立MP4字节SHA相同 `2bd51cc6eb438b21aaa121c9576abaed623904e7bf36c8ea7930fb8d464d4f21`。固定原运行包profile/manifest前后仍同。最终rawlog、源码SHA、receipt、ffprobe与MP4/PNG保存在 `.local/layer-animation-final-proof/`，未覆盖首轮证据。

随后根子代理补 `TestLayerAnimationHTTPActualPrepareExecuteReadAndFreshBoundary`，真实HTTP路由/cookie/CSRF→服务端完整Design digest→prepare→execute实际Canvas/FFmpeg→原Design候选→GET与重复execute同原output，25.44s通过、包27.416s exit0。第一次未到业务即在owned PG迁移048出现SQLSTATE53200 out of shared memory；保首红、没有重启容器或改参数，其他owned测试结束后串行重跑通过。它不是主站页面验收。

当前动画production源冻结；普通App最新v4三项、整体源码/契约/文档投影、Git和共享兼容发布继续归根集成。没有新增供应商/模型请求或收费。

## 收口独审与新增反例

上述v4回执后独审继续定位三项具体问题，不能拿v4绿色代替新边界。

- 正常execute HTTP仍在等待时，原UI共用busy和WebLock令取消按钮禁用。客户端改为短锁冻结发送标记，独立取消操作；取消后的晚到running回执不能覆盖已取消状态。`TestLayerAnimationHTTPRunningCancelBeforeExecuteReplyPublishesNothing` 通过实际认证HTTP/owned PG/原Canvas脚本进入running后独立POST取消，晚execute仍cancelled，0素材/候选/正式文件，24.12s、包28.271s exit0。
- 原会话注销后同账号再次登录，等待native lock的旧操作不能继承新会话。动画客户端捕获generation贯穿锁、HTTP与GET恢复；同一账号的新视图独立锁，旧完成回调不能重置新视图。原图换源先清空Canvas；仅同源原Asset URL可读取，失败可用“重新读取原图”。JSON-only/空proof与完整内部proof仍selected=true的发布请求均在SQL前拒绝，3项定向data边界通过。
- 本地全局slot忙时，原任务尚未开始却卡在executing。专用HTTP409 `animation_busy` 证明未开始，客户端只为此明确拒绝在原journal锁内恢复prepared，并保留并发cancel标记；未知与网络失响不重发。客户端新增反例先红，修后动画12项/决策9项合21项通过。`TestLayerAnimationPGBusyRefusalKeepsOriginalPreparedUntilExplicitExecute` 实际PG核忙拒绝仍原prepared/digest、0素材/候选/文件，释放实际slot后单独明确execute同ID实际MP4，再GET同output，31.68s、包35.183s exit0。

合后HTTP映射另由 `TestLayerAnimationBusyRefusalIsExplicitHTTPConflict` 实核409与精确 `animation_busy` code，0.01s、httpapi包5.217s exit0；不只在客户端fixture假设该状态。

普通App旧v4另外真实复现取消禁用、原图403等待时仍见旧红帧，首红分别保存在 `.local/audit-layers-cancel-first-red/`、`.local/audit-layers-new-boundaries-old-v4/`。修后完整App新包三宽、只读/旧API、取消晚回执及原图权限回归由UI验收方写入 `R-1029-audit-layer-animation-ui.md`。此处仅记录已经实际完成的客户端/PG/HTTP边界，仍不冒共享部署。
