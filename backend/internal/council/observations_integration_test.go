package council

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

type councilPGRunner struct {
	svc *harness.Service
	a   *harness.Activities
}

func (r *councilPGRunner) finish(ctx context.Context, run harness.Run, e error) (harness.Run, error) {
	if e != nil {
		return run, e
	}
	if run.State == harness.Succeeded {
		return r.read(ctx, run)
	}
	if run.State == harness.Queued {
		if _, e = r.a.Repo.Transition(ctx, run.ID, harness.Running, ""); e != nil {
			return run, e
		}
	}
	for step := run.Step + 1; step <= run.Budget.MaxSteps; step++ {
		out, e := r.a.ExecuteStep(ctx, harness.StepInput{RunID: run.ID, Step: step})
		if e != nil {
			return run, e
		}
		if out.Outcome == "continue" {
			continue
		}
		if out.Outcome != "completed" {
			return run, fmt.Errorf("mock original step did not complete: %s/%s", out.Outcome, out.Reason)
		}
		if _, e = r.a.Repo.Transition(ctx, run.ID, harness.Succeeded, "isolated mock result"); e != nil {
			return run, e
		}
		return r.read(ctx, run)
	}
	return run, fmt.Errorf("step budget ended without a final answer")
}
func (r *councilPGRunner) read(ctx context.Context, run harness.Run) (harness.Run, error) {
	out, _, e := r.svc.ReadCouncilTurn(ctx, run.Scope, run.CouncilReportID, run.ID)
	return out, e
}
func (r *councilPGRunner) EnsureCouncilTurn(ctx context.Context, s harness.Scope, p, id, session, instructions, material string, tokens int) (harness.Run, error) {
	out, e := r.svc.EnsureCouncilTurn(ctx, s, p, id, session, instructions, material, tokens)
	return r.finish(ctx, out, e)
}
func (r *councilPGRunner) EnsureCouncilObservedTurn(ctx context.Context, s harness.Scope, p, id, session, instructions, material string, tokens int) (harness.Run, error) {
	out, e := r.svc.EnsureCouncilObservedTurn(ctx, s, p, id, session, instructions, material, tokens)
	return r.finish(ctx, out, e)
}
func (r *councilPGRunner) ReadCouncilTurn(ctx context.Context, s harness.Scope, p, id string) (harness.Run, bool, error) {
	return r.svc.ReadCouncilTurn(ctx, s, p, id)
}

func observationPGFixture(t *testing.T) (*data.Store, data.Principal, *harness.Activities) {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "council_observation_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 5
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	store := &data.Store{Pool: pool}
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := store.Setup(ctx, "council-v2-isolated", "council-v2-local-password")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	if _, e = store.CreateProject(ctx, p, "Council v2 isolated mock project", "blank", ""); e != nil {
		t.Fatal(e)
	}
	a := &harness.Activities{Repo: harness.NewRepository(pool), SpoolRoot: t.TempDir()}
	a.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	return store, p, a
}
func observationCall(id, name string) gateway.ToolCall {
	c := gateway.ToolCall{ID: id, Type: "function"}
	c.Function.Name = name
	c.Function.Arguments = `{}`
	if name == "council_external_read" {
		c.Function.Arguments = `{"sourceId":"openai-status"}`
	}
	return c
}

func TestCouncilV2PGCompleteDaily21StepsAnd23WithRepairs(t *testing.T) {
	for _, repair := range []bool{false, true} {
		t.Run(fmt.Sprint("repairs=", repair), func(t *testing.T) {
			store, p, a := observationPGFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			cfg := data.DefaultCouncilConfig()
			if _, e := store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{ObservationVersion: 2, AIEnabled: true, Enabled: true, DailyHour: 0, Timezone: cfg.Timezone, MaxModelCalls: 23, MaxOutputTokens: 512, ExpectedRevision: 1}, time.Now()); e != nil {
				t.Fatal(e)
			}
			var models, sinks atomic.Int32
			var repairCalls atomic.Int32
			a.Sink = func(context.Context, harness.Run, string, gateway.Artifact) (string, error) {
				sinks.Add(1)
				return "", fmt.Errorf("no creative side effects")
			}
			a.CouncilExternalRead = func(_ context.Context, _ harness.Run, c gateway.ToolCall) (gateway.Message, error) {
				return gateway.Message{Role: "tool", ToolCallID: c.ID, Content: `{"status":"ok","sourceId":"openai-status","sourceURL":"https://status.openai.com/","sourceType":"official_status","items":[{"title":"Public fixture observation"}],"coverage":{"scope":"one public fixture"},"gaps":[]}`}, nil
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				models.Add(1)
				var req struct {
					Messages []gateway.Message `json:"messages"`
					Tools    []any             `json:"tools"`
				}
				if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
					t.Error(e)
				}
				policy := req.Messages[0].Content
				text := "独立意见或针对其他成员的具体质询，依据真实采样，保留未知。"
				calls := []gateway.ToolCall{}
				if len(req.Tools) > 0 {
					calls = []gateway.ToolCall{observationCall("runtime", "council_runtime_summary"), observationCall("billing", "council_billing_summary"), observationCall("history", "council_improvements_list"), observationCall("external", "council_external_read")}
				}
				if strings.Contains(policy, "本轮汇总全部已完成讨论") || strings.Contains(policy, "综合修订人") {
					if repair && (!strings.Contains(policy, "综合修订人") || repairCalls.Add(1) == 1) {
						text = `{"summary":"非法"引号"","findings":[],"actions":[],"dissent":[]}`
					} else {
						text = `{"summary":"只读观测已汇总，仍须所有者审阅","findings":[],"actions":[],"dissent":["保留证据不足的替代解释"]}`
					}
				}
				finish := "stop"
				if len(calls) > 0 {
					finish = "tool_calls"
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": gateway.Message{Role: "assistant", Content: text, ToolCalls: calls}, "finish_reason": finish}}, "usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 10}})
			}))
			defer server.Close()
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "isolated-mock-only", AllowHTTP: true}, Client: server.Client()}
			runner := &councilPGRunner{harness.NewService(store.Pool, nil, a.Gateway), a}
			svc := Service{Store: store, Runner: runner, Available: func() bool { return true }, ObservationAvailable: func() bool { return true }}
			day, _ := data.CouncilDay(cfg, time.Now())
			id := uuid.NewSHA1(uuid.MustParse(p.WorkspaceID), []byte("council.daily/"+day+"/ai")).String()
			report, claimed, e := store.ClaimCouncilReport(ctx, p, id, day, "ai", time.Now())
			if e != nil || !claimed {
				t.Fatal(report, claimed, e)
			}
			svc.work(ctx, p, report)
			final, e := store.CouncilReport(ctx, p, id)
			want := 21
			turns := 14
			if repair {
				want = 23
				turns = 16
			}
			if e != nil || final.State != "succeeded" || len(final.Discussion) != turns || len(final.Observations) != 28 || models.Load() != int32(want) || sinks.Load() != 0 {
				t.Fatal("full v2 report failed", final.State, len(final.Discussion), len(final.Observations), models.Load(), e)
			}
			var runs, attempts, receipts, takes int
			if e = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE data->>'councilReportId'=$1),(SELECT count(*) FROM runtime_attempts a JOIN runtime_runs r ON r.id=a.run_id WHERE r.data->>'councilReportId'=$1),(SELECT count(*) FROM runtime_events e JOIN runtime_runs r ON r.id=e.run_id WHERE r.data->>'councilReportId'=$1 AND e.event_type='council.observed.v2'),(SELECT count(*) FROM takes)`, id).Scan(&runs, &attempts, &receipts, &takes); e != nil || runs != turns || attempts != want || receipts != 28 || takes != 0 {
				t.Fatal(runs, attempts, receipts, takes, e)
			}
			before := models.Load()
			same, e := svc.Generate(ctx, p, uuid.NewString(), "ai")
			if e != nil || same.ID != id || models.Load() != before {
				t.Fatal("same day scanner created another v2 report", same.ID, e)
			}
			due, e := store.DueCouncilPrincipals(ctx, time.Now())
			if e != nil || len(due) != 0 {
				t.Fatal("completed day stayed due", due, e)
			}
		})
	}
}

func TestCouncilV2PGSameDayOldV1NeverUpgrades(t *testing.T) {
	store, p, _ := observationPGFixture(t)
	ctx := context.Background()
	cfg := data.DefaultCouncilConfig()
	if _, e := store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{AIEnabled: true, DailyHour: 9, Timezone: cfg.Timezone, MaxModelCalls: 16, MaxOutputTokens: 512, ExpectedRevision: 1}, time.Now()); e != nil {
		t.Fatal(e)
	}
	day, _ := data.CouncilDay(cfg, time.Now())
	old, _, e := store.ClaimCouncilReport(ctx, p, uuid.NewString(), day, "ai", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	old.State = "succeeded"
	if e = store.SaveCouncilReport(ctx, p, old); e != nil {
		t.Fatal(e)
	}
	view, e := store.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{ObservationVersion: 2, AIEnabled: true, DailyHour: 9, Timezone: cfg.Timezone, MaxModelCalls: 23, MaxOutputTokens: 512, ExpectedRevision: view.Config.Revision}, time.Now()); e != nil {
		t.Fatal(e)
	}
	next, claimed, e := store.ClaimCouncilReport(ctx, p, uuid.NewString(), day, "ai", time.Now())
	if e != nil || claimed || next.ID != old.ID || next.Config.ObservationVersion != 1 || next.ObservationVersion != 1 {
		t.Fatal("existing report expanded tool authority", next, claimed, e)
	}
	var runs int
	if e = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 0 {
		t.Fatal("same day version switch dispatched work", runs, e)
	}
}

func TestCouncilV2Aggregate28ReceiptContextIsBoundedWithoutMutation(t *testing.T) {
	r := failedOriginalReport()
	r.Config.ObservationVersion = 2
	r.Config.MaxModelCalls = 23
	r.Development = []data.CouncilEvidence{{ID: "development.large", Detail: strings.Repeat("中", 14000)}}
	for i := range r.Discussion {
		r.Discussion[i].Text = strings.Repeat("原", 1600)
	}
	r.Discussion[13].Text = strings.Repeat("失效综合", 1000)
	for i := 0; i < 28; i++ {
		r.Observations = append(r.Observations, data.CouncilObservationReceipt{ID: uuid.NewString(), ToolName: "council.external.read", Status: "observed", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), SourceURL: strings.Repeat("u", 1800), Coverage: strings.Repeat("范围", 1000), Gaps: []string{strings.Repeat("缺口", 1000)}, Data: json.RawMessage(`{"body":"` + strings.Repeat("x", 15000) + `"}`), ContentHash: strings.Repeat("a", 64)})
	}
	before, _ := json.Marshal(r.Observations)
	for _, phase := range []string{"challenge", "synthesis"} {
		_, material, gap, e := prompt(r, turn{"strategist", phase})
		if e != nil || len(material) > 180000 || len([]rune(material)) > 60000 || gap == "" || !strings.Contains(material, "observationsCoverage") {
			t.Fatal(phase, len(material), len([]rune(material)), gap, e)
		}
	}
	r.Discussion = append(r.Discussion, data.CouncilDiscussion{AgentID: "moderator", Phase: repairPhase(1), RunID: uuid.NewString(), State: "succeeded", Text: strings.Repeat("坏综合", 1000)})
	if _, material, _, e := repairPrompt(r, turn{"moderator", repairPhase(2)}); e != nil || len(material) > 180000 || len([]rune(material)) > 60000 {
		t.Fatal("repair context aggregate overflow", len(material), e)
	}
	after, _ := json.Marshal(r.Observations)
	if string(before) != string(after) {
		t.Fatal("model view changed original receipts")
	}
}
