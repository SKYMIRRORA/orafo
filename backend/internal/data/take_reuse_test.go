package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"orafo/internal/domain"
)

func TestTakeReusePayloadStrictAndCanonical(t *testing.T) {
	in := takeReusePayload{ID: domain.ID(), EntityID: domain.ID(), SourceEntityID: domain.ID(), SourceTakeID: domain.ID(), AssetID: domain.ID(), SHA256: strings.Repeat("a", 64), Label: "原件"}
	raw := marshalJSON(in)
	for name, mutate := range map[string]func(domain.Row){
		"missing-original": func(r domain.Row) { delete(r, "sourceTakeId") },
		"bad-sha":          func(r domain.Row) { r["sha256"] = strings.Repeat("A", 64) },
		"caller-authority": func(r domain.Row) { r["selected"] = true },
		"copied-run":       func(r domain.Row) { r["provenance"] = domain.Row{"runId": domain.ID()} },
		"long-label":       func(r domain.Row) { r["label"] = strings.Repeat("字", 301) },
	} {
		t.Run(name, func(t *testing.T) {
			var r domain.Row
			_ = json.Unmarshal(raw, &r)
			mutate(r)
			if _, err := decodeTakeReusePayload(marshalJSON(r)); errorCode(err) != "invalid_argument" {
				t.Fatal("invalid reuse accepted", err)
			}
		})
	}
	if _, err := decodeTakeReusePayload(append(raw, []byte(` {}`)...)); err == nil {
		t.Fatal("trailing payload accepted")
	}
	var r domain.Row
	_ = json.Unmarshal(raw, &r)
	a, err := canonicalTakeReusePayload(raw)
	b, other := canonicalTakeReusePayload(marshalJSON(r))
	if err != nil || other != nil || string(a) != string(b) {
		t.Fatal("semantic key order changed reuse identity", err, other)
	}
}

type takeReuseFixture struct {
	s                           *Store
	p                           Principal
	project                     domain.Project
	source, target, take, asset string
	sha                         string
}

func newTakeReuseFixture(t *testing.T) takeReuseFixture {
	t.Helper()
	s, p, project := fixture(t)
	f := takeReuseFixture{s: s, p: p, project: project, source: createEntity(t, s, p, project), target: domain.ID(), take: domain.ID(), asset: domain.ID(), sha: strings.Repeat("b", 64)}
	if _, err := s.Execute(context.Background(), p, envelope(p, project, "entity.create", domain.Row{"id": f.target, "type": "prop", "title": "铜钥匙", "content": "弯柄铜钥匙"}, []string{f.target}, nil)); err != nil {
		t.Fatal(err)
	}
	c := envelope(p, project, "asset.import", domain.Row{"asset": domain.Row{"id": f.asset, "name": "original.png", "mime_type": "image/png", "size": 24, "sha256": f.sha, "storage_key": "original/unchanged.png", "width": 3, "height": 2}, "take": domain.Row{"id": f.take, "entity_id": f.source, "asset_id": f.asset, "label": "原上传候选", "provenance": domain.Row{"runId": domain.ID(), "approved": true, "filmProjectionVersion": 2, "filmStageSourceDigest": strings.Repeat("c", 64)}}}, []string{f.source}, nil)
	if _, err := s.Execute(context.Background(), p, c); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f takeReuseFixture) command(t *testing.T) domain.Command {
	t.Helper()
	revs := map[string]int64{}
	for id, table := range map[string]string{f.source: "creative_entities", f.target: "creative_entities", f.take: "takes"} {
		var rev int64
		if err := f.s.Pool.QueryRow(context.Background(), `SELECT revision FROM `+table+` WHERE id=$1`, id).Scan(&rev); err != nil {
			t.Fatal(err)
		}
		revs[id] = rev
	}
	return envelope(f.p, f.project, "take.reuse", domain.Row{"id": domain.ID(), "entityId": f.target, "sourceEntityId": f.source, "sourceTakeId": f.take, "assetId": f.asset, "sha256": f.sha, "label": "核对后复用"}, []string{f.source, f.target}, revs)
}

func (f takeReuseFixture) snapshot(t *testing.T) domain.Snapshot {
	t.Helper()
	snap, err := f.s.SnapshotBranch(context.Background(), f.p, f.project.ID, f.project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestTakeReusePGOriginalAssetConcurrentReplayAndExplicitAdoption(t *testing.T) {
	f := newTakeReuseFixture(t)
	ctx := context.Background()
	before := f.snapshot(t)
	c := f.command(t)
	var in takeReusePayload
	_ = json.Unmarshal(c.Payload, &in)
	var wg sync.WaitGroup
	results := make([]domain.Result, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(index int) { defer wg.Done(); results[index], errs[index] = f.s.Execute(ctx, f.p, c) }(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0].Replayed == results[1].Replayed {
		t.Fatal("same identity did not create once and replay once", results, errs)
	}
	accepted := results[0]
	if accepted.Replayed {
		accepted = results[1]
	}
	after := f.snapshot(t)
	if !reflect.DeepEqual(before.Assets, after.Assets) || len(after.Takes) != len(before.Takes)+1 {
		t.Fatal("reuse changed or duplicated original assets", before.Assets, after.Assets)
	}
	var candidate domain.Row
	for _, row := range after.Takes {
		if domain.String(row, "id") == in.ID {
			candidate = row
		}
		if domain.String(row, "id") == f.take && row["selected"] == true {
			t.Fatal("source upload was silently adopted")
		}
	}
	proof := domain.DecodeRow(candidate["provenance"])
	if domain.String(candidate, "entityId") != f.target || domain.String(candidate, "assetId") != f.asset || candidate["selected"] != false || candidate["status"] != "candidate" || proof["origin"] != "existing_asset_reuse" || proof["sourceTakeId"] != f.take || proof["commandId"] != c.CommandID {
		t.Fatal("reuse was not a separate unadopted candidate", candidate)
	}
	for _, key := range []string{"runId", "approved", "filmProjectionVersion", "filmStageSourceDigest", "filmImageReviews"} {
		if _, ok := proof[key]; ok {
			t.Fatal("source authority copied", key, proof)
		}
	}
	receipt, err := f.s.CommandReceipt(ctx, f.p, f.project.ID, f.project.BranchID, c.CommandID)
	if err != nil || receipt.State != "accepted" || receipt.Result == nil || !reflect.DeepEqual(*receipt.Result, accepted) || receipt.Request == nil || !sameTextRevisionJSON(marshalJSON(*receipt.Request), marshalJSON(c)) {
		t.Fatal("lost POST did not recover exact original receipt", receipt, err)
	}
	if _, err = f.s.Execute(ctx, f.p, completeAdopt(t, f.s, f.p, f.project, f.target, in.ID)); err != nil {
		t.Fatal("separate explicit adoption failed", err)
	}
	// Later edits and adoption cannot turn the historical result into today's state.
	replay, err := f.s.Execute(ctx, f.p, c)
	if err != nil || !replay.Replayed || replay.CommandID != accepted.CommandID || !reflect.DeepEqual(replay.Changes, accepted.Changes) {
		t.Fatal("replay incorrectly reapplied stale CAS", replay, err)
	}
	changed := c
	var body domain.Row
	_ = json.Unmarshal(c.Payload, &body)
	body["label"] = "另一次意图"
	changed.Payload = marshalJSON(body)
	if _, err = f.s.Execute(ctx, f.p, changed); errorCode(err) != "idempotency_conflict" {
		t.Fatal("same command accepted different intent", err)
	}
	reordered := c
	delete(body, "label")
	body["label"] = "核对后复用"
	reordered.Payload = marshalJSON(body)
	if r, err := f.s.Execute(ctx, f.p, reordered); err != nil || !r.Replayed {
		t.Fatal("equivalent key order lost original command", r, err)
	}
	readBefore := f.snapshot(t)
	receipt, err = f.s.CommandReceipt(ctx, f.p, f.project.ID, f.project.BranchID, c.CommandID)
	if err != nil || receipt.Result == nil || !reflect.DeepEqual(*receipt.Result, accepted) || !reflect.DeepEqual(readBefore, f.snapshot(t)) {
		t.Fatal("receipt query rewrote later adoption", receipt, err)
	}
	var commands, runs int
	if err = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands WHERE type='take.reuse'),(SELECT count(*) FROM runtime_runs)`).Scan(&commands, &runs); err != nil || commands != 1 || runs != 0 {
		t.Fatal("reuse dispatched or duplicated execution", commands, runs, err)
	}
}

func TestTakeReusePGRefusesScopeCASOriginalMismatchAndRevocation(t *testing.T) {
	f := newTakeReuseFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		edit func(*domain.Command, domain.Row)
		code string
	}{
		{"target-is-not-prop", func(c *domain.Command, r domain.Row) { r["entityId"] = f.source }, "scope_mismatch"},
		{"wrong-original-sha", func(c *domain.Command, r domain.Row) { r["sha256"] = strings.Repeat("d", 64) }, "scope_mismatch"},
		{"wrong-original-asset", func(c *domain.Command, r domain.Row) { r["assetId"] = domain.ID() }, "scope_mismatch"},
		{"take-is-not-source", func(c *domain.Command, r domain.Row) { r["sourceEntityId"] = f.target }, "scope_mismatch"},
		{"source-scope-missing", func(c *domain.Command, r domain.Row) { c.Scope.EntityIDs = []string{f.target} }, "scope_mismatch"},
		{"source-entity-stale", func(c *domain.Command, r domain.Row) { c.ExpectedRevisions[f.source]-- }, "revision_conflict"},
		{"source-take-stale", func(c *domain.Command, r domain.Row) { c.ExpectedRevisions[f.take]-- }, "revision_conflict"},
		{"target-stale", func(c *domain.Command, r domain.Row) { c.ExpectedRevisions[f.target]-- }, "revision_conflict"},
		{"source-cas-missing", func(c *domain.Command, r domain.Row) { delete(c.ExpectedRevisions, f.source) }, "revision_required"},
		{"existing-candidate-id", func(c *domain.Command, r domain.Row) { r["id"] = f.take }, "revision_conflict"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := f.snapshot(t)
			c := f.command(t)
			var body domain.Row
			_ = json.Unmarshal(c.Payload, &body)
			tc.edit(&c, body)
			c.Payload = marshalJSON(body)
			_, err := f.s.Execute(ctx, f.p, c)
			code, _ := takeClearRefusal(t, f.s, f.p, f.project, c, err)
			if code != tc.code || !reflect.DeepEqual(before, f.snapshot(t)) {
				t.Fatal("reuse refusal changed state or wrong refusal", code, err)
			}
			if tc.code != "revision_required" {
				receipt, er := f.s.CommandReceipt(ctx, f.p, f.project.ID, f.project.BranchID, c.CommandID)
				if er != nil || receipt.State != "rejected" || receipt.Request == nil || receipt.Code != tc.code {
					t.Fatal("permanent refusal lacked immutable original request", receipt, er)
				}
				if _, er = f.s.Execute(ctx, f.p, c); errorCode(er) != "command_rejected" {
					t.Fatal("refused original identity was reusable", er)
				}
			}
		})
	}
	for name, sql := range map[string]string{
		"rejected-source":  `UPDATE takes SET status='rejected' WHERE id=$1`,
		"non-image-source": `UPDATE assets SET mime_type='audio/wav' WHERE id=$1`,
		"wrong-branch":     `UPDATE takes SET branch_id='00000000-0000-4000-8000-000000000001' WHERE id=$1`,
	} {
		t.Run(name, func(t *testing.T) {
			id := f.take
			if name == "non-image-source" {
				id = f.asset
			}
			if _, err := f.s.Pool.Exec(ctx, sql, id); err != nil {
				t.Fatal(err)
			}
			before := f.snapshot(t)
			c := f.command(t)
			_, err := f.s.Execute(ctx, f.p, c)
			if err == nil || !reflect.DeepEqual(before, f.snapshot(t)) {
				t.Fatal("invalid source reused", err)
			}
			if _, err = f.s.Pool.Exec(ctx, `UPDATE takes SET status='candidate',branch_id=$2 WHERE id=$1`, f.take, f.project.BranchID); err != nil {
				t.Fatal(err)
			}
			if _, err = f.s.Pool.Exec(ctx, `UPDATE assets SET mime_type='image/png' WHERE id=$1`, f.asset); err != nil {
				t.Fatal(err)
			}
		})
	}
	c := f.command(t)
	if _, err := f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Execute(ctx, f.p, c); errorCode(err) != "forbidden" && errorCode(err) != "not_found" {
		t.Fatal("revoked author reused original", err)
	}
}

func TestPropCommandReceiptPGSourceCASAndDeletedHistoricalIdentity(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	canon := createEntity(t, s, p, project)
	var sourceRevision int64
	if err := s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, canon).Scan(&sourceRevision); err != nil {
		t.Fatal(err)
	}
	prop := domain.ID()
	create := envelope(p, project, "entity.create", domain.Row{"id": prop, "type": "prop", "title": "原著铜钥匙", "content": "带锈斑的铜钥匙"}, []string{prop, canon}, map[string]int64{canon: sourceRevision})
	result, err := s.Execute(ctx, p, create)
	if err != nil {
		t.Fatal(err)
	}
	update := envelope(p, project, "entity.update", domain.Row{"id": prop, "content": "明确核对后的弯柄铜钥匙"}, []string{prop, canon}, map[string]int64{prop: 1, canon: sourceRevision})
	updated, err := s.Execute(ctx, p, update)
	if err != nil {
		t.Fatal(err)
	}
	// A second creation still carries the old canon CAS after another author edit.
	if _, err = s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": canon, "content": "canon新版"}, []string{canon}, map[string]int64{canon: sourceRevision})); err != nil {
		t.Fatal(err)
	}
	stale := envelope(p, project, "entity.create", domain.Row{"id": domain.ID(), "type": "prop", "title": "旧canon不得导入"}, []string{canon}, map[string]int64{canon: sourceRevision})
	var stalePayload domain.Row
	_ = json.Unmarshal(stale.Payload, &stalePayload)
	stale.Scope.EntityIDs = append(stale.Scope.EntityIDs, domain.String(stalePayload, "id"))
	if _, err = s.Execute(ctx, p, stale); errorCode(err) != "command_rejected" {
		t.Fatal("old canon created a prop", err)
	}
	rejected, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, stale.CommandID)
	if err != nil || rejected.State != "rejected" || rejected.Code != "revision_conflict" {
		t.Fatal("stale prop receipt", rejected, err)
	}
	if _, err = executeWithEditLeases(t, s, ctx, p, envelope(p, project, "entity.delete", domain.Row{"id": prop}, []string{prop}, map[string]int64{prop: 2})); err != nil {
		t.Fatal(err)
	}
	late := envelope(p, project, "entity.update", domain.Row{"id": prop, "content": "删除前窗口中的未发送编辑"}, []string{prop}, map[string]int64{prop: 2})
	if _, err = s.Execute(ctx, p, late); errorCode(err) != "command_rejected" {
		t.Fatal("deleted historical prop lost the original late-update refusal", err)
	}
	lateReceipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, late.CommandID)
	if err != nil || lateReceipt.State != "rejected" || lateReceipt.Code != "not_found" || lateReceipt.Request == nil || !sameTextRevisionJSON(marshalJSON(*lateReceipt.Request), marshalJSON(late)) {
		t.Fatal("deleted prop late update cannot recover immutable refusal", lateReceipt, err)
	}
	if _, err = s.Execute(ctx, p, late); errorCode(err) != "command_rejected" {
		t.Fatal("deleted prop late update identity was not reserved by its refusal", err)
	}
	missing := envelope(p, project, "entity.update", domain.Row{"id": domain.ID(), "content": "任意不存在的对象"}, nil, nil)
	if _, err = s.Execute(ctx, p, missing); errorCode(err) != "not_found" {
		t.Fatal("ordinary missing identity gained prop qualification", err)
	}
	missingReceipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, missing.CommandID)
	if err != nil || missingReceipt.State != "not_found" || missingReceipt.Request != nil {
		t.Fatal("arbitrary missing entity gained a qualified prop refusal", missingReceipt, err)
	}
	legacyID := domain.ID()
	legacyCreate := envelope(p, project, "entity.create", domain.Row{"id": legacyID, "type": "prop", "title": "迁移前道具"}, []string{legacyID}, nil)
	if _, err = s.Execute(ctx, p, legacyCreate); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE commands SET command_request_json=NULL,prop_receipt=false WHERE id=$1`, legacyCreate.CommandID); err != nil {
		t.Fatal(err)
	}
	if _, err = executeWithEditLeases(t, s, ctx, p, envelope(p, project, "entity.delete", domain.Row{"id": legacyID}, []string{legacyID}, map[string]int64{legacyID: 1})); err != nil {
		t.Fatal(err)
	}
	legacyLate := envelope(p, project, "entity.update", domain.Row{"id": legacyID, "content": "旧道具窗口稍后才提交"}, []string{legacyID}, map[string]int64{legacyID: 1})
	if _, err = s.Execute(ctx, p, legacyLate); errorCode(err) != "command_rejected" {
		t.Fatal("legacy prop deletion lost original late-update refusal", err)
	}
	if r, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, legacyLate.CommandID); err != nil || r.State != "rejected" || r.Code != "not_found" {
		t.Fatal("legacy prop late refusal could not be recovered", r, err)
	}
	if _, err = s.CommandReceipt(ctx, p, project.ID, project.BranchID, legacyCreate.CommandID); errorCode(err) != "idempotency_conflict" {
		t.Fatal("legacy prop's private command history became a complete receipt", err)
	}
	before, _ := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	for _, original := range []struct {
		c domain.Command
		r domain.Result
	}{{create, result}, {update, updated}} {
		receipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, original.c.CommandID)
		if err != nil || receipt.State != "accepted" || receipt.Result == nil || !reflect.DeepEqual(*receipt.Result, original.r) || receipt.Request == nil || !sameTextRevisionJSON(marshalJSON(*receipt.Request), marshalJSON(original.c)) {
			t.Fatal("deleted prop lost original fact", receipt, err)
		}
		if replay, err := s.Execute(ctx, p, original.c); err != nil || !replay.Replayed {
			t.Fatal("deleted prop re-created on replay", replay, err)
		}
	}
	after, _ := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("historical receipt query recreated deleted prop")
	}
	// Existing generic note commands stay outside the new prop-only receipt scope.
	noteUpdate := envelope(p, project, "entity.update", domain.Row{"id": canon, "content": "仍是普通资料"}, []string{canon}, map[string]int64{canon: sourceRevision + 1})
	if _, err = s.Execute(ctx, p, noteUpdate); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CommandReceipt(ctx, p, project.ID, project.BranchID, noteUpdate.CommandID); errorCode(err) != "idempotency_conflict" {
		t.Fatal("generic note receipt scope expanded", err)
	}
	// A forged eligibility flag still cannot make a historical note change prove
	// that the command created/updated a prop.
	if _, err = s.Pool.Exec(ctx, `UPDATE commands SET prop_receipt=true,command_request_json=$2 WHERE id=$1`, noteUpdate.CommandID, string(marshalJSON(noteUpdate))); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CommandReceipt(ctx, p, project.ID, project.BranchID, noteUpdate.CommandID); errorCode(err) != "command_receipt_unavailable" {
		t.Fatal("forged flag bypassed historical prop evidence", err)
	}
}
