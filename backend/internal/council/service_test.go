package council

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

func fixtureReport() data.CouncilReport {
	cfg := data.DefaultCouncilConfig()
	cfg.AIEnabled = true
	return data.CouncilReport{ID: uuid.NewString(), Config: cfg, Day: "2026-10-20", State: "running", ProjectID: uuid.NewString(), BranchID: uuid.NewString(), Health: data.CouncilHealth{Evidence: []data.CouncilEvidence{{ID: "health.failed", Type: "fact", Detail: "0"}}}, Signals: []data.CouncilSignal{{CouncilSignalInput: data.CouncilSignalInput{ID: "signal-1", Body: "需要更清楚的错误反馈", EvidenceType: "observation"}}}, Revision: 1}
}

func TestBlindRoundBarrierAndStableIdentity(t *testing.T) {
	r := fixtureReport()
	ids := map[string]bool{}
	for i, turn := range turns() {
		id := turnID(r.ID, turn)
		if ids[id] || id != turnID(r.ID, turn) {
			t.Fatal("turn identity is not stable/unique")
		}
		ids[id] = true
		if i < 7 && !ready(r, turn) {
			t.Fatal("blind round blocked")
		}
		if i >= 7 && ready(r, turn) {
			t.Fatal("dependent round admitted before inputs")
		}
	}
	if len(ids) != 14 {
		t.Fatalf("calls=%d", len(ids))
	}
	for _, turn := range turns()[:7] {
		r.Discussion = append(r.Discussion, data.CouncilDiscussion{AgentID: turn.AgentID, Phase: turn.Phase, Text: "PRIVATE_OPINION", State: "succeeded", RunID: turnID(r.ID, turn)})
	}
	_, material, _, err := prompt(r, turns()[0])
	if err != nil || strings.Contains(material, "PRIVATE_OPINION") {
		t.Fatal("blind round leaked another opinion")
	}
	if !ready(r, turns()[7]) || ready(r, turns()[13]) {
		t.Fatal("round barrier violated")
	}
	_, material, _, err = prompt(r, turns()[7])
	if err != nil || !strings.Contains(material, "PRIVATE_OPINION") {
		t.Fatal("challenge has no original opinions")
	}
}

func TestContextCoverageAndSynthesisRejectsInventedEvidence(t *testing.T) {
	r := fixtureReport()
	for i := 0; i < 8; i++ {
		r.Signals = append(r.Signals, data.CouncilSignal{CouncilSignalInput: data.CouncilSignalInput{ID: uuid.NewString(), Body: strings.Repeat("字", 6000)}})
	}
	_, material, gap, err := prompt(r, turns()[0])
	if err != nil || gap == "" || !strings.Contains(material, "includedSignals") {
		t.Fatal("partial coverage not disclosed")
	}
	invalid := `{"summary":"测试","findings":[{"title":"发现","detail":"无依据","severity":"warning","evidenceIds":["invented"]}],"actions":[],"dissent":[]}`
	if publish(&r, invalid) == nil || r.State != "running" {
		t.Fatal("invented evidence published")
	}
	valid := `{"summary":"需要先验证","findings":[{"title":"观察","detail":"观察不代表根因","severity":"info","evidenceIds":["health.failed"]}],"actions":[{"title":"调查","rationale":"定位原任务","priority":"P1","verification":"保留实际回执"}],"dissent":["保留另一种解释"]}`
	if err = publish(&r, valid); err != nil {
		t.Fatal(err)
	}
	if r.State != "succeeded" || len(r.Dissent) != 1 || len(r.Actions) != 1 || r.Actions[0].Status != "proposed" || r.Actions[0].Verification != "" {
		t.Fatal("model suggestions were adopted or dissent was discarded")
	}
}

type fakeStore struct {
	report      data.CouncilReport
	checkpoints int
	pending     []data.PendingCouncilReport
	complete    chan data.CouncilReport
	afterClaim  func()
	releases    int
}

func (f *fakeStore) ReleaseCouncilReportLease(context.Context, data.Principal, data.CouncilReport) error {
	f.releases++
	return nil
}

func (f *fakeStore) CouncilOverview(context.Context, data.Principal) (data.CouncilOverview, error) {
	return data.CouncilOverview{Config: f.report.Config}, nil
}
func (f *fakeStore) CouncilReport(context.Context, data.Principal, string) (data.CouncilReport, error) {
	return f.report, nil
}
func (f *fakeStore) ClaimCouncilReport(context.Context, data.Principal, string, string, string, time.Time) (data.CouncilReport, bool, error) {
	if f.afterClaim != nil {
		f.afterClaim()
	}
	return f.report, true, nil
}
func (f *fakeStore) SaveCouncilReport(_ context.Context, _ data.Principal, r data.CouncilReport) error {
	raw, _ := json.Marshal(r)
	_ = json.Unmarshal(raw, &f.report)
	f.report.Revision++
	f.checkpoints++
	return nil
}
func (f *fakeStore) GenerateCouncilRuleReportWithID(context.Context, data.Principal, string, string, time.Time) (data.CouncilReport, error) {
	return f.report, nil
}
func (f *fakeStore) CompleteCouncilRuleReport(ctx context.Context, _ data.Principal, r data.CouncilReport, _ time.Time) (data.CouncilReport, error) {
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	r.State = "succeeded"
	if f.complete != nil {
		f.complete <- r
	}
	return r, nil
}
func (f *fakeStore) DueCouncilPrincipals(context.Context, time.Time) ([]data.Principal, error) {
	return nil, nil
}
func (f *fakeStore) PendingCouncilReports(context.Context) ([]data.PendingCouncilReport, error) {
	return f.pending, nil
}

type fakeRunner struct {
	store *fakeStore
	calls map[string]int
	fail  bool
}

func (f *fakeRunner) EnsureCouncilTurn(_ context.Context, scope harness.Scope, report, id, session, policy, material string, tokens int) (harness.Run, error) {
	f.calls[id]++
	found := false
	for _, d := range f.store.report.Discussion {
		if d.RunID == id {
			found = true
		}
	}
	if !found {
		panic("child identity not committed before dispatch")
	}
	if scope.AllowGeneration || len(scope.AllowedTools) > 0 {
		panic("council granted production authority")
	}
	if f.fail {
		return harness.Run{ID: id, State: harness.Failed}, nil
	}
	text := "独立判断需要进一步验证"
	if strings.Contains(policy, "本轮汇总全部已完成讨论") {
		text = `{"summary":"保留分歧，先做小实验","findings":[],"actions":[],"dissent":["仍需用户访谈"]}`
	}
	return harness.Run{ID: id, State: harness.Succeeded, Result: gateway.Result{Text: text}}, nil
}

func TestFullDiscussionUsesFourteenOriginalRunsAndStopsOnFailure(t *testing.T) {
	for _, failure := range []bool{false, true} {
		report := fixtureReport()
		store := &fakeStore{report: report}
		runner := &fakeRunner{store: store, calls: map[string]int{}, fail: failure}
		svc := Service{Store: store, Runner: runner}
		svc.work(context.Background(), data.Principal{WorkspaceID: uuid.NewString(), UserID: uuid.NewString()}, report)
		want := 14
		if failure {
			want = 1
		}
		if len(runner.calls) != want {
			t.Fatalf("failure=%v calls=%d", failure, len(runner.calls))
		}
		for _, count := range runner.calls {
			if count != 1 {
				t.Fatal("duplicate provider turn")
			}
		}
		if failure && store.report.State != "failed" || !failure && store.report.State != "succeeded" {
			t.Fatalf("state=%s", store.report.State)
		}
	}
}

type admittedTurnReader struct {
	*fakeRunner
	reads int
}

func (f *admittedTurnReader) ReadCouncilTurn(_ context.Context, _ harness.Scope, report, id string) (harness.Run, bool, error) {
	f.reads++
	for _, d := range f.store.report.Discussion {
		if d.RunID == id && d.AgentID == "strategist" && d.Phase == "independent" {
			return harness.Run{ID: id, State: harness.Succeeded, Goal: "older admitted material", Result: gateway.Result{Text: "旧版提示词下已完成的原始意见"}}, true, nil
		}
	}
	return harness.Run{}, false, nil
}

func TestOriginalAdmittedTurnSurvivesPromptUpgradeAndPauseReleasesLease(t *testing.T) {
	r := fixtureReport()
	original := turns()[0]
	id := turnID(r.ID, original)
	r.Discussion = []data.CouncilDiscussion{{AgentID: original.AgentID, Phase: original.Phase, RunID: id, State: "queued"}}
	store := &fakeStore{report: r}
	runner := &admittedTurnReader{fakeRunner: &fakeRunner{store: store, calls: map[string]int{}}}
	svc := Service{Store: store, Runner: runner}
	svc.work(context.Background(), data.Principal{}, r)
	if store.report.State != "succeeded" || len(runner.calls) != 13 || runner.calls[id] != 0 || store.report.Discussion[0].Text != "旧版提示词下已完成的原始意见" {
		t.Fatal("prompt upgrade replaced or stalled original Run", store.report.State, runner.calls)
	}
	if runner.reads < 14 || store.releases != 1 {
		t.Fatal("original read or lease release missing", runner.reads, store.releases)
	}
	r = fixtureReport()
	r.Config.AIEnabled = false
	store = &fakeStore{report: r}
	svc = Service{Store: store, Runner: runner}
	svc.work(context.Background(), data.Principal{}, r)
	if store.releases != 1 || store.report.State != "running" || !strings.Contains(store.report.Summary, "暂停") {
		t.Fatal("disabled report held worker lease", store.report, store.releases)
	}
}

func TestSynthesisStrictShapeAndBudgetGuidance(t *testing.T) {
	for _, bad := range []string{
		`{"summary":"遗漏数组"}`,
		`{"summary":"甲","summary":"乙","findings":[],"actions":[],"dissent":[]}`,
		`{"summary":"空数组","findings":null,"actions":[],"dissent":[]}`,
		`{"summary":"越界","findings":[],"actions":[],"dissent":[],"adopted":true}`,
		`{"summary":"越界行动","findings":[],"actions":[{"title":"修正","rationale":"有依据","priority":"P1","verification":"检查","status":"verified"}],"dissent":[]}`,
	} {
		r := fixtureReport()
		if publish(&r, bad) == nil {
			t.Fatal("invalid synthesis accepted", bad)
		}
	}
	r := fixtureReport()
	policy, _, _, e := prompt(r, turns()[13])
	if e != nil || !strings.Contains(policy, "1500 tokens") || !strings.Contains(policy, "500字以内") || !strings.Contains(policy, "四个字段齐全") {
		t.Fatal("synthesis ignored frozen output budget", policy, e)
	}
}

type pendingRunner struct {
	calls  map[string]int
	cancel context.CancelFunc
	count  int
}

func (f *pendingRunner) EnsureCouncilTurn(_ context.Context, _ harness.Scope, _ string, id string, _ string, _ string, _ string, _ int) (harness.Run, error) {
	f.calls[id]++
	f.count++
	f.cancel()
	return harness.Run{ID: id, State: harness.WaitingInput}, nil
}

func TestUnknownOriginalTurnsBlockLaterRoundsAcrossRestart(t *testing.T) {
	r := fixtureReport()
	store := &fakeStore{report: r}
	runner := &pendingRunner{calls: map[string]int{}}
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		runner.cancel = cancel
		svc := Service{Store: store, Runner: runner}
		svc.work(ctx, data.Principal{}, store.report)
		cancel()
	}
	if len(runner.calls) != 1 {
		t.Fatalf("unknown result created different turns: %d", len(runner.calls))
	}
	for _, n := range runner.calls {
		if n != 2 {
			t.Fatal("restart did not inspect same original turn")
		}
	}
	if len(store.report.Discussion) != 1 || store.report.State != "running" || !strings.Contains(store.report.Summary, "等待") {
		t.Fatal("unknown result was declared complete or later phase dispatched")
	}
}

func TestRulesOriginalLeaseRecoveryAndBrowserCancellation(t *testing.T) {
	for _, recovery := range []bool{false, true} {
		r := fixtureReport()
		r.Engine = "rules"
		store := &fakeStore{report: r, complete: make(chan data.CouncilReport, 1)}
		svc := Service{Store: store}
		if recovery {
			store.pending = []data.PendingCouncilReport{{ID: r.ID, Day: r.Day, Engine: "rules"}}
			svc.scan(context.Background())
		} else {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			store.afterClaim = cancel
			if _, err := svc.Generate(ctx, data.Principal{}, r.ID, "rules"); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case done := <-store.complete:
			if done.ID != r.ID || !done.DevelopmentCaptured || done.State != "succeeded" {
				t.Fatal("rules original identity or capture lost")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("original rules report did not complete")
		}
	}
}
