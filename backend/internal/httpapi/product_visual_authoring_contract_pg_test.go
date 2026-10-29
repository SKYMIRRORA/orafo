package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func productAuthoringCounts(t *testing.T, store *data.Store) []int {
	t.Helper()
	out := make([]int, 5)
	if err := store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM product_visual_method_actions),(SELECT count(*) FROM assets)`).Scan(&out[0], &out[1], &out[2], &out[3], &out[4]); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestProductVisualAuthoringHTTPUnavailableRendererAndViewerSourceRead(t *testing.T) {
	f := newProductMethodFixture(t)
	admitted := f.admitMethod(t)
	base := "/api/v1/projects/" + f.project.ID + "/product-visual-methods"
	query := "?branchId=" + f.scope.BranchID
	path := base + "/invocations/" + f.request.InvocationID
	first := request(f.s, "GET", path+"/admission"+query, nil, f.cookie, "")
	asRow(t, first, 200)
	before := productAuthoringCounts(t, f.store)
	f.s.ProductVisualMethods = nil // Preserve original records; no local renderer.
	check := func(viewer bool) {
		t.Helper()
		r := request(f.s, "GET", base+"/readiness"+query, nil, f.cookie, "")
		asRow(t, r, 200)
		var ready harness.ProductVisualReadinessV1
		if err := json.Unmarshal(r.Body.Bytes(), &ready); err != nil || ready.Renderer.Configured || ready.Renderer.Ready || ready.CanEdit == viewer || ready.ProjectID != f.project.ID || ready.BranchID != f.scope.BranchID || ready.Renderer.Fonts == nil {
			t.Fatal("readiness invented renderer/edit authority", err, r.Body.String())
		}
		r = request(f.s, "POST", base+"/source-preview", f.request.Input.Source, f.cookie, f.csrf)
		asRow(t, r, 200)
		var source domain.FrozenProductVisualSourceV1
		if err := json.Unmarshal(r.Body.Bytes(), &source); err != nil || source.Digest != admitted.Preview.Source.Digest {
			t.Fatal("read-only original source lost without renderer", err, r.Body.String())
		}
		r = request(f.s, "GET", path+query, nil, f.cookie, "")
		asRow(t, r, 200)
		var view harness.ProductVisualMethodViewV1
		if err := json.Unmarshal(r.Body.Bytes(), &view); err != nil || view.CanAct || view.Renderer.Ready || view.Current.State != "current" || view.Record.Source.Digest != source.Digest {
			t.Fatal("unavailable renderer claimed actionable method", err, r.Body.String())
		}
		r = request(f.s, "GET", path+"/admission"+query, nil, f.cookie, "")
		asRow(t, r, 200)
		if !bytes.Equal(first.Body.Bytes(), r.Body.Bytes()) {
			t.Fatal("current capability changed original admission fact")
		}
	}
	check(false)
	if _, err := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	check(true)
	if !reflect.DeepEqual(before, productAuthoringCounts(t, f.store)) || f.calls.Load() != 0 {
		t.Fatal("readiness/source/history performed a mutation or provider call")
	}
	if _, err := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{base + "/readiness" + query, path + query} {
		r := request(f.s, "GET", route, nil, f.cookie, "")
		if r.Code < 400 || bytes.Contains(r.Body.Bytes(), []byte(admitted.Preview.Source.Digest)) {
			t.Fatal("revoked reader obtained original source", r.Code, r.Body.String())
		}
	}
}

func TestProductVisualAuthoringHTTPServerTemplatesFeedOriginalDesignAndChecks(t *testing.T) {
	f := newProductMethodFixture(t)
	f.request.Input.Outputs = []string{"square", "portrait", "landscape"}
	f.request.Input.Copy = []domain.ProductVisualCopyV1{{ID: domain.ID(), Text: "作者固定文字", Nature: "marketing", FactKeys: []string{}}}
	admitted, bg := f.selectedBackground(t)
	base := "/api/v1/projects/" + f.project.ID + "/product-visual-methods/invocations/" + f.request.InvocationID
	query := "?branchId=" + f.scope.BranchID
	read := func() harness.ProductVisualMethodViewV1 {
		t.Helper()
		r := request(f.s, "GET", base+query, nil, f.cookie, "")
		asRow(t, r, 200)
		var out harness.ProductVisualMethodViewV1
		if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := productAuthoringCounts(t, f.store)
	view := read()
	if !view.Renderer.Ready || view.Renderer.ProfileDigest != admitted.Preview.RendererProfileDigest || len(view.Renderer.Fonts) == 0 || len(view.DesignTemplates) != 3 || !reflect.DeepEqual(view.RequiredChecks, domain.ProductVisualRequiredChecksV1(view.Record.Source, view.Record.Plan)) {
		t.Fatal("authoring projection differs from original domain", view)
	}
	for _, template := range view.DesignTemplates {
		if template.DesignID != domain.ProductVisualDerivedID(f.request.InvocationID, "design", template.OutputSize) || template.ProductLayerID != domain.ProductVisualDerivedID(f.request.InvocationID, "product-layer", template.OutputSize) || template.BackgroundLayerID != domain.ProductVisualDerivedID(f.request.InvocationID, "background-layer", template.OutputSize) || template.InitialProperties == nil || len(template.InitialProperties.Elements) != 3 || template.ExistingDesign != nil {
			t.Fatal("template lost original identities", template)
		}
		layers := template.InitialProperties.Elements
		if layers[0].ID != template.BackgroundLayerID || layers[0].AssetID != bg.AssetID || layers[1].ID != template.ProductLayerID || layers[1].AssetID != f.request.Input.Source.Original.AssetID || layers[2].Text != f.request.Input.Copy[0].Text || layers[2].ID != f.request.Input.Copy[0].ID || layers[2].FontFamily == "" {
			t.Fatal("derived initial layers borrowed another original", layers)
		}
	}
	if !reflect.DeepEqual(before, productAuthoringCounts(t, f.store)) || f.calls.Load() != 1 {
		t.Fatal("reading templates dispatched or saved")
	}
	template := view.DesignTemplates[0]
	in := domain.ProductVisualDesignRequestV1{Action: f.background(t, admitted).Action, Kind: "design.create", OutputSize: template.OutputSize, Properties: template.InitialProperties, Reason: "明确保存服务端派生的初始布局"}
	r := request(f.s, "POST", base+"/design-preview", in, f.cookie, f.csrf)
	asRow(t, r, 200)
	var plan domain.ProductVisualDesignPlanV1
	if err := json.Unmarshal(r.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	r = request(f.s, "POST", base+"/designs", data.ExecuteProductVisualDesignV1{Plan: plan, EditLeases: []domain.EditLeaseProof{}}, f.cookie, f.csrf)
	asRow(t, r, 200)
	var applied data.ProductVisualDesignReceiptV1
	if err := json.Unmarshal(r.Body.Bytes(), &applied); err != nil || applied.State != "applied" || applied.Result == nil {
		t.Fatal("server initial template could not use original design save", err, r.Body.String())
	}
	view = read()
	for _, value := range view.DesignTemplates {
		if value.OutputSize == template.OutputSize && (value.InitialProperties != nil || value.ExistingDesign == nil || value.ExistingDesign.EntityID != plan.DesignID || value.ExistingDesign.Revision < 1) {
			t.Fatal("saved design offered a second initial authority", value)
		}
	}
}

// Keep the original repository transaction to one connection, while byte
// verification uses a separate real authorized read pool in the same schema.
// This specifically proves MIME lookup uses the passed Tx. It does not claim
// every historical read/asset callback supports one shared connection.
func TestProductVisualDesignPreviewUsesOriginalTxForBackgroundMIME(t *testing.T) {
	f := newProductMethodFixture(t)
	admitted, bg := f.selectedBackground(t)
	in := f.designRequest(t, admitted, bg, "square")
	reader := f.store.Pool
	config := reader.Config()
	config.MaxConns = 1
	config.MinConns = 0
	single, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer single.Close()
	// Same real records, membership and original file bytes. No fixture proof
	// is substituted for the Asset service's authority or SHA verification.
	files := &assets.Service{Store: &data.Store{Pool: reader}, Root: f.assets.Root}
	f.store.Pool = single
	f.a.Repo.Pool = single
	f.a.ProductVisualLocal.Assets = files
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	plan, err := f.a.ProductVisualLocal.PreviewProductVisualDesign(ctx, f.scope, in)
	if err != nil || len(plan.Changes) != 2 || plan.DesignID == "" || plan.Background.AssetID != bg.AssetID {
		t.Fatal("design verifier borrowed another repository connection", err, plan)
	}
}
