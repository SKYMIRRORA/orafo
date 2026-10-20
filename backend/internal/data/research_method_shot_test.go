package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func TestResearchMethodShotPGThreeOriginalCommandsExplicitReviewAndActualLimit(t *testing.T) {
	ctx := context.Background()
	s, p, pr, id, tr := researchTranslationTextFixture(t, func(v *domain.ResearchMethodInputV1) { v.MaxShots = 1; v.Budget.MaxLocalOperations = 16 })
	tr.Kind = "shot-script"
	pv, e := s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, tr)
	if e != nil {
		t.Fatal(e)
	}
	if rr, e := s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, pv, nil); e != nil || rr.State != "applied" {
		t.Fatal(e, rr)
	}
	article := marshalJSON(researchReadRecord(t, s, p, pr, id).Working.Draft)
	request := func(kind string) domain.ResearchMethodShotRequestV1 {
		r := researchReadRecord(t, s, p, pr, id)
		return domain.ResearchMethodShotRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: pr.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, Kind: kind, BeforeTranslationDigest: domain.ResearchMethodTranslationDigestV1(r.Working.Translations[0]), Confirmed: true, Reason: "逐项核对实际变化，不调用模型或生成素材"}
	}
	execute := func(in domain.ResearchMethodShotRequestV1) ResearchMethodShotCommandPlanV1 {
		t.Helper()
		before := researchBusiness(t, s)
		plan, e := s.PreviewResearchMethodShotCommand(ctx, p, pr.ID, in)
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(before, researchBusiness(t, s)) {
			t.Fatal("preview writes")
		}
		var decoded ResearchMethodShotCommandPlanV1
		if e = json.Unmarshal(marshalJSON(plan), &decoded); e != nil || !reflect.DeepEqual(plan, decoded) {
			t.Fatal("strict wire", e)
		}
		r, e := s.ExecuteResearchMethodShotCommand(ctx, p, pr.ID, plan, nil)
		if e != nil || r.State != "applied" {
			t.Fatal(e, r)
		}
		after := researchBusiness(t, s)
		get, e := s.ResearchMethodShotCommandReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
		if e != nil || !reflect.DeepEqual(get, r) || !reflect.DeepEqual(after, researchBusiness(t, s)) {
			t.Fatal("GET exact/readonly", e)
		}
		return plan
	}
	req := request("requirement")
	req.Requirement = &domain.ResearchMethodShotRequirementV1{BlockID: tr.Paragraphs[0].ID, Start: 2, End: 3, Text: "保留原文中的表情符号原标记"}
	rp := execute(req)
	if rp.Command.Type != "coverage.requirement.upsert" || rp.Shot.RegisteredBefore != 0 || rp.Shot.RegisteredAfter != 0 {
		t.Fatal("not original requirement command", rp)
	}
	proposal := request("propose")
	proposal.Proposal = &domain.ResearchMethodShotProposalV1{RequirementID: rp.Shot.RequirementID, Title: "原文范围的明确镜头", Description: "仅登记镜头对象，不伪称有视频或声音", DurationSeconds: 4}
	pp := execute(proposal)
	if pp.Command.Type != "script.shots.propose" || pp.Shot.ShotID == "" {
		t.Fatal(pp)
	}
	var exists bool
	if e = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1)`, pp.Shot.ShotID).Scan(&exists); e != nil || exists {
		t.Fatal("propose silently adopted", e)
	}
	apply := request("apply")
	apply.Apply = &domain.ResearchMethodShotApplyV1{ProposalID: pp.Shot.ProposalID}
	if _, e = s.PreviewResearchMethodShotCommand(ctx, p, pr.ID, apply); errorCode(e) != "research_human_review_required" {
		t.Fatal("skipped full current script review", e)
	}
	review := func() {
		t.Helper()
		r := researchReadRecord(t, s, p, pr, id)
		in := domain.ResearchMethodEditRequestV1{Action: request("apply").Action, Kind: "translation.review", Translation: &domain.ResearchMethodTranslationCommitV1{Kind: "shot-script", BeforeTranslationDigest: domain.ResearchMethodTranslationDigestV1(r.Working.Translations[0]), SourceDraftDigest: domain.ResearchMethodDraftDigestV1(*r.Working.Draft), Mappings: tr.Mappings, MeaningReviewed: true, UncertaintyReviewed: true, OmissionsReviewed: true, Reason: "完整核对原文、提案与没有素材的事实"}}
		plan, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, in)
		if e != nil {
			t.Fatal(e)
		}
		if rc, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, plan); e != nil || rc.State != "applied" {
			t.Fatal(e, rc)
		}
	}
	review()
	apply = request("apply")
	apply.Apply = &domain.ResearchMethodShotApplyV1{ProposalID: pp.Shot.ProposalID}
	seedShot := func(props domain.Row) string {
		t.Helper()
		entity := domain.ID()
		c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{entity: 0}, Payload: marshalJSON(domain.Row{"id": entity, "type": "shot", "title": "保留原镜头", "content": "原作者对象", "properties": props, "x": 0, "y": 0})}
		if _, e := s.Execute(ctx, p, c); e != nil {
			t.Fatal(e)
		}
		return entity
	}
	oldNumbered := seedShot(domain.Row{"shotNumber": 8, "durationSeconds": 4})
	oldUnnumbered := seedShot(domain.Row{"durationSeconds": 3})
	plan, e := s.PreviewResearchMethodShotCommand(ctx, p, pr.ID, apply)
	if e != nil {
		t.Fatal(e)
	}
	if plan.Command.Type != "script.shots.apply" || plan.Shot.RegisteredAfter != 1 || len(plan.Changes) != 3 {
		t.Fatal("actual Shot/board/link changes absent", plan)
	}
	if n := researchPreviewShotNumber(plan); n != 9 {
		t.Fatal("preview order not explicit", n)
	}
	// Another original Command may consume the previewed number. The old
	// request is rejected, never silently moved to another number.
	seedShot(domain.Row{"shotNumber": 9, "durationSeconds": 4})
	stale, e := s.ReserveResearchMethodShotCommand(ctx, p, pr.ID, plan)
	if e != nil || stale.State != "rejected" || stale.Code != "research_action_changed" {
		t.Fatal("number race silently rebased", e, stale.Code)
	}
	apply.Action.MessageID = domain.ID()
	plan, e = s.PreviewResearchMethodShotCommand(ctx, p, pr.ID, apply)
	if e != nil || researchPreviewShotNumber(plan) != 10 {
		t.Fatal("explicit new preview", e)
	}
	rc, e := s.ReserveResearchMethodShotCommand(ctx, p, pr.ID, plan)
	if e != nil || rc.State != "received" {
		t.Fatal(e, rc)
	}
	before := researchBusiness(t, s)
	get, e := s.ResearchMethodShotCommandReceipt(ctx, p, pr.ID, pr.BranchID, id, apply.Action.MessageID)
	if e != nil || !reflect.DeepEqual(get, rc) || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("received GET writes", e)
	}
	var wg sync.WaitGroup
	rs := make([]ResearchMethodShotReceiptV1, 2)
	errs := make([]error, 2)
	for i := range rs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rs[i], errs[i] = s.ExecuteResearchMethodShotCommand(ctx, p, pr.ID, plan, nil)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || rs[i].State != "applied" {
			t.Fatal(i, e, rs[i])
		}
	}
	if !reflect.DeepEqual(rs[0], rs[1]) {
		t.Fatal("concurrent apply changed receipt")
	}
	r := researchReadRecord(t, s, p, pr, id)
	if len(r.Working.TranslationReviews) != 0 || string(marshalJSON(r.Working.Draft)) != string(article) {
		t.Fatal("old full review carried to changed associations or article modified")
	}
	var kind, content string
	if e = s.Pool.QueryRow(ctx, `SELECT type,content FROM creative_entities WHERE id=$1`, plan.Shot.ShotID).Scan(&kind, &content); e != nil || kind != "shot" || content != proposal.Proposal.Description {
		t.Fatal("not actual original Shot", e)
	}
	var shots, assets, runs int
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM creative_entities WHERE type='shot'),(SELECT count(*) FROM assets),(SELECT count(*) FROM runtime_runs)`).Scan(&shots, &assets, &runs); e != nil || shots != 4 || assets != 0 || runs != 1 {
		t.Fatal("invented media or additional workflow", e, shots, assets, runs)
	}
	var ordinal int64
	var preserved bool
	if e = s.Pool.QueryRow(ctx, `SELECT (properties->>'shotNumber')::bigint FROM creative_entities WHERE id=$1`, plan.Shot.ShotID).Scan(&ordinal); e != nil || ordinal != 10 {
		t.Fatal("actual number differs", ordinal, e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT properties->>'shotNumber'='8' FROM creative_entities WHERE id=$1) AND (SELECT NOT properties ? 'shotNumber' FROM creative_entities WHERE id=$2)`, oldNumbered, oldUnnumbered).Scan(&preserved); e != nil || !preserved {
		t.Fatal("rewrote old numbers", e)
	}
	// Extra written requirements/proposals remain possible within the original
	// local budget, but cannot silently exceed the actual Shot registration cap.
	p2 := request("propose")
	p2.Proposal = proposal.Proposal
	pp2 := execute(p2)
	review()
	a2 := request("apply")
	a2.Apply = &domain.ResearchMethodShotApplyV1{ProposalID: pp2.Shot.ProposalID}
	before = researchBusiness(t, s)
	if _, e = s.PreviewResearchMethodShotCommand(ctx, p, pr.ID, a2); errorCode(e) != "research_shot_limit" || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("maxShots failed or wrote", e)
	}
	// Consume only real explicit review actions, then prove zero remaining local
	// budget refuses a fresh command without refund or altered existing results.
	for researchReadRecord(t, s, p, pr, id).UsedBudget.LocalOperations < 16 {
		review()
	}
	p2 = request("propose")
	p2.Proposal = proposal.Proposal
	before = researchBusiness(t, s)
	if _, e = s.PreviewResearchMethodShotCommand(ctx, p, pr.ID, p2); errorCode(e) != "research_budget_exhausted" || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("zero budget gate", e)
	}
	get, e = s.ResearchMethodShotCommandReceipt(ctx, p, pr.ID, pr.BranchID, id, apply.Action.MessageID)
	if e != nil || !reflect.DeepEqual(get, rs[0]) {
		t.Fatal("known apply lost after budget exhaustion", e)
	}
}

func researchPreviewShotNumber(plan ResearchMethodShotCommandPlanV1) int64 {
	for _, c := range plan.Changes {
		if c.ResourceType == "entity" && c.ResourceID == plan.Shot.ShotID {
			return int64(domain.Number(domain.DecodeRow(c.After["properties"]), "shotNumber"))
		}
	}
	return 0
}
