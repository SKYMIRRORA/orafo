package httpapi

import (
	"context"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const productOldCommandsCheck = `ALTER TABLE commands ADD CONSTRAINT commands_complete_request CHECK (command_request_json IS NULL OR (type IN ('take.select','command.undo') AND jsonb_typeof(command_request_json::jsonb)='object' AND NOT(command_request_json::jsonb ? 'editLeases')))`
const productOldAdmissionsCheck = `ALTER TABLE text_revision_admissions ADD CONSTRAINT admissions_complete_request CHECK (request_json IS NULL OR (request->>'type' IN ('take.select','command.undo') AND jsonb_typeof(request_json::jsonb)='object' AND NOT(request_json::jsonb ? 'editLeases')))`

func TestProductCreateReceiptMigrationOriginalRowsAndUnsafeDowngrade(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	// Recreate the real pre-067 constraints in this fresh synthetic schema only.
	for _, q := range []string{`ALTER TABLE commands DROP CONSTRAINT commands_complete_request`, productOldCommandsCheck, `ALTER TABLE text_revision_admissions DROP CONSTRAINT admissions_complete_request`, productOldAdmissionsCheck} {
		if _, e := f.store.Pool.Exec(ctx, q); e != nil {
			t.Fatal(e)
		}
	}
	old := textHTTPCommand(f, "entity.create", domain.Row{"id": domain.ID(), "type": "text", "title": "prior ordinary text"}, nil, nil)
	if _, e := f.store.Execute(ctx, f.actor, old); e != nil {
		t.Fatal(e)
	}
	before := productReceiptState(t, f)
	migration, e := os.ReadFile(filepath.Join("..", "..", "migrations", "067_product_create_receipts.sql"))
	if e != nil {
		t.Fatal(e)
	}
	tx, e := f.store.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, string(migration)); e != nil {
		tx.Rollback(ctx)
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, productReceiptState(t, f)) {
		t.Fatal("constraint upgrade changed historical rows")
	}
	// Newly permitted product requests are stored; other types remain forbidden.
	entity := domain.ID()
	c := textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "product", "title": "explicit synthetic product"}, []string{entity}, nil)
	if _, e = f.store.Execute(ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE commands SET command_request_json='{}' WHERE id=$1`, old.CommandID); e == nil {
		t.Fatal("ordinary create canonical was silently enabled")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE commands SET command_request_json=jsonb_set(command_request_json::jsonb,'{editLeases}','[]')::text WHERE id=$1`, c.CommandID); e == nil {
		t.Fatal("credential bytes admitted")
	}
	before = productReceiptState(t, f)
	tx, e = f.store.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, `ALTER TABLE commands DROP CONSTRAINT commands_complete_request`); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, productOldCommandsCheck); e == nil {
		t.Fatal("unsafe downgrade accepted new product requests")
	}
	if e = tx.Rollback(ctx); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, productReceiptState(t, f)) {
		t.Fatal("failed downgrade removed or rewrote original data")
	}
	if _, e = f.store.ProductCreateCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, entity, c.CommandID); e != nil {
		t.Fatal("failed downgrade damaged verified original", e)
	}
}
