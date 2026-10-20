# 新关系版本性能差异的待验证点

后续实际诊断已完成：[11:11生产profile](../evidence/performance/profile-current-2026-09-21T04-30-36-497Z/README.md)。指向输入框自动高度测量、初挂virtual测量、全关系store检查与Paint；没有证明新只读列表是首要热点。本文保留采样前假设，不把候选当结论。

2026-09-21，只读源码/证据分析。未运行新profile、没有依据推测修改性能实现。30分钟持续测量期间不启动浏览器、构建、测试或服务操作。只有独立获批的标签遮挡修复处于待验证源码状态，尚未进入下列生产测量。

## 数字与比较边界

| 指标 | 旧23:27生产 | 新11:11生产 |
| --- | ---: | ---: |
| 选中p95 | 24.0 ms | 63.2 ms |
| 输入p95 | 6.2 ms | 10.8 ms |
| 暖首次可操作p95 | 1474.7 ms | 1923.3 ms |
| 默认关系平移 / 拖动p95 | 8.3 / 4.3 ms | 20.9 / 12.5 ms |
| 全部关系平移 / 拖动p95 | 49.9 / 29.2 ms | 41.7 / 25.0 ms |
| 初始节点 / 默认关系 | 91 / 6 | 91 / 6 |
| 稳态节点 / 全部关系 | 98 / 426 | 98 / 426 |
| 默认稳态 DOM | 4353 | 4412 |
| 全部关系稳态 DOM | 7293 | 6094 |

来源为 [旧结果](../evidence/performance/2026-09-16T15-27-08-408Z/result.json) 与 [新结果](../evidence/performance/2026-09-21T03-11-01-305Z/result.json)，均有真实命令/持久化审计。帧算法没有改变。Chrome从153.0.8010.36到153.0.8010.48，同批还有其它功能改动与共享宿主负载，不是只含关系变更的二进制A/B。默认DOM只多59个，不能据此把约39ms选中差值全归因于列表，也不能据此排除布局影响。全关系DOM减少1199个但平移仍超33ms。

## 候选成本与能证伪它的profile

| 位置 | 源码证据与界限 | 应测内容 | 仅在热点证实后的最小候选 |
| --- | --- | --- | --- |
| Inspector / CanvasRelations | Inspector以选中实体ID作为key，每次选择重挂；新列表过滤3000关系，当前六邻接记录各做source/target实体与位置find。默认列表只多小批DOM，不代表成本必然大 | 32次真实选中期间CanvasRelations/relationsForEntity/relationEndpoint CPU，React commit、Mantine ScrollArea ResizeObserver、Layout、Paint；区分控制器点击开销 | 如果查找占比明确，按doc.entities/boardItems建立一次端点Map；如果重复父更新占比明确，对稳定doc/entityId/onLocate做memo。保留全记录、顺序和失效原因，不折叠成隐形“前N条” |
| Canvas edges构造 | 新增1000实体title Map及aria标签，依赖doc.entities；旧版本只有firstPlacement Map和relations筛选。选择仍重建当前edges，未在平移中依赖x/y | 选择/名称输入时edges useMemo及MarkerDefinitions提交；统计创建对象数与对照旧源码 | 如果Map/重建明显，缓存标题Map，复用与本次选择无关的Edge对象；保证颜色、方向、aria同步。不可不更新修改过的名称 |
| SVG绘制 | 低zoom删除普通标签，但所选标签由约3px增至14屏幕px；新增markerEnd与non-scaling-stroke使28%线宽从约0.35px变1.25px。默认6边也受这两项影响 | 相同相机6边/426边平移的Paint区间并集、raster事件、Layout、UpdateLayoutTree、长任务；同时保存实际路径/标签数 | 只有证明特定绘制操作是热点才调整实现；保留可读标签、方向和细线。不能直接去掉箭头/缩小字或删除关系来过阈值 |
| store订阅 | 普通边没有新增逐边viewport useStore。Canvas/Hints各一个阈值布尔；选中邻接label每个订阅1/zoom，平移返回相同值，但通知selector仍会被调用。ReactFlow原有426个EdgeWrapper及可见边扫描继续存在 | use-sync-external-store selector检查、useVisibleEdgeIds、edgeLookup/position selector，分self/inclusive；判断label组件是否真重render | 若六个scale订阅成为可测热点，可让一次zoom scale切片供选中标签；只有布尔切片不能支持正确14px，不得偷换 |
| 节点与MiniMap | 从旧profile提取的Canvas节点同步effect/changeNodes/space段与当前4777字符完全相同；CreativeNode仅title属性新增，nodeFontBoost相同。不能说已证明节点完全无开销 | nodeFontBoost、NodeWrapper、MiniMap selector、PresenceOverlay分开记录，避免把MiniMap当CreativeNode。检查平移时是否节点数据引用变化 | 只对被证明的订阅/引用变化定位；不关闭MiniMap或可见节点。不凭旧trace声称本轮节点仍无重算 |
| 初载/控制器 | 旧profile有getDimensions/checkVisibility及Playwright可访问名称遍历成本；本轮仍一份完整快照，页面还有新chunk | 首导航/暖导航分段，实际节点挂载峰值、Layout对象数、网络decode与injected脚本CPU。比较相同可操作定义 | 保持真实点击口径；可另记页面可见点，不重定义正式首次可操作算法来制造改善 |

旧profile的源码快照位于 `evidence/performance/profile-2026-09-16T15-14-34-294Z/sources/`，早于旧23:27大纲虚拟化，因此这里只引用确实相同的节点段，不能把整个旧快照当作23:27源码。Marker/label的本轮绘制占比尚未测得。结束时CDP listener计数旧2998、新14736包含未回收对象和时点差异，不是泄漏证明，应与30分钟逐时样本及GC时点一起解释。

## 下一次诊断应留下的产物

在安静窗口，用同一已归档1000/3000/200夹具做只读采样，分别记录暖导航、32次选中、6边平移、426边平移。选择目标和相机保持一致，先记录默认关系数，再开启产品菜单“关系线”；不通过移除DOM做A/B。保存实际加载bundle/map与SHA、源码快照、CPU profile、timeline trace、DOM/路径/标签计数和before/after snapshot SHA。标签portal修复需要独立标记产物版本，不能将它的profile伪称为11:11 SVG标签版本。

解析按函数self和主线程事件区间并集；不把嵌套inclusive相加。profile本身增加开销，所以同轮诊断解释热点，正式p95仍用无profile的既有脚本。得到证据后只实施一个最小热点修正，保留完整关系数据及交互，再做同脚本复测。
