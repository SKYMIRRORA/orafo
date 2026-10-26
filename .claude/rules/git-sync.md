---
description: 开发前同步 origin/master，开发后自己提交并推送，不等用户开口
globs: **/*
---

# 仓库同步

先读仓库根 [CONTRIBUTING.md](../../CONTRIBUTING.md) 与当前任务交接，所有工具共用这一套规范。现行唯一日常主仓为 GitHub `origin`（`https://github.com/SKYMIRRORA/orafo.git`），主分支 `master`；Gitee 和已有旧引用仅保历史，不双推或自动回退。关联 R-1021-09、R-1020-40、R-1023-02。

开发前先检查实际目录、远程、分支/上游、WIP和进行中的Git操作，可用 `npm run sync:fetch`、`npm run sync:check -- --worktrees`。只有干净、无Git操作且可快进的默认master流程才合 `origin/master`；脏树、分叉、其他任务合并或部署目录保现场，按固定接手指令使用独立最新副本继续。检查不自动合并或代表另一台机器已同步。

一轮核完后更新需求/交接，按明确路径检查、暂存、提交和推送，不等用户说“推一下”。默认master流程正常推GitHub master；明确并行任务只推对应分支，由指定集成人审阅验证后正常合主线。记录真实交付SHA与远端回读，源码交付、部署和实体双机验收分列。凭据各机配置；仅在既有授权范围处理仓库级配置，不修改全局配置或复制他机密钥。

不提交密钥、`.env`、`backend/.data`、`backend/.bin`、`deploy/sandbox/.runtime`、`.local`、`evidence`、`node_modules`、测试产物和 `__pycache__`。`ComfyUI`、`new-api`、`claude-code`、`deepseek-harness` 各自已是独立仓库，不并进来。

不 `--force`，不 `--no-verify`，不改已经推送的提交。远程拒绝时说明原因，不把运行数据塞进去换成功。
