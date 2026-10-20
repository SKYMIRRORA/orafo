package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func storyVerifySilentEdit(t *testing.T, f *promptFixture, parent, shot, take string) {
	t.Helper()
	ctx := context.Background()
	var selection domain.StoryMethodEditContextV1
	if e := f.s.Pool.QueryRow(ctx, `SELECT id::text,revision FROM timelines WHERE project_id=$1 AND branch_id=$2`, f.project.ID, f.scope.BranchID).Scan(&selection.Timeline.ID, &selection.Timeline.Revision); e != nil {
		t.Fatal(e)
	}
	for kind, dst := range map[string]*domain.FilmRevisionRefV1{"video": &selection.VideoTrack, "audio": &selection.AudioTrack, "caption": &selection.CaptionTrack} {
		if e := f.s.Pool.QueryRow(ctx, `SELECT id::text,revision FROM tracks WHERE project_id=$1 AND branch_id=$2 AND kind=$3`, f.project.ID, f.scope.BranchID, kind).Scan(&dst.ID, &dst.Revision); e != nil {
			t.Fatal(e)
		}
	}
	f.a.Repo.ConfigureStoryOutlineStore()
	brief, e := f.a.Repo.StoryOutlineContext(ctx, f.scope)
	if e != nil {
		t.Fatal(e)
	}
	request := StoryMethodGroupRequestV1{Action: storyGroupAction(t, f, parent, 4), Kind: "bind-silent-edit", Reason: "原明确选择无旁白；核对简报并将实际视频静音放入本片时间线", Silent: &domain.StoryMethodSilentEditV1{Context: selection, BriefID: brief.Brief.BriefID, BriefRevision: brief.Brief.Revision, BriefDigest: brief.BriefDigest}}
	bad := request
	wrong := *request.Silent
	wrong.BriefRevision++
	bad.Silent = &wrong
	if _, e = f.svc.ApplyStoryMethodGroup(ctx, f.scope, bad); e == nil {
		t.Fatal("changed brief permitted silent claim")
	}
	before := storyCount(t, f.s, "commands")
	receipt, e := f.svc.ApplyStoryMethodGroup(ctx, f.scope, request)
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	read, e := f.a.Repo.StoryMethodGroupReceipt(ctx, f.scope, parent, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(receipt, read) || storyCount(t, f.s, "commands") != before {
		t.Fatal("silent binding fake business write", e)
	}
	var audio int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities WHERE project_id=$1 AND type='audio'`, f.project.ID).Scan(&audio); e != nil || audio != 0 {
		t.Fatal("fake audio", audio, e)
	}
	var revision int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, shot).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	usage := domain.FilmUsageUpsertInputV1{UsageID: domain.ID(), TimelineID: selection.Timeline.ID, TrackID: selection.VideoTrack.ID, TakeID: take, DurationTick: 4000, Volume: 0}
	storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Operation: domain.FilmStepOperationV1{Kind: "usage-upsert", Target: domain.FilmEntityRefV1{EntityID: shot, Revision: revision}, Input: marshal(usage)}})
	storyAcceptActualGroup(t, f, parent, 4)
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, parent)
	if e != nil || v.Groups[4].State != "accepted" || v.Groups[5].State != "waiting_input" {
		t.Fatal(v, e)
	}
}
