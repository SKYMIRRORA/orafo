# 已保存使用位置的只读导航

2026-09-21。本片实现素材影响清单到 Clip / BoardItem 的精确只读导航；其他类型保留完整身份详情，未声明已实现精确编辑页定位。已于 13:27:59 UTC 部署；独立生产 compiled 页面 6 组检查、11 图自审通过，Root 已逐张亲看正式 11 图并批准（统一记录见 docs/asset-usage-impact-root-review-20260921.md）。

## 身份与访问边界

- `workLocation.ts` 是纯身份解析与核验模块。校验当前 actor / workspace、项目与方案修订、原件 SHA / 字节数、实体与 Take、资源修订及 Clip 时间映射。Board 必须匹配精确 BoardItem ID；不退回同实体的第一处。原件库存、Take、Layer、Binding、Transcript 有严格联合类型，但本片不交给编辑页定位。
- 当前 Timeline UI 只支持 1000 的节目与源时基。纯核验仍能处理其他时基；UI 能力门闩明确拒绝，不把 48000 时间值传给旧毫秒渲染器。
- URL 的 `location` 请求身份在刷新、前进后退中保持。sessionStorage 意图按 workspace / user / requestId 隔离；缺失、坏 JSON、错 actor、错 scope 均保持只读并拒绝打开编辑子树。
- 返回只存原件与范围 ID、页码、cursor 栈、digest、选中 key 和滚动位置。重新进入影响清单重新 GET；不持久化保护名称、正文或旧影响结果。cursor 栈包含当前页及可选下一页。

## 页面与普通编辑区别

Workbench 在 `saved-location` 模式分支挂载专用 SavedLocationDesk。复用原 Canvas / Timeline，并使用已批准 `asset-usage-impact-location-session-v1.png` 提示条。普通 ProjectDesk、Inspector、助手、FocusEditor、字幕 Studio、导入导出和协作桥不会挂载。

Canvas 以精确位置的实际节点尺寸 fit，最大缩放 1；屏幕尺寸改变会重新定位同一节点。位置相机只存在内存，不改正常编辑 camera / context。保留隐藏状态，未解除隐藏。候选与聚焦入口原生 disabled；版本数量为静态文字。Timeline 选择精确 Clip / track，节目播放头与源入点分别计算，所有媒体初始暂停；只读模式不开放字幕 Studio。

进入编辑是明确按钮。重新 GET 身份与快照，核对当前权限、非归档状态、全部同身份本机 pending 项，然后进入普通编辑路径。未知提交存在时禁用。普通编辑恢复正常草稿、协作和命令行为；本片不提供清空未知提交的旁路。

## 异步与持久化边界

- useProject 新增 mode，默认仍为 edit。saved-location 读取服务端快照，不把 pending 乐观投影当已保存内容；不写正常缓存，不启动协作、不 replay，不修改 journal。
- 当前会话的 mounted / actor / scope / mode 代次守卫穿过 auth、lease requirements、lease GET、acquire、命令 dispatch 及异步 IDB open 之后。取消是专门控制流，不改写为“提交结果未知”。
- 已经派发命令的迟到成功回执可以按原 commandId 清理原 journal；不能清掉后来登记的不同身份。旧协作 presence DELETE 是原会话退出清理，与新只读会话写入分开记录。
- saved-location refresh 开始、403 / 404 / 其他失败、offline、SSE 断开都撤销旧画面和核验状态。重叠读取只有最新代次可显示结果。普通编辑离线缓存与草稿保留逻辑继续存在。
- api.ts 与 collaborationClient.ts 的 guard 都是可选参数；未传 guard 的既有调用保持默认流程。useProject 普通 edit 现在也会阻止已卸载旧会话的晚到准备请求新增写操作。

## 证据

- 纯模型最终 39 测试和 typecheck：`evidence/work-location-frozen-v2-20260921/`。
- 真实 Hook / IndexedDB 的 12 组异步边界：`evidence/work-location-hook-2026-09-21T12-53-39-865Z/`。全部 API 显式本地响应，包含默认 edit 的命令 / presence 对照；不把这些模拟请求称为服务器提交。
- 最终真实应用与 native366：`evidence/work-location-native-2026-09-21T13-05-10-652Z/`，5 组、10 图，两个专用项目、四方案完整快照前后相同，0 非 GET。局部测试预置真实 IDB unknown journal 和正常 editor draft / camera / context，均字节保持。缺失意图、旧修订、刷新、前进后退、390 / 320 和第二 Board 定位覆盖。
- 全应用状态专项：`evidence/work-location-states-2026-09-21T13-03-38-684Z/`，4 组、5 图。viewer 身份、404 和 48000 DTO 是明确响应注入；offline 是浏览器网络切断。显式进入编辑后的 presence 本地响应，服务器快照保持。
- Root 独立清单 → 目标 → 返回：`evidence/asset-impact-root-location-2026-09-21T12-54-13-312Z/`；该轮旧图含已随后修正的 Board 放大问题，不能替代最终视觉图。

真实归档 owner 已在 `evidence/work-location-native-2026-09-21T13-15-02-629Z/` 通过，Root亲看归档桌面 / 390 与修正后的320提示 / fps通过。生产 compiled 独立证据在 `evidence/work-location-production-20260921/`：新导入并归档的 A / B 项目，6 组、11 图、81 个浏览器 API 请求全 GET，四方案快照与本机测试 journal / draft / context / camera 字节保持。实际入口 SHA 与发布一致；没有 `/src/` 模块请求。没有改真实 workspace 成员权限。隐藏 Board 目前无公开创建命令，只有纯身份测试；未宣称真实隐藏夹具已验。所有测试使用合成原件，没有模型 / ASR 调用。

## 最终入口修正与部署脚本

- `work-location-states-2026-09-21T13-17-08-268Z` 四组通过。明确进入编辑只在 initialLocation 入口跳过旧 focus / assistant / 两个 legacy 意图，保留原意图与编辑草稿字节；首次实际选点、空白或框选之后恢复普通实体选择。真实 blank → node → fitAll → blank 的可见选中数量为0 / 2 / 0。普通编辑默认路径没有这些初始覆盖。
- `work-location-native-compiled-compatible-20260921` 六组通过。新版脚本不 import `/src/*.ts`，按已冻结合同构造位置意图，使用独立 IndexedDB schema种子；其后浏览器所有请求只GET。已按明确8089/private login/new production manifest 完成生产执行；详情与未覆盖边界见生产目录 README。
