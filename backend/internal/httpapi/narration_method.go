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
	"orafo/internal/harness"
	"orafo/internal/media"
	"strings"
)

type NarrationPreparedPackageResponseV1 struct {
	Plan          domain.NarrationPackagePlanV1 `json:"plan"`
	ArchiveSHA256 string                        `json:"archiveSHA256"`
	ArchiveSize   int64                         `json:"archiveSize"`
}

func narrationHTTPError(w http.ResponseWriter, r *http.Request, e error) {
	w.Header().Set("Cache-Control", "private, no-store")
	var de *domain.Error
	if errors.As(e, &de) {
		fail(w, r, e)
		return
	}
	if errors.Is(e, pgx.ErrNoRows) {
		fail(w, r, domain.E("not_found", "当前范围中没有可读取的原旁白记录"))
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
		respond(w, status, domain.Row{"code": re.Code, "message": re.Message, "retryable": false})
		return
	}
	respond(w, 503, domain.Row{"code": "NARRATION_METHOD_UNAVAILABLE", "message": "原旁白记录暂不可核验，请保留原记录，稍后核对。", "retryable": true})
}
func (s *Server) narrationResponse(w http.ResponseWriter, r *http.Request, v any, e error) {
	if x := s.textRevisionFreshReply(r); x != nil {
		narrationHTTPError(w, r, x)
		return
	}
	if e != nil {
		narrationHTTPError(w, r, e)
		return
	}
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > 8<<20 {
		narrationHTTPError(w, r, errors.New("bounded response unavailable"))
		return
	}
	var state struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal(raw, &state)
	status := 200
	if state.State == "rejected" && r.Method != "GET" {
		status = 409
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}
func (s *Server) narrationContext(ctx context.Context) context.Context {
	ctx = s.storyOutlineContext(ctx)
	if s.Assets != nil {
		ctx = data.WithNarrationMethodAudioVerifier(ctx, media.NarrationSourceVerifier(s.Assets))
		ctx = data.WithNarrationMixFileVerifier(ctx, s.Assets.VerifyNarrationMixFile)
	}
	return ctx
}
func narrationPOST[T any](s *Server, r chi.Router, path string, branch func(T) string, call func(context.Context, data.Principal, harness.Scope, T) (any, error)) {
	r.Post("/projects/{projectID}/narration-method/"+path, func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			narrationHTTPError(w, r, errors.New("method runtime unavailable"))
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
		v, e := call(s.narrationContext(r.Context()), p, sc, in)
		s.narrationResponse(w, r, v, e)
	})
}
func (s *Server) prepareNarrationStepContext(ctx context.Context, p data.Principal, project string, in domain.NarrationStepRequestV1) (context.Context, error) {
	if in.Operation.Kind != "package-publish" {
		return ctx, nil
	}
	if s.Assets == nil {
		return ctx, domain.E("narration_package_unavailable", "固定包存储尚不可用")
	}
	// An already confirmed legacy package plan keeps its original eleven files.
	// Only its exact server-recomputed digest selects this compatibility branch;
	// ordinary package-preview always offers the new editable source package.
	legacy, e := s.Store.PrepareNarrationPackagePlanForStep(ctx, p, project, in)
	if e != nil {
		return ctx, e
	}
	var prepared data.NarrationPreparedPackageV1
	if in.Operation.Package != nil && in.Operation.Package.PlanDigest == legacy.Digest {
		prepared, e = s.Assets.PrepareNarrationPackage(ctx, p, legacy)
	} else {
		prepared, e = s.prepareNarrationEditableStepPackage(ctx, p, project, in)
	}
	if e != nil {
		return ctx, e
	}
	return data.WithNarrationPreparedPackage(ctx, prepared, s.Assets.VerifyNarrationPackageArchive), nil
}
func (s *Server) registerNarrationMethod(r chi.Router) {
	s.registerNarrationMethodHistory(r)
	narrationPOST(s, r, "controls", func(v harness.NarrationControlV1) string { return v.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.NarrationControlV1) (any, error) {
		return s.DomainMethods.ControlNarrationMethod(ctx, sc, v)
	})
	narrationPOST(s, r, "preview", func(v harness.NarrationMethodInvocationRequestV1) string { return v.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.NarrationMethodInvocationRequestV1) (any, error) {
		return s.DomainMethods.Repo.PreviewNarrationMethodInvocation(ctx, sc, v, s.DomainMethods.Gateway)
	})
	narrationPOST(s, r, "invocations", func(v harness.CreateNarrationMethodInvocationV1) string { return v.Request.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.CreateNarrationMethodInvocationV1) (any, error) {
		return s.DomainMethods.Repo.CreateNarrationMethodInvocation(ctx, sc, v, s.DomainMethods.Gateway)
	})
	narrationPOST(s, r, "text", func(v harness.NarrationTextActionV1) string { return v.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.NarrationTextActionV1) (any, error) {
		return s.DomainMethods.Repo.ApplyNarrationText(ctx, sc, v)
	})
	narrationPOST(s, r, "sound-preview", func(v harness.NarrationSoundRequestV1) string { return v.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.NarrationSoundRequestV1) (any, error) {
		return s.DomainMethods.PreviewNarrationSound(ctx, sc, v)
	})
	narrationPOST(s, r, "sounds", func(v harness.CreateNarrationSoundV1) string { return v.Request.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.CreateNarrationSoundV1) (any, error) {
		return s.DomainMethods.CreateNarrationSound(ctx, sc, v)
	})
	narrationPOST(s, r, "step-preview", func(v domain.NarrationStepRequestV1) string { return v.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v domain.NarrationStepRequestV1) (any, error) {
		ctx, e := s.prepareNarrationStepContext(ctx, p, sc.ProjectID, v)
		if e != nil {
			return nil, e
		}
		return s.Store.PreviewNarrationMethodStep(ctx, p, sc.ProjectID, v)
	})
	narrationPOST(s, r, "steps", func(v domain.NarrationExecuteStepV1) string { return v.Plan.Request.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v domain.NarrationExecuteStepV1) (any, error) {
		// Terminal receipts are checked by the original executor, without
		// requiring a now changed current head or rebuilding a completed ZIP.
		x := v.Plan.Request
		old, e := s.Store.NarrationMethodStepReceipt(ctx, p, sc.ProjectID, x.BranchID, x.InvocationID, x.MessageID)
		if e != nil {
			return nil, e
		}
		if old.State == "applied" || old.State == "rejected" {
			return s.Store.ExecuteNarrationMethodStep(ctx, p, sc.ProjectID, v)
		}
		ctx, e = s.prepareNarrationStepContext(ctx, p, sc.ProjectID, x)
		if e != nil {
			return nil, e
		}
		return s.Store.ExecuteNarrationMethodStep(ctx, p, sc.ProjectID, v)
	})
	narrationPOST(s, r, "subtitles", func(v domain.NarrationSubtitleRequestV1) string { return v.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v domain.NarrationSubtitleRequestV1) (any, error) {
		return s.Store.PreviewNarrationSubtitles(ctx, p, sc.ProjectID, v.BranchID, v.InvocationID, v.ExpectedRevision, v.SourceDigest, v.Selection)
	})
	narrationPOST(s, r, "package-preview", func(v domain.NarrationPackageRequestV1) string { return v.BranchID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v domain.NarrationPackageRequestV1) (any, error) {
		prepared, e := s.prepareNarrationEditablePackage(ctx, p, sc.ProjectID, v)
		if e != nil {
			return nil, e
		}
		return NarrationPreparedPackageResponseV1{prepared.Plan, domain.String(prepared.Asset, "sha256"), int64(domain.Number(prepared.Asset, "size"))}, nil
	})
	reads := map[string]func(context.Context, data.Principal, harness.Scope, string, string) (any, error){
		"controls/{messageID}": func(ctx context.Context, p data.Principal, sc harness.Scope, parent, id string) (any, error) {
			return s.DomainMethods.Repo.NarrationControlReceipt(ctx, sc, parent, id)
		},
		"admission": func(ctx context.Context, p data.Principal, sc harness.Scope, parent, id string) (any, error) {
			return s.DomainMethods.Repo.NarrationMethodAdmission(ctx, sc, parent)
		},
		"": func(ctx context.Context, p data.Principal, sc harness.Scope, parent, id string) (any, error) {
			return s.DomainMethods.Repo.NarrationMethodInvocation(ctx, sc, parent)
		},
		"text/{messageID}": func(ctx context.Context, p data.Principal, sc harness.Scope, parent, id string) (any, error) {
			return s.DomainMethods.Repo.NarrationTextReceipt(ctx, sc, parent, id)
		},
		"sounds/{messageID}": func(ctx context.Context, p data.Principal, sc harness.Scope, parent, id string) (any, error) {
			return s.DomainMethods.Repo.NarrationSoundReceipt(ctx, sc, parent, id)
		},
		"steps/{messageID}": func(ctx context.Context, p data.Principal, sc harness.Scope, parent, id string) (any, error) {
			return s.Store.NarrationMethodStepReceipt(ctx, p, sc.ProjectID, sc.BranchID, parent, id)
		},
	}
	for suffix, call := range reads {
		path := "/projects/{projectID}/narration-method/invocations/{invocationID}"
		if suffix != "" {
			path += "/" + suffix
		}
		r.Get(path, func(w http.ResponseWriter, r *http.Request) {
			if s.DomainMethods == nil {
				narrationHTTPError(w, r, errors.New("method runtime unavailable"))
				return
			}
			q, e := renderQuery(r, false)
			if e != nil {
				fail(w, r, e)
				return
			}
			p, _ := Principal(r)
			sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: q.Get("branchId")}
			v, e := call(s.narrationContext(r.Context()), p, sc, chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
			s.narrationResponse(w, r, v, e)
		})
	}
}
