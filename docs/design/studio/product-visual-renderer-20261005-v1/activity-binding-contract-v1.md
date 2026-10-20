# G04 隐藏本地渲染接线

本片在已封纯渲染器之后单独实施。它不注册公开方法、HTTP 路由或普通 Production 角色；当前商品视觉的生成方向、审看、包发布仍未闭合。

## 持久化身份

新增 060 中的不可变 `product_visual_render_bindings`。每条绑定原 Production plan/task/run/generation、完整 actor/workspace/project/branch、精确 Go canonical 请求串及 SHA、Source/Plan 摘要、已保存 design 对象与修订、逐图层/实际资源/字体/runtime profile 摘要。原 task/Run/outbox 仍由现有 `createProductionTx` 创建，无新 scheduler。相同原 ID 与相同完整 canonical 才回原记录；客户端传入的 artboard JSON 不能构成准入。

内部工厂从数据库读取保存的 design 图层，不接受另外一份图层内容。逐个实际素材由原 AssetService 读取和验证。首个隐藏执行切片仅支持固定商品原图、固定品牌原 Logo、明确保存的 rect 和与 Plan 对应的外置文字；尚无 G04 方向选择的持久化证明时，不接受任意其他图片冒充已审背景。后续方向准入完成后才能扩展这一 allowlist，不能默默降低要求。

固定 renderer 的 profileDigest 必须与当前真实依赖相同。原图必须准确匹配来源资产；完整矩形/透明与手工确认、比例、边界、不覆盖、字体/文字规则沿纯 renderer 执行。文字完整等于明确 Plan 文案；不自动改字、裁字或把包装字重绘成事实。输出画幅为 Plan 中选定的一个真实尺寸，另一个尺寸另立固定本地任务。

## 执行与恢复

`ProductionExecuteLocal` 增加隐藏 recipe 分支，读取持久化 binding 后才允许渲染。权限和来源校验按原 Production 锁 → 项目/成员 → 分支 → 当前 Run 顺序，验证当前 task/run/generation、两个 control、deadline、目标版本和实际依赖；读取旧 binding 不等于当前可执行。

运行前与登记前重新检查。渲染期间不持有数据库写事务；取消通过轮询原当前 control 并取消受控进程，Temporal 本身取消也直接结束子进程。已有本地原输出以原 ID 和输入摘要复核，不调用 provider。局部本地失败保留原记录，未知外部 Attempt 不可借本片重新派发。

沿原 Asset Sink 登记同对象候选，使用原稳定 operation ID，不采用 Take、不改设计图层、不完成 QC。Sink 自己持有原资产命令事务，不能在其外层持有会导致反向死锁的项目写锁。若取消/来源变化与 Sink 同时竞争，已落的原候选只能被保存为旧方向证据，当前任务不得因此变成 delivered/accepted；新 task/generation 不接收它。最后 Production settle 必须在原锁序下再次校验 binding，有明确保留/阻断状态。

## 本片测试范围

真实隔离 PG 通过正式命令建立商品资料、原件与 design；内部工厂实际创建 parent/child/production_outbox。真实固定 Linux Renderer 输出，原 Sink 登记一次，重放/丢答读取同一 Run 和候选；同 ID 改内容、跨 actor/scope、未保存图层、错误资料/原图/font/profile、未获证明的额外图片、撤权/撤回、U2 无关变化、取消/过期/后续 generation、Sink 竞争均有有意义断言。实际 Temporal 仅走已有 Production 工作流，不使用模型 fixture 来替代 PNG，也不调用真实 provider。

此合同不声称 PNG 预览/下载的 HTTP 路由、G04 生成/审看/最终 ZIP 已实现。纯 renderer 的 35 项 Linux 与前端桥 42 项验证独立保留，不冒充这批 Activity 验收。
