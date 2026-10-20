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

// This is an admission fact, never a Run or a business command receipt.
type TextRevisionRunAdmission struct {
	Kind          string                       `json:"kind"`
	SchemaVersion int                          `json:"schemaVersion"`
	State         string                       `json:"state"`
	Scope         domain.TextRevisionIdentity  `json:"scope"`
	Request       CreateTextRevisionRunRequest `json:"request"`
	RequestHash   string                       `json:"requestHash"`
	Code          string                       `json:"code"`
	Message       string                       `json:"message"`
	RecordedAt    time.Time                    `json:"recordedAt"`
}
type textRevisionAdmissionError struct{ Admission TextRevisionRunAdmission }

func (e *textRevisionAdmissionError) Error() string {
	return e.Admission.Code + ": " + e.Admission.Message
}
func (e *textRevisionAdmissionError) Unwrap() error {
	return &RuntimeError{e.Admission.Code, e.Admission.Message}
}

const textRunAdmissionColumns = `workspace_id::text,project_id::text,branch_id::text,actor_id::text,request,request_hash,code,message,recorded_at`

func scanTextRunAdmission(row rowScanner) (TextRevisionRunAdmission, error) {
	a := TextRevisionRunAdmission{Kind: "harness-text-run-admission", SchemaVersion: 1, State: "rejected"}
	var raw []byte
	err := row.Scan(&a.Scope.WorkspaceID, &a.Scope.ProjectID, &a.Scope.BranchID, &a.Scope.ActorID, &raw, &a.RequestHash, &a.Code, &a.Message, &a.RecordedAt)
	if err != nil {
		return a, err
	}
	if err = json.Unmarshal(raw, &a.Request); err != nil {
		return a, err
	}
	if a.RequestHash != textRunRequestHash(a.Scope, a.Request) {
		return a, &RuntimeError{"TEXT_REVISION_UNAVAILABLE", "原创建拒绝记录不完整"}
	}
	return a, nil
}
func textRunRequestHash(scope domain.TextRevisionIdentity, in CreateTextRevisionRunRequest) string {
	return textRevisionHash(struct {
		Scope   domain.TextRevisionIdentity  `json:"scope"`
		Request CreateTextRevisionRunRequest `json:"request"`
	}{scope, in})
}
func textRunIdentity(scope Scope) domain.TextRevisionIdentity {
	return domain.TextRevisionIdentity{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID}
}
func (r *Repository) TextRevisionRunAdmission(ctx context.Context, scope Scope, runID string) (TextRevisionRunAdmission, error) {
	if !textRevisionUUID(runID) {
		return TextRevisionRunAdmission{}, pgx.ErrNoRows
	}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return TextRevisionRunAdmission{}, err
	}
	defer tx.Rollback(ctx)
	// Read-only fresh authorization; avoid row-locking in a read-only transaction.
	a, err := scanTextRunAdmission(tx.QueryRow(ctx, `SELECT `+textRunAdmissionColumns+` FROM runtime_text_revision_run_admissions WHERE run_id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4`, runID, scope.WorkspaceID, scope.ProjectID, scope.ActorID))
	if err != nil {
		return a, err
	}
	scope.BranchID = a.Scope.BranchID
	if err = readTextRevisionAuthority(ctx, tx, scope); err != nil {
		return TextRevisionRunAdmission{}, err
	}
	return a, tx.Commit(ctx)
}
func readTextRevisionAuthority(ctx context.Context, q branchQuery, scope Scope) error {
	var role string
	err := q.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE m.workspace_id::text=$1 AND m.user_id::text=$2 AND p.id::text=$3 AND m.disabled_at IS NULL AND p.status<>'archived'`, scope.WorkspaceID, scope.ActorID, scope.ProjectID).Scan(&role)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err != nil || (role != "owner" && role != "editor") {
		return &RuntimeError{"AUTH_REVOKED", "当前成员编辑权限已变化"}
	}
	return validateBranch(ctx, q, scope, false)
}
func rejectTextRunIDReuse(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-text-run:"+id); err != nil {
		return err
	}
	if err := rejectCharacterMethodRunID(ctx, tx, id); err != nil {
		return err
	}
	if e := rejectStoryMethodRunReuse(ctx, tx, id); e != nil {
		return e
	}

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_model_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1)`, id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已有永久创建拒绝记录"}
	}
	return nil
}
func textRunConfirmedRejection(err error) bool {
	var e *RuntimeError
	if !errors.As(runtimeDomainError(err), &e) {
		return false
	}
	switch e.Code {
	case "TEXT_REVISION_SOURCE_CONFLICT", "CONTEXT_TOO_LARGE", "TEXT_REVISION_SCOPE_CONFLICT", "TEXT_REVISION_UNSUPPORTED_TARGET", "TEXT_REVISION_INVALID_TARGET", "NOT_FOUND", "TEXT_REVISION_SELECTION_INVALID":
		return true
	}
	return false
}
func persistTextRunRejection(ctx context.Context, tx pgx.Tx, scope Scope, in CreateTextRevisionRunRequest, cause error) error {
	var e *RuntimeError
	if !errors.As(runtimeDomainError(cause), &e) {
		return cause
	}
	identity := textRunIdentity(scope)
	if _, err := tx.Exec(ctx, `INSERT INTO runtime_text_revision_run_admissions(run_id,workspace_id,project_id,branch_id,actor_id,request,request_hash,code,message) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.RunID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(in), textRunRequestHash(identity, in), e.Code, e.Message); err != nil {
		return err
	}
	a, err := scanTextRunAdmission(tx.QueryRow(ctx, `SELECT `+textRunAdmissionColumns+` FROM runtime_text_revision_run_admissions WHERE run_id=$1`, in.RunID))
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return &textRevisionAdmissionError{a}
}
func checkTextRunAdmission(a TextRevisionRunAdmission, scope Scope, in CreateTextRevisionRunRequest) error {
	if a.Scope != textRunIdentity(scope) || !reflect.DeepEqual(a.Request, in) {
		return &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已绑定其他完整创建请求"}
	}
	return &textRevisionAdmissionError{a}
}
