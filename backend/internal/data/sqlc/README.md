# 已隔离：勿使用

此目录曾存放半套 sqlc 生成代码。业务已改为 `internal/data` 手写 SQL（见上级
`SQL_SOURCE_OF_TRUTH.md`）。生成物已移至 `backend/tooling/sqlc-quarantine/generated/`；
本目录仅保留本说明，避免误 import。

审计：D-X2 / DA-01。
