package harness

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
)

func (s *Service) promptAuthoringRoutes(router chi.Router) {
	router.Get("/prompt-authoring", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		items, e := s.Repo.PromptRecords(r.Context(), ws, project)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"definitions": items})
	})
	router.Get("/prompt-authoring/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		result, e := s.Repo.PromptReceipt(r.Context(), ws, project, chi.URLParam(r, "commandID"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, result)
	})
	router.Get("/prompt-authoring/previews/{previewID}", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		result, e := s.Repo.PromptPreview(r.Context(), ws, project, chi.URLParam(r, "previewID"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, result)
	})
	router.Post("/prompt-authoring/commands", func(w http.ResponseWriter, r *http.Request) {
		var in PromptCommand
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		ws, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		// Existing command receipts remain queryable even if a newer model or input
		// would no longer permit this publication.
		if old, e := s.Repo.PromptReceipt(r.Context(), ws, in.ProjectID, in.ID); e == nil {
			if old.PayloadHash != imageHash(marshal(in)) || old.ActorID != actor {
				writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原提交身份不能重用"})
				return
			}
			writeJSON(w, 200, old)
			return
		}
		if in.Kind == "version.publish" {
			preview, e := s.Repo.PromptPreview(r.Context(), ws, in.ProjectID, in.PreviewID)
			if e != nil {
				writeError(w, e)
				return
			}
			if e = s.checkPromptCapability(preview); e != nil {
				writeError(w, e)
				return
			}
			run := Run{Scope: preview.Scope, Modality: preview.Prompt.Modality, Brief: preview.Brief, ReferenceInputs: preview.References, ReferenceModel: preview.Capability.Model}
			if preview.Brief != nil {
				run.ExpectedBriefDigest = ReferenceBriefDigest(*preview.Brief)
			}
			run.Scope.ActorID = actor
			if e = s.Repo.checkBrief(r.Context(), run); e != nil {
				writeError(w, e)
				return
			}
			if len(preview.References) > 0 {
				a := Activities{Repo: s.Repo, Authorize: s.projectAccess, LoadAsset: s.loadAsset}
				if _, e = a.PreparePinnedReferenceInputs(r.Context(), run, preview.References, preview.Capability.Model); e != nil {
					writeError(w, e)
					return
				}
			}
		}
		result, e := s.Repo.ExecutePromptCommand(r.Context(), Scope{WorkspaceID: ws, ProjectID: in.ProjectID, ActorID: actor}, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, result)
	})
	router.Post("/prompt-authoring/previews", func(w http.ResponseWriter, r *http.Request) {
		var in PromptCompileRequest
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		ws, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		if old, e := s.Repo.PromptPreview(r.Context(), ws, in.ProjectID, in.ID); e == nil {
			if old.InputDigest != imageHash(marshal(in)) {
				writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "此预览身份已属于另一份输入"})
				return
			}
			writeJSON(w, 200, old)
			return
		}
		branch, e := s.Repo.ResolveBranch(r.Context(), ws, in.ProjectID, in.BranchID)
		if e != nil {
			writeError(w, e)
			return
		}
		scope := Scope{WorkspaceID: ws, ProjectID: in.ProjectID, BranchID: branch, ActorID: actor, ObjectIDs: []string{}}
		if in.TargetObjectID != "" {
			scope.ObjectIDs = append(scope.ObjectIDs, in.TargetObjectID)
		}
		if e = validateBranch(r.Context(), s.Repo.Pool, scope, false); e != nil {
			writeError(w, e)
			return
		}
		out, e := s.CompilePromptPreview(r.Context(), scope, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	// Source choices are authorized domain metadata; no user-controlled URL enters
	// compilation. Reference resolution uses the separate existing /reference-inputs.
	router.Get("/prompt-authoring/sources", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		branch, e := s.Repo.ResolveBranch(r.Context(), ws, project, r.URL.Query().Get("branchId"))
		if e != nil {
			writeError(w, e)
			return
		}
		rows, e := s.Repo.Pool.Query(r.Context(), `SELECT id,type,title,revision FROM creative_entities WHERE workspace_id::text=$1 AND project_id::text=$2 AND branch_id::text=$3 ORDER BY title,id`, ws, project, branch)
		if e != nil {
			writeError(w, e)
			return
		}
		entities := []map[string]any{}
		for rows.Next() {
			var id, kind, title string
			var revision int64
			if e = rows.Scan(&id, &kind, &title, &revision); e != nil {
				rows.Close()
				writeError(w, e)
				return
			}
			entities = append(entities, map[string]any{"id": id, "type": kind, "title": title, "revision": revision})
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			writeError(w, e)
			return
		}
		rows, e = s.Repo.Pool.Query(r.Context(), `SELECT t.id,t.entity_id,t.label,t.revision,a.duration_ms,a.mime_type FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.workspace_id::text=$1 AND t.project_id::text=$2 AND t.branch_id::text=$3 AND a.duration_ms>0 ORDER BY t.created_at DESC`, ws, project, branch)
		if e != nil {
			writeError(w, e)
			return
		}
		takes := []map[string]any{}
		for rows.Next() {
			var id, entity, label, mime string
			var rev, duration int64
			if e = rows.Scan(&id, &entity, &label, &rev, &duration, &mime); e != nil {
				rows.Close()
				writeError(w, e)
				return
			}
			takes = append(takes, map[string]any{"id": id, "entityId": entity, "label": label, "revision": rev, "durationMs": duration, "mimeType": mime})
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"branchId": branch, "entities": entities, "takes": takes})
	})
}
func promptEqual(a, b any) bool {
	rawA, _ := json.Marshal(a)
	rawB, _ := json.Marshal(b)
	return string(rawA) == string(rawB)
}
