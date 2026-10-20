package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestProductVisualMethodPGFocusedSourceRoundTrip(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	f.request.Input.Outputs = []string{"square", "portrait", "landscape"}
	f.confirmNoPackagingText(t)
	// The original source project also has material outside this method. It must
	// neither be changed nor be exported through the focused source package.
	secret := domain.ID()
	f.command(t, "entity.create", domain.Row{"id": secret, "type": "note", "title": "UNRELATED_PRIVATE_TITLE", "content": "UNRELATED_PRIVATE_BODY", "properties": domain.Row{}}, nil)
	admitted, bg := f.selectedBackground(t)
	for _, size := range f.request.Input.Outputs {
		d := f.previewDesign(t, f.designRequest(t, admitted, bg, size))
		f.applyDesign(t, d)
		receipt := f.acceptRender(t, f.renderRequest(t, admitted, d))
		p, e := f.a.Repo.Production(ctx, receipt.Preview.RenderID)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.execute(t, p); e != nil {
			t.Fatal(e)
		}
		out, e := f.a.ProductVisualLocal.ProductVisualMethodOutput(ctx, f.scope, f.request.InvocationID, p.ID)
		if e != nil {
			t.Fatal(e)
		}
		reviewed, e := f.a.ProductVisualLocal.RecordProductVisualReview(ctx, f.p, f.project.ID, f.reviewRequest(t, admitted, out))
		if e != nil || reviewed.State != "accepted" {
			t.Fatal(e, reviewed.State)
		}
	}
	request := domain.ProductVisualPackageRequestV1{Action: f.background(t, admitted).Action, Name: "真实固定源工程", Version: "1.0.0"}
	tx, e := f.store.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if e = productVisualMethodLock(ctx, tx, request.Action.InvocationID); e != nil {
		t.Fatal(e)
	}
	if e = data.ProductVisualMethodAuthorityTx(ctx, tx, f.p, f.project.ID, request.Action.BranchID, true); e != nil {
		t.Fatal(e)
	}
	material, e := f.a.ProductVisualLocal.packageMaterialTx(ctx, tx, f.p, f.project.ID, request)
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(material.Snapshot)
	if strings.Contains(string(raw), "UNRELATED_PRIVATE") || len(material.Snapshot.Entities) != 4 || len(material.Snapshot.Clips) != 0 || len(material.Snapshot.Reviews) != 0 {
		t.Fatal("focused graph leaked unrelated content")
	}
	if _, e = data.ValidateArchiveGraph(material.Snapshot); e != nil {
		t.Fatal(e)
	}
	prepared := map[string]domain.Row{}
	for _, a := range material.Snapshot.Assets {
		file, e := f.assets.Resolve(ctx, f.p, domain.String(a, "id"))
		if e != nil {
			t.Fatal(e)
		}
		if file == "" {
			t.Fatal("missing real original")
		}
		var raw []byte
		if e = f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a WHERE id=$1`, domain.String(a, "id")).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		var row domain.Row
		if e = json.Unmarshal(raw, &row); e != nil {
			t.Fatal(e)
		}
		prepared[domain.String(a, "id")] = row
	}
	audit, _ := json.Marshal(material.Audit)
	imported, e := f.store.ImportProject(ctx, f.p, domain.ID(), imageHash(raw), "固定商品源工程重导入", material.Snapshot, prepared, audit)
	if e != nil {
		t.Fatal(e)
	}
	got, e := f.store.Snapshot(ctx, f.p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(got.Entities) != 4 || len(got.BoardItems) != 4 || len(got.Takes) != len(material.Snapshot.Takes) || len(got.Assets) != len(material.Snapshot.Assets) {
		t.Fatal("reimport lost editable graph", len(got.Entities), len(got.BoardItems), len(got.Assets))
	}
	designCount := 0
	for _, r := range got.Entities {
		if r["type"] == "design" {
			designCount++
			props := domain.DecodeRow(r["properties"])
			layers, _ := props["elements"].([]any)
			if len(layers) < 2 {
				t.Fatal("editable layers lost")
			}
		}
	}
	if designCount != 3 {
		t.Fatal("three artboards not restored")
	}
	var unchanged string
	if e = f.store.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, secret).Scan(&unchanged); e != nil || unchanged != "UNRELATED_PRIVATE_BODY" {
		t.Fatal("U2 modified", e)
	}
	productRenderWire(t, "focused-source-snapshot", material.Snapshot)
	productRenderWire(t, "focused-source-audit", material.Audit)
	productRenderWire(t, "focused-source-imported", got)
}
