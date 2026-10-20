package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func qualityRedoFixture(t *testing.T) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodMediaRequestV1, StoryMethodControlV1, *domainImageHTTPFixture) {
	t.Helper()
	ctx := context.Background()
	wire := domainImageHTTP(t)
	f, in, r := storyStageFixture(t, "location", func(f *promptFixture) { wire.configure(t, f) })
	p := storyStageAdmit(t, f, r)
	result, _ := storyStageExecute(t, f, in.InvocationID, p.RunID)
	a := storyCurrentMediaAction(t, f, in.InvocationID)
	q, e := f.svc.CheckStoryMethodCandidate(ctx, f.scope, StoryMethodCandidateRequestV1{Action: a, RunID: p.RunID, TakeID: strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")})
	if e != nil {
		t.Fatal(e)
	}
	return f, in, r, StoryMethodControlV1{Action: a, RunID: p.RunID, Kind: "reject-candidate-redo", Reason: "人工拒绝：壶嘴方向与原设定相反；保留原图 English 😀", CandidateTakeID: q.Request.TakeID, ExpectedCheckerDigest: q.Digest}, wire
}

func qualityOriginalRows(t *testing.T, f *promptFixture, parent string) []byte {
	t.Helper()
	var raw []byte
	e := f.s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object('runs',(SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM runtime_runs r WHERE id IN(SELECT run_id FROM story_method_operations WHERE invocation_id=$1)),'attempts',(SELECT jsonb_agg(to_jsonb(a) ORDER BY operation_id) FROM runtime_attempts a WHERE run_id IN(SELECT run_id FROM story_method_operations WHERE invocation_id=$1)),'takes',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM takes t),'assets',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM assets a),'operations',(SELECT jsonb_agg(to_jsonb(o) ORDER BY id) FROM story_method_operations o WHERE invocation_id=$1),'budget',(SELECT jsonb_agg(to_jsonb(b) ORDER BY operation_id) FROM story_method_budget_allocations b WHERE invocation_id=$1),'results',(SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM story_method_results r WHERE invocation_id=$1))`, parent).Scan(&raw)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

func TestStoryQualityRedoPGSuccessConcurrentGETPreservesOriginalAndExplicitNextAdmission(t *testing.T) {
	ctx := context.Background()
	f, in, r, control, wire := qualityRedoFixture(t)
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	original := qualityOriginalRows(t, f, in.InvocationID)
	const n = 5
	got := make([]StoryMethodControlReceiptV1, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func(i int) { defer wg.Done(); got[i], errs[i] = f.svc.ControlStoryMethodItem(ctx, f.scope, control) }(i)
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil || got[i].State != "applied" || got[i].Generation != 2 || got[i].RejectedCandidate == nil {
			t.Fatal(i, got[i], errs[i])
		}
		if !reflect.DeepEqual(got[0], got[i]) || !bytes.Equal(marshal(got[0]), marshal(got[i])) {
			t.Fatal("concurrent replay changed proof")
		}
	}
	read, e := f.a.Repo.StoryMethodControlReceipt(ctx, f.scope, in.InvocationID, control.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, got[0]) || !bytes.Equal(marshal(read), marshal(got[0])) {
		t.Fatal("lost response GET changed", e)
	}
	if !bytes.Equal(original, qualityOriginalRows(t, f, in.InvocationID)) {
		t.Fatal("quality rejection changed original Run/Attempt/candidate/operation/budget")
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if after.SourceDigest != before.SourceDigest || !reflect.DeepEqual(after.Groups[0], before.Groups[0]) || !reflect.DeepEqual(after.Groups[2:], before.Groups[2:]) || after.Groups[1].Items[0].Generation != 2 || after.Groups[1].Items[0].RunID != nil {
		t.Fatal("unrelated or accepted upstream changed")
	}
	records, e := f.a.Repo.StoryMethodRecords(ctx, f.scope, in.InvocationID, "", 0, 50)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, v := range records.Records {
		if v.ID == control.Action.MessageID && v.Kind == "control" {
			found = true
		}
	}
	if !found {
		t.Fatal("history omitted reject proof")
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("rejection auto-dispatched", e)
	}
	after, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	old, e := f.a.Repo.Get(ctx, control.RunID)
	if e != nil || old.State != Succeeded {
		t.Fatal(e)
	}
	dispatch := ProductionDispatch{TaskID: control.Action.ItemID, RunID: control.RunID, Generation: 1, ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: "story-short-v1", InvocationID: in.InvocationID, OperationID: old.ProductionDomain.OperationID, ItemID: control.Action.ItemID}}
	if _, e = f.a.ProductionFinish(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	if e = f.a.ProductionChildFailed(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	late, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(after, late) {
		t.Fatal("late callback changed new generation", e)
	}
	stale := control
	stale.Action.MessageID = domain.ID()
	reject, e := f.svc.ControlStoryMethodItem(ctx, f.scope, stale)
	if e != nil || reject.State != "rejected" {
		t.Fatal("late candidate not rejected", reject, e)
	}
	changed := control
	changed.Reason += " changed"
	if _, e = f.svc.ControlStoryMethodItem(ctx, f.scope, changed); e == nil {
		t.Fatal("same ID changed reason")
	}
	domainImageWireSave(t, "quality-control-request", control)
	domainImageWireSave(t, "quality-control-receipt", read)
	domainImageWireSave(t, "quality-projection", after)
	domainImageWireSave(t, "quality-records", records)
	r.Action = storyCurrentMediaAction(t, f, in.InvocationID)
	r.SessionID = domain.ID()
	r.Generation.Prompt = "明确另一次输入：纯灰背景、壶嘴朝左，禁止文字"
	p, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
	if e != nil {
		t.Fatal("new explicit preview", e)
	}
	admitted, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: p.Digest})
	if e != nil || admitted.State != "applied" || p.RunID == control.RunID {
		t.Fatal("new generation admission", admitted, e)
	}
	wire.mu.Lock()
	defer wire.mu.Unlock()
	if len(wire.bodies) != 1 {
		t.Fatal("quality control or admission sent new provider", len(wire.bodies))
	}
}

func TestStoryQualityRedoPGRejectsGuardedCandidatesWithoutMutation(t *testing.T) {
	for _, name := range []string{"accepted", "adopted", "stale-checker", "wrong-take", "unknown", "deadline", "ended", "source-changed"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f, in, _, c, wire := qualityRedoFixture(t)
			switch name {
			case "accepted":
				q, e := f.svc.CheckStoryMethodCandidate(ctx, f.scope, StoryMethodCandidateRequestV1{Action: c.Action, RunID: c.RunID, TakeID: c.CandidateTakeID})
				if e != nil {
					t.Fatal(e)
				}
				_, e = f.svc.AcceptStoryMethodCandidate(ctx, f.scope, AcceptStoryMethodCandidateV1{Request: q.Request, ExpectedCheckerDigest: q.Digest, Reason: "explicit synthetic acceptance"})
				if e != nil {
					t.Fatal(e)
				}
				c.Action = storyCurrentMediaAction(t, f, in.InvocationID)
			case "adopted":
				if _, e := f.s.Pool.Exec(ctx, `UPDATE takes SET selected=true WHERE id=$1`, c.CandidateTakeID); e != nil {
					t.Fatal(e)
				}
			case "stale-checker":
				c.ExpectedCheckerDigest = strings.Repeat("a", 64)
			case "wrong-take":
				c.CandidateTakeID = domain.ID()
			case "unknown":
				if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status='unknown_outcome' WHERE run_id=$1 AND step=1`, c.RunID); e != nil {
					t.Fatal(e)
				}
			case "deadline":
				if _, e := f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET created_at=now()-interval '30 days' WHERE invocation_id=$1`, in.InvocationID); e != nil {
					t.Fatal(e)
				}
			case "ended":
				if _, e := f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET lifecycle='ended' WHERE invocation_id=$1`, in.InvocationID); e != nil {
					t.Fatal(e)
				}
			case "source-changed":
				if _, e := f.s.Pool.Exec(ctx, `UPDATE script_documents SET revision=revision+1 WHERE id=(SELECT (s.snapshot#>>'{source,scriptDocumentId}')::uuid FROM story_method_source_lineage s JOIN story_method_invocations i ON i.source_head_id=s.id WHERE i.invocation_id=$1)`, in.InvocationID); e != nil {
					t.Fatal(e)
				} // replaced below with exact original document
			}
			before := qualityOriginalRows(t, f, in.InvocationID)
			projection, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
			if e != nil {
				t.Fatal(e)
			}
			receipt, e := f.svc.ControlStoryMethodItem(ctx, f.scope, c)
			if e != nil || receipt.State != "rejected" || receipt.RejectedCandidate != nil || strings.TrimSpace(receipt.Message) == "" {
				t.Fatal(receipt, e)
			}
			if !bytes.Equal(before, qualityOriginalRows(t, f, in.InvocationID)) {
				t.Fatal("rejected request changed original/budget")
			}
			after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
			if e != nil || !reflect.DeepEqual(after, projection) {
				t.Fatal("rejection changed active projection", e)
			}
			read, e := f.a.Repo.StoryMethodControlReceipt(ctx, f.scope, in.InvocationID, c.Action.MessageID)
			if e != nil || !reflect.DeepEqual(read, receipt) {
				t.Fatal("rejected GET differs", e)
			}
			wire.mu.Lock()
			defer wire.mu.Unlock()
			if len(wire.bodies) != 1 {
				t.Fatal("rejection dispatched")
			}
		})
	}
}

func TestStoryQualityRedoOldControlCanonicalAndStrictExtension(t *testing.T) {
	old := []byte(`{"action":{},"runId":"x","kind":"pause","reason":"旧原文"}`)
	var v StoryMethodControlV1
	if e := json.Unmarshal(old, &v); e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(marshal(v), []byte("candidateTakeId")) || bytes.Contains(marshal(v), []byte("expectedCheckerDigest")) {
		t.Fatal("old canonical grew optional fields")
	}
	for _, bad := range []string{`{"action":{},"runId":"x","kind":"pause","reason":"原文","extra":true}`, `{"action":{},"runId":"x","kind":"pause","reason":"原文","candidateTakeId":null}`} {
		if json.Unmarshal([]byte(bad), &v) == nil {
			t.Fatal("strict control accepted extra/null")
		}
	}
}

func TestStoryQualityBudgetExhaustedPGDecisionKeepsAllocationAndNextMediaBlocked(t *testing.T) {
	for _, name := range []string{"images", "provider"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f, in, r, c, wire := qualityRedoFixture(t)
			key := "maxImages"
			if name == "provider" {
				key = "maxProviderOperations"
			}
			if _, e := f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET budget=jsonb_set(budget,ARRAY[$2::text],'1') WHERE invocation_id=$1`, in.InvocationID, key); e != nil {
				t.Fatal(e)
			}
			before := qualityOriginalRows(t, f, in.InvocationID)
			var budget []byte
			if e := f.s.Pool.QueryRow(ctx, `SELECT budget FROM story_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&budget); e != nil {
				t.Fatal(e)
			}
			got, e := f.svc.ControlStoryMethodItem(ctx, f.scope, c)
			if e != nil || got.State != "applied" || got.Generation != 2 || got.ItemState != "waiting_input" {
				t.Fatal(got, e)
			}
			same, e := f.a.Repo.StoryMethodControlReceipt(ctx, f.scope, in.InvocationID, c.Action.MessageID)
			if e != nil || !reflect.DeepEqual(same, got) {
				t.Fatal("original receipt", e)
			}
			r.Action = storyCurrentMediaAction(t, f, in.InvocationID)
			r.SessionID = domain.ID()
			if _, e = f.svc.PreviewStoryMethodMedia(ctx, f.scope, r); e == nil || !strings.Contains(e.Error(), "STORY_METHOD_BUDGET_EXCEEDED") {
				t.Fatal("preview must preserve cap", e)
			}
			denied, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: strings.Repeat("a", 64)})
			if e != nil || denied.State != "rejected" || !strings.Contains(denied.Message, "STORY_METHOD_BUDGET_EXCEEDED") {
				t.Fatal("admission must preserve cap as a durable rejected receipt", denied, e)
			}
			if !bytes.Equal(before, qualityOriginalRows(t, f, in.InvocationID)) {
				t.Fatal("decision or rejected media changed original allocation/run/output")
			}
			var after []byte
			if e = f.s.Pool.QueryRow(ctx, `SELECT budget FROM story_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&after); e != nil || !bytes.Equal(budget, after) {
				t.Fatal("original budget changed", e)
			}
			wire.mu.Lock()
			defer wire.mu.Unlock()
			if len(wire.bodies) != 1 {
				t.Fatal("unexpected external request")
			}
		})
	}
}
