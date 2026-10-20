package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func referenceNumberCreateShot(t *testing.T, f *referenceHTTPFixture, properties domain.Row) string {
	t.Helper()
	id := domain.ID()
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), Type: "entity.create", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{id}}, ExpectedRevisions: map[string]int64{id: 0}, CorrelationID: domain.ID(), Payload: productHTTPJSON(domain.Row{"id": id, "type": "shot", "title": "既有镜头", "content": "保留原稿", "properties": properties, "x": 10, "y": 20})}
	if _, e := f.store.Execute(context.Background(), f.p, c); e != nil {
		t.Fatal(e)
	}
	return id
}
func referenceNumberRows(t *testing.T, f *referenceHTTPFixture, ids []string) string {
	t.Helper()
	var raw string
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(e) ORDER BY id),'[]'::jsonb)::text FROM creative_entities e WHERE id=ANY($1::uuid[])`, ids).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	return raw
}
func referenceNumberPlan(t *testing.T, p domain.ReferenceVideoAdoptionPlanV1, first int64) {
	t.Helper()
	if len(p.Changes) != 6*len(p.Items) {
		t.Fatal("incomplete group")
	}
	for n, item := range p.Items {
		found := false
		for _, c := range p.Changes {
			if c.ResourceType == "entity" && c.ResourceID == item.EntityID {
				found = true
				props := domain.DecodeRow(c.After["properties"])
				if domain.Number(props, "shotNumber") != float64(first+int64(n)) {
					t.Fatal("number not exact original segment order", props)
				}
			}
		}
		if !found {
			t.Fatal("missing entity")
		}
	}
}
func TestReferenceVideoAdoptionOrderedNumbersAppendReceiptAndUndo(t *testing.T) {
	f, r := referenceAdoptionFixture(t)
	old := referenceNumberCreateShot(t, f, domain.Row{"durationSeconds": 4, "shotNumber": 7})
	unnumbered := referenceNumberCreateShot(t, f, domain.Row{"durationSeconds": 2})
	before := referenceNumberRows(t, f, []string{old, unnumbered})
	p := f.adoptionPreview(t, r)
	referenceNumberPlan(t, p, 8)
	if !reflect.DeepEqual(p, f.adoptionPreview(t, r)) {
		t.Fatal("preview not deterministic")
	}
	if referenceNumberRows(t, f, []string{old, unnumbered}) != before {
		t.Fatal("preview changed old rows")
	}
	rec := f.adopt(t, p)
	if rec.State != "accepted" || rec.Result == nil || !reflect.DeepEqual(rec.Result.Changes, p.Changes) {
		t.Fatal(rec)
	}
	// A later explicit author number must not rewrite an old accepted receipt.
	later := referenceNumberCreateShot(t, f, domain.Row{"durationSeconds": 3, "shotNumber": 50})
	preserved := referenceNumberRows(t, f, []string{old, unnumbered, later})
	var got data.ReferenceVideoAdoptionReceiptV1
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &got)
	if !reflect.DeepEqual(got, rec) {
		t.Fatal("receipt recompiled against later numbers")
	}
	u := domain.ReferenceVideoAdoptionRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: r.BranchID, ExpectedReviewRevision: r.ExpectedReviewRevision, ExpectedReviewDigest: r.ExpectedReviewDigest, Kind: "undo", OriginalCommandID: r.CommandID, Reason: "撤回原两镜，保留其他镜头"}
	up := f.adoptionPreview(t, u)
	if len(up.Changes) != 12 {
		t.Fatal("undo scope changed")
	}
	ur := f.adopt(t, up)
	if ur.State != "accepted" {
		t.Fatal(ur)
	}
	if referenceNumberRows(t, f, []string{old, unnumbered, later}) != preserved {
		t.Fatal("old/unrelated shot modified")
	}
	for _, item := range p.Items {
		var count int
		f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM creative_entities WHERE id=$1`, item.EntityID).Scan(&count)
		if count != 0 {
			t.Fatal("undo left entity")
		}
	}
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &got)
	if !reflect.DeepEqual(got, rec) {
		t.Fatal("undo rewrote receipt")
	}
	if referenceNumberRows(t, f, []string{old, unnumbered}) != before {
		t.Fatal("existing number changed")
	}
	referenceWire(t, "ordered-plan", p)
	referenceWire(t, "ordered-receipt", rec)
	referenceWire(t, "ordered-undo", ur)
}
func TestReferenceVideoAdoptionNumbersConcurrentAndGenericOccupancy(t *testing.T) {
	t.Run("two-original-previews", func(t *testing.T) {
		f, r := referenceAdoptionFixture(t)
		p := f.adoptionPreview(t, r)
		r.CommandID = domain.ID()
		q := f.adoptionPreview(t, r)
		referenceNumberPlan(t, p, 1)
		referenceNumberPlan(t, q, 1)
		var wg sync.WaitGroup
		out := make(chan data.ReferenceVideoAdoptionReceiptV1, 2)
		errs := make(chan error, 2)
		for _, plan := range []domain.ReferenceVideoAdoptionPlanV1{p, q} {
			wg.Add(1)
			go func(plan domain.ReferenceVideoAdoptionPlanV1) {
				defer wg.Done()
				rec, e := f.a.ReferenceVideoLocal.ApplyAdoption(context.Background(), f.p, f.scope, f.in.OperationID, domain.ReferenceVideoAdoptionSubmitV1{Request: plan.Request, PlanDigest: plan.Digest, Confirmed: true})
				out <- rec
				errs <- e
			}(plan)
		}
		wg.Wait()
		close(out)
		close(errs)
		for e := range errs {
			if e != nil {
				t.Fatal(e)
			}
		}
		accepted, rejected := 0, 0
		for rec := range out {
			switch rec.State {
			case "accepted":
				accepted++
				referenceNumberPlan(t, *rec.Plan, 1)
			case "rejected":
				rejected++
				if rec.Code != "reference_video_plan_changed" {
					t.Fatal(rec)
				}
			default:
				t.Fatal(rec)
			}
			var got data.ReferenceVideoAdoptionReceiptV1
			f.call(t, "GET", f.path()+"/adoptions/"+rec.CommandID+f.query(), nil, &got)
			if !reflect.DeepEqual(rec, got) {
				t.Fatal("race receipt not durable")
			}
		}
		var n, distinct int
		f.store.Pool.QueryRow(context.Background(), `SELECT count(*),count(DISTINCT properties->'shotNumber') FROM creative_entities WHERE type='shot'`).Scan(&n, &distinct)
		if accepted != 1 || rejected != 1 || n != 2 || distinct != 2 {
			t.Fatal(accepted, rejected, n, distinct)
		}
	})
	t.Run("generic-writer-after-preview", func(t *testing.T) {
		f, r := referenceAdoptionFixture(t)
		p := f.adoptionPreview(t, r)
		old := referenceNumberCreateShot(t, f, domain.Row{"shotNumber": 1})
		before := referenceNumberRows(t, f, []string{old})
		denied := f.adopt(t, p)
		if denied.State != "rejected" || denied.Code != "reference_video_plan_changed" {
			t.Fatal(denied)
		}
		r.CommandID = domain.ID()
		fresh := f.adoptionPreview(t, r)
		referenceNumberPlan(t, fresh, 2)
		accepted := f.adopt(t, fresh)
		if accepted.State != "accepted" || referenceNumberRows(t, f, []string{old}) != before {
			t.Fatal("failed repreview or touched old", accepted)
		}
		referenceWire(t, "number-stale-rejected", denied)
		referenceWire(t, "number-fresh-plan", fresh)
	})
}
func TestReferenceVideoAdoptionNumberInvalidAndOverflowFailClosed(t *testing.T) {
	f, r := referenceAdoptionFixture(t)
	for i, number := range []any{0, -1, 1.5, "7", nil, json.Number("9007199254740992"), json.Number("9007199254740990.5"), json.Number("9007199254740991")} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			id := referenceNumberCreateShot(t, f, domain.Row{"shotNumber": number})
			before := referenceNumberRows(t, f, []string{id})
			rr := request(f.s, "POST", f.path()+"/adoption-preview", r, f.cookie, f.csrf)
			if rr.Code == 200 {
				t.Fatal("invalid/overflow number silently accepted", number, rr.Body.String())
			}
			if referenceNumberRows(t, f, []string{id}) != before {
				t.Fatal("invalid original number silently rewritten")
			}
			_, e := f.store.Pool.Exec(context.Background(), `DELETE FROM board_items WHERE entity_id=$1`, id)
			if e != nil {
				t.Fatal(e)
			}
			_, e = f.store.Pool.Exec(context.Background(), `DELETE FROM creative_entities WHERE id=$1`, id)
			if e != nil {
				t.Fatal(e)
			}
		})
	}
}
