# R-1020-38 Markdown实际宿主核对交接

协作规则见[CONTRIBUTING](../../CONTRIBUTING.md)，设计与历史证据见[Markdown查看器规范](../design/2026-10-20-markdown-viewer.md)。本文件为同一需求的固定交接，不另开进度权威账。

## 任务与分工

| 字段 | 本轮记录 |
| --- | --- |
| 需求编号、现行要求来源 | R-1020-38，[现行需求台账](../design/2026-10-需求台账.md)；2026-10-23继续补实际宿主的长文和inline入口验收。 |
| 任务目标与完成标准 | 在实际平台消息长文、Skill与消息的inline单入口上核对字体/层级/留白、开合、焦点及390/320布局，记录真实来源与结果，不拿旧组件测试代替实际页面。 |
| 系统位置与实际接入 R-1023-04 | 已补在[原规范的系统关联六项](../design/2026-10-20-markdown-viewer.md#2026-10-23-接续与系统关联)。复用既有MarkdownContent/Viewer、Skill同源正文、消息服务端正文和assistantTrigger，不新增Runtime或权威正文。 |
| 未授权 / 未验收范围 | 本轮真实生产组件接独立只读HTTP fixture的UI已核；主站10.88.0.6仍loginVisible=1，登录后主壳、真实持久消息、精确剪贴板回读与用户视觉认可未验。未扩收费生成、自动采用、发布或生产部署授权，原unknown/费用/采用门禁保持。 |
| 负责人、机器、开发工具 | 根代理负责正式GUI、源码与最终Git交付；内容代理负责核实际服务/数据入口；文档子代理只负责本树集中记录。当前为Windows本机Codex协作，不含账号凭据。 |
| 更新时间 | 2026-10-23，Asia/Singapore。 |
| 协作模式 | 已明确分工的独立工作树；同一任务内根独占GUI，Git提交推送由根统一处理。 |
| 当前分支、基线提交 | `codex/markdown-host-acceptance-20261023`；开始基线为GitHub `origin/master` 的 `1fb3fc83f761ac67a8768916b3cb3b509298c611`。 |
| 本机工作树 | `C:/Users/qianye/.codex/worktrees/markdown-host-20261023/orafo`，路径只描述本机现场，不要求另一台采用同一路径。 |
| 当前主仓与历史远程 | `origin=https://github.com/SKYMIRRORA/orafo.git`；不操作Gitee，不自动双推，也不为本轮新建历史远程。 |
| 分支上游与默认推送目标 | 本任务分支现跟踪`origin/codex/markdown-host-acceptance-20261023`；仓库`remote.pushDefault=origin`、`push.default=simple`。仅推任务分支，未合并或推master。 |
| 文档允许范围 | 本交接、原查看器规范、README/CLAUDE/AGENTS、台账/模块/对象文档、原5项D-MDV操作及规划依据；最终再生成原功能投影。 |
| 并行与保留边界 | 原共享目录R05/R06/R39等WIP不纳入、不改写；本树首读CLI bin安装差异已由根处理，最终产品源码仅两CSS。本轮临时fixture入口/证据/构建不纳Git，其他任务已入基线的内容保留。 |

## 关键对话上下文

- 本记录覆盖2026-10-23本聊天接续任务，是摘要，不是完整聊天导出。
- 本轮用户目标由任务摘要转述为补平台消息实际长文UI、Skill/消息inline单入口开合和390/320布局。沿R-1020-38，不新增编号，不将同目标接续标成被改口。
- 10月20日已记录多轮视觉调整。首两版未认可，后续稿件仍待用户视觉评阅；过去的代理审阅、48专项和构建不当用户认可。
- 10月20日最后主站Skill证据在inline改动前；消息只验2154字隔离草稿HTTP，真实消息长文及最终inline UI未验。旧故障回执保留为历史。
- 本轮浏览器reset后恢复并完成fixture UI；10.88.0.6主站仍显示登录。用户回复「我会在浏览器完成登录」，属于后续动作，最终loginVisible=1，不当登录后已验。
- 本轮用真实生产SkillDetail、PlatformMessages和XiaopaiProvider组件接独立GET-only HTTP fixture。消息样本2810字符、编辑器trim后2809，revision 3与17源摘要；不是真实消息数据库、原2154字草稿或已登录主站验收。
- 中文正文16/400、正式OFL局部字体、黑灰薄荷、安全同源展示、600字/manual以及费用/生成/采用权限保持。

## 当前进展与证据

当前五档为「有边界」。真实生产组件接只读HTTP fixture的长文、inline开合与布局已核，主站登录后与真实消息链仍待；技术检查和代理目视不当用户视觉认可。

| 验证命令 / 实际操作 | 环境与范围 | 实际结果 | 未覆盖部分 |
| --- | --- | --- | --- |
| 读CONTRIBUTING、OpenWolf、STATUS、模板、R38现行台账/规范与系统六项 | 原目录只读后，切换本任务工作树再次核对 | 规则与实际分工已载入；本树基线1fb3fc83，原目录WIP保留 | 不当源码或页面验收 |
| 静态核对两个宿主与共用组件接线 | 本任务工作树 | SkillViewer inert、消息Content safe及原assistantTrigger inline路径均存在 | 存在接线不代表新页面已实测 |
| 实际生产组件长文UI与390/320 | 独立GET-only HTTP fixture，revision 3 | 1280正文672、16/400/28；390/320正文345.6/275.2无整页溢出，目录/脚注原ID与hash保持，正文和END末尾完整 | 未验已登录主站或真实数据库消息；computed字体不当逐字命中证明 |
| 消息锚点与720pxSkill头部修复 | 两CSS及同一fixture | 消息[id] scroll-margin68后目标68.125>toolbar45.2；Skill仅四组header断点700→767，720文案/actions同x56、页头/back同y144.8 | 正文/样稿/back原700断点不动，不扩业务逻辑 |
| inline入口、首页与Dialog/预览 | 同一XiaopaiProvider、Skill390/消息320 | 两页各1入口且可开合，首页恢复floating1；面板x0/宽385.6或315.2，Dialog288×509.2实际输入600未创建；预览末尾可见、关闭未保存 | fixture写请求403，不当助手模型发送、真实业务写入或权限验收 |
| 相关测试、类型与构建 | 本树最终两CSS；revision 3 | 5文件52项、类型、2500模块production构建和2247模块MPA构建均通过 | 未验主站登录后主壳、精确剪贴板回读或用户视觉认可 |
| features:build / features:check | 本轮记录收口后顺序执行 | 两命令通过：112模块、96需求、739细项/112覆盖、297关系；14细项未核 | 44历史模块缺关联、27五档待核保留，不代替业务/页面与发布验收 |

证据、运行数据、媒体和测试产物留本机，按R-1021-11不纳入Git；正式记录只写必要结论和非秘密引用。

本机证据目录 `.local/md-host-acceptance-20261023/ui/`，其中 `verification-summary.json`记录完整范围；17源摘要对应revision 3；HTTP快照85请求、3次仅guard非GET均403，GUI无保存/发布/标已读/生成。补充HTTP回执在父目录.local/md-host-acceptance-20261023/http-scope-verification.json，18PNG的sha256.json在ui目录。四个临时入口与inputs逐一hash相等后清理，保留已编译产物的只读预览 `http://127.0.0.1:5288/dev/md-host-acceptance.html`；不把本机运行证据和原工作室状态随Git同步。

## 下一个接手者从哪继续

1. 核当前任务分支、HEAD与文件归属，勿把原共享脏目录整包复制进来；Git交付由根处理。
2. 用户在10.88.0.6登录后，再核对应源码版本的主壳、真实消息身份与实际页面；当前登录页不能作为已经完成。不按旧端口/PID推定服务或数据身份。
3. 保留本轮fixture通过范围，消息草稿/管理阅读/成员收件箱与真实数据库链仍分别报；不因读取或打开小拍派模型、发布、生成或采用。
4. 精确剪贴板回读与用户视觉认可仍待；需要复验fixture时先核本机编译服务与revision 3摘要，另一台不能仅靠Git推定产物已在。
5. 源码与验收已推任务分支并回读，接收端先fetch该分支再核HEAD；集成master与主站部署未执行，不据本轮push推断已上线。

## 提交与交付

| 字段 | 当前记录 |
| --- | --- |
| 已提交 / 尚未提交 | 两CSS与本轮文档已提交并推送为`3264d3364d62012bc9f6e21378e546b9a18a1a94`；不包含原共享目录WIP、四个临时fixture入口、运行证据或构建产物。 |
| 可核对基线 / 交付提交 | 基线`1fb3fc83f761ac67a8768916b3cb3b509298c611`；源码与验收交付`3264d3364d62012bc9f6e21378e546b9a18a1a94`；本表回执为随后文档提交，沿同一分支获取。 |
| 推送分支与结果 | `git push -u origin codex/markdown-host-acceptance-20261023`实际成功，已建立上游；未合并master或部署主站。 |
| GitHub回读 / Gitee | `git ls-remote origin refs/heads/codex/markdown-host-acceptance-20261023`回读与本地HEAD同为`3264d3364d62012bc9f6e21378e546b9a18a1a94`；Gitee未操作。 |
| 接收端实际取到的提交 | 待接收端核对，不据本机文档推断已同步。 |
| 六账、操作细项与全局交接 | 六账、原规范和D-MDV-001至005已按fixture通过/主站待验收口；根已处理OpenWolf摘要与两项bug，本轮生成的全量索引已由根恢复基线，不夹无关重建。最终features:build与features:check均已实际通过，结果见验证表。 |

## 接续记录

| 时间 | 负责人 / 工具 | 基于的提交 | 做了什么、证据和下一步 |
| --- | --- | --- | --- |
| 2026-10-23 Asia/Singapore | 文档子代理 / Codex | 1fb3fc83 | 只读现行规则与源码落点后，在获准独立树登记本轮目标、六项关联和待验边界；实际GUI与Git归根，等待最终证据。 |
| 2026-10-23 Asia/Singapore | 根与文档子代理 / Codex | 1fb3fc83 | 根完成revision 3生产组件fixture的UI与52专项/类型/构建，修消息锚点及720头部；文档收口仍有边界，10.88.0.6登录后主壳/真实消息、剪贴板及用户视觉待验。Git交付由根接续。 |
| 2026-10-23 Asia/Singapore | 根 / Codex | 3264d336 | 19路径显式暂存，diff检查和data:home:check通过；提交、推送独立任务分支并回读SHA一致。主站登录后验收仍待，原共享Git/服务/数据不动。 |
