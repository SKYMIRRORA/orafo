# 画布智能体工具能力调研与建设建议

2026-10-20。对应需求 R-1020-15。研究对象为 LibTV、Lovart、OpenAI Codex、腾讯 Miora、腾讯 WorkBuddy，结合当前 ORAFO 源码核对。

后续进度：用户已要求开始实现，[首批十个只读工具](2026-10-20-canvas-agent-tools.md)已接入服务端与节点对话，当前为有边界。下文源码现状保留为实施前研究快照，最新能力、验收和未完成项看实施记录与需求台账。

后续实施已进入[第二批工具记录](2026-10-20-canvas-agent-wave2.md)，现行十五工具、真实图片输入、受审提案与单图确认边界以该记录和台账为准。本篇下文继续保留调研时点的事实。

当前画布助手能执行的创作动作确实很少。节点对话主要返回标题和描述提案，个人智能体只有七种工具定义，而且按当前项目、记忆开关和本句意图进一步裁剪。项目里已经有生成、时间线、素材、命令、CLI 和 MCP 等基础，画布智能体还不能把它们接起来完成任务。

五家的共同方向是让智能体能取得材料、操作真实对象、观察执行结果，再继续修改和交付。LibTV 和 Miora 最适合对照创作工程与画布操作，Lovart 适合对照设计编辑与成套产出，Codex 和 WorkBuddy 适合对照执行环境、能力扩展和长任务管理。

本轮读取官方帮助、官方插件和公开发布物，并审查本仓库。没有登录竞品账户、执行其插件或进行收费生成。文档说明、外部工具契约、人工界面能力和实际执行验收分别记录。页面抓取时间不当作功能上线时间。没有一家提供了本轮已鉴权核实的完整实时内部工具清单，因此不做工具总数排名。

## 怎样比较工具

比较时需要分清下面几件事。

| 对象 | 实际意思 | 不能据此认定的事 |
| --- | --- | --- |
| 模型 | 承担图片、视频、声音等推理的服务 | 接入三十个模型不等于有三十种创作工具 |
| 工具 | 读取项目、修改节点、搜索网页、裁切视频等可执行动作 | 页面有按钮不等于主智能体拿到了调用权 |
| Skill | 说明怎样组合工具、检查输入和交付结果的流程 | 载入说明不自动获得外部服务权限 |
| MCP 或 CLI | 把真实操作提供给智能体的接入方式 | 能访问目录不等于每项都可用、已授权或已验收 |
| 子智能体 | 在一定上下文和权限内执行一段任务 | 多个角色名字不证明可以并行执行真实工具 |
| 工作流 | 固定或动态安排步骤和依赖 | 创建任务不等于取得了产物 |

本文的“Agent”表示官方明确支持通过对话或智能体流程执行。“外接”表示有供外部智能体使用的正式接口或发布物。“界面”表示产品有该功能，自动调用证据还不充分。“未证实”只说明本轮材料没有建立该结论。

## ORAFO 当前到底能调用什么

### 节点对话是单步文字提案

`web/lib/orafo/canvas-assistant.ts` 的 `buildGoal` 明确限制本轮只做自然语言对话，以及当前节点标题和描述的提案。不能创建、删除或修改其他节点，不能改剧本，不能调用图片、视频、音频，不能采用候选。

请求预算是 `maxSteps = 1`，图片、音频、视频预算都是零。返回结构只有 `reply`、`proposal`、`issues`。用户应用提案时，`workbench.tsx` 才改当前对象的标题和描述。

这条路径会发送当前剧本、选中节点、相邻镜头及实际关联的人物和场景文字。它没有发送图片像素、视频帧、声音或转写。`hasAttachedMedia` 只表示挂有媒体，不能据此声称看过或听过内容。

还有一处需要说准。后端普通文字运行默认可附带 `memory.search`、`skill.load` 之类只读工具，节点助手的提示词限制没有把整个通用运行后端变成零工具。准确结论是当前节点助手没有覆盖画布创作动作的执行工具，不能直接当成一个能改工程、检查媒体和剪辑的 Agent。

### 个人智能体有七种定义，单轮拿到的更少

定义位于 `backend/internal/harness/personal_runtime.go` 与 `sandbox_personal.go`。

| 工具名 | 当前能做的事 | 主要边界 |
| --- | --- | --- |
| `project_list` | 查询当前工作室最多二十个项目名称和状态 | 不读项目正文 |
| `current_project_read` | 读取明确选定项目的有限概况 | 最多八张卡，素材每页十六项，不能把一页当全部 |
| `current_runs_read` | 查询当前项目和分支最多二十条普通运行的状态 | 不启动、不重试任务 |
| `personal_memory_search` | 查询最多八条有效私有偏好 | 要启用记忆；偏好不授予权限 |
| `image_propose` | 为明确选中的目标准备一张图的待审提案 | 不生成，审阅后才由平台启动子运行 |
| `sandbox_inspect` | 对当前项目一到十六个真实素材做固定技术检查 | 本句需明确要求检查；无网络；不编辑、不生成、不采用 |
| `sandbox_report_read` | 读取同一个原检查任务的已保存报告 | 未就绪不编测量值，不启动替代任务 |

`personal_repository.go` 先按项目、记忆与检查意图确定范围，`personalSchemas` 再与工作细节单求交集。图片有待问项时不暴露 `image_propose`；本句不要求检查时不暴露 `sandbox_inspect`。预算最多六个模型步骤，每步最多八次工具调用。这是已实现的有限工具循环。

固定检查能提供文件身份、摘要、类型、字节、时长、宽高、流数量和接触表。它不提供转录、帧率、码率、响度、剧情分析或人物连续性判断，不能当作完整视听检查工具。

### 旧小拍和 CLI 是另外两条路径

`web/lib/orafo/xiaopai-protocol.ts` 定义了打开页面、定位卡片、准备文稿、预览候选、取消指定任务、打开删除确认等登记步骤，以及当前卡改字、出图、图文文字和排版提案。这些是模型返回受约束计划后由页面执行的动作，不是个人智能体七种 function tools 的一部分，也不代表画布对话能自由调用这些步骤。

外部 ORAFO MCP 已提供五个入口，位于 `packages/cli/src/mcp.mjs`。

| 入口 | 用途 |
| --- | --- |
| `orafo_operations` | 搜索离线操作目录，按 `nextOffset` 翻页 |
| `orafo_operation_schema` | 读取指定操作及依赖 schema |
| `orafo_read` | 执行纯 GET JSON 查询 |
| `orafo_call` | 按目录 schema 调用指定操作，含上传和文件输出 |
| `orafo_request` | 发明确指定的原始 HTTP 请求 |

现行目录记载 643 个操作、588 条路径、1732 个 schema。这是 API 目录覆盖，不能写成画布智能体有 643 个工具，也不能写成 643 项已经逐个真实写入验收。浏览器小拍没有通过这套 CLI 执行。

现有差距有三类。部分能力根本没做，例如通用浏览器和通用代码沙箱。部分能力已有服务或人工入口，尚未做成画布 Agent 的工具，例如节点命令、媒体生成、时间线和素材查找。另有一部分已经能调用，但观察范围和后续行动有限，例如只读项目概况和固定素材检查。接下来应按这三类补齐，避免重复建设或虚报进度。

## 五家能力对照

这张表只定位主要差异，细项与限制在后文。LibTV 的“外接”尤其不能自动推成网页内部 Agent 的同名工具。

| 能力 | LibTV | Lovart | Codex | Miora | WorkBuddy |
| --- | --- | --- | --- | --- | --- |
| 网页研究 | 本轮未证实网页 Agent 的通用搜索 | Agent 搜索与公共网址读取 | 搜索，桌面另有浏览器 | 通用搜索开放范围未证实 | 搜索 Skill 与 Agent Browser |
| 读创作工程 | 外接读项目、画布、节点、边和快照 | 引用画布元素、附件、资产和品牌包 | 文件和已连接的业务工具 | Agent 引用选中节点及关系 | 本地文件、云端文档、设计连接器 |
| 操作工程对象 | 外接节点、连线、分组和参数 | 对话修改；人工编辑工具另列 | 文件补丁、代码、已接 API | 对话修改节点，多媒体引用 | 文件读写，Ardot 元素读写 |
| 图片 | 生成、编辑与快捷处理 | 生成、局部编辑和多种画布工具 | 图片生成工具，处理程序依环境 | 生成、修改、批量去背景与增强 | 官方已发布生成、修复、增强和抠图 |
| 视频 | 生成、结构化分镜、确定性剪辑 | 生成与自然语言 Video Clipper | 可调已安装处理程序或外接服务 | 生成、首尾帧、多镜任务 | 官方已发布视频生成，另有下载和字幕技能 |
| 声音 | 音频节点、配音、音乐及混音 | 带声音视频与音轨编排 | 依程序、技能和服务 | 相关产品工具，逐项调用范围需核 | 本地转录、会议转写与纪要 |
| 3D | 外部 Blender 流程 | 新视角图不等于三维场景编辑 | 依本机程序或插件 | 生成 3D；人工导演台另列 | 官方已发布模型生成，场景自动编辑未证实 |
| 可交互 UI | 本轮未证实 | HTML 等产品输出 | 真实代码、运行和浏览器验证 | Agent 生成代码 UI 并对话修改 | 应用制作与 Ardot 设计模式 |
| 自定义流程 | 官方制作 Skills | 内置与自定义 Skills | Skills、脚本、插件 | 自动匹配、创建和导入 Skills | 搜索、安装、创建和启停 Skills |
| 外部服务 | 官方 Remote MCP 把 LibTV 提供出去 | OpenClaw 接入创作 Agent | MCP、插件和 Apps | MCP 读写外部服务 | MCP 或 CLI 连接器 |
| 并行协作 | 外部宿主可编排，网页机制未完整公开 | 不按 Thinking Mode 推断子代理 | 官方子智能体 | 多结果并行；专家枚举不作开放证明 | 专家团拆解、分工和汇总 |
| 记忆 | 本轮未证实完整持久偏好机制 | Brand Kit、资产库、会话复用 | 项目指令及支持的记忆机制 | 个人与项目记忆 Beta | 可查看修改的记忆 |
| 长任务与调度 | 任务追踪、超时后回查既有任务 | 会话与生成文件历史 | 持续目标、终端会话、本地调度 | 未据前端枚举认定开放定时任务 | 本地、项目和云端定时任务 |
| 检查交付 | 外接检查、合成、导出与读回 | 多格式导出，部分由人操作 | 测试、渲染、浏览器、diff、文件预览 | 多种资产和 UI 导出 | 办公制品、文档写回、结果查看 |

## LibTV 把创作工程提供给外部智能体

官网是 [LibTV](https://www.liblib.tv/)，同时有画布、Agent Beta 与插件入口。[官方插件页](https://www.liblib.tv/plugin) 直接链接 [liblib-ai/marketplace](https://github.com/liblib-ai/marketplace)。当前插件通过 HTTP Remote MCP 和用户自己的 OAuth 连接 `https://mcp.liblib.tv/mcp`。这证明存在官方外部接入，网页内部 Agent 的实时工具表仍需另行核对。

最细的公开动作清单来自[官方 CLI Skill v1.0.2 发布包](https://liblibai-web-static.liblib.cloud/cli/1.0.2/libtv-cli-skill.zip)。它支持七类可创建、更新和执行的节点，分别是 `text`、`image`、`video`、`audio`、`script`、`storyboard`、`video-clip`。包内模型示例自记来自 2026-04-14，模型参数应通过实时 schema 查询，不能照搬旧例。

| 工具族 | 公开发布物确认的动作 | 产物或回执 |
| --- | --- | --- |
| 项目与画布 | 创建、分页查询、按名称查找、读取图摘要 | 项目身份、节点与边 |
| 对象与组织 | 新建、读改节点、修改坐标与参数、分组 | 节点和分组结构 |
| 图依赖 | 添加、替换、移除输入和输出连线 | 可执行依赖关系 |
| 能力发现 | 按类型和关键词找模型，读参数、枚举与媒体约束 | 模型 schema |
| 资源导入 | 上传图片、视频、音频并形成资源节点 | 可被后续节点引用的素材 |
| 多媒体执行 | 文本、图片、视频、音频、剧本、分镜执行 | 任务状态与媒体 |
| 分镜与剪辑 | 由剧本派生分镜；时间线指定源入点、时长、音量、音轨 | 分镜组与合成任务 |

当前插件的[制作说明](https://raw.githubusercontent.com/liblib-ai/marketplace/main/plugins/libtv/skills/music-driven-product-ad/references/libtv-production.md)进一步要求类型化操作、生成前只读预检、带修订号修改、读回图和合成状态，再渲染。超时后先查既有任务。文档还记载过静音字段虽保存、最终渲染却未静音的情况，说明参数写入和成片验证必须各有工具。

它随包的三个 Skill 也很有代表性。

| 流程 | 工具怎样组合 | 需要保留的范围 |
| --- | --- | --- |
| [导演提案](https://raw.githubusercontent.com/liblib-ai/marketplace/main/plugins/libtv/skills/libtv-to-treatment/SKILL.md) | 能力发现、查项目、读快照及媒体，形成中文 16 比 9 可翻页提案 | 主要是读取既有创作，不能当作自动改源工程或公开发布 |
| [Blender 联动](https://raw.githubusercontent.com/liblib-ai/marketplace/main/plugins/libtv/skills/libtv-blender-live-action/SKILL.md) | 图像与角色参考、Blender 白模运镜、视频实拍化 | Blender 由外部执行环境联动，不能算网页自带三维编辑器 |
| [编曲成片](https://raw.githubusercontent.com/liblib-ai/marketplace/main/plugins/libtv/skills/music-driven-product-ad/SKILL.md) | 音乐、产品和人物锁定、视频、混音与验收 | 随包演奏和录屏脚本有 macOS 及编译要求 |

对 ORAFO 最有价值的借鉴是把节点、边、模型参数、时间线和结果变成可寻址的真实对象。智能体能先查约束，再建立依赖，再执行和读回。确定性剪辑有自己的结构，不能用一次视频生成代替。

## Lovart 把研究和精细编辑放进设计流程

[官方总览](https://www.lovart.ai/docs/getting-started/how-lovart-works)说明 Agent 会选模型、生成资产并进行 AI 编辑。[对话工具](https://www.lovart.ai/docs/how-to-prompt/chat-tools)明确支持搜索当前设计趋势、读取公共网址、引用画布对象和品牌包。登录网页与付费墙网页不支持公共网址读取。

| Agent 能做的事 | 实际动作与输入 | 输出及限制 |
| --- | --- | --- |
| 查资料 | 搜索语句或公开网址 | 设计信息、参考和上下文 |
| 用真实参考 | `@` 模型、品牌包或画布元素，加附件 | 当前任务的明确上下文；单次引用总量有上限 |
| 生成和改图 | 基于描述、选中图片与标记修改 | 新图与局部修改结果，不能把结果质量当必然成立 |
| 做视频 | 文字或图片作为起点 | 视频资产；能力受选用模型约束 |
| 剪辑 | 按自然语言选时间段、排列片段、做图片轮播、叠文字字幕和音轨 | Video Clipper 的合成结果落到画布 |
| 做成套内容 | 品牌、社交、电商、营销或视频 Skill | 一组有流程约束的输出 |
| 保存方法 | 从成功对话创建和编辑 Custom Skill | 后续复用的流程，需要 Thinking Mode 等条件 |

剪辑动作有独立的[官方文档](https://www.lovart.ai/docs/how-to-prompt/other-things-you-can-prompt-to-create)，包括从指定秒数取片段、按顺序拼接、设置音乐起点与音量、放入定时文字和字幕。它证明自然语言可以转成具体编辑操作。

Lovart 的图片编辑工具也值得逐项对照，但文档中不少步骤是选中图片后点顶栏。下面记录的是产品能力，不能据此虚构每个按钮对应的内部 function name。

| 产品工具 | 可完成的修改 | 证据 |
| --- | --- | --- |
| Upscale、Remove BG、Eraser、Expand | 放大、透明抠图、擦除补全、扩图和比例适配 | [基础 AI 编辑](https://www.lovart.ai/docs/edit-your-design/basic-ai-editing) |
| Quick Edit、Touch Edit | 自然语言快速修改、标记具体对象后修改 | [进阶 AI 编辑](https://www.lovart.ai/docs/edit-your-design/advanced-ai-editing) |
| Edit Elements、Edit Text | AI 拆出主体背景文字等元素，修改图中文字并保持风格 | 同上；拆层不等于恢复原稿全部真实图层 |
| Multi-Angles、Move Object、Vectorize、Mockup | 视角变体、移动物体补背景、转 SVG、做实物贴图 | [AI Transformation](https://www.lovart.ai/docs/edit-your-design/ai-transformation) |
| Frame、Shapes、Pencil、Text | 画板、形状、手绘与独立文字层 | [画布对象](https://www.lovart.ai/docs/edit-your-design/canvas-objects) |

[参考资料文档](https://www.lovart.ai/docs/how-to-prompt/adding-references)还把临时附件、跨项目资产库与 Brand Kit 分开。Brand Kit 保存标志、颜色、字体和规范，适合成为后续创作的一致性依据。[Skills 文档](https://www.lovart.ai/docs/how-to-prompt/agent-skills)则保存工序、提示方法与多步链，两者用途不同。

[导出文档](https://www.lovart.ai/docs/export-your-assets/export-formats)列出 PNG、JPEG、MP4、PDF、PPTX、HTML、SVG、PSD 等格式，具体随对象而变。部分导出由用户点击；Slides 的可编辑文字 PPTX 也不能直接当成全元素原生可编辑幻灯片。语音模式是输入转写，不能计作独立配音工具。

对 ORAFO 的启发是补齐生成之后的小动作。用户经常只想改一句图中文字、移动主体、删掉物件、换背景或截取三秒。每一步都重新生成整张图或整段视频，无法获得这类编辑精度。

## Miora 把画布节点当成多媒体任务的输入

产品为腾讯的 [Miora](https://miora.design/)，与 Miro、Medeo 不是同一产品。本轮读取了官网公开加载的帮助正文，稳定入口为[帮助中心](https://miora.design/docs)。部分路由由客户端渲染，普通网页抽取会出现空正文。

| 已有明确 Agent 用法的能力 | 能执行的动作 | 证据 |
| --- | --- | --- |
| 引用画布 | 选中一个或多个节点后自动引用，按已有内容和关系继续创作 | [画布进阶](https://miora.design/docs/guides/Infinite%20Canvas) |
| 图片与批量 | 生成、参考图修改、换背景、改字；多个配色并行，对多图去背景或增强 | [图片工具](https://miora.design/docs/product/image-tools)与画布进阶 |
| 视频 | 文生视频、图片首帧、首尾帧过渡、多镜头任务编排 | [视频工具](https://miora.design/docs/product/video-tools) |
| 3D | 用文字或图片生成三维模型，一次提出多个方案 | [3D 工具](https://miora.design/docs/product/3d-tools) |
| UI | 生成真实代码渲染的可交互界面，嵌入图像、视频和三维资产，对话改布局和动效 | [UI 工具](https://miora.design/docs/product/ui-tools) |
| Skills | Agent 自动匹配开启的技能并对话创建；用户可在界面导入 Markdown 或 ZIP | [技能系统](https://miora.design/docs/product/skills) |
| 记忆 | Agent 提取、记住和应用规则；用户可在界面查看编辑个人和项目记忆 | [记忆系统](https://miora.design/docs/product/memory)，标为 Beta |
| MCP | 取得外部需求，调用服务并交付回外部系统 | [连接器](https://miora.design/docs/product/connectors) |

连接器正式列出 Notion、腾讯文档、Airtable、Linear、GitHub、Resend、Brevo 等。文档举的任务包括读取 Linear 需求做海报、按腾讯文档产品表逐项制作主图、把一套海报和说明写入 Notion。它还支持自定义 MCP 地址与多种认证。这里已有真正的数据读取和写入路径，不能把 Miora 理解成只接了几个生成模型。

人工能力需要单列。图片工具栏还提供视角、裁剪、扩图、矢量化和分层编辑等；视频工具栏有多轨、字幕音乐、补帧与去背景；[三维运镜台](https://miora.design/docs/product/director-3d)能摆对象、机位、关键帧和轨迹。这些产品功能不等于主 Agent 已获每项自动操作接口。

公开前端能看到 Bash、WebSearch、Task、Agent、Cron 等工具类别及若干专家类型。这只是显示和分类逻辑，可能有未开放或复用代码，不能据此报告任意终端、通用浏览器、定时任务或全部专家已向用户开放，也不能按枚举统计工具数量。

Miora 最值得学习的是多节点引用、批量编辑和跨媒体沿用同一资产。产品图能够继续作为海报参考、视频首尾帧和交互页面素材，智能体不需要每一步都让用户重新上传。

## Codex 通过执行环境和扩展工具完成长任务

OpenAI 官方文档确认 [Codex CLI](https://learn.chatgpt.com/docs/codex/cli)能读取、修改文件并运行本机工具。文件、终端和程序让它覆盖大量具体动作，工具能力会随着机器依赖、插件和授权变化。

| 能力组 | 可执行动作 | 机制与边界 |
| --- | --- | --- |
| 文件和补丁 | 目录与内容检索、读写、精确修改、检查 diff | 真实文件操作，受工作目录与沙箱限制 |
| 终端 | Git、构建、测试、Python、Node、FFmpeg 等程序 | 具体程序必须已安装或允许配置，不能全算专门内置工具 |
| 持续进程 | 启动长任务、保存会话身份、接着读取输出和输入 | 本会话有 `exec_command` 与 `write_stdin` |
| 搜索 | 搜当前资料、读取来源 | [搜索模式](https://learn.chatgpt.com/docs/web-search)与 shell 网络权限分开 |
| 浏览器 | 看实际网页，点击输入，截图和检查呈现 | [桌面浏览器](https://learn.chatgpt.com/docs/browser)；CLI 和 IDE 的内置范围不同 |
| 图片和制品 | 生成图片，创建文档、表格、演示、PDF 和 HTML，检查渲染结果 | [图片](https://learn.chatgpt.com/docs/image-generation)与[文件预览](https://learn.chatgpt.com/docs/artifacts-viewer)，依相应工具和环境 |
| 多智能体 | 拆出独立研究、审查和测试，等待、追问与汇总 | [子智能体](https://learn.chatgpt.com/docs/agent-configuration/subagents)，并发写入仍需避免冲突 |
| 接入业务 | 读取和修改设计、文档、工单、仓库等 | [MCP](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)，须有对应服务和授权 |
| 可复用方法 | 按任务加载技能、脚本、参考和模板 | [Skills](https://learn.chatgpt.com/docs/build-skills)，不自动扩大工具权限 |
| 验证和交付 | 测试、浏览器核对、review、Git 和 PR、产物查看 | [代码审查](https://learn.chatgpt.com/docs/code-review)，创建和发布是具体操作 |
| 长任务 | 保留目标、会话、运行及隔离工作区，按计划再执行 | [长任务](https://learn.chatgpt.com/docs/long-running-work)、[Worktree](https://learn.chatgpt.com/docs/environments/git-worktrees)、[调度](https://learn.chatgpt.com/docs/automations) |

本会话实际声明了 shell、patch、网页研究、浏览器 REPL、图片、子智能体和应用工具。这可以证明本机本轮的工具范围，不能外推为所有 Codex 安装的默认配置。本会话原生桌面控制 API 明确关闭，不能把其他平台的 [Computer Use](https://learn.chatgpt.com/docs/computer-use) 文档当作本机已能操作任意 Windows 软件。

OpenAI API 的[按需发现工具](https://developers.openai.com/api/docs/guides/tools-tool-search)和[代码编排调用](https://developers.openai.com/api/docs/guides/tools-programmatic-tool-calling)也值得参考，但它们属于开发接口。它们说明可以先发现工具，再在受控环境中并发调用、过滤和汇总结果，不能把 API 的全部选项算成 Codex 标配。

对 ORAFO 最有用的机制是执行后继续观察。写出文件后运行检查，失败后读错误并修正；生成视频后取到真实视频，检查后再交付。对话、执行和验证之间需要有稳定身份与回执。

## WorkBuddy 把办公和外部服务接入任务

依据 [WorkBuddy 官方产品指南](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Product-Guide)，它的工具面覆盖本地文件、命令、联网、浏览器、办公文件、连接器和任务管理。企业产品族中的 CodeBuddy 文档不能不加区分归到桌面 WorkBuddy。

| 工具组 | Agent 可以完成的具体动作 | 一手来源 |
| --- | --- | --- |
| 本地执行 | 文件读写、整理目录、脚本和命令、读取终端结果 | [权限与沙箱](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Permission-Modes) |
| 搜索 | 找资料、归纳时效信息、附来源 | [Web Search Skill](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/WorkBuddy-Zero-Cost-Skill-Top-10/Web-Search) |
| 浏览器 | 打开网页、滚动、点击、展开、截图、读动态页面 | [Agent Browser](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/WorkBuddy-Zero-Cost-Skill-Top-10/Agent-Browser) |
| 办公文档 | PDF 抽取表格、OCR、拆合并、表单；Word 修改和修订；PPT 改稿；Excel 清洗与公式 | [办公文档技能](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/WorkBuddy-Zero-Cost-Skill-Top-10/Office-Document-Suite) |
| 媒体创作 | 官方已发布图片与视频生成、图片修复增强和抠图、3D 模型生成；逐项 Agent 调用契约未完整公开 | [更新日志](https://www.workbuddy.cn/docs/workbuddy/Changelog)，5.5.5、5.5.0、5.4.0 |
| 影音资料 | 本地 Whisper 转录，视频下载及音频字幕提取 | [本地转录](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/WorkBuddy-Zero-Cost-Skill-Top-10/Local-Whisper)、[视频技能](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/WorkBuddy-Zero-Cost-Skill-Top-10/tl_video_downloader) |
| 连接器 | 邮件搜索整理和发送，云文档读写、会议、TAPD、网盘及消息操作 | [连接器](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Connector) |
| 设计模式 | 通过 Ardot 读取布局与样式、新增修改删除元素、同步设计 | [设计创意](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Design-Idea)，Ardot 与 Miora 分开 |
| 技能和专家 | 搜索、安装、创建和启停技能，专家团分工执行与汇总 | [技能](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Skills-Market)、[专家](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Expert-Center) |
| 持续任务 | 自然语言建定时任务，保存运行摘要、产物和失败原因 | [定时任务](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Automation-Guide) |

其[开放平台接入规范](https://open.workbuddy.cn/docs/connector)明确区分 MCP 加 Skill 与 CLI 加 Skill。网络服务可以提供稳定工具名、描述、参数和结果，本机成熟程序可以通过 CLI 接入；可按配置隐藏指定工具。新增能力因此不必都由主客户端新增按钮。

云端文档和会议也有具体操作说明，分别见[腾讯文档](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Knowledge-Base/Tencent-Doc)及[会议管理](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Practice-Cases/Practice-Ten)。工具能读、创建、修改和查询真实对象，权限随连接器分别授予。

定时执行分本地、项目和云端环境。本地要电脑与客户端在线，云端不依赖本机在线但不能读取本机路径。专家团属于任务内部拆解和汇总，[Worktree Task](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Worktree-Task)则是隔离开发任务，两者不能混算。

官方更新日志出现了电脑操作和实验性 computer-use，其中有 macOS 范围说明。本轮没有找到足以证明 Windows 任意原生软件都能自动操作的正式范围，不作这种判断。

对 ORAFO 的启发是给创作准备和交付同等地位。读产品表、读品牌手册、整理字幕、生成交付清单、写回文档，都可以成为任务中的真实步骤。

## 我们最该补的工具

下面是研究建议，不是已注册接口。工具名是讨论用拟名，不能拿去直接调用。每组应先核现有命令和服务，再决定封装或补建。当前 R-1018-16 的跨卡自主规划范围没有在本轮变更。

| 工具组 | 建议拆出的具体动作 | 输入和输出 | ORAFO 复用基础与缺口 |
| --- | --- | --- | --- |
| 工具与环境发现 | `tool.search`、`tool.describe`、`capability.read`、`model.schema` | 任务、模态、关键词，返回真实可用工具和约束 | 已有能力、目录和 schema；需做当前 Agent 可调用投影 |
| 画布读取 | `canvas.read`、`selection.read`、`object.read`、`relation.read` | 项目、画板、对象和游标，返回字段、版本与关系 | 已有项目快照和对象；个人概况不足以覆盖全部工程 |
| 对象修改 | `object.create`、`object.patch`、`object.copy`、`relation.connect`、`board.arrange` | 明确对象与预期版本，返回实际变更和撤销依据 | 已有命令和部分页面动作；需类型化工具及局部差异预览 |
| 素材检索 | `asset.search`、`asset.read`、`asset.uses`、`asset.import` | 类型、名称、项目、来源，返回可引用资产及使用位置 | 已有素材与上传；需对 Agent 分页提供，沿用来源和权限 |
| 来源研究 | `web.search`、`web.read`、`source.capture`、`source.search` | 问题、网址或已导入来源，返回摘录、日期与原文位置 | 知识库已有固定来源；通用网页研究和证据对象还需补 |
| 真实观察 | `image.inspect`、`video.frames`、`audio.transcribe`、`media.probe` | 资产和时间范围，返回观察材料、转写或实测值 | 现有固定检查只覆盖部分技术数据；内容理解和转写需独立工具 |
| 图片编辑 | `image.crop`、`image.resize`、`image.remove_bg`、`image.expand`、`image.inpaint`、`image.edit_text` | 资产、区域、目标尺寸与修改说明，返回新资产 | 已有生图和重绘基础；确定性处理、抠图、图中文字修改各自核接入 |
| 图文排版 | `layout.read`、`layout.patch`、`text.patch`、`layout.adapt` | 画板、图层及约束，返回局部差异和预览 | 已有图文文字和排版提案；批量适配与实际文件导出仍有边界 |
| 媒体生成 | `image.generate`、`video.generate`、`speech.generate`、`generation.quote` | 已核对目标、参考槽、模型参数与预算，返回原任务 | 已有生成和报价；需封装为工具，继续走原批准和候选路径 |
| 确定性剪辑 | `timeline.read`、`clip.trim`、`clip.split`、`clip.replace`、`caption.patch`、`audio.mix` | 时间线、片段身份、入出点与音量，返回时间线修订和预览 | 多种命令和人工入口已有；Agent 编排、混音及交付分别补验收 |
| 任务与恢复 | `task.get`、`task.list`、`task.cancel`、`task.resume`、`task.result` | 原任务身份，返回实际状态、错误与资源 | 已有 Runtime、Temporal 和恢复规则；需要统一可观察工具面 |
| 验证与交付 | `timeline.validate`、`render.preview`、`render.inspect`、`export.package` | 固定时间线和目标规格，返回检查记录、真实文件及清单 | 复用已有校验与导出代码；普通 MP4 闸门不会因工具封装自动放开 |
| 流程和记忆 | `skill.search`、`skill.load`、`skill.create_draft`、`memory.propose` | 任务或已完成流程，返回待审技能和偏好变更 | 已有方法、个人记忆；当前首页技能只是提示词，不能当可执行工作流 |
| 外部系统 | `connector.search`、`connector.tools`、按服务暴露类型化读写动作 | 连接与目标身份，返回真实服务回执 | 外部 ORAFO MCP 是向外提供平台能力；画布调用外部 MCP 是另一个建设方向 |

小说来源读取、全文检索与覆盖检查沿用 R-1020-08 至 R-1020-10 的方案，不能把现有小文稿接口当成长书处理工具。三维生成、电脑控制、通用代码执行、开放插件运行时及后台调度均需独立范围和部署设计，不能藏在“增加工具”中直接放开。

### 第一批优先让智能体读全并看见结果

第一批候选动作可以很具体。

1. 读当前选择、画板对象及其版本，按页读全，找到第三镜并确认其身份。
2. 查第三镜实际引用的人物、场景、原文和已采用媒体，列出使用位置。
3. 读取原生成任务与候选，取得真实图片或视频帧，确认观察覆盖范围。
4. 查当前模型接受的参考、尺寸、时长和费用，缺能力时报告缺哪项。
5. 对当前允许范围内的改字或排版形成局部差异，应用后读回实际版本。
6. 查原任务结果、取消或恢复可恢复的原任务，不新建替代身份。

这些动作能解决当前的根本限制。助手开始根据真实工程和媒体回答，随后才有条件进入多节点规划和完整制作。只把生成调用加进来，它仍然可能找错对象、漏读资料、看不见结果。

### 后续按完整任务逐步接入

| 顺序 | 建议验证的任务 | 完成时应交出的东西 |
| --- | --- | --- |
| 读与改 | 找到指定节点，核对来源，只改它的文字或已开放属性 | 完整读取证据、局部差异、实际读回和可撤销记录 |
| 单张图 | 查现有参考，报价，按原确认生成一张，检查结果 | 原任务、真实媒体、新候选，原采用不变 |
| 多图编辑 | 对用户选定的一组图片去背景、改尺寸或换文字 | 每项原图、新图和失败原因，允许只补失败项 |
| 单段剪辑 | 把指定片段截成三秒，加已有音乐和字幕 | 固定源入点、时间线修订、可播放预览 |
| 多镜制作 | 计划、生成依赖、逐项检查、局部返工和拼接 | 每镜来源、版本、任务和结果，未完成镜头明确列出 |
| 可复用方法 | 把已验证流程保存成方法，并换输入再跑 | 明确输入、工具依赖、产物、停止条件和复验结果 |
| 外部连接 | 从文档取简报，制作后写回约定交付位置 | 读写范围、目标身份、外部回执和可打开产物 |

后面四类会涉及目前未开放的批量、跨卡或交付能力，只有正式改变范围并实现后才进入普通入口。这里给出建设顺序，不承诺本轮已经接通。

## 工具多了以后怎样保持执行可靠

### 同一套动作服务页面与智能体

页面按钮和 Agent 工具应共用 Go 服务中的业务命令、版本和权限检查。工具不能绕过来源绑定、采用、报价或渲染计划。外部 CLI 的原始 HTTP 入口适合已明确的外部调用，画布主 Agent 更适合使用带对象类型和效果类别的专门动作。

一个工具的完整说明应写清输入来源、作用范围、必需版本、影响对象、执行成本、结果类型、能否撤销、异步任务身份，以及常见拒绝原因。返回“已受理”时就只报告受理，返回文件后再检查文件。

### 先发现，再加载当前任务需要的工具

目录中有某项操作、该账号可访问、服务已配置、本轮获授权和刚才调用成功，是五种不同状态。工具搜索应按任务筛出候选，再载入完整 schema，执行前仍由服务器校验当前范围。

已有 643 个 API 操作不适合原样全部放进每轮提示词。可以复用 CLI 的发现和 schema 思路，再增加面向创作任务的分类与状态。这样既避免上下文膨胀，也能让界面解释为什么一个工具当前不可用。

### 分开确定性编辑与收费生成

裁剪、排列、改字、时间线源入点属于有确定参数的编辑。扩图、局部重绘、视频生成属于模型调用。它们的成本、重试和验收方式不同，需要不同工具和回执。

本轮沿用现行确认规则，不增加每个只读步骤都弹窗的流程。范围内的读取和已授权步骤应连续完成。费用、采用、破坏性操作和外部写入继续遵守各自现行门禁，授权范围改变时再处理新的决定。

### 异步任务和产物各有身份

生成工具返回原任务及状态；结果工具返回已落库的真实媒体。等待应由运行系统和事件管理，不能让模型反复盲目轮询。对话重开以后应能找回原任务和产物。

网络断开只代表当前等待断开，不能据此说生成停止。结果未知不换编号重发。重试必须区分查询、恢复原运行、创建新一代三个动作。

### 观察工具要写出实际覆盖范围

抽取十帧只能证明看了这十帧；转录只说明识别到的声音文字；技术探测与画面审美、剧情连续性各有边界。工具应返回时间点、页码、采样规则、截断和未处理范围。

最终交付需要同时核对结构和文件。结构包括镜头、引用、字幕、音轨和时间线；文件包括实际时长、画幅、能否解码、是否缺声、字幕是否出现、交付清单是否齐全。自动检查能指出证据与问题，不能替人伪造审阅通过。

## 怎样验收工具增加是否有用

不要按工具数量给完成度。可用下面的任务比较新增前后差异。

| 验收任务 | 必须观察的结果 | 必须拒绝的错误完成说法 |
| --- | --- | --- |
| 查全素材 | 超过十六项时继续翻页，定位目标并保留真实资产身份 | 读第一页就说全部读完 |
| 只改第三镜 | 对象身份固定，先给局部差异，应用后读回；其他镜头不变 | 按列表位置误改第四镜或覆盖整剧本 |
| 检查画面 | 取得真实像素或视频帧，说明观察范围 | 仅有文件名就说看过画面 |
| 单图生成 | 正确参考、报价、确认、原任务、新候选；失败有真实原因 | 受理即称已生成，自动采用 |
| 异常恢复 | 请求超时后查同一任务，已执行项不重复收费 | 换任务身份重发以掩盖未知结果 |
| 批量处理 | 每项有输入、输出、状态；只补失败项 | 任一成功即报整批完成 |
| 确定性剪辑 | 源入点、出点、字幕和音乐位置与实际预览一致 | 时间线保存成功就说成片正确 |
| 交付文件 | 有真实可打开文件、规格、来源与完整清单 | 给工程 JSON 冒充 MP4 或全套交付 |
| 方法复用 | 换一组输入仍能走完，工具缺失时停在明确位置 | 保存了一段提示词就称工作流已验证 |

建议跟踪任务覆盖、真实执行成功、局部返工成功、异常恢复和制品通过情况。统计时把工具不可用、参数拒绝、费用不足、供应商失败、结果未知和文件验收失败分开。

## 现行范围与下一实施切片

本轮完成竞品研究与源码对照，工具扩展保持“只定规则”。没有改业务代码、调用收费模型、安装竞品插件或起停服务。R-1018-16、R1 现行付费确认、候选采用、首帧与普通成片闸门继续有效。下一实施方案应先列出现有服务可复用的类型化动作，按上面的具体任务逐项实现和验收。
