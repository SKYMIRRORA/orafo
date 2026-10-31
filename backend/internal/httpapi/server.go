package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/assets"
	"orafo/internal/buildinfo"
	"orafo/internal/contactdelivery"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/knowledge"
	"orafo/internal/media"
	"orafo/internal/opsready"
	"orafo/internal/pricelist"
	"orafo/internal/uploads"
)

type contextKey string

const sessionKey contextKey = "orafo.session"

type Server struct {
	ContactDelivery             ContactCodeSender
	contactTrustedProxies       []string
	novelPreviewGate            novelPreviewGate
	LongVideoMethods            *harness.LongVideoLocal
	ComicRenderer               *comicRuntime
	ProductVisualMethods        *harness.ProductVisualLocal
	SeriesLocal                 *harness.SeriesLocal
	InterviewLocal              *harness.InterviewLocal
	DomainMethods               *harness.Service
	StoryOutlineResolver        data.StoryOutlineProposalResolver
	Store                       *data.Store
	Assets                      *assets.Service
	Uploads                     *uploads.Service
	Media                       *media.PlanService
	Waveforms                   *media.WaveformService
	Router                      *chi.Mux
	Runtime                     http.Handler
	RenderHandler               http.HandlerFunc
	RenderStatusHandler         http.HandlerFunc
	AudioDeliveryCompiler       func(context.Context, data.Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error)
	AudioDeliveryReady          func(context.Context) error
	RenderV5Ready               func(context.Context) error
	RenderV6Ready               func(context.Context) error
	AllowedOrigins              map[string]bool
	SecureSessionCookies        bool
	developerUserIDs            map[string]bool
	Gateway                     *gateway.Gateway
	Knowledge                   *knowledge.Service
	CouncilGenerate             func(context.Context, data.Principal, string, string) (data.CouncilReport, error)
	CouncilSchedulerSupported   bool
	CouncilAIAvailable          func() bool
	CouncilObservationAvailable func() bool
	CouncilExecutionAvailable   func(data.Principal) bool
	CouncilSourceCatalog        func() []data.CouncilExternalSource
	CouncilRepair               func(context.Context, data.Principal, string, data.CouncilRepairInput) (data.CouncilReport, error)
	CouncilRepairStatus         func(data.CouncilReport, data.CouncilConfig) data.CouncilRepairEligibility
}

func Principal(r *http.Request) (data.Principal, bool) {
	s, ok := r.Context().Value(sessionKey).(data.Session)
	return s.Principal, ok
}
func Session(r *http.Request) (data.Session, bool) {
	s, ok := r.Context().Value(sessionKey).(data.Session)
	return s, ok
}

// requireSession fails closed with 401 when the request lacks an authenticated
// session. Authenticated route groups inject the session before handlers run,
// so reaching the missing branch means a route-registration defect; never
// continue with a zero-value principal.
func requireSession(w http.ResponseWriter, r *http.Request) (data.Session, bool) {
	s, ok := Session(r)
	if !ok {
		fail(w, r, domain.E("authentication_required", "未登录或会话已过期"))
	}
	return s, ok
}
func New(store *data.Store, assetService *assets.Service) *Server {
	if assetService != nil {
		store.MediaCandidateVerifier = assetService.VerifyMediaCandidateBytes
	}
	s := &Server{Store: store, Assets: assetService, AllowedOrigins: map[string]bool{}, developerUserIDs: parseDeveloperUserIDs(os.Getenv("ORAFO_DEVELOPER_USER_IDS")), ContactDelivery: contactdelivery.NewFromEnv(), contactTrustedProxies: strings.Split(os.Getenv("ORAFO_AUTH_TRUSTED_PROXY_CIDRS"), ",")}
	s.Knowledge = knowledge.New(store)
	s.Uploads = &uploads.Service{Store: store, Assets: assetService}
	s.Media = media.NewPlanService(store, assetService)
	s.AudioDeliveryCompiler = s.Media.CompileAudioDelivery
	s.Waveforms = media.NewWaveformService(store, assetService)
	origins := os.Getenv("ORAFO_ALLOWED_ORIGINS")
	if origins == "" {
		origins = "http://localhost:5174,http://127.0.0.1:5174,http://localhost:5173,http://127.0.0.1:5173,http://localhost:8789,http://127.0.0.1:8789"
	}
	for _, o := range strings.Split(origins, ",") {
		s.AllowedOrigins[strings.TrimSpace(o)] = true
	}
	r := chi.NewRouter()
	s.Router = r
	r.Use(middleware.RequestID, s.preserveContactPeer, middleware.RealIP, middleware.Recoverer, s.cors)
	r.Get("/health/live", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, domain.Row{"status": "alive"}) })
	r.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if e := s.Store.Pool.Ping(ctx); e != nil {
			fail(w, r, domain.E("dependency_unavailable", "PostgreSQL 不可用"))
			return
		}
		if e := s.Assets.Ready(ctx); e != nil {
			fail(w, r, e)
			return
		}
		payReady, payMissing := billingPaymentDiagnostics()
		ops := opsready.FromEnv(os.Getenv)
		readyRow := domain.Row{
			"status":                "ready",
			"database":              "postgresql",
			"billingPaymentReady":   payReady,
			"billingPaymentMissing": payMissing,
			"sandboxConfigured":     ops.SandboxConfigured,
			"sandboxMissing":        ops.SandboxMissing,
			"objectStoreReady":      ops.ObjectStoreReady,
			"objectStoreMissing":    ops.ObjectStoreMissing,
			"objectStoreOptional":   ops.ObjectStoreOptional,
			"opsSummary":            ops.Summary(),
		}
		if s.Gateway != nil {
			diag := s.Gateway.DecisionDiagnostics()
			readyRow["decisionAvailable"] = diag.Available
			readyRow["decisionMissing"] = diag.Missing
			readyRow["decisionReason"] = diag.Reason
		} else {
			readyRow["decisionAvailable"] = false
			readyRow["decisionMissing"] = []string{"gateway"}
			readyRow["decisionReason"] = "决策网关未挂到 HTTP 服务；不会在既有智能体中额外派发。"
		}
		respond(w, 200, readyRow)
	})
	r.Get("/health/version", s.version)
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/auth/status", func(w http.ResponseWriter, r *http.Request) {
			n, e := s.Store.NeedsSetup(r.Context())
			if e != nil {
				fail(w, r, e)
				return
			}
			respond(w, 200, domain.Row{"needsSetup": n})
		})
		r.Post("/auth/setup", s.setup)
		r.Post("/auth/register", s.register)
		r.Post("/auth/login", s.login)
		s.registerPublicContactAuth(r)
		r.Get("/invitations/inspect", s.inspectInvitation)
		r.Post("/invitations/accept", s.acceptInvitation)
		r.Get("/openapi.json", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, OpenAPI()) })
		s.registerAssetSearch(r)
		s.registerCreationProcess(r)
		s.registerCommunity(r)
		s.registerBilling(r)
		s.registerStorageSpace(r)
		s.registerUserProfile(r)
		s.registerAccountAuthoringFeatures(r)
		s.registerProjectSpending(r)
		s.registerAccountSecurity(r)
		s.registerAssetTrash(r)
		s.registerAssetReuse(r)
		s.registerCreativeTools(r)
		s.registerCharacterIdentities(r)
		s.registerAssetUsageImpact(r)
		s.registerAssetReferenceScan(r)
		s.registerAssetUseRecords(r)
		s.registerProjectList(r)
		s.registerRenderPlan(r)
		s.registerAudioDelivery(r)
		s.registerProgramPreview(r)
		s.registerProgramPreviewV3(r)
		s.registerProgramPreviewV4(r)
		s.registerProgramPreviewV5(r)
		s.registerProgramPreviewV6(r)
		r.Group(func(r chi.Router) {
			r.Use(s.authenticate, s.developerOnlyRoutes)
			s.registerPrivateContactAuth(r)
			r.Get("/auth/session", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				ss, ok := requireSession(w, r)
				if !ok {
					return
				}
				respond(w, 200, ss)
			})
			s.registerPersonalAgent(r)
			s.registerBots(r)
	s.registerBotAcceptances(r)
			s.registerNovelSourcePreview(r)
			s.registerVideoEnhancements(r)
			s.registerUgcLipsync(r)
			s.registerLayerAnimations(r)
			s.registerKnowledgeMemes(r)
			s.registerKnowledgeModelInput(r)
			s.registerKnowledgeRetrieve(r)
			s.registerPlatformMessages(r)
			s.registerSupportFeedback(r)
			s.registerCacheDrafts(r)
			s.registerCouncil(r)
			s.registerFeatureProgress(r)
			r.Post("/auth/logout", s.logout)
			r.Get("/auth/tokens", s.tokens)
			r.Post("/auth/tokens", s.issueToken)
			r.Get("/auth/tokens/{tokenID}", s.token)
			r.Delete("/auth/tokens/{tokenID}", s.revokeToken)
			r.Get("/workspaces", s.workspaces)
			r.Post("/workspaces/{workspaceID}/switch", s.switchWorkspace)
			r.Get("/members", s.members)
			r.Get("/members/{memberID}", s.member)
			r.Patch("/members/{memberID}", s.updateMember)
			r.Get("/invitations", s.invitations)
			r.Post("/invitations", s.createInvitation)
			r.Get("/invitations/{invitationID}", s.invitation)
			r.Delete("/invitations/{invitationID}", s.revokeInvitation)
			r.Get("/workspace/audit", s.workspaceAudit)
			r.Get("/projects", s.projects)
			s.registerCollaboration(r)
			s.registerBrief(r)
			s.registerEntityDetails(r)
			s.registerCharacterMethodSources(r)
			s.registerResearchMethodSources(r)
			s.registerResearchMethods(r)
			s.registerComicMethods(r)
			s.registerInterviewMethods(r)
			s.registerLongVideoMethods(r)
			s.registerCharacterMethods(r)
			s.registerProductVisualMethods(r)
			s.registerReferenceVideoMethods(r)
			s.registerSeriesAdaptations(r)
			s.registerTranscripts(r)
			s.registerCaptionLayouts(r)
			s.registerCollections(r)
			s.registerAssetOrganization(r)
			s.registerPaperEdits(r)
			s.registerScripts(r)
			s.registerStorySeries(r)
			s.registerMediaCandidateReviews(r)
			s.registerChangeSets(r)
			s.registerBrandKits(r)
			s.registerDelivery(r)
			s.registerProjectLifecycle(r)
			s.registerProjectTeam(r)
			s.registerUploads(r)
			r.Post("/dictation", s.dictate)
			r.Post("/projects", s.createProject)
			r.Get("/project-creation-requests/{operationID}", s.projectCreationReceipt)
			r.Post("/projects/import", s.importProject)
			r.Get("/projects/import-operations/{operationID}", s.archiveImportOperation)
			r.Get("/projects/{projectID}", s.project)
			r.Get("/projects/{projectID}/import-source", s.importSource)
			r.Post("/mcp", s.mcp)
			r.Get("/projects/{projectID}/branches", s.branches)
			r.Get("/projects/{projectID}/branches/{branchID}/diff", s.branchDiff)
			r.Get("/projects/{projectID}/checkpoints/{resourceID}", s.frozen("checkpoints"))
			r.Get("/projects/{projectID}/reviews/{resourceID}", s.frozen("review_rounds"))
			s.registerTextRevisions(r)
			s.registerProjectRecipes(r)
			s.registerPaperExisting(r)
			s.registerStoryOutline(r)
			s.registerFilm(r)
			s.registerComic(r)
			s.registerStoryMethodSource(r)
			s.registerStoryMethodExecution(r)
			s.registerNarrationMethod(r)
			s.registerCommandReceipts(r)
			s.registerNovelEpisodeProps(r)
			s.registerModelMetadata(r)
			s.registerConsoleObservations(r)
			r.Route("/developer/creative-team", func(r chi.Router) {
				s.registerCreativeTeamAdministration(r)
				s.registerCreativeTeamInsights(r)
			})
			r.Post("/projects/{projectID}/commands", s.command)
			r.Get("/projects/{projectID}/clips/{usageID}/picture-motion/commands/{commandID}", s.clipPictureMotionCommandReceipt)
			r.Get("/projects/{projectID}/clips/{usageID}/audio-detach", s.clipAudioDetachCheck)
			r.Get("/projects/{projectID}/clips/{usageID}/audio-detach/commands/{commandID}", s.clipAudioDetachCommandReceipt)
			r.Get("/projects/{projectID}/clips/{usageID}/audio-fades", s.clipAudioFadesCheck)
			r.Get("/projects/{projectID}/clips/{usageID}/audio-fades/commands/{commandID}", s.clipAudioFadesCommandReceipt)
			r.Get("/projects/{projectID}/events", s.events)
			r.Post("/projects/{projectID}/assets", s.upload)
			r.Get("/projects/{projectID}/export", s.export)
			r.Post("/projects/{projectID}/exports", s.createExport)
			r.Post("/projects/{projectID}/poster-export", s.exportPoster)
			r.Post("/projects/{projectID}/render", func(w http.ResponseWriter, r *http.Request) {
				if s.RenderHandler == nil {
					fail(w, r, domain.E("capability_unavailable", "视频渲染尚未配置，请先导出可编辑工程"))
					return
				}
				s.RenderHandler(w, r)
			})
			r.Post("/projects/{projectID}/render/{exportID}/cancel", s.cancelRenderV5)
			r.Post("/projects/{projectID}/render-legacy/{exportID}/cancel", s.cancelLegacyRender)
			r.Get("/projects/{projectID}/render/{exportID}/subtitles", s.fixedRenderSubtitles)
			r.Post("/projects/{projectID}/render-v6/{exportID}/cancel", s.cancelRenderV6)
			r.Get("/projects/{projectID}/render/{exportID}", func(w http.ResponseWriter, r *http.Request) {
				if s.RenderStatusHandler == nil {
					fail(w, r, domain.E("capability_unavailable", "视频渲染尚未配置"))
					return
				}
				s.RenderStatusHandler(w, r)
			})
			r.Get("/assets/{assetID}/file", s.assetFile)
			r.Get("/assets/{assetID}/waveform", s.assetWaveform)
			r.Get("/assets/{assetID}/usages", s.assetUsages)
			for _, resource := range []string{"entities", "board-items", "relations", "assets", "takes", "timelines", "clips", "captions", "checkpoints", "reviews", "history", "constraints"} {
				r.Get("/projects/{projectID}/"+resource, s.collection(resource))
			}
			r.Handle("/runtime/*", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if s.Runtime == nil {
					fail(w, r, domain.E("dependency_unavailable", "运行系统尚未启动"))
					return
				}
				// The runtime owns its router. Do not reuse chi's outer RoutePath,
				// which still contains /runtime and would bypass the stripped URL.
				child := r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, (*chi.Context)(nil)))
				http.StripPrefix("/api/v1/runtime", s.Runtime).ServeHTTP(w, child)
			}))
		})
	})
	return s
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.Router.ServeHTTP(w, r) }
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := r.Header.Get("Origin")
		if o != "" {
			if !s.AllowedOrigins[o] {
				fail(w, r, domain.E("forbidden", "此来源不在访问允许列表"))
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token, X-ORAFO-Workspace-ID, X-ORAFO-Actor-ID, Authorization, Last-Event-ID, Idempotency-Key, MCP-Protocol-Version")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Request-ID", middleware.GetReqID(r.Context()))
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Account metadata and one-time creation responses must not survive an
		// identity change in browser/proxy caches. Dedicated streams/files keep
		// their explicitly reviewed response policies.
		w.Header().Set("Cache-Control", "private, no-store")
		bearer := false
		token := ""
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			bearer = true
			token = strings.TrimPrefix(auth, "Bearer ")
		} else if c, e := r.Cookie("orafo_session"); e == nil {
			token = c.Value
		}
		ss, e := s.Store.Authenticate(r.Context(), token, bearer)
		if e != nil {
			w.Header().Set("Cache-Control", "private, no-store")
			fail(w, r, e)
			return
		}
		if !expectedPrincipalMatches(r, ss.Principal) {
			w.Header().Set("Cache-Control", "private, no-store")
			fail(w, r, domain.E("auth_scope_changed", "浏览器登录身份已变化，请重新核对当前账号和工作室；原请求没有继续执行"))
			return
		}
		ss.Token = token
		ss = s.projectSession(ss, bearer)
		if !bearer {
			// Renewing the stored row and the browser cookie keeps a login for 30 days
			// across API restarts. A renewal failure must not turn a valid login into a logout.
			_ = s.Store.TouchSession(r.Context(), token)
			s.setCookie(w, r, token)
		}
		if !bearer && r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			if subtle.ConstantTimeCompare([]byte(ss.CSRFToken), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				fail(w, r, domain.E("csrf_failed", "请求缺少有效 CSRF token，请重新加载工作室"))
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey, ss)))
	})
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2*1024*1024)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return domain.E("invalid_argument", "JSON 请求无效或包含未知字段")
	}
	if e := d.Decode(&struct{}{}); e != io.EOF {
		return domain.E("invalid_argument", "请求只能包含一个 JSON 对象")
	}
	return nil
}
func (s *Server) version(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ident := buildinfo.Snapshot()
	ident.PriceCatalog = pricelist.Version
	ident.Migration = "unavailable"
	ident.MigrationHead = ""
	if s != nil && s.Store != nil && s.Store.Pool != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		head, err := s.Store.MigrationHead(ctx)
		if err == nil {
			ident.Migration = "available"
			ident.MigrationHead = head
		}
	}
	respond(w, 200, ident)
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, r *http.Request, e error) {
	w.Header().Set("Cache-Control", "no-store")
	var de *domain.Error
	if !errors.As(e, &de) {
		var pe *pgconn.PgError
		if errors.As(e, &pe) {
			switch pe.Code {
			case "23503":
				de = domain.E("resource_in_use", "资源仍被引用或引用目标无效")
			case "23505":
				de = domain.E("conflict", "资源已存在，请刷新后重试")
			case "23514", "22P02", "22003", "23502":
				de = domain.E("invalid_argument", "字段类型、范围或资源引用不符合约束")
			}
		}
	}
	if de == nil {
		slog.Error("API request failed", "requestId", middleware.GetReqID(r.Context()), "error", e)
		de = domain.E("internal_error", "请求处理失败，可使用 requestId 查询日志")
	}
	status := 400
	switch de.Code {
	case "draft_revision_conflict":
		status = http.StatusConflict
	case "interview_package_changed", "interview_package_incomplete", "interview_method_completed", "interview_cover_changed", "interview_cover_review_required", "interview_cover_stopped", "interview_cover_unknown", "interview_cover_pending", "interview_audio_changed", "interview_draft_changed", "interview_review_required", "interview_method_adopted", "interview_method_expired", "interview_source_changed", "interview_source_unconfirmed", "interview_method_changed", "interview_adoption_changed", "interview_method_stopped", "interview_candidate_pending", "interview_adoption_required", "interview_model_stopped":
		status = http.StatusConflict
	case "interview_package_unavailable", "interview_cover_unavailable", "interview_audio_unavailable", "interview_record_unverifiable", "interview_model_unverifiable", "interview_source_unavailable":
		status = http.StatusServiceUnavailable
	case "long_video_cover_changed", "long_video_cover_pending", "long_video_cover_unknown", "long_video_cover_stopped", "long_video_cover_review_required", "long_video_variant_changed":
		status = http.StatusConflict
	case "long_video_cover_unavailable", "long_video_cover_unverifiable":
		status = http.StatusServiceUnavailable
	case "long_video_draft_changed", "long_video_review_required", "long_video_method_adopted", "long_video_method_expired", "long_video_source_changed", "long_video_method_changed", "long_video_adoption_changed", "long_video_method_stopped", "long_video_candidate_pending", "long_video_adoption_required", "long_video_model_stopped":
		status = http.StatusConflict
	case "long_video_record_unverifiable", "long_video_model_unverifiable":
		status = http.StatusServiceUnavailable
	case "comic_draft_changed", "comic_review_required", "comic_method_adopted", "comic_method_expired", "comic_source_changed", "comic_method_changed", "comic_adoption_changed", "comic_method_stopped", "comic_candidate_pending", "comic_adoption_required", "comic_model_stopped":
		status = http.StatusConflict
	case "comic_record_unverifiable", "comic_model_unverifiable":
		status = http.StatusServiceUnavailable
	case "picture_motion_edit_required", "picture_motion_extend_required":
		status = http.StatusConflict
	case "picture_motion_source_unsupported":
		status = http.StatusUnprocessableEntity
	case "picture_motion_budget_exceeded":
		status = http.StatusRequestEntityTooLarge
	case "audio_detach_changed":
		status = http.StatusConflict
	case "audio_detach_unsupported", "audio_detach_no_audio", "audio_detach_silent", "audio_detach_probe_required":
		status = http.StatusUnprocessableEntity
	case "audio_detach_limit":
		status = http.StatusRequestEntityTooLarge
	case "audio_detach_busy":
		status = http.StatusTooManyRequests
	case "waveform_source_changed":
		status = http.StatusConflict
	case "waveform_unsupported", "waveform_decode_failed":
		status = http.StatusUnprocessableEntity
	case "waveform_limit":
		status = http.StatusRequestEntityTooLarge
	case "waveform_busy":
		status = http.StatusTooManyRequests
	case "waveform_unavailable":
		status = http.StatusServiceUnavailable
	case "reference_video_conflict", "reference_video_review_changed", "reference_video_not_ready", "reference_video_source_changed", "reference_video_id_occupied", "reference_video_binding_corrupt", "reference_video_receipt_corrupt", "reference_video_evidence_changed", "reference_video_input_required", "reference_video_blocked", "reference_video_profile_changed", "command_rejected", "film_step_rejected", "film_source_changed", "film_step_conflict", "film_undo_required", "story_outline_rejected", "story_outline_changed", "story_outline_output_conflict", "story_outline_undo_required", "paper_existing_rejected", "paper_existing_changed", "paper_existing_source_changed", "paper_existing_companion_changed", "paper_existing_companion_conflict", "paper_existing_companion_required", "paper_existing_caption_conflict", "paper_existing_output_conflict", "paper_existing_undo_required", "recipe_rejected", "recipe_changed", "recipe_source_changed", "recipe_output_conflict", "text_revision_rejected", "text_revision_changed", "text_revision_blocked", "render_plan_rejected", "audio_render_rejected", "audio_render_changed", "render_plan_changed", "render_preview_not_ready":
		status = http.StatusConflict
	case "audio_render_unsupported", "render_plan_unsupported":
		status = http.StatusUnprocessableEntity
	case "render_plan_limit", "render_preview_budget":
		status = http.StatusRequestEntityTooLarge
	case "render_preview_busy":
		status = http.StatusTooManyRequests
	case "render_preview_not_found":
		status = http.StatusNotFound
	case "clip_overlap":
		status = http.StatusConflict
	case "audio_fades_changed", "audio_fades_retime_required", "audio_fades_extend_required", "audio_fades_edit_required", "audio_fades_command_required":
		status = http.StatusConflict
	case "audio_fades_unsupported", "audio_fades_no_audio":
		status = http.StatusUnprocessableEntity
	case "audio_fades_busy":
		status = http.StatusTooManyRequests
	case "audio_fades_limit":
		status = http.StatusRequestEntityTooLarge
	case "unsupported_rate_media", "rate_precision":
		status = http.StatusUnprocessableEntity
	case "command_receipt_unavailable", "delivery_receipt_unavailable", "film_receipt_unavailable", "story_outline_receipt_unavailable", "recipe_receipt_unavailable", "text_revision_receipt_unavailable", "audio_render_unavailable", "render_plan_unavailable", "render_preview_unavailable":
		status = http.StatusServiceUnavailable
	case "project_list_changed", "delivery_use_blocked", "delivery_use_incomplete", "usage_impact_stale", "search_cursor_stale", "search_evidence_stale", "source_changed", "anchor_changed", "source_unconfirmed", "brief_changed", "already_packaged", "project_production_paused":
		status = http.StatusConflict
	case "source_unavailable", "port_type_mismatch", "range_invalid", "invalid_reference", "control_unsupported", "delivery_incomplete", "delivery_review_required", "delivery_preparation_required":
		status = http.StatusUnprocessableEntity
	case "context_limit":
		status = http.StatusRequestEntityTooLarge
	case "unauthenticated", "auth_scope_changed":
		status = 401
		w.Header().Set("Cache-Control", "private, no-store")
	case "forbidden", "csrf_failed", "actor_mismatch", "scope_mismatch", "knowledge_permission_unavailable":
		status = 403
	case "not_found", "asset_missing", "not_implemented":
		status = 404
	case "redeem_unconfigured":
		status = http.StatusServiceUnavailable
	case "cache_authority_changed", "lease_required", "lease_lost", "lease_conflict", "lease_held", "lease_reserved", "presence_unavailable", "presence_conflict", "merge_conflict", "track_locked", "revision_conflict", "idempotency_conflict", "undo_conflict", "asset_metadata_preview_changed", "asset_metadata_undo_conflict", "constraint_violation", "resource_in_use", "conflict", "animation_busy", "already_configured", "project_archived", "checksum_mismatch", "immutable_conflict", "last_owner", "already_member", "invitation_used", "invitation_revoked", "invitation_expired":
		status = 409
	case "asset_reference_response_limit", "asset_use_limit", "file_too_large":
		status = 413
	case "credits_insufficient":
		status = 402
	case "price_unavailable":
		status = 409
	case "rate_limited":
		status = 429
	case "research_source_unverified", "character_method_unavailable", "method_configuration_unavailable", "asset_reference_scan_unavailable", "project_list_unavailable", "delivery_use_unavailable", "asset_use_unavailable", "usage_impact_unavailable", "search_source_unavailable", "capability_unavailable", "dependency_unavailable", "media_probe_failed", "storage_unavailable", "storage_credentials", "storage_config":
		status = 503
	case "archive_import_unconfirmed":
		status = 503
	case "internal_error", "creation_receipt_invalid":
		status = 500
	}
	body := domain.DecodeRow(de)
	body["requestId"] = middleware.GetReqID(r.Context())
	respond(w, status, body)
}
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	if !s.claimPasswordNetwork(w, r) {
		return
	}
	ss, e := s.Store.Setup(r.Context(), b.Name, b.Password)
	if e != nil {
		fail(w, r, e)
		return
	}
	s.setCookie(w, r, ss.Token)
	respond(w, 201, s.projectSession(ss, false))
}
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	if !s.claimPasswordNetwork(w, r) {
		return
	}
	ss, e := s.Store.Register(r.Context(), b.Name, b.Password)
	if e != nil {
		fail(w, r, e)
		return
	}
	s.setCookie(w, r, ss.Token)
	respond(w, 201, s.projectSession(ss, false))
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name        string `json:"name"`
		Password    string `json:"password"`
		WorkspaceID string `json:"workspaceId"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	if !s.claimPasswordNetwork(w, r) {
		return
	}
	ss, e := s.Store.LoginWorkspace(r.Context(), b.Name, b.Password, b.WorkspaceID)
	if e != nil {
		fail(w, r, e)
		return
	}
	s.setCookie(w, r, ss.Token)
	respond(w, 200, s.projectSession(ss, false))
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie("orafo_session"); e == nil {
		s.Store.Logout(r.Context(), c.Value)
	}
	s.clearCookie(w, r)
	respond(w, 200, domain.Row{"signedOut": true})
}
func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.ListProjects(r.Context(), p)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"projects": v})
}
func (s *Server) project(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.SnapshotBranch(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) collection(resource string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.SnapshotBranch(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		all := domain.DecodeRow(v)
		key := resource
		if resource == "board-items" {
			key = "boardItems"
		}
		if resource == "timelines" {
			respond(w, 200, domain.Row{"items": []domain.Row{v.Timeline}})
			return
		}
		respond(w, 200, domain.Row{"items": all[key]})
	}
}
func (s *Server) command(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var c domain.Command
	if e := decodeTextAwareCommand(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	if c.ProjectID != chi.URLParam(r, "projectID") {
		fail(w, r, domain.E("scope_mismatch", "URL 项目与命令项目不一致"))
		return
	}
	if strings.HasPrefix(c.Type, "asset.") {
		fail(w, r, domain.E("forbidden", "素材登记仅接受经过文件验证的上传入口"))
		return
	}
	v, e := s.Store.Execute(s.storyOutlineContext(s.projectRecipeContext(s.clipAudioFadesContext(s.clipAudioDetachContext(r.Context(), c)))), p, c)
	if c.Type == "content.revision.apply" || c.Type == "content.revision.undo" || c.Type == domain.ProjectRecipeCommand || c.Type == domain.PaperExistingApply || c.Type == domain.PaperExistingUndo || c.Type == domain.StoryOutlineApply || c.Type == domain.StoryOutlineUndo {
		if authErr := s.textRevisionFreshReply(r); authErr != nil {
			fail(w, r, authErr)
			return
		}
	}
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	project := chi.URLParam(r, "projectID")
	if e := s.Store.CheckProject(r.Context(), p, project); e != nil {
		fail(w, r, e)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, assets.MaxUpload+1024*1024)
	if e := r.ParseMultipartForm(8 * 1024 * 1024); e != nil {
		fail(w, r, domain.E("file_too_large", "文件上传失败或超过 100 MB"))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, h, e := r.FormFile("file")
	if e != nil {
		fail(w, r, domain.E("invalid_argument", "请选择 file 文件"))
		return
	}
	defer f.Close()
	op := r.Header.Get("Idempotency-Key")
	if op == "" {
		op = domain.ID()
	}
	if purpose := r.FormValue("purpose"); purpose != "" {
		if purpose != "mask" || r.FormValue("entityId") != "" {
			fail(w, r, domain.E("invalid_argument", "辅助上传只接受 purpose=mask、sourceAssetId，不接受 entityId"))
			return
		}
		asset, e := s.Assets.RegisterUploadAuxiliaryInBranch(r.Context(), p, project, r.FormValue("branchId"), r.FormValue("sourceAssetId"), op, h.Filename, f)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 201, domain.Row{"asset": asset, "take": nil, "entityId": nil})
		return
	}
	asset, take, e := s.Assets.RegisterUploadOperationInBranch(r.Context(), p, project, r.FormValue("branchId"), r.FormValue("entityId"), op, h.Filename, h.Header.Get("Content-Type"), f)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 201, domain.Row{"asset": asset, "take": take, "entityId": take.EntityID})
}
func (s *Server) assetFile(w http.ResponseWriter, r *http.Request) {
	w = &privateAssetFileWriter{ResponseWriter: w}
	p, _ := Principal(r)
	a, e := s.Store.Asset(r.Context(), p, chi.URLParam(r, "assetID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	path, e := s.Assets.Resolve(r.Context(), p, chi.URLParam(r, "assetID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	f, e := os.Open(path)
	if e != nil {
		fail(w, r, domain.E("not_found", "素材文件缺失，请检查数据目录或从备份恢复"))
		return
	}
	defer f.Close()
	stat, e := f.Stat()
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	kind := domain.String(a, "mime_type")
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": domain.String(a, "name")}))
	if kind == "image/svg+xml" || kind == "text/html" || kind == "application/xhtml+xml" || strings.HasPrefix(kind, "text/xml") || strings.HasPrefix(kind, "application/xml") {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": domain.String(a, "name")}))
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("ETag", "\""+domain.String(a, "sha256")+"\"")
	http.ServeContent(w, r, domain.String(a, "name"), stat.ModTime(), f)
}
func (s *Server) assetUsages(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	id := chi.URLParam(r, "assetID")
	if _, e := s.Store.Asset(r.Context(), p, id); e != nil {
		fail(w, r, e)
		return
	}
	rr, e := s.Store.Pool.Query(r.Context(), `SELECT t.entity_id,t.id,c.id,c.timeline_id FROM takes t LEFT JOIN clips c ON c.take_id=t.id WHERE t.asset_id=$1`, id)
	if e != nil {
		fail(w, r, e)
		return
	}
	defer rr.Close()
	items := []domain.Row{}
	for rr.Next() {
		var entity, take string
		var clip, timeline *string
		if e = rr.Scan(&entity, &take, &clip, &timeline); e != nil {
			fail(w, r, e)
			return
		}
		items = append(items, domain.Row{"entityId": entity, "takeId": take, "clipId": clip, "timelineId": timeline})
	}
	respond(w, 200, domain.Row{"items": items})
}
func (s *Server) tokens(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	rr, e := s.Store.Pool.Query(r.Context(), `SELECT id,name,scope,expires_at,revoked_at,created_at FROM access_tokens WHERE user_id=$1 AND workspace_id=$2 ORDER BY created_at DESC`, p.UserID, p.WorkspaceID)
	if e != nil {
		fail(w, r, e)
		return
	}
	defer rr.Close()
	items := []domain.Row{}
	for rr.Next() {
		var id, name, scope string
		var expires time.Time
		var created time.Time
		var revoked *time.Time
		if e = rr.Scan(&id, &name, &scope, &expires, &revoked, &created); e != nil {
			fail(w, r, e)
			return
		}
		items = append(items, domain.Row{"id": id, "name": name, "scope": scope, "expiresAt": expires, "revokedAt": revoked, "createdAt": created})
	}
	if e = rr.Err(); e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": items})
}
func (s *Server) issueToken(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var b struct {
		Name            string          `json:"name"`
		Scope           string          `json:"scope"`
		ClientRequestID json.RawMessage `json:"clientRequestId"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	ids, e := managementClientRequestIDs(b.ClientRequestID)
	if e != nil {
		fail(w, r, e)
		return
	}
	v, e := s.Store.IssueToken(r.Context(), p, b.Name, b.Scope, ids...)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 201, v)
}
func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	revoked, e := s.Store.RevokeToken(r.Context(), p, chi.URLParam(r, "tokenID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"revoked": revoked})
}
func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.AccessToken(r.Context(), p, chi.URLParam(r, "tokenID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	id := chi.URLParam(r, "projectID")
	if e := s.Store.CheckProject(r.Context(), p, id); e != nil {
		fail(w, r, e)
		return
	}
	cursor := r.Header.Get("Last-Event-ID")
	if cursor == "" {
		cursor = r.URL.Query().Get("cursor")
	}
	seq := int64(0)
	if cursor != "" {
		n, e := strconv.ParseInt(cursor, 10, 64)
		if e != nil || n < 0 {
			fail(w, r, domain.E("invalid_argument", "事件游标无效"))
			return
		}
		seq = n
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, r, domain.E("internal_error", "SSE 不受支持"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	ticker := time.NewTicker(700 * time.Millisecond)
	defer ticker.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		ss, ok := Session(r)
		if !ok {
			return
		}
		if _, e := s.Store.Authenticate(r.Context(), ss.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")); e != nil {
			return
		}
		if e := s.Store.CheckProject(r.Context(), p, id); e != nil {
			return
		}
		rr, e := s.Store.Events(r.Context(), id, seq)
		if e != nil {
			return
		}
		for _, event := range rr {
			if _, e = fmt.Fprintf(w, "id: %d\nevent: change\ndata: %s\n\n", event.Seq, event.Payload); e != nil {
				return
			}
			seq = event.Seq
		}
		flusher.Flush()
		// Drain a durable backlog without inserting a polling delay between pages.
		// The next iteration still checks the session and project access before reading.
		if len(rr) > 0 {
			continue
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		case <-heartbeat.C:
			fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}
