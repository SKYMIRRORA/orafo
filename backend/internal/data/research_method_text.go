package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

type ResearchMethodTextPlanV1 struct {
	SchemaVersion      int                                `json:"schemaVersion"`
	Kind               string                             `json:"kind"`
	Section            domain.ResearchMethodSectionPlanV1 `json:"section"`
	Command            domain.Command                     `json:"command"`
	Changes            []domain.Change                    `json:"changes"`
	ReadResources      []domain.FilmResourceVersionV1     `json:"readResources"`
	RequiredEditLeases []domain.LeaseResource             `json:"requiredEditLeases"`
	Digest             string                             `json:"digest"`
}

type researchTextInitKey struct{}

// This is only constructed after resolving an admitted G05 record under its
// parent/project locks. Neither JSON nor an ordinary Command can supply it.
type researchTextInitCapability struct {
	scope                                                              domain.ResearchMethodScopeV1
	invocation, message, command, entity, script, title, workingDigest string
	purpose                                                            string
}

func researchInitCapability(p Principal, project string, r ResearchMethodRecordV1, plan domain.ResearchMethodSectionPlanV1, command string) *researchTextInitCapability {
	if !plan.Create || r.Working.Draft != nil || r.Working.Outline == nil || r.Working.OutlineReview == nil {
		return nil
	}
	return &researchTextInitCapability{scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: plan.Request.Action.BranchID, ActorID: p.UserID}, invocation: r.InvocationID, message: plan.Request.Action.MessageID, command: command, entity: plan.EntityID, script: plan.ScriptID, title: r.Working.Outline.Title, workingDigest: r.WorkingDigest}
}
func (x *commandTx) initializeResearchMethodText(proof *researchTextInitCapability) error {
	if proof != nil && proof.purpose != "" {
		return x.initializeResearchMethodTranslation(proof)
	}
	if proof == nil || proof.command != x.c.CommandID || proof.scope != (domain.ResearchMethodScopeV1{WorkspaceID: x.p.WorkspaceID, ProjectID: x.c.ProjectID, BranchID: x.c.BranchID, ActorID: x.p.UserID}) || proof.entity != domain.ResearchMethodDerivedID(proof.script, "entity", "article") || proof.script != domain.ResearchMethodDerivedID(proof.invocation, "script", "article/"+proof.message) || x.c.Type != "script.initialize" || x.film == nil {
		return domain.E("research_text_scope_conflict", "原资料写作初始化证明不完整")
	}
	var admitted bool
	if e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM research_method_invocations i JOIN research_method_admissions a ON a.invocation_id=i.admission_id JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1 AND a.state='accepted' AND i.working_digest=$2 AND i.working_state->'draft' IS NULL AND p.workspace_id=$3 AND p.project_id=$4 AND p.branch_id=$5 AND p.actor_id=$6 AND p.spec->'domainProfile'->>'kind'=$7)`, proof.invocation, proof.workingDigest, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, x.p.UserID, domain.ResearchMethodProfileV1).Scan(&admitted); e != nil {
		return e
	}
	if !admitted {
		return domain.E("research_text_scope_conflict", "此制作没有当前已准入的资料写作初始化授权")
	}
	return x.initializeResearchMethodScriptObjects(proof)
}

// Both strict private admission paths share only these original primitives.
func (x *commandTx) initializeResearchMethodScriptObjects(proof *researchTextInitCapability) error {
	payloadRow, e := payload(x.c, "id", "entityId", "blocks", "scenes")
	if e != nil {
		return e
	}
	if domain.String(payloadRow, "id") != proof.script || domain.String(payloadRow, "entityId") != proof.entity {
		return domain.E("research_text_scope_conflict", "原初始化正文身份不一致")
	}
	var occupied bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1 UNION ALL SELECT 1 FROM script_documents WHERE id=$2)`, proof.entity, proof.script).Scan(&occupied); e != nil {
		return e
	}
	if occupied {
		return domain.E("research_text_scope_conflict", "原新稿身份已经存在，不能覆盖")
	}
	xpos, e := x.nextBoardPlacementX()
	if e != nil {
		return e
	}
	originalCommand, originalContext := x.c, x.ctx
	defer func() {
		for id, revision := range x.c.ExpectedRevisions {
			if _, present := originalCommand.ExpectedRevisions[id]; !present {
				originalCommand.ExpectedRevisions[id] = revision
			}
		}
		x.c = originalCommand
		x.ctx = originalContext
	}()
	x.ctx = context.WithValue(x.ctx, researchTextInitKey{}, (*researchTextInitCapability)(nil))
	x.c.Type = "entity.create"
	x.c.Payload = marshalJSON(domain.Row{"id": proof.entity, "type": "script", "title": proof.title, "content": "", "x": xpos, "y": 0})
	if e = x.apply(); e != nil {
		return e
	}
	x.c = originalCommand
	// The new entity did not exist before this single original command. Only
	// the internal second primitive reads its just-created revision 1.
	x.c.ExpectedRevisions = map[string]int64{}
	for k, v := range originalCommand.ExpectedRevisions {
		x.c.ExpectedRevisions[k] = v
	}
	x.c.ExpectedRevisions[proof.entity] = 1
	if e = x.initializeScript(); e != nil {
		return e
	}
	// Both original primitives belong to one receipt. Present their final
	// aggregate changes to the unchanged script-projection/constraint guards.
	x.changes = mergedFilmChanges(x.changes, false)
	return nil
}
func researchActualDraftTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, w domain.ResearchMethodWorkingStateV1) error {
	if w.Draft == nil {
		return nil
	}
	pin := w.Draft.Text
	row, e := one(ctx, tx, "script_documents", pin.ScriptID, project, false)
	if e != nil {
		return e
	}
	if domain.String(row, "workspace_id") != p.WorkspaceID || domain.String(row, "branch_id") != branch || int64(domain.Number(row, "revision")) != pin.Revision {
		return domain.E("research_draft_stale", "原保存稿已在其他入口改变；请明确导入修订，未覆盖原稿")
	}
	doc, e := decodeScript(row)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(doc, pin.Document) || domain.ResearchMethodDocumentSHA256V1(doc) != pin.SHA256 {
		return domain.E("research_draft_stale", "原稿实际正文与已固定版本不同")
	}
	return nil
}
func compileResearchMethodText(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, in domain.ResearchMethodSectionRequestV1) (out ResearchMethodTextPlanV1, returned error) {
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
	section, e := domain.CompileResearchMethodSectionV1(r.CurrentPlan, r.Working, in)
	if e != nil {
		return out, e
	}
	kind := "script.save"
	if section.Create {
		kind = "script.initialize"
	}
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ResearchMethodDerivedID(in.Action.MessageID, "command", "section.save"), CorrelationID: in.Action.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: pr, BranchID: in.Action.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: kind, Scope: domain.Scope{EntityIDs: []string{section.EntityID}}, ExpectedRevisions: map[string]int64{}}
	body := domain.Row{"id": section.ScriptID, "blocks": section.After.Text.Document.Blocks, "scenes": section.After.Text.Document.Scenes}
	if section.Create {
		body["entityId"] = section.EntityID
	}
	c.Payload = marshalJSON(body)
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("research-section-save")}
	if section.Create {
		x.ctx = context.WithValue(ctx, researchTextInitKey{}, researchInitCapability(p, pr, r, section, c.CommandID))
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT research_text_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT research_text_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT research_text_preview")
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
	if !reflect.DeepEqual(actual, section.After.Text) {
		return out, domain.E("research_text_unverifiable", "原 Script 实际保存结果与明确章节变更不同")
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
	x.c.Scope = normalizedFilmScope(x.c.Scope)
	out = ResearchMethodTextPlanV1{SchemaVersion: 1, Kind: "research-method-text-plan", Section: section, Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, RequiredEditLeases: leases}
	out = normalizeResearchTextPlan(out)
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewResearchMethodText(ctx context.Context, p Principal, project string, in domain.ResearchMethodSectionRequestV1) (ResearchMethodTextPlanV1, error) {
	var out ResearchMethodTextPlanV1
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
	return compileResearchMethodText(ctx, tx, p, branchContext(row, br), in)
}
func (v *ResearchMethodTextPlanV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTextPlanV1
	if e := domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "kind", "section", "command", "changes", "readResources", "requiredEditLeases", "digest"}, nil); e != nil {
		return e
	}
	*v = normalizeResearchTextPlan(*v)
	return nil
}

// Only the new G05 envelope uses this representation. Ordinary Script command
// canonicalization remains unchanged. JSONB object order is not user content.
func normalizeResearchTextPlan(v ResearchMethodTextPlanV1) ResearchMethodTextPlanV1 {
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
