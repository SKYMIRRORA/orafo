package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"image"
	"orafo/internal/domain"
	"orafo/internal/media"
	"strings"
	"time"
)

type StoryMethodCandidateRequestV1 = domain.StoryMethodCandidateRequestV1
type StoryMethodCandidateCheckV1 = domain.StoryMethodCandidateCheckV1
type AcceptStoryMethodCandidateV1 struct {
	Request               StoryMethodCandidateRequestV1 `json:"request"`
	ExpectedCheckerDigest string                        `json:"expectedCheckerDigest"`
	Reason                string                        `json:"reason"`
}
type StoryMethodCandidateReceiptV1 struct {
	SchemaVersion    int                           `json:"schemaVersion"`
	Kind             string                        `json:"kind"`
	ActionType       string                        `json:"actionType"`
	State            string                        `json:"state"`
	Scope            SkillInvocationScopeV1        `json:"scope"`
	InvocationID     string                        `json:"invocationId"`
	MessageID        string                        `json:"messageId"`
	Request          *AcceptStoryMethodCandidateV1 `json:"request"`
	CanonicalRequest string                        `json:"canonicalRequest"`
	RequestHash      string                        `json:"requestHash"`
	Checker          *StoryMethodCandidateCheckV1  `json:"checker"`
	ResultID         string                        `json:"resultId"`
	RecordedAt       *time.Time                    `json:"recordedAt"`
}

func (s *Service) storyMethodCandidateTx(ctx context.Context, tx pgx.Tx, scope Scope, in StoryMethodCandidateRequestV1) (StoryMethodCandidateCheckV1, Run, error) {
	out := StoryMethodCandidateCheckV1{SchemaVersion: 1, Kind: "story-method-candidate-check", Scope: domain.StoryMethodSourceScopeV1(invocationIdentity(scope)), Request: in, Checks: []string{}}
	var run Run
	if e := in.Action.Validate(); e != nil {
		return out, run, e
	}
	if !domain.ValidProjectRecipeID(in.RunID) || !domain.ValidProjectRecipeID(in.TakeID) || in.Action.BranchID != scope.BranchID {
		return out, run, invocationError("STORY_METHOD_REVIEW_INVALID", "请选择原阶段的一份实际候选")
	}
	var actor, ws, project, branch, state, itemState, digest string
	var iv, gv, tv int64
	var generation int
	var runID *string
	e := tx.QueryRow(ctx, `SELECT p.actor_id::text,p.workspace_id::text,p.project_id::text,p.branch_id::text,i.revision,g.revision,t.revision,t.generation,t.run_id,g.state,t.state,s.snapshot_digest FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_items t ON t.group_id=g.id JOIN story_method_source_lineage s ON s.id=i.source_head_id WHERE i.invocation_id=$1 AND g.id=$2 AND t.id=$3`, in.Action.InvocationID, in.Action.GroupID, in.Action.ItemID).Scan(&actor, &ws, &project, &branch, &iv, &gv, &tv, &generation, &runID, &state, &itemState, &digest)
	if e != nil {
		return out, run, e
	}
	if actor != scope.ActorID || ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID {
		return out, run, pgx.ErrNoRows
	}
	a := in.Action
	if e := storyMethodOpenTx(ctx, tx, a.InvocationID); e != nil {
		return out, run, e
	}
	if iv != a.ExpectedInvocationRevision || gv != a.ExpectedGroupRevision || tv != a.ExpectedItemRevision || generation != a.Generation || runID == nil || *runID != in.RunID || digest != a.SourceDigest || state == "accepted" || itemState != "waiting_review" {
		return out, run, invocationError("STORY_METHOD_REVIEW_CONFLICT", "原阶段、候选或来源已变化，未代替作者接收")
	}
	run, e = scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, in.RunID))
	if e != nil {
		return out, run, e
	}
	if run.State != Succeeded || len(run.Result.ArtifactRefs) != 1 || run.Result.ArtifactRefs[0] != "take:"+in.TakeID || run.ProductionDomain == nil || run.ProductionDomain.InvocationID != a.InvocationID || run.ProductionDomain.ItemID != a.ItemID || run.ProductionDomain.Generation != a.Generation {
		return out, run, invocationError("STORY_METHOD_REVIEW_CONFLICT", "原运行尚未完成或候选不属于这次输出")
	}
	if run.StoryMethodSound != nil {
		e = validateStoryMethodSoundRun(run)
	} else {
		e = validateStoryMethodMediaRun(run)
	}
	if e != nil {
		return out, run, e
	}
	out.Role = "shot"
	if run.StoryMethodSound != nil {
		out.Role = run.StoryMethodSound.Request.Kind
	} else if run.StoryMethodMedia.Source.Stage == "direction" {
		out.Role = "direction"
	} else {
		var visual string
		if e = tx.QueryRow(ctx, `SELECT input->>'visual' FROM story_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&visual); e != nil {
			return out, run, e
		}
		if visual == "video" && run.Modality == "image" {
			out.Role = "first-frame"
		}
	}
	unresolved, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, run, e
	}
	if unresolved {
		return out, run, invocationError("STORY_METHOD_REVIEW_CONFLICT", "原外部结果仍需核对，不能接收")
	}
	if run.StoryMethodSound != nil {
		e = s.Repo.checkStoryMethodSoundTx(ctx, tx, run)
	} else {
		e = s.Repo.checkStoryMethodMediaTx(ctx, tx, run)
	}
	if e != nil {
		return out, run, e
	}
	var provenance []byte
	e = tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.mime_type,a.size,a.width,a.height,a.duration_ms,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.entity_id::text=$5 FOR SHARE OF t,a`, in.TakeID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, run.Scope.ObjectIDs[0]).Scan(&out.AssetID, &out.SHA256, &out.MIME, &out.Size, &out.Width, &out.Height, &out.DurationMS, &provenance)
	if e != nil {
		return out, run, e
	}
	var source struct {
		StoryMethod struct {
			RunID       string `json:"runId"`
			InputDigest string `json:"inputDigest"`
		} `json:"storyMethod"`
	}
	inputDigest := ""
	if run.StoryMethodSound != nil {
		inputDigest = run.StoryMethodSound.Digest
	} else {
		inputDigest = run.StoryMethodMedia.Digest
	}
	if json.Unmarshal(provenance, &source) != nil || source.StoryMethod.RunID != run.ID || source.StoryMethod.InputDigest != inputDigest {
		return out, run, invocationError("STORY_METHOD_REVIEW_CONFLICT", "候选缺少原阶段的实际生成来源")
	}
	out.InputDigest = inputDigest
	return out, run, nil
}
func (s *Service) CheckStoryMethodCandidate(ctx context.Context, scope Scope, in StoryMethodCandidateRequestV1) (StoryMethodCandidateCheckV1, error) {
	var out StoryMethodCandidateCheckV1
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	out, run, e := s.storyMethodCandidateTx(ctx, tx, scope, in)
	if e != nil {
		return out, e
	}
	if e = tx.Rollback(ctx); e != nil {
		return out, e
	}
	if s.loadAsset == nil || out.Size < 1 || out.Size > 256<<20 {
		return out, invocationError("STORY_METHOD_MEDIA_UNAVAILABLE", "候选实际字节暂不可完整核验")
	}
	raw, e := s.loadAsset(ctx, scope, out.AssetID)
	if e != nil {
		return out, e
	}
	if int64(len(raw)) != out.Size || imageHash(raw) != out.SHA256 {
		return out, invocationError("STORY_METHOD_OUTPUT_BYTES_CONFLICT", "实际候选与登记字节摘要不一致")
	}
	out.Checks = append(out.Checks, "exact_original_run_single_candidate", "actual_asset_bytes_sha256")
	if run.Modality == "image" {
		cfg, format, e := image.DecodeConfig(bytes.NewReader(raw))
		if e != nil || cfg.Width != out.Width || cfg.Height != out.Height || "image/"+format != out.MIME {
			return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "候选图像格式或尺寸不一致")
		}
		var width, height int
		if _, e = fmt.Sscanf(run.Size, "%dx%d", &width, &height); e != nil || width != out.Width || height != out.Height {
			return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "候选实际尺寸不符合本次明确制作尺寸")
		}
		decoded, _, e := image.Decode(bytes.NewReader(raw))
		if e != nil || decoded.Bounds().Dx() != out.Width || decoded.Bounds().Dy() != out.Height {
			return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "候选图像无法完整解码")
		}
		out.Checks = append(out.Checks, "actual_image_full_decode", "requested_dimensions_exact")
	} else if run.Modality == "video" && run.Video != nil && media.MethodVideoMIME(out.MIME) {
		if _, e := media.CheckMethodVideoBytes(ctx, raw, out.Width, out.Height, out.DurationMS, run.Video.DurationSeconds); e != nil {
			return out, e
		}
		out.Checks = append(out.Checks, "actual_video_all_frames_decode", "included_audio_full_decode", "requested_duration_within_one_frame")
	} else if run.StoryMethodSound != nil && strings.HasPrefix(out.MIME, "audio/") {
		if _, e := media.CheckMethodAudioBytes(ctx, raw, out.DurationMS); e != nil {
			return out, e
		}
		out.Checks = append(out.Checks, "actual_audio_all_pcm_decode", "registered_duration_matches_decoded_samples")
	} else {
		return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "原媒体类型无法核对")
	}
	out.Ready = true
	out.Digest = textRevisionHash(out)
	return out, nil
}
func storyMethodCandidateCanonical(scope Scope, in AcceptStoryMethodCandidateV1) (string, string) {
	raw := marshal(struct {
		Scope   SkillInvocationScopeV1       `json:"scope"`
		Request AcceptStoryMethodCandidateV1 `json:"request"`
	}{invocationIdentity(scope), in})
	return string(raw), imageHash(raw)
}
func readStoryMethodCandidateReceipt(ctx context.Context, tx pgx.Tx, scope Scope, parent, message string) (StoryMethodCandidateReceiptV1, error) {
	var out StoryMethodCandidateReceiptV1
	var raw []byte
	var canonical, hash, state, invocation, actor string
	e := tx.QueryRow(ctx, `SELECT invocation_id,actor_id::text,canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, message).Scan(&invocation, &actor, &canonical, &hash, &state, &raw)
	if e != nil {
		return out, e
	}
	if actor != scope.ActorID || invocation != parent {
		return out, pgx.ErrNoRows
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "accept-candidate" || out.State != "applied" || state != "applied" || out.Scope != invocationIdentity(scope) || out.Request == nil || out.Checker == nil || out.RecordedAt == nil || out.MessageID != message || out.InvocationID != parent || out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原候选接收记录无法核对")
	}
	c, h := storyMethodCandidateCanonical(scope, *out.Request)
	if c != canonical || h != hash || out.Request.ExpectedCheckerDigest != out.Checker.Digest || out.ResultID != domain.StoryMethodDerivedID(message, "result", "candidate") {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原候选接收证明不完整")
	}
	return out, nil
}
func (s *Service) AcceptStoryMethodCandidate(ctx context.Context, scope Scope, in AcceptStoryMethodCandidateV1) (StoryMethodCandidateReceiptV1, error) {
	var out StoryMethodCandidateReceiptV1
	a := in.Request.Action
	if e := a.Validate(); e != nil {
		return out, e
	}
	if strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 8000 || !domain.ValidSHA256(in.ExpectedCheckerDigest) {
		return out, invocationError("STORY_METHOD_REVIEW_INVALID", "请说明对这一份候选的核对结论")
	}
	// GET or same-ID retry can recover the original acceptance without replaying
	// adoption, changing revisions, or re-decoding an already accepted result.
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	prior, e := readStoryMethodCandidateReceipt(ctx, tx, scope, a.InvocationID, a.MessageID)
	if e == nil {
		c, _ := storyMethodCandidateCanonical(scope, in)
		if c != prior.CanonicalRequest {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "此核对身份已绑定其他结论")
		}
		return prior, nil
	}
	if e != pgx.ErrNoRows {
		return out, e
	}
	if e = tx.Rollback(ctx); e != nil {
		return out, e
	}
	check, e := s.CheckStoryMethodCandidate(ctx, scope, in.Request)
	if e != nil {
		return out, e
	}
	if check.Digest != in.ExpectedCheckerDigest {
		return out, invocationError("STORY_METHOD_REVIEW_CONFLICT", "刚核对的候选已变化")
	}
	tx, e = s.Repo.Pool.Begin(ctx)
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
	canonical, hash := storyMethodCandidateCanonical(scope, in)
	prior, e = readStoryMethodCandidateReceipt(ctx, tx, scope, a.InvocationID, a.MessageID)
	if e == nil {
		if prior.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "此核对身份已绑定其他结论")
		}
		return prior, nil
	}
	if e != pgx.ErrNoRows {
		return out, e
	}
	current, run, e := s.storyMethodCandidateTx(ctx, tx, scope, in.Request)
	if e != nil {
		return out, e
	}
	current.Ready = true
	current.Checks = check.Checks
	current.Digest = textRevisionHash(current)
	if current.Digest != check.Digest {
		return out, invocationError("STORY_METHOD_REVIEW_CONFLICT", "核对后候选或范围已变化")
	}
	result := domain.StoryMethodDerivedID(a.MessageID, "result", "candidate")
	at := time.Now().UTC()
	out = StoryMethodCandidateReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "accept-candidate", State: "applied", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Checker: &check, ResultID: result, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,applied_at) VALUES($1,$2,$3,$4,$5,'applied',$6,$7)`, a.MessageID, a.InvocationID, scope.ActorID, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_results(id,invocation_id,group_id,item_id,generation,action_id,actor_id,checker_digest,proof,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, result, a.InvocationID, a.GroupID, a.ItemID, a.Generation, a.MessageID, scope.ActorID, check.Digest, marshal(check), in.Reason); e != nil {
		return out, e
	}
	state := "accepted"
	var selected any = result
	if check.Role == "first-frame" || check.Role == "speech-segment" || check.Role == "speech-assembly" {
		state = "waiting_input"
		selected = nil
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state=$4,selected_result_id=$2,revision=revision+1,reason=$3 WHERE id=$1`, a.ItemID, selected, in.Reason, state); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_operations SET state='succeeded' WHERE id=$1 AND state='waiting_review'`, run.ProductionDomain.OperationID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_item_generations SET result_ids=result_ids||$3::jsonb WHERE item_id=$1 AND generation=$2`, a.ItemID, a.Generation, marshal([]string{result})); e != nil {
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
func (r *Repository) StoryMethodCandidateReceipt(ctx context.Context, scope Scope, parent, message string) (StoryMethodCandidateReceiptV1, error) {
	var out StoryMethodCandidateReceiptV1
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	return readStoryMethodCandidateReceipt(ctx, tx, scope, parent, message)
}
