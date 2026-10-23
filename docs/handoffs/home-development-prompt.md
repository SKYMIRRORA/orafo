# 给家里电脑开发工具的接手指令

R-1021-09 / R-1023-02，更新于 2026-10-22（America/Los_Angeles）。下面整段可直接复制给任意具有本机文件与 Git 操作能力的开发工具。GitHub 已由用户指定为唯一日常主仓；新电脑执行、权限、环境和跨工具接手仍未实测。R-1023-02 在另一工具按 Asia/Singapore 记为 2026-10-23，其独立副本回执不直接套用当前共享仓库。

```text
请在这台电脑实际接手 ORAFO 项目，完成拉取、阅读交接、继续开发、验证、提交和推送，不要只给方案。

唯一日常主仓是 https://github.com/SKYMIRRORA/orafo.git，origin 的 fetch/push 指向 GitHub，主分支 master。Gitee 仓库和 gitee 远程保留，地址 git@gitee.com:SKYMIRRORA/orafo.git，仅供历史识别及明确恢复旧任务；停止Gitee推送，不自动回退、双推、同步或清理历史。

没有本地副本就执行 git clone https://github.com/SKYMIRRORA/orafo.git，然后进入 orafo；核对远程后，可添加 git remote add gitee git@gitee.com:SKYMIRRORA/orafo.git。不要在已存在的目录重新初始化或覆盖文件。

已有副本先核对 git remote -v、git status --short --branch、git branch -vv，以及各分支的 remote / merge / pushRemote、remote.pushDefault 和 push.default；还要核是否有工作树级覆盖。保留未提交改动与当前分支，不切换或重置正在部署的工作区。若 origin 还是上述 Gitee 地址且没有 gitee 远程，先 git remote rename origin gitee，再 git remote add origin https://github.com/SKYMIRRORA/orafo.git；这会保留旧引用与分支上游。若 origin 已是 GitHub，不重复 rename / add。若 origin 仍是 Gitee 且 gitee 已存在，或发现别的地址、冲突名称，先核清并按 CONTRIBUTING 保留每个旧分支上游后迁移，不能直接覆盖远程或批量重绑分支；独立嵌套仓库各自管理。用户已明确授权这次仓库远程迁移，可在本仓库设置 git config remote.pushDefault origin 和 git config push.default simple；不因此持久修改身份、凭据、全局配置或业务设置。

随后 git fetch origin，只读取 GitHub 新提交，不把 fetch 当作已合并。确认 master 存在并核清上游后，仅将 master 跟踪改为 origin/master；不批量改旧任务分支。原任务分支可仍跟踪 gitee，其无参数 git pull 仍会读旧仓，日常不要直接执行；保旧上游只作为明确恢复旧任务的例外。新的日常流程显式 fetch GitHub，只有默认 master、工作区可安全同步且本地 master 可快进到 origin/master 时才 git merge --ff-only origin/master；已有任务分支按已确认分工处理。当前分支分叉、未提交改动或任务归属不明时保留现场，说明差量与下一步，不自动 merge、stash、reset、丢弃改动或强推。

用户另已确认统一提交身份 skymirrora / hrqqianye@163.com。先核本机实际身份；当前共享仓库的 user.name/email 仍未持久设置，不能把R-1023-02另一独立副本的“已配本仓身份”当作这里的结果。需要提交时可使用已确认身份的命令级 git -c user.name=skymirrora -c user.email=hrqqianye@163.com commit ...；不因此持久修改本共享仓身份、凭据或全局配置。

同步后先读 CONTRIBUTING.md、AGENTS.md、README.md、.wolf/OPENWOLF.md、.wolf/STATUS.md，以及 docs/handoffs/ 中最新相关任务记录；再查需求台账、设计和 cerebrum 的相关规则，按 OpenWolf 查索引，别通读大文件。无论使用哪种开发工具，都遵守这些共同约定，不假定聊天、技能、凭据或数据库已同步。

另外读取 docs/handoffs/R-1021-09-conversation-context.md，了解这次协作讨论的关键原话、决定和未确认事项。这是可见对话摘要，不是完整聊天导出。之后每轮把新增决定、改口、实际结果和下一步写回对应任务的对话上下文，并随代码提交推送，供另一端读取接续。

检查本机依赖和运行环境，按协作规范准备并优先验证隔离测试档。依据最新交接与现行需求，继续已经明确授权的未完成开发；先简要说明所接任务和修改范围再动手，不把代理建议当用户授权。目标无法确定时把需我拍板的问题一次问清，其余不依赖答复的准备继续做。

完成后运行与修改有关的检查，更新需求台账、模块进度、README、CLAUDE、AGENTS、操作细项及任务交接，执行 features:build 和 features:check，真实记录结果与未验项。原费用确认、采用、unknown 原 ID、共享服务与部署门禁继续遵守。

我授权你检查并提交本项目所有应入库的修改，包括接手时已有的相关未提交源码和文档，以及本轮新增修改。先逐项检查差异、按明确路径暂存并检查暂存内容；排除密钥、.env、运行数据库和媒体、缓存、测试产物及独立嵌套仓库，不直接 git add .。提交前运行 npm run data:home:check。运行数据、证据、媒体和测试产物留在家里电脑的数据目录，不暂存、不提交。

检查完成后实际 git commit 并推送到 GitHub；默认 master 流程推送 git push origin master，已明确采用的任务分支只推 origin 的对应同名任务分支，并核对远端实际提交。remote.pushDefault=origin 配合 push.default=simple 会把旧任务的推送送往 GitHub 同名分支，不会自动推 master；若分支 pushRemote 另有覆盖须先审计。不要因旧任务分支仍跟踪 gitee 就把它直接推到 master，也不向 Gitee 推送或自动回退。不要等我再提醒提交。权限、提交身份或远程拒绝阻碍操作时保留修改并说明，不冒用其他作者身份、不擅改本次远程迁移以外的持久 git config 或全局配置；已确认统一身份按前述命令级方式使用，不绕过检查。

最后报告完成了什么、验证结果、剩余事项、提交号、推送结果，以及哪些文件因项目规则未提交。
```

“所有应入库的修改”包含经检查的已有相关源码与文档，遵守项目对秘密、运行数据、产物和独立仓库的排除规则。本指令的批量提交授权针对接手工作，不把未明确的产品建议或收费/部署操作一并授权。

2026-10-22 已核的 GitHub 交付为 `e5cd3f1fd5c430eedf882cd72190dc4b0ba51fe8`，包含代码提交 `c2033ebb` 及 62 次历史提交；本次主仓配置与文档更新的后续提交另按实际远端回读。接手端以当时 GitHub `origin/master` 和最新交接为准，不把这条历史交付号当作永久最新版本。Git 远程迁移不迁移数据库、媒体、凭据或正在运行的部署。

本次由集中集成方在独立集成分支审阅后显式 `git push origin HEAD:master`，属于已指定的集中收口；普通任务分支不能据此照抄推主。当前部署目录若有分叉或未提交改动，不因主仓切换替它拉齐或重启。

R-1023-02 的原话与独立副本执行范围见 [GitHub 唯一默认远程交接](R-1023-02-github-default.md)；保留该记录及旧上传历史，不把“停止Gitee日常使用”解释成删除Gitee仓库、分支、备份或本地数据。
