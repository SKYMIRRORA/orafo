# 画布提交后状态实测

2026-10-18。接续[上一轮界面状态检查](2026-10-18-canvas-states-verification.md)，本轮实际提交重绘和两项图片批次，补看等待、成功、失败、重试及明确采用。视觉仍待用户评阅，手机为浏览器320×640／390×844视口模拟。

## 实测环境与结果

使用真实 Go API、PostgreSQL、Temporal worker 和独立本地模型模拟服务。图片与编辑输出均为明确带有 MOCK 标记的测试图，失败由模拟服务控制；没有使用收费模型，没有将前端状态或候选结果替换成固定 GET 投影。专用 API8795、Web5190、mock8805、PG55442，独立 namespace `orafo-canvas-execution-20261018`。本轮未改其他会话的运行服务或用户项目。

两个独立项目分别供桌面和手机使用。每个项目完成：

1. 在1024×1024已采用原图上真实涂抹，上传 PNG mask，提交一次重绘。保存涂抹、上传和接单等待期间，取消、绘制与重复提交均被锁定，Escape不会关闭。
2. 第一次重绘由服务明确失败；在制作进度展开真实调用记录，再显式重试。新Run复用原图、来源Take、mask及pin，成功产生一张未采用候选。
3. 确认两项参考图批次。A成功，B首次失败；查看混合结果，只重试B，之后A/B均成为待选候选。
4. 在列表中选择A/B，再通过UI明确采用，阶段计数更新2/2。重绘候选仅预览与切换原图，没有采用，原图仍保持选中。

最终 **10个唯一POST＝10个真实Run＝10个独立持久attempt＝10次本地模型调用**。4次是预期的首次失败，6次成功。采用前6张输出全部未选中；随后有且仅有4条参考图的明确采用命令，采用没有增加模型调用。见 [execution-summary.json](../../evidence/canvas-execution-20261018/execution-summary.json)、`scope-audit-before-explicit-adoption.json`、`explicit-adoption-audit.json`。

独立读取并解码原图、mask、结果PNG逐像素核对：桌面1,047,754个保护像素、手机1,047,764个保护像素，均 **0差异**；可编辑区分别有253／255像素变化，与后端核验计数一致。不是仅采信后端的verified标志。见 [pixel-protection-audit.json](../../evidence/canvas-execution-20261018/pixel-protection-audit.json)。

## 发现与修正

| 实测问题 | 已做调整 |
| --- | --- |
| 重绘等待时只有禁用按钮，无法判断保存、上传还是接单 | 增加中性spinner和分阶段状态；本地PNG序列化也有同步提交锁；原图加载／读取失败有对应提示 |
| 上传或接单失败仅短暂toast，或false直接返回 | 错误留在弹窗内，保留同一蒙版；区分上传失败与提交待核对，不将接单叫生成成功 |
| 批次失败项仍显示“待制作” | 按项目、分支、目标与媒体类型筛选最新Run，明确显示失败、原因和“查看失败与重试”，旧已采用版本保留 |
| 取消与重试共用错误文案，重试加载时旧行消失后没有反馈 | 按动作显示“正在重试／取消”；旧失败进入新queued行时保留过渡反馈；失败文案表达“尚未确认，请核对” |
| 手机快速双击重试，第二击可能落到重排后的任务行，误导航并关抽屉 | 同步ref锁拦截focus，等待期间禁用节点与查看入口。实际再次双击后抽屉仍完整位于x0–320、y0–640，无重复派发 |
| 两项任务仍固定三列，右侧留出整列空白 | 网格按数量自适应，桌面两项各576px；手机单列，长标题、说明自然换行 |
| 手机上选完长列表，需要返回顶部才能采用 | 将采用操作移至独立固定底栏，显示已选数量，0项与忙碌时禁用；末尾滚动时按钮仍44px且完整可见 |
| 上传后的内部mask.png混入普通素材列表 | 在共用素材展示投影中，仅排除无Take且不可变metadata.purpose为mask的原件；后台snapshot、原件、pin全部保留，普通同名PNG仍显示。桌面与手机复核为4张有效图片、无内部mask入口；新增专项回归通过 |

阶段、操作、反馈、状态、候选单选与采用动作统一为中性深灰层级，媒体保留完整比例。没有改重绘坐标、封闭请求、来源pin、派发、失败重试、原票据恢复或明确采用契约。原图加载和本地编码错误分支另做静态检查；本轮生成失败是模型模拟服务经真实后端返回的终态，不是人工伪造UI失败。

## 代表截图与量测

证据目录：[evidence/canvas-execution-20261018](../../evidence/canvas-execution-20261018/)。

| 状态 | 桌面证据 | 手机证据 |
| --- | --- | --- |
| 重绘保存／上传／接单 | repaint-desktop-uploading、submitting、run-accepting | repaint-320-serializing、uploading |
| 重绘真实失败与重试 | repaint-desktop-generation-failed、retrying、running | repaint-320-generation-failed、retrying |
| 重绘成功候选预览、原图对照 | repaint-desktop-success-preview-final | repaint-320-success-preview-final、repaint-390-success-candidate |
| 批次提交、逐项制作 | batch-desktop-submitting、submission-progress、running | batch-320-submitting、running |
| 一项成功、一项失败 | batch-desktop-partial-failure、partial-failure-drawer | batch-320-partial-failure、failure-drawer-final |
| 只重试失败项 | batch-desktop-retrying、retry-progress | batch-320-retrying-final、retry-result-drawer |
| 成功候选及明确采用 | batch-desktop-candidates-final、selected-final、adopted-final | batch-320-candidates-top、selected-footer-final、adopted-final、batch-390-adopted-final |

文件均为`.png`。`repaint-320-retrying.png`保留快速第二击导致关闭动画的问题现场；`batch-320-retrying-final.png`是修正后再次真实双击的最终证据。早期文件名如`batch-320-running.png`记录了调用时已经转成候选／失败的实际状态，以DOM记录和后端审计为准，不据文件名认定仍在运行。

320重绘画布显示296×296，内部仍1024×1024；两个动作均44px。最终手机重试抽屉为320×640，正文不横溢出。采用底栏在320末尾滚动后位于y526.4–587.2、按钮44px，正文394px独立滚动；390关闭按钮44px且保留在视口内。桌面两结果各576px，候选与已采用状态分开，底栏独立占位。

## 验证与运行边界

最终构建、类型检查、前端73文件1266项及standalone、41份CSS解析、9份本轮源文件尾空白与摘要稳定检查均通过。详见同目录最终日志和`static-verification-final.json`。关键生产投影／runtime／批次现有测试3文件55项通过，素材投影专项20项通过。真实DOM交互及量测保存在`ui-state-checks.json`，请求与模型调用审计另存最终快照。

为能稳定截取短暂状态，专用代理对真实mask上传与runtime接单回执各延迟5秒，模型模拟服务延迟12秒；不改变真实上游响应和数据库状态，不作为性能测试。它证实本机接线、状态处理与UI布局，不证明收费模型的可用性、商业画面质量或实体手机行为。测试服务暂保留供本地预览，具体进程身份在私有环境manifest中，其他服务未停止。
