# PF17 首批集成边界补充

固定合同 v2 原件保留。本次实现已三向迁移到 Root BE746，父清单 SHA256 `39d4cee27acdd65875f084326317c3655c40cb949dad7a3e1a1f37d6d06dfff5`。保留 G01 原供应商回执、1.0.1 固定版本、G06、取消占位收尾和 Root durable 测试修复。迁移只新增 055。

## G06 实际适用范围

现行 G06 `validateContextPolicy` 明确拒绝 ProductionTaskID，因此本切片的 Production 创作决定与 G06 压缩策略不能同时受理。保留该负向门禁，不扩大 G06 支持范围，不在快照外追加未经重建的决定。本次不声称已实现“含创作决定的压缩上下文”。

## 并发与来源

PF17 最终派发先取 Production 锁，再取当前 project/member 共享锁，随后保持原 memory → Run 顺序。决定候选引用和目标原件在项目写入锁保护下重核到 Attempt 提交结束。未派发问题的写入不增加 plan/task 修订。

创作决定来源固定当前目标内容、修订、启用保护项、显式素材和选项引用的 Take/Asset SHA。当前 Production 冻结 Brief 仍由原独立生产准入门禁验证；GET 决定有效性不代表 Brief 或整个生产计划可以派发。Profile 只确定方向，不授权 provider、工具、采用、发布，也不会取消原人工产物验收。

## 严格命令与原回执

choose.reason 可以省略或为空，Go canonical 对这两种值均省略该空字段；非空中文、换行及 HTML 字符保留原语义，按 Go marshal 转义。options 列表原顺序进入摘要，提供真实 PG 的 canonicalOptions 黄金样本，不要求前端猜测排序。

configure 的模式、决定者和 selector 结构在写事务前验证；语法错误不产生 durable rejected。有效结构但不匹配原候选集、已否决默认项等业务冲突才持久拒绝。GET 核验原 canonical TEXT、存储 hash 与完整回执内 command 的一致性，临时或损坏状态不得返回 not_found。

本切片仍不实现跨阶段通用 CreativeDecision、自动审美推荐、世界故事时钟，亦不把旧 Take/Brief/Reference/ContentLock 原件改造成新生成授权。
