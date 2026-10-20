package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestResearchMethodRuntimeHTTPActualDroppedModelReplyOnlyOriginalGETAndSourceWithdrawal(t *testing.T) {
	f, in, calls := researchRuntimeHTTPFixture(t)
	ctx := context.Background()
	original := []byte("合成资料😀：记录1.50，但没有独立核验。")
	asset, _, e := f.api.Assets.RegisterOperation(ctx, f.actor, f.project.ID, "", domain.ID(), "合成来源.txt", "text/plain", bytes.NewReader(original))
	if e != nil {
		t.Fatal(e)
	}
	in.Input.Sources = []domain.ResearchMethodSourceRefV1{{SourceID: domain.ID(), Label: "原课堂资料", Kind: "text-asset", Selection: domain.ResearchMethodSourceRangeV1{Kind: "full"}, Asset: &domain.ResearchMethodAssetSourceV1{AssetID: asset.ID, SHA256: asset.SHA256, Size: asset.Size, Name: asset.Name}}}
	in.Input.NoSources = false
	in.Input.ModelLimits.ClaimsTokens = 2048
	in.Input.Budget.MaxProviderOperations = 1
	in.Input.Budget.MaxOutputTokens = 2048
	base := "/api/v1/projects/" + f.project.ID + "/research-methods"
	run := base + "/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	var preview harness.ResearchMethodPreviewV1
	researchHTTPDecode(t, f, "POST", base+"/preview", in, &preview, "")
	create := harness.CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	researchHTTPDecode(t, f, "POST", base+"/invocations", create, nil, "")
	var view harness.ResearchMethodProjectionV1
	researchHTTPDecode(t, f, "GET", run+q, nil, &view, "")
	model := domain.ResearchMethodModelRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: in.BranchID, ExpectedRevision: view.Record.Revision, SourcesDigest: view.Record.CurrentPlan.SourcesDigest}, SessionID: domain.ID(), Stage: "claims", Instruction: "只引用原文，不宣称自动核真。", WorkingDigest: view.Record.WorkingDigest}
	var modelPreview harness.ResearchMethodModelPreviewV1
	researchHTTPDecode(t, f, "POST", run+"/model-preview", model, &modelPreview, "http-model-preview")
	var posts atomic.Int32
	responses := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == run+"/model" {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("original upstream %d %s", rr.Code, rr.Body.String())
			}
			responses <- append([]byte{}, rr.Body.Bytes()...)
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			c.Close()
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	submit := harness.CreateResearchMethodModelV1{Request: model, ExpectedPreviewDigest: modelPreview.Digest}
	body, _ := json.Marshal(submit)
	req, _ := http.NewRequest("POST", server.URL+run+"/model", bytes.NewReader(body))
	req.AddCookie(f.cookie)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", f.csrf)
	response, e := server.Client().Do(req)
	if e == nil {
		response.Body.Close()
		t.Fatal("lost response was not lost")
	}
	accepted := <-responses
	before := researchHTTPHashes(t, f)
	req, _ = http.NewRequest("GET", server.URL+run+"/receipts/model/"+model.Action.MessageID+q, nil)
	req.AddCookie(f.cookie)
	response, e = server.Client().Do(req)
	if e != nil {
		t.Fatal(e)
	}
	recovered, e := io.ReadAll(response.Body)
	response.Body.Close()
	if e != nil || response.StatusCode != 200 || !bytes.Equal(accepted, recovered) || posts.Load() != 1 || calls.Load() != 0 || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("lost receipt issued another mutation or changed proof", e)
	}
	researchSourceWire(t, "http-model-applied", json.RawMessage(recovered))
	researchSourceWire(t, "http-model-applied-request", submit)
	var got harness.ResearchMethodModelReceiptV1
	if e = json.Unmarshal(recovered, &got); e != nil || got.State != "applied" {
		t.Fatal(e, got)
	}
	before = researchHTTPHashes(t, f)
	svc := f.api.DomainMethods
	f.api.DomainMethods = nil
	unavailable := request(f.api, "GET", run+"/receipts/model/"+model.Action.MessageID+q, nil, f.cookie, f.csrf)
	asRow(t, unavailable, 503)
	f.api.DomainMethods = svc
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("503 made changes")
	}
	researchSourceWire(t, "http-recovery-unavailable", json.RawMessage(unavailable.Body.Bytes()))
	// The metadata is not the file: corrupt actual original bytes, then both GET
	// and exact accepted-POST replay must refuse cached source/render disclosure.
	file, e := f.api.Assets.Resolve(ctx, f.actor, asset.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, []byte("withdrawn synthetic original"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{run + q, run + "/admission" + q, run + "/receipts/model/" + model.Action.MessageID + q} {
		r := request(f.api, "GET", path, nil, f.cookie, f.csrf)
		if r.Code == 200 || bytes.Contains(r.Body.Bytes(), original) || bytes.Contains(r.Body.Bytes(), []byte(`"reviewContext"`)) {
			t.Fatal("cached withdrawn original escaped", path, r.Code)
		}
	}
	replay := request(f.api, "POST", run+"/model", submit, f.cookie, f.csrf)
	if replay.Code == 200 || bytes.Contains(replay.Body.Bytes(), original) {
		t.Fatal("accepted POST replay disclosed withdrawn source")
	}
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) || calls.Load() != 0 || posts.Load() != 1 {
		t.Fatal("withdrawal check mutated original plan/provider")
	}
}
