# R-1023-11 帮助与 Apifox 文档

2026-10-23，Asia/Singapore。当前工作为源码实施，不是线上发布回执。

## 任务与分工

用户原话「帮助功能使用apifox 好好设置交互和对应文档」。本轮询问是否已有项目，用户答「没有」。因此完成站内帮助与可导入资料，Apifox 项目创建、发布和真实地址回填尚未发生，不伪造文档站地址。

根负责帮助组件、导航工具、真实页面接入、集中记录与 Git；内容代理负责 docs/help、共用正文模块与导出脚本；验收代理负责独立 Playwright。独立工作树 C:/Users/qianye/.codex/worktrees/help-apifox/orafo，分支 codex/help-apifox-20261023，基线 origin/master=e1a94a6d49d3b5c8cb65ef1000c43a600a8fabee。原目录其他任务未提交改动不纳入。origin=https://github.com/SKYMIRRORA/orafo.git，不操作 Gitee。

## 系统位置与实际接入

| 检查 | 本轮落点 |
| --- | --- |
| 用处 | 创作者从侧栏或头像菜单打开帮助，按问题找到操作说明，关闭后继续原来的草稿；旧入口仅有三步说明，无法检索或追到具体操作 |
| 位置与复用 | 属于工作台帮助；复用既有 Dialog、只读 MarkdownContent、局部中文阅读字体与当前 view，不建立第二套创作对象、会话或 Run |
| 上游 | 文档正文权威为 docs/help 下 Markdown，目录只保存元数据和关联；Apifox 发布实际 URL 由 docs/help/apifox.json 显式维护，未配置时本地阅读 |
| 下游 | 直接交给创作者阅读并返回当前工作；维护者导出同一正文导入 Apifox，开发 API 继续使用既有 backend/openapi.json |
| 接入 | page.tsx 两个原帮助回调均打开 HelpCenter，页面与工程保持挂载；无帮助 API、写命令、模型、计费或自动采用。全文/关键词检索、分类、相关文档与返回列表状态在组件内完成 |
| 验收 | 从真实应用帮助入口检索保存/引用等问题、打开正文/相关内容再返回，核原输入草稿；独立浏览器覆盖1440/390/320与短屏，外链与导出分别核验。不把模拟会话验收当真实账号/线上文档站发布 |

视觉计划采用工作台现有深灰与薄荷方向。基础色 #181a1d、面板 #202328、边线 #34383e、正文 #edeff2、次文 #a6adb7、强调 #a7dece；界面沿用产品字体，长文复用局部中文阅读字体。桌面左侧分类、右侧清单，文章独占阅读面；手机分类横向滚动、正文单列，头部关闭与底部说明留在滚动区外。帮助以实际问题与创作流程为内容，不做营销首屏。

## 操作与边界

帮助检索覆盖标题、摘要、关键词和正文，分类与搜索共同过滤，文章和相关阅读只读，返回列表保留检索条件与位置。

Apifox 逐篇链接只使用已配置的真实 HTTPS 地址，新标签打开并不附带会话凭据；缺地址时保留本地正文，不猜路径或把根站当逐篇文章。

Apifox 导出复用同一 Markdown 与目录元数据，先校验 ID、正文、关联及外链；普通帮助与显式选择的内部 OpenAPI 分目录，不上传或发布。

Apifox 没有项目，文档站待创建与发布、真实逐篇链接待回填。普通帮助不包含开发者专用接口或私有运行资料。导出内部 API 必须显式选择，并在 Apifox 设置内部可见性或独立受限文档站，不能随普通帮助整包公开。维护流程与官方依据见 docs/help/README.md。

## 当前进展与验证

源码与8篇正文完成。以下结果来自同一独立工作树，浏览器使用最终生产构建和模拟会话，只允许明确的API GET夹具，未接共享后端。视觉待用户评阅；无共享部署、真实Apifox登录/导入/发布、模型或费用调用。

| 验证 | 实际结果 | 范围 |
| --- | --- | --- |
| npm run build | 全类型与2548模块生产构建通过 | 最后两项焦点/滚动修复后重新构建 |
| node ../node_modules/vitest/vitest.mjs run lib/orafo/help-navigation.test.ts lib/orafo/markdown.test.ts（web目录） | 27项通过 | 检索、场景推荐、共用URL校验与原只读Markdown |
| node --test scripts/export-help-apifox.test.mjs | 4项通过 | 目录/关联、URL、正文逐字节与hash、内部API显式选用、旧文件拒绝及不覆盖源码 |
| npm run help:apifox:check / help:apifox:export | 8篇检查与普通/内部显式导出通过 | 实际普通ZIP另存.local/apifox-help-creators.zip，仅含普通帮助 |
| npx playwright test -c e2e/help-center.config.ts | 6组通过，16.7秒，零失败零跳过 | 实际App两原帮助入口、正文检索/分类/空结果/相关/返回/原草稿/关闭后焦点、列表重开位置、1440×900/390×844/320×480目录与末尾，所有proof writes/unhandled均为空 |
| npm run features:build / features:check | 113模块、100现行需求、748操作、301关系 | 生成校验不当业务或发布验收 |

先后发现并修复头像菜单卸载后的焦点丢失、Dialog portal晚挂载导致的重开滚动归零。开发Vite冷加载、错误依赖路径/选择器、遗漏的只读mock与动画取帧曾造成失败；切换隔离preview、补准确只读夹具并等有限动画稳定后复验，旧失败保留在本机报告。

证据位于.local/help-apifox-evidence，含最终results.json、各组零写请求回执及桌面/手机目录、正文末尾截图，均留本机不入Git。独立preview由Playwright管理退出，不启API/worker/数据库。缓存整理曾被自动审批以blocked by policy拒绝，web/.local原样保留并排除暂存，不换工具清理。

OpenWolf强制扫描曾将本地证据纳入并大幅替换旧索引，本轮撤回自己的两份全量扫描输出、保留旧索引，仅补本任务人工导航条目。原目录与其他任务文件保持。

## 下一步

1. 本轮完成验证、进度生成与源码提交推送。
2. 有 Apifox 项目后按维护说明导入普通 Markdown，设访问范围并发布文档站，将站点与每篇实际链接填入配置，再构建发布本应用。
3. 在真实发布环境核链接权限、搜索与文章跳转；不要将开发者规范默认公开。

## 提交与交付

提交与推送结果待本轮实际执行后核对。另一端通过 Git 历史与远端 SHA 认交付，不依赖聊天同步。原工作树 WIP 和共享服务均保留。

## 2026-10-23 Git 实际回执

- 本地源码提交 46d21aae，41个明确文件，普通提交hook与数据留家检查通过；普通帮助ZIP与证据/缓存均未暂存。
- 普通 `git push origin HEAD:master` 被 non-fast-forward 拒绝，未推送成功。随后只读核对 GitHub master=1f20bdfafefdbd6880f3023065d5b2a810bd0d52；本分支独有1提交、远端独有2提交（套餐相关），不把远端其他任务归入本轮。
- 按 CONTRIBUTING「冲突或远程拒绝时停在当轮说明，不强制覆盖」停止远程同步；未合并、强推、改原共享master或转推其他分支。源码46d21aae保存在独立工作树，可直接审阅。
- 接手先核双方差异及集中生成记录，按用户后续指令正常整合并重建features后再推送。当前不能写成GitHub已收到本批帮助，也不能写成共享主台或Apifox已发布。
- 本段及同步台账的本地记录提交见本分支后续Git历史，不要求把自身提交号写进自身提交。

## 2026-10-23 远程合并接续

用户2026-10-23明确要求「把远程更新合并好，保留双方修改，处理冲突并验证通过后推到GitHub」。本轮沿R-1023-11继续，不新增编号；此前遇远程拒绝即停止的记录为当时时点，本轮已有正常合并和推送授权。

开始HEAD=2a6ad527，远端origin/master=1f20bdfafefdbd6880f3023065d5b2a810bd0d52，共同基线e1a94a6d。本地与远程各两提交；备份分支codex/help-apifox-premerge-20261023保留原HEAD，起止引用留.local/help-merge-20261023。只在本任务独立工作树普通merge，不改原共享master、既有缓存或运行服务。

业务源码没有冲突，远程套餐价格/按钮顺序、独立样式与A/B/C开发对照完整保留；本地帮助源码/8篇正文/导出同样保留。六份记录冲突逐段合并，R17被纠正的CTA归因采用远程现行说法，R11独立要求保留；原历史仍可按提交追溯。四份生成投影不二选一，按合并后的台账/模块/细项重建。

验证与交付待本轮实际执行补记。Apifox无项目/未发布、源码未部署、原生成/费用/采用/unknown边界保持。


### 合后验证与保留核对

| 检查 | 结果 |
| --- | --- |
| git blob保留核对 | 远程13/13个Web路径与origin/master一致，本地23/23帮助源码/正文/脚本/测试路径与2a6ad527一致；两端memory所有非空行均在 |
| 源JSON保留 | 远端D-BILL-001完整对象与三个本地D-HELP对象保留；buglog原合后660项/660唯一ID，双方新增4+6完整对象在 |
| npm run build | 全类型和2549模块生产构建通过 |
| npm run test -w orafo-web | 2622通过、原3条件跳过，176文件通过/原2文件跳过；studio检查PASS |
| node --test scripts/export-help-apifox.test.mjs / npm run help:apifox:check | 4项通过，8篇正文/目录/地址检查通过 |
| 原e2e/billing.spec.ts完整1项 | 1/1通过，总51.0秒、零跳过；浏览器模拟订单2笔/取消1笔，独立静态服务器35次合成GET、零业务写及未知请求 |
| 原帮助断言副本6组 | 6/6通过，总23.3秒、零跳过；只改本轮证据位置，六组writes/unhandled空，静态服务器零业务请求 |
| features:build / features:check | 113模块/100现行需求/748操作/301关系；提交前再生复核 |

UI证据单独保存在.local/help-merge-evidence，上一轮帮助证据未覆盖。原套餐spec、远程review-server和fixture哈希前后不变；根实看合后桌面帮助与320套餐确认截图。5279专项服务已退出；没有真实订单、支付、模型、API/worker/数据库启停或共享部署，视觉仍待用户评阅。

合并辅助脚本曾因Node execFileSync默认1MiB缓冲不足触发ENOBUFS，继而无效投影JSON被生成器拒绝。已改Git blob直接流到文件，保留合后源JSON并重新生成；最终无冲突标记、无unmerged条目，源业务文件未因此改动。原缓存整理仍不重试，web/.local保留不提交。

本轮验证结束，普通合并提交与GitHub推送由根随后实际执行；回读后在本记录补实际SHA，不改写历史或强推。


### 本轮实际整合交付

- 普通合并提交 57d3f9dcf0ec3e2b32fded5bdd2ca7acdc55d953，父提交为本地2a6ad5271500a35122c0d3ebbf89fea83fa410bb与远端1f20bdfafefdbd6880f3023065d5b2a810bd0d52；双方祖先关系检查通过。
- 正常push origin HEAD:master成功，GitHub refs/heads/master回读同57d3f9dcf0ec3e2b32fded5bdd2ca7acdc55d953。此前拒绝及未交付回执作为历史保留，当前帮助与套餐源码均已交付GitHub。
- 上述全类型/2549构建、2622前端/原3条件跳过、4导出、套餐1项与帮助6组UI均为本合并树实际验证。后续此回执只改记录与生成投影，不改已验业务源码。
- 本任务tracked与暂存差异收口；仅本机web/.local旧缓存继续留存不提交，.local数据/证据和原共享目录WIP不动。没有共享部署或真实Apifox发布。
- 回执本身后续提交号以Git历史核对，不为在自身正文记自身SHA重写提交。
