package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"net/http"
)

type MemorySourceRequestV1 struct {
	ProjectID string            `json:"projectId"`
	BranchID  string            `json:"branchId"`
	EntityIDs []string          `json:"entityIds"`
	Pin       MemorySourcePinV1 `json:"pin"`
}

func (v *MemorySourceRequestV1) UnmarshalJSON(raw []byte) error {
	type plain MemorySourceRequestV1
	var p plain
	if e := memoryStrict(raw, &p, []string{"projectId", "branchId", "entityIds", "pin"}); e != nil {
		return e
	}
	*v = MemorySourceRequestV1(p)
	return nil
}
func (v *MemoryContextUpdateV1) UnmarshalJSON(raw []byte) error {
	type plain MemoryContextUpdateV1
	var p plain
	if e := memoryStrict(raw, &p, []string{"projectId", "expectedRevision", "confirm"}); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if _, ok := fields["context"]; !ok {
		return memoryInvalid("context须明确提供")
	}
	*v = MemoryContextUpdateV1(p)
	return nil
}
func memoryHTTPError(w http.ResponseWriter, e error) {
	w.Header().Set("Cache-Control", "no-store")
	status := 503
	code := "MEMORY_UNAVAILABLE"
	message := "记忆记录暂不可核对，请保留原身份稍后查询"
	var re *RuntimeError
	if errors.As(e, &re) {
		code = re.Code
		message = re.Message
		status = 400
		if code == "AUTH_REVOKED" || code == "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED" || code == "NO_PERMISSION" {
			status = 403
		}
		if code == "UNAUTHORIZED" || code == "MISSING_AUTH" || code == "EXPIRED_CARD" {
			status = 401
		}
		if code == "MEMORY_SOURCE_UNAVAILABLE" || code == "REVISION_CONFLICT" || code == "MEMORY_RETRIEVAL_CONFLICT" {
			status = 409
		}
	} else if errors.Is(e, pgx.ErrNoRows) {
		status = 404
		code = "MEMORY_NOT_FOUND"
		message = "当前可见范围没有此记录"
	}
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": message}})
}
func (s *Service) memoryScope(r *http.Request, project, branch string, entities []string) (Scope, error) {
	workspace, actor, e := s.access(r, project)
	return Scope{WorkspaceID: workspace, ProjectID: project, BranchID: branch, ActorID: actor, ObjectIDs: entities}, e
}
func (s *Service) memoryRoutes(router chi.Router) {
	router.Post("/memory-retrievals", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var in MemoryRetrievalRequestV1
		if e := decodeJSON(w, r, &in); e != nil {
			memoryHTTPError(w, e)
			return
		}
		if in.RunID != "" || in.Step != 0 {
			memoryHTTPError(w, memoryInvalid("公开查询不得冒称Run实际使用"))
			return
		}
		scope, e := s.memoryScope(r, in.ProjectID, in.BranchID, in.EntityIDs)
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		out, e := s.Repo.RetrieveMemories(r.Context(), scope, in)
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/memory-retrievals/{retrievalID}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		scope, e := s.memoryScope(r, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"), nil)
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		out, e := s.Repo.MemoryRetrieval(r.Context(), scope, chi.URLParam(r, "retrievalID"))
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Patch("/memories/{memoryID}/context", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var in MemoryContextUpdateV1
		if e := decodeJSON(w, r, &in); e != nil {
			memoryHTTPError(w, e)
			return
		}
		scope, e := s.memoryScope(r, in.ProjectID, "", nil)
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		out, e := s.Repo.UpdateMemoryContext(r.Context(), scope, chi.URLParam(r, "memoryID"), in)
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Post("/memory-sources/resolve", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var in MemorySourceRequestV1
		if e := decodeJSON(w, r, &in); e != nil {
			memoryHTTPError(w, e)
			return
		}
		scope, e := s.memoryScope(r, in.ProjectID, in.BranchID, in.EntityIDs)
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		out, e := s.Repo.ResolveMemorySource(r.Context(), scope, in)
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
}
func (r *Repository) ResolveMemorySource(ctx context.Context, scope Scope, in MemorySourceRequestV1) (MemorySourceResolutionV1, error) {
	var out MemorySourceResolutionV1
	if scope.ProjectID != in.ProjectID || scope.BranchID != in.BranchID {
		return out, memoryInvalid("来源范围不同")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = memoryReadAuthority(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.ActorID); e != nil {
		return out, e
	}
	if e = memoryBranchEntities(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.BranchID, in.EntityIDs); e != nil {
		return out, e
	}
	out, e = resolveMemorySource(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.BranchID, in.Pin, false)
	if e != nil {
		return out, e
	}
	for _, id := range out.EntityIDs {
		if !memoryContains(in.EntityIDs, id) {
			return MemorySourceResolutionV1{}, memoryInvalid("原件超出明确选择对象")
		}
	}
	return out, tx.Commit(ctx)
}
func (s *Service) legacyMemoryPromptPreview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProjectID      string              `json:"projectId"`
		BranchID       string              `json:"branchId,omitempty"`
		TargetObjectID string              `json:"targetObjectId,omitempty"`
		StoryPoint     *MemoryStoryPointV1 `json:"storyPoint,omitempty"`
		Goal           string              `json:"goal"`
		Prompt         PromptDefinition    `json:"prompt"`
		UseMemories    bool                `json:"useMemories"`
	}
	if e := decodeJSON(w, r, &in); e != nil {
		memoryHTTPError(w, e)
		return
	}
	ids := []string{}
	if in.TargetObjectID != "" {
		ids = append(ids, in.TargetObjectID)
	}
	scope, e := s.memoryScope(r, in.ProjectID, in.BranchID, ids)
	if e != nil {
		memoryHTTPError(w, e)
		return
	}
	var memories []MemoryEntry
	var pin *MemoryRetrievalPinV1
	if in.UseMemories {
		q := defaultMemoryQuery(scope, "legacy-preview:"+uuid.NewString(), in.Goal)
		q.StoryPoint = in.StoryPoint
		out, e := s.Repo.RetrieveMemories(r.Context(), scope, q)
		if e != nil {
			memoryHTTPError(w, e)
			return
		}
		if out.State != "ready" {
			memoryHTTPError(w, memoryUnavailable("记忆检索有阻断项"))
			return
		}
		memories = out.Selected
		pin = &MemoryRetrievalPinV1{out.ID, out.Digest}
	}
	render, e := Compile(in.Prompt, in.Goal, memories, 24000)
	if e != nil {
		memoryHTTPError(w, e)
		return
	}
	BindMemoryRetrieval(&render, pin)
	RefreshRenderHash(&render)
	writeJSON(w, 200, map[string]any{"render": render, "providerCalls": 0})
}
