package data

import (
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func changeSetTestCommand(p Principal, project domain.Project, plan domain.ChangeSetPlanV1) domain.Command {
	c := envelope(p, project, "clip.replaceTake", domain.Row{"usageId": plan.Request.UsageID, "oldTakeId": plan.OldMedia.TakeID, "newTakeId": plan.NewMedia.TakeID, "sourceMap": plan.SourceMap, "changeSet": plan}, []string{plan.EntityID}, plan.ExpectedRevisions)
	c.Scope.UsageIDs = []string{plan.Request.UsageID}
	return c
}
func changeSetTestClip(t *testing.T, snapshot domain.Snapshot, id string) domain.Row {
	t.Helper()
	for _, row := range snapshot.Clips {
		if domain.String(row, "id") == id {
			return row
		}
	}
	t.Fatalf("original clip %s missing", id)
	return nil
}
func TestChangeSetPGOriginalCommandProtectionLeaseAndRecovery(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	asset, next := domain.ID(), domain.ID()
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "changeset-candidate.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("1", 64), "storage_key": "domain-fixture/" + asset, "duration_ms": 12000}, "take": domain.Row{"id": next, "entity_id": f.entity, "asset_id": asset, "label": "原候选"}}, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	caption, transcript, segment := domain.ID(), domain.ID(), domain.ID()
	var oldAsset string
	if e := f.store.Pool.QueryRow(ctx, `SELECT asset_id::text FROM takes WHERE id=$1`, f.take).Scan(&oldAsset); e != nil {
		t.Fatal(e)
	}
	source := domain.TranscriptSource{EntityID: f.entity, TakeID: f.take, AssetID: oldAsset, Timebase: 1000, StartTick: 0, EndTick: 5000}
	doc := domain.TranscriptDocument{SchemaVersion: 1, Segments: []domain.TranscriptSegment{{ID: segment, StartTick: 2000, EndTick: 3000, Text: "保护原对白字幕", SpeakerID: "s", Alignment: "provider"}}, Speakers: []domain.TranscriptSpeaker{{ID: "s", Label: "角色"}}}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document) VALUES($1,$2,$3,$4,$5,$6)`, transcript, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, sqlValue(asRow(source)), sqlValue(asRow(doc))); e != nil {
		t.Fatal(e)
	}
	anchor := domain.Row{"transcriptId": transcript, "segmentId": segment, "usageId": f.a, "takeId": f.take, "assetId": oldAsset, "sourceStartTick": 2000, "sourceEndTick": 3000, "needsReview": false}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text,source_anchor) VALUES($1,$2,$3,$4,$5,1000,2000,'保护原对白字幕',$6)`, caption, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, f.project.TimelineID, sqlValue(anchor)); e != nil {
		t.Fatal(e)
	}
	req := domain.ChangeSetRequestV1{SchemaVersion: 1, Kind: domain.ChangeSetUsageReplaceV1, BranchID: f.project.BranchID, UsageID: f.a, NewTakeID: next, Evidence: "仅换这一处，原独立对白与其他使用保持"}
	preview := func() domain.ChangeSetPlanV1 {
		t.Helper()
		p, e := f.store.PreviewChangeSet(ctx, f.actor, f.project.ID, req)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	counts := func() []int64 {
		t.Helper()
		v := []int64{}
		for _, table := range []string{"commands", "entity_revisions", "domain_events", "outbox", "clip_replacement_plans"} {
			var n int64
			if e := f.store.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); e != nil {
				t.Fatal(e)
			}
			v = append(v, n)
		}
		return v
	}
	before := f.snapshot(t)
	ledger := counts()
	plan := preview()
	again := preview()
	if !plan.ValidDigest() || !reflect.DeepEqual(plan, again) || !reflect.DeepEqual(before, f.snapshot(t)) || !reflect.DeepEqual(ledger, counts()) {
		t.Fatal("rollback-only preview wrote or changed identity")
	}
	if len(plan.WriteSet) != 1 || plan.WriteSet[0].ResourceID != f.a || len(plan.ReadSet) != len(plan.ProtectSet) {
		t.Fatal("incomplete typed scope")
	}
	t.Run("cross-timeline caption is outside the first adapter and cannot become an unpreviewed write", func(t *testing.T) {
		otherTimeline, otherCaption := domain.ID(), domain.ID()
		if _, e := f.store.Pool.Exec(ctx, `INSERT INTO timelines(id,workspace_id,project_id,branch_id,name) VALUES($1,$2,$3,$4,'历史另一时间线')`, otherTimeline, f.actor.WorkspaceID, f.project.ID, f.project.BranchID); e != nil {
			t.Fatal(e)
		}
		defer f.store.Pool.Exec(ctx, `DELETE FROM timelines WHERE id=$1`, otherTimeline)
		if _, e := f.store.Pool.Exec(ctx, `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text,source_anchor) VALUES($1,$2,$3,$4,$5,1000,2000,'跨线原对白',$6)`, otherCaption, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, otherTimeline, sqlValue(anchor)); e != nil {
			t.Fatal(e)
		}
		defer f.store.Pool.Exec(ctx, `DELETE FROM captions WHERE id=$1`, otherCaption)
		if _, e := f.store.PreviewChangeSet(ctx, f.actor, f.project.ID, req); errorCode(e) != "unsupported_operation" {
			t.Fatalf("cross-line dependency omitted from preview: %v", e)
		}
		crossBefore := f.snapshot(t)
		original := changeSetTestCommand(f.actor, f.project, plan)
		originalCounts := counts()
		assertOriginalRefusal := func(err error) {
			t.Helper()
			var de *domain.Error
			if !errors.As(err, &de) || de.Code != "command_rejected" || domain.String(domain.DecodeRow(domain.DecodeRow(de.Details)["commandAdmission"]), "code") != "unsupported_operation" {
				t.Fatalf("original rejection wrapper/code missing: %v", err)
			}
		}
		_, rejection := f.store.Execute(ctx, f.actor, original)
		assertOriginalRefusal(rejection)
		receipt, receiptError := f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, original.CommandID)
		if receiptError != nil || receipt.State != "rejected" || receipt.Code != "unsupported_operation" || receipt.Request == nil || receipt.Request.CommandID != original.CommandID {
			t.Fatalf("original cross-line refusal receipt missing: %+v %v", receipt, receiptError)
		}
		_, replayedRefusal := f.store.Execute(ctx, f.actor, original)
		assertOriginalRefusal(replayedRefusal)
		if !reflect.DeepEqual(originalCounts, counts()) {
			t.Fatal("original rejected command was executed or wrote canonical events on replay")
		}
		var currentAnchor []byte
		if e := f.store.Pool.QueryRow(ctx, `SELECT source_anchor FROM captions WHERE id=$1`, otherCaption).Scan(&currentAnchor); e != nil {
			t.Fatal(e)
		}
		if !sameTextRevisionJSON(currentAnchor, marshalJSON(anchor)) || !reflect.DeepEqual(crossBefore, f.snapshot(t)) {
			t.Fatal("cross-line caption or canonical data changed despite adapter rejection")
		}
	})
	t.Run("reject tampered protection and arbitrary write without changing canonical", func(t *testing.T) {
		bad := plan
		bad.ProtectSet = append([]domain.ChangeSetRefV1(nil), plan.ProtectSet[1:]...)
		bad.Digest = ""
		bad.Digest = domain.ChangeSetDigest(bad)
		if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, changeSetTestCommand(f.actor, f.project, bad)); errorCode(e) != "revision_conflict" {
			t.Fatalf("removed protection accepted: %v", e)
		}
		command := changeSetTestCommand(f.actor, f.project, plan)
		body := domain.DecodeRow(command.Payload)
		body["newTakeId"] = f.take
		command.Payload = marshalJSON(body)
		if _, e := f.store.Execute(ctx, f.actor, command); e == nil {
			t.Fatal("body escaped write set")
		}
		if !reflect.DeepEqual(before, f.snapshot(t)) {
			t.Fatal("rejection changed canonical")
		}
	})
	command := changeSetTestCommand(f.actor, f.project, plan)
	t.Run("preserve original lease and reject another member proof", func(t *testing.T) {
		if _, e := f.store.Execute(ctx, f.actor, command); errorCode(e) != "lease_required" {
			t.Fatalf("lease bypassed: %v", e)
		}
		editor := collabMember(t, f.store, f.actor, "editor")
		if _, e := f.store.Pool.Exec(ctx, `UPDATE edit_leases SET expires_at=now()-interval '1 second' WHERE project_id=$1`, f.project.ID); e != nil {
			t.Fatal(e)
		}
		client := newCollabClient(t, f.store, editor, f.project)
		proof := client.acquire(t, f.store, "timeline", f.project.TimelineID)
		otherProof := command
		otherProof.EditLeases = []domain.EditLeaseProof{proof}
		if _, e := f.store.Execute(ctx, f.actor, otherProof); errorCode(e) != "lease_lost" {
			t.Fatalf("other holder proof accepted: %v", e)
		}
		if _, e := f.store.ApplyLeaseAction(ctx, editor, f.project.ID, "timeline", f.project.TimelineID, client.action("release", proof.Generation)); e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(before, f.snapshot(t)) {
			t.Fatal("lease rejection changed canonical")
		}
	})
	t.Run("apply one usage and only allow original caption invalidation", func(t *testing.T) {
		result, e := executeWithEditLeases(t, f.store, ctx, f.actor, command)
		if e != nil {
			t.Fatal(e)
		}
		after := f.snapshot(t)
		for _, clip := range after.Clips {
			if domain.String(clip, "id") == f.a {
				if domain.String(clip, "takeId") != next || domain.Number(clip, "startTick") != 0 || domain.Number(clip, "durationTick") != 4000 || domain.Number(clip, "volume") != 1 {
					t.Fatal("changed protected placement/audio")
				}
			} else if !reflect.DeepEqual(clip, changeSetTestClip(t, before, domain.String(clip, "id"))) {
				t.Fatal("changed sibling usage")
			}
		}
		if len(after.Captions) != 1 || domain.String(after.Captions[0], "text") != "保护原对白字幕" || domain.Number(after.Captions[0], "startTick") != 1000 || domain.Number(after.Captions[0], "endTick") != 2000 || domain.DecodeRow(after.Captions[0]["sourceAnchor"])["needsReview"] != true {
			t.Fatal("lost caption protection or failed original invalidation")
		}
		if !reflect.DeepEqual(before.Takes, after.Takes) {
			t.Fatal("usage replacement changed node adoption")
		}
		replay, e := f.store.Execute(ctx, f.actor, command)
		if e != nil || !replay.Replayed || replay.CommandID != result.CommandID {
			t.Fatalf("same ID did not restore original: %+v %v", replay, e)
		}
		receipt, e := f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, command.CommandID)
		if e != nil || receipt.State != "accepted" || receipt.Request == nil || !hasChangeSetPayload(receipt.Request.Payload) {
			t.Fatalf("original proof missing: %+v %v", receipt, e)
		}
		if !reflect.DeepEqual(after, f.snapshot(t)) {
			t.Fatal("GET/replay changed data")
		}
	})
	t.Run("stale protected dependency blocks apply without overwriting either side", func(t *testing.T) {
		req.NewTakeID = f.take
		old := preview()
		beforeSibling := f.clip(f.b, 6000, 0, 2000)
		beforeSibling["volume"] = 0.5
		if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", beforeSibling, []string{f.entity}, map[string]int64{f.b: 1})); e != nil {
			t.Fatal(e)
		}
		human := f.snapshot(t)
		if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, changeSetTestCommand(f.actor, f.project, old)); errorCode(e) != "revision_conflict" {
			t.Fatalf("protected sibling CAS missed: %v", e)
		}
		if !reflect.DeepEqual(human, f.snapshot(t)) {
			t.Fatal("stale proposal overwrote human edit")
		}
	})
	t.Run("source scopes and current roles stay authoritative", func(t *testing.T) {
		wrong := req
		wrong.BranchID = domain.ID()
		if _, e := f.store.PreviewChangeSet(ctx, f.actor, f.project.ID, wrong); e == nil {
			t.Fatal("foreign branch accepted")
		}
		viewer := collabMember(t, f.store, f.actor, "viewer")
		if _, e := f.store.PreviewChangeSet(ctx, viewer, f.project.ID, req); errorCode(e) != "forbidden" {
			t.Fatalf("viewer prepared mutation: %v", e)
		}
		_, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID)
		if e != nil {
			t.Fatal(e)
		}
		defer f.store.Pool.Exec(ctx, `UPDATE memberships SET role='owner',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID)
		if _, e = f.store.PreviewChangeSet(ctx, f.actor, f.project.ID, req); errorCode(e) != "forbidden" {
			t.Fatalf("stale owner principal bypassed role: %v", e)
		}
	})
}

func TestChangeSetProtectionProjectionDoesNotGrantContentWrites(t *testing.T) {
	before := domain.Row{"id": domain.ID(), "text": "原对白", "start_tick": int64(1), "end_tick": int64(3), "revision": 1, "source_anchor": domain.Row{"takeId": "old", "needsReview": false}}
	raw, _ := json.Marshal(before)
	var after domain.Row
	json.Unmarshal(raw, &after)
	after["revision"] = 2
	changedAnchor := domain.DecodeRow(after["source_anchor"])
	changedAnchor["needsReview"] = true
	after["source_anchor"] = changedAnchor
	a, _ := changeSetProjection("caption", "caption.content_timing_and_source", before)
	b, _ := changeSetProjection("caption", "caption.content_timing_and_source", after)
	if domain.ChangeSetDigest(a) != domain.ChangeSetDigest(b) {
		t.Fatal("original review marker not allowed")
	}
	after["text"] = "偷偷改对白"
	b, _ = changeSetProjection("caption", "caption.content_timing_and_source", after)
	if domain.ChangeSetDigest(a) == domain.ChangeSetDigest(b) {
		t.Fatal("content write escaped protection")
	}
}

func TestChangeSetCaptionInvalidationRequiresBothDeclaredSets(t *testing.T) {
	usage, caption := domain.ID(), domain.ID()
	before, after := domain.Row{"source_anchor": domain.Row{"usageId": usage, "needsReview": false}}, domain.Row{"source_anchor": domain.Row{"usageId": usage, "needsReview": true}}
	change := domain.Change{ResourceType: "caption", ResourceID: caption, Before: before, After: after, Fields: []string{"source_anchor"}}
	read := domain.ChangeSetRefV1{ResourceType: "caption", ResourceID: caption, Selector: "resource"}
	protect := domain.ChangeSetRefV1{ResourceType: "caption", ResourceID: caption, Selector: "caption.content_timing_and_source"}
	for _, test := range []struct {
		name            string
		reads, protects []domain.ChangeSetRefV1
		allowed         bool
	}{{"undeclared", nil, nil, false}, {"only read", []domain.ChangeSetRefV1{read}, nil, false}, {"only protected", nil, []domain.ChangeSetRefV1{protect}, false}, {"both fixed", []domain.ChangeSetRefV1{read}, []domain.ChangeSetRefV1{protect}, true}} {
		t.Run(test.name, func(t *testing.T) {
			plan := domain.ChangeSetPlanV1{Request: domain.ChangeSetRequestV1{UsageID: usage}, ReadSet: test.reads, ProtectSet: test.protects}
			e := verifyChangeSetChanges(plan, domain.ID(), []domain.Change{change})
			if (e == nil) != test.allowed {
				t.Fatalf("unpreviewed caption validity marker allowed=%v: %v", e == nil, e)
			}
		})
	}
}
