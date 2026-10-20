# 浏览器与编辑器验收记录

## 真实服务路径

2026-09-15 在 Windows 本机使用 Chromium 153、Go API、PostgreSQL 和实际媒体 worker。浏览器通过工作室登录表单进入专用验收账户。密码只从被忽略的本机文件读入进程，不进入截图、请求记录或报告。

当前实际项目和完整路径记录见 [latest-browser-e2e.json](../evidence/latest-browser-e2e.json)。验收项目以 `[验收]` 开头，保留供复查。所有原件与候选来自明确的本地上传或本地合成媒体；本组测试未调用生成模型。

| 路径 | 实际通过内容 | 证据 |
|---|---|---|
| 视觉与四镜项目 | 默认模板、设计图层保存、PNG新候选、双版本显式采纳、图片蒙版/裁剪旋转、刷新重开、四镜真实素材预览、字幕及ZIP下载 | [主浏览器结果](../evidence/e2e-2026-09-15T06-46-58-175Z/results.json) |
| 成片与固定审核 | UI提交媒体任务、worker产出、浏览器下载、1280×720/25fps/16秒MP4全片解码、中文字幕；冻结审核批准后修改剧本，旧内容及决定保持 | [交付和审核结果](../evidence/e2e-2026-09-15T06-46-58-175Z/delivery-review-results.json) |
| 方法工作台 | Prompt两版发布、中文变量编译、Skill正常/缺料校验和版本撤销、记忆确认/更正/停用/删除、跨项目隔离、移动端宽度 | [方法结果](../evidence/e2e-2026-09-15T06-46-58-175Z/methods-results.json) |
| 素材替换 | 8秒原片的5–8秒映射到3秒新片的0–3秒，仅修改指定usage；另一次使用、全局采用版和刷新结果正确 | [替换结果](../evidence/e2e-2026-09-15T06-46-58-175Z/clip-replacement-results.json) |
| 预览版本与素材库 | 修改输入后旧编译/校验隐藏；真实素材网格、筛选、项目切换、引用位置、原件下载SHA256、移动端及返回项目 | [工作区读取结果](../evidence/e2e-2026-09-15T06-46-58-175Z/workspace-read-results.json) |
| 编辑器扩展 | 字重/字距/行距、多选对齐、图片翻转/对比度/饱和度真实保存和PNG候选，采用原件保持，重新打开后参数保留 | [高级编辑结果](../evidence/e2e-2026-09-15T06-46-58-175Z/editor-advanced-results.json) |

| 原子时间线 | 真实8秒MP4、移动/滑动/两端修剪、端点吸附、单命令拆分、插入/覆盖/波纹删除与UI撤销、锁轨/静音、字幕时间修正及删除撤销、1440/1920/390宽度与重开 | [时间线结果](../evidence/timeline-2026-09-15T07-55-36-699Z/results.json) |

## 独立的局部验证

- [editor-render-results.json](../evidence/editor-render-results.json) 是确定性 Canvas 渲染测试，覆盖蒙版外像素、透明度保护、裁剪/翻转/旋转/滤镜、字体度量、图层对齐和PNG解码。它不证明服务持久化。
- [editor-interaction-results.json](../evidence/editor-interaction-results.json) 使用显式的组件测试替身验证编辑和键盘交互，不作为真实后端证据。
- editor-core 与 timeline-core 的 26 个单元测试覆盖投影、冻结范围、条件撤销、命令恢复、整数时间、源映射和剪辑预览；新增非整数映射与完整源范围边界。

- [timeline-interaction-results.json](../evidence/timeline-interaction-results.json) 明确使用组件夹具，验证 Escape 取消零提交、拖动中刷新保留冻结版本及只读模式，不作为实际后端证据。
- `backend/internal/data/timeline_edit_test.go` 通过真实 PostgreSQL 验证原子拆分幂等、六种编辑、源范围/精度/锁轨/邻居冲突与按字段撤销；数据库夹具媒体元数据不等于真实解码媒体。

## 复跑入口

```text
node rebuild/scripts/e2e-browser.mjs
node rebuild/scripts/e2e-delivery-review.mjs
node rebuild/scripts/e2e-methods.mjs
node rebuild/scripts/e2e-clip-replacement.mjs
node rebuild/scripts/e2e-read-workspace.mjs
node rebuild/scripts/e2e-editor-advanced.mjs
node rebuild/scripts/e2e-timeline-edit.mjs
node rebuild/evidence/timeline-interaction-check.mjs
node rebuild/evidence/editor-render-check.mjs
node rebuild/evidence/editor-interaction-check.mjs
```

真实服务脚本读取 `rebuild/.local/workspace-login.json`；需要 API 和 UI 已启动。主脚本新建独立验收项目，后续脚本使用其记录。后续编辑测试可能增加候选和图层，不应指向正式用户项目。候选发布与采纳是分开的明确操作。

## 未覆盖的边界

四镜MP4是四张真实静图的装配，不能当作模型生成的连续视频。源替换视频使用本地确定性合成与精确截取，不能当作供应商重拍证据。固定审核已验证两名指定成员分别批准与实时汇总；记忆测试没有历史模型请求，不证明供应商侧擦除。Windows真实IME、触控板、多浏览器、性能上限、多人并发、完整专业音画处理及全部规格条款仍由[全量需求矩阵](requirements-matrix.md)跟踪。

## 独立部署与协作补充验收

新版 UI 的 Docker 更新、资源保留、动态代理恢复和真实离线基础回归见 [最新生产验收](deployment-acceptance.md)。该记录明确本轮构建版本及覆盖边界，与下列早期完整领域流程分开保留。

| 路径 | 实际通过内容 | 证据 |
|---|---|---|
| 生产离线恢复 | Chrome真实断网、生产Service Worker重载、IndexedDB草稿、一次提交重放、同字段冲突及只更新所选字段 | [离线结果](../evidence/deployment/offline-results.json) |
| 项目包跨环境 | UI导入新身份、原件SHA一致、来源审核隔离；Linux工作进程重新生成并下载16秒MP4，完整解码 | [导入与Linux导出](../evidence/deployment/import-render-results.json) |
| 成员与多人审核 | 两浏览器邀请入组、只读制作权限、两人分别批准；实时降权与停用后返回登录 | [成员结果](../evidence/members/results.json) |
| 备份与恢复 | 原生和完整Docker工作室恢复到新数据库、媒体卷和S3桶，全部表指纹、媒体SHA与等待任务历史核对 | [恢复说明](backup-restore.md) |

复跑入口为 `scripts/e2e-offline.mjs`、`scripts/e2e-deployment-import.mjs`、`scripts/e2e-members.mjs`，都只使用专门验收账户和项目。邀请密码和凭据不进入公开证据。

## 历史、项目资料与只读对象新版

2026-09-15 独立生产构建的真实 Chrome 验收通过。包含作者/类型限制的条件撤销、资料并发更新保留草稿、检查点离线与重复点击、固定快照读取、真实只读成员、两个独立素材引用及 SHA256 下载；另将真实成功请求的浏览器回执丢弃，确认输入只读、未知结果禁止重复提交且服务器只保存一份。测试项目均归档、临时成员均停用。详见 [结果与15张截图](../evidence/ui-redesign-history/README.md)，复跑入口为 `scripts/e2e-history-details-readonly.mjs`。

## 按生成图重做后的实际界面回归

本轮先生成设计图、记录批评并修订，再改产品页面。生成图仅表达设计目标；下表各项行为由独立真实浏览器或明确的夹具验证。以每份result中的测试性质为准，不能将夹具、静态图或模型配置状态合并声称真实模型制作通过。

| 界面与控件 | 实际验证 | 证据 |
|---|---|---|
| 首页与项目集合 | 原件封面、项目范围待选、筛选/排序/视图、Ctrl+K、手机双44px创建/导入 | [工作区](../evidence/ui-redesign-workspace/initial-check.json) |
| 账户与工作区隔离 | 真实ReactQuery/IndexedDB，显式API夹具覆盖用户/工作区/权限变动及离线；另做真实后端首页口径核对 | [缓存](../evidence/workspace-cache-isolation/result.json)、[首页](../evidence/workspace-home-states/real-backend.json) |
| 项目包导入 | 真实ZIP拖放/选择、可选名称、非法包拒绝、等待关闭防护、完成卡片关闭后项目可见、原件哈希 | [导入](../evidence/ui-redesign-import/result.json) |
| 画布 | 选择/抓手/空格、实体与相机拖动、Shift框选、手机工具横滚和焦点、三个视口无节点交叠 | [操作](../evidence/canvas-tools-2026-09-15T10-04-59-972Z/results.json)、[最终画布](../evidence/canvas-review-2026-09-15T10-16-41-344Z/results.json) |
| 画布媒体卡片与新增输出 | 实际图片/16秒视频/WAV/文字分型、候选预览不采用、坏图重试与媒体互斥；新增输出并发放置避让、六个示例DOM矩形无交叠 | [媒体](../evidence/ui-redesign-canvas-media/result.json)、[放置测试](../evidence/asset-output-placement/README.md)、[示例实际位置](../evidence/explicit-example-layout/result.json) |
| 素材版本比较 | 两图片及文本、待选与历史采用、查看零写入、双击一次提交、真实409、只读成员、现有两个Clip保持、嵌套Escape焦点返回 | [比较](../evidence/ui-redesign-take-compare/results.json)、[失败可见与首屏动作](../evidence/ui-redesign-take-compare/feedback-recheck.json) |
| 替换时间线单次使用 | 填写映射后SSE更新来源，保留旧依据并要求重新核对；单次提交只改变指定使用，完整源范围/精度/速率、未知回执保护 | [替换](../evidence/ui-redesign-clip-replacement/result.json) |
| 未同步修改核对 | 真实双客户端基础/本机/服务器三方读取；再次并发后保留选择并要求核对精确版本，丢回执同ID核验、旧草稿无基线和真实降权保留输入 | [冲突](../evidence/ui-redesign-conflict/result.json) |
| 素材库 | 真实项目/分支/素材与多次使用关系、下载SHA、文本预览、手机详情/键盘 | [素材](../evidence/ui-redesign-assets/results.json) |
| 分支/审核/交付/成员 | 真实三方差异、固定版批准、MP4与项目包下载校验、角色与一次性邀请 | [领域](../evidence/ui-redesign-domain/results.json) |
| 制作/Prompt/Skill/Memory | 真实Temporal缺料、收到/生效回执、两版Prompt本地编译、记忆生命周期；0次模型调用 | [方法](../evidence/runtime-ui-20260915/result.json)、[持久运行](../evidence/runtime-ui-20260915/run-result.json) |

本轮新增验收项目在完成后软归档，原件、历史和证据保留；明确的三个“示例 ·”项目保留用于实际编辑。截图须等待媒体解码及模态过渡结束。包含较早外壳的领域证据在设计画廊中标明，不能替代最新外壳截图。

历史嵌套预览的桌面与手机回归见[焦点与返回验证](../evidence/ui-redesign-history/preview-regression.json)。只读长文本、空文件、大文件、设计图层与采用原件的语义验证使用显式隔离组件，结果见[只读语义验证](../evidence/ui-redesign-history/readonly-semantics.json)，不作为服务端持久化证据。

冲突字段选择另有4项纯模型/HTTP序列化测试，运行 `node --experimental-transform-types --test scripts/test-conflict-model.ts`。这些测试与真实双客户端结果分开计数。
