package httpapi

import (
	"github.com/go-chi/chi/v5"
	"mime"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

type LongVideoPackagePublishHTTPV1 struct {
	Plan       data.LongVideoPackagePlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof     `json:"editLeases,omitempty"`
}

func (v *LongVideoPackagePublishHTTPV1) UnmarshalJSON(raw []byte) error {
	type p LongVideoPackagePublishHTTPV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"plan"})
}
func (s *Server) registerLongVideoPackages(r chi.Router) {
	const base = "/projects/{projectID}/long-video-methods/invocations/{invocationID}"
	r.Post(base+"/package-preview", researchPost(s, false, func(r *http.Request, in data.LongVideoPackageRequestV1) (any, error) {
		if in.InvocationID != chi.URLParam(r, "invocationID") {
			return nil, domain.E("scope_mismatch", "固定包与原制作路径不同")
		}
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.PreviewPackage(r.Context(), characterScope(r, in.BranchID), in)
	}))
	r.Post(base+"/packages", researchPost(s, true, func(r *http.Request, in LongVideoPackagePublishHTTPV1) (any, error) {
		if in.Plan.Request.InvocationID != chi.URLParam(r, "invocationID") {
			return nil, domain.E("scope_mismatch", "固定包与原制作路径不同")
		}
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.PublishPackage(r.Context(), characterScope(r, in.Plan.Request.BranchID), in.Plan, in.EditLeases)
	}))
	r.Get(base+"/packages/{operationID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.LongVideoPackageReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	}))
	r.Get(base+"/packages/{operationID}/download", s.downloadLongVideoPackage)
}
func (s *Server) downloadLongVideoPackage(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	receipt, e := s.Store.LongVideoPackageReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	if receipt.State != "applied" || receipt.Plan == nil {
		fail(w, r, domain.E("not_found", "原完整包尚未登记"))
		return
	}
	// Every underlying fixed delivery must still permit this download. Historical
	// approval never silently authorizes newly restricted source material.
	for _, v := range receipt.Plan.Manifest.Variants {
		if _, e = s.Store.AdmitDeliveryDownload(r.Context(), p, receipt.Scope.ProjectID, v.BranchID, v.DeliveryRevisionID, v.DeliveryManifestSHA256); e != nil {
			fail(w, r, e)
			return
		}
	}
	asset, e := s.Store.Asset(r.Context(), p, receipt.AssetID)
	if e != nil {
		fail(w, r, e)
		return
	}
	if e = s.Assets.VerifyLongVideoPackage(r.Context(), p, asset, *receipt.Plan); e != nil {
		fail(w, r, e)
		return
	}
	path, e := s.Assets.Resolve(r.Context(), p, receipt.AssetID)
	if e != nil {
		fail(w, r, e)
		return
	}
	f, e := os.Open(path)
	if e != nil {
		fail(w, r, e)
		return
	}
	defer f.Close()
	stat, e := f.Stat()
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": receipt.Plan.Request.Name + ".zip"}))
	http.ServeContent(w, r, "long-video.zip", stat.ModTime(), f)
}
