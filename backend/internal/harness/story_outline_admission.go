package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type StoryOutlineRunAdmission struct {
	Kind          string                        `json:"kind"`
	SchemaVersion int                           `json:"schemaVersion"`
	State         string                        `json:"state"`
	Scope         domain.TextRevisionIdentity   `json:"scope"`
	RunID         string                        `json:"runId"`
	Request       *CreateStoryOutlineRunRequest `json:"request"`
	RequestHash   string                        `json:"requestHash"`
	InputDigest   string                        `json:"inputDigest"`
	Code          string                        `json:"code"`
	Message       string                        `json:"message"`
	RecordedAt    *time.Time                    `json:"recordedAt"`
}
type storyOutlineAdmissionError struct{ Admission StoryOutlineRunAdmission }

func (e *storyOutlineAdmissionError) Error() string {
	return e.Admission.Code + ": " + e.Admission.Message
}
func (e *storyOutlineAdmissionError) Unwrap() error {
	return &RuntimeError{e.Admission.Code, e.Admission.Message}
}
func storyOutlineRequestHash(scope domain.TextRevisionIdentity, in CreateStoryOutlineRunRequest) string {
	return textRevisionHash(struct {
		Scope   domain.TextRevisionIdentity  `json:"scope"`
		Request CreateStoryOutlineRunRequest `json:"request"`
	}{scope, in})
}

const storyAdmissionColumns = `run_id,workspace_id::text,project_id::text,branch_id::text,actor_id::text,request,request_hash,code,message,recorded_at`

func scanStoryAdmission(row rowScanner) (StoryOutlineRunAdmission, error) {
	a := StoryOutlineRunAdmission{Kind: "harness-story-outline-run-admission", SchemaVersion: 1, State: "rejected"}
	var raw []byte
	var at time.Time
	err := row.Scan(&a.RunID, &a.Scope.WorkspaceID, &a.Scope.ProjectID, &a.Scope.BranchID, &a.Scope.ActorID, &raw, &a.RequestHash, &a.Code, &a.Message, &at)
	if err != nil {
		return a, err
	}
	var in CreateStoryOutlineRunRequest
	if err = json.Unmarshal(raw, &in); err != nil {
		return a, err
	}
	a.Request = &in
	a.RecordedAt = &at
	if a.RunID != in.RunID || a.Scope.BranchID != in.BranchID || a.RequestHash != storyOutlineRequestHash(a.Scope, in) {
		return a, &RuntimeError{"STORY_OUTLINE_UNAVAILABLE", "原创建拒绝记录不完整"}
	}
	return a, nil
}
func acceptedStoryAdmission(run Run) (StoryOutlineRunAdmission, error) {
	if run.StoryOutlineSelection == nil {
		return StoryOutlineRunAdmission{}, pgx.ErrNoRows
	}
	f := run.StoryOutlineSelection
	if err := validateStoryOutlineRun(run); err != nil {
		return StoryOutlineRunAdmission{}, err
	}
	digest, err := domain.StoryOutlineInputDigest(f.Input)
	if err != nil {
		return StoryOutlineRunAdmission{}, err
	}
	in := f.Request
	at := run.CreatedAt
	return StoryOutlineRunAdmission{Kind: "harness-story-outline-run-admission", SchemaVersion: 1, State: "accepted", Scope: f.Scope, RunID: run.ID, Request: &in, RequestHash: storyOutlineRequestHash(f.Scope, in), InputDigest: digest, Code: "STORY_OUTLINE_RUN_ACCEPTED", Message: "原起稿请求已保存；生成状态请读取原任务", RecordedAt: &at}, nil
}

// Reader checks current permission and the full actor/project/branch identity.
// not_found is explicit, scoped and read-only; it does not itself resend a Run.
func (r *Repository) StoryOutlineRunAdmission(ctx context.Context, scope Scope, id string) (StoryOutlineRunAdmission, error) {
	if !domain.ValidProjectRecipeID(id) {
		return StoryOutlineRunAdmission{}, pgx.ErrNoRows
	}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return StoryOutlineRunAdmission{}, err
	}
	defer tx.Rollback(ctx)
	if err = readStoryOutlineAuthority(ctx, tx, scope, false); err != nil {
		return StoryOutlineRunAdmission{}, err
	}
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, id))
	if err == nil {
		if run.StoryOutlineSelection == nil || storyOutlineIdentity(run.Scope) != storyOutlineIdentity(scope) {
			return StoryOutlineRunAdmission{}, pgx.ErrNoRows
		}
		a, err := acceptedStoryAdmission(run)
		if err != nil {
			return a, err
		}
		return a, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return StoryOutlineRunAdmission{}, err
	}
	a, err := scanStoryAdmission(tx.QueryRow(ctx, `SELECT `+storyAdmissionColumns+` FROM runtime_story_outline_run_admissions WHERE run_id=$1`, id))
	if err == nil {
		if a.Scope != storyOutlineIdentity(scope) {
			return StoryOutlineRunAdmission{}, pgx.ErrNoRows
		}
		return a, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}
	// An ID already owned by another typed admission must never be advertised
	// as an available story identity.
	var taken bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1)`, id).Scan(&taken); err != nil {
		return a, err
	}
	if taken {
		return a, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已被其他原请求占用"}
	}
	a = StoryOutlineRunAdmission{Kind: "harness-story-outline-run-admission", SchemaVersion: 1, State: "not_found", Scope: storyOutlineIdentity(scope), RunID: id, Code: "STORY_OUTLINE_RUN_NOT_FOUND", Message: "当前原身份下尚无起稿或永久拒绝记录；仅显式操作可继续同一原请求"}
	return a, tx.Commit(ctx)
}
func storyOutlineConfirmedRejection(err error) bool {
	var e *RuntimeError
	if !errors.As(err, &e) {
		return false
	}
	return e.Code == "STORY_OUTLINE_SOURCE_CONFLICT" || e.Code == "STORY_OUTLINE_CONTEXT_TOO_LARGE"
}
func persistStoryOutlineRejection(ctx context.Context, tx pgx.Tx, scope Scope, in CreateStoryOutlineRunRequest, cause error) error {
	var e *RuntimeError
	if !errors.As(cause, &e) {
		return cause
	}
	identity := storyOutlineIdentity(scope)
	if _, err := tx.Exec(ctx, `INSERT INTO runtime_story_outline_run_admissions(run_id,workspace_id,project_id,branch_id,actor_id,request,request_hash,code,message) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.RunID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(in), storyOutlineRequestHash(identity, in), e.Code, e.Message); err != nil {
		return err
	}
	a, err := scanStoryAdmission(tx.QueryRow(ctx, `SELECT `+storyAdmissionColumns+` FROM runtime_story_outline_run_admissions WHERE run_id=$1`, in.RunID))
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return &storyOutlineAdmissionError{a}
}
func sameStoryAdmission(a StoryOutlineRunAdmission, scope Scope, in CreateStoryOutlineRunRequest) error {
	if a.Scope != storyOutlineIdentity(scope) || a.Request == nil || !reflect.DeepEqual(*a.Request, in) {
		return &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已绑定其他完整创建请求"}
	}
	return &storyOutlineAdmissionError{a}
}
