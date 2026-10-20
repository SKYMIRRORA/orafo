---
description: 开发前同步 origin/master，开发后自己提交并推送，不等用户开口
globs: **/*
---

# 仓库同步

远程是 `origin` 的 `master`（`git@gitee.com:SKYMIRRORA/orafo.git`）。用已有公钥 `C:\Users\qianye\.ssh\id_rsa`。不要改 git config。编号 R-1020-40。

开发前，先 `git fetch`，再快进合并 `origin/master`。本地已有未提交改动时先看清差异，不丢这些改动。快进失败或两边改了同一处，停下来说明，不强制覆盖。

一轮开发核完后，自己提交这次的源码和文档，再 `git push origin master`。提交说明写为什么改。当轮告诉用户提交号，以及远程是否跟上。不等用户说「推一下」。

不提交密钥、`.env`、`backend/.data`、`backend/.bin`、`deploy/sandbox/.runtime`、`.local`、`evidence`、`node_modules`、测试产物和 `__pycache__`。`ComfyUI`、`new-api`、`claude-code`、`deepseek-harness` 各自已是独立仓库，不并进来。

不 `--force`，不 `--no-verify`，不改已经推送的提交。远程拒绝时说明原因，不把运行数据塞进去换成功。
