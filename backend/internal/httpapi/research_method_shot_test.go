package httpapi

import (
	"bytes"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"testing"
)

func researchHTTPShotPath(t *testing.T, f assetSearchHTTPFixture, run, branch, id string) {
	t.Helper()
	q := "?branchId=" + branch
	var p harness.ResearchMethodProjectionV1
	read := func() { researchHTTPDecode(t, f, "GET", run+q, nil, &p, "") }
	read()
	translation := func() domain.ResearchMethodTranslationV1 {
		for _, v := range p.Record.Working.Translations {
			if v.Kind == "shot-script" {
				return v
			}
		}
		t.Fatal("missing original shot-script")
		return domain.ResearchMethodTranslationV1{}
	}
	action := func() domain.ResearchMethodActionV1 {
		return domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: branch, ExpectedRevision: p.Record.Revision, SourcesDigest: p.Record.CurrentPlan.SourcesDigest}
	}
	input := func(kind string) domain.ResearchMethodShotRequestV1 {
		return domain.ResearchMethodShotRequestV1{Action: action(), Kind: kind, BeforeTranslationDigest: domain.ResearchMethodTranslationDigestV1(translation()), Confirmed: true, Reason: "逐项核对源范围与真实对象变化，不生成音视频"}
	}
	execute := func(in domain.ResearchMethodShotRequestV1) data.ResearchMethodShotCommandPlanV1 {
		t.Helper()
		before := researchHTTPHashes(t, f)
		var plan data.ResearchMethodShotCommandPlanV1
		researchHTTPDecode(t, f, "POST", run+"/shot-preview", in, &plan, "http-shot-"+in.Kind+"-preview")
		if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("Shot preview wrote")
		}
		var rc data.ResearchMethodShotReceiptV1
		original := researchHTTPDecode(t, f, "POST", run+"/shot", ResearchMethodShotHTTPV1{Plan: plan}, &rc, "http-shot-"+in.Kind+"-applied")
		if rc.State != "applied" {
			t.Fatal(rc)
		}
		before = researchHTTPHashes(t, f)
		if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/shot/"+in.Action.MessageID+q, nil, nil, "http-shot-"+in.Kind+"-get")) || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("Shot GET changed/wrote")
		}
		read()
		return plan
	}
	req := input("requirement")
	req.Requirement = &domain.ResearchMethodShotRequirementV1{BlockID: translation().Text.Document.Blocks[0].ID, Start: 0, End: 2, Text: "原文开头的明确范围"}
	rp := execute(req)
	propose := input("propose")
	propose.Proposal = &domain.ResearchMethodShotProposalV1{RequirementID: rp.Shot.RequirementID, Title: "明确登记的新Shot", Description: "作者明确采用文本方案，不声称有生成图或声音", DurationSeconds: 4}
	pp := execute(propose)
	review := func(name string) {
		t.Helper()
		v := translation()
		mappings := []domain.ResearchMethodTranslationMapRequestV1{}
		for _, m := range v.Mappings {
			mappings = append(mappings, domain.ResearchMethodTranslationMapRequestV1{SourceBlockID: m.SourceBlockID, TargetBlockIDs: m.TargetBlockIDs, Reason: m.Reason})
		}
		in := domain.ResearchMethodEditRequestV1{Action: action(), Kind: "translation.review", Translation: &domain.ResearchMethodTranslationCommitV1{Kind: "shot-script", BeforeTranslationDigest: domain.ResearchMethodTranslationDigestV1(v), SourceDraftDigest: domain.ResearchMethodDraftDigestV1(*p.Record.Working.Draft), Mappings: mappings, MeaningReviewed: true, UncertaintyReviewed: true, OmissionsReviewed: true, Reason: "逐段核对当前全文、映射与新增对象关系"}}
		var plan domain.ResearchMethodEditPlanV1
		researchHTTPDecode(t, f, "POST", run+"/edit-preview", in, &plan, "http-shot-"+name+"-preview")
		var rc data.ResearchMethodEditReceiptV1
		researchHTTPDecode(t, f, "POST", run+"/edit", plan, &rc, "http-shot-"+name+"-applied")
		if rc.State != "applied" {
			t.Fatal(rc)
		}
		read()
	}
	review("before-apply-review")
	apply := input("apply")
	apply.Apply = &domain.ResearchMethodShotApplyV1{ProposalID: pp.Shot.ProposalID}
	ap := execute(apply)
	if ap.Shot.RegisteredBefore != 0 || ap.Shot.RegisteredAfter != 1 || ap.Shot.MaxShots != 2 || len(ap.Changes) != 3 {
		t.Fatal("incomplete actual adoption", ap)
	}
	review("final-review")
	var absent data.ResearchMethodShotReceiptV1
	researchHTTPDecode(t, f, "GET", run+"/receipts/shot/"+domain.ID()+q, nil, &absent, "http-shot-not-found")
	if absent.State != "not_found" {
		t.Fatal(absent)
	}
}
