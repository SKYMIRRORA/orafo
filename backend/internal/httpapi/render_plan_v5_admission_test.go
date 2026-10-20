package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func motionAdmissionHTTP(t *testing.T, f assetSearchHTTPFixture) {
	t.Helper()
	f.api.RenderV5Ready = func(context.Context) error { return nil }
	f.api.RenderHandler = func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
			data.RenderRequestIdentity
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			fail(w, r, domain.E("invalid_argument", "bad JSON"))
			return
		}
		f.api.AcceptRenderV5(w, r, body.ID, body.RenderRequestIdentity)
	}
	f.api.RenderStatusHandler = func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := f.store.RenderReceiptV5(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	}
}
func motionRejectedProof(t *testing.T, w *httptest.ResponseRecorder, id string, p data.Principal, project string, r data.RenderRequestIdentity) data.RenderAdmissionRejectionV5 {
	t.Helper()
	row := asRow(t, w, 409)
	if row["code"] != "render_plan_rejected" || row["retryable"] != false || domain.String(row, "requestId") == "" {
		t.Fatal("no durable rejection", w.Body.String())
	}
	raw, _ := json.Marshal(domain.DecodeRow(row["details"])["renderAdmission"])
	var proof data.RenderAdmissionRejectionV5
	if json.Unmarshal(raw, &proof) != nil || proof.Kind != data.RenderKindV5 || proof.SchemaVersion != 5 || proof.State != "rejected" || proof.ID != id || proof.ActorID != p.UserID || proof.WorkspaceID != p.WorkspaceID || proof.ProjectID != project || proof.Request != r || proof.RecordedAt == "" {
		t.Fatal("incomplete fixed proof", string(raw))
	}
	return proof
}
func motionAdmissionCode(e error) string {
	var de *domain.Error
	if errors.As(e, &de) {
		return de.Code
	}
	if e != nil {
		return "unknown"
	}
	return ""
}

func TestPictureMotionV5DurableRejectionHTTPRecoveryAndAccess(t *testing.T) {
	f, snap, plan := motionPlanHTTPFixture(t)
	motionAdmissionHTTP(t, f)
	ctx := context.Background()
	id := domain.ID()
	r := motionIdentity(plan)
	base := "/api/v1/projects/" + f.project.ID + "/render"
	body := domain.DecodeRow(r)
	body["id"] = id
	asRow(t, request(f.api, "GET", base+"/"+id, nil, f.cookie, ""), 404)
	f.api.RenderV5Ready = func(context.Context) error { return domain.E("capability_unavailable", "temporary") }
	asRow(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 503)
	asRow(t, request(f.api, "GET", base+"/"+id, nil, f.cookie, ""), 404)
	f.api.RenderV5Ready = func(context.Context) error { return nil }
	// A real current snapshot differs from the preflight identity.
	if _, e := f.store.Pool.Exec(ctx, `UPDATE clips SET volume=0.8 WHERE project_id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	first := motionRejectedProof(t, request(f.api, "POST", base, body, f.cookie, f.csrf), id, f.actor, f.project.ID, r)
	if first.Code != "render_plan_changed" {
		t.Fatal(first.Code)
	}
	// Lost POST rejection is recovered by GET and same-ID POST without recompilation.
	f.api.RenderV5Ready = func(context.Context) error {
		t.Error("rejected replay probed readiness")
		return domain.E("capability_unavailable", "down")
	}
	for _, w := range []*httptest.ResponseRecorder{request(f.api, "GET", base+"/"+id, nil, f.cookie, ""), request(f.api, "POST", base, body, f.cookie, f.csrf)} {
		if got := motionRejectedProof(t, w, id, f.actor, f.project.ID, r); !reflect.DeepEqual(got, first) {
			t.Fatal("rejection changed")
		}
	}
	if _, e := f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, plan, r); motionAdmissionCode(e) != "render_plan_rejected" {
		t.Fatal("late POST escaped fence", e)
	}
	changed := domain.DecodeRow(body)
	changed["expectedPlanDigest"] = strings.Repeat("b", 64)
	if asRow(t, request(f.api, "POST", base, changed, f.cookie, f.csrf), 409)["code"] != "idempotency_conflict" {
		t.Fatal("payload rebound")
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	motionRejectedProof(t, request(f.api, "GET", base+"/"+id, nil, f.cookie, ""), id, f.actor, f.project.ID, r)
	asRow(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 403)
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "GET", base+"/"+id, nil, f.cookie, "")
	if w.Code != 401 && w.Code != 403 {
		t.Fatal("revoked member saw proof", w.Code)
	}
	var accepted, rejected int
	if e := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM media_exports),(SELECT count(*) FROM render_plan_v5_admissions)`).Scan(&accepted, &rejected); e != nil || accepted != 0 || rejected != 1 {
		t.Fatal(accepted, rejected, e)
	}
}

func TestPictureMotionV5DurableRejectionRaceAndPriorAcceptance(t *testing.T) {
	f, snap, plan := motionPlanHTTPFixture(t)
	ctx := context.Background()
	r := motionIdentity(plan)
	for i := 0; i < 6; i++ {
		id := domain.ID()
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		var aerr, rerr error
		var rejectedPrior *data.ExistingRender
		go func() {
			defer wg.Done()
			<-start
			_, aerr = f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, plan, r)
		}()
		go func() {
			defer wg.Done()
			<-start
			rejectedPrior, rerr = f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, id, r, domain.E("render_plan_changed", "concurrent deterministic failure"))
		}()
		close(start)
		wg.Wait()
		var accepted, rejected int
		if e := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM media_exports WHERE id=$1),(SELECT count(*) FROM render_plan_v5_admissions WHERE id=$1)`, id).Scan(&accepted, &rejected); e != nil || accepted+rejected != 1 {
			t.Fatal("nonexclusive decision", accepted, rejected, e)
		}
		if accepted == 1 {
			if aerr != nil || rerr != nil || rejectedPrior == nil {
				t.Fatal("prior acceptance did not win", aerr, rerr)
			}
		} else if motionAdmissionCode(aerr) != "render_plan_rejected" || motionAdmissionCode(rerr) != "render_plan_rejected" {
			t.Fatal("late acceptance survived", aerr, rerr)
		}
	}
	id := domain.ID()
	if _, e := f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, plan, r); e != nil {
		t.Fatal(e)
	}
	if prior, e := f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, id, r, domain.E("source_changed", "late")); e != nil || prior == nil || prior.ID != id {
		t.Fatal("late rejection rewrote accepted", e)
	}
	id = domain.ID()
	if _, e := f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, id, r, domain.E("picture_motion_budget_exceeded", "fixed budget")); motionAdmissionCode(e) != "render_plan_rejected" {
		t.Fatal(e)
	}
	if _, e := f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, plan, r); motionAdmissionCode(e) != "render_plan_rejected" {
		t.Fatal(e)
	}
}

func TestPictureMotionV5DurableRejectionUnknownIdentityAndCommitFailure(t *testing.T) {
	f, _, plan := motionPlanHTTPFixture(t)
	ctx := context.Background()
	r := motionIdentity(plan)
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded, errors.New("database connection uncertain"), domain.E("invalid_argument", "decode"), domain.E("capability_unavailable", "queue"), domain.E("render_plan_unavailable", "probe"), domain.E("idempotency_conflict", "prior"), domain.E("forbidden", "membership")} {
		id := domain.ID()
		if prior, e := f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, id, r, cause); prior != nil || e != cause {
			t.Fatal("unknown converted", e)
		}
	}
	for _, alias := range []string{strings.ToUpper("abcde123-1234-4567-89ab-abcdef012345"), "abcde1231234456789ababcdef012345"} {
		if _, e := f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, alias, r, domain.E("render_plan_changed", "fixed")); motionAdmissionCode(e) != "invalid_argument" {
			t.Fatal("alias accepted", e)
		}
	}
	// Commit-time rollback must never expose the proof read inside the transaction.
	if _, e := f.store.Pool.Exec(ctx, `CREATE FUNCTION deny_v5_rejection_commit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'simulated commit failure' USING ERRCODE='40001'; END $$; CREATE CONSTRAINT TRIGGER deny_v5_rejection AFTER INSERT ON render_plan_v5_admissions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION deny_v5_rejection_commit()`); e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	if prior, e := f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, id, r, domain.E("render_plan_changed", "changed")); e == nil || prior != nil || motionAdmissionCode(e) == "render_plan_rejected" {
		t.Fatal("uncertain commit claimed definitive", e)
	}
	var n int
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM render_plan_v5_admissions`).Scan(&n); e != nil || n != 0 {
		t.Fatal("unknown outcome mutated decisions", n, e)
	}
}

func TestPictureMotionV5DurableRejectionSourceFailure(t *testing.T) {
	f, _, plan := motionPlanHTTPFixture(t)
	motionAdmissionHTTP(t, f)
	ctx := context.Background()
	id := domain.ID()
	r := motionIdentity(plan)
	body := domain.DecodeRow(r)
	body["id"] = id
	if _, e := f.store.Pool.Exec(ctx, `UPDATE assets SET mime_type='image/gif' WHERE project_id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/render", body, f.cookie, f.csrf)
	proof := motionRejectedProof(t, w, id, f.actor, f.project.ID, r)
	if proof.Code != "picture_motion_source_unsupported" {
		t.Fatal(proof.Code)
	}
}

func TestPictureMotionV5DurableRejectionTypedReasonsAndStoredProof(t *testing.T) {
	f, _, plan := motionPlanHTTPFixture(t)
	ctx, r := context.Background(), motionIdentity(plan)
	for _, code := range []string{"render_plan_changed", "render_plan_unsupported", "render_plan_limit", "source_changed", "picture_motion_invalid", "picture_motion_visual_required", "picture_motion_source_unsupported", "picture_motion_window_invalid", "picture_motion_budget_exceeded", "invalid_clip_visual", "invalid_audio_fades", "audio_fades_unsupported", "unsupported_timebase"} {
		t.Run(code, func(t *testing.T) {
			id := domain.ID()
			if _, e := f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, id, r, domain.E(code, "typed current plan failure")); motionAdmissionCode(e) != "render_plan_rejected" {
				t.Fatal(code, e)
			}
			if _, e := f.store.RenderReceiptV5(ctx, f.actor, f.project.ID, id); motionAdmissionCode(e) != "render_plan_rejected" {
				t.Fatal("GET failed", e)
			}
			other := f.actor
			other.UserID = domain.ID()
			if _, e := f.store.RenderReceiptV5(ctx, other, f.project.ID, id); motionAdmissionCode(e) == "render_plan_rejected" {
				t.Fatal("another actor read proof")
			}
			if _, e := f.store.Pool.Exec(ctx, `UPDATE render_plan_v5_admissions SET request_hash=repeat('a',64) WHERE id=$1`, id); e != nil {
				t.Fatal(e)
			}
			if _, e := f.store.RenderReceiptV5(ctx, f.actor, f.project.ID, id); motionAdmissionCode(e) != "render_plan_unavailable" {
				t.Fatal("corrupt proof accepted", e)
			}
		})
	}
}
