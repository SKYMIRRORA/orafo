package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Service) dramaKnowledgeRoutes(r chi.Router) {
	r.Get("/knowledge-sources", s.dramaKnowledgeSourcesHTTP)
	r.Post("/knowledge-preview", s.dramaKnowledgePreviewHTTP)
	r.Get("/knowledge-previews/{previewID}", s.dramaKnowledgePreviewGetHTTP)
	r.Get("/plans/{planID}/tasks/{taskID}/generations/{generation}/knowledge-usage", s.dramaKnowledgeUsageHTTP)
}

func knowledgeHTTPError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "no-store")
	status, code, message := http.StatusServiceUnavailable, "DRAMA_KNOWLEDGE_UNAVAILABLE", "知识记录暂不可核对，请保留原身份稍后查询"
	var re *RuntimeError
	var de *domain.Error
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		status, code, message = 404, "DRAMA_KNOWLEDGE_NOT_FOUND", "当前可见范围没有此知识预览"
	case errors.As(err, &re):
		code, message = re.Code, re.Message
		status = 400
		switch re.Code {
		case "MISSING_AUTH":
			status, code = 401, "missing_auth"
		case "EXPIRED_CARD":
			status, code = 401, "expired_card"
		case "NO_PERMISSION":
			status, code = 403, "no_permission"
		case "UNAUTHORIZED":
			status = 401
		case "AUTH_REVOKED", "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED":
			status = 403
		}
		if strings.Contains(re.Code, "CONFLICT") || strings.Contains(re.Code, "UNAVAILABLE") {
			status = 409
		}
		if strings.Contains(re.Code, "CAPABILITY_UNAVAILABLE") {
			status = 424
		}
	case errors.As(err, &de):
		code, message = de.Code, de.Message
		status = 409
		if de.Code == "invalid_argument" {
			status = 400
		}
		if de.Code == "forbidden" {
			status = 403
		}
		if de.Code == "not_found" {
			status = 404
		}
	}
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": message}})
}

func knowledgeQuery(r *http.Request, keys []string, optional map[string]bool) (url.Values, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, knowledgeInvalid("知识查询编码无效")
	}
	allowed := map[string]bool{}
	for _, k := range keys {
		allowed[k] = true
	}
	for k, v := range q {
		if !allowed[k] || len(v) != 1 || v[0] == "" && !optional[k] {
			return nil, knowledgeInvalid("知识查询含未知、重复或空字段")
		}
	}
	for _, k := range keys {
		if !optional[k] && q.Get(k) == "" {
			return nil, knowledgeInvalid("知识查询缺少原完整范围")
		}
	}
	return q, nil
}

func (s *Service) dramaKnowledgeSourcesHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q, err := knowledgeQuery(r, []string{"projectId", "branchId", "targetObjectId", "taskType", "query", "after", "teamRecipeSelection"}, map[string]bool{"query": true, "after": true, "teamRecipeSelection": true})
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	if err = s.authorizeProfessionalHTTP(r, q.Get("taskType")); err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	scope, err := s.dramaHTTPScope(r, q.Get("projectId"), q.Get("branchId"))
	if err != nil {
		writeDramaError(w, err)
		return
	}
	selected, parseErr := creativeteam.ParseRuntimeSelection(q.Get("teamRecipeSelection"))
	if parseErr != nil {
		writeDramaError(w, knowledgeInvalid(parseErr.Error()))
		return
	}
	out, err := s.Repo.DramaKnowledgeSources(r.Context(), scope, q.Get("targetObjectId"), q.Get("taskType"), q.Get("query"), q.Get("after"), selected)
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Service) dramaKnowledgePreviewHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in DramaKnowledgePreviewRequest
	if err := decodeDramaHTTP(w, r, &in); err != nil {
		writeDramaError(w, err)
		return
	}
	if err := s.authorizeProfessionalHTTP(r, in.TaskType); err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	scope, err := s.dramaHTTPScope(r, in.ProjectID, in.BranchID)
	if err != nil {
		writeDramaError(w, err)
		return
	}
	out, err := s.Repo.DramaKnowledgePreview(r.Context(), scope, in)
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Service) dramaKnowledgePreviewGetHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q, err := knowledgeQuery(r, []string{"projectId", "branchId", "targetObjectId", "taskType", "queryDigest", "teamRecipeSelection"}, map[string]bool{"teamRecipeSelection": true})
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	if err = s.authorizeProfessionalHTTP(r, q.Get("taskType")); err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	scope, err := s.dramaHTTPScope(r, q.Get("projectId"), q.Get("branchId"))
	if err != nil {
		writeDramaError(w, err)
		return
	}
	selected, parseErr := creativeteam.ParseRuntimeSelection(q.Get("teamRecipeSelection"))
	if parseErr != nil {
		writeDramaError(w, knowledgeInvalid(parseErr.Error()))
		return
	}
	out, err := s.Repo.DramaKnowledgePreviewRecord(r.Context(), scope, q.Get("targetObjectId"), q.Get("taskType"), chi.URLParam(r, "previewID"), q.Get("queryDigest"), selected)
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Service) dramaKnowledgeUsageHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q, err := knowledgeQuery(r, []string{"projectId", "branchId"}, nil)
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	p, scope, err := s.dramaHTTPPlan(r)
	if err != nil {
		writeDramaError(w, err)
		return
	}
	if q.Get("projectId") != scope.ProjectID || q.Get("branchId") != scope.BranchID {
		knowledgeHTTPError(w, knowledgeInvalid("知识使用回执必须保留原工程分支"))
		return
	}
	g, err := strconv.Atoi(chi.URLParam(r, "generation"))
	if err != nil || g < 1 {
		knowledgeHTTPError(w, knowledgeInvalid("原知识代次无效"))
		return
	}
	out, err := s.Repo.DramaKnowledgeUsage(r.Context(), scope, p.ID, chi.URLParam(r, "taskID"), g)
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (r *Repository) DramaKnowledgeUsage(ctx context.Context, scope Scope, plan, task string, generation int) (DramaKnowledgeUsage, error) {
	out := DramaKnowledgeUsage{PlanID: plan, TaskID: task, Generation: generation, KnowledgeSelections: []DramaKnowledgeSelection{}, Usages: []DramaKnowledgeAttemptUsage{}, Previews: []DramaKnowledgePreviewMetadata{}}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = data.LockKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope)); err != nil {
		return out, err
	}
	p, err := lockProduction(ctx, tx, plan)
	if err != nil {
		return out, err
	}
	if err = dramaPlanOwner(p, scope); err != nil {
		return out, err
	}
	if err = productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return out, err
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT g.run_id,b.binding FROM production_task_runs g JOIN production_tasks t ON t.id=g.task_id JOIN drama_agent_task_bindings b ON b.task_id=g.task_id AND b.generation=g.generation WHERE g.task_id=$1 AND g.generation=$2 AND t.plan_id=$3`, task, generation, plan).Scan(&out.RunID, &raw)
	if err != nil {
		return out, err
	}
	var b DramaTaskBinding
	if json.Unmarshal(raw, &b) != nil {
		return out, knowledgeUnavailable("原知识使用绑定无法核对")
	}
	out.KnowledgeSelections = append(out.KnowledgeSelections, b.KnowledgeSelections...)
	out.KnowledgeInvalidated, out.KnowledgePayloadDeleted = b.KnowledgeInvalidated, b.KnowledgePayloadDeleted
	for _, selected := range b.KnowledgeSelections {
		v, e := readDramaKnowledgeRecordTx(ctx, tx, scope, selected.Pin.ID)
		if e != nil {
			return out, e
		}
		if v.Digest != selected.Pin.Digest {
			return out, knowledgeUnavailable("原知识使用预览摘要不同")
		}
		usable := !v.Invalidated && !v.PayloadDeleted && !b.KnowledgeInvalidated && !b.KnowledgePayloadDeleted
		if usable {
			_, e = data.ReadKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope), v.Entries, v.MaxEntries, v.MaxCharacters)
			if e != nil {
				var de *domain.Error
				if !errors.As(e, &de) {
					return out, e
				}
				usable = false
			}
		}
		metadata := DramaKnowledgePreviewMetadata{Pin: selected.Pin, TaskType: v.TaskType, QueryDigest: v.GoalDigest, TargetObjectID: v.TargetObjectID, Usable: usable}
		metadata.TeamRecipeSelection, err = dramaKnowledgeRecipeOriginTx(ctx, tx, scope, v, b)
		if err != nil {
			return out, err
		}
		out.Previews = append(out.Previews, metadata)
	}
	rows, err := tx.Query(ctx, `SELECT operation_id,step,status,COALESCE(result->>'usageCertainty',error->>'certainty',''),render->'knowledgeSelections',render->'knowledgeIds' FROM runtime_attempts WHERE run_id=$1 ORDER BY step`, out.RunID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		v := DramaKnowledgeAttemptUsage{Selections: []DramaKnowledgeSelection{}, KnowledgeIDs: []string{}}
		var refs, ids []byte
		if err = rows.Scan(&v.OperationID, &v.Step, &v.AttemptStatus, &v.UsageCertainty, &refs, &ids); err != nil {
			rows.Close()
			return out, err
		}
		if len(refs) > 0 && string(refs) != "null" && json.Unmarshal(refs, &v.Selections) != nil {
			rows.Close()
			return out, knowledgeUnavailable("原步骤知识身份不可核对")
		}
		if len(ids) > 0 && string(ids) != "null" && json.Unmarshal(ids, &v.KnowledgeIDs) != nil {
			rows.Close()
			return out, knowledgeUnavailable("原步骤知识条目不可核对")
		}
		out.Usages = append(out.Usages, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
