package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

type ResearchMethodShotCommandPlanV1 struct {
	SchemaVersion      int                             `json:"schemaVersion"`
	Kind               string                          `json:"kind"`
	Shot               domain.ResearchMethodShotPlanV1 `json:"shot"`
	Command            domain.Command                  `json:"command"`
	Changes            []domain.Change                 `json:"changes"`
	ReadResources      []domain.FilmResourceVersionV1  `json:"readResources"`
	RequiredEditLeases []domain.LeaseResource          `json:"requiredEditLeases"`
	Digest             string                          `json:"digest"`
}

func compileResearchMethodShotCommand(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, in domain.ResearchMethodShotRequestV1) (out ResearchMethodShotCommandPlanV1, returned error) {
	if e := in.Validate(); e != nil {
		return out, e
	}
	pr := domain.String(project, "id")
	r, e := researchMethodReadyTx(ctx, tx, p, pr, in.Action)
	if e != nil {
		return out, e
	}
	if e = researchActualDraftTx(ctx, tx, p, pr, in.Action.BranchID, r.Working); e != nil {
		return out, e
	}
	if _, e = domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0); e != nil {
		return out, e
	}
	if e = researchActualTranslationTx(ctx, tx, p, pr, in.Action.BranchID, r.Working, "shot-script"); e != nil {
		return out, e
	}
	if r.Working.Draft == nil || r.Working.DraftReview == nil || !r.CurrentPlan.Input.Deliverables.ShotScript {
		return out, domain.E("research_human_review_required", "请先核对原完整正文并保存计划内镜头稿")
	}
	var translation *domain.ResearchMethodTranslationV1
	for _, t := range r.Working.Translations {
		if t.Kind == "shot-script" {
			v := t
			translation = &v
		}
	}
	if translation == nil || domain.ResearchMethodTranslationDigestV1(*translation) != in.BeforeTranslationDigest {
		return out, domain.E("research_translation_stale", "原镜头稿或关联已变化，请重新读取完整原件")
	}
	if e = translation.Validate(*r.Working.Draft, r.CurrentPlan.Input); e != nil {
		return out, e
	}
	section := domain.ResearchMethodShotPlanV1{SchemaVersion: 1, Request: in, ScriptID: translation.Text.ScriptID, EntityID: domain.ResearchMethodDerivedID(translation.Text.ScriptID, "entity", "shot-script"), After: *translation, MaxShots: r.InitialPlan.Input.MaxShots, RemainingLocalOperations: r.InitialPlan.Input.Budget.MaxLocalOperations - r.UsedBudget.LocalOperations - 1, LocalOperations: 1}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM research_method_actions WHERE invocation_id=$1 AND kind='shot.command' AND state='applied' AND receipt#>>'{plan,shot,request,kind}'='apply'`, in.Action.InvocationID).Scan(&section.RegisteredBefore); e != nil {
		return out, e
	}
	section.RegisteredAfter = section.RegisteredBefore
	commandKind := ""
	body := domain.Row{"id": section.ScriptID}
	switch in.Kind {
	case "requirement":
		commandKind = "coverage.requirement.upsert"
		section.RequirementID = domain.ResearchMethodDerivedID(in.Action.MessageID, "requirement", "shot")
		v := in.Requirement
		body["requirementId"] = section.RequirementID
		body["blockId"] = v.BlockID
		body["start"] = v.Start
		body["end"] = v.End
		body["text"] = v.Text
		body["disposition"] = "active"
		body["reason"] = in.Reason
	case "propose":
		commandKind = "script.shots.propose"
		section.RequirementID = in.Proposal.RequirementID
		section.ProposalID = domain.ResearchMethodDerivedID(in.Action.MessageID, "proposal", "shot")
		body["requirementId"] = section.RequirementID
		body["proposalId"] = section.ProposalID
		body["title"] = in.Proposal.Title
		body["description"] = in.Proposal.Description
		body["durationSeconds"] = in.Proposal.DurationSeconds
	case "apply":
		if section.RegisteredBefore >= section.MaxShots {
			return out, domain.E("research_shot_limit", "已达到原计划明确登记Shot上限；原镜头稿仍完整保留，不截断或扩容")
		}
		reviewed := false
		for _, review := range r.Working.TranslationReviews {
			if review.Validate(*translation) == nil {
				reviewed = true
			}
		}
		if !reviewed {
			return out, domain.E("research_human_review_required", "新增Shot前请核对当前完整镜头稿与原文映射；旧确认不能代替当前稿")
		}
		section.ProposalID = in.Apply.ProposalID
		found := false
		for _, p := range translation.Text.Document.Proposals {
			if p.ID == section.ProposalID {
				found = true
				section.RequirementID = p.RequirementID
				section.ShotID = p.TargetEntityID
				if p.State != "proposed" {
					return out, domain.E("research_shot_already_applied", "该提案已登记，请查询原Shot")
				}
			}
		}
		if !found {
			return out, domain.E("research_shot_invalid", "原镜头提案不存在")
		}
		commandKind = "script.shots.apply"
		body["proposalId"] = section.ProposalID
		body["confirmed"] = true
		section.RegisteredAfter++
	}
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ResearchMethodDerivedID(in.Action.MessageID, "command", "shot.command"), CorrelationID: in.Action.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: pr, BranchID: in.Action.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: commandKind, Scope: domain.Scope{EntityIDs: []string{section.EntityID}}, ExpectedRevisions: map[string]int64{}, Payload: marshalJSON(body)}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("research-shot-" + in.Kind)}
	proof, e := researchShotNumberProof(ctx, tx, p, pr, r, section, c.CommandID)
	if e != nil {
		return out, e
	}
	if proof != nil {
		x.ctx = context.WithValue(ctx, researchShotNumberKey{}, proof)
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT research_shot_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT research_shot_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT research_shot_preview")
	}()
	if e = x.apply(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	row, e := one(ctx, tx, "script_documents", section.ScriptID, pr, false)
	if e != nil {
		return out, e
	}
	doc, e := decodeScript(row)
	if e != nil {
		return out, e
	}
	actual := domain.ResearchMethodTextPinV1{ScriptID: section.ScriptID, BranchID: in.Action.BranchID, Revision: int64(domain.Number(row, "revision")), Document: doc, SHA256: domain.ResearchMethodDocumentSHA256V1(doc)}
	// Original commands may only add requirements/proposals/links. They cannot
	// rewrite the reviewed translation text or its source paragraph mapping.
	if !reflect.DeepEqual(doc.Blocks, translation.Text.Document.Blocks) || !reflect.DeepEqual(doc.Scenes, translation.Text.Document.Scenes) {
		return out, domain.E("research_text_unverifiable", "镜头登记改变了原转译正文")
	}
	section.After.Text = actual
	if e = section.After.Validate(*r.Working.Draft, r.CurrentPlan.Input); e != nil {
		return out, e
	}
	if in.Kind == "propose" {
		for _, v := range doc.Proposals {
			if v.ID == section.ProposalID {
				section.ShotID = v.TargetEntityID
			}
		}
	}
	section.AfterDigest = domain.ResearchMethodTranslationDigestV1(section.After)
	section.Digest = Hash(string(marshalJSON(section)))
	reads := []domain.FilmResourceVersionV1{}
	for _, v := range x.film.reads {
		reads = append(reads, v)
	}
	sort.Slice(reads, func(i, j int) bool {
		return reads[i].ResourceType+reads[i].ResourceID < reads[j].ResourceType+reads[j].ResourceID
	})
	leases, e := x.requiredEditLeases()
	if e != nil {
		return out, e
	}
	if leases == nil {
		leases = []domain.LeaseResource{}
	}
	x.c.Scope = normalizedFilmScope(x.c.Scope)
	out = ResearchMethodShotCommandPlanV1{SchemaVersion: 1, Kind: "research-method-shot-command-plan", Shot: section, Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, RequiredEditLeases: leases}
	out = normalizeResearchShotCommandPlan(out)
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewResearchMethodShotCommand(ctx context.Context, p Principal, project string, in domain.ResearchMethodShotRequestV1) (ResearchMethodShotCommandPlanV1, error) {
	var out ResearchMethodShotCommandPlanV1
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodParentLock(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	if e = researchMethodProjectLock(ctx, tx, p, project, in.Action.BranchID); e != nil {
		return out, e
	}
	row, e := one(ctx, tx, "projects", project, project, false)
	if e != nil {
		return out, e
	}
	br, e := branchRow(ctx, tx, project, in.Action.BranchID)
	if e != nil {
		return out, e
	}
	return compileResearchMethodShotCommand(ctx, tx, p, branchContext(row, br), in)
}
func (v *ResearchMethodShotCommandPlanV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodShotCommandPlanV1
	if e := domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "kind", "shot", "command", "changes", "readResources", "requiredEditLeases", "digest"}, nil); e != nil {
		return e
	}
	*v = normalizeResearchShotCommandPlan(*v)
	return nil
}

// Only the new G05 envelope uses this representation. Ordinary Script command
// canonicalization remains unchanged. JSONB object order is not user content.
func normalizeResearchShotCommandPlan(v ResearchMethodShotCommandPlanV1) ResearchMethodShotCommandPlanV1 {
	var body domain.Row
	if json.Unmarshal(v.Command.Payload, &body) == nil && body != nil {
		v.Command.Payload = marshalJSON(body)
	}
	// Nested original rows may be named Row maps in a local preview and plain
	// JSON maps after persistence. Return one strict wire representation in both.
	var changes []domain.Change
	if json.Unmarshal(marshalJSON(v.Changes), &changes) == nil {
		v.Changes = changes
	}
	return v
}
