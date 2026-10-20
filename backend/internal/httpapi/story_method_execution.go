package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"strings"
)

type StoryMethodGroupCheckRequestV1 struct {
	Action     harness.StoryMethodGroupActionV1 `json:"action"`
	NoSubjects bool                             `json:"noSubjects"`
}

func storyMethodHTTPError(w http.ResponseWriter, r *http.Request, e error) {
	var de *domain.Error
	if errors.As(e, &de) {
		fail(w, r, e)
		return
	}
	if errors.Is(e, pgx.ErrNoRows) {
		fail(w, r, domain.E("not_found", "当前范围中没有可读取的原方法记录"))
		return
	}
	// Gateway preflight errors are typed local validation results, not failures
	// to read a stored method. Preserve their code and outcome certainty. This
	// response never grants permission to retry an external operation.
	var ge *gateway.Error
	if errors.As(e, &ge) {
		status := 503
		if ge.Certainty == "not_dispatched" {
			switch ge.Code {
			case "IMAGE_PROMPT_TOO_LONG", "INVALID_TOKEN_LIMIT", "CONTROL_UNSUPPORTED", "CAPABILITY_UNSUPPORTED", "IMAGE_EDIT_INPUT_INVALID", "IMAGE_REFERENCE_INPUT_INVALID", "IMAGE_REFERENCE_ORIENTATION_UNSUPPORTED", "IMAGE_REFERENCE_SIZE_UNSUPPORTED", "IMAGE_REFERENCE_PROMPT_INVALID":
				status = 400
			}
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, status, domain.Row{"code": ge.Code, "message": ge.Message, "certainty": ge.Certainty, "retryable": false})
		return
	}
	var re *harness.RuntimeError
	if errors.As(e, &re) {
		status := 409
		if strings.Contains(re.Code, "INVALID") {
			status = 400
		}
		if re.Code == "AUTH_REVOKED" || re.Code == "FORBIDDEN" {
			status = 403
		}
		if re.Code == "UNAUTHORIZED" {
			status = 401
		}
		if strings.Contains(re.Code, "UNAVAILABLE") || strings.Contains(re.Code, "UNVERIFIABLE") {
			status = 503
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, status, domain.Row{"code": re.Code, "message": re.Message, "retryable": false})
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, 503, domain.Row{"code": "STORY_METHOD_UNAVAILABLE", "message": "原方法记录暂不可核验，请保留原身份，稍后只查询。", "retryable": true})
}
func (s *Server) storyMethodHTTPResponse(w http.ResponseWriter, r *http.Request, v any, e error) {
	if a := s.textRevisionFreshReply(r); a != nil {
		storyMethodHTTPError(w, r, a)
		return
	}
	if e != nil {
		storyMethodHTTPError(w, r, e)
		return
	}
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > 8<<20 {
		storyMethodHTTPError(w, r, errors.New("bounded response unavailable"))
		return
	}
	status := 200
	var state struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal(raw, &state)
	if state.State == "rejected" && r.Method != http.MethodGet {
		status = 409
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}
func storyMethodPOST[T any](s *Server, r chi.Router, path string, branch func(T) string, call func(context.Context, data.Principal, harness.Scope, T) (any, error)) {
	r.Post("/projects/{projectID}/story-method/"+path, func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		var in T
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: branch(in)}
		if !domain.ValidProjectRecipeID(sc.BranchID) {
			fail(w, r, domain.E("invalid_argument", "请选择明确方案"))
			return
		}
		v, e := call(s.storyOutlineContext(r.Context()), p, sc, in)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
}
func (s *Server) registerStoryMethodExecution(r chi.Router) {
	s.storyMethodImportRoutes(r)
	s.registerStoryMethodHistory(r)
	s.registerStoryMethodReopen(r)
	storyMethodPOST(s, r, "preview", func(in harness.StoryMethodInvocationRequestV1) string { return in.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.StoryMethodInvocationRequestV1) (any, error) {
		return s.DomainMethods.Repo.PreviewStoryMethodInvocation(ctx, sc, in, s.DomainMethods.Gateway)
	})
	storyMethodPOST(s, r, "invocations", func(in harness.CreateStoryMethodInvocationV1) string { return in.Request.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.CreateStoryMethodInvocationV1) (any, error) {
		return s.DomainMethods.Repo.CreateStoryMethodInvocation(ctx, sc, in, s.DomainMethods.Gateway)
	})
	storyMethodPOST(s, r, "idea-preview", func(in harness.StoryMethodIdeaRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.StoryMethodIdeaRequestV1) (any, error) {
		return s.DomainMethods.PreviewStoryMethodIdea(ctx, sc, in)
	})
	storyMethodPOST(s, r, "ideas", func(in harness.CreateStoryMethodIdeaV1) string { return in.Request.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.CreateStoryMethodIdeaV1) (any, error) {
		return s.DomainMethods.CreateStoryMethodIdea(ctx, sc, in)
	})
	storyMethodPOST(s, r, "media-preview", func(in harness.StoryMethodMediaRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.StoryMethodMediaRequestV1) (any, error) {
		return s.DomainMethods.PreviewStoryMethodMedia(ctx, sc, in)
	})
	storyMethodPOST(s, r, "media", func(in harness.CreateStoryMethodMediaV1) string { return in.Request.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.CreateStoryMethodMediaV1) (any, error) {
		return s.DomainMethods.CreateStoryMethodMedia(ctx, sc, in)
	})
	storyMethodPOST(s, r, "sound-preview", func(in harness.StoryMethodSoundRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.StoryMethodSoundRequestV1) (any, error) {
		return s.DomainMethods.PreviewStoryMethodSound(ctx, sc, in)
	})
	storyMethodPOST(s, r, "sounds", func(in harness.CreateStoryMethodSoundV1) string { return in.Request.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.CreateStoryMethodSoundV1) (any, error) {
		return s.DomainMethods.CreateStoryMethodSound(ctx, sc, in)
	})
	storyMethodPOST(s, r, "step-preview", func(in domain.StoryMethodStepRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.StoryMethodStepRequestV1) (any, error) {
		return s.Store.PreviewStoryMethodStep(ctx, p, sc.ProjectID, in)
	})
	storyMethodPOST(s, r, "steps", func(in domain.StoryMethodExecuteStepV1) string { return in.Plan.Request.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.StoryMethodExecuteStepV1) (any, error) {
		return s.Store.ExecuteStoryMethodStep(ctx, p, sc.ProjectID, in)
	})
	storyMethodPOST(s, r, "structure-check", func(in domain.StoryMethodActionIdentityV1) string { return in.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.StoryMethodActionIdentityV1) (any, error) {
		return s.Store.CheckStoryMethodStructure(ctx, p, sc.ProjectID, in)
	})
	storyMethodPOST(s, r, "structure-accept", func(in domain.StoryMethodStageReviewV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.StoryMethodStageReviewV1) (any, error) {
		return s.Store.AcceptStoryMethodStructure(ctx, p, sc.ProjectID, in)
	})
	storyMethodPOST(s, r, "candidate-check", func(in harness.StoryMethodCandidateRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.StoryMethodCandidateRequestV1) (any, error) {
		return s.DomainMethods.CheckStoryMethodCandidate(ctx, sc, in)
	})
	storyMethodPOST(s, r, "candidate-accept", func(in harness.AcceptStoryMethodCandidateV1) string { return in.Request.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.AcceptStoryMethodCandidateV1) (any, error) {
		return s.DomainMethods.AcceptStoryMethodCandidate(ctx, sc, in)
	})
	storyMethodPOST(s, r, "group-check", func(in StoryMethodGroupCheckRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in StoryMethodGroupCheckRequestV1) (any, error) {
		return s.DomainMethods.CheckStoryMethodGroup(ctx, sc, in.Action, in.NoSubjects)
	})
	storyMethodPOST(s, r, "groups", func(in harness.StoryMethodGroupRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.StoryMethodGroupRequestV1) (any, error) {
		return s.DomainMethods.ApplyStoryMethodGroup(ctx, sc, in)
	})
	storyMethodPOST(s, r, "controls", func(in harness.StoryMethodControlV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.StoryMethodControlV1) (any, error) {
		return s.DomainMethods.ControlStoryMethodItem(ctx, sc, in)
	})
	storyMethodPOST(s, r, "sample-reuse", func(in domain.StoryMethodReuseRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in domain.StoryMethodReuseRequestV1) (any, error) {
		return s.DomainMethods.ReuseStoryMethodSample(ctx, sc, in)
	})
	storyMethodPOST(s, r, "package-check", func(in harness.StoryMethodPackageRequestV1) string { return in.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.StoryMethodPackageRequestV1) (any, error) {
		return s.DomainMethods.CheckStoryMethodPackage(ctx, sc, in)
	})
	storyMethodPOST(s, r, "package-accept", func(in harness.AcceptStoryMethodPackageV1) string { return in.Request.Action.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, in harness.AcceptStoryMethodPackageV1) (any, error) {
		return s.DomainMethods.AcceptStoryMethodPackage(ctx, sc, in)
	})
	r.Get("/projects/{projectID}/story-method/admissions/{invocationID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodAdmission(ctx, sc, parent)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodInvocation(ctx, sc, parent)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/ideas/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodIdeaReceipt(ctx, sc, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/media/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodMediaReceipt(ctx, sc, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/sounds/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodSoundReceipt(ctx, sc, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/candidates/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodCandidateReceipt(ctx, sc, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/groups/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodGroupReceipt(ctx, sc, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/controls/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodControlReceipt(ctx, sc, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/reuse/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodReuseReceipt(ctx, sc, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/package/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.DomainMethods.Repo.StoryMethodPackageReceipt(ctx, sc, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/steps/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.Store.StoryMethodStepReceipt(ctx, p, sc.ProjectID, sc.BranchID, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
	r.Get("/projects/{projectID}/story-method/invocations/{invocationID}/structure/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			storyMethodHTTPError(w, r, errors.New("domain method runtime unavailable"))
			return
		}
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
		parent, message := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
		_ = message
		ctx := s.storyOutlineContext(r.Context())
		v, e := s.Store.StoryMethodStageReviewReceipt(ctx, p, sc.ProjectID, sc.BranchID, parent, message)
		s.storyMethodHTTPResponse(w, r, v, e)
	})
}
