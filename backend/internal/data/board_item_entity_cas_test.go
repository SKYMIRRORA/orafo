package data

import (
	"context"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func TestBoardItemDeleteOptionalEntityRevision(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	placement := func(entity string) (string, int64) {
		t.Helper()
		var id string
		var revision int64
		if err := s.Pool.QueryRow(ctx, `SELECT id,revision FROM board_items WHERE entity_id=$1 AND branch_id=$2`, entity, project.BranchID).Scan(&id, &revision); err != nil {
			t.Fatal(err)
		}
		return id, revision
	}
	checkEntity := func(id, content string, revision int64) {
		t.Helper()
		var actual string
		var current int64
		if err := s.Pool.QueryRow(ctx, `SELECT content,revision FROM creative_entities WHERE id=$1`, id).Scan(&actual, &current); err != nil || actual != content || current != revision {
			t.Fatalf("projection cleanup changed original entity: content=%q revision=%d error=%v", actual, current, err)
		}
	}
	t.Run("bound_entity_watermark_and_original_applied_replay", func(t *testing.T) {
		entity := createEntity(t, s, p, project)
		item, itemRevision := placement(entity)
		update := envelope(p, project, "entity.update", domain.Row{"id": entity, "content": "保留后来的正文🙂\r\n第二行"}, []string{entity}, map[string]int64{entity: 1})
		if _, err := s.Execute(ctx, p, update); err != nil {
			t.Fatal(err)
		}
		stale := envelope(p, project, "board.item.delete", domain.Row{"id": item}, []string{entity}, map[string]int64{item: itemRevision, entity: 1})
		var originalRejection domain.CommandReceiptV1
		for range 2 {
			if _, err := s.Execute(ctx, p, stale); errorCode(err) != "command_rejected" {
				t.Fatalf("stale bound entity was not rejected before projection deletion: %v", err)
			}
			receipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, stale.CommandID)
			if err != nil || receipt.State != "rejected" || receipt.Code != "revision_conflict" || receipt.Request == nil || receipt.Request.ExpectedRevisions[entity] != 1 {
				t.Fatalf("original bound-entity conflict receipt missing: %+v %v", receipt, err)
			}
			if originalRejection.State != "" && !reflect.DeepEqual(receipt, originalRejection) {
				t.Fatal("same original rejected request changed its durable receipt")
			}
			originalRejection = receipt
		}
		// Reuse the existing complete board-item rejection receipt. There is no
		// successful command row or projection mutation for the rejected request.
		var count int
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, stale.CommandID).Scan(&count); err != nil || count != 0 {
			t.Fatalf("changed existing generic rejection semantics: count=%d error=%v", count, err)
		}
		if still, revision := placement(entity); still != item || revision != itemRevision {
			t.Fatal("stale request changed original board item", still, revision)
		}
		checkEntity(entity, "保留后来的正文🙂\r\n第二行", 2)
		fresh := envelope(p, project, "board.item.delete", domain.Row{"id": item}, []string{entity}, map[string]int64{item: itemRevision, entity: 2})
		applied, err := s.Execute(ctx, p, fresh)
		if err != nil {
			t.Fatal(err)
		}
		checkEntity(entity, "保留后来的正文🙂\r\n第二行", 2)
		if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM board_items WHERE id=$1`, item).Scan(&count); err != nil || count != 0 {
			t.Fatal("fresh cleanup did not remove only its projection", count, err)
		}
		update = envelope(p, project, "entity.update", domain.Row{"id": entity, "content": "投影移除后的原记录"}, []string{entity}, map[string]int64{entity: 2})
		if _, err = s.Execute(ctx, p, update); err != nil {
			t.Fatal(err)
		}
		replay, err := s.Execute(ctx, p, fresh)
		if err != nil || !replay.Replayed || replay.EventID != applied.EventID {
			t.Fatalf("old applied receipt must precede current entity/item checks: %+v %v", replay, err)
		}
		if _, err = s.Execute(ctx, p, stale); errorCode(err) != "command_rejected" {
			t.Fatal("old rejected request was re-evaluated after projection removal", err)
		}
		refused, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, stale.CommandID)
		if err != nil || !reflect.DeepEqual(refused, originalRejection) {
			t.Fatal("original refusal changed after underlying entity revision advanced", err)
		}
		checkEntity(entity, "投影移除后的原记录", 3)
	})
	t.Run("legacy_item_only_watermark_stays_valid", func(t *testing.T) {
		entity := createEntity(t, s, p, project)
		item, itemRevision := placement(entity)
		update := envelope(p, project, "entity.update", domain.Row{"id": entity, "content": "原客户端只核画布版本"}, []string{entity}, map[string]int64{entity: 1})
		if _, err := s.Execute(ctx, p, update); err != nil {
			t.Fatal(err)
		}
		legacy := envelope(p, project, "board.item.delete", domain.Row{"id": item}, []string{entity}, map[string]int64{item: itemRevision})
		if _, err := s.Execute(ctx, p, legacy); err != nil {
			t.Fatal("optional entity watermark became mandatory for legacy requests", err)
		}
		checkEntity(entity, "原客户端只核画布版本", 2)
	})
}
