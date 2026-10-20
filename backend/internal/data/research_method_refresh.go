package data

import (
	"context"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ResearchMethodRefreshPlanV1 struct {
	SchemaVersion   int                                   `json:"schemaVersion"`
	Request         domain.ResearchMethodRefreshRequestV1 `json:"request"`
	BeforePlan      domain.ResearchMethodInitialPlanV1    `json:"beforePlan"`
	AfterPlan       domain.ResearchMethodInitialPlanV1    `json:"afterPlan"`
	BeforeSources   domain.ResearchMethodSourcePreviewV1  `json:"beforeSources"`
	AfterSources    domain.ResearchMethodSourcePreviewV1  `json:"afterSources"`
	Before          domain.ResearchMethodWorkingStateV1   `json:"before"`
	After           domain.ResearchMethodWorkingStateV1   `json:"after"`
	BeforeDigest    string                                `json:"beforeDigest"`
	AfterDigest     string                                `json:"afterDigest"`
	Imported        *domain.ResearchMethodTextPinV1       `json:"imported,omitempty"`
	Stage           string                                `json:"stage"`
	LocalOperations int                                   `json:"localOperations"`
	Effects         []domain.ResearchMethodEditEffectV1   `json:"effects"`
	Digest          string                                `json:"digest"`
}

func (v *ResearchMethodRefreshPlanV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodRefreshPlanV1
	return domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "request", "beforePlan", "afterPlan", "beforeSources", "afterSources", "before", "after", "beforeDigest", "afterDigest", "stage", "localOperations", "effects", "digest"}, []string{"imported"})
}
func researchRefreshPlanDigestValid(v ResearchMethodRefreshPlanV1) bool {
	c := v
	c.Digest = ""
	return v.SchemaVersion == 1 && v.LocalOperations == 1 && v.Request.Validate() == nil && v.BeforeDigest == domain.ResearchMethodWorkingStateDigestV1(v.Before) && v.AfterDigest == domain.ResearchMethodWorkingStateDigestV1(v.After) && domain.ValidSHA256(v.Digest) && v.Digest == Hash(string(marshalJSON(c)))
}

func researchMethodImportPin(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.ResearchMethodRefreshRequestV1) (domain.ResearchMethodTextPinV1, error) {
	var pin domain.ResearchMethodTextPinV1
	t := in.Text
	// Proof comes from this invocation's persisted historical states, not from a
	// client-supplied Script ID or a current unrelated project head.
	var owned bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_revisions r WHERE r.invocation_id=$1 AND (($2='article' AND r.working_state#>>'{draft,text,scriptId}'=$3) OR ($2 IN('spoken-script','shot-script') AND EXISTS(SELECT 1 FROM jsonb_array_elements(r.working_state->'translations') t WHERE t->>'kind'=$2 AND t#>>'{text,scriptId}'=$3))))`, in.Action.InvocationID, t.Kind, t.ScriptID).Scan(&owned)
	if e != nil {
		return pin, e
	}
	if !owned {
		return pin, domain.E("research_text_scope_conflict", "只能导入本次制作已经保存过的原稿修订，不能替换成其他项目或其他稿件")
	}
	row, e := one(ctx, tx, "script_documents", t.ScriptID, project, false)
	if e != nil {
		return pin, researchSourceLookupError(e)
	}
	if domain.String(row, "workspace_id") != p.WorkspaceID || domain.String(row, "branch_id") != in.Action.BranchID || int64(domain.Number(row, "revision")) != t.Revision {
		return pin, domain.E("research_draft_stale", "实际稿件修订已变化，请重新读取完整当前修订")
	}
	var live bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='script')`, domain.String(row, "entity_id"), p.WorkspaceID, project, in.Action.BranchID).Scan(&live); e != nil {
		return pin, e
	}
	if !live {
		return pin, domain.E("research_text_scope_conflict", "原稿实体已不可读取")
	}
	doc, e := decodeScript(row)
	if e != nil {
		return pin, e
	}
	pin = domain.ResearchMethodTextPinV1{ScriptID: t.ScriptID, BranchID: in.Action.BranchID, Revision: t.Revision, Document: doc, SHA256: domain.ResearchMethodDocumentSHA256V1(doc)}
	if pin.SHA256 != t.SHA256 {
		return pin, domain.E("research_draft_stale", "实际稿件字节与所选修订校验不同")
	}
	return pin, pin.Validate()
}
func compileResearchMethodRefresh(ctx context.Context, tx pgx.Tx, p Principal, project string, r ResearchMethodRecordV1, in domain.ResearchMethodRefreshRequestV1) (out ResearchMethodRefreshPlanV1, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	if _, e = domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0); e != nil {
		return
	}
	out = ResearchMethodRefreshPlanV1{SchemaVersion: 1, Request: in, BeforePlan: r.CurrentPlan, AfterPlan: r.CurrentPlan, BeforeSources: r.Sources, AfterSources: r.Sources, Before: r.Working, After: r.Working, BeforeDigest: r.WorkingDigest, LocalOperations: 1, Effects: []domain.ResearchMethodEditEffectV1{}}
	if in.Kind == "sources.rebase" {
		out.AfterSources, e = ResolveResearchMethodSourcesTx(ctx, tx, p, project, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: in.Action.BranchID, Sources: in.Sources.Sources, NoSources: in.Sources.NoSources})
		if e != nil {
			return
		}
		out.AfterPlan, e = domain.CompileResearchMethodSourceRebaseV1(r.CurrentPlan, in, out.AfterSources.Sources)
		if e != nil {
			return
		}
		out.After = domain.NewResearchMethodWorkingStateV1()
		out.Stage = "claims"
		out.Effects = []domain.ResearchMethodEditEffectV1{{Kind: "sources-replaced", Message: "仅换入本次明确选择的资料与选区；原预算、交付物和所有上限不变"}, {Kind: "reviews-expired", Message: "当前论断、大纲、全文与转译审核从头核对；旧原稿实体和完整历史修订均保留，可在重新确认大纲后显式导入原稿"}, {Kind: "packages-historical", Message: "此前固定包仍属于原资料版本，不代表本次资料的交付结果"}}
	} else {
		pin, pe := researchMethodImportPin(ctx, tx, p, project, in)
		if pe != nil {
			e = pe
			return
		}
		out.Imported = &pin
		if in.Text.Kind != "article" {
			if e = researchActualDraftTx(ctx, tx, p, project, in.Action.BranchID, r.Working); e != nil {
				return
			}
		}
		out.After, e = domain.CompileResearchMethodTextImportV1(r.CurrentPlan, r.Working, in, pin)
		if e != nil {
			return
		}
		out.Stage = "draft"
		if in.Text.Kind != "article" {
			out.Stage = "check-translate"
		}
		out.Effects = []domain.ResearchMethodEditEffectV1{{Kind: "saved-text-imported", Message: "采用明确选择的实际保存稿修订，不改写原文、不创建新稿件"}, {Kind: "reviews-expired", Message: "受影响的全文或转译核对已失效；导入不代表作者已审稿通过，旧回执和固定包仍按原版本保留"}}
	}
	if e = out.After.Validate(out.AfterPlan); e != nil {
		return
	}
	out.AfterDigest = domain.ResearchMethodWorkingStateDigestV1(out.After)
	out.Digest = Hash(string(marshalJSON(out)))
	return
}
func (s *Store) PreviewResearchMethodRefresh(ctx context.Context, p Principal, project string, in domain.ResearchMethodRefreshRequestV1) (ResearchMethodRefreshPlanV1, error) {
	var out ResearchMethodRefreshPlanV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	r, e := researchMethodReadyTx(ctx, tx, p, project, in.Action)
	if e != nil {
		return out, e
	}
	out, e = compileResearchMethodRefresh(ctx, tx, p, project, r, in)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = researchMethodParentScope(ctx, s.Pool, p, project, in.Action.BranchID, in.Action.InvocationID, true); e != nil {
		return ResearchMethodRefreshPlanV1{}, e
	}
	return out, nil
}

func researchRefreshMatches(a, b ResearchMethodRefreshPlanV1) bool { return reflect.DeepEqual(a, b) }

func (s *Store) CheckResearchMethodRefreshRead(ctx context.Context, p Principal, project string, plan ResearchMethodRefreshPlanV1) error {
	a := plan.Request.Action
	if e := s.CheckResearchMethodReadSources(ctx, p, project, a.BranchID, a.InvocationID, a.ExpectedRevision); e != nil {
		return e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodParentScope(ctx, tx, p, project, a.BranchID, a.InvocationID, false); e != nil {
		return e
	}
	for _, v := range []domain.ResearchMethodInitialPlanV1{plan.BeforePlan, plan.AfterPlan} {
		if e = VerifyResearchMethodReadPlanTx(ctx, tx, p, project, a.BranchID, v); e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return researchMethodParentScope(ctx, s.Pool, p, project, a.BranchID, a.InvocationID, false)
}
