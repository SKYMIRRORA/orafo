package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/activity"
	"orafo/internal/creativeteam"
	"orafo/internal/gateway"
	"time"
)

// Only the gateway may produce a provider ticket. Protected attempt storage
// owns temporary download URLs and the configuration fingerprint.
func (r *Repository) CheckpointProvider(ctx context.Context, op string, job gateway.ProviderJob) error {
	sovits := job.Kind == "gptsovits-tts" && job.ID == op && job.DownloadURL == "" && job.Characters > 0 && job.Characters <= 2000 && len(job.RequestHash) == 64
	if job.ID == "" || job.ConfigurationID == "" || (job.Kind != "dashscope-tts" && job.Kind != "minimax-video-v2" && !sovits) {
		return errors.New("PROVIDER_RECEIPT_INVALID")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var runID string
	if e = tx.QueryRow(ctx, `SELECT run_id FROM runtime_attempts WHERE operation_id=$1`, op).Scan(&runID); e != nil {
		return e
	}
	var state string
	if e = tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1 FOR UPDATE`, runID).Scan(&state); e != nil {
		return e
	}
	var old gateway.Result
	var raw []byte
	var requestRaw []byte
	var status string
	if e = tx.QueryRow(ctx, `SELECT status,result,request FROM runtime_attempts WHERE operation_id=$1 FOR UPDATE`, op).Scan(&status, &raw, &requestRaw); e != nil {
		return e
	}
	if e = json.Unmarshal(raw, &old); e != nil {
		return e
	}
	if sovits {
		var original gateway.Request
		if json.Unmarshal(requestRaw, &original) != nil || !gateway.SovitsReceiptMatches(original, job) {
			return errors.New("PROVIDER_RECEIPT_INVALID")
		}
	}
	if old.ProviderJob != nil {
		if old.ProviderJob.ID != job.ID || old.ProviderJob.Kind != job.Kind || old.ProviderJob.ConfigurationID != job.ConfigurationID || old.ProviderJob.RequestHash != job.RequestHash {
			return &RuntimeError{"PROVIDER_RECEIPT_CONFLICT", "Original provider task is immutable"}
		}
		return tx.Commit(ctx)
	}
	if status != "dispatching" {
		return &RuntimeError{"PROVIDER_RECEIPT_STATE", "Attempt no longer accepts a new receipt"}
	}
	var deleted bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_payload_purge WHERE operation_id=$1)`, op).Scan(&deleted); e != nil {
		return e
	}
	if deleted {
		return &RuntimeError{"SOURCE_DELETED", "Deleted request material cannot be restored"}
	}
	old.ProviderJob = &job
	old.ProviderRequestID = job.ID
	old.Outcome = "accepted"
	if sovits {
		old.Outcome = "unknown_outcome"
	}
	old.UsageCertainty = "unreported"
	if _, e = tx.Exec(ctx, `UPDATE runtime_attempts SET status='accepted_pending',result=$2,updated_at=now() WHERE operation_id=$1`, op, marshal(old)); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_budget SET status='pending_retrieval' WHERE operation_id=$1`, op); e != nil {
		return e
	}
	event := "provider.accepted"
	if sovits {
		// The bridge identity is saved before dispatch; acceptance or audio
		// success has not yet been observed.
		event = "provider.dispatch_recorded"
	}
	if e = appendEvent(ctx, tx, runID, event, map[string]any{"operationId": op, "providerJobId": job.ID, "providerKind": job.Kind, "retrieval": "same_ticket_read_only"}); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func publicRuntimeValue(value any) any {
	raw, e := json.Marshal(value)
	if e != nil {
		return value
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var out any
	if decoder.Decode(&out) != nil {
		return value
	}
	var redact func(any)
	redact = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if personal, ok := x["personalAgent"].(map[string]any); ok {
				if member, ok := personal["memberDefinition"].(map[string]any); ok {
					personal["memberDefinitionRef"] = member["definitionRef"]
					if def, ok := member["definition"].(map[string]any); ok {
						policy := def["conversationPolicy"]
						if policy == nil {
							policy = map[string]any{"toolIds": creativeteam.MemberConversationTools(), "maxSteps": 6}
						}
						personal["memberPolicy"] = policy
					}
					delete(personal, "memberDefinition")
				}
			}
			if binding, ok := x["agentMedia"].(map[string]any); ok {
				metadata := map[string]any{}
				for _, key := range []string{"schemaVersion", "kind", "personaId", "operationId", "definitionRef", "prepareCommandId", "inputDigest", "sourceDigest", "quoteDigest"} {
					if value, present := binding[key]; present {
						metadata[key] = value
					}
				}
				x["agentMedia"] = metadata
			}
			if _, inspection := x["sandboxInspection"].(map[string]any); inspection && x["modality"] == "inspection" {
				if id, ok := x["id"].(string); ok && id != "" {
					// Old inspection rows may retain a private conversation UUID.
					// Public project metadata always uses this operation's own ID,
					// including before its owner replays the original tool call.
					x["sessionId"] = id
				}
			}
			if rawSelection, ok := x["textRevisionSelection"]; ok {
				var frozen TextRevisionSelectionV1
				if json.Unmarshal(marshal(rawSelection), &frozen) == nil {
					x["textRevisionSelection"] = textRevisionSelectionView(frozen)
				} else {
					delete(x, "textRevisionSelection")
				}
			}
			delete(x, "referenceConfigurationId")
			if film, ok := x["filmSelection"].(map[string]any); ok {
				delete(film, "configurationId")
			}
			if speech, ok := x["speechSegment"].(map[string]any); ok {
				delete(speech, "configurationId")
			}
			if job, ok := x["providerJob"].(map[string]any); ok {
				delete(job, "downloadUrl")
				delete(job, "configurationId")
				delete(job, "requestHash")
			}
			for _, child := range x {
				redact(child)
			}
		case []any:
			for _, child := range x {
				redact(child)
			}
		}
	}
	redact(out)
	return out
}
func publicProviderResult(result gateway.Result) gateway.Result {
	if result.ProviderJob != nil {
		job := *result.ProviderJob
		job.DownloadURL = ""
		job.ConfigurationID = ""
		job.RequestHash = ""
		result.ProviderJob = &job
	}
	return result
}
func (a *Activities) retrieveProvider(ctx context.Context, run Run, attempt Attempt) (StepResult, error) {
	// Recovery is deliberately independent of a newly edited goal or new model
	// default. It uses the original request and original configuration binding.
	callCtx, finish := a.providerContext(ctx, run.ID, attempt.OperationID)
	defer finish()
	result, e := a.Gateway.ResumeProvider(callCtx, attempt.Request, *attempt.Result.ProviderJob)
	return a.finishProviderResponse(ctx, run, attempt, result, e)
}

func (s *Service) validateMediaRun(in CreateRunRequest) error {
	media := in.Modality == "speech" || in.Modality == "video"
	if !media {
		if in.Speech != nil || in.Video != nil {
			return &RuntimeError{"CONTROL_UNSUPPORTED", "Speech/video controls require their matching modality"}
		}
		return nil
	}
	if in.Mode != "delegate" || in.Budget.MaxSteps != 1 {
		return &RuntimeError{"GENERATION_NOT_AUTHORIZED", "Speech/video requires delegate mode with maxSteps=1"}
	}
	if in.SkillRef != "" || in.ImageEdit != nil || in.Size != "" || len(in.Prompt.Sections) > 0 || len(in.Prompt.Variables) > 0 {
		return &RuntimeError{"CONTROL_UNSUPPORTED", "Media generation uses the explicit speech/video recipe; unsupported method or image controls are not silently ignored"}
	}
	if in.Modality == "speech" && (in.Speech == nil || in.Video != nil || in.Budget.MaxAudio < 1) {
		return &RuntimeError{"SPEECH_INPUT_REQUIRED", "Speech requires speech input and maxAudio >= 1"}
	}
	if in.Modality == "video" && (in.Video == nil || in.Speech != nil || in.Budget.MaxVideos < 1) {
		return &RuntimeError{"VIDEO_INPUT_REQUIRED", "Video requires video input and maxVideos >= 1"}
	}
	// Resolved binary reference controls are validated after authorized pinning.
	if in.Modality == "video" && len(in.ReferenceInputs) > 0 {
		return nil
	}
	return s.Gateway.Validate(gateway.Request{Modality: in.Modality, Count: 1, Messages: []gateway.Message{{Role: "user", Content: in.Goal}}, Speech: in.Speech, Video: in.Video, Checkpoint: func(context.Context, gateway.ProviderJob) error { return nil }})
}

// Both initial submission and ticket retrieval heartbeat, and cancellation only
// stops local HTTP waiting. It never claims to cancel a provider's paid job.
func (a *Activities) providerContext(ctx context.Context, runID, op string) (context.Context, func()) {
	if activity.IsActivity(ctx) {
		activity.RecordHeartbeat(ctx, op)
	}
	callCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				cancel()
				return
			case <-ticker.C:
				if activity.IsActivity(ctx) {
					activity.RecordHeartbeat(ctx, op)
				}
				live, e := a.Repo.Get(ctx, runID)
				if e == nil && live.Control == "cancel" {
					cancel()
					return
				}
			}
		}
	}()
	return callCtx, func() { close(done); cancel() }
}
func (a *Activities) finishProviderResponse(ctx context.Context, run Run, attempt Attempt, result gateway.Result, err error) (StepResult, error) {
	if err == nil {
		if problem := productionImageDimensions(run, result); problem != nil {
			if e := a.saveSpool(attempt.OperationID, result); e != nil {
				return StepResult{}, fmt.Errorf("original image result could not be retained: %w", e)
			}
			err = problem
			result.Outcome = "confirmed_failed"
		}
	}
	a.finishMeter(ctx, run, attempt.Request, result, err)
	if err != nil {
		var providerError *gateway.Error
		if !errors.As(err, &providerError) {
			providerError = &gateway.Error{Code: "PROVIDER_OUTCOME_UNKNOWN", Message: "Provider response was not settled", Certainty: "unknown_outcome"}
		}
		attempt.Error = providerError
		attempt.Result = result
		attempt.Status = "failed"
		if providerError.Certainty == "unknown_outcome" {
			attempt.Status = "unknown_outcome"
		}
		if result.ProviderJob != nil && (providerError.Certainty == "accepted_pending" || providerError.Certainty == "unknown_outcome") {
			attempt.Status = "accepted_pending"
			message := "供应商已受理，原票据已保存。继续取回原结果不会重复提交生成。 "
			if result.ProviderJob.Kind == "gptsovits-tts" {
				message = "原合成操作已记录，结果仍待核对。继续取回只读取原操作，不会重新生成。 "
			}
			attempt.Error = &gateway.Error{Code: "PROVIDER_RETRIEVAL_PENDING", Message: message + providerError.Message, Certainty: "accepted_pending"}
		}
		if e := a.Repo.Settle(ctx, attempt); e != nil {
			return StepResult{}, e
		}
		if isDramaAgentRun(run) {
			deleted, e := a.Repo.PayloadDeleted(ctx, attempt.OperationID)
			if e != nil {
				return StepResult{}, e
			}
			if deleted {
				original, e := a.Repo.Attempt(ctx, attempt.OperationID)
				if e != nil {
					return StepResult{}, e
				}
				return attemptStep(original), nil
			}
		}
		return attemptStep(attempt), nil
	}
	// New assistant policies store text replies in the original PostgreSQL
	// attempt before tools. A missing worker-local spool is then recoverable
	// without another model request. Binary results retain their original path.
	if agentDurableLoop(run) && len(result.Artifacts) == 0 {
		attempt.Result = result
		var e error
		attempt, e = a.Repo.persistAgentReply(ctx, run, attempt)
		if e != nil {
			var rejected *RuntimeError
			if !errors.As(e, &rejected) {
				// A temporary database fault must not discard a complete reply.
				// Keep the original local recovery path as a fallback; an explicit
				// purge/plan rejection must never restore the payload to disk.
				if spoolError := a.saveSpool(attempt.OperationID, result); spoolError != nil {
					return StepResult{}, fmt.Errorf("provider output received; original database and local receipts unavailable, do not regenerate: %w", errors.Join(e, spoolError))
				}
				return StepResult{}, fmt.Errorf("provider output received; original local receipt retained pending database recovery, do not regenerate: %w", e)
			}
			return StepResult{}, fmt.Errorf("provider output received; original reply could not be retained, do not regenerate: %w", e)
		}
		return a.finalize(ctx, run, attempt)
	}
	if e := a.saveSpool(attempt.OperationID, result); e != nil {
		return StepResult{}, fmt.Errorf("provider output received; durable spool unavailable, do not regenerate: %w", e)
	}
	attempt.Result = result
	return a.finalize(ctx, run, attempt)
}

func (r *Repository) mediaBudgetUsed(ctx context.Context, tx pgx.Tx, run Run, req gateway.Request) error {
	if req.Modality != "speech" && req.Modality != "video" {
		return nil
	}
	if !run.Scope.AllowGeneration || run.Mode != "delegate" || run.Budget.MaxSteps != 1 {
		return &RuntimeError{"GENERATION_NOT_AUTHORIZED", "Speech/video requires one explicit delegated operation"}
	}
	var count int
	if e := tx.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts a JOIN runtime_budget b ON b.operation_id=a.operation_id WHERE a.run_id=$1 AND a.request->>'modality'=$2 AND b.status<>'released'`, run.ID, req.Modality).Scan(&count); e != nil {
		return e
	}
	limit := run.Budget.MaxAudio
	if req.Modality == "video" {
		limit = run.Budget.MaxVideos
	}
	if count+req.Count > limit {
		return &RuntimeError{"BUDGET_BLOCKED", "Media quantity exhausted; accepted and unknown requests remain reserved"}
	}
	return nil
}
