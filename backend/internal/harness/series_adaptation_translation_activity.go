package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"time"
)

// Original identity lookup grants no dispatch or fresh media read. It is also
// usable to settle an already stopped parent after its actor loses authoring.
func originalSeriesTranslationTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch) (Run, string, error) {
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.SeriesAdaptationProfileV1 || p.DomainProfile.InvocationID != p.ID || in.Domain == nil || in.Domain.Kind != p.DomainProfile.Kind || in.Domain.InvocationID != p.ID {
		return Run{}, "", invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿父计划身份不一致")
	}
	var raw []byte
	var runID, state, item, digest string
	var generation int
	if e := tx.QueryRow(ctx, `SELECT pin,run_id,state,item_id::text,generation,source_digest FROM series_adaptation_generations WHERE invocation_id=$1 AND operation_id=$2 AND kind='translation'`, p.ID, in.Domain.OperationID).Scan(&raw, &runID, &state, &item, &generation, &digest); e != nil {
		return Run{}, "", e
	}
	var preview SeriesTranslationPreviewV1
	if json.Unmarshal(raw, &preview) != nil || validateSeriesTranslationPreview(preview) != nil || preview.Scope != invocationIdentity(p.Scope) || !reflect.DeepEqual(seriesTranslationDispatch(preview), in) || runID != in.RunID || item != in.TaskID || generation != in.Generation || digest != preview.Digest {
		return Run{}, "", invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿代次与完整预览不一致")
	}
	run, e := scanRun(tx.QueryRow(ctx, "SELECT "+runColumns+" FROM runtime_runs WHERE id=$1", runID))
	if e != nil {
		return run, state, e
	}
	if e = validateSeriesTranslationRun(run); e != nil {
		return run, state, e
	}
	if !reflect.DeepEqual(run.SeriesTranslation, &preview) {
		return Run{}, "", invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原运行不能替换已受理的译稿输入")
	}
	return run, state, nil
}
func (r *Repository) checkSeriesTranslationSourceTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateSeriesTranslationRun(run); e != nil {
		return e
	}
	p := run.SeriesTranslation
	v, e := seriesInvocationTx(ctx, tx, p.Request.InvocationID)
	if e != nil {
		return e
	}
	if v.Scope != invocationIdentity(run.Scope) || v.Plan.MasterDigest != p.Request.MasterDigest || v.DependencyLock.SkillHash != p.SkillHash || v.Plan.Input.Goal != p.Goal || v.Plan.Input.SourceLanguage != p.SourceLanguage || v.DependencyLock.Skill.Instructions != p.Instructions || v.Stage != "adaptation" {
		return invocationError("SERIES_TRANSLATION_CONFLICT", "原制作来源与完整材料已经变化")
	}
	units := []domain.SeriesTextUnitV1{}
	for _, u := range v.Plan.TextUnits {
		units = append(units, u.Unit)
	}
	literals := []domain.SeriesLiteralProtectionV1{}
	for _, protection := range v.Workspace.Protections {
		if protection.Literal != nil {
			for _, key := range protection.VariantKeys {
				if key == p.Request.VariantKey {
					literals = append(literals, *protection.Literal)
					break
				}
			}
		}
	}
	var revision int64
	var specBytes []byte
	if e = tx.QueryRow(ctx, `SELECT revision,spec FROM series_adaptation_variants WHERE invocation_id=$1 AND variant_key=$2`, p.Request.InvocationID, p.Request.VariantKey).Scan(&revision, &specBytes); e != nil {
		return e
	}
	var spec domain.SeriesVariantSpecV1
	if json.Unmarshal(specBytes, &spec) != nil || revision != p.Request.ExpectedVariantRevision || spec.TextLanguage != p.TargetLanguage || !reflect.DeepEqual(units, p.Source) || !reflect.DeepEqual(literals, p.Protections) {
		return invocationError("SERIES_TRANSLATION_CONFLICT", "原译稿范围或本版内容已变化，未扩大读取")
	}
	var within, enabled bool
	if e = tx.QueryRow(ctx, `SELECT now()<created_at+make_interval(secs=>(plan->'input'->'budget'->>'wallTimeSeconds')::integer),EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id') FROM series_adaptation_invocations n WHERE invocation_id=$1`, p.Request.InvocationID).Scan(&within, &enabled); e != nil {
		return e
	}
	if !within || !enabled {
		return invocationError("SERIES_TRANSLATION_CONFLICT", "原制作时限或固定安装已变化")
	}
	// The shared attempt gate receives the original Repository verifiers in
	// its context. A profile-only helper must not erase them with nil fields.
	if r.SeriesAssetVerifier != nil || r.SeriesFontVerifier != nil {
		ctx = r.seriesSourceContext(ctx)
	}
	return data.VerifyFrozenSeriesMasterTx(ctx, tx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, v.Plan.Master)
}
func lockSeriesTranslation(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateSeriesTranslationRun(run); e != nil {
		return e
	}
	p, e := lockProduction(ctx, tx, run.ProductionDomain.InvocationID)
	if e != nil {
		return e
	}
	if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return e
	}
	if e = validateBranch(ctx, tx, run.Scope, true); e != nil {
		return e
	}
	original, state, e := originalSeriesTranslationTx(ctx, tx, p, seriesTranslationDispatch(*run.SeriesTranslation))
	if e != nil {
		return e
	}
	if p.Control != "" || (state != "queued" && state != "running") || !reflect.DeepEqual(original.SeriesTranslation, run.SeriesTranslation) {
		return invocationError("SERIES_TRANSLATION_CONFLICT", "原译稿仍有停止意图或未明结果，未派发")
	}
	return (&Repository{}).checkSeriesTranslationSourceTx(ctx, tx, run)
}
func (a *Activities) checkSeriesTranslationConfiguration(run Run) error {
	if e := validateSeriesTranslationRun(run); e != nil {
		return e
	}
	_, configuration, e := a.Gateway.DomainMethodConfiguration("text.generate")
	if e != nil {
		return e
	}
	if configuration != run.SeriesTranslation.ConfigurationID {
		return invocationError("SERIES_TRANSLATION_CONFIGURATION_CHANGED", "原文字服务配置已变化，请核对原任务")
	}
	return nil
}

type SeriesTranslationResultV1 struct {
	RunID          string                              `json:"runId"`
	RunRevision    int64                               `json:"runRevision"`
	RunState       State                               `json:"runState"`
	OriginalResult gateway.Result                      `json:"originalResult"`
	AssetID        string                              `json:"assetId"`
	SHA256         string                              `json:"sha256"`
	Bytes          int64                               `json:"bytes"`
	Proposal       *domain.SeriesTranslationProposalV1 `json:"proposal"`
}

func (a *Activities) finishSeriesTranslation(ctx context.Context, in ProductionDispatch, failed bool) (ProductionTick, error) {
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductionTick{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.Domain.InvocationID); e != nil {
		return ProductionTick{}, e
	}
	p, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return ProductionTick{}, e
	}
	out, e := a.settleSeriesTranslationTx(ctx, tx, p, in, failed)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) settleSeriesTranslationTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch, failed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	run, state, e := originalSeriesTranslationTx(ctx, tx, p, in)
	if e != nil {
		return out, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return out, nil
	}
	if p.Control != "cancel" {
		if e = projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
			return out, e
		}
		if e = validateBranch(ctx, tx, p.Scope, true); e != nil {
			return out, e
		}
	}
	unknown, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	if unknown && run.State == Running && !failed {
		return out, nil
	}
	next, reason := "unknown", "原译稿外部结果仍需核对，不会自动重做"
	result := SeriesTranslationResultV1{RunID: run.ID, RunRevision: run.Revision, RunState: run.State, OriginalResult: publicProviderResult(run.Result)}
	if !unknown && run.State != WaitingExternal && run.State != Interrupted {
		switch run.State {
		case Succeeded:
			var status string
			var raw []byte
			if e = tx.QueryRow(ctx, `SELECT status,result FROM runtime_attempts WHERE run_id=$1 AND step=1 AND operation_id=$2`, run.ID, run.ID+"-step-0001").Scan(&status, &raw); e != nil {
				return out, e
			}
			var receipt gateway.Result
			if json.Unmarshal(raw, &receipt) != nil || status != "succeeded" || !reflect.DeepEqual(publicProviderResult(receipt), run.Result) {
				return out, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿成功状态与实际请求回执不一致")
			}
			next = "delivered"
			if p.Control == "cancel" {
				reason = "制作已结束，原文字结果和已保存原件保留；未继续采用"
				break
			}
			if len(receipt.ArtifactRefs) != 1 || !strings.HasPrefix(receipt.ArtifactRefs[0], "take:") || receipt.Text == "" {
				return out, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿没有唯一实际文字原件")
			}
			// The original worker sink saves a new, unselected candidate through
			// asset.import when no output object was supplied. Bind that exact
			// operation and its actual Take/Asset; never follow an adopted head.
			operation := run.ID + "-step-0001-output-0"
			commandID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+p.Scope.WorkspaceID+":"+p.Scope.ProjectID+":"+operation)).String()
			expectedTake := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":take")).String()
			expectedEntity := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":entity")).String()
			result.AssetID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":asset")).String()
			if receipt.ArtifactRefs[0] != "take:"+expectedTake {
				return out, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿候选不是原操作保存的原件")
			}
			var hash, mime string
			var size int64
			if e = tx.QueryRow(ctx, `SELECT a.sha256,a.size,a.mime_type FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.asset_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id AND t.provenance->>'runId'=$7 AND t.provenance->>'operationId'=$8 AND t.provenance->>'branchId'=$6::text FOR SHARE OF t,a`, expectedTake, expectedEntity, result.AssetID, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID, run.ID, operation).Scan(&hash, &size, &mime); e != nil {
				return out, e
			}
			if !strings.HasPrefix(mime, "text/") {
				return out, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿原件不是文字文件")
			}
			if a.LoadAsset == nil {
				return out, invocationError("SERIES_TRANSLATION_UNAVAILABLE", "实际文字原件读取尚未配置")
			}
			actual, err := a.LoadAsset(ctx, run.Scope, result.AssetID)
			if err != nil {
				return out, err
			}
			if string(actual) != receipt.Text || imageHash(actual) != hash || int64(len(actual)) != size {
				return out, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿文件与实际返回字节不一致")
			}
			result.SHA256 = hash
			result.Bytes = size
			preview := run.SeriesTranslation
			proposal, err := domain.CompileSeriesTranslationProposalV1(preview.Request.OperationID, preview.Request.VariantKey, preview.Request.MasterDigest, preview.Source, preview.Protections, actual)
			if err != nil {
				reason = "原文字请求已完成，但输出未通过完整映射或内容保护检查：" + err.Error()
			} else {
				result.Proposal = &proposal
				reason = "完整译稿候选已保存，逐组语义核对仍需人工确认"
			}
		case Failed:
			next, reason = "failed", run.Reason
		case Cancelled:
			next, reason = "cancelled", run.Reason
		default:
			if !failed {
				return out, nil
			}
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state=$2,reason=$3,result=$4,updated_at=now() WHERE operation_id=$1`, in.Domain.OperationID, next, reason, marshal(result)); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, nil
}

type SeriesTranslationGenerationV1 struct {
	OperationID string                     `json:"operationId"`
	VariantKey  string                     `json:"variantKey"`
	ItemID      string                     `json:"itemId"`
	Generation  int                        `json:"generation"`
	RunID       string                     `json:"runId"`
	RunState    State                      `json:"runState"`
	State       string                     `json:"state"`
	Reason      string                     `json:"reason"`
	Preview     SeriesTranslationPreviewV1 `json:"preview"`
	Result      *SeriesTranslationResultV1 `json:"result"`
	CreatedAt   time.Time                  `json:"createdAt"`
}

func seriesTranslationGenerationsTx(ctx context.Context, tx pgx.Tx, p seriesInvocationRecord) ([]SeriesTranslationGenerationV1, error) {
	rows, e := tx.Query(ctx, `SELECT g.operation_id::text,g.variant_key::text,g.item_id::text,g.generation,g.run_id,r.state,g.state,g.reason,g.pin,g.result,g.created_at FROM series_adaptation_generations g JOIN runtime_runs r ON r.id=g.run_id WHERE g.invocation_id=$1 AND g.kind='translation' ORDER BY g.created_at,g.operation_id`, p.Plan.InvocationID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []SeriesTranslationGenerationV1{}
	for rows.Next() {
		var v SeriesTranslationGenerationV1
		var raw, result []byte
		if e = rows.Scan(&v.OperationID, &v.VariantKey, &v.ItemID, &v.Generation, &v.RunID, &v.RunState, &v.State, &v.Reason, &raw, &result, &v.CreatedAt); e != nil {
			return nil, e
		}
		v.CreatedAt = v.CreatedAt.UTC()
		if json.Unmarshal(raw, &v.Preview) != nil || validateSeriesTranslationPreview(v.Preview) != nil || v.Preview.Scope != p.Scope || v.Preview.Request.InvocationID != p.Plan.InvocationID || v.Preview.Request.OperationID != v.OperationID || v.Preview.Request.VariantKey != v.VariantKey || v.Preview.Request.Generation != v.Generation || seriesTranslationRun(v.Preview).ID != v.RunID || seriesTranslationRun(v.Preview).ProductionDomain.ItemID != v.ItemID {
			return nil, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿代次记录无法核验")
		}
		if len(result) > 0 && string(result) != "null" {
			if json.Unmarshal(result, &v.Result) != nil || v.Result == nil || v.Result.RunID != v.RunID || v.Result.RunRevision < 1 {
				return nil, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿实际结果无法核验")
			}
		}
		if v.Result != nil && v.Result.Proposal != nil {
			q := v.Result.Proposal
			if v.State != "delivered" || v.RunState != Succeeded || q.OperationID != v.OperationID || q.VariantKey != v.VariantKey || q.MasterDigest != v.Preview.Request.MasterDigest || q.OutputSHA256 != v.Result.SHA256 || !domain.ValidProjectRecipeID(v.Result.AssetID) || v.Result.Bytes <= 0 {
				return nil, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿候选不属于此已完成任务")
			}
			actual, e := domain.CompileSeriesTranslationProposalV1(v.OperationID, v.VariantKey, q.MasterDigest, v.Preview.Source, v.Preview.Protections, []byte(v.Result.OriginalResult.Text))
			if e != nil || !reflect.DeepEqual(actual, *q) {
				return nil, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿候选映射已变化")
			}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
