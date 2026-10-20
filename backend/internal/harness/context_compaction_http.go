package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"net/http"
	"orafo/internal/domain"
	"strconv"
	"strings"
)

func (v *CreateRunRequest) UnmarshalJSON(raw []byte) error {
	type plain CreateRunRequest
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	if _, opted := fields["contextPolicy"]; !opted {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		return d.Decode((*plain)(v))
	}
	required := []string{"id", "sessionId", "projectId", "branchId", "goal", "modality", "mode", "budget", "contextPolicy"}
	optional := []string{"methodSelection", "promptSelection", "promptPreviewId", "speechSegment", "referenceInputs", "expectedBriefDigest", "expectedReferenceModel", "targetObjectId", "prompt", "skillRef", "size", "imageEdit", "speech", "video"}
	if e := domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), required, optional); e != nil {
		return contextError("CONTEXT_POLICY_INVALID", "上下文策略请求须完整且无重复/未知字段")
	}
	if v.ContextPolicy == nil {
		return contextError("CONTEXT_POLICY_INVALID", "启用策略时必须提供完整版本对象")
	}
	for _, id := range []string{v.ID, v.SessionID, v.ProjectID, v.BranchID} {
		if !domain.ValidProjectRecipeID(id) {
			return contextError("CONTEXT_POLICY_INVALID", "启用策略需要稳定原Run、Session、项目与分支UUID")
		}
	}
	if e := domain.DecodeTextRevisionObjectStrict(fields["budget"], &v.Budget, []string{"maxSteps", "maxImages", "maxAudio", "maxVideos", "maxOutputTokens", "maxDurationSeconds"}, nil); e != nil {
		return contextError("CONTEXT_POLICY_INVALID", "原预算须明确提供所有字段")
	}
	return nil
}

type contextPageInput struct {
	SnapshotID string `json:"snapshotId"`
	ResourceID string `json:"resourceId"`
	Cursor     int    `json:"cursor"`
}

func (v *contextPageInput) UnmarshalJSON(raw []byte) error {
	type plain contextPageInput
	if e := domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"snapshotId", "resourceId", "cursor"}, nil); e != nil {
		return contextError("CONTEXT_CURSOR_INVALID", "需要完整固定资源身份与非负码点游标")
	}
	if !domain.ValidProjectRecipeID(v.SnapshotID) || !domain.ValidProjectRecipeID(v.ResourceID) || v.Cursor < 0 {
		return contextError("CONTEXT_CURSOR_INVALID", "资源身份或分页位置无效")
	}
	return nil
}
func contextHTTPError(w http.ResponseWriter, e error) {
	w.Header().Set("Cache-Control", "private, no-store")
	status, code, message := 503, "CONTEXT_UNAVAILABLE", "原上下文暂不可核对，请保留原身份稍后读取"
	var re *RuntimeError
	if errors.As(e, &re) {
		code, message, status = re.Code, re.Message, 409
		if code == "AUTH_UNAVAILABLE" {
			status = 503
		}
		if code == "UNAUTHORIZED" {
			status = 401
		}
		if code == "AUTH_REVOKED" {
			status = 403
		}
		if strings.HasSuffix(code, "INVALID") {
			status = 400
		}
	} else if errors.Is(e, pgx.ErrNoRows) {
		status, code, message = 404, "CONTEXT_NOT_FOUND", "当前可见范围没有此固定记录"
	}
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": message}})
}
func (s *Service) contextRoutes(router chi.Router) {
	const path = "/runs/{runID}/context-snapshots/{snapshotID}"
	serve := func(resource bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			q := r.URL.Query()
			for k, v := range q {
				if len(v) != 1 || (k != "projectId" && k != "branchId" && (!resource || k != "cursor")) {
					contextHTTPError(w, contextError("CONTEXT_QUERY_INVALID", "只接受明确的范围及分页参数"))
					return
				}
			}
			project, branch, runID, id := q.Get("projectId"), q.Get("branchId"), chi.URLParam(r, "runID"), chi.URLParam(r, "snapshotID")
			for _, value := range []string{project, branch, runID, id} {
				if !domain.ValidProjectRecipeID(value) {
					contextHTTPError(w, contextError("CONTEXT_QUERY_INVALID", "需要规范UUID范围"))
					return
				}
			}
			scope, e := s.memoryScope(r, project, branch, nil)
			if e != nil {
				contextHTTPError(w, e)
				return
			}
			var value any
			if resource {
				if !domain.ValidProjectRecipeID(chi.URLParam(r, "resourceID")) {
					contextHTTPError(w, contextError("CONTEXT_QUERY_INVALID", "资源身份须为规范UUID"))
					return
				}
				cursor, err := strconv.Atoi(q.Get("cursor"))
				if err != nil || cursor < 0 {
					contextHTTPError(w, contextError("CONTEXT_CURSOR_INVALID", "必须明确非负码点游标"))
					return
				}
				value, e = s.Repo.ContextResource(r.Context(), scope, runID, id, chi.URLParam(r, "resourceID"), cursor)
			} else {
				var v ContextSnapshotV1
				v, e = s.Repo.ContextSnapshot(r.Context(), scope, runID, id)
				if e == nil {
					v.ProjectionMessages = append(v.ProjectionMessages[:0:0], v.ProjectionMessages...)
					for i := range v.ProjectionMessages {
						v.ProjectionMessages[i].ReasoningDetails = nil
					}
					value = v
				}
			}
			if e != nil {
				contextHTTPError(w, e)
				return
			}
			raw, e := json.Marshal(value)
			if e != nil {
				contextHTTPError(w, e)
				return
			}
			if e = s.checkStoryOutlineScope(r, scope, false); e != nil {
				contextHTTPError(w, e)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(200)
			_, _ = w.Write(append(raw, '\n'))
		}
	}
	router.Get(path, serve(false))
	router.Get(path+"/resources/{resourceID}", serve(true))
}
