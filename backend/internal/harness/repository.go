package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"sync"
	"time"
)

type Repository struct {
	imageBatchCommit           func(context.Context, pgx.Tx) error
	SeriesAssetVerifier        data.SeriesAssetVerifierV1
	SeriesFontVerifier         data.SeriesFontVerifierV1
	InterviewMediaVerifier     data.InterviewMethodMediaVerifier
	NarrationAssets            *assets.Service
	LongVideoMediaVerifier     data.LongVideoMethodMediaVerifier
	NarrationAudioVerifier     data.NarrationMethodAudioVerifier
	ResearchTextLoader         data.ResearchMethodTextLoader
	CharacterImageVerifier     data.CharacterMethodImageVerifier
	ProductVisualAssetVerifier data.ProductVisualAssetVerifier
	Pool                       *pgxpool.Pool
	LoadBrief                  BriefLoader
	LoadBriefTx                BriefTxLoader
	LoadTextRevisionSources    TextRevisionSourceLoader
	PreviewTextRevision        TextRevisionPreviewer
	ReadTextRevisionReceipt    TextRevisionReceiptReader
	LoadStoryOutlineBrief      StoryOutlineBriefLoader
	LoadFilmSource             FilmSourceLoader
	runEvents                  *runEventBroker
	runEventOnce               sync.Once
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{Pool: pool, runEvents: newRunEventBroker()}
}
func marshal(v any) []byte                         { b, _ := json.Marshal(v); return b }
func appendEvent(ctx context.Context, tx pgx.Tx, runID, kind string, payload any) error {
	// Callers lock runtime_runs first: seq allocation is serialized per stream.
	_, err := tx.Exec(ctx, `INSERT INTO runtime_events(event_id,run_id,seq,event_type,payload) SELECT $1,$2,COALESCE(MAX(seq),0)+1,$3,$4 FROM runtime_events WHERE run_id=$2`, uuid.NewString(), runID, kind, marshal(payload))
	if err != nil {
		return err
	}
	// Delivered after COMMIT; wakes SSE listeners in this or other processes.
	_, err = tx.Exec(ctx, `SELECT pg_notify($1, $2)`, runtimeEventNotifyChannel, runID)
	return err
}
func (r *Repository) Create(ctx context.Context, run Run) error {
	if e := validateDecisionRun(run); e != nil {
		return e
	}
	if run.ImageBatch != nil {
		return imageBatchError("IMAGE_BATCH_ADMISSION_REQUIRED", "批次子任务必须从原整批准入入口创建")
	}
	if run.SeriesTranslation != nil || run.SeriesSound != nil {
		return invocationError("PRODUCTION_DOMAIN_ADMISSION_REQUIRED", "译稿只能从原系列适配的完整准入创建")
	}
	if run.LongVideoMethodStructure != nil || run.InterviewMethodProgram != nil || run.ComicMethodStructure != nil || run.ResearchMethodModel != nil || run.ProductVisualBackground != nil || run.NarrationMethodSound != nil || run.ProductionDomain != nil || run.CharacterMethodMedia != nil || run.StoryMethodMedia != nil || run.StoryMethodSound != nil || run.StoryMethodIdea != nil {
		return invocationError("PRODUCTION_DOMAIN_ADMISSION_REQUIRED", "领域运行只能从原方法的专用准入创建")
	}
	if e := validateContextPolicy(run); e != nil {
		return e
	}
	if run.ProtectedImageAdmissionVersion != 0 {
		return &RuntimeError{"IDEMPOTENCY_CONFLICT", "版本化修图必须由原准入入口创建"}
	}
	if run.FilmSelection != nil {
		return &RuntimeError{"FILM_GENERATION_INVALID", "短片制作必须通过专用入口冻结来源"}
	}
	if run.StoryOutlineSelection != nil {
		return &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "叙事起稿必须通过专用入口冻结输入"}
	}
	if run.TextRevisionSelection != nil {
		return &RuntimeError{"TEXT_REVISION_SELECTION_INVALID", "文字选择必须由专用创建入口冻结"}
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = r.createRunTx(ctx, tx, run); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// All ordinary Run admissions share the same transaction-level fences. A
// reviewed personal proposal uses this with its decision transaction so neither
// an approved-without-child gap nor a separate scheduler can arise.
func (r *Repository) createRunTx(ctx context.Context, tx pgx.Tx, run Run) error {
	var e error
	if e = r.lockAgentMediaAdmission(ctx, tx, run); e != nil {
		return e
	}
	if e = lockCanvasAgentAdmission(ctx, tx, run); e != nil {
		return e
	}
	if e = lockCanvasGenerationAdmission(ctx, tx, run); e != nil {
		return e
	}
	if e = rejectTextRunIDReuse(ctx, tx, run.ID); e != nil {
		return e
	}
	if e = checkProjectProduction(ctx, tx, run.Scope); e != nil {
		return e
	}
	if e = r.checkScriptSetterTx(ctx, tx, run); e != nil {
		return e
	}
	if e = lockReferenceFence(ctx, tx, run); e != nil {
		return e
	}
	if e = r.lockMethodCreate(ctx, tx, run); e != nil {
		return e
	}
	if e = r.lockFrozenPrompt(ctx, tx, run, true); e != nil {
		return e
	}
	if len(run.ReferenceInputs) > 0 {
		if run.Modality == "video" {
			if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
				return e
			}
			if e = validateBranch(ctx, tx, run.Scope, true); e != nil {
				return e
			}
			if e = freezeFilmContinuityTx(ctx, tx, &run); e != nil {
				return e
			}
		}
		if e = r.lockReferenceAdmission(ctx, tx, run); e != nil {
			return e
		}
	}
	if e = r.lockSpeechAdmission(ctx, tx, run); e != nil {
		return e
	}
	if e = r.rejectDuplicateSpeech(ctx, tx, run); e != nil {
		return e
	}
	if e = r.lockPersonalImageChild(ctx, tx, run); e != nil {
		return e
	}
	run, e = admitNodeConversationTx(ctx, tx, run)
	if e != nil {
		return e
	}
	if e = r.insertRun(ctx, tx, run); e != nil {
		return e
	}
	if e = persistNodeConversationTurnTx(ctx, tx, run); e != nil {
		return e
	}
	return nil
}

// Shared committed Run/event/outbox insert; all authorization and pinning belongs to the caller transaction.
func (r *Repository) insertRun(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := freezeFilmContinuityTx(ctx, tx, &run); e != nil {
		return e
	}
	// Film image.start may resolve the approved cast/scene set here. The
	// explicit ordinary capability must never silently discard that set.
	if run.ImageCapabilityID == imageGenerateCapability && len(run.ReferenceAssetIDs) != 0 {
		return imageCapabilityError("本镜首帧需要实际人物与场景参考，普通图片能力不能丢弃参考；请选择多参考能力")
	}
	_, e := tx.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'queued',$6)`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, run.SessionID, marshal(run))
	if e != nil {
		return e
	}
	if e = r.persistMethodBinding(ctx, tx, run); e != nil {
		return e
	}
	if e = appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"goal": run.Goal, "scope": run.Scope, "budget": run.Budget, "imageEdit": run.ImageEdit, "progressMode": "indeterminate"}); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind) VALUES($1,'start')`, run.ID)
	if e != nil {
		return e
	}
	return nil
}

type rowScanner interface{ Scan(...any) error }

func scanRun(row rowScanner) (Run, error) {
	var r Run
	var data, result []byte
	e := row.Scan(&r.ID, &r.State, &r.Revision, &r.PlanRevision, &r.Control, &r.Reason, &r.Step, &data, &result, &r.CreatedAt, &r.UpdatedAt)
	if e != nil {
		return r, e
	}
	var saved Run
	if e = json.Unmarshal(data, &saved); e != nil {
		return r, e
	}
	r.Decision, r.DecisionQuote = saved.Decision, saved.DecisionQuote
	r.AgentMedia = saved.AgentMedia
	r.ScriptSetter = saved.ScriptSetter
	r.ImageBatch = saved.ImageBatch
	r.ContextPolicy = saved.ContextPolicy
	r.CouncilReportID = saved.CouncilReportID
	r.CouncilTools = saved.CouncilTools
	r.CanvasAgent = saved.CanvasAgent
	r.CanvasConversation = saved.CanvasConversation
	r.NodeConversation = saved.NodeConversation
	r.CanvasGeneration = saved.CanvasGeneration
	r.SandboxInspection = saved.SandboxInspection
	r.WebRead = saved.WebRead
	r.PersonalAgent = saved.PersonalAgent
	r.PersonalImageProposalID = saved.PersonalImageProposalID
	r.ProductionDomain = saved.ProductionDomain
	r.SeriesTranslation = saved.SeriesTranslation
	r.SeriesSound = saved.SeriesSound
	r.ProductVisualBackground = saved.ProductVisualBackground
	r.CharacterMethodMedia = saved.CharacterMethodMedia
	r.CharacterIdentity = saved.CharacterIdentity
	r.SessionID = saved.SessionID
	r.Scope = saved.Scope
	r.Goal = saved.Goal
	r.Modality = saved.Modality
	r.Mode = saved.Mode
	r.Budget = saved.Budget
	r.Prompt = saved.Prompt
	r.Experiment = saved.Experiment
	r.FrozenPrompt = saved.FrozenPrompt
	r.SkillRef = saved.SkillRef
	r.Method = saved.Method
	r.TextRevisionSelection = saved.TextRevisionSelection
	r.StoryOutlineSelection = saved.StoryOutlineSelection
	r.FilmSelection = saved.FilmSelection
	r.FilmContinuity = saved.FilmContinuity
	r.StoryMethodMedia = saved.StoryMethodMedia
	r.StoryMethodSound = saved.StoryMethodSound
	r.NarrationMethodSound = saved.NarrationMethodSound
	r.StoryMethodIdea = saved.StoryMethodIdea
	r.ResearchMethodModel = saved.ResearchMethodModel
	r.InterviewMethodProgram = saved.InterviewMethodProgram
	r.LongVideoMethodStructure = saved.LongVideoMethodStructure
	r.ComicMethodStructure = saved.ComicMethodStructure
	r.ProtectedImageAdmissionVersion = saved.ProtectedImageAdmissionVersion
	r.Size = saved.Size
	r.ImageEdit = saved.ImageEdit
	r.Text = saved.Text
	r.Speech = saved.Speech
	r.SpeechSegment = saved.SpeechSegment
	r.SpeechAssembly = saved.SpeechAssembly
	r.Video = saved.Video
	r.ProductionTaskID = saved.ProductionTaskID
	r.ProductionGeneration = saved.ProductionGeneration
	r.Brief = saved.Brief
	r.TargetSnapshot = saved.TargetSnapshot
	r.ReferenceInputs, r.ReferenceModel, r.ReferenceConfigurationID, r.ExpectedBriefDigest = saved.ReferenceInputs, saved.ReferenceModel, saved.ReferenceConfigurationID, saved.ExpectedBriefDigest
	r.ReferenceAssetIDs = saved.ReferenceAssetIDs
	r.ReferenceFence = saved.ReferenceFence
	r.ImageCapabilityID, r.ImageReferencePlan = saved.ImageCapabilityID, saved.ImageReferencePlan
	r.ImageCapabilityConfigurationID, r.ImageCapabilityModel = saved.ImageCapabilityConfigurationID, saved.ImageCapabilityModel
	r.ImageProvider, r.ImageProviderModel, r.ImageProviderConfigurationID = saved.ImageProvider, saved.ImageProviderModel, saved.ImageProviderConfigurationID
	_ = json.Unmarshal(result, &r.Result)
	return r, nil
}

const runColumns = `id,state,revision,plan_revision,control,reason,step,data,result,created_at,updated_at`

func (r *Repository) Get(ctx context.Context, id string) (Run, error) {
	return scanRun(r.Pool.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, id))
}
func (r *Repository) List(ctx context.Context, workspace, project string) ([]Run, error) {
	return r.ListBranch(ctx, workspace, project, "")
}
func (r *Repository) ListBranch(ctx context.Context, workspace, project, branch string) ([]Run, error) {
	rows, e := r.Pool.Query(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE workspace_id=$1 AND project_id=$2 AND NOT (data ? 'experiment') AND ($3='' OR data #>> '{scope,branchId}'=$3) ORDER BY created_at DESC LIMIT 100`, workspace, project, branch)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		v, e := scanRun(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *Repository) Transition(ctx context.Context, id string, to State, reason string) (Run, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return Run{}, e
	}
	defer tx.Rollback(ctx)
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, id))
	if e != nil {
		return run, e
	}
	if run.State == to && run.Reason == reason {
		if run.ImageBatch != nil && to.Terminal() {
			_ = tx.Rollback(ctx)
			return run, r.releaseImageBatchStopped(ctx, run)
		}
		return run, nil
	}
	if !TransitionAllowed(run.State, to) {
		return run, &RuntimeError{"STATE_CONFLICT", fmt.Sprintf("Cannot transition %s to %s", run.State, to)}
	}
	if to == Running || to == Queued || to == Succeeded {
		if e = textRevisionReviewFence(ctx, tx, run); e != nil {
			return run, e
		}
		if e = storyOutlineReviewFence(ctx, tx, run); e != nil {
			// A method child may finish only its saved candidate-producing step.
			// This is not approval of the proposal or a request to call the model again.
			allowed, proofErr := storyMethodIdeaCompletionTx(ctx, tx, run, to)
			if proofErr != nil {
				return run, proofErr
			}
			if !allowed {
				return run, e
			}
		}
	}
	if to == Succeeded {
		if e = interviewMethodCompletionTx(ctx, tx, run); e != nil {
			return run, e
		}
		if e = longVideoMethodCompletionTx(ctx, tx, run); e != nil {
			return run, e
		}
		if e = comicMethodCompletionTx(ctx, tx, run); e != nil {
			return run, e
		}
		if e = researchMethodModelCompletionTx(ctx, tx, run); e != nil {
			return run, e
		}
	}
	// Signals and late outputs never undo a persisted stop intent.
	if (to == Running || to == Queued || to == Succeeded) && run.Control != "" {
		return run, &RuntimeError{"CONTROL_PENDING", "A stop or pause intent prevents admission"}
	}
	_, e = tx.Exec(ctx, `UPDATE runtime_runs SET state=$2,reason=$3,revision=revision+1,updated_at=now() WHERE id=$1 AND revision=$4`, id, to, reason, run.Revision)
	if e != nil {
		return run, e
	}
	if e = appendEvent(ctx, tx, id, "run.state_changed", map[string]any{"from": run.State, "to": to, "reason": reason}); e != nil {
		return run, e
	}
	if e = tx.Commit(ctx); e != nil {
		return run, e
	}
	if run.ImageBatch != nil && to.Terminal() {
		if e = r.releaseImageBatchStopped(ctx, run); e != nil {
			return run, e
		}
	}
	return r.Get(ctx, id)
}
func (r *Repository) AcceptInput(ctx context.Context, in Input) (Input, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return in, e
	}
	defer tx.Rollback(ctx)
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, in.RunID))
	if e != nil {
		return in, e
	}
	if claimsCreationSkillProtocol(run.Goal) && (in.Kind == "steer" || in.Kind == "material") {
		return in, &RuntimeError{"CREATION_SKILL_INPUT_IMMUTABLE", "原创作技能的目标和材料已经固定；请保留原任务记录，另行明确生成新候选。"}
	}
	if run.ProductionDomain != nil {
		return in, invocationError("PRODUCTION_DOMAIN_INPUT_REQUIRED", "请从原方法阶段核对和操作，不能单独改写其 Run")
	}
	if bound, err := invocationForRun(ctx, tx, run); err != nil {
		return in, err
	} else if bound != nil {
		return in, invocationError("METHOD_INVOCATION_INPUT_REQUIRED", "请从原方法阶段核对和操作，不能单独改写其 Run")
	}
	var existingRun, kind, text string
	var expected int64
	e = tx.QueryRow(ctx, `SELECT run_id,kind,text,expected_plan_revision FROM runtime_inputs WHERE message_id=$1`, in.MessageID).Scan(&existingRun, &kind, &text, &expected)
	if e == nil {
		if existingRun != in.RunID || kind != in.Kind || text != in.Text || expected != in.ExpectedPlanRevision {
			return in, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Message id was already used with another payload"}
		}
		if run.ImageBatch != nil {
			_ = tx.Rollback(ctx)
			if kind == "cancel" {
				if err := r.releaseImageBatchStopped(ctx, run); err != nil {
					return in, err
				}
			}
		}
		return r.Input(ctx, in.MessageID)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return in, e
	}
	if run.State.Terminal() {
		return in, &RuntimeError{"RUN_TERMINAL", "Create a follow-up run; terminal runs are immutable"}
	}
	if in.ExpectedPlanRevision != run.PlanRevision {
		return in, &RuntimeError{"PLAN_SUPERSEDED", "Refresh the current plan before sending this input"}
	}
	switch in.Kind {
	case "pause", "resume", "cancel", "steer", "material":
	default:
		return in, &RuntimeError{"INPUT_KIND_INVALID", "Use pause, resume, cancel, steer or material"}
	}
	if (run.PersonalAgent != nil || run.PersonalImageProposalID != "") && (in.Kind == "steer" || in.Kind == "material") {
		return in, personalError("PERSONAL_INPUT_IMMUTABLE", "请在原对话新建请求，不改写已冻结的个人任务")
	}
	if (run.CanvasAgent != nil || run.CanvasGeneration != nil) && (in.Kind == "steer" || in.Kind == "material") {
		return in, &RuntimeError{"CANVAS_AGENT_INPUT_IMMUTABLE", "请在画布对话中发送新要求，原任务只核对、暂停、继续或取消"}
	}
	if run.NodeConversation != nil && (in.Kind == "steer" || in.Kind == "material") {
		return in, nodeError("NODE_CONVERSATION_INPUT_IMMUTABLE", "请在原对话显式发送新一轮，已受理的要求与任务输入保持不变")
	}
	if run.SandboxInspection != nil && (in.Kind == "steer" || in.Kind == "material") {
		return in, sandboxError("SANDBOX_INPUT_IMMUTABLE", "检查来源已经固定；新的材料请明确新建检查")
	}
	if (in.Kind == "steer" || in.Kind == "material") && strings.TrimSpace(in.Text) == "" {
		return in, &RuntimeError{"INPUT_REQUIRED", "Input text is required"}
	}
	if (run.ImageBatch != nil || run.AgentMedia != nil || run.ProtectedImageAdmissionVersion != 0 || run.FilmSelection != nil || run.Modality == "speech" || run.Modality == "video" || run.Decision != nil || run.SpeechAssembly != nil || len(run.ReferenceInputs) > 0) && (in.Kind == "steer" || in.Kind == "material") {
		return in, &RuntimeError{"MEDIA_INPUT_IMMUTABLE", "引用制作、语音和视频按冻结输入与参数执行；修改内容请明确创建新制作，原票据只用于取回原结果"}
	}
	if in.Kind == "resume" || in.Kind == "material" || in.Kind == "steer" {
		if e = textRevisionReviewFence(ctx, tx, run); e != nil {
			return in, e
		}
	}
	if run.StoryOutlineSelection != nil {
		if in.Kind == "steer" || in.Kind == "material" {
			return in, &RuntimeError{"STORY_OUTLINE_SELECTION_IMMUTABLE", "原想法、简报与预算已经固定；新意图请明确新建"}
		}
		if in.Kind == "resume" {
			if e = storyOutlineReviewFence(ctx, tx, run); e != nil {
				return in, e
			}
		}
	}
	if run.TextRevisionSelection != nil && (in.Kind == "steer" || in.Kind == "material") {
		return in, &RuntimeError{"TEXT_REVISION_SELECTION_IMMUTABLE", "文字提案按原固定选择与目的执行；新意图请创建新 Run"}
	}
	if in.Kind == "resume" && run.State != Paused && run.State != WaitingInput && run.State != Interrupted {
		return in, &RuntimeError{"RESUME_INVALID", "Only paused, waiting-input or interrupted runs can resume"}
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,$3,$4,$5)`, in.MessageID, in.RunID, in.Kind, in.Text, in.ExpectedPlanRevision)
	if e != nil {
		return in, e
	}
	// An intent stops new side effects immediately, even while Signal delivery is unavailable.
	if in.Kind == "pause" || in.Kind == "cancel" || in.Kind == "steer" {
		control := in.Kind
		if run.Control == "cancel" {
			control = "cancel"
		}
		_, e = tx.Exec(ctx, `UPDATE runtime_runs SET control=$2,revision=revision+1,updated_at=now() WHERE id=$1`, in.RunID, control)
		if e != nil {
			return in, e
		}
	}
	if e = appendEvent(ctx, tx, in.RunID, "input.received", in); e != nil {
		return in, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal',$2)`, in.RunID, in.MessageID)
	if e != nil {
		return in, e
	}
	if e = tx.Commit(ctx); e != nil {
		return in, e
	}
	if run.ImageBatch != nil && in.Kind == "cancel" {
		if e = r.releaseImageBatchStopped(ctx, run); e != nil {
			return in, e
		}
	}
	return r.Input(ctx, in.MessageID)
}
func (r *Repository) Input(ctx context.Context, id string) (Input, error) {
	var v Input
	e := r.Pool.QueryRow(ctx, `SELECT message_id,run_id,kind,text,expected_plan_revision,receipt,reason,received_at,applied_at FROM runtime_inputs WHERE message_id=$1`, id).Scan(&v.MessageID, &v.RunID, &v.Kind, &v.Text, &v.ExpectedPlanRevision, &v.Receipt, &v.Reason, &v.ReceivedAt, &v.AppliedAt)
	return v, e
}
func (r *Repository) Inputs(ctx context.Context, id string) ([]Input, error) {
	rows, e := r.Pool.Query(ctx, `SELECT message_id,run_id,kind,text,expected_plan_revision,receipt,reason,received_at,applied_at FROM runtime_inputs WHERE run_id=$1 ORDER BY received_at,message_id`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Input{}
	for rows.Next() {
		var v Input
		if e = rows.Scan(&v.MessageID, &v.RunID, &v.Kind, &v.Text, &v.ExpectedPlanRevision, &v.Receipt, &v.Reason, &v.ReceivedAt, &v.AppliedAt); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *Repository) ApplyInputs(ctx context.Context, id string) (Run, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return Run{}, e
	}
	defer tx.Rollback(ctx)
	run, e := applyRuntimeInputsTx(ctx, tx, id)
	if e != nil {
		return run, e
	}
	if e = tx.Commit(ctx); e != nil {
		return run, e
	}
	return r.Get(ctx, id)
}
func applyRuntimeInputsTx(ctx context.Context, tx pgx.Tx, id string) (Run, error) {
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, id))
	if e != nil {
		return run, e
	}
	rows, e := tx.Query(ctx, `SELECT message_id,kind,text,expected_plan_revision FROM runtime_inputs WHERE run_id=$1 AND receipt='received' ORDER BY received_at,message_id`, id)
	if e != nil {
		return run, e
	}
	pending := []Input{}
	for rows.Next() {
		var in Input
		if e = rows.Scan(&in.MessageID, &in.Kind, &in.Text, &in.ExpectedPlanRevision); e != nil {
			rows.Close()
			return run, e
		}
		pending = append(pending, in)
	}
	rows.Close()
	for _, in := range pending {
		receipt, reason := "applied", "Applied at a safe step boundary; submitted requests are unchanged."
		if run.State.Terminal() {
			receipt = "rejected"
			reason = "Run is terminal"
		} else if in.ExpectedPlanRevision != run.PlanRevision {
			receipt = "superseded"
			reason = "The input targets an older plan revision"
		} else if claimsCreationSkillProtocol(run.Goal) && (in.Kind == "steer" || in.Kind == "material") {
			receipt, reason = "rejected", "CREATION_SKILL_INPUT_IMMUTABLE: 原创作技能的目标和材料不能由排队输入改写"
		} else if run.NodeConversation != nil && (in.Kind == "steer" || in.Kind == "material") {
			receipt, reason = "rejected", "NODE_CONVERSATION_INPUT_IMMUTABLE: 已受理的对话原文和任务输入不能由排队输入改写"
		} else if (run.CanvasAgent != nil || run.CanvasGeneration != nil) && (in.Kind == "steer" || in.Kind == "material") {
			receipt, reason = "rejected", "CANVAS_AGENT_INPUT_IMMUTABLE: 原画布任务输入已经固定"
		} else if run.SandboxInspection != nil && (in.Kind == "steer" || in.Kind == "material") {
			receipt, reason = "rejected", "SANDBOX_INPUT_IMMUTABLE: 检查来源已固定，请明确新建检查"
		} else if run.AgentMedia != nil && (in.Kind == "steer" || in.Kind == "material") {
			receipt, reason = "rejected", "MEDIA_INPUT_IMMUTABLE: 原岗位媒体制作输入已经固定"
		} else if run.ImageBatch != nil && (in.Kind == "steer" || in.Kind == "material") {
			receipt, reason = "rejected", "IMAGE_BATCH_INPUT_IMMUTABLE: 原批次图片请求已经固定"
		} else if run.ProtectedImageAdmissionVersion != 0 && (in.Kind == "steer" || in.Kind == "material") {
			receipt, reason = "rejected", "MEDIA_INPUT_IMMUTABLE: 原局部修图请求已经固定"
		} else if run.StoryOutlineSelection != nil && (in.Kind == "resume" || in.Kind == "material" || in.Kind == "steer") && (in.Kind != "resume" || storyOutlineReviewFence(ctx, tx, run) != nil) {
			receipt, reason = "rejected", "STORY_OUTLINE_REVIEW_REQUIRED: 普通输入不会确认提案或改变原意图"
		} else if run.TextRevisionSelection != nil && (in.Kind == "resume" || in.Kind == "material" || in.Kind == "steer") && (in.Kind != "resume" || textRevisionReviewFence(ctx, tx, run) != nil) {
			receipt, reason = "rejected", "TEXT_REVISION_REVIEW_REQUIRED: 原文字提案不能由普通输入确认"
		} else {
			switch in.Kind {
			case "cancel":
				run.Control = "cancel"
			case "pause":
				if run.Control != "cancel" {
					run.Control = "pause"
				}
			case "resume":
				if run.Control != "cancel" {
					run.Control = ""
					if run.State == Paused || run.State == WaitingInput || run.State == Interrupted {
						run.State = Queued
						run.Reason = ""
					}
				}
			case "steer":
				run.Goal = in.Text
				run.PlanRevision++
				if run.Control == "steer" {
					run.Control = ""
				}
			case "material":
				run.Goal += "\n\nSupplementary material: " + in.Text
			}
		}
		_, e = tx.Exec(ctx, `UPDATE runtime_inputs SET receipt=$2,reason=$3,applied_at=now() WHERE message_id=$1`, in.MessageID, receipt, reason)
		if e != nil {
			return run, e
		}
		if e = appendEvent(ctx, tx, id, "input."+receipt, map[string]any{"messageId": in.MessageID, "kind": in.Kind, "reason": reason, "planRevision": run.PlanRevision}); e != nil {
			return run, e
		}
	}
	if len(pending) > 0 {
		_, e = tx.Exec(ctx, `UPDATE runtime_runs SET data=$2,state=$3,control=$4,plan_revision=$5,revision=revision+1,reason=$6,updated_at=now() WHERE id=$1`, id, marshal(run), run.State, run.Control, run.PlanRevision, run.Reason)
		if e != nil {
			return run, e
		}
	}
	return run, nil
}
func (r *Repository) Events(ctx context.Context, id string, after int64) ([]Event, error) {
	rows, e := r.Pool.Query(ctx, `SELECT event_id,event_type,schema_version,run_id,seq,occurred_at,payload FROM runtime_events WHERE run_id=$1 AND seq>$2 ORDER BY seq LIMIT 500`, id, after)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var v Event
		if e = rows.Scan(&v.ID, &v.Type, &v.SchemaVersion, &v.RunID, &v.Seq, &v.OccurredAt, &v.Payload); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *Repository) Attempt(ctx context.Context, op string) (Attempt, error) {
	var a Attempt
	var req, result, render, errData []byte
	e := r.Pool.QueryRow(ctx, `SELECT operation_id,run_id,step,status,request,render,result,error FROM runtime_attempts WHERE operation_id=$1`, op).Scan(&a.OperationID, &a.RunID, &a.Step, &a.Status, &req, &render, &result, &errData)
	if e != nil {
		return a, e
	}
	_ = json.Unmarshal(req, &a.Request)
	_ = json.Unmarshal(render, &a.Render)
	_ = json.Unmarshal(result, &a.Result)
	if len(errData) > 0 {
		_ = json.Unmarshal(errData, &a.Error)
	}
	return a, nil
}
func (r *Repository) PrepareAttempt(ctx context.Context, run Run, a Attempt) (bool, error) {
	if run.PersonalAgent != nil {
		return r.preparePersonalAttempt(ctx, run, a)
	}
	if run.InterviewMethodProgram != nil {
		ctx = r.interviewSourceContext(ctx)
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return false, e
	}
	defer tx.Rollback(ctx)
	// Freeze the user's original reference versions again at the first dispatch
	if e = lockImageBatchFirstAttempt(ctx, tx, run, a); e != nil {
		return false, e
	}
	// admission, before any attempt/budget record. Existing attempt identities
	// remain receipt/reconciliation paths and must never become a new dispatch.
	if run.ReferenceFence != nil || run.FilmContinuity != nil {
		var existing bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE operation_id=$1)`, a.OperationID).Scan(&existing); e != nil {
			return false, e
		}
		if !existing {
			if e = lockReferenceFence(ctx, tx, run); e != nil {
				return false, e
			}
			if run.ReferenceFence == nil {
				if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
					return false, e
				}
				if e = validateBranch(ctx, tx, run.Scope, true); e != nil {
					return false, e
				}
			}
			if e = checkFilmPropDispatchTx(ctx, tx, run); e != nil {
				return false, e
			}
		}
	}
	if e = lockProductionDomainAttempt(r.seriesSourceContext(r.researchSourceContext(r.narrationSourceContext(r.characterMethodSourceContext(ctx)))), tx, run); e != nil {
		return false, e
	}
	if run.ContextPolicy != nil {
		if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
			return false, e
		}
	}
	if e = lockInvocationAttempt(ctx, tx, run); e != nil {
		return false, e
	}
	if e = lockCreativeAttempt(ctx, tx, run); e != nil {
		return false, e
	}
	if run.Brief != nil && r.LoadBriefTx != nil {
		// Existing receipts are recovered by Activities before PrepareAttempt.
		// Every caller reaching this write path locks project/member before Run,
		// including a concurrent same-operation PrepareAttempt race.
		if e = data.CheckProjectTx(ctx, tx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, run.Scope.ProjectID); e != nil {
			return false, e
		}
	}
	// Match memory mutation lock order before locking the Run; forgetting also
	// purges Run payloads in the same transaction.
	if run.ContextPolicy != nil || a.Render.MemoryRetrieval != nil || len(a.Render.MemoryHistoryRetrievals) > 0 {
		if e = memoryReadAuthority(ctx, tx, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID); e != nil {
			return false, e
		}
		if e = lockMemoryProjectTx(ctx, tx, run.Scope.WorkspaceID, run.Scope.ProjectID); e != nil {
			return false, e
		}
	}

	current, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if e != nil {
		return false, e
	}
	if !reflect.DeepEqual(current.AgentMedia, run.AgentMedia) {
		return false, agentMediaError("BINDING_CONFLICT", "原岗位媒体绑定不能被替换")
	}
	if !reflect.DeepEqual(current.ScriptSetter, run.ScriptSetter) {
		return false, &RuntimeError{"SCRIPT_SETTER_BINDING_CONFLICT", "原设定绑定不能被替换"}
	}
	if e = validateSetterAttempt(current, a); e != nil {
		return false, e
	}
	if !reflect.DeepEqual(current.ImageBatch, run.ImageBatch) {
		return false, imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "原批次绑定不能被替换")
	}
	if e = r.lockAgentMediaAttempt(ctx, tx, current, a); e != nil {
		return false, e
	}
	if !reflect.DeepEqual(current.ReferenceFence, run.ReferenceFence) || current.ReferenceFence != nil && (!reflect.DeepEqual(current.Scope, run.Scope) || !reflect.DeepEqual(current.ReferenceAssetIDs, run.ReferenceAssetIDs)) {
		return false, referenceFenceError()
	}
	if current.CouncilReportID != "" {
		if validateCouncilRun(current) != nil || current.CouncilReportID != run.CouncilReportID || !reflect.DeepEqual(current.CouncilTools, run.CouncilTools) || !sameCouncilTools(a.Request.Tools, councilToolSchemas(current, a.Step)) {
			return false, &RuntimeError{"COUNCIL_SCOPE_INVALID", "原观测版本或实际工具白名单已改变"}
		}
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,93212))`, current.CouncilReportID); e != nil {
			return false, e
		}
		var authorizedReport string
		e = tx.QueryRow(ctx, `SELECT r.id FROM council_reports r JOIN council_configs c ON c.workspace_id=r.workspace_id JOIN memberships m ON m.workspace_id=r.workspace_id AND m.user_id=r.actor_id WHERE r.id=$1 AND r.workspace_id=$2 AND r.actor_id=$3 AND m.role='owner' AND m.disabled_at IS NULL AND r.document->>'state'='running' AND r.document->>'projectId'=$4 AND r.document->>'branchId'=$5 AND c.document->>'aiEnabled'='true' AND (COALESCE(r.document->'developmentAction','null'::jsonb)='null'::jsonb OR (c.document->>'executionEnabled'='true' AND EXISTS(SELECT 1 FROM council_reports original CROSS JOIN LATERAL jsonb_array_elements(COALESCE(original.document->'actions','[]'::jsonb)) selected(action) WHERE original.workspace_id=r.workspace_id AND original.actor_id=r.actor_id AND original.id::text=r.document->'developmentAction'->>'reportId' AND selected.action->>'id'=r.document->'developmentAction'->>'actionId' AND selected.action->>'status' IN ('proposed','accepted','in_progress') AND selected.action->'execution'->>'id'=r.document->'developmentAction'->>'executionId' AND selected.action->'execution'->>'state' IN ('queued','running') FOR SHARE OF original))) FOR SHARE OF r,c,m`, current.CouncilReportID, current.Scope.WorkspaceID, current.Scope.ActorID, current.Scope.ProjectID, current.Scope.BranchID).Scan(&authorizedReport)
		if errors.Is(e, pgx.ErrNoRows) {
			return false, &RuntimeError{"AUTH_REVOKED", "智囊团执行授权已改变，未创建新派发"}
		}
		if e != nil {
			return false, e
		}
		var used, ceiling int
		e = tx.QueryRow(ctx, `WITH r AS(SELECT document d FROM council_reports WHERE id::text=$1 AND workspace_id=$2),b AS(SELECT d,CASE WHEN d->'config'->>'observationVersion'='3' AND d->'config'->>'productTeamTier'='full' THEN 28 WHEN d->'config'->>'observationVersion'='3' THEN 13 WHEN d->'config'->>'observationVersion'='2' THEN 21 ELSE 14 END n FROM r) SELECT (SELECT count(*) FROM runtime_attempts a JOIN runtime_runs t ON t.id=a.run_id WHERE t.data->>'councilReportId'=$1 AND a.operation_id<>$3),CASE WHEN d->'config'->>'observationVersion'='3' THEN (d->'config'->>'maxModelCalls')::integer ELSE n+CASE WHEN d->'repairAuthorization' IS NOT NULL THEN LEAST(2,(d->'repairAuthorization'->>'maxRepairs')::integer) ELSE LEAST(2,GREATEST(0,(d->'config'->>'maxModelCalls')::integer-n)) END END FROM b`, current.CouncilReportID, current.Scope.WorkspaceID, a.OperationID).Scan(&used, &ceiling)
		if e != nil {
			return false, e
		}
		if used >= ceiling {
			return false, &RuntimeError{"BUDGET_BLOCKED", "日报模型调用上限已用尽，未知原回执仍保留"}
		}
	}
	if !reflect.DeepEqual(current.SeriesTranslation, run.SeriesTranslation) {
		return false, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿材料不可替换")
	}
	if e = validateCanvasAgentAttempt(current, run, a); e != nil {
		return false, e
	}
	if !reflect.DeepEqual(current.CanvasGeneration, run.CanvasGeneration) {
		return false, &RuntimeError{"CANVAS_GENERATION_BINDING_CONFLICT", "原图片提案绑定不能替换"}
	}
	if e = lockCanvasVisionAttempt(ctx, tx, current, a); e != nil {
		return false, e
	}
	if !reflect.DeepEqual(current.SeriesSound, run.SeriesSound) {
		return false, invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音资料不可替换")
	}
	if current.SeriesSound != nil {
		if e = validateSeriesSoundAttempt(current, a); e != nil {
			return false, e
		}
	}
	if current.SeriesTranslation != nil {
		if e = validateSeriesTranslationAttempt(current, a); e != nil {
			return false, e
		}
	}
	if !reflect.DeepEqual(current.LongVideoMethodStructure, run.LongVideoMethodStructure) || !reflect.DeepEqual(current.InterviewMethodProgram, run.InterviewMethodProgram) || !reflect.DeepEqual(current.ComicMethodStructure, run.ComicMethodStructure) || !reflect.DeepEqual(current.ResearchMethodModel, run.ResearchMethodModel) || !reflect.DeepEqual(current.NarrationMethodSound, run.NarrationMethodSound) || !reflect.DeepEqual(current.ProductVisualBackground, run.ProductVisualBackground) || !reflect.DeepEqual(current.ProductionDomain, run.ProductionDomain) || !reflect.DeepEqual(current.CharacterMethodMedia, run.CharacterMethodMedia) || !reflect.DeepEqual(current.StoryMethodMedia, run.StoryMethodMedia) || !reflect.DeepEqual(current.StoryMethodSound, run.StoryMethodSound) || !reflect.DeepEqual(current.StoryMethodIdea, run.StoryMethodIdea) {
		return false, invocationError("PRODUCTION_DOMAIN_UNVERIFIABLE", "原领域运行资料不允许替换")
	}
	if e = validateDecisionAttempt(current, run, a); e != nil {
		return false, e
	}
	if !reflect.DeepEqual(current.ContextPolicy, run.ContextPolicy) {
		return false, contextError("CONTEXT_POLICY_INVALID", "原运行策略不允许替换")
	}
	if current.ContextPolicy != nil && (!reflect.DeepEqual(current.Scope, run.Scope) || current.SessionID != run.SessionID) {
		return false, contextError("CONTEXT_SCOPE_CONFLICT", "当前权限校验必须属于原运行范围与操作者")
	}

	if current.Control != "" || current.State != Running {
		return false, &RuntimeError{"CONTROL_PENDING", "New provider calls are stopped"}
	}
	if current.PlanRevision != run.PlanRevision {
		return false, &RuntimeError{"PLAN_SUPERSEDED", "Recompile the updated plan"}
	}
	if e = r.admitExperimentAttempt(ctx, tx, current, a); e != nil {
		return false, e
	}
	// Project aggregate lock precedes entity locks, matching domain commands.
	if e = checkProjectProduction(ctx, tx, current.Scope); e != nil {
		return false, e
	}
	if e = r.checkScriptSetterTx(ctx, tx, current); e != nil {
		return false, e
	}
	if e = checkFilmContinuityAttemptTx(ctx, tx, current, a); e != nil {
		return false, e
	}
	if e = checkImageCapabilityAttempt(ctx, tx, current, a); e != nil {
		return false, e
	}
	if e = r.lockPersonalImageChild(ctx, tx, current); e != nil {
		return false, e
	}
	if e = r.lockFrozenPrompt(ctx, tx, current, false); e != nil {
		return false, e
	}
	if e = r.lockFilmAdmission(ctx, tx, current); e != nil {
		return false, e
	}
	if current.ProtectedImageAdmissionVersion != 0 {
		admission, e := scanRunAdmission(tx.QueryRow(ctx, `SELECT `+runAdmissionColumns+` FROM runtime_run_admissions WHERE run_id=$1`, current.ID))
		if e != nil {
			return false, runAdmissionUnavailable()
		}
		if e = verifyAdmittedRun(admission, current); e != nil {
			return false, e
		}
		pinned, e := pinImageEdit(ctx, tx, current.Scope, current.ImageEdit.ImageEditRequest, true)
		if e != nil {
			return false, e
		}
		pinned.ProviderPlan = current.ImageEdit.ProviderPlan
		if !pinned.ProviderPlan.Valid() || !reflect.DeepEqual(pinned, current.ImageEdit) {
			return false, &RuntimeError{"IMAGE_EDIT_SOURCE_CHANGED", "实际来源在派发前变化"}
		}
		edit := a.Request.ImageEdit
		if edit == nil || edit.SourceSHA256 != pinned.SourceSHA256 || edit.MaskSHA256 != pinned.MaskSHA256 || edit.Width != pinned.Width || edit.Height != pinned.Height || edit.Recipe != gateway.ImageEditRecipe {
			return false, &RuntimeError{"IMAGE_EDIT_INVALID", "派发请求缺少原固定来源与蒙版"}
		}
		if pinned.ProviderPlan != nil {
			if !reflect.DeepEqual(edit.ProviderPlan, pinned.ProviderPlan) || a.MethodConfigurationID != pinned.ProviderPlan.ConfigurationDigest || len(a.Request.Messages) != 1 || a.Request.Messages[0].Role != "user" || a.Request.Messages[0].Content != current.Goal || len(a.Request.Tools) != 0 || a.Request.Reference != nil || a.Request.Speech != nil || a.Request.Video != nil {
				return false, &RuntimeError{"IMAGE_EDIT_INVALID", "本次编辑的固定服务与完整作者说明不一致。"}
			}
		} else if edit.ProviderPlan != nil {
			return false, &RuntimeError{"IMAGE_EDIT_CONFIGURATION_CHANGED", "旧任务不能静默切换编辑供应商。"}
		}
		if a.Step != 1 || a.RunID != current.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", current.ID, 1) || a.Request.Count != 1 || a.Request.Modality != "image" || a.Request.Size != current.Size || a.Request.MaxOutputTokens != current.Budget.MaxOutputTokens {
			return false, &RuntimeError{"IMAGE_EDIT_INVALID", "原修图只授权固定的一张输出"}
		}
	}
	if current.InterviewMethodProgram != nil {
		if e = validateInterviewMethodRequest(current, a); e != nil {
			return false, e
		}
		if a.MethodConfigurationID != current.InterviewMethodProgram.ConfigurationID {
			return false, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际请求配置与原访谈配置不同")
		}
	}
	if current.LongVideoMethodStructure != nil {
		if e = validateLongVideoMethodRequest(current, a); e != nil {
			return false, e
		}
		if a.MethodConfigurationID != current.LongVideoMethodStructure.ConfigurationID {
			return false, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际请求配置与原长片配置不同")
		}
	}
	if current.ComicMethodStructure != nil {
		if e = validateComicMethodRequest(current, a); e != nil {
			return false, e
		}
		if a.MethodConfigurationID != current.ComicMethodStructure.ConfigurationID {
			return false, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际请求配置与原漫画配置不同")
		}
	}
	if current.ResearchMethodModel != nil {
		if e = validateResearchMethodModelAttempt(current, a); e != nil {
			return false, e
		}
	}
	if current.ProductVisualBackground != nil {
		if e = validateProductVisualBackgroundAttempt(current, a); e != nil {
			return false, e
		}
	}
	if e = validateStoryReferenceAttempt(current, a); e != nil {
		return false, e
	}
	if current.StoryMethodMedia != nil {
		if !reflect.DeepEqual(current.StoryMethodMedia, run.StoryMethodMedia) {
			return false, invocationError("STORY_METHOD_UNVERIFIABLE", "派发不可替换原媒体输入")
		}
		if a.Step != 1 || a.RunID != current.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", current.ID, 1) || a.Request.OperationID != a.OperationID || a.Request.Count != 1 || a.Request.Modality != current.Modality || a.Request.Size != current.Size || a.Request.MaxOutputTokens != current.Budget.MaxOutputTokens || !reflect.DeepEqual(a.Request.Video, current.Video) || a.Request.Speech != nil || a.Request.ImageEdit != nil || len(a.Request.Tools) != 0 {
			return false, invocationError("STORY_METHOD_MEDIA_INVALID", "原媒体只授权一次完整固定输出")
		}
		if len(current.ReferenceInputs) == 0 && a.Request.Reference != nil {
			return false, invocationError("STORY_METHOD_MEDIA_INVALID", "未授权附加参考")
		}
		if len(current.ReferenceInputs) > 0 {
			ref := current.ReferenceInputs[0]
			if a.Request.Reference == nil || a.Request.Reference.MIME != ref.MIME || int64(len(a.Request.Reference.Data)) != ref.Size || imageHash(a.Request.Reference.Data) != ref.SHA256 {
				return false, invocationError("STORY_METHOD_MEDIA_INVALID", "派发参考字节与原输入不一致")
			}
		}
	}
	if current.StoryMethodSound != nil {
		if !reflect.DeepEqual(current.StoryMethodSound, run.StoryMethodSound) || a.Step != 1 || a.RunID != current.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", current.ID, 1) || a.Request.OperationID != a.OperationID || a.Request.Count != 1 || a.Request.Modality != current.Modality || a.Request.MaxOutputTokens != current.Budget.MaxOutputTokens || !reflect.DeepEqual(a.Request.Speech, current.Speech) || a.Request.Reference != nil || a.Request.ImageEdit != nil || a.Request.Video != nil || len(a.Request.Tools) != 0 {
			return false, invocationError("STORY_METHOD_SOUND_INVALID", "原声音只授权一次完整固定输出")
		}
	}
	if current.NarrationMethodSound != nil {
		if !reflect.DeepEqual(current.NarrationMethodSound, run.NarrationMethodSound) || a.Step != 1 || a.RunID != current.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", current.ID, 1) || a.Request.OperationID != a.OperationID || a.Request.Count != 1 || a.Request.Modality != current.Modality || a.Request.MaxOutputTokens != current.Budget.MaxOutputTokens || !reflect.DeepEqual(a.Request.Speech, current.Speech) || a.Request.Reference != nil || a.Request.ImageEdit != nil || a.Request.Video != nil || len(a.Request.Tools) != 0 {
			return false, invocationError("NARRATION_SOUND_INVALID", "原声音只授权一次完整固定输出")
		}
	}
	if current.FilmSelection != nil && (a.Step != 1 || a.RunID != current.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", current.ID, 1) || a.Request.Count != 1 || a.Request.Modality != current.Modality) {
		return false, &RuntimeError{"FILM_GENERATION_INVALID", "制作只允许原身份的一次固定步骤"}
	}
	if e = r.lockSpeechAdmission(ctx, tx, current); e != nil {
		return false, e
	}
	if len(current.ReferenceInputs) > 0 {
		if e = r.lockReferenceAdmission(ctx, tx, current); e != nil {
			return false, e
		}
	}
	if e = validateBranch(ctx, tx, current.Scope, true); e != nil {
		return false, e
	}
	if current.TextRevisionSelection != nil {
		if e = lockTextRevisionAuthority(ctx, tx, current.Scope); e != nil {
			return false, e
		}
		if e = current.TextRevisionSelection.validate(); e != nil {
			return false, e
		}
		if e = textRevisionReviewFence(ctx, tx, current); e != nil {
			return false, e
		}
	}
	if current.StoryOutlineSelection != nil {
		if e = lockTextRevisionAuthority(ctx, tx, current.Scope); e != nil {
			return false, e
		}
		if e = validateStoryOutlineRun(current); e != nil {
			return false, e
		}
		if e = storyOutlineReviewFence(ctx, tx, current); e != nil {
			return false, e
		}
		if a.Step != 1 || a.RunID != current.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", current.ID, 1) || !reflect.DeepEqual(a.Request.Tools, ToolSchemas(current.Scope)) {
			return false, &RuntimeError{"STORY_OUTLINE_SINGLE_STEP", "叙事提案只允许原身份的一次类型化模型步骤"}
		}
	}
	if current.Brief != nil {
		// Domain commands lock the project aggregate before changing Brief or
		// source facts. Hold a shared lock through request admission.
		var projectID string
		if e = tx.QueryRow(ctx, `SELECT id FROM projects WHERE id::text=$1 AND workspace_id::text=$2 FOR SHARE`, current.Scope.ProjectID, current.Scope.WorkspaceID).Scan(&projectID); e != nil {
			return false, e
		}
		if current.ImageBatch != nil && r.LoadBriefTx == nil {
			e = checkImageBatchBriefTx(ctx, tx, current)
		} else {
			e = r.checkBriefTx(ctx, tx, current)
		}
		if e != nil {
			return false, e
		}
	}
	if isCollaborationRun(current) {
		if e = r.reserveCollaborationAttemptTx(ctx, tx, current, a); e != nil {
			return false, e
		}
	} else if isDramaAgentRun(current) {
		// PrepareAttempt already owns the Production lock. Re-enter the gate
		// using this transaction instead of waiting on ourselves via the pool.
		if e = r.checkDramaRunTx(ctx, tx, current); e != nil {
			return false, e
		}
	} else if current.ProductionTaskID != "" {
		if e = r.CheckProductionAdmission(ctx, current); e != nil {
			return false, e
		}
		bound, err := checkInvocationStageTx(ctx, tx, current, a.MethodConfigurationID)
		if err != nil {
			return false, err
		}
		if bound != nil && (a.Step != 1 || a.OperationID != fmt.Sprintf("%s-step-%04d", current.ID, 1) || a.RunID != current.ID || a.Request.Count != 1 || len(a.Request.Tools) != 0 || a.Request.Modality != current.Modality) {
			return false, invocationError("METHOD_STAGE_SINGLE_OPERATION_REQUIRED", "固定方法阶段只能派发原身份的一次操作")
		}
	}
	if current.ImageEdit != nil && current.ImageEdit.SourceTakeID != "" {
		if len(current.Scope.ObjectIDs) != 1 {
			return false, &RuntimeError{"EDIT_TARGET_REQUIRED", "Image editing requires one frozen target"}
		}
		var revision int64
		e = tx.QueryRow(ctx, `SELECT revision FROM takes WHERE id::text=$1 AND asset_id::text=$2 AND entity_id::text=$3 AND workspace_id::text=$4 AND project_id::text=$5 FOR SHARE`, current.ImageEdit.SourceTakeID, current.ImageEdit.SourceAssetID, current.Scope.ObjectIDs[0], current.Scope.WorkspaceID, current.Scope.ProjectID).Scan(&revision)
		if errors.Is(e, pgx.ErrNoRows) || (e == nil && revision != current.ImageEdit.SourceTakeRevision) {
			return false, &RuntimeError{"EDIT_SOURCE_SUPERSEDED", "Source take changed before provider admission; start from the intended version"}
		}
		if e != nil {
			return false, e
		}
	}
	var authorized bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL AND role IN ('owner','editor'))`, run.Scope.WorkspaceID, run.Scope.ActorID).Scan(&authorized)
	if e != nil {
		return false, e
	}
	if !authorized {
		return false, &RuntimeError{"AUTH_REVOKED", "Current membership does not permit candidate production"}
	}
	// Installed Runs acquire project/member/install/source locks in that order.
	// Legacy source-only Runs retain the original revocation check below.
	if current.Method != nil {
		if e = r.admitMethodAttempt(ctx, tx, current, a); e != nil {
			return false, e
		}
	}
	if current.SkillRef != "" {
		if _, builtinErr := ResolveSkill(current.SkillRef); builtinErr != nil {
			parts := strings.Split(current.SkillRef, "@")
			if len(parts) != 2 {
				return false, &RuntimeError{"SKILL_VERSION_MISSING", "A pinned method version is required"}
			}
			var status string
			e = tx.QueryRow(ctx, `SELECT status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4 FOR SHARE`, current.Scope.WorkspaceID, current.Scope.ProjectID, parts[0], parts[1]).Scan(&status)
			if errors.Is(e, pgx.ErrNoRows) || (e == nil && status != "published" && status != "deprecated") {
				return false, &RuntimeError{"SKILL_NOT_PUBLISHED", "The pinned method was revoked before dispatch admission"}
			}
			if e != nil {
				return false, e
			}
		}
	}
	if current.Method == nil {
		if e = r.admitMethodAttempt(ctx, tx, current, a); e != nil {
			return false, e
		}
	}
	if e = validateAttemptMemoryRetrievalTx(ctx, tx, current, a); e != nil {
		return false, e
	}
	if e = validateDramaKnowledgeAttemptPinsTx(ctx, tx, current, a.Render); e != nil {
		return false, e
	}
	if e = validateCreativeAttempt(ctx, tx, current, a); e != nil {
		return false, e
	}
	if e = validateAttemptContextTx(ctx, tx, current, a); e != nil {
		return false, e
	}
	for _, memoryID := range a.Render.MemoryIDs {
		var valid bool
		var expected int64
		for _, source := range a.Render.Sources {
			if source.Source == "memory:"+memoryID {
				expected = source.Revision
			}
		}
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_memories WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND status='confirmed' AND revision=$4)`, memoryID, run.Scope.WorkspaceID, run.Scope.ProjectID, expected).Scan(&valid)
		if e != nil {
			return false, e
		}
		if !valid {
			return false, &RuntimeError{"SOURCE_UNAVAILABLE", "A compiled memory was deleted or disabled; recompile before dispatch"}
		}
	}
	var exists bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE operation_id=$1)`, a.OperationID).Scan(&exists)
	if e != nil {
		return false, e
	}
	if exists {
		return false, nil
	}
	if e = r.mediaBudgetUsed(ctx, tx, current, a.Request); e != nil {
		return false, e
	}
	var usedImages, calls int
	e = tx.QueryRow(ctx, `SELECT COALESCE(SUM(images),0),COUNT(*) FROM runtime_budget WHERE run_id=$1 AND status<>'released'`, run.ID).Scan(&usedImages, &calls)
	if e != nil {
		return false, e
	}
	images := 0
	if a.Request.Modality == "image" {
		images = a.Request.Count
	}
	if calls >= run.Budget.MaxSteps || usedImages+images > run.Budget.MaxImages {
		return false, &RuntimeError{"BUDGET_BLOCKED", "Quantity budget exhausted; existing results and unknown reservations are retained"}
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,$3,'dispatching',$4,$5)`, a.OperationID, run.ID, a.Step, marshal(a.Request), marshal(a.Render))
	if e != nil {
		return false, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_budget(operation_id,run_id,images,token_limit,status) VALUES($1,$2,$3,$4,'reserved')`, a.OperationID, run.ID, images, a.Request.MaxOutputTokens)
	if e != nil {
		return false, e
	}
	if e = appendEvent(ctx, tx, run.ID, "attempt.intent_saved", map[string]any{"operationId": a.OperationID, "step": a.Step, "promptRenderHash": a.Render.Hash, "modality": a.Request.Modality}); e != nil {
		return false, e
	}
	return true, tx.Commit(ctx)
}
func (r *Repository) Settle(ctx context.Context, a Attempt) error {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var state State
	e = tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1 FOR UPDATE`, a.RunID).Scan(&state)
	if e != nil {
		return e
	}
	var payloadDeleted bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_payload_purge WHERE operation_id=$1)`, a.OperationID).Scan(&payloadDeleted); e != nil {
		return e
	}
	if payloadDeleted {
		a.Result, a.Error = forgottenProviderMetadata(a.Result, a.Error)
	}
	var old string
	e = tx.QueryRow(ctx, `SELECT status FROM runtime_attempts WHERE operation_id=$1 FOR UPDATE`, a.OperationID).Scan(&old)
	if e != nil {
		return e
	}
	if old == "succeeded" || old == "failed" {
		return nil
	}
	_, e = tx.Exec(ctx, `UPDATE runtime_attempts SET status=$2,result=$3,error=$4,updated_at=now() WHERE operation_id=$1`, a.OperationID, a.Status, marshal(a.Result), marshal(a.Error))
	if e != nil {
		return e
	}
	budgetStatus := "settled"
	if a.Status == "unknown_outcome" {
		budgetStatus = "pending_reconciliation"
	}
	if a.Status == "accepted_pending" {
		budgetStatus = "pending_retrieval"
	}
	_, e = tx.Exec(ctx, `UPDATE runtime_budget SET status=$2,actual_input_tokens=$3,actual_output_tokens=$4,updated_at=now() WHERE operation_id=$1`, a.OperationID, budgetStatus, a.Result.InputTokens, a.Result.OutputTokens)
	if e != nil {
		return e
	}
	publicResult := publicProviderResult(a.Result)
	_, e = tx.Exec(ctx, `UPDATE runtime_runs SET step=GREATEST(step,$2),result=$3,revision=revision+1,updated_at=now() WHERE id=$1`, a.RunID, a.Step, marshal(publicResult))
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_checkpoints(run_id,step,snapshot) VALUES($1,$2,$3) ON CONFLICT(run_id,step) DO NOTHING`, a.RunID, a.Step, marshal(map[string]any{"operationId": a.OperationID, "result": publicResult, "outcome": a.Status}))
	if e != nil {
		return e
	}
	if e = appendEvent(ctx, tx, a.RunID, "attempt."+a.Status, map[string]any{"operationId": a.OperationID, "result": publicResult, "error": a.Error, "candidateOnly": true}); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (r *Repository) HistoryMessages(ctx context.Context, id string) ([]gateway.Message, error) {
	rows, e := r.Pool.Query(ctx, `SELECT result FROM runtime_attempts WHERE run_id=$1 AND status='succeeded' ORDER BY step`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []gateway.Message{}
	for rows.Next() {
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		var result gateway.Result
		if json.Unmarshal(b, &result) != nil {
			continue
		}
		if result.Text != "" || len(result.ToolCalls) > 0 {
			if result.Continuation != nil {
				out = append(out, *result.Continuation)
			} else {
				out = append(out, gateway.Message{Role: "assistant", Content: result.Text, ToolCalls: result.ToolCalls})
			}
			out = append(out, result.ToolMessages...)
		}
	}
	return out, rows.Err()
}
func (r *Repository) Expired(run Run) bool {
	return time.Now().After(run.CreatedAt.Add(time.Duration(run.Budget.MaxDurationSeconds) * time.Second))
}
