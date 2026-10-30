# SQL 真理源（data 包）

**手写 SQL（`internal/data/*.go` + `migrations/`）是唯一运行时真理源。**

历史遗留的半套 `sqlc`（仅覆盖 `migrations/001_core.sql` 与一条 `project.sql` 查询）已隔离到
`backend/tooling/sqlc-quarantine/`，**不得**再当作活跃代码生成入口，也不得在业务代码中 import
`orafo/internal/data/sqlc`。

| 项 | 状态 |
|---|---|
| 业务查询 | 手写于 `internal/data` |
| Schema | `backend/migrations/*.sql` |
| sqlc 半集成 | 已隔离（见 `tooling/sqlc-quarantine/README.md`） |

审计对照：D-X2 / DA-01（2026-10-29）。
