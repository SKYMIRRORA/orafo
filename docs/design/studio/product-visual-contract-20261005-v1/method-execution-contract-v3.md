# G04 领域方法执行闭合 v3

本片从已封 G04 800 文件源独立派生。060 固定画板绑定原件保持；061 专用于方法实例、方向槽/代次、精确操作回执、设计归属、逐输出检查与固定包。沿用已批准 v1/v2 边界和 UI，不另建调度器。G02/G03 正统一的 DomainExecution/ProductionDomainProfile 作为唯一执行桥；本片不重新定义第二套。

## 实施次序与方法状态

1. 固定 Source/Plan 和真实方法安装、配置锁、预算，持久化原 admission。方法实例初始 `ready=false`，本地注册目录不宣称可运行。
2. 背景方向的只读预览显示服务器真实 prompt、1024×1024、单图和原整批剩余额度。明确提交后由原 Production/Creative/Attempt 执行。初代 B 张加 redo R 张共同上限 B+R；任何未知/在途外部 Attempt 阻止新外部派发。未消耗的额度不调用模型。
3. 用户明确选择实际成功背景。所选背景仅成为一个独立图层，不调用 take.select 采用到商品主体。原文件始终保留；完整矩形商品层不裁切、不替换。背景重新生成或蒙版编辑只消费 redo，原商品不进入 provider 图片输入。
4. 通过原 Command 事务创建/更新方法拥有的三种可选 design，返回完整 before/after/修订。每幅画板只有固定来源商品、已选背景、明确 Plan 文案和可选固定品牌资源；其它素材不能作为默许依赖。保存与撤销有原消息回执及严格后续修订护栏，普通编辑器修改会令后续检查失效。
5. 每尺寸显式开始本地渲染，复用 060 与原 Production Activity。当前方法的背景选择记录作为允许背景的服务器证明；不接受客户端额外 asset 声明。只有登记的实际 PNG 可以供逐尺寸人工检查，预览和下载读取同一字节。
6. 逐尺寸人工 QC，随后真正打包。依赖闭包只收本实例需要的商品/背景/品牌、可编辑设计与确认来源、检查及渲染记录。真实 ZIP 的 CRC/SHA/清单和原 PNG 全核验后登记不可变包；独立导入、编辑、保存/撤销的验证过关后才注册可运行 builtin。

## 精确写身份与原回执

认证提供 actor/workspace/project；请求固定 branch。初次请求的 `methodSelection` 使用既有 installId/dependencyLockId/expectedRevision。每个动作有 `schemaVersion:1, invocationId, messageId, branchId, expectedRevision, sourceDigest, action`，action 是闭合 tagged union；不接任意命令列表。画板动作另带已核对的 design 修订，edit leases 仅是临时凭据，不进入业务 canonical。

GET 原回执仅返回 `accepted | rejected | not_found`；不存在可核验完整原串的历史不能补造，明确 `legacy_unverifiable`。accepted 返回原 canonical 字节/哈希、request、scope、recordedAt 与动作的完整结果。当前来源/安装/权限/设计失效另作投影；不得更改历史 accepted。not_found 仅表示当前可见快照无记录，显式同 ID/同 canonical 重试靠服务端唯一锁保证。GET 不执行或重排任务。

确定的 typed 业务拒绝可封存；数据库、存储、能力和租约暂时错误不永久封死 messageId。所有修改持原 Production → 项目/成员 → 原 profile/source/action → Run/Command 锁序。unknown 先按原 Operation 查询恢复，不因来源新摘要另发。

## 闭合动作

- `background.generate`：指定已冻结方向槽及当前 generation；只读 previewDigest 核对后准入一张图。
- `background.redo`：当前槽/代次、明确 redoNote、`generate | mask-edit` 方式。mask-edit 固定原背景图和真正蒙版文件，禁止商品或合成成品作为编辑源。只生成下一代待执行记录，另一步明确开始；不自动 POST。
- `background.select`：完整 item/generation/Run/Take/Asset/SHA 及选择理由。
- `design.compose`、`design.update`、`design.undo`：仅方法自己产生的画板，原领域事务和完整变更组。撤销不改 provider 历史，不覆盖后续任何相关修订。
- `output.render`：固定 design revision/source/selected background/runtime profile；一个真实尺寸一个原渲染身份。
- `output.review`：固定实际 PNG、render input/profile、design revision、Source/Plan/选中背景及作者完整逐项检查。
- `package.prepare`、`package.register`：准备不等于完成；原件真正齐全且检查仍有效后登记，下载绑定该原包，不读取后来修改的画板。
- 控制复用原 pause/resume/cancel；暂停不假失败，取消不声称远端没计费，预算不扩容。

## 人工检查原则

沿原六组 `product.original / product.features / product.packagingText / copy.literal / brand.rules / composition`，服务器按固定事实、保护项、文案及 Brand 生成所需子项。没有默认答案或模型分数。unknown 仍是 unknown；确认来源不代表图像已经核对。包装文字未知不能变成 pass。非视觉事实只能声明没有通过图像验证，不能据图推断正确。有限 N/A 必须有实际来源条件和作者明确理由。具体 allowlist 由纯模型测试锁定，不能客户端省略检查项而完成。

本片最终有 HTTP+真实 PG+本地 mock provider wire+原 Temporal+实际 PNG/ZIP 验证；真实供应商和浏览器验收仍由 Root 安排。未通过的步骤保持 ready=false，不以新入口存在冒称全产品已完成。
