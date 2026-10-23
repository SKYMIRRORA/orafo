# R-1023-02 GitHub 唯一默认远程

集成说明（2026-10-22 America/Los_Angeles）：下文保留该聊天独立副本与旧原目录时点；当前共享部署树的身份和 WIP 应现场核对。R09 用户要求保留旧 Gitee，因此 `gitee` 远程及旧引用保留、停止日常同步；现行迁移步骤按 [CONTRIBUTING](../../CONTRIBUTING.md#已有副本切换主仓)。本共享仓身份未由本轮写入配置，提交按用户确认身份逐命令使用，不把下文“已配本仓身份”当作所有副本均已配置。

2026-10-23，Asia/Singapore。此交接只覆盖本聊天的默认远程改口及实际执行。

用户原话“以后就统一推到 GitHub，Gitee 不用了，把默认远程也改好。”取代 R-1023-01 保留 Gitee origin 的决定；首次上传、统一身份 `skymirrora <hrqqianye@163.com>` 和数据留家要求承接，旧回执与当天快照保留。

## 实际配置

- 本仓库 origin fetch 和 push 均为 https://github.com/SKYMIRRORA/orafo.git，remote.pushDefault=origin，origin/HEAD 指向 master，master 继续跟踪 origin/master。
- 该任务当轮独立副本中，用户确认的 user.name=skymirrora、user.email=hrqqianye@163.com 已设在该副本 .git/config；全局配置未修改。只有共用该副本 Git common directory 的工作树共用此配置，其他副本需另核。
- origin/master 已从旧 Gitee f0ef10d1 更新到 GitHub e6907aa4，并回读 GitHub HEAD/master 一致。本轮分支 codex/github-default-20261023 从该基线建立，集中记录和现行入口由根代理串行修改；子代理仅只读核查。
- 该任务当时所见原主目录 master=85e4d38f，仍有 .wolf/memory.md UU 及登录/邀请码等已有未提交修改；该任务没有在该 index 上 merge、stash、reset 或提交，没有覆盖他人文件。这是其历史快照，非 R09 当前共享部署树状态。

## 现行入口与验证

已更新 CONTRIBUTING、README、AGENTS、CLAUDE、Cursor/Claude 规则、家里电脑接手指令、需求现行/变更、仓库同步模块、操作细项与来源锚点。旧 R-1023-01 进入被改口记录，身份与边界转由 R02 承接；历史交接不整批改写。

本轮只修改文档与生成投影。提交前运行 features:build、features:check、data:home:check、暂存差异检查及 JSON 解析；随后实际向 GitHub origin 推送并回读 SHA。实际结果从本聊天工具回执和 Git 历史核对，不把源码同步称为部署或数据迁移。

其他电脑及独立克隆的 .git/config 不随 Git 文件迁移，应按 CONTRIBUTING 的命令各自切换和验证。本机不再尝试 Gitee 推送、回退或双推；没有删除其仓库、远端历史、备份或任何本机分支。

## 接续

以后先核对 origin 的 fetch/push 地址为 GitHub，再按原默认流程同步与提交。遇原目录冲突或远端拒绝保留现场，不强推。提交与推送分别记录；本轮交付 SHA 不嵌入自身提交，直接以 Git 历史和 ls-remote 回读为准。

本轮文档构建与检查已通过：108模块、88现行需求、656操作/256关系，14条细项仍未逐项核定。子代理对现行入口和历史范围作独立只读复核；未运行业务构建或模型调用，原产品代码未改。
