package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

// Current validity is a read-only observation. Historical accepted receipts are
// never rewritten when source, authority, deadline or a saved design changes.
type ProductVisualCurrentV1 struct {
	State   string `json:"state"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
type ProductVisualBackgroundViewV1 struct {
	ItemID      string                           `json:"itemId"`
	Generation  int                              `json:"generation"`
	OperationID string                           `json:"operationId"`
	RunID       string                           `json:"runId"`
	State       string                           `json:"state"`
	Reason      string                           `json:"reason"`
	Unknown     bool                             `json:"unknown"`
	Candidate   *domain.ProductVisualCandidateV1 `json:"candidate"`
}
type ProductVisualDesignViewV1 struct {
	OutputSize string                          `json:"outputSize"`
	EntityID   string                          `json:"entityId"`
	Revision   int64                           `json:"revision"`
	Background domain.ProductVisualCandidateV1 `json:"background"`
}
type ProductVisualRenderViewV1 struct {
	RenderID      string                           `json:"renderId"`
	OutputSize    string                           `json:"outputSize"`
	State         string                           `json:"state"`
	Reason        string                           `json:"reason"`
	TaskState     string                           `json:"taskState"`
	Output        *domain.ProductVisualOutputPinV1 `json:"output"`
	CurrentDesign bool                             `json:"currentDesign"`
	Reviews       []domain.ProductVisualReviewV1   `json:"reviews"`
}
type ProductVisualPackageViewV1 struct {
	ID           string                                `json:"id"`
	Name         string                                `json:"name"`
	Version      string                                `json:"version"`
	Manifest     domain.ProductVisualPackageManifestV1 `json:"manifest"`
	AssetID      string                                `json:"assetId"`
	SHA256       string                                `json:"sha256"`
	Bytes        int64                                 `json:"bytes"`
	RegisteredAt time.Time                             `json:"registeredAt"`
}
type ProductVisualOperationViewV1 struct {
	MessageID   string    `json:"messageId"`
	Kind        string    `json:"kind"`
	State       string    `json:"state"`
	RequestHash string    `json:"requestHash"`
	RecordedAt  time.Time `json:"recordedAt"`
}
type ProductVisualMethodViewV1 struct {
	SchemaVersion       int                                   `json:"schemaVersion"`
	Kind                string                                `json:"kind"`
	Scope               SkillInvocationScopeV1                `json:"scope"`
	Record              data.ProductVisualMethodRecordV1      `json:"record"`
	State               State                                 `json:"state"`
	Reason              string                                `json:"reason"`
	Control             string                                `json:"control"`
	CanAct              bool                                  `json:"canAct"`
	Current             ProductVisualCurrentV1                `json:"current"`
	ImageOperationsUsed int                                   `json:"imageOperationsUsed"`
	Backgrounds         []ProductVisualBackgroundViewV1       `json:"backgrounds"`
	Designs             []ProductVisualDesignViewV1           `json:"designs"`
	Renders             []ProductVisualRenderViewV1           `json:"renders"`
	Packages            []ProductVisualPackageViewV1          `json:"packages"`
	Operations          []ProductVisualOperationViewV1        `json:"operations"`
	Renderer            ProductVisualRendererReadinessV1      `json:"renderer"`
	RequiredChecks      []domain.ProductVisualRequiredCheckV1 `json:"requiredChecks"`
	DesignTemplates     []ProductVisualDesignTemplateV1       `json:"designTemplates"`
}

func (s *ProductVisualLocal) ProductVisualMethodView(ctx context.Context, scope Scope, id string) (ProductVisualMethodViewV1, error) {
	out := ProductVisualMethodViewV1{SchemaVersion: 1, Kind: "product-visual-method", Scope: invocationIdentity(scope), Backgrounds: []ProductVisualBackgroundViewV1{}, Designs: []ProductVisualDesignViewV1{}, Renders: []ProductVisualRenderViewV1{}, Packages: []ProductVisualPackageViewV1{}, Operations: []ProductVisualOperationViewV1{}}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(scope.BranchID) {
		return out, pgx.ErrNoRows
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	if e := s.Store.CheckProject(ctx, p, scope.ProjectID); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = data.ProductVisualMethodAuthorityTx(ctx, tx, p, scope.ProjectID, scope.BranchID, false); e != nil {
		return out, e
	}
	out.Record, e = data.ProductVisualMethodRecordTx(ctx, tx, p, scope.ProjectID, scope.BranchID, id)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT r.state,r.reason,p.control,i.image_operations_used FROM product_visual_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN runtime_runs r ON r.id=p.run_id WHERE i.invocation_id=$1`, id).Scan(&out.State, &out.Reason, &out.Control, &out.ImageOperationsUsed)
	if e != nil {
		return out, e
	}
	out.Current = ProductVisualCurrentV1{State: "current", Code: "PRODUCT_VISUAL_CURRENT", Message: "原来源当前可核对；实际写入仍会重新验证完整原请求"}
	if s.Assets == nil {
		out.Current = ProductVisualCurrentV1{State: "unavailable", Code: "PRODUCT_VISUAL_SOURCE_UNAVAILABLE", Message: "原件校验暂不可用"}
	} else if e = data.ValidateProductVisualSourceTx(ctx, tx, p, out.Record.Source, s.Assets.VerifyProductVisualAsset); e != nil {
		var de *domain.Error
		if errors.As(e, &de) {
			if de.Code == "forbidden" || de.Code == "unauthorized" {
				return ProductVisualMethodViewV1{}, e
			}
			out.Current = ProductVisualCurrentV1{State: "stale", Code: de.Code, Message: de.Message}
		} else if errors.Is(e, pgx.ErrNoRows) {
			out.Current = ProductVisualCurrentV1{State: "stale", Code: "PRODUCT_VISUAL_SOURCE_CHANGED", Message: "原来源记录已经变化"}
		} else {
			return out, e
		}
	}
	var writable, live bool
	if e = tx.QueryRow(ctx, `SELECT role IN('owner','editor') FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL`, scope.ActorID, scope.WorkspaceID).Scan(&writable); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT now()<i.created_at+make_interval(secs=>(i.input->'budget'->>'maxDurationSeconds')::integer) AND EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.status='enabled' AND s.dependency_lock_id=i.dependency_lock->>'id') FROM product_visual_method_invocations i WHERE invocation_id=$1`, id).Scan(&live); e != nil {
		return out, e
	}
	out.CanAct = writable && live && out.Control == "" && !out.State.Terminal() && out.Current.State == "current"
	rows, e := tx.Query(ctx, `SELECT b.item_id::text,b.generation,b.operation_id,b.run_id,b.state,b.reason,b.candidate,EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=b.run_id AND a.status IN('dispatching','unknown_outcome','accepted_pending')) FROM product_visual_method_backgrounds b WHERE b.invocation_id=$1 ORDER BY b.created_at,b.item_id,b.generation`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v ProductVisualBackgroundViewV1
		var raw []byte
		if e = rows.Scan(&v.ItemID, &v.Generation, &v.OperationID, &v.RunID, &v.State, &v.Reason, &raw, &v.Unknown); e != nil {
			rows.Close()
			return out, e
		}
		if len(raw) > 0 && json.Unmarshal(raw, &v.Candidate) != nil {
			rows.Close()
			return out, productVisualLocalError("原背景记录不可核对")
		}
		out.Backgrounds = append(out.Backgrounds, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	rows, e = tx.Query(ctx, `SELECT d.output_size,d.design_id::text,e.revision,d.composed_background FROM product_visual_method_designs d JOIN creative_entities e ON e.id=d.design_id WHERE d.invocation_id=$1 ORDER BY d.output_size`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v ProductVisualDesignViewV1
		var raw []byte
		if e = rows.Scan(&v.OutputSize, &v.EntityID, &v.Revision, &raw); e != nil {
			rows.Close()
			return out, e
		}
		if json.Unmarshal(raw, &v.Background) != nil {
			rows.Close()
			return out, productVisualLocalError("原设计背景不可核对")
		}
		out.Designs = append(out.Designs, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	rows, e = tx.Query(ctx, `SELECT m.render_id,m.output_size,r.state,r.reason,t.state,m.output,coalesce(e.revision=(m.request->'request'->'design'->>'revision')::bigint,false) FROM product_visual_method_renders m JOIN production_plans p ON p.id=m.render_id JOIN runtime_runs r ON r.id=p.run_id JOIN product_visual_render_bindings b ON b.plan_id=m.render_id JOIN production_tasks t ON t.id=b.task_id LEFT JOIN creative_entities e ON e.id::text=m.request->'request'->'design'->>'entityId' WHERE m.invocation_id=$1 ORDER BY m.created_at,m.render_id`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v := ProductVisualRenderViewV1{Reviews: []domain.ProductVisualReviewV1{}}
		var raw []byte
		if e = rows.Scan(&v.RenderID, &v.OutputSize, &v.State, &v.Reason, &v.TaskState, &raw, &v.CurrentDesign); e != nil {
			rows.Close()
			return out, e
		}
		if len(raw) > 0 && json.Unmarshal(raw, &v.Output) != nil {
			rows.Close()
			return out, productVisualLocalError("原PNG记录不可核对")
		}
		out.Renders = append(out.Renders, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for i := range out.Renders {
		rows, e = tx.Query(ctx, `SELECT v.review FROM product_visual_method_reviews v JOIN product_visual_method_actions a ON a.kind='output.review' AND a.state='accepted' AND a.receipt->'request'->'review'->>'id'=v.review_id::text WHERE v.invocation_id=$1 AND v.render_id=$2 ORDER BY (a.receipt->>'revision')::bigint,v.review_id`, id, out.Renders[i].RenderID)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var v domain.ProductVisualReviewV1
			var raw []byte
			if e = rows.Scan(&raw); e != nil {
				rows.Close()
				return out, e
			}
			if json.Unmarshal(raw, &v) != nil {
				rows.Close()
				return out, productVisualLocalError("原人工检查不可核对")
			}
			out.Renders[i].Reviews = append(out.Renders[i].Reviews, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	rows, e = tx.Query(ctx, `SELECT package_id::text,name,version,manifest,manifest_hash,asset_id::text,asset_sha256,asset_bytes,registered_at FROM product_visual_method_packages WHERE invocation_id=$1 AND registered_at IS NOT NULL ORDER BY registered_at,package_id`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v ProductVisualPackageViewV1
		var raw []byte
		var hash string
		if e = rows.Scan(&v.ID, &v.Name, &v.Version, &raw, &hash, &v.AssetID, &v.SHA256, &v.Bytes, &v.RegisteredAt); e != nil {
			rows.Close()
			return out, e
		}
		if json.Unmarshal(raw, &v.Manifest) != nil || v.Manifest.Digest != hash || domain.ProductVisualPackageDigest(v.Manifest) != hash {
			rows.Close()
			return out, productVisualLocalError("原实际包清单不可核对")
		}
		v.RegisteredAt = v.RegisteredAt.UTC()
		out.Packages = append(out.Packages, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Packages) > 0 {
		out.CanAct = false
	}
	out.Renderer = s.rendererReadiness(ctx)
	out.CanAct = out.CanAct && out.Renderer.Ready && out.Renderer.ProfileDigest == out.Record.RendererProfileDigest
	out.RequiredChecks = domain.ProductVisualRequiredChecksV1(out.Record.Source, out.Record.Plan)
	out.DesignTemplates = productVisualDesignTemplates(out.Record, out.Renderer, out.Designs)
	rows, e = tx.Query(ctx, `SELECT message_id,kind,state,request_hash,recorded_at FROM product_visual_method_actions WHERE invocation_id=$1 UNION ALL SELECT message_id,'design',state,request_hash,received_at FROM product_visual_method_commands WHERE invocation_id=$1 UNION ALL SELECT message_id,'package.publish',state,request_hash,received_at FROM product_visual_method_package_operations WHERE invocation_id=$1 ORDER BY recorded_at,message_id`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v ProductVisualOperationViewV1
		if e = rows.Scan(&v.MessageID, &v.Kind, &v.State, &v.RequestHash, &v.RecordedAt); e != nil {
			rows.Close()
			return out, e
		}
		v.RecordedAt = v.RecordedAt.UTC()
		out.Operations = append(out.Operations, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if e = s.Store.CheckProject(ctx, p, scope.ProjectID); e != nil {
		return ProductVisualMethodViewV1{}, e
	}
	return out, tx.Commit(ctx)
}

type ProductVisualHistoryItemV1 struct {
	InvocationID string    `json:"invocationId"`
	Revision     int64     `json:"revision"`
	ProductID    string    `json:"productId"`
	Purpose      string    `json:"purpose"`
	State        State     `json:"state"`
	Control      string    `json:"control"`
	CreatedAt    time.Time `json:"createdAt"`
}
type ProductVisualHistoryV1 struct {
	SchemaVersion int                          `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1       `json:"scope"`
	Items         []ProductVisualHistoryItemV1 `json:"items"`
	NextCursor    string                       `json:"nextCursor"`
}

func (s *ProductVisualLocal) ProductVisualHistory(ctx context.Context, scope Scope, cursor string, limit int) (ProductVisualHistoryV1, error) {
	out := ProductVisualHistoryV1{SchemaVersion: 1, Scope: invocationIdentity(scope), Items: []ProductVisualHistoryItemV1{}}
	if limit < 1 || limit > 50 || !domain.ValidProjectRecipeID(scope.BranchID) || (cursor != "" && !domain.ValidProjectRecipeID(cursor)) {
		return out, invocationError("PRODUCT_VISUAL_HISTORY_INVALID", "历史范围或页码无效")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	if e := s.Store.CheckProject(ctx, p, scope.ProjectID); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = data.ProductVisualMethodAuthorityTx(ctx, tx, p, scope.ProjectID, scope.BranchID, false); e != nil {
		return out, e
	}
	if cursor != "" {
		var found bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5)`, cursor, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&found); e != nil {
			return out, e
		}
		if !found {
			return out, pgx.ErrNoRows
		}
	}
	rows, e := tx.Query(ctx, `SELECT i.invocation_id,i.revision,i.frozen_source->'selection'->'product'->>'entityId',i.input->>'purpose',r.state,p.control,i.created_at FROM product_visual_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN runtime_runs r ON r.id=p.run_id WHERE i.workspace_id=$1 AND i.project_id=$2 AND i.branch_id=$3 AND i.actor_id=$4 AND ($5='' OR (i.created_at,i.invocation_id)<(SELECT created_at,invocation_id FROM product_visual_method_invocations WHERE invocation_id=$5)) ORDER BY i.created_at DESC,i.invocation_id DESC LIMIT $6`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, cursor, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v ProductVisualHistoryItemV1
		if e = rows.Scan(&v.InvocationID, &v.Revision, &v.ProductID, &v.Purpose, &v.State, &v.Control, &v.CreatedAt); e != nil {
			rows.Close()
			return out, e
		}
		v.CreatedAt = v.CreatedAt.UTC()
		out.Items = append(out.Items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		out.NextCursor = out.Items[limit-1].InvocationID
	}
	if e = s.Store.CheckProject(ctx, p, scope.ProjectID); e != nil {
		return ProductVisualHistoryV1{}, e
	}
	return out, tx.Commit(ctx)
}
