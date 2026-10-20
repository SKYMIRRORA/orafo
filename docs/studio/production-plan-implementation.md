# 制作计划运行契约

## 实际实现

`GET /runtime/production/roles` 返回版本固定的职责与实际 recipe。`POST /runtime/plans` 创建父计划、冻结的子目标、每项独立 scope、预算、依赖、人工验收要求与持久出站记录。`GET /runtime/plans` 与 `GET /runtime/plans/:id` 只显示真正登记的计划和任务；`POST /runtime/plans/:id/inputs` 用 messageId 与计划/任务修订接收输入，安全边界处理后写 applied/rejected 回执。

正式 Temporal 父工作流按 maxConcurrent 派发子工作流，已验收的依赖才能解锁后续任务。修改指定子任务开启该项新 generation，兄弟结果独立；迟到旧方向输出保留为旧 generation 的候选，不自动覆盖或采用。整个计划最多16项，最多4项并行。职责v1每次 generation 为一次受限 operation。

当前职责：script_editor 支持原文封装与真实文本 provider；media_producer 支持真实图片 provider；technical_reviewer 支持真实素材哈希、字节、类型检查。原文封装不创作新文字，素材检查不宣称视觉质量合格。

产物契约核对真实对象/分支、非空、类型与候选登记。验收只确认子任务合同，不执行 Take.select，也不替换时间线。人工接管保留当前原文/修订/候选；交回必须选择实际同对象候选并核对当前对象修订。技术检查任务不能靠任意人工作品伪装检查报告，需修订后重跑。

## 不会被伪装的边界

- 预算是数量、步骤、令牌与期限限制，不是供应商精确账单。
- 暂停/取消阻止本地新派发，不承诺撤销供应商已受理工作。
- 无法确认的输入仍使用原 messageId 核验，不创建第二次副作用。
- Brief 的必需事实和确认版本在提交时冻结、派发前复查；未实现的媒体参考控制明确 CONTROL_UNSUPPORTED，不把文字描述当图片控制。
- 父级计划不会自动扩展成无限代理聊天，也没有虚假的子任务进度百分比。
- 本轮无模型制作计划验收与真实供应商验收分开记录，见 evidence/production-plans/README.md。
