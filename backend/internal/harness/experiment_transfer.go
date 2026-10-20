package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"time"
)

type ExperimentTransfer struct {
	ID              string `json:"commandId"`
	ProjectID       string `json:"projectId"`
	ExperimentID    string `json:"experimentId"`
	ReviewID        string `json:"reviewId"`
	Label           string `json:"label"`
	ResultID        string `json:"resultId"`
	ExpectedSHA256  string `json:"expectedSha256"`
	TargetProjectID string `json:"targetProjectId"`
	TargetBranchID  string `json:"targetBranchId"`
}
type experimentTransferIntent struct {
	Request     ExperimentTransfer `json:"request"`
	Scope       Scope              `json:"scope"`
	SourceRunID string             `json:"sourceRunId"`
	Name        string             `json:"name"`
}

func (s *Service) SetExperimentSink(sink ArtifactSink) { s.experimentSink = sink }

// Acceptance only records the explicit transfer intent. The dispatcher may
// reconcile this same identity after interruption, never create a new identity.
func (s *Service) AcceptExperimentTransfer(ctx context.Context, scope Scope, in ExperimentTransfer) (ExperimentReceipt, error) {
	var out ExperimentReceipt
	if !promptIdentityValid(in.ID) || !promptIdentityValid(in.ExperimentID) || !promptIdentityValid(in.ReviewID) || !promptIdentityValid(in.ResultID) || !promptIdentityValid(in.TargetProjectID) || !promptIdentityValid(in.TargetBranchID) || (in.Label != "A" && in.Label != "B") {
		return out, &RuntimeError{"EXPERIMENT_TRANSFER_INVALID", "选择一份已核对来源的结果，并明确目标项目与方案"}
	}
	if s.experimentSink == nil {
		return out, &RuntimeError{"EXPERIMENT_TRANSFER_UNAVAILABLE", "候选转存服务暂不可用，尚未接纳转存"}
	}
	hash := imageHash(marshal(in))
	tx, e := s.Repo.Pool.Begin(ctx)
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
	target := Scope{WorkspaceID: scope.WorkspaceID, ActorID: scope.ActorID, ProjectID: in.TargetProjectID, BranchID: in.TargetBranchID}
	if e = promptWriteAuthority(ctx, tx, target); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, target, true); e != nil {
		return out, e
	}
	view, e := s.Repo.ExperimentReview(ctx, scope, in.ExperimentID, in.ReviewID)
	if e != nil {
		return out, e
	}
	if view.Blind {
		return out, &RuntimeError{"EXPERIMENT_REVEAL_REQUIRED", "先结束盲评并核对来源，再转存选中结果"}
	}
	var selected *ExperimentReviewOutput
	for i := range view.Outputs {
		if view.Outputs[i].Label == in.Label {
			selected = &view.Outputs[i]
		}
	}
	if selected == nil || selected.Result == nil || selected.Run == nil || selected.Result.ID != in.ResultID || selected.Result.SHA256 != in.ExpectedSHA256 {
		return out, &RuntimeError{"EXPERIMENT_RESULT_CONFLICT", "选中结果与已核对的来源不一致，读取原结果后再继续"}
	}
	result, e := s.Repo.experimentResult(ctx, scope, in.ExperimentID, in.ResultID)
	if e != nil {
		return out, e
	}
	intent := experimentTransferIntent{Request: in, Scope: scope, SourceRunID: selected.Run.ID, Name: fmt.Sprintf("%s · 发布v%d · 实验候选.md", selected.Run.Prompt.Title, selected.Run.FrozenPrompt.ResolvedRevision)}
	out = ExperimentReceipt{ID: in.ID, ExperimentID: in.ExperimentID, ActorID: scope.ActorID, Kind: "result.transfer", PayloadHash: hash, Revision: 1, Status: "pending", ReviewID: in.ReviewID}
	if e = saveExperimentReceipt(ctx, tx, scope, out); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_experiment_transfers(id,experiment_id,result_id,payload) VALUES($1,$2,$3,$4)`, in.ID, in.ExperimentID, result.ID, marshal(intent))
	if e != nil {
		return out, e
	}
	if e = experimentAudit(ctx, tx, in.ExperimentID, scope.ActorID, "result.transfer.accepted", in); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

// This scan registers an already generated bounded text artifact. It never
// invokes a provider, runs creative work, or adopts/selects a candidate.
func (s *Service) DispatchExperimentTransferOnce(ctx context.Context) error {
	if s.experimentSink == nil {
		return nil
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var id string
	var raw []byte
	var attempts int
	e = tx.QueryRow(ctx, `SELECT id,payload,attempts FROM runtime_prompt_experiment_transfers WHERE status='pending' AND next_attempt_at<=now() ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &raw, &attempts)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	var intent experimentTransferIntent
	if e = json.Unmarshal(raw, &intent); e != nil {
		return e
	}
	in := intent.Request
	receipt, e := s.Repo.ExperimentReceipt(ctx, intent.Scope, id)
	if e != nil {
		return e
	}
	// The fresh asset adapter performs authoritative project and edit permission
	// checks again. Only the transfer row is locked here: no project lock is held
	// while the ordinary asset command opens its own transaction.
	// First reconcile the durable ordinary-asset identity. A receipt lost after
	// registration remains readable even if edit permission was later revoked.
	operation := "experiment-transfer-" + id
	assetCommand := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+intent.Scope.WorkspaceID+":"+in.TargetProjectID+":"+operation)).String()
	takeID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(assetCommand+":take")).String()
	var existing bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.workspace_id::text=$2 AND t.project_id::text=$3 AND t.branch_id::text=$4 AND a.sha256=$5 AND t.provenance->>'operationId'=$6)`, takeID, intent.Scope.WorkspaceID, in.TargetProjectID, in.TargetBranchID, in.ExpectedSHA256, operation).Scan(&existing); e != nil {
		return e
	}
	var role string
	var active bool
	if !existing {
		e = s.Repo.Pool.QueryRow(ctx, `SELECT m.role,p.status='active' FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE m.workspace_id::text=$1 AND m.user_id::text=$2 AND m.disabled_at IS NULL AND p.id::text=$3`, intent.Scope.WorkspaceID, intent.Scope.ActorID, intent.Scope.ProjectID).Scan(&role, &active)
	} else {
		role = "owner"
		active = true
	}
	if e == nil && (!active || (role != "owner" && role != "editor")) {
		e = &RuntimeError{"AUTH_REVOKED", "原转存权限已撤销，保留原回执"}
	}
	var result ExperimentResult
	if e == nil && !existing {
		result, e = s.Repo.experimentResult(ctx, intent.Scope, in.ExperimentID, in.ResultID)
	}
	if e == nil && !existing && result.SHA256 != in.ExpectedSHA256 {
		e = &RuntimeError{"EXPERIMENT_RESULT_CONFLICT", "原结果已变化，保留原转存身份"}
	}
	var ref string
	if existing {
		ref = "take:" + takeID
		result.SHA256 = in.ExpectedSHA256
	}
	if e == nil && !existing {
		callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		target := Run{ID: intent.SourceRunID, Scope: Scope{WorkspaceID: intent.Scope.WorkspaceID, ActorID: intent.Scope.ActorID, ProjectID: in.TargetProjectID, BranchID: in.TargetBranchID}}
		file := gateway.Artifact{Name: intent.Name, MIME: result.MIME, Data: result.Content, Provenance: map[string]any{"source": "prompt_experiment", "experimentId": in.ExperimentID, "experimentResultId": result.ID, "sourceProjectId": in.ProjectID, "sourceRunId": intent.SourceRunID, "sourceSha256": result.SHA256, "transferId": id}}
		ref, e = s.experimentSink(callCtx, target, "experiment-transfer-"+id, file)
		cancel()
	}
	if e != nil {
		status := "pending"
		code := "TRANSFER_RECONCILING"
		var re *RuntimeError
		if errors.As(e, &re) {
			code = re.Code
			if re.Code == "AUTH_REVOKED" || re.Code == "EXPERIMENT_RESULT_CONFLICT" || re.Code == "SOURCE_DELETED" {
				status = "blocked"
			}
		}
		if errors.Is(e, pgx.ErrNoRows) {
			status = "blocked"
			code = "SOURCE_UNAVAILABLE"
		}
		receipt.Status = status
		if _, save := tx.Exec(ctx, `UPDATE runtime_prompt_experiment_transfers SET status=$2,attempts=attempts+1,next_attempt_at=now()+interval '30 seconds',last_error=$3,updated_at=now() WHERE id=$1`, id, status, code); save != nil {
			return save
		}
		if _, save := tx.Exec(ctx, `UPDATE runtime_prompt_experiment_commands SET result=$2 WHERE id=$1`, id, marshal(receipt)); save != nil {
			return save
		}
		if save := tx.Commit(ctx); save != nil {
			return save
		}
		return e
	}
	receipt.Status = "applied"
	receipt.OutputRef = ref
	if _, e = tx.Exec(ctx, `UPDATE runtime_prompt_experiment_transfers SET status='applied',attempts=attempts+1,last_error='',output_ref=$2,updated_at=now() WHERE id=$1`, id, ref); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_prompt_experiment_commands SET result=$2 WHERE id=$1`, id, marshal(receipt)); e != nil {
		return e
	}
	if e = experimentAudit(ctx, tx, in.ExperimentID, intent.Scope.ActorID, "result.transfer.applied", map[string]any{"commandId": id, "outputRef": ref, "sha256": result.SHA256, "targetProjectId": in.TargetProjectID, "targetBranchId": in.TargetBranchID, "adopted": false}); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
