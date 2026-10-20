package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"orafo/internal/gateway"
	"strings"
	"testing"
)

func manualInvocationInput(t *testing.T, f *promptFixture, id, taskID, kind string) SkillInvocationInputV1 {
	t.Helper()
	p, e := f.a.Repo.Production(context.Background(), id)
	if e != nil {
		t.Fatal(e)
	}
	for _, task := range p.Tasks {
		if task.ID == taskID {
			return SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: id, Kind: kind, StageID: task.Spec.LocalID, TaskID: task.ID, RunID: task.RunID, Generation: task.Generation, ExpectedPlanRevision: p.Revision, ExpectedTaskRevision: task.Revision}
		}
	}
	t.Fatal("missing task")
	return SkillInvocationInputV1{}
}
func manualTextTake(t *testing.T, f *promptFixture, runID, body string) string {
	t.Helper()
	run, e := f.a.Repo.Get(context.Background(), runID)
	if e != nil {
		t.Fatal(e)
	}
	ref, e := f.a.Sink(context.Background(), run, "manual-text-"+uuid.NewString(), gateway.Artifact{Name: "作者修改.txt", MIME: "text/plain", Data: []byte(body)})
	if e != nil {
		t.Fatal(e)
	}
	return ref
}
func TestInvocationManualTextActualBytesHTTPAndGate(t *testing.T) {
	f, in, task := invocationDelivered(t)
	ctx := context.Background()
	before, _ := f.a.Repo.Production(ctx, in.InvocationID)
	takeover := manualInvocationInput(t, f, in.InvocationID, task.ID, "takeover")
	prefix := "/projects/" + f.project.ID + "/branches/" + in.BranchID + "/skill-invocations/" + in.InvocationID + "/inputs"
	post := f.http(http.MethodPost, prefix, takeover)
	if post.Code != 202 {
		t.Fatal(post.Code, post.Body.String())
	}
	// Discard POST, recover only the original GET; do not infer completion from received.
	get := f.http(http.MethodGet, prefix+"/"+takeover.MessageID, nil)
	if get.Code != 200 {
		t.Fatal(get.Code, get.Body.String())
	}
	var receipt SkillInvocationInputReceiptV1
	if e := json.Unmarshal(get.Body.Bytes(), &receipt); e != nil || receipt.State != "received" {
		t.Fatal(receipt, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal(tick, e)
	}
	owned, e := f.a.Repo.ProductionTask(ctx, task.ID)
	if e != nil || owned.State != "human_owned" || owned.AssigneeID != f.p.UserID {
		t.Fatal(owned, e)
	}
	ref := manualTextTake(t, f, task.RunID, "雨刚停。\n只有作者明确写出的苔藓与少量落叶。")
	ret := manualInvocationInput(t, f, in.InvocationID, task.ID, "return")
	ret.Ref = ref
	ret.ExpectedObjectRevision = 1
	ret.Text = "删除模型擅自添加的季节"
	post = f.http(http.MethodPost, prefix, ret)
	if post.Code != 202 {
		t.Fatal(post.Code, post.Body.String())
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("human return must wait for review", tick, e)
	}
	after, e := f.a.Repo.Production(ctx, in.InvocationID)
	if e != nil || len(after.Artifacts) != len(before.Artifacts)+1 {
		t.Fatal(after, e)
	}
	returned, e := f.a.Repo.ProductionTask(ctx, task.ID)
	if e != nil || returned.State != "delivered" || returned.Generation != 2 || returned.RunID == task.RunID {
		t.Fatal(returned, e)
	}
	for _, a := range after.Artifacts {
		if a.Generation == 1 && a.TaskID == task.ID && string(marshal(a)) != string(marshal(before.Artifacts[0])) {
			t.Fatal("old artifact changed")
		}
		if a.Generation == 2 && a.TaskID == task.ID {
			for _, check := range []string{"actual_asset_bytes_sha256", "nonempty_utf8_text", "single_stage_candidate"} {
				if !strings.Contains(string(marshal(a.Checks)), check) {
					t.Fatal(a)
				}
			}
		}
	}
	got, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, ret.MessageID)
	if e != nil || got.State != "applied" || got.Request.Ref != ref {
		t.Fatal(got, e)
	}
	if _, e = f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, ret); e != nil {
		t.Fatal("same ID receipt recovery", e)
	}
	if f.calls.Load() != 1 {
		t.Fatal("manual path called model", f.calls.Load())
	}
	var n int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE selected`).Scan(&n)
	if n != 0 {
		t.Fatal("auto adoption")
	}
	invocationAccept(t, f, in.InvocationID, "outline")
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal("review did not unlock image", tick, e)
	}
	late := manualInvocationInput(t, f, in.InvocationID, task.ID, "takeover")
	if _, e = f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, late); e == nil {
		t.Fatal("accepted upstream changed")
	}
	writeInvocationWire(t, "input-manual-takeover", takeover)
	writeInvocationWire(t, "input-manual-return", ret)
	writeInvocationWire(t, "input-manual-applied", got)
}
func TestInvocationManualTextRejectsInvalidBytesAndUnknown(t *testing.T) {
	for _, bad := range []string{"unknown", "wrong-object", "corrupt-bytes", "revoked"} {
		t.Run(bad, func(t *testing.T) {
			f, in, task := invocationDelivered(t)
			ctx := context.Background()
			takeover := manualInvocationInput(t, f, in.InvocationID, task.ID, "takeover")
			if bad == "unknown" {
				if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status='unknown_outcome' WHERE run_id=$1`, task.RunID); e != nil {
					t.Fatal(e)
				}
				if _, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, takeover); e == nil {
					t.Fatal("unknown takeover")
				}
				return
			}
			if _, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, takeover); e != nil {
				t.Fatal(e)
			}
			if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID}); e != nil {
				t.Fatal(e)
			}
			ref := manualTextTake(t, f, task.RunID, "作者原文")
			ret := manualInvocationInput(t, f, in.InvocationID, task.ID, "return")
			ret.Ref = ref
			ret.ExpectedObjectRevision = 1
			if bad == "wrong-object" {
				if _, e := f.s.Pool.Exec(ctx, `UPDATE takes SET entity_id=$2 WHERE id::text=$1`, strings.TrimPrefix(ref, "take:"), in.Targets["picture"].ObjectID); e != nil {
					t.Fatal(e)
				}
			}
			if bad == "revoked" {
				if _, e := f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
					t.Fatal(e)
				}
			}
			_, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, ret)
			if bad != "corrupt-bytes" {
				if e == nil {
					t.Fatal("invalid return admitted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			f.a.LoadAsset = func(context.Context, Scope, string) ([]byte, error) { return []byte("被替换的字节"), nil }
			if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID}); e != nil {
				t.Fatal(e)
			}
			got, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, ret.MessageID)
			if e != nil || got.State != "rejected" {
				t.Fatal(got, e)
			}
			p, _ := f.a.Repo.Production(ctx, in.InvocationID)
			if len(p.Artifacts) != 1 {
				t.Fatal("corrupt manual candidate delivered")
			}
		})
	}
}
func TestInvocationManualTextDoesNotSpendProviderRedoBudget(t *testing.T) {
	f, in, task := invocationDelivered(t)
	ctx := context.Background()
	takeover := manualInvocationInput(t, f, in.InvocationID, task.ID, "takeover")
	if _, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, takeover); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID}); e != nil {
		t.Fatal(e)
	}
	ret := manualInvocationInput(t, f, in.InvocationID, task.ID, "return")
	ret.Ref = manualTextTake(t, f, task.RunID, "人工文稿不消耗生成次数")
	ret.ExpectedObjectRevision = 1
	if _, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, ret); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID}); e != nil {
		t.Fatal(e)
	}
	redo := manualInvocationInput(t, f, in.InvocationID, task.ID, "redo")
	redo.Text = "作者明确另做一次"
	redo.ExpectedObjectRevision = 1
	if _, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, redo); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	r, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, redo.MessageID)
	if e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	if f.calls.Load() != 1 {
		t.Fatal("manual path used provider")
	}
}
