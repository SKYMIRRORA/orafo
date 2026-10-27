package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func TestAssetUploadPublisherWaitsForAllSQLAndRollsBackFailure(t *testing.T) {
	store, principal, project := fixture(t)
	ctx := context.Background()
	entity := createEntity(t, store, principal, project)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "81")
	sum := Hash("verified-upload-fixture")
	command := envelope(principal, project, "asset.import", domain.Row{
		"asset": domain.Row{"id": domain.ID(), "name": "original.png", "mime_type": "image/png", "size": 81, "sha256": sum, "storage_key": sum[:2] + "/" + sum},
		"take":  domain.Row{"id": domain.ID(), "entity_id": entity, "asset_id": "", "label": "original"},
	}, []string{entity}, nil)
	payload := domain.DecodeRow(command.Payload)
	asset := domain.DecodeRow(payload["asset"])
	take := domain.DecodeRow(payload["take"])
	take["asset_id"] = asset["id"]
	payload["take"] = take
	command.Payload, _ = json.Marshal(payload)
	counts := func() []int64 {
		var rows [6]int64
		if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets),(SELECT count(*) FROM takes),(SELECT count(*) FROM creative_entities),(SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM outbox)`).Scan(&rows[0], &rows[1], &rows[2], &rows[3], &rows[4], &rows[5]); err != nil {
			t.Fatal(err)
		}
		return rows[:]
	}
	before := counts()
	if _, err := store.Pool.Exec(ctx, `CREATE FUNCTION reject_upload_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.type='asset.import' THEN RAISE EXCEPTION 'isolated command receipt failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER reject_upload_receipt BEFORE INSERT ON commands FOR EACH ROW EXECUTE FUNCTION reject_upload_receipt()`); err != nil {
		t.Fatal(err)
	}
	called := 0
	publish := func(context.Context) error { called++; return nil }
	if _, err := store.ExecuteAssetUploadWithPublisher(ctx, principal, command, publish); err == nil || called != 0 || !reflect.DeepEqual(before, counts()) {
		t.Fatal("receipt SQL failure published bytes or retained partial rows", called, err)
	}
	if _, err := store.Pool.Exec(ctx, `DROP TRIGGER reject_upload_receipt ON commands; DROP FUNCTION reject_upload_receipt()`); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("isolated publisher failure")
	if _, err := store.ExecuteAssetUploadWithPublisher(ctx, principal, command, func(context.Context) error { called++; return failure }); !errors.Is(err, failure) || called != 1 || !reflect.DeepEqual(before, counts()) {
		t.Fatal("publisher failure committed an asset, take or receipt", called, err)
	}
	first, err := store.ExecuteAssetUploadWithPublisher(ctx, principal, command, publish)
	if err != nil || first.Replayed || called != 2 {
		t.Fatal("same original operation could not recover", first, called, err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	replayed, err := store.ExecuteAssetUploadWithPublisher(ctx, principal, command, publish)
	if err != nil || !replayed.Replayed || replayed.EventID != first.EventID || called != 2 {
		t.Fatal("full quota republished or replaced the original receipt", replayed, called, err)
	}
}
