package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func productTakeReuseFixture(t *testing.T) takeReuseFixture {
	t.Helper()
	f := newTakeReuseFixture(t)
	f.target = domain.ID()
	if _, err := f.s.Execute(context.Background(), f.p, envelope(f.p, f.project, "entity.create", domain.Row{"id": f.target, "type": "product", "title": "原生商品", "content": "作者保留的商品说明"}, []string{f.target}, nil)); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestProductTakeReusePGSameOriginalCandidateAndFullReceipt(t *testing.T) {
	for _, selectedSource := range []bool{false, true} {
		name := "unselected-upload"
		if selectedSource {
			name = "accepted-source"
		}
		t.Run(name, func(t *testing.T) {
			f := productTakeReuseFixture(t)
			ctx := context.Background()
			if selectedSource {
				if _, err := f.s.Execute(ctx, f.p, completeAdopt(t, f.s, f.p, f.project, f.source, f.take)); err != nil {
					t.Fatal(err)
				}
			}
			before := f.snapshot(t)
			c := f.command(t)
			var payload takeReusePayload
			if err := json.Unmarshal(c.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			result, err := f.s.Execute(ctx, f.p, c)
			if err != nil {
				t.Fatal(err)
			}
			after := f.snapshot(t)
			if !reflect.DeepEqual(after.Assets, before.Assets) || len(after.Takes) != len(before.Takes)+1 {
				t.Fatal("product reuse duplicated or changed original assets", before.Assets, after.Assets)
			}
			var target domain.Row
			for _, row := range after.Takes {
				if domain.String(row, "id") == payload.ID {
					target = row
				}
				if domain.String(row, "id") == f.take && row["selected"] != selectedSource {
					t.Fatal("product reuse changed original selection", row)
				}
			}
			proof := domain.DecodeRow(target["provenance"])
			if domain.String(target, "entityId") != f.target || domain.String(target, "assetId") != f.asset || target["selected"] != false || target["status"] != "candidate" || proof["origin"] != "existing_asset_reuse" || proof["sourceTakeId"] != f.take || proof["sourceSha256"] != f.sha {
				t.Fatal("product did not receive one unadopted same-asset candidate", target)
			}
			for _, key := range []string{"runId", "approved", "filmImageReviews", "filmProjectionVersion", "filmStageSourceDigest"} {
				if _, ok := proof[key]; ok {
					t.Fatal("product inherited source approval or execution", proof)
				}
			}
			receipt, err := f.s.CommandReceipt(ctx, f.p, f.project.ID, f.project.BranchID, c.CommandID)
			if err != nil || receipt.State != "accepted" || receipt.Request == nil || receipt.Result == nil || !sameTextRevisionJSON(marshalJSON(c), marshalJSON(*receipt.Request)) || !reflect.DeepEqual(result, *receipt.Result) {
				t.Fatal("original complete product reuse receipt unavailable", receipt, err)
			}
			replay, err := f.s.Execute(ctx, f.p, c)
			if err != nil || !replay.Replayed || replay.CommandID != result.CommandID || !reflect.DeepEqual(replay.Changes, result.Changes) {
				t.Fatal("same product command did not replay", replay, err)
			}
			if !reflect.DeepEqual(after, f.snapshot(t)) {
				t.Fatal("replay created another product candidate")
			}
			var runs int
			if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, f.project.ID).Scan(&runs); err != nil || runs != 0 {
				t.Fatal("reuse dispatched generation", runs, err)
			}
			if _, err = f.s.Execute(ctx, f.p, completeAdopt(t, f.s, f.p, f.project, f.target, payload.ID)); err != nil {
				t.Fatal("separate explicit product adoption failed", err)
			}
		})
	}
}

func TestProductTakeReusePGKeepsProjectTypeAndCASBoundaries(t *testing.T) {
	f := productTakeReuseFixture(t)
	ctx := context.Background()
	other, err := f.s.CreateProject(ctx, f.p, "另一工程", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreign := createEntity(t, f.s, f.p, other)
	shot := domain.ID()
	if _, err = f.s.Execute(ctx, f.p, envelope(f.p, f.project, "entity.create", domain.Row{"id": shot, "type": "shot", "title": "镜头不能作为复用目标"}, []string{shot}, nil)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*domain.Command, domain.Row)
		code string
	}{
		{"shot-target", func(c *domain.Command, p domain.Row) {
			p["entityId"] = shot
			c.Scope.EntityIDs = []string{f.source, shot}
			c.ExpectedRevisions[shot] = 1
		}, "scope_mismatch"},
		{"foreign-project-source", func(c *domain.Command, p domain.Row) {
			p["sourceEntityId"] = foreign
			c.Scope.EntityIDs = []string{foreign, f.target}
			c.ExpectedRevisions[foreign] = 1
		}, "not_found"},
		{"stale-source-take", func(c *domain.Command, p domain.Row) { c.ExpectedRevisions[f.take]-- }, "revision_conflict"},
		{"stale-source-entity", func(c *domain.Command, p domain.Row) { c.ExpectedRevisions[f.source]-- }, "revision_conflict"},
		{"stale-product", func(c *domain.Command, p domain.Row) { c.ExpectedRevisions[f.target]-- }, "revision_conflict"},
		{"wrong-original-sha", func(c *domain.Command, p domain.Row) { p["sha256"] = strings.Repeat("d", 64) }, "scope_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := f.snapshot(t)
			c := f.command(t)
			var payload domain.Row
			_ = json.Unmarshal(c.Payload, &payload)
			tc.edit(&c, payload)
			c.Payload = marshalJSON(payload)
			_, err := f.s.Execute(ctx, f.p, c)
			code, _ := takeClearRefusal(t, f.s, f.p, f.project, c, err)
			if code != tc.code || !reflect.DeepEqual(before, f.snapshot(t)) {
				t.Fatal("product reuse widened scope or modified a rejected request", code, err)
			}
			receipt, err := f.s.CommandReceipt(ctx, f.p, f.project.ID, f.project.BranchID, c.CommandID)
			if err != nil || receipt.State != "rejected" || receipt.Code != tc.code || receipt.Request == nil {
				t.Fatal("product reuse refused identity was not recoverable", receipt, err)
			}
		})
	}
}
