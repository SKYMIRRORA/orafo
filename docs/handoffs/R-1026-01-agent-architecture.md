# R-1026-01 智能体架构咨询交接

## 任务与分工

| 字段 | 本轮记录 |
| --- | --- |
| 需求编号、来源 | R-1026-01，2026-10-26 当前用户对话 |
| 目标与完成标准 | 解释 prompt、function calling、ReAct、上下文工程、harness 与 Claude Code/Codex 的关系、架构和设计依据 |
| 五档进度 | 只定规则，咨询研究记录，不代表产品功能已实现或接入 |
| 系统位置与实际接入 | R-1023-04 系统关联检查不适用，本轮纯咨询，没有新增 ORAFO 模块或接入设计 |
| 未授权与未验收 | 用户没有授权产品实施；本次未做业务接线、模型调用或部署 |
| 负责人、机器、工具 | 根代理集成；研究子代理仅撰写本交接；当前 Windows 工作区 / Codex |
| 更新时间 | 2026-10-26，Asia/Singapore |
| 协作方式 | 根代理分配的隔离工作树内并行；其他公共记录与 Git 由根代理串行处理 |
| 工作树 | C:/Users/qianye/.codex/worktrees/agent-architecture-notes/orafo |
| 开始基线 | 65efd8a2，GitHub origin/master |
| 主仓 | origin=https://github.com/SKYMIRRORA/orafo.git，日常不推 Gitee |
| 本子任务修改范围 | 仅本交接文件；不提交、不推送 |

## 关键对话上下文

- 用户原话节选为“智能体进化过程 从之前的提示词 函数调用 react 上下文 harness 到现在的claudecode codex这样能处理复杂任务 具体的架构是啥 怎么设计的”。
- 本记录是当前这一条咨询与公开资料的摘要，没有导出完整聊天。
- 代理将这里的 react 按智能体领域的 ReAct 理解，涉及推理与行动交替；不指前端 React 框架。
- 用户询问演进与架构，没有要求在 ORAFO 开发一个新智能体系统。
- 下面的通用架构是代理综合，不能写成两家厂商完整私有实现，也不是用户已选的实施方案。

## 公开事实与工程综合

公开文档支持以下结论。

1. Claude Code 官方将模型周围提供工具、管理上下文的软件层称为 agentic harness。
2. 它公开的工作循环是收集上下文、采取行动、验证结果，再根据反馈继续。
3. Claude Agent SDK 提供与 Claude Code 相同的代理循环、工具与上下文管理，并开放权限、会话、hooks 等控制能力。
4. Codex CLI 官方说明它可以检查代码、编辑文件、运行本机工具，并支持会话续接、工具连接、权限与子代理。
5. 两者都是产品与执行环境的组合；不能把产品名称直接等同于单个模型名称。

为解释设计，可以把通用系统整理为下列循环；这张循环是工程综合。

```text
用户目标与验收条件
    ↓
组装本轮上下文 → 模型判断下一步
    ↑                 ↓
记录状态与证据 ← 工具结果 ← 权限检查与工具执行
    ↓
核验结果；未完成继续，需人输入则等待，完成则交付
```

模型输出工具名称和参数；运行时负责实际执行、权限、超时、取消和结果回送。
循环外还需要会话存储、产物、预算、错误恢复和评测；子代理按任务需要加入。
这些机制让一次任务可以包含多轮反馈与修正，仍不能保证任意复杂任务都成功。

## 上下文、状态、验证与恢复

- 上下文工程管理每轮模型实际看到的信息，包括规则、工具定义、历史、检索内容与执行结果。
- Claude Code 公开采用项目规则预加载，加上 glob、grep、文件读取等按需探索；不要求先把整个仓库塞入上下文。
- 长任务可以结合会话压缩、外部结构化笔记与独立子代理上下文；压缩有信息损失，不能充当全部任务状态。
- 通用实现宜区分对话历史、当前工作上下文、任务状态与权威产物；摘要不能覆盖原始完成证据。
- 子代理可以隔离大量搜索与日志，返回摘要；主代理仍需整合结果、处理依赖并检查最终目标。
- 验证要检查目标行为与实际产物；模型说“完成”只是一条输出，不能独自构成验收。
- Anthropic 长任务研究示例使用初始化、功能验收清单、逐项实现、真实测试、Git 与进度文件接续工作。
- 该示例是公开实验方案，不能说成 Claude Code 每个任务都固定采用初始化代理加编码代理。
- 文件检查点主要帮助恢复本地编辑；远程数据库、API 和部署副作用不能靠文件回滚撤销。
- 通用业务实现涉及外部写入时，还需设计幂等、真实回执与不确定结果查询；这些是工程建议，未在本项目实施。

## 关键误解

- 这些术语属于不同层次，并非一代完全替换上一代；提示词仍是后续系统的组成部分。
- ReAct 原论文早于主流结构化 function calling 产品；不把用户列举顺序写成严格历史年表。
- Function calling 是工具请求接口，ReAct 是交替决策的范式，二者可以同时使用。
- Harness 覆盖模型周围的运行系统，上下文工程是其中一部分；长 system prompt 无法替代执行系统。
- MCP 是外部工具与资源的连接协议，本身不提供完整计划、持久状态与验收。
- 子代理数量与角色名称不能证明复杂任务能力；单代理循环也能完成多步任务。
- 外部记忆通常是存储并重新读取信息；本次没有证据说明这些产品每轮工作都会在线更新模型权重。
- 产品公开行为、开源部分与模型私有内部架构必须区分，不能推断全部训练或服务实现。

## 一手来源

- [ReAct 原论文项目页](https://react-lm.github.io/) 支持推理、行动与环境反馈交替的原始方法说明。
- [Claude Code 工作原理](https://code.claude.com/docs/en/how-claude-code-works) 支持核心循环与 harness 定义。
- [Claude Agent SDK 代理循环](https://code.claude.com/docs/en/agent-sdk/agent-loop) 支持工具请求、执行回送、hooks 与上下文生命周期。
- [Claude Agent SDK 概览](https://code.claude.com/docs/en/agent-sdk/overview) 支持 SDK 与 Claude Code 的能力关系。
- [有效的上下文工程](https://www.anthropic.com/research/effective-context-engineering-for-ai-agents) 支持按需读取、压缩、结构化笔记与子代理。
- [长任务 harness 研究](https://www.anthropic.com/research/effective-harnesses-for-long-running-agents) 支持跨窗口交接与真实验证的研究示例。
- [Claude Code 权限](https://code.claude.com/docs/en/permissions) 与 [检查点](https://code.claude.com/docs/en/checkpointing) 支持执行控制与恢复边界。
- [Codex CLI 官方说明](https://learn.chatgpt.com/docs/codex/cli) 支持本地检查、编辑、执行、续接、连接工具与权限等公开能力。
- [Codex 作为平台](https://developers.openai.com/blog/codex-as-a-platform) 明确公开harness负责状态、工具、沙箱、批准及流式事件，模型与托管服务另属层次。
- [Codex app-server](https://learn.chatgpt.com/docs/app-server) 公开客户端协议和thread、turn、item生命周期，可据此区分界面、运行器与模型。
- [Codex 长任务](https://developers.openai.com/blog/run-long-horizon-tasks-with-codex) 说明计划、修改、执行检查、观察、修复和更新状态的反馈循环。

## 当前进展、接续与交付

| 操作 | 范围与结果 | 未覆盖 |
| --- | --- | --- |
| 官方网页读取 | 已查以上来源，区分产品事实与架构综合 | 未检验全部厂商私有实现 |
| 仓库检查 | 新隔离树开始时为 65efd8a2，本文件原不存在 | 不接管原共享目录改动 |
| 业务验证 | 未运行，本轮没有业务源码修改 | 不声称产品接线、质量或部署通过 |
| features:build | 已生成117条模块/范围、108条现行需求、792条细项及334条关系；原业务档位保持 | 38条历史关联与26条待核档、14条细项未逐项核档均保留 |
| features:check | 本轮通过，源文档与投影一致 | 结构检查不代替业务验收 |

根代理已补齐台账、README、AGENTS、CLAUDE、模块现有文档监督行与OpenWolf交接，并重建投影；无新增业务模块，未修改对象与闸门。
交付目标为codex/agent-architecture-20261026研究分支，实际提交与推送以Git历史和远端回读为准；不回写或合收原2041f1a5目录的已有修改，不自动更新master。
后续若用户要求产品设计或实施，应先核对现有能力与实际接收方，再沿同一目标登记进度。
本记录不充当自动锁；换机、换工具仍须检查实际分支、工作区和任务归属。
