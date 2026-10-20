# 创作决定界面 · 逐控件行为草案

本稿随八幅内置 imagegen 高保真设计图提交 Root 评审。**尚未实现页面，尚未通过真实浏览器验收。** 图中人物、对象、问题、状态和预算数值均为设计样例。当前实现边界以已封 PF17 contract-v2 与 integration-addendum-v3 为准。

## 接入已有产品

视觉沿用已批准的 ORAFO G01 深色制作界面。实际信息结构以 FEv16 为基线：Runtime 的“制作计划”进入 ProductionStudio；PlanDetails 已有子目标、产物、输入回执及原任务操作。新增“方向决定”放在当前任务详情中，新增“来源与决定”只读页放在同一计划区域。项目、分支、计划、任务选择均沿用原身份，不建立第二份制作计划。

现有新建计划的目标、角色、执行方式、依赖、验收和预算字段继续使用原组件。只在允许的普通 provider.text/provider.image 子目标中新增两项 creativeMatters 勾选。G01 方法任务保持其固定来源、输入和既有只读查看入口，不接这些新问题；G06 当前也不覆盖 ProductionTask，不能借此宣传完整上下文压缩。

图稿提出深色视觉收敛，不表示 FEv16 Production 硬编码白色卡片已修好。后续实现应在本组件范围适配现有主题变量，保留用户明暗主题偏好，不能全局覆盖其他工作室。

## 图稿索引

| 图 | 内容 |
|---|---|
| plan-required-matters-v2.png | 原新建计划中的必要事项声明；建立后各问题独立待建 |
| question-editor-v2.png | 建立固定问题、选项、决定人及明确默认 |
| desktop-decisions-v2.png | 当前任务逐题回答、三档模式、原固定预算 |
| mobile-decisions-v2.png | 390 宽单列回答与独立模式确认页 |
| management-controls-v2.png | 否决、转交、暂缓、重开四种互斥对话框 |
| cancel-and-storage-v2.png | 管理入口、明确作废、本机保存失败与补存 |
| decision-book-v4.png | 当时原决定、当前有效性、原回执与有限领域原件 |
| recovery-states-v2.png | 过期、权限变化、未知结果、typed not_found 后手动同 ID 重试 |

状态板为互斥状态拼板；不能在真实页面同时混出全部状态。手机图是两张独立页面，不是一个横向滚动画布。设计图中的色块只作视觉示意；当前 wire 没有 RGB/色板字段，实装不得从文字自动推断真实色板或生出候选缩略图。没有真实 evidence Take 时使用文字选项，不冒充视觉产物。

图中的“原提交回执”面板有前提：本机 journal 持有该 actor 的真实 messageId，或用户从已有精确消息记录进入。当前 API 没有按问题枚举全部回执的路由，不能从 record 编造 messageId、自动遍历他人回执或声称跨设备完整命令历史。无可核对原消息时只显示服务端决定原件，并说明“此浏览器没有原提交编号”。来源面板内“领域原件示例”仅为图稿说明，真实 UI 只展示当前列表返回的实际记录。

## 三档模式的真实含义

| 人类标签 | wire | 本批真实作用 |
|---|---|---|
| 我来决定 | human-required | 必须由当前决定人明确选择；可用紧凑列表。 |
| 并列比较后决定 | offer-options | 并列呈现作者已经声明的固定选项，再由当前决定人选择。没有额外推荐或生图能力。 |
| 按已确认默认推进 | autonomous + declared-default selector | 只使用作者明确确认的本题固定 optionId 和 options digest。不是模型自由决定。 |

前三档是每题配置，不是项目级权限开关。两种人工档位都需要明确回答，差异主要是展示方式。三档都不增加预算、工具或 provider 授权；产物是否要求审核继续遵循原任务 requiresReview。图中实例保留原人审开关。

点击模式卡仅进入本地配置稿。需要理由、实际当前版本、明确确认才能写 configure；不能 radio 一点即写。切换模式对当前选择的清除必须先列明；自主默认还需独立勾选。已消费、失效或无权时只读，不提供绕过。

## 写入共同规则

1. 将账号、workspace、project、branch、plan、task、generation、requestId、稳定 messageId、完整命令和原版本保存到本机并读回，再发送。存储失败不发请求。
2. 非 create 同时绑定 expectedRevision、expectedProfileRevision、expectedPlanRevision、expectedTaskRevision。页面文字说明为“按当前读到的问题版本提交”。其他人先保存时保留草稿、展示冲突并只读核对；不偷偷填入新版本重试。
3. create 每个 task/generation/matter 只有一份原件。建立另一道题不改 planRevision，不使前一道题过期。问题之间不画顺序箭头。
4. 一次用户动作只提交当前问题、当前 action。没有批量同意、自动否决未选项或隐藏第二次写入。
5. 只把完整回执语义核对成功当作本次命令结果，继续单独读取当前原件有效性。requestHash 对应服务端 Go canonical 原串；不能将任意 JS stringify 当作等价摘要。必须用已提供中文、换行、`<>&` golden 验证跨语言规则，selector digest 同理。
6. POST 丢响应锁住原稿，仅 GET 原 message 回执。503、普通 404、权限拒绝不是 typed not_found。typed not_found 只表示此次可见快照无记录，显式同 ID、同 actor、同完整原内容重试仍由事务幂等锁保证。
7. 原回执 accepted 是历史事实；当前 record.effectiveState 可 invalidated/superseded，不能改写原 accepted，也不能用它继续派发旧方向。resolved 只是方向选择，不等于产物采用。
8. 账号切换不把旧 pending 命令转移给新账号，不展示旧账号私有回执；成员权限每次 GET/POST 重核。对未知结果保留原记录，不能清除后另造身份。

## 每个控件

| 控件 | 所在图 | 行为与门禁 |
|---|---|---|
| 返回项目、返回子目标、页签 | 桌面、只读书、手机 | 只导航；保留当前本地稿与未知身份，回到相同项目/分支/任务。 |
| 项目、方案、计划选择 | 沿用原 Production toolbar | 清晰显示当前范围；切换不会转移草稿或回执身份。 |
| 刷新计划 | 桌面 | 只 GET 原 plan/当前问题；不得触发新 Run。未保存稿不覆盖，冲突另示。 |
| 子目标列表 | 桌面 | 只选择真实 taskId；原任务状态与方向状态分别呈现。 |
| 制作目标、对象、角色、执行方式、目标要求、依赖、验收 | 必要事项图 | 原 CreateProduction 控件，保留原校验。图是局部展示，未画出的原总预算/时限字段不能删掉。 |
| 制作前必须先决定：色彩/光线 | 必要事项图 | 仅允许 recipe 的原任务草稿，分别映射 visual.palette/visual.lighting；无勾选保留旧行为。换到本地工具时需明确告知不支持并让用户取消勾选，不能静默忽略。 |
| 建立制作计划 | 必要事项图 | 沿用既有 Production create 身份/准入流程，新增声明随同原完整 spec 保存。该旧准入机制不因本 UI 自动获得新 CreativeReceipt 保证。 |
| 建立本题选项 | 必要事项图 | 打开选中 matter 编辑稿；不提交、不自动问模型。只有已声明事项可建题。 |
| 问题文本 | 建题 | 非空，最多 2,000 Unicode 字符；保存后 immutable。 |
| 决定人选择、搜索、空列表 | 建题、转交 | 当前项目的 owner/editor；保存 ID 而非昵称。成员加载失败阻断，空列表说明需要有效决定人；不能接受手输未知 UUID。 |
| 选项名称 | 建题 | 必填最多 120 字符，每个固定 UUID。 |
| 选项说明 | 建题 | 选填，最多 2,000 字符；空字符串合法。 |
| 方向文字 | 建题 | 必填，最多 1,000 字符；真实送入制作的有限文字，不解析为权限或工具。 |
| 添加/删除选项 | 建题 | 本地草稿操作，2–8 项；删除只限未提交稿，至少留两项；建题后无编辑/删项入口。 |
| 关联已有候选 picker | 建题 | 仅同 branch、同 task target 的真实 Take，最多 8；读取真实标签/版本/asset proof，不接任意 URL。清空保留空 evidenceTakeIds 数组并标作者声明。 |
| 三档模式 | 桌面、建题、手机 | 每题独立；已有原件点击只打开配置稿，新建时是待提交字段。人工模式 selector 必须显式 null。 |
| 固定默认项选择 | 建题、手机 | 当前固定 options 内未被有效否决的一项；绑定完整 canonical options digest。无项/摘要不匹配时阻断，不猜默认。 |
| 已核对默认 checkbox | 建题、手机 | 本地确认许可，换选项/版本/范围/理由后清空；不是权限凭证。 |
| 查看固定选项摘要与版本 | 建题 | 只读展开完整选项与摘要，技术编号放折叠，主流程不要求理解 hash。 |
| 建立问题并确认默认 / 建立问题 | 建题 | create，expectedRevision=0；对应文案与实际选中模式一致。自主模式明确确认后才允许。 |
| 必要问题列表 / 01、02行 | 桌面、手机 | 只选 request/matter；显示 pending/deferred/resolved/cancelled 和当前 invalidation，不能按列表顺序推断依赖。 |
| “已回答 1/2” | 桌面 | 数有效 resolved 的必要事项，不是两次接口成功，也不是产物已采用数量；失效不计当前完成。 |
| 单选 A/B | 桌面、手机 | 只更新本地选择，已否决项禁用并能展开理由/重开条件；未选项不自动写 rejected。 |
| 选择理由 | 桌面、手机 | choose.reason 选填，最多 2,000 字符；空时遵循 Go omitempty canonical，不强制虚构理由。 |
| 确认本题选择 | 桌面、手机 | choose；仅当前 decider、有写权限、有效未消费原件、原稿落盘完整时可用。 |
| 否决指定选项 | 桌面、管理 | 打开多选否决稿；每个明确选项必填理由及重新讨论条件，各最多 1,000 字符；reject-options 只记录勾选项。 |
| 记录本次否决 | 管理 | 明确复核后单个 reject-options 命令；不能自动选择剩余项。 |
| 暂缓回答 / 记录暂缓 | 管理 | defer.reason 必填；该任务继续等候，不算同意；无依赖兄弟按原计划执行。 |
| 转交决定人 / 确认转交 | 管理 | delegate + 原因；限原 plan actor 或当前 owner，重新核定有效成员。当前问题回 pending；无全局授权变化。 |
| 调整本题模式 / 确认本题模式 | 手机、管理 | configure.profile + reason；展示清除当前选择的影响，再显式提交；计划/task revision 不变。 |
| 重新打开本题 / checkbox / 确认重新打开 | 管理 | reopen.reason，限同计划同代次未消费、控制权限；清除当前 resolution/rejections 并保留历史。自主档重开后按合同回 offer-options，不沿用自动默认许可。 |
| 作废本题… / 理由 / checkbox / 确认作废 | 作废图 | cancel，仅作废此问题；原任务仍要求该事项，不删除历史、不取消原制作任务。图用减号而非垃圾桶。 |
| 返回保留原稿、关闭编辑 | 各编辑页 | 持久保存本地草稿且读回后返回；失败可留在页内修复，不假称已保存；不能丢弃 unknown。 |
| 原任务操作菜单 | 桌面 | 包装原 PlanDetails actions 的显示位置，takeover/pause/resume/correct/cancel/accept 的原 handler/权限/确认仍属原系统；不翻译成新的 CreativeDecision 写入。 |
| 固定预算卡 | 桌面、手机 | 展示 task.spec.budget 原真实数值；只读。预算金额未知不造价格，mode 不增额度。 |
| 方向问题 / 领域原件 tabs | 只读书 | 对应决定列表与允许的 Command 来源投影；不混成一种状态机。 |
| 来源与决定条目 | 只读书 | 当前 project/branch 下实际服务端返回记录；不将当前加载页宣称全历史。 |
| 上/下一页、每页项数 | 只读书 | 真实 UUID/event 游标分页，1–50；上一页由本地游标栈支持；无游标禁用，未知总页数不展示总数。 |
| 查看原件 | 只读书 | 先展示真实固定 ID/revision/digest/evidence。只有仍可定位、版本一致的原 task.frozen/Asset 才能显示正文；record 本身只存 sourceDigest/targetRevision，不能从当前位置正文重建旧正文。不存在的历史内容明确不可取得。无关联 Take 不显示候选原件按钮。 |
| 查看当前任务 | 只读书、过期图 | 原范围内 GET 导航；若被 superseded 定位新代次，但不转移旧问题身份或选择。 |
| 核对摘要 / 完整原文 | 只读书 | 切换原回执视图；精确 canonical 原串和 SHA 一并保留。摘要不能代替完整语义验证。 |
| 复制原回执 / 图中“复制” | 只读书、补存图 | 复制已核验且该 actor 可见的完整原回执；显示成功/失败反馈，不派发写入。 |
| 查看原变化 | 只读书 | 读允许类型的原 Command payload/changes/undoneBy；legacy_unverifiable 明示无完整提交回执，不补造旧 canonical。 |
| 查看方法阶段记录 | 只读书 | 使用已存在 MethodInvocationInspectEntry 的真实 plan/Invocation ID，只读；非方法计划没有此入口。图为可用时的示例。 |
| 只查询原回执 | 未知图 | 原 message GET、原 scope/actor/full canonical 检查；0 POST、0 provider。查询本身不清除 pending。 |
| 保留记录，稍后核对 | 未知图 | 保留原 ID 与请求、关闭或返回；重开仍只 GET。 |
| 再次查询 | typed not_found 单独状态 | 只 GET；有新 accepted/rejected 时接受原明确结果，不再重试写。 |
| 按原内容显式重试 | typed not_found 单独状态 | 用户点击，再 GET 并确认仍 typed not_found 后同 ID/同 canonical POST；本地串行门禁避免双 tab 重复操作。unknown/404/503/403 不显示。 |
| 重新核对权限 | 权限图 | 重读当前 session/member/project 可见性，仍以原身份恢复；无权不读取私有回执。 |
| 查询原回执并补存 | 补存图 | 原 accepted 事实保持；GET 精确核验后仅重试本机存储，不能重 POST。 |
| 重试保存草稿 | 首次发送前保存失败 | 只写本机草稿并读回；成功后用户仍需明确提交，不自动发送。 |

## 状态与可访问性要求

- 当前问题失效和原回执成功同时存在时，两者同屏且用明确不同标题。旧 plan superseded 显示“已被新计划替代”，只看原件；不把来源变化当作新拒绝决定。
- consumed 或任务已经派发：保留可读决定和消费身份，禁用所有本题变更。要改方向走原 Production 的明确 correct/新代次；未知外部结果不能绕开。
- stored resolved/cancelled 的原件只允许合同中的 reopen/configure（且仍要通过未消费等门禁）；不能直接从已关闭状态转交、否决、暂缓或作废。管理图表示各动作允许时的互斥示例，实际需按状态禁用并解释。
- loading、empty、query-error、saving、save-failed、sending、unknown、accepted-not-saved、rejected、not_found、readonly、invalidated、superseded 分开。空列表只表示当前已读页无项，不替代权限/错误。
- 正文目标 15px、辅助至少 13px，44px 最小交互命中、48px 优先；手机 390 宽无 document 横向溢出。表格转纵向字段，模式卡竖排，底部操作不遮 textarea 和错误。
- 色彩不能单独传达选择或错误；radio/check/状态文字同步。键盘遍历与 ESC 关闭后返回触发器；错误聚焦首个字段，不用每次刷新抢焦点。
- 列表滚动、模式编辑和只读书返回保持本题、草稿和 scroll；每题记录独立，切换问题不复用另一题旧 revision。
- 图中布局与主文案已经自评；微小字形和字重仍以真实 HTML 文本实装为准，不把生成图片直接贴成不可交互页面。

## 待 Root 评审后实施与验证

建议新独立 CreativeDecision{Studio,Model,Client,Journal,Book} 与 scoped CSS，ProductionStudio 仅必要事项+任务详情入口和一个只读 tab 接线。生成 types 直接来自最终联合 OpenAPI，不能手抄漂移。既有 G01 工作室、全局 Runtime 和 Project 不建立平行状态。

必要测试：真实 wire/canonical 特殊字符；两题独立 CAS；选项或源变更阻断；delegation 和 revoked membership；未知 GET 零 POST；typed not_found 原 ID 重试；accepted 补存失败；原回执成功+当前失效同屏；后退/刷新/跨账号/多 tab 保稿；来源无原文不伪造；旧已派发禁止修改；手机操作与焦点。随后 Root 实际浏览器检查，不用生成图充当验收截图。
