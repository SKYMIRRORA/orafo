package httpapi

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"mime"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/objectstore"
	"strings"
)

type CharacterMethodIdentityHTTPV1 struct {
	Request    domain.CharacterMethodIdentityRequestV1 `json:"request"`
	EditLeases []domain.EditLeaseProof                 `json:"editLeases,omitempty"`
}
type CharacterMethodPackagePreviewHTTPV1 struct {
	Action  domain.CharacterMethodActionV1 `json:"action"`
	Name    string                         `json:"name"`
	Version string                         `json:"version"`
}
type CharacterMethodPackageHTTPV1 struct {
	Request    domain.CharacterMethodPackageRequestV1 `json:"request"`
	EditLeases []domain.EditLeaseProof                `json:"editLeases,omitempty"`
}

func (s *Server) characterContext(r *http.Request) context.Context {
	ctx := r.Context()
	if s.Assets != nil {
		ctx = data.WithCharacterMethodImageVerifier(ctx, s.Assets.VerifyCharacterMethodImage)
		ctx = data.WithCharacterMethodArchiveVerifier(ctx, s.Assets.VerifyCharacterMethodArchive)
	}
	return ctx
}
func characterScope(r *http.Request, branch string) harness.Scope {
	p, _ := Principal(r)
	return harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: chi.URLParam(r, "projectID"), BranchID: branch, ActorID: p.UserID}
}
func characterPathAction(r *http.Request, a domain.CharacterMethodActionV1) error {
	if a.InvocationID != chi.URLParam(r, "invocationID") {
		return domain.E("invalid_argument", "请求与路径中的原方法身份不一致")
	}
	return a.Validate()
}
func characterHTTPError(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "原角色方法记录尚不可读取；请保留原请求身份核对")
	}
	var re *harness.RuntimeError
	if errors.As(e, &re) {
		code := strings.ToLower(re.Code)
		switch code {
		case "auth_revoked":
			code = "forbidden"
		case "unauthorized":
			code = "unauthenticated"
		}
		return domain.E(code, re.Message)
	}
	return e
}
func (s *Server) characterReply(w http.ResponseWriter, r *http.Request, out any, e error) {
	w.Header().Set("Cache-Control", "private, no-store")
	if auth := s.textRevisionFreshReply(r); auth != nil {
		fail(w, r, auth)
		return
	}
	p, _ := Principal(r)
	if auth := s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); auth != nil {
		fail(w, r, auth)
		return
	}
	if e != nil {
		fail(w, r, characterHTTPError(e))
		return
	}
	respond(w, http.StatusOK, out)
}
func characterPost[T any](s *Server, fn func(*http.Request, T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		p, _ := Principal(r)
		if !data.CanEdit(p) {
			fail(w, r, domain.E("forbidden", "本次角色制作操作需要编辑权限"))
			return
		}
		if e := s.textRevisionFreshReply(r); e != nil {
			fail(w, r, e)
			return
		}
		if s.DomainMethods == nil || s.DomainMethods.Repo == nil || s.Assets == nil {
			fail(w, r, domain.E("dependency_unavailable", "角色制作运行服务尚不可用"))
			return
		}
		var in T
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := fn(r, in)
		s.characterReply(w, r, out, e)
	}
}
func (s *Server) registerCharacterMethods(r chi.Router) {
	const base = "/projects/{projectID}/character-methods"
	r.Post(base+"/preview", characterPost(s, func(r *http.Request, in harness.CharacterMethodInvocationRequestV1) (any, error) {
		return s.DomainMethods.Repo.PreviewCharacterMethodInvocation(s.characterContext(r), characterScope(r, in.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Post(base+"/invocations", characterPost(s, func(r *http.Request, in harness.CreateCharacterMethodInvocationV1) (any, error) {
		return s.DomainMethods.Repo.CreateCharacterMethodInvocation(s.characterContext(r), characterScope(r, in.Request.BranchID), in, s.DomainMethods.Gateway)
	}))
	const run = base + "/invocations/{invocationID}"
	r.Get(run, func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			fail(w, r, domain.E("dependency_unavailable", "角色制作服务尚不可用"))
			return
		}
		p, _ := Principal(r)
		out, e := s.DomainMethods.Repo.CharacterMethodView(s.characterContext(r), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
		if p.TokenScope == "read" {
			out.CanAct = false
		}
		s.characterReply(w, r, out, e)
	})
	r.Get(run+"/admission", func(w http.ResponseWriter, r *http.Request) {
		if s.DomainMethods == nil {
			fail(w, r, domain.E("dependency_unavailable", "角色制作服务尚不可用"))
			return
		}
		out, e := s.DomainMethods.Repo.CharacterMethodAdmission(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
		s.characterReply(w, r, out, e)
	})
	r.Post(run+"/identity", characterPost(s, func(r *http.Request, in CharacterMethodIdentityHTTPV1) (any, error) {
		if e := characterPathAction(r, in.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.ExecuteCharacterMethodIdentity(s.characterContext(r), p, chi.URLParam(r, "projectID"), in.Request, in.EditLeases)
	}))
	r.Post(run+"/media-preview", characterPost(s, func(r *http.Request, in harness.CharacterMethodMediaRequestV1) (any, error) {
		if e := characterPathAction(r, in.Action); e != nil {
			return nil, e
		}
		return s.DomainMethods.PreviewCharacterMethodMedia(s.characterContext(r), characterScope(r, in.Action.BranchID), in)
	}))
	r.Post(run+"/media", characterPost(s, func(r *http.Request, in harness.CreateCharacterMethodMediaV1) (any, error) {
		if e := characterPathAction(r, in.Request.Action); e != nil {
			return nil, e
		}
		return s.DomainMethods.CreateCharacterMethodMedia(s.characterContext(r), characterScope(r, in.Request.Action.BranchID), in)
	}))
	r.Post(run+"/view-plan-preview", characterPost(s, func(r *http.Request, in domain.CharacterMethodActionV1) (any, error) {
		if e := characterPathAction(r, in); e != nil {
			return nil, e
		}
		return s.DomainMethods.Repo.PreviewCharacterMethodViewPlan(s.characterContext(r), characterScope(r, in.BranchID), in)
	}))
	r.Post(run+"/stage", characterPost(s, func(r *http.Request, in harness.CharacterMethodStageRequestV1) (any, error) {
		if e := characterPathAction(r, in.Action); e != nil {
			return nil, e
		}
		return s.DomainMethods.Repo.ExecuteCharacterMethodStage(s.characterContext(r), characterScope(r, in.Action.BranchID), in)
	}))
	r.Post(run+"/package-preview", characterPost(s, func(r *http.Request, in CharacterMethodPackagePreviewHTTPV1) (any, error) {
		if e := characterPathAction(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewCharacterMethodPackage(s.characterContext(r), p, chi.URLParam(r, "projectID"), in.Action, in.Name, in.Version)
	}))
	r.Post(run+"/package", characterPost(s, func(r *http.Request, in CharacterMethodPackageHTTPV1) (any, error) {
		if e := characterPathAction(r, in.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		ctx := s.characterContext(r)
		project := chi.URLParam(r, "projectID")
		a := in.Request.Action
		// Recover the original registered/prepared command before inspecting today's
		// stage; a lost successful response must not be turned into a new publication.
		prior, e := s.Store.CharacterMethodPackageReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
		if e != nil {
			return nil, e
		}
		if prior.State == "applied" || prior.State == "rejected" || prior.State == "received" {
			return s.Store.ExecuteCharacterMethodPackage(ctx, p, project, in.Request, nil, in.EditLeases)
		}
		preview, e := s.Store.PreviewCharacterMethodPackage(ctx, p, project, a, in.Request.Name, in.Request.Version)
		if e != nil {
			return nil, e
		}
		if preview.Manifest.Digest != in.Request.ExpectedManifestDigest {
			return nil, domain.E("character_method_package_changed", "清单或人工检查已变化，请核对原计划")
		}
		staged, e := s.Assets.PrepareCharacterMethodPackage(ctx, p, preview.Plan, preview.Manifest)
		if e != nil {
			return nil, e
		}
		return s.Store.ExecuteCharacterMethodPackage(ctx, p, project, in.Request, staged.Asset, in.EditLeases)
	}))
	r.Post(run+"/control", characterPost(s, func(r *http.Request, in harness.CharacterMethodControlV1) (any, error) {
		if e := characterPathAction(r, in.Action); e != nil {
			return nil, e
		}
		return s.DomainMethods.ControlCharacterMethod(s.characterContext(r), characterScope(r, in.Action.BranchID), in)
	}))
	for _, kind := range []string{"identity", "media", "stage", "package", "control"} {
		kind := kind
		r.Get(run+"/receipts/"+kind+"/{messageID}", func(w http.ResponseWriter, r *http.Request) {
			if s.DomainMethods == nil {
				fail(w, r, domain.E("dependency_unavailable", "角色制作服务尚不可用"))
				return
			}
			p, _ := Principal(r)
			scope := characterScope(r, r.URL.Query().Get("branchId"))
			id, msg := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
			var out any
			var e error
			switch kind {
			case "identity":
				out, e = s.Store.CharacterMethodIdentityReceipt(r.Context(), p, scope.ProjectID, scope.BranchID, id, msg)
			case "package":
				out, e = s.Store.CharacterMethodPackageReceipt(r.Context(), p, scope.ProjectID, scope.BranchID, id, msg)
			case "media":
				out, e = s.DomainMethods.Repo.CharacterMethodMediaReceipt(r.Context(), scope, id, msg)
			case "control":
				out, e = s.DomainMethods.Repo.CharacterMethodControlReceipt(r.Context(), scope, id, msg)
			case "stage":
				out, e = s.DomainMethods.Repo.CharacterMethodStageReceipt(r.Context(), scope, id, msg)
			}
			s.characterReply(w, r, out, e)
		})
	}
	r.Get(base+"/packages/{packageID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.CharacterMethodPublishedPackage(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "packageID"))
		s.characterReply(w, r, out, e)
	})
	r.Get(base+"/packages/{packageID}/file", s.characterPackageFile)
	r.Get(base+"/packages/{packageID}/reuse/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.CharacterMethodReuseReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "packageID"), chi.URLParam(r, "commandID"))
		s.characterReply(w, r, out, e)
	})
	r.Post(base+"/packages/{packageID}/reuse", characterPost(s, func(r *http.Request, in data.CharacterMethodReuseRequestV1) (any, error) {
		if in.PackageID != chi.URLParam(r, "packageID") {
			return nil, domain.E("invalid_argument", "路径与原固定包不符")
		}
		p, _ := Principal(r)
		return s.Store.ReuseCharacterMethodPackage(s.characterContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
}
func (s *Server) characterPackageFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, _ := Principal(r)
	k, e := s.Store.CharacterMethodPublishedPackage(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "packageID"))
	if e != nil {
		s.characterReply(w, r, nil, e)
		return
	}
	path, e := s.Assets.Resolve(r.Context(), p, k.AssetID)
	if e != nil {
		s.characterReply(w, r, nil, e)
		return
	}
	sum, size, e := objectstore.HashFileContext(r.Context(), path)
	if e != nil {
		s.characterReply(w, r, nil, e)
		return
	}
	if sum != k.SHA256 || size != k.Size {
		s.characterReply(w, r, nil, domain.E("character_method_package_unverifiable", "原固定ZIP字节发生变化，未提供下载"))
		return
	}
	if e = s.textRevisionFreshReply(r); e != nil {
		fail(w, r, e)
		return
	}
	if e = s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": k.Name + "-" + k.Version + ".zip"}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, path)
}
