# C08：共享SVG绘制隔离POC

2026-09-21，根已授权只在 `.local/canvas-shared-svg-poc-20260921` 修改副本。源为冻结 `.local/frontend-build-2026-09-21T07-01-43-877Z`，原 source-manifest SHA256 `c1f230e71c92f9f3aa37638135a79a132d40e5cc2b63125e177f3d3bdb8be209`。共享产品源码、生产tag、8089/5174和共享快照指针不改。独立8091仅代理现有生产API的GET，业务写全部拒绝；授权登录由测试客户端建立会话。

## Paint归因纠正

当前每条关系独立SVG，包含可见path、透明20用户单位hit path，marker定义已经共享。最新edge-only ABBA的A1共有196轮Paint：整页414.489ms包含viewport273.279ms、MiniMap88.275ms、背景14.636ms，都是嵌套区间，不能相加，也不能把414ms全归到426条边。不是每条边独立触发一次Paint。现有结果只证明SVG关系增加了绘制成本，尚未证明SVG容器本身是主瓶颈。

整viewport与edge-only will-change均已拒绝：文字质量变化且后者p95仍33.5/37.6ms、p99约104/108ms。这个POC不使用任何合成提示、缓存位图或降低清晰度的设置。

## 方案1：共享可见SVG，保留原生交互

- 只在现有zoom<.85且没有特殊父级/z序时启用。≥.85完整回退原渲染，全部普通名称及原交错绘制顺序不变，不增加任何名称隐藏条件。
- 每条原EdgeWrapper、ARIA、TabIndex、事件和20单位hit path保留。路径仍由公开EdgeProps/getSmoothStepPath得到，不重新推导节点/handle、不固定长文本高度。
- 每条可见path各自保留原marker、stroke、vector-effect、顺序，portal到一个共享SVG。绝不把d拼成一个compound path，因为marker-end只应用最终顶点。[SVG marker规则](https://www.w3.org/TR/SVG2/painting.html#VertexMarkerProperties)
- 共享SVG只负责视觉、pointer-events:none、aria-hidden。稳定ID槽位按原edges顺序排列，端点不在屏幕但跨屏的原已挂载关系同样迁入；不新加裁剪。
- 6个选中名称保留现有EdgeLabelRenderer、14屏幕px、z1002与点击穿透。节点、拖动、连线预览和正常名称不移动。
- 当前普通边在节点下。共享视觉在同一viewport内保持该相对顺序，原命中层不动。任何显式非零边/节点zIndex、parentId或将来升高边要求都全回退；不尝试用一层表达多个交错z序。
- 初始化共享槽未就绪时保留原path；layout effect在绘制前切换，不允许首帧缺线/双线。关闭/阈值切换/项目切换清理槽位。

减少的是包含可见绘制的SVG容器数量（426→1），不是总DOM或原store订阅。是否足以减少Paint需实测，收益不能预先承诺。修改仅副本RelationVisualLayer、CanvasRelationEdge和Workbench挂钩。使用[公开ViewportPortal](https://reactflow.dev/api-reference/components/viewport-portal)、[EdgeProps](https://reactflow.dev/api-reference/types/edge-props)及[React portal](https://react.dev/reference/react-dom/createPortal)，不改vendor/库私有DOM。

### 命中等价所需的几何代理

实测推翻了“只留透明 hit path 就等价”的初始假设。原生 helper 计算 stroke:none；移走可见 path 后，完全水平/垂直 SVG 的原描边包围盒消失，重叠点会命中另一条边。给 helper 加 transparent stroke 又把其包围盒扩到20单位，偏移命中仍与A不符。这两版已拒绝并保留失败证据。

v5在原EdgeWrapper内保留同一BaseEdge、marker及20宽helper，仅原可见path设置opacity:0。共享SVG里各画一条原真实path，id只在共享可见path保留。这样原生几何包围盒、命中顺序和事件树完全保留，原path不再画可见像素。代价是每条边增加一个path和槽位g，DOM总量上升；EdgeWrapper和订阅均不减少。未来性能若无实益就拒绝，不能把它表述为DOM优化。

## 隔离正确性结果（未测性能）

2026-09-21 15:36，compiled POC v5、Chrome153、8091。来源源码323项SHA复核全通过。10组A/B共36,875个关系路径采样点（中心及两侧偏移）、节点/标签穿透结果相同；10组PNG逐字节相同，包含6档zoom、特殊z回退、30段正文尺寸更新、真实Tab焦点和390画布。关系.28仍426条，普通名称≥.85原渲染，选中名称14屏幕px；.84→.85→.28动态切换、真实关系点击及Tab/Enter/Escape结果相同。

基线两项限制保留：①关系真实:focus-visible为true但A/B前后截图完全不变，outline:none且原inline stroke覆盖焦点规则，无可见焦点。此项不是无障碍通过，根将独立设计修复。②原节点正文预览已有max-height:300px/overflow:hidden，本次证明完整DOM正文、增长后的尺寸和真实端点保持，未声称整段正文都在卡片可见。

组合审计：[correctness-audit.json](../evidence/canvas-shared-svg-poc-2026-09-21T07-35-54-535Z/correctness-audit.json)。原始主跑错误要求长文超过500屏幕px，以及后续手机脚本未先关闭检查器的失败均保留，后续仅定点补验。业务快照始终`ca9c8a19b6fc420a761ed8f31b40824409b4453df5c84150e4b67527393d5636`，0业务写/0模型请求。根已亲看.28/.84/390并批准静态等价。390底部工具栏/提示仍有基线裁切，单列后续响应式缺口，不宣称整页手机完整可用。C08继续partial。

## ABBA结果：不采用

15:42:28开始的独占窗口，[完整原始证据](../evidence/performance/relation-shared-svg-2026-09-21T07-42-28-967Z/README.md)。A1/B1/B2/A2 p95分别12.6/20.7/12.6/50ms，p99为16.7/33.3/20.8/66.8ms。A两端存在明显漂移，不能把B相对最后A更快当作收益，也不能用这次诊断替代原正式33ms验收。

整页Paint union分别302.908/432.604/388.723/435.792ms。viewport每次Paint平均0.819/1.438/1.159/1.467ms；MiniMap同样从A1的0.221增到A2的0.636ms，不能把漂移归因到边。B没有证明稳定减少绘制工作，且路径DOM从1899增至2325、SVG649增至650。机制复杂度和代价已增加，缺乏可采纳的性能证据。根明确不采用、不追加无界重复测量。8091已关闭，产品源保持原渲染；下一步独立修基线可见键盘焦点。

## 备选2（未授权编码）

保留原SVG结构，把特殊非缩放描边替换成随zoom计算的等价普通描边。Chromium有专门的描边变换/路径处理分支，但同时有绘制缓存，因此仍需测量。箭头必须按实机基线归一化：DOM stroke-width=1.25不等于已经证明1.25屏幕px，Chromium对non-scaling-stroke的marker单位还有scale修正。不得直接硬设marker为20。[描边实现](https://raw.githubusercontent.com/chromium/chromium/main/third_party/blink/renderer/core/paint/svg_shape_painter.cc)、[marker单位计算](https://raw.githubusercontent.com/chromium/chromium/main/third_party/blink/renderer/core/layout/svg/layout_svg_shape.cc)

## 本次验收与停止条件

同compiled副本以本机storage开关A/B，A走原路径。先验证.28/.84/.85/.86/1/2.5的全部path d/顺序/marker/实际矩阵、线宽与箭头像素、标签14px、真实elementFromPoint命中、Tab/Enter/Escape、卡片遮挡/标签穿透、长文节点、手机与原snapshot SHA。需要特殊z序、阈值动态切换与节点尺寸变化时全回退/保持几何，不向服务器写任何夹具数据。

根亲看截图并通过后，另约独占性能窗口。继续沿用正式33ms目标并检查长帧；本POC不变更C08 partial，也不通过减少关系或更改测量算法获取收益。无明确收益或有清晰度/交互回归则停止该候选。
