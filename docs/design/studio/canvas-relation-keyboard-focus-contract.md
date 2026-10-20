# 关系线键盘焦点修复设计

2026-09-21，Root负责；独立于被拒绝的共享SVG性能候选。设计、原生浏览器和Root实际截图审查已通过，16:47:39独立发布到8089；生产定向及Root桌面/390实图复验通过。不代表C08性能或无障碍整体达标。

## 已发现的问题

隔离真实浏览器中，Tab到同一关系后 `:focus-visible=true`，A/B焦点前后四图SHA完全相同。已有inline stroke覆盖默认focus CSS，wrapper的outline为none。性能候选保留该基线行为，不能把事件等价算作焦点可见通过。

## 参考与设计判断

[React Flow官方无障碍说明](https://reactflow.dev/learn/advanced-use/accessibility)列出Tab遍历、Enter/Space选择、Escape取消，以及公开的edge domAttributes扩展。实现继续使用这些键盘语义和公开API。[W3C Focus Visible说明](https://www.w3.org/WAI/WCAG22/Understanding/focus-visible.html)要求用户能持续辨认当前键盘焦点；本次据此增加可见提示，不宣称覆盖所有WCAG条目。

## 生图与根审

- 内置image_gen，提示词 `design/prompts/canvas-relation-keyboard-focus-v1.txt`。
- 参考/编辑目标为已亲看的真实 `.84 A` 画布截图。
- 成图 `design/generated/canvas-relation-keyboard-focus-v1.png`，SHA256 `4ca985f96fe06545226d4cda93c18f03eebe27617dca8f386807a4b31cdfed5e`。
- 提示词SHA256 `e6859ff9e30d2c59f69ade9df4158e4c72e92c4c8f2039f60e446b51d61f630b`。
- 原件 `C:/Users/qianye/.codex/generated_images/01a0a3a4-b27d-7410-9319-5f89461e6fb1/exec-cf016ddb-08fb-4842-ae2b-ce65e28f39d2.png`。
- Root已亲看输出，批准**单根关系的深青焦点线及明确文字标签**。生成图重采样了应用文字并略变端点颜色；这些不获批准、不用于产品贴图，真实实现必须保留原卡片、原路径/端点/箭头几何及命中层。

## 实现合同

1. 只给真正键盘焦点关系显示提示，不因鼠标悬停、选中邻居或打开检查器伪造焦点。不改变当前作品选择或持久化数据。
2. 沿原路径绘制7屏幕px白底与3屏幕px深青线；额外绘制均 `pointer-events:none`、`aria-hidden`，不带新marker，不改变20用户单位的原命中区域或原绘制顺序。普通线、箭头、缩放阈值保持。
3. 一份14屏幕px标签显示“键盘焦点 · 实际关系名”，使用现有EdgeLabelRenderer。焦点标签替代本边同位置的普通/邻接标签，其他关系标签保持；不加可点击控件。文本应在390宽度内可读，不能遮挡操作条。
4. 通过公开edge domAttributes传递focus/blur事件；无需查找React Flow内部DOM来控制组件。多个画布/项目隔离，各自焦点状态独立；离开画布、焦点关系移除、隐藏或切换项目时提示清除。
5. 只让旧/新两根焦点关系更新；不为所有卡片引入连续缩放订阅。维持原Tab/Enter/Space/Escape键行为，Space选关系不能同时误启用抓手。
6. 先验证当前渲染。若共享SVG候选被采用，再使其焦点等价；不能为追求性能跳过此缺陷，也不能将焦点新UI混入原ABBA数据。

## 实现与原生验收

只为当前焦点线使用公开ViewportPortal绘制pointer-inert装饰，层级位于原生边及节点下方。原生BaseEdge的路径、marker、交互层及边界保持；聚焦期间可见stroke透明。普通名称在正常显示缩放档保留原SVG布局但设为opacity零、aria-hidden，防止移到portal后SVG边界缩小改变命中；可见名称只显示一份。

`evidence/canvas-relation-focus-2026-09-21T08-41-22-502Z/README.md`汇总五档缩放、窗口真实失焦恢复、项目切换、相邻线、390长名称，以及原2.5反例99个定点。Root已亲看08:26三张和08:41前/焦点/恢复三张实际截图。完整原生DOM属性/文字/子顺序和点击范围恢复；前后PNG有3个边界像素最多1/255通道差异，不宣称字节相同。最终冻结代码另跑08:44生命周期PASS。

此前内联装饰扩边界、移除普通名称缩边界的失败保留；最终代码4个产品文件及1个测试单独叠在15:19冻结前端，未混入方法安装和集合管理。390既有底部工具条/快捷说明裁切另行修复，本次不宣称整页手机适配通过。

## 生产复验范围

真实Tab可见；切下一条/Shift+Tab清理；Enter/Space/Escape原语义；鼠标聚焦/点击不假显示；390与.28/.84/.85/1/2.5；普通/邻接/焦点名称不重复；路径/marker/命中范围前后一致；失焦/关系隐藏/项目切换清理；0业务写及原快照SHA保持。完成后保存实际截图由Root亲审。
