# 对象字段冲突的独立复评

2026-09-15，编辑器负责人独立阅读组件与同步实现，并亲看两张生成稿及实际主截图。没有修改 ProjectConflict、useProject 或 Workbench 文件。

## 生成图与实际语义

- `project-conflict-desktop-v1.png` 的三方来源、逐字段选择与整条命令提交层级可实施。实际只显示原操作包含的字段，不照搬概念分辨率、帧率或色彩空间。创作参数当前展示原始值，按整个字段选择；不声称任意嵌套参数合并。
- `project-conflict-mobile-v2.png` 使用纵向值卡片与分行操作区，适合窄屏。图中的系统时间、信号和电池属于生成模型附加内容，不进入网页。
- 实际 `desktop-three-way-default-server.png` 正确默认保留服务器；`mobile-stale-retains-selection.png` 保留本机选择及上次已核对值，同时阻止提交。已亲看真实权限变化和丢回执截图，两者没有宣称已保存或新建替代命令。

## 代码与反馈检查

原生 radio 使用同字段相同 name，支持单选和键盘分组；Modal 有关闭标签，忙时禁用 Escape、外部关闭与关闭按钮。错误提示在滚动内容顶部，原有实现存在窄屏提交后仍留在屏外的风险；实现负责人已补提示聚焦与滚动。最终真实脚本明确断言 390px 权限失败提示取得焦点且完整处于视口内，同时验证 radio 的 Space/方向键、闲时 Escape 返回原触发按钮、忙时 Escape 和外部点击不能关窗。已再次亲看最终手机 CAS 与权限提示截图。

另核对跨方案请求风险：App 对 Workbench 使用包含 projectId 与 branchId 的 React key，方案切换实际重新挂载组件。旧 useProject 请求持有旧实例的 storeRef，不能覆盖新方案的 store；未发现此路径下的跨方案覆盖依据。此判断不等于全部异步请求竞态已穷尽。

最终桌面创作参数使用实际时长、镜号的中文标签，未知字段仍保留原键和值以避免隐藏信息。原稿的示例参数没有被硬编码为项目事实。真实双客户端验收最后共六组，另含只撤回队首、显式继续同步剩余完整命令，以及复杂 project.update 不拆字段；详见 `evidence/ui-redesign-conflict/result.json`。

## 范围

只批准并登记已测试的一项 `entity.update` 的 title、content、properties 选择；properties 整字段处理。旧日志没有基线必须写明缺失；复杂命令不开放虚构三方合并。完整编辑租约、跨端草稿体系及所有辅助技术组合继续待验。真实双客户端主链、隔离输入器生成离线命令和明确网络故障注入在实现负责人 README 中分别注明。
