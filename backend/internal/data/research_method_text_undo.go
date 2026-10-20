package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

type ResearchMethodTextUndoPlanV1 struct {
	SchemaVersion      int                                    `json:"schemaVersion"`
	Kind               string                                 `json:"kind"`
	Request            domain.ResearchMethodTextUndoRequestV1 `json:"request"`
	OriginalCommandID  string                                 `json:"originalCommandId"`
	After              domain.ResearchMethodWorkingStateV1    `json:"after"`
	AfterDigest        string                                 `json:"afterDigest"`
	Command            domain.Command                         `json:"command"`
	Changes            []domain.Change                        `json:"changes"`
	ReadResources      []domain.FilmResourceVersionV1         `json:"readResources"`
	RequiredEditLeases []domain.LeaseResource                 `json:"requiredEditLeases"`
	Digest             string                                 `json:"digest"`
}

func normalizeResearchUndoPlan(v ResearchMethodTextUndoPlanV1) ResearchMethodTextUndoPlanV1 {
	x := normalizeResearchTextPlan(ResearchMethodTextPlanV1{Command: v.Command, Changes: v.Changes})
	v.Command = x.Command
	v.Changes = x.Changes
	return v
}
func (v *ResearchMethodTextUndoPlanV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodTextUndoPlanV1
	if e := domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"schemaVersion", "kind", "request", "originalCommandId", "after", "afterDigest", "command", "changes", "readResources", "requiredEditLeases", "digest"}, nil); e != nil {
		return e
	}
	*v = normalizeResearchUndoPlan(*v)
	return nil
}

type researchTextUndoKey struct{}
type researchTextUndoCapability struct {
	scope                                        domain.ResearchMethodScopeV1
	invocation, command, original, workingDigest string
	changes                                      []domain.Change
}

func (x *commandTx) undoResearchMethodText(proof *researchTextUndoCapability) error {
	if proof == nil || x.c.Type != "command.undo" || x.c.CommandID != proof.command || proof.scope != (domain.ResearchMethodScopeV1{WorkspaceID: x.p.WorkspaceID, ProjectID: x.c.ProjectID, BranchID: x.c.BranchID, ActorID: x.p.UserID}) {
		return domain.E("research_undo_invalid", "当前撤销没有完整方法授权")
	}
	body, e := payload(x.c, "commandId")
	if e != nil {
		return e
	}
	if domain.String(body, "commandId") != proof.original {
		return domain.E("research_undo_invalid", "原命令身份不同")
	}
	var admitted bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM research_method_invocations i JOIN research_method_admissions a ON a.invocation_id=i.admission_id JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1 AND a.state='accepted' AND i.working_digest=$2 AND p.workspace_id=$3 AND p.project_id=$4 AND p.branch_id=$5 AND p.actor_id=$6 AND p.spec->'domainProfile'->>'kind'=$7)`, proof.invocation, proof.workingDigest, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, x.p.UserID, domain.ResearchMethodProfileV1).Scan(&admitted); e != nil {
		return e
	}
	if !admitted {
		return domain.E("research_undo_invalid", "此操作不属于当前已准入的原资料写作")
	}
	x.undo = true
	for _, change := range proof.changes {
		current, e := x.load(change.ResourceType, change.ResourceID, true)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(current, change.Before) {
			return domain.E("research_undo_conflict", "原对象已经变化，整组保留")
		}
		if e = x.remove(change.ResourceType, current); e != nil {
			return e
		}
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1 AND undone_by IS NULL`, proof.original, x.c.CommandID)
	return e
}
func compileResearchMethodTextUndo(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, in domain.ResearchMethodTextUndoRequestV1) (out ResearchMethodTextUndoPlanV1, returned error) {
	if e := in.Validate(); e != nil {
		return out, e
	}
	pr := domain.String(project, "id")
	a := in.Action
	r, e := researchMethodReadyTx(ctx, tx, p, pr, a)
	if e != nil {
		return out, e
	}
	if in.BeforeWorkingDigest != r.WorkingDigest || r.Working.Draft == nil {
		return out, domain.E("research_undo_conflict", "当前稿件或方法修订已经变化")
	}
	if e = researchActualDraftTx(ctx, tx, p, pr, a.BranchID, r.Working); e != nil {
		return out, e
	}
	if _, e = domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0); e != nil {
		return out, e
	}
	original, e := scanResearchTextReceipt(tx.QueryRow(ctx, `SELECT `+researchTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1 AND kind='section.save'`, in.OriginalMessageID))
	if e != nil {
		return out, e
	}
	scope := domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: pr, BranchID: a.BranchID, ActorID: p.UserID}
	if original.Scope != scope || original.InvocationID != a.InvocationID || original.State != "applied" || !original.Plan.Section.Create || r.Revision != original.Revision || domain.ResearchMethodDraftDigestV1(*r.Working.Draft) != original.AfterDigest {
		return out, domain.E("research_undo_conflict", "只能撤销本制作尚无后续方法操作的原新稿")
	}
	if e = verifyResearchTextCommand(ctx, tx, original); e != nil {
		return out, e
	}
	var undone *string
	if e = tx.QueryRow(ctx, `SELECT undone_by::text FROM commands WHERE id=$1`, original.Plan.Command.CommandID).Scan(&undone); e != nil {
		return out, e
	}
	if undone != nil {
		return out, domain.E("research_undo_conflict", "原新稿已经撤销，历史仍保留")
	}
	var raw, priorSources, priorPlan []byte
	if e = tx.QueryRow(ctx, `SELECT working_state,source_preview,current_plan FROM research_method_revisions WHERE invocation_id=$1 AND revision=$2`, a.InvocationID, original.Plan.Section.Request.Action.ExpectedRevision).Scan(&raw, &priorSources, &priorPlan); e != nil {
		return out, e
	}
	var after domain.ResearchMethodWorkingStateV1
	if e = json.Unmarshal(raw, &after); e != nil {
		return out, e
	}
	without := r.Working
	without.Draft = nil
	if after.Draft != nil || !reflect.DeepEqual(without, after) || !sameTextRevisionJSON(priorSources, marshalJSON(r.Sources)) || !sameTextRevisionJSON(priorPlan, marshalJSON(r.CurrentPlan)) {
		return out, domain.E("research_undo_conflict", "资料、论断或大纲不是原新稿之前的状态，不能一并倒退")
	}
	changes := []domain.Change{}
	ids := []string{}
	want := map[string]string{original.Plan.Section.ScriptID: "scriptDocument", original.Plan.Section.EntityID: "entity"}
	for _, change := range original.Result.Changes {
		if change.ResourceType == "boardItem" {
			want[change.ResourceID] = "boardItem"
		}
	}
	if len(want) != 3 || len(original.Result.Changes) != 3 {
		return out, domain.E("research_record_unverifiable", "原新稿完整变更不为实际三对象")
	}
	for _, change := range original.Result.Changes {
		if change.Before != nil || change.After == nil || want[change.ResourceID] != change.ResourceType {
			return out, domain.E("research_record_unverifiable", "原新稿不是完整新建对象")
		}
		current, e := one(ctx, tx, tableNames[change.ResourceType], change.ResourceID, pr, false)
		if e != nil {
			return out, e
		}
		if !reflect.DeepEqual(current, change.After) {
			return out, domain.E("research_undo_conflict", "原新稿对象已有后续编辑或引用，整组保留")
		}
		changes = append(changes, domain.Change{ResourceType: change.ResourceType, ResourceID: change.ResourceID, Before: current, After: nil, Fields: []string{"*"}})
		ids = append(ids, change.ResourceID)
	}
	if e = createdObjectUndoReferences(ctx, tx, p, pr, a.BranchID, original.Plan.Command.CommandID, ids, original.Result.Changes); e != nil {
		return out, e
	}
	// Domain histories remain readable; another method's fixed source is an
	// active reference even if its ordinary Script head no longer mentions it.
	for _, q := range []string{
		`SELECT to_jsonb(i) FROM research_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE p.project_id=$1 AND i.invocation_id<>$2`,
		`SELECT to_jsonb(l) FROM story_method_source_lineage l JOIN production_plans p ON p.id=l.invocation_id WHERE p.project_id=$1 AND p.id<>$2`,
		`SELECT to_jsonb(l) FROM character_method_source_lineage l JOIN production_plans p ON p.id=l.invocation_id WHERE p.project_id=$1 AND p.id<>$2`,
	} {
		all, e := rows(ctx, tx, q, pr, a.InvocationID)
		if e != nil {
			return out, e
		}
		for _, row := range all {
			for _, id := range ids {
				if storyOutlineContainsID(row, id) {
					return out, domain.E("research_undo_conflict", "原新稿已被其他固定方法来源引用，整组保留")
				}
			}
		}
	}
	rank := map[string]int{"scriptDocument": 0, "boardItem": 1, "entity": 2}
	sort.Slice(changes, func(i, j int) bool { return rank[changes[i].ResourceType] < rank[changes[j].ResourceType] })
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ResearchMethodDerivedID(a.MessageID, "command", "draft.undo-initialize"), CorrelationID: a.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: pr, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "command.undo", Scope: domain.Scope{EntityIDs: []string{original.Plan.Section.EntityID}}, ExpectedRevisions: map[string]int64{}, Payload: marshalJSON(domain.Row{"commandId": original.Plan.Command.CommandID})}
	proof := &researchTextUndoCapability{scope: scope, invocation: a.InvocationID, command: c.CommandID, original: original.Plan.Command.CommandID, workingDigest: r.WorkingDigest, changes: changes}
	x := &commandTx{ctx: context.WithValue(ctx, researchTextUndoKey{}, proof), tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("research-text-undo")}
	if _, e = tx.Exec(ctx, "SAVEPOINT research_text_undo_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT research_text_undo_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT research_text_undo_preview")
	}()
	if e = x.apply(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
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
	out = normalizeResearchUndoPlan(ResearchMethodTextUndoPlanV1{SchemaVersion: 1, Kind: "research-method-text-undo-plan", Request: in, OriginalCommandID: original.Plan.Command.CommandID, After: after, AfterDigest: domain.ResearchMethodWorkingStateDigestV1(after), Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, RequiredEditLeases: leases})
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewResearchMethodTextUndo(ctx context.Context, p Principal, project string, in domain.ResearchMethodTextUndoRequestV1) (ResearchMethodTextUndoPlanV1, error) {
	var out ResearchMethodTextUndoPlanV1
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
	return compileResearchMethodTextUndo(ctx, tx, p, branchContext(row, br), in)
}
