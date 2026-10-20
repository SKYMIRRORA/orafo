package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

type ResearchMethodPackageHTTPV1 struct {
	Plan       data.ResearchMethodPackagePlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof          `json:"editLeases,omitempty"`
}

func (v *ResearchMethodPackageHTTPV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodPackageHTTPV1
	return domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"plan"}, []string{"editLeases"})
}
func (s *Server) registerResearchMethodPackage(r chi.Router) {
	const run = "/projects/{projectID}/research-methods/invocations/{invocationID}"
	r.Post(run+"/package-preview", researchPost(s, false, func(r *http.Request, in domain.ResearchMethodPackageRequestV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewResearchMethodPackage(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(run+"/package", researchPost(s, true, func(r *http.Request, in ResearchMethodPackageHTTPV1) (any, error) {
		if e := researchPathAction(r, in.Plan.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		ctx := s.researchContext(r)
		project := chi.URLParam(r, "projectID")
		if s.Assets == nil {
			return nil, domain.E("research_package_unavailable", "固定包实际存储不可用，未登记资产")
		}
		receipt, e := s.Store.ReserveResearchMethodPackage(ctx, p, project, in.Plan)
		if e != nil || receipt.State != "received" {
			return receipt, e
		}
		if e = s.Assets.PrepareResearchMethodPackage(ctx, p, project, in.Plan); e != nil {
			return s.Store.ResearchMethodPackagePreparationFailure(ctx, p, project, in.Plan, e)
		}
		ctx = data.WithResearchMethodArchiveVerifier(ctx, s.Assets.VerifyResearchMethodArchive)
		return s.Store.ExecuteResearchMethodPackage(ctx, p, project, in.Plan, in.EditLeases)
	}))
	r.Get(run+"/receipts/package/{messageID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		ctx := s.researchContext(r)
		project := chi.URLParam(r, "projectID")
		branch := r.URL.Query().Get("branchId")
		id := chi.URLParam(r, "invocationID")
		out, e := s.Store.ResearchMethodPackageReceipt(ctx, p, project, branch, id, chi.URLParam(r, "messageID"))
		if e == nil && out.Plan != nil {
			e = s.Store.CheckResearchMethodReadSources(ctx, p, project, branch, id, out.Plan.Request.Action.ExpectedRevision)
		}
		return out, e
	}))
	r.Get(run+"/packages/{packageID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.ResearchMethodPackage(s.researchContext(r), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "packageID"))
	}))
	r.Get(run+"/packages/{packageID}/download", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if e := s.textRevisionFreshReply(r); e != nil {
			fail(w, r, e)
			return
		}
		if s.Assets == nil {
			fail(w, r, domain.E("research_package_unavailable", "固定包存储不可用"))
			return
		}
		p, _ := Principal(r)
		ctx := s.researchContext(r)
		project, branch, id, pid := chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "packageID")
		out, e := s.Store.ResearchMethodPackage(ctx, p, project, branch, id, pid)
		if e != nil {
			fail(w, r, e)
			return
		}
		path, e := s.Assets.Resolve(ctx, p, out.AssetID)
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
		h := sha256.New()
		size, e := io.Copy(h, io.LimitReader(f, out.Size+1))
		sum := hex.EncodeToString(h.Sum(nil))
		if e != nil {
			fail(w, r, e)
			return
		}
		if sum != out.SHA256 || size != out.Size {
			fail(w, r, domain.E("research_package_changed", "原固定包实际字节无法核对"))
			return
		}
		if _, e = s.Store.ResearchMethodPackage(ctx, p, project, branch, id, pid); e != nil {
			fail(w, r, e)
			return
		}
		if e = s.textRevisionFreshReply(r); e != nil {
			fail(w, r, e)
			return
		}
		if _, e = f.Seek(0, io.SeekStart); e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="research-`+out.PackageID+`.zip"`)
		http.ServeContent(w, r, "research-"+out.PackageID+".zip", out.PublishedAt, f)
	})
}

var _ json.Unmarshaler = (*ResearchMethodPackageHTTPV1)(nil)
