# Prompt 作者工作台 034

2026-09-21。实施合同见 `design/prompt-authoring-contract.md`；新页面/控件依次经过官方参考、5 张最终 imagegen 图、自审、根代理图审、实现和实际浏览器评审。按 AI01/AI03、PF19.2/PF19.3 的本轮实现子集登记，保持 partial。

## 实现

- `runtime_prompt_definitions` 记录 head 与独立 default 指针；`runtime_prompt_revisions` 追加不可变版本。保存草稿、从草稿创建发布版、设置/回退默认是三个独立命令，服务器分配版本，事务同写幂等回执。
- `PromptStudio` 接入 Methods 的 Prompt 分支，Skill/Memory 没有切换实现。使用独立本机草稿库，保存原 actor/scope/commandID/body；unknown 命令/编译可 GET 核验，404 不自动重发；Run 未知只提供 GET。
- 有限输入 schema 包含 10 类名称；text/enum/数值与单位/boolean/list/结构对象按声明检查，object-ref 解析当前授权方案的确切字段与修订，asset-ref 复用已有已确认 ReferenceBinding 解析链，time-range 明确是区间数据，region-ref 明确不可执行。false、0、未绑定分开。不能以客户端的 trusted/locked/source 字段获得领域权限。
- 编译持久化冻结消息、来源、Unicode 码点跨度、结构参数 JSON Pointer、实际媒体 providerPath 和 Binding/Take/Asset/hash。编译从不调用模型；历史 GET 不重编译。
- 新 Run 只能使用相应已发布版及完整通过的预览；默认指针、源修订/字节、Brief 和能力在准入重新核验。事务锁防止核对后领域输入或默认被竞态替换。已接受 Run 固定发布版，回退默认只影响随后准入。
- 无目标对象的正式 Prompt 文字候选用实际模板名、冻结发布 vN、“候选”命名；历史 inline Prompt、已有目标以及其他模态不走新命名分支。运行、步骤、原件身份和采用决策不由标题决定。
- 制作中心既有“来源与版本”只读展示实际 FrozenPrompt 发布版、原编译预览、编译器、消息摘要和 Unicode 码点跨度。等待回执与完成步骤使用中文状态；候选卡可省略长标题，悬停提示及既有检查器名称字段保留完整名称。

## 证据

详见 `evidence/prompt-authoring/README.md`（4 组 native UI、8 项 Go）和 `evidence/prompt-authoring-live-runtime/README.md`（实际独立 Temporal、2 次 loopback mock、旧版/新版候选）。生成图和实际截图不得互相替代。

## 尚未覆盖

任意区域参考/裁媒体适配、完整所有类型与多媒体组合的 UI/供应商矩阵、全设备/辅助技术、撤销/弃用完整作者 UI、AI02 实验以及跨项目发布管理仍需继续。当前发布稿只代表有限支持能力；不显示未实现的实验入口或暗示任意专业控制可用。既有 legacy API 的兼容路径保留，未宣称所有历史外部作者客户端都迁移到新工作台。
