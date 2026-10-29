package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

func (s *Service) imageBatchRoutes(router chi.Router) {
	router.Post("/image-batches", s.createImageBatch)
	router.Get("/image-batches/{batchID}", s.getImageBatch)
}
func writeImageBatchError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "private, no-store")
	err = runtimeDomainError(err)
	var re *RuntimeError
	if (!errors.As(err, &re) && !errors.Is(err, pgx.ErrNoRows)) || re != nil && (re.Code == "IMAGE_BATCH_UNAVAILABLE" || re.Code == "AUTH_UNAVAILABLE") {
		writeJSON(w, 503, map[string]any{"error": map[string]any{"code": "IMAGE_BATCH_UNAVAILABLE", "message": imageBatchUnavailable().Error()}})
		return
	}
	writeError(w, err)
}
func (s *Service) writeImageBatch(w http.ResponseWriter, r *http.Request, scope Scope, status int, receipt ImageBatchReceipt) {
	if err := s.checkStoryOutlineScope(r, scope, false); err != nil {
		writeImageBatchError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, status, receipt)
}
func (s *Service) createImageBatch(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		writeImageBatchError(w, imageBatchError("IMAGE_BATCH_INVALID", "批次提交不接受查询参数"))
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil || !utf8.Valid(raw) {
		writeImageBatchError(w, imageBatchError("IMAGE_BATCH_INVALID", "批次原请求不完整或超限"))
		return
	}
	canonical, err := canonicalImageBatchJSON(raw)
	if err != nil {
		writeImageBatchError(w, imageBatchError("IMAGE_BATCH_INVALID", err.Error()))
		return
	}
	if err = validateImageBatchWire(canonical); err != nil {
		writeImageBatchError(w, err)
		return
	}
	var in ImageBatchCreateRequest
	d := json.NewDecoder(bytes.NewReader(canonical))
	d.DisallowUnknownFields()
	if err = d.Decode(&in); err != nil {
		writeImageBatchError(w, imageBatchError("IMAGE_BATCH_INVALID", err.Error()))
		return
	}
	if err = validateImageBatchRequest(in); err != nil {
		writeImageBatchError(w, err)
		return
	}
	ws, actor, err := s.access(r, in.ProjectID)
	if err != nil {
		writeImageBatchError(w, err)
		return
	}
	scope := Scope{WorkspaceID: ws, ActorID: actor, ProjectID: in.ProjectID, BranchID: in.BranchID, ObjectIDs: []string{in.TargetObjectID}}
	if err = s.checkStoryOutlineScope(r, scope, true); err != nil {
		writeImageBatchError(w, err)
		return
	}
	// Original legitimate replay precedes new prices, tier and mutable source.
	digest := imageHash(canonical)
	if old, err := s.Repo.ImageBatch(r.Context(), scope, in.BatchID); err == nil {
		if old.RequestDigest != digest {
			writeImageBatchError(w, imageBatchError("IDEMPOTENCY_CONFLICT", "原批次身份已绑定不同的完整请求"))
			return
		}
		s.writeImageBatch(w, r, scope, 202, old)
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		writeImageBatchError(w, err)
		return
	}
	runs := make([]Run, 0, len(in.Items))
	var unit pricelist.Quote
	for _, item := range in.Items {
		run, q, err := s.prepareImageBatchRun(r.Context(), scope, item)
		if err != nil {
			writeImageBatchError(w, err)
			return
		}
		if len(runs) > 0 && q != unit {
			writeImageBatchError(w, imageBatchError("IMAGE_BATCH_QUOTE_CONFLICT", "本批图片报价不一致，整批未提交"))
			return
		}
		unit = q
		runs = append(runs, run)
	}
	quote := QuotePreviewResult{Version: unit.Version, Credits: unit.Credits * int64(len(runs)), Lines: []QuoteLine{{SKU: unit.SKU, Model: unit.Model, Calls: len(runs), PerCall: unit.Credits, Credits: unit.Credits * int64(len(runs))}}}
	if !reflect.DeepEqual(quote, in.ExpectedQuote) {
		writeImageBatchError(w, imageBatchError("IMAGE_BATCH_QUOTE_CONFLICT", "本批原展示报价或模型已变化，请重新核对；整批未提交"))
		return
	}
	receipt := ImageBatchReceipt{SchemaVersion: 1, BatchID: in.BatchID, RequestDigest: digest, State: "accepted", Request: canonical, Quote: quote, Children: []ImageBatchChildReceipt{}}
	for i := range runs {
		runs[i].ImageBatch.RequestDigest = digest
		runs[i].ImageBatch.BatchID = in.BatchID
		runs[i].ImageBatch.Ordinal = i
		runs[i].ImageBatch.ExecutionPolicy = in.ExecutionPolicy
		if in.ExecutionPolicy == "sequential-v1" {
			for previous := 0; previous < i; previous++ {
				runs[i].ImageBatch.PreviousRunIDs = append(runs[i].ImageBatch.PreviousRunIDs, runs[previous].ID)
			}
		}
	}
	receipt, err = s.Repo.admitImageBatch(r.Context(), scope, receipt, runs)
	if err != nil {
		writeImageBatchError(w, err)
		return
	}
	s.writeImageBatch(w, r, scope, 202, receipt)
}
func (s *Service) getImageBatch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if len(q) != 2 || len(q["projectId"]) != 1 || len(q["branchId"]) != 1 || !domain.ValidID(q.Get("projectId")) || !domain.ValidID(q.Get("branchId")) || !domain.ValidID(chi.URLParam(r, "batchID")) {
		writeImageBatchError(w, imageBatchError("IMAGE_BATCH_INVALID", "查询需要原批次、工程和分支身份"))
		return
	}
	ws, actor, err := s.access(r, q.Get("projectId"))
	if err != nil {
		writeImageBatchError(w, err)
		return
	}
	scope := Scope{WorkspaceID: ws, ActorID: actor, ProjectID: q.Get("projectId"), BranchID: q.Get("branchId")}
	if err = s.checkStoryOutlineScope(r, scope, false); err != nil {
		writeImageBatchError(w, err)
		return
	}
	receipt, err := s.Repo.ImageBatch(r.Context(), scope, chi.URLParam(r, "batchID"))
	if err != nil {
		writeImageBatchError(w, err)
		return
	}
	s.writeImageBatch(w, r, scope, 200, receipt)
}
func validateImageBatchRequest(in ImageBatchCreateRequest) error {
	bad := func() error {
		return imageBatchError("IMAGE_BATCH_INVALID", "本接口仅接受同卡 2 到 4 张普通图片与完整原身份，不支持逐项回退")
	}
	if in.SchemaVersion != 1 || !domain.ValidID(in.BatchID) || !domain.ValidID(in.ProjectID) || !domain.ValidID(in.BranchID) || !domain.ValidID(in.TargetObjectID) || len(in.Items) < 2 || len(in.Items) > 4 {
		return bad()
	}
	seen := map[string]bool{}
	if in.ExecutionPolicy != "" && in.ExecutionPolicy != "sequential-v1" {
		return bad()
	}
	var common []byte
	for _, item := range in.Items {
		if item.Decision != nil {
			return bad()
		}
		if !domain.ValidID(item.ID) || seen[item.ID] || item.ProjectID != in.ProjectID || item.BranchID != in.BranchID || item.TargetObjectID != in.TargetObjectID || item.SessionID != "" && !domain.ValidID(item.SessionID) {
			return bad()
		}
		seen[item.ID] = true
		if item.Modality != "image" || item.Mode != "delegate" || item.Budget.MaxSteps != 1 || item.Budget.MaxImages != 1 || item.Budget.MaxAudio != 0 || item.Budget.MaxVideos != 0 || item.NodeConversation != nil || item.ContextPolicy != nil || item.MethodSelection != nil || item.PromptSelection != nil || item.PromptPreviewID != "" || item.SpeechSegment != nil || len(item.ReferenceInputs) > 0 || item.ExpectedBriefDigest != "" || item.ExpectedReferenceModel != "" || item.ImageEdit != nil || item.SkillRef != "" || item.Speech != nil || item.Video != nil || item.Text != nil || !reflect.DeepEqual(item.Prompt, PromptDefinition{}) || strings.TrimSpace(item.Goal) == "" || len(item.Goal) > 32000 || strings.ContainsRune(item.Goal, 0) {
			return bad()
		}
		copy := item
		copy.ID = ""
		copy.SessionID = ""
		raw := marshal(copy)
		if common == nil {
			common = raw
		} else if !bytes.Equal(common, raw) {
			return bad()
		}
	}
	return nil
}

func validateImageBatchWire(raw []byte) error {
	if err := imageBatchExactFields(raw, reflect.TypeOf(ImageBatchCreateRequest{})); err != nil {
		return err
	}
	var body map[string]json.RawMessage
	if json.Unmarshal(raw, &body) != nil {
		return imageBatchError("IMAGE_BATCH_INVALID", "批次需要完整对象")
	}
	require := func(m map[string]json.RawMessage, keys ...string) bool {
		for _, key := range keys {
			v, ok := m[key]
			if !ok || bytes.Equal(v, []byte("null")) {
				return false
			}
		}
		return true
	}
	if !require(body, "schemaVersion", "batchId", "projectId", "branchId", "targetObjectId", "items", "expectedQuote") {
		return imageBatchError("IMAGE_BATCH_INVALID", "批次原请求字段不完整")
	}
	if policy, exists := body["executionPolicy"]; exists && bytes.Equal(policy, []byte("null")) {
		return imageBatchError("IMAGE_BATCH_INVALID", "批次执行顺序不能为 null")
	}
	var items []map[string]json.RawMessage
	if json.Unmarshal(body["items"], &items) != nil {
		return imageBatchError("IMAGE_BATCH_INVALID", "批次子请求需要完整对象")
	}
	allowed := map[string]bool{}
	for _, key := range []string{"id", "sessionId", "projectId", "branchId", "targetObjectId", "goal", "modality", "mode", "size", "budget", "referenceAssetIds", "referenceFence", "imageCapabilityId", "imageProvider"} {
		allowed[key] = true
	}
	for _, item := range items {
		if !require(item, "id", "projectId", "branchId", "targetObjectId", "goal", "modality", "mode", "size", "budget") {
			return imageBatchError("IMAGE_BATCH_INVALID", "批次子请求字段不完整")
		}
		for key, value := range item {
			if !allowed[key] || bytes.Equal(value, []byte("null")) {
				return imageBatchError("IMAGE_BATCH_INVALID", "普通图片批次不接受其它控制或 null 字段")
			}
		}
	}
	var quote map[string]json.RawMessage
	if json.Unmarshal(body["expectedQuote"], &quote) != nil || !require(quote, "version", "credits", "estimate", "lines") {
		return imageBatchError("IMAGE_BATCH_INVALID", "批次原展示报价不完整")
	}
	var lines []map[string]json.RawMessage
	if json.Unmarshal(quote["lines"], &lines) != nil || len(lines) != 1 {
		return imageBatchError("IMAGE_BATCH_INVALID", "批次原展示报价行不完整")
	}
	if !require(lines[0], "sku", "model", "calls", "perCall", "credits") {
		return imageBatchError("IMAGE_BATCH_INVALID", "批次原展示报价行不完整")
	}
	return nil
}

// encoding/json accepts case-insensitive aliases for Go fields. This new closed
// protocol intentionally does not: a differently cased/extra JSON property must
// not overwrite a valid field while remaining invisible to the typed request.
func imageBatchExactFields(raw json.RawMessage, typ reflect.Type) error {
	if bytes.Equal(raw, []byte("null")) {
		return nil
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	switch typ.Kind() {
	case reflect.Struct:
		var object map[string]json.RawMessage
		if json.Unmarshal(raw, &object) != nil {
			return imageBatchError("IMAGE_BATCH_INVALID", "批次结构需要完整对象")
		}
		fields := map[string]reflect.Type{}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if !f.IsExported() {
				continue
			}
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			fields[name] = f.Type
		}
		for name, value := range object {
			field, ok := fields[name]
			if !ok {
				return imageBatchError("IMAGE_BATCH_INVALID", "批次字段不在普通图片协议中："+name)
			}
			if err := imageBatchExactFields(value, field); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		var values []json.RawMessage
		if json.Unmarshal(raw, &values) != nil {
			return imageBatchError("IMAGE_BATCH_INVALID", "批次列表格式无效")
		}
		for _, value := range values {
			if err := imageBatchExactFields(value, typ.Elem()); err != nil {
				return err
			}
		}
	case reflect.Map, reflect.Interface:
		return imageBatchError("IMAGE_BATCH_INVALID", "普通图片批次不接受任意映射或正文控制")
	}
	return nil
}
func imageBatchRoute(g *gateway.Gateway, run Run) (string, string, error) {
	if g == nil {
		return "", "", imageBatchUnavailable()
	}
	if run.ImageProvider != "" {
		route, ok := g.OpenImageProvider(run.ImageProvider)
		if !ok {
			return "", "", imageBatchError("IMAGE_BATCH_ROUTE_CONFLICT", "原图片模型不可用")
		}
		return route.Model, route.ConfigurationID, nil
	}
	if run.ImageCapabilityID == gateway.SeedreamReferenceCapability || len(run.ReferenceAssetIDs) > 0 {
		p, err := g.ImageReferenceConfiguration()
		if err != nil {
			return "", "", err
		}
		return p.Model, p.ConfigurationDigest, nil
	}
	cap, cfg, err := g.MethodConfiguration(imageGenerateCapability)
	return cap.Model, cfg, err
}
func imageBatchQuoteRequest(run Run) gateway.Request {
	req := gateway.Request{Modality: "image", Count: 1, Size: run.Size, ImageProvider: run.ImageProvider, ImageReferencePlan: run.ImageReferencePlan}
	if len(run.ReferenceAssetIDs) > 0 || run.ImageCapabilityID == gateway.SeedreamReferenceCapability {
		req.ImageReferences = &gateway.ImageReferenceInputV1{Images: make([]gateway.ImageReferenceBytesV1, len(run.ReferenceAssetIDs))}
	}
	return req
}
func (s *Service) prepareImageBatchRun(ctx context.Context, scope Scope, in CreateRunRequest) (Run, pricelist.Quote, error) {
	var empty Run
	var noQuote pricelist.Quote
	in.Budget.Defaults()
	if err := in.Budget.Validate(); err != nil {
		return empty, noQuote, err
	}
	if err := validateReferenceFence(in); err != nil {
		return empty, noQuote, err
	}
	plan, cfg, model, err := s.admitImageCapability(ctx, scope.WorkspaceID, scope.ActorID, in)
	if err != nil {
		return empty, noQuote, err
	}
	providerModel, providerCfg, err := s.admitImageProvider(in)
	if err != nil {
		return empty, noQuote, err
	}
	if in.ImageCapabilityID == "" && in.ImageProvider == "" && len(in.ReferenceAssetIDs) == 0 && !gateway.ImageSizeAllowed(s.Gateway.ImageProtocol, in.Size) {
		return empty, noQuote, imageBatchError("CONTROL_UNSUPPORTED", "这个画幅暂不支持出图")
	}
	if len(in.ReferenceAssetIDs) > 0 {
		if err = s.admitReferenceAssets(ctx, scope.WorkspaceID, scope.ActorID, in); err != nil {
			return empty, noQuote, err
		}
	}
	if in.SessionID == "" {
		in.SessionID = in.ID
	}
	scope.AllowedTools = []string{"memory.search", "skill.load"}
	scope.AllowGeneration = true
	run := Run{ID: in.ID, SessionID: in.SessionID, Scope: scope, Goal: in.Goal, Modality: "image", Mode: "delegate", Budget: in.Budget, State: Queued, Revision: 1, PlanRevision: 1, Size: in.Size, ReferenceAssetIDs: in.ReferenceAssetIDs, ReferenceFence: in.ReferenceFence, ImageCapabilityID: string(in.ImageCapabilityID), ImageReferencePlan: plan, ImageCapabilityConfigurationID: cfg, ImageCapabilityModel: model, ImageProvider: in.ImageProvider, ImageProviderModel: providerModel, ImageProviderConfigurationID: providerCfg}
	var rev int64
	if err = s.Repo.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, in.TargetObjectID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&rev); err != nil {
		return empty, noQuote, err
	}
	run.TargetSnapshot = &TargetSnapshot{SchemaVersion: 1, EntityID: in.TargetObjectID, Revision: rev}
	if run.Brief, err = s.Repo.freezeBrief(ctx, scope); err != nil {
		return empty, noQuote, err
	}
	if err = s.freezeCharacterIdentity(ctx, &run); err != nil {
		return empty, noQuote, err
	}
	if run.CharacterIdentity != nil {
		return empty, noQuote, imageBatchError("IMAGE_BATCH_UNSUPPORTED", "固定人物候选沿原单张专用入口；本批没有提交")
	}
	model, cfg, err = imageBatchRoute(s.Gateway, run)
	if err != nil {
		return empty, noQuote, err
	}
	quote, err := QuoteProvider(s.Gateway, imageBatchQuoteRequest(run))
	if err != nil {
		return empty, noQuote, err
	}
	run.ImageBatch = &ImageBatchBinding{OperationID: fmt.Sprintf("%s-step-0001", run.ID), Quote: quote, RouteModel: model, RouteConfigurationID: cfg}
	return run, quote, nil
}

func imageBatchReadTx(ctx context.Context, tx pgx.Tx, scope Scope, batch string) (ImageBatchReceipt, error) {
	var receipt ImageBatchReceipt
	var ws, project, branch, actor, digest string
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,branch_id::text,actor_id::text,request_digest,receipt FROM runtime_image_batch_admissions WHERE batch_id=$1`, batch).Scan(&ws, &project, &branch, &actor, &digest, &raw)
	if err != nil {
		return receipt, err
	}
	if ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID || actor != scope.ActorID {
		return receipt, imageBatchError("IDEMPOTENCY_CONFLICT", "原批次不属于当前身份与工程分支")
	}
	if json.Unmarshal(raw, &receipt) != nil || receipt.BatchID != batch || receipt.RequestDigest != digest {
		return receipt, imageBatchUnavailable()
	}
	actual, err := ImageBatchRequestDigest(receipt.Request)
	if err != nil || actual != digest {
		return receipt, imageBatchUnavailable()
	}
	return receipt, nil
}
func (r *Repository) ImageBatch(ctx context.Context, scope Scope, batch string) (ImageBatchReceipt, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return ImageBatchReceipt{}, err
	}
	defer tx.Rollback(ctx)
	receipt, err := imageBatchReadTx(ctx, tx, scope, batch)
	if err != nil {
		return receipt, err
	}
	if err = readStoryOutlineAuthority(ctx, tx, scope, false); err != nil {
		return receipt, err
	}
	return receipt, tx.Commit(ctx)
}
func (r *Repository) admitImageBatch(ctx context.Context, scope Scope, receipt ImageBatchReceipt, runs []Run) (ImageBatchReceipt, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return receipt, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,135))`, receipt.BatchID); err != nil {
		return receipt, err
	}
	ids := make([]string, len(runs))
	for i := range runs {
		ids[i] = runs[i].ID
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err = rejectTextRunIDReuse(ctx, tx, id); err != nil {
			return receipt, err
		}
	}
	// NO KEY UPDATE serializes every existing billing/membership workspace lock,
	// while allowing old project-first commands' FK KEY SHARE inserts to finish.
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, scope.WorkspaceID); err != nil {
		return receipt, err
	}
	if old, e := imageBatchReadTx(ctx, tx, scope, receipt.BatchID); e == nil {
		if old.RequestDigest != receipt.RequestDigest {
			return receipt, imageBatchError("IDEMPOTENCY_CONFLICT", "原批次已绑定不同的完整请求")
		}
		return old, tx.Commit(ctx)
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return receipt, e
	}
	if err = projectAuthoringAuthority(ctx, tx, scope); err != nil {
		return receipt, err
	}
	if err = validateBranch(ctx, tx, scope, true); err != nil {
		return receipt, err
	}
	if err = checkProjectProduction(ctx, tx, scope); err != nil {
		return receipt, err
	}
	for i := range runs {
		var revision int64
		if err = checkImageBatchSourceTx(ctx, tx, runs[i]); err != nil {
			return receipt, err
		}
		if err = tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, scope.ObjectIDs[0], scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&revision); err != nil {
			return receipt, err
		}
		if runs[i].TargetSnapshot == nil || runs[i].TargetSnapshot.Revision != revision {
			return receipt, imageBatchError("IMAGE_BATCH_SOURCE_CONFLICT", "原目标已修改，整批未提交")
		}
		if err = freezeFilmContinuityTx(ctx, tx, &runs[i]); err != nil {
			return receipt, err
		}
		if runs[i].FilmContinuity != nil {
			return receipt, imageBatchError("IMAGE_BATCH_UNSUPPORTED", "短片制作沿原专用入口，整批未提交")
		}
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1)`, runs[i].ID).Scan(&exists); err != nil {
			return receipt, err
		}
		if exists {
			return receipt, imageBatchError("IDEMPOTENCY_CONFLICT", "子任务原身份已被占用，整批未提交")
		}
	}
	operations := make([]string, len(runs))
	for i := range runs {
		operations[i] = runs[i].ImageBatch.OperationID
	}
	err = data.AdmitImageBatchCapacityTx(ctx, tx, scope.WorkspaceID, operations)
	if err != nil {
		var de *domain.Error
		if !errors.As(err, &de) || de.Code != "rate_limited" {
			return receipt, err
		}
		receipt.State = "rejected"
		receipt.Code = "RATE_LIMITED"
		receipt.Message = de.Message
	}
	if receipt.State == "accepted" {
		for i, run := range runs {
			if err = r.createRunTx(ctx, tx, run); err != nil {
				return receipt, err
			}
			receipt.Children = append(receipt.Children, ImageBatchChildReceipt{Ordinal: i, RunID: run.ID, OperationID: run.ImageBatch.OperationID})
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO runtime_image_batch_admissions(batch_id,workspace_id,project_id,branch_id,actor_id,request_digest,request,receipt,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, receipt.BatchID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, receipt.RequestDigest, receipt.Request, marshal(receipt), receipt.State); err != nil {
		return receipt, err
	}
	if receipt.State == "accepted" {
		for i, run := range runs {
			if _, err = tx.Exec(ctx, `INSERT INTO runtime_image_batch_items(batch_id,ordinal,run_id,operation_id,binding) VALUES($1,$2,$3,$4,$5)`, receipt.BatchID, i, run.ID, run.ImageBatch.OperationID, marshal(run.ImageBatch)); err != nil {
				return receipt, err
			}
		}
	}
	if r.imageBatchCommit != nil {
		err = r.imageBatchCommit(ctx, tx)
	} else {
		err = tx.Commit(ctx)
	}
	if err != nil {
		return receipt, imageBatchUnavailable()
	}
	return receipt, nil
}
