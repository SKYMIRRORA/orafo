package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type CharacterMethodRecordV1 struct {
	SchemaVersion int                                   `json:"schemaVersion"`
	InvocationID  string                                `json:"invocationId"`
	Revision      int64                                 `json:"revision"`
	Stage         string                                `json:"stage"`
	State         string                                `json:"state"`
	Reason        string                                `json:"reason"`
	InitialPlan   domain.CharacterMethodInitialPlanV1   `json:"initialPlan"`
	Source        domain.CharacterMethodSourceV1        `json:"source"`
	SourceRequest domain.CharacterMethodSourceRequestV1 `json:"sourceRequest"`
	SourceDigest  string                                `json:"sourceDigest"`
	Input         domain.CharacterMethodInputV1         `json:"input"`
	UsedBudget    domain.CharacterMethodBudgetUsageV1   `json:"usedBudget"`
	CreatedAt     time.Time                             `json:"createdAt"`
	UpdatedAt     time.Time                             `json:"updatedAt"`
}

func characterMethodParentLock(ctx context.Context, tx pgx.Tx, id string) error {
	if !domain.ValidProjectRecipeID(id) {
		return domain.E("character_method_invalid", "原执行身份无效")
	}
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func characterMethodParentScope(ctx context.Context, q querier, p Principal, project, branch, id string, write bool) error {
	if write {
		if _, e := collaborationAccess(ctx, q, p, project, true, false); e != nil {
			return e
		}
	} else {
		if e := characterMethodSourceAccess(ctx, q, p, project, branch); e != nil {
			return e
		}
	}
	var ws, proj, br, actor string
	var specRaw []byte
	e := q.QueryRow(ctx, `SELECT workspace_id,project_id,branch_id,actor_id,spec FROM production_plans WHERE id=$1`, id).Scan(&ws, &proj, &br, &actor, &specRaw)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "原角色制作尚不可读取")
	}
	if e != nil {
		return e
	}
	if ws != p.WorkspaceID || proj != project || br != branch || actor != p.UserID {
		return domain.E("not_found", "原角色制作不属于当前作者范围")
	}
	var spec struct {
		DomainProfile struct {
			SchemaVersion int    `json:"schemaVersion"`
			Kind          string `json:"kind"`
			InvocationID  string `json:"invocationId"`
		} `json:"domainProfile"`
	}
	if e = json.Unmarshal(specRaw, &spec); e != nil {
		return e
	}
	if spec.DomainProfile.SchemaVersion != 1 || spec.DomainProfile.Kind != domain.CharacterMethodProfileV1 || spec.DomainProfile.InvocationID != id {
		return domain.E("character_method_unverifiable", "原Production记录没有对应角色执行合同")
	}
	_, e = branchRow(ctx, q, project, branch)
	return e
}

func CharacterMethodRecordTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, write bool) (CharacterMethodRecordV1, error) {
	var v CharacterMethodRecordV1
	v.SchemaVersion = 1
	if e := characterMethodParentScope(ctx, tx, p, project, branch, id, write); e != nil {
		return v, e
	}
	var initial, source, request, input, used []byte
	e := tx.QueryRow(ctx, `SELECT invocation_id,revision,stage,state,reason,initial_plan,source,source_request,source_digest,input,used_budget,created_at,updated_at FROM character_method_invocations WHERE invocation_id=$1`, id).Scan(&v.InvocationID, &v.Revision, &v.Stage, &v.State, &v.Reason, &initial, &source, &request, &v.SourceDigest, &input, &used, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, domain.E("not_found", "原角色方法记录不可读取")
	}
	if e != nil {
		return v, e
	}
	for _, d := range []struct {
		raw  []byte
		into any
	}{{initial, &v.InitialPlan}, {source, &v.Source}, {request, &v.SourceRequest}, {input, &v.Input}, {used, &v.UsedBudget}} {
		if e = json.Unmarshal(d.raw, d.into); e != nil {
			return CharacterMethodRecordV1{}, e
		}
	}
	compiled, e := domain.CompileCharacterMethodInitialPlanV1(id, v.InitialPlan.Source, v.InitialPlan.Input)
	if e != nil || !reflect.DeepEqual(compiled, v.InitialPlan) || !reflect.DeepEqual(v.Input, v.InitialPlan.Input) {
		return CharacterMethodRecordV1{}, domain.E("character_method_unverifiable", "原完整计划或预算不能核对")
	}
	digest, e := domain.CharacterMethodSourceDigest(v.Source)
	if e != nil || digest != v.SourceDigest || v.Source.Scope != v.InitialPlan.Source.Scope {
		return CharacterMethodRecordV1{}, domain.E("character_method_unverifiable", "原来源谱系或范围不能核对")
	}
	u, b := v.UsedBudget, v.Input.Budget
	if u.ProviderOperations < 0 || u.Images < 0 || u.ReservedOutputTokens < 0 || u.LocalOperations < 0 || u.RedoImages < 0 || u.ProviderOperations > b.MaxProviderOperations || u.Images > b.MaxImages || u.ReservedOutputTokens > b.MaxOutputTokens || u.LocalOperations > b.MaxLocalOperations || u.RedoImages > v.Input.MaxRedoImages {
		return CharacterMethodRecordV1{}, domain.E("character_method_unverifiable", "原预算账本无效")
	}
	return v, nil
}

// Admission calls this inside the one existing Production transaction. It does
// not start a child, publish an image or create an alternative outbox.
func CreateCharacterMethodStateTx(ctx context.Context, tx pgx.Tx, p Principal, plan domain.CharacterMethodInitialPlanV1, definition domain.CharacterMethodExecutionV1, dependencyLock json.RawMessage) error {
	id := plan.InvocationID
	s := plan.Source.Scope
	if e := characterMethodParentLock(ctx, tx, id); e != nil {
		return e
	}
	if e := definition.Validate(); e != nil {
		return e
	}
	if !json.Valid(dependencyLock) || len(dependencyLock) > 1<<20 {
		return domain.E("character_method_unverifiable", "固定方法依赖记录无效")
	}
	if e := characterMethodParentScope(ctx, tx, p, s.ProjectID, s.BranchID, id, true); e != nil {
		return e
	}
	actual, e := domain.CompileCharacterMethodInitialPlanV1(id, plan.Source, plan.Input)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(actual, plan) {
		return domain.E("character_method_plan_changed", "原角色完整计划不能核对")
	}
	enc := func(v any) []byte { b, _ := json.Marshal(v); return b }
	stage := "identity"
	if plan.IdentityConfirmed {
		stage = "direction"
	}
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_invocations(invocation_id,admission_id,definition,dependency_lock,initial_plan,source,source_digest,source_request,input,used_budget,stage) VALUES($1,$1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, enc(definition), enc(dependencyLock), enc(plan), enc(plan.Source), plan.Input.SourceDigest, enc(plan.Input.Source), enc(plan.Input), enc(domain.CharacterMethodBudgetUsageV1{}), stage); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_source_lineage(id,invocation_id,ordinal,source,source_digest,source_request) VALUES($1,$2,1,$3,$4,$5)`, domain.CharacterMethodDerivedID(id, "source", "initial"), id, enc(plan.Source), plan.Input.SourceDigest, enc(plan.Input.Source)); e != nil {
		return e
	}
	seed := func(kind, key string, spec any, ordinal int) error {
		state := "blocked"
		if (kind == "direction" && plan.IdentityConfirmed) || (kind == "identity-proposal" && !plan.IdentityConfirmed) {
			state = "waiting_input"
		}
		_, e := tx.Exec(ctx, `INSERT INTO character_method_items(id,invocation_id,kind,item_key,spec,ordinal,state) VALUES($1,$2,$3,$4,$5,$6,$7)`, domain.CharacterMethodDerivedID(id, "item/"+kind, key), id, kind, key, enc(spec), ordinal, state)
		return e
	}
	if plan.Input.IdentityProposalTokens > 0 {
		if e = seed("identity-proposal", "proposal", domain.Row{"maxOutputTokens": plan.Input.IdentityProposalTokens}, 0); e != nil {
			return e
		}
	}
	for i, d := range plan.Input.Directions {
		if e = seed("direction", d.ID, d, i); e != nil {
			return e
		}
	}
	for i, s := range plan.Input.Slots {
		if e = seed("view", s.Key, s, i); e != nil {
			return e
		}
	}
	return nil
}

func ConsumeCharacterMethodBudgetTx(ctx context.Context, tx pgx.Tx, record *CharacterMethodRecordV1, kind string) error {
	next, e := domain.ReserveCharacterMethodBudgetV1(record.Input, record.UsedBudget, kind)
	if e != nil {
		return e
	}
	b, e := json.Marshal(next)
	if e != nil {
		return e
	}
	changed, e := tx.Exec(ctx, `UPDATE character_method_invocations SET used_budget=$2,revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$3`, record.InvocationID, b, record.Revision)
	if e != nil {
		return e
	}
	if changed.RowsAffected() != 1 {
		return domain.E("character_method_changed", "原角色计划已变化")
	}
	record.UsedBudget = next
	record.Revision++
	return nil
}
