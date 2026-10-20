package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

type ResearchMethodTranslationTextPlanV1 struct {
	SchemaVersion      int                                    `json:"schemaVersion"`
	Kind               string                                 `json:"kind"`
	Translation        domain.ResearchMethodTranslationPlanV1 `json:"translation"`
	Command            domain.Command                         `json:"command"`
	Changes            []domain.Change                        `json:"changes"`
	ReadResources      []domain.FilmResourceVersionV1         `json:"readResources"`
	RequiredEditLeases []domain.LeaseResource                 `json:"requiredEditLeases"`
	Digest             string                                 `json:"digest"`
}

func researchTranslationInitCapability(p Principal, project string, r ResearchMethodRecordV1, plan domain.ResearchMethodTranslationPlanV1, command string) *researchTextInitCapability {
	if !plan.Create || r.Working.Draft == nil || r.Working.DraftReview == nil {
		return nil
	}
	for _, v := range r.Working.Translations {
		if v.Kind == plan.Request.Kind {
			return nil
		}
	}
	title := r.Working.Outline.Title + " · 口播稿"
	if plan.Request.Kind == "shot-script" {
		title = r.Working.Outline.Title + " · 镜头稿"
	}
	return &researchTextInitCapability{scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: plan.Request.Action.BranchID, ActorID: p.UserID}, invocation: r.InvocationID, message: plan.Request.Action.MessageID, command: command, entity: plan.EntityID, script: plan.ScriptID, title: title, workingDigest: r.WorkingDigest, purpose: plan.Request.Kind}
}
func (x *commandTx) initializeResearchMethodTranslation(proof *researchTextInitCapability) error {
	if proof == nil || (proof.purpose != "spoken-script" && proof.purpose != "shot-script") || proof.command != x.c.CommandID || proof.scope != (domain.ResearchMethodScopeV1{WorkspaceID: x.p.WorkspaceID, ProjectID: x.c.ProjectID, BranchID: x.c.BranchID, ActorID: x.p.UserID}) || proof.entity != domain.ResearchMethodDerivedID(proof.script, "entity", proof.purpose) || proof.script != domain.ResearchMethodDerivedID(proof.invocation, "script", proof.purpose+"/"+proof.message) || x.c.Type != "script.initialize" || x.film == nil || x.film.kind != "research-translation-save" {
		return domain.E("research_text_scope_conflict", "原转译初始化证明不完整")
	}
	r, e := ResearchMethodRecordTx(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, proof.invocation, true)
	if e != nil {
		return e
	}
	if r.WorkingDigest != proof.workingDigest || r.Working.Draft == nil || r.Working.DraftReview == nil || r.Lifecycle != "active" {
		return domain.E("research_text_scope_conflict", "转译初始化不属于当前已审核全文")
	}
	for _, t := range r.Working.Translations {
		if t.Kind == proof.purpose {
			return domain.E("research_text_scope_conflict", "此类转译已保存，不可再初始化覆盖")
		}
	}
	if (proof.purpose == "spoken-script" && !r.InitialPlan.Input.Deliverables.SpokenScript) || (proof.purpose == "shot-script" && !r.InitialPlan.Input.Deliverables.ShotScript) {
		return domain.E("research_translation_unplanned", "原计划未选择此转译")
	}
	var accepted bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 AND state='accepted')`, proof.invocation).Scan(&accepted); e != nil {
		return e
	}
	if !accepted {
		return domain.E("research_text_scope_conflict", "缺少原方法准入证明")
	}
	return x.initializeResearchMethodScriptObjects(proof)
}
func researchActualTranslationTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, w domain.ResearchMethodWorkingStateV1, kind string) error {
	for _, t := range w.Translations {
		if t.Kind == kind {
			return researchActualDraftTx(ctx, tx, p, project, branch, domain.ResearchMethodWorkingStateV1{Draft: &domain.ResearchMethodDraftV1{Text: t.Text}})
		}
	}
	return nil
}
func compileResearchMethodTranslationText(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, in domain.ResearchMethodTranslationRequestV1) (out ResearchMethodTranslationTextPlanV1, returned error) {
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
	if e = researchActualTranslationTx(ctx, tx, p, pr, in.Action.BranchID, r.Working, in.Kind); e != nil {
		return out, e
	}
	section, e := domain.CompileResearchMethodTranslationV1(r.CurrentPlan, r.Working, in)
	if e != nil {
		return out, e
	}
	kind := "script.save"
	if section.Create {
		kind = "script.initialize"
	}
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ResearchMethodDerivedID(in.Action.MessageID, "command", "translation.save"), CorrelationID: in.Action.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: pr, BranchID: in.Action.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: kind, Scope: domain.Scope{EntityIDs: []string{section.EntityID}}, ExpectedRevisions: map[string]int64{}}
	body := domain.Row{"id": section.ScriptID, "blocks": section.After.Text.Document.Blocks, "scenes": section.After.Text.Document.Scenes}
	if section.Create {
		body["entityId"] = section.EntityID
	}
	c.Payload = marshalJSON(body)
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("research-translation-save")}
	if section.Create {
		x.ctx = context.WithValue(ctx, researchTextInitKey{}, researchTranslationInitCapability(p, pr, r, section, c.CommandID))
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT research_translation_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT research_translation_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT research_translation_preview")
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
	out = ResearchMethodTranslationTextPlanV1{SchemaVersion: 1, Kind: "research-method-translation-text-plan", Translation: section, Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, RequiredEditLeases: leases}
	out = normalizeResearchTranslationTextPlan(out)
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewResearchMethodTranslationText(ctx context.Context, p Principal, project string, in domain.ResearchMethodTranslationRequestV1) (ResearchMethodTranslationTextPlanV1, error) {
	var out ResearchMethodTranslationTextPlanV1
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
	return compileResearchMethodTranslationText(ctx, tx, p, branchContext(row, br), in)
}
func (v *ResearchMethodTranslationTextPlanV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationTextPlanV1
	if e := domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "kind", "translation", "command", "changes", "readResources", "requiredEditLeases", "digest"}, nil); e != nil {
		return e
	}
	*v = normalizeResearchTranslationTextPlan(*v)
	return nil
}

// Only the new G05 envelope uses this representation. Ordinary Script command
// canonicalization remains unchanged. JSONB object order is not user content.
func normalizeResearchTranslationTextPlan(v ResearchMethodTranslationTextPlanV1) ResearchMethodTranslationTextPlanV1 {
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
