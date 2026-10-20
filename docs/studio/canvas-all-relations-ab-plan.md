# C08 全关系平移：最小对照计划

2026-09-21。当前未改产品依赖、Workbench 或关系组件。完整数据、方向、标签、命中和键盘可达性是固定条件。暖导航1.9s已在3s目标内，因此暂停几何warm-cache，优先解决旧正式基准全关系平移41.7ms超过33ms这一项。

后续P1已获根批准并完成一次[新生产浏览器局部ABBA](../evidence/performance/relation-compositing-2026-09-21T06-36-46-939Z/README.md)：426路径语义完全相同，B的Paint/Raster与p95下降，但卡片小号标题、角标和图标明显像素化；本人及根代理亲看后已拒绝整viewport方案。未改产品或登记C08通过。LayerTree列表未取得，具体图层/GPU后端未知。

## 已知成本与边界

- 实际库12.11.6的 EdgeWrapper 每条有3个 useStore：edgeLookup、defaultEdgeOptions、端点位置/zIndex。426条约1278个订阅回调；Zustand每次store set通知全部监听者。React.memo只阻止提交，不阻止store selector检查。
- 当前 CanvasRelationEdge 已 memo。普通标签只有父级zoom阈值订阅，选中6条才订阅1/zoom。继续给它加memo无法去掉库 wrapper 订阅。[官方性能建议](https://reactflow.dev/learn/advanced-use/performance)
- 旧实际profile里 edgeLookup selector self60.1ms/8s、端点25.4、visibleEdgeIds25.6；通用React/use-sync外部store还含所有节点/Minimap订阅，不能全部算到边。主线程Paint397.1ms/8s，没有GPU/raster完整归因。它是SVG标签旧版本，不是新portal版本正式复测。
- 关focusable/selectable或置hidden仍会创建wrapper及其订阅；关闭onlyRenderVisible会把3000边挂上。这些不是可用优化。
- 本轮[真实路径诊断](../evidence/performance/relation-visibility-2026-09-21T07-10-production/README.md)证明426边中84条可保守安全排除，但相邻相机351边仅9条可排。这个下界不足以支持立即加入复杂路径裁剪；也不能从中推断20%的wrapper减少等于20%的帧改善。

## P1 已完成且拒绝：现有 viewport 的合成提示

**假设 P1（未证实）**：几百个 SVG 在平移时大量重绘的一部分来自浏览器没有复用合成图层，而非关系内容变化。唯一候选是给已存在、已transform的 `.react-flow__viewport` 加 `will-change: transform`；不对每条边建层，不改变 SVG、stroke、marker、label、命中区域或节点尺寸。这只是提示，浏览器可能已经做了同样的事；无收益就直接弃用。

它应先在本机独立 compiled 候选上对照，不能通过运行时删DOM、关线或改正式测量算法来制造结果。若只为诊断临时注入同一个CSS声明，必须标成浏览器局部实验，不作为交付版本或正式通过证据。W3C把will-change定义为渲染准备提示，并未承诺性能改善。[SVG绘制规范](https://www.w3.org/TR/SVG2/painting.html#WillChangeProperty)

验收设计：

1. 同一冻结新portal源构建A/B，唯一差异为一个CSS声明；Inspector候选先固定为同一版本。相机x3/y57/z.28、同一对象选中、原426路径ID/d/marker属性、6个14px标签与节点集逐项相等。
2. 单独诊断A/B的 LayerTree：图层数量/大小、compositing reasons、Paint union、RasterTask/Composite事件，观察是不是实际减少重绘。没有layer变化且没有Paint/Raster下降便不保留。
3. 正式不带Profiler，按现有benchmark手势/rAF/p95算法做 ABBA，两侧都2s热身+同样8s平移；分别留默认6边与全关系样本，保留真实移动证明。目标仍全关系p95≤33ms；不把旧profile41.7与新单次数字当可靠A/B。
4. 加层不得引入不合理的大型纹理/内存增长、缩放模糊、文字变化、SVG或label被截、节点/边交互层级变化。检查390、.28/.85/1/2.5缩放、触摸/键盘选中、label覆盖卡片且穿透，截图根审。
5. 若P1无效，再用真实trace决定P2或停止猜测；不继续叠加translateZ/filter/contain等多个变量。

## 备选 P2：等价线宽实现，只在绘制热点证实后

当前可见path为 `vector-effect:non-scaling-stroke`，线宽1.25；透明交互path独立20用户单位。可验证假设是non-scaling-stroke在祖先transform下增加重绘；不能直接删该属性让线在.28变成0.35px。

候选只把可见线宽改为 `1.25/zoom`，由**一个**父级zoom切片供给所有边，透明交互path保持原样。marker当前使用strokeWidth单位，直接修改strokeWidth会同时放大箭头，必须先在隔离SVG中把marker换成等价userSpaceOnUse大小并验证其实际像素几何。SVG规范明确这两种markerUnits的坐标区别。[Marker规范](https://www.w3.org/TR/SVG2/painting.html#MarkerUnitsAttribute)

在多档zoom的原/新截图、箭头尺寸和端点位置不能证明等价前，不进行性能比较、不接产品。P2不是当前获批实施，不能用小字/细线或无箭头的快版本当结果。

## 订阅聚合为何暂不作为最小修改

库没有公开的“只替换EdgeWrapper订阅策略”插槽。edgeTypes在wrapper内部；不改vendor时要真正去掉426组订阅，就得把关系渲染移到应用自己的层。仅CSS隐藏原wrapper仍付全部订阅成本。用edges=[]再自己画线还会影响ReactFlow的edgeLookup、连接/选择行为，不能只保留样子就称等价。

若未来证实订阅是主瓶颈，隔离POC可以保留每条SVG/path/aria/命中和Tab/Enter/Escape，先只将几何订阅聚合、保持相同SVG根数量来分离CPU变量；之后再另测合并SVG根的绘制变量。必须覆盖节点拖动/ResizeObserver/媒体加载、选择、关系创建、远端更新、端点缺失，以及当前普通点击关系会通过库清除节点选择的行为。官方ViewportPortal仅提供同一坐标系挂载，不承诺自动复制这些语义。[ViewportPortal](https://reactflow.dev/api-reference/components/viewport-portal)

路径几何诊断、整viewport及仅边层合成提示对照均已完成。两种合成提示均暂不采用，下一假设仍需先根据trace及视觉风险单独评审；当前不进入更大的订阅POC。全程不删真实关系、不把partial改成C08完成。

## P1b 静态可行性：仅现有关系层合成

唯一候选 CSS 是 `.project-desk .react-flow__edges { will-change: transform; }`。只在独立浏览器注入，不改生产源代码。不得同时加 transform、宽高、overflow、contain、stroke、裁剪或减少路径。相同 A/B 诊断是否真的降低绘制成本，不能用全viewport结果代替。

已读当前 @xyflow/react 12.11.6 的 GraphView、EdgeRenderer、EdgeWrapper 与 CSS，以及 system 0.0.82 的 getElevatedEdgeZIndex：

- `.react-flow__edges` 保留 MarkerDefinitions 和每条原生 EdgeWrapper SVG，包含可见非缩放 stroke、marker、20用户单位的透明交互路径和普通 SVG 名称；事件处理器、Tab/Enter 语义均仍由原 EdgeWrapper 负责。只改变祖先绘制提示并不删除订阅或 React 提交。
- 6个选中邻接标签位于**兄弟** `.react-flow__edgelabel-renderer` 内，节点位于另一个兄弟 `.react-flow__nodes`，因此不直接进入这次候选层。选中标签原14屏幕px、z1002、pointer-events:none和路径坐标应保持。
- `will-change:transform` 会提前创建 stacking context，因此不能只凭 DOM 相同认定交互等价。当前 Canvas 无 parentId、边未指定 zIndex，ReactFlow 组件默认 elevateEdgesOnSelect=false；system函数在这种组合下返回0。候选预计仍在节点下，但必须比较真实 hit-test，不能据此支持未来有父节点或需要跨层升高的边。
- 原 `.react-flow__edges` 是绝对定位、未设宽高的容器，子 SVG overflow:visible。浏览器可能拒绝单独合成，也可能按溢出范围分配较大纹理；LayerTree仍采集失败时必须注明未知，不能声称已证明图层/纹理成本。
- ≥.85 时的普通名称仍在边层，低缩放路径和箭头也可能改变栅格质量。若有低缩放性能信号，必须另验正常/最大zoom普通名称与箭头、390、标签穿透及节点拖动，视觉无损才可进入编译候选与正式33ms基准。

初步诊断沿用同版本、同已归档1000对象夹具、同426真实路径、同相机/选择/2秒热身/8秒手势、同 tracing 的 ABBA。增加原边SVG z-index、pointer事件属性与路径/卡片实际 hit-test 等价对照；前后完整domain SHA及实际bundle取证，全部页面写阻断，0模型调用。只测低缩放的初步结果不能代替完整交互或C08验收。

### P1b 实测结论（根批准窗口，已完成）

[ABBA完整记录](../evidence/performance/relation-edge-compositing-2026-09-21T06-47-58Z/README.md)显示：A的p95为41.5/50.0ms，B为33.5/37.6ms，仍未满足33ms；B的p99达104.1/108.3ms，明显高于本轮A。Raster统计下降，Paint改善不稳定，Layout增加。LayerTree仍无可用列表，不推断具体GPU或层数。

426条语义和1663个屏内路径采样点、78卡片点、6标签中心命中均相等；.85/1两组也保留普通SVG名称。亲看后发现B在.85的普通名称模糊，卡片字体抗锯齿也变化，因此兄弟层DOM结构不能作为像素隔离保证。原脚本在最后2.5选点控制器断言退出的失败保留，[仅静态补验](../evidence/performance/relation-edge-visual-followup-2026-09-21T06-55Z/README.md)已完成2.5两图与最终快照GET，没有重跑性能。**不建议落地任何这两种合成提示；生产保持原绘制，C08仍partial。**
