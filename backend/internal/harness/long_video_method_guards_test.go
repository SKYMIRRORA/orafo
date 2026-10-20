package harness

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestLongVideoPGAuthorRewordingKeepsOriginalTranscriptAndRequiresCaptionReview(t *testing.T) {
	v := newLongVideoFixture(t)
	v.proposal.Shorts[0].Entries[0].CaptionText = "作者重新表述，尚未取得当前声音核对。"
	plan := longVideoAdoptFixture(t, v)
	for _, out := range plan.LongVideo.Outputs {
		snap, e := v.f.s.SnapshotBranch(v.ctx, v.f.p, v.f.project.ID, out.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		if len(data.CaptionReviewIDs(snap)) != 1 || data.ValidateCaptionSources(snap) == nil {
			t.Fatal("author words were falsely treated as reviewed source speech")
		}
		found := false
		for _, c := range snap.Captions {
			if domain.String(c, "text") == v.proposal.Shorts[0].Entries[0].CaptionText {
				found = true
				anchor := domain.DecodeRow(c["sourceAnchor"])
				if anchor["needsReview"] != true || domain.String(anchor, "originalSourceText") != "保留完整条件。" {
					t.Fatal("original caption evidence lost")
				}
			}
		}
		if !found {
			t.Fatal("saved author wording lost")
		}
		var transcript domain.TranscriptDocument
		if e = json.Unmarshal(marshal(snap.Transcripts[0]["document"]), &transcript); e != nil {
			t.Fatal(e)
		}
		if len(transcript.Segments) == 0 || transcript.Segments[0].Text != "保留完整条件。" {
			t.Fatal("author wording rewrote original transcript")
		}
	}
}

func TestLongVideoPGRejectedComicIdentityCannotBeReadmitted(t *testing.T) {
	v := newLongVideoFixture(t)
	f, ctx := v.f, v.ctx
	skill := builtinComicStructureV1()
	installed := methodEnabled(t, f, skill)
	id := f.scope.ObjectIDs[0]
	request := ComicMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: f.scope.BranchID, SkillRef: methodRef(skill), MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: domain.ComicMethodInputV1{Source: domain.ComicMethodSourceSelectionV1{Kind: "entity-content", EntityID: id, ResourceID: id, Revision: 1, ContentSHA256: domain.ScriptHash("原稿")}, Goal: "合成拒绝身份隔离", PageWidth: 1200, PageHeight: 1800, ReadingDirection: "ltr", FontSize: 28, MaxOutputTokens: 2048, MaxDurationSeconds: 3600}}
	original, e := f.a.Repo.CreateComicMethodInvocation(ctx, f.scope, CreateComicMethodInvocationV1{Request: request, ExpectedPreviewDigest: strings.Repeat("0", 64)}, f.a.Gateway)
	if e != nil || original.State != "rejected" {
		t.Fatal("original durable reject not retained", e, original)
	}
	p, e := f.a.Repo.PreviewLongVideoMethodInvocation(ctx, f.scope, v.input, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateLongVideoMethodInvocation(ctx, f.scope, CreateLongVideoMethodInvocationV1{Request: v.input, ExpectedPreviewDigest: p.Digest}, f.a.Gateway); e == nil {
		t.Fatal("rejected identity silently reused in another method")
	}
	recovered, e := f.a.Repo.ComicMethodAdmission(ctx, f.scope, request.InvocationID)
	if e != nil || !reflect.DeepEqual(original, recovered) || v.calls.Load() != 0 {
		t.Fatal("namespace collision altered original or dispatched", e)
	}
}

func TestLongVideoPGSixVariantsKeepCropAndCaptionResourcesIndependent(t *testing.T) {
	v := newLongVideoFixture(t, 3)
	plan := longVideoAdoptFixture(t, v)
	if len(plan.LongVideo.Outputs) != 6 {
		t.Fatal("three shorts times two ratios did not create six versions")
	}
	before := map[string]domain.Snapshot{}
	seen := map[string]bool{}
	for _, o := range plan.LongVideo.Outputs {
		s, e := v.f.s.SnapshotBranch(v.ctx, v.f.p, v.f.project.ID, o.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		if len(s.Clips) != 3 || len(s.Captions) != 3 {
			t.Fatal("variant missing original edits")
		}
		if len(s.Takes) != 1 || domain.String(s.Takes[0], "status") != "accepted" || s.Takes[0]["selected"] != true {
			t.Fatal("explicitly adopted independent source must be an accepted selected Take")
		}
		aspect := "16:9"
		if o.Format == "vertical" {
			aspect = "9:16"
		}
		if domain.String(s.Brief, "aspectRatio") != aspect {
			t.Fatal("independent variant brief has wrong delivery ratio")
		}
		for _, id := range append(append([]string{o.BranchID, o.TimelineID, o.TranscriptID, o.PaperEditID}, o.UsageIDs...), o.CaptionIDs...) {
			if seen[id] {
				t.Fatal("independent variants share editable resources")
			}
			seen[id] = true
		}
		before[o.BranchID] = s
	}
	o := plan.LongVideo.Outputs[0]
	s := before[o.BranchID]
	clip := s.Clips[0]
	visual := domain.DefaultClipVisual()
	visual.Crop.LeftBP = 2000
	visual.Crop.RightBP = 1000
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: v.f.p.WorkspaceID, ProjectID: v.f.project.ID, BranchID: o.BranchID, Actor: domain.Actor{Kind: "user", ID: v.f.p.UserID}, Type: "clip.visual.set", Scope: domain.Scope{EntityIDs: []string{domain.String(clip, "entityId")}, UsageIDs: []string{domain.String(clip, "id")}}, ExpectedRevisions: map[string]int64{domain.String(clip, "id"): int64(domain.Number(clip, "revision"))}, Payload: marshal(domain.Row{"usageId": domain.String(clip, "id"), "visual": visual})}
	longVideoExecuteWithLease(t, v, c)
	for _, out := range plan.LongVideo.Outputs {
		after, e := v.f.s.SnapshotBranch(v.ctx, v.f.p, v.f.project.ID, out.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		if out.BranchID != o.BranchID && (!reflect.DeepEqual(before[out.BranchID].Clips, after.Clips) || !reflect.DeepEqual(before[out.BranchID].Captions, after.Captions)) {
			t.Fatal("one ratio crop changed another independent version")
		}
	}
	longVideoWire(t, "six-variant-independent-crop", domain.Row{"outputs": plan.LongVideo.Outputs, "changedBranchId": o.BranchID, "originalCommandId": c.CommandID, "otherFiveVersionsUnchanged": true, "completeDelivery": false})
}

func TestLongVideoPGAdoptedSourceRemainsEditableButControlCannotFakeDelivery(t *testing.T) {
	v := newLongVideoFixture(t)
	f, ctx := v.f, v.ctx
	plan := longVideoAdoptFixture(t, v)
	before, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, plan.LongVideo.Outputs[0].BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"pause", "resume", "cancel"} {
		r := longVideoCurrent(t, v)
		action := longVideoAction(r, kind)
		receipt, e := f.s.LongVideoMethodAction(ctx, f.p, f.project.ID, action)
		if e != nil || receipt.State != "applied" {
			t.Fatal("adopted control unavailable", kind, e, receipt)
		}
		replay, e := f.s.LongVideoMethodAction(ctx, f.p, f.project.ID, action)
		if e != nil || !reflect.DeepEqual(receipt, replay) {
			t.Fatal("control replay differs", e)
		}
		tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
		if e != nil || tick.Done != (kind == "cancel") || len(tick.Dispatch) != 0 {
			t.Fatal("structure control changed production completion", kind, e, tick)
		}
		after, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, plan.LongVideo.Outputs[0].BranchID)
		if e != nil || !reflect.DeepEqual(before.Clips, after.Clips) || !reflect.DeepEqual(before.Captions, after.Captions) || !reflect.DeepEqual(before.Transcripts, after.Transcripts) {
			t.Fatal("control erased adopted source", e)
		}
	}
	if v.calls.Load() != 1 {
		t.Fatal("control repeated provider")
	}
}
