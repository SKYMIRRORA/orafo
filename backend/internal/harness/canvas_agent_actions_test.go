package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestCanvasActionStrictInputAndQuoteToken(t *testing.T) {
	for _, raw := range []string{`{}`, `null`, `[]`, `{"title":"x","prompt":null}`, `{"title":"x","title":"y","prompt":"z"}`, `{"title":"x","prompt":"z","targetObjectId":"foreign"}`, `{"title":"x","prompt":"z"} {}`} {
		var value struct {
			Title  string `json:"title"`
			Prompt string `json:"prompt"`
		}
		if err := canvasActionDecode(raw, &value, "title", "prompt"); err == nil {
			t.Fatal("unsafe action schema accepted", raw)
		}
	}
	parent, call := uuid.NewString(), "original-call"
	id := canvasProposalIdentity(parent, call, "image_generation")
	if id != canvasProposalIdentity(parent, call, "image_generation") || id == canvasProposalIdentity(parent, "another-call", "image_generation") || id == canvasProposalIdentity(parent, call, "object_text") {
		t.Fatal("proposal operation identities are not stable and distinct")
	}
	base := CanvasActionProposalV1{TargetRevision: 1, BriefRevision: 1, Quote: &QuotePreviewResult{Version: "frozen-price", Credits: 25, Lines: []QuoteLine{{Model: "image-01", SKU: "image.01", Calls: 1, PerCall: 25, Credits: 25}}}, ModelConfigurationID: strings.Repeat("a", 64), Request: &CanvasImageRequestV1{ID: canvasImageChildID(id), SessionID: canvasImageChildID(id), Goal: "画面原文", Modality: "image", Mode: "delegate", Budget: canvasImageBudget(), Size: "1024x1024", ImageCapabilityID: "image.generate"}}
	original := canvasGenerationQuoteToken(base)
	if len(original) != 64 || original != canvasGenerationQuoteToken(base) {
		t.Fatal("quote token unstable", original)
	}
	for name, mutate := range map[string]func(*CanvasActionProposalV1){
		"target":  func(p *CanvasActionProposalV1) { p.TargetRevision++ },
		"brief":   func(p *CanvasActionProposalV1) { p.BriefRevision++ },
		"config":  func(p *CanvasActionProposalV1) { p.ModelConfigurationID = strings.Repeat("b", 64) },
		"price":   func(p *CanvasActionProposalV1) { p.Quote.Credits++ },
		"version": func(p *CanvasActionProposalV1) { p.Quote.Version = "new-price" },
		"prompt":  func(p *CanvasActionProposalV1) { p.Request.Goal = "其他正文" },
		"budget":  func(p *CanvasActionProposalV1) { p.Request.Budget.MaxImages = 2 },
		"size":    func(p *CanvasActionProposalV1) { p.Request.Size = "1536x864" },
	} {
		t.Run(name, func(t *testing.T) {
			var changed CanvasActionProposalV1
			if err := json.Unmarshal(marshal(base), &changed); err != nil {
				t.Fatal(err)
			}
			mutate(&changed)
			if canvasGenerationQuoteToken(changed) == original {
				t.Fatal("quote token omitted changed frozen material")
			}
		})
	}
	for _, name := range []string{"canvas.object.propose", "canvas.generation.quote", "canvas.generation.propose"} {
		if canvasActionName(strings.ReplaceAll(name, ".", "_")) != name {
			t.Fatal("action catalog wire mismatch", name)
		}
	}
	for _, ordinary := range []string{"窗边局部特写，生成一张新图片", "画面局部细节清晰"} {
		if canvasImageEditIntent.MatchString(ordinary) {
			t.Fatal("ordinary image detail was mistaken for input-image editing", ordinary)
		}
	}
	for _, editing := range []string{"局部重绘", "局部修改", "局部编辑", "局部修复", "局部擦除", "根据这张图生成一张图片"} {
		if !canvasImageEditIntent.MatchString(editing) {
			t.Fatal("reference/edit intent escaped the plain-image boundary", editing)
		}
	}
}

func TestCanvasActionsPGQuotesAndProposalsStayInOriginalReviewFlow(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("准备一张全新图片的真实原文")
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET type='image',title='current image target' WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	var providerCalls, sinks atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: provider.URL + "/v1/images/generations", Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}, ImageProtocol: "minimax", Client: provider.Client()}
	a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		sinks.Add(1)
		return "", fmt.Errorf("proposal must not reach sink")
	}
	service := personalTestService(t, a, principal)
	makeParent := func(goal string) Run {
		t.Helper()
		response := personalHTTP(t, service, "POST", "/canvas-agent/runs", map[string]any{"id": uuid.NewString(), "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": target, "instruction": goal, "mode": "general"}, "")
		if response.Code != 202 {
			t.Fatal("V2 parent admission", response.Code, response.Body.String())
		}
		var parent Run
		if err := json.Unmarshal(response.Body.Bytes(), &parent); err != nil {
			t.Fatal(err)
		}
		if parent.CanvasAgent == nil || parent.CanvasAgent.SchemaVersion != 2 {
			t.Fatal("new action fixture must use server-owned V2 binding")
		}
		parent, err := a.Repo.Transition(ctx, parent.ID, Running, "")
		if err != nil {
			t.Fatal(err)
		}
		return parent
	}
	parent := makeParent("请为当前画面生成一张图片")
	call := canvasToolTestCall("canvas.generation.propose", map[string]any{"prompt": "全新图片，雨夜码头与一盏灯。", "model": "image-01", "size": "1536x864"})
	call.ID = "image-proposal-original-call"
	message, err := a.executeCanvasActionTool(ctx, parent, call)
	if err != nil {
		t.Fatal(err)
	}
	var proposal CanvasActionProposalV1
	if err = json.Unmarshal([]byte(message.Content), &proposal); err != nil {
		t.Fatal(err)
	}
	if proposal.Kind != "image_generation" || proposal.ParentRunID != parent.ID || proposal.TargetObjectID != target || proposal.TargetRevision != 1 || proposal.BriefRevision < 1 || proposal.GenerationStarted || proposal.Written || proposal.ReferencesConsumed || !proposal.RequiresConfirmation || proposal.Request == nil || proposal.Request.ID != proposal.ChildRunID || proposal.Request.SessionID != proposal.ChildRunID || proposal.Request.Goal != proposal.Prompt || proposal.Request.ImageCapabilityID != "image.generate" || proposal.Request.Budget != canvasImageBudget() || proposal.Quote == nil || proposal.Quote.Credits != 25 || proposal.Quote.Estimate || proposal.QuoteToken != canvasGenerationQuoteToken(proposal) {
		t.Fatal("proposal widened or misrepresented frozen request", message.Content)
	}
	again, err := a.executeCanvasActionTool(ctx, parent, call)
	if err != nil || again.Content != message.Content {
		t.Fatal("same original tool call did not converge", err)
	}
	quoteCall := canvasToolTestCall("canvas.generation.quote", map[string]any{"prompt": proposal.Prompt, "model": proposal.Model, "size": proposal.Size})
	quoted, err := a.executeCanvasActionTool(ctx, parent, quoteCall)
	if err != nil {
		t.Fatal(err)
	}
	var quote struct {
		Kind     string             `json:"kind"`
		Quote    QuotePreviewResult `json:"quote"`
		Started  bool               `json:"generationStarted"`
		Reserved bool               `json:"creditsReserved"`
	}
	if err = json.Unmarshal([]byte(quoted.Content), &quote); err != nil || quote.Kind != "image_quote" || quote.Quote.Credits != proposal.Quote.Credits || quote.Started || quote.Reserved {
		t.Fatal("preview quote did not use ordinary price rule", err, quoted.Content)
	}
	persist := func(parent Run, step int, result gateway.Result) {
		t.Helper()
		render, err := a.Repo.compileCanvasAgent(ctx, parent)
		if err != nil {
			t.Fatal(err)
		}
		attempt := Attempt{OperationID: fmt.Sprintf("%s-step-%04d", parent.ID, step), RunID: parent.ID, Step: step, Status: "dispatching", Render: render, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: parent.Budget.MaxOutputTokens, Messages: render.Messages, Tools: canvasAgentSchemas(parent.Scope)}}
		if owned, err := a.Repo.PrepareAttempt(ctx, parent, attempt); err != nil || !owned {
			t.Fatal("ordinary attempt admission", owned, err)
		}
		attempt.Status, attempt.Result = "succeeded", result
		if err = a.Repo.Settle(ctx, attempt); err != nil {
			t.Fatal(err)
		}
	}
	persist(parent, 1, gateway.Result{ToolCalls: []gateway.ToolCall{call}, ToolMessages: []gateway.Message{message}})
	loaded, err := a.Repo.GetCanvasGenerationProposal(ctx, parent, proposal.ID)
	if err != nil || !reflect.DeepEqual(loaded, proposal) {
		t.Fatal("proposal was not recovered from original durable tool receipt", err)
	}
	changed := call
	changed.Function.Arguments = string(marshal(map[string]any{"prompt": "替换原提案正文", "model": "image-01", "size": "1536x864"}))
	if _, err = a.executeCanvasActionTool(ctx, parent, changed); err == nil {
		t.Fatal("same tool identity replaced its persisted proposal")
	}
	secondImageCall := call
	secondImageCall.ID = "different-image-proposal-call"
	if _, err = a.executeCanvasActionTool(ctx, parent, secondImageCall); err == nil {
		t.Fatal("one-image request created a second proposal with another tool identity")
	}
	if _, err = a.Repo.CanvasGenerationCreateRequest(ctx, a.Gateway, parent, proposal.ID, proposal.QuoteToken); err == nil {
		t.Fatal("unfinished parent authorized image execution")
	}
	persist(parent, 2, gateway.Result{Text: `{"reply":"单张图片提案已准备，请核对报价后明确确认。","proposal":null,"issues":[]}`})
	parent, err = a.Repo.Transition(ctx, parent.ID, Succeeded, "")
	if err != nil {
		t.Fatal(err)
	}
	request, err := a.Repo.CanvasGenerationCreateRequest(ctx, a.Gateway, parent, proposal.ID, proposal.QuoteToken)
	if err != nil || request.ID != proposal.ChildRunID || request.SessionID != proposal.ChildRunID || request.Goal != proposal.Prompt || request.Budget != canvasImageBudget() || request.ImageCapabilityID != "image.generate" || request.ImageProvider != "" || request.CanvasAgent != nil || request.CanvasGeneration == nil {
		t.Fatal("confirmation did not reuse exact ordinary image admission request", err, request.ID)
	}
	if _, err = a.Repo.CanvasGenerationCreateRequest(ctx, a.Gateway, parent, proposal.ID, strings.Repeat("0", 64)); err == nil {
		t.Fatal("replaced quote token was accepted")
	}
	changedGateway := *a.Gateway
	changedGateway.Image.Endpoint = provider.URL + "/different/images/generations"
	if _, err = a.Repo.CanvasGenerationCreateRequest(ctx, &changedGateway, parent, proposal.ID, proposal.QuoteToken); err == nil {
		t.Fatal("changed provider configuration kept old approval")
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE briefs SET revision=revision+1 WHERE project_id=$1 AND branch_id=$2`, project.ID, project.BranchID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.CanvasGenerationCreateRequest(ctx, a.Gateway, parent, proposal.ID, proposal.QuoteToken); err == nil {
		t.Fatal("changed brief kept old approval")
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE briefs SET revision=revision-1 WHERE project_id=$1 AND branch_id=$2`, project.ID, project.BranchID); err != nil {
		t.Fatal(err)
	}
	t.Run("discussion and reference inputs do not become generation", func(t *testing.T) {
		for _, goal := range []string{"看看这张画面还能怎么改", "不要生成图片，只讨论报价", "请根据这张图生成一张图片", "请生成两张图片"} {
			other := makeParent(goal)
			if _, err := a.executeCanvasActionTool(ctx, other, call); err == nil {
				t.Fatal("non-single-image intent gained a generation proposal", goal)
			}
		}
	})
	t.Run("text proposal is only a review receipt", func(t *testing.T) {
		other := makeParent("请修改当前标题和描述")
		textCall := canvasToolTestCall("canvas.object.propose", map[string]any{"title": "新的标题", "prompt": "新的完整描述，等待作者审阅。"})
		message, err := a.executeCanvasActionTool(ctx, other, textCall)
		if err != nil {
			t.Fatal(err)
		}
		var value CanvasActionProposalV1
		if err = json.Unmarshal([]byte(message.Content), &value); err != nil || value.Kind != "object_text" || value.TargetObjectID != target || value.Written || value.GenerationStarted || value.Request != nil {
			t.Fatal("text proposal executed a write", err, message.Content)
		}
		var title string
		if err = store.Pool.QueryRow(ctx, `SELECT title FROM creative_entities WHERE id=$1`, target).Scan(&title); err != nil || title != "current image target" {
			t.Fatal("proposal changed real title", title, err)
		}
	})
	t.Run("named no-reference model keeps its exact original route", func(t *testing.T) {
		a.Gateway.QwenImage = gateway.Channel{Endpoint: provider.URL + "/v1/qwen/generations", Model: "qwen-image-3.0-pro", APIKey: "synthetic-qwen", AllowHTTP: true}
		other := makeParent("请为当前画面生成一张图片")
		namedCall := canvasToolTestCall("canvas.generation.propose", map[string]any{"prompt": "全新人物画面，无需任何输入图片。", "model": "qwen-image-3.0-pro", "size": "1024x1024"})
		message, err := a.executeCanvasActionTool(ctx, other, namedCall)
		if err != nil {
			t.Fatal(err)
		}
		var named CanvasActionProposalV1
		if err = json.Unmarshal([]byte(message.Content), &named); err != nil || named.Request == nil || named.Request.ImageProvider != "qwen-image-3.0-pro" || named.Request.ImageCapabilityID != "" || named.Quote == nil || named.Quote.Credits < 1 || named.Quote.Lines[0].Model != named.Model {
			t.Fatal("named model fell back to ordinary model", err, message.Content)
		}
		persist(other, 1, gateway.Result{ToolCalls: []gateway.ToolCall{namedCall}, ToolMessages: []gateway.Message{message}})
		persist(other, 2, gateway.Result{Text: `{"reply":"具名模型提案等待确认。","proposal":null,"issues":[]}`})
		other, err = a.Repo.Transition(ctx, other.ID, Succeeded, "")
		if err != nil {
			t.Fatal(err)
		}
		request, err := a.Repo.CanvasGenerationCreateRequest(ctx, a.Gateway, other, named.ID, named.QuoteToken)
		if err != nil || request.ImageProvider != named.Model || request.ImageCapabilityID != "" || request.CanvasGeneration == nil || request.CanvasGeneration.ModelConfigurationID != named.ModelConfigurationID {
			t.Fatal("named proposal approval changed its frozen adapter", err)
		}
	})
	t.Run("downgraded author cannot prepare a paid proposal", func(t *testing.T) {
		other := makeParent("请为当前画面生成一张图片")
		if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, principal.WorkspaceID, principal.UserID); err != nil {
			t.Fatal(err)
		}
		_, proposalErr := a.executeCanvasActionTool(ctx, other, call)
		if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, principal.WorkspaceID, principal.UserID); err != nil {
			t.Fatal(err)
		}
		if proposalErr == nil {
			t.Fatal("old parent binding bypassed current editor permission")
		}
	})
	var children, assets, takes int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE id=$1),(SELECT count(*) FROM assets),(SELECT count(*) FROM takes)`, proposal.ChildRunID).Scan(&children, &assets, &takes); err != nil || children != 0 || assets != 0 || takes != 0 || providerCalls.Load() != 0 || sinks.Load() != 0 {
		t.Fatal("quote or proposal created paid execution or media", children, assets, takes, providerCalls.Load(), sinks.Load(), err)
	}
	t.Run("explicit approval uses ordinary admission and target race is fenced", func(t *testing.T) {
		admit := func(request CreateRunRequest) *httptest.ResponseRecorder {
			r := httptest.NewRequest("POST", "/runs", nil)
			w := httptest.NewRecorder()
			service.createRunRequest(w, r, request)
			return w
		}
		accepted := admit(request)
		if accepted.Code != 202 {
			t.Fatal("explicit approved request did not pass original image admission", accepted.Code, accepted.Body.String())
		}
		child, err := a.Repo.Get(ctx, proposal.ChildRunID)
		if err != nil || child.CanvasGeneration == nil || child.CanvasAgent != nil || child.Scope.AllowGeneration != true || child.Modality != "image" || child.Budget != canvasImageBudget() || child.CanvasGeneration.QuoteToken != proposal.QuoteToken {
			t.Fatal("ordinary image child lost its reviewed source binding", err)
		}
		for _, kind := range []string{"steer", "material"} {
			response := personalHTTP(t, service, "POST", "/runs/"+child.ID+"/inputs", Input{MessageID: uuid.NewString(), Kind: kind, Text: "改变已确认图片正文", ExpectedPlanRevision: child.PlanRevision}, "")
			if response.Code < 400 || response.Code >= 500 {
				t.Fatal("approved frozen image request accepted mutable input", kind, response.Code, response.Body.String())
			}
		}
		unchanged, err := a.Repo.Get(ctx, child.ID)
		if err != nil || unchanged.Goal != child.Goal || unchanged.PlanRevision != child.PlanRevision || !reflect.DeepEqual(unchanged.CanvasGeneration, child.CanvasGeneration) {
			t.Fatal("rejected image steer/material mutated original reviewed request", err)
		}
		t.Run("actual worker quote must match reviewed model and pricelist", func(t *testing.T) {
			workerRequest := gateway.Request{Modality: "image", Count: 1, Size: child.Size, MaxOutputTokens: child.Budget.MaxOutputTokens, Messages: []gateway.Message{{Role: "user", Content: "compiled project context plus original prompt"}}}
			if err := a.checkCanvasGenerationQuote(ctx, child, workerRequest); err != nil {
				t.Fatal("unchanged actual worker quote was rejected", err)
			}
			wrong := workerRequest
			wrong.Count = 2
			if err := a.checkCanvasGenerationQuote(ctx, child, wrong); err == nil {
				t.Fatal("actual worker changed reviewed output count")
			}
			changedGateway := *a.Gateway
			changedGateway.Image.Model = "qwen-image-3.0"
			changedActivities := *a
			changedActivities.Gateway = &changedGateway
			if err := changedActivities.checkCanvasGenerationQuote(ctx, child, workerRequest); err == nil {
				t.Fatal("actual worker used another current model after approval")
			}
			var saved []byte
			if err := store.Pool.QueryRow(ctx, `SELECT result FROM runtime_attempts WHERE run_id=$1 AND step=1`, parent.ID).Scan(&saved); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := store.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=$2 WHERE run_id=$1 AND step=1`, parent.ID, saved); err != nil {
					t.Error("restore original durable receipt", err)
				}
			}()
			for _, field := range []string{"version", "sku", "credits"} {
				var old CanvasActionProposalV1
				if err := json.Unmarshal(marshal(proposal), &old); err != nil {
					t.Fatal(err)
				}
				switch field {
				case "version":
					old.Quote.Version = "previous-price-version"
				case "sku":
					old.Quote.Lines[0].SKU = "previous-image-sku"
				case "credits":
					old.Quote.Credits++
					old.Quote.Lines[0].PerCall++
					old.Quote.Lines[0].Credits++
				}
				old.QuoteToken = canvasGenerationQuoteToken(old)
				var oldResult gateway.Result
				if err := json.Unmarshal(saved, &oldResult); err != nil {
					t.Fatal(err)
				}
				oldResult.ToolMessages[0].Content = string(marshal(old))
				if _, err := store.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=$2 WHERE run_id=$1 AND step=1`, parent.ID, marshal(oldResult)); err != nil {
					t.Fatal(err)
				}
				oldChild := child
				binding := *child.CanvasGeneration
				binding.QuoteToken = old.QuoteToken
				oldChild.CanvasGeneration = &binding
				if err := a.checkCanvasGenerationQuote(ctx, oldChild, workerRequest); err == nil {
					t.Fatal("actual worker accepted changed reviewed price material", field)
				}
			}
		})
		t.Run("approved child remains private in HTTP canvas and personal history", func(t *testing.T) {
			peer := uuid.NewString()
			if _, err := store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'canvas-image-peer','synthetic-unused')`, peer); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), principal.WorkspaceID, peer); err != nil {
				t.Fatal(err)
			}
			if own := personalHTTP(t, service, "GET", "/runs/"+child.ID, nil, ""); own.Code != 200 {
				t.Fatal("original author cannot read approved child", own.Code)
			}
			for _, path := range []string{"/runs/" + child.ID, "/runs/" + child.ID + "/attempts", "/runs/" + child.ID + "/events"} {
				if other := personalHTTP(t, service, "GET", path, nil, peer); other.Code != 404 || strings.Contains(other.Body.String(), child.ID) {
					t.Fatal("peer read private approved child", path, other.Code, other.Body.String())
				}
			}
			listed := personalHTTP(t, service, "GET", "/runs?projectId="+project.ID+"&branchId="+project.BranchID, nil, peer)
			if listed.Code != 200 || strings.Contains(listed.Body.String(), child.ID) {
				t.Fatal("peer history listed private approved child", listed.Code, listed.Body.String())
			}
			peerPrincipal := data.Principal{WorkspaceID: principal.WorkspaceID, UserID: peer, Role: "editor"}
			_, personal := personalTestTurn(t, a, peerPrincipal, "查看当前项目任务状态", project.ID, project.BranchID, target)
			current, err := a.executePersonalTool(ctx, personal, canvasToolTestCall("current_runs_read", map[string]any{}))
			if err != nil || strings.Contains(current.Content, child.ID) {
				t.Fatal("personal task tool leaked private approved child", err, current.Content)
			}
			response := personalHTTP(t, service, "POST", "/canvas-agent/runs", map[string]any{"id": uuid.NewString(), "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": target, "instruction": "查看当前画布的任务状态", "mode": "general"}, peer)
			if response.Code != 202 {
				t.Fatal("peer canvas admission failed", response.Code, response.Body.String())
			}
			var peerRun Run
			if err = json.Unmarshal(response.Body.Bytes(), &peerRun); err != nil {
				t.Fatal(err)
			}
			readCall := canvasToolTestCall("canvas.run.read", map[string]any{"runId": child.ID, "offset": 0, "limit": 1000})
			if _, err = a.Repo.ExecuteCanvasReadTool(ctx, parent, readCall); err != nil {
				t.Fatal("original author cannot inspect approved child through valid canvas read schema", err)
			}
			if _, err = a.Repo.ExecuteCanvasReadTool(ctx, peerRun, readCall); !errors.Is(err, pgx.ErrNoRows) {
				t.Fatal("canvas task tool did not hide another actor's approved child with not-found", err)
			}
			canvasList, err := a.Repo.ExecuteCanvasReadTool(ctx, peerRun, canvasToolTestCall("canvas.runs.list", map[string]any{"cursor": "", "limit": 20}))
			if err != nil || strings.Contains(canvasList.Content, child.ID) {
				t.Fatal("canvas task list leaked private approved child", err, canvasList.Content)
			}
		})
		raceParent := makeParent("请为当前画面生成一张图片")
		raceMessage, err := a.executeCanvasActionTool(ctx, raceParent, call)
		if err != nil {
			t.Fatal(err)
		}
		var raceProposal CanvasActionProposalV1
		if err = json.Unmarshal([]byte(raceMessage.Content), &raceProposal); err != nil {
			t.Fatal(err)
		}
		persist(raceParent, 1, gateway.Result{ToolCalls: []gateway.ToolCall{call}, ToolMessages: []gateway.Message{raceMessage}})
		persist(raceParent, 2, gateway.Result{Text: `{"reply":"新提案等待明确确认。","proposal":null,"issues":[]}`})
		raceParent, err = a.Repo.Transition(ctx, raceParent.ID, Succeeded, "")
		if err != nil {
			t.Fatal(err)
		}
		raceRequest, err := a.Repo.CanvasGenerationCreateRequest(ctx, a.Gateway, raceParent, raceProposal.ID, raceProposal.QuoteToken)
		if err != nil {
			t.Fatal(err)
		}
		_, err = store.Execute(ctx, principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{target: 1}, Payload: marshal(map[string]any{"id": target, "title": "作者在确认与准入之间更新了目标"})})
		if err != nil {
			t.Fatal("real concurrent source update failed", err)
		}
		rejected := admit(raceRequest)
		if rejected.Code < 400 || rejected.Code >= 500 {
			t.Fatal("target change between re-quote and transaction was not rejected", rejected.Code, rejected.Body.String())
		}
		var count int
		if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, raceProposal.ChildRunID).Scan(&count); err != nil || count != 0 {
			t.Fatal("stale approval inserted a child", count, err)
		}
		replay := admit(request)
		if replay.Code != 202 {
			t.Fatal("original approved child could not be recovered after later target edit", replay.Code, replay.Body.String())
		}
		var replayed Run
		if err = json.Unmarshal(replay.Body.Bytes(), &replayed); err != nil || replayed.ID != proposal.ChildRunID || replayed.TargetSnapshot.Revision != 1 {
			t.Fatal("replay changed the original paid target evidence", err)
		}
		if providerCalls.Load() != 0 || sinks.Load() != 0 {
			t.Fatal("admission called a provider before the original worker", providerCalls.Load(), sinks.Load())
		}
	})
}
