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
	"strconv"
	"strings"
)

func seriesHTTPError(w http.ResponseWriter, r *http.Request, e error) {
	w.Header().Set("Cache-Control", "private, no-store")
	if errors.Is(e, pgx.ErrNoRows) {
		e = domain.E("not_found", "当前范围中没有可读取的原适配记录")
	}
	var de *domain.Error
	if errors.As(e, &de) {
		fail(w, r, e)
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
	respond(w, 503, domain.Row{"code": "SERIES_ADAPTATION_UNAVAILABLE", "message": "原制作记录暂不可核对，请保留原内容，稍后读取原记录。", "retryable": true})
}
func (s *Server) seriesReply(w http.ResponseWriter, r *http.Request, v any, e error) {
	if fresh := s.textRevisionFreshReply(r); fresh != nil {
		seriesHTTPError(w, r, fresh)
		return
	}
	p, _ := Principal(r)
	if fresh := s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); fresh != nil {
		seriesHTTPError(w, r, fresh)
		return
	}
	if e != nil {
		seriesHTTPError(w, r, e)
		return
	}
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > 16<<20 {
		seriesHTTPError(w, r, errors.New("bounded typed response unavailable"))
		return
	}
	var state struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal(raw, &state)
	status := 200
	if r.Method != "GET" && state.State == "rejected" {
		status = 409
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}
func (s *Server) seriesContext(ctx context.Context) context.Context {
	if s.DomainMethods == nil {
		return ctx
	}
	return data.WithSeriesSourceVerifiersV1(ctx, s.DomainMethods.Repo.SeriesAssetVerifier, s.DomainMethods.Repo.SeriesFontVerifier)
}
func seriesPOST[T any](s *Server, r chi.Router, path string, identity func(T) (string, string), call func(context.Context, data.Principal, harness.Scope, T) (any, error)) {
	r.Post("/projects/{projectID}/series-adaptations"+path, func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if !data.CanEdit(p) {
			seriesHTTPError(w, r, domain.E("forbidden", "此适配操作需要当前编辑权限"))
			return
		}
		if e := s.textRevisionFreshReply(r); e != nil {
			seriesHTTPError(w, r, e)
			return
		}
		if s.DomainMethods == nil {
			seriesHTTPError(w, r, errors.New("original runtime unavailable"))
			return
		}
		var in T
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		branch, parent := identity(in)
		pathParent := chi.URLParam(r, "invocationID")
		if !domain.ValidProjectRecipeID(branch) || !domain.ValidProjectRecipeID(parent) || (pathParent != "" && pathParent != parent) {
			seriesHTTPError(w, r, domain.E("invalid_argument", "路径、方案与原制作身份不一致"))
			return
		}
		sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: branch}
		out, e := call(s.seriesContext(r.Context()), p, sc, in)
		s.seriesReply(w, r, out, e)
	})
}
func (s *Server) seriesReadScope(r *http.Request) (harness.Scope, error) {
	p, _ := Principal(r)
	branch := r.URL.Query().Get("branchId")
	sc := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: branch}
	if !domain.ValidProjectRecipeID(branch) || !domain.ValidProjectRecipeID(chi.URLParam(r, "invocationID")) {
		return sc, domain.E("invalid_argument", "请选择明确方案和原制作记录")
	}
	if s.DomainMethods == nil {
		return sc, errors.New("original runtime unavailable")
	}
	return sc, nil
}
func (s *Server) registerSeriesAdaptations(r chi.Router) {
	s.registerSeriesAdaptationHistory(r)
	seriesPOST(s, r, "/{invocationID}/assembly-preview", func(v harness.SeriesAssemblyRenderRequestV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.SeriesAssemblyRenderRequestV1) (any, error) {
		if s.SeriesLocal == nil {
			return nil, errors.New("local assembly unavailable")
		}
		return s.SeriesLocal.PreviewSeriesAssemblyRender(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/assemblies", func(v harness.CreateSeriesAssemblyRenderV1) (string, string) {
		return v.Preview.Request.BranchID, v.Preview.Request.InvocationID
	}, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.CreateSeriesAssemblyRenderV1) (any, error) {
		if s.SeriesLocal == nil {
			return nil, errors.New("local assembly unavailable")
		}
		return s.SeriesLocal.CreateSeriesAssemblyRender(ctx, sc, v)
	})
	r.Get("/projects/{projectID}/series-adaptations/{invocationID}/assemblies/{operationID}", func(w http.ResponseWriter, r *http.Request) {
		sc, e := s.seriesReadScope(r)
		if e != nil {
			s.seriesReply(w, r, nil, e)
			return
		}
		out, e := s.DomainMethods.Repo.SeriesAssemblyRenderReceipt(r.Context(), sc, chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
		s.seriesReply(w, r, out, e)
	})

	seriesPOST(s, r, "/{invocationID}/sound-preview", func(v harness.SeriesSoundRequestV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.SeriesSoundRequestV1) (any, error) {
		return s.DomainMethods.PreviewSeriesSound(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/sounds", func(v harness.CreateSeriesSoundV1) (string, string) {
		return v.Preview.Request.BranchID, v.Preview.Request.InvocationID
	}, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.CreateSeriesSoundV1) (any, error) {
		return s.DomainMethods.CreateSeriesSound(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/translation-preview", func(v harness.SeriesTranslationRequestV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.SeriesTranslationRequestV1) (any, error) {
		return s.DomainMethods.PreviewSeriesTranslation(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/translations", func(v harness.CreateSeriesTranslationV1) (string, string) {
		return v.Preview.Request.BranchID, v.Preview.Request.InvocationID
	}, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.CreateSeriesTranslationV1) (any, error) {
		return s.DomainMethods.CreateSeriesTranslation(ctx, sc, v)
	})
	r.Get("/projects/{projectID}/series-adaptations/fonts", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		scope := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: r.URL.Query().Get("branchId")}
		if !domain.ValidProjectRecipeID(scope.ProjectID) || !domain.ValidProjectRecipeID(scope.BranchID) {
			seriesHTTPError(w, r, domain.E("series_adaptation_invalid", "请选择明确项目与方案"))
			return
		}
		out, e := s.SeriesLocal.SeriesOutputFonts(r.Context(), scope)
		s.seriesReply(w, r, out, e)
	})
	r.Get("/projects/{projectID}/series-adaptations/sources", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q := r.URL.Query()
		limit := 30
		var e error
		if q.Get("limit") != "" {
			limit, e = strconv.Atoi(q.Get("limit"))
			if e != nil {
				seriesHTTPError(w, r, domain.E("series_adaptation_invalid", "列表范围无效"))
				return
			}
		}
		out, e := s.Store.SeriesMasterChoices(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), q.Get("kind"), q.Get("beforeId"), limit)
		s.seriesReply(w, r, out, e)
	})
	seriesPOST(s, r, "/preview", func(v harness.SeriesAdaptationRequestV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.SeriesAdaptationRequestV1) (any, error) {
		return s.DomainMethods.Repo.PreviewSeriesAdaptationInvocation(ctx, sc, v, s.DomainMethods.Gateway)
	})
	seriesPOST(s, r, "", func(v harness.CreateSeriesAdaptationV1) (string, string) {
		return v.Request.BranchID, v.Request.InvocationID
	}, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.CreateSeriesAdaptationV1) (any, error) {
		return s.DomainMethods.Repo.CreateSeriesAdaptationInvocation(ctx, sc, v, s.DomainMethods.Gateway)
	})
	seriesPOST(s, r, "/{invocationID}/actions", func(v harness.SeriesAdaptationActionV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.SeriesAdaptationActionV1) (any, error) {
		return s.DomainMethods.Repo.ApplySeriesAdaptationAction(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/controls", func(v harness.SeriesControlV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.SeriesControlV1) (any, error) {
		return s.DomainMethods.Repo.ControlSeriesAdaptation(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/step-preview", func(v domain.SeriesStepRequestV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v domain.SeriesStepRequestV1) (any, error) {
		if v.Kind == "package-publish" {
			if s.SeriesLocal == nil {
				return nil, errors.New("local package service unavailable")
			}
			var e error
			ctx, e = s.SeriesLocal.SeriesPackageStepContext(ctx, sc, v)
			if e != nil {
				return nil, e
			}
		}
		return s.Store.PreviewSeriesAdaptationStep(ctx, p, sc.ProjectID, v)
	})
	seriesPOST(s, r, "/{invocationID}/steps", func(v domain.SeriesExecuteStepV1) (string, string) {
		return v.Plan.Request.BranchID, v.Plan.Request.InvocationID
	}, func(ctx context.Context, p data.Principal, sc harness.Scope, v domain.SeriesExecuteStepV1) (any, error) {
		if v.Plan.Request.Kind == "package-publish" {
			if s.SeriesLocal == nil {
				return nil, errors.New("local package service unavailable")
			}
			old, e := s.Store.SeriesAdaptationStepReceipt(ctx, p, sc.ProjectID, sc.BranchID, v.Plan.Request.InvocationID, v.Plan.Request.OperationID)
			if e != nil {
				return nil, e
			}
			if old.State != "applied" && old.State != "rejected" {
				ctx, e = s.SeriesLocal.SeriesPackageStepContext(ctx, sc, v.Plan.Request)
				if e != nil {
					return nil, e
				}
			}
		}
		return s.Store.ExecuteSeriesAdaptationStep(ctx, p, sc.ProjectID, v)
	})
	seriesPOST(s, r, "/{invocationID}/package-preview", func(v domain.SeriesPackageRequestV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v domain.SeriesPackageRequestV1) (any, error) {
		if s.SeriesLocal == nil {
			return nil, errors.New("local package service unavailable")
		}
		return s.SeriesLocal.PrepareSeriesPackage(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/board-preview", func(v harness.SeriesBoardRenderRequestV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.SeriesBoardRenderRequestV1) (any, error) {
		if s.SeriesLocal == nil {
			return nil, errors.New("local renderer unavailable")
		}
		return s.SeriesLocal.PreviewSeriesBoardRender(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/boards", func(v harness.CreateSeriesBoardRenderV1) (string, string) {
		return v.Preview.Request.BranchID, v.Preview.Request.InvocationID
	}, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.CreateSeriesBoardRenderV1) (any, error) {
		if s.SeriesLocal == nil {
			return nil, errors.New("local renderer unavailable")
		}
		return s.SeriesLocal.CreateSeriesBoardRender(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/video-preview", func(v harness.SeriesVideoRenderRequestV1) (string, string) { return v.BranchID, v.InvocationID }, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.SeriesVideoRenderRequestV1) (any, error) {
		if s.SeriesLocal == nil {
			return nil, errors.New("local renderer unavailable")
		}
		return s.SeriesLocal.PreviewSeriesVideoRender(ctx, sc, v)
	})
	seriesPOST(s, r, "/{invocationID}/videos", func(v harness.CreateSeriesVideoRenderV1) (string, string) {
		return v.Preview.Request.BranchID, v.Preview.Request.InvocationID
	}, func(ctx context.Context, p data.Principal, sc harness.Scope, v harness.CreateSeriesVideoRenderV1) (any, error) {
		if s.SeriesLocal == nil {
			return nil, errors.New("local renderer unavailable")
		}
		return s.SeriesLocal.CreateSeriesVideoRender(ctx, sc, v)
	})
	for suffix, read := range map[string]func(context.Context, data.Principal, harness.Scope, string, string) (any, error){
		"/translations/{operationID}": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.DomainMethods.Repo.SeriesTranslationReceipt(ctx, sc, id, op)
		},
		"/sounds/{operationID}": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.DomainMethods.Repo.SeriesSoundReceipt(ctx, sc, id, op)
		},
		"": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.DomainMethods.Repo.SeriesAdaptationInvocation(ctx, sc, id)
		},
		"/admission": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.DomainMethods.Repo.SeriesAdaptationAdmission(ctx, sc, id)
		},
		"/actions/{operationID}": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.DomainMethods.Repo.SeriesAdaptationActionReceipt(ctx, sc, id, op)
		},
		"/controls/{operationID}": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.DomainMethods.Repo.SeriesControlReceipt(ctx, sc, id, op)
		},
		"/steps/{operationID}": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.Store.SeriesAdaptationStepReceipt(ctx, p, sc.ProjectID, sc.BranchID, id, op)
		},
		"/boards/{operationID}": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.DomainMethods.Repo.SeriesBoardRenderReceipt(ctx, sc, id, op)
		},
		"/videos/{operationID}": func(ctx context.Context, p data.Principal, sc harness.Scope, id, op string) (any, error) {
			return s.DomainMethods.Repo.SeriesVideoRenderReceipt(ctx, sc, id, op)
		},
	} {
		r.Get("/projects/{projectID}/series-adaptations/{invocationID}"+suffix, func(w http.ResponseWriter, r *http.Request) {
			sc, e := s.seriesReadScope(r)
			if e != nil {
				seriesHTTPError(w, r, e)
				return
			}
			p, _ := Principal(r)
			out, e := read(s.seriesContext(r.Context()), p, sc, chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
			s.seriesReply(w, r, out, e)
		})
	}
}
