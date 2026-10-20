# 助手与方法页面设计复审

2026-09-15。每页均先生成独立图片、亲自看图，再进行语义和交互检查。图片为设计样例，实际页面不使用截图或示例数据充当运行记录。

## 通过版本

| 页面 | 采用设计 | 复审结果 |
| --- | --- | --- |
| 制作中心 | [runtime-center-v2.png](generated/runtime-center-v2.png) | v1 勾选框暗示未实现的批量操作，已删除；未知结果的预览明确标为源图。只提供查看请求和停止本地推进。 |
| 项目助手 | [runtime-assistant-v2.png](generated/runtime-assistant-v2.png) | v1 蓝色候选上的勾容易被认作已采用，v2 去除，源图标明当前采用 v2，候选明确未采用。实现时版本区标题用“版本比较”，不照搬“两份备选”。 |
| Prompt 模板 | [runtime-prompt-v2.png](generated/runtime-prompt-v2.png) | v1 保存/发布文字容易暗示覆盖现有版本，已改为另存修订、发布新修订。变量定义和测试绑定分列，预览明确未调用模型。 |
| 制作方法 | [runtime-method-v1.png](generated/runtime-method-v1.png) | 三步是固定方法结构，不冒充实际任务树。结构检查和真实模型验证明确分开，服务未配置时禁止试用。必需步骤和检查不可删除。 |
| 项目记忆 | [runtime-memory-v1.png](generated/runtime-memory-v1.png) | 确认、争议、停用、删除分离。范围限定项目，没有运行级排除开关。影响范围由使用记录查询决定，不能按待确认状态猜测“从未使用”。删除必须先打开影响说明。 |
| 异常和回执 | [runtime-states-v2.png](generated/runtime-states-v2.png) | v1 未知结果有装饰性缩略图，已换为未知请求图标；权限卡明确未登记输出不发布，已有候选保留。收到/生效、计划冲突、缺失绑定均独立。 |

## 视觉与实现边界

- 采用已确认的工作室首页和画布设计作为共同视觉基准，白色面板、浅灰背景、藏青正文、青色主操作、细分隔线。
- 图中项目名、时间、数量、缩略图是设计材料。实现必须来自 API、项目快照和真实资产 URL。没有记录时显示空态。
- 上层导航和全局搜索由根代理负责。本页不复制应用外壳，未接通的全局控件不创建替身。
- 没有模型测试连接、供应商核对、多任务协调树、百分比或预算价格接口，不生成假操作。
- 所有写操作检查编辑权限。请求失败保留输入；未知接收状态保留 messageId，重发同一输入不改变身份。
- `waiting_approval` 仅保留状态显示，不添加未实现的批准表单。`waiting_external` 不提供继续或重试付费请求。
- 现有缺失结构化输入不能用自然语言补充修复，返回创建面板准备新的制作；原记录可取消并保留。

## 实施检查

页面落地只修改 Runtime.tsx、MethodsStudio.tsx、runtime-redesign.css。保留分支冻结、结果回原对象、来源记录、真实回执、权限限制和服务配置边界。浏览器验收结果在本文件后续补充。

所有生成提示词保存在 [prompts](prompts)，各次图片均保留，不覆盖原生成文件。

## 真实页面验收结果

在本地 Chrome 1536×1024、1024×900，连接现有 API、PostgreSQL 与 Temporal 完成验收。没有网络响应 mock，没有调用模型。所有截图均来自实际页面，再逐张人工看图。

- [方法与记忆结果](../evidence/runtime-ui-20260915/result.json)：实际 Prompt 编译与绑定；草稿 v1 和发布 v2 独立持久保存；Skill 结构与正反样例验证；未配置模型时试用禁用；Memory 待确认→确认→争议→重新确认→停用；删除影响查询为实际 0 次使用，取消删除保留内容；1024px 无整页横向溢出。
- [运行回执结果](../evidence/runtime-ui-20260915/run-result.json)：新建故意缺少必填绑定的实际 Run，Temporal 停在等待输入，供应商 attempt 数为 0；调整目标收到真实 applied 回执；取消收到真实 applied 回执并变为 cancelled；助手草稿在刷新后恢复，未配置模型时提交禁用。
- [清理记录](../evidence/runtime-ui-20260915/cleanup.json)：已停止本轮失败调试中留下的等待测试任务。已完成任务、测试项目和审计记录保留；原备份恢复演练任务未改动。
- 实际页面截图：[制作中心](../evidence/runtime-ui-20260915/center.png)、[Prompt](../evidence/runtime-ui-20260915/prompt.png)、[方法](../evidence/runtime-ui-20260915/method.png)、[记忆](../evidence/runtime-ui-20260915/memory.png)、[回执](../evidence/runtime-ui-20260915/run-receipts.png)、[助手](../evidence/runtime-ui-20260915/assistant.png)、[服务诊断](../evidence/runtime-ui-20260915/diagnostics.png)。设计样例没有装进页面。

验收中发现并修复了三个实际问题：全项目查询原本向必填 projectId 接口传空值，现按可访问项目汇总；调整目标后原搜索会把当前详情隐藏，现保持选中项直到用户更换筛选；回执已生效但制作版本尚未刷新时下一次控制会冲突，现先同步版本再允许操作，终态仍继续读取尚未处理的回执。

补充材料使用 material 并保留现有目标；调整目标使用 steer，页面明确说明会替换目标。缺失结构化变量仍须创建新制作。方法试用通过带稳定 id 的创建制作接口，固定已发布 Skill 引用，不调用没有幂等身份参数的快捷 invoke 路由。修改中的已发布方法须另存发布，不能让用户误以为试用的是未保存内容。

`npm run build` 通过，包含 TypeScript 检查。studio 的 `npm test` 当前没有测试文件，未计为通过；本次实际行为以以上独立 Chrome 脚本为准。复现脚本为 `scripts/e2e-runtime-ui.mjs`、`scripts/e2e-runtime-receipts-ui.mjs`，最后运行 `scripts/e2e-runtime-ui-cleanup.mjs`。登录文件仅用于本地测试填入，不打印凭据。

外部结果不明、权限撤销与恢复的供应商执行安全性沿用已完成的真实 Temporal＋本地 HTTP provider mock 证据；本轮页面没有制造这些状态，也没有验证真实模型效果。已配置和真实连通验证始终分开显示。完整多对象协调计划仍未实现。
