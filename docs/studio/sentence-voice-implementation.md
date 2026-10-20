# PF14.1 逐句配音

## 已实现的闭合范围

声音对象绑定一个当前方案内的 `speech_documents` 文档。句段 UUID 在修改、重排中保持，删除后进入 retiredSegmentIds，不复用旧身份。文字/固定声线改变时提升 contentRevision；句后停顿属于本地拼接参数，不使已采用音频因停顿变化失效。

每个声音角色拥有独立 RoleID；配置版本不可改写，Version 由后端递增。固定 provider/model/voice/language，不以相同声线名称跨供应商替换。模型别名由供应商控制，配置版本不承诺模型权重固定。

支持当前已配置非实时 Qwen3 TTS Flash 的文字、系统声线和语言。目录来自后端实际适配模型；情绪、重音、发音词典、生成语速没有伪控件。参考 [API](https://www.alibabacloud.com/help/en/model-studio/qwen-tts-api) 与 [官方声线表](https://www.alibabacloud.com/help/en/model-studio/qwen-tts-voice-list)。模型实际品质需独立真实调用验收。

## 领域命令与版本

`speech.initialize`、`speech.voice.create`、`speech.save`、`speech.lock`、`speech.adopt` 均使用现有 authenticated command 通道，限定实体 scope、方案和 reviewed revision CAS。每次改动写不可变 `speech_revisions`、领域 changes 和 outbox。viewer/reviewer 只能查看。

保存文稿不会发起生成。用户先试听真实候选，再明确采用到句段；不执行全局 Take.select，不改 Clip、字幕或 Timeline。当前 digest 由实际句文和完整声线配置计算，旧文/旧声线候选不能误采用；其他句段 Take/AssetId 不变。分支复制和项目包导入保留来源指针，标为需重新核对，不把历史采用直接变成新方案确认。

## 原执行器接线

`POST /api/v1/runtime/runs` 增加可选 `speechSegment`：

```json
{"documentId":"uuid","segmentId":"uuid","expectedContentRevision":1,"voiceVersionId":"uuid"}
```

需 speech/delegate、单个 audio 目标、maxSteps=1/maxAudio=1。服务器读取保存文字/声线，不接受额外 text/voice、混用视频、图像或自定义方法。项目共享锁与当前成员检查覆盖准入；相同句段未结束请求通过数据库事务锁去重，兄弟句可独立运行。派发前复核来源和私有供应商配置指纹。

复用原 Temporal Creative workflow、durable attempt、预算、provider ticket、spool 和 ArtifactSink。票据已持久化时重启只读取/下载原请求，不重复 POST；新编辑不改变旧外部请求。迟到输出标 stale 并保留候选。输出后重新鉴权。公开 API 不返回私有配置指纹或签名下载 URL。

`GET /runtime/speech-documents` 返回真实文档、配置目录、句段 current/digest、候选和 Run；候选播放使用授权 `/assets/:id/file`，支持实际 S3 Range。命令回执 GET 与 Run GET 都允许只读查询，404 保留未知结果，不发新 POST。

## 本地拼接

`POST /runtime/speech-documents/assemble` 接受稳定 id、projectId、branchId、targetObjectId、documentId、expectedRevision。所有句段必须已有当前采用；固定顺序、Take/Asset/hash/size/源修订和每句 pauseAfterMs。

仍是原 Runtime/Temporal 活动中的本地工具，没有第二执行器。FFmpeg 逐原件校验并解码成 PCM16/24kHz/mono，按每句后的固定停顿追加静音，输出 WAV 候选。末句停顿也保留。当前上限30分钟含停顿。重启可重新执行同一确定性本地渲染，稳定operationId与spool保证登记幂等。此过程不调用模型，也不改变原音频、不自动采用、不做响度处理。

## 验证边界

- 真实 PostgreSQL：句段 CAS、锁定、当前/过期采用、兄弟音频身份、分支/归档移植复核、权限、并发同句准入。
- 真实 HTTP 协议 mock：固定文字与声线、票据下载失败后恢复、迟到候选、私有字段脱敏。
- 真实 Temporal + 被杀死后重启的 OS worker：两句并行，成功兄弟保留，原票据恢复恰好原来2次 mock生成POST，随后实际FFmpeg拼接。没有验证供应商声音品质。
- `voiceSubmission.test.ts`：本机回执、GET404/403/500、丢响应、CAS拒绝、重复提交隔离。
- 实浏览器证据另见 `evidence/voice-studio`，明确区分确定性 WAV 候选 fixture 与实际本地拼接。
- 根代理协调的真实 Qwen 三次句段制作与一次本地拼接已通过，见 `evidence/real-voice/result.json`。只重做第二句，第一句 Asset/SHA 不变，旧候选保留；拼接时长 4.89 秒与 2.24 + 0.25 + 2.40 一致，完整解码与浏览器实际播放通过。这是技术和采用流程验收，不代替真人听感或品牌发音审核。
- 原生 v11 浏览器已验证声线命令实际提交后丢响应只 GET 恢复一次；归档只读仍可查询原请求，404 保持未知、不重复 POST。当前切片尚待最终 8089 部署复验。

本切片不宣称 PF14.2 发音词典适配、PF14.3 全片音频优先时长调整、音效库、混音自动闪避、响度合规或逐词字幕重对齐已经实现。
