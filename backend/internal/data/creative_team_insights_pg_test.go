package data

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

// These are persistence/projection fixtures, not an admitted model execution or
// a content-quality claim. Runtime integration tests exercise actual admission.
type creativeTeamInsightFixture struct {
	s                                *Store
	p                                Principal
	project                          domain.Project
	task, plan, run1, run2, artifact string
	left, right                      creativeteam.InsightRef
	at                               time.Time
}

func newCreativeTeamInsightFixture(t *testing.T) creativeTeamInsightFixture {
	t.Helper()
	s, p, project := fixture(t)
	ctx := context.Background()
	f := creativeTeamInsightFixture{s: s, p: p, project: project, task: domain.ID(), plan: domain.ID(), run1: domain.ID(), run2: domain.ID(), artifact: domain.ID(), at: time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)}
	f.left = creativeteam.InsightRef{Kind: "definition", ID: "episode_writer", Revision: 1, Digest: Hash("left")}
	f.right = f.left
	f.right.Revision = 2
	f.right.Digest = Hash("right")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO creative_team_documents(workspace_id,kind,key,head_revision) VALUES($1,'definition','episode_writer',2)`, p.WorkspaceID)
	for _, ref := range []creativeteam.InsightRef{f.left, f.right} {
		body, _ := json.Marshal(map[string]any{"professionalPrompt": fmt.Sprintf("version-%d", ref.Revision), "operationIds": []string{"drama.script.revision.read"}})
		exec(`INSERT INTO creative_team_revisions(workspace_id,kind,key,revision,digest,document,created_by) VALUES($1,'definition','episode_writer',$2,$3,$4,$5)`, p.WorkspaceID, ref.Revision, ref.Digest, body, p.UserID)
	}
	coordinator := domain.ID()
	for _, run := range []string{coordinator, f.run1, f.run2} {
		exec(`INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result,created_at,updated_at) VALUES($1,$2,$3,$4,$5,'succeeded',$6,$7,$8,$8)`, run, p.WorkspaceID, project.ID, p.UserID, domain.ID(), []byte(`{"goal":"PRIVATE-CONTENT","scope":{"private":"PRIVATE-CONTENT"}}`), []byte(`{"text":"PRIVATE-CONTENT"}`), f.at)
	}
	exec(`UPDATE runtime_runs SET state='running' WHERE id=$1`, f.run2)
	exec(`INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, f.plan, coordinator, p.WorkspaceID, project.ID, project.BranchID, p.UserID, []byte(`{"goal":"PRIVATE-CONTENT"}`))
	exec(`INSERT INTO production_tasks(id,plan_id,local_id,run_id,generation,state,spec,frozen) VALUES($1,$2,'writer',$3,2,'failed',$4,$5)`, f.task, f.plan, f.run2, []byte(`{"roleId":"episode_writer","roleRevision":1,"recipe":"provider.text","goal":"PRIVATE-CONTENT"}`), []byte(`{"content":"PRIVATE-CONTENT"}`))
	for i, run := range []string{f.run1, f.run2} {
		ref := f.left
		if i == 1 {
			ref = f.right
		}
		at := f.at.Add(time.Duration(i) * time.Second)
		exec(`INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen,created_at) VALUES($1,$2,$3,1,$4,$5,$6)`, f.task, i+1, run, []byte(`{"roleId":"episode_writer","roleRevision":1,"recipe":"provider.text"}`), []byte(`{"content":"PRIVATE-CONTENT"}`), at)
		binding, _ := json.Marshal(map[string]any{"taskType": "episode.draft", "roleId": "episode_writer", "roleRevision": 1, "taskRevision": i + 1, "memberId": "writer-member", "definitionSourceDigest": Hash("same-input"), "creativeTeam": map[string]any{"definitionRef": ref, "memberName": "叶青", "definition": map[string]any{"professionalPrompt": "PRIVATE-CONTENT"}}, "manifest": map[string]any{"source": "PRIVATE-CONTENT"}})
		exec(`INSERT INTO drama_agent_task_bindings(task_id,generation,role_id,task_type,input_digest,binding) VALUES($1,$2,'episode_writer','episode.draft',$3,$4)`, f.task, i+1, Hash(fmt.Sprint("input-", i)), binding)
	}
	exec(`INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,report,contract_passed,source_revision) VALUES($1,$2,1,$3,'script_draft',$4,true,1)`, f.artifact, f.task, f.run1, []byte(`{"text":"PRIVATE-CONTENT"}`))
	op := "insight-op-" + domain.ID()
	exec(`INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'unknown_outcome',$3,$3,$3)`, op, f.run1, []byte(`{"text":"PRIVATE-CONTENT"}`))
	exec(`INSERT INTO runtime_budget(operation_id,run_id,token_limit,status,actual_input_tokens,actual_output_tokens) VALUES($1,$2,800,'reserved',17,3)`, op, f.run1)
	exec(`INSERT INTO billing_holds(id,workspace_id,operation_id,price_version,sku,reserved_credits,status) VALUES($1,$2,$3,'fixture-only','text',7,'held')`, domain.ID(), p.WorkspaceID, op)
	exec(`INSERT INTO drama_agent_tool_calls(task_id,generation,call_id,operation_id,model_attempt_operation_id,args_digest,input_digest,request,status,result,completed_at) VALUES($1,1,'read-1','drama.script.revision.read',$2,$3,$3,$4,'succeeded',$5,now())`, f.task, op, Hash("input"), []byte(`{"text":"PRIVATE-CONTENT"}`), []byte(`{"blocks":[{"text":"PRIVATE-CONTENT"}],"coverage":{"readReceiptId":"read-1","complete":true,"coveredIds":["one"],"omittedIds":[]}}`))
	exec(`INSERT INTO runtime_events(event_id,run_id,seq,event_type,payload,occurred_at) SELECT $1||'-'||n::text,$2,n,'fixture.observed',jsonb_build_object('text','PRIVATE-CONTENT'),$3 FROM generate_series(1,505)n`, domain.ID(), f.run1, f.at)
	return f
}
func (f creativeTeamInsightFixture) q() creativeteam.TraceQuery {
	return creativeteam.TraceQuery{ProjectID: f.project.ID, BranchID: f.project.BranchID, Limit: 50}
}
func (f creativeTeamInsightFixture) state(t *testing.T) string {
	t.Helper()
	var v string
	if err := f.s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM runtime_runs r),(SELECT count(*) FROM runtime_events),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM production_artifacts),(SELECT count(*) FROM drama_agent_findings),(SELECT count(*) FROM drama_agent_finding_reviews),(SELECT count(*) FROM drama_script_adoptions),(SELECT jsonb_agg(to_jsonb(h) ORDER BY id) FROM billing_holds h))::text`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCreativeTeamInsightsPGMetadataPaginationAndScope(t *testing.T) {
	f := newCreativeTeamInsightFixture(t)
	ctx := context.Background()
	before := f.state(t)
	q := f.q()
	list, err := f.s.CreativeTeamTraces(ctx, f.p, q)
	if err != nil || len(list.Traces) != 2 {
		t.Fatal(list, err)
	}
	if list.Traces[0].Generation != 2 || list.Traces[0].State != "running" || list.Traces[1].State != "succeeded" || list.Traces[1].Usage.HeldCredits != 7 || list.Traces[1].Usage.UnknownAttempts != 1 {
		t.Fatal("current task status or cost replaced original generation", list)
	}
	pageQuery := f.q()
	pageQuery.Limit = 1
	one, e := f.s.CreativeTeamTraces(ctx, f.p, pageQuery)
	if e != nil || len(one.Traces) != 1 || !one.Coverage.HasMore || one.Coverage.CompleteForQuery {
		t.Fatal("first bounded generation page", one, e)
	}
	pageQuery.Cursor = one.Coverage.NextCursor
	two, e := f.s.CreativeTeamTraces(ctx, f.p, pageQuery)
	if e != nil || len(two.Traces) != 1 || two.Coverage.HasMore || one.Traces[0].Generation == two.Traces[0].Generation {
		t.Fatal("generation cursor lost/duplicated history", two, e)
	}
	entries := map[string]bool{}
	reads := 0
	for page := 0; page < 20; page++ {
		detail, e := f.s.CreativeTeamTrace(ctx, f.p, q, f.task, 1)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(detail)
		if strings.Contains(string(raw), "PRIVATE-CONTENT") {
			t.Fatal("private payload leaked", string(raw))
		}
		for _, v := range detail.Entries {
			key := v.Kind + ":" + v.ID
			if entries[key] {
				t.Fatal("duplicate keyset entry", key)
			}
			entries[key] = true
			if v.Kind == "read" {
				reads++
				if v.Complete == nil || !*v.Complete || v.CoveredCount != 1 || v.ReadReceiptID != "read-1" {
					t.Fatal("real read metadata lost", v)
				}
			}
		}
		if !detail.Coverage.HasMore {
			if !detail.Coverage.CompleteForQuery {
				t.Fatal("last page incomplete")
			}
			break
		}
		if detail.Coverage.NextCursor == "" {
			t.Fatal("truncated without cursor")
		}
		q.Cursor = detail.Coverage.NextCursor
	}
	if len(entries) != 508 || reads != 1 {
		t.Fatal("old 500 event cap or missing entries", len(entries), reads)
	}
	other := Principal{UserID: domain.ID(), WorkspaceID: f.p.WorkspaceID, Role: "owner"}
	if _, err = f.s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'other','unused');`, other.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), other.WorkspaceID, other.UserID); err != nil {
		t.Fatal(err)
	}
	q = f.q()
	hidden, err := f.s.CreativeTeamTraces(ctx, other, q)
	if err != nil || len(hidden.Traces) != 0 {
		t.Fatal("developer/owner gained other author's runs", hidden, err)
	}
	if _, err = f.s.CreativeTeamTrace(ctx, other, q, f.task, 1); errorCode(err) != "not_found" {
		t.Fatal("private detail accessible", err)
	}
	q.BranchID = domain.ID()
	if _, err = f.s.CreativeTeamTraces(ctx, f.p, q); errorCode(err) != "not_found" {
		t.Fatal("unrelated branch accepted", err)
	}
	if f.state(t) != before {
		t.Fatal("read changed original production/run/fees")
	}
}

func TestCreativeTeamInsightsPGEvaluationReplayComparisonAndRevocation(t *testing.T) {
	f := newCreativeTeamInsightFixture(t)
	ctx := context.Background()
	before := f.state(t)
	zero := 0
	in := creativeteam.EvaluationRequest{CommandID: domain.ID(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TaskID: f.task, Generation: 1, DefinitionRef: f.left, ArtifactID: f.artifact, Score: &zero, Verdict: "needs_revision", Comment: "生成状态不代表动作表达合格"}
	var wg sync.WaitGroup
	receipts := make(chan creativeteam.EvaluationReceipt, 4)
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.s.RecordCreativeTeamEvaluation(ctx, f.p, in)
			receipts <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(receipts)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var first *creativeteam.EvaluationReceipt
	for v := range receipts {
		copy := v
		if first == nil {
			first = &copy
		} else if !reflect.DeepEqual(*first, v) {
			t.Fatal("same command produced different receipt")
		}
	}
	raw, err := f.s.CreativeTeamCommandReceipt(ctx, f.p, in.CommandID)
	if err != nil || !strings.Contains(string(raw), in.CommandID) {
		t.Fatal("lost response cannot recover original ID", string(raw), err)
	}
	changed := in
	changed.Comment = "different intent"
	if _, err = f.s.RecordCreativeTeamEvaluation(ctx, f.p, changed); errorCode(err) != "idempotency_conflict" {
		t.Fatal("same ID changed evaluation", err)
	}
	changed = in
	changed.CommandID = domain.ID()
	changed.DefinitionRef = f.right
	if _, err = f.s.RecordCreativeTeamEvaluation(ctx, f.p, changed); errorCode(err) != "invalid_argument" {
		t.Fatal("old task credited to new version", err)
	}
	changed = in
	changed.CommandID = domain.ID()
	changed.ArtifactID = domain.ID()
	if _, err = f.s.RecordCreativeTeamEvaluation(ctx, f.p, changed); errorCode(err) != "invalid_argument" {
		t.Fatal("foreign artifact accepted", err)
	}
	list, err := f.s.CreativeTeamEvaluations(ctx, f.p, f.q())
	if err != nil || len(list.Evaluations) != 1 || list.Evaluations[0].Score == nil || *list.Evaluations[0].Score != 0 {
		t.Fatal(list, err)
	}
	comparison, err := f.s.CreativeTeamComparison(ctx, f.p, creativeteam.ComparisonQuery{TraceQuery: f.q(), Kind: "definition", Key: "episode_writer", LeftRevision: 1, RightRevision: 2})
	if err != nil || comparison.Left.Evaluations != 1 || comparison.Left.ObservedGenerations != 1 || comparison.Right.ObservedGenerations != 1 || !comparison.SameObservedInputs || comparison.CausalComparisonAllowed {
		t.Fatal("configuration comparison inferred a winner or lost observation", comparison, err)
	}
	if f.state(t) != before {
		t.Fatal("human evaluation changed original Runtime/production/fees")
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.CreativeTeamTraces(ctx, f.p, f.q()); errorCode(err) != "forbidden" {
		t.Fatal("revoked reader retained traces", err)
	}
	if _, err = f.s.RecordCreativeTeamEvaluation(ctx, f.p, in); errorCode(err) != "forbidden" {
		t.Fatal("revoked author replayed write", err)
	}
	if _, err = f.s.CreativeTeamCommandReceipt(ctx, f.p, in.CommandID); errorCode(err) != "forbidden" {
		t.Fatal("revoked author retained receipt", err)
	}
}
