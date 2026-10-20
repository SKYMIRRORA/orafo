package harness

import (
	"context"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
)

type SpeechSegmentSelection struct {
	DocumentID              string `json:"documentId"`
	SegmentID               string `json:"segmentId"`
	ExpectedContentRevision int64  `json:"expectedContentRevision"`
	VoiceVersionID          string `json:"voiceVersionId"`
	ReadingID               string `json:"readingId,omitempty"`
}
type FrozenSpeechSegment struct {
	SpeechSegmentSelection
	EntityID        string                         `json:"entityId"`
	Text            string                         `json:"text"`
	Voice           domain.VoiceVersion            `json:"voice"`
	Digest          string                         `json:"digest"`
	ConfigurationID string                         `json:"configurationId"`
	SentText        string                         `json:"sentText,omitempty"`
	Reading         *domain.ConfirmedSpeechReading `json:"reading,omitempty"`
}

func (r *Repository) pinSpeechSegment(ctx context.Context, scope Scope, selection SpeechSegmentSelection) (*FrozenSpeechSegment, error) {
	if !domain.ValidID(selection.DocumentID) || !domain.ValidID(selection.SegmentID) || !domain.ValidID(selection.VoiceVersionID) || selection.ExpectedContentRevision < 1 || len(scope.ObjectIDs) != 1 {
		return nil, &RuntimeError{"SPEECH_SEGMENT_INVALID", "选择一个真实声音对象、句段和已保存声线配置"}
	}
	var raw []byte
	var entity string
	e := r.Pool.QueryRow(ctx, `SELECT entity_id,document FROM speech_documents WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, selection.DocumentID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&entity, &raw)
	if e != nil || entity != scope.ObjectIDs[0] {
		return nil, &RuntimeError{"SPEECH_SOURCE_UNAVAILABLE", "声音文档不属于当前可访问目标与方案"}
	}
	var d domain.SpeechDocument
	if e = json.Unmarshal(raw, &d); e != nil {
		return nil, e
	}
	for _, segment := range d.Segments {
		if segment.ID != selection.SegmentID {
			continue
		}
		if segment.ContentRevision != selection.ExpectedContentRevision || segment.VoiceVersionID != selection.VoiceVersionID {
			return nil, &RuntimeError{"SPEECH_SOURCE_CONFLICT", "本句文字或声线已变化；保留草稿并重新核对"}
		}
		if segment.Locked {
			return nil, &RuntimeError{"SPEECH_SEGMENT_LOCKED", "本句已锁定，请先明确解锁再制作"}
		}
		voice, ok := domain.SpeechVoice(d, segment.VoiceVersionID)
		if !ok {
			return nil, &RuntimeError{"SPEECH_VOICE_UNAVAILABLE", "固定声线配置不可用"}
		}
		preview, err := r.confirmedReading(ctx, scope, segment, voice)
		if err != nil {
			return nil, err
		}
		if segment.Reading != nil && selection.ReadingID != segment.Reading.ID || segment.Reading == nil && selection.ReadingID != "" {
			return nil, &RuntimeError{"PRONUNCIATION_CONFIRMATION_CONFLICT", "本句送读确认版本已变化，请核对原文与实际送读文字"}
		}
		f := &FrozenSpeechSegment{SpeechSegmentSelection: selection, EntityID: entity, Text: segment.Text, Voice: voice, Digest: preview.AudioDigest, Reading: segment.Reading}
		if segment.Reading != nil {
			f.SentText = preview.SentText
		}
		return f, nil
	}
	return nil, &RuntimeError{"SPEECH_SOURCE_UNAVAILABLE", "原句段已删除，未重新解释旧任务"}
}
func (s *Service) prepareSpeechSegment(ctx context.Context, workspace, actor string, in *CreateRunRequest) (*FrozenSpeechSegment, error) {
	if in.SpeechSegment == nil {
		return nil, nil
	}
	if in.Modality != "speech" || in.Mode != "delegate" || in.Speech != nil || in.Video != nil || in.ImageEdit != nil || len(in.ReferenceInputs) > 0 || in.SkillRef != "" || len(in.Prompt.Sections) > 0 || len(in.Prompt.Variables) > 0 {
		return nil, &RuntimeError{"CONTROL_UNSUPPORTED", "逐句配音从已保存句文与固定声线读取，不接受额外生成控制"}
	}
	scope := Scope{WorkspaceID: workspace, ProjectID: in.ProjectID, BranchID: in.BranchID, ActorID: actor, ObjectIDs: []string{in.TargetObjectID}}
	if e := validateBranch(ctx, s.Repo.Pool, scope, false); e != nil {
		return nil, e
	}
	f, e := s.Repo.pinSpeechSegment(ctx, scope, *in.SpeechSegment)
	if e != nil {
		return nil, e
	}
	if in.Goal != "" && in.Goal != f.Text {
		return nil, &RuntimeError{"SPEECH_TEXT_CONFLICT", "制作文本须来自已保存的这一句，不在提交时替换原文"}
	}
	if in.Budget.MaxSteps != 1 || in.Budget.MaxAudio != 1 {
		return nil, &RuntimeError{"BUDGET_INVALID", "逐句配音每次只授权本句的一份声音"}
	}
	if e = s.Gateway.ValidateSpeechVoice(f.Voice.Model, f.Voice.Voice); e != nil {
		return nil, e
	}
	_, f.ConfigurationID, e = s.Gateway.SpeechConfiguration()
	if e != nil {
		return nil, e
	}
	in.Goal = f.Text
	in.Speech = &gateway.SpeechInput{Text: f.Text, Voice: f.Voice.Voice, Language: f.Voice.Language}
	if f.Reading != nil {
		in.Speech.Text = f.SentText
	}
	return f, nil
}
func sameSpeechSegmentRequest(old Run, in CreateRunRequest) bool {
	if old.SpeechSegment == nil {
		return in.SpeechSegment == nil
	}
	return in.SpeechSegment != nil && reflect.DeepEqual(old.SpeechSegment.SpeechSegmentSelection, *in.SpeechSegment)
}
func (r *Repository) checkSpeechSegment(ctx context.Context, run Run) error {
	if run.SpeechSegment == nil {
		return nil
	}
	now, e := r.pinSpeechSegment(ctx, run.Scope, run.SpeechSegment.SpeechSegmentSelection)
	if e != nil {
		return e
	}
	now.ConfigurationID = run.SpeechSegment.ConfigurationID
	if !reflect.DeepEqual(now, run.SpeechSegment) {
		return &RuntimeError{"SPEECH_SOURCE_CONFLICT", "冻结句文或声线配置已变化，未派发新请求"}
	}
	return nil
}
func (r *Repository) lockSpeechAdmission(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.SpeechSegment == nil && run.SpeechAssembly == nil {
		return nil
	}
	var project string
	if e := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 AND status='active' FOR SHARE`, run.Scope.ProjectID, run.Scope.WorkspaceID).Scan(&project); e != nil {
		return e
	}
	var role string
	if e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, run.Scope.WorkspaceID, run.Scope.ActorID).Scan(&role); e != nil || role != "owner" && role != "editor" {
		return &RuntimeError{"AUTH_REVOKED", "当前成员不能制作本句声音"}
	}
	if e := r.checkSpeechSegment(ctx, run); e != nil {
		return e
	}
	return r.checkSpeechAssembly(ctx, run)
}
func (a *Activities) speechSegmentProvenance(ctx context.Context, run Run) map[string]any {
	f := run.SpeechSegment
	e := a.Repo.checkSpeechSegment(ctx, run)
	reason := ""
	if e != nil {
		reason = e.Error()
	}
	return map[string]any{"kind": "speech_segment", "speechDocumentId": f.DocumentID, "speechSegmentId": f.SegmentID, "speechContentRevision": f.ExpectedContentRevision, "speechVoice": f.Voice, "speechText": f.Text, "speechDigest": f.Digest, "speechSentText": f.SentText, "speechReading": f.Reading, "runId": run.ID, "adoption": "candidate_only", "stale": e != nil, "staleReason": reason}
}

func (r *Repository) rejectDuplicateSpeech(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.SpeechSegment == nil && run.SpeechAssembly == nil {
		return nil
	}
	key, document, line := "", "", ""
	if run.SpeechSegment != nil {
		document, line = run.SpeechSegment.DocumentID, run.SpeechSegment.SegmentID
		key = document + ":" + line
	} else {
		document = run.SpeechAssembly.DocumentID
		key = document + ":assembly"
	}
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
		return e
	}
	var active bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id<>$1 AND workspace_id=$2 AND project_id=$3 AND state NOT IN ('succeeded','failed','cancelled') AND (($5<>'' AND data #>> '{speechSegment,documentId}'=$4 AND data #>> '{speechSegment,segmentId}'=$5) OR ($5='' AND data #>> '{speechAssembly,documentId}'=$4)))`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, document, line).Scan(&active)
	if e != nil {
		return e
	}
	if active {
		return &RuntimeError{"SPEECH_ACTIVE_CONFLICT", "本句或拼接已有未结束制作，请查看原任务，不新建重复请求"}
	}
	return nil
}
func (s *Service) speechRoutes(router chi.Router) {
	s.pronunciationRoutes(router)
	s.speechAssemblyRoutes(router)
	router.Get("/speech-documents", func(w http.ResponseWriter, r *http.Request) {
		project, branch, entity := r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"), r.URL.Query().Get("entityId")
		workspace, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		branch, e = s.Repo.ResolveBranch(r.Context(), workspace, project, branch)
		if e != nil {
			writeError(w, e)
			return
		}
		scope := Scope{WorkspaceID: workspace, ProjectID: project, BranchID: branch, ActorID: actor, ObjectIDs: []string{entity}}
		if e = validateBranch(r.Context(), s.Repo.Pool, scope, false); e != nil {
			writeError(w, e)
			return
		}
		var raw []byte
		e = s.Repo.Pool.QueryRow(r.Context(), `SELECT jsonb_build_object('id',id,'entityId',entity_id,'revision',revision,'document',document) FROM speech_documents WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND entity_id=$4`, workspace, project, branch, entity).Scan(&raw)
		var row map[string]any
		if e == nil {
			if e = json.Unmarshal(raw, &row); e != nil {
				writeError(w, e)
				return
			}
		} else if e != pgx.ErrNoRows {
			writeError(w, e)
			return
		}
		model, _, configErr := s.Gateway.SpeechConfiguration()
		catalog := domain.Row{"available": configErr == nil, "provider": "dashscope", "model": s.Gateway.Speech.Model, "voices": gateway.SpeechVoiceOptions(model), "defaultVoice": s.Gateway.SpeechVoice}
		if configErr != nil {
			catalog["reason"] = configErr.Error()
		}
		for _, c := range s.Gateway.Capabilities() {
			if c.ID == "audio.tts" {
				catalog["parameters"] = c.Parameters
			}
		}
		candidates := []domain.Row{}
		segmentStates := []domain.Row{}
		runs := []Run{}
		if row != nil {
			var document domain.SpeechDocument
			if e = json.Unmarshal(marshal(row["document"]), &document); e != nil {
				writeError(w, e)
				return
			}
			for _, line := range document.Segments {
				voice, ok := domain.SpeechVoice(document, line.VoiceVersionID)
				digest := ""
				current := false
				if ok {
					digest = domain.SpeechSegmentDigest(line, voice)
					current = domain.SpeechSelectionCurrent(line, voice)
				}
				segmentStates = append(segmentStates, domain.Row{"id": line.ID, "digest": digest, "current": current})
			}
			list, e := s.Repo.speechRuns(r.Context(), workspace, project, branch, domain.String(row, "id"))
			if e != nil {
				writeError(w, e)
				return
			}
			runs = list
			rows, e := s.Repo.Pool.Query(r.Context(), `SELECT jsonb_build_object('id',t.id,'revision',t.revision,'assetId',a.id,'durationMs',a.duration_ms,'mimeType',a.mime_type,'url','/api/v1/assets/'||a.id::text||'/file','provenance',t.provenance,'createdAt',t.created_at) FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.project_id=$1 AND t.branch_id=$2 AND t.entity_id=$3 AND a.mime_type LIKE 'audio/%' ORDER BY t.created_at DESC LIMIT 501`, project, branch, entity)
			if e != nil {
				writeError(w, e)
				return
			}
			defer rows.Close()
			for rows.Next() {
				var b []byte
				if e = rows.Scan(&b); e != nil {
					writeError(w, e)
					return
				}
				var item domain.Row
				_ = json.Unmarshal(b, &item)
				candidates = append(candidates, item)
			}
			if e = rows.Err(); e != nil {
				writeError(w, e)
				return
			}
			if len(candidates) > 500 {
				writeError(w, &RuntimeError{"SPEECH_CANDIDATE_LIMIT", "声音候选超过当前500条读取上限，未截断展示"})
				return
			}
		}
		writeJSON(w, 200, domain.Row{"speechDocument": row, "catalog": catalog, "candidates": candidates, "runs": runs, "segmentStates": segmentStates})
	})
	router.Get("/speech-documents/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		workspace, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		var raw []byte
		e = s.Repo.Pool.QueryRow(r.Context(), `SELECT result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type LIKE 'speech.%'`, chi.URLParam(r, "commandID"), workspace, project, r.URL.Query().Get("branchId")).Scan(&raw)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, json.RawMessage(raw))
	})
}

func (r *Repository) speechRuns(ctx context.Context, workspace, project, branch, document string) ([]Run, error) {
	rows, e := r.Pool.Query(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE workspace_id=$1 AND project_id=$2 AND data #>> '{scope,branchId}'=$3 AND (data #>> '{speechSegment,documentId}'=$4 OR data #>> '{speechAssembly,documentId}'=$4) ORDER BY created_at DESC LIMIT 501`, workspace, project, branch, document)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		v, e := scanRun(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(out) > 500 {
		return nil, &RuntimeError{"SPEECH_RUN_LIMIT", "声音文档超过当前500条任务读取上限，未截断展示"}
	}
	return out, nil
}
