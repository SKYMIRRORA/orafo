# 转录与字幕设计及实施评审

## 放行依据

2026-09-16，根代理独立亲看并条件放行 `generated/transcript-desktop-v2.png`、`generated/transcript-states-v2.png`、`generated/transcript-mobile-v1.png`。桌面 v1 缺少实际预览与采用动作、状态 v1 在未确认时显示可采用，均不作为实施依据。

实施修正：固定源参数只读；使用位置可选，改变使用或句段即废弃预览；手机时间标签为句段源时间。核验未知结果只读取原持久回执，不重新发送音频。保存转录与采用字幕是分开的命令；说话人身份需要明确确认；供应商未提供置信度，界面不编造数值。原件与首次转录保留。

## 实际证据与边界

- `../evidence/real-transcription/result.json`：根代理执行一次真实 MiniMax ASR；源音频 4.96 秒，返回时间 80–4880 毫秒，文字与已知原文一致。根代理亲看桌面、手机实际截图。一次短样本不代表普遍识别质量或计费准确性。
- `../evidence/transcription-workface/result.json`：真实 PostgreSQL、HTTP、浏览器与 WAV；转录结果明确由确定性测试夹具写入，没有调用供应商。已验文案校正保留时间、独立时间核对、指定单一使用位置应用、相关字幕待复核、390 屏及源时间 SRT 下载。初次截图已亲看，后续冲突与本机草稿回归另行登记。
- `backend/internal/transcription/workflow_test.go`、`backend/internal/data/transcript_test.go`：真实 PostgreSQL、FFmpeg 和 Temporal，供应商采用确定性适配器，验证一次派发、未知结果不重发、持久回执恢复、撤权、源版本核验、分支和项目包语义引用重映射；不混称真实供应商验收。

## 实施后复评

真实桌面保留三栏来源、转录、采用范围；手机使用三个页签。长句预览曾被固定页脚覆盖，现改为参与布局的 sticky 页脚及滚动留白。根代理以 `scripts/assemble-real-opening.mjs` 正常点击通过：独立6秒分支、3个真实媒体使用位置、真实ASR字幕采用、带音画与烧录字幕的MP4、SRT、ZIP均完成，见 `../evidence/real-opening/result.json`。早期预览图留档时仍为旧页脚，不能据此声称当时没有问题。

`../evidence/transcription-workface/supplemental.json` 四组全部通过，补充图已亲看：未知回执只读、句段说话人归属、离线持久草稿重开、双客户端 CAS 及390px反馈。读取最新不自动重基，复制草稿入口保持。文字校正后旧字幕保留旧内容；使用位置变化也会同事务标记待复核。正式字幕及新视频导出有后端预检，项目包用 manifest 及 `captions-unreviewed.*` 标明可编辑待审状态，HTTP实库测试与媒体预检测试通过。

尚未完成：多语言翻译工作流、字幕样式与安全区编辑、语义文字剪辑、段落拆分/合并及自动音轨联动。不能将本组三个工作面计作 PF15 全部完成，也不能将 104 工作面清单视作已开发完成。

## 生产预检补充

`../evidence/transcription-workface/production-preflight.json` 记录真实 ZIP 导入到生产8089专用项目，保留原转录/修正文案与字幕身份映射，WAV SHA 一致、零新增 ASR 任务。实际 Timeline 和 Delivery 待复核警告已亲看；正式字幕两个入口及视频导出后端均拒绝，可编辑 ZIP 可下载且明确未复核命名。测试项目已归档。manifest 新字段的严格解码兼容另有源码 HTTP 实库回归，随下一次部署生效。
