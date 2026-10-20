package data

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"orafo/internal/domain"
)

type researchPlacementFixture struct {
	s  *Store
	p  Principal
	pr domain.Project
	id string
	tr domain.ResearchMethodTranslationRequestV1
}

func newResearchPlacementFixture(t *testing.T) researchPlacementFixture {
	t.Helper()
	s, p, pr, id, tr := researchTranslationTextFixture(t, func(v *domain.ResearchMethodInputV1) { v.MaxShots = 6; v.Budget.MaxLocalOperations = 64 })
	tr.Kind = "shot-script"
	plan, e := s.PreviewResearchMethodTranslationText(context.Background(), p, pr.ID, tr)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := s.ExecuteResearchMethodTranslationText(context.Background(), p, pr.ID, plan, nil); e != nil || r.State != "applied" {
		t.Fatal(e, r)
	}
	return researchPlacementFixture{s, p, pr, id, tr}
}

func (f researchPlacementFixture) request(t *testing.T, kind string) domain.ResearchMethodShotRequestV1 {
	t.Helper()
	r := researchReadRecord(t, f.s, f.p, f.pr, f.id)
	return domain.ResearchMethodShotRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: f.id, MessageID: domain.ID(), BranchID: f.pr.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, Kind: kind, BeforeTranslationDigest: domain.ResearchMethodTranslationDigestV1(r.Working.Translations[0]), Confirmed: true, Reason: "核对本次新增镜头与原文，不生成素材"}
}

func (f researchPlacementFixture) execute(t *testing.T, req domain.ResearchMethodShotRequestV1) ResearchMethodShotCommandPlanV1 {
	t.Helper()
	pv, e := f.s.PreviewResearchMethodShotCommand(context.Background(), f.p, f.pr.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := f.s.ExecuteResearchMethodShotCommand(context.Background(), f.p, f.pr.ID, pv, nil); e != nil || r.State != "applied" {
		t.Fatal(e, r)
	}
	return pv
}

func (f researchPlacementFixture) applyRequest(t *testing.T) domain.ResearchMethodShotRequestV1 {
	t.Helper()
	req := f.request(t, "requirement")
	req.Requirement = &domain.ResearchMethodShotRequirementV1{BlockID: f.tr.Paragraphs[0].ID, Start: 2, End: 3, Text: "保留原文中的表情符号原标记"}
	rp := f.execute(t, req)
	propose := f.request(t, "propose")
	propose.Proposal = &domain.ResearchMethodShotProposalV1{RequirementID: rp.Shot.RequirementID, Title: "实际原文镜头", Description: "作者明确登记的镜头，不声称已经制作媒体", DurationSeconds: 4}
	pp := f.execute(t, propose)
	r := researchReadRecord(t, f.s, f.p, f.pr, f.id)
	review := domain.ResearchMethodEditRequestV1{Action: f.request(t, "apply").Action, Kind: "translation.review", Translation: &domain.ResearchMethodTranslationCommitV1{Kind: "shot-script", BeforeTranslationDigest: domain.ResearchMethodTranslationDigestV1(r.Working.Translations[0]), SourceDraftDigest: domain.ResearchMethodDraftDigestV1(*r.Working.Draft), Mappings: f.tr.Mappings, MeaningReviewed: true, UncertaintyReviewed: true, OmissionsReviewed: true, Reason: "核对本次完整镜头稿、来源与新提案"}}
	pv, e := f.s.PreviewResearchMethodEdit(context.Background(), f.p, f.pr.ID, review)
	if e != nil {
		t.Fatal(e)
	}
	if rr, e := f.s.CommitResearchMethodEdit(context.Background(), f.p, f.pr.ID, pv); e != nil || rr.State != "applied" {
		t.Fatal(e, rr)
	}
	apply := f.request(t, "apply")
	apply.Apply = &domain.ResearchMethodShotApplyV1{ProposalID: pp.Shot.ProposalID}
	return apply
}

func (f researchPlacementFixture) snapshot(t *testing.T) domain.Snapshot {
	t.Helper()
	v, e := f.s.SnapshotBranch(context.Background(), f.p, f.pr.ID, f.pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	return v
}

func (f researchPlacementFixture) seed(t *testing.T, kind string, props domain.Row) domain.Row {
	t.Helper()
	id := domain.ID()
	if _, e := f.s.Execute(context.Background(), f.p, envelope(f.p, f.pr, "entity.create", domain.Row{"id": id, "type": kind, "title": "原作者卡片", "content": "保留原件", "properties": props, "x": 0, "y": 0}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	for _, b := range f.snapshot(t).BoardItems {
		if domain.String(b, "entityId") == id {
			return b
		}
	}
	t.Fatal("seed board item absent")
	return nil
}

func (f researchPlacementFixture) move(t *testing.T, pr domain.Project, item domain.Row, x, y, width, height float64) {
	t.Helper()
	cmd := envelope(f.p, pr, "board.move", domain.Row{"items": []domain.Row{{"id": item["id"], "x": x, "y": y, "width": width, "height": height}}}, []string{domain.String(item, "entityId")}, map[string]int64{domain.String(item, "id"): int64(domain.Number(item, "revision"))})
	if _, e := f.s.Execute(context.Background(), f.p, cmd); e != nil {
		t.Fatal(e)
	}
}

func researchPlacementAfter(t *testing.T, plan ResearchMethodShotCommandPlanV1) domain.Row {
	t.Helper()
	var out domain.Row
	for _, c := range plan.Changes {
		if c.ResourceType == "boardItem" && domain.String(c.After, "entity_id") == plan.Shot.ShotID {
			if out != nil {
				t.Fatal("duplicate planned placement")
			}
			out = c.After
		}
	}
	if out == nil {
		t.Fatal("placement absent from complete plan")
	}
	return out
}

func researchPlacementRight(snapshot domain.Snapshot) float64 {
	var right float64
	for _, b := range snapshot.BoardItems {
		if v := domain.Number(b, "x") + domain.Number(b, "width") + 48; v > right {
			right = v
		}
	}
	return right
}

func writeResearchPlacementWire(t *testing.T, name string, v any) {
	t.Helper()
	if dir := os.Getenv("ORAFO_RESEARCH_PLACEMENT_WIRE_DIR"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestResearchMethodShotPlacementPGThreeAdoptionsExactPlanAndOriginalReceipts(t *testing.T) {
	f := newResearchPlacementFixture(t)
	ctx := context.Background()
	old := f.seed(t, "shot", domain.Row{"shotNumber": 8, "durationSeconds": 3})
	f.move(t, f.pr, old, -200, -100, 900, 640)
	original := f.snapshot(t)
	fork, _ := forkFixture(t, f.s, f.p, f.pr)
	f.move(t, fork.Project, fork.BoardItems[0], 100000, 0, 900, 640)
	var last ResearchMethodShotReceiptV1
	for i := 0; i < 3; i++ {
		req := f.applyRequest(t)
		before := f.snapshot(t)
		plan, e := f.s.PreviewResearchMethodShotCommand(ctx, f.p, f.pr.ID, req)
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(before, f.snapshot(t)) {
			t.Fatal("preview wrote domain rows")
		}
		board := researchPlacementAfter(t, plan)
		if domain.Number(board, "x") != researchPlacementRight(before) || domain.Number(board, "y") != 0 || domain.Number(board, "width") != 300 || domain.Number(board, "height") != 240 {
			t.Fatalf("placement ignores actual current board edge: got=%v wantX=%v", board, researchPlacementRight(before))
		}
		if researchPreviewShotNumber(plan) != int64(9+i) {
			t.Fatal("shot order changed")
		}
		var wg sync.WaitGroup
		results := make([]ResearchMethodShotReceiptV1, 2)
		errs := make([]error, 2)
		for n := range results {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				results[n], errs[n] = f.s.ExecuteResearchMethodShotCommand(ctx, f.p, f.pr.ID, plan, nil)
			}(n)
		}
		wg.Wait()
		for n, e := range errs {
			if e != nil || results[n].State != "applied" {
				t.Fatal(n, e, results[n])
			}
		}
		if !reflect.DeepEqual(results[0], results[1]) {
			t.Fatal("same ID concurrent result changed")
		}
		last = results[0]
		if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(last.Result.Changes)), marshalJSON(plan.Changes)) {
			t.Fatal("actual apply differs from preview")
		}
		after := f.snapshot(t)
		if len(after.BoardItems) != len(before.BoardItems)+1 {
			t.Fatal("duplicate or missing placement")
		}
		for _, old := range before.BoardItems {
			var current domain.Row
			for _, b := range after.BoardItems {
				if b["id"] == old["id"] {
					current = b
				}
			}
			if !reflect.DeepEqual(current, old) {
				t.Fatal("adoption changed existing placement")
			}
			if domain.Number(board, "x") < domain.Number(old, "x")+domain.Number(old, "width") {
				t.Fatal("new placement overlaps previous horizontal range")
			}
		}
		if i == 0 {
			writeResearchPlacementWire(t, "matching-preview", plan)
			writeResearchPlacementWire(t, "matching-applied", last)
		}
	}
	for _, old := range original.BoardItems {
		var actual domain.Row
		for _, b := range f.snapshot(t).BoardItems {
			if b["id"] == old["id"] {
				actual = b
			}
		}
		if !reflect.DeepEqual(actual, old) {
			t.Fatal("three adoptions rewrote original card")
		}
	}
	var placed domain.Row
	for _, b := range f.snapshot(t).BoardItems {
		if domain.String(b, "entityId") == last.Plan.Shot.ShotID {
			placed = b
		}
	}
	f.move(t, f.pr, placed, 42, 950, 600, 260)
	moved := f.snapshot(t)
	get, e := f.s.ResearchMethodShotCommandReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, f.id, last.MessageID)
	if e != nil || !reflect.DeepEqual(get, last) {
		t.Fatal("old receipt changed after user move", e)
	}
	replay, e := f.s.ExecuteResearchMethodShotCommand(ctx, f.p, f.pr.ID, *last.Plan, nil)
	if e != nil || !reflect.DeepEqual(replay, last) || !reflect.DeepEqual(moved, f.snapshot(t)) {
		t.Fatal("retry moved object or rewrote original receipt", e)
	}
	writeResearchPlacementWire(t, "last-applied", last)
	writeResearchPlacementWire(t, "last-get-after-user-move", get)
	// This fix does not invent a new undo capability for generic script commands.
	_, e = f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "command.undo", domain.Row{"commandId": last.Plan.Command.CommandID}, []string{last.Plan.Shot.ShotID}, nil))
	if errorCode(e) != "not_undoable" || !reflect.DeepEqual(moved, f.snapshot(t)) {
		t.Fatal("expanded old undo semantics", e)
	}
}

func TestResearchMethodShotPlacementPGBothPreviewAndReceivedFenceBoardMoves(t *testing.T) {
	for _, received := range []bool{false, true} {
		name := "preview"
		if received {
			name = "received"
		}
		t.Run(name, func(t *testing.T) {
			f := newResearchPlacementFixture(t)
			ctx := context.Background()
			old := f.seed(t, "note", domain.Row{})
			req := f.applyRequest(t)
			plan, e := f.s.PreviewResearchMethodShotCommand(ctx, f.p, f.pr.ID, req)
			if e != nil {
				t.Fatal(e)
			}
			if received {
				r, e := f.s.ReserveResearchMethodShotCommand(ctx, f.p, f.pr.ID, plan)
				if e != nil || r.State != "received" {
					t.Fatal(e, r)
				}
			}
			f.move(t, f.pr, old, 2400, -200, 750, 500)
			before := f.snapshot(t)
			r, e := f.s.ExecuteResearchMethodShotCommand(ctx, f.p, f.pr.ID, plan, nil)
			if e != nil || r.State != "rejected" || r.Code != "research_action_changed" {
				t.Fatalf("board changed but stale plan accepted: %v %#v", e, r)
			}
			if !reflect.DeepEqual(before, f.snapshot(t)) {
				t.Fatal("rejected stale placement wrote domain rows")
			}
			var exists bool
			if e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&exists); e != nil || exists {
				t.Fatal("rejected plan registered original command", e)
			}
			get, e := f.s.ResearchMethodShotCommandReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, f.id, req.Action.MessageID)
			if e != nil || !reflect.DeepEqual(get, r) {
				t.Fatal("rejected original receipt differs", e)
			}
			req.Action.MessageID = domain.ID()
			fresh, e := f.s.PreviewResearchMethodShotCommand(ctx, f.p, f.pr.ID, req)
			if e != nil || fresh.Digest == plan.Digest || domain.Number(researchPlacementAfter(t, fresh), "x") != 3198 {
				t.Fatal("new explicit preview did not use new geometry", e)
			}
			if applied, e := f.s.ExecuteResearchMethodShotCommand(ctx, f.p, f.pr.ID, fresh, nil); e != nil || applied.State != "applied" {
				t.Fatal(e, applied)
			}
			writeResearchPlacementWire(t, "stale-"+name+"-rejected", r)
		})
	}
}
