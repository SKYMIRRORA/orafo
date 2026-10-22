package council

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/productdev"
)

func TestDevelopmentPlanRequiresReadProofAndUniqueReplacement(t *testing.T) {
	content := "export const value = 1;\n"
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	ex := data.CouncilActionExecution{ID: uuid.NewString(), Sources: []data.CouncilExecutionSource{{Path: "web/value.ts", SHA256: hash, Content: content}}}
	reply := developmentReply{Edits: []developmentEdit{{Path: "web/value.ts", BeforeSHA256: hash, OldText: "value = 1", NewText: "value = 2"}}, Checks: []string{"verify"}}
	plan, err := developmentPlan("workspace", ex, reply)
	if err != nil || len(plan.Changes) != 1 || plan.Changes[0].Content != "export const value = 2;\n" {
		t.Fatal(plan, err)
	}
	reply.Edits[0].BeforeSHA256 = strings.Repeat("0", 64)
	if _, err = developmentPlan("workspace", ex, reply); err == nil {
		t.Fatal("unread source identity accepted")
	}
	for _, text := range []string{"```json\n{}\n```", `{"command":"deploy"}`, `{} {}`} {
		if _, err := parseDevelopmentReply(text); err == nil {
			t.Fatal("unsupported reply accepted", text)
		}
	}
}

func TestProductTeamActualCheckProcess(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-1] != "product-team-real-check" {
		return
	}
	raw, err := os.ReadFile("web/value.ts")
	if err != nil || string(raw) != "export const value = 2;\n" {
		os.Exit(7)
	}
	fmt.Println("PASS actual isolated source value=2")
	os.Exit(0)
}

type interruptedExecutionStore struct {
	*data.Store
	interrupt bool
}

func (s *interruptedExecutionStore) SaveCouncilActionExecution(ctx context.Context, p data.Principal, report, action string, revision int64, execution data.CouncilActionExecution, now time.Time) (data.CouncilAction, error) {
	if s.interrupt && execution.Step == 1 {
		s.interrupt = false
		return data.CouncilAction{}, errors.New("simulated process loss after original model result before source checkpoint")
	}
	return s.Store.SaveCouncilActionExecution(ctx, p, report, action, revision, execution, now)
}

func TestProductTeamPGDailyReadsEditsChecksAndResumesOriginalRun(t *testing.T) {
	store, p, a := observationPGFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg, err := store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", ExecutionEnabled: true, AIEnabled: true, DailyHour: 0, Timezone: "Asia/Singapore", MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: 1}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err = os.MkdirAll(filepath.Join(root, "web"), 0700); err != nil {
		t.Fatal(err)
	}
	content := "export const value = 1;\n"
	if err = os.WriteFile(filepath.Join(root, "web", "value.ts"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "web"}, {"-c", "user.name=Product Team Test", "-c", "user.email=product-team@example.invalid", "-c", "core.hooksPath=", "commit", "-qm", "fixture"}} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	program, _ := os.Executable()
	engine := &productdev.Engine{Root: root, WorkspaceID: p.WorkspaceID, StateRoot: t.TempDir(), Checks: map[string]productdev.Check{"verify": {Program: program, Args: []string{"-test.run=^TestProductTeamActualCheckProcess$", "--", "product-team-real-check"}, Timeout: 15 * time.Second}}}
	var calls, developers atomic.Int32
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []any             `json:"tools"`
		}
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
		}
		policy := req.Messages[0].Content
		text := "按真实采样提出判断并保留未知。"
		tools := []gateway.ToolCall{}
		if len(req.Tools) > 0 {
			tools = []gateway.ToolCall{observationCall("runtime", "council_runtime_summary")}
		}
		if strings.Contains(policy, "本轮汇总全部已完成讨论") {
			text = `{"summary":"修复一个有证据的源码问题","findings":[],"actions":[{"title":"修复界面常量","rationale":"修改web/value.ts中的值","priority":"P1","verification":"运行固定verify检查"}],"dissent":[]}`
		}
		if strings.Contains(policy, "开发执行席") {
			if developers.Add(1) == 1 {
				text = `{"readPaths":["web/value.ts"]}`
			} else {
				if !strings.Contains(fmt.Sprint(req.Messages), hash) {
					t.Error("developer did not receive actual source digest")
				}
				raw, _ := json.Marshal(developmentReply{Edits: []developmentEdit{{Path: "web/value.ts", BeforeSHA256: hash, OldText: "value = 1", NewText: "value = 2"}}, Checks: []string{"verify"}})
				text = string(raw)
			}
		}
		finish := "stop"
		if len(tools) > 0 {
			finish = "tool_calls"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": gateway.Message{Role: "assistant", Content: text, ToolCalls: tools}, "finish_reason": finish}}, "usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 10}})
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "isolated-fixture", AllowHTTP: true}, Client: server.Client()}
	runner := &councilPGRunner{harness.NewService(store.Pool, nil, a.Gateway), a}
	wrapped := &interruptedExecutionStore{Store: store, interrupt: true}
	svc := Service{Store: wrapped, Runner: runner, Executor: &DevelopmentExecutor{Engine: engine}, ObservationAvailable: func() bool { return true }, Available: func() bool { return true }}
	day, _ := data.CouncilDay(cfg, time.Now())
	id := uuid.NewString()
	report, claimed, err := store.ClaimCouncilReport(ctx, p, id, day, "ai", time.Now())
	if err != nil || !claimed {
		t.Fatal(claimed, err)
	}
	svc.work(ctx, p, report)
	first, err := store.CouncilReport(ctx, p, id)
	if err != nil || first.State != "running" || first.DevelopmentAction == nil {
		t.Fatal(first.State, first.Gaps, err)
	}
	resume, claimed, err := store.ClaimCouncilReport(ctx, p, id, day, "ai", time.Now())
	if err != nil || !claimed {
		t.Fatal("recovery lease", claimed, err)
	}
	svc.work(ctx, p, resume)
	final, err := store.CouncilReport(ctx, p, id)
	if err != nil || final.State != "succeeded" || len(final.Actions) != 1 || final.Actions[0].Execution == nil {
		t.Fatal(final.State, final.Gaps, err)
	}
	execution := final.Actions[0].Execution
	if execution.State != "succeeded" || len(execution.Checks) != 1 || execution.Checks[0].ExitCode != 0 || !strings.Contains(execution.Checks[0].Output, "PASS actual") || len(execution.RunIDs) != 2 || developers.Load() != 2 || calls.Load() != 21 {
		t.Fatal(execution, calls.Load(), developers.Load())
	}
	if raw, e := os.ReadFile(filepath.Join(root, "web", "value.ts")); e != nil || string(raw) != content {
		t.Fatal("original worktree changed", e, string(raw))
	}
	local, e := engine.Inspect(ctx, p.WorkspaceID, execution.ID)
	if e != nil || !strings.Contains(local.Diff, "value = 2") {
		t.Fatal(local, e)
	}
	before := calls.Load()
	same, e := svc.Generate(ctx, p, uuid.NewString(), "ai")
	if e != nil || same.ID != id || calls.Load() != before {
		t.Fatal("same daily report redispatched", e)
	}
	if !strings.Contains(final.Discussion[0].Text, "真实采样") || len(final.Observations) != 6 {
		t.Fatal("v3 observation tools missing", len(final.Observations))
	}
}
