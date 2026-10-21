# 短剧专业智能体开发规格

2026-10-21，R-1021-07，只定规则。本包把[制作研究](../2026-10-21-短剧制作研究依据.md)和[系统修订](../2026-10-21-短剧制作系统修订.md)落实为逐岗合同。它定义待开发的 `drama-agents-v1` 领域协议，不表示已接通角色、视听模型、生成或交付入口。旧稿研究深度未获认可的记录保持。

开发顺序为共享类型与验证器、专用接纳与固定上下文、只读工具、逐岗提案、交接与复验、受批制作适配。这里的 JSON Schema 和样例用于验证协议形状与静态绑定，不能证明表演、剧情、真实视听或生产事务已经验收。

## 开发入口

| 文件 | 要据此完成什么 |
| --- | --- |
| [开发总则](00-开发总则.md) | 版本、专业任务、权限、上下文装配和停机政策 |
| [共享协议](01-共享协议.md) | TaskBinding、上下文、工具回执、交接、审阅与返工状态 |
| [接入与存储](02-接入与存储.md) | 现有代码落点、持久字段、索引、HTTP、事务、恢复和迁移 |
| [工具与任务索引](03-工具与任务索引.md) | 精确 operationId、参数、返回类型、角色权限和副作用 |
| [验证与验收](04-验证与验收.md) | 结构/关系检查、反例、领域验证器、真实验收边界 |
| `contracts/` | 机器可读类型、任务/操作/角色目录、返工路由和协议样例 |

## 逐岗规格

每张卡必须给任务类型、进入条件、专业判断步骤、必需/可选/禁止上下文、工具输入输出、结果结构、质量依据和错因返工。公共规定只引用，不用一段通用提示词代替专业能力。

| roleId | 规格 | 主要专业产物 |
| --- | --- | --- |
| producer | [总制片](roles/producer.md) | 任务和限额方案、阻塞裁决与范围明确的返工计划 |
| topic_planner | [题材策划](roles/topic_planner.md) | 受众、冲突与有出处的材料用法 |
| source_analyst | [原著分析](roles/source_analyst.md) | 四层覆盖、引文事实、身份与冲突提案 |
| head_writer | [总编剧](roles/head_writer.md) | 全目标集骨架、人物弧线、知识与伏笔 |
| episode_writer | [分集编剧](roles/episode_writer.md) | 可拍正文或限定 block 差异 |
| script_reviewer | [剧本审校](roles/script_reviewer.md) | 实际稿证据、问题定位及同条件复验 |
| director | [导演分镜](roles/director.md) | 表演节拍、空间、覆盖、事件与逐镜路线 |
| art | [美术资产](roles/art.md) | 资产变体、多角度范围、候选比较与修复提案 |
| continuity | [场记连续性](roles/continuity.md) | 计划/实见/采用分离的事件与接点检查 |
| shot_execution | [镜头执行](roles/shot_execution.md) | 冻结制作请求、原任务回交与分类取回 |
| sound | [声音制作](roles/sound.md) | 说话者、表演、实测时长、分轨及混音方案 |
| edit_delivery | [剪辑交付](roles/edit_delivery.md) | 动态分镜、局部剪辑差异和正式回套清单 |
| final_qc | [独立成片质检](roles/final_qc.md) | 分层证据、时码问题与回归范围 |
| release | [发行包编辑](roles/release.md) | 选定渠道的待发布包；无公开发布权限 |

这些 ID 是职责配置，不要求每次运行十四个 Agent。执行器区分程序、专业模型任务、外部生成器和人工决定；不把权限检查、金额核算或文件解码交给模型自行判断。

## 复用边界

复用现有 Production 的计划、task、generation、Run、artifact 和 outbox 身份。旧通用三角色和 Canvas v2 保持原合同，新增专用 domain admission 与 adapter。现有人工 takeover/return handoff 不作角色签收；现有 ContextPolicy 不自动支持 Production；当前 gateway 的图像输入不能当音视频观察。各缺口必须在接线任务和验收中明确实现。
