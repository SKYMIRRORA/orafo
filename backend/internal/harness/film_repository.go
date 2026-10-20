package harness

import (
	"context"
	"errors"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type FilmSourceLoader func(context.Context, pgx.Tx, Scope, domain.FilmSourceSelectionV1, domain.FilmSourceDependenciesV1) (domain.FrozenFilmSourceV1, error)

func (r *Repository) ConfigureFilmStore() {
	r.LoadFilmSource = func(ctx context.Context, tx pgx.Tx, scope Scope, selection domain.FilmSourceSelectionV1, deps domain.FilmSourceDependenciesV1) (domain.FrozenFilmSourceV1, error) {
		source, err := data.ResolveFilmSourceTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, selection, deps)
		if err != nil {
			return source, err
		}
		return source, data.ValidateFilmGenerationDependenciesTx(ctx, tx, scope.ProjectID, scope.BranchID, source)
	}
}
func filmSourceError(err error) error {
	var d *domain.Error
	if errors.As(err, &d) {
		switch d.Code {
		case "film_source_changed":
			return &RuntimeError{"FILM_SOURCE_CHANGED", d.Message}
		case "film_step_invalid", "film_source_invalid":
			return &RuntimeError{"FILM_GENERATION_INVALID", d.Message}
		}
	}
	return err
}
func (s *Service) createFilmRun(ctx context.Context, scope Scope, in CreateFilmRunRequest) (created Run, resultErr error) {
	if err := normalizeFilmRequest(scope, in); err != nil {
		return Run{}, err
	}
	scope.BranchID = in.BranchID
	tx, err := s.Repo.Pool.Begin(ctx)
	if err != nil {
		return Run{}, err
	}
	defer tx.Rollback(ctx)
	// All runtime entrypoints share this identity lock, including durable rejects.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-text-run:"+in.RunID); err != nil {
		return Run{}, err
	}
	if err = rejectCharacterMethodRunID(ctx, tx, in.RunID); err != nil {
		return Run{}, err
	}
	if err = rejectStoryMethodRunReuse(ctx, tx, in.RunID); err != nil {
		return Run{}, err
	}

	if err = lockTextRevisionAuthority(ctx, tx, scope); err != nil {
		return Run{}, err
	}
	old, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.RunID))
	if err == nil {
		if old.FilmSelection == nil || filmIdentity(old.Scope) != filmIdentity(scope) || !reflect.DeepEqual(old.FilmSelection.Request, in) {
			return Run{}, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已绑定另一份完整请求"}
		}
		if err = validateFilmRun(old); err != nil {
			return Run{}, err
		}
		return old, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Run{}, err
	}
	admission, err := scanFilmAdmission(tx.QueryRow(ctx, `SELECT `+filmAdmissionColumns+` FROM runtime_film_run_admissions WHERE run_id=$1`, in.RunID))
	if err == nil {
		return Run{}, sameFilmAdmission(admission, scope, in)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Run{}, err
	}
	var occupied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1)`, in.RunID).Scan(&occupied); err != nil {
		return Run{}, err
	}
	if occupied {
		return Run{}, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已有其他永久准入记录"}
	}
	defer func() {
		resultErr = filmSourceError(resultErr)
		if filmConfirmedRejection(resultErr) {
			resultErr = persistFilmRejection(ctx, tx, scope, in, resultErr)
		}
	}()
	if s.Repo.LoadFilmSource == nil {
		return Run{}, &RuntimeError{"FILM_UNAVAILABLE", "制作来源读取未配置"}
	}
	source, err := s.Repo.LoadFilmSource(ctx, tx, scope, in.Source, filmDependencies(in.Generation))
	if err != nil {
		return Run{}, err
	}
	run, err := s.prepareFilmRun(ctx, scope, in, source)
	if err != nil {
		return Run{}, err
	}
	if err = s.Repo.lockFilmAdmission(ctx, tx, run); err != nil {
		return Run{}, err
	}
	if err = checkProjectProduction(ctx, tx, run.Scope); err != nil {
		return Run{}, err
	}
	if err = s.Repo.rejectDuplicateFilm(ctx, tx, run); err != nil {
		return Run{}, err
	}
	if err = s.Repo.rejectDuplicateSpeech(ctx, tx, run); err != nil {
		return Run{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'queued',$6)`, run.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, run.SessionID, marshal(run)); err != nil {
		return Run{}, err
	}
	if err = appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"kind": "film-generation", "generation": in.Generation.Kind, "sourceDigest": source.Digest, "requestHash": filmRequestHash(filmIdentity(scope), in), "candidateOnly": true, "providerCallsAuthorized": in.Generation.Kind != "speech-assembly"}); err != nil {
		return Run{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind) VALUES($1,'start')`, run.ID); err != nil {
		return Run{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Run{}, err
	}
	return s.Repo.Get(ctx, run.ID)
}
func (r *Repository) lockFilmAdmission(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.FilmSelection == nil {
		return nil
	}
	if err := validateFilmRun(run); err != nil {
		return err
	}
	if err := lockTextRevisionAuthority(ctx, tx, run.Scope); err != nil {
		return err
	}
	if r.LoadFilmSource == nil {
		return &RuntimeError{"FILM_UNAVAILABLE", "制作来源读取未配置"}
	}
	f := run.FilmSelection
	current, err := r.LoadFilmSource(ctx, tx, run.Scope, f.Request.Source, filmDependencies(f.Request.Generation))
	if err != nil {
		return filmSourceError(err)
	}
	if current.Digest != f.Source.Digest {
		return &RuntimeError{"FILM_SOURCE_CHANGED", "实际消费来源已变化；保留原制作，不替换旧输入"}
	}
	return nil
}
func (r *Repository) checkFilmSource(ctx context.Context, run Run) error {
	if run.FilmSelection == nil {
		return nil
	}
	if err := validateFilmRun(run); err != nil {
		return err
	}
	if r.LoadFilmSource == nil {
		return &RuntimeError{"FILM_UNAVAILABLE", "制作来源读取未配置"}
	}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = readStoryOutlineAuthority(ctx, tx, run.Scope, false); err != nil {
		return err
	}
	f := run.FilmSelection
	now, err := r.LoadFilmSource(ctx, tx, run.Scope, f.Request.Source, filmDependencies(f.Request.Generation))
	if err != nil {
		return filmSourceError(err)
	}
	if now.Digest != f.Source.Digest {
		return &RuntimeError{"FILM_SOURCE_CHANGED", "制作所需来源已变化；不会重新解释原请求"}
	}
	return tx.Commit(ctx)
}
func (r *Repository) rejectDuplicateFilm(ctx context.Context, tx pgx.Tx, run Run) error {
	kind := run.FilmSelection.Request.Generation.Kind
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "film-target:"+run.Scope.ProjectID+":"+run.Scope.BranchID+":"+run.Scope.ObjectIDs[0]+":"+kind); err != nil {
		return err
	}
	var active bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs r WHERE r.id<>$1 AND r.workspace_id=$2 AND r.project_id=$3 AND r.data #>> '{scope,branchId}'=$4 AND r.data #>> '{scope,objectIds,0}'=$5 AND (r.data #>> '{filmSelection,request,generation,kind}'=$6 OR (r.data #>> '{productionDomain,kind}'='story-short-v1' AND r.data #>> '{storyMethodMedia,request,generation,kind}'=$7)) AND (r.state NOT IN ('succeeded','failed','cancelled') OR EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=r.id AND a.status IN ('dispatching','unknown_outcome','accepted_pending'))))`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], kind, run.Modality).Scan(&active)
	if err != nil {
		return err
	}
	if active {
		return &RuntimeError{"FILM_ACTIVE_CONFLICT", "这一项已有未明确结束的制作；先核对原 Run，不换身份重发"}
	}
	return nil
}
