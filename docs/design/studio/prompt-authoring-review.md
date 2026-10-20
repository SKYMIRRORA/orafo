# Prompt 作者工作台设计评审
日期：2026-09-16。规格、官方资料、接口与验收边界见 [实施合同](prompt-authoring-contract.md)。

## 独立评审结论

五张最终稿均由作者亲看后交根代理独立亲看，根代理已逐张批准实施。批准设计不代表功能已经完成或模型质量已验证。

| 表面 | 最终稿 | 自评与根代理限定 |
|---|---|---|
| 桌面作者 | [desktop-v2](generated/prompt-author-desktop-v2.png) | 表达、绑定、冻结预览三栏；发布版、默认版、草稿分开。模型端口和来源细节折叠；预览是拟发送消息，未发送。 |
| 390 输入 | [mobile-v3](generated/prompt-author-mobile-v3.png) | 顶部错误定位到必填槽，其他已填值保留。默认 v2 不冒充最新发布版。实施实测底部两个动作完整且至少44px；聚焦滚动与长旧预览可达。 |
| 控件 | [controls-v2](generated/prompt-author-controls-v2.png) | false/0 与未绑定不同；引用策略来自真实绑定且只读。发布不改默认；回退不改在途。图中“当前原件内容”实施改为“固定原件内容”。正常/缺项编译检查必须真实执行。 |
| 异常状态 | [states-v1](generated/prompt-author-states-v1.png) | current来源变化、unsupported、默认CAS、unknown、readonly/offline分清。unknown只GET；404不认定未执行。示意源内容必须替换为实际快照或诚实缺失态。 |

发布确认实际写作“以草稿 vN 创建发布版”，成功显示服务器分配的新revision；不把草稿状态就地改成已发布。版本号、输入值、计数、来源尺寸、权限与检查结果均取实际数据。

## 自审淘汰与修订

- desktop-v1 的装饰噪点和把编译结果写成已发送不通过；v2改为完整白底、拟发送未调用模型。
- mobile-v1 的黑/透明背景、虚构字数上限和像禁用的参考按钮不通过；v2修复。v2把默认版误写成最后发布版；v3再次修正文案。
- controls-v1擅加200字符计数，默认回退使用照片缩略图会暗示真实模型对比；v2去掉上限与照片，换文档图标。
- states-v1布局与语义通过。源比较区“内容示意”只是设计标记，不能进入产品。
- 本机草稿继续复用已批准的独立草稿库，不给不同标签共用可覆盖的表单记录；未知回执锁定原提交，其他草稿保持可读。

## 原始生成记录

全部使用内置imagegen；原图保留，项目文件是复制。每次调用的完整提示词位于同名 `design/prompts/prompt-author-*.txt`。

原图目录：`C:/Users/qianye/.codex/generated_images/01a0a3a6-88b0-7221-8656-aaf04b0e801f/`。

| 版本 | 原图文件 |
|---|---|
| desktop-v1 | exec-8e1b7638-09b4-4f80-a4cc-8793aabb4b28.png |
| desktop-v2 | exec-377ba8e7-9c5b-489c-bde3-7ec8edabb781.png |
| mobile-v1 | exec-afdf52b2-c779-46b0-a9e3-2f4ab9d54f41.png |
| mobile-v2 | exec-2f859e50-ff58-4090-b1c9-fd2e07d0fb36.png |
| mobile-v3 | exec-fcece6b2-ed89-4c08-ac88-146d77d083ee.png |
| controls-v1 | exec-8177be5c-6d12-4376-9b6a-5c979855658b.png |
| controls-v2 | exec-1b624ce2-39bb-4da9-b5ba-3cb949f670fc.png |
| states-v1 | exec-35d69ea5-bb09-4766-8cd4-b6aa8503faa3.png |

## 制作确认补充图

第五张 [run-controls-v1](generated/prompt-author-run-controls-v1.png) 经作者亲看与根代理亲看批准。原图 `exec-427eb525-23d4-488f-8e0c-58bc5f67b860.png` 位于上面的原图目录，复制文件 SHA 已比对一致；完整提示词见 `design/prompts/prompt-author-run-controls-v1.txt`。

根代理限定实际实现显示“使用固定发布 vN”，不冒充最新；模型/能力、数量、参数、预算和执行时限必须来自实际冻结输入或用户明确填写；默认变化重新编译；unknown 原 Run 只 GET，404 不自动重提。实际界面还将能力 ID 放入已有技术明细，正文用“文字生成”等人可读名称。

## 实机评审（2026-09-21）

实际桌面作者、制作确认、390确认布局先由作者亲看，再由根代理独审通过。根代理在390错误定位截图发现焦点被固定底栏遮挡，修为即时居中并添加完整矩形、至少44px和elementFromPoint命中断言；最新图已再次亲看通过，0/false同时保留。

根代理对真实Run丢回执图要求中文网络提示，对新文稿的 draft-UUID 标题要求实际模板名+固定发布版+候选。这两项复用已批准布局，针对性修正，不添加无后端对应的控件。最终截图和二进制身份见 `evidence/prompt-authoring-live-runtime/README.md`，根代理已亲看最终 v21 失回执与候选图通过。

新增实现与真实验收已写入 `docs/prompt-authoring-implementation.md` 和 `evidence/prompt-authoring/README.md`。这些证据只覆盖列明的子集，不将未测的媒体组合、真人模型质量或全产品状态写成 verified。



最终只读补充复用既有批准布局：queued/succeeded 中文状态、FrozenPrompt 固定发布版、basePreviewId/compiler/hash、Unicode 跨度，以及既有卡片/检查器完整 title。作者定点实际浏览器检查后，根代理亲看四张桌面/390图通过；不增加Canvas布局或生成动作。来源截图与真实API逐项相等，新增只读查看没有额外Run/模型请求。前端已冻结，后端对应v21源码snapshot；登记保持partial。
