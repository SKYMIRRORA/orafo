package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func creativeFixture(t *testing.T, n int) (*promptFixture, ProductionPlan) {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	f.svc.SetStoryOutlineReauthenticate(func(req *http.Request, edit bool) (string, string, error) {
		e := creativeAuthority(req.Context(), f.s.Pool, f.scope, f.p.UserID, edit)
		return f.p.WorkspaceID, f.p.UserID, e
	})
	ids := append([]string{}, f.scope.ObjectIDs...)
	for len(ids) < n {
		id := uuid.NewString()
		_, e := f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(domain.Row{"id": id, "type": "note", "title": "独立目标", "content": "保留"})})
		if e != nil {
			t.Fatal(e)
		}
		ids = append(ids, id)
	}
	f.scope.ObjectIDs = ids
	spec := ProductionSpec{Goal: "两项有限方向问题", MaxConcurrent: 4, Budget: Budget{MaxSteps: n, MaxOutputTokens: n * 512, MaxDurationSeconds: 600, MaxImages: 0}}
	for i, id := range ids {
		spec.Tasks = append(spec.Tasks, ProductionTaskSpec{LocalID: fmt.Sprintf("t%d", i), RoleID: "script_editor", RoleRevision: 1, Recipe: "provider.text", TargetObjectID: id, Goal: "生成一个方向试样", DependsOn: []string{}, RequiresReview: true, CreativeMatters: []string{"visual.palette"}, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 512, MaxDurationSeconds: 600}})
	}
	p, e := f.a.Repo.CreateProduction(ctx, uuid.NewString(), f.scope, spec)
	if e != nil {
		t.Fatal(e)
	}
	return f, p
}
func creativeCreateCommand(f *promptFixture, p ProductionPlan, t ProductionTask) CreativeCommandV1 {
	return CreativeCommandV1{SchemaVersion: 1, MessageID: uuid.NewString(), BranchID: f.scope.BranchID, RequestID: uuid.NewString(), Action: "create", Create: &CreativeCreateV1{PlanID: p.ID, ExpectedPlanRevision: p.Revision, TaskID: t.ID, ExpectedTaskRevision: t.Revision, Matter: "visual.palette", Question: "雨夜画格的有限配色？", Options: []CreativeOptionV1{{ID: uuid.NewString(), Label: "冷蓝", Description: "作者声明，尚无模型推荐", Value: "冷蓝 <A>& 保持文字\n第二行", EvidenceTakeIDs: []string{}}, {ID: uuid.NewString(), Label: "暖灰", Description: "作者声明", Value: "暖灰", EvidenceTakeIDs: []string{}}}, Profile: CreativeProfileV1{Mode: "human-required", DeciderID: f.p.UserID}}}
}
func creativeAction(f *promptFixture, p ProductionPlan, t ProductionTask, v CreativeRecordV1, action string) CreativeCommandV1 {
	return CreativeCommandV1{SchemaVersion: 1, MessageID: uuid.NewString(), BranchID: f.scope.BranchID, RequestID: v.ID, Action: action, ExpectedRevision: v.Revision, ExpectedPlanRevision: p.Revision, ExpectedTaskRevision: t.Revision, ExpectedProfileRevision: v.ProfileRevision}
}
func creativeOK(t *testing.T, f *promptFixture, c CreativeCommandV1) CreativeRecordV1 {
	t.Helper()
	r, e := f.a.Repo.ExecuteCreativeCommand(context.Background(), f.scope, c)
	if e != nil || r.State != "accepted" || r.Record == nil {
		t.Fatalf("%s: %+v %v", c.Action, r, e)
	}
	return *r.Record
}
func creativeWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_CREATIVE_WIRE_DIR")
	if dir == "" {
		return
	}
	dir = filepath.Join(dir, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestCreativeDecisionStrictContract(t *testing.T) {
	f := &promptFixture{scope: Scope{BranchID: uuid.NewString()}}
	f.p.UserID = uuid.NewString()
	c := creativeCreateCommand(f, ProductionPlan{ID: uuid.NewString(), Revision: 1}, ProductionTask{ID: uuid.NewString(), Revision: 1})
	raw := string(marshal(c))
	var parsed CreativeCommandV1
	if e := json.Unmarshal([]byte(raw), &parsed); e != nil {
		t.Fatal(e)
	}
	cases := map[string]string{"duplicate": strings.Replace(raw, `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), "unknown": strings.Replace(raw, `"create":{`, `"unexpected":true,"create":{`, 1), "null": strings.Replace(raw, `"question":"雨夜画格的有限配色？"`, `"question":null`, 1), "missing-selector": strings.Replace(raw, `,"selector":null`, "", 1), "invalid-matter": strings.Replace(raw, "visual.palette", "permissions.grant", 1), "wrong-selector": strings.Replace(raw, `"selector":null`, `"selector":{"kind":"provider","optionId":"`+c.Create.Options[0].ID+`","optionSetDigest":"x"}`, 1)}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			var out CreativeCommandV1
			if json.Unmarshal([]byte(b), &out) == nil {
				t.Fatal("invalid accepted")
			}
		})
	}
	c.Create.Profile.Mode = "autonomous"
	c.Create.Profile.Selector = &CreativeSelectorV1{Kind: "declared-default", OptionSetDigest: imageHash(marshal(c.Create.Options)), OptionID: c.Create.Options[0].ID}
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	c.Create.Profile.Selector.OptionSetDigest = strings.Repeat("0", 64)
	if c.validate() == nil {
		t.Fatal("wrong options digest")
	}
}

func TestCreativeDecisionPGIndependentQuestionsCanonicalAndConcurrentAnswer(t *testing.T) {
	f, p := creativeFixture(t, 2)
	ctx := context.Background()
	before, _ := f.a.Repo.Get(ctx, p.Tasks[0].RunID)
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("undeclared question dispatched", tick, e)
	}
	c1, c2 := creativeCreateCommand(f, p, p.Tasks[0]), creativeCreateCommand(f, p, p.Tasks[1])
	v1 := creativeOK(t, f, c1)
	v2 := creativeOK(t, f, c2)
	now, e := f.a.Repo.Production(ctx, p.ID)
	if e != nil || now.Revision != p.Revision || now.Tasks[0].Revision != p.Tasks[0].Revision || now.Tasks[1].Revision != p.Tasks[1].Revision {
		t.Fatal("question changed plan/task", e)
	}
	read, e := f.a.Repo.CreativeDecision(ctx, f.scope, v1.ID)
	if e != nil || read.EffectiveState != "pending" || read.Revision != 1 {
		t.Fatal("second invalidated first", read, e)
	}
	choose := creativeAction(f, p, p.Tasks[0], v1, "choose")
	choose.OptionID = v1.Options[0].ID
	choose.Reason = "人工确认 <>&\n保留原字"
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, choose)
			if e == nil && v.State != "accepted" {
				e = fmt.Errorf("not accepted")
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	receipt, e := f.a.Repo.CreativeReceipt(ctx, f.scope, choose.MessageID)
	if e != nil || receipt.State != "accepted" || receipt.RequestHash == nil || imageHash([]byte(*receipt.CanonicalRequest)) != *receipt.RequestHash {
		t.Fatal(receipt, e)
	}
	if !strings.Contains(*receipt.CanonicalRequest, `\u003c`) {
		t.Fatal("not original Go canonical")
	}
	changed := choose
	changed.Reason = "changed"
	if _, e = f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, changed); e == nil {
		t.Fatal("identity changed")
	}
	var count int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_decision_receipts WHERE message_id=$1`, choose.MessageID).Scan(&count)
	if count != 1 {
		t.Fatal(count)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].TaskID != p.Tasks[0].ID {
		t.Fatal("U2 incorrectly dispatched", tick, e)
	}
	after, _ := f.a.Repo.Get(ctx, p.Tasks[0].RunID)
	if !reflect.DeepEqual(before.Scope, after.Scope) || before.Budget != after.Budget || before.Goal != after.Goal {
		t.Fatal("choice granted production authority or mutated goal")
	}
	second, _ := f.a.Repo.CreativeDecision(ctx, f.scope, v2.ID)
	if second.State != "pending" || second.Revision != 1 {
		t.Fatal("U2 modified")
	}
	creativeWire(t, "create", c1)
	creativeWire(t, "options-canonical-golden", map[string]any{"options": c1.Create.Options, "canonicalOptions": string(marshal(c1.Create.Options)), "optionSetDigest": v1.OptionSetDigest})
	creativeWire(t, "answer", choose)
	creativeWire(t, "accepted-receipt", receipt)
	creativeWire(t, "second-unchanged", second)
}

func TestCreativeDecisionPGImageUsesOriginalDirectionWithoutExtraAuthorization(t *testing.T) {
	f, _ := creativeFixture(t, 1)
	ctx := context.Background()
	id := uuid.NewString()
	if _, e := f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(domain.Row{"id": id, "type": "image", "title": "画面目标", "content": ""})}); e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int32
	var prompt atomic.Value
	var picture bytes.Buffer
	if e := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 8, 8))); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		prompt.Store(body["prompt"])
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(picture.Bytes())}}})
	}))
	defer server.Close()
	f.a.Gateway.Image = gateway.Channel{Endpoint: server.URL + "/generations", Model: "synthetic-image", APIKey: "test-only", AllowHTTP: true}
	f.a.Gateway.Client = server.Client()
	f.scope.ObjectIDs = []string{id}
	b := Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 128, MaxDurationSeconds: 120}
	p, e := f.a.Repo.CreateProduction(ctx, uuid.NewString(), f.scope, ProductionSpec{Goal: "确认方向后制作单图", MaxConcurrent: 1, Budget: b, Tasks: []ProductionTaskSpec{{LocalID: "picture", RoleID: "media_producer", RoleRevision: 1, Recipe: "provider.image", TargetObjectID: id, Goal: "有限画面方向", RequiresReview: true, Budget: b, CreativeMatters: []string{"visual.palette"}}}})
	if e != nil {
		t.Fatal(e)
	}
	task := p.Tasks[0]
	v := creativeOK(t, f, creativeCreateCommand(f, p, task))
	c := creativeAction(f, p, task, v, "choose")
	c.OptionID = v.Options[0].ID
	creativeOK(t, f, c)
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID}); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Transition(ctx, task.RunID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || result.Outcome != "completed" || calls.Load() != 1 {
		t.Fatal(result, e, calls.Load())
	}
	actual, _ := prompt.Load().(string)
	if !strings.Contains(actual, "冷蓝 <A>& 保持文字") {
		t.Fatal("image adapter omitted actual decision")
	}
	stored, e := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if e != nil || len(stored.Render.CreativeDecisions) != 1 || len(stored.Request.Tools) != 0 || stored.Request.Count != 1 {
		t.Fatal(stored, e)
	}
	var selected, images int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM takes WHERE entity_id=$1 AND selected),(SELECT COALESCE(sum(images),0) FROM runtime_budget WHERE run_id=$2)`, id, run.ID).Scan(&selected, &images); e != nil || selected != 0 || images != 1 {
		t.Fatal(selected, images, e)
	}
	current, e := f.a.Repo.Get(ctx, run.ID)
	if e != nil || current.Budget != b || !reflect.DeepEqual(current.Scope, run.Scope) {
		t.Fatal("profile widened original authorization", e)
	}
}

func TestCreativeDecisionPGActionsReadonlyInvalidationAndSourceFence(t *testing.T) {
	f, p := creativeFixture(t, 1)
	ctx := context.Background()
	task := p.Tasks[0]
	v := creativeOK(t, f, creativeCreateCommand(f, p, task))
	c := creativeAction(f, p, task, v, "cancel")
	c.Reason = "明确作废此次讨论"
	v = creativeOK(t, f, c)
	stopped, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID})
	if e != nil || len(stopped.Dispatch) != 0 {
		t.Fatal("cancel bypassed declared matter", stopped, e)
	}
	c = creativeAction(f, p, task, v, "reopen")
	c.Reason = "明确重开原候选集"
	v = creativeOK(t, f, c)
	c = creativeAction(f, p, task, v, "reject-options")
	c.Rejections = []CreativeRejectionV1{{v.Options[0].ID, "不符这镜", "重新核对参考后"}}
	v = creativeOK(t, f, c)
	c = creativeAction(f, p, task, v, "configure")
	profile := CreativeProfileV1{Mode: "autonomous", DeciderID: f.p.UserID, Selector: &CreativeSelectorV1{Kind: "declared-default", OptionID: v.Options[0].ID, OptionSetDigest: v.OptionSetDigest}}
	c.Profile = &profile
	c.Reason = "委托默认"
	rejected, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, c)
	if e != nil || rejected.State != "rejected" || rejected.Code != "DECISION_OPTION_UNAVAILABLE" {
		t.Fatal(rejected, e)
	}
	c = creativeAction(f, p, task, v, "defer")
	c.Reason = "稍后"
	v = creativeOK(t, f, c)
	if v.State != "deferred" {
		t.Fatal(v)
	}
	c = creativeAction(f, p, task, v, "reopen")
	c.Reason = "明确重新讨论所有原项"
	v = creativeOK(t, f, c)
	if len(v.Rejections) != 0 {
		t.Fatal(v)
	}
	c = creativeAction(f, p, task, v, "configure")
	c.Profile = &profile
	c.Reason = "确认默认"
	v = creativeOK(t, f, c)
	if v.State != "resolved" || v.ResolutionKind != "declared-default" {
		t.Fatal(v)
	}
	var saved []byte
	f.s.Pool.QueryRow(ctx, `SELECT data FROM creative_decision_requests WHERE id=$1`, v.ID).Scan(&saved)
	_, e = f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "constraint.set", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{task.Spec.TargetObjectID}}, Payload: marshal(domain.Row{"id": uuid.NewString(), "entityId": task.Spec.TargetObjectID, "field": "content", "reason": "必须保留", "enabled": true})})
	if e != nil {
		t.Fatal(e)
	}
	current, e := f.a.Repo.CreativeDecision(ctx, f.scope, v.ID)
	if e != nil || current.EffectiveState != "invalidated" || current.InvalidationCode != "DECISION_SOURCE_CHANGED" {
		t.Fatal(current, e)
	}
	var savedAfter []byte
	f.s.Pool.QueryRow(ctx, `SELECT data FROM creative_decision_requests WHERE id=$1`, v.ID).Scan(&savedAfter)
	if !bytes.Equal(saved, savedAfter) {
		t.Fatal("GET mutated original")
	}
	c = creativeAction(f, p, task, v, "reopen")
	c.Reason = "旧GET不能授权新写"
	r, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, c)
	if e != nil || r.State != "rejected" || r.Code != current.InvalidationCode {
		t.Fatal(r, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("source fence bypass", tick, e)
	}
	creativeWire(t, "invalidated-current", current)
	creativeWire(t, "durable-rejected", r)
}

func TestCreativeDecisionHTTPActualLostReplyReceiptAndProjection(t *testing.T) {
	f, p := creativeFixture(t, 1)
	ctx := context.Background()
	c := creativeCreateCommand(f, p, p.Tasks[0])
	var posts atomic.Int32
	base := "/projects/" + f.project.ID
	handler := f.svc.Handler()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "creative-decision-commands") {
			posts.Add(1)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			if rec.Code != 200 {
				t.Errorf("commit failed: %d %s", rec.Code, rec.Body.String())
			}
			var value any
			json.Unmarshal(rec.Body.Bytes(), &value)
			creativeWire(t, "post-before-loss", value)
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	_, e := server.Client().Post(server.URL+base+"/creative-decision-commands", "application/json", bytes.NewReader(marshal(c)))
	if e == nil {
		t.Fatal("expected transport loss")
	}
	req, _ := http.NewRequest("GET", server.URL+base+"/creative-decision-receipts/"+c.MessageID+"?branchId="+f.scope.BranchID, nil)
	response, e := server.Client().Do(req)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := io.ReadAll(response.Body)
	response.Body.Close()
	var receipt CreativeReceiptV1
	if e = json.Unmarshal(b, &receipt); e != nil || response.StatusCode != 200 || receipt.State != "accepted" || posts.Load() != 1 {
		t.Fatal(response.StatusCode, string(b), e)
	}
	creativeWire(t, "get-after-loss", receipt)
	missing, e := f.a.Repo.CreativeReceipt(ctx, f.scope, uuid.NewString())
	if e != nil || missing.State != "not_found" || missing.Command != nil {
		t.Fatal(missing, e)
	}
	creativeWire(t, "not-found", missing)
	list, e := f.a.Repo.CreativeDecisions(ctx, f.scope, "", 1)
	if e != nil || len(list.Items) != 1 {
		t.Fatal(list, e)
	}
	creativeWire(t, "list", list)
	_, e = f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "constraint.set", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: f.scope.ObjectIDs}, Payload: marshal(domain.Row{"id": uuid.NewString(), "entityId": f.scope.ObjectIDs[0], "field": "content", "reason": "原领域保护", "enabled": true})})
	if e != nil {
		t.Fatal(e)
	}
	sources, e := f.a.Repo.CreativeDecisionSources(ctx, f.scope, 0, 50)
	if e != nil || len(sources.Items) != 1 || sources.Items[0].CanonicalAvailability != "legacy_unverifiable" || sources.Items[0].Type != "constraint.set" {
		t.Fatal(sources, e)
	}
	creativeWire(t, "actual-source-projection", sources)
	if _, e = f.s.Pool.Exec(ctx, `ALTER TABLE creative_decision_receipts RENAME TO creative_receipts_unavailable`); e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRecorder()
	handler.ServeHTTP(r, httptest.NewRequest("GET", base+"/creative-decision-receipts/"+c.MessageID+"?branchId="+f.scope.BranchID, nil))
	if r.Code != 503 {
		t.Fatal("database failure fabricated not_found", r.Code, r.Body.String())
	}
}

func TestCreativeDecisionPGActualProviderAndAttemptTamperFence(t *testing.T) {
	f, p := creativeFixture(t, 1)
	ctx := context.Background()
	task := p.Tasks[0]
	v := creativeOK(t, f, creativeCreateCommand(f, p, task))
	c := creativeAction(f, p, task, v, "choose")
	c.OptionID = v.Options[0].ID
	v = creativeOK(t, f, c)
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.Repo.Transition(ctx, task.RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Get(ctx, task.RunID)
	if e != nil {
		t.Fatal(e)
	}
	render, e := Compile(run.Prompt, run.Goal, nil, 24000)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.a.Repo.appendCreativeDecisionContext(ctx, run, &render); e != nil {
		t.Fatal(e)
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
	attempt := Attempt{RunID: run.ID, OperationID: op, Step: 1, Status: "dispatching", Render: render, Request: gateway.Request{OperationID: op, Modality: "text", Messages: render.Messages, Count: 1, MaxOutputTokens: 512}}
	for _, kind := range []string{"missing-pin", "changed-value", "changed-request"} {
		t.Run(kind, func(t *testing.T) {
			var a Attempt
			json.Unmarshal(marshal(attempt), &a)
			switch kind {
			case "missing-pin":
				a.Render.CreativeDecisions = nil
			case "changed-value":
				a.Render.CreativeDecisions[0].Content = "伪造"
			case "changed-request":
				a.Request.Messages[len(a.Request.Messages)-1].Content = "删去方向"
			}
			owned, e := f.a.Repo.PrepareAttempt(ctx, run, a)
			if e == nil || owned || !strings.Contains(e.Error(), "DECISION_CONTEXT_INVALID") {
				t.Fatal(owned, e)
			}
		})
	}
	var n int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_decision_consumptions`).Scan(&n)
	if n != 0 || f.calls.Load() != 0 {
		t.Fatal("negative guard consumed", n, f.calls.Load())
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || result.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal(result, e, f.calls.Load())
	}
	again, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || again.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal("replayed provider", again, e)
	}
	stored, e := f.a.Repo.Attempt(ctx, op)
	if e != nil || len(stored.Render.CreativeDecisions) != 1 || stored.Render.CreativeDecisions[0].OptionID != c.OptionID {
		t.Fatal(stored, e)
	}
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_decision_consumptions WHERE operation_id=$1`, op).Scan(&n)
	if n != 1 {
		t.Fatal(n)
	}
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1 AND selected`, task.Spec.TargetObjectID).Scan(&n)
	if n != 0 {
		t.Fatal("choice adopted generated take")
	}
	c = creativeAction(f, p, task, v, "reopen")
	c.Reason = "不能追改已派发"
	r, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, c)
	if e != nil || r.State != "rejected" || r.Code != "DECISION_ALREADY_DISPATCHED" {
		t.Fatal(r, e)
	}
	creativeWire(t, "actual-attempt-render", stored.Render)
}
