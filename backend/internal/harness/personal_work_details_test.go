package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// Covers the public sentence -> advertised schema -> persisted tool effect,
// rather than calling proposePersonalImage directly and bypassing WorkSheet.
func TestPersonalWorkSheetImageRequestHTTPProposalAndApprovalBoundary(t *testing.T) {
	a, store, principal, project, _ := productionFixture(t)
	ctx := context.Background()
	if _, err := store.Pool.Exec(ctx, `UPDATE briefs SET aspect_ratio='1:1' WHERE project_id=$1`, project.ID); err != nil {
		t.Fatal(err)
	}
	target := uuid.NewString()
	if _, err := store.Execute(ctx, principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Payload: marshal(map[string]any{"id": target, "type": "design", "title": "明确指定的海边卡", "content": "黄昏海边"})}); err != nil {
		t.Fatal(err)
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 1024, 1024))); err != nil {
		t.Fatal(err)
	}
	var textCalls, imageCalls atomic.Int32
	var advertised atomic.Bool
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/image" {
			imageCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}})
			return
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		if textCalls.Add(1) == 1 {
			if tools, ok := request["tools"].([]any); ok {
				for _, value := range tools {
					tool, _ := value.(map[string]any)
					function, _ := tool["function"].(map[string]any)
					if function["name"] == "image_propose" {
						advertised.Store(true)
					}
				}
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"tool_calls":[{"id":"explicit-image-proposal","type":"function","function":{"name":"image_propose","arguments":"{\"prompt\":\"黄昏海边，暖色天空与平静海面\"}"}}]},"finish_reason":"tool_calls"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"已准备一张待审图片提案，请在界面确认后再制作。"},"finish_reason":"stop"}]}`))
	}))
	defer supplier.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL + "/text", Model: "synthetic-only", APIKey: "synthetic-only", AllowHTTP: true}, Image: gateway.Channel{Endpoint: supplier.URL + "/image", Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}, Client: supplier.Client()}
	service := personalTestService(t, a, principal)
	server := httptest.NewServer(service.Handler())
	defer server.Close()
	call := func(method, path string, body any, want int) []byte {
		t.Helper()
		request, err := http.NewRequest(method, server.URL+path, bytes.NewReader(marshal(body)))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != want {
			t.Fatalf("%s %s got=%d want=%d err=%v body=%s", method, path, response.StatusCode, want, err, raw)
		}
		return raw
	}
	conversation, runID := uuid.NewString(), uuid.NewString()
	call("POST", "/personal/conversations", map[string]any{"id": conversation}, 201)
	message := PersonalMessageRequest{ID: uuid.NewString(), RunID: runID, Text: "请为当前卡制作一张黄昏海边图片。", ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target}
	call("POST", "/personal/conversations/"+conversation+"/messages", message, 202)
	run, err := a.Repo.Get(ctx, runID)
	if err != nil || run.Mode != "discuss" || !run.Scope.AllowsTool("image_propose") {
		t.Fatal("personal admission scope changed", err, run)
	}
	run = personalRunSteps(t, a, run)
	var projection struct {
		Turns []PersonalTurn `json:"turns"`
	}
	if err = json.Unmarshal(call("GET", "/personal/conversations/"+conversation, nil, 200), &projection); err != nil {
		t.Fatal(err)
	}
	if !advertised.Load() || textCalls.Load() != 2 || imageCalls.Load() != 0 || len(projection.Turns) != 1 || len(projection.Turns[0].Proposals) != 1 {
		t.Fatalf("explicit request did not produce exactly one review-only proposal: schema=%v text=%d image=%d projection=%+v", advertised.Load(), textCalls.Load(), imageCalls.Load(), projection)
	}
	proposal := projection.Turns[0].Proposals[0]
	if proposal.State != "pending" || proposal.DeliveryState != "waiting_approval" {
		t.Fatal("proposal skipped review", proposal)
	}
	if proposal.Model != "image-01" || proposal.Count != 1 || proposal.Quote == nil || proposal.Quote.Credits != 25 || proposal.Quote.Estimate || proposal.Quote.Version == "" || len(proposal.QuoteToken) != 64 {
		t.Fatal("proposal did not freeze a real published one-image quote", proposal)
	}
	var childExists bool
	if err = store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1)`, proposal.ChildRunID).Scan(&childExists); err != nil || childExists {
		t.Fatal("child admitted before approval", err, childExists)
	}
	steal := personalHTTP(t, service, "POST", "/runs", CreateRunRequest{ID: proposal.ChildRunID, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: proposal.Prompt, Modality: "image", Mode: "delegate", Size: proposal.Size, Budget: Budget{MaxSteps: 1, MaxImages: 1}}, "")
	if steal.Code < 400 || imageCalls.Load() != 0 {
		t.Fatal("generation bypassed approval", steal.Code, imageCalls.Load())
	}
	confirmPath := "/personal/conversations/" + conversation + "/proposals/" + proposal.ID + "/confirm"
	confirmation := map[string]any{"messageId": uuid.NewString(), "expectedRevision": proposal.Revision, "quoteToken": proposal.QuoteToken}
	quoteGuards := map[string]bool{}
	var originalFrozen []byte
	if err = store.Pool.QueryRow(ctx, `SELECT data FROM personal_agent_proposals WHERE id=$1`, proposal.ID).Scan(&originalFrozen); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"missing_token", "tampered_token", "cross_proposal_token", "legacy_pending", "price_version", "sku", "credits", "count", "configuration"} {
		t.Run("quote_"+name, func(t *testing.T) {
			var f personalImageFrozen
			if err := json.Unmarshal(originalFrozen, &f); err != nil {
				t.Fatal(err)
			}
			token := proposal.QuoteToken
			switch name {
			case "missing_token":
				token = ""
			case "tampered_token":
				token = strings.Repeat("0", 64)
			case "cross_proposal_token":
				f.Proposal.ID = uuid.NewString()
				token = personalImageQuoteToken(f)
			case "legacy_pending":
				f.Proposal.Quote = nil
				f.Proposal.QuoteToken = ""
				f.Proposal.Model = ""
				f.Proposal.Count = 0
			case "price_version":
				f.Proposal.Quote.Version = "previous-published-price"
				f.Proposal.QuoteToken = personalImageQuoteToken(f)
				token = f.Proposal.QuoteToken
			case "sku":
				f.Proposal.Quote.Lines[0].SKU = "previous-image-sku"
				f.Proposal.QuoteToken = personalImageQuoteToken(f)
				token = f.Proposal.QuoteToken
			case "credits":
				f.Proposal.Quote.Credits++
				f.Proposal.Quote.Lines[0].Credits++
				f.Proposal.Quote.Lines[0].PerCall++
				f.Proposal.QuoteToken = personalImageQuoteToken(f)
				token = f.Proposal.QuoteToken
			case "count":
				f.Proposal.Count = 2
				f.Proposal.QuoteToken = personalImageQuoteToken(f)
				token = f.Proposal.QuoteToken
			case "configuration":
				f.Configuration = strings.Repeat("0", 64)
				f.Proposal.QuoteToken = personalImageQuoteToken(f)
				token = f.Proposal.QuoteToken
			}
			if name != "cross_proposal_token" {
				if _, err := store.Pool.Exec(ctx, `UPDATE personal_agent_proposals SET data=$2 WHERE id=$1`, proposal.ID, marshal(f)); err != nil {
					t.Fatal(err)
				}
			}
			defer func() {
				if _, err := store.Pool.Exec(ctx, `UPDATE personal_agent_proposals SET data=$2 WHERE id=$1`, proposal.ID, originalFrozen); err != nil {
					t.Fatal(err)
				}
			}()
			input := map[string]any{"messageId": uuid.NewString(), "expectedRevision": 1}
			if token != "" {
				input["quoteToken"] = token
			}
			raw := call("POST", confirmPath, input, 409)
			if !strings.Contains(string(raw), "PERSONAL_QUOTE_CONFLICT") {
				t.Fatal(string(raw))
			}
			var children, decisions int
			if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE id=$1),(SELECT count(*) FROM personal_agent_proposal_inputs WHERE message_id=$2)`, proposal.ChildRunID, input["messageId"]).Scan(&children, &decisions); err != nil || children != 0 || decisions != 0 || imageCalls.Load() != 0 {
				t.Fatal("bad quote admitted or dispatched", err, children, decisions, imageCalls.Load())
			}
			quoteGuards[name] = true
		})
	}
	call("POST", confirmPath, confirmation, 200)
	call("POST", confirmPath, confirmation, 200)
	badReplay := map[string]any{"messageId": confirmation["messageId"], "expectedRevision": proposal.Revision, "quoteToken": strings.Repeat("0", 64)}
	call("POST", confirmPath, badReplay, 409)
	child, err := a.Repo.Get(ctx, proposal.ChildRunID)
	if err != nil || child.PersonalImageProposalID != proposal.ID || imageCalls.Load() != 0 {
		t.Fatal("original confirmed child was not retained", err, child, imageCalls.Load())
	}
	child = personalRunSteps(t, a, child)
	if imageCalls.Load() != 1 || len(child.Result.ArtifactRefs) != 1 {
		t.Fatal("stable child was not generated exactly once", imageCalls.Load(), child.Result)
	}
	var selected bool
	if err = store.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id::text=$1`, strings.TrimPrefix(child.Result.ArtifactRefs[0], "take:")).Scan(&selected); err != nil || selected {
		t.Fatal("candidate adopted itself", err, selected)
	}
	t.Run("confirmed_replay_after_current_model_change", func(t *testing.T) {
		model := a.Gateway.Image.Model
		a.Gateway.Image.Model = "now-unpriced-image"
		defer func() { a.Gateway.Image.Model = model }()
		raw := call("POST", confirmPath, confirmation, 200)
		if !strings.Contains(string(raw), child.ID) || imageCalls.Load() != 1 {
			t.Fatal("replay re-quoted or replaced original child", string(raw), imageCalls.Load())
		}
		quoteGuards["confirmed_original_replay_after_model_change"] = true
	})
	t.Run("legacy_confirmed_replay_recovers_original_only", func(t *testing.T) {
		var legacy personalImageFrozen
		if err := json.Unmarshal(originalFrozen, &legacy); err != nil {
			t.Fatal(err)
		}
		legacy.Proposal.Quote = nil
		legacy.Proposal.QuoteToken = ""
		legacy.Proposal.Model = ""
		legacy.Proposal.Count = 0
		if _, err := store.Pool.Exec(ctx, `UPDATE personal_agent_proposals SET data=$2 WHERE id=$1`, proposal.ID, marshal(legacy)); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := store.Pool.Exec(ctx, `UPDATE personal_agent_proposals SET data=$2 WHERE id=$1`, proposal.ID, originalFrozen); err != nil {
				t.Fatal(err)
			}
		}()
		raw := call("POST", confirmPath, map[string]any{"messageId": confirmation["messageId"], "expectedRevision": proposal.Revision}, 200)
		if !strings.Contains(string(raw), child.ID) || imageCalls.Load() != 1 {
			t.Fatal("legacy recovery changed child or dispatched", string(raw), imageCalls.Load())
		}
		quoteGuards["legacy_confirmed_original_replay"] = true
	})
	denied := map[string]bool{}
	for _, tc := range []struct {
		name, text string
		noTarget   bool
	}{
		{"no_intent", "海边图片有什么特点？", false},
		{"negative", "不要制作一张黄昏海边图片", false},
		{"discussion", "讨论一下制作一张黄昏海边图片怎么样", false},
		{"missing_subject", "请为当前卡制作一张图片。", false},
		{"multiple_zhang", "制作两张黄昏海边图片", false},
		{"multiple_fu", "制作两幅黄昏海边图片", false},
		{"missing_target", "请为当前卡制作一张黄昏海边图片。", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			object := target
			if tc.noTarget {
				object = ""
			}
			_, parent := personalTestTurn(t, a, principal, tc.text, project.ID, project.BranchID, object)
			parent, err = a.Repo.Transition(ctx, parent.ID, Running, "")
			if err != nil {
				t.Fatal(err)
			}
			tool := gateway.ToolCall{ID: uuid.NewString(), Type: "function"}
			tool.Function.Name = "image_propose"
			tool.Function.Arguments = `{"prompt":"黄昏海边"}`
			observation, effectErr := a.executePersonalTool(ctx, parent, tool)
			if effectErr == nil && !strings.Contains(observation.Content, `"denied":true`) {
				t.Fatal("unsafe proposal allowed", observation.Content)
			}
			var count int
			if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM personal_agent_proposals WHERE run_id=$1`, parent.ID).Scan(&count); err != nil || count != 0 || imageCalls.Load() != 1 {
				t.Fatal("denied tool wrote proposal or called image provider", err, count, imageCalls.Load())
			}
			denied[tc.name] = true
		})
	}
	t.Run("worker_price_change_before_usage_and_hold", func(t *testing.T) {
		c, parent := personalTestTurn(t, a, principal, "请为当前卡制作一张黄昏海边图片。", project.ID, project.BranchID, target)
		parent, err = a.Repo.Transition(ctx, parent.ID, Running, "")
		if err != nil {
			t.Fatal(err)
		}
		p, err := a.proposePersonalImage(ctx, parent, "worker-quote-change", "黄昏海边")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.Repo.Transition(ctx, parent.ID, Succeeded, ""); err != nil {
			t.Fatal(err)
		}
		call("POST", "/personal/conversations/"+c.ID+"/proposals/"+p.ID+"/confirm", map[string]any{"messageId": uuid.NewString(), "expectedRevision": p.Revision, "quoteToken": p.QuoteToken}, 200)
		pending, err := a.Repo.Get(ctx, p.ChildRunID)
		if err != nil {
			t.Fatal(err)
		}
		req := gateway.Request{Modality: "image", Count: 1, Size: p.Size, MaxOutputTokens: 4000}
		if err = a.checkPersonalImageQuote(ctx, pending, req); err != nil {
			t.Fatal("approved actual request rejected", err)
		}
		for _, name := range []string{"count", "size", "reference", "missing_proposal"} {
			changed := req
			testRun := pending
			switch name {
			case "count":
				changed.Count = 2
			case "size":
				changed.Size = "864x1536"
			case "reference":
				changed.Reference = &gateway.ReferenceImage{}
			case "missing_proposal":
				testRun.ID = uuid.NewString()
			}
			if err := a.checkPersonalImageQuote(ctx, testRun, changed); err == nil {
				t.Fatal("worker accepted changed approved request", name)
			}
			quoteGuards["worker_"+name] = true
		}
		_, f, err := scanPersonalProposal(store.Pool.QueryRow(ctx, `SELECT `+personalProposalColumns+` FROM personal_agent_proposals WHERE id=$1`, p.ID))
		if err != nil {
			t.Fatal(err)
		}
		f.Proposal.Quote.Version = "previous-published-price"
		f.Proposal.QuoteToken = personalImageQuoteToken(f)
		if _, err = store.Pool.Exec(ctx, `UPDATE personal_agent_proposals SET data=$2 WHERE id=$1`, p.ID, marshal(f)); err != nil {
			t.Fatal(err)
		}
		if _, err = a.Repo.Transition(ctx, pending.ID, Running, ""); err != nil {
			t.Fatal(err)
		}
		meter := &refusingMeter{}
		a.Meter = meter
		defer func() { a.Meter = nil }()
		result, err := a.ExecuteStep(ctx, StepInput{RunID: pending.ID, Step: 1})
		if err != nil || result.Outcome != "failed" || !strings.Contains(result.Reason, "PERSONAL_QUOTE_CONFLICT") {
			t.Fatal("stale worker quote did not stop", err, result)
		}
		var usage int
		if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM provider_usage WHERE run_id=$1`, pending.ID).Scan(&usage); err != nil || usage != 0 || meter.admits != 0 || meter.reserves != 0 || imageCalls.Load() != 1 {
			t.Fatal("quote refusal consumed provider/usage/hold", err, usage, meter, imageCalls.Load())
		}
		attempt, err := a.Repo.Attempt(ctx, pending.ID+"-step-0001")
		if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
			t.Fatal("quote refusal lost execution certainty", err, attempt)
		}
		quoteGuards["worker_stale_quote_no_usage_no_hold"] = true
	})
	t.Logf("PERSONAL_WORK_DETAILS_HTTP_PROOF %s", marshal(map[string]any{"parentRunId": run.ID, "proposalId": proposal.ID, "childRunId": child.ID, "mode": run.Mode, "model": proposal.Model, "count": proposal.Count, "quote": proposal.Quote, "quoteToken": proposal.QuoteToken, "imageSchemaAdvertised": advertised.Load(), "textHTTPCalls": textCalls.Load(), "imageHTTPCalls": imageCalls.Load(), "noChildBeforeConfirmation": true, "duplicateConfirmationSameChild": true, "candidateUnadopted": !selected, "negativeGuards": denied, "quoteGuards": quoteGuards}))
}
