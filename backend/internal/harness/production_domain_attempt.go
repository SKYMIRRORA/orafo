package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Runs with a domain association must obtain the parent before project/member
// and before the Run row. Profile-specific source checks can add reads under
// this order; no ordinary Run can opt into this authority from /runtime/runs.
func lockProductionDomainAttempt(ctx context.Context, tx pgx.Tx, run Run) error {
	return lockProductionDomainState(ctx, tx, run, false)
}

// A bounded original tool reply may be retained while its item is paused.
// This is never called by PrepareAttempt or reconciliation and grants no dispatch.
func lockProductionDomainCandidate(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.StoryMethodIdea == nil {
		return invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "原结构候选缺少方法来源")
	}
	return lockProductionDomainState(ctx, tx, run, true)
}
func lockProductionDomainState(ctx context.Context, tx pgx.Tx, run Run, retainPaused bool) error {
	d := run.ProductionDomain
	if (run.SeriesTranslation != nil || run.SeriesSound != nil) && (d == nil || d.Kind != domain.SeriesAdaptationProfileV1) {
		return invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "译稿只属于原适配制作")
	}
	if d == nil {
		return nil
	}
	if d.Kind == CollaborationProfile {
		if retainPaused {
			return collaborationError("COLLABORATION_CONTROL_PENDING", "协作岗位不能越过停止意图")
		}
		return (&Repository{}).checkCollaborationRunTx(ctx, tx, run)
	}
	if run.InterviewMethodProgram != nil && d.Kind != domain.InterviewMethodProfileV1 {
		return invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "访谈输入不能借用另一领域运行")
	}
	if run.LongVideoMethodStructure != nil && d.Kind != domain.LongVideoMethodProfileV1 {
		return invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "长片固定输入不能借用另一领域运行")
	}
	if run.ComicMethodStructure != nil && d.Kind != domain.ComicMethodProfileV1 {
		return invocationError("COMIC_MODEL_UNVERIFIABLE", "漫画固定输入不能借用另一领域运行")
	}
	if d.Kind == "drama-agents-v1" {
		if retainPaused {
			return invocationError("DRAMA_STOPPED", "岗位执行不能越过停止意图")
		}
		return (&Repository{}).checkDramaRunTx(ctx, tx, run)
	}
	if d.SchemaVersion != 1 || d.Generation < 1 || !domain.ValidSHA256(d.SourceDigest) || run.ContextPolicy != nil || run.ProductionTaskID != "" || run.Method != nil || run.SkillRef != "" {
		return invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "原领域运行资料无法核对")
	}
	for _, id := range []string{d.InvocationID, d.OperationID, d.ItemID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "原领域归属身份无效")
		}
	}
	switch d.Kind {
	case domain.InterviewMethodProfileV1:
		if retainPaused {
			return invocationError("INTERVIEW_MODEL_STOPPED", "原访谈提案不能越过停止意图")
		}
		return lockInterviewMethodAttempt(ctx, tx, run)
	case domain.LongVideoMethodProfileV1:
		if retainPaused {
			return invocationError("LONG_VIDEO_MODEL_STOPPED", "原片选段不能越过停止意图")
		}
		return lockLongVideoMethodAttempt(ctx, tx, run)
	case domain.ComicMethodProfileV1:
		if retainPaused {
			return invocationError("COMIC_MODEL_STOPPED", "原漫画提案不能越过停止意图")
		}
		return lockComicMethodAttempt(ctx, tx, run)
	case domain.ResearchMethodProfileV1:
		if retainPaused {
			return invocationError("RESEARCH_MODEL_UNVERIFIABLE", "模型派发不能越过停止意图")
		}
		return lockResearchMethodModel(ctx, tx, run)
	case domain.SeriesAdaptationProfileV1:
		if retainPaused {
			return invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "译稿不能越过原停止意图派发")
		}
		if run.SeriesSound != nil {
			return lockSeriesSound(ctx, tx, run)
		}
		return lockSeriesTranslation(ctx, tx, run)
	case domain.ProductVisualMethodProfileV1:
		if retainPaused {
			return invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "此背景路径不能越过停止意图")
		}
		return lockProductVisualBackground(ctx, tx, run)
	case domain.NarrationMethodProfileV1:
		if run.ResearchMethodModel != nil || retainPaused || run.NarrationMethodSound == nil || run.ProductVisualBackground != nil || run.CharacterMethodMedia != nil || run.StoryMethodMedia != nil || run.StoryMethodSound != nil || run.StoryMethodIdea != nil {
			return invocationError("NARRATION_RUN_UNVERIFIABLE", "原旁白声音缺少固定输入")
		}
		p, e := lockProduction(ctx, tx, d.InvocationID)
		if e != nil {
			return e
		}
		if p.DomainProfile == nil || p.DomainProfile.SchemaVersion != 1 || p.DomainProfile.Kind != d.Kind || p.DomainProfile.InvocationID != p.ID || invocationIdentity(p.Scope) != invocationIdentity(run.Scope) || p.Control != "" {
			return invocationError("NARRATION_RUN_UNVERIFIABLE", "原旁白父计划与运行范围不一致")
		}
		if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
			return e
		}
		if e = validateBranch(ctx, tx, run.Scope, true); e != nil {
			return e
		}
		var allowed bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM narration_method_generations WHERE invocation_id=$1 AND operation_id=$2 AND item_id=$3 AND run_id=$4 AND generation=$5 AND source_digest=$6 AND state IN('queued','running') AND pin=$7::jsonb)`, d.InvocationID, d.OperationID, d.ItemID, run.ID, d.Generation, d.SourceDigest, marshal(run.NarrationMethodSound)).Scan(&allowed)
		if e != nil {
			return e
		}
		if !allowed {
			return invocationError("NARRATION_SOUND_CONFLICT", "原声音的代次或固定输入已变化")
		}
		return (&Repository{}).checkNarrationSoundSourceTx(ctx, tx, run)
	case domain.CharacterMethodProfileV1:
		if run.ResearchMethodModel != nil || run.ProductVisualBackground != nil || run.NarrationMethodSound != nil || retainPaused || run.CharacterMethodMedia == nil || run.StoryMethodIdea != nil || run.StoryMethodMedia != nil || run.StoryMethodSound != nil {
			return invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "原角色运行类型无法核对")
		}
		p, e := lockProduction(ctx, tx, d.InvocationID)
		if e != nil {
			return e
		}
		if p.DomainProfile == nil || p.DomainProfile.Kind != d.Kind || p.DomainProfile.InvocationID != p.ID || invocationIdentity(p.Scope) != invocationIdentity(run.Scope) {
			return invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "原父计划与运行范围不一致")
		}
		if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
			return e
		}
		if e = validateBranch(ctx, tx, run.Scope, true); e != nil {
			return e
		}
		if e = characterMethodLiveTx(ctx, tx, run.Scope, d.InvocationID, nil); e != nil {
			return e
		}
		var allowed bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_generations g JOIN character_method_items i ON i.id=g.item_id JOIN character_method_invocations v ON v.invocation_id=g.invocation_id WHERE g.invocation_id=$1 AND g.operation_id=$2 AND g.item_id=$3 AND g.run_id=$4 AND g.generation=$5 AND g.source_digest=$6 AND g.state IN('queued','running') AND i.generation=g.generation AND i.state IN('queued','running') AND v.source_digest=$6 AND g.frozen=$7::jsonb)`, d.InvocationID, d.OperationID, d.ItemID, run.ID, d.Generation, d.SourceDigest, marshal(run.CharacterMethodMedia)).Scan(&allowed)
		if e != nil {
			return e
		}
		if !allowed {
			return invocationError("PRODUCTION_DOMAIN_CONFLICT", "原阶段、来源或候选已变化，未派发新外部请求")
		}
		if run.CharacterMethodMedia == nil {
			return invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原运行缺少已实现的固定输入")
		}
		return (&Repository{}).checkCharacterMethodMediaTx(ctx, tx, run)
	case "story-short-v1":
		count := 0
		if run.StoryMethodIdea != nil {
			count++
		}
		if run.StoryMethodMedia != nil {
			count++
		}
		if run.StoryMethodSound != nil {
			count++
		}
		if run.ResearchMethodModel != nil || run.ProductVisualBackground != nil || run.NarrationMethodSound != nil || run.CharacterMethodMedia != nil || count != 1 {
			return invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "原故事运行必须固定一种实际输入")
		}
		p, e := lockProduction(ctx, tx, d.InvocationID)
		if e != nil {
			return e
		}
		if p.DomainProfile == nil || p.DomainProfile.Kind != d.Kind || p.DomainProfile.InvocationID != p.ID || invocationIdentity(p.Scope) != invocationIdentity(run.Scope) {
			return invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "原父计划与运行范围不一致")
		}
		if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
			return e
		}
		if e = validateBranch(ctx, tx, run.Scope, true); e != nil {
			return e
		}
		var allowed bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_operations o JOIN story_method_items t ON t.id=o.item_id JOIN story_method_groups g ON g.id=t.group_id JOIN story_method_invocations i ON i.invocation_id=o.invocation_id LEFT JOIN story_method_source_lineage s ON s.id=i.source_head_id WHERE o.id=$1 AND o.invocation_id=$2 AND o.item_id=$3 AND o.run_id=$4 AND o.generation=$5 AND o.source_digest=$6 AND o.state IN ('prepared','running') AND t.run_id=$4 AND t.generation=$5 AND (t.state IN ('queued','running') OR ($7 AND t.state='paused')) AND g.state<>'accepted' AND i.control='' AND now()<i.created_at+make_interval(secs=>(i.budget->>'maxDurationSeconds')::integer) AND COALESCE(s.snapshot_digest,i.initial_source_digest)=$6)`, d.OperationID, d.InvocationID, d.ItemID, run.ID, d.Generation, d.SourceDigest, retainPaused).Scan(&allowed)
		if e != nil {
			return e
		}
		if !allowed {
			return invocationError("PRODUCTION_DOMAIN_CONFLICT", "阶段、来源或停止意图已变化，未派发新外部请求")
		}
		if e = storyMethodLiveTx(ctx, tx, run.Scope, d.InvocationID, nil); e != nil {
			return e
		}
		if run.StoryMethodIdea != nil {
			return checkStoryMethodIdeaTx(ctx, tx, run)
		}
		if run.StoryMethodMedia != nil {
			return (&Repository{}).checkStoryMethodMediaTx(ctx, tx, run)
		}
		if run.StoryMethodSound != nil {
			// Source/document reads use this transaction. Original speech checks
			// already run under the same project lock in PrepareAttempt.
			return checkStoryMethodSoundSourceTx(ctx, tx, run)
		}
		return invocationError("STORY_METHOD_UNVERIFIABLE", "此阶段运行没有已实现的固定输入")
	default:
		return invocationError("PRODUCTION_DOMAIN_UNAVAILABLE", "此领域运行尚无已注册执行器")
	}
}
