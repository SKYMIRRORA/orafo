package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
)

type deliveryFixture struct {
	s                                   *Store
	p                                   Principal
	pr                                  domain.Project
	draftID, renderID, coverID, videoID string
	bindings                            []domain.DeliveryBinding
	doc                                 domain.BriefDocument
}

func newDeliveryFixture(t *testing.T) *deliveryFixture {
	t.Helper()
	s, p, pr := fixture(t)
	ctx := context.Background()
	f := &deliveryFixture{s: s, p: p, pr: pr, draftID: domain.ID(), renderID: domain.ID(), coverID: domain.ID(), videoID: domain.ID()}
	for _, a := range []struct {
		id, mime string
		duration int
	}{{f.coverID, "image/png", 0}, {f.videoID, "video/mp4", 6000}} {
		_, e := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height,duration_ms) VALUES($1,$2,$3,'fixture',$4,100,$5,'fixture',1280,720,$6)`, a.id, p.WorkspaceID, pr.ID, a.mime, Hash(a.id), a.duration)
		if e != nil {
			t.Fatal(e)
		}
	}
	// A succeeded final render must carry a real, exact input chain. These are
	// metadata fixtures; physical rendering is verified by HTTP/media tests.
	entity, take := createEntity(t, s, p, pr), domain.ID()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label) VALUES($1,$2,$3,$4,$5,$6,'frozen image input')`, take, p.WorkspaceID, pr.ID, pr.BranchID, entity, f.coverID); e != nil {
		t.Fatal(e)
	}
	base, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	track := ""
	for _, r := range base.Tracks {
		if r["kind"] == "video" {
			track = domain.String(r, "id")
			break
		}
	}
	if _, e = executeWithEditLeases(t, s, ctx, p, envelope(p, pr, "clip.upsert", domain.Row{"id": domain.ID(), "entityId": entity, "takeId": take, "kind": "media", "trackId": track, "startTick": 0, "sourceInTick": 0, "durationTick": 6000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}, []string{entity}, nil)); e != nil {
		t.Fatal(e)
	}
	_, d := currentBrief(t, s, p, pr)
	d.Goal = "横版成片、封面及中文字幕"
	d.Deliverables = []domain.DeliverableRequirement{{ID: domain.ID(), Title: "横版成片", Format: "mp4", Required: true, Quantity: 1, ApproverID: p.UserID, AspectRatio: "16:9", DurationSeconds: 6}, {ID: domain.ID(), Title: "封面", Format: "png", Required: true, Quantity: 1, ApproverID: p.UserID, AspectRatio: "16:9"}, {ID: domain.ID(), Title: "中文字幕", Format: "srt", Required: true, Quantity: 1, ApproverID: p.UserID}}
	saveBriefTest(t, s, p, pr, d)
	f.doc = d
	snap, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	snap.Captions = []domain.Row{{"id": domain.ID(), "workspaceId": p.WorkspaceID, "projectId": pr.ID, "branchId": pr.BranchID, "timelineId": pr.TimelineID, "revision": 1, "startTick": 80, "endTick": 4880, "timebase": 1000, "text": "固定快照原文"}}
	raw, _ := json.Marshal(snap)
	_, e = s.Pool.Exec(ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state,asset_id) VALUES($1,$2,$3,$4,'fixture',$5,'{"mode":"final","width":1280,"height":720}','succeeded',$6)`, f.renderID, p.WorkspaceID, pr.ID, p.UserID, raw, f.videoID)
	if e != nil {
		t.Fatal(e)
	}
	f.bindings = []domain.DeliveryBinding{{RequirementID: d.Deliverables[0].ID, Kind: "video", RenderID: f.renderID, Language: "中文"}, {RequirementID: d.Deliverables[1].ID, Kind: "cover", AssetID: f.coverID, Language: "不适用"}, {RequirementID: d.Deliverables[2].ID, Kind: "subtitles", RenderID: f.renderID, Language: "中文"}}
	return f
}
func (f *deliveryFixture) save(t *testing.T, rebase bool) domain.Command {
	t.Helper()
	b, _ := currentBrief(t, f.s, f.p, f.pr)
	var rev int64
	_ = f.s.Pool.QueryRow(context.Background(), `SELECT revision FROM delivery_drafts WHERE id=$1`, f.draftID).Scan(&rev)
	c := envelope(f.p, f.pr, "delivery.saveDraft", domain.Row{"id": f.draftID, "briefId": b["id"], "bindings": deliveryJSON(f.bindings), "rebase": rebase}, nil, map[string]int64{f.draftID: rev, domain.String(b, "id"): int64(domain.Number(b, "revision"))})
	if _, e := f.s.Execute(context.Background(), f.p, c); e != nil {
		t.Fatal(e)
	}
	return c
}
func (f *deliveryFixture) freezeCommand(t *testing.T) (domain.Command, map[string]domain.Row) {
	t.Helper()
	ctx := context.Background()
	snap, e := f.s.Snapshot(ctx, f.p, f.pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	files, bodies, e := f.s.DeliveryPreparation(ctx, f.p, f.pr.ID, f.pr.BranchID, f.draftID)
	if e != nil {
		t.Fatal(e)
	}
	var dr int64
	f.s.Pool.QueryRow(ctx, `SELECT revision FROM delivery_drafts WHERE id=$1`, f.draftID).Scan(&dr)
	proof := map[string]domain.Row{}
	for _, file := range files {
		if file.Kind == "source-project" {
			proof[file.RequirementID] = domain.Row{"name": "source.zip", "mime_type": "application/zip", "size": 50, "sha256": Hash("source domain fixture"), "storage_key": "fixture-source", "sourceRenderId": file.RenderID, "sourceSnapshotSha256": file.Source.SnapshotSHA256, "sourceUseRecordsDigest": file.Source.UseRecordsDigest}
		} else if file.Kind == "notes" {
			body := bodies[file.RequirementID]
			proof[file.RequirementID] = domain.Row{"name": "notes.md", "mime_type": "text/plain; charset=utf-8", "size": len(body), "sha256": Hash(string(body)), "storage_key": "fixture-notes"}
		} else if file.Kind == "subtitles" {
			body := bodies[file.RequirementID]
			proof[file.RequirementID] = domain.Row{"name": "字幕.srt", "mime_type": "text/plain; charset=utf-8", "size": len(body), "sha256": Hash(string(body)), "storage_key": "fixture-srt"}
		} else {
			proof["asset:"+file.AssetID] = domain.Row{"sha256": file.SHA256, "size": file.Size}
		}
	}
	return envelope(f.p, f.pr, "delivery.freeze", domain.Row{"id": domain.ID(), "draftId": f.draftID}, nil, map[string]int64{f.pr.ID: snap.Project.Revision, f.draftID: dr, domain.String(snap.Brief, "id"): int64(domain.Number(snap.Brief, "revision"))}), proof
}
func (f *deliveryFixture) freeze(t *testing.T) domain.Row {
	t.Helper()
	c, proof := f.freezeCommand(t)
	result, e := f.s.ExecuteDelivery(context.Background(), f.p, c, proof)
	if e != nil {
		t.Fatal(e)
	}
	for _, ch := range result.Changes {
		if ch.ResourceType == "deliveryRevision" {
			return ch.After
		}
	}
	t.Fatal("fixed revision missing")
	return nil
}
func TestDeliveryFreezesExactFilesReviewAndReplay(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.save(t, false)
	c, proof := f.freezeCommand(t)
	if _, e := f.s.Execute(ctx, f.p, c); errorCode(e) != "delivery_preparation_required" {
		t.Fatalf("public command bypassed file verification: %v", e)
	}
	v, e := f.s.ExecuteDelivery(ctx, f.p, c, proof)
	if e != nil {
		t.Fatal(e)
	}
	replayed, ok, e := f.s.DeliveryReplay(ctx, f.p, c)
	if e != nil || !ok || !replayed.Replayed || replayed.EventID != v.EventID {
		t.Fatalf("receipt not replayed %v", e)
	}
	var d domain.Row
	for _, ch := range v.Changes {
		if ch.ResourceType == "deliveryRevision" {
			d = ch.After
		}
	}
	if d == nil {
		t.Fatal("no delivery")
	}
	files := deliveryFiles(d["files"])
	if len(files) != 3 || files[2].AssetID == "" || !strings.Contains(DeliverySRT(files[2].Captions), "固定快照原文") {
		t.Fatal("not actual frozen SRT")
	}
	fixed, e := f.s.FixedDelivery(ctx, f.p, f.pr.ID, f.pr.BranchID, domain.String(d, "id"))
	if e != nil {
		t.Fatal(e)
	}
	round := domain.DecodeRow(fixed["round"])
	target := domain.DecodeRow(domain.DecodeRow(round["snapshot"])["deliveryTarget"])
	if target["id"] != d["id"] {
		t.Fatal("review scope not fixed")
	}
	seal := envelope(f.p, f.pr, "delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": d["id"]}, nil, map[string]int64{domain.String(d, "id"): 1, domain.String(round, "id"): 1})
	if _, e = f.s.ExecuteDelivery(ctx, f.p, seal, proof); errorCode(e) != "delivery_review_required" {
		t.Fatalf("unapproved package: %v", e)
	}
	_, e = f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "review.decide", domain.Row{"roundId": round["id"], "decision": "approved", "note": "已逐项检查实际文件"}, nil, map[string]int64{domain.String(round, "id"): 1}))
	if e != nil {
		t.Fatal(e)
	}
	seal.ExpectedRevisions[domain.String(round, "id")] = 2
	for _, file := range files {
		proof["asset:"+file.AssetID] = domain.Row{"sha256": file.SHA256, "size": file.Size}
	}
	if _, e = f.s.Execute(ctx, f.p, seal); errorCode(e) != "delivery_preparation_required" {
		t.Fatal("seal verification bypass")
	}
	res, e := f.s.ExecuteDelivery(ctx, f.p, seal, proof)
	if e != nil {
		t.Fatal(e)
	}
	var pack domain.Row
	for _, ch := range res.Changes {
		if ch.ResourceType == "deliveryPackage" {
			pack = ch.After
		}
	}
	body := domain.String(pack, "manifest_json")
	if Hash(body) != domain.String(pack, "manifest_sha256") || !strings.Contains(body, "exact-delivery-files-and-brief") {
		t.Fatal("manifest not fixed")
	}
	f.doc.Deliverables[1].Title = "新版封面"
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	after, e := f.s.FixedDelivery(ctx, f.p, f.pr.ID, f.pr.BranchID, domain.String(d, "id"))
	if e != nil {
		t.Fatal(e)
	}
	if domain.String(domain.DecodeRow(after["package"]), "manifestJson") != body {
		t.Fatal("new brief rewrote old package")
	}
	for _, old := range []string{c.CommandID, seal.CommandID} {
		if _, e = f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "command.undo", domain.Row{"commandId": old}, nil, nil)); errorCode(e) != "not_undoable" {
			t.Fatalf("audit revision undo: %v", e)
		}
	}
	_, audit, e := f.s.ArchiveSnapshot(ctx, f.p, f.pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(audit["deliveryRevisions"].([]domain.Row)) != 1 || len(audit["deliveryPackages"].([]domain.Row)) != 1 {
		t.Fatal("source evidence lost from project archive")
	}
}
func TestDeliveryMissingCASRebaseScopeAndRevocation(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	all := f.bindings
	f.bindings = all[:1]
	f.save(t, false)
	v, e := f.s.DeliveryContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	pf := v["preflight"].(domain.DeliveryPreflight)
	if pf.Ready || pf.Bound != 1 || pf.Required != 3 {
		t.Fatal("one success is not delivery complete")
	}
	f.bindings = all
	c := f.save(t, false)
	c.CommandID = domain.ID()
	if _, e = f.s.Execute(ctx, f.p, c); errorCode(e) != "revision_conflict" {
		t.Fatal("stale draft accepted")
	}
	f.doc.Deliverables = append(f.doc.Deliverables, domain.DeliverableRequirement{ID: domain.ID(), Title: "竖版渠道视频", Format: "mp4", Quantity: 1, Required: true, ApproverID: f.p.UserID, AspectRatio: "9:16"})
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	b, _ := currentBrief(t, f.s, f.p, f.pr)
	var dr int64
	f.s.Pool.QueryRow(ctx, `SELECT revision FROM delivery_drafts WHERE id=$1`, f.draftID).Scan(&dr)
	c = envelope(f.p, f.pr, "delivery.saveDraft", domain.Row{"id": f.draftID, "briefId": b["id"], "bindings": deliveryJSON(all)}, nil, map[string]int64{f.draftID: dr, domain.String(b, "id"): int64(domain.Number(b, "revision"))})
	if _, e = f.s.Execute(ctx, f.p, c); errorCode(e) != "brief_changed" {
		t.Fatalf("implicit rebase %v", e)
	}
	f.save(t, true)
	v, _ = f.s.DeliveryContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if v["preflight"].(domain.DeliveryPreflight).Ready {
		t.Fatal("new required variant falsely complete")
	}
	foreign := f.p
	foreign.WorkspaceID = domain.ID()
	if _, e = f.s.DeliveryContext(ctx, foreign, f.pr.ID, f.pr.BranchID); errorCode(e) != "not_found" {
		t.Fatal("cross workspace read")
	}
	_, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Execute(ctx, f.p, c); errorCode(e) != "not_found" && errorCode(e) != "forbidden" {
		t.Fatalf("revoked write %v", e)
	}
}
func TestDeliverySubtitleCannotFollowCurrentTimelineOrOtherRender(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.save(t, false)
	_, e := f.s.Pool.Exec(ctx, `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text) VALUES($1,$2,$3,$4,$5,0,1000,'当前改字，不进入旧成片字幕')`, domain.ID(), f.p.WorkspaceID, f.pr.ID, f.pr.BranchID, f.pr.TimelineID)
	if e != nil {
		t.Fatal(e)
	}
	files, bodies, e := f.s.DeliveryPreparation(ctx, f.p, f.pr.ID, f.pr.BranchID, f.draftID)
	if e != nil {
		t.Fatal(e)
	}
	if len(files) != 3 {
		t.Fatal("missing files")
	}
	for _, body := range bodies {
		if strings.Contains(string(body), "当前改字") || !strings.Contains(string(body), "固定快照原文") {
			t.Fatal("subtitles taken from live project")
		}
	}
	f.bindings[2].RenderID = domain.ID()
	f.save(t, false)
	v, e := f.s.DeliveryContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if v["preflight"].(domain.DeliveryPreflight).Ready {
		t.Fatal("unrelated render accepted")
	}
}

func TestDeliveryApprovalCannotBeInheritedOrSealedAfterReviewerRevocation(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	reviewer := collabMember(t, f.s, f.p, "reviewer")
	for i := range f.doc.Deliverables {
		f.doc.Deliverables[i].ApproverID = reviewer.UserID
	}
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	f.save(t, false)
	d := f.freeze(t)
	roundID := domain.String(d, "round_id")
	// Owner is not implicitly an approver when another member was explicitly assigned.
	if _, e := f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "review.decide", domain.Row{"roundId": roundID, "decision": "approved"}, nil, map[string]int64{roundID: 1})); errorCode(e) != "forbidden" {
		t.Fatalf("unassigned owner approved: %v", e)
	}
	if _, e := f.s.Execute(ctx, reviewer, envelope(reviewer, f.pr, "review.decide", domain.Row{"roundId": roundID, "decision": "approved", "note": "检查文件"}, nil, map[string]int64{roundID: 1})); e != nil {
		t.Fatal(e)
	}
	proof := map[string]domain.Row{}
	for _, file := range deliveryFiles(d["files"]) {
		proof["asset:"+file.AssetID] = domain.Row{"sha256": file.SHA256, "size": file.Size}
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, reviewer.UserID); e != nil {
		t.Fatal(e)
	}
	c := envelope(f.p, f.pr, "delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": d["id"]}, nil, map[string]int64{domain.String(d, "id"): 1, roundID: 2})
	if _, e := f.s.ExecuteDelivery(ctx, f.p, c, proof); errorCode(e) != "delivery_review_required" {
		t.Fatalf("revoked approval sealed: %v", e)
	}
	for i := range f.doc.Deliverables {
		f.doc.Deliverables[i].ApproverID = f.p.UserID
	}
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	f.save(t, true)
	second := f.freeze(t)
	if domain.Number(second, "ordinal") != 2 || second["round_id"] == d["round_id"] {
		t.Fatal("new version reused old review identity")
	}
	fixed, e := f.s.FixedDelivery(ctx, f.p, f.pr.ID, f.pr.BranchID, domain.String(second, "id"))
	if e != nil {
		t.Fatal(e)
	}
	if domain.String(domain.DecodeRow(fixed["round"]), "status") != "open" || len(fixed["decisions"].([]domain.Row)) != 0 {
		t.Fatal("old approval inherited")
	}
}
