# 数据库迁移约定

`backend/migrations/*.sql` 由 `Store.Migrate`（`cmd/migrate`，或 `ORAFO_AUTO_MIGRATE=true` 时的 API/worker）按**完整文件名**排序并执行。生产默认由独立迁移步骤执行；API/worker默认只调用`EnsureMigrated`，在一次只读RR快照中逐**完整文件名、checksum及固定known alias**证明当前全部迁移；最高head相同不能掩盖漏项。该检查不补账或执行DDL；历史别名补账仅在明确执行`Migrate`时发生。`schema_migrations.version` 存的也是**完整文件名**（例如 `140_contact_auth.sql`），**不是**数字前缀。

因此：

- 同号不同名（例如历史上的 `004_management.sql` 与 `004_runtime_privacy.sql`）在账本里是两条独立记录，今天仍可共存。
- 仅改数字前缀而不登记别名，不会让已应用库“认出”新文件名；旧库会把新名当成未执行迁移。
- 人为按数字排序浏览目录时，重复前缀与空号容易误导；新增迁移必须避开已占用前缀。

## 别名表（`knownMigrationAliases`）

任务分支曾用临时文件名发布后，主线才定下现行名时，在 `backend/internal/data/migration_aliases.go` 登记**精确**的 `canonical ← legacy + checksum`。

- 只认完整文件名；**数字本身不是别名**。
- 校验通过后：保留旧账本行作证据，并补上现行名行；**不重跑、不改写**已发布 SQL。
- 不要为了“目录好看”而批量改写历史已应用文件名；没有核对过的别名路径就不要改。

现存磁盘上的同号双文件（004 / 005 / 006 / 095）属于历史并存，不是别名对。它们已由编号守卫**冻结**：不得再往这些前缀追加第三个文件，也不得改名单。

## 新增迁移

1. 文件名：`NNN_snake_case.sql`（数字前缀 + 下划线 + 小写描述）。
2. 前缀必须**尚未被任何现有 `.sql` 占用**（含上述历史同号例外里的前缀）。惯例取当前最大号 + 1；空号可填，但不要复用已占用号。
3. 不要把 `knownMigrationAliases` 里的 **legacy** 文件名重新放回 `migrations/`（已有测试禁止）。
4. 本地：`go test ./internal/data -run '^TestMigrationNumbering' -count=1`（无需 Docker）。

相关实现：`cmd/migrate`、`internal/data/store.go`（`Migrate`）、`migration_ledger.go`（`EnsureMigrated` / `PrepareSchema`）、`migration_aliases.go`、`migration_numbering_test.go`。部署约定见 `deploy/README.md`。

API/worker 默认启动校验只读遍历每个完整文件名与内容证明；账本最高号相同仍可能漏掉中间文件或历史同号的另一文件。只有明确登记且校验和匹配的旧别名可提供等价证明，检查本身不补现行名账本。缺项、空校验和、坏证明或未知项须先由操作者显式执行/核对迁移，不能靠重启自动修改数据库。
