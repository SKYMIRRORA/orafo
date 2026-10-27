# Prompt 实验 AI02 / migration035

当前状态为 **partial**。已实现同项目、同一文字模板的两个明确发布版比较，1–4个输入、每版每输入1–4次。多因素、跨模型、其他媒体、独立输入集/量表资源及完整报告分析尚未完成，不能称完整AI02或整个产品完成。

## 已实现合同

- 草稿独立保存在本机；设置页、费用确认、结果页、盲评/揭盲和转存确认按最终已审批图实施，见[设计合同](../design/studio/prompt-experiment-contract.md)和[评审](../design/studio/prompt-experiment-review.md)。
- 检查只调用编译器，固定共同输入hash、各版不可变消息/来源、同一能力与模型参数。每个变量显式提供，零/false不是缺项。
- 用户明确授权次数、每次输出tokens和制作时限，承认金额不可估。没有可靠金额来源时始终显示未知，不虚构货币硬上限。
- 接纳在同一事务中重新检查当前权限、项目/来源/能力，保存整个固定样本矩阵与既有runtime outbox。子Run最多一步，使用已有Temporal creative workflow；没有浏览器逐个付费POST或第二套创作调度。
- 实验子Run绕过普通ArtifactSink，受限UTF-8文字存于独立索引/bytea，最多2MiB。普通Run列表/详情禁止直接读取实验映射。普通项目Snapshot、Asset/Take、Canvas、Timeline、ZIP均不自动包含结果。
- 人工评议在首次取结果前建立服务器随机A/B映射。未揭盲响应不含Run、Attempt、原件ID/文件名/SHA/来源；揭盲永久保存，可在专属合法接口读取完整固定来源。五种判断与理由用CAS和审计保存。技术失败或未知不会被计为较差结果。
- 这不是严格双盲：作者知道两版定义，输出内容本身也可能暴露表达特征。产品只承诺隐藏直接版本映射及来源，且不能把已揭盲会话重置成盲评。
- 停止只取消没有已准入Attempt的样本；未知外部回执保留原预算、不自动重试。所有浏览器未知操作都保留原ID，以GET核验；GET404不是重发许可。
- 明确转存先保存持久intent，既有dispatcher只负责该原操作的幂等文件登记，不调用模型。相同transferID即使文件提交后丢回执，也只收敛到同一候选。登记已完成后再撤销编辑权限，原回执仍能只读收敛；权限撤销阻止新登记。转存产生项目候选及其卡片，不自动采用、上时间线或修改Prompt默认。

## 代码入口

- 独立表：`backend/migrations/035_prompt_experiments.sql`
- 服务端：`backend/internal/harness/experiment_*.go`
- 最小挂钩：Run元数据、PrepareAttempt/Finalize、普通Runtime入口过滤、既有清理循环、既有DispatchLoop；API转存adapter在`backend/cmd/api/runtime.go`，复用普通素材登记。
- UI：`studio/src/PromptExperiments.tsx`、`experimentModel.ts`、`experimentSubmission.ts`、`prompt-experiments.css`；作者工作台只有薄入口。

## 验证

- 4组真实PostgreSQL合同测试：原子预算与隔离、持久盲评/揭盲和转存崩溃恢复/撤权、停止保留unknown预算且不重试、来源变化整轮回滚。测试供应商均为本机HTTP。
- 同份冻结后端全harness真实PG回归PASS（52.410s）；034发布/默认/固定来源回归包含其中。
- 8个前端恢复单测PASS，检查未知GET401/403/404/500不POST、不丢原身份，转存pending保留，错误来源回执不确认，当前viewer不产生POST。
- TypeScript检查PASS。
- [真实隔离运行4组](../evidence/prompt-experiments-live/README.md)：4次本机模型协议请求、原接纳失回执、ZIP隔离、盲评、实际转存、桌面/390。
- [离线/撤权2组](../evidence/prompt-experiments-native/README.md)：真实成员降权和原编译GET恢复、0真实模型调用。
- [最终细节复核](../evidence/prompt-experiments-review/README.md)：只读原4份完成结果，服务端0待派发时停止按钮禁用；已知单位显示为秒，冻结输入与原始单位完全不变。前端完整77个单测及TypeScript检查通过。

当前没有进行真实付费供应商的创意质量、实际货币费用或跨媒体实验验收；本机mock结果只证明请求、数据与交互路径。

## 生产部署复验

035/036于2026-09-21发布后，[8089两组无模型调用检查](../evidence/prompt-experiments-production/README.md)通过。四张桌面/390图经根代理亲看通过；实际编译失回执后viewer只GET恢复，新写403，Run/accept测试拦截为0，fixture归档及成员禁用。实际制作与转存链仍只使用独立loopback mock证据，不冒充生产供应商质量。
