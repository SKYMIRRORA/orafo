# 发行说明

## 0.4.0

尚未打标签。这一节把网页、API 和 CLI 收成同一个发行号。工作区还有未提交差异时，显示串带 `.dirty`，这一节不表示已经交付。

- 发行号来自仓库根的 `VERSION`。根包、网页包、CLI 包、`CLI_VERSION` 和 Go 的 `Release` 必须与它相同。
- `GET /health/version` 报告发行号、进程启动时看到的提交和工作区差异、已执行迁移头、命令信封、`/api/v1` 和价目编号。它挂在 `/health` 下，不进入 CLI 目录。
- 数据库这次读不到时，`migration` 为 `unavailable`，`migrationHead` 为空。不把仓库里最新的迁移文件名填进去。
- `GET /health/live` 仍只返回 `{"status":"alive"}`。
- 作品修订、价目冻结、方法哈希和迁移校验的协议没有改。
