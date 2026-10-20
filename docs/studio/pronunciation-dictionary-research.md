# PF14.2 项目发音词典：能力核验与实现合同

2026-09-16。此文记录先行能力研究与实现合同。显式送读文字替换已按批准设计接入029及现有speech Runtime，验收范围见 [证据README](../evidence/pronunciation/README.md)。研究与实现没有调用付费模型；真实声学效果另行试听验收。

## 规格目标

- 主规格27.14 PF14.2要求项目/品牌术语、发音说明、provider适配和影响句段预览，不能静默丢弃不支持参数。
- SYS07要求项目隔离；同词在不同项目可用不同规则，移除规则后未来运行不继续拾取旧词条。
- Harness深设计9.1/9.4把词典作为精确领域事实；只重做对应TTS，不改受访者原音频、不被记忆摘要覆盖。
- 画布深设计7.2要求稳定对白ID、固定声线与词典，其他已锁句Asset不变。
- PX14还要求字幕同步、ducking与响度；本切片只完成词典/受影响句/逐句重做部分，不声称整个PX14完成。

## 官方能力与现有代码

| 路径 | 已核实 | 本切片决定 |
| --- | --- | --- |
| 当前 `qwen3-tts-flash` HTTP | 输入text、voice、language；instructions限定Instruct系列；公开schema未提供phoneme/SSML词典 | 保留当前模型与固定声线；只发送明确确认后的普通文字 |
| `qwen3-tts-instruct-flash` | 官方另列instructions；不等同确定性音素词典 | 不静默切模型，不把普通Flash上未发送的说明称为已生效 |
| MiniMax T2A | 官方有pronunciation_dict与内联拼音/IPA示例 | 可作为后续原生适配研究；当前VoiceVersion仅DashScope，不能把同名声线迁移过去 |
| 用户授权SY代码 | dashscope_tts.go只发送text/voice；minimax_tts.go亦未接词典 | 只能证明现有结构，不能用函数名假定已支持词典；本次只读实现，未读取/打印凭据 |

官方资料：

- [Qwen非实时API，更新2026-09-04](https://www.alibabacloud.com/help/en/model-studio/qwen-tts-api)
- [Qwen非实时使用指南](https://www.alibabacloud.com/help/en/model-studio/non-realtime-tts-user-guide)
- [Qwen模型能力表](https://help.aliyun.com/en/model-studio/tts-model/)
- [MiniMax T2A HTTP](https://platform.minimax.io/docs/api-reference/speech-t2a-http)

“送读文字替换”是ORAFO确定性准备普通text的策略，不是Qwen原生发音参数。替换文字可能影响听感或含义，必须展示完整前后句并人工确认；返回音频仍需实际试听，不能从HTTP200推断读音正确。说明、IPA或SSML不能直接作为普通文字偷偷发送。

## 官方交互参考

[Adobe Fix Pronunciation](https://helpx.adobe.com/ca/firefly/web/work-with-audio-and-video/work-with-audio/fix-pronunciation-in-the-speech-text.html)将目标词、读法输入、单个/全部出现位置和试听分开。借鉴明确范围、先核对再试听；不照搬当前Qwen未支持的参数。

[Adobe Generate Speech](https://helpx.adobe.com/uk/firefly/web/work-with-audio-and-video/work-with-audio/generate-speech-from-text.html)作为文稿与声音设置工作面的参考。保留原文/读音说明/实际送读文本三个层次；本地预览按钮不能伪装成已经生成的试听。

## 最小领域模型

`PronunciationDictionary`按workspace/project/branch限定，独立稳定ID与revision；同项目不同方案固定自己的规则，跨项目不会名称匹配或复用。项目范围在页面持续可见。

`PronunciationEntryVersion`是不可变词条版本，含稳定termId、version、原文字面match、语言/说明、adapter、replacement；当前生效身份由单独Current引用限定，操作者与时间由对应命令/领域修订记录保存。adapter首批支持`plain_text_replacement`。`phoneme`、`ssml`、`provider_instructions`可明确显示已有导入/草稿意图，但不具备执行能力；命中相关句段时阻止派发，不能丢掉字段继续读原文。删除为当前规则撤下，不从未来运行检索；旧Run来源仍明确标为历史版本。

`PronunciationPreview`由保存的词典与真实speech_documents计算：documentId/segmentId/contentRevision/voiceVersionId、原文sourceText、送读text、unicode原文半开区间、termId/version、before/after及诊断。区间按Unicode码点计数，不混用UTF-16与UTF-8字节。只匹配原始文稿一遍，不在替换结果上递归应用别的规则。

- 首批只做大小写敏感、明确字面匹配，不暗做词干/拼音推断或模糊匹配；所有命中位置可见。
- 同范围多规则、交叠命中或空替换直接阻止该句；不通过数组顺序或最长词猜优先级。
- 替换后也校验当前模型600字符上限，超限保留原文并阻止制作，不截断。
- 没命中的句段保持原digest与采用；增加无关词条也不能使所有配音失效。

`ConfirmedSpeechReading`保存用户明确确认的不可变送读快照：sourceHash、voiceVersionId、appliedEntries、matchedRanges、sentText/hash、adapter/version、previewDigest与确认者。确认只保存制作输入，不发模型、不改变原文或已采用Take。批量确认必须对所有所选文档/词条CAS原子提交；变化时全部拒绝并保留选择，不能部分悄悄通过。

## 生效与执行

1. 保存词条新版本不生成声音。查询影响列表，只命中句需要重新核对；正在运行的付费请求保持原冻结输入。
2. 展示原文和完整送读文本，用户确认选定句段。原Script/Transcript/SpeechSegment.Text保持原样。
3. 制作仍调用现有`CreateRunRequest.speechSegment`与Temporal执行器，增加所确认reading身份。Run同时固定原文与实际送读文本、命中词条版本/范围、声线、配置指纹；gateway收到sentText。
4. 准入和新attempt派发前在现有项目锁下重查来源。词典/原句/声线变化只阻止受影响新派发；已有供应商票据只GET恢复旧结果，不重新POST。
5. 原音频和旧候选保留。新候选provenance记录readText与term来源；实际请求内容变化才改变音频digest。仅说明/无关词条变化可要求重新核对，但不应强迫重新计费制作。
6. 采用与拼接只认当前可用且经确认的输入；确认新读法本身不自动采纳新音频。失败的句段不使已完成兄弟候选消失。
7. 撤下/更改命中规则后预览明确列出哪些句段恢复原文字面或需要新确认；其他项目与未命中AssetId不变。词典不写入向量记忆，避免旧检索覆盖精确事实；完整隐私遗忘及历史音频擦除是独立操作，不以普通撤下词条冒充。

## 文件与接线边界

已实现文件：

- `backend/internal/domain/pronunciation.go` / `_test.go`：schema、匹配/冲突、预览与音频digest合同。
- `backend/internal/data/pronunciation.go` / `_test.go`：项目方案隔离、词条版本/CAS、读取与确认；迁移 `029_pronunciation_dictionary.sql`。
- `backend/internal/harness/pronunciation.go` / `_test.go`：冻结/准入复核、真实sentText与Run来源。
- `backend/internal/httpapi/pronunciation_openapi.go`：3种严格命令schema；查询由harness独立路由注册，不复制执行器。
- `studio/src/PronunciationStudio.tsx` / `pronunciation-studio.css`：词条、影响列表、确认、不支持/并发/未知/只读状态；依已批准图实现。

已协调并接入：commands switch/tableNames；snapshot/branch/archive的明确身份移植；SpeechSegment可选确认快照、按句采用和拼接current计算；Runtime公开字段去敏；VoiceStudio打开词典与回到指定句段。字幕/Transcript/Timeline此次不改。共享文件只在稳定窗口以最小patch接入，迁移029已在本机v15接入。

## 计划验收

- 纯领域：中文/emoji码点范围、重复出现、大小写、交叠阻止、非递归、无关词变更digest不变、超长送读阻止。
- 实PG：项目/方案隔离、原文不变、固定词条与确认CAS、删除规则未来不可检索、viewer/reviewer禁写、只读查询。
- HTTP mock+真实Temporal：三句中两句命中，只派发这两句的明确送读文本；第三句Asset/SHA不变，worker重启GET恢复原票据，迟到输出旧方向不自动采用。
- 真浏览器：受影响预览/原文对照、冲突保留输入、只读GET回执、390控件与实际音频试听。
- 根代理另行安排真实供应商短句试听；本研究/设计阶段零付费生成。不将协议测试或人工确认送读文字当成真人听感验收。
