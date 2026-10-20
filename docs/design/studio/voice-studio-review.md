# 逐句配音设计与评审

## 官方参考

- [Descript Regenerate](https://www.descript.com/tools/ai-regenerate-audio)：借鉴选择片段、局部重做、回听再判断的工作顺序。此产品没有承诺无缝替换、口型同步或真人声线克隆。
- [Adobe Generate Speech](https://helpx.adobe.com/uk/firefly/web/work-with-audio-and-video/work-with-audio/generate-speech-from-text.html)、[语气](https://helpx.adobe.com/firefly/web/work-with-audio-and-video/work-with-audio/add-tone-to-the-speech-text.html)、[停顿](https://helpx.adobe.com/uk/firefly/web/work-with-audio-and-video/work-with-audio/add-pauses-to-the-speech-text.html)：参考文稿与声音设置的分栏。Adobe 的语气等控件没有照搬到不支持它们的 Qwen 适配器。
- [Qwen TTS API](https://www.alibabacloud.com/help/en/model-studio/qwen-tts-api)、[非实时指南](https://www.alibabacloud.com/help/en/model-studio/non-realtime-tts-user-guide)、[系统声线目录](https://www.alibabacloud.com/help/en/model-studio/qwen-tts-voice-list)：当前非实时 qwen3-tts-flash 只接文字、voice、language_type；本切片不提供情绪、重音、发音词典或生成语速。模型别名不等于固定权重。

## 生成与自评

全部使用内置 imagegen，一页一调用，提示词在 `design/prompts/voice-*.txt`，原始图保留于 `design/generated`。页面代码使用真实数据和控件，未把图片作为产品截图背景。

| 图 | 自评与根代理独审 |
| --- | --- |
| voice-studio-desktop-v1 | 淘汰：虚构文字计数限制，锁定状态/动作不一致。 |
| voice-studio-desktop-v2 | 根代理亲看通过。原采用和新候选分层；旧采用过期时禁止连听和拼接，图中的可用按钮不能照抄成真实可用。 |
| voice-studio-mobile-v1 | 根代理亲看通过。390 单句视图，原采用/新候选纵向排列，动作不横向溢出。 |
| voice-studio-states-v1 | 布局局部批准。实现必须纠正图中文案：制作中 r2 不是“已采用”，原采用 r1 单列；未知状态只能说明本机发起请求，服务器接收未确认；只读 GET404 保留原回执且不 POST。 |
| voice-configuration-mobile-v1 | 淘汰自由声线标识输入，避免使未适配字符串看似已核验。 |
| voice-configuration-mobile-v2 | 根代理亲看通过。声线目录从实际适配器读取；旧未知声线保持显示，不自动改为 Cherry；服务器分配配置版本号，保存不发模型。 |
| voice-configuration-mobile-v3 | 根代理亲看通过。增加明确“配置归属”：已有角色的新版本或新建独立角色；不以改名字静默改变角色身份，不自动换旧句配置。 |

## 实施合同

- 新文档、角色配置、句段保存、锁定和采用都走原子领域命令与文档 revision CAS。保存草稿不触发模型。
- 句段稳定身份；文字/声线改变才提升 contentRevision。调整句后停顿不使音频失效，停顿写入拼接快照。
- 模型任务冻结已保存文字与配置。进行中修改不会作用到已发出的请求；迟到结果保留为旧方向候选。
- 试听真实原件之后明确采用到本句，不调用全局 Take.select，不改时间线。
- 文档存在未采用/过期采用时，连听和拼接均禁止。拼接是现有 Temporal Run 中的本地 FFmpeg 工具，输出 24kHz 单声道 WAV 候选，不做响度处理。
- 单一音频焦点；原件不可用明确错误，没有假波形/预估时长。
- 权限变化和网络错误保留输入。未知请求只 GET 核验原身份，404 不新建请求；原提交持久化按 user/workspace/project/branch/entity 隔离。

## 实际页面复核

2026-09-16，`evidence/voice-studio/ui-result.json` 与 `backend-result.json` 已通过。开发代理亲看桌面原采用、390 单句候选、真实本地拼接播放器、配置归属表单、未知回执与归档只读截图；原稿与新版文字/音频分层，未知接收文案及只读 GET 语义按上表修正。配置表单允许纵向滚动，未把屏外按钮算作截图中的可见证据。

根代理另外亲看真实 Qwen TTS 的三张桌面与手机拼接图，及 `evidence/real-voice/mobile-old-sentence-cannot-adopt.png`：新版 2.40 秒已采用，旧版 1.84 秒保留且禁用采用。真实请求总共三次，第一句不变、只重做第二句；根代理实图与媒体检查范围见 `evidence/real-voice/README.md`。技术成功和可播放不等于真人听感或品牌发音质量审核。

桌面首次滚轮测试在弹窗过渡期间命中了退场菜单，导致第二句截图失败；等待浏览器实际命中树更新后，真实 wheel 使 Modal-content scrollTop 从 0 到 698，第二句可达。控件增加 scroll-margin，防止底部粘性操作栏遮住聚焦输入。历史拼接记录移至底栏前，避免负外边距遮挡；`evidence/voice-studio/desktop-scroll-result.json` 验证桌面与390普通点击重开原完成Run，真实播放器存在，截图 `desktop-second-sentence-old-candidate.png` 清楚呈现2.40秒新版与1.84秒旧候选。不修改用户数据来凑图，不登记失败补图为成功。

当前仅 PF14.1 的已支持参数与逐句版本/采用/拼接子集通过。情绪、重音、生成语速、发音词典、字幕同步、ducking、响度及全部无障碍状态仍待完成。设计图本身不是执行证据，图中的未实现能力不自动获得批准。
