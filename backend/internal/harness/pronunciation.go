package harness

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (r *Repository) confirmedReading(ctx context.Context, scope Scope, line domain.SpeechSegment, voice domain.VoiceVersion) (domain.SpeechReadingPreview, error) {
	_, rules, e := data.PronunciationRules(ctx, r.Pool, scope.WorkspaceID, scope.ProjectID, scope.BranchID)
	if e != nil {
		return domain.SpeechReadingPreview{}, e
	}
	preview, e := domain.CheckConfirmedSpeechReading(line, voice, rules, line.Reading, 600)
	if e != nil {
		return preview, runtimeDomainError(e)
	}
	if line.ReadingNeedsConfirmation {
		return preview, &RuntimeError{"PRONUNCIATION_CONFIRMATION_REQUIRED", "请重新核对本方案原文与实际送读文字；没有派发声音制作"}
	}
	return preview, nil
}

func (s *Service) pronunciationRoutes(router chi.Router) {
	router.Get("/pronunciation", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		workspace, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		branch, e := s.Repo.ResolveBranch(r.Context(), workspace, project, r.URL.Query().Get("branchId"))
		if e != nil {
			writeError(w, e)
			return
		}
		tx, e := s.Repo.Pool.Begin(r.Context())
		if e != nil {
			writeError(w, e)
			return
		}
		defer tx.Rollback(r.Context())
		// A project shared lock keeps dictionary and line previews from different
		// commits from being combined into a human review surface.
		var id string
		if e = tx.QueryRow(r.Context(), `SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 FOR SHARE`, project, workspace).Scan(&id); e != nil {
			writeError(w, e)
			return
		}
		dictionary, rules, e := data.PronunciationRules(r.Context(), tx, workspace, project, branch)
		if e != nil {
			writeError(w, e)
			return
		}
		rr, e := tx.Query(r.Context(), `SELECT d.id,d.entity_id,d.revision,d.document,e.title FROM speech_documents d JOIN creative_entities e ON e.id=d.entity_id WHERE d.workspace_id=$1 AND d.project_id=$2 AND d.branch_id=$3 ORDER BY d.created_at,d.id`, workspace, project, branch)
		if e != nil {
			writeError(w, e)
			return
		}
		documents := []domain.Row{}
		for rr.Next() {
			var id, entity, title string
			var revision int64
			var raw []byte
			if e = rr.Scan(&id, &entity, &revision, &raw, &title); e != nil {
				break
			}
			var doc domain.SpeechDocument
			if e = json.Unmarshal(raw, &doc); e != nil {
				break
			}
			previews := []domain.Row{}
			for _, line := range doc.Segments {
				voice, ok := domain.SpeechVoice(doc, line.VoiceVersionID)
				if !ok {
					previews = append(previews, domain.Row{"segmentId": line.ID, "sourceText": line.Text, "ready": false, "needsConfirmation": false, "diagnostics": []domain.Row{{"code": "SPEECH_VOICE_UNAVAILABLE", "message": "先为本句选择固定声线"}}})
					continue
				}
				preview, err := domain.PreviewSpeechReading(line, voice, rules, 600)
				if err != nil {
					e = err
					break
				}
				_, check := domain.CheckConfirmedSpeechReading(line, voice, rules, line.Reading, 600)
				previews = append(previews, domain.Row{"segmentId": line.ID, "preview": preview, "voice": voice, "locked": line.Locked, "needsConfirmation": line.ReadingNeedsConfirmation || (check != nil && (len(preview.Matches) > 0 || line.Reading != nil)), "hasAudio": line.SelectedTakeID != "", "reading": line.Reading})
			}
			if e != nil {
				break
			}
			documents = append(documents, domain.Row{"id": id, "entityId": entity, "entityTitle": title, "revision": revision, "previews": previews})
		}
		if e == nil {
			e = rr.Err()
		}
		rr.Close()
		if e != nil {
			writeError(w, e)
			return
		}
		if e = tx.Commit(r.Context()); e != nil {
			writeError(w, e)
			return
		}
		model, _, configErr := s.Gateway.SpeechConfiguration()
		catalog := domain.Row{"provider": "dashscope", "model": model, "available": configErr == nil, "adapters": []string{domain.PronunciationPlainText}, "textMaxLength": 600}
		if configErr != nil {
			catalog["reason"] = configErr.Error()
		}
		var dict any
		if dictionary != nil {
			dict = data.API(dictionary)
		}
		writeJSON(w, 200, domain.Row{"dictionary": dict, "documents": documents, "catalog": catalog})
	})
	router.Get("/pronunciation/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		workspace, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		var id, kind, actor string
		var result []byte
		e = s.Repo.Pool.QueryRow(r.Context(), `SELECT id,type,actor_id,result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type IN ('pronunciation.entry.save','pronunciation.entry.withdraw','pronunciation.confirm')`, chi.URLParam(r, "commandID"), workspace, project, r.URL.Query().Get("branchId")).Scan(&id, &kind, &actor, &result)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, domain.Row{"commandId": id, "type": kind, "actorId": actor, "result": json.RawMessage(result)})
	})
}
