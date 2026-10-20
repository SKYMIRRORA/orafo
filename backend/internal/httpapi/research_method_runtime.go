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
	"strconv"
	"strings"
)

type ResearchMethodTextHTTPV1 struct {
	Plan       data.ResearchMethodTextPlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof       `json:"editLeases,omitempty"`
}
type ResearchMethodTranslationHTTPV1 struct {
	Plan       data.ResearchMethodTranslationTextPlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof                  `json:"editLeases,omitempty"`
}

type ResearchMethodUndoHTTPV1 struct {
	Plan       data.ResearchMethodTextUndoPlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof           `json:"editLeases,omitempty"`
}

func (s *Server) researchContext(r *http.Request) context.Context {
	ctx := r.Context()
	if s.Assets != nil {
		ctx = data.WithResearchMethodTextLoader(ctx, s.Assets.LoadResearchMethodText)
	}
	return ctx
}
func researchPathAction(r *http.Request, a domain.ResearchMethodActionV1) error {
	if a.InvocationID != chi.URLParam(r, "invocationID") {
		return domain.E("invalid_argument", "请求与原制作路径不一致")
	}
	return a.Validate()
}
func (s *Server) researchReply(w http.ResponseWriter, r *http.Request, out any, e error) {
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
	if e == nil && r.Method == http.MethodPost {
		e = s.researchReceiptSources(r, out)
	}
	if errors.Is(e, pgx.ErrNoRows) {
		e = domain.E("not_found", "原资料写作记录尚不可读取；请保留原请求身份查询")
	}
	var re *harness.RuntimeError
	if errors.As(e, &re) {
		code := strings.ToLower(re.Code)
		if code == "auth_revoked" {
			code = "forbidden"
		}
		if code == "unauthorized" {
			code = "unauthenticated"
		}
		e = domain.E(code, re.Message)
	}
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, http.StatusOK, out)
}

// A replayed successful POST is also a read of saved source text. It must not
// become a side door around the same source checks used by original-ID GET.
func (s *Server) researchReceiptSources(r *http.Request, out any) error {
	p, _ := Principal(r)
	ctx := s.researchContext(r)
	project := chi.URLParam(r, "projectID")
	var id, branch string
	var revision int64
	switch v := out.(type) {
	case harness.ResearchMethodAdmissionV1:
		if v.Request == nil {
			return nil
		}
		q := v.Request.Request
		_, e := s.Store.PreviewResearchMethodSources(ctx, p, project, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: q.BranchID, Sources: q.Input.Sources, NoSources: q.Input.NoSources})
		return e
	case data.ResearchMethodRefreshReceiptV1:
		if v.Plan == nil {
			return nil
		}
		return s.Store.CheckResearchMethodRefreshRead(ctx, p, project, *v.Plan)
	case data.ResearchMethodPackageReceiptV1:
		if v.Plan == nil {
			return nil
		}
		a := v.Plan.Request.Action
		id, branch, revision = a.InvocationID, a.BranchID, a.ExpectedRevision
	case data.ResearchMethodEditReceiptV1:
		if v.Plan == nil {
			return nil
		}
		a := v.Plan.Request.Action
		id, branch, revision = a.InvocationID, a.BranchID, a.ExpectedRevision
	case data.ResearchMethodTextReceiptV1:
		if v.Plan == nil {
			return nil
		}
		a := v.Plan.Section.Request.Action
		id, branch, revision = a.InvocationID, a.BranchID, a.ExpectedRevision
	case data.ResearchMethodShotReceiptV1:
		if v.Plan == nil {
			return nil
		}
		a := v.Plan.Shot.Request.Action
		id, branch, revision = a.InvocationID, a.BranchID, a.ExpectedRevision
	case data.ResearchMethodTranslationTextReceiptV1:
		if v.Plan == nil {
			return nil
		}
		a := v.Plan.Translation.Request.Action
		id, branch, revision = a.InvocationID, a.BranchID, a.ExpectedRevision
	case data.ResearchMethodUndoReceiptV1:
		if v.Plan == nil {
			return nil
		}
		a := v.Plan.Request.Action
		id, branch, revision = a.InvocationID, a.BranchID, a.ExpectedRevision
	case harness.ResearchMethodModelReceiptV1:
		if v.Preview == nil {
			return nil
		}
		a := v.Preview.Request.Action
		id, branch, revision = a.InvocationID, a.BranchID, a.ExpectedRevision
	default:
		return nil
	}
	return s.Store.CheckResearchMethodReadSources(ctx, p, project, branch, id, revision)
}
func researchPost[T any](s *Server, write bool, fn func(*http.Request, T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		p, _ := Principal(r)
		if write && !data.CanEdit(p) {
			fail(w, r, domain.E("forbidden", "此资料写作操作需要当前编辑权限"))
			return
		}
		if e := s.textRevisionFreshReply(r); e != nil {
			fail(w, r, e)
			return
		}
		if s.DomainMethods == nil || s.DomainMethods.Repo == nil {
			fail(w, r, domain.E("dependency_unavailable", "资料写作运行服务尚不可用"))
			return
		}
		var in T
		if e := decodeResearchMethod(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := fn(r, in)
		s.researchReply(w, r, out, e)
	}
}
func researchGet(s *Server, fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if s.DomainMethods == nil || s.DomainMethods.Repo == nil {
			fail(w, r, domain.E("dependency_unavailable", "资料写作运行服务尚不可用"))
			return
		}
		if e := s.textRevisionFreshReply(r); e != nil {
			fail(w, r, e)
			return
		}
		out, e := fn(r)
		s.researchReply(w, r, out, e)
	}
}
func researchPageQuery(r *http.Request) (int, int64, error) {
	limit := 20
	var e error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, e = strconv.Atoi(v)
		if e != nil {
			return 0, 0, domain.E("invalid_argument", "页大小无效")
		}
	}
	var rev int64
	if v := r.URL.Query().Get("recordsRevision"); v != "" {
		rev, e = strconv.ParseInt(v, 10, 64)
		if e != nil {
			return 0, 0, domain.E("invalid_argument", "原操作索引修订无效")
		}
	}
	return limit, rev, nil
}
func (s *Server) registerResearchMethods(r chi.Router) {
	s.registerResearchMethodPackage(r)
	s.registerResearchMethodShots(r)
	s.registerResearchMethodRefresh(r)
	const base = "/projects/{projectID}/research-methods"
	const run = base + "/invocations/{invocationID}"
	r.Post(base+"/preview", researchPost(s, false, func(r *http.Request, in harness.ResearchMethodInvocationRequestV1) (any, error) {
		return s.DomainMethods.Repo.PreviewResearchMethodInvocation(s.researchContext(r), characterScope(r, in.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Post(base+"/invocations", researchPost(s, true, func(r *http.Request, in harness.CreateResearchMethodInvocationV1) (any, error) {
		return s.DomainMethods.Repo.CreateResearchMethodInvocation(s.researchContext(r), characterScope(r, in.Request.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Get(base+"/history", researchGet(s, func(r *http.Request) (any, error) {
		limit, _, e := researchPageQuery(r)
		if e != nil {
			return nil, e
		}
		return s.DomainMethods.Repo.ResearchMethodHistory(s.researchContext(r), characterScope(r, r.URL.Query().Get("branchId")), limit, r.URL.Query().Get("cursor"))
	}))
	r.Get(run, researchGet(s, func(r *http.Request) (any, error) {
		return s.DomainMethods.Repo.ResearchMethodInvocation(s.researchContext(r), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
	}))
	r.Get(run+"/records", researchGet(s, func(r *http.Request) (any, error) {
		limit, revision, e := researchPageQuery(r)
		if e != nil {
			return nil, e
		}
		return s.DomainMethods.Repo.ResearchMethodRecordIndex(s.researchContext(r), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"), limit, revision, r.URL.Query().Get("cursor"))
	}))
	r.Get(run+"/admission", researchGet(s, func(r *http.Request) (any, error) {
		ctx := s.researchContext(r)
		scope := characterScope(r, r.URL.Query().Get("branchId"))
		out, e := s.DomainMethods.Repo.ResearchMethodAdmission(ctx, scope, chi.URLParam(r, "invocationID"))
		if e == nil && out.Request != nil {
			p, _ := Principal(r)
			_, e = s.Store.PreviewResearchMethodSources(ctx, p, scope.ProjectID, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: scope.BranchID, Sources: out.Request.Request.Input.Sources, NoSources: out.Request.Request.Input.NoSources})
		}
		return out, e
	}))
	r.Post(run+"/edit-preview", researchPost(s, false, func(r *http.Request, in domain.ResearchMethodEditRequestV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewResearchMethodEdit(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(run+"/edit", researchPost(s, true, func(r *http.Request, in domain.ResearchMethodEditPlanV1) (any, error) {
		if e := researchPathAction(r, in.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.CommitResearchMethodEdit(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(run+"/text-preview", researchPost(s, false, func(r *http.Request, in domain.ResearchMethodSectionRequestV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewResearchMethodText(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(run+"/text", researchPost(s, true, func(r *http.Request, in ResearchMethodTextHTTPV1) (any, error) {
		if e := researchPathAction(r, in.Plan.Section.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.ExecuteResearchMethodText(s.researchContext(r), p, chi.URLParam(r, "projectID"), in.Plan, in.EditLeases)
	}))
	r.Post(run+"/translation-preview", researchPost(s, false, func(r *http.Request, in domain.ResearchMethodTranslationRequestV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewResearchMethodTranslationText(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(run+"/translation", researchPost(s, true, func(r *http.Request, in ResearchMethodTranslationHTTPV1) (any, error) {
		if e := researchPathAction(r, in.Plan.Translation.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.ExecuteResearchMethodTranslationText(s.researchContext(r), p, chi.URLParam(r, "projectID"), in.Plan, in.EditLeases)
	}))
	r.Post(run+"/text-undo-preview", researchPost(s, false, func(r *http.Request, in domain.ResearchMethodTextUndoRequestV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewResearchMethodTextUndo(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(run+"/text-undo", researchPost(s, true, func(r *http.Request, in ResearchMethodUndoHTTPV1) (any, error) {
		if e := researchPathAction(r, in.Plan.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.ExecuteResearchMethodTextUndo(s.researchContext(r), p, chi.URLParam(r, "projectID"), in.Plan, in.EditLeases)
	}))
	r.Post(run+"/model-preview", researchPost(s, false, func(r *http.Request, in domain.ResearchMethodModelRequestV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		return s.DomainMethods.PreviewResearchMethodModel(s.researchContext(r), characterScope(r, in.Action.BranchID), in)
	}))
	r.Post(run+"/model", researchPost(s, true, func(r *http.Request, in harness.CreateResearchMethodModelV1) (any, error) {
		if e := researchPathAction(r, in.Request.Action); e != nil {
			return nil, e
		}
		return s.DomainMethods.CreateResearchMethodModel(s.researchContext(r), characterScope(r, in.Request.Action.BranchID), in)
	}))
	r.Post(run+"/control", researchPost(s, true, func(r *http.Request, in harness.ResearchMethodControlV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		return s.DomainMethods.ControlResearchMethod(s.researchContext(r), characterScope(r, in.Action.BranchID), in)
	}))
	for _, kind := range []string{"edit", "text", "translation", "text-undo", "model", "control"} {
		r.Get(run+"/receipts/"+kind+"/{messageID}", researchGet(s, func(r *http.Request) (any, error) {
			p, _ := Principal(r)
			ctx := s.researchContext(r)
			scope := characterScope(r, r.URL.Query().Get("branchId"))
			id, msg := chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID")
			var out any
			var e error
			var revision int64
			var found bool
			switch kind {
			case "edit":
				v, err := s.Store.ResearchMethodEditReceipt(ctx, p, scope.ProjectID, scope.BranchID, id, msg)
				out, e = v, err
				if v.Plan != nil {
					found = true
					revision = v.Plan.Request.Action.ExpectedRevision
				}
			case "text":
				v, err := s.Store.ResearchMethodTextReceipt(ctx, p, scope.ProjectID, scope.BranchID, id, msg)
				out, e = v, err
				if v.Plan != nil {
					found = true
					revision = v.Plan.Section.Request.Action.ExpectedRevision
				}
			case "translation":
				v, err := s.Store.ResearchMethodTranslationTextReceipt(ctx, p, scope.ProjectID, scope.BranchID, id, msg)
				out, e = v, err
				if v.Plan != nil {
					found = true
					revision = v.Plan.Translation.Request.Action.ExpectedRevision
				}
			case "text-undo":
				v, err := s.Store.ResearchMethodUndoReceipt(ctx, p, scope.ProjectID, scope.BranchID, id, msg)
				out, e = v, err
				if v.Plan != nil {
					found = true
					revision = v.Plan.Request.Action.ExpectedRevision
				}
			case "model":
				v, err := s.DomainMethods.Repo.ResearchMethodModelReceipt(ctx, scope, id, msg)
				out, e = v, err
				if v.Preview != nil {
					found = true
					revision = v.Preview.Request.Action.ExpectedRevision
				}
			case "control":
				v, err := s.DomainMethods.Repo.ResearchMethodControlReceipt(ctx, scope, id, msg)
				out, e = v, err
				if v.Request != nil {
					found = true
					revision = v.Request.Action.ExpectedRevision
				}
			}
			if e == nil && found {
				e = s.Store.CheckResearchMethodReadSources(ctx, p, scope.ProjectID, scope.BranchID, id, revision)
			}
			return out, e
		}))
	}
}
