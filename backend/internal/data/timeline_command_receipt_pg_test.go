package data

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

func timelineOriginalReceipt(t *testing.T, f timelineFixture, c domain.Command, result domain.Result) domain.CommandReceiptV1 {
	t.Helper()
	r, e := f.store.CommandReceipt(context.Background(), f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	c.EditLeases = nil
	if e != nil || r.State != "accepted" || r.Request == nil || r.Result == nil || !reflect.DeepEqual(*r.Result, result) || Hash(r.CanonicalRequest) != r.RequestHash || !sameTextRevisionJSON(marshalJSON(*r.Request), marshalJSON(c)) || !sameTextRevisionJSON([]byte(r.CanonicalRequest), marshalJSON(c)) {
		t.Fatalf("original timeline receipt missing: %+v %v", r, e)
	}
	return r
}
func timelineRejection(t *testing.T, e error, code string) domain.CommandReceiptV1 {
	t.Helper()
	if errorCode(e) != "command_rejected" {
		t.Fatalf("expected complete rejection %s: %v", code, e)
	}
	var r domain.CommandReceiptV1
	var de *domain.Error
	if !errors.As(e, &de) {
		t.Fatal(e)
	}
	if strictValue(domain.DecodeRow(de.Details)["commandAdmission"], &r) != nil || r.State != "rejected" || r.Code != code || r.Request == nil || r.Result != nil || Hash(r.CanonicalRequest) != r.RequestHash {
		t.Fatalf("invalid original rejection %+v", r)
	}
	return r
}
func timelineReceiptUndo(t *testing.T, f timelineFixture, c domain.Command) {
	t.Helper()
	u := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": c.CommandID}, []string{f.entity}, nil)
	for _, r := range f.snapshot(t).Clips {
		u.Scope.UsageIDs = append(u.Scope.UsageIDs, domain.String(r, "id"))
	}
	result, e := executeWithEditLeases(t, f.store, fadesContext(), f.actor, u)
	if e != nil {
		t.Fatal("undo", e)
	}
	timelineOriginalReceipt(t, f, u, result)
	original, e := f.store.CommandReceipt(context.Background(), f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil || original.UndoneBy == nil || *original.UndoneBy != u.CommandID {
		t.Fatal("lost original undo link", original, e)
	}
}
func TestTimelineCommandReceiptPGSevenKindsOriginalUndoAndDeletion(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	var replacementTake string
	{
		asset := domain.ID()
		replacementTake = domain.ID()
		c := envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "receipt-metadata-only.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("a", 64), "storage_key": "receipt-metadata-only/" + asset, "duration_ms": 12000}, "take": domain.Row{"id": replacementTake, "entity_id": f.entity, "asset_id": asset, "label": "domain proof only; no supplier"}}, []string{f.entity}, nil)
		if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); e != nil {
			t.Fatal(e)
		}
	}
	for _, kind := range []string{"timeline.edit", "clip.upsert", "clip.replaceTake", "caption.upsert", "caption.delete", "track.update"} {
		t.Run(kind, func(t *testing.T) {
			snap := f.snapshot(t)
			clip := findTimelineClip(t, snap, f.a)
			var c domain.Command
			switch kind {
			case "timeline.edit":
				c = f.command(t, domain.Row{"operation": "split", "usageId": f.a, "atTick": 2000})
			case "clip.upsert":
				body := f.clip(f.a, 0, 1000, 4000)
				body["volume"] = 0.4
				c = envelope(f.actor, f.project, kind, body, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(clip, "revision"))})
			case "clip.replaceTake":
				c = envelope(f.actor, f.project, kind, domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": replacementTake, "sourceMap": domain.Row{"oldStartTick": 0, "oldEndTick": 12000, "newStartTick": 0, "newEndTick": 12000, "evidence": "explicit same-range mapping"}}, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(clip, "revision"))})
			case "caption.upsert", "caption.delete":
				id := domain.ID()
				body := domain.Row{"id": id, "startTick": 0, "endTick": 1000, "text": "原字幕 😀"}
				if kind == "caption.delete" {
					if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "caption.upsert", body, nil, nil)); e != nil {
						t.Fatal(e)
					}
					body = domain.Row{"id": id}
				}
				rev := map[string]int64{}
				if kind == "caption.delete" {
					rev[id] = 1
				}
				c = envelope(f.actor, f.project, kind, body, nil, rev)
			case "track.update":
				var rev int64
				for _, r := range snap.Tracks {
					if r["id"] == f.track {
						rev = int64(domain.Number(r, "revision"))
					}
				}
				c = envelope(f.actor, f.project, kind, domain.Row{"id": f.track, "muted": true}, nil, map[string]int64{f.track: rev})
			}
			result, e := executeWithEditLeases(t, f.store, ctx, f.actor, c)
			if e != nil {
				t.Fatal(e)
			}
			timelineOriginalReceipt(t, f, c, result)
			// Lease renewal does not change original intent, and replay needs no fresh writes.
			replay := c
			replay.EditLeases = []domain.EditLeaseProof{{ResourceKind: "track", ResourceID: f.track, ClientID: domain.ID(), Token: "expired proof", Generation: 999}}
			got, e := f.store.Execute(ctx, f.actor, replay)
			if e != nil || !got.Replayed || got.EventID != result.EventID {
				t.Fatal("semantic replay", got, e)
			}
			timelineReceiptUndo(t, f, c)
		})
	}
	t.Run("clip.audio.fades.set", func(t *testing.T) {
		audio := newFadesFixture(t)
		c := saveFades(t, audio, audio.a, 1000, 1000)
		r, e := audio.store.CommandReceipt(ctx, audio.actor, audio.project.ID, audio.project.BranchID, c.CommandID)
		old, e2 := audio.store.ClipAudioFadesCommandReceipt(ctx, audio.actor, audio.project.ID, audio.project.BranchID, audio.a, c.CommandID)
		if e != nil || e2 != nil || r.State != "accepted" || old == nil || r.Request == nil {
			t.Fatal("existing fades receipt broken", r, e, e2)
		}
		timelineReceiptUndo(t, audio, c)
	})
	t.Run("caption-review-companion-chain", func(t *testing.T) {
		id := addRateCaption(t, f)
		c := envelope(f.actor, f.project, "caption.upsert", domain.Row{"id": id, "startTick": 1100, "endTick": 2100, "text": "manual timing keeps original review fence"}, nil, map[string]int64{id: 1})
		result, e := executeWithEditLeases(t, f.store, ctx, f.actor, c)
		if e != nil {
			t.Fatal(e)
		}
		if len(result.Changes) != 2 || result.Changes[0].ResourceID != id || result.Changes[1].ResourceID != id {
			t.Fatal("fixture did not exercise continuous original writes", result)
		}
		timelineOriginalReceipt(t, f, c, result)
		var anchor map[string]any
		if e = f.store.Pool.QueryRow(ctx, `SELECT source_anchor FROM captions WHERE id=$1`, id).Scan(&anchor); e != nil || anchor["needsReview"] != true {
			t.Fatal("review fence lost", anchor, e)
		}
		timelineReceiptUndo(t, f, c)
	})
	// Later physical projection removal cannot erase an accepted original request.
	c := f.command(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 100, "endTick": 3500})
	result, e := executeWithEditLeases(t, f.store, ctx, f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	before := timelineOriginalReceipt(t, f, c, result)
	if _, e = f.store.Pool.Exec(ctx, `DELETE FROM clips WHERE id=$1`, f.a); e != nil {
		t.Fatal(e)
	}
	after := timelineOriginalReceipt(t, f, c, result)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("current projection rewrote original receipt")
	}
}

func TestTimelineCommandReceiptPGRejectionConcurrencyActorAndSingleConnection(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	c := f.command(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 1000})
	// Acquire the original fixture window's lease before racing two distinct intents.
	req, e := f.store.RequiredEditLeases(ctx, f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	seed := f.actor.UserID + ":" + f.project.ID + ":" + f.project.BranchID
	client := &collabClient{p: f.actor, project: f.project, id: uuid.NewSHA1(uuid.NameSpaceOID, []byte(seed)).String(), secret: Hash("test-client:" + seed), token: Hash("test-lease:" + seed)}
	if e = f.store.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT sequence FROM collaboration_clients WHERE id=$1),0)`, client.id).Scan(&client.sequence); e != nil {
		t.Fatal(e)
	}
	client.beat(t, f.store, domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}})
	for _, r := range req.Required {
		c.EditLeases = append(c.EditLeases, client.acquire(t, f.store, r.ResourceKind, r.ResourceID))
	}
	different := c
	different.Payload = marshalJSON(domain.Row{"operation": "move", "usageId": f.a, "startTick": 1500})
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, intent := range []domain.Command{c, different} {
		wg.Add(1)
		go func(cmd domain.Command) { defer wg.Done(); _, err := f.store.Execute(ctx, f.actor, cmd); errs <- err }(intent)
	}
	wg.Wait()
	close(errs)
	accepted, conflicts := 0, 0
	for e := range errs {
		if e == nil {
			accepted++
		} else if errorCode(e) == "idempotency_conflict" {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if accepted != 1 || conflicts != 1 {
		t.Fatal("same ID race", accepted, conflicts)
	}
	var events, commands, outbox int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands WHERE id=$1),(SELECT count(*) FROM domain_events WHERE command_id=$1),(SELECT count(*) FROM outbox o JOIN domain_events e ON e.seq=o.event_seq WHERE e.command_id=$1)`, c.CommandID).Scan(&commands, &events, &outbox); e != nil || commands != 1 || events != 1 || outbox != 1 {
		t.Fatal("race duplicated effect", commands, events, outbox, e)
	}
	before := f.snapshot(t)
	stale := f.command(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 2000})
	stale.ExpectedRevisions[f.a] = 999
	// Reuse the already acquired real proof: stale lease-requirements preview
	// correctly refuses before admission and must not be mistaken for this POST.
	stale.EditLeases = c.EditLeases
	_, e = f.store.Execute(ctx, f.actor, stale)
	r := timelineRejection(t, e, "revision_conflict")
	semanticStale := stale
	semanticStale.EditLeases = nil
	if !sameTextRevisionJSON(marshalJSON(*r.Request), marshalJSON(semanticStale)) || r.Identity.CommandID != stale.CommandID {
		t.Fatal("CAS receipt lost exact attempted intent", r)
	}
	got, e := f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, stale.CommandID)
	if e != nil || !reflect.DeepEqual(r, got) || !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("durable rejection changed project", got, e)
	}
	_, e = f.store.Execute(ctx, f.actor, stale)
	timelineRejection(t, e, "revision_conflict")
	changed := stale
	changed.Payload = marshalJSON(domain.Row{"operation": "delete", "usageId": f.a})
	if _, e = f.store.Execute(ctx, f.actor, changed); errorCode(e) != "idempotency_conflict" {
		t.Fatal("rejected ID reused", e)
	}
	overlap := f.command(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 6000})
	overlap.EditLeases = c.EditLeases
	_, e = f.store.Execute(ctx, f.actor, overlap)
	timelineRejection(t, e, "timeline_overlap")
	refused, e := f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, overlap.CommandID)
	if e != nil || refused.State != "rejected" || refused.Code != "timeline_overlap" || !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("overlap durable refusal altered sequence", refused, e)
	}
	other := collabMember(t, f.store, f.actor, "viewer")
	if _, e = f.store.CommandReceipt(ctx, other, f.project.ID, f.project.BranchID, c.CommandID); errorCode(e) != "idempotency_conflict" {
		t.Fatal("other reader saw timeline", e)
	}
	if _, e = f.store.CommandReceipt(ctx, other, f.project.ID, f.project.BranchID, stale.CommandID); errorCode(e) != "idempotency_conflict" {
		t.Fatal("other reader saw rejected timeline", e)
	}
	cfg := f.store.Pool.Config()
	cfg.MaxConns = 1
	single, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer single.Close()
	narrow := &Store{Pool: single}
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, id := range []string{c.CommandID, stale.CommandID, domain.ID()} {
		if _, e = narrow.CommandReceipt(bounded, f.actor, f.project.ID, f.project.BranchID, id); e != nil {
			t.Fatal("receipt borrowed pool while holding tx", e)
		}
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID); e == nil {
		t.Fatal("revoked actor still read original content")
	}
}

func TestTimelineCommandReceiptPGTamperLegacyAndNoReadMutation(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	c := f.command(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 100, "endTick": 3500})
	result, e := executeWithEditLeases(t, f.store, ctx, f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	original := timelineOriginalReceipt(t, f, c, result)
	before := f.snapshot(t)
	for _, tamper := range []struct{ name, sql string }{
		{"canonical-hash", `UPDATE commands SET request_hash=repeat('f',64) WHERE id=$1`},
		{"result-changes", `UPDATE commands SET result=jsonb_set(result,'{changes,0,after,volume}','0.123'::jsonb) WHERE id=$1`},
		{"event-command", `UPDATE domain_events SET payload=jsonb_set(payload,'{commandId}',to_jsonb('00000000-0000-4000-8000-000000000001'::text)) WHERE command_id=$1`},
	} {
		t.Run(tamper.name, func(t *testing.T) {
			tx, e := f.store.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			var rawResult, rawEvent []byte
			var hash string
			if e = tx.QueryRow(ctx, `SELECT request_hash,result FROM commands WHERE id=$1`, c.CommandID).Scan(&hash, &rawResult); e != nil {
				t.Fatal(e)
			}
			if e = tx.QueryRow(ctx, `SELECT payload FROM domain_events WHERE command_id=$1`, c.CommandID).Scan(&rawEvent); e != nil {
				t.Fatal(e)
			}
			if _, e = tx.Exec(ctx, tamper.sql, c.CommandID); e != nil {
				t.Fatal(e)
			}
			if e = tx.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			_, e = f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
			if errorCode(e) != "command_receipt_unavailable" {
				t.Fatal("tamper accepted", e)
			}
			if _, e = f.store.Pool.Exec(ctx, `UPDATE commands SET request_hash=$2,result=$3 WHERE id=$1`, c.CommandID, hash, rawResult); e != nil {
				t.Fatal(e)
			}
			if _, e = f.store.Pool.Exec(ctx, `UPDATE domain_events SET payload=$2 WHERE command_id=$1`, c.CommandID, rawEvent); e != nil {
				t.Fatal(e)
			}
		})
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE commands SET command_request_json=NULL WHERE id=$1`, c.CommandID); e != nil {
		t.Fatal(e)
	}
	legacy, e := f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil || legacy.State != "legacy_unverifiable" || legacy.Request != nil || legacy.Result != nil {
		t.Fatal("legacy inferred success", legacy, e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE commands SET command_request_json=$2 WHERE id=$1`, c.CommandID, original.CanonicalRequest); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("read recovery mutated authoring snapshot")
	}
}
