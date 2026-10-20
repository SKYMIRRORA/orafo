package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Process-internal capability. The persisted original generation/Run/Attempt
// is always re-read under parent -> project/member -> command locks. Neither a
// browser payload nor a provenance label grants this bounded publication path.
type NarrationAudioPublicationV1 struct {
	InvocationID string                    `json:"invocationId"`
	OperationID  string                    `json:"operationId"`
	RunID        string                    `json:"runId"`
	Plan         domain.NarrationMixPlanV1 `json:"plan"`
	Report       json.RawMessage           `json:"report"`
	SHA256       string                    `json:"sha256"`
	Size         int64                     `json:"size"`
}
type narrationAudioPublicationKey struct{}

func WithNarrationAudioPublication(ctx context.Context, p NarrationAudioPublicationV1) context.Context {
	var copy NarrationAudioPublicationV1
	_ = json.Unmarshal(marshalJSON(p), &copy)
	return context.WithValue(ctx, narrationAudioPublicationKey{}, copy)
}
func NarrationAudioPublicationFromContext(ctx context.Context) (NarrationAudioPublicationV1, bool) {
	p, ok := ctx.Value(narrationAudioPublicationKey{}).(NarrationAudioPublicationV1)
	return p, ok
}
func ValidateNarrationAudioPublicationV1(p NarrationAudioPublicationV1) error {
	bad := func() error {
		return domain.E("narration_audio_publication_invalid", "原混音身份、固定计划与完整实际测量报告不一致")
	}
	for _, id := range []string{p.InvocationID, p.OperationID, p.RunID} {
		if !domain.ValidProjectRecipeID(id) {
			return bad()
		}
	}
	v := p.Plan
	v.Digest = ""
	if p.Plan.InvocationID != p.InvocationID || p.Plan.Kind != "narration-method-local-audio-projection" || p.Plan.SchemaVersion != 1 || p.Plan.InvocationRevision < 1 || p.Plan.Choices.Validate() != nil || domain.ScriptHash(string(marshalJSON(v))) != p.Plan.Digest {
		return bad()
	}
	return ValidateAudioDeliveryReportV1(p.Plan.Render, p.Report, p.SHA256, p.Size)
}
func narrationAudioPublicationBridge(ctx context.Context) (domainCommandBridge, error) {
	p, ok := NarrationAudioPublicationFromContext(ctx)
	if !ok {
		return nil, nil
	}
	if e := ValidateNarrationAudioPublicationV1(p); e != nil {
		return nil, e
	}
	return &narrationAudioBridge{proof: p}, nil
}

type narrationAudioBridge struct{ proof NarrationAudioPublicationV1 }

func (b *narrationAudioBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	// Resolve the parent from the actual original operation before acquiring its
	// lock. Caller-supplied parent IDs cannot lock or publish another operation.
	var parent, workspace, project, branch, actor string
	e := tx.QueryRow(ctx, `SELECT g.invocation_id,n.workspace_id::text,n.project_id::text,n.branch_id::text,n.actor_id::text FROM narration_method_generations g JOIN narration_method_invocations n ON n.invocation_id=g.invocation_id WHERE g.operation_id=$1 AND g.run_id=$2 AND g.kind='mix'`, b.proof.OperationID, b.proof.RunID).Scan(&parent, &workspace, &project, &branch, &actor)
	if e != nil {
		return e
	}
	if parent != b.proof.InvocationID || workspace != p.WorkspaceID || actor != p.UserID || project != c.ProjectID || branch != c.BranchID {
		return domain.E("forbidden", "原混音不属于本次身份")
	}
	return lockNarrationStep(ctx, tx, parent)
}
func (b *narrationAudioBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	proof := b.proof
	bad := func() error {
		return domain.E("narration_audio_publication_invalid", "原混音运行、额度或固定来源已失效，未发布候选")
	}
	if c.Type != "asset.import" || c.CorrelationID != proof.RunID+"-step-0001-output-0" {
		return bad()
	}
	var pin, runSpec []byte
	var active, enabled, within bool
	var state, runState, control, parentControl, attemptStatus string
	e := tx.QueryRow(ctx, `SELECT g.pin,g.state,r.data,r.state,r.control,p.control,a.status,
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),
 now()<n.created_at+make_interval(secs=>(n.plan->'budget'->>'maxDurationSeconds')::integer),
 EXISTS(SELECT 1 FROM runtime_budget q WHERE q.operation_id=a.operation_id AND q.status='reserved')
 FROM narration_method_generations g JOIN narration_method_invocations n ON n.invocation_id=g.invocation_id JOIN production_plans p ON p.id=n.invocation_id JOIN runtime_runs r ON r.id=g.run_id::text JOIN runtime_attempts a ON a.run_id=r.id AND a.operation_id=r.id||'-step-0001' WHERE g.operation_id=$1 AND g.invocation_id=$2 AND g.run_id=$3 AND g.kind='mix'`, proof.OperationID, proof.InvocationID, proof.RunID).Scan(&pin, &state, &runSpec, &runState, &control, &parentControl, &attemptStatus, &enabled, &within, &active)
	if e != nil {
		return e
	}
	var selected struct {
		Source struct {
			OutputEntityID string                     `json:"outputEntityId"`
			Mix            *domain.NarrationMixPlanV1 `json:"mix"`
		} `json:"source"`
		Request struct {
			Kind string `json:"kind"`
		} `json:"request"`
	}
	var stored struct {
		NarrationSound json.RawMessage `json:"narrationMethodSound"`
	}
	if json.Unmarshal(pin, &selected) != nil || json.Unmarshal(runSpec, &stored) != nil || selected.Request.Kind != "mix" || selected.Source.Mix == nil || !sameTextRevisionJSON(pin, stored.NarrationSound) || !sameTextRevisionJSON(marshalJSON(selected.Source.Mix), marshalJSON(proof.Plan)) || state != "running" || runState != "running" || control != "" || parentControl != "" || attemptStatus != "dispatching" || !active || !enabled || !within {
		return bad()
	}
	var payload struct {
		Asset  domain.Row      `json:"asset"`
		Take   domain.Row      `json:"take"`
		Entity json.RawMessage `json:"entity"`
	}
	if json.Unmarshal(c.Payload, &payload) != nil || payload.Entity != nil || domain.String(payload.Take, "entity_id") != selected.Source.OutputEntityID || domain.String(payload.Asset, "sha256") != proof.SHA256 || int64(domain.Number(payload.Asset, "size")) != proof.Size || domain.String(payload.Asset, "mime_type") != "audio/wav" || int64(domain.Number(payload.Asset, "duration_ms")) != proof.Plan.Render.Output.ProgramDurationTick {
		return bad()
	}
	for _, s := range proof.Plan.Choices.Layers {
		var exact bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes t JOIN assets a ON a.id=t.asset_id AND a.project_id=t.project_id AND a.workspace_id=t.workspace_id WHERE t.id=$1 AND t.entity_id=$2 AND t.asset_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 AND a.sha256=$7 AND a.size=$8)`, s.Source.TakeID, s.Source.EntityID, s.Source.AssetID, p.WorkspaceID, c.ProjectID, c.BranchID, s.Source.SHA256, s.Source.Size).Scan(&exact)
		if e != nil {
			return e
		}
		if !exact {
			return bad()
		}
	}
	return nil
}
func (b *narrationAudioBridge) prepare(*commandTx)             {}
func (b *narrationAudioBridge) verifyChanges(*commandTx) error { return nil }
func (b *narrationAudioBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	var payload struct {
		Asset domain.Row `json:"asset"`
		Take  domain.Row `json:"take"`
	}
	if e := json.Unmarshal(c.Payload, &payload); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO narration_method_audio_publications(operation_id,invocation_id,run_id,asset_id,take_id,command_id,proof) VALUES($1,$2,$3,$4,$5,$6,$7)`, b.proof.OperationID, b.proof.InvocationID, b.proof.RunID, domain.String(payload.Asset, "id"), domain.String(payload.Take, "id"), c.CommandID, marshalJSON(b.proof))
	return e
}
func (s *Store) NarrationAudioPublication(ctx context.Context, p Principal, proof NarrationAudioPublicationV1, assetID, takeID string) error {
	if e := s.CheckProject(ctx, p, proof.Plan.Render.Scope.ProjectID); e != nil {
		return e
	}
	var exact bool
	e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM narration_method_audio_publications a JOIN narration_method_invocations n ON n.invocation_id=a.invocation_id WHERE a.operation_id=$1 AND a.invocation_id=$2 AND a.run_id=$3 AND a.asset_id=$4 AND a.take_id=$5 AND n.workspace_id=$6 AND n.actor_id=$7 AND a.proof=$8::jsonb)`, proof.OperationID, proof.InvocationID, proof.RunID, assetID, takeID, p.WorkspaceID, p.UserID, marshalJSON(proof)).Scan(&exact)
	if e != nil {
		return e
	}
	if !exact {
		return domain.E("narration_audio_publication_invalid", "实际产物没有原混音的完整发布证明")
	}
	return nil
}
