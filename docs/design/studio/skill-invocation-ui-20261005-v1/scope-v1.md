# G01 多阶段方法制作 UI · 设计候选

状态：等待 Root 实际图审；不写产品 UI，不操作服务或模型供应商。

## 范围与依据

原规格 13.3–13.4、K01 要求方法贯通输入、真实计划/工作流和输出。后端713固定manifest `b121f839d21376519bff0cbd6a0143dd28903f9f9d51689a886a92ce59a19823`；FE父1288固定manifest `f2bda7a490b485f180302a37baea7335550c06edaaaee272129a44035e38d096`。

新工作室消费已安装启用的固定版本，填写显式标量输入和已有目标，核对只读计划后提交稳定原记录。逐阶段查看实际候选、明确确认；已确认上游不可重做。只有已知结束且未确认的阶段才可明确修订后单独重做。结果包仅是已确认候选的真实引用，不自动采用或生成ZIP。

界面支持后端2–16阶段；图稿用“设定与单图试样”两阶段示例，不把故事短片、角色资产包、商品视觉计作完成。数字槽使用既有 number-with-unit。明确受理、阶段输入received、未知外部结果、本机存储失败分别显示。

## 最小接线建议

新增独立 MethodInvocationStudio 与 entry/controller/client/journal/model。MethodsStudio 方法使用分支或 MethodInstalls.onUse 检查固定版本 execution，进入新组件；普通单候选方法保留原入口。此轮不改共享Methods/Workbench glue，由Root合并最小分支。

入口应带 project、branch、固定安装版本、session、只读/未确认修改状态和返回回调。保存原Invocation导航索引及完整准入、阶段消息；重开只GET原身份，不进入普通Production generic输入。

现有 Production plan ID 等于 Invocation ID，可由明确历史入口GET核验projection。后端没有专用Invocation目录，本机索引不能冒充服务器完整历史。若要跨设备完整目录，应另报契约需求。

## 视觉与交互

沿用已批准的深色+薄荷色，桌面三栏独立滚动，小屏重新排版。辅助文字至少13px、正文14–16px、触达44px。完整图像contain；100%才内部滚动。页面不横向溢出。阶段切换焦点到可见标题；日常输入不跳滚动。原UUID和技术摘要放来源详情，主区写用户操作。

六幅内置imagegen图稿覆盖输入、执行、390、恢复/失败、预览/结果、控件边界。所有均是合成设计样例；生成后逐张自评，自评不替代Root批准。
