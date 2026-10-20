package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type PreparedProductVisualPackageV1 struct {
	Preview  domain.ProductVisualPackagePreviewV1 `json:"preview"`
	Snapshot domain.Snapshot                      `json:"snapshot"`
	Audit    domain.Row                           `json:"audit"`
	Asset    domain.Row                           `json:"asset"`
}
type ProductVisualPackageVerifier func(context.Context, pgx.Tx, Principal, string, PreparedProductVisualPackageV1) error
type ProductVisualPackageReceiptV1 struct {
	SchemaVersion    int                                   `json:"schemaVersion"`
	Kind             string                                `json:"kind"`
	State            string                                `json:"state"`
	Scope            domain.ProductVisualScopeV1           `json:"scope"`
	InvocationID     string                                `json:"invocationId"`
	MessageID        string                                `json:"messageId"`
	Request          *domain.PublishProductVisualPackageV1 `json:"request"`
	Preview          *domain.ProductVisualPackagePreviewV1 `json:"preview"`
	CanonicalRequest string                                `json:"canonicalRequest"`
	RequestHash      string                                `json:"requestHash"`
	CommandID        string                                `json:"commandId"`
	AssetID          string                                `json:"assetId"`
	TakeID           string                                `json:"takeId"`
	Revision         int64                                 `json:"revision"`
	Result           *domain.Result                        `json:"result"`
	Code             string                                `json:"code"`
	Message          string                                `json:"message"`
	RecordedAt       *time.Time                            `json:"recordedAt"`
	AppliedAt        *time.Time                            `json:"appliedAt"`
}

func productPackageCanonical(scope domain.ProductVisualScopeV1, in domain.PublishProductVisualPackageV1) string {
	return string(marshalJSON(struct {
		Scope   domain.ProductVisualScopeV1          `json:"scope"`
		Request domain.PublishProductVisualPackageV1 `json:"request"`
	}{scope, in}))
}
func productPackageCommand(scope domain.ProductVisualScopeV1, v PreparedProductVisualPackageV1) domain.Command {
	a := v.Preview.Request.Action
	id := domain.ProductVisualDerivedID(a.MessageID, "command", "package.publish")
	assetID := domain.ProductVisualDerivedID(id, "asset", "zip")
	takeID := domain.ProductVisualDerivedID(id, "take", "zip")
	asset := domain.DecodeRow(v.Asset)
	asset["id"] = assetID
	asset["metadata"] = domain.Row{"kind": "product-visual-package", "manifestDigest": v.Preview.Manifest.Digest, "invocationId": a.InvocationID, "name": v.Preview.Request.Name, "version": v.Preview.Request.Version}
	var product string
	for _, e := range v.Snapshot.Entities {
		if e["type"] == "product" {
			if product != "" {
				product = ""
				break
			}
			product = domain.String(e, "id")
		}
	}
	payload := domain.Row{"asset": asset, "take": domain.Row{"id": takeID, "entity_id": product, "asset_id": assetID, "label": v.Preview.Request.Name + " " + v.Preview.Request.Version, "provenance": domain.Row{"kind": "product-visual-package", "manifestDigest": v.Preview.Manifest.Digest, "invocationId": a.InvocationID, "operationId": domain.ProductVisualDerivedID(a.MessageID, "operation", "package.publish")}}}
	return domain.Command{SchemaVersion: 1, CommandID: id, CorrelationID: a.MessageID, Type: "asset.import", WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, Actor: domain.Actor{Kind: "user", ID: scope.ActorID}, Scope: domain.Scope{EntityIDs: []string{product}}, ExpectedRevisions: map[string]int64{}, Payload: marshalJSON(payload)}
}

const productPackageColumns = `message_id,invocation_id,actor_id::text,command_id::text,canonical_request,request_hash,state,receipt,received_at,applied_at`

func scanProductPackageReceipt(row interface{ Scan(...any) error }) (ProductVisualPackageReceiptV1, error) {
	var out ProductVisualPackageReceiptV1
	var id, parent, actor, command, canonical, hash, state string
	var raw []byte
	var at time.Time
	var applied *time.Time
	if e := row.Scan(&id, &parent, &actor, &command, &canonical, &hash, &state, &raw, &at, &applied); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "product-visual-package-receipt" || out.State != state || out.MessageID != id || out.InvocationID != parent || out.Scope.ActorID != actor || out.CommandID != command || out.Request == nil || out.Preview == nil || out.CanonicalRequest != canonical || out.RequestHash != hash || Hash(canonical) != hash || productPackageCanonical(out.Scope, *out.Request) != canonical || out.Request.Request.Action.MessageID != id || out.Request.Request.Action.InvocationID != parent || out.Request.Request.Action.BranchID != out.Scope.BranchID || out.Request.ExpectedPreviewDigest != out.Preview.Digest || out.Preview.Digest != domain.ProductVisualPackagePreviewDigest(*out.Preview) || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return ProductVisualPackageReceiptV1{}, productVisualMethodUnverifiable("原成包回执无法完整核对")
	}
	if command != domain.ProductVisualDerivedID(id, "command", "package.publish") || !reflect.DeepEqual(out.Preview.Request, out.Request.Request) || out.Preview.Manifest.Scope != out.Scope || out.Preview.Manifest.Digest != domain.ProductVisualPackageDigest(out.Preview.Manifest) {
		return ProductVisualPackageReceiptV1{}, productVisualMethodUnverifiable("原包请求或清单身份不一致")
	}
	if state == "applied" {
		if out.Code != "PRODUCT_VISUAL_PACKAGE_REGISTERED" || applied == nil || out.AppliedAt == nil || !out.AppliedAt.Equal(*applied) || out.Result == nil || out.Result.CommandID != command || out.Revision != out.Request.Request.Action.ExpectedRevision+1 || out.AssetID != domain.ProductVisualDerivedID(command, "asset", "zip") || out.TakeID != domain.ProductVisualDerivedID(command, "take", "zip") {
			return ProductVisualPackageReceiptV1{}, productVisualMethodUnverifiable("原成包写入回执不一致")
		}
	} else if (state != "received" && state != "rejected") || applied != nil || out.AppliedAt != nil || out.Result != nil || out.Revision != 0 || out.AssetID != "" || out.TakeID != "" || (state == "received" && out.Code != "PRODUCT_VISUAL_PACKAGE_RECEIVED") || (state == "rejected" && !permanentProductVisualPackageCode(out.Code)) {
		return ProductVisualPackageReceiptV1{}, productVisualMethodUnverifiable("原成包状态不可核对")
	}
	return out, nil
}
func (s *Store) ProductVisualPackageReceipt(ctx context.Context, p Principal, project, branch, parent, id string) (ProductVisualPackageReceiptV1, error) {
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}
	out := ProductVisualPackageReceiptV1{SchemaVersion: 1, Kind: "product-visual-package-receipt", State: "not_found", Scope: scope, InvocationID: parent, MessageID: id, Code: "PRODUCT_VISUAL_RECORD_NOT_VISIBLE", Message: "当前可见快照未读到原操作；请保留原ID和完整请求核对"}
	for _, v := range []string{project, branch, parent, id} {
		if !domain.ValidProjectRecipeID(v) {
			return out, domain.E("product_visual_action_invalid", "原回执身份无效")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = ProductVisualMethodAuthorityTx(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	actual, e := scanProductPackageReceipt(tx.QueryRow(ctx, `SELECT `+productPackageColumns+` FROM product_visual_method_package_operations WHERE message_id=$1`, id))
	if e == nil {
		if actual.Scope != scope || actual.InvocationID != parent {
			return out, domain.E("not_found", "原回执不属于当前范围")
		}
		out = actual
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return ProductVisualPackageReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) ReserveProductVisualPackage(ctx context.Context, p Principal, project string, in domain.PublishProductVisualPackageV1, v PreparedProductVisualPackageV1, verify ProductVisualPackageVerifier) (ProductVisualPackageReceiptV1, error) {
	var out ProductVisualPackageReceiptV1
	if e := in.Request.Validate(); e != nil {
		return out, e
	}
	if verify == nil {
		return out, domain.E("capability_unavailable", "实际成包核对暂不可用")
	}
	a := in.Request.Action
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}
	canonical := productPackageCanonical(scope, in)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockProductVisualMethod(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = ProductVisualMethodAuthorityTx(ctx, tx, p, project, a.BranchID, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "product-visual-action:"+a.MessageID); e != nil {
		return out, e
	}
	old, e := scanProductPackageReceipt(tx.QueryRow(ctx, `SELECT `+productPackageColumns+` FROM product_visual_method_package_operations WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.Scope != scope || old.CanonicalRequest != canonical {
			return out, domain.E("idempotency_conflict", "同一成包操作必须保留完整原请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if !sameTextRevisionJSON(marshalJSON(in.Request), marshalJSON(v.Preview.Request)) || in.ExpectedPreviewDigest != v.Preview.Digest || v.Preview.Digest != domain.ProductVisualPackagePreviewDigest(v.Preview) || v.Preview.Manifest.Scope != scope {
		return out, productVisualMethodConflict("原成包预览已变化")
	}
	var used bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_actions WHERE message_id=$1 UNION ALL SELECT 1 FROM product_visual_method_commands WHERE message_id=$1)`, a.MessageID).Scan(&used); e != nil {
		return out, e
	}
	if used {
		return out, domain.E("idempotency_conflict", "原动作身份已有其他操作")
	}
	command := productPackageCommand(scope, v)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(command.CommandID)); e != nil {
		return out, e
	}
	if e = textRevisionIDAvailable(ctx, tx, command.CommandID); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1) OR EXISTS(SELECT 1 FROM product_visual_method_packages WHERE invocation_id=$2 AND version=$3)`, command.CommandID, a.InvocationID, in.Request.Version).Scan(&used); e != nil {
		return out, e
	}
	if used {
		return out, productVisualMethodConflict("原命令或包版本已经登记，不可覆盖")
	}
	if e = verify(ctx, tx, p, project, v); e != nil {
		return out, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	out = ProductVisualPackageReceiptV1{SchemaVersion: 1, Kind: "product-visual-package-receipt", State: "received", Scope: scope, InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, Preview: &v.Preview, CanonicalRequest: canonical, RequestHash: Hash(canonical), CommandID: command.CommandID, Code: "PRODUCT_VISUAL_PACKAGE_RECEIVED", Message: "原成包操作已收到，尚未登记资产", RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_package_operations(message_id,invocation_id,actor_id,command_id,canonical_request,request_hash,state,receipt,prepared,command,received_at) VALUES($1,$2,$3,$4,$5,$6,'received',$7,$8,$9,$10)`, a.MessageID, a.InvocationID, p.UserID, command.CommandID, canonical, Hash(canonical), marshalJSON(out), marshalJSON(v), marshalJSON(command), at); e != nil {
		return out, e
	}
	out, e = scanProductPackageReceipt(tx.QueryRow(ctx, `SELECT `+productPackageColumns+` FROM product_visual_method_package_operations WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
