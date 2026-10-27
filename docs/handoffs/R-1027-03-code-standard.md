# R-1027-03 代码规范与主目录整理

2026-10-27。用户要求做好代码管理、整理后合并更新，并写一份全面的代码规范。

## 原话与范围

整理当前共享目录，使它与 GitHub `origin/master` 对齐，再补日常写代码和工作区卫生的规范。不重放已经在主线上的旧半成品，不提交嵌套仓库、证据和浏览器产物，不启停共享服务，不改费用、采用和 unknown。

## 基线

整理前本地 `master` 为 `2041f1a5`（2026-10-23），相对当时的 `origin/master` 落后 448 个提交，工作区有 54 个已改文件和 90 个未跟踪路径。fetch 后的主线是 `4329fba1e4d602b5f3965bab00b71bab251ed344`。

## 做了什么

已跟踪改动和会挡住快进的未跟踪副本先复制到 `.local/code-management-2026-10-27/`。其中开发者会话、工作室首页样式、成片下载交接等源码差异，在主线上已有更新实现，备份保留，没有盖回。

随后 `git merge --ff-only origin/master` 成功，HEAD 与 `origin/master` 同为 `4329fba1`。`git worktree prune` 去掉了登记已失效的工作树条目。仍在使用的工作树和本地分支没有删除。

规范正文是 `docs/design/2026-10-27-代码规范.md`。`.gitignore` 补上嵌套仓库、`evidence/`、带后缀的 `e2e/test-results-*`、Python 缓存和 `backend/.cli-route-audit/`。

## 留在磁盘、本轮不提交

- `docs/design/2026-10-27-somart-brand.md` 与 `docs/design/assets/2026-10-27-somart/`：品牌评阅稿，约 71 个文件、41MB，主线没有这批路径。
- `docs/design/2026-10-24-用户价值与外部收益.md`：当前主线台账里的 R-1024-01 已是资源标签任务，这份本地说明没有对应的现行编号，不混进本提交。
- `ComfyUI/`、`claude-code/`、`deepseek-harness/`、`new-api/`、`turning-ideas-into-projects/`、`evidence/`：继续留在本机，忽略规则只是让 `git status` 不再把它们当成待提交源码。

## 验证

提交前运行 `data:home:check`、`features:build`、`features:check`、`plan:validate`。没有跑 Go 全量、浏览器或共享部署。

## 下一步

本提交推送后，另一台在独立目录 fetch，核对 `master` 含本规范和交接，再写接收收据。不要把旧的脏工作区覆盖到这份主线。品牌稿和用户价值说明若要入库，单独认领编号后再提交。
