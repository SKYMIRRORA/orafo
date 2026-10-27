# 给家里电脑开发工具的接手指令

2026-10-27，R-1027-01：接手先读[当前开发入口](../development/README.md)与plan.json，取最新独立源码后运行sync:fetch、plan:check；认领原任务、写下一步/复核时间，收尾核主线交付与接收SHA，涉及界面另核实际版本。旧部署脏树保留，不整树覆盖；下方既有七节指令与费用/unknown边界继续有效。

2026-10-26接收续读：[另一电脑GitHub已推需求总汇](R-1021-09-requirements-from-other-computer.md)同时覆盖原任务分支原话/确认、编号碰撞、后到R05/R06界面交付及实际代码接收，不能只看缺编号或旧32组；最终基线仍取当次fresh origin/master，本机未提交内容和另一机实际接收另记。


2026-10-26现行核对：[双机同步与32组剩余执行清单](2026-10-26-sync-and-remaining-work.md)区分已入主线、原活跃尾修、当前部署与真实未完。下方旧时点保留历史；DOCX/EPUB、多图准入、#features/CI及多项修复已有新证，不再从旧列表重复开发。

R-1021-09 / R-1023-02，更新于 2026-10-24（America/Los_Angeles）。这是家里电脑开发工具的长期最新接手入口。以后先从 [GitHub 主分支读取本文件](https://github.com/SKYMIRRORA/orafo/blob/master/docs/handoffs/home-development-prompt.md)，再按下列指令检查现场、`git fetch origin`，以当时的 `origin/master` 和最新交接为基线，不把旧聊天或历史交付 SHA 当成永久最新版本。

下面整段可以直接复制。新克隆无需新增 Gitee 远程；原副本保留已有 Gitee 远程、旧引用和任务上游，不删除历史。仓库中的执行回执仅说明对应机器和时点的结果，不代表家里电脑已完成配置或验证。

未完成工作统一从 [GitHub 主线总交接](https://github.com/SKYMIRRORA/orafo/blob/master/docs/handoffs/2026-10-24-unfinished-tasks.md) 读取。先确认本文与总交接来自当次最新 master，再按认领事项读取固定任务交接；总交接合入源码不等于功能部署或运行数据迁移。

```text
请在这台电脑实际接手 ORAFO 项目，完成切换 GitHub、取得最新代码、读取交接、继续开发、验证、提交和推送，不要只给操作建议。

一、仓库与保护要求

唯一日常主仓：
https://github.com/SKYMIRRORA/orafo.git
默认远程 origin，主分支 master。

原 Gitee 仓库及已有历史、分支、引用保留，停止日常拉取和推送，不自动双推或回退。已有旧任务上游仅用于明确恢复旧任务；普通新克隆无需新增 Gitee 远程。

保留本机已有源码修改、本地提交、未跟踪文件、数据库、媒体、凭据和运行环境。不要执行 reset --hard、git clean、自动 stash、强推、删除历史或整目录覆盖；不要重新初始化已有仓库，不要改全局 Git 配置。正在运行的部署目录不得为同步代码而切分支、合并或重启。

二、先检查本机现场，再切换远程

找到实际项目目录，检查：
git status --short --branch
git diff --stat
git diff --cached --stat
git remote -v
git branch -vv
git worktree list

同时核对 origin 的 fetch/push 地址、分支上游、pushRemote、remote.pushDefault、push.default，以及工作树级覆盖。记录本地未提交修改、未推送提交和其他正在进行的任务，不能直接收走或覆盖它们。

没有本地副本，就在新的空目录克隆 GitHub：
git clone https://github.com/SKYMIRRORA/orafo.git

已有副本且 origin 确认指向原 ORAFO Gitee 仓库、同时没有 gitee 远程时，执行：
git remote rename origin gitee
git remote add origin https://github.com/SKYMIRRORA/orafo.git

若 origin 已指向正确的 GitHub，只核对，不重复添加。若 gitee 名称已存在、地址不同或配置复杂，先保留引用并查清，不盲目 set-url 覆盖旧引用；可以先另建 GitHub 开发副本继续工作。

我授权本次仓库级远程迁移及默认推送设置：
git config --local remote.pushDefault origin
git config --local push.default simple
git fetch origin
git remote set-head origin master

确认本地 master 存在后，仅将它的上游设为 origin/master：
git branch --set-upstream-to=origin/master master

不要批量把任务分支绑定到 master。旧任务若仍跟踪 gitee，无参数 git pull 会读取旧仓，日常同步请明确使用 GitHub。共享 Git 工作树可能共用远程配置，其他电脑、独立克隆和嵌套仓库须各自核对，不能把一个副本的配置回执套用到另一个副本。

三、取得最新代码，同时保留本地修改

以本次 fetch 后的 origin/master 为最新基线，不固定使用旧交接中的提交号。

只有当前是默认 master、工作区可安全同步、没有正在进行的合并且能够快进时，才执行：
git merge --ff-only origin/master

如果原目录有未提交修改、冲突、分叉或正在部署，不要为了更新代码清理它，也不要停在“无法拉取”就结束。保留原目录，在新的相邻空目录独立克隆 GitHub，读取最新交接后继续开发；已有明确工作树安排时也可按项目规范使用独立工作树。

新副本不会自动包含原目录的修改。逐项审阅原目录的相关差异和本地提交，将本任务需要的源码与文档按路径整合到最新基线，解决差异并验证；不整目录覆盖，不复制 .git、.env、数据库、媒体、node_modules 或缓存。无关修改继续留在原处，未整合的内容明确列出，不能声称已经全部合入。

四、读取交接并继续已授权工作

先读取最新版本中的：
- CONTRIBUTING.md
- AGENTS.md、CLAUDE.md 及当前工具适用的项目规则
- README.md
- .wolf/OPENWOLF.md、.wolf/STATUS.md
- docs/handoffs/home-development-prompt.md
- docs/handoffs/2026-10-24-unfinished-tasks.md
- docs/handoffs/R-1021-09-development-collaboration.md
- docs/handoffs/R-1021-09-conversation-context.md
- docs/handoffs/R-1023-03-local-consolidation.md
- docs/design/2026-10-需求台账.md
- 与实际接续任务有关的最新设计、交接和验证记录

按 OpenWolf 要求查索引和相关 cerebrum 规则，不通读无关大文件。旧聊天、旧日期、旧端口和其他副本的配置只作历史依据，现场状态必须重新核对。对话上下文是可见讨论摘要，不是完整聊天导出；不假定聊天、技能、凭据或数据库已经同步。

先简要说明实际接手的任务、代码基线、已有修改、未完成事项和本轮文件范围，然后继续最新交接中已经明确授权的开发。区分“已完成”“待验收”“仅设计”“尚未授权”，不要重复开发已完成事项，也不要把设计建议当成实施授权。确需我决定的问题集中询问，其余不依赖答复的工作继续做。

五、验证与数据保护

按仓库锁定版本和协作规范准备依赖，运行与实际修改相匹配的检查；需要启动验证环境时优先使用隔离测试档，先核对端口和数据库，不占用或重启现有服务。

不要覆盖 .env、重建现有数据库、移动或删除媒体和运行数据。Git 同步不代表数据库、聊天、凭据或媒体已经迁移。

保留原有费用确认、候选采用和部署门禁。结果未知的任务沿原 Run ID / operation ID 查询，不自动重新派发或重复收费。

如实记录测试通过、失败、跳过和未执行项。最新交接中的已知失败及超时需要核对，不能把部分检查通过写成完整通过。

六、更新文档并提交

更新本任务交接、需求进度及相关项目入口，记录新增决定、改口、实际修改、验证结果、已知问题和下一步，方便下一台电脑继续。对应任务的对话上下文随代码一起提交推送。

运行：
npm run features:build
npm run features:check

我授权你检查并提交本任务应入库的源码和文档，包括经审阅整合的已有相关修改。逐项检查差异，使用明确路径 git add，不使用 git add .。

排除密钥、.env、数据库、运行数据、媒体、证据产物、缓存、测试产物和独立嵌套仓库。保留这些文件，不为通过检查而删除它们。

提交前执行：
npm run data:home:check
git diff --cached --check
git diff --cached

统一提交身份使用：
skymirrora <hrqqianye@163.com>

先核对实际身份；需要时使用命令级参数：
git -c user.name=skymirrora -c user.email=hrqqianye@163.com commit -m "准确说明本次修改"

R-1023-03 已有的统一仓库级身份授权继续有效；不能据此假定家里电脑已经配置。独立副本需要配置时，可按该授权设置 git config --local user.name skymirrora 和 git config --local user.email hrqqianye@163.com，并回读核对。不要修改全局身份、凭据或绕过提交检查。

七、实际推送并核对结果

完成后主动提交并推送 GitHub，不要等我再次提醒。

沿用默认 master 开发流程时，正常推送：
git push origin master

若接续的是已明确安排的任务分支，只推 GitHub 对应任务分支，不能直接照抄 HEAD:master；合入主分支按项目集成安排执行。

remote.pushDefault=origin 配合 push.default=simple，会将旧任务的默认推送送往 GitHub 同名分支，不会自动推送 master；分支 pushRemote 等覆盖须先审计。不要因为旧任务仍跟踪 gitee，就向旧仓推送或把任务分支直接推到 master。

推送前再核对远端变化。遇到远端更新或拒绝时，保留全部工作，检查并正常整合，不强推、不回退到 Gitee。推送后用 git ls-remote 对照实际交付 SHA，区分提交成功和推送成功。

最后报告：
1. 实际工作目录、分支和开始基线；
2. 完成的功能与文档；
3. 本地原有修改如何保留或整合；
4. 验证结果、已知失败和未验项；
5. 提交号、GitHub 推送结果和远端回读 SHA；
6. 未提交、未整合及仍留在本机的数据与文件；
7. 下一步。

源码推送不代表已经部署。本次不要因同步代码而改动现有部署或运行数据。
```

本指令的提交授权覆盖接手任务中经审阅的相关源码和文档，不把尚未明确的产品建议、收费或部署操作一并授权。Gitee 停止日常使用不等于删除仓库、分支、备份或本地数据；远程迁移也不迁移数据库、媒体、凭据或现有部署。

2026-10-26，R-1021-09补充：接手与续做时一并读取[文档及时更新与同步规则](../../CONTRIBUTING.md#文档及时更新与同步)，按变化同次更新、长任务节点记录和推送回读执行；拉取后在原任务交接填写本机实际取得的提交与时间。上文七节指令继续有效，接收回执由实际接手端填写。

相关入口：[共同协作规范](../../CONTRIBUTING.md)、[多电脑开发协作](R-1021-09-development-collaboration.md)、[对话上下文](R-1021-09-conversation-context.md)、[GitHub 默认远程交接](R-1023-02-github-default.md)、[本地修改集中收口](R-1023-03-local-consolidation.md)。实际接续任务以 GitHub 最新交接为准。
