package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

func (s *Service) PreviewNarrationSound(ctx context.Context, scope Scope, in NarrationSoundRequestV1) (NarrationSoundPreviewV1, error) {
	var out NarrationSoundPreviewV1
	if e := in.validate(scope); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = narrationMethodLock(ctx, tx, in.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if e = checkProjectProduction(ctx, tx, scope); e != nil {
		return out, e
	}
	source, e := s.Repo.narrationSoundSourceTx(ctx, tx, scope, in, true)
	if e != nil {
		return out, e
	}
	if e = narrationSoundCapacityTx(ctx, tx, in, false); e != nil {
		return out, e
	}
	run, e := s.prepareNarrationSound(ctx, scope, in, source)
	if e != nil {
		return out, e
	}
	return narrationSoundPreview(run), nil
}
func narrationSoundCanonical(scope SkillInvocationScopeV1, in CreateNarrationSoundV1) (string, string) {
	b := marshal(struct {
		Scope   SkillInvocationScopeV1 `json:"scope"`
		Request CreateNarrationSoundV1 `json:"request"`
	}{scope, in})
	return string(b), imageHash(b)
}
func scanNarrationSound(row rowScanner) (NarrationSoundReceiptV1, error) {
	var out NarrationSoundReceiptV1
	var id, parent, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	bad := func() (NarrationSoundReceiptV1, error) {
		return NarrationSoundReceiptV1{}, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原声音受理记录无法完整核对")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "narration-sound-receipt" || out.Request == nil || kind != "sound-create" || out.Request.Request.validate(invocationScope(out.Scope)) != nil || !domain.ValidSHA256(out.Request.ExpectedPreviewDigest) || out.Request.Request.InvocationID != parent || out.Request.Request.MessageID != id || out.InvocationID != parent || out.MessageID != id || out.State != state || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.CanonicalRequest != canonical || out.RequestHash != hash || out.Message == "" {
		return bad()
	}
	c, h := narrationSoundCanonical(out.Scope, *out.Request)
	if c != canonical || h != hash {
		return bad()
	}
	if state == "rejected" {
		if out.Preview != nil || out.Revision != 0 || out.Code != "NARRATION_SOUND_REJECTED" {
			return bad()
		}
		return out, nil
	}
	if state != "applied" || out.Code != "NARRATION_SOUND_ACCEPTED" || out.Preview == nil || out.Revision != out.Request.Request.ExpectedRevision+1 {
		return bad()
	}
	p := *out.Preview
	p.Digest = ""
	f := out.Preview.Selection
	f.Digest = ""
	r := out.Request.Request
	if out.Preview.Digest != out.Request.ExpectedPreviewDigest || textRevisionHash(p) != out.Preview.Digest || textRevisionHash(f) != out.Preview.Selection.Digest || !reflect.DeepEqual(out.Preview.Selection.Request, r) || out.Preview.Selection.Scope != out.Scope || out.Preview.Selection.Source.Scope != out.Scope || out.Preview.RunID != domain.NarrationMethodDerivedID(id, "run", "sound") || out.Preview.OperationID != domain.NarrationMethodDerivedID(id, "operation", "sound") || out.Preview.ItemID != narrationSoundItem(r) {
		return bad()
	}
	return out, nil
}
func (r *Repository) NarrationSoundReceipt(ctx context.Context, scope Scope, parent, id string) (NarrationSoundReceiptV1, error) {
	out := NarrationSoundReceiptV1{SchemaVersion: 1, Kind: "narration-sound-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: id, Code: "NARRATION_SOUND_NOT_FOUND", Message: "尚未读到原声音记录，请保留原提交核对"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, invocationError("NARRATION_SOUND_INVALID", "原声音身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e := r.Pool.QueryRow(ctx, `SELECT actor_id::text FROM narration_method_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	got, e := scanNarrationSound(r.Pool.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if got.Scope != out.Scope || got.InvocationID != parent {
		return out, pgx.ErrNoRows
	}
	return got, nil
}
func narrationSoundCapacityTx(ctx context.Context, tx pgx.Tx, in NarrationSoundRequestV1, reserve bool) error {
	var maxGen int
	var pending bool
	if e := tx.QueryRow(ctx, `SELECT COALESCE(max(generation),0),COALESCE(bool_or(state IN('queued','running','unknown')),false) FROM narration_method_generations WHERE invocation_id=$1 AND item_id=$2`, in.InvocationID, narrationSoundItem(in)).Scan(&maxGen, &pending); e != nil {
		return e
	}
	if pending || maxGen+1 != in.Generation {
		return invocationError("NARRATION_SOUND_CONFLICT", "本句已有未结束或未明结果，或者重做代次已变化")
	}
	var unknown bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM narration_method_generations g JOIN runtime_attempts a ON a.run_id=g.run_id::text WHERE g.invocation_id=$1 AND g.item_id=$2 AND a.status IN('dispatching','accepted_pending','unknown_outcome'))`, in.InvocationID, narrationSoundItem(in)).Scan(&unknown); e != nil {
		return e
	}
	if unknown {
		return invocationError("NARRATION_SOUND_CONFLICT", "原外部请求仍待核对，不能以取消或失败状态另发")
	}
	tts, mix := 0, 0
	if in.Kind == "sentence" {
		tts = 1
	} else {
		mix = 1
	}
	var allowed bool
	if e := tx.QueryRow(ctx, `SELECT tts_spent+$2<=(plan->'budget'->>'maxTTSOperations')::integer AND mixes_spent+$3<=(plan->'budget'->>'maxLocalMixes')::integer AND $4<=(plan->'budget'->>'maxDurationSeconds')::integer FROM narration_method_invocations WHERE invocation_id=$1`, in.InvocationID, tts, mix, in.Budget.MaxDurationSeconds).Scan(&allowed); e != nil {
		return e
	}
	if !allowed {
		return invocationError("NARRATION_SOUND_CONFLICT", "本次声音额度或执行时限不足，未调用服务")
	}
	if reserve {
		_, e := tx.Exec(ctx, `UPDATE narration_method_invocations SET tts_spent=tts_spent+$2,mixes_spent=mixes_spent+$3 WHERE invocation_id=$1`, in.InvocationID, tts, mix)
		return e
	}
	return nil
}
func (s *Service) CreateNarrationSound(ctx context.Context, scope Scope, in CreateNarrationSoundV1) (NarrationSoundReceiptV1, error) {
	var out NarrationSoundReceiptV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("NARRATION_SOUND_INVALID", "请先核对声音输入")
	}
	r := in.Request
	identity := invocationIdentity(scope)
	canonical, hash := narrationSoundCanonical(identity, in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = narrationMethodLock(ctx, tx, r.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if e = checkProjectProduction(ctx, tx, scope); e != nil {
		return out, e
	}
	// Only the original actor may inspect or reuse this durable identity.
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM narration_method_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, r.InvocationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "narration-action:"+r.MessageID); e != nil {
		return out, e
	}
	old, e := scanNarrationSound(tx.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, r.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.Scope != identity {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原声音身份不能改为另一份内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	source, cause := s.Repo.narrationSoundSourceTx(ctx, tx, scope, r, true)
	if cause == nil {
		cause = narrationSoundCapacityTx(ctx, tx, r, false)
	}
	var run Run
	var preview NarrationSoundPreviewV1
	if cause == nil {
		run, cause = s.prepareNarrationSound(ctx, scope, r, source)
	}
	if cause == nil {
		preview = narrationSoundPreview(run)
		if preview.Digest != in.ExpectedPreviewDigest {
			cause = invocationError("NARRATION_SOUND_CONFLICT", "核对后的声音或服务配置已变化")
		}
	}
	if cause == nil {
		cause = s.Repo.rejectDuplicateSpeech(ctx, tx, run)
	}
	if cause != nil {
		var re *RuntimeError
		if !errors.As(cause, &re) || (re.Code != "NARRATION_SOUND_CONFLICT" && re.Code != "SPEECH_ACTIVE_CONFLICT" && re.Code != "SPEECH_SOURCE_CONFLICT" && re.Code != "PRONUNCIATION_CONFIRMATION_CONFLICT") {
			return out, cause
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = NarrationSoundReceiptV1{SchemaVersion: 1, Kind: "narration-sound-receipt", State: "applied", Scope: identity, InvocationID: r.InvocationID, MessageID: r.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Preview: &preview, Revision: r.ExpectedRevision + 1, Code: "NARRATION_SOUND_ACCEPTED", Message: "原声音制作已受理；尚未试听或采用", RecordedAt: &at}
	if cause != nil {
		out.State = "rejected"
		out.Code = "NARRATION_SOUND_REJECTED"
		out.Message = cause.Error()
		out.Preview = nil
		out.Revision = 0
	} else {
		if e = narrationSoundCapacityTx(ctx, tx, r, true); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-text-run:"+run.ID); e != nil {
			return out, e
		}
		var occupied bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_model_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_runs WHERE id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM story_method_media_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM character_method_media_admissions WHERE run_id=$1)`, run.ID).Scan(&occupied); e != nil {
			return out, e
		}
		if occupied {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原运行身份已被占用")
		}
		if e = insertProductionRun(ctx, tx, run); e != nil {
			return out, e
		}
		kind := "tts"
		if r.Kind == "assembly" || r.Kind == "mix" {
			kind = r.Kind
		}
		if _, e = tx.Exec(ctx, `INSERT INTO narration_method_generations(operation_id,invocation_id,item_id,generation,kind,run_id,state,source_digest,pin) VALUES($1,$2,$3,$4,$5,$6,'queued',$7,$8)`, preview.OperationID, r.InvocationID, preview.ItemID, r.Generation, kind, run.ID, r.SourceDigest, marshal(run.NarrationMethodSound)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE narration_method_invocations SET revision=revision+1,stage='audition',updated_at=now() WHERE invocation_id=$1`, r.InvocationID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO narration_method_revisions(invocation_id,revision,snapshot,actor_id,message_id) SELECT invocation_id,revision,to_jsonb(n),actor_id,$2 FROM narration_method_invocations n WHERE invocation_id=$1`, r.InvocationID, r.MessageID); e != nil {
			return out, e
		}
		if e = appendEvent(ctx, tx, run.ID, "narration.sound.bound", map[string]any{"kind": "narration-sound", "invocationId": r.InvocationID, "operationId": preview.OperationID, "candidateOnly": true}); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, r.InvocationID, "orafo-plan-"+r.InvocationID, r.MessageID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO narration_method_actions(message_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,'sound-create',$3,$4,$5,$6,$7)`, r.MessageID, r.InvocationID, out.State, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	out, e = scanNarrationSound(tx.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, r.MessageID))
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return NarrationSoundReceiptV1{}, e
	}
	return out, nil
}
