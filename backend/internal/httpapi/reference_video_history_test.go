package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func referenceInstall(t *testing.T, f *referenceHTTPFixture) harness.ReferenceVideoMethodSelectionV1 {
	t.Helper()
	ctx := context.Background()
	s := harness.ReferenceVideoMethodDefinitionV1()
	s.ID = "project.reference-fixture"
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, s, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	var out harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		preview, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, kind, id, saved.ID+"@"+saved.Version, f.a.Gateway)
		if e != nil || !preview.Ready {
			t.Fatal("install preview", preview, e)
		}
		out, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: id, Kind: kind, TargetRef: saved.ID + "@" + saved.Version, ExpectedRevision: preview.ExpectedRevision, PreviewDigest: preview.Digest}, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
	}
	return harness.ReferenceVideoMethodSelectionV1{SkillRef: saved.ID + "@" + saved.Version, MethodSelection: harness.MethodSelection{InstallID: id, ExpectedRevision: out.Revision, DependencyLockID: out.DependencyLockID}}
}
func referenceDisable(t *testing.T, f *referenceHTTPFixture, m harness.ReferenceVideoMethodSelectionV1) {
	t.Helper()
	ctx := context.Background()
	preview, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.disable", m.MethodSelection.InstallID, m.SkillRef, f.a.Gateway)
	if e != nil || !preview.Ready {
		t.Fatal(e, preview)
	}
	_, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: m.MethodSelection.InstallID, Kind: "install.disable", TargetRef: m.SkillRef, ExpectedRevision: preview.ExpectedRevision, PreviewDigest: preview.Digest}, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
}
func TestReferenceVideoMethodInstallHistoryAndOriginalRecovery(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	m := referenceInstall(t, f)
	f.in.Method = &m
	f.in.Purpose = &domain.ReferenceVideoPurposeV1{Goal: "原素材节奏 <>&\n保持未知", Dimensions: []string{"narrative"}}
	ad := f.admit(t)
	f.execute(t, ad)
	review := f.review(t)
	write := referenceReviewWrite(review.Document, 0)
	var saved data.ReferenceVideoReviewReceiptV1
	f.call(t, "POST", f.path()+"/review", write, &saved)
	var history harness.ReferenceVideoHistoryV1
	f.call(t, "GET", f.base+"/history"+f.query()+"&limit=1", nil, &history)
	if len(history.Entries) != 1 || history.Entries[0].Admission.RequestHash != ad.RequestHash || history.Entries[0].CalculationState != "succeeded" || history.Entries[0].SavedObservations != 1 || history.Entries[0].SavedShotDrafts != 0 {
		t.Fatal("calculations must not imply human completion", history)
	}
	var ops harness.ReferenceVideoOperationsV1
	f.call(t, "GET", f.path()+"/operations"+f.query(), nil, &ops)
	if len(ops.Entries) != 1 || ops.Entries[0].OperationID != write.OperationID || ops.Entries[0].Kind != "review" || ops.Entries[0].RequestHash != saved.RequestHash {
		t.Fatal(ops)
	}
	installs, e := f.a.Repo.MethodInstalls(context.Background(), f.scope, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(installs)
	if !strings.Contains(string(raw), `"historicalRuns":1`) {
		t.Fatalf("method counted wrong: %s", raw)
	}
	referenceDisable(t, f, m)
	var recovered harness.ReferenceVideoAdmissionV1
	f.call(t, "GET", f.path()+"/admission"+f.query(), nil, &recovered)
	if string(productHTTPJSON(recovered)) != string(productHTTPJSON(ad)) {
		t.Fatal("disabled install rewrote old receipt")
	}
	next := referenceReviewWrite(*saved.Document, 1)
	r := request(f.s, "POST", f.path()+"/review", next, f.cookie, f.csrf)
	if r.Code == 200 || !strings.Contains(r.Body.String(), "reference_video_method_changed") {
		t.Fatalf("disabled new review %d %s", r.Code, r.Body.String())
	}
	var old data.ReferenceVideoReviewReceiptV1
	f.call(t, "GET", f.path()+"/review-operations/"+write.OperationID+f.query(), nil, &old)
	if old.RequestHash != saved.RequestHash {
		t.Fatal("old review unreadable")
	}
	referenceWire(t, "method-history", history)
	referenceWire(t, "method-operations", ops)
	referenceWire(t, "method-admission", ad)
}
func TestReferenceVideoMethodBeforeWorkGateAndStrictScope(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	m := referenceInstall(t, f)
	f.in.Method = &m
	f.in.Purpose = &domain.ReferenceVideoPurposeV1{Goal: "检查来源", Dimensions: []string{"composition-camera"}}
	ad := f.admit(t)
	tick, e := f.a.ProductionReconcile(context.Background(), harness.ProductionTickInput{PlanID: ad.PlanID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	referenceDisable(t, f, m)
	if _, e = f.a.ProductionExecuteLocal(context.Background(), tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	var taskState, taskReason string
	if e = f.store.Pool.QueryRow(context.Background(), `SELECT state,reason FROM production_tasks WHERE id=$1`, ad.TaskID).Scan(&taskState, &taskReason); e != nil || taskState != "failed" || !strings.Contains(taskReason, "REFERENCE_VIDEO_METHOD_CHANGED") {
		t.Fatal("disabled method must settle a typed failure before processing", taskState, taskReason, e)
	}
	var results, attempts int
	f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM reference_video_results`).Scan(&results)
	f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_attempts`).Scan(&attempts)
	if results != 0 || attempts != 0 {
		t.Fatal("method denied after work", results, attempts)
	}
	var page harness.ReferenceVideoHistoryV1
	f.call(t, "GET", f.base+"/history"+f.query(), nil, &page)
	if len(page.Entries) != 1 {
		t.Fatal(page)
	}
	r := request(f.s, "GET", f.base+"/history?branchId="+domain.ID(), nil, f.cookie, f.csrf)
	if r.Code == 200 {
		t.Fatal("foreign branch history")
	}
	r = request(f.s, "GET", f.path()+"/operations"+f.query()+"&cursor=notvalid", nil, f.cookie, f.csrf)
	if r.Code == 200 {
		t.Fatal("bad cursor accepted")
	}
}
func TestReferenceVideoHistoryPaginationDoesNotDropOriginals(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	want := map[string]bool{}
	for i := 0; i < 3; i++ {
		f.in.OperationID = domain.ID()
		ad := f.admit(t)
		want[ad.OperationID] = true
	}
	cursor := ""
	seen := map[string]bool{}
	for n := 0; n < 3; n++ {
		var page harness.ReferenceVideoHistoryV1
		f.call(t, "GET", f.base+"/history"+f.query()+"&limit=1&cursor="+cursor, nil, &page)
		if len(page.Entries) != 1 || seen[page.Entries[0].Admission.OperationID] {
			t.Fatal("duplicate/drop", page)
		}
		id := page.Entries[0].Admission.OperationID
		if !want[id] {
			t.Fatal(id)
		}
		seen[id] = true
		cursor = page.NextCursor
	}
	if cursor != "" || len(seen) != 3 {
		t.Fatal("pagination end", cursor, seen)
	}
}

func TestReferenceVideoInstalledBuiltinEditableShotJourney(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	ctx := context.Background()
	id := domain.ID()
	ref := "orafo.reference-video@1.0.0"
	var installed harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		preview, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, kind, id, ref, f.a.Gateway)
		if e != nil || !preview.Ready {
			t.Fatal(preview, e)
		}
		installed, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: id, Kind: kind, TargetRef: ref, ExpectedRevision: preview.ExpectedRevision, PreviewDigest: preview.Digest}, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
	}
	f.in.Method = &harness.ReferenceVideoMethodSelectionV1{SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: id, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}}
	f.in.Purpose = &domain.ReferenceVideoPurposeV1{Goal: "核对节奏，写自己的镜头 <>&\n不声称模型看过画面", Dimensions: []string{"narrative", "composition-camera"}}
	ad := f.admit(t)
	f.execute(t, ad)
	var view harness.ReferenceVideoViewV1
	f.call(t, "GET", f.path()+f.query(), nil, &view)
	review := f.review(t)
	referenceWire(t, "initial-view", view)
	referenceWire(t, "initial-review", review)
	if dir := os.Getenv("ORAFO_REFERENCE_METHOD_WIRE_DIR"); dir != "" {
		mediaDir := filepath.Join(dir, "installed-journey-media")
		if e := os.MkdirAll(mediaDir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(mediaDir, "source.mp4"), f.raw, 0600); e != nil {
			t.Fatal(e)
		}
		for i, segment := range review.Document.Segments {
			r := request(f.s, "GET", fmt.Sprintf("%s/frames/%d%s", f.path(), i, f.query()), nil, f.cookie, f.csrf)
			if r.Code != 200 || data.Hash(r.Body.String()) != segment.Evidence.PNGSHA256 {
				t.Fatal("actual UI evidence bytes")
			}
			if e := os.WriteFile(filepath.Join(mediaDir, fmt.Sprintf("frame-%d.png", i)), r.Body.Bytes(), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	var snapshot json.RawMessage
	f.call(t, "GET", "/api/v1/projects/"+f.project.ID+f.query(), nil, &snapshot)
	referenceWire(t, "initial-project", snapshot)
	installs, e := f.a.Repo.MethodInstalls(ctx, f.scope, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	referenceWire(t, "installs", installs)
	observation := referenceReviewWrite(review.Document, 0)
	var rec data.ReferenceVideoReviewReceiptV1
	f.call(t, "POST", f.path()+"/review", observation, &rec)
	referenceWire(t, "observation-receipt", rec)
	draft := domain.ReferenceVideoReviewWriteV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: f.project.BranchID, ExpectedRevision: rec.Document.Revision, ExpectedDigest: rec.Document.Digest, SegmentID: rec.Document.Segments[0].ID, Kind: "draft", Draft: &domain.ReferenceVideoShotDraftV1{Title: "作者自己的镜头", Content: "保留未确定观察；重新安排自己的场景动作 <>&", DurationSeconds: 3}}
	f.call(t, "POST", f.path()+"/review", draft, &rec)
	referenceWire(t, "draft-receipt", rec)
	r := domain.ReferenceVideoAdoptionRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, ExpectedReviewRevision: rec.Document.Revision, ExpectedReviewDigest: rec.Document.Digest, Kind: "adopt", Reason: "核对真实原帧与作者镜头稿", Shots: []domain.ReferenceVideoShotPlacementV1{{SegmentID: draft.SegmentID, X: 100, Y: 100}}}
	plan := f.adoptionPreview(t, r)
	accepted := f.adopt(t, plan)
	var lost data.ReferenceVideoAdoptionReceiptV1
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &lost)
	if accepted.State != "accepted" || !reflect.DeepEqual(accepted, lost) || len(accepted.Result.Changes) != 6 {
		t.Fatal("full command recovery", accepted, lost)
	}
	referenceWire(t, "adoption-plan", plan)
	referenceWire(t, "adoption-receipt", accepted)
	f.call(t, "GET", "/api/v1/projects/"+f.project.ID+f.query(), nil, &snapshot)
	referenceWire(t, "adopted-project", snapshot)
	var entities, takes, clips int
	f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM creative_entities WHERE type='shot'),(SELECT count(*) FROM takes WHERE id=$1 AND selected=false AND status='candidate'),(SELECT count(*) FROM clips)`, plan.Items[0].TakeID).Scan(&entities, &takes, &clips)
	if entities != 1 || takes != 1 || clips != 0 {
		t.Fatal("authored shot, candidate evidence, unchanged timeline", entities, takes, clips)
	}
	var history harness.ReferenceVideoHistoryV1
	f.call(t, "GET", f.base+"/history"+f.query(), nil, &history)
	referenceWire(t, "history", history)
	var operations harness.ReferenceVideoOperationsV1
	f.call(t, "GET", f.path()+"/operations"+f.query(), nil, &operations)
	referenceWire(t, "operations", operations)
	undo := r
	undo.CommandID = domain.ID()
	undo.Kind = "undo"
	undo.Shots = nil
	undo.OriginalCommandID = r.CommandID
	undo.Reason = "明确撤回刚才的新镜头"
	undoPlan := f.adoptionPreview(t, undo)
	undoRec := f.adopt(t, undoPlan)
	if undoRec.State != "accepted" || len(undoRec.Result.Changes) != 6 {
		t.Fatal(undoRec)
	}
	referenceWire(t, "undo-plan", undoPlan)
	referenceWire(t, "undo-receipt", undoRec)
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &lost)
	if !reflect.DeepEqual(lost, accepted) {
		t.Fatal("original adoption drifted after undo")
	}
}
