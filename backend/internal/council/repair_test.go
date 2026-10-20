package council

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"strings"
	"testing"
	"time"
)

type repairTestRunner struct {
	store      *fakeStore
	calls      map[string]int
	cancel     context.CancelFunc
	allInvalid bool
	pending    harness.State
}

func (f *repairTestRunner) EnsureCouncilTurn(_ context.Context, _ harness.Scope, _ string, id, _ string, _ string, _ string, _ int) (harness.Run, error) {
	f.calls[id]++
	phase := ""
	for _, d := range f.store.report.Discussion {
		if d.RunID == id {
			phase = d.Phase
		}
	}
	text := "原始独立意见"
	state := harness.Succeeded
	if phase == "synthesis" || repairIndex(phase) > 0 {
		if f.cancel != nil {
			f.cancel()
		}
		text = `{"summary":"未转义"引号"","findings":[],"actions":[],"dissent":[]}`
		if phase == repairPhase(2) && !f.allInvalid {
			text = `{"summary":"保留范围与真实异议，仍待所有者审阅","findings":[],"actions":[],"dissent":["先验证证据，不全面暂停开发"]}`
		}
		if f.pending != "" && repairIndex(phase) > 0 {
			state = f.pending
			text = ""
		}
	}
	return harness.Run{ID: id, State: state, Result: gateway.Result{Text: text}}, nil
}

func failedOriginalReport() data.CouncilReport {
	r := fixtureReport()
	r.Engine = "ai"
	r.State = "failed"
	r.Day, _ = data.CouncilDay(r.Config, time.Now())
	r.DevelopmentCaptured = true
	for _, t := range turns() {
		text := "完整原意见，不把未观察误写成未实现"
		if t.Phase == "synthesis" {
			text = `{"summary":"验收"证据"闭环","findings":[],"actions":[],"dissent":[]}`
		}
		r.Discussion = append(r.Discussion, data.CouncilDiscussion{AgentID: t.AgentID, Phase: t.Phase, RunID: turnID(r.ID, t), State: "succeeded", Text: text})
	}
	return r
}

func TestBudgetedSynthesisRepairsPreserveOriginalFourteenAndAbsoluteLimit(t *testing.T) {
	for _, allInvalid := range []bool{false, true} {
		r := fixtureReport()
		r.Config.MaxModelCalls = 16
		store := &fakeStore{report: r}
		runner := &repairTestRunner{store: store, calls: map[string]int{}, allInvalid: allInvalid}
		svc := Service{Store: store, Runner: runner}
		var original []byte
		for step := 0; step < 3; step++ {
			ctx, cancel := context.WithCancel(context.Background())
			runner.cancel = cancel
			svc.work(ctx, data.Principal{}, store.report)
			cancel()
			if step == 0 {
				original, _ = json.Marshal(store.report.Discussion[:14])
			}
		}
		want := "succeeded"
		if allInvalid {
			want = "failed"
		}
		if store.report.State != want || len(runner.calls) != 16 || len(store.report.Discussion) != 16 || len(store.report.ValidationErrors) < 2 {
			t.Fatal(store.report.State, len(runner.calls), len(store.report.Discussion), store.report.ValidationErrors)
		}
		now, _ := json.Marshal(store.report.Discussion[:14])
		if string(original) != string(now) || store.report.Config.MaxModelCalls != 16 {
			t.Fatal("original discussion or budget was overwritten")
		}
		for _, n := range runner.calls {
			if n != 1 {
				t.Fatal("replayed original call")
			}
		}
		if len(store.report.ValidationErrors) == 3 && repairCount(store.report) != 2 {
			t.Fatal("repair limit escaped")
		}
	}
	r := fixtureReport()
	r.Config.MaxModelCalls = 14
	store := &fakeStore{report: r}
	runner := &repairTestRunner{store: store, calls: map[string]int{}}
	svc := Service{Store: store, Runner: runner}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel = cancel
	svc.work(ctx, data.Principal{}, r)
	cancel()
	if store.report.State != "failed" || len(runner.calls) != 14 || repairCount(store.report) != 0 {
		t.Fatal("old fourteen-call budget silently expanded")
	}
}

func TestUnknownRepairRestartsSameRunWithoutAdmittingSecond(t *testing.T) {
	for _, state := range []harness.State{harness.WaitingExternal, harness.Paused, harness.Interrupted, harness.Queued, harness.Running} {
		t.Run(string(state), func(t *testing.T) {
			r := failedOriginalReport()
			r.Config.MaxModelCalls = 16
			r.State = "running"
			r.ValidationErrors = []data.CouncilValidationError{{RunID: r.Discussion[13].RunID, Phase: "synthesis", Code: "invalid_synthesis", Message: "offset=21"}}
			store := &fakeStore{report: r}
			runner := &repairTestRunner{store: store, calls: map[string]int{}, pending: state}
			svc := Service{Store: store, Runner: runner}
			for i := 0; i < 2; i++ {
				ctx, cancel := context.WithCancel(context.Background())
				runner.cancel = cancel
				svc.work(ctx, data.Principal{}, store.report)
				cancel()
			}
			if len(runner.calls) != 1 || repairCount(store.report) != 1 || store.report.State != "running" || len(store.report.ValidationErrors) != 1 {
				t.Fatal("unknown repair triggered replacement", runner.calls, store.report)
			}
			for _, n := range runner.calls {
				if n != 2 {
					t.Fatal("did not inspect same original repair")
				}
			}
		})
	}
}

func TestRepairEligibilityAndCompleteFrozenReviewMaterial(t *testing.T) {
	r := failedOriginalReport()
	r.Config.MaxModelCalls = 14
	cfg := r.Config
	cfg.MaxModelCalls = 16
	svc := Service{}
	if s := svc.RepairEligibility(r, cfg); !s.Allowed || s.Remaining != 2 || !s.RequiresBudgetApproval {
		t.Fatal(s)
	}
	cfg.MaxModelCalls = 14
	if s := svc.RepairEligibility(r, cfg); s.Reason != "budget_required" {
		t.Fatal(s)
	}
	cfg.MaxModelCalls = 16
	cfg.AIEnabled = false
	if s := svc.RepairEligibility(r, cfg); s.Reason != "ai_disabled" {
		t.Fatal(s)
	}
	cfg.AIEnabled = true
	r.Discussion[0].State = "waiting_external"
	if s := svc.RepairEligibility(r, cfg); s.Reason != "original_incomplete" {
		t.Fatal(s)
	}
	r.Discussion[0].State = "succeeded"
	r.RepairAuthorization = &data.CouncilRepairAuthorization{MaxRepairs: 2, MaxOutputTokens: 4000, ReviewNotes: []string{"独立评议不是原事实；保留market撤回和empathy反对无证全面暂停的真实记录"}}
	r.ValidationErrors = []data.CouncilValidationError{{RunID: r.Discussion[13].RunID, Phase: "synthesis", Code: "invalid_synthesis", Message: "offset=21"}}
	policy, material, _, e := repairPrompt(r, turn{"moderator", repairPhase(1)})
	if e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{"不能推断项目未做或未实现", "随机盲猜", "不能输出无效JSON", "health.gaps、signals", "ASCII双引号必须转义"} {
		if !strings.Contains(policy, text) {
			t.Fatal("missing semantic/JSON guard", text)
		}
	}
	var input struct {
		Opinions []data.CouncilDiscussion `json:"originalOpinions"`
		Invalid  []data.CouncilDiscussion `json:"invalidDrafts"`
		Notes    []string                 `json:"ownerReviewNotes"`
	}
	if e = json.Unmarshal([]byte(material), &input); e != nil || len(input.Opinions) != 13 || len(input.Invalid) != 1 || input.Invalid[0].Text != r.Discussion[13].Text || input.Notes[0] != r.RepairAuthorization.ReviewNotes[0] {
		t.Fatal(input, e)
	}
	copy := r
	if e = publish(&copy, r.Discussion[13].Text); e == nil || !strings.Contains(e.Error(), "offset=") {
		t.Fatal("exact strict error missing", e)
	}
}

func TestOwnerSemanticReviewUsesOnlyRemainingAuthorizedRepair(t *testing.T) {
	r := failedOriginalReport()
	r.Config.MaxModelCalls = 14
	r.RepairAuthorization = &data.CouncilRepairAuthorization{RequestID: turnID(r.ID, turn{"owner", "authorization"}), MaxRepairs: 2, MaxOutputTokens: 4000, ReviewNotes: []string{"原授权评议不可覆盖"}}
	first := data.CouncilDiscussion{AgentID: "moderator", Phase: repairPhase(1), RunID: turnID(r.ID, turn{"moderator", repairPhase(1)}), State: "succeeded", Text: `{"summary":"合法JSON但语义错误","findings":[],"actions":[],"dissent":[]}`}
	r.Discussion = append(r.Discussion, first)
	r.State = "succeeded"
	r.Actions = []data.CouncilAction{{Status: "proposed", Revision: 1, Verification: "有验收说明仍未处置"}}
	r.ValidationErrors = []data.CouncilValidationError{{RunID: r.Discussion[13].RunID, Phase: "synthesis", Code: "invalid_synthesis", Message: "offset=21"}}
	svc := Service{}
	if status := svc.RepairEligibility(r, r.Config); !status.Allowed || status.Reason != "semantic_review_ready" || status.Remaining != 1 || status.RequiresBudgetApproval {
		t.Fatal(status)
	}
	r.Actions[0].Revision = 3
	if status := svc.RepairEligibility(r, r.Config); status.Reason != "actions_disposed" || status.Allowed {
		t.Fatal("restored proposed action erased disposition history", status)
	}
	r.Actions[0].Revision = 1
	r.ValidationErrors = append(r.ValidationErrors, data.CouncilValidationError{RunID: first.RunID, Phase: first.Phase, Code: "owner_review_rejected", Message: "语义驳回不冒充JSON失败"})
	if ready(r, turn{"moderator", repairPhase(2)}) {
		t.Fatal("validation label alone cannot invent owner review")
	}
	r.RepairReviews = []data.CouncilRepairReview{{RequestID: turnID(r.ID, turn{"owner", "review"}), TargetRunID: first.RunID, ReviewNotes: []string{"核对13原意见，不沿用草稿编造的立即上账本"}}}
	r.State = "running"
	if !ready(r, turn{"moderator", repairPhase(2)}) {
		t.Fatal("explicit frozen review did not authorize remaining repair")
	}
	policy, material, _, e := repairPrompt(r, turn{"moderator", repairPhase(2)})
	if e != nil || !strings.Contains(policy, "最多2条findings") || !strings.Contains(policy, "中文及其他非ASCII字符本身合法") {
		t.Fatal("semantic repair prompt missing bounds", policy, e)
	}
	var payload struct {
		Opinions []data.CouncilDiscussion   `json:"originalOpinions"`
		Drafts   []data.CouncilDiscussion   `json:"invalidDrafts"`
		Reviews  []data.CouncilRepairReview `json:"ownerSemanticReviews"`
	}
	if e = json.Unmarshal([]byte(material), &payload); e != nil || len(payload.Opinions) != 13 || len(payload.Drafts) != 2 || payload.Drafts[1].Text != first.Text || len(payload.Reviews) != 1 || payload.Reviews[0].ReviewNotes[0] != r.RepairReviews[0].ReviewNotes[0] {
		t.Fatal("semantic review lost frozen raw material", payload, e)
	}
	original, _ := json.Marshal(r.Discussion)
	auth, _ := json.Marshal(r.RepairAuthorization)
	store := &fakeStore{report: r}
	runner := &repairTestRunner{store: store, calls: map[string]int{}}
	svc = Service{Store: store, Runner: runner}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel = cancel
	svc.work(ctx, data.Principal{}, r)
	cancel()
	if store.report.State != "succeeded" || len(store.report.Discussion) != 16 || len(runner.calls) != 1 || runner.calls[turnID(r.ID, turn{"moderator", repairPhase(2)})] != 1 {
		t.Fatal("semantic review reran earlier work or escaped cap", store.report.State, runner.calls)
	}
	after, _ := json.Marshal(store.report.Discussion[:15])
	afterAuth, _ := json.Marshal(store.report.RepairAuthorization)
	if string(original) != string(after) || string(auth) != string(afterAuth) || store.report.Config.MaxModelCalls != 14 {
		t.Fatal("semantic repair changed original15 or budget")
	}
	if status := svc.RepairEligibility(store.report, store.report.Config); status.Allowed || status.Reason != "repair_limit_reached" {
		t.Fatal("third repair became eligible", status)
	}
}

func TestPublishedActionIdentityChangesWithSynthesisContent(t *testing.T) {
	r := fixtureReport()
	first := `{"summary":"首次发布","findings":[],"actions":[{"title":"先核一条原任务","rationale":"证据不足","priority":"P1","verification":"核对真实回执"}],"dissent":[]}`
	if e := publish(&r, first); e != nil {
		t.Fatal(e)
	}
	old := r.Actions[0].ID
	if e := publish(&r, first); e != nil || r.Actions[0].ID != old {
		t.Fatal("same publication lost stable identity", e)
	}
	second := strings.Replace(first, "首次发布", "经明确语义评议后的第二次发布", 1)
	if e := publish(&r, second); e != nil || r.Actions[0].ID == old || r.Actions[0].Revision != 1 || r.Actions[0].Status != "proposed" {
		t.Fatal("old tab could adopt a different publication by old ID", r.Actions, e)
	}
}
