package council

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"orafo/internal/data"
)

type dependencyRecoveryStore struct {
	*fakeStore
	claims   []data.PendingCouncilReport
	released chan struct{}
}

func (s *dependencyRecoveryStore) ClaimCouncilReport(ctx context.Context, p data.Principal, id, day, engine string, now time.Time) (data.CouncilReport, bool, error) {
	s.claims = append(s.claims, data.PendingCouncilReport{Principal: p, ID: id, Day: day, Engine: engine})
	return s.fakeStore.ClaimCouncilReport(ctx, p, id, day, engine, now)
}

func (s *dependencyRecoveryStore) ReleaseCouncilReportLease(ctx context.Context, p data.Principal, r data.CouncilReport) error {
	err := s.fakeStore.ReleaseCouncilReportLease(ctx, p, r)
	if s.released != nil {
		s.released <- struct{}{}
	}
	return err
}

func TestPendingAIRecoveryWaitsForDependencies(t *testing.T) {
	for _, missing := range []string{"runner", "availability callback", "available model"} {
		t.Run(missing, func(t *testing.T) {
			r := fixtureReport()
			r.Engine = "ai"
			original := turns()[0]
			r.Discussion = []data.CouncilDiscussion{{AgentID: original.AgentID, Phase: original.Phase, RunID: turnID(r.ID, original), State: "waiting_external"}}
			store := &dependencyRecoveryStore{fakeStore: &fakeStore{report: r, pending: []data.PendingCouncilReport{{ID: r.ID, Day: r.Day, Engine: "ai"}}}}
			runner := &fakeRunner{store: store.fakeStore, calls: map[string]int{}}
			svc := Service{Store: store, Runner: runner, Available: func() bool { return true }}
			switch missing {
			case "runner":
				svc.Runner = nil
			case "availability callback":
				svc.Available = nil
			case "available model":
				svc.Available = func() bool { return false }
			}
			before, err := json.Marshal(store.report)
			if err != nil {
				t.Fatal(err)
			}
			svc.scan(t.Context())
			after, err := json.Marshal(store.report)
			if err != nil {
				t.Fatal(err)
			}
			if len(store.claims) != 0 || store.checkpoints != 0 || len(runner.calls) != 0 || store.releases != 0 || string(before) != string(after) {
				t.Fatalf("unavailable restart touched original AI report: claims=%d saves=%d ensures=%d releases=%d", len(store.claims), store.checkpoints, len(runner.calls), store.releases)
			}
		})
	}
}

func TestPendingRulesRecoveryIgnoresAIDependencies(t *testing.T) {
	r := fixtureReport()
	r.Engine = "rules"
	store := &dependencyRecoveryStore{fakeStore: &fakeStore{report: r, pending: []data.PendingCouncilReport{{ID: r.ID, Day: r.Day, Engine: "rules"}}, complete: make(chan data.CouncilReport, 1)}}
	svc := Service{Store: store, Available: func() bool { return false }}
	svc.scan(t.Context())
	select {
	case completed := <-store.complete:
		if len(store.claims) != 1 || store.claims[0].ID != r.ID || completed.ID != r.ID || completed.State != "succeeded" {
			t.Fatal("rule report did not recover its original identity without an AI runner")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing AI dependencies blocked original rule-report recovery")
	}
}

func TestPendingAIRecoveryResumesOriginalIdentityWhenAvailable(t *testing.T) {
	r := fixtureReport()
	r.Engine = "ai"
	original := turns()[0]
	originalID := turnID(r.ID, original)
	r.Discussion = []data.CouncilDiscussion{{AgentID: original.AgentID, Phase: original.Phase, RunID: originalID, State: "queued"}}
	store := &dependencyRecoveryStore{fakeStore: &fakeStore{report: r, pending: []data.PendingCouncilReport{{ID: r.ID, Day: r.Day, Engine: "ai"}}}, released: make(chan struct{}, 1)}
	runner := &admittedTurnReader{fakeRunner: &fakeRunner{store: store.fakeStore, calls: map[string]int{}}}
	available := false
	svc := Service{Store: store, Runner: runner, Available: func() bool { return available }}
	svc.scan(t.Context())
	if len(store.claims) != 0 {
		t.Fatal("unavailable scan claimed the original report")
	}
	available = true
	svc.scan(t.Context())
	select {
	case <-store.released:
	case <-time.After(2 * time.Second):
		t.Fatal("available recovery did not complete the original report")
	}
	if len(store.claims) != 1 || store.claims[0].ID != r.ID || store.claims[0].Day != r.Day || store.claims[0].Engine != "ai" || store.report.ID != r.ID || store.report.State != "succeeded" {
		t.Fatal("dependency recovery replaced or failed the original report")
	}
	if runner.calls[originalID] != 0 || len(runner.calls) != len(turns())-1 || store.report.Discussion[0].RunID != originalID {
		t.Fatal("an already admitted turn was re-created instead of read")
	}
	for _, turn := range turns()[1:] {
		if runner.calls[turnID(r.ID, turn)] != 1 {
			t.Fatal("following turn did not retain its single original identity", turn)
		}
	}
}
