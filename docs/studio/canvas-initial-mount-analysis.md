# React Flow 初挂全量测量：静态诊断与最小候选

2026-09-21，生产正确性验收收尾后只读分析。未改产品源码、未开浏览器、未运行构建或压力。现有 profile 的 35,701 Layout 对象仍是待归因观察，不把源码推论冒充新运行证据。

## 已能从源码确认的链条

1. `studio/src/Workbench.tsx` 的 Canvas 从空 nodes 构建所有可见 BoardItem，只设置 `style.width`，没有 `measured` 或 `handles`。ReactFlow 已开启 `onlyRenderVisibleElements`。
2. 实际依赖为 `@xyflow/react` 12.11.6 / `@xyflow/system` 0.0.82。React 入口 `useVisibleNodeIds` 调用 system `getNodesInside(..., true)`；后者第 340 行是 `forceInitialRender = !node.internals.handleBounds`。**强制初挂条件是没有 handleBounds，而不仅是没有宽高。** 只补 initialWidth/initialHeight 或 measured 并不能消除全量初挂。
3. `adoptUserNodes` 经 `parseHandles` 恢复端点。新 store 没有内部节点时，单独 measured 无法恢复 handleBounds；完整实际 handles 才能避免强制挂载。此前生产 `Workbench-T5vMAfPC.js.map` 内相同依赖源也包含该条件，当前库结论不是错用另一版本。
4. NodeWrapper 初挂包含完整 CreativeNode 子树，即使未知尺寸时 visibility hidden。每个挂到共享 ResizeObserver；`updateNodeInternals` 读取 offsetWidth/offsetHeight、boundingClientRect 与 Handle 几何，之后才可以按视口裁剪。因此“先 1000 复杂节点，后约 91 个”符合源码机制，但尚缺首次挂载数量时间序列直接证明。
5. CanvasOutline 当前只给虚拟可见行绑定 `measureElement`。其同步尺寸读取可能恰好触发整个待布局页面的工作，不能从 virtual-core 高 self 直接认定大纲遍历 1000 行。

定位：本地 system `index.mjs` 的 getNodesInside 320、parseHandles 1639、adoptUserNodes 1671、updateNodeInternals 1868；React `index.mjs` 的 useVisibleNodeIds 2141、useNodeObserver 2180、NodeWrapper 2220、getNodeInlineStyleDimensions 2044。

## 不应直接采用的捷径

- BoardItem.height 不是当前 DOM 实测高度，Canvas 目前有意不把它写入 style.height。文本由真实内容和字号排版，图片/视频 `height:auto` 保留原比例；design 与音频又有独立规则。
- `initialHeight` 在当前 NodeWrapper 尚无 handleBounds 时会成为 inline height；`height` 会持续写 inline height。把一个常数塞进去改变了几何，不是免费测量提示。[官方动态尺寸说明](https://reactflow.dev/learn/advanced-use/ssr-ssg-configuration)
- `handles: []` 虽然使 handleBounds 对象存在，却丢掉连接端点；凭估计构造 left/right 坐标也会把未验证端点当事实。不能用这两种方式让基准变快。
- 不移除 offscreen 节点数据，不禁用首次 fitView，不减少关系，不关闭大纲测量，不裁掉长文或拉伸媒体来满足数字。

## 推荐最小可交付：仅复用完全匹配的真实几何

第一步只做**实际测量缓存的复用**，目标限定暖导航/同会话返回。首次无缓存仍沿用当前完整测量与 fitView，不声称解决冷启动。官方 Node 提供 measured 和 handles，尺寸由客户端测量写回。[官方 Node 契约](https://reactflow.dev/api-reference/types/node)

建议首个 A/B 只覆盖无媒体、无 design 的普通文字类节点，避免把媒体 loading/error/success 状态缓存错误；媒体节点继续现有自然测量。这样可以独立验证大部分文字卡片的初挂成本，真实图片比例与完整内容渲染不受影响。

具体边界：

- 仅从 ReactFlow 已完成 ResizeObserver 的内部节点取有限、正数 measured.width/height，以及完整真实 source/target handles 的 type/id/position/x/y/width/height。不得重新 query 每个 DOM 触发额外布局。
- 渲染缓存独立于 domain、BoardItem 与所有服务端命令。可按项目/方案/placement ID 存有界 sessionStorage，覆盖整页暖导航；不存正文或素材 URL，仅签名和几何。控制条数/字节，读写失败直接回退现有路径，登出清理。
- 命中签名至少包含 entity revision/type、placement width、candidate/adopted/count/takes 等实际渲染分支、布局版本、字体就绪状态/字号环境、desktop/mobile 媒体查询，以及 **fontBoost=min(2,max(1,1/zoom))**。目前缩放改变实际卡片字号，不能复用不同字号下的高度。首版只在有效保存相机存在且签名精确匹配时读缓存；无保存相机保留原首次适配。
- 首次构建只把真实 measured 和 handles 作为几何初值，不设置 height/initialHeight/style.height。节点进视口后仍正常挂自然内容并受现有 ResizeObserver 测量；Canvas 字数、CSS、媒体和正文入口完全不改。
- seeds 不得覆盖后来真实 handleBounds。每次实测 dimensions change 时从内部新几何更新缓存；缓存 handles 只用于新 store 的第一次 adopt。后续受控节点对象更新去掉 seed handles，保留新 measured，让 parseHandles 沿用内部真实测量。否则选择/资料更新会把过期 handle 坐标重新塞回去。
- 内容/宽度/字体/布局版本失配时同时不复用 measured 与 handles，退回正常实测；不要只清一半。位置变化不改变自然宽高，但不能让缓存恢复旧 position 或拖动状态。position、selection、locked、dragGeneration 回滚都沿用现有逻辑。
- 大纲仍保留全部对象和搜索。`pickOutlineEntity` 已先 setCenter 再 fit 实际卡片；必须验证远端缓存节点在这一过程中变成真实可见 DOM 后再完成定位，不能只对缓存框“定位成功”。关系列表定位还须保持选中对象和未提交正文。

这不是已批准实施。缓存方案的复杂度在失效规则，若测量显示冷启动才是主要问题，不能用它声称冷启动完成。

## 必需的 A/B 证据

1. 先在原版本用 initScript/MutationObserver 仅计数 `.react-flow__node` 的同步批次最大值，配合首次 ResizeObserver / dimension change 数、首个 Layout 时间点、稳定节点数与 bundle SHA；使用 profile 确认 35,701 对象发生在这一峰值。不要只每帧计数，瞬时全部挂载可能在帧间消失。
2. A 与 B 使用同一 1000/3000/200 夹具、相机、版本、字体和媒体响应条件；分开报告清空 cache 的冷导航、真实测量填充后的暖导航、已改 1 条内容的部分失效。保留第一次冷运行费用，不能把预热藏到计时之外后称冷启动。
3. B 需同时证明缓存命中数、初挂 DOM 峰值下降、Layout/measureElement 费用变化；正式首操作仍用既有脚本真实点击，不能换快一点的可操作定义。若 CPU/首操作无改善就撤回，不把较小 DOM 当实际收益。
4. 正确性覆盖长中英文/多行、空内容、候选按钮换行/多 Take、28%→100% 字号变化、390→desktop、浏览器文字缩放、无保存相机首次 fit、无效相机回退、项目/方案切换、远端大纲定位、Shift 框选/键盘/拖动回滚、内容远程更新。真实媒体维持原比例并另做重媒体 smoke。
5. 快照 SHA 与 Command POST 计数证明只是本地几何缓存；所选关系标签 14px、箭头方向和端点位置逐项复验。性能分析与视觉/交互证据分别留存。

## 冷启动后续

没有历史几何时，目前库的全量 handle 测量机制确实需要另一层策略；它不是一行配置可以无损关闭。视口粗估/分批测量/内容延后挂载都会引入首次 fit、远端长卡片边界、未初始化边与大纲强制定位的行为问题，应独立设计与取证。当前推荐先测峰值并完成真实几何暖导航小 A/B，不在生产冻结轮混入这种较大的改动。
