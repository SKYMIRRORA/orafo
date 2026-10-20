package workflows

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/types/known/durationpb"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// A new namespace, original Production/Creative workflows, actual PostgreSQL,
// synthetic provider HTTP and real ZIP bytes. No deployed API or paid provider.
func TestResearchMethodLiveOriginalProposalHumanGateAndActualFixedPackage(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("requires isolated PostgreSQL and Temporal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	admin, e := pgxpool.New(ctx, database)
	must(e)
	schema := "research_method_live_" + uuid.NewString()[:8]
	_, e = admin.Exec(ctx, "CREATE SCHEMA "+schema)
	must(e)
	cfg, e := pgxpool.ParseConfig(database)
	must(e)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	must(e)
	defer func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	}()
	store := &data.Store{Pool: pool}
	must(store.Migrate(ctx, filepath.Join("..", "..", "migrations")))
	ss, e := store.Setup(ctx, "research-live-owner", "synthetic-research-password")
	must(e)
	p := ss.Principal
	project, e := store.CreateProject(ctx, p, "真实资料写作合成链", "blank", "")
	must(e)
	scope := harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID}
	sourceText := "原记录写着1.50😀，尚未独立核实。"
	prefix := "UNSELECTED_PRIVATE_PREFIX"
	suffix := "UNSELECTED_PRIVATE_SUFFIX"
	start, end := len([]rune(prefix)), len([]rune(prefix+sourceText))
	source := domain.ResearchMethodSourceRefV1{SourceID: domain.ID(), Label: "合成实际课堂记录", Kind: "provided-text", Selection: domain.ResearchMethodSourceRangeV1{Kind: "range", Start: &start, End: &end, SHA256: domain.ScriptHash(sourceText)}, Provided: &domain.ResearchMethodProvidedTextV1{Text: prefix + sourceText + suffix, Locator: "合成原文"}}
	claimID := domain.ID()
	proposal := domain.ResearchMethodProposalV1{SchemaVersion: 1, Stage: "claims", Claims: &domain.ResearchMethodClaimsProposalV1{Claims: []domain.ResearchMethodProposedClaimV1{{ID: claimID, Kind: "fact", Text: "原记录包含1.50。", Qualification: "仅核对原记录文字，不声称独立事实核验。", Evidence: []domain.ResearchMethodProposedEvidenceV1{{Relation: "supports", SourceID: source.SourceID, Start: start, End: end, Quote: sourceText, OffsetUnit: "unicode_scalar"}}}}, Notes: []string{"原记录之外仍未知。"}}}
	var calls atomic.Int32
	var expected []gateway.Message
	var providerWire json.RawMessage
	release := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	transport := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) != 1 {
			t.Error("second provider POST")
		}
		var request struct {
			Messages  []gateway.Message `json:"messages"`
			MaxTokens int               `json:"max_completion_tokens"`
			Tools     []any             `json:"tools"`
		}
		if e := json.NewDecoder(r.Body).Decode(&request); e != nil {
			t.Error(e)
			return
		}
		raw, _ := json.Marshal(request)
		providerWire = raw
		if !reflect.DeepEqual(request.Messages, expected) || request.MaxTokens != 2048 || len(request.Tools) != 1 || strings.Contains(string(raw), prefix) || strings.Contains(string(raw), suffix) {
			t.Error("actual provider material differs or unselected data leaked")
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		raw, _ = json.Marshal(proposal)
		call := gateway.ToolCall{ID: "research-live-candidate", Type: "function"}
		call.Function.Name = "research_writing_candidate"
		call.Function.Arguments = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": domain.Row{"prompt_tokens": 28, "completion_tokens": 39}})
	}))
	defer transport.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: transport.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}, Client: transport.Client()}
	repo := harness.NewRepository(pool)
	as := &assets.Service{Store: store, Root: t.TempDir()}
	repo.ResearchTextLoader = as.LoadResearchMethodText
	saved, e := harness.ResolveSkill("orafo.research-draft@2.0.0")
	must(e)
	install, ref := domain.ID(), saved.ID+"@"+saved.Version
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		pv, e := repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		must(e)
		enabled, e = repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: project.ID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: pv.ExpectedRevision, PreviewDigest: pv.Digest}, g)
		must(e)
	}
	input := domain.ResearchMethodInputV1{SchemaVersion: 1, Topic: "原课堂观察", Audience: "学习者", Goal: "保留1.50原字面值及尚未核验限制", Language: "中文", Constraints: "不虚构原件外事实", ProtectedText: "1.50", TargetCharacters: 500, MaxSections: 1, Sources: []domain.ResearchMethodSourceRefV1{source}, ModelLimits: domain.ResearchMethodModelLimitsV1{ClaimsTokens: 2048}, Budget: domain.ResearchMethodBudgetV1{MaxProviderOperations: 1, MaxOutputTokens: 2048, MaxLocalOperations: 24, MaxDurationSeconds: 600, MaxConcurrent: 1}}
	in := harness.ResearchMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: project.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: input}
	preview, e := repo.PreviewResearchMethodInvocation(ctx, scope, in, g)
	must(e)
	admission, e := repo.CreateResearchMethodInvocation(ctx, scope, harness.CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, g)
	must(e)
	if admission.State != "accepted" {
		t.Fatal(admission)
	}
	namespace := "research-live-" + domain.ID()
	nc, e := client.NewNamespaceClient(client.Options{HostPort: address})
	must(e)
	e = nc.Register(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: namespace, Description: "Synthetic research original parent workflow", WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	nc.Close()
	must(e)
	tc, e := client.DialContext(ctx, client.Options{HostPort: address, Namespace: namespace})
	must(e)
	defer tc.Close()
	acts := &harness.Activities{Repo: repo, Gateway: g, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, pr string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, pr)
	}
	svc := harness.NewService(pool, tc, g)
	svc.Repo.ResearchTextLoader = as.LoadResearchMethodText
	w := worker.New(tc, TaskQueue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 4})
	RegisterProduction(w, acts)
	w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	must(w.Start())
	defer w.Stop()
	read := func() harness.ResearchMethodProjectionV1 {
		t.Helper()
		r, e := repo.ResearchMethodInvocation(ctx, scope, in.InvocationID)
		must(e)
		return r
	}
	action := func() domain.ResearchMethodActionV1 {
		t.Helper()
		r := read().Record
		return domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: project.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}
	}
	request := domain.ResearchMethodModelRequestV1{Action: action(), SessionID: domain.ID(), Stage: "claims", Instruction: "仅从明确选区提出论断。", WorkingDigest: read().Record.WorkingDigest}
	mp, e := svc.PreviewResearchMethodModel(ctx, scope, request)
	must(e)
	expected = mp.Render.Messages
	model, e := svc.CreateResearchMethodModel(ctx, scope, harness.CreateResearchMethodModelV1{Request: request, ExpectedPreviewDigest: mp.Digest})
	must(e)
	if model.State != "applied" {
		t.Fatal(model)
	}
	parentID := "orafo-plan-" + in.InvocationID
	defer tc.TerminateWorkflow(context.Background(), parentID, "", "synthetic cleanup")
	defer tc.TerminateWorkflow(context.Background(), "orafo-production-task-"+mp.RunID, "", "synthetic cleanup")
	defer tc.TerminateWorkflow(context.Background(), "orafo-run-"+mp.RunID, "", "synthetic cleanup")
	must(svc.ProductionDispatchOnce(ctx))
	wait := func(check func(harness.ResearchMethodProjectionV1) bool) harness.ResearchMethodProjectionV1 {
		t.Helper()
		for {
			r := read()
			if check(r) {
				return r
			}
			// The deployed service delivers committed controls through the original
			// outbox loop. Exercise that same transport in this isolated test.
			must(svc.DispatchOnce(ctx))
			must(svc.ProductionDispatchOnce(ctx))
			select {
			case <-ctx.Done():
				t.Fatalf("workflow timeout: %v state=%s reason=%s", ctx.Err(), r.Record.State, r.Record.Reason)
				return r
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	wait(func(harness.ResearchMethodProjectionV1) bool { return calls.Load() == 1 })
	paused, e := svc.ControlResearchMethod(ctx, scope, harness.ResearchMethodControlV1{Action: action(), Kind: "pause", Reason: "保留在途原请求，等待原提案"})
	must(e)
	if paused.State != "applied" {
		t.Fatal(paused)
	}
	close(release)
	released = true
	wait(func(r harness.ResearchMethodProjectionV1) bool {
		return len(r.Generations) == 1 && r.Generations[0].Candidate != nil
	})
	resumed, e := svc.ControlResearchMethod(ctx, scope, harness.ResearchMethodControlV1{Action: action(), Kind: "resume", Reason: "继续同一制作，不重新请求模型"})
	must(e)
	if resumed.State != "applied" {
		t.Fatal(resumed)
	}
	ready := wait(func(r harness.ResearchMethodProjectionV1) bool {
		return len(r.Generations) == 1 && r.Generations[0].State == "succeeded"
	})
	if calls.Load() != 1 || len(ready.Record.Working.Claims) != 0 || ready.Record.Working.Draft != nil {
		t.Fatal("model bypassed human gate")
	}
	candidate := ready.Generations[0].Candidate
	if candidate == nil || !reflect.DeepEqual(candidate.Proposal, proposal) {
		t.Fatal("actual candidate changed")
	}
	resolved, e := proposal.Claims.Claims[0].Resolve(ready.Record.CurrentPlan.Sources)
	must(e)
	edit := func(in domain.ResearchMethodEditRequestV1) {
		t.Helper()
		pv, e := store.PreviewResearchMethodEdit(ctx, p, project.ID, in)
		must(e)
		out, e := store.CommitResearchMethodEdit(ctx, p, project.ID, pv)
		must(e)
		if out.State != "applied" {
			t.Fatal(out)
		}
	}
	edit(domain.ResearchMethodEditRequestV1{Action: action(), Kind: "claims.commit", Claims: &domain.ResearchMethodClaimsCommitV1{Claims: []domain.ResearchMethodClaimV1{resolved}, Decisions: []domain.ResearchMethodClaimDecisionV1{{ClaimID: resolved.ID, Verdict: "source-supported", Reason: "已对照原选区，只有文字支持，不代表独立核真"}}, Confirmed: true}})
	r := read().Record
	check, e := domain.CheckResearchMethodClaimsV1(r.Working.Claims, r.Working.ClaimReviews, r.CurrentPlan.Sources, false)
	must(e)
	section := domain.ID()
	outline := domain.ResearchMethodOutlineV1{SchemaVersion: 1, SourcesDigest: check.SourcesDigest, ClaimsCheckDigest: check.Digest, Title: "课堂原记录与未知", Sections: []domain.ResearchMethodOutlineSectionV1{{ID: section, Title: "记录范围", Purpose: "保留边界", ClaimIDs: []string{claimID}}}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{}}
	edit(domain.ResearchMethodEditRequestV1{Action: action(), Kind: "outline.commit", Outline: &domain.ResearchMethodOutlineCommitV1{Outline: outline, Confirmed: true, Reason: "已完整核对结构"}})
	paragraph := domain.ResearchMethodParagraphV1{ID: domain.ID(), Text: "原记录写着1.50😀，尚未独立核实。本文仅呈现原记录的文字，不增加因果结论。"}
	textRequest := domain.ResearchMethodSectionRequestV1{Action: action(), SectionID: section, Paragraphs: []domain.ResearchMethodParagraphV1{paragraph}, Confirmed: true, Reason: "明确保存当前段落，全文仍待核对"}
	textPlan, e := store.PreviewResearchMethodText(ctx, p, project.ID, textRequest)
	must(e)
	textReceipt, e := store.ExecuteResearchMethodText(ctx, p, project.ID, textPlan, nil)
	must(e)
	if textReceipt.State != "applied" {
		t.Fatal(textReceipt)
	}
	r = read().Record
	if r.Working.DraftReview != nil {
		t.Fatal("save auto reviewed")
	}
	block := r.Working.Draft.Text.Document.Blocks[0]
	pin := r.Working.Draft.Text
	anchor := domain.ScriptAnchor{SourceScriptID: pin.ScriptID, SourceBranchID: project.BranchID, ScriptRevision: pin.Revision, BlockID: block.ID, BlockContentRevision: block.ContentRevision, BlockSHA256: domain.ScriptHash(block.Text), Start: 0, End: len([]rune(sourceText)), OffsetUnit: "unicode_scalar", Quote: sourceText, SHA256: domain.ScriptHash(sourceText)}
	edit(domain.ResearchMethodEditRequestV1{Action: action(), Kind: "draft.review", Draft: &domain.ResearchMethodDraftCommitV1{BeforeDraftDigest: domain.ResearchMethodDraftDigestV1(*r.Working.Draft), Claims: []domain.ResearchMethodClaimPlacementV1{{ClaimID: claimID, Anchor: anchor}}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{}, CoverageReviewed: true, LimitsReviewed: true, Reason: "逐字读完已保存全文和来源边界"}})
	packageRequest := domain.ResearchMethodPackageRequestV1{Action: action(), Name: "课堂记录固定稿", Version: "1.0.0", Confirmed: true, Reason: "明确固定当前稿及证据，非公开发布"}
	packagePlan, e := store.PreviewResearchMethodPackage(ctx, p, project.ID, packageRequest)
	must(e)
	rc, e := store.ReserveResearchMethodPackage(ctx, p, project.ID, packagePlan)
	must(e)
	if rc.State != "received" {
		t.Fatal(rc)
	}
	must(as.PrepareResearchMethodPackage(ctx, p, project.ID, packagePlan))
	pub, e := store.ExecuteResearchMethodPackage(data.WithResearchMethodArchiveVerifier(ctx, as.VerifyResearchMethodArchive), p, project.ID, packagePlan, nil)
	must(e)
	if pub.State != "applied" {
		t.Fatal(pub)
	}
	finished := wait(func(r harness.ResearchMethodProjectionV1) bool { return r.Record.State == string(harness.Succeeded) })
	must(tc.GetWorkflow(ctx, parentID, "").Get(ctx, nil))
	original, e := repo.Get(ctx, mp.RunID)
	must(e)
	if original.State != harness.Succeeded || original.Result.Outcome != "research_method_candidate" {
		t.Fatal("old candidate overwritten", original)
	}
	var attempts, plans, tasks int
	must(pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM production_plans),(SELECT count(*) FROM production_tasks)`).Scan(&attempts, &plans, &tasks))
	if attempts != 1 || plans != 1 || tasks != 0 || calls.Load() != 1 {
		t.Fatal("duplicate scheduler/request", attempts, plans, tasks, calls.Load())
	}
	fixed, e := store.ResearchMethodPackage(ctx, p, project.ID, project.BranchID, in.InvocationID, packagePlan.PackageID)
	must(e)
	file, e := as.Resolve(ctx, p, fixed.AssetID)
	must(e)
	zipBytes, e := os.ReadFile(file)
	must(e)
	if domain.ScriptHash(string(zipBytes)) != fixed.SHA256 || int64(len(zipBytes)) != fixed.Size || bytes.Contains(zipBytes, []byte(prefix)) || bytes.Contains(zipBytes, []byte(suffix)) {
		t.Fatal("actual package bytes/privacy")
	}
	got, e := store.ResearchMethodPackageReceipt(ctx, p, project.ID, project.BranchID, in.InvocationID, packageRequest.Action.MessageID)
	must(e)
	if !reflect.DeepEqual(got, pub) {
		t.Fatal("package GET changed after workflow completion")
	}
	if out := os.Getenv("ORAFO_RESEARCH_WIRE"); out != "" {
		must(os.MkdirAll(out, 0700))
		proof := domain.Row{"namespace": namespace, "parentWorkflowId": parentID, "childRunId": mp.RunID, "providerCalls": calls.Load(), "attempts": attempts, "productionPlans": plans, "legacyProductionTasks": tasks, "projection": finished, "package": fixed, "providerRequest": providerWire}
		b, e := json.MarshalIndent(proof, "", "  ")
		must(e)
		must(os.WriteFile(filepath.Join(out, "live-workflow-proof.json"), b, 0600))
	}
}
