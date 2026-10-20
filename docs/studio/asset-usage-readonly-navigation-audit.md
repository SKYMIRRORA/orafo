# PF18.4/PX18 已保存位置只读导航副作用审计

2026-09-21。只读静态审查，不修改产品、不启动浏览器、不写生产、不调用模型。此文记录 Entity 接线过程中的审查切面，不代表最终实现或浏览器验收已通过。原 usage-impact DTO/data/test 三文件继续冻结。

## 结论与最小范围

`useProject(..., 'saved-location')` 是合适的显式模式，默认 `edit` 必须保持。仅设置 `editable=false` 不足：普通编辑器子树会写本地草稿，导航相机和上下文会覆盖普通工作状态，旧 edit 实例晚到的异步工作也可能继续写入。

首片只支持纯解析已通过的 Clip/Board 位置。建议在 `App.tsx`、`Workbench.tsx`、`Timeline.tsx`、`useProject.ts` 这组已授权文件内隔离：

- 独立只读定位意图与生命周期；不消费普通导航目标、不改用户默认编辑分支或相机。
- 只展示原服务端 snapshot，不混入本机 pending projection，不打开草稿编辑器或它们的模态入口。
- 只读期仍允许 GET 刷新、SSE、精确选择、滚动、相机和媒体播放；这些动作不产生编辑权、命令、Run 或本地创作草稿写入。
- 恢复编辑是明确操作；先核对同 actor/workspace/project/branch 的 pending、冲突与正在执行的提交。未知提交不能借进入编辑自动重放。
- 用 mounted/scope/mode generation 防止晚响应写错作用域。仅给新只读实例加开关，不能宣称已取消先前编辑实例内部的异步提交。

不建议为首片扩改每个制作工作台。无法继承只读合同的入口暂不挂载，正常编辑模式仍按原行为开放。

## 审查版本

下列 SHA 是阅读时工作树切面。Entity 正在继续实现，之后行号可能变化；应按函数名复核，不把本表作为最终发布 manifest。

| 文件 | SHA256 |
| --- | --- |
| `studio/src/useProject.ts` | `fb8f2008e7040367bf1d650183984efa7a30ab0d6a46040cb8242e3d484657b5` |
| `studio/src/workLocation.ts` | `e89666485fffc7217a583c5b5ff36096d40bb6b204e83d835b754e2be2bb3c06` |
| `studio/src/App.tsx` | `f707fcd696cea0257157e249d313343ed35469107171a4c60ee06b6f7a0f76bb` |
| `studio/src/Workbench.tsx` | `edc99cce6dd797a234bdc9f9ce686173475402294a946173ab42f2e91dcf63d5` |
| `studio/src/Timeline.tsx` | `38a319baf97b9be83d2ff84a9b52fafb60cc0e5b290bb18a0095d0f3e1094699` |

`workLocation.ts` 的 parse/map/resolve 是纯函数：没有 DOM、storage、媒体或网络副作用。当前 resolve 只支持 Clip/Board，其余合法 kind 返回 unsupported；不得导航后默认退回可编辑对象来冒充精确定位。

## 已知三项以外的实际路径

根任务已知 `useProject` 自动 journal replay、`collaboration.start()` presence、Workbench 自动 `ensureLease`。下表列额外路径及关联边界。

| 路径与阅读行号 | 触发与实际副作用 | 最小处理/验收点 |
| --- | --- | --- |
| `Workbench.tsx:261–348`，`savedContext` 与 context effect | 挂载读取普通编辑视图/selection/focus/right，随后每次变化覆盖 `orafo-context-<user>-<project>-<branch>`。定位会改正常工作上下文；恢复的 focus/assistant 还会挂载写草稿子树。 | saved-location 使用本次目标的内存视图，跳过普通 context 持久化；原 key 字节保持不变。 |
| `Workbench.tsx:1307,1534–1538`，Canvas 默认相机及 `onMoveEnd` | `setCenter`/`fitView`/`setViewport` 引发移动结束时，普通 `orafo-view-<project>-<branch>` 被改写；不限于用户拖动画布。 | 只读定位相机不写普通 key；返回编辑仍恢复原相机。此 key 目前无 user 维度，首片不要扩大重构或添加新的跨账户写入。 |
| `Workbench.tsx:303–311,393–420` | 挂载会读取、删除 `orafo-lifecycle-target:*` 与 `orafo-open-target:*`，并设置view/focus/modal；可能覆盖精确目标、消费另一个普通导航意图。 | 只读模式不消费这两个旧 key。使用独立 requestId/actor/完整定位意图；旧 key 原值保留。 |
| `App.tsx` 的 `onBranch` | 写入 `orafo-branch-<user>-<project>` 后导航；如果定位复用此回调，会改用户下次普通打开项目的分支。 | 只读分支定位与普通编辑分支偏好写入分开；不得伪造切换工作区以取得目标权限。 |
| `collaborationClient.ts:128–137,151–160,172–199` | 已活跃 client 定时 presence PUT、活动 lease renew POST；`position/cursor/follow(null)` 也可发 heartbeat。stop 的100ms回调会DELETE旧presence。仅去掉 start 调用并不等于没有活跃 registry client。 | 只读不挂载 presence/follow/lease交互，不操作旧编辑 client 的active/follow状态；正常编辑关闭时既有presence清理要和新只读会话发起的写区分记录。不能把必要旧会话DELETE说成新的只读业务写。 |
| `Workbench.tsx:1168–1176`、`editors.tsx:210` | FocusEditor 对 script 有独立例外，即使desk editable=false仍可能挂载；图像编辑器挂载无条件saveDraft。Design/Text已有dirty恢复也会持久化。 | saved-location优先使用 `ReadOnlyObject`，不能经 script 例外进入FocusEditor。不读取/覆盖草稿来代替已保存正文。 |
| `ScriptStudio.tsx:18–35` | 从普通编辑草稿恢复；effect dirty时写draft，clean时删除key；live revision变化会换state。它自己按成员角色/归档判断写权限，不认识useProject mode。 | 首片不挂载；正常编辑仍保留其原恢复逻辑。不能仅禁用外层保存按钮。 |
| `Timeline.tsx:93,97` → `CaptionStudio.tsx:19–49` | “字幕排版”入口未受Timeline editable控制。CaptionStudio挂载/refresh会写普通字幕draft key，按owner与归档自行判断writable，并可直接prepare/sendCommand，不走传入command。 | saved-location禁用/隐藏该入口，不传假viewer身份。Timeline本身时间播放/缩放/选择effects没有server写或持久化。 |
| `Workbench.tsx:980–990` → `Runtime.tsx:1133–1169` | 正常AssistantPanel挂载和entityId变化写助手草稿。改editable=false后会走`Runs`备用面板；`Runs:435,579` 自动选第一条并挂载RunDetail，后者`647–650`写/删run输入draft，且仍按真实owner开放输入/继续。 | saved-location不要把普通只读成员备用“制作记录”子树当无副作用替代。首片仅展示位置信息；若日后加原回执查看，要专门只读投影。 |
| `Workbench.tsx:890,1180–1186` 的制作/上传/集合入口 | 多数入口不由统一editable封死，子面板有直接API。UploadTasks挂载、4秒轮询、online刷新都会 `rememberUpload` 写本地回执；不只是选择文件时写。 | saved-location不开放这些入口或挂载旧打开状态。不可把外层command挡住作为全部子树只读证明。 |
| `useLocalDraftJournal.ts:5,20` 与调用方 Collections/BrandKit/Voice等 | 首次挂载可迁移旧草稿；meaningful草稿恢复后持久化新记录并写session pointer。不是服务端写，但确实改变本机创作恢复状态。 | 不挂载相关工作台即可，无需本轮改该通用hook。 |
| `Inspector` `Workbench.tsx:1597–1647` | Inspector自行按cachedSession/归档判editable，不继承desk readonly；已有 onBlur/串行save可以调command。effect本身只保留/同步内存字段，未发现自动网络保存。 | 只读外观、字段readOnly和入口guard要一致；切换模式/作用域时不能通过重新挂载丢掉原编辑器尚未落盘的内存输入。 |

`ProjectConflict.tsx` 挂载、online和SSE主要是GET/内存状态；未发现自动保存字段选择。选择字段操作会写原journal，resolve/discard会写入或删除；因此只读会话不开放这些处理动作。不能为了显示“没有冲突”清掉原journal。

## `useProject` 异步边界：当前 mode 稿仍需验证

### 1. 晚到 refresh 与卸载

`refresh:84–97` 在 `await snapshot` 后启动协作、写 cache，再 `await ownPending` 后 `show`。effect 的 `live` 只包在外部 initialRead.then/catch，**不保护 refresh 内部**。

- edit实例卸载时 `readOnlyRef` 仍为false；其旧GET晚回可以重新启动旧collaboration、写snapshot cache。
- 同一个hook切mode或scope后，旧refresh可把旧doc放进新store；一个readonlyRef不能证明响应仍属于发起的project/branch/actor。
- 只读→编辑切换后，前一个只读GET晚回若只看“当前mode=edit”，也会执行原本只读请求不该触发的cache/start分支。

建议捕获每次工作的generation及scope，在每个await后、任何持久化/协作/展示前检查；cleanup递增generation。新只读refresh不能借晚到时的新mode变成编辑refresh。过期结果可丢弃，但不删除原草稿或回执。

### 2. replay 的失效错误不等于网络结果未知

`replay:107–131` 在await auth后调用requireEditing；此函数现在抛普通Error。若edit→saved期间失效，catch会走“离线”分支，把已有resolution写成unconfirmed并 `journal(operation)`。即使没有发POST，也改变了原待核验记录。

建议用可识别的生命周期失效控制流，在副作用开始前直接退出。未dispatch的只读失效不能伪装为网络失败；已经dispatch的原回执必须继续保留原identity，不能回滚或自动重提。

### 3. 下层 prepare/send 内部还有 await

`api.ts:168–174` 的 `sendCommand` 在未提供prepared proofs时，会 `await prepareCommand`，随后直接POST。`collaborationClient.ts:34–47` 的prepare会先POST lease-requirements，再start/ensureLease；注释中的“只读preflight”并不代表整个prepare没有presence/lease写。

- replay即使在调用sendCommand前检查mode，也可能在lease requirements或lease读取暂停期间导航，恢复后继续POST。
- command在 `await ownPending` 后到prepare之前缺重新检查；keepMine在 `await replacePending` 后直接send，同样有窗口。
- `journal/replacePending/unjournal/cacheProject` 自身会await IndexedDB open；外层一次检查不能停止已经进入的存储事务。

最小方案由主任务定：若要保证等待中的旧编辑调用“导航后0新增POST”，需要可传递到prepare/send最终副作用点的live guard，或在有在途编辑/preflight时阻止进入只读导航，待原调用明确收尾。不可只用queueCount=0判断无在途工作，因为prepare发生在journal之前。

Entity交叉核对的更深调用链也成立：prepare的requirements/auth等待 → `manager.start` → `ensureLease`等待lease GET → `act`等待start/lease GET → pending持久化与lease POST。仅在 `api.sendCommand` 添加commands的beforeDispatch guard，仍挡不住已进入上述链的晚到lease操作。若选择guard透传方案，应同时覆盖准备路径、ensureLease/act及其最后persist/dispatch点，并明确已经dispatch的原操作不能被当成未发送删除。

不建议本轮未经验证就改所有编辑默认流程。若扩改通用API签名，guard应可选且默认行为兼容；需对普通编辑replay、lease取得、409冲突和丢回执保留各做对照。

## 正常编辑回归风险与明确边界

1. 保留默认 `edit`，别把cachedSession/真实role临时改成viewer；否则会影响所有工作台、其它窗口与权限缓存。
2. 不全局关闭 cache/projectPending/replay/presence。只对本只读定位会话隔离，普通编辑在线同步、离线journal和草稿恢复要继续工作。
3. 不把模式切换挂在普通project revision上。SSE/刷新会更新revision，不能因此remount Timeline、ClipReplacement或Inspector，丢掉当前输入和unknown替换会话。
4. 精确目标过期、scope不匹配、离线或缺少intent时失败关闭，不能退化成默认编辑项目。当前`main.tsx:52–54`只保留branch；若新增只读URL参数，需要同步路由白名单，刷新/前进后退都不能丢mode后落入edit。也可以不用新增URL参数，但必须明确刷新恢复/失败策略。
5. ClipReplacement本身冻结base，刷新只清确认勾选，未发现自动server写。不能为了应用定位target任意改其key或重新挂载，绕过unknown会话。
6. `App` auth revalidation 是GET，`setSession`会更新 `orafo-last-session`。这是身份缓存，不是创作草稿；验收应分别记录，不能把它误算为修改作品，也不能把整个localStorage清空来得到“无草稿”。
7. `useCollaborationControls` 本身仅订阅；`ReadOnlyObject`仅重置媒体错误并显示原件；Timeline播放/ResizeObserver是本机UI变化。应保留这些真正可用的只读功能，不把界面全部禁死。

## 应执行的真实状态断言

此文没有运行以下测试；交由Entity独立hook和实际页面验收，已发送具体边界。

| 场景 | 必须预置的状态 | 应断言 |
| --- | --- | --- |
| 新只读mount/refresh/online/SSE/reconnect | 目标scope里有真实IndexedDB pending unknown命令、普通cache、context/camera/branch偏好、编辑器draft | 只GET与SSE；0commands/Run/upload/lease/presence新写；原命令/草稿/cache/context等字节或规范内容保持；画面来自server saved snapshot。 |
| 延迟snapshot后卸载/换project/换mode | 精确控制旧snapshot响应，不能仅sleep猜测 | 释放旧GET后不start旧client、不cache、不替换新doc；新位置仍显示新scope。 |
| replay在auth处暂停后失效 | 含resolution字段的原journal | auth返回后0新POST，原resolution/identity/queuedAt仍相同，不能被伪记unconfirmed。 |
| 旧edit在lease-requirements/lease GET处暂停 | 原队列或prepare尚未journal的新command | 导航被明确阻断，或释放后末guard禁止任何新lease acquire/business POST；不只检查顶层command函数没被调用。 |
| keepMine在replacePending前后暂停 | 原提交、用户选择、复核revision | 没有以新只读会话发送替代命令；若原替换已持久化，原identity必须可恢复，不能丢掉/再造。 |
| 定位导航与原编辑状态共存 | 普通context指向FocusEditor/assistant；两个legacy target key存在；有dirty Inspector/unknown ClipReplacement | 不自动挂载制作/草稿子树，不消费旧目标，不覆盖相机；有在途/dirty/unknown时不会无提示remount丢输入。 |
| 只读页面的所有可点击出口 | 实际owner、active项目，不靠viewer或archive掩盖 | Caption/Assistant/上传/集合/品牌/脚本/候选采用等不能在此会话旁路写。权限变化后仍只读。 |
| 默认编辑对照 | edit省略第四参数，有一条合法pending；另有409及unknown夹具 | 合法队列仍按原逻辑同步、协作可启动、取得lease；409草稿保留，unknown不被只读开关清理。 |
| 明确进入编辑 | pending=0、conflict=0、无在途；当前scope、权限和最新saved snapshot有效 | 只有用户明确动作后才恢复正常编辑。存在pending/unknown时先核对，不因mode切换自动补发。 |
| 刷新/前进后退/另tab actor变化 | 只读定位路由/意图已在用 | 仍为只读或明确不可恢复状态；从不静默落到edit，不跨actor读取旧目标。 |

建议分别采集网络method+path、服务端commands/Run/lease/素材计数、真实IndexedDB commands/snapshots内容、按前缀的本地草稿/相机值；单一“按钮disabled”或“0业务命令”不足以证明该合同。
