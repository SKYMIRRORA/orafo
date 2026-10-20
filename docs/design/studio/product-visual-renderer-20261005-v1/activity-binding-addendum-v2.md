# 隐藏画板 Activity 的恢复与环境补充

本补充基于 `activity-binding-contract-v1.md`，不修改已封的 SourcePlan 或纯 renderer。只在独立 Activity WORK 增量实现。

## 配置与执行

worker 的 `ORAFO_PRODUCT_VISUAL_RENDERER_DIR` 和 `ORAFO_PRODUCT_VISUAL_RENDERER_PROFILE_DIGEST` 必须同时明确配置。前者为绝对目录，后者匹配实际固定运行环境的 profile digest。两者为空维持原 worker；配置不完整或真实依赖不符时启动明确失败。它不注册公开 HTTP、方法或 generic Production 角色。

Node 子进程只获得固定的 `PATH=/usr/local/bin:/usr/bin:/bin`、`HOME=/tmp`、`TMPDIR=/tmp`、`TMP=/tmp`、`LANG=C.UTF-8`、`LC_ALL=C.UTF-8`。不继承供应商凭据、数据库连接、proxy、NODE_OPTIONS 或动态加载环境。固定 JS/browser/font profile 不变，新增 Go 包装代码由本片源码 manifest 另行固定。

准入只读取数据库中已保存的 design。固定 Logo 必须存在且仅一份，复用原 BrandGeometry 的尺寸、比例、留白、不旋转和不透明度规则；若图层声明 BrandRef，它必须指向本次固定品牌原件。所选字体的文件 SHA 必须与固定品牌声明及实际 renderer profile 一致。品牌新 pin 不使已选择的旧 revision 自动失效。

## 明确暂停、取消和失答

原 Production 输入仍是唯一 pause/resume/cancel 控制。暂停让受控进程结束，不登记一个失败产物；已保存的 PNG spool 与原 binding/Run 保留，明确继续后仍用它们恢复。取消停止后续本地执行，已有候选仍保留为历史，不把取消包装成当前成功。

本地 Sink 已提交而返回丢失时，原 Activity 可按已有 Temporal 重试策略读取原 spool，并用同一个 asset operation ID 查询/登记原候选。此过程不调用 provider，也不重新作出作者选择。数据库或存储暂时错误保持 Activity 可重试，不伪写为作者永远拒绝的准入回执。明确 source/permission/profile/版本错误则产生可解释的阻断结果。

最终 settle 在原 Production → 项目/成员 → 分支 → Run 锁序下重核。若 Sink 与资料变更竞争，已保存候选只保留为旧方向，当前任务不能由此变成 delivered。失败或旧方向的本地 Run result 使用既有 `confirmed_failed` outcome；普通 provider receipt、用量和 accounting 不改。

## 当前能力边界

这是一个内部可测的单画板候选生成能力。G04 方向生成/选择、重做预算流水、逐尺寸作者 QC、包发布与专用界面入口仍不在本片；因此没有公开 builtin。普通候选和素材读取沿已有权限 API，不能据此宣称商品视觉整条交付流程已完成。

每个本地任务的外部图像/音频/视频额度为零；旧通用 Budget 验证要求正整数 maxOutputTokens，沿用最小值 1 仅为兼容既有结构，实际零 provider 调用、零外部 Attempt，不将这个结构下限解释为模型调用预算。
