package harness

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func TestInterviewMethodPGConcurrentDraftCurrentAuthorityLifecycleAndInstall(t *testing.T) {
	v := newInterviewFixture(t, false)
	f, ctx := v.f, v.ctx
	interviewAdmit(t, v)
	interviewComplete(t, v)
	original := interviewCurrent(t, v)
	a, b := interviewAction(original, "save"), interviewAction(original, "save")
	first, second := v.proposal, v.proposal
	first.Cover.Title = "并发作者A"
	second.Cover.Title = "并发作者B"
	a.Origin = "model-candidate"
	a.Draft = &first
	b.Origin = "model-candidate"
	b.Draft = &second
	results := make([]data.InterviewMethodReceiptV1, 2)
	errors := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); results[0], errors[0] = f.s.InterviewMethodAction(ctx, f.p, f.project.ID, a) }()
	go func() { defer wg.Done(); results[1], errors[1] = f.s.InterviewMethodAction(ctx, f.p, f.project.ID, b) }()
	wg.Wait()
	applied, rejected := 0, 0
	var saved data.InterviewMethodReceiptV1
	for i, r := range results {
		if errors[i] != nil {
			t.Fatal(errors[i])
		}
		switch r.State {
		case "applied":
			applied++
			saved = r
		case "rejected":
			rejected++
			if r.Code != "interview_draft_changed" {
				t.Fatal(r)
			}
		default:
			t.Fatal(r)
		}
	}
	current := interviewCurrent(t, v)
	if applied != 1 || rejected != 1 || current.Revision != original.Revision+1 || current.DraftRevision != 1 || current.ReviewedActor != nil {
		t.Fatal("concurrent CAS lost or merged author draft", results, current)
	}
	interviewTestWire(t, "concurrent-draft-receipts", results)
	foreign := f.p
	foreign.UserID = domain.ID()
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash)VALUES($1,'另一合成作者','synthetic-never-login')`, foreign.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role)VALUES($1,$2,$3,'editor')`, domain.ID(), f.p.WorkspaceID, foreign.UserID); e != nil {
		t.Fatal(e)
	}
	before := interviewBusinessHashes(t, f)
	if _, e := f.s.InterviewMethodState(ctx, foreign, f.project.ID, v.input.BranchID, v.input.InvocationID); e == nil {
		t.Fatal("borrowed actor read private invocation")
	}
	if _, e := f.s.InterviewMethodReceipt(ctx, foreign, f.project.ID, v.input.BranchID, v.input.InvocationID, saved.MessageID); e == nil {
		t.Fatal("borrowed actor read original receipt")
	}
	if _, e := f.s.InterviewMethodAction(ctx, foreign, f.project.ID, *saved.Request); e == nil {
		t.Fatal("borrowed actor replayed original action")
	}
	badWorkspace := f.p
	badWorkspace.WorkspaceID = domain.ID()
	if _, e := f.s.InterviewMethodState(ctx, badWorkspace, f.project.ID, v.input.BranchID, v.input.InvocationID); e == nil {
		t.Fatal("cross workspace state exposed")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("foreign reads or writes caused side effects")
	}
	// Current SQL membership controls mutations even when the supplied session
	// still carries its former owner role; immutable receipt reads remain valid.
	if _, e := f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	before = interviewBusinessHashes(t, f)
	read, e := f.s.InterviewMethodReceipt(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, saved.MessageID)
	if e != nil || !reflect.DeepEqual(read, saved) {
		t.Fatal("downgrade discarded historical receipt", e)
	}
	mutate := interviewAction(current, "pause")
	if _, e = f.s.InterviewMethodAction(ctx, f.p, f.project.ID, mutate); e == nil {
		t.Fatal("stale owner session bypassed current viewer role")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("denied stale-role write caused side effects")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	before = interviewBusinessHashes(t, f)
	if _, e = f.s.InterviewMethodState(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID); e != nil {
		t.Fatal("archive discarded source history", e)
	}
	if _, e = f.s.InterviewMethodAction(ctx, f.p, f.project.ID, mutate); e == nil {
		t.Fatal("archived project mutated")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("archive guard caused side effects")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE projects SET status='active' WHERE id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	install := v.input.MethodSelection.InstallID
	preview, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.disable", install, domain.InterviewMethodRefV1, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: install, Kind: "install.disable", TargetRef: domain.InterviewMethodRefV1, ExpectedRevision: preview.ExpectedRevision, PreviewDigest: preview.Digest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	review := interviewAction(current, "review")
	review.ChecksDigest = current.ChecksDigest
	review.AcknowledgedCheckIDs = []string{}
	for _, check := range current.ReviewChecks {
		review.AcknowledgedCheckIDs = append(review.AcknowledgedCheckIDs, check.ID)
	}
	denied, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, review)
	if e != nil || denied.State != "rejected" || denied.Code != "interview_method_changed" {
		t.Fatal("disabled install admitted new work", e, denied)
	}
	// Cancellation remains available after a lost dependency and preserves draft.
	cancel := interviewAction(current, "cancel")
	stopped, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, cancel)
	if e != nil || stopped.State != "applied" || stopped.DraftDigest != current.DraftDigest {
		t.Fatal(e, stopped)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	before = interviewBusinessHashes(t, f)
	if _, e = f.s.InterviewMethodReceipt(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, saved.MessageID); e == nil {
		t.Fatal("revoked membership exposed original receipt")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("revoked receipt check changed business state")
	}
}

func TestInterviewMethodPGRejectsContradictoryOriginalAdoptionReceipts(t *testing.T) {
	v := newInterviewFixture(t, false)
	f, ctx := v.f, v.ctx
	interviewAdmit(t, v)
	interviewComplete(t, v)
	r := interviewSaveReview(t, v)
	action := interviewAction(r, "adopt")
	plan, e := f.s.PreviewInterviewMethodAdoption(ctx, f.p, f.project.ID, action)
	if e != nil {
		t.Fatal(e)
	}
	adopted, e := f.s.AdoptInterviewMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || adopted.State != "applied" {
		t.Fatal(e, adopted)
	}
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT receipt FROM interview_method_actions WHERE message_id=$1`, action.MessageID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	for name, patch := range map[string]struct {
		path  []string
		value string
	}{"replayed": {[]string{"result", "replayed"}, "true"}, "branch-revision": {[]string{"result", "revisions", v.input.BranchID}, "999"}, "borrowed-resource": {[]string{"result", "changes", "0", "after", "workspace_id"}, string(marshal(domain.ID()))}, "canonical-source": {[]string{"canonicalRequest"}, string(marshal("forged original request"))}} {
		t.Run(name, func(t *testing.T) {
			if _, e = f.s.Pool.Exec(ctx, `UPDATE interview_method_actions SET receipt=jsonb_set(receipt,$2::text[],$3::jsonb)WHERE message_id=$1`, action.MessageID, patch.path, patch.value); e != nil {
				t.Fatal(e)
			}
			before := interviewBusinessHashes(t, f)
			if _, e = f.s.InterviewMethodReceipt(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, action.MessageID); e == nil {
				t.Fatal("contradictory original receipt accepted")
			}
			if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
				t.Fatal("corrupt original receipt recovery wrote data")
			}
			if _, e = f.s.Pool.Exec(ctx, `UPDATE interview_method_actions SET receipt=$2 WHERE message_id=$1`, action.MessageID, raw); e != nil {
				t.Fatal(e)
			}
		})
	}
	original, e := f.s.CommandReceipt(ctx, f.p, f.project.ID, v.input.BranchID, adopted.Command.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	var c domain.Command
	if e = json.Unmarshal([]byte(original.CanonicalRequest), &c); e != nil {
		t.Fatal(e)
	}
	payload, e := domain.DecodeInterviewPayload(c.Payload)
	if e != nil {
		t.Fatal(e)
	}
	payload.Request.Proposal.Cover.Title = "借用篡改原文"
	c.Payload = marshal(payload)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE commands SET command_request_json=$2 WHERE id=$1`, c.CommandID, string(marshal(c))); e != nil {
		t.Fatal(e)
	}
	before := interviewBusinessHashes(t, f)
	if _, e = f.s.InterviewMethodReceipt(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, action.MessageID); e == nil {
		t.Fatal("altered original command accepted by method receipt")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("original command corruption read caused effects")
	}
	if v.calls.Load() != 1 {
		t.Fatal("corrupt receipt repeated provider")
	}
}
