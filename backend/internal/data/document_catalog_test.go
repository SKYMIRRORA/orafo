package data

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"

	"orafo/internal/domain"
)

func TestMigrationLedgerDecision(t *testing.T) {
	sum := migrationChecksum([]byte("CREATE TABLE a(id int);\r\n"))
	if migrationChecksum([]byte("CREATE TABLE a(id int);\n")) != sum {
		t.Fatal("换行差异被当成了另一份迁移")
	}
	if migrationChecksum([]byte{0xEF, 0xBB, 0xBF, 'A'}) != migrationChecksum([]byte("A")) {
		t.Fatal("BOM 被算进了迁移内容")
	}
	if decision, err := decideMigration(false, false, "", sum); err != nil || decision != migrationApply {
		t.Fatal(decision, err)
	}
	if decision, err := decideMigration(true, false, "", sum); err != nil || decision != migrationBaseline {
		t.Fatal(decision, err)
	}
	if decision, err := decideMigration(true, true, sum, sum); err != nil || decision != migrationSkip {
		t.Fatal(decision, err)
	}
	if _, err := decideMigration(true, true, "abc", sum); err == nil {
		t.Fatal("已执行迁移的内容变化被接受了")
	}
	if _, err := decideMigration(false, true, sum, sum); err == nil {
		t.Fatal("没有执行记录却带着校验")
	}
}

func TestDocumentCatalogCoversMigrations(t *testing.T) {
	names := migrationTables(t)
	for name := range names {
		plane, ok := tablePlane(name)
		if !ok || plane == "" {
			t.Errorf("表 %s 没有归属", name)
		}
	}
	for name := range explicitPlanes {
		if !names[name] {
			t.Errorf("分类还留着已经不存在的表 %s", name)
		}
		if _, auto := automaticPlane(name); auto {
			t.Errorf("%s 的名字已经能说明归属", name)
		}
	}
	seen := map[string]bool{}
	for _, spec := range snapshotDocumentTables {
		if seen[spec.Name] {
			t.Errorf("快照重复列出 %s", spec.Name)
		}
		seen[spec.Name] = true
		plane, ok := tablePlane(spec.Name)
		if !ok || plane != planeDocument {
			t.Errorf("快照表 %s 不是工程文档", spec.Name)
		}
		wide := spec.Name == "assets" || spec.Name == "asset_metadata"
		if spec.ProjectWide != wide {
			t.Errorf("%s 的项目共享标记是 %v", spec.Name, spec.ProjectWide)
		}
	}
	copied := map[string]bool{}
	for kind, table := range branchResourceTables {
		copied[table] = true
		plane, ok := tablePlane(table)
		if !ok || plane != planeDocument {
			t.Errorf("分支复制 %s/%s 不是工程文档", kind, table)
		}
		if _, explained := documentNotCopied[table]; explained {
			t.Errorf("%s 既写着不复制，又注册了分支复制", table)
		}
	}
	for name := range names {
		plane, _ := tablePlane(name)
		if plane != planeDocument {
			continue
		}
		_, inSnapshot := seen[name]
		singleton := false
		for _, item := range snapshotSingletons {
			if item == name {
				singleton = true
			}
		}
		_, outside := documentOutsideSnapshot[name]
		if !inSnapshot && !singleton && !outside {
			t.Errorf("工程文档 %s 没有进入快照，也没有写明留在外面的原因", name)
		}
		if inSnapshot && outside {
			t.Errorf("%s 不能既在快照明细里又标成快照之外", name)
		}
		if singleton && !copied[name] {
			t.Errorf("单独读取的 %s 没有随分支复制", name)
		}
		if _, explained := documentNotCopied[name]; !copied[name] && !explained {
			t.Errorf("工程文档 %s 没有随分支复制，也没有写明原因", name)
		}
	}
	queries, err := bindSnapshotTables(&domain.Snapshot{})
	if err != nil {
		t.Fatal(err)
	}
	if len(queries) != len(snapshotDocumentTables) {
		t.Fatalf("快照绑定 %d，目录 %d", len(queries), len(snapshotDocumentTables))
	}
	for i, query := range queries {
		if query.table != snapshotDocumentTables[i].Name || query.projectWide != snapshotDocumentTables[i].ProjectWide || query.out == nil {
			t.Fatalf("快照顺序在 %s 处分叉", query.table)
		}
	}
}

func TestNodeConversationHistoryStaysPrivateOutsideProjectCopies(t *testing.T) {
	for _, name := range []string{"node_conversations", "node_conversation_turns", "node_conversation_scope_versions", "node_conversation_snapshots", "node_conversation_snapshot_items", "node_conversation_cursors", "node_conversation_archive_operations"} {
		if plane, ok := tablePlane(name); !ok || plane != planePersonal {
			t.Fatalf("private transcript table %s has plane %q (known=%v)", name, plane, ok)
		}
		for _, snapshot := range snapshotDocumentTables {
			if snapshot.Name == name {
				t.Fatalf("private transcript %s would be included in a project snapshot", name)
			}
		}
		for _, copied := range branchResourceTables {
			if copied == name {
				t.Fatalf("private transcript %s would be copied to a project branch", name)
			}
		}
	}
}

func TestPrivateDraftAndConversationTablesStayOutsideProjectDocuments(t *testing.T) {
	for _, name := range []string{"user_drafts", "user_draft_requests", "node_conversations", "node_conversation_turns", "node_conversation_snapshots", "node_conversation_snapshot_items", "node_conversation_cursors", "node_conversation_archive_operations", "node_conversation_scope_versions"} {
		if plane, ok := tablePlane(name); !ok || plane != planePersonal {
			t.Fatalf("private conversation table %s classified as %q", name, plane)
		}
		for _, spec := range snapshotDocumentTables {
			if spec.Name == name {
				t.Fatalf("private table %s entered project snapshot", name)
			}
		}
		for _, table := range branchResourceTables {
			if table == name {
				t.Fatalf("private table %s entered branch copy", name)
			}
		}
	}
	if plane, ok := tablePlane("cache_authority"); !ok || plane != planeSystem {
		t.Fatalf("cache authority classified as %q", plane)
	}
}

func TestOperatorModelsAndWorkspaceReferenceRecordsAreNotProjectDocuments(t *testing.T) {
	for table, expected := range map[string]string{
		"model_metadata": planeSystem, "model_metadata_commands": planeSystem,
		"console_worker_heartbeats": planeSystem,
		"character_identities":      planeRuntime, "character_identity_versions": planeRuntime,
		"character_identity_bindings": planeRuntime, "character_identity_save_requests": planeRuntime,
		"drama_knowledge_previews": planeRuntime,
		"script_setter_records":    planeRuntime,
	} {
		if plane, ok := tablePlane(table); !ok || plane != expected {
			t.Fatalf("%s has unsafe plane %q", table, plane)
		}
		for _, entry := range snapshotDocumentTables {
			if entry.Name == table {
				t.Fatalf("%s entered project snapshot", table)
			}
		}
		for _, copied := range branchResourceTables {
			if copied == table {
				t.Fatalf("%s entered branch copy", table)
			}
		}
	}
}

func TestMigrationLedgerPostgres(t *testing.T) {
	url := os.Getenv("ORAFO_LEDGER_DATABASE_URL")
	if url == "" {
		t.Skip("ORAFO_LEDGER_DATABASE_URL")
	}
	ctx := context.Background()
	store, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Pool.Close)
	if _, err = store.Pool.Exec(ctx, `DROP TABLE IF EXISTS ledger_probe, ledger_other, schema_migrations`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	body := []byte("CREATE TABLE ledger_probe(id integer PRIMARY KEY);\n")
	path := filepath.Join(dir, "001_probe.sql")
	if err = os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE schema_migrations SET checksum=NULL WHERE version='001_probe.sql'`); err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx, dir); err != nil {
		t.Fatal(err)
	}
	var checksum string
	if err = store.Pool.QueryRow(ctx, `SELECT checksum FROM schema_migrations WHERE version='001_probe.sql'`).Scan(&checksum); err != nil || checksum != migrationChecksum(body) {
		t.Fatal(checksum, err)
	}
	if err = os.WriteFile(path, []byte("CREATE TABLE ledger_other(id integer PRIMARY KEY);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx, dir); err == nil {
		t.Fatal("改过的迁移被再次执行了")
	}
	var created bool
	if err = store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_name='ledger_other')`).Scan(&created); err != nil || created {
		t.Fatal(created, err)
	}
}

func migrationTables(t *testing.T) map[string]bool {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("找不到测试文件位置")
	}
	dir := filepath.Join(filepath.Dir(file), "..", "..", "migrations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`CREATE TABLE(?: IF NOT EXISTS)?\s+([a-z_][a-z0-9_]*)`)
	names := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range pattern.FindAllSubmatch(body, -1) {
			names[string(match[1])] = true
		}
	}
	if len(names) < 200 {
		t.Fatalf("只读到 %d 张表，迁移目录可能不是当前工程", len(names))
	}
	return names
}
