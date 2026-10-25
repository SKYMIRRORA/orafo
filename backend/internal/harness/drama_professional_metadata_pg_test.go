package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

// Legal registered JSON numbers must survive a real frozen read exactly. A
// changed source remains a conflict even if its entity revision is unchanged.
func TestDramaProfessionalPGMetadataNumbersPreservedAndChangesReject(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	target := create("核对原资料中的精确尺寸与登记编号，不制作媒体。")
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "this preparation must not dispatch", http.StatusInternalServerError)
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	const original = `{"fraction":0.125,"preciseId":9007199254740993,"measured":1.2300}`
	if _, err = store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2::jsonb WHERE id=$1`, target, original); err != nil {
		t.Fatal(err)
	}
	var registered []byte
	if err = store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, target).Scan(&registered); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(registered), "9007199254740993") || !strings.Contains(string(registered), "0.125") || !strings.Contains(string(registered), "1.2300") {
		t.Fatal("PostgreSQL did not retain the intended numeric fixture")
	}
	professionalPublish(t, store, principal, "asset_coordinator")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "professional.asset_coordinator"), configuration)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.Resources) != 1 || prepared.Resources[0].Digest == "" || prepared.InputDigest == "" || prepared.Frozen.Properties["registeredMetadataJson"] != string(registered) {
		t.Fatal("registered metadata was dropped, rounded or given an empty digest")
	}
	binding := DramaTaskBinding{TaskType: prepared.Request.TaskType, InputDigest: prepared.InputDigest, CreativeTeam: prepared.CreativeTeam, Resources: prepared.Resources}
	raw, err := dramaProfessionalRead(binding, marshal(map[string]any{"inputRefId": "professional-source"}), "metadata-read")
	if err != nil {
		t.Fatal(err)
	}
	var read struct {
		Data struct {
			RegisteredPropertiesJSON string `json:"registeredPropertiesJson"`
		} `json:"data"`
	}
	if err = json.Unmarshal(raw, &read); err != nil || read.Data.RegisteredPropertiesJSON != string(registered) {
		t.Fatal("frozen tool read changed registered decimal or large integer bytes", err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=jsonb_set(properties,'{fraction}','0.126'::jsonb) WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	_, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: prepared.Request.Budget.MaxSteps, ApproveOutputTokensPerCall: prepared.Request.Budget.MaxOutputTokens}, configuration)
	if err == nil || !strings.Contains(err.Error(), "DRAMA_SOURCE_CONFLICT") {
		t.Fatal("changed registered metadata was admitted under the original preparation", err)
	}
	var plans int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&plans); err != nil || plans != 0 || calls.Load() != 0 {
		t.Fatal("source conflict created a plan or dispatched a provider", plans, calls.Load(), err)
	}
}

func TestDramaProfessionalPGMetadataChangeAfterMeterBlocksSend(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	target := create("按登记尺寸编写文字资产方案；来源变更须先停止发送。")
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties='{"width":0.125,"preciseId":9007199254740993}'::jsonb WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "source guard must prevent this dispatch", http.StatusInternalServerError)
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	professionalPublish(t, store, principal, "asset_coordinator")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "professional.asset_coordinator"), configuration)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "isolated metadata final-send fixture"); err != nil {
		t.Fatal(err)
	}
	var meterCalled atomic.Bool
	meter := &councilRevokingMeter{revoke: func() {
		meterCalled.Store(true)
		if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=jsonb_set(properties,'{width}','0.126'::jsonb),revision=revision+1 WHERE id=$1`, target); err != nil {
			t.Fatal(err)
		}
	}}
	a.Meter = meter
	result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || result.Outcome != "failed" || calls.Load() != 0 || !meterCalled.Load() || meter.released != 1 || meter.ended != 1 {
		t.Fatal("changed metadata crossed the post-Meter source guard", result, calls.Load(), err)
	}
	attempt, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
	if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" || attempt.Error.Code != "DRAMA_SOURCE_CONFLICT" {
		t.Fatal("source rejection lost the original no-dispatch attempt receipt", attempt.Status, attempt.Error, err)
	}
	var proposals int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_proposals WHERE task_id=$1`, admitted.TaskID).Scan(&proposals); err != nil || proposals != 0 {
		t.Fatal("changed metadata created a professional proposal", proposals, err)
	}
}
