package httpapi

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/objectstore"
	"strconv"
)

// Explicit deployment capability. An empty configuration keeps execution
// unavailable; merely posting a profile JSON cannot activate a renderer.
func (s *Server) ConfigureProductVisualMethods(ctx context.Context, directory, digest string) error {
	if directory == "" && digest == "" {
		return nil
	}
	if s.DomainMethods == nil {
		return domain.E("dependency_unavailable", "制作服务尚未配置")
	}
	a := &harness.Activities{Repo: s.DomainMethods.Repo}
	if e := a.ConfigureProductVisualRuntime(ctx, s.Store, s.Assets, directory, digest); e != nil {
		return e
	}
	a.ProductVisualLocal.SourceArchiveBuilder = s.buildArchiveFile
	s.ProductVisualMethods = a.ProductVisualLocal
	s.InterviewLocal = &harness.InterviewLocal{Repo: s.DomainMethods.Repo, Store: s.Store, Assets: s.Assets, Renderer: a.ProductVisualLocal.Renderer, SourceArchiveBuilder: s.buildArchiveFile}
	return nil
}
func productVisualPath(r *http.Request, a domain.ProductVisualActionV1) error {
	if a.InvocationID != chi.URLParam(r, "invocationID") {
		return domain.E("invalid_argument", "路径与原方法身份不一致")
	}
	return a.Validate()
}
func (s *Server) productVisualReadService() (*harness.ProductVisualLocal, error) {
	if s.ProductVisualMethods != nil {
		return s.ProductVisualMethods, nil
	}
	if s.DomainMethods == nil {
		return nil, domain.E("dependency_unavailable", "原制作记录服务暂不可用")
	}
	return &harness.ProductVisualLocal{Repo: s.DomainMethods.Repo, Store: s.Store, Assets: s.Assets}, nil
}
func (s *Server) productVisualReply(w http.ResponseWriter, r *http.Request, out any, e error) {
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
		if errors.Is(e, pgx.ErrNoRows) {
			e = domain.E("not_found", "原方法记录不可读取")
		}
		e = characterHTTPError(e)
		var de *domain.Error
		if !errors.As(e, &de) {
			e = domain.E("dependency_unavailable", "原操作记录暂不可核对，请保留原ID与请求稍后查询")
		}
		fail(w, r, e)
		return
	}
	respond(w, http.StatusOK, out)
}
func productVisualPost[T any](s *Server, fn func(*http.Request, T, *harness.ProductVisualLocal) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if !data.CanEdit(p) {
			fail(w, r, domain.E("forbidden", "此商品制作操作需要编辑权限"))
			return
		}
		if e := s.textRevisionFreshReply(r); e != nil {
			fail(w, r, e)
			return
		}
		if s.ProductVisualMethods == nil || s.DomainMethods == nil {
			fail(w, r, domain.E("dependency_unavailable", "固定画板制作能力暂不可用"))
			return
		}
		var in T
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := fn(r, in, s.ProductVisualMethods)
		s.productVisualReply(w, r, out, e)
	}
}

type ProductVisualPackageHTTPV1 struct {
	Request    domain.PublishProductVisualPackageV1 `json:"request"`
	EditLeases []domain.EditLeaseProof              `json:"editLeases,omitempty"`
}

func (v *ProductVisualPackageHTTPV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualPackageHTTPV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"request"}); e != nil {
		return e
	}
	*v = ProductVisualPackageHTTPV1(p)
	return nil
}
func (s *Server) registerProductVisualMethods(r chi.Router) {
	base := "/projects/{projectID}/product-visual-methods"
	r.Post(base+"/source-preview", productVisualPost(s, func(r *http.Request, in domain.ProductVisualSourceSelectionV1, local *harness.ProductVisualLocal) (any, error) {
		p, _ := Principal(r)
		return s.Store.PreviewProductVisualSource(r.Context(), p, chi.URLParam(r, "projectID"), in, s.Assets.VerifyProductVisualAsset)
	}))
	r.Post(base+"/preview", productVisualPost(s, func(r *http.Request, in harness.ProductVisualInvocationRequestV1, local *harness.ProductVisualLocal) (any, error) {
		return local.PreviewProductVisualInvocation(r.Context(), characterScope(r, in.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Post(base+"/invocations", productVisualPost(s, func(r *http.Request, in harness.CreateProductVisualInvocationV1, local *harness.ProductVisualLocal) (any, error) {
		return local.CreateProductVisualInvocation(r.Context(), characterScope(r, in.Request.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Get(base+"/invocations", func(w http.ResponseWriter, r *http.Request) {
		local, e := s.productVisualReadService()
		if e != nil {
			s.productVisualReply(w, r, nil, e)
			return
		}
		limit := 20
		if raw := r.URL.Query().Get("limit"); raw != "" {
			limit, e = strconv.Atoi(raw)
			if e != nil {
				s.productVisualReply(w, r, nil, domain.E("invalid_argument", "分页数无效"))
				return
			}
		}
		v, e := local.ProductVisualHistory(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), r.URL.Query().Get("cursor"), limit)
		s.productVisualReply(w, r, v, e)
	})
	inv := base + "/invocations/{invocationID}"
	r.Get(inv, func(w http.ResponseWriter, r *http.Request) {
		local, e := s.productVisualReadService()
		if e != nil {
			s.productVisualReply(w, r, nil, e)
			return
		}
		v, e := local.ProductVisualMethodView(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
		s.productVisualReply(w, r, v, e)
	})
	r.Get(inv+"/package-files/{packageID}", s.productVisualPackageDownload)

	r.Post(inv+"/controls", productVisualPost(s, func(r *http.Request, in harness.ProductVisualControlV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Action); e != nil {
			return nil, e
		}
		return local.ControlProductVisualMethod(r.Context(), characterScope(r, in.Action.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Post(inv+"/background-preview", productVisualPost(s, func(r *http.Request, in harness.ProductVisualBackgroundRequestV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Action); e != nil {
			return nil, e
		}
		return local.PreviewProductVisualBackground(r.Context(), characterScope(r, in.Action.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Post(inv+"/backgrounds", productVisualPost(s, func(r *http.Request, in harness.CreateProductVisualBackgroundV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Request.Action); e != nil {
			return nil, e
		}
		return local.CreateProductVisualBackground(r.Context(), characterScope(r, in.Request.Action.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Post(inv+"/background-decisions", productVisualPost(s, func(r *http.Request, in domain.ProductVisualBackgroundActionV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.DecideProductVisualBackground(r.Context(), p, chi.URLParam(r, "projectID"), in, s.Assets.VerifyProductVisualAsset)
	}))
	r.Post(inv+"/design-preview", productVisualPost(s, func(r *http.Request, in domain.ProductVisualDesignRequestV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Action); e != nil {
			return nil, e
		}
		return local.PreviewProductVisualDesign(r.Context(), characterScope(r, in.Action.BranchID), in)
	}))
	r.Post(inv+"/designs", productVisualPost(s, func(r *http.Request, in data.ExecuteProductVisualDesignV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Plan.Request.Action); e != nil {
			return nil, e
		}
		return local.ExecuteProductVisualDesign(r.Context(), characterScope(r, in.Plan.Request.Action.BranchID), in)
	}))
	r.Post(inv+"/render-preview", productVisualPost(s, func(r *http.Request, in harness.ProductVisualMethodRenderRequestV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Action); e != nil {
			return nil, e
		}
		return local.PreviewProductVisualMethodRender(r.Context(), characterScope(r, in.Action.BranchID), in)
	}))
	r.Post(inv+"/renders", productVisualPost(s, func(r *http.Request, in harness.CreateProductVisualMethodRenderV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Request.Action); e != nil {
			return nil, e
		}
		return local.CreateProductVisualMethodRender(r.Context(), characterScope(r, in.Request.Action.BranchID), in)
	}))
	r.Post(inv+"/reviews", productVisualPost(s, func(r *http.Request, in domain.ProductVisualReviewRequestV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return local.RecordProductVisualReview(r.Context(), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(inv+"/package-preview", productVisualPost(s, func(r *http.Request, in domain.ProductVisualPackageRequestV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		v, e := local.PrepareProductVisualMethodPackage(r.Context(), p, chi.URLParam(r, "projectID"), in)
		return v.Preview, e
	}))
	r.Post(inv+"/packages", productVisualPost(s, func(r *http.Request, in ProductVisualPackageHTTPV1, local *harness.ProductVisualLocal) (any, error) {
		if e := productVisualPath(r, in.Request.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return local.PublishProductVisualMethodPackage(r.Context(), p, chi.URLParam(r, "projectID"), in.Request, in.EditLeases)
	}))
	// Original durable receipts remain readable when execution is unavailable or
	// edit permission becomes read-only. No GET dispatches or applies a command.
	r.Get(inv+"/admission", func(w http.ResponseWriter, r *http.Request) {
		local, e := s.productVisualReadService()
		if e != nil {
			s.productVisualReply(w, r, nil, e)
			return
		}
		v, e := local.ProductVisualAdmission(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
		s.productVisualReply(w, r, v, e)
	})
	for _, kind := range []string{"backgrounds", "background-decisions", "designs", "renders", "reviews", "packages", "controls"} {
		r.Get(inv+"/"+kind+"/{messageID}", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			project, branch, parent, id := chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
			var out any
			var e error
			switch kind {
			case "controls":
				local, err := s.productVisualReadService()
				if err != nil {
					e = err
					break
				}
				out, e = local.ProductVisualControlReceipt(r.Context(), characterScope(r, branch), parent, id)
			case "background-decisions":
				out, e = s.Store.ProductVisualBackgroundActionReceipt(r.Context(), p, project, branch, parent, id)
			case "designs":
				out, e = s.Store.ProductVisualDesignReceipt(r.Context(), p, project, branch, parent, id)
			case "reviews":
				out, e = s.Store.ProductVisualReviewReceipt(r.Context(), p, project, branch, parent, id)
			case "packages":
				out, e = s.Store.ProductVisualPackageReceipt(r.Context(), p, project, branch, parent, id)
			default:
				local, err := s.productVisualReadService()
				if err != nil {
					e = err
					break
				}
				if kind == "backgrounds" {
					out, e = local.ProductVisualBackgroundReceipt(r.Context(), characterScope(r, branch), parent, id)
				} else {
					out, e = local.ProductVisualMethodRenderReceipt(r.Context(), characterScope(r, branch), parent, id)
				}
			}
			s.productVisualReply(w, r, out, e)
		})
	}
	r.Get(inv+"/outputs/{renderID}", func(w http.ResponseWriter, r *http.Request) {
		local, e := s.productVisualReadService()
		if e != nil {
			s.productVisualReply(w, r, nil, e)
			return
		}
		v, e := local.ProductVisualMethodOutput(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"), chi.URLParam(r, "renderID"))
		s.productVisualReply(w, r, v, e)
	})
}

func (s *Server) productVisualPackageDownload(w http.ResponseWriter, r *http.Request) {
	local, e := s.productVisualReadService()
	if e != nil {
		s.productVisualReply(w, r, nil, e)
		return
	}
	v, e := local.ProductVisualMethodView(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
	if e != nil {
		s.productVisualReply(w, r, nil, e)
		return
	}
	var selected *harness.ProductVisualPackageViewV1
	for i := range v.Packages {
		if v.Packages[i].ID == chi.URLParam(r, "packageID") {
			selected = &v.Packages[i]
			break
		}
	}
	if selected == nil {
		s.productVisualReply(w, r, nil, domain.E("not_found", "原实际包不可读取"))
		return
	}
	p, _ := Principal(r)
	file, e := s.Assets.Resolve(r.Context(), p, selected.AssetID)
	if e != nil {
		s.productVisualReply(w, r, nil, e)
		return
	}
	hash, size, e := objectstore.HashFileContext(r.Context(), file)
	if e != nil {
		s.productVisualReply(w, r, nil, e)
		return
	}
	if hash != selected.SHA256 || size != selected.Bytes {
		s.productVisualReply(w, r, nil, domain.E("product_visual_package_changed", "原实际包字节已变化"))
		return
	}
	if e = s.textRevisionFreshReply(r); e == nil {
		e = s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID"))
	}
	if e != nil {
		s.productVisualReply(w, r, nil, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="orafo-product-visual-`+selected.ID+`.zip"`)
	w.Header().Set("ETag", `"sha256-`+hash+`"`)
	http.ServeFile(w, r, file)
}
