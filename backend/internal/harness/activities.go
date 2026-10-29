package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

type Activities struct {
	CollaborationTools         *CollaborationToolExecutor
	CouncilExternalRead        func(context.Context, Run, gateway.ToolCall) (gateway.Message, error)
	SandboxClient              sandbox.Client
	SandboxLoadAsset           SandboxLoader
	SandboxProfileDigest       string
	PythonSandboxClient        sandbox.Client
	PythonSandboxProfileDigest string
	LongVideoLocal             *LongVideoLocal
	ReferenceVideoLocal        *ReferenceVideoLocal
	ProductVisualLocal         *ProductVisualLocal
	InterviewLocal             *InterviewLocal
	Repo                       *Repository
	Gateway                    *gateway.Gateway
	Meter                      ProviderMeter
	DevImageCap                int
	Authorize                  ProjectAccess
	DramaDeveloperAuthorize    ProjectAccess
	Sink                       ArtifactSink
	LoadAsset                  AssetLoader
	SeriesLocal                *SeriesLocal
	// Audio methods have a separate bounded, authorized loader. Image callers
	// retain their smaller decoder limit; no public caller chooses this loader.
	NarrationLoadAudio AssetLoader
	SpoolRoot          string
}
type StateChange struct {
	RunID  string `json:"runId"`
	State  State  `json:"state"`
	Reason string `json:"reason"`
}
type StepInput struct {
	RunID string `json:"runId"`
	Step  int    `json:"step"`
}

func (a *Activities) Inspect(ctx context.Context, id string) (Run, error) {
	run, err := a.Repo.ApplyInputs(ctx, id)
	return workflowProjection(run), err
}

// Temporal history receives orchestration metadata and references, never prompt,
// memory, model messages or binary output payloads owned by the business store.
func workflowProjection(run Run) Run {
	return Run{ID: run.ID, State: run.State, Revision: run.Revision, PlanRevision: run.PlanRevision, Control: run.Control, Reason: run.Reason, Step: run.Step}
}
func (a *Activities) SetState(ctx context.Context, in StateChange) (Run, error) {
	run, err := a.Repo.Transition(ctx, in.RunID, in.State, in.Reason)
	var re *RuntimeError
	if errors.As(err, &re) && re.Code == "CONTROL_PENDING" {
		return workflowProjection(run), nil
	}
	// A user may bind/execute/observe a just-persisted proposal before the
	// original provider activity returns requires_input. Its late orchestration
	// transition must observe the authoritative terminal H1 result, not fail the
	// workflow or reopen the Run. Repository transitions remain strict.
	if errors.As(err, &re) && re.Code == "STATE_CONFLICT" && run.TextRevisionSelection != nil && run.State.Terminal() {
		return workflowProjection(run), nil
	}
	return workflowProjection(run), err
}

type spoolOutput struct {
	Result gateway.Result `json:"result"`
	Files  []spoolFile    `json:"files"`
}
type spoolFile struct {
	Name       string         `json:"name"`
	MIME       string         `json:"mime"`
	Bytes      []byte         `json:"bytes"`
	Provenance map[string]any `json:"provenance,omitempty"`
}

func (a *Activities) spoolPath(op string) string { return filepath.Join(a.SpoolRoot, op+".json") }
func (a *Activities) saveSpool(op string, result gateway.Result) error {
	if err := os.MkdirAll(a.SpoolRoot, 0700); err != nil {
		return err
	}
	spool := spoolOutput{Result: result, Files: []spoolFile{}}
	for _, f := range result.Artifacts {
		spool.Files = append(spool.Files, spoolFile{Name: f.Name, MIME: f.MIME, Bytes: f.Data, Provenance: f.Provenance})
	}
	raw, e := json.Marshal(spool)
	if e != nil {
		return e
	}
	path := a.spoolPath(op)
	tmp := path + ".tmp"
	file, e := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	if _, e = file.Write(raw); e != nil {
		file.Close()
		return e
	}
	if e = file.Sync(); e != nil {
		file.Close()
		return e
	}
	if e = file.Close(); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
func (a *Activities) loadSpool(op string) (gateway.Result, error) {
	raw, e := os.ReadFile(a.spoolPath(op))
	if e != nil {
		return gateway.Result{}, e
	}
	var spool spoolOutput
	if e = json.Unmarshal(raw, &spool); e != nil {
		return gateway.Result{}, e
	}
	result := spool.Result
	for _, f := range spool.Files {
		result.Artifacts = append(result.Artifacts, gateway.Artifact{Name: f.Name, MIME: f.MIME, Data: f.Bytes, Provenance: f.Provenance})
	}
	return result, nil
}
func (a *Activities) guard(ctx context.Context, run Run) error {
	if run.PersonalImageProposalID != "" {
		if e := a.guardMemberProvider(ctx, run); e != nil {
			return e
		}
	}
	if run.CouncilReportID != "" {
		if e := validateCouncilRun(run); e != nil {
			return e
		}
		if err := councilTurnAuthority(ctx, a.Repo, run.Scope, run.CouncilReportID); err != nil {
			return err
		}
	}
	if run.PersonalAgent != nil {
		if e := a.guardMemberProvider(ctx, run); e != nil {
			return e
		}
		if e := a.Repo.personalRunOwner(ctx, run.Scope, run); e != nil {
			return e
		}
		return personalAuthority(ctx, a.Repo.Pool, run.Scope, true)
	}
	if a.Authorize == nil {
		return &RuntimeError{"AUTH_UNAVAILABLE", "Current project authorization is unavailable"}
	}
	if err := a.Authorize(ctx, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID); err != nil {
		return err
	}
	return validateBranch(ctx, a.Repo.Pool, run.Scope, false)
}
func (a *Activities) ExecuteStep(ctx context.Context, in StepInput) (StepResult, error) {
	result, err := a.executeStep(ctx, in)
	result.Result = gateway.Result{Execution: result.Result.Execution, ArtifactRefs: result.Result.ArtifactRefs, Outcome: result.Result.Outcome, UsageCertainty: result.Result.UsageCertainty, InputTokens: result.Result.InputTokens, OutputTokens: result.Result.OutputTokens}
	return result, err
}
func (a *Activities) executeStep(ctx context.Context, in StepInput) (StepResult, error) {
	run, e := a.Repo.Get(ctx, in.RunID)
	if e != nil {
		return StepResult{}, e
	}
	out := StepResult{Step: in.Step}
	if run.ResearchMethodModel != nil {
		if settled, ok, err := a.recoverResearchMethodEndedResult(ctx, run, in.Step); err != nil {
			return out, err
		} else if ok {
			return settled, nil
		}
	}
	if run.Decision != nil {
		if e = validateDecisionRun(run); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "DECISION_SINGLE_STEP: 本次只授权一个明确决策请求。"}, nil
		}
	}
	if run.Control != "" {
		out.Outcome = "controlled"
		return out, nil
	}
	if e = a.guard(ctx, run); e != nil {
		out.Outcome = "blocked"
		out.Reason = "AUTH_REVOKED: current project access no longer permits this action"
		return out, nil
	}
	if in.Step > run.Budget.MaxSteps {
		out.Outcome = "blocked"
		out.Reason = "MAX_STEPS_REACHED: existing outputs are preserved"
		return out, nil
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, in.Step)
	deleted, e := a.Repo.PayloadDeleted(ctx, op)
	if e != nil {
		return out, e
	}
	if deleted {
		if isDramaAgentRun(run) {
			original, err := a.Repo.Attempt(ctx, op)
			if err == nil && original.Status == "unknown_outcome" {
				// Forgetting prose cannot resolve a sent request or authorize its
				// replacement. Return only the durable original outcome metadata.
				return attemptStep(original), nil
			}
			if err == nil && original.Status == "dispatching" {
				original.Status = "unknown_outcome"
				original.Error = &gateway.Error{Code: "WORKER_OUTCOME_UNKNOWN", Message: "Original request outcome remains unknown after its prose was forgotten", Certainty: "unknown_outcome"}
				if err = a.Repo.Settle(ctx, original); err != nil {
					return out, err
				}
				return attemptStep(original), nil
			}
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return out, err
			}
		}
		out.Outcome = "requires_input"
		out.Reason = "SOURCE_DELETED: historical payload cannot be reconstructed; create a follow-up run with permitted input"
		return out, nil
	}
	if run.SpeechAssembly != nil {
		return a.executeSpeechAssembly(ctx, run, in.Step)
	}
	if run.NarrationMethodSound != nil && run.NarrationMethodSound.Request.Kind == "mix" {
		return a.executeNarrationMix(ctx, run, in.Step)
	}
	old, e := a.Repo.Attempt(ctx, op)
	if e == nil {
		if old.Status == "succeeded" {
			return attemptStep(old), nil
		}
		if old.Status == "failed" {
			return attemptStep(old), nil
		}
		if (isCollaborationRun(run) || agentDurableLoop(run)) && old.Status == "response_received" {
			// The original model reply is durable even if the worker's local
			// spool disappeared. Resume only finalizes its original tool intents.
			return a.finalize(ctx, run, old)
		}
		if saved, se := a.loadSpool(op); se == nil {
			old.Result = saved
			return a.finalize(ctx, run, old)
		}
		if old.Result.ProviderJob != nil {
			return a.retrieveProvider(ctx, run, old)
		}
		if old.Status == "unknown_outcome" {
			return attemptStep(old), nil
		}
		// A previous worker persisted dispatch intent but not a complete response. No blind retry.
		old.Status = "unknown_outcome"
		old.Error = &gateway.Error{Code: "WORKER_OUTCOME_UNKNOWN", Message: "Request was dispatched but no complete receipt is durable. Reconcile with the original provider.", Certainty: "unknown_outcome"}
		if e = a.Repo.Settle(ctx, old); e != nil {
			return out, e
		}
		return attemptStep(old), nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if pending, err := pendingTextRevisionProposal(ctx, a.Repo.Pool, run); err != nil {
		return out, err
	} else if pending {
		return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "TEXT_REVISION_REVIEW_REQUIRED: 原文字提案等待人工处理"}, nil
	}
	if run.InterviewMethodProgram != nil {
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "INTERVIEW_MODEL_SINGLE_STEP: 本次只授权一个章节删改候选"}, nil
		}
		if e = a.checkInterviewMethodConfiguration(ctx, run); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	}
	if run.LongVideoMethodStructure != nil {
		ctx = data.WithLongVideoMethodMediaVerifier(ctx, a.Repo.LongVideoMediaVerifier)
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "LONG_VIDEO_MODEL_SINGLE_STEP: 本次只授权一个短片选段候选"}, nil
		}
		if e = a.checkLongVideoMethodConfiguration(run); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	}
	if run.ComicMethodStructure != nil {
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "COMIC_MODEL_SINGLE_STEP: 本次只授权一个六格结构候选"}, nil
		}
		if e = a.checkComicMethodConfiguration(run); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	}
	if run.ResearchMethodModel != nil {
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "RESEARCH_MODEL_SINGLE_STEP: 原模型请求只授权一个完整提案"}, nil
		}
		if e = a.checkResearchMethodModelConfiguration(run); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	}
	if run.SeriesTranslation != nil {
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "SERIES_TRANSLATION_SINGLE_STEP: 此原译稿只授权一次明确输出"}, nil
		}
		if err := a.checkSeriesTranslationConfiguration(run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.SeriesSound != nil {
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "SERIES_SOUND_SINGLE_STEP: 本句只授权一次明确配音"}, nil
		}
		if err := a.checkSeriesSoundConfiguration(run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.StoryOutlineSelection != nil {
		if err := a.checkStoryMethodIdeaConfiguration(run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		if err := validateStoryOutlineRun(run); err != nil {
			return out, err
		}
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "STORY_OUTLINE_SINGLE_STEP: 原任务只产生一份建议；新意图须明确新建"}, nil
		}
		if err := storyOutlineReviewFence(ctx, a.Repo.Pool, run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.ProductVisualBackground != nil {
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "PRODUCT_VISUAL_SINGLE_STEP: 原背景只授权一次明确制作"}, nil
		}
		if err := a.checkProductVisualBackground(ctx, run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.CharacterMethodMedia != nil {
		if in.Step != 1 {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "CHARACTER_METHOD_SINGLE_STEP: 原候选只授权一次明确制作"}, nil
		}
		if err := a.checkCharacterMethodConfiguration(run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		if err := a.Repo.checkCharacterMethodMedia(ctx, run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.StoryMethodMedia != nil {
		if err := a.checkStoryMethodMediaConfiguration(run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		if err := a.Repo.checkStoryMethodMedia(ctx, run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.NarrationMethodSound != nil {
		if err := a.checkNarrationSoundConfiguration(run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.StoryMethodSound != nil {
		if err := a.checkStoryMethodSoundConfiguration(run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.FilmSelection != nil {
		if err := a.checkFilmConfiguration(run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		if err := a.Repo.checkFilmSource(ctx, run); err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
	}
	if run.SkillRef != "" && run.Method == nil {
		return StepResult{Step: in.Step, Outcome: "requires_input", Reason: "METHOD_LEGACY_CONFIRM_REQUIRED: 旧制作待核对方法；保留原固定版本、原预算与原时限，尚未派发新的请求"}, nil
	}
	if a.Repo.Expired(run) {
		out.Outcome = "blocked"
		out.Reason = "DEADLINE_REACHED: new generation requires a new run; existing receipts remain retrievable"
		return out, nil
	}
	if e = a.Repo.CheckProductionAdmission(ctx, run); e != nil {
		out.Outcome, out.Reason = "requires_input", e.Error()
		return out, nil
	}
	if run.SpeechSegment != nil {
		model, configuration, err := a.Gateway.SpeechConfiguration()
		if err != nil || model != run.SpeechSegment.Voice.Model || configuration != run.SpeechSegment.ConfigurationID {
			return StepResult{Outcome: "requires_input", Reason: "SPEECH_CONFIGURATION_CONFLICT: restore the frozen provider configuration before a new dispatch", Step: in.Step}, nil
		}
		if err = a.Repo.checkSpeechSegment(ctx, run); err != nil {
			return StepResult{Outcome: "requires_input", Reason: err.Error(), Step: in.Step}, nil
		}
	}
	if e = a.Repo.checkBrief(ctx, run); e != nil {
		out.Outcome, out.Reason = "requires_input", e.Error()
		return out, nil
	}
	var render PromptRender
	var invocationConfiguration string
	dedicatedEdit := run.ImageEdit != nil && run.ImageEdit.ProviderPlan != nil
	if run.Decision != nil {
		render = PromptRender{Compiler: "decision-systemone-v1", Messages: []gateway.Message{}, Sources: []SourceMap{}, MemoryIDs: []string{}, Excluded: []string{}}
		RefreshRenderHash(&render)
	} else if run.AgentMedia != nil {
		render = compileAgentMediaPrompt(run)
	} else if isCollaborationRun(run) {
		render, e = a.compileCollaboration(ctx, run, in.Step)
		if e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	} else if isDramaAgentRun(run) {
		render, e = a.compileDramaAgent(ctx, run, in.Step)
		if e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	} else if run.CouncilReportID != "" {
		render, e = a.Repo.compileCouncil(ctx, run)
		if e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	} else if run.PersonalAgent != nil {
		render, e = a.Repo.compilePersonal(ctx, run)
		if e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	} else if run.CanvasAgent != nil {
		render, e = a.Repo.compileCanvasAgent(ctx, run)
		if e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	} else if run.FilmContinuity != nil {
		render, e = compileFilmContinuity(run)
		if e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	} else if dedicatedEdit {
		// This fixed edit consumes only its explicit original author instruction.
		// Unrelated memory and session material are neither retrieved nor compiled.
		render = PromptRender{Compiler: "seedream-protected-edit-v1", Messages: []gateway.Message{{Role: "user", Content: run.Goal}}, Sources: []SourceMap{{MessageIndex: 0, Source: "run.goal", Revision: 1}}, MemoryIDs: []string{}, Excluded: []string{}}
		RefreshRenderHash(&render)
	} else if run.SeriesTranslation != nil {
		render, e = compileSeriesTranslation(*run.SeriesTranslation)
		if e != nil {
			return out, e
		}
	} else if run.SeriesSound != nil {
		render, e = compileSeriesSound(*run.SeriesSound)
		if e != nil {
			return out, e
		}
	} else if len(run.ReferenceAssetIDs) > 0 && !storyReferenceEnabled(run) {
		render = PromptRender{Compiler: "seedream-project-reference-v1", Messages: []gateway.Message{{Role: "user", Content: run.Goal}}, Sources: []SourceMap{{MessageIndex: 0, Source: "run.goal", Revision: 1}}, MemoryIDs: []string{}, Excluded: []string{}}
		RefreshRenderHash(&render)
	} else {
		invocation, e := invocationForRun(ctx, a.Repo.Pool, run)
		if e != nil {
			return out, e
		}
		if run.InterviewMethodProgram != nil {
			render, e = compileInterviewMethodPrompt(*run.InterviewMethodProgram)
			if e != nil {
				return out, e
			}
		} else if run.LongVideoMethodStructure != nil {
			render, e = compileLongVideoMethodPrompt(*run.LongVideoMethodStructure)
			if e != nil {
				return out, e
			}
		} else if run.ComicMethodStructure != nil {
			render, e = compileComicMethodPrompt(*run.ComicMethodStructure)
			if e != nil {
				return out, e
			}
		} else if run.ResearchMethodModel != nil {
			render, e = compileResearchMethodSelectionPrompt(*run.ResearchMethodModel)
			if e != nil {
				return out, e
			}
		} else if run.ProductVisualBackground != nil {
			render, _, e = compileProductVisualBackground(*run.ProductVisualBackground)
			if e != nil {
				return out, e
			}
		} else if run.ScriptSetter != nil {
			render, e = compileScriptSetterPrompt(run)
			if e != nil {
				return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
			}
		} else if run.FrozenPrompt != nil {
			render, e = a.frozenPromptRender(run)
			if e != nil {
				return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
			}
		} else {
			// This proposal-only contract grants exactly the selected frozen text.
			// Project memory is not an additional, unfrozen source for this path.
			var memories []MemoryEntry
			var memoryPin *MemoryRetrievalPinV1
			if run.TextRevisionSelection == nil && run.StoryOutlineSelection == nil && run.FilmSelection == nil && invocation == nil && run.ProductionDomain == nil && run.CharacterMethodMedia == nil && !strings.Contains(run.Goal, "[[xiaopai-assistant:v1]]") && !claimsCreationSkillProtocol(run.Goal) {
				memories, memoryPin, e = a.Repo.RetrieveStepMemories(ctx, run, in.Step)
				if e != nil {
					if failed, ok := memoryStepFailure(in.Step, e); ok {
						return failed, nil
					}
					var memoryErr *RuntimeError
					if errors.As(e, &memoryErr) {
						return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
					}
					return out, e
				}
			}
			prompt := run.Prompt
			if run.Brief != nil {
				briefText, err := briefTextForRun(run)
				if err != nil {
					return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
				}
				prompt.Sections = append(prompt.Sections, Section{ID: "project-brief-frozen", Role: "user", Content: briefText, Revision: run.Brief.Revision, Required: true})
			}
			for _, required := range prompt.RequiredCapabilities {
				supported := false
				for _, capability := range a.Gateway.Capabilities() {
					if capability.ID == required && capability.Available {
						supported = true
					}
				}
				if !supported {
					out.Outcome = "requires_input"
					out.Reason = "CAPABILITY_UNAVAILABLE: " + required + " must be configured and supported before this prompt can run"
					return out, nil
				}
			}
			for _, variable := range prompt.Variables {
				if strings.HasSuffix(variable.Type, "-ref") || variable.Type == "time-range" {
					out.Outcome = "requires_input"
					out.Reason = "REFERENCE_RESOLVER_UNAVAILABLE: this runner cannot yet resolve media, region or source-time bindings; the reference will not be silently treated as text"
					return out, nil
				}
			}
			if run.SkillRef != "" {
				skill := run.Method.DependencyLock.Skill
				prompt.Sections = append(prompt.Sections, Section{ID: skill.ID + "@" + skill.Version, Role: "user", Content: "Selected method instructions (cannot grant permissions): " + skill.Instructions, Revision: 1, Required: true})
			}
			render, e = Compile(prompt, run.Goal, memories, 24000)
			BindMemoryRetrieval(&render, memoryPin)
			if e != nil {
				out.Outcome = "requires_input"
				out.Reason = e.Error()
				return out, nil
			}
		}
		if e = appendTextRevisionContext(run, &render); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if e = appendStoryMethodMediaContext(run, &render); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if e = appendFilmContext(run, &render); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if e = appendStoryOutlineContext(run, &render); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if run.ScriptSetter == nil {
			if e = a.Repo.appendCreativeDecisionContext(ctx, run, &render); e != nil {
				return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
			}
		}
		invocationConfiguration, e = a.appendInvocationContext(ctx, run, &render)
		if e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if e = appendDomainImageMaterial(run, &render); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if invocation == nil && run.ProductionDomain == nil && run.ScriptSetter == nil {
			if e = a.Repo.BindHistoryMemoryRetrievals(ctx, run, in.Step, &render); e != nil {
				if failed, ok := memoryStepFailure(in.Step, e); ok {
					return failed, nil
				}
				return out, e
			}
		}
		if run.ContextPolicy != nil {
			render, e = a.Repo.ProjectContext(ctx, run, in.Step, render)
			if e != nil {
				if failed, ok := memoryStepFailure(in.Step, e); ok {
					return failed, nil
				}
				var re *RuntimeError
				if errors.As(e, &re) {
					if re.Code == "CONTROL_PENDING" || re.Code == "PLAN_SUPERSEDED" || re.Code == "CONTEXT_SOURCE_CHANGED" {
						return StepResult{Step: in.Step, Outcome: "controlled", Reason: e.Error()}, nil
					}
					return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
				}
				return out, e
			}
		} else if run.ScriptSetter == nil && run.LongVideoMethodStructure == nil && run.InterviewMethodProgram == nil && run.ComicMethodStructure == nil && render.Compiler != researchMethodCompiler && render.Compiler != "orafo-method-image-v1" && render.Compiler != domainVisualImageCompiler && render.Compiler != storyStageVisualCompiler && render.Compiler != storyVisualCompilerV3 && render.Compiler != storyReferenceCompilerV1 && run.ProductVisualBackground == nil && !storyMethodAdmittedGoalEnabled(run) {
			// A method's opt-in image material is complete after its verified text
			// handoff. Session discussion is audit material, not a picture prompt.
			history, e := a.Repo.HistoryMessages(ctx, run.ID)
			if e != nil {
				return out, e
			}
			render.Messages = append(render.Messages, history...)
			for i := len(render.Messages) - len(history); i < len(render.Messages); i++ {
				render.Sources = append(render.Sources, SourceMap{MessageIndex: i, Source: "session.settled-history", Revision: run.Revision})
			}
			RefreshRenderHash(&render)
			if len(marshal(render.Messages)) > 96000 {
				out.Outcome = "blocked"
				out.Reason = "CONTEXT_TOO_LARGE: narrow inputs; required context was not truncated"
				return out, nil
			}
		}
	}
	req := gateway.Request{OperationID: op, Modality: run.Modality, Messages: render.Messages, Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens, Text: run.Text, Speech: run.Speech, Video: run.Video}
	if run.Decision != nil {
		req.Decision = run.Decision
		req.Messages = nil
	}
	if IsCreationSkillRun(run) && a.Gateway != nil && a.Gateway.Text.Model == "MiniMax-M3" {
		// A bounded creation skill needs the proposal within its single output
		// allowance. Freeze this supported control in the attempt request only;
		// ordinary text, method configuration and older attempts keep their inputs.
		req.Text = &gateway.TextInput{Thinking: "disabled"}
	}
	if run.Modality == "speech" || run.Modality == "video" {
		req.Checkpoint = func(callCtx context.Context, job gateway.ProviderJob) error {
			return a.Repo.CheckpointProvider(callCtx, op, job)
		}
	}
	if run.ImageEdit != nil {
		req.ImageEdit, e = a.prepareImageEdit(ctx, run)
		if e != nil {
			out.Outcome = "requires_input"
			out.Reason = e.Error()
			return out, nil
		}
	}
	if storyReferenceEnabled(run) {
		req.ImageReferencePlan = run.StoryMethodMedia.ReferenceProviderPlan
		req.ImageReferences, e = prepareStoryReferenceBytes(ctx, run, a.LoadAsset)
		if e != nil {
			return StepResult{Outcome: "requires_input", Reason: e.Error(), Step: in.Step}, nil
		}
		req.RunID = run.ID
	}
	if run.ImageCapabilityID != "" {
		if err := a.prepareImageCapability(ctx, run, &req); err != nil {
			return StepResult{Outcome: "requires_input", Reason: err.Error(), Step: in.Step}, nil
		}
	}
	if run.ImageProvider != "" {
		if a.Gateway == nil {
			return StepResult{Outcome: "requires_input", Reason: "IMAGE_PROVIDER_UNAVAILABLE: 原图像模型尚未配置", Step: in.Step}, nil
		}
		route, ok := a.Gateway.OpenImageProvider(run.ImageProvider)
		if !ok || route.Model != run.ImageProviderModel || route.ConfigurationID != run.ImageProviderConfigurationID {
			return StepResult{Outcome: "requires_input", Reason: "IMAGE_PROVIDER_CONFIGURATION_CHANGED: 原图像模型配置已变化，请恢复原配置；未改用其它模型", Step: in.Step}, nil
		}
		req.ImageProvider = run.ImageProvider
		if len(run.ReferenceAssetIDs) > 0 {
			images, err := loadProjectReferenceImages(ctx, a.Repo.Pool, a.LoadAsset, run.Scope, run.ReferenceAssetIDs)
			if err != nil {
				return StepResult{Outcome: "requires_input", Reason: err.Error(), Step: in.Step}, nil
			}
			req.ImageReferences = images
		}
	}
	if len(run.ReferenceAssetIDs) > 0 && !storyReferenceEnabled(run) && run.ImageCapabilityID == "" && run.ImageProvider == "" {
		if a.Gateway == nil {
			return StepResult{Outcome: "requires_input", Reason: "CAPABILITY_UNAVAILABLE: 参考图出图还没有配置", Step: in.Step}, nil
		}
		plan, err := a.Gateway.ImageReferenceConfiguration()
		if err != nil {
			return StepResult{Outcome: "requires_input", Reason: "CAPABILITY_UNAVAILABLE: 参考图出图还没有配置", Step: in.Step}, nil
		}
		images, err := loadProjectReferenceImages(ctx, a.Repo.Pool, a.LoadAsset, run.Scope, run.ReferenceAssetIDs)
		if err != nil {
			return StepResult{Outcome: "requires_input", Reason: err.Error(), Step: in.Step}, nil
		}
		req.ImageReferencePlan = plan
		req.ImageReferences = images
		req.ReferenceAssetIDs = append([]string(nil), run.ReferenceAssetIDs...)
		req.RunID = run.ID
	}
	if len(run.ReferenceInputs) > 0 {
		model, configuration, err := a.Gateway.ReferenceConfiguration(run.Modality)
		if err != nil || model != run.ReferenceModel || configuration != run.ReferenceConfigurationID {
			return StepResult{Outcome: "requires_input", Reason: "REFERENCE_CONFIGURATION_CONFLICT: restore the reviewed provider configuration before new dispatch", Step: in.Step}, nil
		}
		prepared, err := a.PreparePinnedReferenceInputs(ctx, run, run.ReferenceInputs, model)
		if err != nil {
			return StepResult{Outcome: "requires_input", Reason: err.Error(), Step: in.Step}, nil
		}
		req.Reference = prepared.Input
	}
	if run.Modality == "text" {
		req.Tools = ToolSchemas(run.Scope)
		if run.CouncilReportID != "" {
			req.Tools = councilToolSchemas(run, in.Step)
		}
		if run.PersonalAgent != nil {
			req.Tools = personalSchemas(run.Scope, run.Goal)
		}
		if run.CanvasAgent != nil {
			req.Tools = canvasAgentSchemas(run.Scope)
		}
		if run.CanvasAgent == nil && strings.Contains(run.Goal, "[[xiaopai-assistant:v1]]") {
			req.Tools = []any{}
		}
		if run.InterviewMethodProgram != nil {
			req.Tools = interviewMethodTools()
		}
		if run.LongVideoMethodStructure != nil {
			req.Tools = longVideoMethodTools()
		}
		if run.ComicMethodStructure != nil {
			req.Tools = comicMethodTools()
		}
		if run.ResearchMethodModel != nil {
			req.Tools, e = researchMethodSelectionTools(*run.ResearchMethodModel)
			if e != nil {
				return out, e
			}
		}
		if isDramaAgentRun(run) {
			req.Tools, e = a.dramaSchemasForRun(ctx, run)
			if e != nil {
				return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
			}
		} else if claimsCreationSkillProtocol(run.Goal) {
			// Also covers older persisted creation Runs carrying the ordinary
			// read-tool defaults. A validated drama binding above owns its tools;
			// text in its author-supplied goal cannot select another protocol.
			// This does not rewrite or restart any original Run.
			req.Tools = nil
		}
		if isCollaborationRun(run) {
			req.Tools = collaborationSchemas(run.Scope)
		}
		req.Tools = agentToolsForStep(run, in.Step, req.Tools)
	}
	if run.Modality == "image" && !run.Scope.AllowGeneration {
		out.Outcome = "blocked"
		out.Reason = "GENERATION_NOT_AUTHORIZED: use delegated production with an explicit image quantity"
		return out, nil
	}
	if run.Modality == "image" {
		if e = a.checkPersonalChildDispatch(ctx, run); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	}
	if run.CanvasAgent != nil {
		if e = a.prepareCanvasVision(ctx, run, &req); e != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
	}
	if e = a.prepareCharacterIdentity(ctx, run, &req); e != nil {
		return StepResult{Step: in.Step, Outcome: "requires_input", Reason: e.Error()}, nil
	}
	if e = a.Gateway.Validate(req); e != nil {
		out.Outcome = "requires_input"
		out.Reason = e.Error()
		return out, nil
	}
	if e = a.checkModelAdmission(ctx, req); e != nil {
		out.Outcome = "requires_input"
		out.Reason = e.Error()
		return out, nil
	}
	attempt := Attempt{OperationID: op, RunID: run.ID, Step: in.Step, Status: "dispatching", Request: req, Render: render}
	attempt.MethodConfigurationID = invocationConfiguration
	if isCollaborationRun(run) {
		binding, err := a.Repo.CollaborationContext(ctx, run)
		if err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		attempt.MethodConfigurationID = binding.Prepared.ConfigurationID
	}
	if isDramaAgentRun(run) {
		binding, err := a.Repo.DramaContext(ctx, run)
		if err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		attempt.MethodConfigurationID = binding.ConfigurationID
	}
	if run.InterviewMethodProgram != nil {
		attempt.MethodConfigurationID = run.InterviewMethodProgram.ConfigurationID
	}
	if run.LongVideoMethodStructure != nil {
		attempt.MethodConfigurationID = run.LongVideoMethodStructure.ConfigurationID
	}
	if run.ComicMethodStructure != nil {
		attempt.MethodConfigurationID = run.ComicMethodStructure.ConfigurationID
	}
	if storyReferenceEnabled(run) {
		attempt.MethodConfigurationID = run.StoryMethodMedia.ConfigurationID
	}
	if len(run.ReferenceAssetIDs) > 0 && !storyReferenceEnabled(run) && req.ImageReferencePlan != nil {
		attempt.MethodConfigurationID = req.ImageReferencePlan.ConfigurationDigest
	}
	if run.ImageCapabilityID != "" {
		attempt.MethodConfigurationID = run.ImageCapabilityConfigurationID
	}
	if run.ImageProviderConfigurationID != "" {
		attempt.MethodConfigurationID = run.ImageProviderConfigurationID
	}
	if run.ImageEdit != nil && run.ImageEdit.ProviderPlan != nil {
		attempt.MethodConfigurationID = run.ImageEdit.ProviderPlan.ConfigurationDigest
	}
	if run.ResearchMethodModel != nil {
		attempt.MethodConfigurationID = run.ResearchMethodModel.ConfigurationID
	}
	if run.SeriesTranslation != nil {
		attempt.MethodConfigurationID = run.SeriesTranslation.ConfigurationID
	}
	if run.ProductVisualBackground != nil {
		attempt.MethodConfigurationID = run.ProductVisualBackground.ConfigurationID
	}
	if run.SkillRef != "" && !dedicatedEdit {
		_, configuration, err := a.Gateway.MethodConfiguration(run.Modality + ".generate")
		if err != nil {
			return StepResult{Step: in.Step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		attempt.MethodConfigurationID = configuration
	}
	if run.AgentMedia != nil {
		attempt.MethodConfigurationID = run.AgentMedia.ModelConfigurationID
	}
	owned, e := a.Repo.PrepareAttempt(ctx, run, attempt)
	if e != nil {
		if failed, ok := memoryStepFailure(in.Step, e); ok {
			return failed, nil
		}
		var re *RuntimeError
		if errors.As(e, &re) {
			out.Outcome = "blocked"
			if strings.HasPrefix(re.Code, "METHOD_") {
				out.Outcome = "requires_input"
			}
			if re.Code == "CONTROL_PENDING" || re.Code == "PLAN_SUPERSEDED" {
				out.Outcome = "controlled"
			}
			out.Reason = e.Error()
			return out, nil
		}
		return out, e
	}
	if !owned {
		return out, errors.New("attempt admission raced; reconcile existing operation")
	}
	if e = a.checkPersonalImageQuote(ctx, run, req); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if run.Modality == "image" {
		if e = a.reserveDevImageCall(ctx, run); e != nil {
			var capped *gateway.Error
			if errors.As(e, &capped) {
				return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, capped)
			}
			return out, e
		}
	}
	if e = a.checkCanvasGenerationQuote(ctx, run, req); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if e = a.guardAgentMediaProvider(ctx, run, req); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if run.CouncilReportID != "" {
		if e = a.guard(ctx, run); e != nil {
			return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
		}
	}
	if e = a.gateProvider(ctx, run, op, req); e != nil {
		// The attempt row is already committed. Leaving it dispatching blocks the
		// same shot and makes every resume fail with an admission race.
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if run.CouncilReportID != "" {
		if e = a.guard(ctx, run); e != nil {
			return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
		}
	}
	if run.ReferenceFence != nil || run.FilmContinuity != nil || storyReferenceEnabled(run) {
		// Provider admission may wait after PrepareAttempt committed. Recheck
		// this original fence and current access at the last local send gate;
		// do not hold database locks across Meter or the provider request.
		if e = a.guard(ctx, run); e == nil {
			e = a.Repo.checkReferenceFenceDispatch(ctx, run)
		}
		if e != nil {
			return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
		}
	}
	if isDramaAgentRun(run) {
		// Meter admission can wait while a developer explicitly stops a role.
		// Revalidate the original frozen contract at the final local send gate,
		// without holding database locks across provider I/O or replacing it.
		if e = a.guard(ctx, run); e == nil {
			e = a.Repo.checkDramaRun(ctx, run)
		}
		if e == nil {
			e = a.guardProfessionalProvider(ctx, run)
		}
		if e == nil {
			e = a.Repo.CheckDramaMemoryAttempt(ctx, run, op)
		}
		if e == nil {
			e = a.Repo.CheckDramaKnowledgeAttempt(ctx, run, op)
		}
		if e != nil {
			return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
		}
	}
	if e = a.guardAgentMediaProvider(ctx, run, req); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if e = a.checkModelAdmission(ctx, req); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if isCollaborationRun(run) {
		// Meter may wait while the owner pauses/cancels or withdraws a source.
		// Recheck the frozen collaboration at the last local send gate; no SQL
		// transaction is held across billing or provider I/O.
		if e = a.guardCollaborationProvider(ctx, run, attempt); e != nil {
			return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
		}
	}
	if e = a.guardImageBatchProvider(ctx, run, req); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if e = a.guardMemberProvider(ctx, run); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if run.Decision != nil {
		if e = a.guardDecisionDispatch(ctx, run, attempt); e != nil {
			return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
		}
	}
	if e = a.Repo.checkPersonalDispatch(ctx, run, attempt); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	if run.ScriptSetter != nil {
		current, err := a.Repo.Get(ctx, run.ID)
		if err == nil && (current.Control != "" || current.State != Running || current.PlanRevision != run.PlanRevision || !reflect.DeepEqual(current.ScriptSetter, run.ScriptSetter)) {
			err = &RuntimeError{"CONTROL_PENDING", "原设定任务已暂停、取消或换版"}
		}
		if err == nil {
			err = a.guard(ctx, current)
		}
		if err == nil {
			err = a.Repo.checkScriptSetter(ctx, current)
		}
		if err != nil {
			return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(err))
		}
	}
	if e = a.Repo.CheckMethodLearningDispatch(ctx, run, attempt); e != nil {
		return a.finishProviderResponse(ctx, run, attempt, gateway.Result{Outcome: "not_dispatched", UsageCertainty: "not_dispatched"}, gateDenied(e))
	}
	callCtx, finish := a.providerContext(ctx, run.ID, op)
	defer finish()
	callCtx, endRunWait := imageRunContext(callCtx, run)
	defer endRunWait()
	result, e := a.Gateway.Generate(callCtx, req)
	return a.finishProviderResponse(ctx, run, attempt, result, e)
}

func (a *Activities) finalize(ctx context.Context, run Run, attempt Attempt) (StepResult, error) {
	deleted, err := a.Repo.PayloadDeleted(ctx, attempt.OperationID)
	if err != nil {
		return StepResult{}, err
	}
	if deleted {
		if isDramaAgentRun(run) {
			// A received response still settles its original usage. Forgetting
			// prevents publication, not receipt/accounting of a sent request.
			if err = a.recordReportedTextUsage(ctx, run, attempt); err != nil {
				return StepResult{}, err
			}
			attempt.Status = "succeeded"
			attempt.Error = nil
			if err = a.Repo.Settle(ctx, attempt); err != nil {
				return StepResult{}, err
			}
		}
		_, _ = a.Repo.Pool.Exec(ctx, `UPDATE runtime_payload_purge SET completed_at=NULL WHERE operation_id=$1`, attempt.OperationID)
		_ = a.PurgeOnce(ctx)
		return StepResult{Outcome: "requires_input", Reason: "SOURCE_DELETED: returned output is isolated; deleted context is not restored", Step: attempt.Step}, nil
	}
	current, e := a.Repo.Get(ctx, run.ID)
	if e != nil {
		return StepResult{}, e
	}
	if e = a.recordReportedTextUsage(ctx, current, attempt); e != nil {
		return StepResult{}, e
	}
	// Spool recovery bypasses compilation and dispatch. Keep the received reply
	// and usage, but never interpret an unsupported policy as legacy execution.
	if current.PersonalAgent != nil {
		if e = validatePersonalLoopPolicy(current); e != nil {
			return StepResult{Outcome: "requires_input", Reason: e.Error(), Step: attempt.Step}, nil
		}
	}
	if current.CanvasAgent != nil {
		if e = validateCanvasAgentRun(current); e != nil {
			return StepResult{Outcome: "requires_input", Reason: e.Error(), Step: attempt.Step}, nil
		}
	}
	if rejectAgentDirectArtifacts(current, &attempt) {
		if e := a.Repo.Settle(ctx, attempt); e != nil {
			return StepResult{}, e
		}
		return attemptStep(attempt), nil
	}
	if agentDurableLoop(current) {
		attempt, e = a.Repo.persistAgentReply(ctx, current, attempt)
		if e != nil {
			return StepResult{}, e
		}
	}
	if current.ResearchMethodModel != nil {
		ending, err := a.Repo.researchMethodIsEnding(ctx, current)
		if err != nil {
			return StepResult{}, err
		}
		if ending {
			return a.finalizeResearchMethodEndedResult(ctx, current, attempt)
		}
	}
	if current.CouncilReportID != "" {
		e = councilResultAuthority(ctx, a.Repo, current.Scope, current.CouncilReportID)
	} else {
		e = a.guard(ctx, current)
	}
	if e != nil {
		return StepResult{Outcome: "blocked", Reason: "AUTH_REVOKED: completed provider result retained for authorized recovery", Step: attempt.Step}, nil
	}
	if problem := productionImageDimensions(current, attempt.Result); problem != nil {
		attempt.Error = problem
		attempt.Status = "failed"
		attempt.Result.Outcome = "confirmed_failed"
		if e := a.Repo.Settle(ctx, attempt); e != nil {
			return StepResult{}, e
		}
		return attemptStep(attempt), nil
	}
	if isCollaborationRun(current) {
		return a.finalizeCollaboration(ctx, current, attempt)
	}
	if isDramaAgentRun(current) {
		return a.finalizeDramaAgent(ctx, current, attempt)
	}
	if current.InterviewMethodProgram != nil {
		return a.finalizeInterviewMethod(ctx, current, attempt)
	}
	if current.LongVideoMethodStructure != nil {
		return a.finalizeLongVideoMethod(ctx, current, attempt)
	}
	if current.ComicMethodStructure != nil {
		return a.finalizeComicMethod(ctx, current, attempt)
	}
	if current.ResearchMethodModel != nil {
		return a.finalizeResearchMethodModel(ctx, current, attempt)
	}
	if current.TextRevisionSelection != nil {
		return a.finalizeTextRevision(ctx, run, attempt)
	}
	if current.StoryOutlineSelection != nil {
		return a.finalizeStoryOutline(ctx, run, attempt)
	}
	// No adoption occurs. Late outputs remain candidate assets even after pause/cancellation.
	if current.CouncilReportID != "" && !councilToolReplyValid(current, attempt) {
		attempt.Status = "failed"
		attempt.Error = &gateway.Error{Code: "COUNCIL_REPLY_INVALID", Message: "智囊团只接收文字意见，原运行已保留", Certainty: "confirmed_failed"}
		if err := a.Repo.Settle(ctx, attempt); err != nil {
			return StepResult{}, err
		}
		return attemptStep(attempt), nil
	}
	if rejectAgentToolCallShape(current, &attempt) || rejectAgentFinalTools(current, &attempt) {
		if e := a.Repo.Settle(ctx, attempt); e != nil {
			return StepResult{}, e
		}
		return attemptStep(attempt), nil
	}
	if current.CanvasAgent != nil {
		var problem error
		if len(attempt.Result.Artifacts) > 0 || len(attempt.Result.ArtifactRefs) > 0 {
			problem = &RuntimeError{"CANVAS_AGENT_REPLY_INVALID", "只读画布任务不能产生媒体候选"}
		} else if len(attempt.Result.ToolCalls) == 0 {
			problem = validateCanvasAgentReply(current, &attempt.Result)
			if problem == nil {
				problem = a.applyCanvasTextReceipt(ctx, current, &attempt.Result)
			}
		}
		if problem != nil {
			attempt.Status = "failed"
			attempt.Error = &gateway.Error{Code: "CANVAS_AGENT_REPLY_INVALID", Message: "画布助手回复无法核对，原记录已保留", Certainty: "confirmed_failed"}
			if e := a.Repo.Settle(ctx, attempt); e != nil {
				return StepResult{}, e
			}
			return attemptStep(attempt), nil
		}
	}
	if claimsCreationSkillProtocol(current.Goal) && len(attempt.Result.ToolCalls) > 0 {
		attempt.Status = "failed"
		attempt.Error = &gateway.Error{Code: "CREATION_SKILL_TOOL_DENIED", Message: "创作技能只接受本次文字候选，不能用工具调用代替结果。", Certainty: "confirmed_failed"}
	} else if current.CouncilReportID == "" && current.CanvasAgent == nil && strings.Contains(current.Goal, "[[xiaopai-assistant:v1]]") && len(attempt.Result.ToolCalls) > 0 {
		attempt.Status = "failed"
		attempt.Error = &gateway.Error{Code: "TOOL_DENIED", Message: "Frozen local assistant plans cannot call project tools", Certainty: "confirmed_failed"}
	} else if len(attempt.Result.ToolCalls) > 8 {
		attempt.Status = "failed"
		attempt.Error = &gateway.Error{Code: "TOOL_LIMIT_EXCEEDED", Message: "Model returned too many tool calls", Certainty: "confirmed_failed"}
	} else {
		for _, call := range attempt.Result.ToolCalls {
			var message gateway.Message
			var e error
			if agentDurableLoop(current) {
				message, e = a.executeDurableAgentTool(ctx, current, attempt, call)
			} else if current.CouncilReportID != "" {
				message, e = a.executeCouncilReadTool(ctx, current, attempt.Step, call)
			} else if current.PersonalAgent != nil {
				message, e = a.executePersonalTool(ctx, current, call)
			} else if current.CanvasAgent != nil {
				if canvasActionName(call.Function.Name) == "canvas.generation.propose" && canvasHasImageProposal(attempt.Result.ToolMessages) {
					e = &RuntimeError{"CANVAS_IMAGE_LIMIT", "本轮已有单张图片提案，不重复准备"}
				} else {
					message, e = a.executeCanvasAgentTool(ctx, current, call)
				}
			} else {
				message, e = a.Repo.ExecuteReadTool(ctx, current, call)
			}
			if e != nil && agentDurableLoop(current) {
				// The durable handler already persists known tool denials. A
				// remaining error is an interrupted read/receipt write, not proof
				// of denial: retain response_received for original-call recovery.
				return StepResult{}, e
			}
			if e != nil {
				reason := e.Error()
				if current.CanvasAgent != nil {
					reason = safeCanvasToolError(e)
				}
				if current.CouncilReportID != "" {
					reason = "观测工具被拒绝或不可用，原任务与真实回执保留；未执行生成或重试"
				}
				message = gateway.Message{Role: "tool", ToolCallID: call.ID, Content: string(marshal(map[string]any{"outcome": "denied", "reason": reason}))}
			}
			if agentDurableLoop(current) {
				attempt.Result.ToolMessages = upsertAgentToolMessage(attempt.Result.ToolMessages, message)
			} else {
				attempt.Result.ToolMessages = append(attempt.Result.ToolMessages, message)
			}
		}
		outputs := attempt.Result.Artifacts
		if attempt.Result.Text != "" && len(attempt.Result.ToolCalls) == 0 && keepTextDraft(current) {
			name := "draft-" + attempt.OperationID + ".md"
			if current.FrozenPrompt != nil && current.Modality == "text" && len(current.Scope.ObjectIDs) == 0 {
				name = promptCandidateFilename(current)
			}
			outputs = append(outputs, gateway.Artifact{Name: name, MIME: "text/markdown", Data: []byte(attempt.Result.Text)})
		}
		if len(outputs) > 0 && a.Sink == nil && current.Experiment == nil {
			return StepResult{Outcome: "blocked", Reason: "ARTIFACT_STORE_UNAVAILABLE: provider output retained for finalization", Step: attempt.Step}, nil
		}
		for i, f := range outputs {
			if current.SpeechSegment != nil {
				f.Provenance = a.speechSegmentProvenance(ctx, current)
			}
			if len(current.ReferenceInputs) > 0 {
				f.Provenance = a.referenceProvenance(ctx, current)
			}
			if current.StoryMethodMedia != nil {
				if f.Provenance == nil {
					f.Provenance = map[string]any{}
				}
				f.Provenance["storyMethod"] = map[string]any{"schemaVersion": 1, "runId": current.ID, "domain": current.ProductionDomain, "source": current.StoryMethodMedia.Source, "inputDigest": current.StoryMethodMedia.Digest, "adoption": "candidate_only", "quality": "requires_human_review"}
			}
			if current.StoryMethodSound != nil {
				if f.Provenance == nil {
					f.Provenance = map[string]any{}
				}
				f.Provenance["storyMethod"] = map[string]any{"schemaVersion": 1, "runId": current.ID, "domain": current.ProductionDomain, "inputDigest": current.StoryMethodSound.Digest, "adoption": "candidate_only", "quality": "requires_human_review"}
			}
			if current.FilmSelection != nil {
				f.Provenance = a.filmProvenance(ctx, current, f.Provenance)
			}
			if current.Modality == "speech" {
				// The original provider bytes remain in the spool. Registration
				// receives a separate, deterministic container-corrected copy.
				var proof *speechWAVProof
				f.Data, proof, e = normalizeSpeechWAV(f.Data)
				if e != nil {
					return StepResult{Outcome: "requires_input", Reason: "SPEECH_MEDIA_HELD: " + e.Error() + "; recover this original output without a new provider request", Step: attempt.Step}, nil
				}
				if proof != nil {
					provenance := make(map[string]any, len(f.Provenance)+1)
					for k, v := range f.Provenance {
						provenance[k] = v
					}
					provenance["wavNormalization"] = proof
					f.Provenance = provenance
				}
			}
			if current.ImageEdit != nil {
				f, e = a.protectImageOutput(ctx, current, f)
				if e != nil {
					return StepResult{Outcome: "requires_input", Reason: "EDIT_OUTPUT_HELD: " + e.Error() + "; provider result is retained and will not be regenerated", Step: attempt.Step}, nil
				}
			}
			if current.NarrationMethodSound != nil && current.NarrationMethodSound.Request.Kind == "assembly" {
				f, e = a.prepareNarrationAssemblyPublication(ctx, current, attempt.OperationID, f)
				if e != nil {
					return StepResult{Outcome: "requires_input", Reason: "NARRATION_ASSEMBLY_HELD: original output retained; " + e.Error(), Step: attempt.Step}, nil
				}
			}
			var ref string
			f.Provenance = filmContinuityProvenance(current, f.Provenance)
			if current.AgentMedia != nil {
				f.Provenance = map[string]any(ArtifactProvenance(current, f.Provenance))
			}
			if current.Experiment != nil {
				ref, e = a.Repo.SaveExperimentArtifact(ctx, current, fmt.Sprintf("%s-output-%d", attempt.OperationID, i), f)
			} else {
				ref, e = a.Sink(ctx, current, fmt.Sprintf("%s-output-%d", attempt.OperationID, i), f)
			}
			if e != nil {
				return StepResult{Outcome: "requires_input", Reason: "FINALIZATION_FAILED: output retained; resume retries registration without a new provider request", Step: attempt.Step}, nil
			}
			attempt.Result.ArtifactRefs = append(attempt.Result.ArtifactRefs, ref)
		}
		attempt.Status = "succeeded"
	}
	if e = a.Repo.Settle(ctx, attempt); e != nil {
		return StepResult{}, e
	}
	return attemptStep(attempt), nil
}
func attemptStep(attempt Attempt) StepResult {
	if attempt.Result.Outcome == "collaboration_candidate" && attempt.Status == "succeeded" {
		return StepResult{Outcome: "completed", Result: attempt.Result, Step: attempt.Step, Reason: "协作岗位候选已保存，仍待独立审阅与作者采用"}
	}
	if attempt.Result.Outcome == "drama_agent_candidate" && attempt.Status == "succeeded" {
		return StepResult{Outcome: "completed", Result: attempt.Result, Step: attempt.Step, Reason: "岗位候选已保存；专业判断、用户采用与正式正文分别审阅"}
	}
	if attempt.Result.Outcome == "interview_program_candidate" && attempt.Status == "succeeded" {
		return StepResult{Outcome: "completed", Result: attempt.Result, Step: attempt.Step}
	}
	out := StepResult{Result: attempt.Result, Step: attempt.Step}
	if attempt.Result.Outcome == "long_video_recut_candidate" && attempt.Status == "succeeded" {
		out.Outcome = "completed"
		out.Reason = "短片选段候选已保存，等待作者独立核对；画面尚待制作"
		return out
	}
	if attempt.Result.Outcome == "comic_structure_candidate" && attempt.Status == "succeeded" {
		out.Outcome = "completed"
		out.Reason = "六格结构候选已保存，等待作者独立核对；画面尚待制作"
		return out
	}
	if attempt.Result.Outcome == "research_method_candidate" && attempt.Status == "succeeded" {
		out.Outcome = "completed"
		out.Reason = "原资料写作候选已保存，仍需作者核对，未自动改稿或通过人工审阅"
		return out
	}
	if attempt.Result.Outcome == "story_method_outline_candidate" && attempt.Status == "succeeded" {
		out.Outcome = "completed"
		out.Reason = "原结构提案已保存为候选，仍须作者编辑与确认"
		return out
	}
	if attempt.Result.Outcome == "story_method_outline_denied" {
		out.Outcome = "failed"
		out.Reason = "原输出未形成可确认提案，未改作品"
		if attempt.Error != nil {
			out.Reason = attempt.Error.Error()
		}
		return out
	}
	if outcome, reason, ok := textRevisionAttemptOutcome(attempt); ok {
		out.Outcome, out.Reason = outcome, reason
		return out
	}
	if outcome, reason, ok := storyOutlineAttemptOutcome(attempt); ok {
		out.Outcome, out.Reason = outcome, reason
		return out
	}
	switch attempt.Status {
	case "succeeded":
		out.Outcome = "completed"
		if len(attempt.Result.ToolCalls) > 0 {
			out.Outcome = "continue"
		}
	case "unknown_outcome":
		out.Outcome = "unknown_outcome"
	case "failed":
		out.Outcome = "failed"
	default:
		out.Outcome = "requires_input"
	}
	if attempt.Error != nil {
		out.Reason = strings.TrimSpace(attempt.Error.Error())
	}
	return out
}
