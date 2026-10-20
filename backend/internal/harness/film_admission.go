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

type FilmRunAdmission struct {
	Kind          string                      `json:"kind"`
	SchemaVersion int                         `json:"schemaVersion"`
	State         string                      `json:"state"`
	Scope         domain.TextRevisionIdentity `json:"scope"`
	RunID         string                      `json:"runId"`
	Request       *CreateFilmRunRequest       `json:"request"`
	RequestHash   string                      `json:"requestHash"`
	InputDigest   string                      `json:"inputDigest"`
	Code          string                      `json:"code"`
	Message       string                      `json:"message"`
	RecordedAt    *time.Time                  `json:"recordedAt"`
}
type filmAdmissionError struct{ Admission FilmRunAdmission }

func (e *filmAdmissionError) Error() string {
	return e.Admission.Code + ": " + e.Admission.Message
}
func (e *filmAdmissionError) Unwrap() error {
	return &RuntimeError{e.Admission.Code, e.Admission.Message}
}
func filmRequestHash(scope domain.TextRevisionIdentity, in CreateFilmRunRequest) string {
	return textRevisionHash(struct {
		Scope   domain.TextRevisionIdentity `json:"scope"`
		Request CreateFilmRunRequest        `json:"request"`
	}{scope, in})
}

const filmAdmissionColumns = `run_id,workspace_id::text,project_id::text,branch_id::text,actor_id::text,request,request_hash,code,message,recorded_at`

func scanFilmAdmission(row rowScanner) (FilmRunAdmission, error) {
	a := FilmRunAdmission{Kind: "harness-film-run-admission", SchemaVersion: 1, State: "rejected"}
	var raw []byte
	var at time.Time
	err := row.Scan(&a.RunID, &a.Scope.WorkspaceID, &a.Scope.ProjectID, &a.Scope.BranchID, &a.Scope.ActorID, &raw, &a.RequestHash, &a.Code, &a.Message, &at)
	if err != nil {
		return a, err
	}
	var in CreateFilmRunRequest
	if err = json.Unmarshal(raw, &in); err != nil {
		return a, err
	}
	a.Request = &in
	a.RecordedAt = &at
	if a.RunID != in.RunID || a.Scope.BranchID != in.BranchID || a.RequestHash != filmRequestHash(a.Scope, in) || (a.Code != "FILM_SOURCE_CHANGED" && a.Code != "FILM_GENERATION_INVALID") {
		return a, &RuntimeError{"FILM_UNAVAILABLE", "原创建拒绝记录不完整"}
	}
	return a, nil
}
func acceptedFilmAdmission(run Run) (FilmRunAdmission, error) {
	if run.FilmSelection == nil {
		return FilmRunAdmission{}, pgx.ErrNoRows
	}
	f := run.FilmSelection
	if err := validateFilmRun(run); err != nil {
		return FilmRunAdmission{}, err
	}
	digest := f.Digest
	in := f.Request
	at := run.CreatedAt
	return FilmRunAdmission{Kind: "harness-film-run-admission", SchemaVersion: 1, State: "accepted", Scope: f.Scope, RunID: run.ID, Request: &in, RequestHash: filmRequestHash(f.Scope, in), InputDigest: digest, Code: "FILM_RUN_ACCEPTED", Message: "原制作请求已保存；生成状态请读取原任务", RecordedAt: &at}, nil
}

// Reader checks current permission and the full actor/project/branch identity.
// not_found is explicit, scoped and read-only; it does not itself resend a Run.
func (r *Repository) FilmRunAdmission(ctx context.Context, scope Scope, id string) (FilmRunAdmission, error) {
	if !domain.ValidProjectRecipeID(id) {
		return FilmRunAdmission{}, pgx.ErrNoRows
	}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return FilmRunAdmission{}, err
	}
	defer tx.Rollback(ctx)
	if err = readStoryOutlineAuthority(ctx, tx, scope, false); err != nil {
		return FilmRunAdmission{}, err
	}
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, id))
	if err == nil {
		if run.FilmSelection == nil || filmIdentity(run.Scope) != filmIdentity(scope) {
			return FilmRunAdmission{}, pgx.ErrNoRows
		}
		a, err := acceptedFilmAdmission(run)
		if err != nil {
			return a, err
		}
		return a, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return FilmRunAdmission{}, err
	}
	a, err := scanFilmAdmission(tx.QueryRow(ctx, `SELECT `+filmAdmissionColumns+` FROM runtime_film_run_admissions WHERE run_id=$1`, id))
	if err == nil {
		if a.Scope != filmIdentity(scope) {
			return FilmRunAdmission{}, pgx.ErrNoRows
		}
		return a, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}
	// An ID already owned by another typed admission must never be advertised
	// as an available story identity.
	var taken bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1)`, id).Scan(&taken); err != nil {
		return a, err
	}
	if taken {
		return a, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已被其他原请求占用"}
	}
	a = FilmRunAdmission{Kind: "harness-film-run-admission", SchemaVersion: 1, State: "not_found", Scope: filmIdentity(scope), RunID: id, Code: "FILM_RUN_NOT_FOUND", Message: "当前原身份下尚无制作或永久拒绝记录；仅显式操作可继续同一原请求"}
	return a, tx.Commit(ctx)
}
func filmConfirmedRejection(err error) bool {
	var e *RuntimeError
	if !errors.As(err, &e) {
		return false
	}
	return e.Code == "FILM_SOURCE_CHANGED" || e.Code == "FILM_GENERATION_INVALID"
}
func persistFilmRejection(ctx context.Context, tx pgx.Tx, scope Scope, in CreateFilmRunRequest, cause error) error {
	var e *RuntimeError
	if !errors.As(cause, &e) {
		return cause
	}
	identity := filmIdentity(scope)
	if _, err := tx.Exec(ctx, `INSERT INTO runtime_film_run_admissions(run_id,workspace_id,project_id,branch_id,actor_id,request,request_hash,code,message) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.RunID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(in), filmRequestHash(identity, in), e.Code, e.Message); err != nil {
		return err
	}
	a, err := scanFilmAdmission(tx.QueryRow(ctx, `SELECT `+filmAdmissionColumns+` FROM runtime_film_run_admissions WHERE run_id=$1`, in.RunID))
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return &filmAdmissionError{a}
}
func sameFilmAdmission(a FilmRunAdmission, scope Scope, in CreateFilmRunRequest) error {
	if a.Scope != filmIdentity(scope) || a.Request == nil || !reflect.DeepEqual(*a.Request, in) {
		return &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已绑定其他完整创建请求"}
	}
	return &filmAdmissionError{a}
}
