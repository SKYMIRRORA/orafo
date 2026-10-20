# ORAFO 从零重构：AI 原生创作平台开发命令

把本文整份作为开发指令交给实现模型。不要摘要执行，不要自行缩小范围。按阶段交付，每完成一个可运行增量就说明如何启动和验证。

本地参考（只许阅读、抽取架构，禁止把这些仓库当运行时嵌进产品）：

| 路径 | 用途 |
|---|---|
| 当前 `web/`、`server/`、`README.md` | 产品语义参考，不要复用实现 |
| `deepseek-harness/` | 「万物皆插件」架构参考，禁止复制 Cordis 源码 |
| `Claude-Fable-5.1.md` | Prompt 分节、Skill、记忆、工具说明书的结构参考。禁止复制原文、Anthropic 条款、拒绝话术 |
| `new-api/` | 模型网关：渠道、Relay、Task 插件、relaykit。不要搬计费、支付、分销 |
| LibTV、OiiOii、`ComfyUI/` | 画布语法与图执行参考。不要像素抄皮肤，不要把 ComfyUI 做成主界面 |

---

## 0. 任务

你是这个仓库的唯一实现者。从现在开始，完全抛弃现有 `web/`（Vinext/React 演示）和 `server/`（Hono + SQLite）实现，前后端从零重写。保留产品名 **ORAFO**，以及下面「必须继承的产品语义」。不要迁移旧代码，不要把旧 TypeScript 类型、旧 JSON 草稿格式、旧 SQLite schema 当实现基础。

目标：做一个可本地跑通、可扩展、可被人和 Agent 同时使用的 AI 原生影像 / 多模态创作平台。

---

## 1. 产品定义

ORAFO 是面向创作者的 AI 原生工作室，不是聊天框套一层生成按钮，也不是 ComfyUI 的工业节点编辑器仿制品。

一句话：创作者在无限画布上编排故事与素材；Agent 读同一块画布、同一套 Skill / Prompt / 记忆 / 模型；所有能力都以插件形式接入，配置层可替换，不必改内核。

必须同时服务两种入口（LibTV 的「两扇门」）：

1. **人**：浏览器里的无限画布工作室。
2. **Agent**：同一套能力通过 OpenAPI + MCP Skill 调用，返回生成结果、任务进度和项目画布链接。

第一版范围：单用户本地 / 自托管可用。要有用户表和鉴权骨架，默认 local-dev 可用固定 dev token 进入。先不做计费、多人实时协作、社区市场审核后台。这些接口预留，不要做成假页面。

---

## 2. 必须继承的现有 ORAFO 语义

从当前产品拿走交互，而不是实现：

- 首页：创作输入在中间。可选行业 / 品类、风格、画幅、参考图。Ctrl/Cmd+Enter 进入画布。
- 信息架构：首页、项目、技能库、灵感、素材、画布工作台。
- 技能库：分类、搜索、收藏、详情（需要什么、步骤、pipeline、示例）。用技能打开画布时，把技能指令写入项目上下文。
- 画布主对象：剧本、角色、场景、分镜。不是抽象 DAG 作业板。
- 点谁改谁。底部一条 Composer 跟着当前选中节点。分 Agent 对话 / Prompt 直出。分镜顺序在 Composer 顶上，可拖动排序。
- 框选需拖空白；单击空白保留当前卡片。空格 / 手型平移，滚轮平移，Ctrl/Cmd+滚轮缩放。
- 左侧加号、双击或右键空白：添加镜头 / 人物 / 场地，以及新的图 / 视频 / 音频 / 文本节点。
- 人物 / 场地与分镜可从节点圆点拖线关联。可拖入或粘贴图片。
- 撤销 / 重做、网格吸附、多选移动 / 复制 / 删除、JSON 导入导出、按 `?` 看快捷键。
- 故事设定、视觉风格、画幅、运镜、时长可在设置和节点面板改。

旧实现里「生成」多半是示例静帧。新系统必须走真实异步生成任务。没配模型 key 时，用可开关的 mock provider 返回明确标记的占位结果，禁止静默假成功。

---

## 3. 核心架构：万物皆插件

概念来自 DeepSeek Harness，用 Go 重做。内核不是业务功能。内核只提供：Context、服务注册、事件、生命周期、配置拼装。模型、工具、Skill、会话、沙箱、存储、Agent 循环、调度、MCP、记忆、画布节点、工作流节点、UI 槽位，全部是插件。

### 3.1 原则

- 没有需要打补丁的特权业务核。新能力 = 在旁边挂一个插件。
- 每个可替换能力都是一条 seam：Definition（接口）+ Provider（插件实现）+ Consumer（Agent 工具 / HTTP / 画布节点）。只写实现、不写接口，不算完成。
- 插件卸载必须可逆：监听器、定时器、路由、工具、MCP 连接全部随生命周期清掉。
- 用配置组合产品，不写死在 `main` 里。profile 决定加载哪些插件。至少三个 profile：`studio`（全量）、`headless`（API/Agent）、`minimal`（健康检查 + 项目 CRUD + 一个 mock chat 模型）。
- 配置层可 patch：按 plugin id 替换整段配置，或插入新插件。

### 3.2 禁止

- 使用 Go 官方 `plugin` 包（cgo、编译器版本绑定）。
- 把 HashiCorp go-plugin 当第一版唯一方案。
- 在业务代码里 `switch model` / `switch nodeType` 扩散到各处。
- 把 DeepSeek Harness 当运行时嵌进来。

### 3.3 三层加载

1. **受信 in-process Go 模块**：官方插件，由 host 显式注册。这是默认路径。
2. **MCP 进程 / HTTP**：第三方能力的第一等公民。一个 MCP server 对内核来说就是一个 plugin。stdio 与 Streamable HTTP 都要支持。
3. **清单约定**：每个插件有 `plugin.yaml`：id、version、kind、provides、injects、permissions、config schema。

Go 内核最小接口必须先写出来再写业务：

```go
type Plugin interface {
    ID() string
    Manifest() Manifest
    Apply(ctx Context) error // 注册服务 / 事件 / 路由 / 工具
}

type Context interface {
    Config() Config
    Logger() Logger
    Inject(name string) (any, bool)
    Provide(name string, svc any)
    On(event string, handler any) (unsubscribe func())
    Emit(event string, payload any) error
    Effect(disposer func())
    Host() HostAPI // 受限：存储、任务、会话、模型网关、对象存储
}
```

用 typed registry 扩展能力，而不是改内核枚举。例如 `model.Registry.Register(ModalityImageEdit, provider)`。新模态只加 provider。

---

## 4. 技术栈锁定

不要自行更换，除非缺了无法完成。

### 后端

- Go 1.24+
- HTTP：`chi` + 标准 `net/http`
- PostgreSQL 16
- `pgx/v5` + `sqlc` + `golang-migrate`
- 向量：`pgvector`
- 任务队列：`riverqueue/river`（Postgres 当队列，第一版不要 Redis）
- 对象存储：S3 API，本地 MinIO；媒体禁止长期以 base64 进数据库
- 实时：WebSocket 推送任务进度、画布保存回声
- 日志：`log/slog`，JSON
- 配置：env + YAML profile
- OpenAPI：Agent 门必须有 spec
- 测试：`testify` + `testcontainers-go`（Postgres）

### 前端

- React 19 + TypeScript + Vite（不要 Next.js / Vinext）
- TanStack Router + TanStack Query + Zustand
- Tailwind CSS 4
- Radix UI + shadcn / Base UI
- `motion`（克制使用）
- 无限画布：自研相机 + `@xyflow/react` 管节点 / 边 / 选择 / 连线。不要用 tldraw 当主画布
- `cmdk`、`sonner`、`lucide-react`
- 字体：Geist / Geist Mono + 显示用衬线（Instrument Serif 或类似）
- 暗色为默认。深色影棚气质：低对比环境、卡片有材质、选中有明确光边

不要上 Three.js 做第一版装饰。

### 本地开发

根目录 `docker-compose.yml`：PostgreSQL（带 pgvector）+ MinIO。

一条命令起依赖、migrate、Go API、Vite。根 README 重写，只描述新架构。

建议目录：

```text
apps/web/                 # Vite 前端
apps/api/                 # Go 主程序
internal/kernel/          # Context / plugin host / profile
internal/plugins/         # 官方插件
packages/plugin-sdk/      # 插件 Manifest 与公共 schema
migrations/
deploy/docker-compose.yml
prompts/                  # 分节 Prompt 模板与正反例
skills/                   # 内置 Skill 包
```

旧 `web/` `server/` 可以删也可以先移到 `legacy/`，新应用不得 import 它们。

---

## 5. 分模块规格

每个模块都是插件，同时有产品表面。

### 5.1 模型接入（详见附录 B）

统一 Generation 契约，覆盖 chat / image / image_edit / video / tts / music / embedding / ASR。

统一任务对象 `GenerationJob`：

- id, project_id, node_id, modality, provider, model, input_json, input_asset_ids, status
- progress 0–100, stage（queued / running / polling / finalizing）
- output_asset_ids, error_code, error_message
- usage（tokens / duration / pixels / seconds）
- request_hash 用于幂等
- provider_request_id / provider_response_id
- prompt_id + prompt_version
- created_by（user | agent | workflow | skill）
- origin_job_id（remix / 续写时锁定原渠道）

禁止前端直连模型。禁止每个页面自己拼 prompt 然后 fetch 供应商。

### 5.2 Prompt（详见附录 A）

Prompt 是一等资源。节点上保存的是用户可见的创作提示词，和模型看到的系统提示词分离。每次真正发给模型的内容必须能从会话日志重建。

### 5.3 Skill

Skill 不是首页卡片文案。它是可安装的能力包，对人可点，对模型可调。

```text
skills/story-short/SKILL.md
skills/story-short/skill.yaml
skills/story-short/prompts/
skills/story-short/workflow.json   # 可选：默认画布模板
skills/story-short/assets/
```

- `SKILL.md` 给模型看
- `skill.yaml` 给产品看：name、category、summary、needs、pipeline、kind、style、ratio、modelInvocable、userInvocable、required modalities、canvas template

注册表必须：

- 多 provider 合并：内置包、用户库、数据库安装记录
- 按需加载正文，列表不读全文
- 调用策略：`modelInvocable` / `userInvocable`
- 重名有明确裁决

内置技能至少移植现有语义：故事短片、拉片复刻、九宫格、二次元反转、电影感、角色三视图、周边、多视角场景、商品展示、游戏买量、音乐 MV、自媒体故事。第一版先做 3 个真正能跑通画布模板的：**故事短片、角色三视图、商品展示**。其余可先是目录条目 + 模板草稿。

Skill 运行 = 把模板节点铺上画布 + 把指令注入 Agent + 可选自动开跑工作流。不要只填一个 textarea。

### 5.4 智能体

Agent 循环本身也是插件，可替换。默认一个创作向 loop：

读会话日志 + 画布投影 + 记忆 + 可用工具 / Skill / MCP → 调 chat 模型 → 工具调用（生成、改节点、写记忆）→ 直到结束或等待用户。

必须有：

- 会话：append-only event log。模型看见的一切都来自 log 的投影。
- 节点级对话：选中节点时 Composer 的 Agent 模式写入该节点 thread，同时可升格为项目导演 thread。
- 专家 Agent 作为 preset：艺术总监、编剧、角色设计师、场景师、分镜师、动画师、剪辑师、音效师。切换节点自动切换默认 preset，用户可覆盖。所有专家共享同一份场景图。
- 工具：读 / 写画布节点、创建节点、连线、提交生成任务、查询任务、搜索素材、加载 Skill、检索记忆、调用 MCP。
- 取消、重试、幂等。同一 request_id 不重复提交供应商。
- Trajectory 可查：第一版做 API + 简单 JSON 查看即可。

画布上下文投影：每次 turn 把当前选中节点、相邻节点、关联角色 / 场景、项目风格 / 画幅、最近生成资产摘要注入，而不是把整图 JSON 塞进模型。

### 5.5 MCP

ORAFO 同时是 MCP Host 和 MCP Server。

作为 Host：用户可添加 MCP server（stdio 或 URL）；tools / resources / prompts 映射进工具注册表；会改画布或触发生成的 tool 要用户授权。

作为 Server：创建项目、列项目、读画布摘要、在节点上发送创作指令、上传参考、查任务、取结果 URL。让外部 Agent 能一句话开项目并拿到画布链接。

用成熟 Go MCP SDK，不要手写不完整 JSON-RPC。浏览器 WebMCP 只作为可选增强。

### 5.6 记忆

记忆可检查、可编辑、可删除，禁止黑盒。分层：

1. **user**：审美、常用风格、常用画幅、忌口
2. **project**：角色锁定、色板、禁忌、已做决定
3. **workflow**：某条流水线的默认模型与参数
4. **correction**：用户改过 AI 的地方

实现：Postgres + pgvector。写入要有来源：explicit / extracted（须用户确认）/ system。Agent 注入必须在会话日志里留下 `memory/inject` 事件。UI：设置里有记忆面板，四类可切换，能启用 / 停用单条。

### 5.7 画布（详见附录 C）

画布是主工作区。数据改为正规化：Project、Canvas、Node、Edge、Asset，不要再用一个 Project JSON 塞 script/characters/scenes/shots。

### 5.8 工作流

两层，不要做成两套互不相认的系统：

1. 画布即工作流：节点 + 边就是 DAG。执行器按边依赖提交 GenerationJob。改上游，可选择级联重跑下游。
2. 可保存工作流：把一组节点模板 + 默认模型参数存成 Skill 或 WorkflowDefinition。

执行器由 River worker 跑。支持 fan-out、人工卡点（某节点需要用户选一张图再继续）。不要引入 Temporal。不要做通用编程式节点市场。

### 5.9 项目 / 素材 / 灵感

- 项目 CRUD、搜索、收藏、复制、删除
- 素材库：上传到 MinIO，按类别，可拖到画布
- 灵感：第一版可用种子数据
- 上传限制可配置，默认 20MB；图片转预览；视频只存对象

---

## 6. 数据模型

最小表（可拆分，概念不能少）：

- users, api_keys
- projects, canvases, nodes, edges
- assets（bucket/key/mime/width/height/duration/sha256）
- skills, skill_installs
- prompts, prompt_versions, prompt_renders
- memories（layer, content, embedding, source, project_id nullable）
- sessions, session_events（JSONB，append-only）
- generation_jobs, job_events
- channels, model_routes
- mcp_servers
- plugins / plugin_configs
- workflows, workflow_runs

硬规则：

- UUID 主键
- 业务表有 created_at / updated_at
- 媒体只存 asset id
- session_events 不更新、不删除（最多 tombstone）
- embedding 维度由 embedding provider 声明并写进配置

---

## 7. API

REST 前缀 `/api`。WebSocket `/api/ws`。

必须有：

- `GET /api/health`
- 项目与画布、节点、边的 CRUD（节点增量 patch，不要每次 PUT 整个项目）
- `POST /api/generate` 创建任务
- `GET /api/jobs/:id`
- `POST /api/agent/turns` 在项目 / 节点上开一轮 Agent（可流式：SSE 或 WS）
- Skill 列表 / 详情 / 安装 / 运行
- 记忆 CRUD
- 素材上传（预签名 URL 直传 MinIO，API 只收完成回调）
- 渠道 / 模型路由配置（密钥不回传）
- MCP server CRUD + test connection
- Agent OpenAPI：`/openapi.json` + `/api/agent/*`

错误统一 `{ error: { code, message } }`。前端类型从 OpenAPI 生成，禁止两边手写漂移的 interface。

---

## 8. 前端页面与设计

1. 工作室首页（输入中心）
2. 项目列表
3. 技能库与技能详情
4. 素材库
5. 灵感（可简）
6. 画布工作台（核心，70% 精力）
7. 设置：模型渠道、MCP、记忆、插件 profile

设计要求：影棚，不是 Notion，不是 Vercel 后台。大画布、少边框、选中态极强。首页可以有设计感，工作台以效率为先。所有生成态、空态、失败态要设计。快捷键优先。

---

## 9. 实现顺序

### 阶段 0：骨架

新目录、compose、Go chi 空服务、Vite 空壳、migrate、health、kernel（Context、plugin 注册、profile）、官方插件：http、db、storage、jobs、session。

验收：`docker compose up` + API health + 前端能打开。

### 阶段 1：项目与画布（无真实模型）

用户 / 项目 / 节点 / 边。前端画布：相机、节点、连线、选择、Composer、撤销。mock 生成：点节点能出一张 mock 图并写入 asset。

验收：故事短片模板能铺开，拖线关联，刷新不丢。附录 C17 的前半条开始逐项勾。

### 阶段 2：模型网关

GenerationJob + River worker。openai-compat + mock。chat / image / image_edit / embedding 跑通。video / tts / music / asr：接口 + mock，真实 provider 可只接一个或保持未配置。

### 阶段 3：Agent + Prompt + Skill

session log、agent loop、节点对话真正改节点。技能库接真实 Skill 包。故事生成写入正规化节点，保留已有 id（不要丢用户已有节点）。

### 阶段 4：记忆 + MCP 两扇门

记忆面板与注入。MCP host。MCP / OpenAPI server 给外部 Agent。

### 阶段 5：工作流批量

脚本节点批量分镜 / 出图 / 图生视频。级联重跑。至少一个可保存工作流。

每个阶段结束必须：测试通过、README 更新、演示路径可操作。不要堆未接线的 UI。

---

## 10. 工程约束

- 先写接口和失败路径，再写快乐路径。
- 生成全部异步。HTTP 只返回 job id。
- 密钥只在服务端。前端最多有「已配置 / 未配置」。
- 所有模型请求可追溯到 session_event 或 job。
- 中文 UI。代码、提交说明、标识符用英文。
- 不要提交 `.env`、真实 key、MinIO 数据、`node_modules`、构建产物。
- 测试至少覆盖：plugin 加载与卸载、项目节点 CRUD、job 状态机、prompt 渲染哈希、skill 注册合并、记忆 CRUD、agent 一轮 mock 工具调用。

---

## 11. 明确不做（第一版）

- 计费、额度商用后台
- 多人光标协作
- 训练 / 微调
- 移动 App
- 自动执行未授权的本地 shell
- 像素级山寨 LibTV / Miora / ComfyUI 皮肤
- 复制 `Claude-Fable-5.1.md` 原文

---

## 12. 完成定义

1. 本地一条命令起全套。
2. 人能从首页一句话进入画布，用内置「故事短片」技能得到剧本 / 角色 / 场景 / 分镜，并对分镜出图。
3. 换一个 mock / openai provider 只改配置，不改业务代码。
4. 增加一种新画布节点类型只加前后端插件，不改 kernel。
5. 记忆面板能增删改，并且下一轮 Agent 能引用。
6. 外部可用 API token 创建项目并查询任务。
7. 没有把媒体 base64 进 Postgres。
8. 会话日志能解释某次出图为什么是这些 prompt。
9. 附录 C17 的 10 条画布验收全部可手动点出来。

---

## 13. 现在就做

从阶段 0 开始。先给出将要创建的目录树和 plugin 清单，然后直接改仓库。不要只出设计文档。若现有文件与新架构冲突，删除或移到 `legacy/`，不要兼容旧草稿格式。

---

# 附录 A. Prompt 模块

按 Claude Fable 的**结构**写，用 ORAFO 自己的内容。不要抄 `Claude-Fable-5.1.md` 原文。

Prompt 不是节点上的一串字符串，而是「按回合组装的分层文档」。

### A1. XML 分节，可单独版本化

每一段系统提示都是独立 section，有 id + version + hash。组装顺序稳定，可按 Agent preset / 节点类型增减。

建议节：

| 节 | 内容 |
|---|---|
| `<orafo_identity>` | 产品与角色 |
| `<studio_rules>` | 画布编辑规则（点谁改谁、不丢已有节点、一致性） |
| `<agent_role>` | 当前专家 |
| `<skill>` | 当前加载的 SKILL.md 全文（按需，不预装全部） |
| `<tools>` | 工具目录：WHEN TO USE / DO NOT / 输入输出 schema |
| `<canvas_projection>` | 本回合画布投影 |
| `<memory_listing>` | 只注入目录（id + 一层 + 一行摘要），正文用工具再读 |
| `<preferences>` | 用户显式偏好 |
| `<output_contract>` | 结构化输出 schema |
| `<examples>` | 正反例，带 rationale |

### A2. 注入块 vs 耐久指令

耐久指令来自 PromptTemplate 表。每回合变化的是注入块：canvas_projection、memory_listing、job 状态、当前 Skill。任何进入模型的字节都必须能从 session_events 重建。改了注入块就要新事件，禁止偷偷改历史。

### A3. Skill 先读再动手

Agent 在创建 / 改画布、跑工作流之前，必须先加载相关 SKILL.md。

工具：`list_skills`、`load_skill`。

系统提示里用短例子说明何时读哪个技能：

- 用户：把这句话做成短片 → 先 `load_skill(story-short)`
- 用户：出角色三视图 → 先 `load_skill(turnaround)`
- 用户：复刻这段参考视频 → 先 `load_skill(remake)`

禁止凭训练数据直接开跑。Skill 编码的是环境约束（节点类型、模型模态、输出 schema）。

### A4. 工具说明书

每个工具描述必须包含：一句话做什么、何时用、何时不用、和相邻工具怎么分工。用短例子，不用空话。

例如 `canvas_update_node`：选中已有节点且用户要改这一格时用；不要在用户明确「新增镜头」时拿去覆盖。

### A5. 记忆：目录注入 + 按需读取 + 只记用户说过的

对照 Fable memory filesystem 的产品逻辑，存储用 Postgres + pgvector，不要给模型一个可写根盘。

- 每回合注入 `<memory_listing>`
- 正文用 `memory_read`；用户可见这次调用
- 写入：用户明确「记住 / 改掉 / 忘掉」才当场写；自动抽取只许对 project 的角色锁定 / 风格 / 禁忌，且要用户确认
- 每条记忆标注 `[stated]`（用户说的）或 `[confirmed]`（用户确认的抽取）。禁止把模型推断写成事实
- 应用校准：能改变这次创作决策才注入；装饰性「我记得你」禁止
- 会话日志必须留下 `memory/inject` 事件

### A6. 正反例（必须写进创作 Agent）

放在 `prompts/examples/` 当 PromptTemplate。

**例 1 点谁改谁**

用户选中「人物 1」说：把外套改成旧红色。

- 好：只改该角色节点的 prompt / 设定，并说明关联分镜还没出图的会跟着走。
- 坏：重写整个剧本、删掉人物 2、把所有分镜重排。

**例 2 故事生成不丢节点**

画布已有角色 id A、B 和 6 个分镜。

- 好：返回的 characters / scenes / shots 必须包含已有 id，只更新文案；新增用新 id。
- 坏：丢掉已有 id，导致前端卡片错位。

**例 3 连线语义**

用户把角色卡拖到分镜 03。

- 好：建 `character_ref` 边，分镜生成时把该角色设定和参考图当作约束。
- 坏：把角色图当成分镜首帧视频。

**例 4 框选局部改图**

用户在图片节点上框了手，说：手套改成皮质。

- 好：走 image_edit，mask = 选区，原图 + 指令；不重绘整张除非用户要求。
- 坏：文生图覆盖整张。

### A7. 专家 Agent 系统提示要短、可替换

对应 OiiOii 的专家，做成 preset 插件，不写死在 loop 里。点到哪类节点，默认切换对应 preset；用户可锁死某个 Agent。

### A8. Prompt 渲染记录

每次请求写 `prompt_renders`：section ids、skill id、memory ids、canvas snapshot hash、最终 messages hash。出图 / 出视频必须能回答「模型到底看到了什么」。

---

# 附录 B. 模型接入模块

对照 `new-api`：渠道 + 协议转换 + 同步 Relay + 异步 Task。ORAFO 的模型模块必须是同类东西。对内给画布 / Agent，对外可暴露 OpenAI 兼容入口（可选）。

不要把 new-api 的计费、充值、支付、分销、Discord 登录当产品功能搬过来。

### B1. 三个核心对象

- **Channel**：一种上游连接。type、base_url、key、权重、状态、支持的模态、超时、重试次数。本地 mock 也是渠道。
- **ModelRoute**：客户端模型名 → 渠道 + 上游模型名 + 默认参数 + 模态。
- **GenerationJob**：所有非即时 chat 都落任务。chat 流式可以同步，但同样写 usage 与 session 事件。

### B2. 两路执行

**同步 Relay（秒回）**

- chat completions / responses
- embeddings
- 小图生成（若上游同步）
- ASR / TTS（若上游同步）

**异步 Task（提交 + 轮询）**

- 视频、长图、音乐、部分图编辑、供应商队列
- 对标 `new-api/plugins/tasks`：kling、sora、vidu、jimeng、hailuo、doubao、sunoapi、veo 等槽位
- 契约学习 `new-api/docs/plugin-api`：插件只做「把 ORAFO 请求译成上游 HTTP、把上游响应译成任务状态和产物」；Host 拥有选渠道、发 HTTP、重试、轮询、存任务、签发产物 URL。插件不准自己 fetch、不准算价格。

第一版可用 Go 官方 adaptor，不必上 Sobek JS 插件。接口必须留成：

```text
BuildSubmit(req) -> RequestDescriptor
ParseSubmit(resp) -> {upstreamTaskId, immediate?}
ParsePoll(resp) -> {status, progress, artifacts[]}
ListArtifacts(task) -> [{key, type, mime}]
```

### B3. 协议层

- 内部统一 DTO：Chat / Image / ImageEdit / Video / TTS / Music / Embedding / ASR
- 文本协议转换：优先直接依赖 `new-api` 的独立模块 `relaykit`（OpenAI Chat ⇄ Responses ⇄ Claude Messages ⇄ Gemini），不要手写一套残缺转换器
- 图像：OpenAI images generations + edits；预留 Midjourney 类渠道槽位
- 音频：transcriptions / speech
- 视频：统一成 Task，再映射 Sora / Kling / Vidu / 即梦 / 海螺 等 adaptor
- 音乐：Suno 类 adaptor 槽位
- 上游失败：渠道加权随机 + 同模型其他渠道重试。第一版不做计费，但必须记 usage：tokens、秒数、张数、分辨率

### B4. 第一批 adaptor

| 模态 | 官方 adaptor | 无 key 时 |
|---|---|---|
| chat | openai-compat + 可选 anthropic / gemini（经 relaykit） | model-mock |
| image | openai-compat images | mock 占位图 |
| image_edit | openai images.edit 或同等网关 | mock |
| video | 至少一个真实槽位 + mock | mock 或明确未配置 |
| tts | openai audio/speech | mock wav |
| music | sunoapi 槽位可空 | mock |
| embedding | openai embeddings，写入 pgvector | mock 固定维向量 |
| asr | openai transcriptions | mock 文本 |

渠道配置在设置页：只显示已配置 / 未配置，密钥不回传前端。

### B5. 产物

- 上游文件经 Host 拉回 MinIO，或签发可过期的代理 URL
- 画布节点只存 asset_id
- 任务成功后 `listArtifacts`，给前端的是 Host 能力 URL，不是供应商带 key 的原链
- Remix / 续写：视频任务可基于 `origin_job_id` 锁定原渠道（new-api `ResolveOriginTask` 的语义）

### B6. 调用方式

页面和 Agent 只调：

```http
POST /api/generate
{ "project_id", "node_id", "modality", "model", "input", "refs": [] }
```

或 Agent 工具 `submit_generation`。返回 `job_id`；进度走 WebSocket `job.progress`。

---

# 附录 C. 画布功能规格

画布不是三种产品的拼盘。分层借用：

| 来源 | 拿走什么 |
|---|---|
| OiiOii | 点谁改谁、Composer、专家共享场景图、并行任务、单镜重做、非破坏剪辑 |
| LibTV | 五类媒体节点、边的参考语义、脚本表批量、/ 工具、打组、跨画布复制 |
| ComfyUI | 队列、脏子图缓存、Mute / Bypass、组、节点搜索、执行快捷键 |
| 当前 ORAFO | 气质、快捷键、点空白保留选中、分镜条 |

一句话：无限画布是摊开的制片桌。卡片是素材和镜头；连线是参考关系；选中卡片才能说话；Agent 读画布上下文改这一格；工作流执行只重跑脏子图。

## C1. 视口与相机

必须：

- 无限平移：空格拖、手型工具（H）、中键拖、触控板滚轮平移
- 缩放：Ctrl/Cmd+滚轮、Alt +/-、右下角缩放条；以光标为锚
- 适应画布 `F` / Cmd+0；适应选中（无选中则全部）
- 点状网格，缩放时网格间距跟着走；可选吸附（16px）
- 小地图可选，第一版可只做「适应」
- 性能：只渲染视口附近节点；边在选中或「显示全部连线」时绘制
- 禁止在输入框聚焦时抢快捷键

## C2. 选择、多选、框选

必须：

- 单击节点：选中并打开 Composer
- 单击空白：**保留当前选中**。不要学 Figma 点空白就清空，除非按 Esc
- 拖空白：框选。阈值 8px，避免误触
- Shift / Cmd 加选；Cmd+A 全选
- 多选后可一起移动、复制、删除、打组、批量生成
- 选中态：强光边。未选中连线变淡；选中节点的入边出边高亮

## C3. 节点类型

节点由前端插件注册。第一版内置：

**制片对象（OiiOii，默认故事模板会铺这些）**

- `script` 剧本：故事、结构、对白；可展开为脚本表
- `character` 角色：设定、参考图、三视图槽
- `scene` 场景：空间、光线、天气、可复用场地
- `shot` 分镜：画面、时长、运镜、关联角色 / 场景、静帧、视频槽

**媒体对象（LibTV）**

- `text` 文本：大纲、提示词、台词
- `image` 图片：上传或生成；可多版本
- `video` 视频：上传或生成
- `audio` 音频：旁白、BGM、音效

**执行对象（ComfyUI 语义，UI 要克制）**

- `generate` 生成器：绑 modality + 模型 + 参数，输入来自入边
- `note` 注释
- `group` 组（视觉容器）

每个节点至少有：id、type、title、frame `{x,y,w,h}`、data、status（idle / queued / running / succeeded / failed）、preview_asset_id、prompt_text、messages[]、generation 元数据。

卡片按类型有不同外形：角色偏竖版设定、分镜跟项目画幅、剧本横版文本。

## C4. 增删改节点

**创建**

- 左侧加号菜单
- 双击空白：节点快速搜索面板（ComfyUI Double-Click）
- 右键空白：添加镜头 / 人物 / 场地 / 图 / 视频 / 音频 / 文本
- 拖入文件：图片 → image，视频 → video，音频 → audio，JSON → 导入子图
- 粘贴剪贴板图片
- 快捷键 `N`：新镜头
- Skill 运行：按模板批量铺节点

**编辑**

- 点卡片改标题、提示词、时长、运镜
- 项目设置升级为检查器：风格、画幅、故事
- 节点可锁定位置（ComfyUI Pin）

**删除**

- Backspace 删除选中；剧本节点不可删光；至少保留一个分镜
- 右键「跳过 / 暂停」对应 ComfyUI Bypass / Mute
  - Bypass：当作节点不存在，线穿过去，下游仍可跑
  - Mute：输出空，下游不跑

**复制**

- Cmd+D 或 Cmd+C/V：复制节点；默认不带未选中节点的入边
- Cmd+Shift+V：粘贴并保持与未选中源的连线
- 跨项目粘贴：带边一起（LibTV 跨画布复制）

## C5. 连线与数据流

边不是装饰。每条边有 kind，决定下游怎么用上游。

| kind | 含义 | 典型 |
|---|---|---|
| `prompt_ref` | 上游文本当提示词 | text/script → image/shot |
| `character_ref` | 角色约束 | character → shot |
| `scene_ref` | 场地约束 | scene → shot |
| `style_ref` | 风格参考 | image → generate |
| `first_frame` | 图生视频首帧 | image → video |
| `last_frame` | 尾帧 | image → video |
| `video_ref` | 参考视频 / 拉片 | video → script |
| `audio_ref` | 配乐 / 对口型 | audio → video |
| `mask_ref` | 局部编辑遮罩 | mask → image_edit |

必须：

- 从节点圆点拖线；合法目标高亮，非法松手取消
- 选中才画相关边；可切换「显示全部」
- 多参考：同一输入槽多条入边，prompt 里用 `@1 @2` 按入边顺序引用
- 端口有类型：IMAGE / VIDEO / AUDIO / TEXT / MASK / CONDITION。类型不匹配不能连
- Alt+点击端口：断开该槽全部线
- 线可重定位

## C6. Composer：点谁改谁

底部一条对话框永远跟着 primary 选中节点。

两个模式：

- **Agent**：自然语言。系统自动选专家 preset，读画布上下文，改这一格或经用户确认扩散。
- **Prompt**：用户直接编辑发给模型的提示词并「生成」。

必须：

- 顶部分镜条：当前镜头序列，可拖排序，`[` `]` 上一镜下一镜
- Cmd+Enter 发送 Agent；`G` 生成选中（Prompt 模式）
- 节点历史对话显示在卡片或 Composer 折叠区
- Agent 回复写入 messages，并把结构化补丁打到节点；禁止只聊天不改画布
- 多任务并行：改角色图、改场景、生视频可同时 queued。每个节点独立 status，不锁整块画布
- 一致性：改角色后，询问是否刷新已关联且未锁定的分镜；已锁定或用户已手改的不自动覆盖

## C7. 脚本节点与批量

`script` 节点不只是文本卡，要有「脚本表」视图。

字段：镜号、画面描述、角色、场景、景别、运镜、时长、参考图、状态。

三种生成入口：

- 剧情 / 剧本 → 分镜表
- 角色 → 分镜表
- 参考视频 → 拉片分镜表（拆镜头语言、节奏）

然后：

- 勾选若干行 →「生成分镜图」：批量建 / 更新 shot + image，选模型、风格、画幅、分辨率
- 「批量图生视频」：对已有静帧提交 video job
- 也可不批量：从静帧拉 `first_frame` 到单独 video 节点，精细控制首尾帧

这是主验收路径，不是插件彩蛋。

## C8. 生成队列与脏子图执行

画布图 = 可执行 DAG。

必须：

- 全局队列：queued / running / history。快捷键 `Q` 开队列，`H` 开历史（右侧抽屉即可）
- 取消当前生成；取消单个节点任务
- 输出缓存：节点输出按「类型 + 入边资产 hash + 参数」做指纹。只重跑变化节点及其下游
- 进度：节点上进度条 + 阶段文案
- 失败：节点变失败态，可重试，错误可读
- 预览：运行中可先出低清预览（有则用，没有就转圈）

不要第一版做 ComfyUI 的 VRAM / 模型卸载。ORAFO 跑的是云端任务。

## C9. 节点工具条

选中后出现。按节点类型显示，不要做成上百个实验室节点。

**图片节点**

重生成、图编辑（框选 / 涂抹 mask）、局部替换、去背、超分、多角度、九宫格、25 宫格故事板、三视图展开、锁定为角色参考、加入素材库、下载。

框选编辑：进入 region 模式，自然语言 + mask → image_edit。

**视频节点**

图生视频、文生视频、首尾帧、参考视频、延长 / 续写（remix origin_job）、单镜重做、抽取首帧到 image 节点。

**音频节点**

TTS、音乐、上传、对齐到分镜时长。

**脚本 / 分镜**

生成分镜表、批量出图、批量出视频、预览序列。

生成器输入框支持 `/` 命令面板：列出当前节点可用的 Skill 与工具。

## C10. 组、模板

第一版必须：

- Cmd+G 打组；组可命名、一起移动、整组执行
- 把当前选区「保存为 Skill / 工作流模板」：存节点骨架 + 默认模型 + 边 kind，不含用户项目记忆
- 从模板实例化到新项目或当前画布

可第二阶段：可复用子图、App Mode 精简 UI。

## C11. 时间线 / Filmstrip / 预览

必须：

- 底部分镜条与 shot 顺序同步，拖动排序改预览顺序
- 预览播放：按时长切静帧；有视频则播视频
- 单镜重做后时间线自动对齐（非破坏剪辑）

后续可接「视频合成」：多 video + audio 出成片节点。第一版可只拼接到预览。

## C12. 素材、参考、拉片

- 左侧「我的素材 / 项目资产」
- 拖到节点当参考或创建新节点
- 拉片：上传参考视频到 video 节点 → 连到 script（`video_ref`）→ 生成分镜表
- 角色 / 场景参考图可上传多张，生成时作为约束，不丢失

## C13. 历史、撤销、导入导出

- 本地撤销栈 ≥ 40；服务端以节点 version 为准
- Cmd+Z / Shift+Cmd+Z
- 导出项目 JSON（节点 + 边 + 资产引用，图走 URL / asset id，禁止巨型 base64）
- 导入 JSON 生成新项目
- 节点上保存 seed / request_id。从成品反推工作流可第二阶段

## C14. Agent 在画布上的工具

给模型，不是给用户额外学一套：

`list_nodes`、`get_node`、`update_node`、`create_node`、`connect_nodes`、`disconnect`、`select_nodes`、`submit_generation`、`get_job`、`load_skill`、`memory_read`、`apply_script_table`、`layout_pipeline`

Agent 改画布必须经过这些工具，这样每步都进 session log。

## C15. 快捷键

必须实现并写进 `?` 面板。输入框聚焦时字母键无效。

| 键 | 行为 |
|---|---|
| `V` | 选择 |
| `H` | 手型 |
| 空格 | 临时手型 |
| 拖空白 | 框选 |
| 单击空白 | 保留选中 |
| `F` / Cmd+0 | 适应 |
| `N` | 新镜头 |
| `/` | 技能或节点命令 |
| `G` | 生成选中 |
| `[` `]` | 上一镜 / 下一镜 |
| 方向键 | 微调，Shift 大移 |
| Cmd+A | 全选 |
| Cmd+D | 复制 |
| Cmd+Z / Shift+Cmd+Z | 撤销 / 重做 |
| Cmd+Enter | 发送 Agent |
| Backspace | 删除选中 |
| Cmd+G | 打组 |
| Cmd+M | Mute |
| Cmd+B | Bypass |
| `P` | 锁定位置 |
| `Q` | 队列 |
| `H` | 历史 |
| `?` | 快捷键 |
| 双击空白 | 节点搜索 |
| Esc | 退出框选编辑 / 连线 |

## C16. 明确不要做成的画布

- 不要做成纯 ComfyUI：用户不应先学 KSampler
- 不要做成纯白板 tldraw
- 不要像素抄 LibTV 皮肤
- 不要把专家 Agent 做成 7 个聊天窗口；是一个 Composer + 自动切换角色
- 不要每次全量 PUT 整个项目 JSON

## C17. 画布验收清单

全部要可手动点出来：

1. 首页一句话进画布，故事短片模板自动铺剧本、2 角色、2 场景、若干分镜，并按流程排好。
2. 点角色卡切到角色设计师 Agent，说「外套改红」，只改该卡；关联分镜提示词带上新约束。
3. 从角色拖线到分镜，边为 `character_ref`；生成该分镜时请求里带角色图。
4. 脚本表勾选 4 镜批量出图，4 个 job 并行，节点各自转圈，失败可单镜重试。
5. 改一格提示词再生成，只重跑该节点及下游，上游角色图不重新生成。
6. 图片框选局部改，走 image_edit。
7. 静帧拉 `first_frame` 到视频节点，提交异步视频任务，进度经 WS 更新。
8. 撤销 / 重做、复制节点、JSON 导出再导入不丢结构。
9. 无模型 key 时 mock provider 仍能走完上述路径，结果带 mock 标记。
10. 按 `?` 能看到快捷键，且与真实行为一致。

---

# 参考对照（给实现者，不要写进产品 UI）

| 参考 | 拿走 | 不要拿走 |
|---|---|---|
| DeepSeek Harness | Context、seam、profile、会话只追加、循环可替换 | TypeScript / Cordis 源码 |
| Claude Fable 提示词 | 分节组装、Skill 先读、记忆目录、工具说明书、正反例 | 原文与 Anthropic 条款 |
| new-api | Channel、Relay / Task 分离、relaykit、submit / poll / 产物、渠道重试 | 计费、支付、分销后台 |
| OiiOii | 点谁改谁、Composer、7 专家共享场景图、并行、单镜重做 | 固定黑盒流水线 |
| LibTV | 五类节点、边的参考语义、脚本表批量、/ 工具、打组 | 皮肤和模型堆砌 |
| ComfyUI | 队列、脏子图缓存、Mute / Bypass、组、节点搜索 | KSampler 实验室 UI |
| Miora | 框选局部改、记忆可检视、Skill 打包工作流 | 像素皮肤 |
