package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

func TestDeliveryRenderBoundCoverUsesImmutableOriginal(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"exact", ""}, {"legacy-independent", ""}, {"wrong-render", "cover_render_mismatch"},
		{"new-current-image", "cover_source_mismatch"}, {"changed-sha", "cover_source_mismatch"}, {"changed-size", "cover_source_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDeliveryFixture(t)
			ctx := context.Background()
			f.bindings[1].RenderID = f.renderID
			switch tc.name {
			case "legacy-independent", "new-current-image":
				id := domain.ID()
				if _, e := f.s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,'new current image','image/png',100,$4,'fixture-new',1280,720)`, id, f.p.WorkspaceID, f.pr.ID, Hash(id)); e != nil {
					t.Fatal(e)
				}
				f.bindings[1].AssetID = id
				if tc.name == "legacy-independent" {
					f.bindings[1].RenderID = ""
				}
			case "wrong-render":
				f.bindings[1].RenderID = domain.ID()
			case "changed-sha":
			case "changed-size":
			}
			f.save(t, false)
			switch tc.name {
			case "changed-sha":
				if _, e := f.s.Pool.Exec(ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, f.coverID, Hash("changed source bytes")); e != nil {
					t.Fatal(e)
				}
			case "changed-size":
				if _, e := f.s.Pool.Exec(ctx, `UPDATE assets SET size=size+1 WHERE id=$1`, f.coverID); e != nil {
					t.Fatal(e)
				}
			}
			v, e := f.s.DeliveryContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
			if e != nil {
				t.Fatal(e)
			}
			pre := v["preflight"].(domain.DeliveryPreflight)
			if tc.want != "" {
				found := false
				for _, d := range pre.Diagnostics {
					found = found || d.Code == tc.want
				}
				if !found || pre.TechnicalReady {
					t.Fatalf("cover was not blocked: %+v", pre)
				}
				if _, _, e = f.s.DeliveryPreparation(ctx, f.p, f.pr.ID, f.pr.BranchID, f.draftID); e == nil {
					t.Fatal("blocked cover could be frozen")
				}
				return
			}
			if !pre.TechnicalReady {
				t.Fatalf("valid cover rejected: %+v", pre.Diagnostics)
			}
			fixed := f.freeze(t)
			files := deliveryFiles(fixed["files"])
			if files[1].AssetID != f.bindings[1].AssetID || files[1].RenderID != f.bindings[1].RenderID {
				t.Fatal("fixed cover lost exact binding")
			}
		})
	}
}

func TestDeliveryCanonicalReceiptsFollowOriginalCommands(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.bindings[1].RenderID = f.renderID
	save := f.save(t, false)
	assertReceipt := func(c domain.Command) {
		t.Helper()
		r, e := f.s.DeliveryCommandReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, c.CommandID)
		if e != nil {
			t.Fatal(e)
		}
		c.EditLeases = nil
		canonical, _ := json.Marshal(c)
		if r["state"] != "accepted" || r["canonicalRequest"] != string(canonical) || r["requestHash"] != Hash(string(canonical)) {
			t.Fatalf("original request mismatch for %s", c.Type)
		}
		request := r["request"].(domain.Command)
		if request.CommandID != c.CommandID || request.CorrelationID != c.CorrelationID || !sameTextRevisionJSON(request.Payload, c.Payload) {
			t.Fatal("request semantic fields were lost")
		}
	}
	assertReceipt(save)
	freeze, proof := f.freezeCommand(t)
	v, e := f.s.ExecuteDelivery(ctx, f.p, freeze, proof)
	if e != nil {
		t.Fatal(e)
	}
	assertReceipt(freeze)
	var delivery domain.Row
	for _, ch := range v.Changes {
		if ch.ResourceType == "deliveryRevision" {
			delivery = ch.After
		}
	}
	fixed, e := f.s.FixedDelivery(ctx, f.p, f.pr.ID, f.pr.BranchID, domain.String(delivery, "id"))
	if e != nil {
		t.Fatal(e)
	}
	round := domain.DecodeRow(fixed["round"])
	review := envelope(f.p, f.pr, "review.decide", domain.Row{"roundId": round["id"], "decision": "approved", "note": "synthetic explicit test decision"}, nil, map[string]int64{domain.String(round, "id"): 1})
	if _, e = f.s.Execute(ctx, f.p, review); e != nil {
		t.Fatal(e)
	}
	assertReceipt(review)
	seal := envelope(f.p, f.pr, "delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": delivery["id"]}, nil, map[string]int64{domain.String(delivery, "id"): 1, domain.String(round, "id"): 2})
	for _, file := range deliveryFiles(delivery["files"]) {
		proof["asset:"+file.AssetID] = domain.Row{"sha256": file.SHA256, "size": file.Size}
	}
	if _, e = f.s.ExecuteDelivery(ctx, f.p, seal, proof); e != nil {
		t.Fatal(e)
	}
	assertReceipt(seal)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE delivery_drafts SET revision=revision+1 WHERE id=$1`, f.draftID); e != nil {
		t.Fatal(e)
	}
	assertReceipt(save)
	if _, e = f.s.DeliveryCommandReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, domain.ID()); errorCode(e) != "not_found" {
		t.Fatalf("missing is not an accepted/rejected admission: %v", e)
	}
}
