package main

import (
	"bytes"
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/client"
	"io"
	"net/http"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
	"orafo/internal/media"
	"orafo/internal/transcription"
	"os"
)

// Runtime wiring is kept separate from the API process lifecycle.
func configureRuntime(ctx context.Context, api *httpapi.Server, store *data.Store, assetService *assets.Service) error {
	address := os.Getenv("TEMPORAL_ADDRESS")
	if address == "" {
		address = "127.0.0.1:7239"
	}
	namespace := os.Getenv("TEMPORAL_NAMESPACE")
	if namespace == "" {
		namespace = "default"
	}
	temporalClient, err := client.NewLazyClient(client.Options{HostPort: address, Namespace: namespace})
	if err != nil {
		temporalClient = nil
	}
	svc := harness.NewService(store.Pool, temporalClient, gateway.FromEnv())
	svc.SetScriptSetterApplier(func(r *http.Request, in data.ScriptSetterApplyRequest) (data.ScriptSetterApplication, error) {
		p, ok := httpapi.Principal(r)
		if !ok {
			return data.ScriptSetterApplication{}, domain.E("forbidden", "需要当前登录身份")
		}
		return store.ApplyScriptSetterCandidate(r.Context(), p, in)
	}, func(r *http.Request, in data.ScriptSetterApplyRequest) (data.ScriptSetterApplication, error) {
		p, ok := httpapi.Principal(r)
		if !ok {
			return data.ScriptSetterApplication{}, domain.E("forbidden", "需要当前登录身份")
		}
		return store.ReadScriptSetterApplication(r.Context(), p, in)
	})
	svc.SetDramaDirectorAdopter(func(r *http.Request, p harness.ProductionPlan, artifact string) (data.DramaDirectorCandidate, error) {
		principal, ok := httpapi.Principal(r)
		if !ok {
			return data.DramaDirectorCandidate{}, domain.E("forbidden", "需要当前登录身份")
		}
		return store.ReadDramaDirectorCandidate(r.Context(), principal, p.Scope.ProjectID, p.ID, artifact)
	}, func(r *http.Request, p harness.ProductionPlan, artifact string, in data.DramaDirectorAdoptionRequest) (domain.Result, error) {
		principal, ok := httpapi.Principal(r)
		if !ok {
			return domain.Result{}, domain.E("forbidden", "需要当前登录身份")
		}
		return store.AdoptDramaDirectorCandidate(r.Context(), principal, p.Scope.ProjectID, p.ID, artifact, in)
	}, func(r *http.Request, p harness.ProductionPlan, artifact, command string) (domain.Result, error) {
		principal, ok := httpapi.Principal(r)
		if !ok {
			return domain.Result{}, domain.E("forbidden", "需要当前登录身份")
		}
		return store.ReadDramaDirectorAdoption(r.Context(), principal, p.Scope.ProjectID, p.ID, artifact, command)
	})
	svc.SetDramaScriptAdopter(func(r *http.Request, p harness.ProductionPlan, artifact string, in data.DramaScriptAdoptionRequest) (domain.Result, error) {
		principal, ok := httpapi.Principal(r)
		if !ok {
			return domain.Result{}, domain.E("forbidden", "需要当前登录身份")
		}
		return store.AdoptDramaCandidate(r.Context(), principal, p.Scope.ProjectID, p.ID, artifact, in)
	}, func(r *http.Request, p harness.ProductionPlan, artifact, command string) (domain.Result, error) {
		principal, ok := httpapi.Principal(r)
		if !ok {
			return domain.Result{}, domain.E("forbidden", "需要当前登录身份")
		}
		return store.ReadDramaCandidateAdoption(r.Context(), principal, p.Scope.ProjectID, p.ID, artifact, command)
	})
	svc.SandboxClient = harness.SandboxClientFromEnv()
	svc.PythonSandboxClient = harness.PythonSandboxClientFromEnv()
	svc.PythonSandboxProfileDigest = os.Getenv("ORAFO_PYTHON_SANDBOX_PROFILE_DIGEST")
	svc.WebReadRuntime, err = harness.NewWebReadRuntimeFromEnv(svc.Repo)
	if err != nil {
		return err
	}
	svc.CollaborationTools = harness.NewExecutionCollaborationTools(svc.Repo, svc.WebReadRuntime, svc.PythonSandboxProfileDigest)
	imageCap, err := harness.ParseDevImageCap(os.Getenv("ORAFO_DEV_CAP_IMAGES"))
	if err != nil {
		return err
	}
	svc.DevImageCap = imageCap
	api.DomainMethods = svc
	api.Gateway = svc.Gateway
	if err := api.ConfigureProductVisualMethods(ctx, os.Getenv("ORAFO_PRODUCT_VISUAL_RENDERER_DIR"), os.Getenv("ORAFO_PRODUCT_VISUAL_RENDERER_PROFILE_DIGEST")); err != nil {
		return err
	}
	if err := api.ConfigureComicRenderer(ctx, os.Getenv("ORAFO_COMIC_RENDERER_DIR"), os.Getenv("ORAFO_COMIC_RENDERER_PROFILE_DIGEST")); err != nil {
		return err
	}
	if err := api.ConfigureSeriesAdaptationMethods(); err != nil {
		return err
	}
	svc.Repo.NarrationAssets = assetService
	svc.Repo.InterviewMediaVerifier = media.InterviewSourceVerifier(assetService)
	svc.Repo.LongVideoMediaVerifier = media.LongVideoSourceVerifier(assetService)
	if api.ProductVisualMethods != nil {
		api.LongVideoMethods = &harness.LongVideoLocal{Repo: svc.Repo, Store: store, Assets: assetService, Renderer: api.ProductVisualMethods.Renderer, SourceArchiveBuilder: api.ProductVisualMethods.SourceArchiveBuilder}
	}
	svc.Repo.NarrationAudioVerifier = media.NarrationSourceVerifier(assetService)
	configureHarnessTextRevision(svc, store)
	api.StoryOutlineResolver = configureHarnessStoryOutline(svc, store)
	svc.Repo.ConfigureFilmStore()
	svc.Repo.CharacterImageVerifier = assetService.VerifyCharacterMethodImage
	svc.Repo.ResearchTextLoader = assetService.LoadResearchMethodText
	svc.SetExperimentSink(func(c context.Context, run harness.Run, operation string, file gateway.Artifact) (string, error) {
		p := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}
		if err := store.Pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&p.Role); err != nil {
			return "", err
		}
		if p.Role != "owner" && p.Role != "editor" {
			return "", &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "当前身份不能转存实验结果"}
		}
		provenance := domain.Row{}
		for key, value := range file.Provenance {
			provenance[key] = value
		}
		if source, ok := provenance["sourceProjectId"].(string); ok {
			if err := store.CheckProject(c, p, source); err != nil {
				return "", err
			}
		}
		asset, take, err := assetService.RegisterOperationInBranchWithProvenance(c, p, run.Scope.ProjectID, run.Scope.BranchID, "", operation, file.Name, file.MIME, bytes.NewReader(file.Data), provenance)
		if err != nil {
			return "", err
		}
		if take.ID != "" {
			return "take:" + take.ID, nil
		}
		return "asset:" + asset.ID, nil
	})
	svc.SetBriefLoader(func(c context.Context, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		return store.ResolveBriefInputs(c, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	})
	svc.SetBriefLoaderTx(func(c context.Context, tx pgx.Tx, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		return data.ResolveBriefInputsAuthorizedTx(c, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	})
	configureHarnessAccess(svc, store)
	configureRunDiagnosticsAccess(svc, api)
	svc.SetDramaDeveloperAuthorize(func(r *http.Request) error {
		ss, ok := httpapi.Session(r)
		if !ok {
			return &harness.RuntimeError{Code: "MISSING_AUTH", Message: "专业岗位需要已登录会话"}
		}
		if ss.Principal.TokenScope != "" {
			return &harness.RuntimeError{Code: "NO_PERMISSION", Message: "专业岗位不接受限定范围令牌"}
		}
		if !ss.Developer {
			return &harness.RuntimeError{Code: "NO_PERMISSION", Message: "专业岗位运行仅向当前登录的开发者开放"}
		}
		return nil
	})
	svc.SetAssetLoader(func(c context.Context, scope harness.Scope, assetID string) ([]byte, error) {
		p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
		if err := store.CheckProject(c, p, scope.ProjectID); err != nil {
			return nil, err
		}
		asset, err := store.Asset(c, p, assetID)
		if err != nil {
			return nil, err
		}
		if domain.String(asset, "project_id") != scope.ProjectID {
			origin, err := harness.AuthorizeShotPropAsset(c, store.Pool, scope, assetID)
			if err != nil || origin != domain.String(asset, "project_id") {
				return nil, &harness.RuntimeError{Code: "EDIT_ASSET_SCOPE", Message: "Asset has no current verified shot prop source"}
			}
			if err := store.CheckProject(c, p, origin); err != nil {
				return nil, err
			}
		}
		filePath, err := assetService.Resolve(c, p, assetID)
		if err != nil {
			return nil, err
		}
		file, err := os.Open(filePath)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		content, err := io.ReadAll(io.LimitReader(file, (48<<20)+1))
		if err != nil {
			return nil, err
		}
		if len(content) > 48<<20 {
			return nil, &harness.RuntimeError{Code: "IMAGE_INPUT_TOO_LARGE", Message: "Image input exceeds 48 MiB"}
		}
		return content, nil
	})
	api.Runtime = svc.Handler()
	go svc.DispatchLoop(ctx)
	go svc.ProductionDispatchLoop(ctx)
	if temporalClient != nil {
		go transcription.DispatchLoop(ctx, store, temporalClient)
		go func() { <-ctx.Done(); temporalClient.Close() }()
	}
	return nil
}

// Kept apart from process/dispatch lifecycle so the exact production gates can
// be exercised through authenticated HTTP and the real inner chi router.
func configureHarnessAccess(svc *harness.Service, store *data.Store) {
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := httpapi.Principal(r)
		if !ok {
			return "", "", &harness.RuntimeError{Code: "UNAUTHORIZED", Message: "Verified session required"}
		}
		if (p.Role != "owner" && p.Role != "editor") || p.TokenScope == "read" {
			// Only the already-matched private metadata endpoint may proceed
			// under read authority. Never infer this exception from raw URL text.
			route := chi.RouteContext(r.Context())
			privateArchive := p.TokenScope == "" && r.Header.Get("Authorization") == "" && r.Method == http.MethodPost && route != nil && route.RoutePattern() == "/node-conversations/{threadID}/archive-operations"
			if r.Method != http.MethodGet && !privateArchive {
				return "", "", &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "Read-only access cannot start production or alter memories"}
			}
		}
		return p.WorkspaceID, p.UserID, nil
	})
	svc.SetProjectAccess(func(c context.Context, workspace, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: workspace, UserID: actor}, project)
	})
}

// Only original diagnostics uses this fresh cookie authority. Existing
// professional routes keep their separately reviewed authorization contract.
func configureRunDiagnosticsAccess(svc *harness.Service, api *httpapi.Server) {
	svc.SetRunDiagnosticsAuthorize(api.AuthorizeRunDiagnostics)
}
