# 声音与视频制作设计评审

## 参考与范围

主规格 5.8、12.1–12.6、M02 及 PF 的语音/视频制作要求。参考 [ElevenLabs Studio](https://elevenlabs.io/docs/eleven-creative/products/studio) 的原文与音色分区，以及 [Adobe Firefly 文字生成视频](https://helpx.adobe.com/sg/firefly/web/work-with-audio-and-video/work-with-video/generate-videos-using-text-prompts.html) 的画面描述、参数、实际结果层级。只采用这些信息结构，支持参数以 ORAFO 当前适配器返回的 capability.parameters 为准。

用内置 imagegen 生成，完整提示词保存于 `prompts/media-production-*.txt`。本轮成图为 `generated/media-production-desktop-v1.png`、`media-production-states-v2.png`、`media-production-mobile-v2.png`。

## 根代理自评

- 桌面 v1 通过信息层级，语音原文大输入框、音色/语言与模型状态分开；视频参数紧凑，生成前没有虚构结果。音色实现为可编辑 ID，尚无经验证的音色目录时不伪造下拉选项。删除“避免发明内容”这类不适合产品的生成提示词残留。
- 状态 v1 退回，生成器虚构 2000 字限制，暂停图标也易误读；v2 改为语音 600 字、关闭面板。实现关闭按钮使用关闭图标，不使用暂停图标。示例供应商号、播放时长全部由实际服务/媒体获取，不照抄概念数据。
- 手机 v1 退回，视频有不存在的 600 字上限，运行中用了完成勾；v2 已去掉视频字数限制和虚构计数，改为时钟。实现只显示一组真实项目/方案名称。
- 原请求身份和完整正文在派发前落盘。回执未知时锁住编辑，用同一 ID/请求核验；关闭/刷新不能产生新请求。
- 正文/画面描述、目标对象、模型参数冻结。切换画布选择不改变已派发目标。草稿键包含工作室、账户、项目、分支、模态。
- 只在实际落盘成功后显示草稿保存；存储失败时不派发。未知回执与供应商接单后待取回分别呈现，不给重新生成捷径。
- 仅真实可解码媒体进入播放与下载。候选试听不改变采用，后台任务成功不冒充审美验收。当前价格未知就明确未知，不伪造金额或进度百分比。
- 窄屏采用单列与 44px 控件，内容滚动，底部操作不遮挡输入。实际浏览器结果与设计图分别留档。

## 独立评审（editor_contracts，2026-09-16）

已亲看三图，布局条件通过，可以实施。补充条件：仅远端已完成但本地归档失败可显示“已生成·归档待恢复”，接单状态不能算生成；已提交表单只读，草稿不得改变在途目标与参数；持久化失败不能宣称保存；失败原因只展示已判定原因。窄屏底部动作可达与44px需真实浏览器验证。本文件不证明功能已实现。

## 实际页面评审（2026-09-16）

根代理亲看 `evidence/real-media/mobile-speech-draft.png` 后否决窄屏版本：原弹窗宽620px，390px视口左右被截断，旧 scrollWidth 检查不足以发现。修正 flex basis 与最大宽度后，`layout-recheck.json` 实测两个表单 left=0、right=390；亲看 `mobile-speech-layout.png`、`mobile-video-layout.png`、`desktop-video-draft.png` 通过当前布局。旧失败图保留，不再作为合格图。

真实语音回执丢失后刷新核验同一任务通过；真实声音和视频均已归档且没有自动采用。首次生成脚本中最后播放器定位失败仍如实保留。独立从制作中心重新打开，两种实际媒体均能播放、暂停，见 `playback-recheck.json` 和 `speech-history-playback.png` / `video-history-playback.png`。只读成员现在可GET核验已有任务，404时保留未知回执且不POST；其网络边界有 `mediaSubmission.test.ts`。

本轮通过的是短文本语音、文字视频与各自恢复入口。未宣称批量/分段配音、音色库、参考视频或所有辅助技术状态完成。

## 手机只读入口补验

`../evidence/import-entry-receipts/result.json` 用真实审核人验证更多菜单可以打开配音工作面；对明确测试夹具的未知 RunID 发起实际 GET404 后，回执与冻结输入仍保留，所有生成 POST 为0。根代理亲看 `../evidence/import-entry-receipts/readonly-media-receipt-390.png`，底部核验/关闭完整可达。此补验不新增供应商调用。

## 归档只读补验（2026-09-21，本机隔离）

沿用上述已审控件与灰色只读提示。归档 owner 与只读角色均禁止新制作；`核验同一制作单` 现在对所有角色只 GET，404 保留完整冻结意图。原 editor 的同 ID 重发也可能首次接纳一个此前没到达服务器的请求，因此不符合只读核验文案，已删除该自动 POST 分支。

真实 API/PG/Temporal 在独立 schema/namespace 接纳两份明确初次请求后丢 202 回包；归档 owner 和实际降为 viewer 的 editor 均读取恢复同一身份，真实401/404保留原回执，真实 Web Locks 等待中归档后没有新 POST。没有启动 worker，provider/attempt 均0。证据：[隔离验收 README](../evidence/archived-media-readonly-2026-09-21T06-45-21.398Z/README.md)。

根代理亲看其中桌面归档404、390 viewer已接收、390撤权反馈及首页禁改名/可恢复四图通过。撤权反馈为独立真实组件，归档owner和viewer恢复来自完整应用入口；完整边界见证据说明。本条不代表生产8089已包含修复或已验收。
