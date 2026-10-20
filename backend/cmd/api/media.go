package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/client"
	"io"
	"net/http"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/httpapi"
	"orafo/internal/media"
	"os"
	"time"
)

// An uncertain lookup must not authorize a client to re-submit an old export.
// Keep database details private and reserve not_found for a completed empty read.
func renderStatusQueryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("not_found", "找不到这份交付")
	}
	return domain.E("render_plan_unavailable", "原交付暂不可核验，请保留原任务稍后查询")
}

func configureMedia(ctx context.Context, api *httpapi.Server, store *data.Store, assetService *assets.Service) {
	go func() { <-ctx.Done(); api.Media.Close() }()
	address := os.Getenv("TEMPORAL_ADDRESS")
	if address == "" {
		address = "127.0.0.1:7239"
	}
	namespace := os.Getenv("TEMPORAL_NAMESPACE")
	if namespace == "" {
		namespace = "default"
	}
	tc, _ := client.NewLazyClient(client.Options{HostPort: address, Namespace: namespace})
	if tc != nil {
		go func() { <-ctx.Done(); tc.Close() }()
		go media.DispatchLoop(ctx, store, tc)
	}
	configureAudioDelivery(api, tc)
	configureRenderV5(api, tc)
	configureRenderV6(api, tc)
	api.RenderHandler = func(w http.ResponseWriter, r *http.Request) {
		p, ok := httpapi.Principal(r)
		if !ok {
			return
		}
		if (p.Role != "owner" && p.Role != "editor") || p.TokenScope == "read" {
			httpapi.Fail(w, r, domain.E("forbidden", "需要编辑权限才能创建交付"))
			return
		}
		var request struct {
			ID                 string `json:"id"`
			SchemaVersion      int    `json:"schemaVersion,omitempty"`
			ExpectedPlanDigest string `json:"expectedPlanDigest,omitempty"`
			BranchID           string `json:"branchId"`
			Mode               string `json:"mode"`
			Width              int    `json:"width"`
			Height             int    `json:"height"`
		}
		var rawRequest bytes.Buffer
		d := json.NewDecoder(io.TeeReader(http.MaxBytesReader(w, r.Body, 8192), &rawRequest))
		d.DisallowUnknownFields()
		if e := d.Decode(&request); e != nil {
			httpapi.Fail(w, r, domain.E("invalid_argument", "导出请求格式无效"))
			return
		}
		if e := d.Decode(&struct{}{}); e != io.EOF {
			httpapi.Fail(w, r, domain.E("invalid_argument", "请求只能包含一个 JSON 对象"))
			return
		}
		if (request.SchemaVersion == 3 || request.SchemaVersion == 4 || request.SchemaVersion == 5 || request.SchemaVersion == 6) && (!uniqueRenderV3Request(rawRequest.Bytes()) || !domain.ValidID(request.ID)) {
			httpapi.Fail(w, r, domain.E("invalid_argument", "v3/v4/v5/v6 导出必须包含不重复的固定请求身份"))
			return
		}
		if request.ID == "" {
			request.ID = domain.ID()
		}
		if !domain.ValidID(request.ID) {
			httpapi.Fail(w, r, domain.E("invalid_argument", "无效的导出身份"))
			return
		}
		if request.Width == 0 {
			request.Width = 1280
		}
		if request.Height == 0 {
			request.Height = 720
		}
		if request.Mode == "" {
			request.Mode = "final"
		}
		if request.SchemaVersion != 0 && request.SchemaVersion != 2 && request.SchemaVersion != 3 && request.SchemaVersion != 4 && request.SchemaVersion != 5 && request.SchemaVersion != 6 {
			httpapi.Fail(w, r, domain.E("render_plan_unsupported", "只支持明确版本 2、3、4、5 或 6 渲染计划"))
			return
		}
		if (request.SchemaVersion == 3 || request.SchemaVersion == 4 || request.SchemaVersion == 5 || request.SchemaVersion == 6) && (!domain.ValidSHA256(request.ExpectedPlanDigest) || !domain.ValidID(request.BranchID)) {
			httpapi.Fail(w, r, domain.E("invalid_argument", "v3/v4/v5/v6 导出必须指定固定方案与完整计划摘要"))
			return
		}
		if request.ExpectedPlanDigest != "" && !domain.ValidSHA256(request.ExpectedPlanDigest) {
			httpapi.Fail(w, r, domain.E("invalid_argument", "计划摘要无效"))
			return
		}
		project := chi.URLParam(r, "projectID")
		if request.BranchID == "" {
			snap, e := store.SnapshotBranch(r.Context(), p, project, "")
			if e != nil {
				httpapi.Fail(w, r, e)
				return
			}
			request.BranchID = snap.Project.BranchID
		}
		identity := data.RenderRequestIdentity{BranchID: request.BranchID, Mode: request.Mode, Width: request.Width, Height: request.Height, ExpectedPlanDigest: request.ExpectedPlanDigest}
		if request.SchemaVersion == 6 {
			api.AcceptRenderV6Request(w, r, rawRequest.Bytes())
			return
		}
		if request.SchemaVersion == 5 {
			api.AcceptRenderV5(w, r, request.ID, identity)
			return
		}
		var prior *data.ExistingRender
		var e error
		if request.SchemaVersion == 4 {
			prior, e = store.FindRenderRequestV4(r.Context(), p, project, request.ID, identity)
		} else if request.SchemaVersion == 3 {
			prior, e = store.FindRenderRequestV3(r.Context(), p, project, request.ID, identity)
		} else {
			prior, e = store.FindRenderRequest(r.Context(), p, project, request.ID, identity)
		}
		if e != nil {
			httpapi.Fail(w, r, e)
			return
		}
		reply := func(v data.ExistingRender) {
			body := domain.DecodeRow(v)
			body["statusUrl"] = "/api/v1/projects/" + project + "/render/" + v.ID
			w.Header().Set("Cache-Control", "no-store")
			httpapi.Respond(w, 202, body)
		}
		if prior != nil {
			reply(*prior)
			return
		}
		if tc == nil {
			httpapi.Fail(w, r, domain.E("dependency_unavailable", "持久任务服务不可用"))
			return
		}
		health, done := context.WithTimeout(r.Context(), 2*time.Second)
		_, e = tc.CheckHealth(health, &client.CheckHealthRequest{})
		done()
		if e != nil {
			httpapi.Fail(w, r, domain.E("dependency_unavailable", "无法连接 Temporal"))
			return
		}
		if request.SchemaVersion == 4 {
			snap, plan, er := api.Media.CompileV4(r.Context(), p, project, request.BranchID, media.Options{Mode: request.Mode, Width: request.Width, Height: request.Height})
			if er != nil {
				httpapi.Fail(w, r, er)
				return
			}
			accepted, er := store.AcceptRenderPlanV4(r.Context(), p, request.ID, snap, plan, identity)
			if er != nil {
				httpapi.Fail(w, r, er)
				return
			}
			reply(accepted)
			return
		}
		if request.SchemaVersion == 3 {
			snap, plan, er := api.Media.CompileV3(r.Context(), p, project, request.BranchID, media.Options{Mode: request.Mode, Width: request.Width, Height: request.Height})
			if er != nil {
				httpapi.Fail(w, r, er)
				return
			}
			accepted, er := store.AcceptRenderPlanV3(r.Context(), p, request.ID, snap, plan, identity)
			if er != nil {
				httpapi.Fail(w, r, er)
				return
			}
			reply(accepted)
			return
		}
		snap, plan, e := api.Media.Compile(r.Context(), p, project, request.BranchID, media.Options{Mode: request.Mode, Width: request.Width, Height: request.Height})
		if e != nil {
			httpapi.Fail(w, r, e)
			return
		}
		accepted, e := store.AcceptRenderPlan(r.Context(), p, request.ID, snap, plan, identity)
		if e != nil {
			httpapi.Fail(w, r, e)
			return
		}
		reply(accepted)
	}
	api.RenderStatusHandler = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		p, ok := httpapi.Principal(r)
		if !ok {
			return
		}
		projectID := chi.URLParam(r, "projectID")
		if e := store.CheckProject(r.Context(), p, projectID); e != nil {
			httpapi.Fail(w, r, e)
			return
		}
		id := chi.URLParam(r, "exportID")
		if !domain.ValidID(id) {
			httpapi.Fail(w, r, domain.E("invalid_argument", "无效导出身份"))
			return
		}
		var state, assetID, errorText string
		var version string
		if e := store.Pool.QueryRow(r.Context(), `SELECT COALESCE(options->>'schemaVersion','') FROM media_exports WHERE id=$1 AND project_id=$2 AND workspace_id=$3 UNION ALL SELECT '5' FROM render_plan_v5_admissions WHERE id=$1 AND project_id=$2 AND workspace_id=$3 UNION ALL SELECT '6' FROM render_plan_v6_admissions WHERE id=$1 AND project_id=$2 AND workspace_id=$3 LIMIT 1`, id, projectID, p.WorkspaceID).Scan(&version); e != nil {
			httpapi.Fail(w, r, renderStatusQueryError(e))
			return
		}
		if version == "6" {
			api.ReadRenderV6(w, r)
			return
		}
		if version == "5" {
			result, e := store.RenderReceiptV5(r.Context(), p, projectID, id)
			if e != nil {
				httpapi.Fail(w, r, e)
				return
			}
			httpapi.Respond(w, 200, result)
			return
		}
		var report []byte
		var planDigest, branchID string
		var revision int64
		e := store.Pool.QueryRow(r.Context(), `SELECT state,COALESCE(asset_id::text,''),error,COALESCE(report,'{}'::jsonb),(snapshot->'project'->>'revision')::bigint,COALESCE(options->'renderPlan'->>'planDigest',''),COALESCE(snapshot->'project'->>'branchId','') FROM media_exports WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND COALESCE(options->>'kind','')<>'audio-render'`, id, p.WorkspaceID, projectID).Scan(&state, &assetID, &errorText, &report, &revision, &planDigest, &branchID)
		if e != nil {
			httpapi.Fail(w, r, renderStatusQueryError(e))
			return
		}
		result := domain.Row{"id": id, "status": state, "error": errorText, "snapshotRevision": revision, "report": json.RawMessage(report)}
		if planDigest != "" {
			result["planDigest"] = planDigest
		}
		if branchID != "" {
			result["branchId"] = branchID
		}
		if state == "succeeded" {
			result["assetId"] = assetID
			result["url"] = "/api/v1/assets/" + assetID + "/file"
		}
		if e = store.CheckProject(r.Context(), p, projectID); e != nil {
			httpapi.Fail(w, r, e)
			return
		}
		httpapi.Respond(w, 200, result)
	}
}
