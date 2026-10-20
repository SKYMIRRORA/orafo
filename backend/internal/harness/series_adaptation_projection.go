package harness

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type SeriesAdaptationUsageV1 struct {
	TextRequests       int   `json:"textRequests"`
	OutputTokens       int   `json:"outputTokens"`
	SpeechRequests     int   `json:"speechRequests"`
	ASRRequests        int   `json:"asrRequests"`
	SpeechMilliseconds int64 `json:"speechMilliseconds"`
	ASRMilliseconds    int64 `json:"asrMilliseconds"`
	BoardRenders       int   `json:"boardRenders"`
	VideoMilliseconds  int64 `json:"videoMilliseconds"`
	Commands           int   `json:"commands"`
}
type SeriesAdaptationVariantV1 struct {
	Adopted            *domain.SeriesCandidateAdoptionV1 `json:"adopted"`
	Candidate          *domain.SeriesBoardCandidateV1    `json:"candidate"`
	Review             *domain.SeriesCandidateReviewV1   `json:"review"`
	Key                string                            `json:"key"`
	Revision           int64                             `json:"revision"`
	Spec               domain.SeriesVariantSpecV1        `json:"spec"`
	Draft              *domain.SeriesVariantDraftV1      `json:"draft"`
	AcceptedPlanDigest string                            `json:"acceptedPlanDigest"`
	Check              *domain.SeriesVariantPlanCheckV1  `json:"check"`
}
type seriesInvocationRecord struct {
	Scope          SkillInvocationScopeV1
	Revision       int64
	Stage, Control string
	Plan           domain.SeriesAdaptationInitialPlanV1
	Definition     domain.SeriesAdaptationExecutionV1
	DependencyLock MethodDependencyLock
	Workspace      SeriesAdaptationWorkspaceV1
	Usage          SeriesAdaptationUsageV1
}

func seriesInvocationTx(ctx context.Context, tx pgx.Tx, id string) (seriesInvocationRecord, error) {
	var v seriesInvocationRecord
	var plan, definition, lock, workspace, usage []byte
	e := tx.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,branch_id::text,actor_id::text,revision,stage,control,plan,definition,dependency_lock,draft,spent FROM series_adaptation_invocations WHERE invocation_id=$1`, id).Scan(&v.Scope.WorkspaceID, &v.Scope.ProjectID, &v.Scope.BranchID, &v.Scope.ActorID, &v.Revision, &v.Stage, &v.Control, &plan, &definition, &lock, &workspace, &usage)
	if e != nil {
		return v, e
	}
	invalid := func() (seriesInvocationRecord, error) {
		return seriesInvocationRecord{}, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原适配阶段与固定来源无法完整核验")
	}
	if v.Revision < 1 || json.Unmarshal(plan, &v.Plan) != nil || json.Unmarshal(definition, &v.Definition) != nil || json.Unmarshal(lock, &v.DependencyLock) != nil || json.Unmarshal(workspace, &v.Workspace) != nil || json.Unmarshal(usage, &v.Usage) != nil {
		return invalid()
	}
	if v.Plan.InvocationID != id || v.Plan.Master.Scope.WorkspaceID != v.Scope.WorkspaceID || v.Plan.Master.Scope.ProjectID != v.Scope.ProjectID || v.Plan.Master.Scope.BranchID != v.Scope.BranchID || v.Plan.Master.Scope.ActorID != v.Scope.ActorID {
		return invalid()
	}
	compiled, e := domain.CompileSeriesAdaptationInitialPlanV1(id, v.Plan.Input, v.Plan.Master, v.Plan.MaxConcurrent)
	if e != nil || !reflect.DeepEqual(compiled, v.Plan) || v.Definition.Validate() != nil || v.DependencyLock.Skill.DomainExecution == nil || v.DependencyLock.Skill.DomainExecution.SeriesAdaptation == nil || !reflect.DeepEqual(v.DependencyLock.Skill.DomainExecution.SeriesAdaptation, &v.Definition) || v.DependencyLock.SkillHash != methodSkillHash(v.DependencyLock.Skill) {
		return invalid()
	}
	if v.Workspace.Protections == nil || domain.ValidateSeriesProtectionsV1(v.Plan, v.Workspace.Protections) != nil || (v.Workspace.SourceConfirmedDigest != "" && v.Workspace.SourceConfirmedDigest != v.Plan.MasterDigest) || (v.Workspace.MatrixConfirmedDigest != "" && v.Workspace.MatrixConfirmedDigest != v.Plan.MatrixDigest) || (v.Workspace.MatrixConfirmedDigest != "" && v.Workspace.SourceConfirmedDigest == "") {
		return invalid()
	}
	b := v.Plan.Input.Budget
	u := v.Usage
	if u.Commands < 0 || u.Commands > b.MaxCommands || u.TextRequests < 0 || u.TextRequests > b.MaxTextRequests || u.OutputTokens < 0 || u.OutputTokens > b.MaxOutputTokens || u.SpeechRequests < 0 || u.SpeechRequests > b.MaxSpeechRequests || u.ASRRequests < 0 || u.ASRRequests > b.MaxASRRequests || u.SpeechMilliseconds < 0 || u.SpeechMilliseconds > b.MaxSpeechMilliseconds || u.ASRMilliseconds < 0 || u.ASRMilliseconds > b.MaxASRMilliseconds || u.BoardRenders < 0 || u.BoardRenders > b.MaxBoardRenders || u.VideoMilliseconds < 0 || u.VideoMilliseconds > b.MaxVideoMilliseconds {
		return invalid()
	}
	return v, nil
}
func seriesVariantsTx(ctx context.Context, tx pgx.Tx, v seriesInvocationRecord) ([]SeriesAdaptationVariantV1, error) {
	rows, e := tx.Query(ctx, `SELECT variant_key::text,revision,spec,adaptation,COALESCE(accepted_plan_digest,''),candidate,review,adopted FROM series_adaptation_variants WHERE invocation_id=$1 ORDER BY variant_key`, v.Plan.InvocationID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	byKey := map[string]SeriesAdaptationVariantV1{}
	for rows.Next() {
		var s SeriesAdaptationVariantV1
		var spec, draft, candidate, review, adopted []byte
		if e = rows.Scan(&s.Key, &s.Revision, &spec, &draft, &s.AcceptedPlanDigest, &candidate, &review, &adopted); e != nil {
			return nil, e
		}
		if s.Revision < 1 || json.Unmarshal(spec, &s.Spec) != nil || s.Spec.Key != s.Key {
			return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原版本规格无法核对")
		}
		if draft != nil {
			var d domain.SeriesVariantDraftV1
			if json.Unmarshal(draft, &d) != nil || d.VariantKey != s.Key {
				return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原版本编辑稿无法核对")
			}
			check, e := domain.CheckSeriesVariantPlanV1(v.Plan, v.Workspace.Protections, d)
			if e != nil {
				return nil, runtimeDomainError(e)
			}
			s.Draft = &d
			s.Check = &check
		}
		if s.AcceptedPlanDigest != "" && (s.Check == nil || !s.Check.ReadyForSample || s.AcceptedPlanDigest != s.Check.PlanDigest) {
			return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原版本确认与当前完整编辑稿不一致")
		}
		if len(candidate) > 0 && string(candidate) != "null" {
			if json.Unmarshal(candidate, &s.Candidate) != nil || s.Candidate == nil || s.Candidate.Validate() != nil {
				return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原候选资料不完整")
			}
		}
		if len(review) > 0 && string(review) != "null" {
			if json.Unmarshal(review, &s.Review) != nil || s.Review == nil || s.Review.Decision.Validate() != nil || !domain.ValidProjectRecipeID(s.Review.OperationID) || s.Review.ActorID != v.Scope.ActorID || s.Review.RecordedAt.IsZero() || s.Candidate == nil {
				return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原候选人工核对资料不完整")
			}
			h, _ := domain.SeriesBoardCandidateDigestV1(*s.Candidate)
			if h != s.Review.Decision.CandidateDigest {
				return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "人工核对属于另一份候选")
			}
		}
		if len(adopted) > 0 && string(adopted) != "null" {
			if json.Unmarshal(adopted, &s.Adopted) != nil || s.Adopted == nil || s.Adopted.Validate() != nil || s.Adopted.Review.ActorID != v.Scope.ActorID {
				return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "本版原采用记录不完整")
			}
		}
		byKey[s.Key] = s
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	out := []SeriesAdaptationVariantV1{}
	for _, spec := range v.Plan.Input.Variants {
		s, ok := byKey[spec.Key]
		if !ok || !reflect.DeepEqual(s.Spec, spec) {
			return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原版本集合或规格已变化")
		}
		out = append(out, s)
		delete(byKey, spec.Key)
	}
	if len(byKey) > 0 {
		return nil, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "出现未明确纳入的版本")
	}
	return out, nil
}

type SeriesAdaptationInvocationV1 struct {
	AssemblyGenerations    []SeriesAssemblyGenerationV1         `json:"assemblyGenerations,omitempty"`
	Transcriptions         []SeriesTranscriptionV1              `json:"transcriptions,omitempty"`
	SoundGenerations       []SeriesSoundGenerationV1            `json:"soundGenerations,omitempty"`
	TranslationGenerations []SeriesTranslationGenerationV1      `json:"translationGenerations,omitempty"`
	Packages               []SeriesPackageProjectionV1          `json:"packages"`
	VideoGenerations       []SeriesVideoGenerationV1            `json:"videoGenerations"`
	BoardGenerations       []SeriesBoardGenerationV1            `json:"boardGenerations"`
	SchemaVersion          int                                  `json:"schemaVersion"`
	Kind                   string                               `json:"kind"`
	InvocationID           string                               `json:"invocationId"`
	Revision               int64                                `json:"revision"`
	RunID                  string                               `json:"runId"`
	RunState               State                                `json:"runState"`
	Stage                  string                               `json:"stage"`
	Control                string                               `json:"control"`
	Plan                   domain.SeriesAdaptationInitialPlanV1 `json:"plan"`
	Workspace              SeriesAdaptationWorkspaceV1          `json:"workspace"`
	Usage                  SeriesAdaptationUsageV1              `json:"usage"`
	Variants               []SeriesAdaptationVariantV1          `json:"variants"`
	Admission              *SeriesAdaptationAdmissionV1         `json:"admission"`
	ReadOnly               bool                                 `json:"readOnly"`
}

func (r *Repository) SeriesAdaptationInvocation(ctx context.Context, scope Scope, id string) (SeriesAdaptationInvocationV1, error) {
	var out SeriesAdaptationInvocationV1
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("SERIES_ADAPTATION_INVALID", "原制作身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	v, e := seriesInvocationTx(ctx, tx, id)
	if e != nil {
		return out, e
	}
	if v.Scope.WorkspaceID != scope.WorkspaceID || v.Scope.ProjectID != scope.ProjectID || v.Scope.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	variants, e := seriesVariantsTx(ctx, tx, v)
	if e != nil {
		return out, e
	}
	var runID string
	var state State
	if e = tx.QueryRow(ctx, `SELECT p.run_id,r.state FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.id=$1`, id).Scan(&runID, &state); e != nil {
		return out, e
	}
	boards, e := seriesBoardGenerationsTx(ctx, tx, v)
	if e != nil {
		return out, e
	}
	videos, e := seriesVideoGenerationsTx(ctx, tx, v)
	if e != nil {
		return out, e
	}
	out = SeriesAdaptationInvocationV1{VideoGenerations: videos, BoardGenerations: boards, SchemaVersion: 1, Kind: "series-adaptation-invocation", InvocationID: id, Revision: v.Revision, RunID: runID, RunState: state, Stage: v.Stage, Control: v.Control, Plan: v.Plan, Workspace: v.Workspace, Usage: v.Usage, Variants: variants, ReadOnly: v.Scope.ActorID != scope.ActorID}
	out.TranslationGenerations, e = seriesTranslationGenerationsTx(ctx, tx, v)
	if e != nil {
		return SeriesAdaptationInvocationV1{}, e
	}
	out.Packages, e = seriesPackagesTx(ctx, tx, v)
	if e != nil {
		return SeriesAdaptationInvocationV1{}, e
	}
	out.SoundGenerations, e = seriesSoundGenerationsTx(ctx, tx, v)
	if e != nil {
		return SeriesAdaptationInvocationV1{}, e
	}
	out.AssemblyGenerations, e = seriesAssemblyGenerationsTx(ctx, tx, v)
	if e != nil {
		return SeriesAdaptationInvocationV1{}, e
	}
	out.Transcriptions, e = seriesTranscriptionsTx(ctx, tx, v)
	if e != nil {
		return SeriesAdaptationInvocationV1{}, e
	}
	if !out.ReadOnly {
		a, e := scanSeriesAdmission(tx.QueryRow(ctx, `SELECT `+seriesAdmissionColumns+` FROM series_adaptation_admissions WHERE invocation_id=$1`, id))
		if e != nil || a.State != "accepted" {
			if e == nil {
				e = invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原准入证明不是已受理状态")
			}
			return SeriesAdaptationInvocationV1{}, e
		}
		out.Admission = &a
	}
	return out, nil
}
