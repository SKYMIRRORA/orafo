package data

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

// These destructive injections run only in testStore's newly-created schema.
// They preserve all production FKs and never invoke Runtime or a provider.
func TestNovelEpisodePGPhysicalParentDeletionInvalidatesCurrentAuthority(t *testing.T) {
	for _, missing := range []string{"take", "prop", "source", "canon", "canon-review", "handoff"} {
		t.Run(missing, func(t *testing.T) {
			f := newNovelEpisodeFixture(t)
			ctx := context.Background()
			f.linkSource(t)
			execute := func(c domain.Command) domain.Result {
				t.Helper()
				r, err := f.s.Execute(ctx, f.p, c)
				if err != nil {
					t.Fatal(c.Type, err)
				}
				return r
			}
			oldTarget, pendingTarget, shot := domain.ID(), domain.ID(), domain.ID()
			oldReuse := f.reuse(t, oldTarget)
			execute(oldReuse)
			var old domain.NovelEpisodePropReuseInput
			if err := json.Unmarshal(oldReuse.Payload, &old); err != nil {
				t.Fatal(err)
			}
			oldAdopt := envelope(f.p, f.child, "take.select", domain.Row{"id": old.ID}, []string{oldTarget}, map[string]int64{oldTarget: 1, old.ID: 1})
			execute(oldAdopt)
			execute(envelope(f.p, f.child, "entity.create", domain.Row{"id": shot, "type": "shot", "title": "Physical deletion test shot"}, []string{shot}, nil))
			spec := domain.ReferenceSpec{SourceEntityID: oldTarget, TargetEntityID: shot, Name: "Original prop", Role: "object", VersionPolicy: "fixed", TakeID: old.ID, SourceRevision: 2, Polarity: "include", Origin: "manual", Status: "confirmed", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
			bindingID := domain.ID()
			bind := envelope(f.p, f.child, "reference.bind", domain.Row{"id": bindingID, "spec": spec}, []string{oldTarget, shot}, map[string]int64{oldTarget: 2})
			execute(bind)
			pendingReuse := f.reuse(t, pendingTarget)
			execute(pendingReuse)
			var pending domain.NovelEpisodePropReuseInput
			if err := json.Unmarshal(pendingReuse.Payload, &pending); err != nil {
				t.Fatal(err)
			}
			// Freeze both new operations before removing the originals. A current
			// client must not obtain authority from an old grant or fixed snapshot.
			newReuse := f.reuse(t, domain.ID())
			newAdopt := envelope(f.p, f.child, "take.select", domain.Row{"id": pending.ID}, []string{pendingTarget}, map[string]int64{pendingTarget: 1, pending.ID: 1})
			oldCommands := []domain.Command{f.linkCommand, oldReuse, oldAdopt, bind, pendingReuse}
			receiptDigests := map[string]string{}
			for _, c := range oldCommands {
				r, err := f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, c.CommandID)
				if err != nil || r.State != "accepted" {
					t.Fatal("original accepted receipt", c.Type, r, err)
				}
				receiptDigests[c.CommandID] = domain.RenderDigest(r)
			}
			baseline, err := f.s.ResolveBriefInputs(ctx, f.p, f.child.ID, f.child.BranchID, []string{shot})
			if err != nil || !baseline.Ready || len(baseline.References) != 1 {
				t.Fatal("original fixed reference was not ready", baseline, err)
			}
			before, err := LoadNovelEpisodeProjection(ctx, f.s.Pool, f.p.WorkspaceID, f.child.ID, f.child.BranchID)
			if err != nil || len(before.References) != 2 || before.References[0]["fresh"] != true || before.References[1]["fresh"] != true {
				t.Fatal("original source projection", before, err)
			}
			var bindingBefore, grantBefore []byte
			if err = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(b) FROM reference_bindings b WHERE id=$1`, bindingID).Scan(&bindingBefore); err != nil {
				t.Fatal(err)
			}
			if err = f.s.Pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(g) ORDER BY id) FROM project_asset_references g`).Scan(&grantBefore); err != nil {
				t.Fatal(err)
			}
			remove := func(table, id string) {
				t.Helper()
				if table != "takes" && table != "creative_entities" && table != "board_items" {
					t.Fatal("unexpected deletion table", table)
				}
				column := "id"
				if table == "board_items" {
					column = "entity_id"
				}
				result, err := f.s.Pool.Exec(ctx, `DELETE FROM `+table+` WHERE `+column+`=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, id, f.p.WorkspaceID, f.parent.ID, f.parent.BranchID)
				if err != nil || result.RowsAffected() != 1 {
					t.Fatal("test-schema-only physical deletion", table, result, err)
				}
			}
			switch missing {
			case "prop":
				// The production board/Take FKs reject a bare parent-prop delete.
				// Keep that evidence, then remove only this fixture's dependents.
				_, err := f.s.Pool.Exec(ctx, `DELETE FROM creative_entities WHERE id=$1`, f.prop)
				var pg *pgconn.PgError
				if !errors.As(err, &pg) || pg.Code != "23503" {
					t.Fatal("bare parent prop delete must retain its real FK protection", err)
				}
				t.Logf("bare parent prop delete rejected by %s (%s)", pg.ConstraintName, pg.Code)
				remove("board_items", f.prop)
				// With the board removed, takes.entity_id still prevents deletion.
				_, err = f.s.Pool.Exec(ctx, `DELETE FROM creative_entities WHERE id=$1`, f.prop)
				if !errors.As(err, &pg) || pg.Code != "23503" || pg.ConstraintName != "takes_entity_id_fkey" {
					t.Fatal("parent Take FK was weakened", err)
				}
				remove("takes", f.take)
				remove("creative_entities", f.prop)
			case "take":
				remove("takes", f.take)
			default:
				noteID := f.note
				if missing != "handoff" {
					scope := domain.NovelPropScope{ProjectID: f.parent.ID, BranchID: f.parent.BranchID, ScriptID: f.parentScript}
					noteID = novelRecordUUID(scope, missing, "active")
				}
				remove("board_items", noteID)
				remove("creative_entities", noteID)
			}
			for _, candidate := range []struct{ entity, take string }{{oldTarget, old.ID}, {pendingTarget, pending.ID}} {
				if _, err := VerifyPropAssetOrigin(ctx, f.s.Pool, f.p, f.child.ID, f.child.BranchID, candidate.entity, candidate.take, f.asset, false); errorCode(err) != "scope_mismatch" {
					t.Fatal("deleted original admitted by retained grant", candidate, err)
				}
			}
			current, err := f.s.ResolveBriefInputs(ctx, f.p, f.child.ID, f.child.BranchID, []string{shot})
			if err != nil || current.Ready || len(current.References) != 1 || domain.String(current.References[0], "status") != "missing" || BriefInputDigest(current) == BriefInputDigest(baseline) {
				t.Fatal("frozen reference concealed a physically missing original", current, err)
			}
			after, err := f.s.SnapshotBranch(ctx, f.p, f.child.ID, f.child.BranchID)
			if err != nil || len(after.PropAssetReferences) != 2 {
				t.Fatal("current snapshot lost source history", after.PropAssetReferences, err)
			}
			for _, ref := range after.PropAssetReferences {
				if ref["fresh"] != false {
					t.Fatal("snapshot falsely reported current authority", ref)
				}
			}
			view, err := f.s.NovelEpisodeProps(ctx, f.p, f.child.ID, f.child.BranchID)
			if err != nil || len(view.Links) != 1 {
				t.Fatal("current discovery lost original link history", view, err)
			}
			if missing == "prop" && len(view.Props) != 0 {
				t.Fatal("deleted parent prop rediscovered from history", view)
			}
			if missing == "take" && (len(view.Props) != 1 || len(view.Props[0].Takes) != 0) {
				t.Fatal("deleted parent Take rediscovered from history", view)
			}
			if missing != "prop" && missing != "take" && (len(view.Props) != 1 || view.Props[0].Fresh) {
				t.Fatal("deleted original note reported fresh", view)
			}
			for _, c := range []domain.Command{newAdopt, newReuse} {
				if _, err := f.s.Execute(ctx, f.p, c); err == nil {
					t.Fatal("new operation used a physically missing original", c.Type)
				}
				receipt, err := f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, c.CommandID)
				if err != nil || receipt.State != "rejected" || receipt.Code != "scope_mismatch" {
					t.Fatal("original refusal not recoverable", c.Type, receipt, err)
				}
			}
			for _, c := range oldCommands {
				r, err := f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, c.CommandID)
				if err != nil || r.State != "accepted" || domain.RenderDigest(r) != receiptDigests[c.CommandID] {
					t.Fatal("source deletion rewrote accepted history", c.Type, r, err)
				}
				replay, err := f.s.Execute(ctx, f.p, c)
				if err != nil || !replay.Replayed {
					t.Fatal("known success did not replay its original receipt", c.Type, replay, err)
				}
			}
			var bindingAfter, grantAfter []byte
			if err = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(b) FROM reference_bindings b WHERE id=$1`, bindingID).Scan(&bindingAfter); err != nil {
				t.Fatal(err)
			}
			if err = f.s.Pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(g) ORDER BY id) FROM project_asset_references g`).Scan(&grantAfter); err != nil {
				t.Fatal(err)
			}
			if string(bindingBefore) != string(bindingAfter) || string(grantBefore) != string(grantAfter) {
				t.Fatal("current invalidation rewrote immutable origin or fixed snapshot")
			}
			var oldSelected, pendingSelected bool
			if err = f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, old.ID).Scan(&oldSelected); err != nil || !oldSelected {
				t.Fatal("historical explicit adoption was rewritten", oldSelected, err)
			}
			if err = f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, pending.ID).Scan(&pendingSelected); err != nil || pendingSelected {
				t.Fatal("missing source caused new adoption", pendingSelected, err)
			}
			var newInput domain.NovelEpisodePropReuseInput
			if err = json.Unmarshal(newReuse.Payload, &newInput); err != nil {
				t.Fatal(err)
			}
			var runs, attempts, grants, takes int
			var newTargetExists bool
			if err = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM project_asset_references),(SELECT count(*) FROM takes WHERE project_id=$1),EXISTS(SELECT 1 FROM creative_entities WHERE id=$2)`, f.child.ID, newInput.EntityID).Scan(&runs, &attempts, &grants, &takes, &newTargetExists); err != nil || runs != 0 || attempts != 0 || grants != 2 || takes != 2 || newTargetExists {
				t.Fatal("deletion/recovery generated work, candidate or another grant", runs, attempts, grants, takes, newTargetExists, err)
			}
		})
	}
}
