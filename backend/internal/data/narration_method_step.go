package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"sort"
)

func narrationStepConflict(message string) error {
	return domain.E("narration_action_conflict", message)
}
func narrationStepScope(p Principal, project, branch string) domain.NarrationMethodScopeV1 {
	return domain.NarrationMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}
}
func lockNarrationStep(ctx context.Context, tx pgx.Tx, parent string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+parent)
	return e
}

type narrationStepState struct {
	Plan  domain.NarrationMethodInitialPlanV1
	Draft struct {
		AcceptedMix        *domain.NarrationAcceptedMixV1              `json:"acceptedMix,omitempty"`
		Alignments         []domain.NarrationSentenceAlignmentV1       `json:"alignments,omitempty"`
		Text               *domain.NarrationTextDraftV1                `json:"text"`
		TextAcceptedDigest string                                      `json:"textAcceptedDigest"`
		OriginalTranscript *domain.NarrationMethodTranscriptSnapshotV1 `json:"originalTranscript,omitempty"`
	}
	DraftRaw json.RawMessage
	Stage    string
	Revision int64
}

// Parent lock is always acquired before existing project/member/branch locks.
func narrationStepStateTx(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.NarrationStepRequestV1) (out narrationStepState, e error) {
	var raw []byte
	var actor, workspace, projectID, branch, control string
	var pending, enabled, within bool
	e = tx.QueryRow(ctx, `SELECT n.actor_id::text,n.workspace_id::text,n.project_id::text,n.branch_id::text,n.revision,n.stage,n.plan,n.draft,p.control,
 EXISTS(SELECT 1 FROM narration_method_actions a WHERE a.invocation_id=n.invocation_id AND a.state='received' AND a.message_id<>$2) OR EXISTS(SELECT 1 FROM narration_method_generations g WHERE g.invocation_id=n.invocation_id AND g.state IN('queued','running','unknown')),
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),
 now()<n.created_at+make_interval(secs=>(n.plan->'budget'->>'maxDurationSeconds')::integer)
 FROM narration_method_invocations n JOIN production_plans p ON p.id=n.invocation_id WHERE n.invocation_id=$1`, r.InvocationID, r.MessageID).Scan(&actor, &workspace, &projectID, &branch, &out.Revision, &out.Stage, &raw, &out.DraftRaw, &control, &pending, &enabled, &within)
	if e != nil {
		return out, e
	}
	if actor != p.UserID || workspace != p.WorkspaceID || projectID != project || branch != r.BranchID {
		return out, domain.E("not_found", "此身份不能修改原制作")
	}
	if json.Unmarshal(raw, &out.Plan) != nil || json.Unmarshal(out.DraftRaw, &out.Draft) != nil {
		return out, narrationStepConflict("原制作资料不可核对")
	}
	verified, e := domain.CompileNarrationMethodInitialPlanV1(r.InvocationID, out.Plan.Input, out.Plan.Source, out.Plan.Budget, out.Plan.MaxConcurrent)
	if e != nil || verified.Digest != out.Plan.Digest || out.Plan.Source.Scope != narrationStepScope(p, project, branch) {
		return out, narrationStepConflict("原制作计划不可核对")
	}
	if out.Revision != r.ExpectedRevision || out.Plan.SourceDigest != r.SourceDigest || control != "" || pending || !enabled || !within {
		return out, narrationStepConflict("原修订、待核对操作、安装或制作时限已变化，请保留原提交")
	}
	if r.Operation.Kind == "source-transcribe" {
		if out.Stage != "source" || out.Draft.Text != nil || !out.Plan.InitialASRRequired || out.Plan.Source.Media == nil {
			return out, narrationStepConflict("本次原件不需要另一份初始转录")
		}
		if e = VerifyFrozenNarrationMethodSourceTx(ctx, tx, p, out.Plan.Source); e != nil {
			return out, e
		}
		return out, nil
	}
	if out.Stage != "reading" && out.Stage != "audition" && out.Stage != "alignment-mix" {
		return out, narrationStepConflict("请先明确确认原文与说话人")
	}
	if out.Draft.Text == nil || domain.ValidateNarrationTextDraftV1(*out.Draft.Text, true) != nil {
		return out, narrationStepConflict("原文与说话人尚未完整确认")
	}
	digest, e := domain.NarrationTextDraftDigestV1(*out.Draft.Text)
	if e != nil || digest != out.Draft.TextAcceptedDigest {
		return out, narrationStepConflict("已确认文字稿与当前稿不一致")
	}
	if e = VerifyFrozenNarrationMethodSourceTx(ctx, tx, p, out.Plan.Source); e != nil {
		return out, e
	}
	return out, nil
}
func narrationStepCommand(x *commandTx, r domain.NarrationStepRequestV1, s narrationStepState) (domain.Command, error) {
	c := x.c
	c.Scope = domain.Scope{EntityIDs: []string{}}
	c.ExpectedRevisions = map[string]int64{}
	if r.Operation.Pronunciation != nil {
		return x.narrationPronunciationCommand(r)
	}
	if r.Operation.Kind == "package-publish" {
		return x.narrationPackageCommand(r, s)
	}
	if r.Operation.Kind == "source-transcribe" {
		original := s.Plan.Source.Media
		if original == nil {
			return c, narrationStepConflict("本次没有固定原音频")
		}
		c.Type = "transcript.start"
		c.Payload = marshalJSON(domain.Row{"entityId": original.EntityID, "takeId": original.TakeID, "startTick": original.StartMS, "endTick": original.EndMS, "language": s.Plan.Input.Language, "granularity": "sentence"})
		return c, nil
	}

	if r.Operation.Edit != nil {
		return x.narrationAlignmentCommand(r, s)
	}
	if r.Operation.Kind == "sentence-transcribe" {
		return x.narrationSentenceTranscription(r, s)
	}

	op := domain.FilmStepOperationV1{Target: domain.FilmEntityRefV1{EntityID: s.Plan.OutputEntityID}}
	context := mediaPrimitiveContext{}
	if r.Operation.Kind != "output-create" {
		row, e := x.load("entity", s.Plan.OutputEntityID, false)
		if e != nil {
			return c, e
		}
		if domain.String(row, "type") != "audio" {
			return c, narrationStepConflict("原声音落点类型已改变")
		}
		context.Target = &domain.FrozenFilmEntityV1{EntityID: s.Plan.OutputEntityID, Revision: int64(domain.Number(row, "revision")), Type: "audio", Title: domain.String(row, "title"), Content: domain.String(row, "content")}
		op.Target.Revision = context.Target.Revision
	}
	switch r.Operation.Kind {
	case "mix-adopt":
		if e := x.narrationMixAdoption(r, s); e != nil {
			return c, e
		}
		op.Kind = "take-select"
		op.Input = marshalJSON(domain.FilmTakeSelectInputV1{TakeID: r.Operation.Mix.TakeID})
	case "output-create":
		op.Kind = "auxiliary-create"
		op.Input = marshalJSON(domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: s.Plan.Input.OutputTitle, Content: "", X: 0, Y: 0})
	case "speech-initialize":
		op.Kind = "speech-initialize"
		op.Input = marshalJSON(domain.FilmSpeechInitializeInputV1{DocumentID: s.Plan.SpeechDocumentID})
	case "voice-create":
		if s.Plan.Input.OutputMode != "dub" {
			return c, narrationStepConflict("保留原声模式不创建配音声线")
		}
		found := false
		for _, speaker := range s.Draft.Text.Speakers {
			found = found || speaker.ID == r.Operation.Voice.RoleID
		}
		if !found {
			return c, narrationStepConflict("声线必须对应已确认的真实说话人")
		}
		op.Kind = "speech-voice-create"
		op.Input = marshalJSON(domain.FilmSpeechVoiceCreateInputV1{DocumentID: s.Plan.SpeechDocumentID, Voice: *r.Operation.Voice})
	case "speech-save", "speech-revise":
		inputs := r.Operation.Segments
		revising := r.Operation.Kind == "speech-revise"
		if revising {
			inputs = r.Operation.Revise.Segments
		}
		if s.Plan.Input.OutputMode != "dub" || len(inputs) != len(s.Draft.Text.Sentences) {
			return c, narrationStepConflict("请保留全部已确认句段，并使用配音模式")
		}
		row, e := x.load("speechDocument", s.Plan.SpeechDocumentID, false)
		if e != nil {
			return c, e
		}
		doc, e := decodeSpeech(row)
		if e != nil {
			return c, e
		}
		for i, input := range inputs {
			original := s.Draft.Text.Sentences[i]
			voice, ok := domain.SpeechVoice(doc, input.VoiceVersionID)
			if !ok || voice.RoleID != original.SpeakerID || input.ID != original.ID || (!revising && (input.Text != original.Text || input.PauseAfterMS != original.PauseAfterMS)) || input.PauseAfterMS < 0 || input.PauseAfterMS > 5000 {
				return c, narrationStepConflict("声音稿必须逐句对应已确认文字、说话人及停顿")
			}
		}
		op.Kind = "speech-save"
		op.Input = marshalJSON(domain.FilmSpeechSaveInputV1{DocumentID: s.Plan.SpeechDocumentID, Segments: inputs})
	case "pause-edit":
		if s.Plan.Input.OutputMode != "dub" {
			return c, narrationStepConflict("原声模式不改变实际音频停顿")
		}
		row, e := x.load("speechDocument", s.Plan.SpeechDocumentID, false)
		if e != nil {
			return c, e
		}
		doc, e := decodeSpeech(row)
		if e != nil {
			return c, e
		}
		segments := []domain.FilmSpeechSegmentEditV1{}
		found := false
		for _, part := range doc.Segments {
			pause := part.PauseAfterMS
			if part.ID == r.Operation.Pause.SegmentID {
				pause = r.Operation.Pause.PauseAfterMS
				found = true
			}
			segments = append(segments, domain.FilmSpeechSegmentEditV1{ID: part.ID, Text: part.Text, VoiceVersionID: part.VoiceVersionID, PauseAfterMS: pause})
		}
		if !found {
			return c, narrationStepConflict("停顿修改不属于原句")
		}
		op.Kind = "speech-save"
		op.Input = marshalJSON(domain.FilmSpeechSaveInputV1{DocumentID: s.Plan.SpeechDocumentID, Segments: segments})
	case "speech-adopt":
		if e := x.narrationSpeechAdoption(r, s); e != nil {
			return c, e
		}
		op.Kind = "speech-adopt"
		op.Input = marshalJSON(domain.FilmSpeechAdoptInputV1{DocumentID: s.Plan.SpeechDocumentID, SegmentID: r.Operation.Accept.SegmentID, TakeID: r.Operation.Accept.TakeID})
	case "reading-confirm":
		found := false
		for _, sentence := range s.Draft.Text.Sentences {
			found = found || sentence.ID == r.Operation.Reading.SegmentID
		}
		if !found {
			return c, narrationStepConflict("送读确认不属于本次已确认句段")
		}
		op.Kind = "speech-reading-confirm"
		op.Input = marshalJSON(domain.FilmSpeechReadingConfirmInputV1{DictionaryID: r.Operation.Reading.DictionaryID, DocumentID: s.Plan.SpeechDocumentID, SegmentID: r.Operation.Reading.SegmentID, PreviewDigest: r.Operation.Reading.PreviewDigest})
	default:
		return c, domain.E("narration_action_invalid", "不支持此声音操作")
	}
	return x.mediaPrimitive(op, context)
}
func compileNarrationStep(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, r domain.NarrationStepRequestV1) (out domain.NarrationStepPlanV1, returned error) {
	if e := r.Validate(); e != nil {
		return out, e
	}
	s, e := narrationStepStateTx(ctx, tx, p, domain.String(project, "id"), r)
	if e != nil {
		return out, e
	}
	c := domain.Command{SchemaVersion: 1, CommandID: domain.NarrationMethodDerivedID(r.MessageID, "command", r.Operation.Kind), CorrelationID: r.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: domain.String(project, "id"), BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("narration-" + r.Operation.Kind)}
	c, e = narrationStepCommand(x, r, s)
	if e != nil {
		return out, e
	}
	x.c = c
	if _, e = tx.Exec(ctx, "SAVEPOINT narration_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT narration_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT narration_preview")
	}()
	if e = x.apply(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	if len(x.changes) == 0 {
		return out, domain.E("no_change", "此操作没有实际修改")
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
	x.c.Scope = normalizedFilmScope(x.c.Scope)
	out = domain.NarrationStepPlanV1{SchemaVersion: 1, Kind: "narration-step-plan", Scope: narrationStepScope(p, c.ProjectID, c.BranchID), Request: r, Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, RequiredEditLeases: leases, DraftDigest: Hash(string(s.DraftRaw))}
	// JSONB may reorder keys. The digest always covers a typed, deterministic draft.
	out.DraftDigest = Hash(string(marshalJSON(s.Draft)))

	if r.Operation.Pronunciation != nil {
		impact, er := x.narrationPronunciationImpact()
		if er != nil {
			return out, er
		}
		out.PronunciationImpact = &impact
	}
	for _, change := range normalizedFilmChanges(x.changes) {
		if change.ResourceID != s.Plan.SpeechDocumentID {
			continue
		}
		if change.ResourceType != "speechDocument" || change.Before == nil || change.After == nil {
			continue
		}
		before, er := decodeSpeech(change.Before)
		if er != nil {
			return out, er
		}
		after, er := decodeSpeech(change.After)
		if er != nil {
			return out, er
		}
		if len(after.Segments) == 0 {
			continue
		}
		impact, er := domain.PlanNarrationSpeechImpactV1(before, after)
		if er != nil {
			return out, er
		}
		out.SpeechImpact = &impact
	}
	out = normalizeNarrationStep(out)
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewNarrationMethodStep(ctx context.Context, p Principal, project string, r domain.NarrationStepRequestV1) (domain.NarrationStepPlanV1, error) {
	var out domain.NarrationStepPlanV1
	if e := r.Validate(); e != nil {
		return out, e
	}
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
	return compileNarrationStep(ctx, tx, p, row, r)
}

type narrationCommandBridge struct{ plan domain.NarrationStepPlanV1 }

func (b *narrationCommandBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var id, actor, project, branch, workspace string
	e := tx.QueryRow(ctx, `SELECT n.invocation_id,n.actor_id::text,n.project_id::text,n.branch_id::text,n.workspace_id::text FROM narration_method_steps s JOIN narration_method_invocations n ON n.invocation_id=s.invocation_id WHERE s.command_id=$1`, c.CommandID).Scan(&id, &actor, &project, &branch, &workspace)
	if e != nil {
		return e
	}
	if id != b.plan.Request.InvocationID || actor != p.UserID || workspace != p.WorkspaceID || project != c.ProjectID || branch != c.BranchID {
		return domain.E("forbidden", "原操作不属于本次制作")
	}
	return lockNarrationStep(ctx, tx, id)
}
func (b *narrationCommandBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	receipt, e := scanNarrationStepReceipt(tx.QueryRow(ctx, `SELECT `+narrationStepColumns+` FROM narration_method_actions WHERE message_id=$1`, b.plan.Request.MessageID))
	if e != nil {
		return e
	}
	semantic := c
	semantic.EditLeases = nil
	if receipt.State != "received" || !sameTextRevisionJSON(marshalJSON(receipt.Request), marshalJSON(b.plan)) || !sameTextRevisionJSON(marshalJSON(semantic), marshalJSON(b.plan.Command)) {
		return narrationStepConflict("原保留操作身份或内容不一致")
	}
	compiled, e := compileNarrationStep(ctx, tx, p, project, b.plan.Request)
	if e != nil {
		return e
	}
	if !sameTextRevisionJSON(marshalJSON(compiled), marshalJSON(b.plan)) {
		return narrationStepConflict("核对后的完整变更或来源已变化")
	}
	return nil
}
func (b *narrationCommandBridge) prepare(x *commandTx) {
	x.film = newFilmExecution("narration-" + b.plan.Request.Operation.Kind)
	x.film.collect = false
}
func (b *narrationCommandBridge) verifyChanges(x *commandTx) error {
	if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(x.changes)), marshalJSON(b.plan.Changes)) {
		return narrationStepConflict("实际完整变更与预览不一致")
	}
	return nil
}
func rejectReservedNarrationCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var yes bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM narration_method_steps WHERE command_id=$1)`, id).Scan(&yes); e != nil {
		return e
	}
	if yes {
		return narrationStepConflict("此命令属于原旁白操作，请在原记录核对")
	}
	return nil
}
