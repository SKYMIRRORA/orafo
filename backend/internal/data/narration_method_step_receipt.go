package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

func normalizeNarrationStep(v domain.NarrationStepPlanV1) domain.NarrationStepPlanV1 {
	var body domain.Row
	if json.Unmarshal(v.Command.Payload, &body) == nil && body != nil {
		v.Command.Payload = marshalJSON(body)
	}
	return v
}
func narrationStepCanonical(v domain.NarrationStepPlanV1) (string, string) {
	v = normalizeNarrationStep(v)
	raw := marshalJSON(struct {
		Scope   domain.NarrationMethodScopeV1 `json:"scope"`
		Request domain.NarrationStepPlanV1    `json:"request"`
	}{v.Scope, v})
	return string(raw), Hash(string(raw))
}
func validateNarrationStep(v domain.NarrationStepPlanV1) error {
	if e := v.Request.Validate(); e != nil {
		return e
	}
	if e := v.Command.Validate(); e != nil {
		return e
	}
	v = normalizeNarrationStep(v)
	copy := v
	copy.Digest = ""
	c := v.Command
	r := v.Request
	s := v.Scope
	types := map[string]string{"pronunciation-save": "pronunciation.entry.save", "pronunciation-withdraw": "pronunciation.entry.withdraw", "package-publish": "asset.import", "mix-adopt": "take.select", "speech-revise": "speech.save", "alignment-correct": "transcript.correct", "alignment-resegment": "transcript.correct", "alignment-speakers": "transcript.speakers", "output-create": "entity.create", "speech-initialize": "speech.initialize", "voice-create": "speech.voice.create", "speech-save": "speech.save", "reading-confirm": "pronunciation.confirm", "source-transcribe": "transcript.start", "sentence-transcribe": "transcript.start", "speech-adopt": "speech.adopt", "pause-edit": "speech.save"}
	if v.SchemaVersion != 1 || v.Kind != "narration-step-plan" || Hash(string(marshalJSON(copy))) != v.Digest || !domain.ValidSHA256(v.DraftDigest) || len(v.Changes) == 0 || len(c.EditLeases) != 0 || c.Type != types[r.Operation.Kind] || c.CommandID != domain.NarrationMethodDerivedID(r.MessageID, "command", r.Operation.Kind) || c.CorrelationID != r.MessageID || c.WorkspaceID != s.WorkspaceID || c.ProjectID != s.ProjectID || c.BranchID != s.BranchID || c.BranchID != r.BranchID || c.Actor.Kind != "user" || c.Actor.ID != s.ActorID {
		return narrationStepConflict("原声音操作计划身份或摘要不完整")
	}
	seen := map[string]bool{}
	for _, v := range v.Changes {
		key := v.ResourceType + ":" + v.ResourceID
		if !domain.ValidProjectRecipeID(v.ResourceID) || seen[key] || v.Before == nil && v.After == nil {
			return narrationStepConflict("原计划变更组缺失或重复")
		}
		seen[key] = true
	}
	return nil
}

const narrationStepColumns = `message_id::text,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at`

func scanNarrationStepReceipt(row pgx.Row) (out domain.NarrationStepReceiptV1, e error) {
	var raw []byte
	var id, parent, kind, state, canonical, hash string
	var at time.Time
	if e = row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	bad := func() (domain.NarrationStepReceiptV1, error) {
		return domain.NarrationStepReceiptV1{}, narrationStepConflict("原声音修改回执无法完整核对")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "narration-step-receipt" || out.Request == nil || out.MessageID != id || out.InvocationID != parent || out.State != state || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Message == "" {
		return bad()
	}
	normalized := normalizeNarrationStep(*out.Request)
	out.Request = &normalized
	r := normalized.Request
	if validateNarrationStep(normalized) != nil || out.Scope != normalized.Scope || r.InvocationID != parent || r.MessageID != id || kind != "step:"+r.Operation.Kind {
		return bad()
	}
	c, h := narrationStepCanonical(normalized)
	if c != canonical || h != hash {
		return bad()
	}
	switch state {
	case "received":
		if out.Result != nil || out.AppliedAt != nil || out.Revision != r.ExpectedRevision || out.Code != "NARRATION_STEP_RECEIVED" {
			return bad()
		}
	case "rejected":
		if out.Result != nil || out.AppliedAt != nil || out.Revision != r.ExpectedRevision || !permanentNarrationStepCode(out.Code) {
			return bad()
		}
	case "applied":
		result := out.Result
		if result == nil || out.AppliedAt == nil || out.AppliedAt.Before(*out.RecordedAt) || out.Revision != r.ExpectedRevision+1 || out.Code != "NARRATION_STEP_APPLIED" || result.CommandID != normalized.Command.CommandID || result.EventID < 1 || result.BranchID != out.Scope.BranchID || result.BranchHeadRevision < 1 || result.Replayed || !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(result.Changes)), marshalJSON(normalized.Changes)) {
			return bad()
		}
	default:
		return bad()
	}
	return out, nil
}
func (s *Store) NarrationMethodStepReceipt(ctx context.Context, p Principal, project, branch, parent, id string) (domain.NarrationStepReceiptV1, error) {
	out := domain.NarrationStepReceiptV1{SchemaVersion: 1, Kind: "narration-step-receipt", Scope: narrationStepScope(p, project, branch), InvocationID: parent, MessageID: id, State: "not_found", Code: "NARRATION_STEP_NOT_FOUND", Message: "尚未读到原操作，请保留原记录核对"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, domain.E("narration_action_invalid", "原操作身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM narration_method_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, p.WorkspaceID, project, branch).Scan(&actor); e != nil {
		return out, e
	}
	if actor != p.UserID {
		return out, domain.E("not_found", "此身份不能读取原修改证明")
	}
	v, e := scanNarrationStepReceipt(tx.QueryRow(ctx, `SELECT `+narrationStepColumns+` FROM narration_method_actions WHERE message_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent {
		return out, domain.E("not_found", "此身份不能读取原修改证明")
	}
	return v, nil
}

// A durable received record owns the original command. GET is inspection only;
// only an explicit same-plan retry may finish a reserved local operation.
func (s *Store) ReserveNarrationMethodStep(ctx context.Context, p Principal, project string, plan domain.NarrationStepPlanV1) (domain.NarrationStepReceiptV1, error) {
	var out domain.NarrationStepReceiptV1
	plan = normalizeNarrationStep(plan)
	if e := validateNarrationStep(plan); e != nil {
		return out, e
	}
	r := plan.Request
	if plan.Scope != narrationStepScope(p, project, r.BranchID) {
		return out, domain.E("not_found", "原修改不属于当前身份")
	}
	canonical, hash := narrationStepCanonical(plan)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockNarrationStep(ctx, tx, r.InvocationID); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, r.BranchID)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "narration-action:"+r.MessageID); e != nil {
		return out, e
	}
	old, e := scanNarrationStepReceipt(tx.QueryRow(ctx, `SELECT `+narrationStepColumns+` FROM narration_method_actions WHERE message_id=$1`, r.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原修改身份不能换用另一份内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, project); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(plan.Command.CommandID)); e != nil {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 UNION ALL SELECT 1 FROM text_revision_admissions WHERE id=$1 UNION ALL SELECT 1 FROM narration_method_steps WHERE command_id=$1 UNION ALL SELECT 1 FROM story_method_operations WHERE command_id=$1 UNION ALL SELECT 1 FROM character_method_actions WHERE command_id=$1)`, plan.Command.CommandID).Scan(&occupied); e != nil {
		return out, e
	}
	if e = rejectReservedResearchCommand(ctx, tx, plan.Command.CommandID); e != nil {
		return out, e
	}
	if occupied {
		return out, narrationStepConflict("原命令身份已被占用")
	}
	compiled, e := compileNarrationStep(ctx, tx, p, row, r)
	if e != nil {
		return out, e
	}
	if !sameTextRevisionJSON(marshalJSON(compiled), marshalJSON(plan)) {
		return out, narrationStepConflict("核对后的完整修改或来源已变化")
	}
	tag, e := tx.Exec(ctx, `UPDATE narration_method_invocations SET commands_spent=commands_spent+1 WHERE invocation_id=$1 AND commands_spent<(plan->'budget'->>'maxCommands')::integer`, r.InvocationID)
	if e != nil {
		return out, e
	}
	if tag.RowsAffected() != 1 {
		return out, domain.E("narration_budget_exceeded", "本次本地修改额度已用完，原记录仍可核对")
	}
	if r.Operation.Kind == "source-transcribe" || r.Operation.Kind == "sentence-transcribe" {
		var input struct {
			Start int64 `json:"startTick"`
			End   int64 `json:"endTick"`
		}
		if json.Unmarshal(plan.Command.Payload, &input) != nil || input.End <= input.Start || input.End-input.Start > 500000 {
			return out, narrationStepConflict("转录实际范围不可核对")
		}
		tag, e = tx.Exec(ctx, `UPDATE narration_method_invocations SET asr_spent=asr_spent+1,asr_milliseconds_spent=asr_milliseconds_spent+$2 WHERE invocation_id=$1 AND asr_spent<(plan->'budget'->>'maxASROperations')::integer AND asr_milliseconds_spent+$2<=(plan->'budget'->>'maxASRMilliseconds')::bigint`, r.InvocationID, input.End-input.Start)
		if e != nil {
			return out, e
		}
		if tag.RowsAffected() != 1 {
			return out, domain.E("narration_budget_exceeded", "当前转录次数或原件范围额度不足，未建立任务")
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = domain.NarrationStepReceiptV1{SchemaVersion: 1, Kind: "narration-step-receipt", Scope: plan.Scope, InvocationID: r.InvocationID, MessageID: r.MessageID, State: "received", Request: &plan, CanonicalRequest: canonical, RequestHash: hash, Revision: r.ExpectedRevision, Code: "NARRATION_STEP_RECEIVED", Message: "原声音操作已保留，尚待写入", RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO narration_method_actions(message_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,'received',$4,$5,$6,$7)`, r.MessageID, r.InvocationID, "step:"+r.Operation.Kind, canonical, hash, marshalJSON(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO narration_method_steps(message_id,invocation_id,command_id) VALUES($1,$2,$3)`, r.MessageID, r.InvocationID, plan.Command.CommandID); e != nil {
		return out, e
	}
	out, e = scanNarrationStepReceipt(tx.QueryRow(ctx, `SELECT `+narrationStepColumns+` FROM narration_method_actions WHERE message_id=$1`, r.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) ExecuteNarrationMethodStep(ctx context.Context, p Principal, project string, in domain.NarrationExecuteStepV1) (domain.NarrationStepReceiptV1, error) {
	in.Plan = normalizeNarrationStep(in.Plan)
	receipt, e := s.ReserveNarrationMethodStep(ctx, p, project, in.Plan)
	if e != nil || receipt.State != "received" {
		return receipt, e
	}
	c := in.Plan.Command
	c.EditLeases = in.EditLeases
	if _, e = s.execute(ctx, p, c, &narrationCommandBridge{plan: in.Plan}); e != nil {
		var de *domain.Error
		if errors.As(e, &de) && !de.Retryable && permanentNarrationStepCode(de.Code) {
			return s.rejectNarrationStep(ctx, p, project, in.Plan, de)
		}
		return receipt, e
	}
	r := in.Plan.Request
	return s.NarrationMethodStepReceipt(ctx, p, project, r.BranchID, r.InvocationID, r.MessageID)
}
func permanentNarrationStepCode(code string) bool {
	switch code {
	case "narration_action_conflict", "narration_source_changed", "revision_conflict", "source_changed", "no_change", "already_exists", "constraint_violation", "speech_segment_locked":
		return true
	}
	return false
}
func (s *Store) rejectNarrationStep(ctx context.Context, p Principal, project string, plan domain.NarrationStepPlanV1, cause *domain.Error) (domain.NarrationStepReceiptV1, error) {
	var out domain.NarrationStepReceiptV1
	r := plan.Request
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockNarrationStep(ctx, tx, r.InvocationID); e != nil {
		return out, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, r.BranchID); e != nil {
		return out, e
	}
	out, e = scanNarrationStepReceipt(tx.QueryRow(ctx, `SELECT `+narrationStepColumns+` FROM narration_method_actions WHERE message_id=$1`, r.MessageID))
	if e != nil {
		return out, e
	}
	canonical, hash := narrationStepCanonical(plan)
	if out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, narrationStepConflict("原修改证明不一致")
	}
	if out.State != "received" {
		return out, nil
	}
	var applied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&applied); e != nil {
		return out, e
	}
	if applied {
		return out, narrationStepConflict("原修改已有实际写入，不能改为拒绝")
	}
	out.State = "rejected"
	out.Code = cause.Code
	out.Message = cause.Message
	if _, e = tx.Exec(ctx, `UPDATE narration_method_actions SET state='rejected',receipt=$2 WHERE message_id=$1 AND state='received'`, r.MessageID, marshalJSON(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (b *narrationCommandBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	r := b.plan.Request
	receipt, e := scanNarrationStepReceipt(tx.QueryRow(ctx, `SELECT `+narrationStepColumns+` FROM narration_method_actions WHERE message_id=$1`, r.MessageID))
	if e != nil {
		return e
	}
	if receipt.State != "received" || !sameTextRevisionJSON(marshalJSON(receipt.Request), marshalJSON(b.plan)) {
		return narrationStepConflict("原保留操作已改变，整次未写入")
	}
	if r.Operation.Kind == "pause-edit" || r.Operation.Kind == "speech-revise" {
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT draft FROM narration_method_invocations WHERE invocation_id=$1`, r.InvocationID).Scan(&raw); e != nil {
			return e
		}
		var complete map[string]json.RawMessage
		var text domain.NarrationTextDraftV1
		if json.Unmarshal(raw, &complete) != nil || json.Unmarshal(complete["text"], &text) != nil {
			return narrationStepConflict("原文字稿不可核对")
		}

		if r.Operation.Kind == "speech-revise" {
			if len(text.Sentences) != len(r.Operation.Revise.Segments) {
				return narrationStepConflict("原完整句段集合已变化")
			}
			for i, input := range r.Operation.Revise.Segments {
				if text.Sentences[i].ID != input.ID {
					return narrationStepConflict("局部改句不能更换原句身份或排序")
				}
				text.Sentences[i].Text = input.Text
				text.Sentences[i].PauseAfterMS = input.PauseAfterMS
				text.Sentences[i].TextConfirmed = true
			}
		} else {
			found := false
			for i := range text.Sentences {
				if text.Sentences[i].ID == r.Operation.Pause.SegmentID {
					text.Sentences[i].PauseAfterMS = r.Operation.Pause.PauseAfterMS
					found = true
				}
			}
			if !found {
				return narrationStepConflict("原句不存在")
			}
		}
		digest, err := domain.NarrationTextDraftDigestV1(text)
		if err != nil {
			return err
		}
		complete["text"] = marshalJSON(text)
		complete["textAcceptedDigest"] = marshalJSON(digest)
		if _, e = tx.Exec(ctx, `UPDATE narration_method_invocations SET draft=$2 WHERE invocation_id=$1`, r.InvocationID, marshalJSON(complete)); e != nil {
			return e
		}
	}
	if r.Operation.Kind == "mix-adopt" {
		a := r.Operation.Mix
		selected := domain.NarrationAcceptedMixV1{OperationID: a.OperationID, TakeID: a.TakeID, PlanDigest: a.PlanDigest, MessageID: r.MessageID, CommandID: c.CommandID}
		if _, e = tx.Exec(ctx, `UPDATE narration_method_invocations SET draft=jsonb_set(draft,'{acceptedMix}',$2::jsonb),stage='alignment-mix' WHERE invocation_id=$1`, r.InvocationID, marshalJSON(selected)); e != nil {
			return e
		}
	}
	if r.Operation.Kind == "package-publish" {
		staged, ok := ctx.Value(narrationPreparedPackageKey{}).(NarrationPreparedPackageV1)
		if !ok {
			return domain.E("narration_package_unavailable", "原结果包尚未核验")
		}
		id := domain.NarrationMethodDerivedID(r.MessageID, "package", "fixed")
		asset := domain.NarrationMethodDerivedID(c.CommandID, "asset", "package")
		take := domain.NarrationMethodDerivedID(c.CommandID, "take", "package")
		if _, e = tx.Exec(ctx, `INSERT INTO narration_method_packages(package_id,invocation_id,revision,manifest,manifest_sha256,accepted_by,accepted_at,asset_id,take_id,command_id,sha256,size) VALUES($1,$2,$3,$4,$5,$6,now(),$7,$8,$9,$10,$11)`, id, r.InvocationID, r.ExpectedRevision+1, marshalJSON(staged.Plan), staged.Plan.ManifestSHA256, p.UserID, asset, take, c.CommandID, r.Operation.Package.ArchiveSHA256, r.Operation.Package.ArchiveSize); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE narration_method_invocations SET stage='complete' WHERE invocation_id=$1`, r.InvocationID); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, r.InvocationID, "orafo-plan-"+r.InvocationID, r.MessageID); e != nil {
			return e
		}
	}
	tag, e := tx.Exec(ctx, `UPDATE narration_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2`, r.InvocationID, r.ExpectedRevision)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return narrationStepConflict("制作修订已改变，整次未写入")
	}
	if _, e = tx.Exec(ctx, `INSERT INTO narration_method_revisions(invocation_id,revision,snapshot,actor_id,message_id) SELECT invocation_id,revision,jsonb_build_object('stage',stage,'draft',draft,'plan',plan,'commandId',$4::text),actor_id,$3 FROM narration_method_invocations WHERE invocation_id=$1 AND revision=$2`, r.InvocationID, r.ExpectedRevision+1, r.MessageID, c.CommandID); e != nil {
		return e
	}
	if r.Operation.Kind == "source-transcribe" || r.Operation.Kind == "sentence-transcribe" {
		var source []byte
		if e = tx.QueryRow(ctx, `SELECT source FROM transcription_jobs WHERE id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4`, c.CommandID, c.ProjectID, c.BranchID, p.UserID).Scan(&source); e != nil {
			return e
		}
		var generation int
		item := domain.NarrationMethodDerivedID(r.InvocationID, "item", "source-transcript")
		if r.Operation.Kind == "sentence-transcribe" {
			item = domain.NarrationMethodDerivedID(r.InvocationID, "alignment", r.Operation.Alignment.SegmentID)
		}
		if e = tx.QueryRow(ctx, `SELECT COALESCE(max(generation),0)+1 FROM narration_method_generations WHERE invocation_id=$1 AND item_id=$2`, r.InvocationID, item).Scan(&generation); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO narration_method_generations(operation_id,invocation_id,item_id,generation,kind,transcription_job_id,state,source_digest,pin) VALUES($1,$2,$3,$4,'asr',$5,'queued',$6,$7)`, r.MessageID, r.InvocationID, item, generation, c.CommandID, r.SourceDigest, source); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, r.InvocationID, "orafo-plan-"+r.InvocationID, r.MessageID); e != nil {
			return e
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return e
	}
	at = at.UTC()
	receipt.State = "applied"
	receipt.AppliedAt = &at
	receipt.Result = &result
	receipt.Revision = r.ExpectedRevision + 1
	receipt.Code = "NARRATION_STEP_APPLIED"
	receipt.Message = "原声音修改已写入，制作与试听仍须明确操作"
	if _, e = tx.Exec(ctx, `UPDATE narration_method_actions SET state='applied',receipt=$2 WHERE message_id=$1`, r.MessageID, marshalJSON(receipt)); e != nil {
		return e
	}
	var actualHash string
	if e = tx.QueryRow(ctx, `SELECT request_hash FROM commands WHERE id=$1`, c.CommandID).Scan(&actualHash); e != nil {
		return e
	}
	if actualHash != Hash(string(canonical)) {
		return narrationStepConflict("原命令与修改回执不一致")
	}
	return nil
}
