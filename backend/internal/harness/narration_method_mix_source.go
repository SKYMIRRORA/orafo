package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
)

func (r *Repository) narrationMixSourceTx(ctx context.Context, tx pgx.Tx, scope Scope, in NarrationSoundRequestV1) (NarrationSoundSourceV1, error) {
	var out NarrationSoundSourceV1
	if in.Mix == nil || r.NarrationAssets == nil {
		return out, invocationError("NARRATION_LOCAL_AUDIO_UNAVAILABLE", "本地混音与原件读取尚未连接")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}
	// The original complete subtitle resolver enforces source ownership, all
	// sentences, actual current adoption, human timing/speaker checks and CAS.
	sub, e := data.ResolveNarrationSubtitlesTx(r.narrationSourceContext(ctx), tx, p, scope.ProjectID, in.InvocationID, in.ExpectedRevision, in.SourceDigest, in.Mix.Subtitles)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	var raw, draft []byte
	e = tx.QueryRow(ctx, `SELECT plan,draft FROM narration_method_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, in.InvocationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&raw, &draft)
	if e != nil {
		return out, e
	}
	var plan domain.NarrationMethodInitialPlanV1
	var workspace NarrationMethodWorkspaceV1
	if json.Unmarshal(raw, &plan) != nil || json.Unmarshal(draft, &workspace) != nil || workspace.Text == nil || plan.Input.OutputMode != in.Mix.Choices.Mode {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "原混音模式或完整文字稿不一致")
	}
	text, e := domain.NarrationTextDraftDigestV1(*workspace.Text)
	if e != nil || text != workspace.TextAcceptedDigest {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "原文字稿未确认")
	}
	var padding *domain.NarrationMillisecondPaddingV1
	choices := in.Mix.Choices
	choices.Layers = append([]domain.NarrationMixLayerV1{}, choices.Layers...)
	if choices.Mode == "dub" {
		var result, pin []byte
		var runID string
		e = tx.QueryRow(ctx, `SELECT result,pin,run_id::text FROM narration_method_generations WHERE invocation_id=$1 AND operation_id=$2 AND kind='assembly' AND state='delivered'`, in.InvocationID, in.Mix.AssemblyOperationID).Scan(&result, &pin, &runID)
		if e != nil {
			return out, e
		}
		var sound NarrationSoundResultV1
		var frozen NarrationSoundSelectionV1
		if json.Unmarshal(result, &sound) != nil || json.Unmarshal(pin, &frozen) != nil || sound.Candidate == nil || sound.AlignedOriginal == nil || frozen.Source.TextDigest != text || frozen.Source.Document != in.Document || sound.AlignedOriginal.Padding.OriginalSamples != sub.OriginalSamples {
			return out, invocationError("NARRATION_SOUND_CONFLICT", "当前字幕与完整原拼接不同，请先拼接本次采用的声音")
		}
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, runID))
		if e != nil {
			return out, e
		}
		if e = validateNarrationSoundRun(run); e != nil {
			return out, e
		}
		// Reads happen while the same project aggregate lock excludes speech edits.
		if e = r.checkSpeechAssembly(ctx, run); e != nil {
			return out, e
		}
		primary := choices.Layers[0].Source
		c := sound.Candidate
		if primary.TakeID != c.TakeID || primary.AssetID != c.AssetID || primary.SHA256 != c.SHA256 || primary.Size != c.Bytes || primary.StartMS != 0 || primary.EndMS != sound.AlignedOriginal.Padding.DurationMS {
			return out, invocationError("NARRATION_SOUND_CONFLICT", "混音主声音不是本次原拼接的独立完整补样副本")
		}
		padding = &sound.AlignedOriginal.Padding
	} else {
		if in.Document != (domain.NarrationSoundDocumentV1{}) || plan.Source.Media == nil || !sameNarrationMixOriginal(choices.Layers[0].Source, *plan.Source.Media) {
			return out, invocationError("NARRATION_SOUND_CONFLICT", "保留原声必须使用原准入的固定音轨和区间")
		}
	}
	facts := []domain.RenderSource{}
	seen := map[string]bool{}
	var bytes int64
	for i, layer := range choices.Layers {
		if layer.Role == "original" && (plan.Source.Media == nil || !sameNarrationMixOriginal(layer.Source, *plan.Source.Media)) {
			return out, invocationError("NARRATION_SOUND_CONFLICT", "原声层必须来自本次明确固定的原件")
		}
		if e = checkNarrationMixLayerTx(ctx, tx, scope, layer.Source); e != nil {
			return out, e
		}
		// Titles and revisions displayed by the UI are read from authorized
		// rows, never taken from caller-provided display metadata. Original
		// admitted media keeps its historic name/revision even after a new head.
		s, err := narrationCurrentMixLayerTx(ctx, tx, scope, layer.Source)
		if err != nil {
			return out, err
		}
		if (choices.Mode == "preserve-audio" && layer.Role == "primary") || layer.Role == "original" {
			s = *plan.Source.Media
		}
		choices.Layers[i].Source = s
		if seen[s.AssetID] {
			continue
		}
		seen[s.AssetID] = true
		bytes += s.Size
		if bytes > 4<<30 {
			return out, invocationError("NARRATION_SOUND_CONFLICT", "完整混音原件超过当前读取上限")
		}
		file, e := r.NarrationAssets.Resolve(ctx, p, s.AssetID)
		if e != nil {
			return out, e
		}
		fact, e := media.ProbeAudioDeliverySourceV1(ctx, domain.RenderSource{AssetID: s.AssetID, ProjectID: scope.ProjectID, SHA256: s.SHA256, Size: s.Size, MIMEType: s.MIMEType}, file)
		if e != nil {
			return out, e
		}
		facts = append(facts, fact)
	}
	profile, e := media.AudioDeliveryProfileV1(ctx)
	if e != nil {
		return out, e
	}
	snap, e := r.NarrationAssets.Store.SnapshotBranch(ctx, p, scope.ProjectID, scope.BranchID)
	if e != nil {
		return out, e
	}
	mixed, e := media.CompileNarrationMixPlanV1(snap.Project, in.InvocationID, in.ExpectedRevision, in.SourceDigest, sub.Digest, choices, padding, profile, facts)
	if e != nil {
		return out, e
	}
	out = NarrationSoundSourceV1{SchemaVersion: 1, Scope: invocationIdentity(scope), PlanDigest: plan.Digest, SourceDigest: plan.SourceDigest, TextDigest: text, OutputEntityID: plan.OutputEntityID, Document: in.Document, Mix: &mixed, Subtitles: &sub}
	return out, nil
}
func sameNarrationMixOriginal(a, b domain.NarrationMethodMediaPinV1) bool {
	return a.EntityID == b.EntityID && a.TakeID == b.TakeID && a.AssetID == b.AssetID && a.SHA256 == b.SHA256 && a.Size == b.Size && a.MIMEType == b.MIMEType && a.StartMS == b.StartMS && a.EndMS == b.EndMS
}
func checkNarrationMixLayerTx(ctx context.Context, tx pgx.Tx, scope Scope, s domain.NarrationMethodMediaPinV1) error {
	var exact bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes t JOIN assets a ON a.id=t.asset_id AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id JOIN creative_entities e ON e.id=t.entity_id AND e.workspace_id=t.workspace_id AND e.project_id=t.project_id AND e.branch_id=t.branch_id WHERE t.id=$1 AND t.entity_id=$2 AND t.asset_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 AND a.sha256=$7 AND a.size=$8 AND a.mime_type=$9 AND a.duration_ms>=$10)`, s.TakeID, s.EntityID, s.AssetID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, s.SHA256, s.Size, s.MIMEType, s.EndMS).Scan(&exact)
	if e != nil {
		return e
	}
	if !exact {
		return invocationError("NARRATION_SOUND_CONFLICT", "原混音音轨不可访问、缺失或字节身份不一致")
	}
	return nil
}
func checkNarrationFrozenMixTx(ctx context.Context, tx pgx.Tx, run Run) error {
	f := run.NarrationMethodSound
	if f == nil || f.Source.Mix == nil || f.Source.Subtitles == nil {
		return invocationError("NARRATION_RUN_UNVERIFIABLE", "原混音完整计划缺失")
	}
	mix := *f.Source.Mix
	sub := *f.Source.Subtitles
	recompiled, e := media.CompileNarrationMixPlanV1(mix.Projection.Project, mix.InvocationID, mix.InvocationRevision, mix.SourceDigest, mix.SubtitleDigest, mix.Choices, mix.Padding, mix.Render.ExecutionProfile, mix.Render.Sources)
	if e != nil || !reflect.DeepEqual(recompiled, mix) {
		return invocationError("NARRATION_RUN_UNVERIFIABLE", "原混音计划无法重编译核对")
	}
	compiled, e := domain.CompileNarrationSubtitlesV1(sub.SourceDigest, sub.Tracks, sub.Style)
	if e != nil || !reflect.DeepEqual(compiled, sub) || sub.Digest != mix.SubtitleDigest {
		return invocationError("NARRATION_RUN_UNVERIFIABLE", "原完整字幕计划无法核对")
	}
	var enabled, live bool
	var control, source string
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),now()<n.created_at+make_interval(secs=>(n.plan->'budget'->>'maxDurationSeconds')::integer),p.control,n.plan->>'sourceDigest' FROM narration_method_invocations n JOIN production_plans p ON p.id=n.invocation_id WHERE n.invocation_id=$1 AND n.workspace_id=$2 AND n.project_id=$3 AND n.branch_id=$4 AND n.actor_id=$5`, f.Request.InvocationID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID).Scan(&enabled, &live, &control, &source)
	if e != nil {
		return e
	}
	if !enabled || !live || control != "" || source != f.Request.SourceDigest {
		return invocationError("NARRATION_SOUND_CONFLICT", "原混音安装、期限或停止意图已变化")
	}
	for _, l := range mix.Choices.Layers {
		if e = checkNarrationMixLayerTx(ctx, tx, run.Scope, l.Source); e != nil {
			return e
		}
	}
	return nil
}

func narrationCurrentMixLayerTx(ctx context.Context, tx pgx.Tx, scope Scope, requested domain.NarrationMethodMediaPinV1) (domain.NarrationMethodMediaPinV1, error) {
	var s domain.NarrationMethodMediaPinV1
	e := tx.QueryRow(ctx, `SELECT e.id::text,e.revision,e.title,t.id::text,t.revision,a.id::text,a.sha256,a.size,a.mime_type,a.name,a.duration_ms FROM takes t JOIN assets a ON a.id=t.asset_id AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id JOIN creative_entities e ON e.id=t.entity_id AND e.workspace_id=t.workspace_id AND e.project_id=t.project_id AND e.branch_id=t.branch_id WHERE t.id=$1 AND t.entity_id=$2 AND t.asset_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6`, requested.TakeID, requested.EntityID, requested.AssetID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&s.EntityID, &s.EntityRevision, &s.EntityTitle, &s.TakeID, &s.TakeRevision, &s.AssetID, &s.SHA256, &s.Size, &s.MIMEType, &s.Name, &s.DurationMS)
	s.StartMS, s.EndMS = requested.StartMS, requested.EndMS
	return s, e
}
