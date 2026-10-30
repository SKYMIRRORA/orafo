# sqlc 隔离区（非活跃）

此目录保存审计前发现的**半套** sqlc 配置与生成物：

- `sqlc.yaml` 仅指向 `migrations/001_core.sql`
- `queries/project.sql` 仅一条 `ProjectEvents` / `ProjectByID`
- `generated/` 为当时的生成代码

**禁止**在 CI 或开发流程中重新启用该配置，除非一次性把 sqlc 扩到全部 migrations
并替换 `internal/data` 手写查询。当前真理源见 `internal/data/SQL_SOURCE_OF_TRUTH.md`。

仓库根下不再保留误导性的 `backend/sqlc.yaml` / `backend/queries/`。
