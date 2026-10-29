package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type DramaScriptAdopter func(*http.Request, ProductionPlan, string, data.DramaScriptAdoptionRequest) (domain.Result, error)
type DramaScriptAdoptionReader func(*http.Request, ProductionPlan, string, string) (domain.Result, error)

func (s *Service) SetDramaScriptAdopter(adopt DramaScriptAdopter, read DramaScriptAdoptionReader) {
	s.dramaScriptAdopter = adopt
	s.dramaScriptAdoptionReader = read
}

func dramaCandidateArtifactsTx(ctx context.Context, tx pgx.Tx, plan string) ([]ProductionArtifact, error) {
	rows, err := tx.Query(ctx, `SELECT a.id,a.task_id,a.generation,a.run_id,a.kind,a.report,a.contract_passed,a.disposition FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id WHERE t.plan_id=$1 ORDER BY a.created_at,a.id`, plan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProductionArtifact{}
	for rows.Next() {
		var a ProductionArtifact
		var report []byte
		if err = rows.Scan(&a.ID, &a.TaskID, &a.Generation, &a.RunID, &a.Kind, &report, &a.ContractPassed, &a.Disposition); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(report, &a.Report); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type dramaCandidateReview struct {
	ArtifactID          string         `json:"artifactId"`
	TaskID              string         `json:"taskId"`
	Generation          int            `json:"generation"`
	RunID               string         `json:"runId"`
	CandidateArtifactID string         `json:"candidateArtifactId"`
	Eligible            bool           `json:"eligible"`
	Reason              string         `json:"reason"`
	Report              map[string]any `json:"report"`
}

type DramaCandidateAdoption struct {
	ArtifactID       string        `json:"artifactId"`
	CommandID        string        `json:"commandId"`
	ReviewArtifactID string        `json:"reviewArtifactId"`
	Result           domain.Result `json:"result"`
	AppliedAt        time.Time     `json:"appliedAt"`
}

func dramaCandidateAdoptionTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, artifact string) (*DramaCandidateAdoption, error) {
	out := &DramaCandidateAdoption{ArtifactID: artifact}
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT command_id::text,review_artifact_id,result,applied_at FROM drama_script_adoptions WHERE plan_id=$1 AND artifact_id=$2 AND actor_id::text=$3 AND workspace_id::text=$4 AND project_id::text=$5 AND branch_id::text=$6 AND result IS NOT NULL`, p.ID, artifact, p.Scope.ActorID, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID).Scan(&out.CommandID, &out.ReviewArtifactID, &raw, &out.AppliedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &out.Result); err != nil {
		return nil, err
	}
	if out.Result.CommandID != out.CommandID {
		return nil, invocationError("DRAMA_ADOPTION_RECEIPT_INVALID", "原采用回执身份不符，未推断采用状态")
	}
	return out, nil
}

func (r *Repository) dramaCandidateReviewsTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, candidate DramaMaterializedCandidate) ([]dramaCandidateReview, []string, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, candidate.TaskID, candidate.Generation).Scan(&raw); err != nil {
		return nil, nil, err
	}
	var writer DramaTaskBinding
	if err := json.Unmarshal(raw, &writer); err != nil {
		return nil, nil, err
	}
	ids := []string{}
	for _, res := range writer.Resources {
		if res.Kind == "drama_finding" {
			ids = append(ids, res.ID)
		}
	}
	out := []dramaCandidateReview{}
	for _, a := range p.Artifacts {
		if a.TaskID == candidate.TaskID {
			continue
		}
		if err := tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, a.TaskID, a.Generation).Scan(&raw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return nil, nil, err
		}
		var b DramaTaskBinding
		if json.Unmarshal(raw, &b) != nil || b.RoleID != "script_reviewer" || (b.TaskType != "script.audit" && b.TaskType != "script.recheck") {
			continue
		}
		var report struct {
			Payload struct {
				ReviewedRefID string   `json:"reviewedRefId"`
				Resolved      []string `json:"resolvedFindingIds"`
			} `json:"payload"`
		}
		if json.Unmarshal(marshal(a.Report), &report) != nil {
			continue
		}
		matched := false
		for _, res := range b.Resources {
			if res.InputRefID == report.Payload.ReviewedRefID && res.ID == candidate.ArtifactID && (res.Kind == "candidate_script" || res.Kind == "production_artifact") {
				matched = true
			}
		}
		if !matched {
			continue
		}
		v := dramaCandidateReview{ArtifactID: a.ID, TaskID: a.TaskID, Generation: a.Generation, RunID: a.RunID, CandidateArtifactID: candidate.ArtifactID, Report: a.Report, Reason: "尚未形成当前候选的完整独立复验"}
		receipts, err := r.DramaReadReceiptsTx(ctx, tx, b)
		if err != nil {
			return nil, nil, err
		}
		payload := marshal(a.Report["payload"])
		var current, sourceCurrent bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_tasks t JOIN runtime_runs r ON r.id=t.run_id WHERE t.id=$1 AND t.generation=$2 AND t.run_id=$3 AND t.control='' AND r.state='succeeded'),EXISTS(SELECT 1 FROM production_tasks t JOIN runtime_runs r ON r.id=t.run_id WHERE t.id=$4 AND t.generation=$5 AND t.run_id=$6 AND t.control='' AND r.state='succeeded')`, a.TaskID, a.Generation, a.RunID, candidate.TaskID, candidate.Generation, candidate.RunID).Scan(&current, &sourceCurrent)
		if err != nil {
			return nil, nil, err
		}
		if b.TaskType == "script.recheck" && current && sourceCurrent && a.ContractPassed && (a.Disposition == "delivered" || a.Disposition == "accepted") && validateDramaEvidence(b, payload, receipts) == nil && validateDramaRecheckResolution(b, payload, receipts) == nil {
			// Use the exact canonical adopter proof, including the narrow first
			// reviewed-writing-plan implementation with no invented native finding.
			proofErr := data.VerifyDramaCandidateReviewTx(ctx, tx, data.Principal{UserID: p.Scope.ActorID, WorkspaceID: p.Scope.WorkspaceID}, p.Scope.ProjectID, p.Scope.BranchID, p.ID, candidate.ArtifactID, a.ID)
			if proofErr != nil {
				if !dramaCandidateReviewProofDenied(proofErr) {
					return nil, nil, proofErr
				}
				out = append(out, v)
				continue
			}
			// A reviewer may have explicitly selected additional knowledge which
			// the writer never used. Natural expiry does not mutate stored flags;
			// recheck this reviewer's own original refs before offering adoption.
			blocked, err := dramaKnowledgeCandidateBlockerTx(ctx, tx, map[string]any{"taskId": a.TaskID, "generation": a.Generation, "runId": a.RunID})
			if err != nil {
				return nil, nil, err
			}
			if blocked {
				v.Reason = "此独立复验引用的知识或模型输入许可已失效，需重新核对；原候选及其他复验状态保留"
			} else {
				v.Eligible = true
				v.Reason = "原返工问题已由此候选的独立复验逐项通过，等待人工采用"
				if len(ids) == 0 {
					v.Reason = "本次原生候选已通过完整独立复验，等待人工采用"
				}
			}
		}
		out = append(out, v)
	}
	return out, ids, nil
}

// Only explicit candidate/review/source proof refusals become an ineligible
// projection. Authorization, missing storage and SQL/transport errors propagate.
func dramaCandidateReviewProofDenied(err error) bool {
	var problem *domain.Error
	if !errors.As(err, &problem) {
		return false
	}
	switch problem.Code {
	case "revision_conflict", "drama_plan_changed", "drama_candidate_changed", "drama_candidate_invalid", "drama_original_unknown", "drama_proposal_required", "drama_patch_required", "drama_patch_invalid", "drama_script_document_required", "drama_source_changed", "drama_source_invalid",
		"drama_review_required", "drama_review_subject_changed", "drama_review_invalid", "drama_review_evidence_invalid", "drama_review_coverage_invalid", "drama_review_coverage_incomplete", "drama_read_invalid", "drama_read_required", "drama_recheck_required", "drama_recheck_invalid",
		"DRAMA_WRITING_PLAN_INVALID", "DRAMA_WRITING_PLAN_STALE", "DRAMA_WRITING_PLAN_READ_REQUIRED", "drama_memory_invalid", "drama_memory_invalidated", "drama_memory_payload_deleted", "drama_knowledge_invalid", "drama_knowledge_invalidated", "drama_knowledge_payload_deleted", "knowledge_unavailable", "knowledge_permission_unavailable", "knowledge_reference_stale":
		return true
	default:
		return false
	}
}

func (s *Service) dramaCandidateRoutes(r chi.Router) {
	r.Get("/plans/{planID}/findings", func(w http.ResponseWriter, r *http.Request) {
		p, _, err := s.dramaHTTPPlan(r)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		rows, err := s.Repo.Pool.Query(r.Context(), `SELECT f.id,f.task_id,f.generation,f.artifact_id,f.finding,EXISTS(SELECT 1 FROM drama_agent_finding_reviews v WHERE v.finding_id=f.id),b.binding,a.report FROM drama_agent_findings f JOIN production_tasks t ON t.id=f.task_id JOIN drama_agent_task_bindings b ON b.task_id=f.task_id AND b.generation=f.generation JOIN production_artifacts a ON a.id=f.artifact_id WHERE t.plan_id=$1 ORDER BY f.created_at,f.id`, p.ID)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		targetRefs := []string{}
		for rows.Next() {
			var id, task, artifact string
			var generation int
			var finding, binding, reportRaw []byte
			var resolved bool
			if err = rows.Scan(&id, &task, &generation, &artifact, &finding, &resolved, &binding, &reportRaw); err != nil {
				writeDramaError(w, err)
				return
			}
			var b DramaTaskBinding
			var report struct {
				Payload struct {
					ReviewedRefID   string                       `json:"reviewedRefId"`
					CandidateReview *professionalCandidateReview `json:"candidateReview"`
				} `json:"payload"`
			}
			_ = json.Unmarshal(binding, &b)
			_ = json.Unmarshal(reportRaw, &report)
			if b.TaskType == professionalReviewerTask && report.Payload.CandidateReview != nil {
				report.Payload.ReviewedRefID = report.Payload.CandidateReview.ReviewedRefID
			}
			targetRef := ""
			for _, res := range b.Resources {
				if res.InputRefID == report.Payload.ReviewedRefID && (res.Kind == "candidate_script" || res.Kind == "production_artifact") {
					targetRef = res.ID
				}
			}
			items = append(items, map[string]any{"id": id, "taskId": task, "generation": generation, "artifactId": artifact, "finding": json.RawMessage(finding), "resolved": resolved})
			targetRefs = append(targetRefs, targetRef)
		}
		if err = rows.Err(); err != nil {
			writeDramaError(w, err)
			return
		}
		rows.Close()
		for i, targetRef := range targetRefs {
			targetID, targetDigest := "", ""
			generation := 0
			if targetRef != "" {
				err = s.Repo.Pool.QueryRow(r.Context(), `SELECT t.id,t.generation,b.input_digest FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation WHERE a.id=$1 AND t.plan_id=$2 AND b.role_id='episode_writer'`, targetRef, p.ID).Scan(&targetID, &generation, &targetDigest)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					writeDramaError(w, err)
					return
				}
			}
			items[i]["targetTaskId"] = targetID
			items[i]["targetGeneration"] = generation
			items[i]["targetInputDigest"] = targetDigest
		}
		writeJSON(w, 200, map[string]any{"findings": items})
	})
	r.Get("/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		scope, err := s.dramaHTTPScope(r, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		var receipt []byte
		var method, planID string
		err = s.Repo.Pool.QueryRow(r.Context(), `SELECT c.method,c.receipt,c.plan_id FROM drama_agent_commands c JOIN production_plans p ON p.id=c.plan_id WHERE c.command_id=$1 AND c.actor_id=$2 AND p.workspace_id=$3 AND p.project_id=$4 AND p.branch_id=$5`, chi.URLParam(r, "commandID"), scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&method, &receipt, &planID)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		if err = s.authorizeProfessionalPlanHTTP(r, planID); err != nil {
			writeDramaError(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"method": method, "receipt": json.RawMessage(receipt), "planId": planID})
	})
	r.Get("/plans/{planID}/candidates/{artifactID}", func(w http.ResponseWriter, r *http.Request) {
		p, scope, err := s.dramaHTTPPlan(r)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		tx, err := s.Repo.Pool.Begin(r.Context())
		if err != nil {
			writeDramaError(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		p, err = lockProduction(r.Context(), tx, p.ID)
		if err == nil {
			err = productionAuthority(r.Context(), tx, p.Scope, scope.ActorID, true)
		}
		if err != nil {
			writeDramaError(w, err)
			return
		}
		// Stay on this transaction's connection while holding the parent lock.
		// Borrowing another pool connection can deadlock a one-connection pool.
		artifacts, err := dramaCandidateArtifactsTx(r.Context(), tx, p.ID)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		meta, memoryInvalidated, memoryDeleted, err := dramaMemoryArtifactMetadata(r.Context(), tx, p.ID, chi.URLParam(r, "artifactID"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		if memoryDeleted {
			adoption, err := dramaCandidateAdoptionTx(r.Context(), tx, p, chi.URLParam(r, "artifactID"))
			if err != nil {
				writeDramaError(w, err)
				return
			}
			if adoption != nil {
				adoption.Result.Changes = []domain.Change{}
			}
			writeJSON(w, 200, map[string]any{"candidate": meta, "reviews": []any{}, "findingIds": []string{}, "adoption": adoption, "memoryPayloadDeleted": meta["memoryPayloadDeleted"], "knowledgePayloadDeleted": meta["knowledgePayloadDeleted"]})
			return
		}
		candidate, err := s.Repo.MaterializeDramaCandidateTx(r.Context(), tx, p, chi.URLParam(r, "artifactID"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		p.Artifacts = artifacts
		reviews, findings, err := s.Repo.dramaCandidateReviewsTx(r.Context(), tx, p, candidate)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		adoption, err := dramaCandidateAdoptionTx(r.Context(), tx, p, candidate.ArtifactID)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		var candidateProjection map[string]any
		_ = json.Unmarshal(marshal(candidate), &candidateProjection)
		knowledgeBlocked, err := dramaKnowledgeCandidateBlockerTx(r.Context(), tx, meta)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		candidateProjection["memoryInvalidated"] = meta["memoryInvalidated"]
		candidateProjection["knowledgeInvalidated"] = meta["knowledgeInvalidated"]
		candidateProjection["knowledgeSourceUnavailable"] = knowledgeBlocked
		if memoryInvalidated || knowledgeBlocked {
			for i := range reviews {
				reviews[i].Eligible = false
				reviews[i].Reason = "原任务引用的制作记忆或知识已变化，旧上下文失效"
			}
		}
		writeJSON(w, 200, map[string]any{"candidate": candidateProjection, "reviews": reviews, "findingIds": findings, "adoption": adoption})
	})
	r.Post("/plans/{planID}/candidates/{artifactID}/adopt", func(w http.ResponseWriter, r *http.Request) {
		p, _, err := s.dramaHTTPPlan(r)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		if s.dramaScriptAdopter == nil {
			writeDramaError(w, invocationError("DRAMA_CAPABILITY_UNAVAILABLE", "正文采用尚未接入原命令事务"))
			return
		}
		var in data.DramaScriptAdoptionRequest
		if err = decodeDramaHTTP(w, r, &in); err != nil {
			writeDramaError(w, err)
			return
		}
		result, err := s.dramaScriptAdopter(r, p, chi.URLParam(r, "artifactID"), in)
		if err != nil {
			writeDramaAdoptionError(w, err)
			return
		}
		meta, _, _, readErr := dramaMemoryArtifactMetadata(r.Context(), s.Repo.Pool, p.ID, chi.URLParam(r, "artifactID"))
		if readErr != nil {
			writeDramaError(w, readErr)
			return
		}
		writeJSON(w, 200, dramaContextResultProjection(result, meta))
	})
	r.Get("/plans/{planID}/candidates/{artifactID}/adoptions/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _, err := s.dramaHTTPPlan(r)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		if s.dramaScriptAdoptionReader == nil {
			writeDramaError(w, invocationError("DRAMA_CAPABILITY_UNAVAILABLE", "原采用回执不可用"))
			return
		}
		result, err := s.dramaScriptAdoptionReader(r, p, chi.URLParam(r, "artifactID"), chi.URLParam(r, "commandID"))
		if err != nil {
			writeDramaAdoptionError(w, err)
			return
		}
		meta, _, _, readErr := dramaMemoryArtifactMetadata(r.Context(), s.Repo.Pool, p.ID, chi.URLParam(r, "artifactID"))
		if readErr != nil {
			writeDramaError(w, readErr)
			return
		}
		writeJSON(w, 200, dramaContextResultProjection(result, meta))
	})
}

func writeDramaAdoptionError(w http.ResponseWriter, err error) {
	var de *domain.Error
	if errors.As(err, &de) {
		code := strings.ToUpper(de.Code)
		status := http.StatusConflict
		if de.Code == "forbidden" {
			status = http.StatusForbidden
		}
		writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": de.Message}})
		return
	}
	writeDramaError(w, err)
}
