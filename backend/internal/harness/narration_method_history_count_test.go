package harness

import (
	"context"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestNarrationMethodHistoryPGOriginalHTTPCountExcludesReplaysChildrenAndRejected(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	ctx := context.Background()
	skillID := strings.Split(v.Admission.Request.Request.SkillRef, "@")[0]
	methodHistoryCount(t, f, skillID, 1)
	for i := 0; i < 2; i++ {
		if _, e := f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, *v.Admission.Request, f.a.Gateway); e != nil {
			t.Fatal(e)
		}
	}
	methodHistoryCount(t, f, skillID, 1)
	req := narrationSoundRequest(t, f, v, 0)
	preview, e := f.svc.PreviewNarrationSound(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	created, e := f.svc.CreateNarrationSound(ctx, f.scope, CreateNarrationSoundV1{Request: req, ExpectedPreviewDigest: preview.Digest})
	if e != nil || created.State != "applied" {
		t.Fatal(created, e)
	}
	methodHistoryCount(t, f, skillID, 1)
	// Explicit historical attribution fixture: both parent and real queued child
	// still belong to this one admission, even if an old row carries skillRef.
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{skillRef}',to_jsonb($1::text))`, v.Admission.Request.Request.SkillRef); e != nil {
		t.Fatal(e)
	}
	methodHistoryCount(t, f, skillID, 1)
	rejected := *v.Admission.Request
	rejected.Request.InvocationID = domain.ID()
	rejected.ExpectedPlanDigest = strings.Repeat("f", 64)
	r, e := f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, rejected, f.a.Gateway)
	if e != nil || r.State != "rejected" {
		t.Fatal(r, e)
	}
	methodHistoryCount(t, f, skillID, 1)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	methodHistoryCount(t, f, skillID, 1)
	if f.calls.Load() != 0 {
		t.Fatal("history dispatched external work")
	}
}
