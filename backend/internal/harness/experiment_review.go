package harness

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5"
	"strings"
	"time"
)

type ExperimentReviewCommand struct {
	ID               string `json:"commandId"`
	ProjectID        string `json:"projectId"`
	ExperimentID     string `json:"experimentId"`
	ReviewID         string `json:"reviewId"`
	Kind             string `json:"kind"`
	CaseID           string `json:"caseId"`
	Repetition       int    `json:"repetition"`
	Blind            bool   `json:"blind"`
	ExpectedRevision int64  `json:"expectedRevision"`
	Judgment         string `json:"judgment"`
	Reason           string `json:"reason"`
}
type experimentReview struct {
	ID           string
	ExperimentID string
	CaseID       string
	Repetition   int
	ActorID      string
	Revision     int64
	Blind        bool
	ASide        string
	RevealedAt   sql.NullTime
	Judgment     string
	Reason       string
}

const experimentReviewColumns = `id,experiment_id,case_id,repetition,actor_id,revision,blind,a_side,revealed_at,judgment,reason`

func scanExperimentReview(row rowScanner) (experimentReview, error) {
	var r experimentReview
	e := row.Scan(&r.ID, &r.ExperimentID, &r.CaseID, &r.Repetition, &r.ActorID, &r.Revision, &r.Blind, &r.ASide, &r.RevealedAt, &r.Judgment, &r.Reason)
	return r, e
}

type ExperimentReviewOutput struct {
	Label          string            `json:"label"`
	State          State             `json:"state"`
	Text           string            `json:"text,omitempty"`
	InputTokens    int               `json:"inputTokens"`
	OutputTokens   int               `json:"outputTokens"`
	UsageCertainty string            `json:"usageCertainty"`
	CostStatus     string            `json:"costStatus"`
	Result         *ExperimentResult `json:"result,omitempty"`
	Run            *Run              `json:"run,omitempty"`
	Attempt        *Attempt          `json:"attempt,omitempty"`
}
type ExperimentReviewView struct {
	ID         string                   `json:"id"`
	CaseID     string                   `json:"caseId"`
	Repetition int                      `json:"repetition"`
	Revision   int64                    `json:"revision"`
	Blind      bool                     `json:"blind"`
	RevealedAt *time.Time               `json:"revealedAt,omitempty"`
	Judgment   string                   `json:"judgment"`
	Reason     string                   `json:"reason"`
	Rubric     string                   `json:"rubric"`
	Outputs    []ExperimentReviewOutput `json:"outputs"`
}

func (r *Repository) ExecuteExperimentReview(ctx context.Context, scope Scope, in ExperimentReviewCommand) (ExperimentReceipt, error) {
	var out ExperimentReceipt
	if !promptIdentityValid(in.ID) || !promptIdentityValid(in.ExperimentID) || !promptIdentityValid(in.ReviewID) {
		return out, &RuntimeError{"EXPERIMENT_REVIEW_ID_INVALID", "评议需要稳定的原命令与会话身份"}
	}
	if in.Kind != "review.begin" && in.Kind != "review.reveal" && in.Kind != "review.judge" {
		return out, &RuntimeError{"EXPERIMENT_REVIEW_KIND_INVALID", "此评议操作不受支持"}
	}
	hash := imageHash(marshal(in))
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if old, found, e := experimentCommandLock(ctx, tx, scope, in.ID, hash); e != nil || found {
		return old, e
	}
	if e = promptWriteAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	exp, e := scanExperiment(tx.QueryRow(ctx, `SELECT payload,revision,stopped,created_at FROM runtime_prompt_experiments WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, in.ExperimentID, scope.WorkspaceID, scope.ProjectID))
	if e != nil {
		return out, e
	}
	var review experimentReview
	if in.Kind == "review.begin" {
		if in.ExpectedRevision != 0 || in.Repetition < 1 || in.Repetition > 4 || !promptIdentityValid(in.CaseID) {
			return out, &RuntimeError{"EXPERIMENT_REVIEW_INPUT_INVALID", "选择本轮实际输入与重复序号"}
		}
		var count int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM runtime_prompt_experiment_samples WHERE experiment_id=$1 AND case_id=$2 AND repetition=$3`, exp.ID, in.CaseID, in.Repetition).Scan(&count); e != nil {
			return out, e
		}
		if count != 2 {
			return out, &RuntimeError{"EXPERIMENT_REVIEW_PAIR_INVALID", "此输入没有对应的两个固定样本"}
		}
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, strings.Join([]string{"experiment-review", exp.ID, in.CaseID, scope.ActorID}, ":")); e != nil {
			return out, e
		}
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_prompt_experiment_reviews WHERE experiment_id=$1 AND case_id=$2 AND repetition=$3 AND actor_id=$4)`, exp.ID, in.CaseID, in.Repetition, scope.ActorID).Scan(&exists); e != nil {
			return out, e
		}
		if exists {
			return out, &RuntimeError{"EXPERIMENT_REVIEW_CONFLICT", "此输入已有评议会话；重开原会话，不能重置揭盲历史"}
		}
		review = experimentReview{ID: in.ReviewID, ExperimentID: exp.ID, CaseID: in.CaseID, Repetition: in.Repetition, ActorID: scope.ActorID, Revision: 1, Blind: in.Blind, ASide: "baseline"}
		if in.Blind {
			var random [1]byte
			if _, e = rand.Read(random[:]); e != nil {
				return out, e
			}
			if random[0]&1 == 1 {
				review.ASide = "candidate"
			}
		} else {
			review.RevealedAt = sql.NullTime{Valid: true, Time: time.Now().UTC()}
		}
		_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_experiment_reviews(id,experiment_id,case_id,repetition,actor_id,blind,a_side,revealed_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, review.ID, exp.ID, review.CaseID, review.Repetition, scope.ActorID, review.Blind, review.ASide, review.RevealedAt)
		if e != nil {
			return out, e
		}
	} else {
		review, e = scanExperimentReview(tx.QueryRow(ctx, `SELECT `+experimentReviewColumns+` FROM runtime_prompt_experiment_reviews WHERE id=$1 AND experiment_id=$2 AND actor_id=$3 FOR UPDATE`, in.ReviewID, exp.ID, scope.ActorID))
		if e != nil {
			return out, e
		}
		if review.Revision != in.ExpectedRevision {
			return out, &RuntimeError{"EXPERIMENT_REVIEW_CONFLICT", "评议已变化，请保留输入并读取当前版本"}
		}
		if in.Kind == "review.reveal" {
			if review.RevealedAt.Valid {
				return out, &RuntimeError{"EXPERIMENT_REVEALED", "已经展示来源，不能恢复为盲评"}
			}
			review.RevealedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
			review.Revision++
			_, e = tx.Exec(ctx, `UPDATE runtime_prompt_experiment_reviews SET revealed_at=$2,revision=$3,updated_at=now() WHERE id=$1`, review.ID, review.RevealedAt.Time, review.Revision)
		} else {
			if in.Judgment != "A" && in.Judgment != "B" && in.Judgment != "tie" && in.Judgment != "abstain" && in.Judgment != "uncertain" {
				return out, &RuntimeError{"EXPERIMENT_JUDGMENT_REQUIRED", "请选择一方、平手、弃权或无法判断"}
			}
			if len(in.Reason) > 8192 {
				return out, &RuntimeError{"EXPERIMENT_REASON_TOO_LARGE", "评议说明超出受限载荷上限"}
			}
			if in.Judgment == "A" || in.Judgment == "B" || in.Judgment == "tie" {
				var count int
				e = tx.QueryRow(ctx, `SELECT count(DISTINCT s.id) FROM runtime_prompt_experiment_samples s JOIN runtime_prompt_experiment_results o ON o.sample_id=s.id WHERE s.experiment_id=$1 AND s.case_id=$2 AND s.repetition=$3 AND NOT o.deleted`, exp.ID, review.CaseID, review.Repetition).Scan(&count)
				if e != nil {
					return out, e
				}
				if count != 2 {
					return out, &RuntimeError{"EXPERIMENT_EVIDENCE_INCOMPLETE", "双方结果尚不完整；可弃权或记为无法判断，不能把技术失败当较差结果"}
				}
			}
			review.Revision++
			review.Judgment = in.Judgment
			review.Reason = in.Reason
			_, e = tx.Exec(ctx, `UPDATE runtime_prompt_experiment_reviews SET judgment=$2,reason=$3,revision=$4,updated_at=now() WHERE id=$1`, review.ID, in.Judgment, in.Reason, review.Revision)
		}
		if e != nil {
			return out, e
		}
	}
	out = ExperimentReceipt{ID: in.ID, ExperimentID: exp.ID, ReviewID: review.ID, ActorID: scope.ActorID, Kind: in.Kind, PayloadHash: hash, Revision: review.Revision, Status: "applied"}
	if e = saveExperimentReceipt(ctx, tx, scope, out); e != nil {
		return out, e
	}
	if e = experimentAudit(ctx, tx, exp.ID, scope.ActorID, in.Kind, map[string]any{"commandId": in.ID, "reviewId": review.ID, "revision": review.Revision, "blind": review.Blind && !review.RevealedAt.Valid, "judgment": review.Judgment, "reason": review.Reason}); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func (r *Repository) ExperimentReview(ctx context.Context, scope Scope, experimentID, reviewID string) (ExperimentReviewView, error) {
	var out ExperimentReviewView
	exp, e := r.Experiment(ctx, scope, experimentID)
	if e != nil {
		return out, e
	}
	review, e := scanExperimentReview(r.Pool.QueryRow(ctx, `SELECT `+experimentReviewColumns+` FROM runtime_prompt_experiment_reviews WHERE id=$1 AND experiment_id=$2 AND actor_id=$3`, reviewID, exp.ID, scope.ActorID))
	if e != nil {
		return out, e
	}
	out = ExperimentReviewView{ID: review.ID, CaseID: review.CaseID, Repetition: review.Repetition, Revision: review.Revision, Blind: review.Blind && !review.RevealedAt.Valid, Judgment: review.Judgment, Reason: review.Reason, Rubric: exp.Rubric, Outputs: []ExperimentReviewOutput{}}
	if review.RevealedAt.Valid {
		out.RevealedAt = &review.RevealedAt.Time
	}
	for index, label := range []string{"A", "B"} {
		side := review.ASide
		if index == 1 {
			if side == "baseline" {
				side = "candidate"
			} else {
				side = "baseline"
			}
		}
		var sample ExperimentSample
		for _, s := range exp.Samples {
			if s.CaseID == review.CaseID && s.Repetition == review.Repetition && s.Side == side {
				sample = s
				break
			}
		}
		if sample.ID == "" {
			return out, pgx.ErrNoRows
		}
		run, e := r.Get(ctx, sample.RunID)
		if e != nil {
			return out, e
		}
		value := ExperimentReviewOutput{Label: label, State: run.State, InputTokens: run.Result.InputTokens, OutputTokens: run.Result.OutputTokens, UsageCertainty: run.Result.UsageCertainty, CostStatus: "unreported"}
		var held, settled, released int
		if e = r.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE h.status='held'), count(*) FILTER (WHERE h.status='settled'), count(*) FILTER (WHERE h.status='released') FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id WHERE a.run_id=$1 AND h.workspace_id::text=$2`, sample.RunID, scope.WorkspaceID).Scan(&held, &settled, &released); e != nil {
			return out, e
		}
		value.CostStatus = experimentCostStatusFromCounts(held, settled, released)
		var resultID string
		e = r.Pool.QueryRow(ctx, `SELECT id FROM runtime_prompt_experiment_results WHERE sample_id=$1 AND NOT deleted ORDER BY created_at,id LIMIT 1`, sample.ID).Scan(&resultID)
		if e == nil {
			result, err := r.experimentResult(ctx, scope, exp.ID, resultID)
			if err != nil {
				return out, err
			}
			value.Text = string(result.Content)
			if !out.Blind {
				result.Content = nil
				value.Result = &result
			}
		}
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		if !out.Blind {
			value.Run = &run
			attempt, err := r.Attempt(ctx, run.ID+"-step-0001")
			if err == nil {
				value.Attempt = &attempt
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return out, err
			}
		}
		// Blind projection never includes any side, run/sample/result identity,
		// filename, source, content hash or provider request identifier.
		out.Outputs = append(out.Outputs, value)
	}
	return out, nil
}

func (r *Repository) experimentReviewIDs(ctx context.Context, scope Scope, id string) ([]map[string]any, error) {
	rows, e := r.Pool.Query(ctx, `SELECT id,case_id,repetition,revision,blind,revealed_at,judgment FROM runtime_prompt_experiment_reviews WHERE experiment_id=$1 AND actor_id=$2 ORDER BY created_at`, id, scope.ActorID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var review, caseID, judgment string
		var repetition int
		var revision int64
		var blind bool
		var revealed sql.NullTime
		if e = rows.Scan(&review, &caseID, &repetition, &revision, &blind, &revealed, &judgment); e != nil {
			return nil, e
		}
		out = append(out, map[string]any{"id": review, "caseId": caseID, "repetition": repetition, "revision": revision, "blind": blind && !revealed.Valid, "judgment": judgment})
	}
	return out, rows.Err()
}
