package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"testing"
)

func TestResearch201HTTPExplicitVersionPreviewOriginalReceipt(t *testing.T) {
	f, in, calls := researchRuntimeHTTPFixture(t)
	ctx := context.Background()
	svc := f.api.DomainMethods
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	ref := "orafo.research-draft@2.0.1"
	install := domain.ID()
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, svc.Gateway)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, svc.Gateway)
		if e != nil {
			t.Fatal(e)
		}
	}
	in.SkillRef = ref
	in.MethodSelection = harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}
	in.Input.ModelLimits.ClaimsTokens = 2048
	in.Input.Budget.MaxProviderOperations = 1
	in.Input.Budget.MaxOutputTokens = 2048
	base := "/api/v1/projects/" + f.project.ID + "/research-methods"
	run := base + "/invocations/" + in.InvocationID
	var p harness.ResearchMethodPreviewV1
	researchHTTPDecode(t, f, "POST", base+"/preview", in, &p, "research201-http-invocation-preview")
	researchHTTPDecode(t, f, "POST", base+"/invocations", harness.CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, nil, "")
	var view harness.ResearchMethodProjectionV1
	researchHTTPDecode(t, f, "GET", run+"?branchId="+in.BranchID, nil, &view, "")
	model := domain.ResearchMethodModelRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: in.BranchID, ExpectedRevision: view.Record.Revision, SourcesDigest: view.Record.CurrentPlan.SourcesDigest}, SessionID: domain.ID(), Stage: "claims", Instruction: "仅作者观点提案，无资料不得宣称已核真。", WorkingDigest: view.Record.WorkingDigest}
	var preview harness.ResearchMethodModelPreviewV1
	researchHTTPDecode(t, f, "POST", run+"/model-preview", model, &preview, "research201-http-model-preview")
	if preview.Selection.Compiler != "orafo-research-material-v2.0.1" || preview.Render.Compiler != preview.Selection.Compiler {
		t.Fatal("new fixed compiler omitted")
	}
	create := harness.CreateResearchMethodModelV1{Request: model, ExpectedPreviewDigest: preview.Digest}
	post := researchHTTPDecode(t, f, "POST", run+"/model", create, nil, "research201-http-model-applied")
	before := researchHTTPHashes(t, f)
	get := researchHTTPDecode(t, f, "GET", run+"/receipts/model/"+model.Action.MessageID+"?branchId="+in.BranchID, nil, nil, "research201-http-model-restored")
	if !bytes.Equal(post, get) || calls.Load() != 0 {
		t.Fatal("original receipt differs or admission dispatched")
	}
	var bad map[string]any
	b, _ := json.Marshal(model)
	_ = json.Unmarshal(b, &bad)
	bad["compiler"] = "orafo-research-material-v1"
	r := request(f.api, "POST", run+"/model-preview", bad, f.cookie, f.csrf)
	if r.Code != 400 {
		t.Fatal("client switched compiler", r.Code)
	}
	after := researchHTTPHashes(t, f)
	for k, v := range before {
		if after[k] != v {
			t.Fatal("read/invalid override wrote", k)
		}
	}
}
