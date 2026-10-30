package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"io"
	"net"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

type Service struct {
	WebReadRuntime                *WebReadRuntime
	CollaborationTools            *CollaborationToolExecutor
	SandboxClient                 sandbox.Client
	PythonSandboxClient           sandbox.Client
	PythonSandboxProfileDigest    string
	Repo                          *Repository
	Temporal                      client.Client
	Gateway                       *gateway.Gateway
	DevImageCap                   int
	authorize                     func(*http.Request) (string, string, error)
	projectAccess                 ProjectAccess
	loadAsset                     AssetLoader
	experimentSink                ArtifactSink
	textRevisionReauthenticate    func(*http.Request) (string, string, error)
	storyOutlineReauthenticate    func(*http.Request, bool) (string, string, error)
	dramaScriptAdopter            DramaScriptAdopter
	dramaScriptAdoptionReader     DramaScriptAdoptionReader
	dramaDirectorCandidateReader  DramaDirectorCandidateReader
	dramaDirectorAdopter          DramaDirectorAdopter
	dramaDirectorAdoptionReader   DramaDirectorAdoptionReader
	dramaDeveloperAuthorize       func(*http.Request) error
	runDiagnosticsAuthorize       func(*http.Request) error
	scriptSetterApplier           func(*http.Request, data.ScriptSetterApplyRequest) (data.ScriptSetterApplication, error)
	scriptSetterApplicationReader func(*http.Request, data.ScriptSetterApplyRequest) (data.ScriptSetterApplication, error)
}

func NewService(pool *pgxpool.Pool, temporal client.Client, g *gateway.Gateway) *Service {
	return &Service{Repo: NewRepository(pool), Temporal: temporal, Gateway: g}
}
func (s *Service) SetAuthorize(f func(*http.Request) (workspaceID, actorID string, err error)) {
	s.authorize = f
}
func (s *Service) SetProjectAccess(f ProjectAccess) { s.projectAccess = f }
func (s *Service) SetDramaDeveloperAuthorize(f func(*http.Request) error) {
	s.dramaDeveloperAuthorize = f
}
func (s *Service) SetRunDiagnosticsAuthorize(f func(*http.Request) error) {
	s.runDiagnosticsAuthorize = f
}
func (s *Service) SetAssetLoader(f AssetLoader) { s.loadAsset = f }
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(publicRuntimeValue(v))
}
func writeError(w http.ResponseWriter, e error) {
	if runtimeDependencyFailure(e) {
		// A timeout or broken COMMIT response does not establish that the
		// original write was refused. Existing clients retain IDs on 5xx.
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]any{"code": "RUNTIME_UNAVAILABLE", "message": "服务暂不可用，原操作结果尚未核对；请保留编号并查询原记录，不要重新提交。"}})
		return
	}
	status := http.StatusBadRequest
	code := "RUNTIME_ERROR"
	var re *RuntimeError
	if errors.As(e, &re) {
		code = re.Code
	}
	var ge *gateway.Error
	if errors.As(e, &ge) {
		code = ge.Code
	}
	if errors.Is(e, pgx.ErrNoRows) {
		status = 404
		code = "NOT_FOUND"
	}
	if strings.Contains(code, "CONFLICT") || strings.Contains(code, "SUPERSEDED") || code == "CAPABILITY_UNAVAILABLE" || code == "PERSONAL_CONVERSATION_BUSY" {
		status = 409
	}
	if code == "UNAUTHORIZED" || code == "MISSING_AUTH" || code == "EXPIRED_CARD" {
		status = 401
	}
	if code == "NO_PERMISSION" {
		status = http.StatusForbidden
	}
	if code == "TEXT_REVISION_UNAVAILABLE" || code == "STORY_OUTLINE_UNAVAILABLE" || code == "MODEL_METADATA_UNAVAILABLE" || code == "HISTORY_SEARCH_UNAVAILABLE" {
		status = http.StatusServiceUnavailable
	}
	if code == "TEXT_REVISION_REVIEW_REQUIRED" || code == "TEXT_REVISION_SELECTION_IMMUTABLE" || code == "TEXT_REVISION_RESULT_UNKNOWN" || code == "TEXT_REVISION_BIND_REQUIRED" || code == "CONTROL_PENDING" {
		status = http.StatusConflict
	}
	if code == "TEXT_REVISION_RESPONSE_TOO_LARGE" || code == "TEXT_REVISION_REQUEST_TOO_LARGE" || code == "STORY_OUTLINE_RESPONSE_TOO_LARGE" || code == "STORY_OUTLINE_REQUEST_TOO_LARGE" {
		status = http.StatusRequestEntityTooLarge
	}
	if code == "STORY_OUTLINE_REVIEW_REQUIRED" || code == "STORY_OUTLINE_SELECTION_IMMUTABLE" || code == "STORY_OUTLINE_SINGLE_STEP" {
		status = http.StatusConflict
	}
	if code == "AUTH_REVOKED" || code == "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED" || code == "RUN_DIAGNOSTICS_DEVELOPER_REQUIRED" {
		status = http.StatusForbidden
	}
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": e.Error()}})
}

func runtimeDependencyFailure(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, pgx.ErrTxClosed) || errors.Is(err, pgx.ErrTxCommitRollback) || errors.Is(err, pgconn.ErrConnClosed) {
		return true
	}
	var database *pgconn.PgError
	var connection *pgconn.ConnectError
	var network net.Error
	if errors.As(err, &database) || errors.As(err, &connection) || errors.As(err, &network) {
		return true
	}
	st, ok := grpcstatus.FromError(err)
	if !ok {
		var temporal interface{ Status() *grpcstatus.Status }
		if errors.As(err, &temporal) {
			st = temporal.Status()
			ok = st != nil
		}
	}
	if ok {
		switch st.Code() {
		case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled, codes.Unknown, codes.Internal, codes.ResourceExhausted, codes.Aborted, codes.DataLoss:
			return true
		}
	}
	return false
}
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return &RuntimeError{"INVALID_JSON", "Request does not match the expected schema"}
	}
	var extra any
	if e := d.Decode(&extra); !errors.Is(e, io.EOF) {
		return &RuntimeError{"INVALID_JSON", "Exactly one JSON object required"}
	}
	return nil
}
func (s *Service) identity(r *http.Request) (string, string, error) {
	if s.authorize == nil {
		return "", "", &RuntimeError{"UNAUTHORIZED", "A verified session is required"}
	}
	return s.authorize(r)
}
func (s *Service) access(r *http.Request, project string) (string, string, error) {
	workspace, actor, e := s.identity(r)
	if e != nil {
		return "", "", e
	}
	if s.projectAccess == nil {
		return "", "", &RuntimeError{"AUTH_UNAVAILABLE", "Project access checks unavailable"}
	}
	if e = s.projectAccess(r.Context(), workspace, actor, project); e != nil {
		return "", "", e
	}
	return workspace, actor, nil
}
func (s *Service) accessibleRun(r *http.Request) (Run, error) {
	run, e := s.Repo.Get(r.Context(), chi.URLParam(r, "runID"))
	if e != nil {
		return run, e
	}
	if run.AgentMedia != nil {
		if e = s.agentMediaRunAccess(r, run); e != nil {
			return Run{}, e
		}
	}
	if e = s.dramaRunAccess(r, run); e != nil {
		return Run{}, e
	}
	if run.CouncilReportID != "" {
		return Run{}, pgx.ErrNoRows
	}
	if run.PersonalAgent != nil {
		if run.PersonalAgent.MemberPersonaID != "" {
			if e = s.requireProfessionalDeveloperHTTP(r); e != nil {
				return Run{}, e
			}
		}
		workspace, actor, e := s.identity(r)
		if e != nil {
			return Run{}, e
		}
		return run, s.Repo.personalRunOwner(r.Context(), Scope{WorkspaceID: workspace, ActorID: actor}, run)
	}
	if e := s.personalChildAccess(r, run); e != nil {
		return Run{}, e
	}
	if e := s.authorizeMemberChildHTTP(r, run); e != nil {
		return Run{}, e
	}
	workspace, _, e := s.access(r, run.Scope.ProjectID)
	if e != nil {
		return Run{}, e
	}
	if workspace != run.Scope.WorkspaceID {
		return Run{}, pgx.ErrNoRows
	}
	if run.CanvasAgent != nil || run.CanvasGeneration != nil || run.WebRead != nil || isCollaborationRun(run) || run.NodeConversation != nil {
		_, actor, err := s.identity(r)
		if err != nil {
			return Run{}, err
		}
		if actor != run.Scope.ActorID {
			return Run{}, pgx.ErrNoRows
		}
	}
	if run.Experiment != nil {
		return Run{}, &RuntimeError{"EXPERIMENT_RESULT_ROUTE_REQUIRED", "实验样本请从实验工作台核验；普通制作入口不会绕过盲评或样本预算"}
	}
	if run.FilmSelection != nil {
		if e = s.filmRunAccess(r, run); e != nil {
			return Run{}, e
		}
	}
	if run.StoryOutlineSelection != nil {
		if e = s.storyOutlineRunAccess(r, run); e != nil {
			return Run{}, e
		}
	}
	if run.TextRevisionSelection != nil {
		if e = s.textRevisionRunAccess(r, run); e != nil {
			return Run{}, e
		}
	}
	return run, nil
}
func (s *Service) Handler() http.Handler {
	router := chi.NewRouter()
	// Runtime responses contain private instructions, decisions and live state,
	// including generic script Runs and their event/input subroutes.
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			next.ServeHTTP(w, r)
		})
	})
	s.textRevisionRoutes(router)
	s.personalRoutes(router)
	s.canvasAgentRoutes(router)
	s.nodeConversationRoutes(router)
	s.runTraceRoutes(router)
	s.runDiagnosticsRoutes(router)
	s.sandboxRoutes(router)
	s.executionWorkspaceRoutes(router)
	s.webReadRoutes(router)
	RegisterCollaborationRoutes(router, s)
	s.storyOutlineRoutes(router)
	s.filmRoutes(router)
	s.runAdmissionRoutes(router)
	s.imageBatchRoutes(router)
	s.memoryRoutes(router)
	s.contextRoutes(router)
	s.referenceRoutes(router)
	s.speechRoutes(router)
	s.productionRoutes(router)
	s.dramaAgentRoutes(router)
	s.scriptSetterRoutes(router)
	s.agentMediaRoutes(router)
	s.creativeDecisionRoutes(router)
	s.systemOneRoutes(router)
	s.skillInvocationRoutes(router)
	s.authoringRoutes(router)
	s.promptAuthoringRoutes(router)
	s.experimentRoutes(router)
	s.methodInstallRoutes(router)
	router.Get("/usage", s.usage)
	router.Get("/capabilities", func(w http.ResponseWriter, r *http.Request) {
		if _, _, e := s.identity(r); e != nil {
			writeError(w, e)
			return
		}
		available := false
		if s.Temporal != nil {
			c, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
			_, e := s.Temporal.CheckHealth(c, &client.CheckHealthRequest{})
			cancel()
			available = e == nil
		}
		rows, err := (&data.Store{Pool: s.Repo.Pool}).ModelMetadata(r.Context())
		if err != nil {
			writeError(w, &RuntimeError{Code: "MODEL_METADATA_UNAVAILABLE", Message: "模型资料暂时无法读取，请稍后重试"})
			return
		}
		g := s.Gateway.WithModelMetadata(rows)
		writeJSON(w, 200, map[string]any{"capabilities": g.Capabilities(), "models": g.ModelCatalog(), "modelDesk": g.ModelDesk(), "durableExecutionAvailable": available, "executionEngine": "temporal", "credentialsExposed": false})
	})
	router.Get("/tools", func(w http.ResponseWriter, r *http.Request) {
		if _, _, e := s.identity(r); e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"tools": ToolDefinitions()})
	})
	router.Get("/member-tools", func(w http.ResponseWriter, r *http.Request) {
		if _, _, e := s.identity(r); e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"tools": MemberConversationToolDefinitions()})
	})
	router.Get("/skills", func(w http.ResponseWriter, r *http.Request) {
		if _, _, e := s.identity(r); e != nil {
			writeError(w, e)
			return
		}
		if project := r.URL.Query().Get("projectId"); project != "" {
			workspace, _, e := s.access(r, project)
			if e != nil {
				writeError(w, e)
				return
			}
			skills, e := s.Repo.Skills(r.Context(), workspace, project)
			if e != nil {
				writeError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"skills": skills})
			return
		}
		writeJSON(w, 200, map[string]any{"skills": BuiltinSkills()})
	})
	router.Get("/runs", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		workspace, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		branch := r.URL.Query().Get("branchId")
		if branch != "" {
			branch, e = s.Repo.ResolveBranch(r.Context(), workspace, project, branch)
			if e != nil {
				writeError(w, e)
				return
			}
		}
		limit, e := runListLimit(r.URL.Query().Get("limit"))
		if e != nil {
			writeError(w, e)
			return
		}
		var visibilityError error
		visible := func(run Run) bool {
			if run.AgentMedia != nil && s.agentMediaRunAccess(r, run) != nil {
				return false
			}
			if err := s.dramaRunAccess(r, run); err != nil {
				var denied *RuntimeError
				if !errors.Is(err, pgx.ErrNoRows) && !(errors.As(err, &denied) && (denied.Code == "AUTH_REVOKED" || denied.Code == "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED")) {
					visibilityError = err
				}
				return false
			}
			if run.CouncilReportID != "" {
				return false
			}
			if run.CanvasAgent != nil || run.CanvasGeneration != nil || run.WebRead != nil || isCollaborationRun(run) || run.NodeConversation != nil {
				_, actor, err := s.identity(r)
				if err != nil || run.Scope.ActorID != actor {
					return false
				}
			}
			if run.PersonalAgent != nil || s.personalChildAccess(r, run) != nil {
				return false
			}
			if run.FilmSelection != nil && s.filmRunAccess(r, run) != nil {
				return false
			}
			if run.StoryOutlineSelection != nil && s.storyOutlineRunAccess(r, run) != nil {
				return false
			}
			return run.TextRevisionSelection == nil || s.textRevisionRunAccess(r, run) == nil
		}
		page, e := s.Repo.ListBranchPage(r.Context(), workspace, project, branch, r.URL.Query().Get("cursor"), limit, visible)
		if e == nil && visibilityError != nil {
			e = visibilityError
		}
		if e != nil {
			writeError(w, e)
			return
		}
		projected, e := s.projectRunDisplay(r, project, page.Runs)
		if e != nil {
			writeError(w, e)
			return
		}
		response := map[string]any{"runs": projected}
		if page.NextCursor != "" {
			response["nextCursor"] = page.NextCursor
		}
		writeJSON(w, 200, response)
	})
	router.Post("/runs", s.createRun)
	router.Get("/runs/{runID}", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		projected, e := s.projectRunDisplay(r, run.Scope.ProjectID, []Run{run})
		if e != nil {
			writeError(w, e)
			return
		}
		run = projected[0]
		if run.CanvasAgent != nil {
			run.CanvasToolProgress, e = s.Repo.CanvasAgentProgress(r.Context(), run)
			if e != nil {
				writeError(w, e)
				return
			}
			run.CanvasToolProgress.VisionAvailable = run.CanvasAgent.SchemaVersion == 2 && s.Gateway.VisionAvailable()
			run.CanvasActions, e = s.Repo.CanvasActions(r.Context(), run)
			if e != nil {
				writeError(w, e)
				return
			}
			run.CanvasMediaObservations, e = s.Repo.CanvasMediaObservations(r.Context(), run)
			if e != nil {
				writeError(w, e)
				return
			}
			w.Header().Set("Cache-Control", "private, no-store")
		}
		if run.FilmSelection != nil {
			s.writeFilmResponse(w, r, run.Scope, 200, run)
			return
		}
		if run.StoryOutlineSelection != nil {
			s.writeStoryOutlineResponse(w, r, run.Scope, 200, run)
			return
		}
		writeJSON(w, 200, run)
	})
	router.Get("/runs/{runID}/events", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		if last := strings.TrimSpace(r.Header.Get("Last-Event-ID")); last != "" {
			if n, err := strconv.ParseInt(last, 10, 64); err == nil && n >= 0 {
				after = n
			}
		}
		stream := strings.Contains(r.Header.Get("Accept"), "text/event-stream") || r.URL.Query().Get("stream") == "1"
		if !stream {
			events, e := s.Repo.Events(r.Context(), run.ID, after)
			if e != nil {
				writeError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"events": events, "after": after})
			return
		}
		s.streamRunEvents(w, r, run.ID, after)
	})
	router.Get("/runs/{runID}/inputs", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		inputs, e := s.Repo.Inputs(r.Context(), run.ID)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"inputs": inputs})
	})
	router.Get("/runs/{runID}/attempts", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		rows, e := s.Repo.Pool.Query(r.Context(), `SELECT operation_id FROM runtime_attempts WHERE run_id=$1 ORDER BY step`, run.ID)
		if e != nil {
			writeError(w, e)
			return
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				break
			}
			ids = append(ids, id)
		}
		rows.Close()
		attempts := []Attempt{}
		for _, id := range ids {
			a, e := s.Repo.Attempt(r.Context(), id)
			if e != nil {
				writeError(w, e)
				return
			}
			attempts = append(attempts, a)
		}
		writeJSON(w, 200, map[string]any{"attempts": attempts, "retryPolicy": "Unknown provider outcomes are never automatically resent."})
	})
	router.Post("/runs/{runID}/inputs", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in Input
		if e = decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		if _, e = uuid.Parse(in.MessageID); e != nil {
			writeError(w, &RuntimeError{"MESSAGE_ID_REQUIRED", "messageId must be a stable UUID"})
			return
		}
		in.RunID = run.ID
		if run.ProductionTaskID != "" {
			writeError(w, &RuntimeError{"PRODUCTION_INPUT_REQUIRED", "子任务需通过制作计划输入，不可绕过范围、预算和回执"})
			return
		}
		receipt, e := s.Repo.AcceptInput(r.Context(), in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, receipt)
	})
	router.Get("/memories", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		workspace, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		items, e := s.Repo.Memories(r.Context(), workspace, project, false)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"memories": items})
	})
	router.Post("/memories", func(w http.ResponseWriter, r *http.Request) {
		var in MemoryEntry
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		workspace, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		in.WorkspaceID = workspace
		in.ActorID = actor
		item, e := s.Repo.CreateMemory(r.Context(), in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 201, item)
	})
	router.Patch("/memories/{memoryID}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ProjectID        string `json:"projectId"`
			ExpectedRevision int64  `json:"expectedRevision"`
			Status           string `json:"status"`
			Value            string `json:"value"`
		}
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		workspace, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		if e = s.Repo.UpdateMemory(r.Context(), workspace, in.ProjectID, actor, chi.URLParam(r, "memoryID"), in.ExpectedRevision, in.Status, in.Value); e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"status": "applied", "historyPayloadsMayBeIncomplete": in.Status == "deleted"})
	})
	router.Post("/prompts/preview", s.legacyMemoryPromptPreview)
	router.Get("/prompts", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		workspace, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		prompts, e := s.Repo.Prompts(r.Context(), workspace, project)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"prompts": prompts})
	})
	router.Post("/prompts", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ProjectID string           `json:"projectId"`
			Prompt    PromptDefinition `json:"prompt"`
		}
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		workspace, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		p, e := s.Repo.SavePrompt(r.Context(), workspace, in.ProjectID, actor, in.Prompt)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 201, p)
	})
	return router
}

type CreateRunRequest struct {
	Decision               *gateway.DecisionRuntimeInput `json:"decision,omitempty"`
	ScriptSetter           *ScriptSetterRunSelection     `json:"scriptSetter,omitempty"`
	AgentMedia             *AgentMediaBindingV1          `json:"-"`
	NodeConversation       *NodeConversationSelection    `json:"nodeConversation,omitempty"`
	CanvasAgent            *CanvasAgentBindingV1         `json:"-"`
	CanvasGeneration       *CanvasGenerationBindingV1    `json:"-"`
	ContextPolicy          *ContextPolicyV1              `json:"contextPolicy,omitempty"`
	MethodSelection        *MethodSelection              `json:"methodSelection,omitempty"`
	PromptSelection        *PromptSelection              `json:"promptSelection,omitempty"`
	PromptPreviewID        string                        `json:"promptPreviewId,omitempty"`
	SpeechSegment          *SpeechSegmentSelection       `json:"speechSegment,omitempty"`
	ReferenceInputs        []ReferenceInputSelection     `json:"referenceInputs,omitempty"`
	ReferenceAssetIDs      []string                      `json:"referenceAssetIds,omitempty"`
	ReferenceFence         *ReferenceFence               `json:"referenceFence,omitempty"`
	ImageCapabilityID      ImageCapabilityID             `json:"imageCapabilityId,omitempty"`
	ImageProvider          string                        `json:"imageProvider,omitempty"`
	ExpectedBriefDigest    string                        `json:"expectedBriefDigest,omitempty"`
	ExpectedReferenceModel string                        `json:"expectedReferenceModel,omitempty"`
	ID                     string                        `json:"id"`
	SessionID              string                        `json:"sessionId"`
	ProjectID              string                        `json:"projectId"`
	BranchID               string                        `json:"branchId,omitempty"`
	TargetObjectID         string                        `json:"targetObjectId"`
	Goal                   string                        `json:"goal"`
	Modality               string                        `json:"modality"`
	Mode                   string                        `json:"mode"`
	Budget                 Budget                        `json:"budget"`
	Prompt                 PromptDefinition              `json:"prompt"`
	SkillRef               string                        `json:"skillRef"`
	Size                   string                        `json:"size"`
	ImageEdit              *ImageEditRequest             `json:"imageEdit,omitempty"`
	Text                   *gateway.TextInput            `json:"text,omitempty"`
	Speech                 *gateway.SpeechInput          `json:"speech,omitempty"`
	Video                  *gateway.VideoInput           `json:"video,omitempty"`
}


func (s *Service) streamRunEvents(w http.ResponseWriter, r *http.Request, runID string, after int64) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, &RuntimeError{"INTERNAL_ERROR", "SSE is not supported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	if _, e := fmt.Fprint(w, ": connected\n\n"); e != nil {
		return
	}
	flusher.Flush()
	seq := after
	wake, cancelWake := s.Repo.SubscribeRunEvents(runID)
	defer cancelWake()
	// Safety poll covers missed notifies / listener reconnect gaps; writer-side
	// pg_notify + in-process broker wake the loop immediately on new events.
	fallback := time.NewTicker(5 * time.Second)
	defer fallback.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		run, e := s.accessibleRun(r)
		if e != nil {
			return
		}
		events, e := s.Repo.Events(r.Context(), runID, seq)
		if e != nil {
			return
		}
		for _, event := range events {
			raw, e := json.Marshal(publicRuntimeValue(event))
			if e != nil {
				return
			}
			if _, e = fmt.Fprintf(w, "id: %d\nevent: runtime\ndata: %s\n\n", event.Seq, raw); e != nil {
				return
			}
			seq = event.Seq
		}
		flusher.Flush()
		if len(events) > 0 {
			continue
		}
		if run.State.Terminal() {
			if _, e := fmt.Fprint(w, "event: done\ndata: {\"reason\":\"terminal\"}\n\n"); e != nil {
				return
			}
			flusher.Flush()
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-wake:
		case <-fallback.C:
		case <-heartbeat.C:
			if _, e := fmt.Fprint(w, ": heartbeat\n\n"); e != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Service) createRun(w http.ResponseWriter, r *http.Request) {
	if s.protectedImageDispatch(w, r) {
		return
	}
	if e := validateSetterRunJSON(w, r); e != nil {
		writeError(w, e)
		return
	}
	var in CreateRunRequest
	if e := decodeJSON(w, r, &in); e != nil {
		writeError(w, e)
		return
	}
	s.createRunRequest(w, r, in)
}

func (s *Service) createRunRequest(w http.ResponseWriter, r *http.Request, in CreateRunRequest) {
	submittedSessionID := in.SessionID
	workspace, actor, e := s.access(r, in.ProjectID)
	if e != nil {
		writeError(w, e)
		return
	}
	in.BranchID, e = s.Repo.ResolveBranch(r.Context(), workspace, in.ProjectID, in.BranchID)
	if e != nil {
		writeError(w, e)
		return
	}
	frozenSpeech, e := s.prepareSpeechSegment(r.Context(), workspace, actor, &in)
	if e != nil {
		writeError(w, e)
		return
	}
	if strings.TrimSpace(in.Goal) == "" || len(in.Goal) > 32000 {
		writeError(w, &RuntimeError{"GOAL_INVALID", "Goal is required and must be at most 32000 bytes"})
		return
	}
	if in.Modality == "" {
		in.Modality = "text"
	}
	if in.Mode == "" {
		in.Mode = "discuss"
	}
	if in.Mode != "discuss" && in.Mode != "delegate" {
		writeError(w, &RuntimeError{"MODE_INVALID", "Choose discuss or delegate"})
		return
	}
	if in.Modality != "text" && in.Modality != "image" && in.Modality != "speech" && in.Modality != "video" && in.Modality != "decision" {
		writeError(w, &RuntimeError{"CAPABILITY_UNSUPPORTED", "Unsupported generation modality"})
		return
	}
	if e = s.Gateway.ValidateTextInput(in.Modality, in.Text); e != nil {
		writeError(w, e)
		return
	}
	if in.Text != nil && (in.ContextPolicy != nil || in.MethodSelection != nil || in.SkillRef != "" || in.PromptSelection != nil || in.PromptPreviewID != "") {
		writeError(w, &RuntimeError{"CONTROL_UNSUPPORTED", "本次文字控制仅用于普通文字任务，不能覆盖已冻结的方法、提示词或上下文配方。"})
		return
	}
	in.Budget.Defaults()
	if e = in.Budget.Validate(); e != nil {
		writeError(w, e)
		return
	}
	if e = validateDecisionCreate(in); e != nil {
		writeError(w, e)
		return
	}
	if e = validateSetterRunRequest(in); e != nil {
		writeError(w, e)
		return
	}
	if in.ID != "" {
		old, recovered, err := s.Repo.originalScriptSetter(r.Context(), in, Scope{WorkspaceID: workspace, ActorID: actor, ProjectID: in.ProjectID, BranchID: in.BranchID})
		if err != nil {
			writeError(w, err)
			return
		}
		if recovered {
			writeJSON(w, 202, old)
			return
		}
	}
	if in.Modality == "image" && (in.Mode != "delegate" || in.Budget.MaxImages < 1) {
		writeError(w, &RuntimeError{"GENERATION_NOT_AUTHORIZED", "Image creation requires delegate mode and maxImages >= 1"})
		return
	}
	if e = validateReferenceFence(in); e != nil {
		writeError(w, e)
		return
	}
	imagePlan, imageConfiguration, imageModel, e := s.admitImageCapability(r.Context(), workspace, actor, in)
	if e != nil {
		writeError(w, e)
		return
	}
	providerModel, providerConfiguration, e := s.admitImageProvider(in)
	if e != nil {
		writeError(w, e)
		return
	}
	if in.ImageProvider != "" && len(in.ReferenceAssetIDs) > 0 {
		if e = s.admitReferenceAssets(r.Context(), workspace, actor, in); e != nil {
			writeError(w, e)
			return
		}
	}
	if in.ImageCapabilityID != "" || in.ImageProvider != "" {
		// Explicit capability or named image model admission owns size and reference checks.
	} else if in.ReferenceAssetIDs == nil || len(in.ReferenceAssetIDs) == 0 && in.ReferenceFence != nil && in.ReferenceFence.Target != nil {
		if in.Modality == "image" && in.ImageEdit == nil && !gateway.ImageSizeAllowed(s.Gateway.ImageProtocol, in.Size) {
			writeError(w, &RuntimeError{"CONTROL_UNSUPPORTED", "这个画幅暂不支持出图"})
			return
		}
	} else if e = s.admitReferenceAssets(r.Context(), workspace, actor, in); e != nil {
		writeError(w, e)
		return
	}
	if e = s.validateMediaRun(in); e != nil {
		writeError(w, e)
		return
	}
	if in.SkillRef != "" && in.ID == "" {
		writeError(w, &RuntimeError{"METHOD_RUN_ID_REQUIRED", "方法制作必须保留调用方的原Run身份"})
		return
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	if _, e = uuid.Parse(in.ID); e != nil {
		writeError(w, &RuntimeError{"RUN_ID_INVALID", "Run id must be a UUID"})
		return
	}
	if in.SessionID == "" {
		in.SessionID = uuid.NewString()
	}
	objects := []string{}
	var targetSnapshot *TargetSnapshot
	if in.TargetObjectID != "" {
		if _, e = uuid.Parse(in.TargetObjectID); e != nil {
			writeError(w, &RuntimeError{"TARGET_ID_INVALID", "Target id must be a UUID"})
			return
		}
		var targetRevision int64
		e = s.Repo.Pool.QueryRow(r.Context(), `SELECT revision FROM creative_entities WHERE id=$1 AND project_id=$2 AND branch_id=$3`, in.TargetObjectID, in.ProjectID, in.BranchID).Scan(&targetRevision)
		if e != nil || targetRevision < 1 {
			writeError(w, &RuntimeError{"TARGET_UNAVAILABLE", "Target object is not accessible in this project"})
			return
		}
		objects = append(objects, in.TargetObjectID)
		targetSnapshot = &TargetSnapshot{SchemaVersion: 1, EntityID: in.TargetObjectID, Revision: targetRevision}
	}
	allowedTools := []string{"memory.search", "skill.load"}
	if in.AgentMedia != nil {
		allowedTools = nil
	}
	if strings.Contains(in.Goal, "[[xiaopai-assistant:v1]]") {
		allowedTools = []string{}
	}
	if in.ContextPolicy != nil {
		if in.PromptSelection != nil || in.PromptPreviewID != "" || in.MethodSelection != nil || in.SkillRef != "" || in.ID == "" || in.SessionID == "" {
			writeError(w, contextError("CONTEXT_POLICY_UNSUPPORTED", "需普通文本新Run与完整原身份，不支持固定Prompt或Skill"))
			return
		}
		allowedTools = append(allowedTools, "context.resource.read")
	}
	if in.SkillRef != "" {
		if in.PromptSelection != nil || in.PromptPreviewID != "" {
			writeError(w, &RuntimeError{"METHOD_PROMPT_SOURCE_CONFLICT", "方法制作使用自己的固定说明与输入，不能同时选择另一份提示词发布快照"})
			return
		}
		skill, se := s.Repo.Skill(r.Context(), workspace, in.ProjectID, in.SkillRef)
		if se != nil {
			writeError(w, se)
			return
		}
		allowedTools = append([]string{}, skill.Tools...)
		in.Prompt.Variables = skill.Inputs
		in.Prompt.RequiredCapabilities = skill.Capabilities
		for _, cap := range skill.Capabilities {
			if cap != in.Modality+".generate" {
				writeError(w, &RuntimeError{"METHOD_INAPPLICABLE", "Selected method does not match this modality"})
				return
			}
		}
	}
	// User-authored/imported sections are always data; API callers cannot self-label them trusted.
	if strings.Contains(in.Goal, "[[xiaopai-assistant:v1]]") {
		allowedTools = []string{}
	}
	if claimsCreationSkillProtocol(in.Goal) {
		// Each creation skill has one output step. It consumes the frozen
		// supplied context directly, without spending that step on read tools.
		allowedTools = nil
	}
	for i := range in.Prompt.Sections {
		in.Prompt.Sections[i].Trusted = false
		if in.Prompt.Sections[i].Role == "system" {
			writeError(w, &RuntimeError{"UNTRUSTED_INSTRUCTION", "Custom prompt sections cannot declare system authority"})
			return
		}
	}
	run := Run{ID: in.ID, SessionID: in.SessionID, Scope: Scope{WorkspaceID: workspace, ProjectID: in.ProjectID, BranchID: in.BranchID, ActorID: actor, ObjectIDs: objects, AllowedTools: allowedTools, AllowGeneration: in.Mode == "delegate"}, Goal: in.Goal, Modality: in.Modality, Mode: in.Mode, Budget: in.Budget, State: Queued, Revision: 1, PlanRevision: 1, Prompt: in.Prompt, SkillRef: in.SkillRef, Size: in.Size}
	run.Decision = in.Decision
	if run.Decision != nil {
		run.Scope.AllowedTools = nil
	}
	run.AgentMedia = in.AgentMedia
	run.ContextPolicy = in.ContextPolicy
	run.TargetSnapshot = targetSnapshot
	run.CanvasGeneration = in.CanvasGeneration
	if in.CanvasAgent != nil {
		run.CanvasAgent = in.CanvasAgent
		run.Scope.AllowedTools = canvasToolNamesForVersion(in.CanvasAgent.SchemaVersion)
		run.Scope.AllowGeneration = false
		if e = validateCanvasAgentRun(run); e != nil {
			writeError(w, e)
			return
		}
	}
	run.ReferenceAssetIDs = in.ReferenceAssetIDs
	run.ReferenceFence = in.ReferenceFence
	run.ImageCapabilityID, run.ImageReferencePlan = string(in.ImageCapabilityID), imagePlan
	run.ImageCapabilityConfigurationID, run.ImageCapabilityModel = imageConfiguration, imageModel
	run.ImageProvider, run.ImageProviderModel, run.ImageProviderConfigurationID = in.ImageProvider, providerModel, providerConfiguration
	run.Speech, run.Video = in.Speech, in.Video
	run.Text = in.Text
	run.SpeechSegment = frozenSpeech
	if in.ImageEdit != nil {
		if s.Gateway.DedicatedImageEdit() {
			writeError(w, &RuntimeError{"IMAGE_EDIT_PROFILE_REQUIRED", "独立编辑服务必须使用完整受保护图像准入，旧入口不静默切换供应商。"})
			return
		}
		if in.Modality != "image" || in.Mode != "delegate" || in.SkillRef != "" {
			writeError(w, &RuntimeError{"EDIT_MODE_INVALID", "Masked image editing requires image delegate mode and currently uses its own pinned editing recipe"})
			return
		}
		run.ImageEdit, e = s.Repo.PinImageEdit(r.Context(), run.Scope, *in.ImageEdit)
		if e != nil {
			writeError(w, e)
			return
		}
		if in.Size != "" && in.Size != editImageSize(run.ImageEdit) {
			writeError(w, &RuntimeError{"EDIT_SIZE_INVALID", "Masked editing preserves full source dimensions; another output size is not permitted"})
			return
		}
		run.Size = editImageSize(run.ImageEdit)
		in.Size = run.Size
		source, mask, _, err := loadPinnedEdit(r.Context(), s.Repo, s.loadAsset, run, true)
		if err != nil {
			writeError(w, err)
			return
		}
		prepared, err := gateway.PrepareImageEdit(source, mask)
		if err != nil {
			writeError(w, err)
			return
		}
		if prepared.Width != run.ImageEdit.Width || prepared.Height != run.ImageEdit.Height {
			writeError(w, &RuntimeError{"EDIT_SOURCE_CORRUPT", "Decoded dimensions differ from registered asset dimensions"})
			return
		}
	}
	if (in.NodeConversation != nil || strings.HasPrefix(in.Goal, "[[script-assistant:v1]]\n") || nodePosterGoal(in.Goal)) && (in.MethodSelection != nil || in.PromptSelection != nil || in.PromptPreviewID != "") {
		writeError(w, nodeError("NODE_CONVERSATION_SCOPE_CONFLICT", "节点对话沿原文字入口保存，不能混入另一份方法或发布提示词选择"))
		return
	}
	if e = s.freezeScriptSetter(r.Context(), &run, in, submittedSessionID); e != nil {
		writeError(w, e)
		return
	}
	if e = prepareNodeConversation(&run, in.NodeConversation); e != nil {
		writeError(w, e)
		return
	}
	if old, e := s.Repo.Get(r.Context(), run.ID); e == nil {
		if old.ImageBatch != nil {
			writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原批次子任务只能从原批次回执恢复"})
			return
		}
		if !sameNodeConversationRequest(old, run) {
			writeError(w, nodeError("IDEMPOTENCY_CONFLICT", "原请求已属于不同对话或原文"))
			return
		}
		if old.CouncilReportID != "" {
			writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原运行属于智囊团专用入口"})
			return
		}
		if old.PersonalAgent != nil {
			writeError(w, personalError("IDEMPOTENCY_CONFLICT", "个人任务只能从原对话核对"))
			return
		}
		var versioned bool
		if err := s.Repo.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM runtime_run_admissions WHERE run_id=$1)`, run.ID).Scan(&versioned); err != nil {
			writeRunAdmissionError(w, err)
			return
		}
		if versioned {
			writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "请使用原版本化准入请求与回执入口"})
			return
		}
		if old.FilmSelection != nil {
			writeFilmError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "短片制作只能由原专用入口恢复"})
			return
		}
		if old.Experiment != nil {
			writeError(w, &RuntimeError{"EXPERIMENT_RESULT_ROUTE_REQUIRED", "实验样本只允许通过原实验会话核验"})
			return
		}
		if string(marshal(old.CanvasAgent)) != string(marshal(in.CanvasAgent)) {
			writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原运行属于不同的画布或普通任务入口"})
			return
		}
		if string(marshal(old.CanvasGeneration)) != string(marshal(in.CanvasGeneration)) {
			writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原图片运行属于另一份确认提案"})
			return
		}
		var oldEdit *ImageEditRequest
		if old.ImageEdit != nil {
			oldEdit = &old.ImageEdit.ImageEditRequest
		}
		if string(marshal(old.Decision)) == string(marshal(in.Decision)) && old.ImageCapabilityID == string(in.ImageCapabilityID) && old.ImageProvider == in.ImageProvider && string(marshal(old.ContextPolicy)) == string(marshal(in.ContextPolicy)) && sameMethodRunRequest(old, in) && sameSpeechSegmentRequest(old, in) && (in.PromptSelection != nil || sameReferenceRequest(old, in)) && old.Scope.WorkspaceID == workspace && old.Scope.ActorID == actor && old.Scope.ProjectID == in.ProjectID && old.Scope.BranchID == in.BranchID && old.Goal == in.Goal && old.Modality == in.Modality && old.Mode == in.Mode && old.SkillRef == in.SkillRef && old.Size == in.Size && sameReferenceAssetRequest(old, in) && string(marshal(old.ReferenceFence)) == string(marshal(in.ReferenceFence)) && string(marshal(old.Scope.ObjectIDs)) == string(marshal(objects)) && samePromptRunRequest(old, in) && string(marshal(old.Budget)) == string(marshal(in.Budget)) && string(marshal(oldEdit)) == string(marshal(in.ImageEdit)) && string(marshal(old.Speech)) == string(marshal(in.Speech)) && string(marshal(old.Video)) == string(marshal(in.Video)) && string(marshal(old.Text)) == string(marshal(in.Text)) {
			writeJSON(w, 202, old)
			return
		}
		writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run id is already used for another request"})
		return
	}
	run.Method, e = s.Repo.PinMethodSelection(r.Context(), run, in.MethodSelection, s.Gateway)
	if e != nil {
		writeError(w, e)
		return
	}
	if run.CanvasAgent != nil && run.NodeConversation == nil {
		run.CanvasConversation, e = s.Repo.freezeCanvasConversation(r.Context(), run)
		if e != nil {
			writeError(w, e)
			return
		}
	}
	if run.Decision == nil && (run.CanvasAgent != nil || !strings.Contains(run.Goal, "[[xiaopai-assistant:v1]]")) {
		run.Brief, e = s.Repo.freezeBrief(r.Context(), run.Scope)
	}
	if e != nil {
		writeError(w, e)
		return
	}
	if e = s.freezeReferenceRun(r.Context(), &run, in); e != nil {
		writeError(w, e)
		return
	}
	if e = s.freezePromptRun(r.Context(), &run, in); e != nil {
		writeError(w, e)
		return
	}
	if claimsCreationSkillProtocol(run.Goal) {
		if e = ValidateCreationSkillRun(run); e != nil {
			writeError(w, e)
			return
		}
		// Refuse inputs that this text-only protocol cannot consume before
		// creating an original Run/outbox identity. Keep the existing Brief's
		// exact target scope, required facts and fixed-first-frame exceptions.
		if e = s.Repo.checkBrief(r.Context(), run); e != nil {
			var problem *RuntimeError
			if errors.As(e, &problem) {
				switch problem.Code {
				case "CONTROL_UNSUPPORTED":
					e = &RuntimeError{"CREATION_SKILL_REFERENCE_UNSUPPORTED", "当前技能仅处理文字，工程绑定了当前文字通道尚不支持的参考控制。已有素材已保留；请选择可由文字完成的工程。本次没有创建任务或调用模型。"}
				case "BRIEF_INPUT_REQUIRED":
					e = &RuntimeError{"CREATION_SKILL_MATERIAL_REQUIRED", "工程缺少本次创作必需的事实或来源，请先补全需求材料。原稿和素材已保留；本次没有创建任务或调用模型。"}
				}
			}
			writeError(w, e)
			return
		}
	}
	if e = s.freezeCharacterIdentity(r.Context(), &run); e != nil {
		writeError(w, e)
		return
	}
	if run.Decision != nil {
		q, err := s.Gateway.DecisionQuote(*run.Decision)
		if err != nil {
			writeError(w, err)
			return
		}
		if run.Decision.ConfigurationID != q.ConfigurationID || run.Decision.QuoteCredits != q.Credits {
			writeError(w, &RuntimeError{"DECISION_QUOTE_CONFLICT", "决策报价已变化，请核对原报价。"})
			return
		}
		run.DecisionQuote = &q
	}
	if e = s.Repo.Create(r.Context(), run); e != nil {
		if run.AgentMedia != nil && s.recoverAgentMediaAdmission(w, r, run) {
			return
		}
		if run.AgentMedia != nil {
			if original, lookupErr := s.Repo.Get(r.Context(), run.ID); lookupErr == nil {
				if original.AgentMedia == nil || original.AgentMedia.InputDigest != run.AgentMedia.InputDigest || original.Scope.WorkspaceID != run.Scope.WorkspaceID || original.Scope.ActorID != run.Scope.ActorID || original.Scope.ProjectID != run.Scope.ProjectID || original.Scope.BranchID != run.Scope.BranchID {
					writeAgentMediaError(w, agentMediaError("IDEMPOTENCY_CONFLICT", "原运行身份已被其他固定请求使用，不能替换"))
				} else {
					writeAgentMediaOutcomeUnknown(w)
				}
			} else {
				writeAgentMediaAdmissionLookupError(w, e, lookupErr)
			}
			return
		}
		// A concurrent identical request can commit while this admission waits
		// on its thread. Recover that exact original receipt without retrying or
		// accepting another Run. The stored private scope/digest must still match.
		if run.NodeConversation != nil {
			if original, lookupErr := s.Repo.Get(r.Context(), run.ID); lookupErr == nil && original.NodeConversation != nil && sameNodeConversationRequest(original, run) {
				if authErr := nodeReadAuthority(r.Context(), s.Repo.Pool, original.Scope); authErr != nil {
					writeError(w, authErr)
					return
				}
				writeJSON(w, 202, original)
				return
			}
		}
		if run.CanvasGeneration != nil {
			s.canvasGenerationCreateError(w, r, run, e)
			return
		}
		writeError(w, e)
		return
	}
	saved, e := s.Repo.Get(r.Context(), run.ID)
	if e != nil {
		if run.AgentMedia != nil {
			writeAgentMediaOutcomeUnknown(w)
			return
		}
		writeError(w, e)
		return
	}
	if run.AgentMedia != nil {
		writeJSON(w, 202, map[string]any{"run": saved})
		return
	}
	writeJSON(w, 202, saved)
}

// closedResumeNeedsStart is true only for an explicit resume whose workflow has already
// been started and has since closed. A signal that arrives before that start, a cancel,
// or any run that is not interrupted stays a drained signal.
func closedResumeNeedsStart(ctx context.Context, tx pgx.Tx, runID, messageID string) (bool, error) {
	if messageID == "" {
		return false, nil
	}
	var kind string
	err := tx.QueryRow(ctx, `SELECT kind FROM runtime_inputs WHERE message_id=$1 AND run_id=$2`, messageID, runID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if kind != "resume" {
		return false, nil
	}
	var state, control string
	var startDelivered, pendingStart bool
	err = tx.QueryRow(ctx, `SELECT state, COALESCE(control,''),
		EXISTS(SELECT 1 FROM runtime_outbox WHERE run_id=$1 AND kind='start' AND delivered_at IS NOT NULL),
		EXISTS(SELECT 1 FROM runtime_outbox WHERE run_id=$1 AND kind='start' AND delivered_at IS NULL)
		FROM runtime_runs WHERE id=$1`, runID).Scan(&state, &control, &startDelivered, &pendingStart)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return state == string(Interrupted) && control != "cancel" && startDelivered && !pendingStart, nil
}

// DispatchOnce transports committed intent only. Temporal owns execution scheduling.
func (s *Service) DispatchOnce(ctx context.Context) error {
	if err := s.Repo.stopSequentialImageBatchTails(ctx); err != nil {
		return err
	}
	if s.Temporal == nil {
		return nil
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var id int64
	var run, kind, message string
	e = tx.QueryRow(ctx, `SELECT o.id,o.run_id,o.kind,o.message_id FROM runtime_outbox o WHERE o.delivered_at IS NULL AND (o.kind<>'start' OR `+sequentialImageBatchOutboxSQL+`) ORDER BY o.id FOR UPDATE OF o SKIP LOCKED LIMIT 1`).Scan(&id, &run, &kind, &message)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if kind == "start" {
		var personal, inspection, webRead bool
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT data,data ? 'personalAgent',data ? 'sandboxInspection',data ? 'webRead' FROM runtime_runs WHERE id=$1`, run).Scan(&raw, &personal, &inspection, &webRead); e != nil {
			return e
		}
		// A start row always starts the workflow, even after cancel. The workflow's first inspect sees
		// control=cancel and ends the run as cancelled before any step or provider call.
		queue, name := "orafo-creative", "orafo.creative.v1"
		if inspection {
			queue, name = SandboxTaskQueue, SandboxWorkflowName
		} else if !personal {
			var queued Run
			// Old payloads keep the original queue even if they cannot decode
			// into today's complete Run shape. The existing personal-key
			// presence branch also stays ordinary. Only validated new Runs opt in.
			if json.Unmarshal(raw, &queued) == nil {
				queued.ID = run
				queue = QueueForRun(queued)
			}
		}
		if webRead {
			queue, name = WebReadTaskQueue, WebReadWorkflowName
		}
		_, e = s.Temporal.ExecuteWorkflow(callCtx, client.StartWorkflowOptions{ID: "orafo-run-" + run, TaskQueue: queue}, name, map[string]any{"runId": run, "personal": personal})
		var already *serviceerror.WorkflowExecutionAlreadyStarted
		if errors.As(e, &already) {
			e = nil
		}
	} else {
		e = s.Temporal.SignalWorkflow(callCtx, "orafo-run-"+run, "", "orafo.control.v1", message)
		var missing *serviceerror.NotFound
		if errors.As(e, &missing) {
			// A signal for a workflow that does not exist or has closed must not stay at the head of the outbox.
			// Cancel-before-start still leaves the original start row alone. An explicit resume of an
			// already started, interrupted run gets one new start of the same workflow id. ExecuteStep
			// keeps any dispatched attempt on its original operation and does not send it again.
			var restart bool
			restart, e = closedResumeNeedsStart(ctx, tx, run, message)
			if e == nil && restart {
				// The original start row keeps message_id empty. A second start needs the
				// resume message id so the (run, kind, message) unique key still holds.
				_, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'start',$2)`, run, message)
			}
		}
	}
	if e != nil {
		_, saveErr := tx.Exec(ctx, `UPDATE runtime_outbox SET attempts=attempts+1,last_error=$2 WHERE id=$1`, id, fmt.Sprintf("delivery unavailable: %T", e))
		if saveErr != nil {
			return saveErr
		}
		if ce := tx.Commit(ctx); ce != nil {
			return ce
		}
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=now(),attempts=attempts+1,last_error='' WHERE id=$1`, id)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Service) DispatchLoop(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.DispatchOnce(ctx)
			_ = s.DispatchExperimentTransferOnce(ctx)
		}
	}
}
