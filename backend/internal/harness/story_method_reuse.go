package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

func scanStoryMethodReuse(row pgx.Row) (domain.StoryMethodReuseReceiptV1, error) {
	var out domain.StoryMethodReuseReceiptV1
	var raw []byte
	var canonical, hash, state string
	if e := row.Scan(&raw, &canonical, &hash, &state); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.CanonicalRequest != canonical || out.RequestHash != hash || state != out.State {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原样片复用记录不可核对")
	}
	return out, data.ValidateStoryMethodReuseReceipt(out)
}
func (s *Service) ReuseStoryMethodSample(ctx context.Context, scope Scope, in domain.StoryMethodReuseRequestV1) (domain.StoryMethodReuseReceiptV1, error) {
	var out domain.StoryMethodReuseReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	a := in.Action
	if a.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	identity := domain.StoryMethodSourceScopeV1(invocationIdentity(scope))
	canonical, hash := domain.StoryMethodReuseCanonical(identity, in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	prior, e := scanStoryMethodReuse(tx.QueryRow(ctx, `SELECT receipt,canonical_request,request_hash,state FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if prior.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原身份已绑定另一份复用操作")
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	source, stage, e := storyGroupSourceTx(ctx, tx, scope, StoryMethodGroupActionV1{SchemaVersion: 1, InvocationID: a.InvocationID, MessageID: a.MessageID, BranchID: a.BranchID, GroupID: a.GroupID, ExpectedInvocationRevision: a.ExpectedInvocationRevision, ExpectedGroupRevision: a.ExpectedGroupRevision, SourceDigest: a.SourceDigest})
	if e != nil {
		return out, e
	}
	if stage != "coverage" {
		return out, invocationError("STORY_METHOD_GROUP_INVALID", "只有逐镜阶段可以明确复用已确认样片")
	}
	var target, state string
	var revision int64
	var generation int
	var run *string
	e = tx.QueryRow(ctx, `SELECT entity_id::text,state,revision,generation,run_id FROM story_method_items WHERE id=$1 AND group_id=$2 AND invocation_id=$3`, a.ItemID, a.GroupID, a.InvocationID).Scan(&target, &state, &revision, &generation, &run)
	if e != nil {
		return out, e
	}
	if state != "waiting_input" || revision != a.ExpectedItemRevision || generation != a.Generation || run != nil {
		return out, invocationError("STORY_METHOD_GROUP_CONFLICT", "本镜已存在原操作，不能以样片复用覆盖")
	}
	found := false
	for _, shot := range source.OrderedShots {
		if shot.Entity.ID == target {
			found = true
		}
	}
	if !found {
		return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "原样片不属于当前真实镜头")
	}
	var raw []byte
	var pin string
	e = tx.QueryRow(ctx, `SELECT r.proof,r.checker_digest FROM story_method_results r JOIN story_method_items i ON i.id=r.item_id AND i.selected_result_id=r.id JOIN story_method_groups g ON g.id=r.group_id WHERE r.id=$1 AND r.invocation_id=$2 AND g.stage_key='sample' AND g.state='accepted' AND g.accepted_result_id IS NOT NULL AND i.state='accepted' AND i.entity_id=$3`, in.ResultID, a.InvocationID, target).Scan(&raw, &pin)
	if e != nil {
		return out, e
	}
	var proof domain.StoryMethodCandidateCheckV1
	if json.Unmarshal(raw, &proof) != nil || proof.Role != "shot" || proof.Digest != pin {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原样片不是已核对的完整镜头")
	}
	if e = data.StoryMethodCandidateOwnerTx(ctx, tx, identity, a.InvocationID, proof.Request.Action.GroupID, proof.Request.Action.ItemID, proof.Request.Action.Generation, in.ResultID, proof); e != nil {
		return out, e
	}
	if e = data.StoryMethodMediaLineageTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, proof.Request.Action.SourceDigest, a.SourceDigest); e != nil {
		return out, e
	}
	var matches bool
	e = tx.QueryRow(ctx, `SELECT t.selected AND a.id=$6 AND a.sha256=$7 AND a.size=$8 AND a.width=$9 AND a.height=$10 AND a.duration_ms=$11 AND a.mime_type=$12 FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 FOR SHARE OF t,a`, proof.Request.TakeID, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID, proof.AssetID, proof.SHA256, proof.Size, proof.Width, proof.Height, proof.DurationMS, proof.MIME).Scan(&matches)
	if e != nil {
		return out, e
	}
	if !matches {
		return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "原样片选择或实际文件已变化")
	}
	at := time.Now().UTC()
	out = domain.StoryMethodReuseReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "reuse-sample", State: "applied", Scope: identity, InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Original: &proof, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,applied_at) VALUES($1,$2,$3,$4,$5,'applied',$6,$7)`, a.MessageID, a.InvocationID, scope.ActorID, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_result_reuses(item_id,generation,result_id,action_id) VALUES($1,$2,$3,$4)`, a.ItemID, a.Generation, in.ResultID, a.MessageID); e != nil {
		return out, e
	}
	var reuseRun any = proof.Request.RunID
	if proof.ImportedFrom != nil {
		reuseRun = nil // A different plan's Run remains only immutable lineage.
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='accepted',selected_result_id=$2,run_id=$3,revision=revision+1,reason=$4 WHERE id=$1`, a.ItemID, in.ResultID, reuseRun, in.Reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_item_generations SET result_ids=result_ids||$3::jsonb WHERE item_id=$1 AND generation=$2`, a.ItemID, a.Generation, marshal([]string{in.ResultID})); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET state='waiting_review',revision=revision+1 WHERE id=$1`, a.GroupID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) StoryMethodReuseReceipt(ctx context.Context, scope Scope, parent, message string) (domain.StoryMethodReuseReceiptV1, error) {
	out := domain.StoryMethodReuseReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "reuse-sample", State: "not_found", Scope: domain.StoryMethodSourceScopeV1(invocationIdentity(scope)), InvocationID: parent, MessageID: message}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(message) {
		return out, pgx.ErrNoRows
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	saved, e := scanStoryMethodReuse(tx.QueryRow(ctx, `SELECT receipt,canonical_request,request_hash,state FROM story_method_actions WHERE message_id=$1 AND invocation_id=$2 AND actor_id=$3`, message, parent, scope.ActorID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if saved.Scope != out.Scope || saved.InvocationID != parent || saved.MessageID != message {
		return out, pgx.ErrNoRows
	}
	return saved, nil
}
