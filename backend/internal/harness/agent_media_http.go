package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type AgentMediaCapabilityV1 struct {
	Modality    string                       `json:"modality"`
	OperationID string                       `json:"operationId"`
	Configured  bool                         `json:"configured"`
	Enabled     bool                         `json:"enabled"`
	Reason      string                       `json:"reason"`
	Model       string                       `json:"model"`
	Parameters  map[string]gateway.Parameter `json:"parameters"`
	VideoModes  []string                     `json:"videoModes,omitempty"`
}

type AgentMediaPolicyV1 struct {
	PersonaID     string                    `json:"personaId"`
	DefinitionRef *creativeteam.Ref         `json:"definitionRef"`
	Enabled       bool                      `json:"enabled"`
	Limits        *creativeteam.MediaLimits `json:"limits"`
	Capabilities  []AgentMediaCapabilityV1  `json:"capabilities"`
}

type AgentMediaFileV1 struct {
	AssetID    string `json:"assetId"`
	TakeID     string `json:"takeId"`
	MIMEType   string `json:"mimeType"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	DurationMS int64  `json:"durationMs"`
	URL        string `json:"url"`
}

// An unclassified storage/commit error cannot prove a paid Run was absent.
// Keep it a retry-unsafe receipt uncertainty so clients only GET original IDs.
func writeAgentMediaError(w http.ResponseWriter, err error) {
	var runtime *RuntimeError
	var provider *gateway.Error
	if errors.As(err, &runtime) || errors.As(err, &provider) || errors.Is(err, pgx.ErrNoRows) {
		writeError(w, err)
		return
	}
	var domainError *domain.Error
	if errors.As(err, &domainError) {
		status := http.StatusBadRequest
		switch domainError.Code {
		case "unauthorized":
			status = http.StatusUnauthorized
		case "forbidden":
			status = http.StatusForbidden
		case "conflict", "revision_conflict", "idempotency_conflict":
			status = http.StatusConflict
		case "not_found":
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]any{"error": map[string]any{"code": domainError.Code, "message": domainError.Error()}})
		return
	}
	writeAgentMediaOutcomeUnknown(w)
}

func writeAgentMediaOutcomeUnknown(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]any{"code": "AGENT_MEDIA_OUTCOME_UNKNOWN", "message": "存储回执尚未核清；请保留原准备和Run身份，只查询原记录，不重新提交制作"}})
}

func writeAgentMediaAdmissionLookupError(w http.ResponseWriter, creationErr, lookupErr error) {
	// A failed reread cannot exclude a concurrent original admission. Only an
	// authoritative absence permits the creation error's rejection category.
	if !errors.Is(lookupErr, pgx.ErrNoRows) {
		writeAgentMediaOutcomeUnknown(w)
		return
	}
	writeAgentMediaError(w, creationErr)
}

func (s *Service) agentMediaScope(r *http.Request, project, branch string) (Scope, error) {
	if err := s.requireProfessionalDeveloperHTTP(r); err != nil {
		return Scope{}, err
	}
	workspace, actor, err := s.access(r, project)
	if err != nil {
		return Scope{}, err
	}
	branch, err = s.Repo.ResolveBranch(r.Context(), workspace, project, branch)
	if err != nil {
		return Scope{}, err
	}
	scope := Scope{WorkspaceID: workspace, ActorID: actor, ProjectID: project, BranchID: branch}
	if err = validateBranch(r.Context(), s.Repo.Pool, scope, false); err != nil {
		return Scope{}, err
	}
	return scope, nil
}

func (s *Service) agentMediaRunAccess(r *http.Request, run Run) error {
	if err := s.requireProfessionalDeveloperHTTP(r); err != nil {
		return err
	}
	workspace, actor, err := s.access(r, run.Scope.ProjectID)
	if err != nil {
		return err
	}
	if workspace != run.Scope.WorkspaceID || actor != run.Scope.ActorID {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *Service) recoverAgentMediaAdmission(w http.ResponseWriter, r *http.Request, expected Run) bool {
	original, err := s.Repo.Get(r.Context(), expected.ID)
	if err != nil || original.AgentMedia == nil || expected.AgentMedia == nil || original.AgentMedia.InputDigest != expected.AgentMedia.InputDigest || s.agentMediaRunAccess(r, original) != nil {
		return false
	}
	prepared, err := s.Repo.AgentMediaPrepared(r.Context(), expected.Scope, expected.AgentMedia.PrepareCommandID)
	if err != nil || !agentMediaRunMatches(original, prepared) || !dramaJSONEqual(marshal(original.AgentMedia), marshal(prepared.Binding)) {
		return false
	}
	writeJSON(w, 202, map[string]any{"run": original})
	return true
}

func (s *Service) agentMediaRoutes(router chi.Router) {
	router.Route("/developer-agent-media/v1", func(r chi.Router) {
		r.Get("/policy", s.agentMediaPolicyHTTP)
		r.Post("/prepare", s.agentMediaPrepareHTTP)
		r.Get("/prepares/{commandID}", s.agentMediaPreparedHTTP)
		r.Post("/admit", s.agentMediaAdmitHTTP)
		r.Get("/runs/{runID}", s.agentMediaRunHTTP)
	})
}

func (s *Service) agentMediaPolicyHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scope, err := s.agentMediaScope(r, q.Get("projectId"), q.Get("branchId"))
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	persona := q.Get("personaId")
	if _, ok := creativeteam.PersonaByID(persona); !ok {
		writeAgentMediaError(w, agentMediaError("INPUT_INVALID", "岗位未注册"))
		return
	}
	policy := AgentMediaPolicyV1{PersonaID: persona, Capabilities: []AgentMediaCapabilityV1{}}
	var ref creativeteam.Ref
	var raw []byte
	var enabled bool
	err = s.Repo.Pool.QueryRow(r.Context(), `SELECT d.enabled AND v.state='staged',v.revision,v.digest,v.document FROM creative_team_documents d JOIN creative_team_revisions v ON v.workspace_id=d.workspace_id AND v.kind=d.kind AND v.key=d.key AND v.revision=d.active_revision WHERE d.workspace_id=$1 AND d.kind='definition' AND d.key=$2`, scope.WorkspaceID, persona).Scan(&enabled, &ref.Revision, &ref.Digest, &raw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeAgentMediaError(w, err)
		return
	}
	var definition creativeteam.Definition
	if err == nil {
		if err = json.Unmarshal(raw, &definition); err != nil {
			writeAgentMediaError(w, err)
			return
		}
		ref.Kind, ref.ID = creativeteam.DefinitionKind, persona
		policy.DefinitionRef, policy.Enabled, policy.Limits = &ref, enabled, definition.MediaLimits
	}
	for _, modality := range []string{"image", "speech", "video"} {
		op, allowed := creativeteam.MediaOperationFor(persona, modality)
		if !allowed {
			continue
		}
		cap, _, configErr := s.Gateway.AgentMediaConfiguration(modality)
		row := AgentMediaCapabilityV1{Modality: modality, OperationID: op, Configured: configErr == nil, Model: cap.Model, Parameters: cap.Parameters, Reason: "请先在配置管理中勾选本媒体通道、设置限额并明确启用"}
		if enabled && creativeteam.CheckMediaDefinition(definition, op) == nil {
			row.Enabled, row.Reason = true, ""
		}
		if configErr != nil {
			row.Reason = configErr.Error()
		}
		if modality == "speech" && row.Configured {
			row.Parameters["voice"] = gateway.Parameter{Type: "enum", Required: true, Options: gateway.SpeechVoiceOptions(cap.Model), Default: s.Gateway.SpeechVoice}
		}
		if modality == "video" && row.Configured {
			row.VideoModes = []string{"text"}
			if _, _, referenceErr := s.Gateway.ReferenceConfiguration("video"); referenceErr == nil {
				row.VideoModes = append(row.VideoModes, "first_frame")
			}
		}
		policy.Capabilities = append(policy.Capabilities, row)
	}
	writeJSON(w, 200, policy)
}

func publicAgentMediaPrepared(prepared AgentMediaPreparedV1) map[string]any {
	b := prepared.Binding
	quote := map[string]any{"version": b.Quote.Version, "sku": b.Quote.SKU, "model": b.Quote.Model, "credits": b.Quote.Credits}
	return map[string]any{"schemaVersion": 1, "kind": AgentMediaKindV1, "commandId": prepared.CommandID, "runId": prepared.RunID, "personaId": b.PersonaID, "inputDigest": prepared.InputDigest, "quoteDigest": prepared.QuoteDigest, "sourceDigest": b.SourceDigest, "definitionRef": b.DefinitionRef, "model": b.Model, "configurationId": b.ModelConfigurationID, "quote": quote, "request": prepared.CreateRunRequest, "recordedAt": prepared.RecordedAt}
}

func (s *Service) agentMediaPrepareHTTP(w http.ResponseWriter, r *http.Request) {
	if err := s.requireProfessionalDeveloperHTTP(r); err != nil {
		writeAgentMediaError(w, err)
		return
	}
	var in AgentMediaPrepareRequestV1
	if err := decodeJSON(w, r, &in); err != nil {
		writeAgentMediaError(w, err)
		return
	}
	scope, err := s.agentMediaScope(r, in.ProjectID, in.BranchID)
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	in.BranchID = scope.BranchID
	// Stable identity is resolved before mutable route/config/source checks.
	if old, lookupErr := s.Repo.AgentMediaPrepared(r.Context(), scope, in.CommandID); lookupErr == nil {
		if !reflect.DeepEqual(old.Request, in) {
			writeAgentMediaError(w, agentMediaError("IDEMPOTENCY_CONFLICT", "原准备身份不能替换意图"))
			return
		}
		writeJSON(w, 200, publicAgentMediaPrepared(old))
		return
	} else if !errors.Is(lookupErr, pgx.ErrNoRows) {
		writeAgentMediaError(w, lookupErr)
		return
	}
	binding, err := s.Repo.ResolveAgentMediaPreparation(r.Context(), scope, in)
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	cap, configuration, err := s.Gateway.AgentMediaConfiguration(in.Modality)
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	base, err := buildAgentMediaRequest(in, binding)
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	if err = validateAgentMediaControls(s.Gateway, base); err != nil {
		writeAgentMediaError(w, err)
		return
	}
	if err = s.validateMediaRun(base); err != nil {
		writeAgentMediaError(w, err)
		return
	}
	if base.Modality == "image" && !gateway.ImageSizeAllowed(s.Gateway.ImageProtocol, base.Size) {
		writeAgentMediaError(w, agentMediaError("CONTROL_UNSUPPORTED", "本图像通道不支持所选尺寸"))
		return
	}
	temporary := Run{ID: base.ID, SessionID: base.SessionID, Scope: scope, Goal: base.Goal, Mode: base.Mode, Modality: base.Modality, Budget: base.Budget, Size: base.Size, Speech: base.Speech, Video: base.Video}
	temporary.Scope.ObjectIDs = []string{in.TargetObjectID}
	temporary.Scope.AllowGeneration = true
	if len(base.ReferenceInputs) > 0 {
		temporary.Brief, err = s.Repo.freezeBrief(r.Context(), temporary.Scope)
		if err == nil {
			err = s.freezeReferenceRun(r.Context(), &temporary, base)
		}
		if err != nil {
			writeAgentMediaError(w, err)
			return
		}
	}
	binding.References, binding.ReferenceModel, binding.ReferenceConfigurationID, binding.ExpectedBriefDigest = temporary.ReferenceInputs, temporary.ReferenceModel, temporary.ReferenceConfigurationID, temporary.ExpectedBriefDigest
	binding.Model, binding.ModelConfigurationID = cap.Model, configuration
	binding.Quote, err = QuoteProvider(s.Gateway, agentMediaQuoteRequest(base))
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	prepared, err := s.Repo.SaveAgentMediaPrepare(r.Context(), scope, in, base, binding)
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	writeJSON(w, 201, publicAgentMediaPrepared(prepared))
}

func (s *Service) agentMediaPreparedHTTP(w http.ResponseWriter, r *http.Request) {
	scope, err := s.agentMediaScope(r, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"))
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	prepared, err := s.Repo.AgentMediaPrepared(r.Context(), scope, chi.URLParam(r, "commandID"))
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	writeJSON(w, 200, publicAgentMediaPrepared(prepared))
}

func (s *Service) agentMediaAdmitHTTP(w http.ResponseWriter, r *http.Request) {
	scope, err := s.agentMediaScope(r, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"))
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	var in AgentMediaAdmitRequestV1
	if err = decodeJSON(w, r, &in); err != nil {
		writeAgentMediaError(w, err)
		return
	}
	prepared, err := s.Repo.AgentMediaPrepared(r.Context(), scope, in.PrepareCommandID)
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	if in.InputDigest != prepared.InputDigest || in.QuoteDigest != prepared.QuoteDigest {
		writeAgentMediaError(w, agentMediaError("QUOTE_CONFLICT", "请明确确认原准备的完整输入、配置与报价"))
		return
	}
	if old, lookupErr := s.Repo.Get(r.Context(), prepared.RunID); lookupErr == nil {
		if err = s.agentMediaRunAccess(r, old); err != nil {
			writeAgentMediaError(w, err)
			return
		}
		if old.AgentMedia == nil || !agentMediaRunMatches(old, prepared) || old.AgentMedia.InputDigest != prepared.InputDigest {
			writeAgentMediaError(w, agentMediaError("IDEMPOTENCY_CONFLICT", "原运行身份已被其他请求使用"))
			return
		}
		writeJSON(w, 200, map[string]any{"run": old})
		return
	} else if !errors.Is(lookupErr, pgx.ErrNoRows) {
		writeAgentMediaError(w, lookupErr)
		return
	}
	base := prepared.CreateRunRequest
	base.AgentMedia = &prepared.Binding
	preview := Run{AgentMedia: &prepared.Binding, Scope: scope, Goal: base.Goal, Modality: base.Modality, Mode: base.Mode, Budget: base.Budget, Size: base.Size, Speech: base.Speech, Video: base.Video, ReferenceInputs: prepared.Binding.References}
	actual := agentMediaQuoteRequest(base)
	if len(preview.ReferenceInputs) > 0 {
		preview.Scope.ObjectIDs = []string{base.TargetObjectID}
		preview.ReferenceModel, preview.ReferenceConfigurationID, preview.ExpectedBriefDigest = prepared.Binding.ReferenceModel, prepared.Binding.ReferenceConfigurationID, prepared.Binding.ExpectedBriefDigest
		activity := Activities{Repo: s.Repo, Authorize: s.projectAccess, LoadAsset: s.loadAsset}
		inputs, loadErr := activity.PreparePinnedReferenceInputs(r.Context(), preview, preview.ReferenceInputs, preview.ReferenceModel)
		if loadErr != nil {
			writeAgentMediaError(w, loadErr)
			return
		}
		actual.Reference = inputs.Input
	}
	if err = validateAgentMediaExecution(s.Gateway, preview, actual); err != nil {
		writeAgentMediaError(w, err)
		return
	}
	s.createRunRequest(w, r, base)
}

func (s *Service) agentMediaRunHTTP(w http.ResponseWriter, r *http.Request) {
	scope, err := s.agentMediaScope(r, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"))
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	run, err := s.Repo.Get(r.Context(), chi.URLParam(r, "runID"))
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	if run.AgentMedia == nil || run.Scope.WorkspaceID != scope.WorkspaceID || run.Scope.ActorID != scope.ActorID || run.Scope.ProjectID != scope.ProjectID || run.Scope.BranchID != scope.BranchID {
		writeAgentMediaError(w, pgx.ErrNoRows)
		return
	}
	files, err := s.agentMediaFiles(r.Context(), run)
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	var retrieval bool
	err = s.Repo.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status='accepted_pending' AND result->'providerJob' IS NOT NULL)`, run.ID).Scan(&retrieval)
	if err != nil {
		writeAgentMediaError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"run": run, "files": files, "retrievalAvailable": retrieval})
}

func (s *Service) agentMediaFiles(ctx context.Context, run Run) ([]AgentMediaFileV1, error) {
	files := []AgentMediaFileV1{}
	for _, reference := range run.Result.ArtifactRefs {
		if !strings.HasPrefix(reference, "take:") {
			continue
		}
		var file AgentMediaFileV1
		err := s.Repo.Pool.QueryRow(ctx, `SELECT a.id::text,t.id::text,a.mime_type,a.sha256,a.size,a.width,a.height,a.duration_ms FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.workspace_id::text=$2 AND t.project_id::text=$3 AND t.branch_id::text=$4 AND t.provenance->>'runId'=$5 AND t.provenance #>> '{agentMedia,inputDigest}'=$6`, strings.TrimPrefix(reference, "take:"), run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.ID, run.AgentMedia.InputDigest).Scan(&file.AssetID, &file.TakeID, &file.MIMEType, &file.SHA256, &file.Size, &file.Width, &file.Height, &file.DurationMS)
		if err != nil {
			return nil, err
		}
		file.URL = "/api/v1/assets/" + file.AssetID + "/file"
		files = append(files, file)
	}
	return files, nil
}
